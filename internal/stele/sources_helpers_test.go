package stele

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	// sourceStubModeVariable makes the test binary a source adapter; see
	// runSourceStub.
	sourceStubModeVariable = "STELE_TEST_SOURCE_ADAPTER"
	// sourceStubTextsVariable holds a JSON object from locator to text; a
	// text "!not-found" answers that locator with a not-found error.
	sourceStubTextsVariable = "STELE_TEST_SOURCE_TEXTS"
	// sourceStubLogVariable names a file each request is appended to.
	sourceStubLogVariable = "STELE_TEST_SOURCE_LOG"
)

// sourceStubDescription is the stub adapter's describe response.
const sourceStubDescription = `{"protocolVersion":1,"adapter":{"name":"stele-source-stub","version":"0.1.0"},` +
	`"protocolVersions":[1],"locator":{"description":"a page ID","example":"3f2a9c"}}`

// runSourceStub answers one request like a source adapter. Modes:
//
//   - replay resolves each locator to the text the texts variable gives it,
//     titled "Page <locator>" with a URL and a version;
//   - rename titles every result in title case;
//   - fail-describe exits with code 1 on the describe request.
//
// It refuses a request that is not valid with exit code 2.
func runSourceStub(mode string, stdin io.Reader, stdout, stderr io.Writer) int {
	input, _ := io.ReadAll(stdin)
	if log := os.Getenv(sourceStubLogVariable); log != "" {
		file, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		_, _ = file.Write(append(input, '\n'))
		_ = file.Close()
	}
	var header struct {
		ProtocolVersion int    `json:"protocolVersion"`
		Operation       string `json:"operation"`
	}
	if json.Unmarshal(input, &header) != nil || header.ProtocolVersion != 1 {
		_, _ = fmt.Fprintln(stderr, "invalid request")
		return 2
	}
	switch {
	case header.Operation == "describe" && mode == "fail-describe":
		_, _ = fmt.Fprintln(stderr, "cannot describe")
		return 1
	case header.Operation == "describe":
		_, _ = fmt.Fprint(stdout, sourceStubDescription)
		return 0
	case header.Operation != "resolve":
		_, _ = fmt.Fprintln(stderr, "unknown operation")
		return 2
	}
	var request SourceResolveRequest
	if decodeStrict(input, &request) != nil {
		_, _ = fmt.Fprintln(stderr, "invalid resolve request")
		return 2
	}
	texts := map[string]string{}
	_ = json.Unmarshal([]byte(os.Getenv(sourceStubTextsVariable)), &texts)
	results := make([]SourceResolveResult, 0, len(request.Locators))
	for _, locator := range request.Locators {
		text, known := texts[locator]
		if !known || text == "!not-found" {
			results = append(results, SourceResolveResult{
				Locator: locator, Error: &SourceResultError{Code: "not-found", Message: "no page " + locator},
			})
			continue
		}
		title := "Page " + locator
		if mode == "rename" {
			title = strings.ToUpper(title[:1]) + strings.ToUpper(title[1:2]) + title[2:]
		}
		results = append(results, SourceResolveResult{
			Locator: locator, Title: title, Text: &text, URL: "https://docs.example.com/" + locator,
			Version: "v-" + locator,
		})
	}
	encoded, _ := json.Marshal(SourceResolveResponse{
		ProtocolVersion: 1, Adapter: SourceAdapterIdentity{Name: "stele-source-stub", Version: "0.1.0"},
		Results: results,
	})
	_, _ = stdout.Write(encoded)
	return 0
}

// useSourceStub makes the test binary the adapter of command sources for
// this test, with texts and a request log, and returns its command.
func useSourceStub(t *testing.T, mode string, texts map[string]string) ([]string, string) {
	t.Helper()
	encoded, _ := json.Marshal(texts)
	log := t.TempDir() + "/requests.log"
	t.Setenv(sourceStubModeVariable, mode)
	t.Setenv(sourceStubTextsVariable, string(encoded))
	t.Setenv(sourceStubLogVariable, log)
	return []string{os.Args[0]}, log
}

