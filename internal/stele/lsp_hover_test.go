package stele

import (
	"encoding/json"
	"strings"
	"testing"
)

// lspCurrentSpec declares requirement aaaa and scenario bbbb in the current
// specifications.
const lspCurrentSpec = `<!-- stele: spec v1 -->
# Demo

## Requirements

### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa

The system SHALL return the value that was stored last.

#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb

- **WHEN** a value is stored
- **THEN** it is returned
`

// lspSpecsFixture returns current specifications with an implementation
// anchor on line 1 of src/demo.mts.
func lspSpecsFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/demo/spec.md", lspCurrentSpec)
	writeFixture(t, root, "src/demo.mts",
		"// @implements "+"req.demo.aaaaaaaaaaaa\nexport function value() { return 1; }\n")
	writeFixture(t, root, "package.json", "{\"type\":\"module\"}\n")
	return root
}

// lspStoredEvidence writes an evidence file with one execution of the unit
// test of the fixture, recorded with other inputs.
func lspStoredEvidence(t *testing.T, root, outcome, digest string) {
	t.Helper()
	writeRecordedNow(t, root, `{"schemaVersion":3,"runner":"node","testedRevision":"r",`+
		`"inputDigest":"`+digest+`","outcome":"`+outcome+`",`+
		`"scenarios":[{"id":"scn.demo.bbbbbbbbbbbb","outcome":"`+outcome+`"}],`+
		`"executions":[{"path":"tests/value.test.mts","selector":"returns the value",`+
		`"scenarioIds":["scn.demo.bbbbbbbbbbbb"],"evidenceIds":["scn.demo.bbbbbbbbbbbb.unit"],`+
		`"outcome":"`+outcome+`","reason":null,"inputDigest":"`+digest+`"}]}`+"\n")
}

// hoverAt returns the hover at a position, or "" when there is none.
func hoverAt(t *testing.T, client *lspTestClient, root, relative string, line, character int) (string, string) {
	t.Helper()
	response := client.request("textDocument/hover", position(root, relative, line, character))
	var hover *lspHover
	client.result(response, &hover)
	if hover == nil {
		return "", ""
	}
	return hover.Contents.Kind, hover.Contents.Value
}

func requireLines(t *testing.T, text string, lines ...string) {
	t.Helper()
	for _, line := range lines {
		if !strings.Contains("\n"+text+"\n", "\n"+line+"\n") {
			t.Fatalf("missing line %q in:\n%s", line, text)
		}
	}
}

// @verifies scn.languageserver.59068d53a952.unit
func TestLSPHoverImplementationAnchor(t *testing.T) {
	root := lspSpecsFixture(t)
	client := openLSP(t, root, lspCapabilities())
	kind, text := hoverAt(t, client, root, "src/demo.mts", 0, 20)
	if kind != "markdown" {
		t.Fatalf("kind = %q", kind)
	}
	requireLines(t, text, "**Requirement:** Return value · `specs`",
		"The system SHALL return the value that was stored last.")
}

// @verifies scn.languageserver.015bb7af18f8.unit
func TestLSPHoverEvidenceAnchor(t *testing.T) {
	root := lspFixture(t)
	lspStoredEvidence(t, root, "passed", "an-older-digest")
	client := openLSP(t, root, lspCapabilities())
	_, text := hoverAt(t, client, root, "tests/value.test.mts", 1, 20)
	requireLines(t, text, "**Scenario:** Value is returned · `example`",
		"- **WHEN** a value is stored", "- **THEN** it is returned",
		"`unit` · approved · passed (stale: recorded before scoped inputs (evidence schema 3))")
}

