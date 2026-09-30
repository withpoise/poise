package stele

import (
	"slices"
	"strings"
	"testing"
)

func TestInputSetsPropagateAnalysisFailures(t *testing.T) {
	root, _ := scopedProjectIn(t, "fail-outside", nil)
	writeFixture(t, root, "lib/shared.ts", "function shared() {}\n")
	writeFixture(t, root, "tests/a.test.ts", "import \"lib/shared.ts\"\n"+
		"// @verifies scn.demo.bbbbbbbbbbbb\nfunction testA() {}\n")
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := inputs.prepare([]executionInputs{{test: "tests/a.test.ts"}}); err == nil {
		t.Fatal("a failed analysis of a reached file was ignored")
	}
	parsed, err := ParseSpecs(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	group := testGroup{Key: testGroupKey{Path: "tests/a.test.ts", Selector: "testA"}, IDs: []string{
		"scn.demo.bbbbbbbbbbbb",
	}}
	fresh, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := recordInputs(fresh, parsed, nil, []testGroup{group}); err == nil {
		t.Fatal("recording inputs ignored a failed analysis")
	}
	if _, err := RunScenarioTests(root, "example", ""); err == nil {
		t.Fatal("a run ignored a failed analysis")
	}

	writeFixture(t, root, "tests/a.test.ts", "// @verifies scn.demo.bbbbbbbbbbbb\nfunction testA() {}\n")
	stored := Evidence{
		SchemaVersion: evidenceSchemaVersion, InputSets: []InputSet{{Digest: "sha256:old"}},
		Executions: []TestExecution{{
			Path: "tests/old.test.ts", Selector: stringPointer("old"), InputDigest: "sha256:old",
			Seeds: []string{"lib/shared.ts"}, ScenarioIDs: []string{"scn.demo.bbbbbbbbbbbb"}, Outcome: "passed",
		}},
	}
	if _, err := newInputContextJudge(t, root, &stored); err == nil {
		t.Fatal("judging ignored a failed analysis")
	}
	if _, err := verifyScope(verifyRequest{
		root: root, scope: changeScope("example"), mode: "implementation", evidence: &stored,
	}); err == nil {
		t.Fatal("verification ignored a failed analysis")
	}
	if err := writeJSON(resolveWithin(root, defaultEvidencePath), stored); err != nil {
		t.Fatal(err)
	}
	recordTests(t)
	if _, err := runScopeTests(testRequest{
		root: root, scope: changeScope("example"), evidencePath: defaultEvidencePath,
		selections: []string{"scn.demo.bbbbbbbbbbbb"},
	}); err == nil {
		t.Fatal("a targeted run ignored a failed analysis of stored evidence")
	}
	if _, err := loadIndex(root, []verificationScope{changeScope("example")}); err == nil {
		t.Fatal("the index ignored a failed analysis")
	}
	if _, err := changeReview(root, ReviewSelection{}); err == nil {
		t.Fatal("the review ignored a failed analysis")
	}

	if err := RecordCurrentInputs(root, &Evidence{Executions: []TestExecution{{
		Path:  "tests/a.test.ts",
		Seeds: []string{"lib/shared.ts"},
	}}}); err == nil {
		t.Fatal("recording current inputs ignored a failed analysis")
	}
	writeFixture(t, root, "stele.config.json", `{"inputs":1}`)
	if err := RecordCurrentInputs(root, &Evidence{}); err == nil {
		t.Fatal("recording current inputs ignored an invalid configuration")
	}

	failing, _ := scopedProjectIn(t, "fail", nil)
	writeFixture(t, failing, "tests/a.test.ts", "function testA() {}\n")
	if _, err := newInputContextJudge(t, failing, &Evidence{SchemaVersion: evidenceSchemaVersion}); err == nil {
		t.Fatal("a failed analysis of the discovered files was ignored")
	}
}

// newInputContextJudge judges evidence with a new input context.
func newInputContextJudge(t *testing.T, root string, evidence *Evidence) (inputFreshness, error) {
	t.Helper()
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	return inputs.judge(evidence)
}

func TestResolvedDirectoriesExpandByLanguage(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "go.mod", "module example.com/app\n")
	writeFixture(t, root, "main.go", "package main\n")
	writeFixture(t, root, "templates/page.html", "<p></p>\n")
	writeFixture(t, root, "node_modules/dep/index.js", "\n")
	writeFixture(t, root, "sub/sub.go", "package sub\n")
	writeFixture(t, root, "web/ui/index.ts", "export {};\n")
	writeFixture(t, root, "web/ui/dist/index.js", "\n")
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if got := inputs.expand("."); !slices.Equal(got, []string{
		"go.mod", "main.go", "templates/page.html", "web/ui/index.ts",
	}) {
		t.Fatalf("root package = %v", got)
	}
	if got := inputs.expand("web/ui"); !slices.Equal(got, []string{"web/ui/index.ts"}) {
		t.Fatalf("directory = %v", got)
	}
}

