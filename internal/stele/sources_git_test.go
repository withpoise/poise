package stele

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const reservationRuby = "class Hold\n  def hold(days)\n    reserved_on + days\n  end\n\n  def release\n    2\n  end\n" +
	"end\n" +
	"# 10\n  def first\n  end\n# 13\n"

// gitSourceProject writes a project beside a legacy repository: the project
// is a repository too, with an abandoned refactor branch.
func gitSourceProject(t *testing.T) (root, legacy, legacyRevision, refactorRevision string) {
	t.Helper()
	parent := t.TempDir()
	legacy = filepath.Join(parent, "legacy")
	root = filepath.Join(parent, "app")
	for _, directory := range []string{legacy, root} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
		fixtureGit(t, directory, "init", "--quiet", "--initial-branch=main")
	}
	legacyRevision = commitSourceFiles(t, legacy, map[string]string{"app/models/hold.rb": reservationRuby})
	commitSourceFiles(t, root, map[string]string{"README.md": "app\n"})
	fixtureGit(t, root, "switch", "--quiet", "-c", "refactor")
	refactorRevision = commitSourceFiles(t, root, map[string]string{"lib/hold.ts": "export const hold = 2;\n"})
	fixtureGit(t, root, "switch", "--quiet", "main")
	sourceConfigJSON(t, root, map[string]any{
		"legacy": map[string]any{
			"adapter": "git", "repository": "../legacy", "revision": legacyRevision,
			"browse": "https://git.example.com/legacy/blob/{revision}/{path}{lines}",
		},
		"refactor": map[string]any{"adapter": "git", "repository": ".", "revision": refactorRevision},
	}, "")
	writeFixture(t, root, "openspec/changes/hold/proposal.md",
		sourceProposal("- Source: refactor hold helper refactor:lib/hold.ts"))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(
		[]string{"<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L12 -->"}, nil))
	return root, legacy, legacyRevision, refactorRevision
}

// changeSourceFindings verifies the change's specifications and returns the
// source findings.
func changeSourceFindings(t *testing.T, root string) []Diagnostic {
	t.Helper()
	config, err := readConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	registry, _ := parseSourceRegistry(config.Sources, config.RequireSources)
	parsed, err := parseScopeSpecs(root, verificationScope{changeID: "hold", sources: registry})
	if err != nil {
		t.Fatal(err)
	}
	found := make([]Diagnostic, 0)
	for _, item := range parsed.Diagnostics {
		if strings.HasPrefix(item.Code, "SOURCE_") {
			found = append(found, item)
		}
	}
	return found
}

// @verifies scn.specsources.d790aea6bc2b.integration
func TestResolveALegacyCodebaseAndAnAbandonedBranch(t *testing.T) {
	root, legacy, legacyRevision, refactorRevision := gitSourceProject(t)
	fixedSourceClock(t, "2026-10-01T09:00:00Z")
	code, stdout, stderr := runSources(t, "", "resolve", "--root", root, "--json")
	if code != 0 {
		t.Fatalf("resolve = %d, %q, %q", code, stdout, stderr)
	}
	lock := readLock(t, root)
	ranged := lockEntry(t, lock, "legacy", "app/models/hold.rb#L10-L12")
	if ranged.Excerpt.Text != "# 10\n  def first\n  end\n" ||
		ranged.Digest != sourceDigest("# 10\n  def first\n  end\n") ||
		ranged.Title != "app/models/hold.rb:10-12" || ranged.Version != legacyRevision ||
		ranged.URL != "https://git.example.com/legacy/blob/"+legacyRevision+"/app/models/hold.rb#L10-L12" ||
		ranged.Adapter != gitSourceAdapter {
		t.Fatalf("legacy entry = %#v", ranged)
	}
	whole := lockEntry(t, lock, "refactor", "lib/hold.ts")
	if whole.Excerpt.Text != "export const hold = 2;\n" || whole.Title != "lib/hold.ts" ||
		whole.Version != refactorRevision || whole.URL != "" {
		t.Fatalf("refactor entry = %#v", whole)
	}
	before := readTestFile(t, root, sourceLockFile)
	commitSourceFiles(t, legacy, map[string]string{"app/models/hold.rb": "class Hold\nend\n"})
	commitSourceFiles(t, root, map[string]string{"lib/hold.ts": "export const hold = 3;\n"})
	if code, stdout, _ := runSources(t, "", "resolve", "--root", root); code != 0 ||
		readTestFile(t, root, sourceLockFile) != before || !strings.Contains(stdout, "the lock is unchanged") {
		t.Fatalf("a later commit changed the lock: %d %q", code, stdout)
	}
	if found := changeSourceFindings(t, root); len(found) != 0 {
		t.Fatalf("source findings = %#v", found)
	}
}

