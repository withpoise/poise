package stele

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// languagesConfig writes a stele.config.json with a languages object.
func languagesConfig(t *testing.T, root string, languages map[string]any) {
	t.Helper()
	content, err := json.Marshal(map[string]any{"schemaVersion": 1, "adapter": "openspec", "languages": languages})
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "stele.config.json", string(content))
}

// goCartSource is a Go file whose function Add implements req.demo.aaaa.
const goCartSource = "package cart\n\n// @implements req.demo.aaaaaaaaaaaa\nfunc Add() {}\n"

// languagesFixture is change "example" of one requirement.
func languagesFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", "### Requirement: Demo\n"+
		"Verification-ID: req.demo.aaaaaaaaaaaa\n\n#### Scenario: Works\nVerification-ID: scn.demo.bbbbbbbbbbbb\n\n"+
		"- **WHEN** it runs\n- **THEN** it works\n")
	return root
}

// @verifies scn.languageadapters.cd56181c0787.unit
func TestInvalidLanguagesEntriesStopEveryCommand(t *testing.T) {
	for _, item := range []struct {
		languages any
		problem   string
	}{
		{map[string]any{"stele-go": map[string]any{"shell": true}}, `languages.stele-go: unknown field "shell"`},
		{map[string]any{"stele-python": map[string]any{}}, "languages.stele-python: command is required"},
		{
			map[string]any{"stele-python": map[string]any{"command": []string{}}},
			"languages.stele-python: command must list",
		},
		{map[string]any{"stele-python": map[string]any{"command": []any{"x", 1}}}, "languages.stele-python: cannot"},
		{map[string]any{"stele-python": map[string]any{"command": []string{"x", ""}}}, "must not contain an empty"},
		{map[string]any{"Stele": map[string]any{"command": []string{"x"}}}, "languages.Stele: an adapter name"},
		{map[string]any{"stele-go": map[string]any{"extensions": []string{}}}, "must list at least one extension"},
		{map[string]any{"stele-go": map[string]any{"extensions": []string{"go"}}}, `extension "go" must be`},
		{map[string]any{"stele-go": map[string]any{"extensions": []string{".go", ".go"}}}, "is listed twice"},
		{[]string{"stele-go"}, "languages must be an object"},
	} {
		root := languagesFixture(t)
		languagesConfig(t, root, map[string]any{})
		content, _ := json.Marshal(map[string]any{"languages": item.languages})
		writeFixture(t, root, "stele.config.json", string(content))
		for _, command := range [][]string{{"verify", "--change", "example"}, {"ids", "--change", "example"}} {
			code, _, stderr := runCommand(t, append(command, "--root", root)...)
			if code != 2 || !strings.Contains(stderr, "invalid languages in stele.config.json") ||
				!strings.Contains(stderr, item.problem) {
				t.Fatalf("%v with %v = %d, %q", command, item.languages, code, stderr)
			}
		}
	}
}

// @verifies scn.languageadapters.9d783d783dec.unit
func TestAConfiguredAdapterAddsALanguage(t *testing.T) {
	command, log := configureLanguageStub(t, "generic", "stele-python", "python")
	root := languagesFixture(t)
	languagesConfig(t, root, map[string]any{"stele-python": map[string]any{"command": command}})
	writeFixture(t, root, "src/cart.py", "# @implements req.demo.aaaaaaaaaaaa\ndef add():\n    pass\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(anchors) != 1 || pointerValue(anchors[0].Selector) != "add" || anchors[0].Path != "src/cart.py" {
		t.Fatalf("anchors = %#v", anchors)
	}
	requests := loggedLanguageRequests(t, log)
	if len(requests) != 1 || len(requests[0].Files) != 1 || requests[0].Files[0].Path != "src/cart.py" {
		t.Fatalf("requests = %#v", requests)
	}
}

// @verifies scn.languageadapters.c4d29a45a413.unit
func TestAConfiguredCommandReplacesABuiltInAdapter(t *testing.T) {
	command, log := configureLanguageStub(t, "generic", "stele-go", "go")
	root := languagesFixture(t)
	languagesConfig(t, root, map[string]any{"stele-go": map[string]any{"command": command}})
	writeFixture(t, root, "internal/cart/cart.go", "package cart\n\n// @implements req.demo.aaaaaaaaaaaa\n"+
		"func Add() {}\n")
	scan, err := analyzeLanguages(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.behavioral) != 1 || pointerValue(scan.behavioral[0].Selector) != "Add" {
		t.Fatalf("anchors = %#v", scan.behavioral)
	}
	if len(loggedLanguageRequests(t, log)) != 1 || len(scan.adapters) != 1 ||
		scan.adapters[0].Source != languageSourceConfigured || scan.adapters[0].Version != "0.0.1" {
		t.Fatalf("the embedded Go adapter answered instead of the command: %#v", scan.adapters)
	}
}

