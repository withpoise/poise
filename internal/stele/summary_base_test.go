package stele

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// summaryBaseRepository is a Git repository on branch "feature", forked from
// "main", holding the current specifications and the active changes "broken"
// (no anchors, so it fails), "changed", "example", and "quiet", which pass.
func summaryBaseRepository(t *testing.T) string {
	t.Helper()
	root := allScopesFixture(t)
	annotation := "<!-- stele: spec v1 -->\n"
	writeFixture(t, root, "openspec/specs/demo/spec.md", annotation+`### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa
#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb
`)
	writeFixture(t, root, "openspec/changes/broken/specs/broken/spec.md", annotation+`### Requirement: Broken
Verification-ID: req.broken.111111111111
#### Scenario: Broken
Verification-ID: scn.broken.222222222222
`)
	for _, change := range []struct{ name, capability, requirement, scenario string }{
		{"changed", "alpha", "req.alpha.c1c1c1c1c1c1", "scn.alpha.c2c2c2c2c2c2"},
		{"quiet", "omega", "req.omega.d1d1d1d1d1d1", "scn.omega.d2d2d2d2d2d2"},
	} {
		writeFixture(t, root, "openspec/changes/"+change.name+"/proposal.md", "## Why\n")
		writeFixture(t, root, "openspec/changes/"+change.name+"/specs/"+change.capability+"/spec.md",
			annotation+"### Requirement: "+change.capability+"\nVerification-ID: "+change.requirement+
				"\n#### Scenario: "+change.capability+" works\nVerification-ID: "+change.scenario+"\n")
		writeFixture(t, root, "src/"+change.capability+".mts", "// @implements "+change.requirement+
			"\nexport function "+change.capability+"() { return 1; }\n")
		writeFixture(t, root, "tests/"+change.capability+".test.mts", "import test from \"node:test\";\n"+
			"// @verifies "+change.scenario+"\ntest(\""+change.capability+" works\", () => {});\n")
	}
	if err := os.Remove(filepath.Join(root, "artifacts", "linkage-plan.json")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, ".gitignore", "artifacts/\n*.log\n")
	fixtureGit(t, root, "init", "--quiet", "--initial-branch=main")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "--quiet", "--message", "base")
	fixtureGit(t, root, "switch", "--quiet", "--create", "feature")
	return root
}

// pullRequestRepository is summaryBaseRepository with a pull request that
// commits an edit to change "changed" and edits the file of an
// @implements anchor of change "example" in the working tree.
func pullRequestRepository(t *testing.T) string {
	t.Helper()
	root := summaryBaseRepository(t)
	writeFixture(t, root, "openspec/changes/changed/proposal.md", "## Why\n\nChanged by the pull request.\n")
	fixtureGit(t, root, "commit", "--quiet", "--all", "--message", "change the plan")
	writeFixture(t, root, "src/demo.mts", "// @implements "+"req.demo.aaaaaaaaaaaa\n"+
		"export function value() { return 1; }\n// Touched by the pull request.\n")
	return root
}

// baseSummary reads a summary with the merge base and revision replaced by
// fixed names, so that it can be compared with a golden file.
func baseSummary(t *testing.T, root, relative string) string {
	t.Helper()
	summary := readText(t, filepath.Join(root, relative))
	mergeBase := strings.TrimSpace(fixtureGit(t, root, "rev-parse", "main"))
	head := strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD"))
	return strings.NewReplacer(shortRevision(mergeBase), "MERGEBASE", shortRevision(head), "REVISION").
		Replace(summary)
}

func checkWithBase(t *testing.T, root, summary string, extra ...string) (int, string) {
	t.Helper()
	arguments := append([]string{"check", "--all", "--root", root, "--summary-file", summary}, extra...)
	code, _, stderr := runCommand(t, arguments...)
	return code, stderr
}

