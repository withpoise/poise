package stele

import (
	"path/filepath"
	"strings"
	"testing"
)

// recordedProject writes a project with a recorded notion source, a git
// source, and a change that references the notion page.
func recordedProject(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{
		"notion": map[string]any{"adapter": "recorded"},
		"legacy": map[string]any{"adapter": "git", "repository": "../legacy", "revision": sourceTestRevision},
	}, "")
	writeFixture(t, root, "openspec/changes/hold/proposal.md", sourceProposal("- Source: notion 3f2a9c notion:3f2a9c"))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
	return root
}

const recordedPage = `{"title": "Book reservations PRD", "url": "https://www.notion.so/acme/3f2a9c", ` +
	`"text": "Hold books for a week."}`

// @verifies scn.specsources.4d444c751d27.unit
func TestRecordWhatAnAgentRead(t *testing.T) {
	root := recordedProject(t)
	fixedSourceClock(t, "2026-10-01T09:00:00Z")
	code, stdout, stderr := runSources(t, recordedPage, "record", "notion", "3f2a9c", "--root", root)
	if code != 0 || !strings.Contains(stdout, "added: notion 3f2a9c") {
		t.Fatalf("record = %d, %q, %q", code, stdout, stderr)
	}
	entry := lockEntry(t, readLock(t, root), "notion", "3f2a9c")
	if entry.Adapter != recordedAdapter || entry.Title != "Book reservations PRD" ||
		entry.URL != "https://www.notion.so/acme/3f2a9c" || entry.Digest != sourceDigest("Hold books for a week.") ||
		entry.Excerpt.Text != "Hold books for a week." || entry.Version != "" {
		t.Fatalf("entry = %#v", entry)
	}
	before := readTestFile(t, root, sourceLockFile)
	if !strings.Contains(before, `"name": "recorded"`) || strings.Contains(before, `"version"`) {
		t.Fatalf("lock = %s", before)
	}
	fixedSourceClock(t, "2026-10-02T09:00:00Z")
	code, stdout, _ = runSources(t, recordedPage, "record", "--root", root, "--json", "notion", "3f2a9c")
	if result := sourceResultJSON(t, stdout); code != 0 || len(result.Added) != 0 ||
		readTestFile(t, root, sourceLockFile) != before {
		t.Fatalf("a second record changed something: %d %#v", code, result)
	}
	if found := changeSourceFindings(t, root); len(found) != 0 {
		t.Fatalf("findings = %#v", found)
	}
}

// @verifies scn.specsources.8bbc0538ac0b.unit
func TestRecordRefusesInvalidContent(t *testing.T) {
	root := recordedProject(t)
	for _, item := range []struct {
		input, source, locator, problem string
	}{
		{recordedPage, "legacy", "app.rb", "git source"},
		{recordedPage, "jira", "PROJ-1", "not declared"},
		{`{"text": "x"}`, "notion", "3f2a9c", "title"},
		{`{"title": "t", "text": "x", "score": 1}`, "notion", "3f2a9c", "score"},
		{`{"locator": "x", "title": "t", "text": "x"}`, "notion", "3f2a9c", "only title, text"},
		{recordedPage, "notion", "a b", "without whitespace"},
	} {
		code, stdout, stderr := runSources(t, item.input, "record", item.source, item.locator, "--root", root)
		if code != 2 || stdout != "" || !strings.Contains(stderr, item.problem) {
			t.Errorf("%s %s: record = %d, %q, %q", item.source, item.input, code, stdout, stderr)
		}
	}
	if fileExists(filepath.Join(root, sourceLockFile)) {
		t.Fatal("a refused record wrote the lock")
	}
}

func TestSourcesCommandRejectsInvalidArguments(t *testing.T) {
	root := recordedProject(t)
	for _, arguments := range [][]string{
		{},
		{"publish"},
		{"resolve", "extra"},
		{"accept", "notion"},
		{"resolve", "--source", "notion"},
		{"resolve", "--verbose"},
		{"conformance"},
	} {
		code, _, stderr := runSources(t, "", append(arguments, "--root="+root)...)
		if code != 2 || stderr == "" {
			t.Errorf("%v: code = %d, %q", arguments, code, stderr)
		}
	}
	if code, _, stderr := runSources(t, "", "resolve", "--root"); code != 2 || !strings.Contains(stderr,
		"needs a value") {
		t.Fatalf("resolve --root = %d, %q", code, stderr)
	}
	writeFixture(t, root, sourceLockFile, "{}")
	if code, _, stderr := runSources(t, "", "resolve", "--root", root); code != 2 ||
		!strings.Contains(stderr, "is not valid") {
		t.Fatalf("resolve with an invalid lock = %d, %q", code, stderr)
	}
	writeFixture(t, root, "stele.config.json", `{"adapter":"svn"}`)
	if code, _, _ := runSources(t, "", "resolve", "--root", root); code != 2 {
		t.Fatal("resolve with an unsupported adapter must exit 2")
	}
	writeFixture(t, root, "stele.config.json", `{"sources":{"a":1}}`)
	if code, _, _ := runSources(t, "", "resolve", "--root", root); code != 2 {
		t.Fatal("resolve with an invalid registry must exit 2")
	}
	original := standardInput
	t.Cleanup(func() { standardInput = original })
	root = recordedProject(t)
	standardInput = failingReader{}
	if code := Run([]string{"sources", "record", "notion", "x", "--root", root}, &strings.Builder{},
		&strings.Builder{}); code != 2 {
		t.Fatal("an unreadable standard input must exit 2")
	}
}
