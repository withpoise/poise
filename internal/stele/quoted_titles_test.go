package stele

import (
	"path/filepath"
	"strings"
	"testing"
)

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
