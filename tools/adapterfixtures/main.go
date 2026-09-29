// Command adapterfixtures regenerates the canonical contract fixtures of
// Stele's external test runners and UI adapters with Stele's real CLI, or
// checks that the committed ones are current.
//
//	go run ./tools/adapterfixtures           # write the recorded files
//	go run ./tools/adapterfixtures --check   # fail when a committed file differs
//
// Each fixture project is copied into a temporary repository with one fixed
// commit. For the runner fixture, `stele test` runs the project's Playwright
// runner entry with this program as its command, which records what Stele
// passed and replays report.json. For the UI fixture, `stele ui discover`,
// `ui approve`, and `ui capture` run with this program as the adapter, which
// writes the inventory from members.json and deterministic media.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/jensvansteen/stele/internal/stele"
)

const (
	runnerDirectory = "fixtures/test-runner/v1"
	uiDirectory     = "fixtures/ui-adapter/v1"
	// roleVariable makes this program the runner or the UI adapter of a
	// fixture project; fixtureVariable names the fixture directory and
	// recordVariable the file a runner records its invocation in.
	roleVariable    = "STELE_ADAPTER_FIXTURE_ROLE"
	fixtureVariable = "STELE_ADAPTER_FIXTURE_DIR"
	recordVariable  = "STELE_ADAPTER_FIXTURE_RECORD"
	commitAuthor    = "Stele Fixtures"
	commitEmail     = "fixtures@stele.invalid"
	commitDate      = "2026-09-29T12:00:00Z"
	approver        = "Fixture Reviewer"
)

func main() {
	unsetGitVariables()
	switch os.Getenv(roleVariable) {
	case "runner":
		os.Exit(runnerRole(os.Args[1:]))
	case "ui-adapter":
		os.Exit(uiAdapterRole(os.Args[1:]))
	}
	os.Exit(run(os.Args[1:], ".", os.Stdout, os.Stderr))
}

// unsetGitVariables removes every GIT_ variable from the process, so neither
// this program nor Stele's Git reads reach a repository a Git hook names.
func unsetGitVariables() {
	for _, variable := range os.Environ() {
		if name, _, _ := strings.Cut(variable, "="); strings.HasPrefix(name, "GIT_") {
			_ = os.Unsetenv(name)
		}
	}
}

func withoutGitVariables(environment []string) []string {
	kept := make([]string, 0, len(environment))
	for _, variable := range environment {
		if name, _, _ := strings.Cut(variable, "="); !strings.HasPrefix(name, "GIT_") {
			kept = append(kept, variable)
		}
	}
	return kept
}

// publishedDirectories are the fixture directories the package ships, as
// package.json lists them.
//
// @implements req.adaptercontracts.30389b04eca2
func publishedDirectories() []string {
	return []string{runnerDirectory, uiDirectory}
}

// run regenerates or checks the recorded files of every published fixture.
//
// @implements req.adaptercontracts.0af29a02ffbc
func run(arguments []string, repository string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("adapterfixtures", flag.ContinueOnError)
	flags.SetOutput(stderr)
	check := flags.Bool("check", false, "fail when a committed file is not current")
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	files := map[string][]byte{}
	generators := map[string]func(string) (map[string][]byte, error){
		runnerDirectory: generateRunner, uiDirectory: generateUI,
	}
	for _, directory := range publishedDirectories() {
		generate := generators[directory]
		generated, err := generate(repository)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "adapterfixtures: %v\n", err)
			return 2
		}
		maps.Copy(files, generated)
	}
	stale := 0
	for _, name := range slices.Sorted(maps.Keys(files)) {
		path := filepath.Join(repository, filepath.FromSlash(name))
		if *check {
			if committed, err := os.ReadFile(path); err != nil || !bytes.Equal(committed, files[name]) {
				_, _ = fmt.Fprintf(stderr,
					"adapterfixtures: %s is not current; run go run ./tools/adapterfixtures\n", name)
				stale++
			}
			continue
		}
		if err := os.WriteFile(path, files[name], 0o644); err != nil {
			_, _ = fmt.Fprintf(stderr, "adapterfixtures: %v\n", err)
			return 2
		}
		_, _ = fmt.Fprintf(stdout, "wrote %s\n", name)
	}
	if stale > 0 {
		return 1
	}
	return 0
}