// @verifies scn.specsources.5876f181f3c8.integration
func TestLocatorsThatDoNotResolveAreRefused(t *testing.T) {
	root, _, legacyRevision, _ := gitSourceProject(t)
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(
		[]string{
			"<!-- source: legacy app/models/missing.rb legacy:app/models/missing.rb -->",
			"<!-- source: legacy app/models/hold.rb#L90-L95 legacy:app/models/hold.rb#L90-L95 -->",
			"<!-- source: legacy ../secrets.yml legacy:../secrets.yml -->",
		}, nil))
	code, stdout, _ := runSources(t, "", "resolve", "--root", root, "--json")
	result := sourceResultJSON(t, stdout)
	if code != 1 || len(result.Unresolved) != 3 || result.Passed {
		t.Fatalf("resolve = %d, %#v", code, result)
	}
	for _, problem := range result.Unresolved {
		if _, found := readLock(t, root).entry("legacy\x00" + problem.Locator); found {
			t.Fatalf("an entry was written for %s", problem.Locator)
		}
	}
	reasons := result.Unresolved[0].Problem + result.Unresolved[1].Problem + result.Unresolved[2].Problem
	for _, reason := range []string{"empty, . or .. segment", "does not exist at revision", "fewer than 95"} {
		if !strings.Contains(reasons, reason) {
			t.Fatalf("reasons %q lack %q", reasons, reason)
		}
	}
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(
		[]string{"<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L12 -->"}, nil))
	writeFixture(t, root, "openspec/changes/hold/proposal.md", "## Why\n\nSplit.\n")
	lock := SourceLock{SchemaVersion: 1, Entries: []SourceLockEntry{lockEntryOf(
		sourceConfig{Name: "legacy"}, "app/models/hold.rb#L10-L12", gitSourceAdapter,
		resolvedContent{Title: "reservation", Version: legacyRevision, Text: "x"})}}
	lock.Entries[0].Locator = "app/models/hold.rb#L10-L12"
	if err := writeSourceLock(root, lock); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(
		[]string{"<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L12 -->"}, nil))
	edited := strings.Replace(readTestFile(t, root, sourceLockFile), "hold.rb#L10-L12", "hold.rb#L90-L92", 2)
	writeFixture(t, root, sourceLockFile, edited)
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(
		[]string{"<!-- source: legacy app/models/hold.rb#L90-L92 legacy:app/models/hold.rb#L90-L92 -->"}, nil))
	found := changeSourceFindings(t, root)
	if len(found) != 1 || found[0].Code != "SOURCE_LOCATOR_UNRESOLVED" || !strings.Contains(found[0].Message,
		"fewer than 92") {
		t.Fatalf("findings = %#v", found)
	}
}

// @verifies scn.specsources.fb8d77c34c67.integration
func TestTheLockIsCheckedOffline(t *testing.T) {
	root, legacy, _, _ := gitSourceProject(t)
	writeFixture(t, root, "openspec/changes/hold/proposal.md", "## Why\n\nSplit.\n")
	if code, stdout, stderr := runSources(t, "", "resolve", "--root", root); code != 0 {
		t.Fatalf("resolve = %d, %q, %q", code, stdout, stderr)
	}
	edited := strings.Replace(readTestFile(t, root, sourceLockFile), `"text": "# 10\n  def first\n  end\n"`,
		`"text": "# 10\n  def last\n  end\n"`, 1)
	writeFixture(t, root, sourceLockFile, strings.Replace(edited, sourceDigest("# 10\n  def first\n  end\n"),
		sourceDigest("# 10\n  def first and last\n  end\n"), 1))
	present := changeSourceFindings(t, root)
	if len(present) != 2 || present[0].Code != "SOURCE_LOCK_MISMATCH" || present[1].Code != "SOURCE_LOCK_MISMATCH" {
		t.Fatalf("findings with the repository = %#v", present)
	}
	if err := os.Rename(legacy, legacy+"-moved"); err != nil {
		t.Fatal(err)
	}
	absent := changeSourceFindings(t, root)
	if len(absent) != 2 || absent[0].Code != "SOURCE_LOCK_MISMATCH" ||
		absent[1].Code != "SOURCE_REPOSITORY_UNAVAILABLE" ||
		absent[1].Severity != "warning" || !strings.Contains(absent[1].Message, "stele sources resolve") {
		t.Fatalf("findings without the repository = %#v", absent)
	}
}

