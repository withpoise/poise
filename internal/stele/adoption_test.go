package stele

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// scanSelectors scans a project and returns every anchor's selector and
// declaration line by identity, "<none>" for an anchor without a selector.
func scanSelectors(t *testing.T, root string) map[string]string {
	t.Helper()
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	selectors := map[string]string{}
	for _, anchor := range anchors {
		if anchor.Selector == nil {
			selectors[anchor.ID] = "<none>"
			continue
		}
		selectors[anchor.ID] = fmt.Sprintf("%s@%d", *anchor.Selector, *anchor.DeclarationLine)
	}
	return selectors
}

// @verifies scn.tsanchors.d9c63d091a3e.unit
func TestScanAnchorsResolvesConstantDeclarations(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/watchlist.tsx", `import { z } from "zod";
// @implements req.demo.000000000001
export const WatchlistButton = () => {
  return <button>Save</button>;
};
// @implements req.demo.000000000002
export const getWatchlist = protectedProcedure
  .input(watchlistSchema)
  .handler(async ({ input }) => input);
// @implements req.demo.000000000003
export const Route = createFileRoute("/watchlist")({
  component: WatchlistPage,
});
// @implements req.demo.000000000004
export const watchlistSchema = z.object({
  id: z.string(),
});
// @implements req.demo.000000000005
export default function WatchlistPage() {}
// @implements req.demo.000000000006
export abstract class Store {}
// @implements req.demo.000000000007
export type Watchlist = z.infer<typeof watchlistSchema>;
// @implements req.demo.000000000008
export interface Listing {}
// @implements req.demo.000000000009
export const enum Status { Open }
// @implements req.demo.00000000000a
let counter: number = 0;
// @implements req.demo.00000000000b
export function* listings() {}
`)
	wantSelectors(t, scanSelectors(t, root), map[string]string{
		"req.demo.000000000001": "WatchlistButton@3",
		"req.demo.000000000002": "getWatchlist@7",
		"req.demo.000000000003": "Route@11",
		"req.demo.000000000004": "watchlistSchema@15",
		"req.demo.000000000005": "WatchlistPage@19",
		"req.demo.000000000006": "Store@21",
		"req.demo.000000000007": "Watchlist@23",
		"req.demo.000000000008": "Listing@25",
		"req.demo.000000000009": "Status@27",
		"req.demo.00000000000a": "counter@29",
		"req.demo.00000000000b": "listings@31",
	})
}

// @verifies scn.tsanchors.f389d6548fcf.unit
func TestScanAnchorsLeavesStatementsUnresolved(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/start.ts", `// @implements req.demo.000000000001
if (ready) start();
// @implements req.demo.000000000002
const { a, b } = values;
`)
	wantSelectors(t, scanSelectors(t, root), map[string]string{
		"req.demo.000000000001": "<none>",
		"req.demo.000000000002": "<none>",
	})
}

// @verifies scn.tsanchors.8b541d74e7dc.unit
func TestScanAnchorsSkipsLongComments(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/watchlist.ts", `// @implements req.demo.000000000001
/**
 * Adds a listing to the signed-in member's watchlist.
 *
 * The listing must be published, and a member can save it once.
 * Saving it again is a no-op.
 *
 * @param id the listing
 */
/*
  A block comment whose lines do not start with an asterisk.
*/

export function addToWatchlist() {}
/** @implements req.demo.000000000002 */ /* note */ export function removeFromWatchlist() {}
/**
 * @implements req.demo.000000000003
 */
/* inline */ export const clear = () => {};
`)
	wantSelectors(t, scanSelectors(t, root), map[string]string{
		"req.demo.000000000001": "addToWatchlist@14",
		"req.demo.000000000003": "clear@19",
	})
}

// @verifies scn.tsanchors.2ff9c29045b7.unit
func TestScanAnchorsStopAfterBlankLines(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "src/far.ts", "// @implements req.demo.000000000001\n"+strings.Repeat("\n", 7)+
		"export function far() {}\n// @implements req.demo.000000000002\n"+strings.Repeat("\n", 6)+
		"// comment lines do not count\nexport function near() {}\n")
	wantSelectors(t, scanSelectors(t, root), map[string]string{
		"req.demo.000000000001": "<none>",
		"req.demo.000000000002": "near@18",
	})
}

// @verifies scn.tsanchors.7e8598c30bdc.unit
func TestScanAnchorsReadsWrappedTestTitles(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "tests/watchlist.test.ts", `import { test } from "node:test";
// @verifies scn.demo.000000000001
test(
  'adds a listing to the watchlist',
  async () => {},
);
// @verifies scn.demo.000000000002
void it(
  // the title follows
  "removes a listing",
  () => {},
);
// @verifies scn.demo.000000000003
test(
`)
	wantSelectors(t, scanSelectors(t, root), map[string]string{
		"scn.demo.000000000001": "adds a listing to the watchlist@3",
		"scn.demo.000000000002": "removes a listing@8",
		"scn.demo.000000000003": "<none>",
	})
}

// @verifies scn.tsanchors.c07beb72adc3.unit
func TestTitlePathsReadWrappedDescribeBlocks(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", titlePathRunners)
	writeFixture(t, root, "tests/unit/watchlist.test.tsx", `import { describe, it } from "vitest";
describe(
  'Watchlist',
  () => {
    // @verifies scn.demo.000000000001
    it(
      'adds a listing',
      async () => {},
    );
  },
);
// @verifies scn.demo.000000000002
it("after the block", () => {});
`)
	wantSelectors(t, scanTestAnchors(t, root), map[string]string{
		"scn.demo.000000000001": "Watchlist adds a listing",
		"scn.demo.000000000002": "after the block",
	})
}

// @verifies scn.execution.6ae3bce08aab.unit
func TestTestStoresEvidenceForVerify(t *testing.T) {
	root := completeFixture(t, false)
	recordTests(t)
	withoutOpenSpecOnPath(t)
	code, stdout, stderr := runCommand(t, "test", "--root", root, "--change", "example")
	if code != 0 {
		t.Fatalf("test = %d\n%s\n%s", code, stdout, stderr)
	}
	evidence := storedEvidence(t, root)
	if len(evidence.Executions) != 1 || evidence.Outcome != "passed" {
		t.Fatalf("stored evidence = %#v", evidence)
	}
	code, stdout, _ = runCommand(t, "verify", "--root", root, "--change", "example", "--json")
	var report Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil || code != 0 ||
		report.Verdicts.Execution != "passed" {
		t.Fatalf("verify after test = %d, %#v, %v", code, report.Verdicts, err)
	}

	// Another scope's outcomes stay in the file.
	writeFixture(t, root, defaultEvidencePath, `{"schemaVersion":3,"executions":[{"path":"tests/other.test.mts",`+
		`"selector":"other","scenarioIds":["scn.other.aaaaaaaaaaaa"],"outcome":"passed","reason":null,`+
		`"inputDigest":"old"}],"scenarios":[{"id":"scn.other.aaaaaaaaaaaa","outcome":"passed"}]}`)
	if code, _, stderr = runCommand(t, "test", "--root", root, "--change", "example"); code != 0 {
		t.Fatalf("second test = %d, %s", code, stderr)
	}
	if evidence = storedEvidence(t, root); len(evidence.Executions) != 2 {
		t.Fatalf("the other scope's execution was dropped: %#v", evidence.Executions)
	}

	// An explicit evidence file is written without merging, as before.
	if code, _, stderr = runCommand(t, "test", "--root", root, "--change", "example",
		"--evidence-file", "out/evidence.json"); code != 0 {
		t.Fatalf("test --evidence-file = %d, %s", code, stderr)
	}
	var explicit Evidence
	if !readJSON(filepath.Join(root, "out", "evidence.json"), &explicit) || len(explicit.Executions) != 1 {
		t.Fatalf("explicit evidence = %#v", explicit)
	}
}

// @verifies scn.terminalreport.8cdd5040b550.unit
func TestTestExecutionLineCountsScenariosNotRun(t *testing.T) {
	report := reportFixture()
	report.Verdicts.Execution, report.Verdicts.Overall = "not-run", "incomplete"
	passed := ExecutionState{State: "executed", Outcome: "passed"}
	notRun := ExecutionState{State: "not-run", Outcome: "not-run"}
	report.Requirements[0].Scenarios[0].Execution = passed
	report.Requirements[0].Scenarios[1].Execution = notRun
	report.Requirements[1].Scenarios[0].Execution = notRun
	input := validateInput(report,
		execution("tests/todo.test.mts", "adds", "scn.todo.bbbbbbbbbbbb.unit", "passed", "now"))
	input.command = "verify"
	output := renderedReport(input, reportStyle{})
	if !strings.Contains(output, "! Test execution              1/1 passed · 2 scenarios not run · unit 1") {
		t.Fatalf("the test execution line hides the scenarios not run:\n%s", output)
	}
	report.Requirements[1].Scenarios[0].Execution = passed
	output = renderedReport(validateInput(report,
		execution("tests/todo.test.mts", "adds", "scn.todo.bbbbbbbbbbbb.unit", "passed", "now")), reportStyle{})
	if !strings.Contains(output, "1/1 passed · 1 scenario not run") {
		t.Fatalf("one scenario not run:\n%s", output)
	}
	if notRunScenarios(nil) != 0 {
		t.Fatal("a run without a report has no scenarios not run")
	}
}

// @verifies scn.testrunners.11274956e5d9.unit
func TestConfiguredRunnersReceiveTheirEnvironment(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"runners":[`+
		`{"runner":"playwright","match":["e2e/**/*.spec.ts"],"env":{"E2E_STACK":"disposable","A_FIRST":"1"}},`+
		`{"runner":"node","match":["tools/**/*.test.ts"],"env":{"TOOL":"yes"}}]}`)
	plan := planTestBatches(root, []testGroup{
		selectedGroup("e2e/journeys/checkout.spec.ts", "pays"),
		selectedGroup("e2e/journeys/checkout.spec.ts", "Wallet"),
		selectedGroup("tools/check.test.ts", "checks"),
		selectedGroup("tests/plain.test.mts", "plain"),
	})
	environments := map[string][]string{}
	for _, batch := range plan.batches {
		batch.report = "/tmp/report.json"
		environments[batch.path] = batch.command().Env
	}
	playwright := environments["e2e/journeys/checkout.spec.ts"]
	tail := playwright[len(playwright)-5:]
	if !slices.Equal(tail, []string{
		"A_FIRST=1", "E2E_STACK=disposable", "STELE_TEST_FILE=e2e/journeys/checkout.spec.ts",
		`STELE_TEST_NAMES=["Wallet","pays"]`, "PLAYWRIGHT_JSON_OUTPUT_FILE=/tmp/report.json",
	}) {
		t.Fatalf("playwright environment tail = %q", tail)
	}
	node := environments["tools/check.test.ts"]
	if !slices.Equal(node[len(node)-3:], []string{
		"TOOL=yes", "STELE_TEST_FILE=tools/check.test.ts",
		`STELE_TEST_NAMES=["checks"]`,
	}) {
		t.Fatalf("configured node environment tail = %q", node[len(node)-3:])
	}
	if plain := environments["tests/plain.test.mts"]; !slices.Equal(plain, nodeTestEnvironment()) {
		t.Fatal("the built-in Node runner's environment changed")
	}
}

