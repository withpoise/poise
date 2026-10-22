package stele

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWalkFilesFiltersAndSkipsGeneratedTrees(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/keep.go", "package demo\n")
	writeFixture(t, root, "src/drop.txt", "ignored\n")
	writeFixture(t, root, "src/node_modules/drop.go", "package demo\n")
	writeFixture(t, root, "src/.git/drop.go", "package demo\n")
	writeFixture(t, root, "src/dist/drop.go", "package demo\n")

	files := walkFiles(filepath.Join(root, "src"), func(path string) bool {
		return filepath.Ext(path) == ".go"
	})
	if len(files) != 1 || filepath.Base(files[0]) != "keep.go" {
		t.Fatalf("walkFiles() = %#v, want only keep.go", files)
	}
	if got := walkFiles(filepath.Join(root, "missing"), func(string) bool { return true }); len(got) != 0 {
		t.Fatalf("missing root returned %#v", got)
	}
}

func TestComputeInputDigestTracksAcceptedInputs(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/demo.ts", "export const value = 1\n")
	writeFixture(t, root, "src/ignored.txt", "first\n")
	first, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "src/ignored.txt", "second\n")
	second, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("ignored extension changed the digest")
	}
	writeFixture(t, root, "src/demo.ts", "export const value = 2\n")
	third, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	if second == third {
		t.Fatal("accepted input did not change the digest")
	}
	previous := third
	for _, path := range []string{"pkg/lib/lib.go", "main.go", "main_test.go"} {
		writeFixture(t, root, path, "package demo\n")
		next, err := ComputeInputDigest(root)
		if err != nil {
			t.Fatal(err)
		}
		if next == previous {
			t.Fatalf("Go input %s did not change the digest", path)
		}
		previous = next
	}
}

func TestComputeInputDigestReturnsConfigurationErrorsAndRecordsUnreadableFiles(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/demo.go", "package demo\n")
	before := currentDigest(t, root)
	broken := filepath.Join(root, "src", "broken.go")
	if err := os.Symlink(filepath.Join(root, "missing.go"), broken); err != nil {
		t.Fatal(err)
	}
	if after := currentDigest(t, root); after == before {
		t.Fatal("an unreadable input left the digest unchanged")
	}
	writeFixture(t, root, "stele.config.json", `{"inputs":1}`)
	if _, err := ComputeInputDigest(root); err == nil {
		t.Fatal("expected a configuration error")
	}
}

// nestedProject writes a nested Stele project into a folder: its own
// configuration and specification, and a source and a test file with anchors
// for identities only it declares.
func nestedProject(t *testing.T, root, folder string) {
	t.Helper()
	writeFixture(t, root, folder+"/stele.config.json", `{"schemaVersion":1,"adapter":"openspec","change":""}`+"\n")
	writeFixture(t, root, folder+"/openspec/specs/inner/spec.md", "<!-- stele: spec v1 -->\n## Requirements\n\n"+
		"### Requirement: Inner\nVerification-ID: req.inner.111111111111\n\nThe inner project SHALL work.\n\n"+
		"#### Scenario: Inner works\nVerification-ID: scn.inner.222222222222\n\n"+
		"- **WHEN** it runs\n- **THEN** it works\n")
	writeFixture(t, root, folder+"/src/inner.ts", "// @implements "+"req.inner.111111111111\nfunction inner() {}\n")
	writeFixture(t, root, folder+"/tests/inner.test.ts",
		"// @verifies "+"scn.inner.222222222222\nfunction testInner() {}\n")
}

// nestedProjectsFixture is change "example" with its own anchors in src/,
// tests/, and the folder of target web, and the nested Stele projects
// tests/fixtures/inner/ and web/demo/.
func nestedProjectsFixture(t *testing.T, extra map[string]any) string {
	t.Helper()
	config := map[string]any{"targets": map[string]any{"web": map[string]any{"paths": []string{"web/**"}}}}
	maps.Copy(config, extra)
	root, _ := scopedProject(t, config)
	writeFixture(t, root, "src/cart.ts", "// @implements "+"req.demo.aaaaaaaaaaaa\nfunction cart() {}\n")
	writeFixture(t, root, "tests/cart.test.ts", "// @verifies "+"scn.demo.bbbbbbbbbbbb\nfunction testCart() {}\n")
	writeFixture(t, root, "web/app.ts", "// @implements "+"req.demo.aaaaaaaaaaaa\nfunction app() {}\n")
	nestedProject(t, root, "tests/fixtures/inner")
	nestedProject(t, root, "web/demo")
	return root
}

func anchorPaths(t *testing.T, root string) []string {
	t.Helper()
	anchors, err := scanAnchors(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(anchors))
	for _, anchor := range anchors {
		paths = append(paths, anchor.Path)
	}
	slices.Sort(paths)
	return paths
}

