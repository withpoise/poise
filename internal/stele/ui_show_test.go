package stele

import (
	"strings"
	"testing"
)

// @verifies scn.uiverification.874ae9d7b5a9.unit
func TestUIShowPresentsTheIntendedScopeAtPlanReview(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	code, stdout, stderr := runUI(t, root, "show", "--change", "checkout", "--phase", "plan", "--json")
	if code != 0 {
		t.Fatalf("ui show = %d\n%s", code, stderr)
	}
	var review UiReviewV1
	mustJSONUnmarshal(t, stdout, &review)
	scope := review.UiScopes[0]
	var behavior []string
	for _, item := range scope.Behavior {
		behavior = append(behavior, item.Kind+" "+item.ID+" "+item.Title)
	}
	var members []string
	for _, member := range scope.Members {
		members = append(members, member.Key)
	}
	if review.SchemaVersion != 1 || review.Phase != "plan" || review.Scope.ID != "checkout" ||
		strings.Join(behavior, "; ") != "requirement "+uiJourneyReq+" Checkout journey; scenario "+uiJourneyScn+
			" Complete a purchase" ||
		scope.Design.Locator != uiDesignPath || len(scope.Variants) != 2 ||
		scope.Variants[1].Environment.Theme != "dark" ||
		scope.Inventory.Members != 4 || strings.Join(members, ",") != "cart,address,payment,confirmation" ||
		scope.Members[0].Order != 1 || scope.Approval.State != "pending" {
		t.Fatalf("plan review = %s", stdout)
	}
	for _, absent := range []string{"captures", "\"verdict\"", "presents", "behaviorEvidence"} {
		if strings.Contains(stdout, absent) {
			t.Fatalf("the plan review contains %s:\n%s", absent, stdout)
		}
	}
	if review.Digest != uiReviewDigest(review) {
		t.Fatalf("digest = %s", review.Digest)
	}
	// The same inputs give the same bytes.
	if _, again, _ := runUI(t, root, "show", "--change", "checkout", "--phase", "plan", "--json"); again != stdout {
		t.Fatal("ui show is not deterministic")
	}
}

// @verifies scn.uiverification.d73c6a50648b.unit
func TestUIShowPresentsCurrentEvidenceAtImplementationReview(t *testing.T) {
	root := discoveredFixture(t)
	recording := uiFlowScope + ".payment.dark-compact.recording"
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Capture == cartRender {
			result.Status = uiStatusMismatch
			result.Diff = writeMedia(t, root, "artifacts/ui/captures/cart.diff.png", "image/png", pngBytes(390, 844, 3))
		}
	})
	writeFixture(t, root, "artifacts/test-results.json", "")
	evidence := passingEvidence(t, root, uiJourneyScn)
	if err := writeJSON(root+"/artifacts/test-results.json", evidence); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--json")
	var review UiReviewV1
	mustJSONUnmarshal(t, stdout, &review)
	scope := review.UiScopes[0]
	if code != 0 || review.Phase != "implementation" || review.Verdict != "failed" || scope.Verdict != "failed" ||
		len(scope.Presents) != 1 || scope.Presents[0].Path != "src/checkout.mts" || len(scope.Members) != 4 {
		t.Fatalf("implementation review = %d %s", code, stdout)
	}
	captures := make(map[string]UiReviewCapture)
	for _, member := range scope.Members {
		for _, capture := range member.Captures {
			captures[capture.ID] = capture
		}
	}
	if mismatch := captures[cartRender]; mismatch.State != "failed" || mismatch.Actual == nil || mismatch.Diff == nil ||
		mismatch.Findings[0].Code != "UI_RESULT_MISMATCHED" {
		t.Fatalf("mismatched capture = %#v", mismatch)
	}
	if passed := captures[recording]; passed.State != "passed" || passed.Recording == nil || !passed.Current ||
		passed.Revision != "abc123" {
		t.Fatalf("passed recording = %#v", passed)
	}
	if evidence := scope.BehaviorEvidence; len(evidence) != 1 || evidence[0].ID != uiJourneyScn+".unit" ||
		evidence[0].Execution.Outcome != "failed" || evidence[0].Approval != "approved" {
		t.Fatalf("behavioral evidence = %#v", evidence)
	}
	// Evidence the plan does not list is marked as unplanned.
	plan := readUIPlanFile(t, root)
	plan.Scopes[0].Links.BehaviorEvidence = []string{uiJourneyScn + ".e2e"}
	writeUIPlan(t, root, plan)
	_, stdout, _ = runUI(t, root, "show", "--change", "checkout", "--json")
	mustJSONUnmarshal(t, stdout, &review)
	if evidence := review.UiScopes[0].BehaviorEvidence; evidence[0].Approval != "unplanned" {
		t.Fatalf("unplanned evidence = %#v", evidence)
	}
}