// prepare copies a fixture project into a new temporary directory, commits
// it, and then points its runner or UI adapter command at this program.
func prepare(repository, directory, role string) (string, func(), error) {
	temporary, err := os.MkdirTemp("", "stele-adapter-fixture-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(temporary) }
	root, err := filepath.EvalSymlinks(temporary)
	if err == nil {
		err = copyTree(filepath.Join(repository, filepath.FromSlash(directory), "project"), root)
	}
	// The commit holds the placeholder command, so its revision does not
	// depend on where this program was built.
	if err == nil {
		err = commit(root)
	}
	if err == nil {
		err = useThisProgram(root, role)
	}
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return root, cleanup, nil
}

func copyTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, _ := filepath.Rel(source, path)
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, content, 0o644)
	})
}

// useThisProgram replaces the placeholder command of the project's runner or
// UI adapter with this program.
func useThisProgram(root, role string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	path := filepath.Join(root, "stele.config.json")
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	placeholder := map[string]string{"runner": `["playwright-runner"]`, "ui-adapter": `["ui-adapter"]`}[role]
	if !bytes.Contains(content, []byte(placeholder)) {
		return fmt.Errorf("stele.config.json lacks the %s placeholder command %s", role, placeholder)
	}
	command, _ := json.Marshal([]string{executable})
	return os.WriteFile(path, bytes.Replace(content, []byte(placeholder), command, 1), 0o644)
}

// commit records the project in one commit whose identity, date, and content
// are fixed. Git runs without inherited GIT_ variables, pinned to root's own
// repository, with no global or system configuration.
//
// @implements req.adaptercontracts.0af29a02ffbc Keep fixture commits out of other repositories
func commit(root string) error {
	environment := append(withoutGitVariables(os.Environ()),
		"GIT_DIR="+filepath.Join(root, ".git"), "GIT_WORK_TREE="+root,
		"GIT_AUTHOR_NAME="+commitAuthor, "GIT_AUTHOR_EMAIL="+commitEmail, "GIT_AUTHOR_DATE="+commitDate,
		"GIT_COMMITTER_NAME="+commitAuthor, "GIT_COMMITTER_EMAIL="+commitEmail, "GIT_COMMITTER_DATE="+commitDate,
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("artifacts/\nout/\n"), 0o644); err != nil {
		return err
	}
	for _, arguments := range [][]string{
		{"init", "--quiet", "--object-format=sha1", "--initial-branch=main"},
		{"add", "--all"},
		{"commit", "--quiet", "--no-verify", "--no-gpg-sign", "--message", "Adapter fixture"},
	} {
		command := exec.CommandContext(context.Background(), "git", arguments...)
		command.Dir, command.Env = root, environment
		if output, err := command.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w\n%s", strings.Join(arguments, " "), err, output)
		}
	}
	return nil
}

// steleCommand runs one Stele command in root with this program as the
// runner or adapter, and returns its exit code and standard output.
func steleCommand(root, directory, role, record string, arguments ...string) (int, []byte, string) {
	for name, value := range map[string]string{roleVariable: role, fixtureVariable: directory, recordVariable: record} {
		_ = os.Setenv(name, value)
	}
	defer func() {
		for _, name := range []string{roleVariable, fixtureVariable, recordVariable} {
			_ = os.Unsetenv(name)
		}
	}()
	var stdout, stderr bytes.Buffer
	code := stele.Run(append(arguments, "--root", root), &stdout, &stderr)
	return code, stdout.Bytes(), stderr.String()
}

// canonicalJSON indents a value with two spaces and a final newline.
func canonicalJSON(value any) []byte {
	content, _ := json.MarshalIndent(value, "", "  ")
	return append(content, '\n')
}

// placeholders replaces every spelling of the project root, and of other
// temporary paths, with a stable placeholder.
func placeholders(text string, replacements map[string]string) string {
	for _, path := range slices.Sorted(maps.Keys(replacements)) {
		text = strings.ReplaceAll(text, regexp.QuoteMeta(path), replacements[path])
		text = strings.ReplaceAll(text, path, replacements[path])
	}
	return text
}

// runnerInvocation is what a runner process received from Stele.
type runnerInvocation struct {
	Arguments   []string          `json:"arguments"`
	Directory   string            `json:"directory"`
	Environment map[string]string `json:"environment"`
}

