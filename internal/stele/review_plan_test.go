package stele

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	planProposal = "## Why\n\nValues must be returned.\n"
	planDesign   = "## Decisions\n\nStore values in memory.\n"
	planTasks    = "- [ ] 1.1 Return the value\n"
)

// planReviewFixture is a change with every planning artifact, two delta
// specifications, and a verification plan with approved and pending entries.
func planReviewFixture(t *testing.T) string {
	t.Helper()
	root := reviewFixture(t)
	writeFixture(t, root, "openspec/changes/example/proposal.md", planProposal)
	writeFixture(t, root, "openspec/changes/example/design.md", planDesign)
	writeFixture(t, root, "openspec/changes/example/tasks.md", planTasks)
	writeFixture(t, root, "openspec/changes/example/specs/archive/spec.md", strings.NewReplacer(
		"req.demo.aaaaaaaaaaaa", "req.demo.dddddddddddd", evidenceScenarioID, "scn.demo.eeeeeeeeeeee",
		otherScenarioID, "scn.demo.ffffffffffff", "Return value", "Archive value").Replace(evidenceSpec))
	unit := approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic."))
	unit.Placement = "tests/value.test.mts"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID:      {unit, entry(evidenceScenarioID, "e2e", "The user journey.")},
		otherScenarioID:         {entry(otherScenarioID, "unit", "Pure logic.")},
		"scn.demo.eeeeeeeeeeee": {entry("scn.demo.eeeeeeeeeeee", "unit", "Archive logic.")},
	})
	return root
}

