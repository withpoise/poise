package stele

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// scopedProject is change "example" of one requirement whose TypeScript and
// Go files the generic stub adapter analyzes, with the configuration extra
// adds to the languages.
func scopedProject(t *testing.T, extra map[string]any) (string, string) {
	t.Helper()
	return scopedProjectIn(t, "generic", extra)
}

// scopedProjectIn is scopedProject with the stub adapter in a mode.
func scopedProjectIn(t *testing.T, mode string, extra map[string]any) (string, string) {
	t.Helper()
	root := languagesFixture(t)
	command, log := configureLanguageStub(t, mode, "stele-typescript", "typescript")
	config := map[string]any{"schemaVersion": 1, "adapter": "openspec", "languages": map[string]any{
		"stele-typescript": map[string]any{
			"command": append(slices.Clone(command), "stub=stele-typescript:typescript"),
		},
		"stele-go": map[string]any{"command": append(slices.Clone(command), "stub=stele-go:go")},
	}}
	maps.Copy(config, extra)
	content, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "stele.config.json", string(content))
	describeMemo.Clear()
	return root, log
}

// ranNow records executions of tests as passed with the current inputs.
func ranNow(t *testing.T, root string, executions ...TestExecution) Evidence {
	t.Helper()
	for index := range executions {
		executions[index].Outcome = "passed"
		executions[index].Selector = stringPointer("works")
		executions[index].ScenarioIDs = []string{"scn.demo.bbbbbbbbbbbb"}
	}
	return recordedNow(t, root, Evidence{InputDigest: currentDigest(t, root), Executions: executions})
}

// judgedNow judges stored evidence against the current repository.
func judgedNow(t *testing.T, root string, evidence Evidence) inputFreshness {
	t.Helper()
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	freshness, err := inputs.judge(&evidence)
	if err != nil {
		t.Fatal(err)
	}
	return freshness
}

// inputSetOf returns the recorded input set of an execution.
func inputSetOf(t *testing.T, evidence Evidence, execution TestExecution) InputSet {
	t.Helper()
	set, found := setsByDigest(evidence.InputSets)[execution.InputDigest]
	if !found {
		t.Fatalf("no input set for %s", execution.Path)
	}
	return set
}

func changedFiles(reason *StaleReason) []string {
	if reason == nil || reason.Changed == nil {
		return nil
	}
	return reason.Changed.Files
}

// cartProject is a unit test of src/cart.ts, which imports src/money.ts,
// beside an unrelated src/orders.ts.
func cartProject(t *testing.T) (string, Evidence) {
	t.Helper()
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, "tests/cart.test.ts", "import \"../src/cart\"\nfunction testCart() {}\n")
	writeFixture(t, root, "src/cart.ts", "import \"./money\"\nexport function cart() {}\n")
	writeFixture(t, root, "src/money.ts", "export function money() {}\n")
	writeFixture(t, root, "src/orders.ts", "export function orders() {}\n")
	writeFixture(t, root, "docs/guide.md", "# Guide\n")
	return root, ranNow(t, root, TestExecution{Path: "tests/cart.test.ts"})
}

// @verifies scn.execution.08e266827f32.unit
func TestAnUnrelatedChangeKeepsEvidenceCurrent(t *testing.T) {
	root, evidence := cartProject(t)
	set := inputSetOf(t, evidence, evidence.Executions[0])
	if set.Scope != inputScopeScoped || !slices.Equal(slices.Sorted(maps.Keys(set.Files)), []string{
		"src/cart.ts", "src/money.ts", "stele.config.json", "tests/cart.test.ts",
	}) {
		t.Fatalf("input set = %#v", set)
	}
	writeFixture(t, root, "src/orders.ts", "export function orders() { return 2; }\n")
	writeFixture(t, root, "docs/guide.md", "# Changed guide\n")
	if freshness := judgedNow(t, root, evidence); freshness.stale(evidence.Executions[0]) {
		t.Fatalf("an unrelated change made evidence stale: %#v", freshness.reason(evidence.Executions[0]))
	}
}

