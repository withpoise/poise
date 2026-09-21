package stele

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

// renderedVerify renders a report as `stele verify` prints it.
func renderedVerify(t *testing.T, root string, evidence *Evidence) string {
	t.Helper()
	if err := writeJSON(root+"/"+defaultEvidencePath, evidence); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	Run([]string{"verify", "--root", root, "--change", "checkout", "--color", "never"}, &stdout, io.Discard)
	return stdout.String()
}

// @verifies scn.verify.4394ef644471.unit
func TestVerifyKeepsAVisualMismatchApartFromPassingBehavior(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Capture == cartRender {
			result.Status = uiStatusMismatch
			result.Diff = writeMedia(t, root, "artifacts/ui/captures/cart.diff.png", "image/png", pngBytes(390, 844, 3))
		}
	})
	evidence := passingEvidence(t, root)
	report := verifyUI(t, root, "implementation", evidence)
	if report.Verdicts.Linkage != "pass" || report.Verdicts.Execution != "passed" || report.Verdicts.UI != "failed" ||
		report.Verdicts.Overall != "fail" || report.Verdict != "fail" {
		t.Fatalf("verdicts = %#v", report.Verdicts)
	}
	for _, requirement := range report.Requirements {
		for _, scenario := range requirement.Scenarios {
			if scenario.Execution.Outcome != "passed" {
				t.Fatalf("scenario %s is %s", scenario.ID, scenario.Execution.Outcome)
			}
		}
	}
	output := renderedVerify(t, root, evidence)
	for _, want := range []string{
		"✓ Test execution              3/3 scenarios passed; passed",
		"✗ UI captures                 ui failed · 6/7 passed · 1 failed",
		"UI captures\n  ✗ failed       " + cartRender +
			"\n      UI_RESULT_MISMATCHED: The provider reports a visual difference",
		"✓ PASSED  change checkout · overall fail (test execution passed, ui failed)",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output lacks %q:\n%s", want, output)
		}
	}
}

// @verifies scn.verify.b20a6703b8c8.unit
func TestVerifyKeepsFailingBehaviorFailedDespiteMatchingCaptures(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, nil)
	report := verifyUI(t, root, "implementation", passingEvidence(t, root, uiReceiptScn))
	if report.Verdicts.UI != "passed" || report.Verdicts.Execution != "failed" || report.Verdicts.Overall != "fail" {
		t.Fatalf("verdicts = %#v", report.Verdicts)
	}
}

// @verifies scn.verify.f13c27a61a95.unit
func TestVerifyTreatsAnUnavailableProviderAsIncomplete(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Capture == cartRender {
			result.Status, result.Reason = uiStatusMissing, "the simulator is not installed"
			result.Expected, result.Actual = nil, nil
		}
	})
	evidence := passingEvidence(t, root)
	report := verifyUI(t, root, "implementation", evidence)
	if report.Verdicts.Linkage != "pass" || report.Verdicts.Execution != "passed" ||
		report.Verdicts.UI != "unavailable" || report.Verdicts.Overall != "incomplete" {
		t.Fatalf("verdicts = %#v", report.Verdicts)
	}
	capture := report.UI.Scopes[0].Captures[0]
	if capture.State != "unavailable" || capture.Reason != "the simulator is not installed" {
		t.Fatalf("capture = %#v", capture)
	}
	for _, requirement := range report.Requirements[1:] {
		for _, scenario := range requirement.Scenarios {
			if scenario.Execution.Outcome != "passed" {
				t.Fatalf("scenario %s without a UI scope is %s", scenario.ID, scenario.Execution.Outcome)
			}
		}
	}
	output := renderedVerify(t, root, evidence)
	for _, want := range []string{
		"! UI captures                 ui unavailable · 6/7 passed · 1 unavailable",
		"  ! unavailable  " + cartRender + "\n      the simulator is not installed",
		"overall incomplete (test execution passed, ui unavailable)",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("output lacks %q:\n%s", want, output)
		}
	}
	// The proposal stage folds nothing into its overall verdict.
	if proposal := verifyUI(t, root, "proposal", nil); proposal.Verdicts.Overall != "pass" ||
		proposal.Verdicts.UI != "unavailable" {
		t.Fatalf("proposal verdicts = %#v", proposal.Verdicts)
	}
	// A pending mapping keeps the verdict not run.
	plan := readUIPlanFile(t, root)
	plan.Scopes[0].Approval = nil
	writeUIPlan(t, root, plan)
	if output := renderedVerify(t, root, passingEvidence(t, root)); !strings.Contains(output,
		"ui stale · 0/7 passed · 7 stale · 1 unapproved mapping") {
		t.Fatalf("pending output:\n%s", output)
	}
}

