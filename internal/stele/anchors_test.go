package stele

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// @verifies scn.verify.36f0ef1f337f.unit
func TestScanAnchorsResolvesTypeScriptDeclarations(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/store.ts", `// @implements req.demo.aaaaaaaaaaaa
export function store() {}
`)
	writeFixture(t, root, "src/view.tsx", `// @implements req.demo.bbbbbbbbbbbb
export class View {}
`)
	writeFixture(t, root, "src/module.mts", `// @implements req.demo.cccccccccccc
export async function loadModule() {}
`)
	writeFixture(t, root, "tests/store.test.ts", `// @verifies scn.demo.dddddddddddd
test("stores value", () => {})
`)
	writeFixture(t, root, "tests/view.spec.tsx", `// @verifies scn.demo.eeeeeeeeeeee
it("renders view", () => {})
`)
	writeFixture(t, root, "tests/module.test.mts", `// @verifies scn.demo.ffffffffffff
test("loads module", () => {})
`)

	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	expected := []struct {
		identity string
		path     string
		selector string
	}{
		{"req.demo.aaaaaaaaaaaa", "src/store.ts", "store"},
		{"req.demo.bbbbbbbbbbbb", "src/view.tsx", "View"},
		{"req.demo.cccccccccccc", "src/module.mts", "loadModule"},
		{"scn.demo.dddddddddddd", "tests/store.test.ts", "stores value"},
		{"scn.demo.eeeeeeeeeeee", "tests/view.spec.tsx", "renders view"},
		{"scn.demo.ffffffffffff", "tests/module.test.mts", "loads module"},
	}
	if len(anchors) != len(expected) {
		t.Fatalf("expected %d anchors, got %#v", len(expected), anchors)
	}
	for index, item := range expected {
		assertAnchor(t, anchors, item.identity, item.path, item.selector)
		if anchors[index].ID != item.identity {
			t.Fatalf("anchors are not deterministically ordered: %#v", anchors)
		}
	}
}

func TestScanAnchorsSupportsTypeScriptDeclarationsAndServerFiles(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "server.ts", `// @implements req.demo.111111111111
class Server {}
`)
	writeFixture(t, root, "server.tsx", `// @implements req.demo.222222222222
class ServerView {}
`)
	writeFixture(t, root, "server.mts", `// @implements req.demo.333333333333
async function startServer() {}
`)
	writeFixture(t, root, "src/functions.ts", `// @implements req.demo.444444444444
// explanation
export async function load() {}
// @implements req.demo.555555555555
export class Store {}
// @implements req.demo.666666666666
save() {}
// @implements req.demo.777777777777
if (true) {}
`)
	writeFixture(t, root, "tests/demo.spec.ts", `// @verifies scn.demo.888888888888
it(`+"`works too`"+`, () => {})
// @verifies scn.demo.999999999999
describe("not an exact test", () => {})
`)

	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []struct {
		identity string
		path     string
		selector string
	}{
		{"req.demo.111111111111", "server.ts", "Server"},
		{"req.demo.222222222222", "server.tsx", "ServerView"},
		{"req.demo.333333333333", "server.mts", "startServer"},
		{"req.demo.444444444444", "src/functions.ts", "load"},
		{"req.demo.555555555555", "src/functions.ts", "Store"},
		{"req.demo.666666666666", "src/functions.ts", "save"},
		{"scn.demo.888888888888", "tests/demo.spec.ts", "works too"},
	} {
		assertAnchor(t, anchors, expected.identity, expected.path, expected.selector)
	}

	for _, identity := range []string{"req.demo.777777777777", "scn.demo.999999999999"} {
		assertAnchorHasNoSelector(t, anchors, identity)
	}
}

func TestSupportedSourceUsesConsumerScope(t *testing.T) {
	for _, path := range []string{"source.ts", "component.tsx", "module.mts", "UPPER.TS", "source.go"} {
		if !supportedSource(path) {
			t.Errorf("expected %s to be supported", path)
		}
	}
	for _, path := range []string{
		"source.js",
		"source.jsx",
		"source.mjs",
		"source.cts",
		"README.md",
	} {
		if supportedSource(path) {
			t.Errorf("expected %s to be unsupported", path)
		}
	}
}

// @verifies scn.verify.0d43596abe4a.unit
func TestScanAnchorsIgnoresUnsupportedConsumerLanguages(t *testing.T) {
	root := fixtureRoot(t)
	for _, path := range []string{
		"src/source.js",
		"src/source.jsx",
		"src/source.mjs",
		"src/source.cts",
	} {
		writeFixture(t, root, path, "// @implements req.demo.aaaaaaaaaaaa\nfunction ignored() {}\n")
	}

	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(anchors) != 0 {
		t.Fatalf("expected unsupported files to be ignored, got %#v", anchors)
	}
}

func TestScanAnchorsReturnsReadAndPathErrors(t *testing.T) {
	t.Run("read", func(t *testing.T) {
		root := fixtureRoot(t)
		if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
			t.Fatal(err)
		}
		missing := filepath.Join(root, "missing.ts")
		broken := filepath.Join(root, "src", "broken.ts")
		if err := os.Symlink(missing, broken); err != nil {
			t.Fatal(err)
		}
		if _, err := ScanAnchors(root); err == nil {
			t.Fatal("expected read error")
		}
	})

	t.Run("relative path", func(t *testing.T) {
		root := fixtureRoot(t)
		writeFixture(t, root, "src/demo.ts", `// @implements req.demo.aaaaaaaaaaaa
function demo() {}
`)
		original := relativePath
		t.Cleanup(func() { relativePath = original })
		relativePath = func(string, string) (string, error) {
			return "", errors.New("relative failed")
		}
		if _, err := ScanAnchors(root); err == nil {
			t.Fatal("expected relative path error")
		}
	})
}

func TestAdjacentDeclarationReturnsNilAfterComments(t *testing.T) {
	lines := []string{"// anchor", "// comment", "", "/* note */", "* detail"}
	selector, line := adjacentDeclaration(
		lines, typeScriptCodeText(lines),
		0,
		func(_ int, line string) string { return declarationSelector(line, "code") },
	)
	if selector != nil || line != nil {
		t.Fatalf("adjacentDeclaration = %v, %v", selector, line)
	}
}

func assertAnchor(t *testing.T, anchors []Anchor, identity, path, selector string) {
	t.Helper()
	for _, anchor := range anchors {
		if anchor.ID == identity && anchor.Path == path && pointerValue(anchor.Selector) == selector {
			return
		}
	}
	t.Fatalf("anchor %s at %s#%s not found in %#v", identity, path, selector, anchors)
}

func assertAnchorHasNoSelector(t *testing.T, anchors []Anchor, identity string) {
	t.Helper()
	for _, anchor := range anchors {
		if anchor.ID == identity {
			if anchor.Selector != nil {
				t.Fatalf("%s unexpectedly resolved to %q", identity, *anchor.Selector)
			}
			return
		}
	}
	t.Fatalf("anchor %s not found in %#v", identity, anchors)
}

// @verifies scn.tsanchors.f4c1eb23c2ab.unit
func TestScanAnchorsResolvesExpressionTestCalls(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "tests/forms.test.mts", `import test, { it } from "node:test";
// @verifies scn.demo.aaaaaaaaaaaa
void test("adds a todo", (): void => {});
// @verifies scn.demo.bbbbbbbbbbbb
await it("removes a todo", (): void => {});
// @verifies scn.demo.cccccccccccc
test("lists todos", (): void => {});
// @verifies scn.demo.dddddddddddd.e2e
void   test('keeps evidence ids', (): void => {});
`)
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	for identity, selector := range map[string]string{
		"scn.demo.aaaaaaaaaaaa": "adds a todo",
		"scn.demo.bbbbbbbbbbbb": "removes a todo",
		"scn.demo.cccccccccccc": "lists todos",
		"scn.demo.dddddddddddd": "keeps evidence ids",
	} {
		assertAnchor(t, anchors, identity, "tests/forms.test.mts", selector)
	}
}

// @verifies scn.tsanchors.f5c807c92cad.unit
func TestScanAnchorsIgnoresOtherExpressionCalls(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "tests/other.test.mts", `// @verifies scn.demo.aaaaaaaaaaaa
void run("adds a todo");
// @verifies scn.demo.bbbbbbbbbbbb
voidtest("joined", () => {});
`)
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	assertAnchorHasNoSelector(t, anchors, "scn.demo.aaaaaaaaaaaa")
	assertAnchorHasNoSelector(t, anchors, "scn.demo.bbbbbbbbbbbb")
}

// @verifies scn.tsanchors.e3be49f14532.unit
func TestScanAnchorsIgnoresTypeScriptStringLiterals(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/strings.mts", "const single = '// @implements req.demo.111111111111';\n"+
		"const double = \"// @implements req.demo.222222222222 \\\" still text\";\n"+
		"const escaped = '\\' // @implements req.demo.333333333333';\n"+
		"const template = `first line\n"+
		"// @implements req.demo.444444444444\n"+
		"${ { nested: \"} // @implements req.demo.555555555555\" }.nested } after\n"+
		"${`inner ${1} // @implements req.demo.666666666666`} \\` // @implements req.demo.999999999999`;\n"+
		"const unterminated = \"// @implements req.demo.777777777777\n"+
		"// @implements req.demo.888888888888\n"+
		"export function after(): void {}\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(anchors) != 1 || anchors[0].ID != "req.demo.888888888888" {
		t.Fatalf("expected only the real comment anchor, got %#v", anchors)
	}
	assertAnchor(t, anchors, "req.demo.888888888888", "src/strings.mts", "after")
}

