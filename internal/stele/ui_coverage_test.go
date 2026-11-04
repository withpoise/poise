package stele

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// designFile is a committed design file of the UI fixture with its digest.
func designFile(t *testing.T, root, relative string) UiDesignCell {
	t.Helper()
	writeFixture(t, root, relative, "design "+relative)
	return UiDesignCell{Locator: relative, Digest: uiContentDigest([]byte("design " + relative))}
}

// threeVariantComponents is the component set of the UI fixture planned in
// light, dark, and mobile, with the component anchors and no flow scope.
func threeVariantComponents(t *testing.T, root string, policy *UiDesignCoveragePolicy) UiScope {
	t.Helper()
	scope := componentScope(root)
	scope.Variants = []UiVariant{{Key: "light"}, {Key: "dark", Theme: "dark"}, {Key: "mobile", Device: "iphone-15"}}
	scope.DesignCoverage = policy
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	dropFlowAnchors(t, root)
	writeFixture(t, root, "src/components.mts", "// @presents "+uiComponentScope+"\nexport function catalog() {}\n"+
		"// @captures "+uiComponentScope+"\nexport function captureCatalog() {}\n")
	return scope
}

// coverageOf loads the fixture and derives one scope's matrix.
func coverageOf(t *testing.T, root, scope, phase string) UiDesignCoverage {
	t.Helper()
	_, model := uiContext(t, root)
	return designCoverage(model.scopes[scope], model.config, phase, nil)
}

// cellStates renders every row as key: variant=state, ...
func cellStates(coverage UiDesignCoverage) []string {
	rows := make([]string, 0, len(coverage.Rows))
	for _, row := range coverage.Rows {
		cells := make([]string, 0, len(row.Cells))
		for _, cell := range row.Cells {
			cells = append(cells, cell.Variant+"="+cell.State)
		}
		rows = append(rows, row.Key+": "+strings.Join(cells, " "))
	}
	return rows
}

// @verifies scn.designcoverage.15e776814244.unit
func TestDesignCoverageClassifiesEveryCellOfAComponentSet(t *testing.T) {
	root := uiFixture(t)
	threeVariantComponents(t, root, nil)
	all := map[string][]string{"light": {"render"}, "dark": {"render"}, "mobile": {"render"}}
	light, dark := designFile(t, root, "design/button-light.png"), designFile(t, root, "design/button-dark.png")
	dark.Selector = "frame:button/dark"
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{
		{
			Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button"), Variants: all,
			Designs: map[string]UiDesignCell{"light": light, "dark": dark},
		},
		{
			Key: "dialog", Kind: "component", Title: "Dialog", SourceDigest: digestOf("dialog"),
			Variants: map[string][]string{"light": {"render"}, "dark": {"render"}},
			Designs: map[string]UiDesignCell{
				"light": designFile(t, root, "design/dialog-light.png"),
				"dark":  designFile(t, root, "design/dialog-dark.png"),
			},
		},
		{
			Key: "field", Kind: "component", Title: "Field", SourceDigest: digestOf("field"), Variants: all,
			Designs: map[string]UiDesignCell{
				"light":  designFile(t, root, "design/field-light.png"),
				"dark":   {NotApplicable: "the field uses its light design in dark mode"},
				"mobile": designFile(t, root, "design/field-mobile.png"),
			},
		},
	}))
	coverage := coverageOf(t, root, uiComponentScope, reviewPhasePlan)
	want := []string{
		"button: light=present dark=present mobile=missing-optional",
		"dialog: light=present dark=present mobile=not-applicable",
		"field: light=present dark=not-applicable mobile=present",
	}
	if got := cellStates(coverage); !reflect.DeepEqual(got, want) {
		t.Fatalf("cells = %v, want %v", got, want)
	}
	variants := make([]string, 0)
	for _, variant := range coverage.Variants {
		variants = append(variants, variant.Key+" "+variant.Policy+" "+variant.PolicySource)
	}
	if strings.Join(variants, ", ") != "light optional default, dark optional default, mobile optional default" {
		t.Fatalf("variants = %v", variants)
	}
	button := coverage.Rows[0].Cells
	if *button[0].Design != (UiCoverageDesign{Locator: light.Locator, Digest: light.Digest}) ||
		*button[1].Design != (UiCoverageDesign{Locator: dark.Locator, Selector: dark.Selector, Digest: dark.Digest}) ||
		button[2].Design != nil {
		t.Fatalf("button cells = %#v", button)
	}
	if field := coverage.Rows[2].Cells[1]; field.Reason != "the field uses its light design in dark mode" ||
		field.Design != nil {
		t.Fatalf("field dark cell = %#v", field)
	}
	if dialog := coverage.Rows[1].Cells[2]; dialog.Reason != "" {
		t.Fatalf("dialog mobile cell = %#v", dialog)
	}
	var out strings.Builder
	renderDesignCoverage(&out, coverage, reportStyle{})
	if want := "    field  light ✓ present · dark – not-applicable (the field uses its light design in dark mode) · " +
		"mobile ✓ present\n"; !strings.Contains(out.String(), want) {
		t.Fatalf("rendered matrix lacks %q:\n%s", want, out.String())
	}
	counts := *coverage.Counts
	if counts != (UiCoverageCounts{Present: 6, MissingOptional: 1, NotApplicable: 2}) ||
		counts.Present+counts.MissingRequired+counts.MissingOptional+counts.NotApplicable != 9 {
		t.Fatalf("counts = %#v", counts)
	}
	// Under a required scope policy the same gap is required.
	threeVariantComponents(t, root, &UiDesignCoveragePolicy{Missing: "required"})
	if got := cellStates(coverageOf(t, root, uiComponentScope, reviewPhasePlan)); got[0] !=
		"button: light=present dark=present mobile=missing-required" {
		t.Fatalf("required cells = %v", got)
	}
}