func planReview(t *testing.T, root string, selection ReviewSelection) ReviewSnapshotV1 {
	t.Helper()
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"}, Selection: selection,
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// @verifies scn.reviewservice.3e95ea8226fb.unit
func TestPlanReviewComposesTheChangePlanAsOneBundle(t *testing.T) {
	root := planReviewFixture(t)
	snapshot := planReview(t, root, ReviewSelection{})
	if snapshot.Phase != reviewPhasePlan || snapshot.Plan == nil || snapshot.Implementation != nil ||
		snapshot.Repository.InputDigest != "" {
		t.Fatalf("plan snapshot = %#v", snapshot)
	}
	kinds, texts := make([]string, 0), make([]string, 0)
	for _, artifact := range snapshot.Plan.Artifacts {
		kinds = append(kinds, artifact.Kind+" "+artifact.Path)
		if artifact.Presence != "present" || !strings.HasPrefix(artifact.Digest, "sha256:") {
			t.Fatalf("artifact = %#v", artifact)
		}
		texts = append(texts, artifact.Text)
	}
	if !slices.Equal(kinds, []string{
		"proposal openspec/changes/example/proposal.md",
		"specification openspec/changes/example/specs/archive/spec.md",
		"specification openspec/changes/example/specs/demo/spec.md",
		"design openspec/changes/example/design.md",
		"tasks openspec/changes/example/tasks.md",
		"verification-plan openspec/changes/example/linkage-plan.json",
	}) {
		t.Fatalf("artifact order = %q", kinds)
	}
	if texts[0] != planProposal || texts[2] != evidenceSpec || texts[3] != planDesign || texts[4] != planTasks ||
		texts[5] != "" || snapshot.Plan.Artifacts[0].Format != "markdown" ||
		snapshot.Plan.Artifacts[5].Format != "json" {
		t.Fatalf("artifact text = %q", texts)
	}
	entries := make([]string, 0)
	for _, item := range snapshot.Plan.Entries {
		entries = append(entries, strings.Join([]string{
			item.EvidenceID, item.Level, item.Rationale, item.Placement, item.Approval,
		}, "|"))
		if item.Suggestion == (item.Approval == "approved") {
			t.Fatalf("suggestion label = %#v", item)
		}
	}
	if !slices.Equal(entries, []string{
		"scn.demo.eeeeeeeeeeee.unit|unit|Archive logic.||unapproved",
		evidenceScenarioID + ".unit|unit|Pure logic.|tests/value.test.mts|approved",
		evidenceScenarioID + ".e2e|e2e|The user journey.||unapproved",
		otherScenarioID + ".unit|unit|Pure logic.||unapproved",
	}) {
		t.Fatalf("entries = %q", entries)
	}
	if snapshot.Plan.Entries[1].ApprovalRecord == nil || snapshot.Status.PlanApproval != "unapproved" ||
		snapshot.Status.Linkage != "not-applicable" || snapshot.Status.Execution != "not-applicable" {
		t.Fatalf("approval state = %#v, %#v", snapshot.Plan.Entries[1], snapshot.Status)
	}
	content := mustCanonical(t, snapshot)
	excluded := []string{`"excerpt"`, `"runRevision"`, `"sourceComparison"`, `"implementations"`, `"pull`}
	for _, excluded := range excluded {
		if strings.Contains(content, excluded) {
			t.Fatalf("plan snapshot carries %s", excluded)
		}
	}
	for _, mutation := range []struct{ path, text string }{
		{"openspec/changes/example/proposal.md", planProposal + "More.\n"},
		{"openspec/changes/example/specs/archive/spec.md", evidenceSpec + "\n"},
		{"openspec/changes/example/design.md", planDesign + "More.\n"},
		{"openspec/changes/example/tasks.md", planTasks + "- [ ] 1.2 More\n"},
		{changePlanPath, readTestFile(t, root, changePlanPath) + " "},
	} {
		original := readTestFile(t, root, mutation.path)
		writeFixture(t, root, mutation.path, mutation.text)
		if changed := planReview(t, root, ReviewSelection{}); changed.Digest == snapshot.Digest {
			t.Fatalf("changing %s kept the plan digest", mutation.path)
		}
		writeFixture(t, root, mutation.path, original)
	}
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// implementation only\n")
	if again := planReview(t, root, ReviewSelection{}); again.Digest != snapshot.Digest {
		t.Fatal("an implementation change invalidated the plan digest")
	}
}

func TestPlanReviewShowsAbsentArtifactsAndFocusedEntries(t *testing.T) {
	root := reviewFixture(t)
	snapshot := planReview(t, root, ReviewSelection{})
	absent := make([]string, 0)
	for _, artifact := range snapshot.Plan.Artifacts {
		if artifact.Presence == "absent" {
			absent = append(absent, artifact.Kind)
			if artifact.Text != "" || artifact.Digest != "" {
				t.Fatalf("absent artifact carries content: %#v", artifact)
			}
		}
	}
	if !slices.Equal(absent, []string{"proposal", "design", "tasks"}) {
		t.Fatalf("absent artifacts = %q", absent)
	}
	codes := make([]string, 0)
	for _, item := range snapshot.Attention {
		if item.Code == "artifact-missing" {
			codes = append(codes, item.Target.ID)
		}
	}
	if !slices.Equal(codes, []string{"proposal", "design", "tasks"}) {
		t.Fatalf("artifact attention = %q", codes)
	}
	focused := planReview(t, root, ReviewSelection{ScenarioID: otherScenarioID})
	if len(focused.Plan.Entries) != 1 || focused.Plan.Entries[0].ScenarioID != otherScenarioID ||
		len(focused.Plan.Artifacts) != len(snapshot.Plan.Artifacts) || len(focused.Plan.Scenarios) != 1 {
		t.Fatalf("focused plan = %#v", focused.Plan)
	}

	withoutSpecs := t.TempDir()
	files := diskFiles{}
	artifacts := openSpecBackend{files: files}.PlanArtifacts(withoutSpecs, verificationScope{changeID: "empty"})
	if len(artifacts) != 4+1 || artifacts[1].Kind != "specification" ||
		!strings.HasSuffix(artifacts[1].Path, "openspec/changes/empty/specs") {
		t.Fatalf("artifacts without delta specifications = %#v", artifacts)
	}
}

func TestPlanReviewPropagatesArtifactFailures(t *testing.T) {
	root := planReviewFixture(t)
	reads := new(int)
	_, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
		files: failingFiles{repoFiles: diskFiles{}, suffix: "design.md", after: 0, reads: reads},
	})
	if err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("artifact read error = %v", err)
	}
	original := relativePath
	t.Cleanup(func() { relativePath = original })
	relativePath = func(string, string) (string, error) { return "", errors.New("relative failed") }
	_, err = reviewPlanArtifact(reviewContext{root: root, files: diskFiles{}},
		planArtifactPath{Kind: "proposal", Path: root + "/proposal.md"})
	if err == nil || !strings.Contains(err.Error(), "relative failed") {
		t.Fatalf("relative path error = %v", err)
	}
}