// @verifies scn.execution.de4d375cb67a.unit
func TestATransitiveImportMakesEvidenceStale(t *testing.T) {
	root, evidence := cartProject(t)
	writeFixture(t, root, "src/money.ts", "export function money() { return 1; }\n")
	reason := judgedNow(t, root, evidence).reason(evidence.Executions[0])
	if !slices.Equal(changedFiles(reason), []string{"src/money.ts"}) ||
		reason.summary() != "stale: src/money.ts changed" {
		t.Fatalf("reason = %#v", reason)
	}
}

// @verifies scn.execution.c2bc906ee03f.unit
func TestAnImportCycleIsFollowedOnce(t *testing.T) {
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, "tests/a.test.ts", "import \"../src/a\"\n")
	writeFixture(t, root, "src/a.ts", "import \"./b\"\n")
	writeFixture(t, root, "src/b.ts", "import \"./a\"\n")
	evidence := ranNow(t, root, TestExecution{Path: "tests/a.test.ts"})
	set := inputSetOf(t, evidence, evidence.Executions[0])
	if set.Files["src/a.ts"] == "" || set.Files["src/b.ts"] == "" || len(set.Files) != 4 {
		t.Fatalf("input set = %#v", set.Files)
	}
	writeFixture(t, root, "src/b.ts", "import \"./a\"\n// changed\n")
	if reason := judgedNow(t, root, evidence).reason(evidence.Executions[0]); !slices.Equal(changedFiles(reason),
		[]string{"src/b.ts"}) {
		t.Fatalf("reason = %#v", reason)
	}
}

// @verifies scn.execution.2f84d0feaf72.unit
func TestTheImplementingFilesSeedTheInputs(t *testing.T) {
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, "tests/api.test.ts", "function testApi() {}\n")
	writeFixture(t, root, "src/server/handler.ts",
		"import \"./store\"\n// @implements req.demo.aaaaaaaaaaaa\nfunction handle() {}\n")
	writeFixture(t, root, "src/server/store.ts", "function store() {}\n")
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseSpecs(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	group := testGroup{
		Key: testGroupKey{Path: "tests/api.test.ts", Selector: "works"}, IDs: []string{"scn.demo.bbbbbbbbbbbb"},
		EvidenceIDs: []string{"scn.demo.bbbbbbbbbbbb.integration"},
	}
	recorded, err := recordInputs(inputs, parsed, anchors, []testGroup{group})
	if err != nil {
		t.Fatal(err)
	}
	execution := TestExecution{Path: group.Key.Path, Selector: stringPointer("works"), Outcome: "passed"}
	recorded.stamp(&execution, "r1")
	if !slices.Equal(execution.Seeds, []string{"src/server/handler.ts"}) || execution.TestedRevision != "r1" {
		t.Fatalf("execution = %#v", execution)
	}
	evidence := Evidence{
		SchemaVersion: evidenceSchemaVersion, Executions: []TestExecution{execution},
		InputSets: referencedInputSets([]TestExecution{execution}, recorded.sets, nil),
	}
	for _, file := range []string{"src/server/handler.ts", "src/server/store.ts"} {
		original, _ := os.ReadFile(filepath.Join(root, file))
		writeFixture(t, root, file, string(original)+"// changed\n")
		if reason := judgedNow(t, root, evidence).reason(execution); !slices.Equal(changedFiles(reason),
			[]string{file}) {
			t.Fatalf("%s: reason = %#v", file, reason)
		}
		writeFixture(t, root, file, string(original))
	}
}

// @verifies scn.execution.4c41682d746e.unit
func TestAGoPackageBringsEveryFile(t *testing.T) {
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, "cart/cart.go", "package cart\n\nfunc Add() {}\n")
	writeFixture(t, root, "cart/cart_test.go", "package cart\n\nfunc TestAdd() {}\n")
	writeFixture(t, root, "cart/testdata/prices.json", "[1]\n")
	writeFixture(t, root, "cart/sub/sub.go", "package sub\n")
	evidence := ranNow(t, root, TestExecution{Path: "cart/cart_test.go"})
	set := inputSetOf(t, evidence, evidence.Executions[0])
	if set.Files["cart/cart.go"] == "" || set.Files["cart/testdata/prices.json"] == "" ||
		set.Files["cart/sub/sub.go"] != "" {
		t.Fatalf("input set = %#v", set.Files)
	}
	writeFixture(t, root, "cart/discount.go", "package cart\n")
	reason := judgedNow(t, root, evidence).reason(evidence.Executions[0])
	if reason == nil || reason.Added == nil || !slices.Equal(reason.Added.Files, []string{"cart/discount.go"}) {
		t.Fatalf("added file reason = %#v", reason)
	}
	if err := os.Remove(filepath.Join(root, "cart", "discount.go")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "cart/testdata/prices.json", "[2]\n")
	if reason := judgedNow(t, root, evidence).reason(evidence.Executions[0]); !slices.Equal(changedFiles(reason),
		[]string{"cart/testdata/prices.json"}) {
		t.Fatalf("testdata reason = %#v", reason)
	}
}

