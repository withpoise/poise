// Command reviewfixtures regenerates the canonical ReviewSnapshotV1,
// ProjectSnapshotV1, and ProjectAppMapV1 fixtures from their committed
// fixture projects with the real composers, or checks that the committed
// snapshots are current.
//
//	go run ./tools/reviewfixtures                    # write fixtures/{review,project}-snapshot/v1/*.json, app-map/v1
//	go run ./tools/reviewfixtures --check            # fail when a committed snapshot differs
//	go run ./tools/reviewfixtures --materialize DIR  # prepare the first fixture project in DIR
//	go run ./tools/reviewfixtures --materialize DIR --project checkout-ui
//	go run ./tools/reviewfixtures --materialize DIR --project bookshop
//	go run ./tools/reviewfixtures --materialize DIR --project ride-hail
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jensvansteen/stele/internal/stele"
)

const (
	fixtureDirectory        = "fixtures/review-snapshot/v1"
	projectFixtureDirectory = "fixtures/project-snapshot/v1"
)

// commitScript is the fixed identity, date, and message of a fixture commit.
type commitScript struct {
	Author  string `json:"author"`
	Date    string `json:"date"`
	Message string `json:"message"`
}

// errUnknownProject reports a --project name no fixture.json lists.
var errUnknownProject = errors.New("unknown fixture project")

// corpus is fixture.json: one script per fixture project.
type corpus struct {
	Projects []script `json:"projects"`
}

// script is one fixture project: the project to copy and the approvals, joint
// decisions, edits, runs, UI commands, decisions, and snapshots the generator
// applies and composes, in order.
type script struct {
	Project string       `json:"project"`
	Change  string       `json:"change"`
	Commit  commitScript `json:"commit"`
	Approve struct {
		Approver    string   `json:"approver"`
		Date        string   `json:"date"`
		EvidenceIDs []string `json:"evidenceIds"`
	} `json:"approve"`
	// Statements are joint decisions about whole requirements, each recorded
	// through the decision service at the statement digests then current.
	Statements []struct {
		Approver string `json:"approver"`
		Date     string `json:"date"`
		Decide   []struct {
			RequirementID string `json:"requirementId"`
			Outcome       string `json:"outcome"`
			Reason        string `json:"reason"`
		} `json:"decide"`
	} `json:"statements"`
	// Edits replace text in a project file after the decisions, so a
	// snapshot can show what changed since a decision.
	Edits []struct {
		Path    string `json:"path"`
		Find    string `json:"find"`
		Replace string `json:"replace"`
	} `json:"edits"`
	Runs []struct {
		Path          string `json:"path"`
		Selector      string `json:"selector"`
		Outcome       string `json:"outcome"`
		SourceChanged bool   `json:"sourceChanged"`
	} `json:"runs"`
	// UI lists `stele ui` commands to run after the runs, each with the exit
	// code it must return.
	UI []struct {
		Arguments []string `json:"args"`
		Exit      int      `json:"exit"`
	} `json:"ui"`
	Decisions []struct {
		Phase     string                `json:"phase"`
		Selection stele.ReviewSelection `json:"selection"`
		Reviewer  string                `json:"reviewer"`
		Date      string                `json:"date"`
		Decision  string                `json:"decision"`
		Note      string                `json:"note"`
	} `json:"decisions"`
	Snapshots []struct {
		File      string                `json:"file"`
		Phase     string                `json:"phase"`
		Selection stele.ReviewSelection `json:"selection"`
	} `json:"snapshots"`
}

func main() {
	unsetGitVariables()
	os.Exit(run(os.Args[1:], ".", os.Stdout, os.Stderr))
}

// unsetGitVariables removes every GIT_ variable from the process. Git exports
// GIT_DIR, GIT_INDEX_FILE, and others to its hooks, pointing at the repository
// being committed to, so Stele's own Git reads of a fixture repository would
// otherwise read that repository instead.
func unsetGitVariables() {
	for _, variable := range os.Environ() {
		if name, _, _ := strings.Cut(variable, "="); strings.HasPrefix(name, "GIT_") {
			_ = os.Unsetenv(name)
		}
	}
}

// withoutGitVariables returns environment without any GIT_ variable.
func withoutGitVariables(environment []string) []string {
	kept := make([]string, 0, len(environment))
	for _, variable := range environment {
		if name, _, _ := strings.Cut(variable, "="); !strings.HasPrefix(name, "GIT_") {
			kept = append(kept, variable)
		}
	}
	return kept
}