// @verifies scn.reviewservice.c645058146f8.unit
func TestPlanReviewCarriesRequirementsAsStructuredData(t *testing.T) {
	snapshot := planReview(t, planReviewFixture(t), ReviewSelection{})
	if snapshot.Plan.MarkdownVersion != 1 || len(snapshot.Plan.Requirements) != 2 {
		t.Fatalf("structured plan = %#v", snapshot.Plan)
	}
	for _, requirement := range snapshot.Plan.Requirements {
		if requirement.ID == "" || requirement.Title == "" || requirement.Text == "" ||
			requirement.Source.Path == "" || len(requirement.Scenarios) == 0 {
			t.Fatalf("requirement = %#v", requirement)
		}
		for _, scenario := range requirement.Scenarios {
			index := slices.IndexFunc(snapshot.Plan.Scenarios, func(flat ReviewPlanScenario) bool {
				return flat.ID == scenario.ID
			})
			if index < 0 || snapshot.Plan.Scenarios[index].Text != scenario.Text ||
				!slices.Equal(snapshot.Plan.Scenarios[index].Steps, scenario.Steps) ||
				!slices.Equal(snapshot.Plan.Scenarios[index].EvidenceIDs, scenario.EvidenceIDs) {
				t.Fatalf("nested scenario disagrees with flat scenario: %#v", scenario)
			}
		}
	}
	focused := planReview(t, planReviewFixture(t), ReviewSelection{ScenarioID: evidenceScenarioID})
	if len(focused.Plan.Requirements) != 1 || len(focused.Plan.Requirements[0].Scenarios) != 1 ||
		focused.Plan.Requirements[0].Scenarios[0].ID != evidenceScenarioID {
		t.Fatalf("focused requirements = %#v", focused.Plan.Requirements)
	}
	requirementFocused := planReview(t, planReviewFixture(t), ReviewSelection{
		RequirementID: "req.demo.aaaaaaaaaaaa",
	})
	if len(requirementFocused.Plan.Requirements) != 1 {
		t.Fatalf("requirement-focused plan = %#v", requirementFocused.Plan.Requirements)
	}
}

// @verifies scn.reviewservice.d2bce4e8106a.unit
func TestPlanReviewDeclaresRestrictedMarkdownAndPreservesSource(t *testing.T) {
	root := planReviewFixture(t)
	markdown := "# Heading\n\nParagraph with *emphasis*, **strong**, `code`, and [a link](https://invalid).\n\n" +
		"> quote\n\n- list\n\n1. ordered\n\n```go\nvalue := 1\n```\n\n" +
		"![image](https://invalid/image.png)\n\n<table><tr><td>raw</td></tr></table>\n\n" +
		"| Option | Cost |\n| :--- | ---: |\n| `a \\| b` | **low** |\n"
	writeFixture(t, root, "openspec/changes/example/design.md", markdown)
	snapshot := planReview(t, root, ReviewSelection{})
	if snapshot.Plan.MarkdownVersion != 2 {
		t.Fatalf("markdown version = %d", snapshot.Plan.MarkdownVersion)
	}
	for _, artifact := range snapshot.Plan.Artifacts {
		if artifact.Kind == "design" && artifact.Text != markdown {
			t.Fatalf("markdown source changed:\n%s", artifact.Text)
		}
	}
}

// coverageReviewFixture is the UI fixture with a flow that requires designs
// and misses cart's dark-compact design, and a component set linked to the
// design-system scenario with only an optional gap.
func coverageReviewFixture(t *testing.T) string {
	t.Helper()
	root := uiFixture(t)
	flow := flowScope(root)
	flow.DesignCoverage = &UiDesignCoveragePolicy{Missing: "required"}
	component := componentScope(root)
	component.Links = UiLinks{Scenarios: []string{uiSystemScn}}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flow, component}})
	members := flowMembers()
	for index := range members {
		members[index].Designs = map[string]UiDesignCell{}
		for variant := range members[index].Variants {
			if members[index].Key != "cart" || variant != "dark-compact" {
				members[index].Designs[variant] = UiDesignCell{
					Locator: "design/" + members[index].Key + "-" + variant + ".png", Digest: digestOf(variant),
				}
			}
		}
	}
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", members))
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{{
		Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button"),
		Variants: map[string][]string{"light": {"render"}},
	}}))
	writeFixture(t, root, "src/components.mts", "// @presents "+uiComponentScope+"\nexport function catalog() {}\n"+
		"// @captures "+uiComponentScope+"\nexport function captureCatalog() {}\n")
	approveUIFixture(t, root)
	return root
}