// A member-wide design counts for every listed variant without its own
// declaration; a variant's own not-applicable reason still wins.
func TestDesignCoverageCountsAMemberWideDesign(t *testing.T) {
	root := uiFixture(t)
	threeVariantComponents(t, root, &UiDesignCoveragePolicy{Missing: "required"})
	all := map[string][]string{"light": {"render"}, "dark": {"render"}, "mobile": {"render"}}
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{{
		Key: "badge", Kind: "component", Title: "Badge", SourceDigest: digestOf("badge"), Variants: all,
		Design:  &UiReference{Ref: "design/badge.png", Digest: digestOf("badge design")},
		Designs: map[string]UiDesignCell{"mobile": {NotApplicable: "badges are hidden on mobile"}},
	}}))
	coverage := coverageOf(t, root, uiComponentScope, reviewPhasePlan)
	if got := cellStates(coverage); got[0] != "badge: light=present dark=present mobile=not-applicable" {
		t.Fatalf("cells = %v", got)
	}
	if design := coverage.Rows[0].Cells[1].Design; !design.MemberWide || design.Locator != "design/badge.png" {
		t.Fatalf("member-wide design = %#v", design)
	}
}

// @verifies scn.designcoverage.85c7c73cef73.unit
func TestDesignCoverageShowsAFlowAsAnOrderedCheckpointStrip(t *testing.T) {
	root := uiFixture(t)
	flow := flowScope(root)
	flow.Variants = []UiVariant{{Key: "desktop"}, {Key: "mobile", Device: "iphone-15"}}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flow}})
	both := map[string][]string{"desktop": {"render"}, "mobile": {"render"}}
	checkpoint := func(key string, order int, variants map[string][]string) UiInventoryMember {
		return UiInventoryMember{
			Key: key, Kind: "checkpoint", Order: order, Title: strings.ToUpper(key[:1]) + key[1:],
			SourceDigest: digestOf(key), Variants: variants,
		}
	}
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", []UiInventoryMember{
		checkpoint("cart", 1, both), checkpoint("address", 2, both), checkpoint("payment", 3, both),
		checkpoint("confirmation", 4, both),
	}))
	approveUIFixture(t, root)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", []UiInventoryMember{
		checkpoint("cart", 1, both), checkpoint("payment", 2, both), checkpoint("address", 3, both),
		checkpoint("review", 4, map[string][]string{"desktop": {"recording", "render"}, "mobile": {"render"}}),
	}))
	coverage := coverageOf(t, root, uiFlowScope, reviewPhasePlan)
	rows := make([]string, 0)
	for _, row := range coverage.Rows {
		rows = append(rows, coverageRowLabel(row))
	}
	want := []string{"1. cart", "2. payment (moved from 3)", "3. address (moved from 2)", "4. review (added)"}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows = %v, want %v", rows, want)
	}
	if payment := coverage.Rows[1]; payment.Change != "moved" || payment.ApprovedOrder != 3 {
		t.Fatalf("payment row = %#v", payment)
	}
	if len(coverage.Removed) != 1 || coverage.Removed[0] != (UiCoverageRemovedRow{
		Key: "confirmation", Kind: "checkpoint", Order: 4, Title: "Confirmation",
	}) {
		t.Fatalf("removed = %#v", coverage.Removed)
	}
	recording := coverage.Recording
	if recording == nil || recording.Design.Locator != uiDesignPath || recording.Design.Digest != flow.Design.Digest ||
		len(recording.Cells) != 2 {
		t.Fatalf("recording row = %#v", recording)
	}
	desktop := recording.Cells[0]
	if desktop.State != coveragePresent || strings.Join(desktop.Checkpoints, ",") != "review" {
		t.Fatalf("desktop recording = %#v", desktop)
	}
	if mobile := recording.Cells[1]; mobile.State != coverageNotApplicable || mobile.Checkpoints != nil {
		t.Fatalf("mobile recording = %#v", mobile)
	}
	var out strings.Builder
	renderDesignCoverage(&out, coverage, reportStyle{})
	for _, want := range []string{
		"    2. payment (moved from 3)  desktop ○ missing-optional · mobile ○ missing-optional\n",
		"    recording  desktop ✓ present (review) · mobile – not-applicable · design " + uiDesignPath + "\n",
		"    4. confirmation  removed\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("rendered matrix lacks %q:\n%s", want, out.String())
		}
	}
	// A member selection narrows the rows and drops the recording row.
	_, model := uiContext(t, root)
	narrowed := designCoverage(model.scopes[uiFlowScope], model.config, reviewPhasePlan,
		map[string]bool{uiFlowScope + ".payment": true})
	if len(narrowed.Rows) != 1 || narrowed.Removed != nil || narrowed.Recording != nil {
		t.Fatalf("narrowed = %#v", narrowed)
	}
}