func TestAFileThatCannotBeAnalyzedWidensTheInputs(t *testing.T) {
	root, _ := scopedProjectIn(t, "syntax", nil)
	writeFixture(t, root, "tests/broken.test.ts", "SYNTAX\n")
	evidence := ranNow(t, root, TestExecution{Path: "tests/broken.test.ts"})
	if widened := evidence.Executions[0].Widened; !slices.Equal(widened, []InputWidening{{
		Code: wideningUnanalyzed, Path: "tests/broken.test.ts",
	}}) {
		t.Fatalf("widened = %#v", widened)
	}
}

func TestStaleReasonsNameRemovedFilesAndScopeChanges(t *testing.T) {
	root, evidence := cartProject(t)
	writeFixture(t, root, "tests/cart.test.ts", "function testCart() {}\n")
	reason := judgedNow(t, root, evidence).reason(evidence.Executions[0])
	if reason == nil || reason.Removed == nil || !slices.Equal(reason.Removed.Files,
		[]string{"src/cart.ts", "src/money.ts"}) {
		t.Fatalf("removed reason = %#v", reason)
	}
	writeFixture(t, root, "tests/cart.test.ts", "import \"../src/cart\"\nimport \"./missing\"\n")
	reason = judgedNow(t, root, evidence).reason(evidence.Executions[0])
	if reason == nil || !slices.Contains(reason.Codes, staleScopeChanged) ||
		reason.Scope.Current != inputScopeRepository ||
		len(reason.Scope.Widened) != 1 || reason.Scope.Widened[0].Specifier != "./missing" {
		t.Fatalf("scope reason = %#v", reason)
	}
}

func TestGoModulesWithoutAModuleFileAreNotExternal(t *testing.T) {
	root := fixtureRoot(t)
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if inputs.external("main.go", "go", "example.com/lib") || inputs.external("main.ts", "typescript", "./x") {
		t.Fatal("an unresolved module was external")
	}
	module := parseGoModule([]byte("module example.com/app\nretract\nrequire example.com/lib v1\n"), nil)
	if module.path != "example.com/app" || !slices.Equal(module.required, []string{"example.com/lib"}) {
		t.Fatalf("module = %#v", module)
	}
}

func TestAnExecutionWithoutARecordedInputSetIsStale(t *testing.T) {
	root, _ := scopedProject(t, nil)
	execution := TestExecution{
		Path: "tests/a.test.ts", Selector: stringPointer("a"), InputDigest: strings.Repeat("0", 64),
	}
	evidence := Evidence{SchemaVersion: evidenceSchemaVersion, Executions: []TestExecution{execution}}
	reason := judgedNow(t, root, evidence).reason(execution)
	if reason == nil || reason.summary() != "stale: inputs changed" {
		t.Fatalf("reason = %#v", reason)
	}
}