// checkoutReview composes a review of the UI fixture's checkout change.
func checkoutReview(t *testing.T, root, phase string, selection ReviewSelection) ReviewSnapshotV1 {
	t.Helper()
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: phase, Scope: ReviewScope{Kind: "change", ID: "checkout"}, Selection: selection,
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// designAttention lists a snapshot's design-missing items.
func designAttention(snapshot ReviewSnapshotV1) []ReviewAttentionItem {
	items := make([]ReviewAttentionItem, 0)
	for _, item := range snapshot.Attention {
		if item.Code == "design-missing" {
			items = append(items, item)
		}
	}
	return items
}

// @verifies scn.designcoverage.e4b28e7991fd.unit
func TestPlanReviewCarriesDesignCoverage(t *testing.T) {
	root := coverageReviewFixture(t)
	snapshot := checkoutReview(t, root, reviewPhasePlan, ReviewSelection{})
	coverage := snapshot.Plan.DesignCoverage
	if snapshot.SchemaVersion != 1 || len(coverage) != 2 || coverage[0].Scope != uiFlowScope ||
		coverage[1].Scope != uiComponentScope || coverage[0].Counts.MissingRequired != 1 ||
		coverage[1].Counts.MissingOptional != 1 || coverage[1].Counts.MissingRequired != 0 {
		t.Fatalf("plan coverage = %#v", coverage)
	}
	content, err := CanonicalReviewJSON(snapshot)
	if err != nil || strings.Contains(string(content), `"captures"`) {
		t.Fatalf("the plan coverage carries captures: %v", err)
	}
	items := designAttention(snapshot)
	want := ReviewAttentionItem{
		Class: attentionMissing, Code: "design-missing",
		Reason: uiFlowScope + " has no dark-compact design for cart, which the scope policy requires",
		Target: ReviewTarget{
			Kind: "ui-design", ID: uiFlowScope + ".cart.dark-compact",
			Path:          "openspec/changes/checkout/specs/checkout/spec.md",
			RequirementID: uiJourneyReq, ScenarioID: uiJourneyScn,
		},
	}
	if len(items) != 1 || items[0] != want {
		t.Fatalf("design attention = %#v", items)
	}
	// A component scope linked only to a scenario names its requirement.
	list := attentionList{}
	addDesignAttention(list, snapshot, []UiDesignCoverage{{
		Scope: uiComponentScope, Behavior: []string{uiSystemScn},
		Variants: []UiCoverageVariant{{"light", "required", "scope"}},
		Rows: []UiCoverageRow{{
			Key: "button", Cells: []UiCoverageCell{{Variant: "light", State: coverageMissingRequired}},
		}},
	}})
	target := list[attentionMissing][0].Target
	if target.RequirementID != uiSystemReq || target.ScenarioID != uiSystemScn {
		t.Fatalf("scenario-linked target = %#v", target)
	}
	if path := requirementPath(snapshot, "req.checkout.000000000000"); path != "" {
		t.Fatalf("unknown requirement path = %q", path)
	}
	// Without a UI plan, no coverage field appears.
	removeFixture(t, root, uiPlanPath)
	plain, _ := CanonicalReviewJSON(checkoutReview(t, root, reviewPhasePlan, ReviewSelection{}))
	if strings.Contains(string(plain), "designCoverage") {
		t.Fatal("a snapshot without a UI plan carries design coverage")
	}
}

// @verifies scn.reviewservice.587a3db90b0e.unit
func TestPlanReviewShowsWhereAReliedOnRuleIsProven(t *testing.T) {
	root := linkedFixture(t)
	archive := "openspec/changes/archive/2026-01-01-reservation/"
	writeFixture(t, root, archive+"specs/domain/holds/spec.md", deltaLinkSpec("ADDED",
		strings.Replace(reservationRequirement, "scn.domainholds.aaaaaaaaaaaf", reservationScenario, 1)))
	linkedPlan(t, root, "archive/2026-01-01-reservation", reservationScenario)
	paidID := "req.storefrontcollected.ffffffffffff"
	writeFixture(t, root, "openspec/changes/paid/specs/storefront/collected/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show collected holds", paidID, "show collected holds", "Relies on: "+reservationID)))
	linkedPlan(t, root, "paid", "scn.storefrontcollected.fffffffffff"+"f")
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "paid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	links := snapshot.Plan.Requirements[0].ReliesOn
	if len(links) != 1 || links[0].Status != "linked" || links[0].Scope != "specs" ||
		links[0].Capability != "domain/holds" || links[0].RequirementTitle != reservationTitle {
		t.Fatalf("reliesOn = %#v", links)
	}
	for _, planned := range snapshot.Plan.Entries {
		if planned.ScenarioID == reservationScenario {
			t.Fatalf("the plan lists the relied-on scenario: %#v", planned)
		}
	}
	if len(snapshot.Plan.Entries) != 1 {
		t.Fatalf("entries = %#v", snapshot.Plan.Entries)
	}
	for _, item := range snapshot.Attention {
		if item.Code == "upstream-changed" {
			t.Fatalf("an added requirement reported upstream impact: %#v", item)
		}
	}
}