func TestGitSourcesGivenByURLAreFetchedIntoTheCache(t *testing.T) {
	remote, revision := gitSourceRepository(t, map[string]string{"docs/rules.md": "one\ntwo\n", "bin.dat": "a\x00b"})
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{"rules": map[string]any{
		"adapter": "git", "repository": "file://" + remote, "revision": revision,
	}}, "")
	writeFixture(t, root, "openspec/changes/hold/proposal.md", sourceProposal(
		"- Source: rules docs/rules.md#L2 rules:docs/rules.md#L2", "- Source: rules docs rules:docs",
		"- Source: rules bin.dat rules:bin.dat", "- Source: rules docs/rules.md#L3x rules:docs/rules.md#L3x",
		"- Source: rules %zz rules:%zz", "- Source: rules docs/rules.md#L2-L1 rules:docs/rules.md#L2-L1"))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
	code, stdout, _ := runSources(t, "", "resolve", "--root", root, "--json")
	result := sourceResultJSON(t, stdout)
	if code != 1 || len(result.Added) != 1 || len(result.Unresolved) != 5 {
		t.Fatalf("resolve = %d, %#v", code, result)
	}
	if entry := lockEntry(t, readLock(t, root), "rules", "docs/rules.md#L2"); entry.Excerpt.Text != "two\n" ||
		entry.Title != "docs/rules.md:2" {
		t.Fatalf("entry = %#v", entry)
	}
	if !gitHasCommit(filepath.Join(root, ".stele", "cache", "sources", "rules.git"), revision) {
		t.Fatal("the cache does not have the revision")
	}
	// Removing the cache makes resolve fetch it again for the entries it keeps.
	if err := os.RemoveAll(filepath.Join(root, ".stele")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "openspec/changes/hold/proposal.md",
		sourceProposal("- Source: rules docs/rules.md#L2 rules:docs/rules.md#L2"))
	if code, stdout, stderr := runSources(t, "", "resolve", "--root", root); code != 0 {
		t.Fatalf("resolve = %d, %q, %q", code, stdout, stderr)
	}
	if found := changeSourceFindings(t, root); len(found) != 0 {
		t.Fatalf("findings = %#v", found)
	}
}

func TestGitSourceFetchFailuresAreReported(t *testing.T) {
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{"rules": map[string]any{
		"adapter": "git", "repository": "file://" + filepath.Join(root, "missing"), "revision": sourceTestRevision,
	}}, "")
	writeFixture(t, root, "openspec/changes/hold/proposal.md",
		sourceProposal("- Source: rules docs/rules.md rules:docs/rules.md"))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
	code, stdout, _ := runSources(t, "", "resolve", "--root", root, "--json")
	if result := sourceResultJSON(t, stdout); code != 1 || len(result.Unresolved) != 1 ||
		!strings.Contains(result.Unresolved[0].Problem, "fetch") {
		t.Fatalf("resolve = %d, %#v", code, result)
	}
	remote, _ := gitSourceRepository(t, map[string]string{"a.md": "a\n"})
	sourceConfigJSON(t, root, map[string]any{"rules": map[string]any{
		"adapter": "git", "repository": "file://" + remote, "revision": sourceTestRevision,
	}}, "")
	code, stdout, _ = runSources(t, "", "resolve", "--root", root, "--json")
	if result := sourceResultJSON(t, stdout); code != 1 || !strings.Contains(result.Unresolved[0].Problem,
		"is not in") {
		t.Fatalf("resolve = %d, %#v", code, result)
	}
	blocked := fixtureRoot(t)
	sourceConfigJSON(t, blocked, map[string]any{"rules": map[string]any{
		"adapter": "git", "repository": "file://" + remote, "revision": sourceTestRevision,
	}}, "")
	writeFixture(t, blocked, "openspec/changes/hold/proposal.md", sourceProposal("- Source: rules a.md rules:a.md"))
	writeFixture(t, blocked, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
	writeFixture(t, blocked, ".stele", "not a directory\n")
	code, stdout, _ = runSources(t, "", "resolve", "--root", blocked, "--json")
	if result := sourceResultJSON(t, stdout); code != 1 || len(result.Unresolved) != 1 {
		t.Fatalf("resolve with a blocked cache = %d, %#v", code, result)
	}
}