// @verifies scn.execution.6170a6c21543.unit
func TestTheRunConfigurationIsAnInput(t *testing.T) {
	root, _ := scopedProject(t, map[string]any{
		"runners": []any{map[string]any{
			"runner": "vitest", "match": []string{"web/**/*.test.ts"},
			"command": []string{"node", "scripts/vitest.mjs", "/usr/bin/env", "../outside"},
		}},
	})
	writeFixture(t, root, "scripts/vitest.mjs", "export {};\n")
	writeFixture(t, root, "package.json", "{}\n")
	writeFixture(t, root, "package-lock.json", "{}\n")
	writeFixture(t, root, "web/package.json", "{}\n")
	writeFixture(t, root, "web/vitest.config.ts", "export default {}\n")
	writeFixture(t, root, "web/.env.test", "A=1\n")
	writeFixture(t, root, "web/src/cart.test.ts", "function testCart() {}\n")
	evidence := ranNow(t, root, TestExecution{Path: "web/src/cart.test.ts"})
	set := inputSetOf(t, evidence, evidence.Executions[0])
	for _, file := range []string{
		"package.json", "package-lock.json", "web/package.json", "web/vitest.config.ts",
		"web/.env.test", "stele.config.json", "scripts/vitest.mjs",
	} {
		if set.Files[file] == "" {
			t.Fatalf("%s is not an input: %#v", file, set.Files)
		}
	}
	for _, file := range []string{"package-lock.json", "web/vitest.config.ts", "stele.config.json"} {
		original, _ := os.ReadFile(filepath.Join(root, file))
		writeFixture(t, root, file, string(original)+" \n")
		if reason := judgedNow(t, root, evidence).reason(evidence.Executions[0]); !slices.Contains(
			changedFiles(reason), file) {
			t.Fatalf("%s: reason = %#v", file, reason)
		}
		writeFixture(t, root, file, string(original))
	}
}

// @verifies scn.execution.9a00f2ddefa2.unit
func TestEveryFileIsAnalyzedOnce(t *testing.T) {
	root, log := scopedProject(t, nil)
	writeFixture(t, root, "lib/shared.ts",
		"// @implements req.demo.aaaaaaaaaaaa\nfunction shared() {}\n")
	writeFixture(t, root, "src/common.ts", "import \"lib/shared.ts\"\nfunction common() {}\n")
	executions := make([]TestExecution, 0, 20)
	for index := range 20 {
		path := "tests/case" + string(rune('a'+index)) + ".test.ts"
		writeFixture(t, root, path, "import \"../src/common\"\n")
		executions = append(executions, TestExecution{Path: path})
	}
	if err := os.Remove(log); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	languageMemo.Clear()
	evidence := ranNow(t, root, executions...)
	analyzed := map[string]int{}
	for _, request := range loggedLanguageRequests(t, log) {
		for _, file := range request.Files {
			analyzed[file.Path]++
		}
	}
	for file, count := range analyzed {
		if count != 1 {
			t.Fatalf("%s was analyzed %d times: %v", file, count, analyzed)
		}
	}
	if analyzed["lib/shared.ts"] != 1 {
		t.Fatalf("the file outside discovery was not analyzed: %v", analyzed)
	}
	for _, execution := range evidence.Executions {
		if set := inputSetOf(t, evidence, execution); set.Files["src/common.ts"] == "" ||
			set.Files["lib/shared.ts"] == "" {
			t.Fatalf("shared modules missing: %#v", set.Files)
		}
	}
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(anchors, func(anchor Anchor) bool { return anchor.Path == "lib/shared.ts" }) {
		t.Fatal("a file outside discovery contributed an anchor")
	}
}