// @verifies scn.languageadapters.832d1cdd1d60.unit
func TestATurnedOffBuiltInAdapterAnalyzesNothing(t *testing.T) {
	root := languagesFixture(t)
	languagesConfig(t, root, map[string]any{"stele-typescript": map[string]any{"enabled": false}})
	writeFixture(t, root, "src/cart.ts", "// @implements req.demo.aaaaaaaaaaaa\nexport function add() {}\n")
	writeFixture(t, root, "internal/cart/cart.go", "package cart\n\n// @implements req.demo.aaaaaaaaaaaa\n"+
		"func Add() {}\n")
	t.Setenv("PATH", fixtureRoot(t))
	scan, err := analyzeLanguages(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.behavioral) != 1 || scan.behavioral[0].Path != "internal/cart/cart.go" ||
		len(scan.adapters) != 1 || scan.adapters[0].Name != "stele-go" {
		t.Fatalf("scan = %#v", scan)
	}
}

// @verifies scn.languageadapters.f4f4187cc049.unit
func TestTwoAdaptersForOneExtensionAreRejected(t *testing.T) {
	command, _ := configureLanguageStub(t, "generic", "my-js", "javascript")
	root := languagesFixture(t)
	languagesConfig(t, root, map[string]any{"my-js": map[string]any{"command": command}})
	code, _, stderr := runCommand(t, "verify", "--root", root, "--change", "example")
	if code != 2 || !strings.Contains(stderr, "my-js") || !strings.Contains(stderr, "stele-typescript") ||
		!strings.Contains(stderr, ".js") {
		t.Fatalf("verify = %d, %q", code, stderr)
	}
}

// @verifies scn.languageadapters.8d31422c0a50.unit
func TestNarrowingAnAdapterResolvesAnOverlap(t *testing.T) {
	command, log := configureLanguageStub(t, "generic", "my-js", "javascript")
	root := languagesFixture(t)
	languagesConfig(t, root, map[string]any{
		"my-js":            map[string]any{"command": command},
		"stele-typescript": map[string]any{"extensions": []string{".ts", ".tsx", ".mts"}},
	})
	writeFixture(t, root, "src/cart.js", "// @implements req.demo.aaaaaaaaaaaa\nfunction add() {}\n")
	writeFixture(t, root, "src/view.ts", "// @implements req.demo.aaaaaaaaaaaa\nexport function view() {}\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	selectors := make([]string, 0)
	for _, anchor := range anchors {
		selectors = append(selectors, anchor.Path+"#"+pointerValue(anchor.Selector))
	}
	requests := loggedLanguageRequests(t, log)
	if !slices.Equal(selectors, []string{"src/cart.js#add", "src/view.ts#view"}) || len(requests) != 1 ||
		len(requests[0].Files) != 1 || requests[0].Files[0].Path != "src/cart.js" {
		t.Fatalf("selectors = %v, requests = %#v", selectors, requests)
	}
}

// @verifies scn.languageadapters.f835630cac67.unit
func TestAnExtensionTheAdapterDoesNotDescribeIsRejected(t *testing.T) {
	root := languagesFixture(t)
	languagesConfig(t, root, map[string]any{"stele-go": map[string]any{"extensions": []string{".rs"}}})
	code, _, stderr := runCommand(t, "verify", "--root", root, "--change", "example")
	if code != 2 || !strings.Contains(stderr, "stele-go") || !strings.Contains(stderr, ".rs") {
		t.Fatalf("verify = %d, %q", code, stderr)
	}
}

func TestConfiguredAdaptersMustDescribeThemselves(t *testing.T) {
	command, _ := configureLanguageStub(t, "generic", "other-name", "python")
	root := languagesFixture(t)
	for _, item := range []struct {
		command []string
		problem string
	}{
		{command, "describes itself as other-name"},
		{[]string{"/missing/stele-python"}, "could not be started"},
		{[]string{"false"}, "could not be described"},
		{[]string{"echo", "{}"}, "has an invalid description"},
	} {
		languagesConfig(t, root, map[string]any{"stele-python": map[string]any{"command": item.command}})
		code, _, stderr := runCommand(t, "verify", "--root", root, "--change", "example")
		if code != 2 || !strings.Contains(stderr, item.problem) {
			t.Fatalf("%v = %d, %q", item.command, code, stderr)
		}
	}
	writeFixture(t, root, "stele.config.json", "{")
	if _, err := resolveLanguageAdapters(diskFiles{}, root); err == nil {
		t.Fatal("an unreadable configuration resolved")
	}
	if _, err := usedLanguageAdapters(diskFiles{}, root); err == nil {
		t.Fatal("an unreadable configuration listed adapters")
	}
}

func TestConfiguredAdapterIdentityCoversItsProjectFiles(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "tools/adapter.cjs", "one")
	command := []string{"node", "tools/adapter.cjs", "/outside/file", root + "/tools/adapter.cjs"}
	first := languageArtifactDigest(diskFiles{}, root, command)
	writeFixture(t, root, "tools/adapter.cjs", "two")
	second := languageArtifactDigest(diskFiles{}, root, command)
	if first == second {
		t.Fatalf("a changed adapter file kept the digest %s", first)
	}
	if resolved := resolveLanguageCommand(root, []string{"./tools/x", "a"}); resolved[0] != root+"/tools/x" {
		t.Fatalf("resolved = %v", resolved)
	}
	if resolved := resolveLanguageCommand(root, []string{"node", "a"}); resolved[0] != "node" {
		t.Fatalf("resolved = %v", resolved)
	}
}
