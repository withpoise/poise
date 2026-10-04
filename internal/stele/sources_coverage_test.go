package stele

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitLocatorsAndLines(t *testing.T) {
	for locator, problem := range map[string]string{
		"#L1": "relative to the repository root", "/etc/passwd": "relative to the repository root",
		"a#L0": "line range", "a#L3-L2": "ends before", "a//b": "segment", "%zz": "percent-encoded",
	} {
		if _, got := parseGitLocator(locator); !strings.Contains(got, problem) {
			t.Errorf("%s: problem = %q, want %q", locator, got, problem)
		}
	}
	for locator, want := range map[string][2]string{
		"docs/a%20b.md": {"docs/a b.md", ""}, "a.md#L2": {"a.md:2", "#L2"}, "a.md#L2-L4": {"a.md:2-4", "#L2-L4"},
	} {
		parsed, problem := parseGitLocator(locator)
		if problem != "" || parsed.title() != want[0] || parsed.lines() != want[1] {
			t.Errorf("%s: %q %q %q", locator, parsed.title(), parsed.lines(), problem)
		}
	}
}

func TestGitFailuresAreReported(t *testing.T) {
	remote, revision := gitSourceRepository(t, map[string]string{"a.md": "a\n"})
	source := sourceConfig{Name: "docs", Adapter: sourceAdapterGit, Repository: "file://" + remote, Revision: revision}
	root := fixtureRoot(t)
	cache := gitRepositoryPath(root, source)
	if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(cache, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := fetchGitSource(root, source, revision); err == nil {
		t.Fatal("initializing a cache that cannot be written must fail")
	}
	if err := os.Chmod(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := fetchGitSource(root, source, revision); err != nil {
		t.Fatal(err)
	}
	original := runGit
	t.Cleanup(func() { runGit = original })
	for _, failing := range []string{"ls-tree", "cat-file blob"} {
		runGit = func(directory string, arguments ...string) ([]byte, error) {
			if strings.HasPrefix(strings.Join(arguments, " "), failing) {
				return nil, errors.New("git failed")
			}
			return original(directory, arguments...)
		}
		if _, _, err := resolveGitText(root, source, gitLocator{path: "a.md"}, revision); err == nil {
			t.Errorf("a failing git %s must be reported", failing)
		}
		if _, _, err := resolveGitSource(root, source, "a.md"); err == nil {
			t.Errorf("resolve must report a failing git %s", failing)
		}
		check := checkGitEntry(root, source, SourceLockEntry{Locator: "a.md", Version: revision})
		if !check.unavailable {
			t.Errorf("a failing git %s must leave the entry unchecked: %#v", failing, check)
		}
	}
	runGit = original
	if check := checkGitEntry(root, source, SourceLockEntry{Locator: "../a.md", Version: revision}); check.problem ==
		"" {
		t.Fatal("a malformed locator must be a problem")
	}
	directoryEntry, _, _ := resolveGitText(root, source, gitLocator{path: "missing"}, revision)
	if directoryEntry != "" {
		t.Fatal("a missing path has no text")
	}
}

func TestResolveReportsACacheThatCannotBeFetched(t *testing.T) {
	remote, _ := gitSourceRepository(t, map[string]string{"a.md": "a\n"})
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{"docs": map[string]any{
		"adapter": "git", "repository": "file://" + remote, "revision": sourceTestRevision,
	}}, "")
	writeFixture(t, root, "openspec/changes/hold/proposal.md", sourceProposal("- Source: docs a.md docs:a.md"))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
	lock := SourceLock{SchemaVersion: 1, Entries: []SourceLockEntry{lockEntryOf(sourceConfig{Name: "docs"}, "a.md",
		gitSourceAdapter, resolvedContent{Title: "a.md", Version: sourceTestRevision, Text: "a\n"})}}
	if err := writeSourceLock(root, lock); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := runSources(t, "", "resolve", "--root", root, "--json")
	if result := sourceResultJSON(t, stdout); code != 1 || len(result.Unresolved) != 1 ||
		result.Unresolved[0].Locator != "a.md" {
		t.Fatalf("resolve = %d, %#v", code, result)
	}
}

func TestRefreshReportsOtherAdapterErrors(t *testing.T) {
	root := commandSourceProject(t, []string{"stub"}, "alpha")
	fakeResolve(t, `{"protocolVersion":1,"adapter":{"name":"stele-source-stub","version":"0.1.0"},"results":[`+
		`{"locator":"alpha","title":"A","text":"a"}]}`)
	if code, _, _ := runSources(t, "", "resolve", "--root", root); code != 0 {
		t.Fatal("resolve failed")
	}
	fakeResolve(t, `{"protocolVersion":1,"adapter":{"name":"stele-source-stub","version":"0.1.0"},"results":[`+
		`{"locator":"alpha","error":{"code":"forbidden","message":"no access"}}]}`)
	code, stdout, _ := runSources(t, "", "refresh", "--root", root, "--json")
	if result := sourceResultJSON(t, stdout); code != 1 || len(result.Unresolved) != 1 ||
		!strings.Contains(result.Unresolved[0].Problem, "forbidden") {
		t.Fatalf("refresh = %d, %#v", code, result)
	}
	if code, stdout, _ := runSources(t, "", "refresh", "--root", root); code != 1 ||
		!strings.Contains(stdout, "not resolved: docs alpha: forbidden") {
		t.Fatalf("refresh = %d, %q", code, stdout)
	}
}

func TestSourcesCommandNeedsASubcommandAndADirectory(t *testing.T) {
	if code, _, stderr := runSources(t, ""); code != 2 || !strings.Contains(stderr, "usage") {
		t.Fatalf("sources = %d, %q", code, stderr)
	}
	original := currentWorkingDirectory
	t.Cleanup(func() { currentWorkingDirectory = original })
	currentWorkingDirectory = func() (string, error) { return "", errors.New("no directory") }
	if code, _, stderr := runSources(t, "", "resolve"); code != 2 || !strings.Contains(stderr, "no directory") {
		t.Fatalf("sources resolve = %d, %q", code, stderr)
	}
}

func TestLineageSkipsWhatItCannotRead(t *testing.T) {
	root := lineageProject(t)
	delta := filepath.Join(root, "openspec/changes/archive/2026-09-10-hold-extension/specs/holds/spec.md")
	if err := os.Chmod(delta, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(delta, 0o644) })
	writeFixture(t, root, "openspec/changes/archive/2026-09-20-long/specs/holds/spec.md",
		"## MODIFIED Requirements\n\n"+strings.Repeat("x", 70000)+"\n")
	writeFixture(t, root, "openspec/changes/d/specs/holds/spec.md", "## RENAMED Requirements\n\n"+
		"- FROM: `### Requirement: Hold books`\n- TO: `### Requirement: Hold books weekly`\n")
	writeFixture(t, root, "openspec/changes/e/specs/holds/spec.md", "## MODIFIED Requirements\n")
	active := filepath.Join(root, "openspec/changes/e/specs/holds/spec.md")
	if err := os.Chmod(active, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(active, 0o644) })
	history := loadProvenance(root, verificationScope{currentSpecs: true}, loadSourceView(verificationScope{}, root))
	if got := lineageSummary(history.lineage[lineageRequirement]); got != "book-holds added" {
		t.Fatalf("lineage = %q", got)
	}
	if pending := history.pending[lineageRequirement]; len(pending) != 1 || pending[0].Kind != "renamed" {
		t.Fatalf("pending = %#v", pending)
	}
	current := filepath.Join(root, "openspec/specs/holds/spec.md")
	if err := os.Chmod(current, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(current, 0o644) })
	view := loadSourceView(verificationScope{}, root)
	if history := loadProvenance(root, verificationScope{currentSpecs: true}, view); len(history.pending) != 0 {
		t.Fatalf("pending without current specifications = %#v", history.pending)
	}
}

