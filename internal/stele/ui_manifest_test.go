package stele

import (
	"strings"
	"testing"
)

// flowCapture returns a named capture state of the fixture's flow scope.
func flowCapture(t *testing.T, model *uiModel, id string) uiCaptureState {
	t.Helper()
	for _, capture := range model.scopes[uiFlowScope].captures {
		if capture.capture.ID == id {
			return capture
		}
	}
	t.Fatalf("capture %s not found", id)
	return uiCaptureState{}
}

const cartRender = uiFlowScope + ".cart.light-wide.render"

// @verifies scn.uiverification.4237e73a75e7.unit
func TestUIManifestAcceptsACurrentMatchingCapture(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, nil)
	report, model := uiContext(t, root)
	capture := flowCapture(t, model, cartRender)
	if capture.state != "passed" || len(capture.findings) != 0 {
		t.Fatalf("capture = %s %#v", capture.state, capture.findings)
	}
	listed := report.UI.Scopes[0].Captures[0]
	if listed.ID != cartRender ||
		listed.References["expected"] != "artifacts/ui/captures/"+cartRender+".expected.png" ||
		listed.References["actual"] != "artifacts/ui/captures/"+cartRender+".actual.png" {
		t.Fatalf("report capture = %#v", listed)
	}
}

// @verifies scn.uiverification.a7d95d88facb.unit
func TestUIManifestFailsACaptureWithAVisualDifference(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Capture == cartRender {
			result.Status = uiStatusMismatch
			result.Diff = writeMedia(t, root, "artifacts/ui/captures/cart.diff.png", "image/png", pngBytes(390, 844, 3))
			result.Diff.Metric, result.Diff.Value = "pixel-ratio", "0.0100"
		}
	})
	evidence := passingEvidence(t, root)
	report := verifyUI(t, root, "implementation", evidence)
	_, model := uiContext(t, root)
	capture := flowCapture(t, model, cartRender)
	if capture.state != "failed" || len(capture.findings) != 1 || capture.findings[0].Code != "UI_RESULT_MISMATCHED" ||
		!strings.Contains(capture.findings[0].Message, cartRender) ||
		!strings.Contains(capture.findings[0].Message, "artifacts/ui/captures/cart.diff.png") {
		t.Fatalf("capture = %s %#v", capture.state, capture.findings)
	}
	if outcome := report.Requirements[0].Scenarios[0].Execution.Outcome; outcome != "passed" {
		t.Fatalf("the scenario's behavioral outcome became %s", outcome)
	}
	// A mismatch without a diff reference is an invalid render result.
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Capture == cartRender {
			result.Status = uiStatusMismatch
		}
	})
	_, model = uiContext(t, root)
	if capture := flowCapture(t, model, cartRender); capture.findings[0].Code != "UI_MEDIA_INVALID" ||
		!strings.Contains(capture.findings[0].Message, "no diff reference") {
		t.Fatalf("mismatch without diff = %#v", capture.findings)
	}
	judged := comparisonFindings(uiJudgeContext{
		scope:   model.scopes[uiFlowScope].scope,
		capture: model.scopes[uiFlowScope].captures[0].capture, inventoryDigest: "x",
	},
		UiResultEntry{
			Capture: cartRender, Status: uiStatusMismatch, InventoryDigest: "x",
			DesignDigest: model.scopes[uiFlowScope].scope.Design.Digest,
			Environment: UiEnvironment{
				Theme: "light", Locale: "en-US", Viewport: &UiViewport{Width: 1440, Height: 900},
			},
		})
	if len(judged) != 1 || !strings.Contains(judged[0].Message, "(no diff)") {
		t.Fatalf("judged = %#v", judged)
	}
}