// @verifies scn.reviewservice.0b0ea0e12cac.unit
func TestPlanReviewPresentsTargetedEvidenceWithoutADesignTable(t *testing.T) {
	root := targetedFixture(t)
	writeFixture(t, root, "openspec/changes/example/design.md", planDesign)
	iosUnit := targetedEntry(shareTextID, "ios", "unit")
	iosUnit.Placement = "ios/ShareTests"
	androidE2E := targetedEntry(shareTextID, "android", "e2e")
	androidE2E.Rationale, androidE2E.Placement = "Only the device proves the share sheet.", "android/e2e"
	writeTargetedPlan(t, root, false, iosUnit, androidE2E, targetedEntry(shareSheetID, "ios", "unit"))
	request := ReviewRequest{Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"}}
	before, err := ComposeReviewSnapshot(root, request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: request, EvidenceIDs: []string{iosUnit.ID}, Approver: "Reviewer",
		Date: "2026-09-30", Via: viaUI, ExpectedDigest: before.Digest,
	}); err != nil {
		t.Fatal(err)
	}
	snapshot := planReview(t, root, ReviewSelection{})
	var scenario ReviewPlanScenario
	for _, item := range snapshot.Plan.Scenarios {
		if item.ID == shareTextID {
			scenario = item
		}
	}
	if !slices.Equal(scenario.EvidenceIDs, []string{iosUnit.ID, androidE2E.ID}) {
		t.Fatalf("scenario evidence = %#v", scenario)
	}
	entries := make(map[string]ReviewPlanEntry)
	for _, item := range snapshot.Plan.Entries {
		entries[item.EvidenceID] = item
	}
	ios, android := entries[iosUnit.ID], entries[androidE2E.ID]
	if ios.ScenarioID != shareTextID || ios.Target != "ios" || ios.Level != "unit" || ios.Rationale != "Pure logic." ||
		ios.Placement != "ios/ShareTests" || ios.Approval != "approved" || ios.Suggestion ||
		ios.ApprovalRecord == nil || ios.ApprovalRecord.Approver != "Reviewer" ||
		ios.ApprovalRecord.Date != "2026-09-30" || ios.ApprovalRecord.Via != viaUI {
		t.Fatalf("approved entry = %#v", ios)
	}
	if android.ScenarioID != shareTextID || android.Target != "android" || android.Level != "e2e" ||
		android.Rationale != "Only the device proves the share sheet." || android.Placement != "android/e2e" ||
		android.Approval != "unapproved" || !android.Suggestion || android.ApprovalRecord != nil {
		t.Fatalf("pending entry = %#v", android)
	}
	if content := mustCanonical(t, snapshot); !strings.Contains(content, `"target": "android"`) {
		t.Fatalf("the canonical snapshot lacks the target:\n%s", content)
	}
	untargeted := planReview(t, planReviewFixture(t), ReviewSelection{})
	if content := mustCanonical(t, untargeted); strings.Contains(content, `"target": "`) {
		t.Fatalf("an untargeted plan snapshot carries a target:\n%s", content)
	}
}