// @verifies scn.uiverification.c03835575954.unit
func TestUIShowKeepsTerminalOutputUseful(t *testing.T) {
	root := uiFixture(t)
	scope := flowScope(root)
	scope.Design.Selector, scope.Design.Preview = "checkout-flow", "design/preview.png"
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	approveUIFixture(t, root)
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Capture == cartRender {
			result.Status, result.Reason = uiStatusMissing, "the simulator is not installed"
			result.Expected, result.Actual = nil, nil
		}
	})
	code, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--color", "never")
	if code != 0 || strings.Contains(stdout, "\x1b[") {
		t.Fatalf("ui show = %d\n%s", code, stdout)
	}
	lines := strings.Split(stdout, "\n")
	count := 0
	for _, line := range lines {
		if strings.HasPrefix(line, "    ") && strings.Contains(line, " · render") ||
			strings.Contains(line, " · recording") {
			count++
		}
	}
	if count != 7 {
		t.Fatalf("%d capture lines, want 7:\n%s", count, stdout)
	}
	for _, want := range []string{
		"stele " + Version + " · ui show · change checkout · implementation phase",
		"    ! unavailable  light-wide · render  — the simulator is not installed",
		"    ✓ passed       light-wide · render  expected artifacts/ui/captures/" + uiFlowScope +
			".address.light-wide.render.expected.png  actual artifacts/ui/captures/" + uiFlowScope +
			".address.light-wide.render.actual.png",
		"recording artifacts/ui/captures/" + uiFlowScope + ".payment.dark-compact.recording.webm",
		"Unavailable providers\n  ! the simulator is not installed (1 capture)",
		"  design      file · design/checkout.png · selector checkout-flow · sha256:",
		"  preview     design/preview.png",
		"  presents    src/checkout.mts:4 checkoutFlow",
		"  captures    tests/checkout.test.mts:8 checkout captures",
		"  evidence    " + uiJourneyScn + ".unit not run (approved)",
		"  1. cart  checkpoint  Cart",
		"UI verdict: unavailable",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("output lacks %q:\n%s", want, stdout)
		}
	}
	if _, colored, _ := runUI(t, root, "show", "--change", "checkout", "--color", "always"); !strings.Contains(colored,
		"\x1b[33m!\x1b[0m unavailable") {
		t.Fatalf("colored output:\n%s", colored)
	}
}

func TestUIShowSelectionsAndScopes(t *testing.T) {
	root := twoScopeFixture(t)
	for _, test := range []struct {
		selection string
		scopes    int
		members   int
	}{
		{uiFlowScope, 1, 4}, {uiFlowScope + ".payment", 1, 1}, {uiSystemScn, 1, 1}, {uiJourneyReq, 1, 4},
	} {
		code, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--json", "--phase", "plan", test.selection)
		var review UiReviewV1
		mustJSONUnmarshal(t, stdout, &review)
		if code != 0 || len(review.UiScopes) != test.scopes || len(review.UiScopes[0].Members) != test.members {
			t.Fatalf("%s = %d %s", test.selection, code, stdout)
		}
	}
	if code, _, stderr := runUI(t, root, "show", "--change", "checkout", uiReceiptScn); code != 2 ||
		!strings.Contains(stderr, "names no UI scope, member, requirement, or scenario") {
		t.Fatalf("unknown selection = %d %s", code, stderr)
	}
	if code, _, stderr := runUI(t, root, "show", "--change", "checkout", "--phase", "draft"); code != 2 ||
		!strings.Contains(stderr, "unknown --phase value") {
		t.Fatalf("unknown phase = %d %s", code, stderr)
	}
	// A scope that is not discovered yet says so.
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{{
		ID:   "ui.checkout.3d4e5f6a7b8c",
		Kind: "flow", Links: UiLinks{Scenarios: []string{uiReceiptScn}}, Design: flowScope(root).Design,
		Entrypoint: UiEntrypoint{Kind: "web", Ref: "receipt"}, Variants: []UiVariant{{Key: "base"}},
	}}})
	if _, stdout, _ := runUI(t, root, "show", "--change", "checkout"); !strings.Contains(stdout,
		"inventory   not discovered") || !strings.Contains(stdout, "variants    base (defaults)") {
		t.Fatalf("undiscovered scope:\n%s", stdout)
	}

	// The current specifications merge archived UI plans in archive order.
	archived := uiFixture(t)
	archive := "openspec/changes/archive/2026-09-21-checkout/"
	writeFixture(t, archived, "openspec/specs/checkout/spec.md", uiSpec)
	writeFixture(t, archived, archive+"specs/checkout/spec.md", uiSpec)
	writeFixture(t, archived, archive+"linkage-plan.json", readTestFile(t, archived,
		"openspec/changes/checkout/linkage-plan.json"))
	writeFixture(t, archived, archive+uiPlanFile, readTestFile(t, archived, uiPlanPath))
	writeFixture(t, archived, "openspec/changes/archive/2026-09-22-again/"+uiPlanFile,
		readTestFile(t, archived, uiPlanPath))
	removeFixture(t, archived, "openspec/changes/checkout")
	code, stdout, _ := runUI(t, archived, "show", "--specs", "--phase", "plan")
	if code != 0 || !strings.Contains(stdout, "ui show · current specifications · plan phase") ||
		!strings.Contains(stdout, uiFlowScope+"  flow") {
		t.Fatalf("--specs show = %d\n%s", code, stdout)
	}
	parsed, _ := withConfig(options{root: archived, specs: true})
	specsReport, err := verifyScope(verifyRequest{root: archived, scope: resolveScope(parsed), mode: "proposal"})
	if err != nil {
		t.Fatal(err)
	}
	duplicate := diagnosticsWithCode(specsReport.Diagnostics, "UI_PLAN_INVALID")
	if len(duplicate) != 1 || !strings.Contains(duplicate[0].Message, "is planned again in openspec/changes/archive/"+
		"2026-09-22-again/"+uiPlanFile) {
		t.Fatalf("duplicate archived scope = %#v", duplicate)
	}
	empty := evidenceFixture(t)
	if code, stdout, _ := runUI(t, empty, "show", "--change", "example"); code != 0 ||
		!strings.Contains(stdout, "The change example has no UI plan") {
		t.Fatalf("no plan = %d %s", code, stdout)
	}
	if code, stdout, _ := runUI(t, empty, "show", "--specs"); code != 2 || stdout != "" {
		t.Fatalf("no specifications = %d %s", code, stdout)
	}
}