// @verifies scn.prsummary.83c423f3f24b.integration
func TestSummaryLeadsWithTheChangeThePullRequestChanges(t *testing.T) {
	root := pullRequestRepository(t)
	recordTests(t)
	if code, stderr := checkWithBase(t, root, "artifacts/summary.md", "--summary-base", "main"); code != 1 {
		t.Fatalf("check --all = %d, %q", code, stderr)
	}
	summary := baseSummary(t, root, "artifacts/summary.md")
	assertGolden(t, "all-scopes-base.md", summary)
	assertOrdered(t, summary,
		"**FAILED** 1 of 5 scopes failed · compared with `main` at `MERGEBASE`\n",
		"\n#### change `changed` · PASSED\n",
		"\n**Other active changes**\n\n- change `example` · **PASSED** · anchors in 1 changed file\n"+
			"- change `broken` · **FAILED** — linkage",
		"\n- change `quiet` · **PASSED**\n",
		"<details><summary>current specifications · PASSED</summary>")
	absent := []string{"#### change `broken`", "#### change `example`", "#### change `quiet`", "| Stele scope |"}
	for _, section := range absent {
		if strings.Contains(summary, section) {
			t.Fatalf("the summary has %q:\n%s", section, summary)
		}
	}
}

// @verifies scn.prsummary.7e54e08636ff.integration
func TestSummarySaysThePullRequestChangesNoActiveChange(t *testing.T) {
	root := summaryBaseRepository(t)
	recordTests(t)
	writeFixture(t, root, "README.md", "# Documentation only\n")
	fixtureGit(t, root, "add", "README.md")
	fixtureGit(t, root, "commit", "--quiet", "--message", "document")
	checkWithBase(t, root, "artifacts/summary.md", "--summary-base", "main")
	summary := baseSummary(t, root, "artifacts/summary.md")
	assertOrdered(t, summary, "**FAILED** 1 of 5 scopes failed · compared with `main` at `MERGEBASE`\n",
		"\nThis pull request changes no active change.\n",
		"\n**Other active changes**\n\n- change `broken` · **FAILED** — linkage",
		"\n- change `changed` · **PASSED**\n- change `example` · **PASSED**\n- change `quiet` · **PASSED**\n")
	if strings.Contains(summary, "#### change") {
		t.Fatalf("a change has a section:\n%s", summary)
	}
}

// @verifies scn.prsummary.dffffe849784.integration
func TestSummaryCollapsesAnUnchangedChangeToOneLine(t *testing.T) {
	fakeClock(t)
	root := pullRequestRepository(t)
	recordTests(t)
	run := func(scope []string, extra ...string) (int, string, string) {
		arguments := append(append([]string{"check", "--root", root, "--force"}, scope...), extra...)
		code, stdout, _ := runCommand(t, arguments...)
		return code, stdout, readText(t, filepath.Join(root, "artifacts", "summary.md"))
	}
	quiet := []string{"--change", "quiet"}
	plainCode, plainStdout, _ := run(quiet, "--summary-file", "artifacts/summary.md")
	code, stdout, summary := run(quiet, "--summary-file", "artifacts/summary.md", "--summary-base", "main")
	if code != 0 || code != plainCode || stdout != plainStdout ||
		summary != "- change `quiet` · **PASSED** · not changed by this pull request\n" {
		t.Fatalf("check --change quiet with a base = %d/%d:\n%s\n---\n%s\n---\n%s", plainCode, code, plainStdout,
			stdout, summary)
	}
	_, plainJSON, _ := run(quiet, "--json", "--summary-file", "artifacts/summary.md")
	_, baseJSON, _ := run(quiet, "--json", "--summary-file", "artifacts/summary.md", "--summary-base", "main")
	if baseJSON != plainJSON {
		t.Fatalf("--summary-base changed the JSON:\n%s\n---\n%s", plainJSON, baseJSON)
	}
	_, _, touched := run([]string{"--change", "example"}, "--summary-file", "artifacts/summary.md",
		"--summary-base", "main")
	if touched != "- change `example` · **PASSED** · not changed by this pull request · anchors in 1 changed file\n" {
		t.Fatalf("a change with touched anchors:\n%s", touched)
	}
	for _, scope := range [][]string{{"--change", "changed"}, {"--specs"}} {
		_, _, plain := run(scope, "--summary-file", "artifacts/summary.md")
		_, _, based := run(scope, "--summary-file", "artifacts/summary.md", "--summary-base", "main")
		if based != plain || !strings.HasPrefix(based, "### Stele · ") {
			t.Fatalf("--summary-base changed the summary of %v:\n%s\n---\n%s", scope, plain, based)
		}
	}
}