// @verifies scn.designcoverage.962e73d50ec5.unit
func TestDesignCoverageIsUnavailableWithoutAnInventory(t *testing.T) {
	root := uiFixture(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"ui": {"designCoverage": {"missing": "required"}}}`)
	coverage := coverageOf(t, root, uiFlowScope, reviewPhasePlan)
	if !strings.Contains(coverage.Unavailable, "stele ui discover") || coverage.Rows != nil ||
		coverage.Counts != nil || coverage.Recording != nil || coverage.Variants != nil {
		t.Fatalf("coverage = %#v", coverage)
	}
	var out strings.Builder
	renderDesignCoverage(&out, coverage, reportStyle{})
	if out.String() != "  coverage    "+uiCoverageUnavailable+"\n" {
		t.Fatalf("rendered = %q", out.String())
	}
	if found := uiDiagnostics(verifyUI(t, root, "proposal", nil), "UI_DESIGN_MISSING"); len(found) != 0 {
		t.Fatalf("design findings = %#v", found)
	}
}

// @verifies scn.designcoverage.e91d41ace01d.unit
func TestDesignCoverageShowsOptionalGapsWithoutFailing(t *testing.T) {
	root := discoveredFixture(t)
	before := verifyUI(t, root, "proposal", nil)
	beforeCodes := verifyExitCodes(root)
	coverage := coverageOf(t, root, uiFlowScope, reviewPhasePlan)
	if coverage.Counts.MissingOptional != 6 || coverage.Counts.MissingRequired != 0 {
		t.Fatalf("counts = %#v", coverage.Counts)
	}
	if found := uiDiagnostics(before, "UI_DESIGN_MISSING"); len(found) != 0 {
		t.Fatalf("design findings = %#v", found)
	}
	// Declaring every design removes the gaps, and nothing else changes.
	members := flowMembers()
	for index := range members {
		members[index].Designs = map[string]UiDesignCell{}
		for variant := range members[index].Variants {
			members[index].Designs[variant] = UiDesignCell{
				Locator: "design/" + variant + ".png", Digest: digestOf(variant),
			}
		}
	}
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", members))
	approveUIFixture(t, root)
	after := verifyUI(t, root, "proposal", nil)
	if coverage := coverageOf(t, root, uiFlowScope, reviewPhasePlan); coverage.Counts.MissingOptional != 0 {
		t.Fatalf("counts after declaring designs = %#v", coverage.Counts)
	}
	if before.Verdicts != after.Verdicts || before.Verdicts.Linkage != "pass" ||
		!reflect.DeepEqual(diagnosticCodes(before.Diagnostics), diagnosticCodes(after.Diagnostics)) {
		t.Fatalf("verdicts %#v %#v, diagnostics %v %v", before.Verdicts, after.Verdicts,
			diagnosticCodes(before.Diagnostics), diagnosticCodes(after.Diagnostics))
	}
	if afterCodes := verifyExitCodes(root); !reflect.DeepEqual(beforeCodes, afterCodes) {
		t.Fatalf("exit codes %v, then %v", beforeCodes, afterCodes)
	}
}

// verifyExitCodes runs stele verify in both stages and returns the codes.
func verifyExitCodes(root string) []int {
	codes := make([]int, 0, 2)
	for _, stage := range []string{"proposal", "implementation"} {
		codes = append(codes, Run([]string{"verify", "--stage", stage, "--change", "checkout", "--root", root},
			&bytes.Buffer{}, &bytes.Buffer{}))
	}
	return codes
}

// requiredExceptionFixture requires designs in the project and makes the
// scope's dark variant optional; two members lack dark and one lacks light.
func requiredExceptionFixture(t *testing.T) string {
	t.Helper()
	root := uiFixture(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"ui": {"designCoverage": {"missing": "required"}}}`)
	scope := componentScope(root)
	scope.Variants = []UiVariant{{Key: "light"}, {Key: "dark", Theme: "dark"}}
	scope.DesignCoverage = &UiDesignCoveragePolicy{Variants: map[string]string{"dark": "optional"}}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flowScope(root), scope}})
	both := map[string][]string{"light": {"render"}, "dark": {"render"}}
	member := func(key string, designs map[string]UiDesignCell) UiInventoryMember {
		return UiInventoryMember{
			Key: key, Kind: "component", Title: key, SourceDigest: digestOf(key), Variants: both, Designs: designs,
		}
	}
	cell := UiDesignCell{Locator: "design/components.png", Selector: "any", Digest: digestOf("components")}
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{
		member("button", map[string]UiDesignCell{"light": cell}),
		member("field", map[string]UiDesignCell{"light": cell}),
		member("tabs", map[string]UiDesignCell{"dark": cell}),
	}))
	return root
}