func run(arguments []string, repository string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("reviewfixtures", flag.ContinueOnError)
	flags.SetOutput(stderr)
	check := flags.Bool("check", false, "fail when a committed snapshot is not current")
	materialized := flags.String("materialize", "", "prepare a fixture project in this new directory")
	project := flags.String("project", "", "the fixture project to prepare, by name; the first by default")
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	if *materialized != "" {
		if err := materializeAny(repository, *project, *materialized); err != nil {
			_, _ = fmt.Fprintf(stderr, "reviewfixtures: %v\n", err)
			return 2
		}
		_, _ = fmt.Fprintf(stdout, "prepared %s\n", *materialized)
		return 0
	}
	stale := 0
	for _, fixtures := range fixtureCorpora {
		count, err := writeCorpus(repository, fixtures, *check, stdout, stderr)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "reviewfixtures: %v\n", err)
			return 2
		}
		stale += count
	}
	if stale > 0 {
		return 1
	}
	return 0
}

// writeCorpus generates one corpus and writes its snapshots, or with check
// reports each committed snapshot that is not current and returns their
// number.
func writeCorpus(repository string, fixtures fixtureCorpus, check bool, stdout, stderr io.Writer) (int, error) {
	directory := filepath.Join(repository, filepath.FromSlash(fixtures.directory))
	snapshots, err := fixtures.generate(directory)
	if err != nil {
		return 0, err
	}
	stale := 0
	for _, name := range sortedNames(snapshots) {
		path := filepath.Join(directory, name)
		published := filepath.ToSlash(filepath.Join(fixtures.directory, name))
		if check {
			committed, readErr := os.ReadFile(path)
			if readErr != nil || !bytes.Equal(committed, snapshots[name]) {
				_, _ = fmt.Fprintf(stderr, "reviewfixtures: %s is not current; run go run ./tools/reviewfixtures\n",
					published)
				stale++
			}
			continue
		}
		if err := os.WriteFile(path, snapshots[name], 0o644); err != nil {
			return 0, err
		}
		_, _ = fmt.Fprintf(stdout, "wrote %s\n", published)
	}
	return stale, nil
}

// fixtureCorpus is one fixture directory and how its snapshots are generated.
type fixtureCorpus struct {
	directory string
	generate  func(directory string) (map[string][]byte, error)
}

var fixtureCorpora = []fixtureCorpus{
	{directory: fixtureDirectory, generate: generate},
	{directory: projectFixtureDirectory, generate: generateProjectSnapshots},
	{directory: appMapFixtureDirectory, generate: generateAppMaps},
}

// materializeAny prepares a named project of the review corpus, or else of
// the project corpus, or else of the app map corpus; without a name, the
// first review fixture project.
func materializeAny(repository, name, root string) error {
	_, err := materialize(filepath.Join(repository, filepath.FromSlash(fixtureDirectory)), name, root)
	if err == nil || name == "" {
		return err
	}
	if _, projectErr := materializeProjectSnapshot(
		filepath.Join(repository, filepath.FromSlash(projectFixtureDirectory)), name, root,
	); projectErr == nil || !errors.Is(projectErr, errUnknownProject) {
		return projectErr
	}
	if mapErr := materializeAppMap(
		filepath.Join(repository, filepath.FromSlash(appMapFixtureDirectory)), name, root,
	); mapErr == nil || !errors.Is(mapErr, errUnknownProject) {
		return mapErr
	}
	return err
}

func sortedNames(snapshots map[string][]byte) []string {
	return slices.Sorted(maps.Keys(snapshots))
}

// generate prepares every fixture project in a temporary directory and
// composes its scripted snapshots with the real composer.
func generate(directory string) (map[string][]byte, error) {
	fixtures, err := readCorpus(directory)
	if err != nil {
		return nil, err
	}
	snapshots := make(map[string][]byte)
	for _, fixture := range fixtures.Projects {
		if err := generateProject(directory, fixture, snapshots); err != nil {
			return nil, err
		}
	}
	return snapshots, nil
}

