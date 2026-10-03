package stele

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// keepFixture is a change whose four scenarios each have one test: test b
// imports src/price.mts, and every requirement is implemented in src/cart.mts.
func keepFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/keep/spec.md", `## ADDED Requirements
### Requirement: Keep
Verification-ID: req.keep.eeeeeeeeeeee
#### Scenario: A
Verification-ID: scn.keep.aaaaaaaaaaaa
#### Scenario: B
Verification-ID: scn.keep.bbbbbbbbbbbb
#### Scenario: C
Verification-ID: scn.keep.cccccccccccc
#### Scenario: D
Verification-ID: scn.keep.dddddddddddd
`)
	writeFixture(t, root, "src/cart.mts", "// @implements req.keep.eeeeeeeeeeee\nexport const cart = 1;\n")
	writeFixture(t, root, "src/price.mts", "export const price = 1;\n")
	writeEvidenceTest(t, root, "tests/a.test.mts", "scn.keep.aaaaaaaaaaaa.unit", "a")
	writeFixture(t, root, "tests/b.test.mts", "import test from \"node:test\";\n"+
		"import { price } from \"../src/price.mts\";\n"+
		"// @verifies scn.keep.bbbbbbbbbbbb.unit\n"+
		"void test(\"b\", () => { void price; });\n")
	writeEvidenceTest(t, root, "tests/c.test.mts", "scn.keep.cccccccccccc.unit", "c")
	writeEvidenceTest(t, root, "tests/d.test.mts", "scn.keep.dddddddddddd.unit", "d")
	return root
}

// executionJSON is the stored execution of a selector, as written.
func executionJSON(t *testing.T, root, selector string) string {
	t.Helper()
	for _, execution := range storedEvidence(t, root).Executions {
		if pointerValue(execution.Selector) == selector {
			encoded, _ := json.Marshal(execution)
			return string(encoded)
		}
	}
	t.Fatalf("no execution of %s", selector)
	return ""
}

// keepRunOnce records a first run of the keep fixture, with test c failing,
// then changes what tests b and d depend on.
func keepRunOnce(t *testing.T) (string, string) {
	t.Helper()
	root := keepFixture(t)
	recordTests(t, "c")
	if code, stdout, _ := runCommand(t, "test", "--change", "example", "--root", root); code != 1 {
		t.Fatalf("first run = %d:\n%s", code, stdout)
	}
	before := executionJSON(t, root, "a")
	writeFixture(t, root, "src/price.mts", "export const price = 2;\n")
	writeFixture(t, root, "tests/d.test.mts", "import test from \"node:test\";\n"+
		"// @verifies scn.keep.dddddddddddd.unit\n"+
		"// @verifies scn.keep.dddddddddddd.integration\n"+
		"void test(\"d\", () => {});\n")
	return root, before
}

// @verifies scn.execution.31edcff8dabc.unit
func TestAScopeRunKeepsCurrentPassingResultsAndRunsTheRest(t *testing.T) {
	root, before := keepRunOnce(t)
	ran := recordTests(t)
	code, stdout, _ := runCommand(t, "test", "--change", "example", "--root", root)
	if slices.Sort(*ran); code != 0 || !slices.Equal(*ran, []string{"b", "c", "d"}) {
		t.Fatalf("second run = %d, ran %v:\n%s", code, *ran, stdout)
	}
	if after := executionJSON(t, root, "a"); after != before {
		t.Fatalf("the kept execution changed:\n%s\n%s", before, after)
	}
	if !strings.Contains(stdout, "4/4 passed · 1 kept") {
		t.Fatalf("the report does not name the kept result:\n%s", stdout)
	}
	if outcome := scenarioOutcome(storedEvidence(t, root), "scn.keep.aaaaaaaaaaaa"); outcome != "passed" {
		t.Fatalf("scenario a = %s", outcome)
	}
}

func TestOldOrMissingEvidenceKeepsNothing(t *testing.T) {
	groups := []testGroup{{Key: testGroupKey{Path: "tests/a.test.mts", Selector: "a"}}}
	run, kept := keptResults(groups, Evidence{SchemaVersion: 4, Executions: []TestExecution{{
		Path: "tests/a.test.mts", Selector: stringPointer("a"), Outcome: "passed",
	}}}, recordedInputs{})
	if len(run) != 1 || len(kept) != 0 {
		t.Fatalf("run %v, kept %v", run, kept)
	}
}

// @verifies scn.execution.9e5bff2455c9.unit
func TestForceRunsEveryTestAgain(t *testing.T) {
	root, _ := keepRunOnce(t)
	ran := recordTests(t)
	code, stdout, _ := runCommand(t, "test", "--change", "example", "--force", "--root", root)
	if slices.Sort(*ran); code != 0 || !slices.Equal(*ran, []string{"a", "b", "c", "d"}) {
		t.Fatalf("forced run = %d, ran %v:\n%s", code, *ran, stdout)
	}
	if strings.Contains(stdout, "kept") {
		t.Fatalf("a forced run kept results:\n%s", stdout)
	}
}

// @verifies scn.execution.479c1e104077.unit
func TestANamedTestRunsEvenWhenItsResultIsCurrent(t *testing.T) {
	root, _ := keepRunOnce(t)
	ran := recordTests(t)
	code, stdout, _ := runCommand(t, "test", "scn.keep.aaaaaaaaaaaa.unit", "--change", "example", "--root", root)
	if code != 0 || !slices.Equal(*ran, []string{"a"}) {
		t.Fatalf("named run = %d, ran %v:\n%s", code, *ran, stdout)
	}
}

// @verifies scn.execution.0bd38eebe62d.unit
func TestAllScopesRunASharedTestOnce(t *testing.T) {
	root := fixtureRoot(t)
	for _, change := range []struct{ name, requirement, scenario string }{
		{"alpha", "req.alpha.aaaaaaaaaaaa", "scn.alpha.bbbbbbbbbbbb"},
		{"beta", "req.beta.cccccccccccc", "scn.beta.dddddddddddd"},
	} {
		writeFixture(t, root, "openspec/changes/"+change.name+"/specs/"+change.name+"/spec.md",
			"## ADDED Requirements\n### Requirement: "+change.name+"\nVerification-ID: "+change.requirement+"\n"+
				"#### Scenario: "+change.name+" works\nVerification-ID: "+change.scenario+"\n")
	}
	writeFixture(t, root, "src/shared.mts", "// @implements req.alpha.aaaaaaaaaaaa\n"+
		"// @implements req.beta.cccccccccccc\nexport const shared = 1;\n")
	writeFixture(t, root, "tests/shared.test.mts", "import test from \"node:test\";\n"+
		"// @verifies scn.alpha.bbbbbbbbbbbb.unit\n"+
		"// @verifies scn.beta.dddddddddddd.unit\n"+
		"void test(\"shared\", () => {});\n")
	ran := recordTests(t)
	_, stdout, stderr := runCommand(t, "validate", "--all", "--root", root)
	if !slices.Equal(*ran, []string{"shared"}) {
		t.Fatalf("ran %v:\n%s", *ran, stdout)
	}
	stored := storedEvidence(t, root)
	for _, id := range []string{"scn.alpha.bbbbbbbbbbbb", "scn.beta.dddddddddddd"} {
		if outcome := scenarioOutcome(stored, id); outcome != "passed" {
			t.Fatalf("%s = %s: %#v", id, outcome, stored.Scenarios)
		}
	}
	if !strings.Contains(stdout, "1 kept") || !strings.Contains(stderr, "[change beta 2/2] kept 1 current result") {
		t.Fatalf("the second scope does not report the kept result:\n%s\n%s", stdout, stderr)
	}
}

func TestAKeptResultIgnoresNestedProjects(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "go.mod", "module example.com/fixture\n\ngo 1.22\n")
	writeFixture(t, root, "openspec/changes/example/specs/keep/spec.md", "## ADDED Requirements\n"+
		"### Requirement: Keep\nVerification-ID: req.keep.eeeeeeeeeeee\n"+
		"#### Scenario: A\nVerification-ID: scn.keep.aaaaaaaaaaaa\n")
	writeFixture(t, root, "internal/pkg/pkg_test.go", "package pkg\n\nimport \"testing\"\n\n"+
		"// @verifies scn.keep.aaaaaaaaaaaa.unit\nfunc TestKeeps(t *testing.T) {}\n")
	writeFixture(t, root, "internal/pkg/testdata/input.txt", "one\n")
	writeFixture(t, root, "internal/pkg/fixture/stele.config.json", `{"schemaVersion": 1, "adapter": "openspec"}`)
	writeFixture(t, root, "internal/pkg/fixture/notes.md", "one\n")
	ran := recordTests(t)
	run := func() {
		t.Helper()
		if code, stdout, _ := runCommand(t, "test", "--change", "example", "--root", root); code != 0 {
			t.Fatalf("test = %d:\n%s", code, stdout)
		}
	}
	run()
	writeFixture(t, root, "internal/pkg/fixture/notes.md", "two\n")
	run()
	if !slices.Equal(*ran, []string{"TestKeeps"}) {
		t.Fatalf("a nested project's file made the test run again: %v", *ran)
	}
	writeFixture(t, root, "internal/pkg/testdata/input.txt", "two\n")
	run()
	if !slices.Equal(*ran, []string{"TestKeeps", "TestKeeps"}) {
		t.Fatalf("a changed testdata file kept the result: %v", *ran)
	}
}