// @verifies scn.designcoverage.d723d99d08c2.unit
func TestDesignCoverageRequiresDesignsWithAPerVariantException(t *testing.T) {
	root := requiredExceptionFixture(t)
	for _, mode := range []string{"proposal", "implementation"} {
		found := uiDiagnostics(verifyUI(t, root, mode, nil), "UI_DESIGN_MISSING")
		if len(found) != 1 || found[0].Severity != "error" || pointerValue(found[0].IdentityID) != uiComponentScope ||
			found[0].Message != "UI scope "+uiComponentScope+" has no design for member tabs in variant light, "+
				"which the project policy requires." {
			t.Fatalf("%s findings = %#v", mode, found)
		}
	}
	coverage := coverageOf(t, root, uiComponentScope, reviewPhasePlan)
	want := []string{
		"button: light=present dark=missing-optional", "field: light=present dark=missing-optional",
		"tabs: light=missing-required dark=present",
	}
	if got := cellStates(coverage); !reflect.DeepEqual(got, want) {
		t.Fatalf("cells = %v", got)
	}
	if coverage.Variants[1] != (UiCoverageVariant{"dark", "optional", "scope variant"}) {
		t.Fatalf("variants = %#v", coverage.Variants)
	}
}

// @verifies scn.designcoverage.ecabd908a0d8.unit
func TestDesignCoverageIsCarriedInTheVerificationReport(t *testing.T) {
	root := uiFixture(t)
	scope := componentScope(root)
	scope.Variants = []UiVariant{{Key: "light"}, {Key: "dark", Theme: "dark"}}
	scope.DesignCoverage = &UiDesignCoveragePolicy{Variants: map[string]string{"light": "required"}}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	thumbnail := writeMedia(t, root, "artifacts/ui/thumbnails/field.png", "image/png", pngBytes(390, 844, 1))
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{
		{
			Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button"),
			Variants: map[string][]string{"light": {"render"}, "dark": {"render"}},
		},
		{
			Key: "field", Kind: "component", Title: "Field", SourceDigest: digestOf("field"),
			Variants: map[string][]string{"light": {"render"}},
			Designs: map[string]UiDesignCell{"light": {
				Locator: "design/field.png", Digest: digestOf("field design"), Thumbnail: thumbnail,
			}},
		},
	}))
	var stdout, stderr bytes.Buffer
	Run([]string{"verify", "--change", "checkout", "--json", "--root", root}, &stdout, &stderr)
	var report Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("report: %v\n%s%s", err, stdout.String(), stderr.String())
	}
	coverage := report.UI.Scopes[0].DesignCoverage
	if coverage == nil || strings.Join(cellStates(*coverage), "; ") !=
		"button: light=missing-required dark=missing-optional; field: light=present dark=not-applicable" {
		t.Fatalf("report coverage = %#v", coverage)
	}
	if strings.Contains(stdout.String(), "thumbnail") || strings.Contains(stdout.String(), thumbnail.Ref) {
		t.Fatal("the report carries a thumbnail")
	}
	if found := uiDiagnostics(report, "UI_DESIGN_MISSING"); len(found) != 1 ||
		!strings.Contains(found[0].Message, "member button in variant light, which the scope variant policy") {
		t.Fatalf("design findings = %#v", found)
	}
	// The review view keeps the thumbnail; the report form drops it.
	_, model := uiContext(t, root)
	full := designCoverage(model.scopes[uiComponentScope], model.config, reviewPhasePlan, nil)
	if full.Rows[1].Cells[0].Design.Thumbnail == nil ||
		withoutCoverageThumbnails(full).Rows[1].Cells[0].Design.Thumbnail != nil ||
		full.Rows[1].Cells[0].Design.Thumbnail == nil {
		t.Fatalf("thumbnails = %#v", full.Rows[1].Cells[0])
	}
	if unavailable := withoutCoverageThumbnails(UiDesignCoverage{Unavailable: "x"}); unavailable.Rows != nil {
		t.Fatalf("unavailable coverage gained rows: %#v", unavailable)
	}
}