// @verifies scn.reviewservice.d48d9f27b11d.unit
func TestPlanReviewKeepsAHistoricalDesignTableAsProse(t *testing.T) {
	root := planReviewFixture(t)
	table := planDesign + "\n## Verification plan (approved on 2026-01-01)\n\n" +
		"| Scenario | Level | Evidence ID |\n|---|---|---|\n" +
		"| `" + evidenceScenarioID + "` | integration | `" + evidenceScenarioID + ".e2e` |\n\nStatus: approved.\n"
	writeFixture(t, root, "openspec/changes/example/design.md", table)
	snapshot := planReview(t, root, ReviewSelection{})
	for _, item := range snapshot.Plan.Entries {
		if item.EvidenceID == evidenceScenarioID+".e2e" &&
			(item.Level != "e2e" || item.Approval != "unapproved" || !item.Suggestion || item.ApprovalRecord != nil) {
			t.Fatalf("the design table changed the entry: %#v", item)
		}
	}
	if !slices.ContainsFunc(snapshot.Attention, func(item ReviewAttentionItem) bool {
		return item.Class == attentionSuggested && item.Code == "evidence-suggested" &&
			item.Target.ID == evidenceScenarioID+".e2e"
	}) {
		t.Fatalf("attention lacks the suggestion: %#v", snapshot.Attention)
	}
	holders := 0
	for _, artifact := range snapshot.Plan.Artifacts {
		if strings.Contains(artifact.Text, "Verification plan (approved") {
			holders++
			if artifact.Kind != "design" || artifact.Text != table {
				t.Fatalf("the table appears outside the design text: %#v", artifact)
			}
		}
	}
	if holders != 1 || strings.Count(mustCanonical(t, snapshot), "integration") != 1 {
		t.Fatalf("the table leaked beyond the design text (%d holders)", holders)
	}
}

// fiveStatementSpec has five requirements, each with one scenario.
func fiveStatementSpec(wordings [5]string) string {
	var spec strings.Builder
	spec.WriteString("<!-- stele: spec v1 -->\n## ADDED Requirements\n")
	for index, wording := range wordings {
		number := index + 1
		_, _ = fmt.Fprintf(&spec, "\n### Requirement: Rule %d\nVerification-ID: req.demo.%012x\n\n%s\n\n"+
			"#### Scenario: Rule %d holds\nVerification-ID: scn.demo.%012x\n\n- **WHEN** case %d happens\n"+
			"- **THEN** rule %d holds\n", number, 0xa0+number, wording, number, 0xb0+number, number, number)
	}
	return spec.String()
}