// stubRequests reads the requests the stub adapter received.
func stubRequests(t *testing.T, log string) []map[string]any {
	t.Helper()
	content, err := os.ReadFile(log)
	if err != nil {
		return nil
	}
	requests := make([]map[string]any, 0)
	for line := range strings.SplitSeq(strings.TrimSpace(string(content)), "\n") {
		var request map[string]any
		if err := json.Unmarshal([]byte(line), &request); err != nil {
			t.Fatalf("request %q: %v", line, err)
		}
		requests = append(requests, request)
	}
	return requests
}

// fakeSourceAdapter replaces the adapter process with answer, which gets each
// request.
func fakeSourceAdapter(t *testing.T, answer func(request map[string]any) (languageExchange, error)) {
	t.Helper()
	original := runSourceAdapter
	t.Cleanup(func() { runSourceAdapter = original })
	runSourceAdapter = func(_ string, _ []string, input []byte, _ time.Duration) (languageExchange, error) {
		var request map[string]any
		_ = json.Unmarshal(input, &request)
		return answer(request)
	}
}

// fixedSourceClock fixes the time Stele records resolutions at.
func fixedSourceClock(t *testing.T, value string) {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	original := sourceClock
	t.Cleanup(func() { sourceClock = original })
	sourceClock = func() time.Time { return parsed }
}

// sourceConfigJSON writes a stele.config.json with sources.
func sourceConfigJSON(t *testing.T, root string, sources map[string]any, extra string) {
	t.Helper()
	encoded, err := json.Marshal(sources)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","sources":`+
		string(encoded)+extra+"}\n")
}

// gitSourceRepository creates a Git repository with files and returns its
// directory and commit.
func gitSourceRepository(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	directory := t.TempDir()
	fixtureGit(t, directory, "init", "--quiet")
	return directory, commitSourceFiles(t, directory, files)
}

// commitSourceFiles writes and commits files and returns the commit.
func commitSourceFiles(t *testing.T, directory string, files map[string]string) string {
	t.Helper()
	paths := make([]string, 0, len(files))
	for path, content := range files {
		writeFixture(t, directory, path, content)
		paths = append(paths, path)
	}
	slices.Sort(paths)
	fixtureGit(t, directory, append([]string{"add", "--"}, paths...)...)
	fixtureGit(t, directory, "commit", "--quiet", "--no-gpg-sign", "-m", "commit")
	return strings.TrimSpace(fixtureGit(t, directory, "rev-parse", "HEAD"))
}

// runSources runs `stele sources` with arguments and standard input.
func runSources(t *testing.T, input string, arguments ...string) (int, string, string) {
	t.Helper()
	original := standardInput
	t.Cleanup(func() { standardInput = original })
	standardInput = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"sources"}, arguments...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// sourceResultJSON decodes a sources command's JSON result.
func sourceResultJSON(t *testing.T, stdout string) SourceCommandResult {
	t.Helper()
	var result SourceCommandResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("result %q: %v", stdout, err)
	}
	return result
}