// @verifies scn.languageserver.5c3579497b2b.unit
func TestLSPHoverRendersStepsAsACard(t *testing.T) {
	root := lspFixture(t)
	writeFixture(t, root, lspChangeSpec, strings.Replace(evidenceSpec,
		"- **WHEN** a value is stored\n- **THEN** it is returned\n",
		"- **WHEN** a value is stored\n  and saved twice\n- **THEN** it is returned\n"+
			"- **AND** the log is empty\n- the cache stays warm\n", 1))
	client := openLSP(t, root, lspCapabilities())
	_, text := hoverAt(t, client, root, "tests/value.test.mts", 1, 20)
	requireLines(t, text, "- **WHEN** a value is stored and saved twice\n- **THEN** it is returned\n"+
		"- **AND** the log is empty\n- the cache stays warm")
	_, plain := hoverAt(t, startedPlain(t, root), root, "tests/value.test.mts", 1, 20)
	requireLines(t, plain, "WHEN a value is stored and saved twice\nTHEN it is returned\n"+
		"AND the log is empty\nthe cache stays warm")
}

// startedPlain opens a session whose client declares no hover formats.
func startedPlain(t *testing.T, root string) *lspTestClient {
	t.Helper()
	return openLSP(t, root, map[string]any{})
}

// @verifies scn.languageserver.aa36d54d66ec.unit
func TestLSPHoverScenarioHeading(t *testing.T) {
	root := lspFixture(t)
	writeFixture(t, root, "tests/e2e/value.test.mts", "export const nothing = 1;\n")
	client := openLSP(t, root, lspCapabilities())
	_, text := hoverAt(t, client, root, lspChangeSpec, 8, 5)
	requireLines(t, text, "**Scenario:** Value is returned · `example`", "**Tests**",
		"- `unit` · approved · not run — `tests/value.test.mts:2` returns the value",
		"- `e2e` · approved · planned, no test")
	_, fromIdentity := hoverAt(t, client, root, lspChangeSpec, 9, 5)
	if fromIdentity != text {
		t.Fatalf("Verification-ID hover = %q, heading hover = %q", fromIdentity, text)
	}
}

// @verifies scn.languageserver.cd81e42944ee.unit
func TestLSPHoverShowsBothScopes(t *testing.T) {
	root := lspFixture(t)
	writeFixture(t, root, "openspec/specs/demo/spec.md", lspCurrentSpec)
	client := openLSP(t, root, lspCapabilities())
	_, text := hoverAt(t, client, root, "src/demo.mts", 0, 20)
	requireLines(t, text, "**Requirement:** Return value · `specs`",
		"The system SHALL return the value that was stored last.",
		"**Requirement:** Return value · `example`", "The system SHALL return the stored value.")
	if strings.Index(text, "`specs`") > strings.Index(text, "`example`") {
		t.Fatalf("scopes out of order:\n%s", text)
	}
}

// @verifies scn.languageserver.62861d0e5875.unit
func TestLSPHoverFallsBackToPlainText(t *testing.T) {
	root := lspFixture(t)
	lspStoredEvidence(t, root, "passed", "an-older-digest")
	kind, text := hoverAt(t, startedPlain(t, root), root, "tests/value.test.mts", 1, 20)
	if kind != "plaintext" || strings.Contains(text, "**") || strings.Contains(text, "`") {
		t.Fatalf("plain hover = %q %q", kind, text)
	}
	requireLines(t, text, "Scenario: Value is returned · example", "WHEN a value is stored",
		"THEN it is returned", "unit · approved · passed (stale: recorded before scoped inputs (evidence schema 3))")
}

