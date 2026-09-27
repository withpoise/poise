package stele

import (
	"strings"
	"testing"
)

// @verifies scn.uiverification.c78835670b72.unit
func TestUIAnchorsResolveSurfacesAndProducers(t *testing.T) {
	root := discoveredFixture(t)
	// The same scope anchored twice at one place, and a Go producer.
	writeFixture(t, root, "src/checkout.mts", "// @implements "+uiJourneyReq+"\n// @implements "+uiSystemReq+"\n"+
		"// @implements "+uiReceiptReq+"\n/* @presents "+uiFlowScope+" @presents "+uiFlowScope+" */\n"+
		"export function checkoutFlow() { return 1; }\n")
	writeFixture(t, root, "tests/flow_test.go", "package tests\n\nimport \"testing\"\n\n"+
		"// @captures "+uiFlowScope+"\nfunc TestCheckoutCaptures(t *testing.T) {}\n")
	anchors, err := scanUIAnchors(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, anchor := range anchors {
		found = append(found, anchor.Annotation+" "+anchor.Kind+" "+anchor.Path+" "+pointerValue(anchor.Selector))
	}
	want := []string{
		"presents code src/checkout.mts checkoutFlow", "presents code src/checkout.mts checkoutFlow",
		"captures test tests/checkout.test.mts checkout captures",
		"captures test tests/flow_test.go TestCheckoutCaptures",
	}
	if strings.Join(found, "\n") != strings.Join(want, "\n") {
		t.Fatalf("anchors =\n%s", strings.Join(found, "\n"))
	}
	index := runIndex(t, "--root", root, "--change", "checkout")
	if len(index.UiScopes) != 1 {
		t.Fatalf("index UI scopes = %#v", index.UiScopes)
	}
	scope := index.UiScopes[0]
	if scope.ID != uiFlowScope || scope.Scope != "checkout" || scope.Approval != "approved" || scope.Members != 4 ||
		len(scope.Presents) != 1 || scope.Presents[0].Path != "src/checkout.mts" || len(scope.Producers) != 2 ||
		scope.Producers[1].Path != "tests/flow_test.go" {
		t.Fatalf("index scope = %#v", scope)
	}
	report, model := uiContext(t, root)
	review := composeUIReview(report, model, changeScope("checkout"), "implementation", uiReviewSelection{})
	presents := review.UiScopes[0].Presents
	if len(presents) != 1 || pointerValue(presents[0].Selector) != "checkoutFlow" {
		t.Fatalf("review presents = %#v", presents)
	}
	if producers := review.UiScopes[0].Producers; len(producers) != 2 {
		t.Fatalf("review producers = %#v", producers)
	}
	// Detailed checkpoints come from the inventory, not from anchors.
	if members := review.UiScopes[0].Members; len(members) != 4 || members[3].Key != "confirmation" {
		t.Fatalf("members = %#v", members)
	}
	if found := uiDiagnostics(report, "ANCHOR", "UI_"); len(found) != 0 {
		t.Fatalf("findings = %#v", found)
	}
	// An index without a UI plan has no UI field.
	removeFixture(t, root, uiPlanPath)
	if index := runIndex(t, "--root", root, "--change", "checkout"); index.UiScopes != nil {
		t.Fatalf("UI scopes without a plan = %#v", index.UiScopes)
	}
}

// @verifies scn.uiverification.dd461db9d7aa.unit
func TestUIAnchorsKeepBehavioralAnchorsStrict(t *testing.T) {
	root := discoveredFixture(t)
	writeFixture(t, root, "src/checkout.mts", "// @implements "+uiJourneyReq+"\n// @implements "+uiReceiptReq+"\n"+
		"// @presents "+uiFlowScope+"\n// @presents "+uiSystemReq+"\nexport function checkoutFlow() { return 1; }\n")
	writeFixture(t, root, "tests/checkout.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+uiJourneyScn+".unit\nvoid test(\"journey\", () => {});\n"+
		"// @captures "+uiSystemScn+"\nvoid test(\"system\", () => {});\n"+
		"// @verifies "+uiReceiptScn+".unit\nvoid test(\"receipt\", () => {});\n"+
		"// @captures "+uiFlowScope+"\n// @verifies "+uiFlowScope+"\nvoid test(\"checkout captures\", () => {});\n")
	report := verifyUI(t, root, "implementation", nil)
	if missing := diagnosticsWithCode(report.Diagnostics, "LINK_CODE_MISSING"); len(missing) != 1 ||
		identityOf(missing[0]) != uiSystemReq {
		t.Fatalf("LINK_CODE_MISSING = %#v", missing)
	}
	if missing := diagnosticsWithCode(report.Diagnostics, "LINK_EVIDENCE_MISSING"); len(missing) != 1 ||
		identityOf(missing[0]) != uiSystemScn+".unit" {
		t.Fatalf("LINK_EVIDENCE_MISSING = %#v", missing)
	}
	kinds := diagnosticsWithCode(report.Diagnostics, "ANCHOR_KIND")
	var named []string
	for _, item := range kinds {
		named = append(named, identityOf(item)+" "+item.Source.Path)
	}
	for _, want := range []string{
		uiFlowScope + " tests/checkout.test.mts", uiSystemReq + " src/checkout.mts",
		uiSystemScn + " tests/checkout.test.mts",
	} {
		if !contains(named, want) {
			t.Fatalf("ANCHOR_KIND does not name %s: %v", want, named)
		}
	}
	// ANCHOR_KIND applies in the proposal stage too.
	if proposal := verifyUI(t, root, "proposal", nil); len(diagnosticsWithCode(proposal.Diagnostics,
		"ANCHOR_KIND")) != 3 {
		t.Fatalf("proposal ANCHOR_KIND = %#v", diagnosticsWithCode(proposal.Diagnostics, "ANCHOR_KIND"))
	}
	// The behavioral grammar still rejects every form it rejected before.
	for _, comment := range []string{
		"@verifies " + uiFlowScope, "@implements " + uiFlowScope, "@presents " + uiJourneyReq,
		"@verifies " + uiJourneyScn + ".visual", "@verifies " + uiJourneyScn + ".render",
	} {
		matches := anchorPattern.FindAllStringSubmatch(comment, -1)
		if strings.HasPrefix(comment, "@verifies "+uiJourneyScn) {
			if len(matches) != 1 || matches[0][3] != "" {
				t.Fatalf("%q gained an evidence suffix: %v", comment, matches)
			}
			continue
		}
		if len(matches) != 0 {
			t.Fatalf("the behavioral grammar matched %q", comment)
		}
	}
}

// @verifies scn.uiverification.06710551a588.unit
func TestUIAnchorsReportAMissingSurfaceOrProducer(t *testing.T) {
	root := discoveredFixture(t)
	dropFlowAnchors(t, root)
	report := verifyUI(t, root, "implementation", nil)
	for _, code := range []string{"UI_SURFACE_MISSING", "UI_CAPTURE_PRODUCER_MISSING"} {
		found := diagnosticsWithCode(report.Diagnostics, code)
		if len(found) != 1 || identityOf(found[0]) != uiFlowScope || found[0].Source.Path != uiPlanPath {
			t.Fatalf("%s = %#v", code, found)
		}
	}
	if proposal := verifyUI(t, root, "proposal", nil); proposal.Verdicts.Linkage != "pass" {
		t.Fatalf("the proposal stage requires anchors: %#v", proposal.Diagnostics)
	}
	// A scope without an approval is reported as unapproved, not as missing
	// its anchors.
	plan := readUIPlanFile(t, root)
	plan.Scopes[0].Approval = nil
	writeUIPlan(t, root, plan)
	if report := verifyUI(t, root, "implementation", nil); len(uiDiagnostics(report, "UI_SURFACE",
		"UI_CAPTURE")) != 0 {
		t.Fatalf("an unapproved scope needs anchors: %#v", report.Diagnostics)
	}
}

// @verifies scn.uiverification.f56b97fd9e01.unit
func TestUIAnchorsRejectAnAnchorForAnUnplannedScope(t *testing.T) {
	root := discoveredFixture(t)
	unplanned := "ui.checkout.999999999999"
	writeFixture(t, root, "tests/other.test.mts", "import test from \"node:test\";\n\n"+
		"// @captures "+unplanned+"\nvoid test(\"other captures\", () => {});\n")
	report := verifyUI(t, root, "implementation", nil)
	found := diagnosticsWithCode(report.Diagnostics, "ANCHOR_UI_UNPLANNED")
	if len(found) != 1 || found[0].Source.Path != "tests/other.test.mts" || found[0].Source.Line != 3 ||
		identityOf(found[0]) != unplanned {
		t.Fatalf("ANCHOR_UI_UNPLANNED = %#v", found)
	}
	// A scope another change plans is not unplanned here.
	writeFixture(t, root, "openspec/changes/other/"+uiPlanFile, `{"schemaVersion": 1, "changeId": "other", `+
		`"scopes": [{"id": "`+unplanned+`"}]}`)
	if report := verifyUI(t, root, "implementation", nil); len(diagnosticsWithCode(report.Diagnostics,
		"ANCHOR_UI_UNPLANNED")) != 0 {
		t.Fatal("an anchor of another change's scope is reported")
	}
}

func TestUIAnchorsEdgeCases(t *testing.T) {
	root := discoveredFixture(t)
	// An unattached anchor and a behavioral identity of another change.
	writeFixture(t, root, "src/loose.mts", "// @presents "+uiFlowScope+"\n\nif (loose) start();\n"+
		"// @presents req.other.aaaaaaaaaaaa\nexport function other() {}\n")
	writeFixture(t, root, "openspec/changes/other/specs/other/spec.md", "### Requirement: Other\n"+
		"Verification-ID: req.other.aaaaaaaaaaaa\n")
	report := verifyUI(t, root, "implementation", nil)
	if unattached := diagnosticsWithCode(report.Diagnostics, "ANCHOR_TARGET_MISSING"); len(unattached) != 1 ||
		unattached[0].Source.Path != "src/loose.mts" {
		t.Fatalf("ANCHOR_TARGET_MISSING = %#v", unattached)
	}
	if kinds := diagnosticsWithCode(report.Diagnostics, "ANCHOR_KIND"); len(kinds) != 0 {
		t.Fatalf("another change's identity is reported: %#v", kinds)
	}
	removeFixture(t, root, "src/loose.mts")

	// With targets, anchors must lie in their scope's target paths, and a
	// scope of an unselected target is not checked.
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "targets": {"web": {"paths": ["web/**"]}, `+
		`"ios": {"paths": ["ios/**"]}}}`)
	plan := readUIPlanFile(t, root)
	plan.Scopes[0].Target = "web"
	writeUIPlan(t, root, plan)
	parsed, err := withConfig(options{root: root, changeID: "checkout"})
	if err != nil {
		t.Fatal(err)
	}
	_, model, err := loadUIContext(root, resolveScope(parsed))
	if err != nil {
		t.Fatal(err)
	}
	diagnostics := model.linkageDiagnostics("implementation")
	outside := diagnosticsWithCode(diagnostics, "ANCHOR_TARGET_OUTSIDE_PATHS")
	if len(outside) != 2 || outside[0].target != "web" ||
		!strings.Contains(outside[0].Message, "outside its paths (web/**)") {
		t.Fatalf("ANCHOR_TARGET_OUTSIDE_PATHS = %#v", outside)
	}
	parsed.selectedTargets = []string{"ios"}
	_, model, err = loadUIContext(root, resolveScope(parsed))
	if err != nil {
		t.Fatal(err)
	}
	if found := model.linkageDiagnostics("implementation"); len(found) != 0 {
		t.Fatalf("an unselected scope is checked: %#v", found)
	}
	if model.verdict("") != "passed" || len(model.selectedScopes()) != 0 {
		t.Fatalf("an unselected scope counts: %s", model.verdict(""))
	}
}