// runnerEnvironment are the variables Stele sets for a runner that the
// fixture records.
var runnerEnvironment = []string{"PLAYWRIGHT_JSON_OUTPUT_FILE", "STELE_TEST_FILE", "STELE_TEST_NAMES"}

// runnerRole records the invocation and replays the fixture's Playwright
// report into PLAYWRIGHT_JSON_OUTPUT_FILE, as Playwright would, exiting with
// code 1 because the report has a failed test.
func runnerRole(arguments []string) int {
	directory, _ := os.Getwd()
	invocation := runnerInvocation{Arguments: arguments, Directory: directory, Environment: map[string]string{}}
	for _, name := range runnerEnvironment {
		if value, present := os.LookupEnv(name); present {
			invocation.Environment[name] = value
		}
	}
	report, err := os.ReadFile(filepath.Join(os.Getenv(fixtureVariable), "report.json"))
	if err == nil {
		err = os.WriteFile(os.Getenv(recordVariable), canonicalJSON(invocation), 0o644)
	}
	if err == nil {
		root := strings.TrimSuffix(directory, string(filepath.Separator)+"e2e")
		report = bytes.ReplaceAll(report, []byte("{root}"), []byte(root))
		err = os.WriteFile(os.Getenv("PLAYWRIGHT_JSON_OUTPUT_FILE"), report, 0o644)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 1
}

// generateRunner runs the runner fixture and records the invocation Stele
// made and the executions it stored.
//
// @implements req.adaptercontracts.4cd624a56322
func generateRunner(repository string) (map[string][]byte, error) {
	directory, err := filepath.Abs(filepath.Join(repository, filepath.FromSlash(runnerDirectory)))
	if err != nil {
		return nil, err
	}
	root, cleanup, err := prepare(repository, runnerDirectory, "runner")
	if err != nil {
		return nil, err
	}
	defer cleanup()
	record := filepath.Join(root, "out", "invocation.json")
	if err := os.MkdirAll(filepath.Dir(record), 0o755); err != nil {
		return nil, err
	}
	code, _, stderr := steleCommand(root, directory, "runner", record, "test", "--color", "never",
		"--evidence-file", "out/evidence.json")
	if code != 1 {
		return nil, fmt.Errorf("stele test exited with %d, want 1 for the failed test\n%s", code, stderr)
	}
	var invocation runnerInvocation
	var evidence stele.Evidence
	if err := readJSON(record, &invocation); err != nil {
		return nil, fmt.Errorf("the runner did not run: %w", err)
	}
	if err := readJSON(filepath.Join(root, "out", "evidence.json"), &evidence); err != nil {
		return nil, err
	}
	report := invocation.Environment["PLAYWRIGHT_JSON_OUTPUT_FILE"]
	replacements := map[string]string{root: "{root}", filepath.Dir(report): "{reportDir}"}
	normalized := runnerInvocation{
		Directory: placeholders(invocation.Directory, replacements), Environment: map[string]string{},
	}
	for _, argument := range invocation.Arguments {
		normalized.Arguments = append(normalized.Arguments, placeholders(argument, replacements))
	}
	for name, value := range invocation.Environment {
		normalized.Environment[name] = placeholders(value, replacements)
	}
	return map[string][]byte{
		runnerDirectory + "/invocation.json": canonicalJSON(normalized),
		runnerDirectory + "/outcomes.json":   canonicalJSON(runnerOutcomes(evidence)),
	}, nil
}

// runnerOutcome is what Stele stored for one selected test.
type runnerOutcome struct {
	Path        string                 `json:"path"`
	Selector    string                 `json:"selector"`
	Outcome     string                 `json:"outcome"`
	Reason      string                 `json:"reason,omitempty"`
	Attachments []stele.TestAttachment `json:"attachments,omitempty"`
}

func runnerOutcomes(evidence stele.Evidence) []runnerOutcome {
	outcomes := make([]runnerOutcome, 0, len(evidence.Executions))
	for _, execution := range evidence.Executions {
		outcome := runnerOutcome{Path: execution.Path, Outcome: execution.Outcome, Attachments: execution.Attachments}
		if execution.Selector != nil {
			outcome.Selector = *execution.Selector
		}
		if execution.Reason != nil {
			outcome.Reason = *execution.Reason
		}
		outcomes = append(outcomes, outcome)
	}
	sort.Slice(outcomes, func(i, j int) bool { return outcomes[i].Selector < outcomes[j].Selector })
	return outcomes
}

func readJSON(path string, target any) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(content, target)
}