func generateProject(directory string, fixture script, snapshots map[string][]byte) error {
	root, err := os.MkdirTemp("", "stele-review-fixture-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(root) }()
	if err := prepare(directory, fixture, root); err != nil {
		return err
	}
	scope := stele.ReviewScope{Kind: "change", ID: fixture.Change}
	for _, wanted := range fixture.Snapshots {
		snapshot, err := stele.ComposeReviewSnapshot(root, stele.ReviewRequest{
			Phase: wanted.Phase, Scope: scope, Selection: wanted.Selection,
		})
		if err != nil {
			return err
		}
		if snapshots[wanted.File], err = stele.CanonicalReviewJSON(snapshot); err != nil {
			return err
		}
	}
	return nil
}

// readCorpus reads fixture.json.
func readCorpus(directory string) (corpus, error) {
	var fixtures corpus
	content, err := os.ReadFile(filepath.Join(directory, "fixture.json"))
	if err != nil {
		return fixtures, err
	}
	if err := json.Unmarshal(content, &fixtures); err != nil {
		return fixtures, fmt.Errorf("invalid fixture.json: %w", err)
	}
	return fixtures, nil
}

// materialize prepares one fixture project, named by the base name of its
// directory or the first without a name, in root.
func materialize(directory, name, root string) (script, error) {
	fixtures, err := readCorpus(directory)
	if err != nil {
		return script{}, err
	}
	for _, fixture := range fixtures.Projects {
		if name == "" || path.Base(fixture.Project) == name {
			return fixture, prepare(directory, fixture, root)
		}
	}
	return script{}, fmt.Errorf("fixture.json has no project %q: %w", name, errUnknownProject)
}

// prepare copies a fixture project into root as a fresh repository with one
// deterministic commit, then applies the scripted approvals, runs, UI
// commands, and decisions through Stele's own services.
func prepare(directory string, fixture script, root string) error {
	if err := copyTree(filepath.Join(directory, filepath.FromSlash(fixture.Project)), root); err != nil {
		return err
	}
	revision, err := commit(root, fixture.Commit)
	if err != nil {
		return err
	}
	scope := stele.ReviewScope{Kind: "change", ID: fixture.Change}
	if err := approve(root, scope, fixture); err != nil {
		return err
	}
	if err := decideStatements(root, scope, fixture); err != nil {
		return err
	}
	if err := applyEdits(root, fixture); err != nil {
		return err
	}
	if err := writeRuns(root, revision, fixture); err != nil {
		return err
	}
	if err := runUI(root, fixture); err != nil {
		return err
	}
	for _, decision := range fixture.Decisions {
		review := stele.ReviewRequest{Phase: decision.Phase, Scope: scope, Selection: decision.Selection}
		current, err := stele.ComposeReviewSnapshot(root, review)
		if err != nil {
			return err
		}
		if _, err := stele.RecordReviewDecision(stele.RecordReviewRequest{
			Root: root, Review: review, Reviewer: decision.Reviewer, Decision: decision.Decision,
			Note: decision.Note, ExpectedDigest: current.Digest, Date: decision.Date,
		}); err != nil {
			return err
		}
	}
	return nil
}

// runUI runs the scripted `stele ui` commands, such as a capture through the
// project's adapter and a later discovery, and requires each exit code.
func runUI(root string, fixture script) error {
	for _, command := range fixture.UI {
		var output bytes.Buffer
		arguments := append(append([]string{"ui"}, command.Arguments...), "--change", fixture.Change, "--root", root)
		if code := stele.Run(arguments, &output, &output); code != command.Exit {
			return fmt.Errorf("stele %s exited with %d, not %d:\n%s",
				strings.Join(arguments[:len(command.Arguments)+1], " "), code, command.Exit, output.String())
		}
	}
	return nil
}

func copyTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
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

// commit records the copied project in one commit whose identity, date, and
// content are fixed, so its revision is the same on every machine. Git runs
// without any inherited GIT_ variable and pinned to root's own repository, so
// it can never write to a repository that a Git hook's environment names.
func commit(root string, fixture commitScript) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	name, email, _ := strings.Cut(strings.TrimSuffix(fixture.Author, ">"), " <")
	environment := append(withoutGitVariables(os.Environ()),
		"GIT_DIR="+filepath.Join(root, ".git"), "GIT_WORK_TREE="+root,
		"GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL="+email, "GIT_AUTHOR_DATE="+fixture.Date,
		"GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email, "GIT_COMMITTER_DATE="+fixture.Date,
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	)
	for _, arguments := range [][]string{
		{"init", "--quiet", "--object-format=sha1"},
		{"add", "--all"},
		{"commit", "--quiet", "--no-verify", "--message", fixture.Message},
		{"branch", "--move", "main"},
		{"update-ref", "refs/remotes/origin/main", "refs/heads/main"},
		{"symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main"},
		{"switch", "--quiet", "--create", "fixture-change"},
	} {
		command := exec.CommandContext(context.Background(), "git", arguments...)
		command.Dir, command.Env = root, environment
		if output, err := command.CombinedOutput(); err != nil {
			return "", fmt.Errorf("git %s: %w\n%s", strings.Join(arguments, " "), err, output)
		}
	}
	command := exec.CommandContext(context.Background(), "git", "rev-parse", "HEAD")
	command.Dir, command.Env = root, environment
	output, err := command.Output()
	return strings.TrimSpace(string(output)), err
}