func TestLSPHoverRequirementHeadingAndMisses(t *testing.T) {
	root := lspFixture(t)
	writeFixture(t, root, "src/extra.mts", "// @implements "+"req.demo.000000000000\nexport function extra() {}\n"+
		"export const text = \"@implements "+"req.demo.aaaaaaaaaaaa\";\n")
	writeFixture(t, root, "tests/bare.test.mts", "import test from \"node:test\";\n// @verifies "+
		"scn.demo.cccccccccccc\nvoid test(\"reports\", () => {});\n")
	client := openLSP(t, root, lspCapabilities())
	_, text := hoverAt(t, client, root, lspChangeSpec, 3, 5)
	requireLines(t, text, "**Implementations**", "- `src/demo.mts:1` value",
		"- Value is returned: `unit` · approved · not run — `tests/value.test.mts:2` returns the value",
		"- Missing value is reported: `unit` · unapproved · planned, no test")
	_, bare := hoverAt(t, client, root, "tests/bare.test.mts", 1, 20)
	if !strings.Contains(bare, "Missing value is reported") || strings.Contains(bare, "---") {
		t.Fatalf("bare scenario anchor hover = %q", bare)
	}
	for _, miss := range []struct {
		path            string
		line, character int
	}{
		{"src/extra.mts", 0, 20},
		{"src/extra.mts", 2, 30},
		{"src/extra.mts", 1, 0},
		{"src/extra.mts", 40, 0},
		{"src/missing.mts", 0, 0},
		{"README.md", 0, 0},
	} {
		if _, text := hoverAt(t, client, root, miss.path, miss.line, miss.character); text != "" {
			t.Fatalf("hover %s:%d = %q", miss.path, miss.line, text)
		}
	}
	response := client.request("textDocument/hover", map[string]any{
		"textDocument": map[string]string{"uri": "untitled:1"}, "position": map[string]int{},
	})
	if string(response.Result) != "null" {
		t.Fatalf("hover of an untitled document = %s", response.Result)
	}
}

func TestLSPHoverWithoutSteps(t *testing.T) {
	card := &lspCard{markdown: true}
	scenarioCard(card, IndexScenario{Title: "Raw", Scope: "specs", Text: "Some text."})
	evidenceLines(card, IndexScenario{}, "")
	if text := card.String(); !strings.Contains(text, "Some text.") ||
		!strings.Contains(text, "- no planned evidence or tests") {
		t.Fatalf("card = %q", text)
	}
	if approvalLabel("stale") != "approval stale" || approvalLabel("v1") != "v1 plan" {
		t.Fatal("approval labels")
	}
	content, _ := json.Marshal(lspHover{})
	if !strings.Contains(string(content), `"range"`) {
		t.Fatalf("hover = %s", content)
	}
}

func TestLSPHoverScenarioInTwoScopesAndUnimplementedRequirement(t *testing.T) {
	root := lspFixture(t)
	writeFixture(t, root, "openspec/specs/demo/spec.md", lspCurrentSpec)
	writeFixture(t, root, "src/demo.mts", "export function value() { return 1; }\n")
	client := openLSP(t, root, lspCapabilities())
	_, text := hoverAt(t, client, root, "tests/value.test.mts", 1, 20)
	if strings.Count(text, "**Scenario:** Value is returned") != 2 || !strings.Contains(text, "\n---\n") {
		t.Fatalf("scenario hover in two scopes = %q", text)
	}
	_, heading := hoverAt(t, client, root, "openspec/specs/demo/spec.md", 5, 4)
	requireLines(t, heading, "**Implementations**", "none yet")
}

// lspFlowFixture returns lspFixture whose requirement has steps 1 and 3,
// two contributors at step 2, a described unnumbered contributor, and a
// plain implementation. Step 3 has no description.
func lspFlowFixture(t *testing.T) string {
	t.Helper()
	root := lspFixture(t)
	writeFixture(t, root, "src/demo.mts", "// @implements req.demo.aaaaaaaaaaaa.3\n"+
		"export function value() { return 1; }\n")
	writeFixture(t, root, "src/store.mts", "// @implements req.demo.aaaaaaaaaaaa.2 Look up the stored value\n"+
		"export function lookUp() {}\n"+
		"// @implements req.demo.aaaaaaaaaaaa.1 Accept the request\n"+
		"export function accept() {}\n")
	writeFixture(t, root, "src/cache.mts", "// @implements req.demo.aaaaaaaaaaaa.2 Check the cache\n"+
		"export function check() {}\n"+
		"// @implements req.demo.aaaaaaaaaaaa Coordinates the read\n"+
		"export function read() {}\n"+
		"// @implements req.demo.aaaaaaaaaaaa\n"+
		"export function plain() {}\n")
	return root
}