// @verifies scn.uiverification.e0692d81fce1.unit
func TestUIManifestRejectsTheWrongDesignOrEnvironment(t *testing.T) {
	for _, test := range []struct {
		name, code, want string
		edit             func(*UiStoredCapture)
	}{
		{
			"design", "UI_RESULT_DESIGN_MISMATCH", "reports design " + digestOf("other design"),
			func(result *UiStoredCapture) { result.DesignDigest = digestOf("other design") },
		},
		{
			"inventory", "UI_RESULT_INVENTORY_MISMATCH", "reports inventory none",
			func(result *UiStoredCapture) { result.InventoryDigest = "" },
		},
		{
			"theme", "UI_RESULT_ENVIRONMENT_MISMATCH", "theme light instead of the planned dark",
			func(result *UiStoredCapture) { result.Environment.Theme = "light" },
		},
		{
			"device", "UI_RESULT_ENVIRONMENT_MISMATCH", "device (none) instead of the planned iphone-15",
			func(result *UiStoredCapture) { result.Environment.Device = "" },
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := discoveredFixture(t)
			darkCart := uiFlowScope + ".cart.dark-compact.render"
			storeMatchedResults(t, root, func(result *UiStoredCapture) {
				if result.Capture == darkCart {
					test.edit(result)
				}
			})
			_, model := uiContext(t, root)
			capture := flowCapture(t, model, darkCart)
			if capture.state != "failed" || len(capture.findings) != 1 || capture.findings[0].Code != test.code ||
				!strings.Contains(capture.findings[0].Message, test.want) {
				t.Fatalf("capture = %s %#v", capture.state, capture.findings)
			}
		})
	}
	planned := UiEnvironment{Viewport: &UiViewport{Width: 1440, Height: 900, Scale: 2}}
	if difference := environmentDifference(planned, UiEnvironment{}); difference !=
		"viewport (none) instead of the planned 1440x900@2" {
		t.Fatalf("difference = %q", difference)
	}
}

// @verifies scn.uiverification.0e6d07325fcc.unit
func TestUIManifestMarksCapturesStaleAfterTheImplementationChanges(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, nil)
	if _, model := uiContext(t, root); flowCapture(t, model, cartRender).state != "passed" {
		t.Fatal("the capture did not pass first")
	}
	// An unrelated edit keeps the captures current.
	writeFixture(t, root, "src/other.mts", "export const other = 1;\n")
	if _, model := uiContext(t, root); flowCapture(t, model, cartRender).state != "passed" {
		t.Fatal("an unrelated edit made the capture stale")
	}
	writeFixture(t, root, "src/checkout.mts", readTestFile(t, root, "src/checkout.mts")+"export const step = 2;\n")
	report, model := uiContext(t, root)
	capture := flowCapture(t, model, cartRender)
	if capture.state != "stale" || capture.result == nil || capture.result.Actual == nil {
		t.Fatalf("capture = %s %#v", capture.state, capture.result)
	}
	review := composeUIReview(report, model, changeScope("checkout"), "implementation", uiReviewSelection{})
	shown := review.UiScopes[0].Members[0].Captures[0]
	if shown.State != "stale" || shown.Current || shown.Actual == nil || shown.Revision != "abc123" {
		t.Fatalf("review capture = %#v", shown)
	}
	if report.Verdicts.UI != "stale" {
		t.Fatalf("ui verdict = %s", report.Verdicts.UI)
	}
}

// @verifies scn.uiverification.d4b07ded3c43.unit
func TestUIManifestKeepsGeneratedCapturesUnderArtifacts(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if strings.HasSuffix(result.Capture, ".render") {
			result.Actual = writeMedia(t, root, "src/renders/"+result.Capture+".png", "image/png",
				pngBytes(390, 844, 1))
		} else {
			result.Recording = writeMedia(t, root, "src/recording.webm", "video/webm", []byte{1, 2})
		}
	})
	_, model := uiContext(t, root)
	for _, capture := range model.scopes[uiFlowScope].captures {
		if capture.state != "failed" || capture.findings[0].Code != "UI_REFERENCE_UNSAFE" ||
			!strings.Contains(capture.findings[0].Message, "must lie under artifacts/ui/") {
			t.Fatalf("capture %s = %s %#v", capture.capture.ID, capture.state, capture.findings)
		}
	}
	if problem := placementProblem(UiPlan{}, "actual", "/artifacts/ui/a.png"); problem == "" {
		t.Fatal("an absolute artifacts path was accepted")
	}
}