// @verifies scn.tsanchors.e6114f49ffdc.unit
func TestScanAnchorsReadsEveryCommentForm(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/comments.ts", `const value = 1; // @implements req.demo.111111111111
/* @implements req.demo.222222222222 */ const other = 2;
/**
 * Stores a value.
 * @implements req.demo.333333333333
 */
export function store(): void {}
/* first */ /* @implements req.demo.444444444444 */
export class Box {}
`)
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(anchors) != 4 {
		t.Fatalf("expected four anchors, got %#v", anchors)
	}
	assertAnchor(t, anchors, "req.demo.333333333333", "src/comments.ts", "store")
	assertAnchor(t, anchors, "req.demo.444444444444", "src/comments.ts", "Box")
	for _, anchor := range anchors {
		if anchor.ID == "req.demo.111111111111" && anchor.Line != 1 {
			t.Fatalf("line comment anchor reported at line %d", anchor.Line)
		}
	}
}

func TestAnchorsSplitEvidenceIDs(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "tests/levels.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+"scn.demo.bbbbbbbbbbbb.unit\n"+
		"void test(\"unit\", () => {});\n"+
		"// @verifies "+"scn.demo.bbbbbbbbbbbb.e2e.2 and prose after it\n"+
		"void test(\"second e2e\", () => {});\n"+
		"// @verifies "+"scn.demo.bbbbbbbbbbbb.unitary is not a level\n"+
		"void test(\"bare\", () => {});\n")
	writeFixture(t, root, "tests/levels_test.go", "package tests\n\n"+
		"// @verifies "+"scn.demo.cccccccccccc.integration\n"+
		"func TestLevels(t *testing.T) {}\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(anchors))
	for _, anchor := range anchors {
		got = append(got, anchor.ID+"|"+anchor.EvidenceID+"|"+anchor.Level)
	}
	want := []string{
		"scn.demo.bbbbbbbbbbbb|scn.demo.bbbbbbbbbbbb.unit|unit",
		"scn.demo.bbbbbbbbbbbb|scn.demo.bbbbbbbbbbbb.e2e.2|e2e",
		"scn.demo.bbbbbbbbbbbb||",
		"scn.demo.cccccccccccc|scn.demo.cccccccccccc.integration|integration",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("anchors =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// @verifies scn.linkindex.57dcee8c30a8.unit
func TestScanAnchorsLeavesParameterizedTestsUnresolved(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", `### Requirement: Demo
Verification-ID: req.demo.ffffffffffff
#### Scenario: Interpolated
Verification-ID: scn.demo.aaaaaaaaaaaa
#### Scenario: Table
Verification-ID: scn.demo.bbbbbbbbbbbb
#### Scenario: Literal template
Verification-ID: scn.demo.cccccccccccc
`)
	writeFixture(t, root, "tests/names.test.mts", "import test from \"node:test\";\n"+
		"const size = 2;\n"+
		"// @verifies scn.demo.aaaaaaaaaaaa\n"+
		"test(`adds ${size} todos`, () => {});\n"+
		"// @verifies scn.demo.bbbbbbbbbbbb\n"+
		"test.each([[1], [2]])(\"adds %i todos\", () => {});\n"+
		"// @verifies scn.demo.cccccccccccc\n"+
		"test(`adds todos`, () => {});\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	assertAnchorHasNoSelector(t, anchors, "scn.demo.aaaaaaaaaaaa")
	assertAnchorHasNoSelector(t, anchors, "scn.demo.bbbbbbbbbbbb")
	assertAnchor(t, anchors, "scn.demo.cccccccccccc", "tests/names.test.mts", "adds todos")

	original := runExactTest
	t.Cleanup(func() { runExactTest = original })
	runOneByOne(t)
	ran := make([]string, 0)
	runExactTest = func(_, _, selector string) (bool, bool, error) {
		ran = append(ran, selector)
		return true, true, nil
	}
	evidence, err := RunScenarioTests(root, "example", "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ran, []string{"adds todos"}) {
		t.Fatalf("tests run by a partial name: %v", ran)
	}
	unresolved := 0
	for _, execution := range evidence.Executions {
		if execution.Selector == nil && pointerValue(execution.Reason) == "target-not-resolved" {
			unresolved++
		}
	}
	if unresolved != 1 || evidence.Scenarios[0].Outcome != "failed" || evidence.Scenarios[1].Outcome != "failed" {
		t.Fatalf("parameterized tests were not reported as not selectable: %#v", evidence)
	}
}

// flowAnchor is the identity and flow metadata of one scanned anchor.
type flowAnchor struct {
	id, evidence, level, description string
	step                             int
}

// stepNumber is an optional step, or zero without one.
func stepNumber(step *int) int {
	if step == nil {
		return 0
	}
	return *step
}

func flowAnchors(anchors []Anchor) []flowAnchor {
	result := make([]flowAnchor, 0, len(anchors))
	for _, anchor := range anchors {
		result = append(result, flowAnchor{
			id: anchor.ID, evidence: anchor.EvidenceID, level: anchor.Level, description: anchor.Description,
			step: stepNumber(anchor.Step),
		})
	}
	return result
}

// @verifies scn.implementationflow.33bebf21ad25.unit
// @verifies scn.implementationflow.ab225370e27e.unit
// @verifies scn.implementationflow.c63091031885.unit
func TestParseBehavioralAnchorGrammar(t *testing.T) {
	for _, item := range []struct {
		name, comment string
		want          []flowAnchor
	}{
		{
			"first step", "// @implements req.checkout.123456789abc.1 Validate basket",
			[]flowAnchor{{id: "req.checkout.123456789abc", step: 1, description: "Validate basket"}},
		},
		{
			"second step", "// @implements req.checkout.123456789abc.2 Reserve inventory",
			[]flowAnchor{{id: "req.checkout.123456789abc", step: 2, description: "Reserve inventory"}},
		},
		{
			"third step", "// @implements req.checkout.123456789abc.3   Authorize payment  ",
			[]flowAnchor{{id: "req.checkout.123456789abc", step: 3, description: "Authorize payment"}},
		},
		{
			"large step", "// @implements req.checkout.123456789abc.10",
			[]flowAnchor{{id: "req.checkout.123456789abc", step: 10}},
		},
		{
			"legacy implementation", "// @implements req.checkout.123456789abc",
			[]flowAnchor{{id: "req.checkout.123456789abc"}},
		},
		{
			"legacy evidence", "// @verifies scn.checkout.abcdef012345.unit",
			[]flowAnchor{{id: "scn.checkout.abcdef012345", evidence: "scn.checkout.abcdef012345.unit", level: "unit"}},
		},
		{
			"described implementation", "// @implements req.checkout.123456789abc Coordinates checkout",
			[]flowAnchor{{id: "req.checkout.123456789abc", description: "Coordinates checkout"}},
		},
		{
			"described evidence", "// @verifies scn.checkout.abcdef012345.unit Covers the declined-card case",
			[]flowAnchor{{
				id: "scn.checkout.abcdef012345", evidence: "scn.checkout.abcdef012345.unit", level: "unit",
				description: "Covers the declined-card case",
			}},
		},
		{
			"evidence ordinal is not a step", "// @verifies scn.checkout.abcdef012345.unit.2 Second unit test",
			[]flowAnchor{{
				id: "scn.checkout.abcdef012345", evidence: "scn.checkout.abcdef012345.unit.2", level: "unit",
				description: "Second unit test",
			}},
		},
		{
			"two anchors on one line",
			"// @implements req.checkout.123456789abc.1 First @implements req.other.123456789abc",
			[]flowAnchor{
				{id: "req.checkout.123456789abc", step: 1, description: "First"},
				{id: "req.other.123456789abc"},
			},
		},
		{
			"description ends at the line", "/* @implements req.checkout.123456789abc.1 One\n * @implements " +
				"req.checkout.123456789abc.2\tTwo */",
			[]flowAnchor{
				{id: "req.checkout.123456789abc", step: 1, description: "One"},
				{id: "req.checkout.123456789abc", step: 2, description: "Two */"},
			},
		},
		{"not a behavioral identity", "// @implements ui.checkout.123456789abc.1 Screen", []flowAnchor{}},
	} {
		t.Run(item.name, func(t *testing.T) {
			matches := parseBehavioralAnchors(item.comment)
			anchors := make([]Anchor, 0, len(matches))
			for _, match := range matches {
				if !match.anchor.resolvable() {
					t.Fatalf("%q is invalid: %#v", item.comment, match.anchor)
				}
				anchors = append(anchors, match.anchor)
			}
			if got := flowAnchors(anchors); !slices.Equal(got, item.want) {
				t.Fatalf("%q =\n%#v\nwant\n%#v", item.comment, got, item.want)
			}
		})
	}

	root := fixtureRoot(t)
	writeFixture(t, root, "src/checkout.ts", "// @implements req.checkout.123456789abc.1 Validate basket\n"+
		"export function validateBasket() {}\n"+
		"// @implements req.checkout.123456789abc.2 Reserve inventory\n"+
		"export function reserveInventory() {}\n"+
		"// @implements req.checkout.123456789abc.3 Authorize payment\n"+
		"export function authorizePayment() {}\n"+
		"// @implements req.checkout.123456789abc\n"+
		"export function checkout() {}\n")
	writeFixture(t, root, "tests/checkout.test.ts", "// @verifies scn.checkout.abcdef012345.unit\n"+
		"test(\"checks out\", () => {})\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []flowAnchor{
		{id: "req.checkout.123456789abc", step: 1, description: "Validate basket"},
		{id: "req.checkout.123456789abc", step: 2, description: "Reserve inventory"},
		{id: "req.checkout.123456789abc", step: 3, description: "Authorize payment"},
		{id: "req.checkout.123456789abc"},
		{id: "scn.checkout.abcdef012345", evidence: "scn.checkout.abcdef012345.unit", level: "unit"},
	}
	if got := flowAnchors(anchors); !slices.Equal(got, want) {
		t.Fatalf("scanned anchors =\n%#v\nwant\n%#v", got, want)
	}
	for index, selector := range []string{"validateBasket", "reserveInventory", "authorizePayment", "checkout"} {
		if pointerValue(anchors[index].Selector) != selector {
			t.Fatalf("anchor %d selector = %v", index, pointerValue(anchors[index].Selector))
		}
	}
	// A legacy anchor serializes exactly as before: no step, no description.
	legacy, err := json.Marshal(anchors[3])
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"req.checkout.123456789abc","annotation":"implements","kind":"code","path":"src/checkout.ts",` +
		`"line":7,"selector":"checkout","declarationLine":8}`; string(legacy) != want {
		t.Fatalf("legacy anchor JSON = %s", legacy)
	}
}