// @verifies scn.verify.d75b2b5656e1.unit
func TestVerifyOmitsTheUIVerdictWithoutAUIPlan(t *testing.T) {
	root := uiFixture(t)
	removeFixture(t, root, uiPlanPath)
	evidence := passingEvidence(t, root)
	report := verifyUI(t, root, "implementation", evidence)
	content, err := MarshalDeterministic(report)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	mustJSONUnmarshal(t, string(content), &fields)
	var verdicts map[string]json.RawMessage
	mustJSONUnmarshal(t, string(fields["verdicts"]), &verdicts)
	if _, present := fields["ui"]; present || len(verdicts) != 3 {
		t.Fatalf("report fields = %s", content)
	}
	for _, absent := range []string{"uiScopes", "\"ui\"", "captures"} {
		if strings.Contains(string(content), absent) {
			t.Fatalf("the report contains %s:\n%s", absent, content)
		}
	}
	if output := renderedVerify(t, root, evidence); strings.Contains(output, "UI captures") ||
		strings.Contains(output, ", ui ") {
		t.Fatalf("the human report mentions UI:\n%s", output)
	}
}

func TestVerifyFoldsTheUIVerdictPerTarget(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, nil)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "targets": {"web": {"paths": ["src/**", `+
		`"tests/**", "design/**"]}, "api": {"paths": ["api/**"], "evidenceOnly": true}}}`)
	targeted := strings.Replace(uiSpec, "<!-- stele: spec v1 -->", "<!-- stele: spec v1; targets: web, api -->", 1)
	writeFixture(t, root, "openspec/changes/checkout/specs/checkout/spec.md", targeted)
	parsed, err := ParseSpecs(root, "checkout")
	if err != nil {
		t.Fatal(err)
	}
	file := evidencePlanFile{SchemaVersion: 2, ChangeID: "checkout", Scenarios: map[string]ScenarioEvidence{}}
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			scenario.Targeted, scenario.Targets = true, []string{"api", "web"}
			entries := make([]EvidenceEntry, 0)
			for _, target := range []string{"api", "web"} {
				value := EvidenceEntry{
					ID: scenario.ID + "." + target + ".unit", Target: target, Level: "unit",
					Rationale: "Pure logic.",
				}
				value.Approval = &EvidenceApproval{
					Approver: "R", Date: "2026-01-01", Via: "cli",
					Digest: evidenceDigest(scenario, value),
				}
				entries = append(entries, value)
			}
			file.Scenarios[scenario.ID] = ScenarioEvidence{Evidence: entries}
		}
	}
	content, _ := MarshalDeterministic(file)
	writeFixture(t, root, "openspec/changes/checkout/linkage-plan.json", string(content))
	plan := readUIPlanFile(t, root)
	plan.Scopes[0].Target = "web"
	plan.Scopes[0].Links.BehaviorEvidence = []string{uiJourneyScn + ".web.unit"}
	plan.Scopes[0].Approval = nil
	writeUIPlan(t, root, plan)
	approveUIFixture(t, root)
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Capture == cartRender {
			result.Status = uiStatusMismatch
			result.Diff = writeMedia(t, root, "artifacts/ui/captures/cart.diff.png", "image/png", pngBytes(390, 844, 3))
		}
	})
	report := verifyUI(t, root, "proposal", nil)
	if report.Targets["web"].UI != "failed" || report.Targets["api"].UI != "" {
		t.Fatalf("target verdicts = %#v", report.Targets)
	}
	implementation := verifyUI(t, root, "implementation", &Evidence{})
	if implementation.Targets["web"].Overall != "fail" || implementation.Targets["web"].UI != "failed" {
		t.Fatalf("implementation target verdicts = %#v", implementation.Targets)
	}
}

func TestValidateRequiresAPassingUIVerdict(t *testing.T) {
	for _, test := range []struct {
		ui   string
		code int
	}{{"failed", 1}, {"unavailable", 1}, {"passed", 0}} {
		report := reportFixture()
		report.Verdicts.UI = test.ui
		report.UI = &UiReportSection{Verdict: test.ui, Scopes: []UiReportScope{{
			ID: uiFlowScope, Approval: "approved",
			Verdict: test.ui, Captures: []UiReportCapture{{ID: cartRender, State: test.ui}},
		}}}
		stubValidation(t, report)
		var stdout bytes.Buffer
		code := Run([]string{"validate", "--root", t.TempDir(), "--change", "checkout", "--color", "never"}, &stdout,
			io.Discard)
		if code != test.code || !strings.Contains(stdout.String(), "UI captures") {
			t.Fatalf("%s: validate = %d\n%s", test.ui, code, stdout.String())
		}
	}
	// Without a UI plan the UI verdict is not required.
	stubValidation(t, reportFixture())
	arguments := []string{"validate", "--root", t.TempDir(), "--change", "checkout"}
	if code := Run(arguments, io.Discard, io.Discard); code != 0 {
		t.Fatalf("validate without a UI plan = %d", code)
	}
}