// @verifies scn.execution.0e3a21c69771.unit
func TestAnUnresolvedImportWidensTheInputs(t *testing.T) {
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, "package.json", `{"dependencies":{"zod":"1"}}`)
	writeFixture(t, root, "tests/format.test.ts", "import \"@/lib/format\"\nimport \"./missing\"\n")
	writeFixture(t, root, "src/other.ts", "function other() {}\n")
	evidence := ranNow(t, root, TestExecution{Path: "tests/format.test.ts"})
	execution := evidence.Executions[0]
	if set := inputSetOf(t, evidence, execution); set.Scope != inputScopeRepository || !slices.Equal(
		execution.Widened, []InputWidening{
			{Code: wideningUnresolved, Path: "tests/format.test.ts", Line: 1, Specifier: "@/lib/format"},
			{Code: wideningUnresolved, Path: "tests/format.test.ts", Line: 2, Specifier: "./missing"},
		}) {
		t.Fatalf("widened execution = %#v in %s", execution, set.Scope)
	}
	writeFixture(t, root, "src/other.ts", "function other() { return 1; }\n")
	if reason := judgedNow(t, root, evidence).reason(execution); !slices.Equal(changedFiles(reason),
		[]string{"src/other.ts"}) {
		t.Fatalf("reason = %#v", reason)
	}
}

// @verifies scn.execution.902c9f75194c.unit
func TestDeclaredPackagesAndBuiltInsAreExternal(t *testing.T) {
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, "package.json", `{"dependencies":{"zod":"1"},"devDependencies":{"@scope/kit":"1"}}`)
	writeFixture(t, root, "package-lock.json", "{}\n")
	writeFixture(t, root, "go.mod",
		"module example.com/app\n\ngo 1.24\n\nrequire (\n\texample.com/lib v1.0.0 // indirect\n)\n")
	writeFixture(t, root, "go.sum", "example.com/lib v1.0.0 h1:x\n")
	writeFixture(t, root, "tests/parse.test.ts",
		"import \"zod\"\nimport \"node:fs\"\nimport \"fs/promises\"\nimport \"@scope/kit/button\"\n")
	writeFixture(t, root, "cart/cart_test.go", "package cart\n\nimport \"strings\"\nimport \"example.com/lib/money\"\n")
	evidence := ranNow(t, root, TestExecution{Path: "tests/parse.test.ts"}, TestExecution{Path: "cart/cart_test.go"})
	script, goTest := evidence.Executions[0], evidence.Executions[1]
	if set := inputSetOf(t, evidence, script); set.Scope != inputScopeScoped || set.Files["package.json"] == "" ||
		set.Files["package-lock.json"] == "" {
		t.Fatalf("script inputs = %#v, %#v", set, script.Widened)
	}
	if set := inputSetOf(t, evidence, goTest); set.Scope != inputScopeScoped || set.Files["go.mod"] == "" ||
		set.Files["go.sum"] == "" {
		t.Fatalf("Go inputs = %#v, %#v", set, goTest.Widened)
	}
}

// @verifies scn.execution.9236faff432d.unit
func TestALocallyReplacedGoModuleWidensTheInputs(t *testing.T) {
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, "go.mod", "module example.com/app // the app\n\nrequire example.com/shared v1.0.0\n\n"+
		"replace (\n\texample.com/shared => ../shared\n\texample.com/remote => example.com/fork v1.0.0\n)\n")
	writeFixture(t, root, "cart/cart_test.go", "package cart\n\nimport \"example.com/shared\"\n"+
		"import \"example.com/app/missing\"\nimport \"example.com/unknown\"\n")
	evidence := ranNow(t, root, TestExecution{Path: "cart/cart_test.go"})
	specifiers := make([]string, 0)
	for _, widening := range evidence.Executions[0].Widened {
		specifiers = append(specifiers, widening.Specifier)
	}
	if !slices.Equal(specifiers, []string{"example.com/shared", "example.com/app/missing", "example.com/unknown"}) {
		t.Fatalf("widened = %#v", evidence.Executions[0].Widened)
	}
	writeFixture(t, root, "go.work", "go 1.24\n")
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if inputs.external("cart/cart_test.go", "go", "example.com/lib") ||
		!inputs.external("cart/cart_test.go", "go", "strings") || inputs.external("a.py", "python", "os") {
		t.Fatal("unexpected external rule")
	}
}

