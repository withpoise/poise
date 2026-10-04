package stele

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestJestBatchesAndReports(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"runners":[{"runner":"jest","match":["apps/**/*.test.tsx"]}]}`)
	writeFixture(t, root, "apps/mobile/package.json", "{}")
	writeFixture(t, root, "apps/mobile/jest.config.js", "")
	batch, _, batched := planOne(t, root, "apps/mobile/src/screens/home.test.tsx", "Home shows the order")
	batch.report = "/tmp/report.json"
	want := []string{
		"npx", "jest", "--runTestsByPath", "src/screens/home.test.tsx", "--testNamePattern",
		`^(?:Home shows the order)(?: .*)?$`, "--json", "--outputFile", "/tmp/report.json", "--ci", "--watchAll=false",
	}
	if command := batch.command(); !batched || !slices.Equal(command.Args, want) ||
		command.Dir != filepath.Join(root, "apps", "mobile") {
		t.Fatalf("command = %q in %s", command.Args, command.Dir)
	}

	report := `{"testResults":[{"name":"ROOT/other.test.ts","message":"","assertionResults":[]},
		{"name":"ROOT/e2e/a.spec.ts","message":"  ● Home › fails","testExecError":null,"assertionResults":[
		{"ancestorTitles":["Home"],"title":"shows the order","status":"passed"},
		{"ancestorTitles":["Home"],"title":"fails","status":"failed"},
		{"ancestorTitles":[],"title":"waits","status":"todo"},
		{"ancestorTitles":[],"title":"disabled","status":"disabled"}]}]}`
	results, completed := finishedResults(reportBatch(t, jestRunner, report,
		"Home shows the order", "Home fails", "waits", "disabled", "Home", "missing"))
	for name, result := range map[string]exactResult{
		"Home shows the order": {passed: true, executed: true},
		"Home fails":           {executed: true},
		"waits":                {executed: true, err: errTestSkipped},
		"disabled":             {executed: true, err: errTestSkipped},
		"Home":                 {executed: true},
	} {
		if results[name].result != result {
			t.Errorf("%s = %#v, want %#v", name, results[name].result, result)
		}
	}
	if !completed || len(results) != 5 {
		t.Fatalf("results = %#v, completed %v", results, completed)
	}
	for _, test := range []string{
		"not json",
		`{"testResults":[{"name":"ROOT/other.test.ts","message":"","assertionResults":[]}]}`,
		`{"testResults":[{"name":"ROOT/e2e/a.spec.ts","message":"Test suite failed to run","assertionResults":[]}]}`,
		`{"testResults":[{"name":"ROOT/e2e/a.spec.ts","message":"","testExecError":{"message":"boom"},` +
			`"assertionResults":[{"ancestorTitles":[],"title":"x","status":"passed"}]}]}`,
	} {
		if _, completed := finishedResults(reportBatch(t, jestRunner, test, "x")); completed {
			t.Errorf("report %q completed", test)
		}
	}
}

// @verifies scn.testrunners.d4997f4ed550.integration
func TestLongNodeTestsKeepRunning(t *testing.T) {
	originalHeartbeat := batchHeartbeat
	t.Cleanup(func() { batchHeartbeat = originalHeartbeat })
	batchHeartbeat = func() (<-chan time.Time, func()) {
		ticker := time.NewTicker(200 * time.Millisecond)
		return ticker.C, ticker.Stop
	}
	root := fixtureRoot(t)
	identity := scenarioIdentity(1)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", crashSpec(identity))
	writeFixture(t, root, "tests/maestro.test.mts", "import test from \"node:test\";\n"+
		"import { setTimeout } from \"node:timers/promises\";\n"+
		"// @verifies "+identity+"\n"+
		"test(\"runs a long end-to-end flow\", async () => { await setTimeout(1500); });\n")
	outcomes, _, output := runnerOutcomes(t, root, 0)
	wantOutcomes(t, outcomes, map[string]string{"runs a long end-to-end flow": "passed:"})
	if strings.Count(output, "RUNNING tests/maestro.test.mts (") < 3 {
		t.Fatalf("progress did not report the running batch:\n%s", output)
	}
	if command := nodeBatchCommand(testBatch{target: "tests/maestro.test.mts"}); command.WaitDelay != 0 ||
		command.Cancel != nil || slices.ContainsFunc(command.Args, func(argument string) bool {
		return strings.HasPrefix(argument, "--test-timeout")
	}) {
		t.Fatalf("the Node batch has a time limit: %q", command.Args)
	}
}