// invalidFlowSuffixes are the step suffixes Stele rejects, including steps
// too large for int, which must not wrap to another step.
var invalidFlowSuffixes = []string{
	".0", ".01", ".-1", ".+1", ".2.extra", ".3rd", ".99999999999999999999",
	"." + strconv.FormatUint(uint64(math.MaxInt)+1, 10),
}

// @verifies scn.implementationflow.1f06b4fc2efd.unit
func TestParseRejectsAmbiguousStepSuffixes(t *testing.T) {
	for _, suffix := range invalidFlowSuffixes {
		matches := parseBehavioralAnchors("// @implements req.checkout.123456789abc" + suffix + " Described")
		if len(matches) != 1 {
			t.Fatalf("%s matches = %#v", suffix, matches)
		}
		anchor := matches[0].anchor
		if anchor.resolvable() || anchor.flowInvalid != "req.checkout.123456789abc"+suffix ||
			anchor.ID != "req.checkout.123456789abc" || anchor.Step != nil || anchor.EvidenceID != "" {
			t.Fatalf("%s anchor = %#v", suffix, anchor)
		}
	}
	// The largest int is still a step, and 64-bit builds accept steps past 32 bits.
	largest := []string{strconv.Itoa(math.MaxInt)}
	if strconv.IntSize == 64 {
		largest = append(largest, "2147483648")
	}
	for _, step := range largest {
		if matches := parseBehavioralAnchors("// @implements req.checkout.123456789abc." + step); len(matches) != 1 ||
			strconv.Itoa(stepNumber(matches[0].anchor.Step)) != step {
			t.Fatalf("step %s = %#v", step, matches)
		}
	}
	// Evidence anchors keep their full evidence grammar and are never invalid flows.
	if matches := parseBehavioralAnchors("// @verifies scn.checkout.abcdef012345.0"); len(matches) != 1 ||
		!matches[0].anchor.resolvable() {
		t.Fatalf("evidence anchor = %#v", matches)
	}

	root := fixtureRoot(t)
	source := strings.Builder{}
	for index, suffix := range invalidFlowSuffixes {
		source.WriteString("// @implements req.checkout.123456789abc" + suffix + "\n")
		source.WriteString("export function step" + string(rune('a'+index)) + "() {}\n")
	}
	overflow := invalidFlowSuffixes[len(invalidFlowSuffixes)-1]
	source.WriteString("// @implements req.checkout.123456789abc.99999999999999999999 @implements " +
		"req.checkout.123456789abc" + overflow + "\nexport function overflow() {}\n")
	writeFixture(t, root, "src/checkout.ts", source.String())
	scanned, err := scanAnchors(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(scanned) != len(invalidFlowSuffixes)+2 || len(flowInvalidAnchors(scanned)) != len(scanned) {
		t.Fatalf("scanned = %#v", scanned)
	}
	if resolved, err := ScanAnchors(root); err != nil || len(resolved) != 0 {
		t.Fatalf("ScanAnchors resolved invalid flow anchors: %#v, %v", resolved, err)
	}
}

// @verifies scn.tsanchors.273bfac7ed26.unit
func TestScanAnchorsBindsStackedFlowsToOneDeclaration(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/checkout.ts", "// @implements req.checkout.123456789abc.2 Reserve inventory\n"+
		"// @implements req.payment.abcdef012345.1 Authorize the card\n"+
		"export function reserveAndAuthorize() {}\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []flowAnchor{
		{id: "req.checkout.123456789abc", step: 2, description: "Reserve inventory"},
		{id: "req.payment.abcdef012345", step: 1, description: "Authorize the card"},
	}
	if got := flowAnchors(anchors); !slices.Equal(got, want) {
		t.Fatalf("anchors =\n%#v\nwant\n%#v", got, want)
	}
	for _, anchor := range anchors {
		if pointerValue(anchor.Selector) != "reserveAndAuthorize" || anchor.DeclarationLine == nil ||
			*anchor.DeclarationLine != 3 {
			t.Fatalf("anchor is not bound to the function: %#v", anchor)
		}
	}
}