// @verifies scn.execution.56e12e212987.unit
func TestUndeclaredEndToEndEvidenceUsesTheRepository(t *testing.T) {
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, "tests/journey.test.ts", "function testJourney() {}\n")
	writeFixture(t, root, "src/app.ts", "function app() {}\n")
	evidence := ranNow(t, root, TestExecution{Path: "tests/journey.test.ts", EndToEnd: true})
	execution := evidence.Executions[0]
	if set := inputSetOf(t, evidence, execution); set.Scope != inputScopeRepository ||
		len(execution.Widened) != 1 || execution.Widened[0].Code != wideningEndToEnd {
		t.Fatalf("execution = %#v", execution)
	}
	writeFixture(t, root, "src/app.ts", "function app() { return 1; }\n")
	if !judgedNow(t, root, evidence).stale(execution) {
		t.Fatal("a repository change left widened evidence current")
	}
	if !endToEndEvidence(nil) || !endToEndEvidence([]string{"scn.demo.bbbbbbbbbbbb.ios.e2e.2"}) ||
		endToEndEvidence([]string{"scn.demo.bbbbbbbbbbbb.unit"}) {
		t.Fatal("unexpected end-to-end classification")
	}
}

// @verifies scn.execution.a09ae061d5db.unit
func TestSpecificationChangesKeepEvidenceCurrent(t *testing.T) {
	root, evidence := cartProject(t)
	writeFixture(t, root, "tests/journey.test.ts", "function testJourney() {}\n")
	widened := ranNow(t, root, TestExecution{Path: "tests/journey.test.ts", EndToEnd: true})
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", "### Requirement: Renamed\n")
	writeFixture(t, root, "openspec/changes/example/linkage-plan.json", "{}\n")
	for _, stored := range []Evidence{evidence, widened} {
		if freshness := judgedNow(t, root, stored); freshness.stale(stored.Executions[0]) {
			t.Fatalf("a specification change made %s stale: %#v", stored.Executions[0].Path,
				freshness.reason(stored.Executions[0]))
		}
	}
}

// @verifies scn.execution.bfd33f77fb58.unit
func TestTypeScriptModuleFilesAreInputs(t *testing.T) {
	root := languagesFixture(t)
	writeFixture(t, root, "tests/cart.test.mts", "import { cart } from \"../src/cart.mts\";\nvoid cart;\n")
	writeFixture(t, root, "src/cart.mts", "import { money } from \"./money.cts\";\nexport const cart = money;\n")
	writeFixture(t, root, "src/money.cts", "export const money = 1;\n")
	writeFixture(t, root, "src/legacy.cjs", "module.exports = {};\n")
	writeFixture(t, root, "tests/journey.test.mts", "export {};\n")
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"src/cart.mts", "src/money.cts", "src/legacy.cjs", "tests/cart.test.mts"} {
		if inputs.repositorySet().Files[file] == "" {
			t.Fatalf("%s is not in the repository input set", file)
		}
	}
	evidence := ranNow(t, root, TestExecution{Path: "tests/cart.test.mts"},
		TestExecution{Path: "tests/journey.test.mts", EndToEnd: true})
	writeFixture(t, root, "src/money.cts", "export const money = 2;\n")
	freshness := judgedNow(t, root, evidence)
	for _, execution := range evidence.Executions {
		if reason := freshness.reason(execution); !slices.Contains(changedFiles(reason), "src/money.cts") {
			t.Fatalf("%s: reason = %#v", execution.Path, reason)
		}
	}
}

