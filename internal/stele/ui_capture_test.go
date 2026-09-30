package stele

import (
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
)

// capturedFixture is the approved flow scope with the synthetic adapter.
func capturedFixture(t *testing.T) string {
	t.Helper()
	root := uiFixture(t)
	withSyntheticAdapter(t, root, "")
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiFlowScope: flowMembers()})
	if code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout"); code != 0 {
		t.Fatalf("discover = %d\n%s%s", code, stdout, stderr)
	}
	approveUIFixture(t, root)
	return root
}

// adapterCalls lists the synthetic adapter's invocations.
func adapterCalls(t *testing.T, root string) []string {
	t.Helper()
	content, err := os.ReadFile(root + "/adapter-calls.log")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

// @verifies scn.uiverification.cc1fe22b46de.integration
func TestUICaptureRunsTheSelectedVariants(t *testing.T) {
	root := capturedFixture(t)
	// A second, unrelated scope keeps its stored result.
	other := UiStoredCapture{UiResultEntry: UiResultEntry{
		Capture: "ui.other.0a1b2c3d4e5f.x.y.render",
		Scope:   "ui.other.0a1b2c3d4e5f", Member: "x", Status: uiStatusMatched,
	}}
	if err := writeUIResultsFile(root, uiResultsPath, []UiStoredCapture{other}); err != nil {
		t.Fatal(err)
	}
	before := len(adapterCalls(t, root))
	code, stdout, stderr := runUI(t, root, "capture", "--change", "checkout", uiFlowScope)
	if code != 0 {
		t.Fatalf("ui capture = %d\n%s%s", code, stdout, stderr)
	}
	calls := adapterCalls(t, root)
	if len(calls) != before+1 || !strings.HasPrefix(calls[len(calls)-1], "capture artifacts/ui/requests/") {
		t.Fatalf("adapter calls = %v", calls)
	}
	var request UiAdapterRequestV1
	mustJSONUnmarshal(t, readTestFile(t, root, lineAfter(stdout, "Request: ")), &request)
	_, model := uiContext(t, root)
	state := model.scopes[uiFlowScope]
	want := captureIDs(requiredCaptures(state.scope, state.approved))
	var got []string
	for _, capture := range request.Captures {
		got = append(got, capture.ID)
		variant, _ := state.scope.variant(capture.Variant)
		if environmentDifference(state.scope.environment(variant), capture.Environment) != "" ||
			capture.InventoryDigest != state.approved.Digest || capture.InputDigest != state.input {
			t.Fatalf("request capture = %#v", capture)
		}
	}
	if len(got) != len(want) || len(got) != 7 {
		t.Fatalf("request captures = %v, want %v", got, want)
	}
	if !strings.HasPrefix(request.OutputDir, "artifacts/ui/captures/") ||
		!strings.HasPrefix(request.Result, "artifacts/ui/results/") || request.Scopes[0].Inventory != "" {
		t.Fatalf("request outputs = %q %q", request.OutputDir, request.Result)
	}
	results := readUIResultsFile(diskFiles{}, root, uiResultsPath)
	if len(results) != 8 || results[other.Capture].Capture == "" {
		t.Fatalf("stored results = %d", len(results))
	}
	for _, capture := range state.captures {
		media := capture.result.Actual
		if media == nil {
			media = capture.result.Recording
		}
		if capture.state != "passed" || !strings.HasPrefix(media.Ref, "artifacts/ui/captures/") {
			t.Fatalf("capture %s = %s", capture.capture.ID, capture.state)
		}
	}
	// Two identical manifests store identical bytes; timestamps are dropped.
	first := readTestFile(t, root, uiResultsPath)
	if code, _, _ := runUI(t, root, "capture", "--change", "checkout"); code != 0 {
		t.Fatal("second capture failed")
	}
	if second := readTestFile(t, root, uiResultsPath); second != first || strings.Contains(second, "generatedAt") {
		t.Fatal("the stored results are not deterministic")
	}
	// A member selection captures only that member.
	code, stdout, _ = runUI(t, root, "capture", "--change", "checkout", uiFlowScope+".payment",
		uiFlowScope+".payment.dark-compact.recording")
	if code != 0 || strings.Count(stdout, "✓ passed") != 3 || !strings.Contains(stdout, ".payment.light-wide.render") {
		t.Fatalf("member capture = %d\n%s", code, stdout)
	}
	// The mismatched and unsafe modes fail their captures.
	writeFixture(t, root, "adapter-mode.txt", "mismatched")
	if code, stdout, _ := runUI(t, root, "capture", "--change", "checkout", cartRender); code != 1 ||
		!strings.Contains(stdout, "failed       "+cartRender+" — UI_RESULT_MISMATCHED") {
		t.Fatalf("mismatched = %d\n%s", code, stdout)
	}
	writeFixture(t, root, "adapter-mode.txt", "unsafe")
	if code, stdout, _ := runUI(t, root, "capture", "--change", "checkout", cartRender); code != 1 ||
		!strings.Contains(stdout, "UI_REFERENCE_UNSAFE") {
		t.Fatalf("unsafe = %d\n%s", code, stdout)
	}
}

// @verifies scn.uiverification.6ee91cb91d35.integration
func TestUICaptureRecordsAnUnavailableProvider(t *testing.T) {
	for _, test := range []struct{ name, config, mode, reason string }{
		{"no command", "", "", "no ui.adapter.command is configured"},
		{"exit 3", "", "exit3", "the adapter reported its provider unavailable (exit code 3)"},
		{"spawn failure", "missing", "", "the adapter command ./no-such-adapter could not be started"},
		{"no output", "", "no-output", "the adapter wrote no "},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := capturedFixture(t)
			storeMatchedResults(t, root, nil)
			switch test.config {
			case "":
				if test.mode == "" {
					writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "change": "checkout"}`)
				}
			case "missing":
				writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "change": "checkout", `+
					`"ui": {"adapter": {"command": ["./no-such-adapter"]}}}`)
			}
			if test.mode != "" {
				writeFixture(t, root, "adapter-mode.txt", test.mode)
			}
			inventory := readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json")
			snapshot := readTestFile(t, root, uiSnapshotPath)
			writeFixture(t, root, "artifacts/test-results.json", `{"schemaVersion": 3}`)
			for _, operation := range []string{"discover", "capture"} {
				code, stdout, stderr := runUI(t, root, operation, "--change", "checkout")
				if code != 1 || !strings.Contains(stdout, test.reason) {
					t.Fatalf("%s = %d\n%s%s", operation, code, stdout, stderr)
				}
				if !strings.Contains(stdout, "unavailable  "+uiFlowScope) {
					t.Fatalf("%s does not show the scope or capture as unavailable:\n%s", operation, stdout)
				}
			}
			if readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json") != inventory ||
				readTestFile(t, root, uiSnapshotPath) != snapshot {
				t.Fatal("a failed refresh changed an inventory")
			}
			if readTestFile(t, root, "artifacts/test-results.json") != `{"schemaVersion": 3}` {
				t.Fatal("a UI run changed the behavioral evidence")
			}
			_, model := uiContext(t, root)
			if model.scopes[uiFlowScope].refresh.Status != "unavailable" || model.verdict("") != "unavailable" {
				t.Fatalf("refresh = %#v, verdict %s", model.scopes[uiFlowScope].refresh, model.verdict(""))
			}
			_, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--color", "never")
			if !strings.Contains(stdout, "refresh     unavailable — ") ||
				!strings.Contains(stdout, "Unavailable providers") {
				t.Fatalf("show:\n%s", stdout)
			}
		})
	}
}