// @verifies scn.tsanchors.f39ae9632175.unit
func TestScanAnchorsIgnoresDescribedAnchorTextInStrings(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/strings.ts", "const single = '// @implements req.demo.111111111111.1 In a string';\n"+
		"const template = `\n// @implements req.demo.111111111111.2 In a template\n`;\n"+
		"const described = \"@verifies scn.demo.222222222222.unit Described\";\n"+
		"// @implements req.demo.111111111111.3 In a comment\n"+
		"export function real() {}\n")
	writeFixture(t, root, "tests/strings.test.ts",
		"const text = \"// @verifies scn.demo.222222222222.unit In a string\";\n"+
			"// @verifies scn.demo.222222222222.unit In a comment\n"+
			"test(\"real\", () => {})\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []flowAnchor{
		{id: "req.demo.111111111111", step: 3, description: "In a comment"},
		{
			id: "scn.demo.222222222222", evidence: "scn.demo.222222222222.unit", level: "unit",
			description: "In a comment",
		},
	}
	if got := flowAnchors(anchors); !slices.Equal(got, want) {
		t.Fatalf("anchors =\n%#v\nwant\n%#v", got, want)
	}
	assertAnchor(t, anchors, "req.demo.111111111111", "src/strings.ts", "real")
	assertAnchor(t, anchors, "scn.demo.222222222222", "tests/strings.test.ts", "real")
}