// @verifies scn.prsummary.22e65f8508d3.integration
func TestSummaryFallsBackWhenTheBaseCannotBeCompared(t *testing.T) {
	root := pullRequestRepository(t)
	recordTests(t)
	clone := t.TempDir()
	fixtureGit(t, clone, "init", "--quiet", "--initial-branch=clone")
	fixtureGit(t, clone, "fetch", "--quiet", "--depth", "1", "file://"+root, "feature:refs/heads/feature")
	fixtureGit(t, clone, "checkout", "--quiet", "feature")
	plainCode, _ := checkWithBase(t, clone, "artifacts/plain.md")
	plain := readText(t, filepath.Join(clone, "artifacts", "plain.md"))
	for _, attempt := range []struct{ fetch, reason string }{
		{"", "it names no commit in this clone"},
		{"main:refs/remotes/origin/main", "it has no merge base with HEAD in this clone; fetch the full history"},
	} {
		if attempt.fetch != "" {
			fixtureGit(t, clone, "fetch", "--quiet", "--depth", "1", "file://"+root, attempt.fetch)
		}
		code, stderr := checkWithBase(t, clone, "artifacts/base.md", "--summary-base", "origin/main")
		summary := readText(t, filepath.Join(clone, "artifacts", "base.md"))
		notice := "> Stele could not determine the changes of this pull request from `origin/main`: " +
			summaryText(attempt.reason) + ". Every change is shown.\n\n"
		if code != plainCode || summary != notice+plain ||
			!strings.Contains(stderr, "stele: warning: cannot compare with origin/main: "+attempt.reason) {
			t.Fatalf("fallback = %d/%d, %q:\n%s", plainCode, code, stderr, summary)
		}
	}
}

// @verifies scn.prsummary.07512f1df35e.integration
func TestSummaryIgnoresFilesTheRunWrites(t *testing.T) {
	root := pullRequestRepository(t)
	recordTests(t)
	original := runExactTest
	runExactTest = func(testRoot, path, selector string) (bool, bool, error) {
		writeFixture(t, root, "openspec/changes/quiet/run.log", "written by the run\n")
		return original(testRoot, path, selector)
	}
	checkWithBase(t, root, "artifacts/first.md", "--summary-base", "main")
	writeFixture(t, root, "openspec/changes/quiet/between.log", "written between the runs\n")
	checkWithBase(t, root, "artifacts/second.md", "--summary-base", "main")
	first, second := readText(t, filepath.Join(root, "artifacts", "first.md")),
		readText(t, filepath.Join(root, "artifacts", "second.md"))
	if first != second || strings.Contains(first, "#### change `quiet`") ||
		!strings.Contains(first, "- change `quiet` · **PASSED**\n") {
		t.Fatalf("the files the run wrote changed the summary:\n%s\n---\n%s", first, second)
	}
}