func TestStaleReasonsSummarizeAndMerge(t *testing.T) {
	many := &StaleReason{
		Codes: []string{staleInputsChanged}, Changed: staleFiles([]string{"d", "c", "b", "a"}),
		Added: staleFiles([]string{"e"}),
	}
	if got := many.summary(); got != "stale: a, b, c and 2 more inputs changed" {
		t.Fatalf("summary = %q", got)
	}
	current := InputAdapter{Name: "stele-go", Version: "0.2.0", ArtifactSha256: "b"}
	adapters := &StaleReason{
		Codes: []string{staleAdaptersChanged, staleScopeChanged, staleEvidenceFormat},
		Adapters: adapterChanges(
			[]InputAdapter{{Name: "old", Version: "1"}, {Name: "stele-go", Version: "0.2.0", ArtifactSha256: "a"}},
			[]InputAdapter{current, {Name: "new", Version: "1"}}),
		Scope: &StaleScope{Recorded: inputScopeScoped, Current: inputScopeRepository, Widened: []InputWidening{
			{Code: wideningUnresolved, Path: "a.ts", Line: 2, Specifier: "@/x"},
			{Code: wideningUnanalyzed, Path: "b.ts"},
			{Code: wideningEndToEnd, Path: "c.ts"},
		}},
		SchemaVersion: 4,
	}
	want := `stale: new added, old removed, stele-go changed; inputs widened to the repository (a.ts:2 imports ` +
		`"@/x", which does not resolve, b.ts could not be analyzed, c.ts is end-to-end evidence without declared ` +
		`inputs); recorded before scoped inputs (evidence schema 4)`
	if got := adapters.summary(); got != want {
		t.Fatalf("summary = %q", got)
	}
	narrowed := &StaleReason{Codes: []string{staleScopeChanged}, Scope: &StaleScope{Current: inputScopeScoped}}
	if narrowed.summary() != "stale: inputs are now scoped" || staleSummary(nil) != "stale" {
		t.Fatalf("summary = %q", narrowed.summary())
	}
	merged := mergeStaleReasons([]*StaleReason{nil, many, adapters, {
		Codes: []string{staleInputsChanged}, Changed: staleFiles([]string{"a", "z"}),
		Removed:  staleFiles([]string{"r"}),
		Adapters: []StaleAdapter{{Name: "new"}},
	}})
	if !slices.Equal(merged.Codes, []string{
		staleInputsChanged, staleAdaptersChanged, staleScopeChanged,
		staleEvidenceFormat,
	}) || merged.Changed.Total != 5 || !slices.Equal(merged.Changed.Files,
		[]string{"a", "b", "c", "d", "z"}) || merged.Removed.Total != 1 || len(merged.Adapters) != 3 ||
		merged.SchemaVersion != 4 || merged.Scope == nil {
		t.Fatalf("merged = %#v", merged)
	}
	if mergeStaleReasons([]*StaleReason{nil}) != nil {
		t.Fatal("no reason merged into one")
	}
	long := make([]string, 60)
	for index := range long {
		long[index] = strings.Repeat("f", index+1)
	}
	if files := staleFiles(long); len(files.Files) != staleFileLimit || files.Total != 60 {
		t.Fatalf("capped = %d of %d", len(files.Files), files.Total)
	}
}

// @verifies scn.verificationscope.4a51e562223a.unit
func TestDeclaredInputsReachIntoANestedProject(t *testing.T) {
	root, _ := scopedProject(t, map[string]any{
		"inputs": []any{map[string]any{
			"tests": []string{"tests/cart.test.ts"}, "files": []string{"tests/fixtures/**"},
		}},
	})
	writeFixture(t, root, "tests/cart.test.ts", "function testCart() {}\n")
	nestedProject(t, root, "tests/fixtures/inner")
	evidence := ranNow(t, root, TestExecution{Path: "tests/cart.test.ts"})
	set := inputSetOf(t, evidence, evidence.Executions[0])
	for _, file := range []string{
		"tests/fixtures/inner/src/inner.ts", "tests/fixtures/inner/stele.config.json",
		"tests/fixtures/inner/tests/inner.test.ts",
	} {
		if _, found := set.Files[file]; !found {
			t.Fatalf("the input set misses %s: %v", file, slices.Sorted(maps.Keys(set.Files)))
		}
	}
	writeFixture(t, root, "tests/fixtures/inner/src/inner.ts", "function changed() {}\n")
	reason := judgedNow(t, root, evidence).reason(evidence.Executions[0])
	if reason == nil || reason.summary() != "stale: tests/fixtures/inner/src/inner.ts changed" {
		t.Fatalf("reason = %#v", reason)
	}
}