// @verifies scn.languageserver.a73f2c02b07d.unit
func TestLSPHoverShowsARequirementsImplementationFlow(t *testing.T) {
	root := lspFlowFixture(t)
	_, text := hoverAt(t, openLSP(t, root, lspCapabilities()), root, lspChangeSpec, 3, 5)
	want := strings.Join([]string{
		"**Verification-ID:** `req.demo.aaaaaaaaaaaa`",
		"",
		"**Requirement:** Return value · `example`",
		"",
		"The system SHALL return the stored value.",
		"",
		"---",
		"",
		"**Implementation flow**",
		"- **Step 1**",
		"  - Accept the request — `src/store.mts:3` accept",
		"- **Step 2**",
		"  - Check the cache — `src/cache.mts:1` check",
		"  - Look up the stored value — `src/store.mts:1` lookUp",
		"- **Step 3**",
		"  - `src/demo.mts:1` value",
		"- **Unnumbered**",
		"  - Coordinates the read — `src/cache.mts:3` read",
		"",
		"**Other implementations**",
		"- `src/cache.mts:5` plain",
		"",
		"**Tests**",
		"- Value is returned: `unit` · approved · not run — `tests/value.test.mts:2` returns the value",
		"- Value is returned: `e2e` · approved · not run — `tests/e2e/value.test.mts:2` shows the value",
		"- Missing value is reported: `unit` · unapproved · planned, no test",
	}, "\n")
	if text != want {
		t.Fatalf("hover =\n%s\nwant\n%s", text, want)
	}
	_, plain := hoverAt(t, startedPlain(t, root), root, lspChangeSpec, 3, 5)
	requireLines(t, plain, "Implementation flow", "- Step 2", "  - Check the cache — src/cache.mts:1 check")
}

// @verifies scn.languageserver.383f28b505fc.unit
func TestLSPHoverShowsAnAnchorsStep(t *testing.T) {
	root := lspFlowFixture(t)
	client := openLSP(t, root, lspCapabilities())
	response := client.request("textDocument/hover", position(root, "src/store.mts", 0, 38))
	var hover lspHover
	client.result(response, &hover)
	want := "**Requirement:** Return value · `example`\n\nThe system SHALL return the stored value.\n\n---\n\n" +
		"**Step 2** · Look up the stored value"
	if hover.Contents.Value != want || hover.Range.Start.Character != 15 ||
		hover.Range.End.Character != 15+len("req.demo.aaaaaaaaaaaa.2") {
		t.Fatalf("hover = %#v, want\n%s", hover, want)
	}
	// Two anchors for the requirement on one line each show their own step.
	line := "// @implements req.demo.aaaaaaaaaaaa.4 Validate @implements req.demo.aaaaaaaaaaaa.5 Persist"
	writeFixture(t, root, "src/pair.mts", line+"\nexport function pair() {}\n")
	client = openLSP(t, root, lspCapabilities())
	second := strings.LastIndex(line, "req.demo")
	for _, want := range []struct {
		character int
		text      string
	}{{20, "**Step 4** · Validate"}, {second + 5, "**Step 5** · Persist"}, {second + 22, "**Step 5** · Persist"}} {
		_, text := hoverAt(t, client, root, "src/pair.mts", 0, want.character)
		if !strings.HasSuffix(text, "---\n\n"+want.text) {
			t.Fatalf("hover at %d = %q, want %s", want.character, text, want.text)
		}
	}
	_, described := hoverAt(t, client, root, "src/cache.mts", 2, 20)
	requireLines(t, described, "The system SHALL return the stored value.", "Coordinates the read")
	_, plain := hoverAt(t, client, root, "src/cache.mts", 4, 20)
	if strings.Contains(plain, "---") || !strings.Contains(plain, "Return value") {
		t.Fatalf("hover of a plain anchor = %q", plain)
	}
}