// readLock reads a project's lock.
func readLock(t *testing.T, root string) SourceLock {
	t.Helper()
	lock, err := readSourceLock(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

// lockEntry finds a lock entry.
func lockEntry(t *testing.T, lock SourceLock, source, locator string) SourceLockEntry {
	t.Helper()
	entry, found := lock.entry(source + "\x00" + locator)
	if !found {
		t.Fatalf("no lock entry for %s %s in %#v", source, locator, lock.Entries)
	}
	return entry
}

// codes lists the codes of diagnostics with a prefix, in order.
func codes(diagnostics []Diagnostic, prefix string) []string {
	found := make([]string, 0)
	for _, item := range diagnostics {
		if strings.HasPrefix(item.Code, prefix) {
			found = append(found, item.Code)
		}
	}
	return found
}

// sourceSpecV2 is a version 2 delta spec of one requirement with one
// scenario, with metadata lines below each heading.
func sourceSpecV2(requirementMeta, scenarioMeta []string) string {
	lines := []string{
		"<!-- stele: spec v2 -->", "## ADDED Requirements", "", "### Requirement: Reserve books",
		"<!-- id: req.holds.333333333333 -->",
	}
	lines = append(lines, requirementMeta...)
	lines = append(lines, "The system SHALL reserve books for customers.", "", "#### Scenario: Reserve two books",
		"<!-- id: scn.holds.444444444444 -->")
	lines = append(lines, scenarioMeta...)
	return strings.Join(append(lines, "- **WHEN** two books are reserved", "- **THEN** both are held", ""), "\n")
}

// sourceProposal is a proposal with a Sources section of lines.
func sourceProposal(lines ...string) string {
	return "## Why\n\nCustomers reserve books.\n\n## What Changes\n\n- Reserve books.\n\n## Sources\n\n" +
		strings.Join(lines, "\n") + "\n"
}

// recordedSources is a registry of recorded sources by name.
func recordedSources(names ...string) *sourceRegistry {
	registry := &sourceRegistry{sources: map[string]sourceConfig{}, require: requireSourcesOff}
	for _, name := range names {
		registry.sources[name] = sourceConfig{Name: name, Adapter: sourceAdapterRecorded, Excerpt: true}
	}
	return registry
}

// writeLock writes a lock with an entry recorded from text for each
// "source locator" key.
func writeLock(t *testing.T, root string, texts map[string]string) SourceLock {
	t.Helper()
	lock := SourceLock{SchemaVersion: sourceLockSchemaVersion, Entries: []SourceLockEntry{}}
	keys := slices.Sorted(func(yield func(string) bool) {
		for key := range texts {
			if !yield(key) {
				return
			}
		}
	})
	for _, key := range keys {
		source, locator, _ := strings.Cut(key, " ")
		lock.Entries = append(lock.Entries, lockEntryOf(sourceConfig{Name: source, Excerpt: true}, locator,
			recordedAdapter, resolvedContent{Title: "Title of " + locator, Text: texts[key]}))
	}
	slices.SortFunc(lock.Entries, func(left, right SourceLockEntry) int {
		return strings.Compare(left.key(),
			right.key())
	})
	if err := writeSourceLock(root, lock); err != nil {
		t.Fatal(err)
	}
	return lock
}

// sourceVerification is the outcome of checking a scope's specifications
// with the project's source registry: its diagnostics, whether none of them
// is an error, and the parsed specifications.
type sourceVerification struct {
	Diagnostics []Diagnostic
	Passed      bool
	parsed      ParsedSpecs
}

// verifySourceScope parses a scope with the registry of the project's
// configuration, or none without a configuration.
func verifySourceScope(t *testing.T, root string, scope verificationScope) sourceVerification {
	t.Helper()
	if config, err := readConfig(root); err == nil {
		registry, err := parseSourceRegistry(config.Sources, config.RequireSources)
		if err != nil {
			t.Fatal(err)
		}
		scope.sources = registry
	}
	parsed, err := parseScopeSpecs(root, scope)
	if err != nil {
		t.Fatal(err)
	}
	passed := !slices.ContainsFunc(parsed.Diagnostics, func(item Diagnostic) bool { return item.Severity == "error" })
	return sourceVerification{Diagnostics: parsed.Diagnostics, Passed: passed, parsed: parsed}
}

// diagnosticMessages lists the messages of diagnostics.
func diagnosticMessages(diagnostics []Diagnostic) []string {
	messages := make([]string, 0, len(diagnostics))
	for _, item := range diagnostics {
		messages = append(messages, item.Message)
	}
	return messages
}