func TestSummaryBaseReasons(t *testing.T) {
	outside := t.TempDir()
	if base := resolveSummaryBase(outside, "main"); base.reason != "the project is not in a Git work tree" ||
		base.compared() {
		t.Fatalf("outside a work tree = %#v", base)
	}
	empty := t.TempDir()
	fixtureGit(t, empty, "init", "--quiet")
	if base := resolveSummaryBase(empty, "main"); base.reason != "HEAD has no commit" {
		t.Fatalf("without a commit = %#v", base)
	}
	root := summaryBaseRepository(t)
	for _, ref := range []string{"-v", "missing"} {
		if base := resolveSummaryBase(root, ref); base.reason != "it names no commit in this clone" {
			t.Fatalf("%s = %#v", ref, base)
		}
	}
	original := executeReviewGit
	t.Cleanup(func() { executeReviewGit = original })
	executeReviewGit = func(root string, arguments ...string) ([]byte, bool) {
		if arguments[0] == "ls-files" {
			return nil, false
		}
		return original(root, arguments...)
	}
	if base := resolveSummaryBase(root, "main"); base.reason != "Git could not list the changed files" {
		t.Fatalf("a failed listing = %#v", base)
	}
	var stderr bytes.Buffer
	(&summaryBase{ref: "main"}).warn(&stderr)
	(*summaryBase)(nil).warn(&stderr)
	if stderr.Len() != 0 {
		t.Fatalf("a compared base warned: %q", stderr.String())
	}
}

func TestSummaryBaseListsChangedFilesFromTheProjectRoot(t *testing.T) {
	repository := t.TempDir()
	root := filepath.Join(repository, "app")
	writeFixture(t, repository, "outside.txt", "base\n")
	writeFixture(t, root, "kept.txt", "base\n")
	writeFixture(t, root, "edited.txt", "base\n")
	writeFixture(t, root, ".gitignore", "*.log\n")
	fixtureGit(t, repository, "init", "--quiet", "--initial-branch=main")
	fixtureGit(t, repository, "add", ".")
	fixtureGit(t, repository, "commit", "--quiet", "--message", "base")
	fixtureGit(t, repository, "switch", "--quiet", "--create", "feature")
	writeFixture(t, repository, "outside.txt", "changed\n")
	writeFixture(t, root, "committed.txt", "new\n")
	fixtureGit(t, repository, "add", ".")
	fixtureGit(t, repository, "commit", "--quiet", "--message", "feature")
	writeFixture(t, root, "edited.txt", "changed\n")
	writeFixture(t, root, "untracked.txt", "new\n")
	writeFixture(t, root, "ignored.log", "new\n")
	base := resolveSummaryBase(root, "main")
	got := mapsKeysBool(base.changed)
	if !base.compared() || strings.Join(got, ",") != "committed.txt,edited.txt,untracked.txt" {
		t.Fatalf("changed files = %v, %#v", got, base)
	}
}

func TestSummaryBaseClassifiesChangesByDirectoryAndAnchors(t *testing.T) {
	base := &summaryBase{ref: "main", changed: map[string]bool{
		"openspec/changes/ab/proposal.md": true, "src/a.ts": true, "tests/a.test.ts": true,
	}}
	anchored := []string{"src/a.ts", "src/b.ts", "tests/a.test.ts"}
	a := summaryScope{kind: "change", directory: "openspec/changes/a", anchored: anchored}
	ab := summaryScope{kind: "change", directory: "openspec/changes/ab"}
	base.classify(&a)
	base.classify(&ab)
	if a.changed || a.touched != 2 || !ab.changed || ab.touched != 0 {
		t.Fatalf("a = %#v, ab = %#v", a, ab)
	}
	resolved := func(path string) Link { return Link{Path: path, State: "resolved"} }
	report := Report{Requirements: []RequirementReport{{
		CodeLinks: []Link{resolved("src/b.ts"), resolved("src/a.ts"), {Path: "src/c.ts", State: "unresolved"}},
		Scenarios: []ScenarioReport{{TestLinks: []Link{resolved("src/a.ts"), resolved("")}}},
	}}}
	if files := anchoredFiles(report); strings.Join(files, ",") != "src/a.ts,src/b.ts" {
		t.Fatalf("anchored files = %v", files)
	}
}

func mapsKeysBool(values map[string]bool) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