// @verifies scn.statementapproval.0afa99a4693b.unit
func TestPlanReviewReportsEveryStatementState(t *testing.T) {
	root := evidenceFixture(t)
	wordings := [5]string{
		"The system SHALL keep rule 1.", "The system SHALL keep rule 2.", "The system SHALL keep rule 3.",
		"The system SHALL keep rule 4.", "The system SHALL keep rule 5.",
	}
	writeFixture(t, root, demoSpecPath, fiveStatementSpec(wordings))
	requirement := func(number int) string { return fmt.Sprintf("req.demo.%012x", 0xa0+number) }
	plan := map[string][]EvidenceEntry{}
	for number := 1; number <= 5; number++ {
		scenario := fmt.Sprintf("scn.demo.%012x", 0xb0+number)
		plan[scenario] = []EvidenceEntry{entry(scenario, "unit", "Pure logic.")}
	}
	writeEvidencePlan(t, root, plan)
	decide(t, root, approveTogether(requirement(2)), approveTogether(requirement(3)),
		rejectTogether(requirement(4), "Rule 4 needs an example."))
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{fmt.Sprintf("scn.demo.%012x.unit", 0xb5)},
		Approver: "Ada", Date: "2026-10-05", Via: viaCLI, ExpectedDigest: planDigest(t, root),
	}); err != nil {
		t.Fatal(err)
	}
	wordings[2] = "The system SHALL keep rule 3 at all times."
	writeFixture(t, root, demoSpecPath, fiveStatementSpec(wordings))

	snapshot, err := ComposeReviewSnapshot(root, planReviewRequest)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]*ReviewStatement{}
	for _, item := range snapshot.Plan.Requirements {
		if item.Statement == nil || !strings.HasPrefix(item.Statement.Digest, "sha256:") {
			t.Fatalf("requirement %s statement = %#v", item.ID, item.Statement)
		}
		states[item.ID] = item.Statement
	}
	want := map[int]string{
		1: statementPending, 2: statementApproved, 3: statementStale, 4: statementRejected,
		5: statementTestPlanApproved,
	}
	for number, state := range want {
		if states[requirement(number)].State != state {
			t.Fatalf("rule %d is %s, want %s", number, states[requirement(number)].State, state)
		}
	}
	for _, number := range []int{2, 3, 4} {
		decision := states[requirement(number)].Decision
		if decision == nil || decision.Reviewer != "Jens" || decision.Date != "2026-10-06" || decision.Via != viaUI {
			t.Fatalf("rule %d decision = %#v", number, decision)
		}
	}
	if states[requirement(4)].Decision.Reason != "Rule 4 needs an example." ||
		states[requirement(2)].Decision.Reason != "" {
		t.Fatalf("reasons = %#v, %#v", states[requirement(4)].Decision, states[requirement(2)].Decision)
	}
	if approvedAs := states[requirement(3)].ApprovedAs; approvedAs == nil || approvedAs.Title != "Rule 3" ||
		approvedAs.Text != "The system SHALL keep rule 3." {
		t.Fatalf("approved as = %#v", approvedAs)
	}
	if states[requirement(1)].Decision != nil || states[requirement(5)].Decision != nil ||
		states[requirement(2)].ApprovedAs != nil {
		t.Fatalf("pending %#v, test-plan-approved %#v", states[requirement(1)], states[requirement(5)])
	}
	for name, change := range map[string]func(*ReviewStatement){
		"state":       func(statement *ReviewStatement) { statement.State = statementApproved },
		"reason":      func(statement *ReviewStatement) { statement.Decision.Reason = "Other." },
		"approved as": func(statement *ReviewStatement) { statement.ApprovedAs.Text = "Other." },
		"digest":      func(statement *ReviewStatement) { statement.Digest = "sha256:other" },
	} {
		changed := snapshot
		plan := *snapshot.Plan
		plan.Requirements = slices.Clone(plan.Requirements)
		for index := range plan.Requirements {
			copied := *plan.Requirements[index].Statement
			if copied.Decision != nil {
				decision := *copied.Decision
				copied.Decision = &decision
			}
			if copied.ApprovedAs != nil {
				approvedAs := *copied.ApprovedAs
				copied.ApprovedAs = &approvedAs
			}
			plan.Requirements[index].Statement = &copied
		}
		changed.Plan = &plan
		target := map[string]int{"state": 0, "reason": 3, "approved as": 2, "digest": 4}[name]
		change(plan.Requirements[target].Statement)
		if reviewSnapshotDigest(changed) == snapshot.Digest {
			t.Fatalf("the review digest ignores the statement %s", name)
		}
	}
}

// @verifies scn.statementapproval.05b7fb2118cd.unit
func TestReopenARejectedStatementAfterItIsRevised(t *testing.T) {
	root := threeEntryPlan(t)
	const reason = "Say what is returned when two values were stored."
	decide(t, root, rejectTogether(firstRequirementID, reason))
	writeFixture(t, root, demoSpecPath, strings.Replace(evidenceSpec, "**THEN** it is returned",
		"**THEN** the value is returned unchanged", 1))
	state := statementOf(t, root, firstRequirementID)
	if state.State != statementPending || state.Decision != nil || len(state.History) != 1 ||
		state.History[0].Outcome != outcomeRejected || state.History[0].Reason != reason ||
		state.History[0].Reviewer != "Jens" {
		t.Fatalf("statement = %#v", state)
	}
	decide(t, root, approveTogether(firstRequirementID))
	state = statementOf(t, root, firstRequirementID)
	if state.State != statementApproved || len(state.History) != 1 || state.History[0].Reason != reason {
		t.Fatalf("approved again = %#v", state)
	}
	decide(t, root, rejectTogether(firstRequirementID, "Not yet."))
	if state := statementOf(t, root, firstRequirementID); state.State != statementRejected ||
		len(state.History) != 2 || state.History[0].Outcome != outcomeApproved {
		t.Fatalf("rejected again = %#v", state)
	}
}
