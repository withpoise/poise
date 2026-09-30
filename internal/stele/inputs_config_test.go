package stele

import (
	"strings"
	"testing"
)

// @verifies scn.execution.d72cff03cfa1.unit
func TestADeclaredFixtureIsAnInput(t *testing.T) {
	root, _ := scopedProject(t, map[string]any{
		"inputs": []any{map[string]any{"tests": []string{"tests/**/*.test.ts"}, "files": []string{"fixtures/**"}}},
	})
	writeFixture(t, root, "fixtures/cart.json", "[1]\n")
	writeFixture(t, root, "tests/cart.test.ts", "function testCart() {}\n")
	writeFixture(t, root, "checks/other.test.ts", "function testOther() {}\n")
	evidence := ranNow(t, root, TestExecution{Path: "tests/cart.test.ts"}, TestExecution{Path: "checks/other.test.ts"})
	writeFixture(t, root, "fixtures/cart.json", "[2]\n")
	freshness := judgedNow(t, root, evidence)
	matching, other := evidence.Executions[0], evidence.Executions[1]
	if reason := freshness.reason(matching); reason == nil || reason.summary() != "stale: fixtures/cart.json changed" {
		t.Fatalf("matching reason = %#v", reason)
	}
	if freshness.stale(other) {
		t.Fatalf("other reason = %#v", freshness.reason(other))
	}
}

// @verifies scn.execution.0ff37a37b8f5.unit
func TestDeclaredInputsScopeEndToEndEvidence(t *testing.T) {
	root, _ := scopedProject(t, map[string]any{
		"inputs": []any{map[string]any{"tests": []string{"e2e/**"}, "files": []string{
			"apps/web/**", "docker-compose.yml",
		}}},
	})
	writeFixture(t, root, "apps/web/src/App.tsx", "function App() {}\n")
	writeFixture(t, root, "apps/api/server.ts", "function serve() {}\n")
	writeFixture(t, root, "docker-compose.yml", "services: {}\n")
	writeFixture(t, root, "e2e/checkout.test.ts", "function testCheckout() {}\n")
	evidence := ranNow(t, root, TestExecution{Path: "e2e/checkout.test.ts", EndToEnd: true})
	execution := evidence.Executions[0]
	set := inputSetOf(t, evidence, execution)
	if set.Scope != inputScopeScoped || set.Files["apps/web/src/App.tsx"] == "" ||
		set.Files["docker-compose.yml"] == "" {
		t.Fatalf("input set = %#v", set)
	}
	writeFixture(t, root, "apps/api/server.ts", "function serve() { return 1; }\n")
	if freshness := judgedNow(t, root, evidence); freshness.stale(execution) {
		t.Fatalf("an undeclared file made it stale: %#v", freshness.reason(execution))
	}
	writeFixture(t, root, "apps/web/src/App.tsx", "function App() { return 1; }\n")
	if reason := judgedNow(t, root, evidence).reason(execution); reason == nil ||
		reason.summary() != "stale: apps/web/src/App.tsx changed" {
		t.Fatalf("reason = %#v", reason)
	}
}

// @verifies scn.execution.e47c6fd4b1e6.unit
func TestInvalidInputsEntriesStopEveryCommand(t *testing.T) {
	root := languagesFixture(t)
	for _, item := range []struct {
		inputs  string
		problem string
	}{
		{`{"tests":["tests/**"],"files":[]}`, "inputs[0]: files must list at least one glob pattern"},
		{`{"tests":["tests/**"],"files":["../shared/**"]}`, "inputs[0]: invalid files pattern \"../shared/**\""},
		{`{"tests":["/tests/**"],"files":["a"]}`, "inputs[0]: invalid tests pattern \"/tests/**\""},
		{`{"tests":[],"files":["a"]}`, "inputs[0]: tests must list at least one glob pattern"},
		{`{"tests":["a"],"files":["b"],"exclude":["c"]}`, `inputs[0]: unknown field "exclude"`},
		{`{"tests":"a","files":["b"]}`, "inputs[0]: cannot unmarshal"},
	} {
		writeFixture(t, root, "stele.config.json", `{"inputs":[`+item.inputs+`]}`)
		code, _, stderr := runCommand(t, "verify", "--root", root, "--change", "example")
		if code != 2 || !strings.Contains(stderr, "invalid inputs in stele.config.json: "+item.problem) {
			t.Fatalf("%s = %d, %q", item.inputs, code, stderr)
		}
	}
	writeFixture(t, root, "stele.config.json", `{"inputs":{}}`)
	if code, _, stderr := runCommand(t, "verify", "--root", root, "--change", "example"); code != 2 ||
		!strings.Contains(stderr, "inputs must be a list") {
		t.Fatalf("an object = %d, %q", code, stderr)
	}
}