func TestResolvedFoldersLeaveOutNestedProjects(t *testing.T) {
	root, _ := scopedProject(t, nil)
	writeFixture(t, root, "src/cart.ts", "function cart() {}\n")
	nestedProject(t, root, "src/vendor")
	writeFixture(t, root, "pkg/money/money.go", "package money\n")
	writeFixture(t, root, "pkg/money/testdata/case.json", "{}\n")
	writeFixture(t, root, "pkg/money/demo/stele.config.json", "{}\n")
	writeFixture(t, root, "pkg/money/demo/demo.json", "{}\n")
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if files := inputs.expand("src"); !slices.Equal(files, []string{"src/cart.ts"}) {
		t.Fatalf("expand(src) = %v", files)
	}
	if files := inputs.expand("pkg/money"); !slices.Equal(files, []string{
		"pkg/money/money.go", "pkg/money/testdata/case.json",
	}) {
		t.Fatalf("expand(pkg/money) = %v", files)
	}
	if !slices.Contains(inputs.allFiles(), "src/vendor/src/inner.ts") {
		t.Fatal("declared inputs no longer see nested projects")
	}
}

// @verifies scn.execution.9a7b21cd304e.unit
func TestKotlinExternalImports(t *testing.T) {
	inputs := &inputContext{}
	for _, specifier := range []string{
		"kotlin.collections.List", "kotlinx.coroutines.*", "java.util.List", "javax.inject.Inject",
		"jdk.internal.misc.Unsafe", "android.app.Activity", "androidx.compose.runtime.Composable",
		"dalvik.system.PathClassLoader", "com.android.tools.Example", "com.google.android.material.Button",
		"org.junit.Test", "junit.framework.TestCase", "org.jetbrains.annotations.Nullable",
		"org.intellij.lang.annotations.Language", "org.hamcrest.Matcher",
	} {
		if !inputs.external("app/src/test/kotlin/CartTest.kt", "kotlin", specifier) {
			t.Errorf("%q is not external", specifier)
		}
	}
	for _, specifier := range []string{
		"kotlinfoo.Bar", "javaxyz", "com.androidx", "com.google.androidx.Button", "org.junitx.Test",
		"kotlin", "java", "Kotlin.collections.List", "example.Cart", "./kotlin.List", "/java.List", "",
	} {
		if inputs.external("CartTest.kt", "kotlin", specifier) {
			t.Errorf("%q is external", specifier)
		}
	}
	for _, language := range []string{"swift", "python", "java", "typescript"} {
		root := t.TempDir()
		context, err := newInputContext(diskFiles{}, root)
		if err != nil {
			t.Fatal(err)
		}
		if context.external("Test.kt", language, "kotlin.collections.List") {
			t.Errorf("Kotlin prefix applied to %s", language)
		}
	}
}

// @verifies scn.execution.18b4e1a0c357.unit
func TestKotlinResolvedImportsRemainReachable(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "CartTest.kt", "test")
	writeFixture(t, root, "local/List.kt", "local implementation")
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	resolved := "local/List.kt"
	inputs.nodes["CartTest.kt"] = inputNode{result: LanguageFileResult{
		Language: "kotlin", Dependencies: []LanguageDependency{
			{Specifier: "kotlin.collections.List", Resolved: &resolved},
			{Specifier: "org.junit.Test"},
		},
	}}
	members, widened := inputs.reach([]string{"CartTest.kt"})
	if len(widened) != 0 || !members[resolved] || !members["CartTest.kt"] {
		t.Fatalf("reach = %v, widened = %v", members, widened)
	}
	inputs.nodes["CartTest.kt"] = inputNode{result: LanguageFileResult{
		Language: "kotlin", Dependencies: []LanguageDependency{{Specifier: "example.Unknown", Line: 3}},
	}}
	if got := inputs.unbounded("CartTest.kt"); len(got) != 1 || got[0].Code != wideningUnresolved ||
		got[0].Specifier != "example.Unknown" {
		t.Fatalf("unknown import widening = %#v", got)
	}
}