// @verifies scn.uiverification.898e48211b89.unit
func TestUICaptureStaysApartFromBehavioralTests(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, nil)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "change": "checkout", `+
		`"ui": {"adapter": {"command": ["adapter"]}}}`)
	results := readTestFile(t, root, uiResultsPath)
	inventory := readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json")
	original, originalRun := startUIAdapter, runTestGroups
	t.Cleanup(func() { startUIAdapter, runTestGroups = original, originalRun })
	startUIAdapter = func(uiProcess) (int, error) {
		t.Fatal("stele test ran the UI adapter")
		return 0, nil
	}
	ran := 0
	runTestGroups = func(_ string, groups []testGroup, _ groupReporter) (map[testGroupKey]TestExecution, []batchEvent) {
		executions := make(map[testGroupKey]TestExecution)
		for _, group := range groups {
			ran++
			executions[group.Key] = groupExecution(group, exactResult{passed: true, executed: true})
		}
		return executions, nil
	}
	var stdout, stderr strings.Builder
	if code := Run([]string{"test", "--root", root, "--change", "checkout", "--quiet"}, &stdout, &stderr); code != 0 {
		t.Fatalf("stele test = %d\n%s%s", code, stdout.String(), stderr.String())
	}
	if ran != 3 {
		t.Fatalf("stele test ran %d test groups; the capture producer is not a test of a scenario", ran)
	}
	if readTestFile(t, root, uiResultsPath) != results ||
		readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json") != inventory {
		t.Fatal("stele test changed the UI inventories or results")
	}
}

// @verifies scn.uiverification.8fe6d5131dad.integration
func TestUIHostUsesTheSameAdapterContract(t *testing.T) {
	root := capturedFixture(t)
	report, model := uiContext(t, root)
	digest := composeUIReview(report, model, changeScope("checkout"), "implementation", uiReviewSelection{}).Digest
	host := UiHost{Root: root, ChangeID: "checkout", Capabilities: UiHostCapabilities{Capture: true}}
	review, err := host.Capture(UiHostAction{Selections: []string{cartRender}, ExpectedDigest: digest})
	if err != nil {
		t.Fatal(err)
	}
	calls := adapterCalls(t, root)
	hostRequest := readTestFile(t, root, strings.Fields(calls[len(calls)-1])[1])
	// The command line writes the same request for the same selection.
	if code, stdout, _ := runUI(t, root, "capture", "--change", "checkout", cartRender); code != 0 ||
		readTestFile(t, root, lineAfter(stdout, "Request: ")) != hostRequest {
		t.Fatalf("the CLI request differs from the host request:\n%s", stdout)
	}
	if review.Verdict != "not-run" && review.Verdict != "passed" {
		t.Fatalf("review verdict = %s", review.Verdict)
	}
	captured := review.UiScopes[0].Members[0].Captures[0]
	if captured.ID != cartRender || captured.State != "passed" {
		t.Fatalf("refreshed capture = %#v", captured)
	}
	payload, _ := MarshalDeterministic(review)
	for _, secret := range []string{"ui-adapter.mjs", "\"node\"", "command"} {
		if strings.Contains(string(payload), secret) {
			t.Fatalf("the review sent to the renderer contains %q", secret)
		}
	}
	// A stale digest is refused before the adapter runs, and an action the
	// host does not grant is refused.
	count := len(adapterCalls(t, root))
	if _, err := host.Capture(UiHostAction{Selections: []string{cartRender}, ExpectedDigest: digest}); !errors.Is(err,
		errUISnapshotStale) {
		t.Fatalf("stale digest = %v", err)
	}
	if _, err := host.Discover(UiHostAction{ExpectedDigest: digest}); !errors.Is(err, errUIHostNotGranted) {
		t.Fatalf("ungranted discovery = %v", err)
	}
	if _, err := host.Capture(UiHostAction{}); !errors.Is(err, errUIHostNeedsDigest) {
		t.Fatalf("no digest = %v", err)
	}
	if len(adapterCalls(t, root)) != count {
		t.Fatal("a refused action ran the adapter")
	}
	report, model = uiContext(t, root)
	digest = composeUIReview(report, model, changeScope("checkout"), "implementation", uiReviewSelection{}).Digest
	discoverer := UiHost{
		Root: root, ChangeID: "checkout", Capabilities: UiHostCapabilities{Discover: true},
		Output: io.Discard,
	}
	review, err = discoverer.Discover(UiHostAction{ExpectedDigest: digest})
	if err != nil || len(review.UiScopes) != 1 {
		t.Fatalf("host discovery = %v %#v", err, review)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "ui": {"extra": 1}}`)
	if _, err := discoverer.Discover(UiHostAction{ExpectedDigest: digest}); err == nil {
		t.Fatal("an invalid configuration was accepted")
	}
}