// generateUI discovers, approves, and captures the UI fixture's scope and
// records both requests, what the adapter wrote, and Stele's outcomes.
//
// @implements req.adaptercontracts.95a593eb0995
func generateUI(repository string) (map[string][]byte, error) {
	directory, err := filepath.Abs(filepath.Join(repository, filepath.FromSlash(uiDirectory)))
	if err != nil {
		return nil, err
	}
	root, cleanup, err := prepare(repository, uiDirectory, "ui-adapter")
	if err != nil {
		return nil, err
	}
	defer cleanup()
	files := map[string][]byte{}
	for _, step := range []struct {
		name      string
		arguments []string
		outcomes  bool
	}{
		{"discover", []string{"ui", "discover", "--json"}, true},
		{"approve", []string{"ui", "approve", "--all", "--yes", "--by", approver}, false},
		{"capture", []string{"ui", "capture", "--json"}, true},
	} {
		code, stdout, stderr := steleCommand(root, directory, "ui-adapter", "", step.arguments...)
		if !step.outcomes {
			if code != 0 {
				return nil, fmt.Errorf("stele ui %s exited with %d\n%s", step.name, code, stderr)
			}
			continue
		}
		var result struct {
			Request  string `json:"request"`
			Outcomes []any  `json:"outcomes"`
		}
		if err := json.Unmarshal(stdout, &result); err != nil {
			return nil, fmt.Errorf("stele ui %s (exit %d): %w\n%s", step.name, code, err, stderr)
		}
		request, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(result.Request)))
		if err != nil {
			return nil, err
		}
		files[uiDirectory+"/"+step.name+"-request.json"], err = reindent(request)
		if err != nil {
			return nil, err
		}
		files[uiDirectory+"/"+step.name+"-outcomes.json"] = canonicalJSON(result.Outcomes)
		written, err := adapterOutput(root, request, step.name)
		if err != nil {
			return nil, err
		}
		output := map[string]string{"discover": "inventory", "capture": "result"}[step.name]
		files[uiDirectory+"/"+output+".json"] = written
	}
	return files, nil
}

// adapterOutput reads what the adapter wrote for a request: the inventory of
// its one scope, or the result manifest.
func adapterOutput(root string, request []byte, operation string) ([]byte, error) {
	var parsed stele.UiAdapterRequestV1
	if err := json.Unmarshal(request, &parsed); err != nil {
		return nil, err
	}
	path := parsed.Result
	if operation == "discover" {
		if len(parsed.Scopes) != 1 {
			return nil, errors.New("the UI fixture must have exactly one scope")
		}
		path = parsed.Scopes[0].Inventory
	}
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return nil, err
	}
	return reindent(content)
}

func reindent(content []byte) ([]byte, error) {
	var buffer bytes.Buffer
	if err := json.Indent(&buffer, bytes.TrimSpace(content), "", "  "); err != nil {
		return nil, err
	}
	return append(buffer.Bytes(), '\n'), nil
}

// uiAdapterRole answers one UI adapter request: an inventory of members.json
// for discovery, and for a capture deterministic media, every capture
// matched except the dark payment render, which mismatches.
func uiAdapterRole(arguments []string) int {
	index := slices.Index(arguments, "--request")
	if index < 0 || index+1 >= len(arguments) || os.Getenv("STELE_UI_REQUEST") != arguments[index+1] {
		_, _ = fmt.Fprintln(os.Stderr, "expected --request <path> and the same STELE_UI_REQUEST")
		return 2
	}
	var request stele.UiAdapterRequestV1
	err := readJSON(arguments[index+1], &request)
	if err == nil && request.Operation == "discover" {
		err = discover(request)
	} else if err == nil {
		err = capture(request)
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 2
	}
	return 0
}