// @verifies scn.verificationscope.afa6f3353529.unit
func TestNestedProjectsStayOutOfAnchorsAndInputs(t *testing.T) {
	root := nestedProjectsFixture(t, nil)
	own := []string{"src/cart.ts", "tests/cart.test.ts", "web/app.ts"}
	if paths := anchorPaths(t, root); !slices.Equal(paths, own) {
		t.Fatalf("anchors = %v", paths)
	}
	report, err := RunVerification(root, "example", "implementation", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range report.Diagnostics {
		if item.Code == "ANCHOR_DANGLING" || strings.Contains(item.Message, ".inner.") ||
			strings.Contains(identityOf(item), ".inner.") {
			t.Fatalf("diagnostic for a nested project: %#v", item)
		}
	}
	set, err := resolveLanguageAdapters(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	inputs := make([]string, 0)
	for _, file := range inputFiles(diskFiles{}, root, set) {
		inputs = append(inputs, repositoryPath(root, file))
	}
	for _, file := range inputs {
		if strings.HasPrefix(file, "tests/fixtures/inner/") || strings.HasPrefix(file, "web/demo/") {
			t.Fatalf("the repository input set holds %s: %v", file, inputs)
		}
	}
	for _, file := range own {
		if !slices.Contains(inputs, file) {
			t.Fatalf("the repository input set misses %s: %v", file, inputs)
		}
	}
	before := currentDigest(t, root)
	writeFixture(t, root, "web/demo/src/inner.ts", "// @implements "+"req.demo.aaaaaaaaaaaa\nfunction changed() {}\n")
	writeFixture(t, root, "tests/fixtures/inner/tests/inner.test.ts", "function testChanged() {}\n")
	if after := currentDigest(t, root); after != before {
		t.Fatal("editing a nested project changed the repository input digest")
	}
	if paths := anchorPaths(t, root); !slices.Equal(paths, own) {
		t.Fatalf("anchors after the edit = %v", paths)
	}
}

func TestNestedProjectsAreFoundBelowTheRootOnly(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", "{}\n")
	writeFixture(t, root, "a/stele.config.json", "{}\n")
	writeFixture(t, root, "a/b/stele.config.json", "{}\n")
	nested := newNestedProjects(diskFiles{}, root)
	for folder, want := range map[string]string{
		root:                                   "",
		filepath.Join(root, "src"):             "",
		filepath.Join(root, "a"):               filepath.Join(root, "a"),
		filepath.Join(root, "a", "b", "c"):     filepath.Join(root, "a"),
		filepath.Dir(root):                     "",
		filepath.Join(filepath.Dir(root), "x"): "",
	} {
		if got := nested.holding(folder); got != want {
			t.Errorf("holding(%s) = %q, want %q", folder, got, want)
		}
	}
	if got := nested.holding(filepath.Join(root, "a", "b")); got != filepath.Join(root, "a") {
		t.Fatalf("a cached answer = %q", got)
	}
	writeFixture(t, root, "a/keep.go", "package a\n")
	all := func(string) bool { return true }
	if files := projectWalk(diskFiles{}, root, filepath.Join(root, "a"), all); len(files) != 0 {
		t.Fatalf("a walk that starts in a nested project = %v", files)
	}
}

// ignoredStateProject is a scoped project whose Playwright suite lives in e2e/.
func ignoredStateProject(t *testing.T) string {
	t.Helper()
	root, _ := scopedProject(t, map[string]any{"runners": []any{map[string]any{
		"runner": "playwright", "match": []string{"e2e/**/*.spec.ts"},
	}}})
	writeFixture(t, root, ".gitignore", "e2e/.state/\n")
	writeFixture(t, root, "e2e/checkout.spec.ts", "function testCheckout() {}\n")
	return root
}

// @verifies scn.execution.8d6db286a765.integration
func TestIgnoredTestStateKeepsEndToEndEvidenceCurrent(t *testing.T) {
	root := ignoredStateProject(t)
	fixtureGit(t, root, "init", "--quiet")
	writeFixture(t, root, "e2e/.state/session.json", "{\"user\": 1}\n")
	evidence := ranNow(t, root, TestExecution{Path: "e2e/checkout.spec.ts", EndToEnd: true})
	execution := evidence.Executions[0]
	set := inputSetOf(t, evidence, execution)
	if set.Scope != inputScopeRepository || set.Files["e2e/checkout.spec.ts"] == "" {
		t.Fatalf("input set = %#v", set)
	}
	for file := range set.Files {
		if strings.HasPrefix(file, "e2e/.state/") {
			t.Fatalf("ignored %s is an input", file)
		}
	}
	writeFixture(t, root, "e2e/.state/session.json", "{\"user\": 2}\n")
	if freshness := judgedNow(t, root, evidence); freshness.stale(execution) {
		t.Fatalf("ignored test state made the evidence stale: %#v", freshness.reason(execution))
	}
}

// @verifies scn.execution.63aeda03fe76.integration
func TestATrackedFileStaysAnInputUnderAnIgnorePattern(t *testing.T) {
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, ".gitignore", "*.json\n")
	writeFixture(t, root, "tests/journey.test.ts", "function testJourney() {}\n")
	writeFixture(t, root, "tests/fixtures/cart.json", "{}\n")
	writeFixture(t, root, "tests/fixtures/local.json", "{}\n")
	fixtureGit(t, root, "init", "--quiet")
	fixtureGit(t, root, "add", "--force", "tests/fixtures/cart.json")
	evidence := ranNow(t, root, TestExecution{Path: "tests/journey.test.ts", EndToEnd: true})
	execution := evidence.Executions[0]
	set := inputSetOf(t, evidence, execution)
	if set.Scope != inputScopeRepository || set.Files["tests/fixtures/cart.json"] == "" ||
		set.Files["tests/fixtures/local.json"] != "" {
		t.Fatalf("input set = %#v", set.Files)
	}
	writeFixture(t, root, "tests/fixtures/cart.json", "{\"items\": 1}\n")
	if !judgedNow(t, root, evidence).stale(execution) {
		t.Fatal("a change to a tracked file left widened evidence current")
	}
}

// @verifies scn.execution.a47182b6824d.unit
func TestIgnorePatternsOutsideGitLeaveTheInputsAlone(t *testing.T) {
	root := ignoredStateProject(t)
	// Git must not find a worktree above the temporary folder either.
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	writeFixture(t, root, "e2e/.state/session.json", "{\"user\": 1}\n")
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if inputs.repositorySet().Files["e2e/.state/session.json"] == "" {
		t.Fatal("outside Git, an ignore pattern left a file out of the repository input set")
	}
}