// @verifies scn.designcoverage.e08fcffddf7c.integration
func TestUICoverageShowsCaptureVerdictsPerCell(t *testing.T) {
	root := capturedFixture(t)
	if code, stdout, stderr := runUI(t, root, "capture", "--change", "checkout"); code != 0 {
		t.Fatalf("capture = %d\n%s%s", code, stdout, stderr)
	}
	writeFixture(t, root, "adapter-mode.txt", "mismatched")
	payment := uiFlowScope + ".payment.dark-compact.render"
	if code, stdout, stderr := runUI(t, root, "capture", "--change", "checkout", payment); code != 1 {
		t.Fatalf("mismatched capture = %d\n%s%s", code, stdout, stderr)
	}
	code, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--phase", "implementation", "--json")
	var review UiReviewV1
	mustJSONUnmarshal(t, stdout, &review)
	scope := review.UiScopes[0]
	coverage := scope.DesignCoverage
	if code != 0 || coverage == nil || review.Verdict != "failed" || scope.Verdict != "failed" {
		t.Fatalf("review = %d %s", code, stdout)
	}
	states := make([]string, 0)
	for _, row := range coverage.Rows {
		for _, cell := range row.Cells {
			for _, capture := range cell.Captures {
				states = append(states, row.Key+"."+cell.Variant+"."+capture.Kind+"="+capture.State)
			}
		}
	}
	want := []string{
		"cart.light-wide.render=passed", "cart.dark-compact.render=passed", "address.light-wide.render=passed",
		"payment.light-wide.render=passed", "payment.dark-compact.render=failed",
		"payment.dark-compact.recording=passed", "confirmation.light-wide.render=passed",
	}
	if strings.Join(states, " ") != strings.Join(want, " ") {
		t.Fatalf("cell captures = %v", states)
	}
	failed := coverage.Rows[2].Cells[1]
	if failed.State != coverageMissingOptional || failed.Captures[0].Diff == nil || failed.Captures[0].Actual == nil ||
		failed.Captures[0].Expected == nil {
		t.Fatalf("payment dark cell = %#v", failed)
	}
	recording := coverage.Recording.Cells[1]
	if recording.State != coveragePresent || len(recording.Captures) != 1 ||
		recording.Captures[0].State != "passed" || recording.Captures[0].Recording == nil {
		t.Fatalf("recording cell = %#v", recording)
	}
	// Each cell capture is the member capture the verdict judged.
	judged := make(map[string]UiReviewCapture)
	for _, member := range scope.Members {
		for _, capture := range member.Captures {
			judged[capture.ID] = capture
		}
	}
	for _, row := range coverage.Rows {
		for _, cell := range row.Cells {
			for _, capture := range cell.Captures {
				if !reflect.DeepEqual(judged[capture.ID], capture) {
					t.Fatalf("cell capture %s differs from the judged capture", capture.ID)
				}
			}
		}
	}
	_, human, _ := runUI(t, root, "show", "--change", "checkout", "--phase", "implementation")
	for _, line := range []string{
		"    3. payment  light-wide ○ missing-optional [render passed] · dark-compact ○ missing-optional " +
			"[render failed, recording passed]\n",
		"    recording  light-wide – not-applicable · dark-compact ✓ present (payment) [recording passed]",
	} {
		if !strings.Contains(human, line) {
			t.Fatalf("human output lacks %q:\n%s", line, human)
		}
	}
}