// @verifies scn.designcoverage.e445097a5d17.unit
func TestPlannedScreenWithoutAnyDesign(t *testing.T) {
	root := uiFixture(t)
	scope := threeVariantComponents(t, root, &UiDesignCoveragePolicy{
		Missing: "required", Variants: map[string]string{"mobile": "optional"},
	})
	scope.Kind, scope.Entrypoint.Kind = "surface-set", "web-app"
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	member := UiInventoryMember{
		Key: "planned", Kind: "screen", Title: "Still to design", SourceDigest: digestOf("planned"),
		Variants: map[string][]string{"light": {"render"}, "dark": {"render"}, "mobile": {"render"}},
	}
	if problem := uiMemberProblem(member, scope, map[string]bool{}); problem != "" {
		t.Fatal(problem)
	}
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{member}))
	_, model := uiContext(t, root)
	state := model.scopes[uiComponentScope]
	for _, phase := range []string{reviewPhasePlan, reviewPhaseImplementation} {
		coverage := designCoverage(state, model.config, phase, nil)
		want := []string{"planned: light=missing-required dark=missing-required mobile=missing-optional"}
		if got := cellStates(coverage); !reflect.DeepEqual(got, want) {
			t.Fatal(got)
		}
		snapshot := checkoutReview(t, root, phase, ReviewSelection{})
		encoded := mustCanonical(t, snapshot)
		if !strings.Contains(encoded, "Still to design") || !strings.Contains(encoded, "missing-required") {
			t.Fatal("snapshot lost planned screen", encoded)
		}
	}
	if got := designMissingDiagnostics(state, model.config); len(got) != 2 {
		t.Fatalf("diagnostics = %#v", got)
	}
	stubUIApproval(t)
	code, stdout, stderr := runUI(t, root, "approve", "--change", "checkout", "--confirmed-in-chat",
		"--expect-digest", planUIDigest(t, root))
	if code != 0 {
		t.Fatalf("approve = %d: %s%s", code, stdout, stderr)
	}
	_, model = uiContext(t, root)
	approved := model.scopes[uiComponentScope].approved
	if len(approved.Members) != 1 || approved.Members[0].Key != "planned" {
		t.Fatal(approved)
	}
	member.Designs = map[string]UiDesignCell{"light": designFile(t, root, "design/planned.png")}
	if got := coverageCell(member, UiCoverageVariant{Key: "light", Policy: "required"}); got.State != coveragePresent {
		t.Fatal(got)
	}
}
