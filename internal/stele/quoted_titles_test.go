package stele

import (
	"path/filepath"
	"strings"
	"testing"
)

// @verifies scn.tsanchors.9d13fb101ff4.unit
func TestScanAnchorsReadsQuotedTitles(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", titlePathRunners)
	writeFixture(t, root, "tests/contract.test.ts", `import { it } from "node:test";
// @verifies scn.demo.000000000001
it("shows the resident's contract", () => {});
// @verifies scn.demo.000000000002
it('shows the \'draft\' badge', () => {});
// @verifies scn.demo.000000000003
test(`+"`"+`quotes "double" and 'single' \`+"`"+`tick\`+"`"+``+"`"+`, () => {});
// @verifies scn.demo.000000000004
it(
  "lists the member's listings",
  () => {},
);
// @verifies scn.demo.000000000005
it("escapes \\ a backslash, a \"quote\", and a\ttab", () => {});
// @verifies scn.demo.000000000006
it("", () => {});
// @verifies scn.demo.000000000007
it("hex \x41 escape", () => {});
// @verifies scn.demo.000000000008
it("continues \
on the next line", () => {});
// @verifies scn.demo.000000000009
it("never ends, () => {});
`)
	writeFixture(t, root, "tests/unit/watchlist.test.tsx", `import { describe, it } from "vitest";
describe("the member's watchlist", () => {
  // @verifies scn.demo.00000000000a
  it('shows "saved" listings', () => {});
});
// @verifies scn.demo.00000000000b
describe(`+"`"+`the ${name} block`+"`"+`, () => {});
`)
	wantSelectors(t, scanTestAnchors(t, root), map[string]string{
		"scn.demo.000000000001": "shows the resident's contract",
		"scn.demo.000000000002": "shows the 'draft' badge",
		"scn.demo.000000000003": "quotes \"double\" and 'single' `tick`",
		"scn.demo.000000000004": "lists the member's listings",
		"scn.demo.000000000005": "escapes \\ a backslash, a \"quote\", and a\ttab",
		"scn.demo.000000000006": "<none>",
		"scn.demo.000000000007": "<none>",
		"scn.demo.000000000008": "<none>",
		"scn.demo.000000000009": "<none>",
		"scn.demo.00000000000a": "the member's watchlist shows \"saved\" listings",
		"scn.demo.00000000000b": "<none>",
	})
	for escaped, name := range map[string]string{
		`the resident's \# 2 \\ back`: `the resident's # 2 \ back`,
		`plain`:                       `plain`,
		`trailing \`:                  `trailing \`,
		`other \n escape`:             `other \n escape`,
	} {
		if got := unescapeTAPName(escaped); got != name {
			t.Errorf("unescapeTAPName(%q) = %q, want %q", escaped, got, name)
		}
	}
}

// @verifies scn.tsanchors.c8f952c6dcbb.integration
func TestNodeRunsTitlesWithQuotesAndHashes(t *testing.T) {
	root := fixtureRoot(t)
	identity := scenarioIdentity(1)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", crashSpec(identity))
	writeFixture(t, root, "tests/contract.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+identity+"\n"+
		"test(\"shows the resident's \\\"contract\\\" # 2\", () => {});\n")
	outcomes, _, _ := runnerOutcomes(t, root, 0)
	wantOutcomes(t, outcomes, map[string]string{`shows the resident's "contract" # 2`: "passed:"})
}

// @verifies scn.tsanchors.2b2f3b83692c.integration
func TestVitestRunsTitlesWithApostrophes(t *testing.T) {
	identity := scenarioIdentity(1)
	modules := runnerNodeModules(t)
	root := runnerProject(t, `[{"runner":"vitest","match":["packages/**/*.test.ts"],`+
		`"command":["`+filepath.Join(modules, ".bin", "vitest")+`","run"]}]`, identity)
	writeFixture(t, root, "packages/page/package.json", `{"name":"page","type":"module"}`)
	writeFixture(t, root, "packages/page/src/page.test.ts", "import { describe, expect, it } from \"vitest\";\n"+
		"describe(\"the member's page\", () => {\n"+
		"  // @verifies "+identity+"\n"+
		"  it(\"shows the resident's contract\", () => { expect(1).toBe(1); });\n});\n")
	outcomes, _, output := runnerOutcomes(t, root, 0)
	wantOutcomes(t, outcomes, map[string]string{"the member's page shows the resident's contract": "passed:"})
	if strings.Contains(output, "test-not-executed") {
		t.Fatal(output)
	}
}