func TestLineageFollowsARenameWithItsModification(t *testing.T) {
	root := fixtureRoot(t)
	s1 := lineageScenario(lineageS1, "Hold on reservation", "the book is held")
	archiveChange(t, root, "2026-09-01-a", "linear ENG-1", "## ADDED Requirements\n\n"+
		lineageRequirementBlock("Hold books", "The system SHALL hold books.", s1))
	archiveChange(t, root, "2026-09-02-b", "linear ENG-2", "## RENAMED Requirements\n\n"+
		"- FROM: `### Requirement: Hold books`\n- TO: `### Requirement: Hold books weekly`\n\n"+
		"## MODIFIED Requirements\n\n"+
		lineageRequirementBlock("Hold books weekly", "The system SHALL hold books for a week.", s1))
	currentHolds(t, root, lineageRequirementBlock("Hold books weekly", "The system SHALL hold books for a week.",
		s1))
	history := loadProvenance(root, verificationScope{currentSpecs: true}, loadSourceView(verificationScope{}, root))
	if got := lineageSummary(history.lineage[lineageRequirement]); got != "a added, b modified from Hold books" {
		t.Fatalf("lineage = %q", got)
	}
}

func TestProjectAttentionKeepsTheDriftOfAnActiveChange(t *testing.T) {
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{"notion": map[string]any{"adapter": "recorded"}}, "")
	writeFixture(t, root, "openspec/changes/hold/proposal.md", sourceProposal("- Source: notion prd notion:prd"))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
	drifted(t, root, writeLock(t, root, map[string]string{"notion prd": "PRD"}), "prd")
	snapshot := mustProject(t, root, ProjectRequest{})
	found := false
	for _, item := range snapshot.Attention {
		found = found || (item.Code == "source-drift" && item.Scope.ID == "hold" && item.Target.Kind == "change")
	}
	if !found {
		t.Fatalf("attention = %#v", snapshot.Attention)
	}
}

func TestSourceConformanceChecksDescribeAndResolveCases(t *testing.T) {
	fixtures := canonicalSourceFixtures(t)
	original := runSourceAdapter
	t.Cleanup(func() { runSourceAdapter = original })
	run := 0
	fakeSourceAdapter(t, func(request map[string]any) (languageExchange, error) {
		run++
		switch {
		case run == 1:
			return languageExchange{stdout: []byte(sourceStubDescription)}, nil
		case request["operation"] == "describe":
			return languageExchange{stdout: []byte(`{}`)}, nil
		case request["operation"] == "resolve":
			return languageExchange{stdout: []byte(`{"protocolVersion":1}`)}, nil
		}
		return languageExchange{exitCode: 2}, nil
	})
	code, stdout, _ := runSourceConformanceCommand(t, "--fixtures", fixtures, "--", "stub")
	if code != 1 || !strings.Contains(stdout, "✗ protocol/describe") || !strings.Contains(stdout,
		"✗ protocol/resolve-nothing") {
		t.Fatalf("conformance = %d, %q", code, stdout)
	}
}