func discover(request stele.UiAdapterRequestV1) error {
	var members []json.RawMessage
	if err := readJSON(filepath.Join(os.Getenv(fixtureVariable), "members.json"), &members); err != nil {
		return err
	}
	for _, scope := range request.Scopes {
		inventory := map[string]any{
			"schemaVersion": 1, "scope": scope.ID, "provider": scope.Design.Provider, "providerVersion": "1.0.0",
			"revision": "fixture-1", "members": members,
		}
		if err := writeFile(scope.Inventory, canonicalJSON(inventory)); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(path string, content []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}

// media writes one file and returns its media reference.
func media(path string, content []byte, mediaType string, extra map[string]any) (map[string]any, error) {
	if err := writeFile(path, content); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(content)
	reference := map[string]any{
		"ref": path, "digest": "sha256:" + hex.EncodeToString(sum[:]), "mediaType": mediaType, "bytes": len(content),
	}
	maps.Copy(reference, extra)
	return reference, nil
}

// fixturePNG is a valid 4 by 8 PNG of one gray level.
func fixturePNG(gray byte) []byte {
	chunk := func(kind string, data []byte) []byte {
		out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
		out = append(append(out, kind...), data...)
		return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(append([]byte(kind), data...)))
	}
	header := binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, 4), 8)
	header = append(header, 8, 0, 0, 0, 0)
	raw := bytes.Repeat(append([]byte{0}, bytes.Repeat([]byte{gray}, 4)...), 8)
	// An uncompressed deflate stream: one stored block.
	stored := append([]byte{0x78, 0x01, 0x01}, byte(len(raw)), byte(len(raw)>>8), ^byte(len(raw)), ^byte(len(raw)>>8))
	stored = append(stored, raw...)
	stored = binary.BigEndian.AppendUint32(stored, adler32(raw))
	png := []byte("\x89PNG\r\n\x1a\n")
	png = append(png, chunk("IHDR", header)...)
	png = append(png, chunk("IDAT", stored)...)
	return append(png, chunk("IEND", nil)...)
}

func adler32(data []byte) uint32 {
	a, b := uint32(1), uint32(0)
	for _, value := range data {
		a = (a + uint32(value)) % 65521
		b = (b + a) % 65521
	}
	return b<<16 | a
}

func capture(request stele.UiAdapterRequestV1) error {
	captures := make([]map[string]any, 0, len(request.Captures))
	for _, item := range request.Captures {
		entry, err := captureEntry(request, item)
		if err != nil {
			return err
		}
		captures = append(captures, entry)
	}
	return writeFile(request.Result, canonicalJSON(map[string]any{
		"schemaVersion": 1, "provider": "fixture", "providerVersion": "1.0.0", "captures": captures,
	}))
}

// captureEntry writes the media of one capture and returns its result entry;
// only the dark payment render mismatches.
func captureEntry(request stele.UiAdapterRequestV1, item stele.UiRequestCapture) (map[string]any, error) {
	mismatched := item.Member == "payment" && item.Variant == "dark" && item.Kind == "render"
	environment := map[string]any{"platform": "fixture"}
	for key, value := range map[string]string{
		"theme": item.Environment.Theme, "device": item.Environment.Device, "locale": item.Environment.Locale,
	} {
		if value != "" {
			environment[key] = value
		}
	}
	entry := map[string]any{
		"capture": item.ID, "scope": item.Scope, "member": item.Member,
		"status":          map[bool]string{true: "mismatched", false: "matched"}[mismatched],
		"inventoryDigest": item.InventoryDigest, "designDigest": item.DesignDigest, "inputDigest": item.InputDigest,
		"revision": request.Revision, "environment": environment,
	}
	base := request.OutputDir + "/" + item.ID
	if item.Kind == "recording" {
		recording, err := media(base+".webm", []byte{0x1a, 0x45, 0xdf, 0xa3}, "video/webm",
			map[string]any{"durationMs": 4200})
		entry["recording"] = recording
		return entry, err
	}
	return entry, renderMedia(entry, base, mismatched)
}

// renderMedia writes the expected and actual images of a render, and a diff
// when they mismatch.
func renderMedia(entry map[string]any, base string, mismatched bool) error {
	size := map[string]any{"width": 4, "height": 8}
	actualGray := byte(240)
	if mismatched {
		actualGray = 200
	}
	var err error
	if entry["expected"], err = media(base+".expected.png", fixturePNG(240), "image/png", size); err != nil {
		return err
	}
	if entry["actual"], err = media(base+".actual.png", fixturePNG(actualGray), "image/png", size); err != nil {
		return err
	}
	if mismatched {
		diff := map[string]any{"width": 4, "height": 8, "metric": "pixel-ratio", "value": "1.0000"}
		entry["diff"], err = media(base+".diff.png", fixturePNG(0), "image/png", diff)
	}
	return err
}