func approve(root string, scope stele.ReviewScope, fixture script) error {
	if len(fixture.Approve.EvidenceIDs) == 0 {
		return nil
	}
	review := stele.ReviewRequest{Scope: scope}
	current, err := stele.ComposeReviewSnapshot(root, review)
	if err != nil {
		return err
	}
	_, err = stele.ApprovePlanEntries(stele.PlanApprovalRequest{
		Root: root, Review: review, EvidenceIDs: fixture.Approve.EvidenceIDs, Approver: fixture.Approve.Approver,
		Date: fixture.Approve.Date, Via: "ui", ExpectedDigest: current.Digest,
	})
	return err
}

// decideStatements records the scripted joint decisions, each at the review
// digest and statement digests the plan review shows at that moment.
func decideStatements(root string, scope stele.ReviewScope, fixture script) error {
	for _, scripted := range fixture.Statements {
		review := stele.ReviewRequest{Phase: "plan", Scope: scope}
		current, err := stele.ComposeReviewSnapshot(root, review)
		if err != nil {
			return err
		}
		digests := map[string]string{}
		for _, requirement := range current.Plan.Requirements {
			if requirement.Statement != nil {
				digests[requirement.ID] = requirement.Statement.Digest
			}
		}
		statements := make([]stele.StatementDecision, 0, len(scripted.Decide))
		for _, decided := range scripted.Decide {
			statements = append(statements, stele.StatementDecision{
				RequirementID: decided.RequirementID, Outcome: decided.Outcome,
				StatementDigest: digests[decided.RequirementID], Reason: decided.Reason,
			})
		}
		if _, err := stele.ApprovePlanEntries(stele.PlanApprovalRequest{
			Root: root, Review: review, Approver: scripted.Approver, Date: scripted.Date, Via: "ui",
			ExpectedDigest: current.Digest, Statements: statements,
		}); err != nil {
			return err
		}
	}
	return nil
}

// applyEdits replaces the scripted text in project files; text that is not
// found is an error, so a stale script never passes silently.
func applyEdits(root string, fixture script) error {
	for _, edit := range fixture.Edits {
		path := filepath.Join(root, filepath.FromSlash(edit.Path))
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(content, []byte(edit.Find)) {
			return fmt.Errorf("edit of %s: %q is not in the file", edit.Path, edit.Find)
		}
		content = bytes.Replace(content, []byte(edit.Find), []byte(edit.Replace), 1)
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// writeRuns stores the scripted test runs as the evidence of one run at the
// committed revision with the current inputs. A run marked sourceChanged then
// has its test source edited, so the snapshot reports that the source changed
// since the run.
func writeRuns(root, revision string, fixture script) error {
	if len(fixture.Runs) == 0 {
		return nil
	}
	evidence := stele.Evidence{
		Runner: "stele-go/exact-scenario", TestedRevision: revision,
		Outcome: "failed", Scenarios: []stele.ScenarioOutcome{}, Executions: []stele.TestExecution{},
	}
	changed := make([]string, 0)
	for _, scripted := range fixture.Runs {
		selector := scripted.Selector
		evidence.Executions = append(evidence.Executions, stele.TestExecution{
			Path: scripted.Path, Selector: &selector, ScenarioIDs: []string{}, Outcome: scripted.Outcome,
		})
		if scripted.SourceChanged {
			changed = append(changed, scripted.Path)
		}
	}
	if err := stele.RecordCurrentInputs(root, &evidence); err != nil {
		return err
	}
	content, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(root, "artifacts", "test-results.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, append(content, '\n'), 0o644); err != nil {
		return err
	}
	for _, source := range changed {
		file, err := os.OpenFile(filepath.Join(root, filepath.FromSlash(source)), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		_, err = file.WriteString("// edited after the recorded run\n")
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	return nil
}