// @verifies scn.uiverification.9c39cb9dda5b.unit
func TestUIManifestAcceptsACommittedBaselineByPolicy(t *testing.T) {
	root := discoveredFixture(t)
	plan := readUIPlanFile(t, root)
	plan.Baselines, plan.BaselineDir = "committed", "design/baselines"
	writeUIPlan(t, root, plan)
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Capture == cartRender {
			result.Expected = writeMedia(t, root, "design/baselines/cart.png", "image/png", pngBytes(390, 844, 1))
		}
	})
	_, model := uiContext(t, root)
	if capture := flowCapture(t, model, cartRender); capture.state != "passed" {
		t.Fatalf("committed baseline = %s %#v", capture.state, capture.findings)
	}
	for _, test := range []struct{ role, reference, want string }{
		{"actual", "design/baselines/cart.png", "generated media must lie under artifacts/ui/"},
		{"diff", "design/baselines/cart.png", "generated media must lie under artifacts/ui/"},
		{"expected", "design/other/cart.png", "or the baselineDir design/baselines"},
		{"expected", "/design/baselines/cart.png", "or the baselineDir design/baselines"},
	} {
		if problem := placementProblem(plan, test.role, test.reference); !strings.Contains(problem, test.want) {
			t.Fatalf("%s %s: %q", test.role, test.reference, problem)
		}
	}
	// Without the committed policy an expected image must be generated too.
	plan.Baselines, plan.BaselineDir = "", ""
	if problem := placementProblem(plan, "expected", "design/baselines/cart.png"); problem == "" {
		t.Fatal("a committed baseline was accepted without the policy")
	}
}

func TestUIManifestJudgesProviderStatuses(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		switch result.Capture {
		case cartRender:
			result.Status, result.Reason = uiStatusMissing, "the simulator is not installed"
			result.Expected, result.Actual = nil, nil
		case uiFlowScope + ".address.light-wide.render":
			result.Status, result.Expected, result.Actual = uiStatusError, nil, nil
		}
	})
	_, model := uiContext(t, root)
	if capture := flowCapture(t, model, cartRender); capture.state != "unavailable" {
		t.Fatalf("unavailable = %s", capture.state)
	}
	errored := flowCapture(t, model, uiFlowScope+".address.light-wide.render")
	if errored.state != "failed" || errored.findings[0].Code != "UI_RESULT_ERROR" ||
		!strings.Contains(errored.findings[0].Message, "no reason given") {
		t.Fatalf("error = %s %#v", errored.state, errored.findings)
	}
	if verdict := model.verdict(""); verdict != "failed" {
		t.Fatalf("verdict = %s", verdict)
	}
	if got := foldUIStates(nil); got != "passed" {
		t.Fatalf("no states = %s", got)
	}
	if rank := uiStateRank("unknown"); rank != len(uiCaptureStates) {
		t.Fatalf("unknown rank = %d", rank)
	}
}

// An adapter never writes remote; Stele adds it to its stored copy, which
// then stays passed and shows it in the review.
func TestUIManifestRejectsARemoteReference(t *testing.T) {
	root := discoveredFixture(t)
	manifest := UiAdapterResultV1{SchemaVersion: uiResultVersion, Provider: "synthetic", ProviderVersion: "1"}
	_, model := uiContext(t, root)
	state := model.scopes[uiFlowScope]
	stored := matchedResult(t, root, state, state.captures[0].capture)
	stored.Actual.Remote = &ArtifactRemote{Endpoint: "https://s3.eu-west-1.amazonaws.com", Bucket: "b", Key: "k"}
	manifest.Captures = []UiResultEntry{stored.UiResultEntry}
	content, _ := MarshalDeterministic(manifest)
	writeFixture(t, root, "artifacts/ui/results/manifest.json", string(content))
	_, found, problem := readManifest(root, "artifacts/ui/results/manifest.json", uiDefaultLimits)
	if !found || problem != "capture "+stored.Capture+": the actual reference carries remote, which only Stele writes" {
		t.Fatalf("problem = %q", problem)
	}
	if err := writeUIResultsFile(root, uiResultsPath, []UiStoredCapture{stored}); err != nil {
		t.Fatal(err)
	}
	_, model = uiContext(t, root)
	if judged := model.scopes[uiFlowScope].captures[0]; judged.state != "passed" {
		t.Fatalf("stored capture with remote = %s %#v", judged.state, judged.findings)
	}
	_, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--json")
	if !strings.Contains(stdout, `"remote": {`) || !strings.Contains(stdout, `"bucket": "b"`) {
		t.Fatalf("the review lacks the remote reference:\n%s", stdout)
	}
	// The design coverage cells carry the same capture with its remote.
	var review UiReviewV1
	mustJSONUnmarshal(t, stdout, &review)
	carried := false
	for _, row := range review.UiScopes[0].DesignCoverage.Rows {
		for _, cell := range row.Cells {
			for _, capture := range cell.Captures {
				carried = carried || capture.ID == stored.Capture && capture.Actual.Remote != nil &&
					capture.Actual.Remote.Bucket == "b"
			}
		}
	}
	if !carried {
		t.Fatal("the design coverage cell lacks the remote reference")
	}
}