// @verifies scn.testrunners.5d7228d6822a.unit
func TestParseTestRunnersRejectsInvalidEnvironments(t *testing.T) {
	for _, env := range []string{`{"STELE_TEST_FILE":"x"}`, `{"1BAD":"x"}`, `{"PORT":3000}`} {
		_, err := parseTestRunners(json.RawMessage(`[{"runner":"vitest","match":["a"]},` +
			`{"runner":"playwright","match":["e2e/**"],"env":` + env + `}]`))
		if err == nil || !strings.Contains(err.Error(), "runners[1]: ") {
			t.Errorf("env %s = %v", env, err)
		}
	}
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"change":"example","runners":[{"runner":"vitest",`+
		`"match":["a"],"env":{"STELE_X":"1"}}]}`)
	code, _, stderr := runCommand(t, "test", "--root", root)
	if code != 2 || !strings.Contains(stderr, `runners[0]: env name "STELE_X" must be`) {
		t.Fatalf("test = %d, %q", code, stderr)
	}
}

// @verifies scn.testrunners.f1da8dfa3c16.unit
func TestProgressReportsLongRunningBatches(t *testing.T) {
	fakeClock(t)
	ticks := make(chan time.Time)
	stopped := false
	originalHeartbeat := batchHeartbeat
	t.Cleanup(func() { batchHeartbeat = originalHeartbeat })
	batchHeartbeat = func() (<-chan time.Time, func()) { return ticks, func() { stopped = true } }

	output, input := io.Pipe()
	originalStart := startBatchProcess
	t.Cleanup(func() { startBatchProcess = originalStart })
	startBatchProcess = func(*exec.Cmd, io.Writer) (batchProcess, error) {
		return batchProcess{output: output, wait: func() error { return nil }}, nil
	}
	var stderr lockedBuffer
	progress := newProgress(&stderr, false, "", reportStyle{})
	root := fixtureRoot(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = executeTestGroups(root, []testGroup{selectedGroup("tests/slow.test.mts", "slow")}, "", progress,
			ParsedSpecs{})
	}()
	ticks <- time.Time{}
	ticks <- time.Time{}
	waitFor(t, func() bool { return strings.Count(stderr.String(), "RUNNING") == 2 })
	_, _ = io.WriteString(input, "ok 1 - slow\n# tests 1\n")
	_ = input.Close()
	<-done
	if !stopped || !strings.Contains(stderr.String(), "  RUNNING tests/slow.test.mts (") {
		t.Fatalf("progress = %q", stderr.String())
	}
	select {
	case ticks <- time.Time{}:
		t.Fatal("the heartbeat was still watched after the batch ended")
	default:
	}

	// A terminal redraws its line on every heartbeat.
	terminal := &terminalProgress{state: newProgressState(io.Discard, "", reportStyle{}), width: 80}
	terminal.batchRunning("tests/slow.test.mts", time.Minute)
	if terminal.redraws != 1 {
		t.Fatal("the terminal did not redraw")
	}
	// Observers that do not show batches are not watched.
	stopWatching := watchBatch(groupReporter{observer: silentProgress{}}, "tests/slow.test.mts")
	stopWatching()
	ticker, stopTicker := originalHeartbeat()
	stopTicker()
	if ticker == nil {
		t.Fatal("the heartbeat has no ticks")
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// @verifies scn.init.f14457cb5d02.unit
func TestInitWritesNoEmptyChange(t *testing.T) {
	root := fixtureRoot(t)
	if _, err := Initialize(root, ""); err != nil {
		t.Fatal(err)
	}
	content := readTestFile(t, root, "stele.config.json")
	if content != "{\n  \"schemaVersion\": 1,\n  \"adapter\": \"openspec\"\n}\n" {
		t.Fatalf("configuration = %q", content)
	}
	named := fixtureRoot(t)
	if _, err := Initialize(named, "example"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readTestFile(t, named, "stele.config.json"), `"change": "example"`) {
		t.Fatal("the default change was not written")
	}
}

func TestLinkSkillsIntoClaudeReportsLinkErrors(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, ".agents/skills/stele-plan/SKILL.md", "plan\n")
	if err := os.MkdirAll(filepath.Join(root, ".claude", "skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, ".claude", "skills"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, ".claude", "skills"), 0o755) })
	if _, err := linkSkillsIntoClaude(root); err == nil {
		t.Fatal("expected a link error")
	}
	if _, _, err := initializeBackend(root, "", specificationBackends[defaultAdapter]); err == nil {
		t.Fatal("init ignored the link error")
	}
	if linked, err := linkSkillsIntoClaude(fixtureRoot(t)); err != nil || linked != nil {
		t.Fatalf("a project without .claude/skills = %v, %v", linked, err)
	}
}

// @verifies scn.verificationstrategy.1a9227d92021.unit
func TestApprovalGuidanceAsksAHuman(t *testing.T) {
	for code, command := range map[string]string{
		"PLAN_UNAPPROVED":       "`stele approve --change demo`",
		"UI_MAPPING_UNAPPROVED": "`stele ui approve --change demo`",
	} {
		fix := guideFor(code).fixFor("--change demo")
		if !strings.HasPrefix(fix, "ask a human to review") || !strings.Contains(fix, command) ||
			!strings.HasSuffix(fix, "an agent never approves without the human's explicit yes") ||
			strings.Contains(fix, "--confirmed-in-chat") {
			t.Errorf("%s fix = %q", code, fix)
		}
	}
}
