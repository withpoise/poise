package stele

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

const attentionSpec = evidenceSpec + `
#### Scenario: Value is cached
Verification-ID: scn.demo.dddddddddddd

- **WHEN** a value is read twice
- **THEN** it is read once
`

// attentionFixture has exactly one item of every attention class: a failing
// run, a stale plan approval, a scenario without evidence, a pending human
// review, and a pending proposed entry. Everything else is linked, approved,
// passing, and current.
func attentionFixture(t *testing.T) string {
	t.Helper()
	root := evidenceFixture(t)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", attentionSpec)
	stale := approved(t, root, entry(otherScenarioID, "unit", "Pure logic."))
	stale.Rationale = "Changed after approval."
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic."))},
		otherScenarioID:    {stale, entry(otherScenarioID, "e2e", "The user journey.")},
	})
	writeFixture(t, root, "tests/value.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+evidenceScenarioID+".unit\nvoid test(\"returns the value\", () => {});\n"+
		"// @verifies "+otherScenarioID+".unit\nvoid test(\"reports the missing value\", () => {});\n")
	writeEvidenceTest(t, root, "tests/e2e/value.test.mts", otherScenarioID+".e2e", "shows the missing value")
	current := mustChangeReview(t, root, ReviewSelection{})
	digest := current.Repository.InputDigest
	writeStoredRuns(t, root, digest, "r1",
		storedRun("tests/value.test.mts", "returns the value", "failed", digest),
		storedRun("tests/value.test.mts", "reports the missing value", "passed", digest),
		storedRun("tests/e2e/value.test.mts", "shows the missing value", "passed", digest))
	return root
}

func attentionSummary(items []ReviewAttentionItem) []string {
	summary := make([]string, 0, len(items))
	for _, item := range items {
		summary = append(summary, item.Class+" "+item.Code+" "+item.Target.Kind+" "+item.Target.ID)
	}
	return summary
}

// @verifies scn.reviewservice.3b2dcf7e7db2.unit
func TestReviewAttentionOrdersProblemsBeforeSuggestions(t *testing.T) {
	root := attentionFixture(t)
	snapshot := mustChangeReview(t, root, ReviewSelection{})
	if got := attentionSummary(snapshot.Attention); !slices.Equal(got, []string{
		"failure execution-failed evidence " + evidenceScenarioID + ".unit",
		"staleness plan-approval-stale evidence " + otherScenarioID + ".unit",
		"missing evidence-missing scenario scn.demo.dddddddddddd",
		"pending-decision human-review-pending change example",
		"suggestion evidence-suggested evidence " + otherScenarioID + ".e2e",
	}) {
		t.Fatalf("attention = %q", got)
	}
	if snapshot.AttentionTotal != 5 {
		t.Fatalf("attention total = %d", snapshot.AttentionTotal)
	}
	for _, item := range snapshot.Attention {
		if strings.TrimSpace(item.Reason) == "" || strings.Contains(item.Reason, "%!") {
			t.Fatalf("attention item without a readable reason: %#v", item)
		}
	}
	if again := mustChangeReview(t, root, ReviewSelection{}); !reflect.DeepEqual(again.Attention, snapshot.Attention) {
		t.Fatal("attention is not deterministic")
	}
}

// @verifies scn.reviewservice.20b779e4468f.unit
func TestScenarioFocusIsALensOverTheChangeReview(t *testing.T) {
	root := attentionFixture(t)
	recordDecision(t, root, ReviewSelection{ScenarioID: otherScenarioID}, "changes-requested")
	change := mustChangeReview(t, root, ReviewSelection{})
	focused := mustChangeReview(t, root, ReviewSelection{ScenarioID: otherScenarioID})
	changeRequirement := change.Implementation.Specifications[0].Requirements[0]
	focusedRequirement := focused.Implementation.Specifications[0].Requirements[0]
	changeScenario := changeRequirement.Scenarios[slices.IndexFunc(changeRequirement.Scenarios,
		func(scenario ReviewScenario) bool { return scenario.ID == otherScenarioID })]
	if len(focusedRequirement.Scenarios) != 1 || !reflect.DeepEqual(focusedRequirement.Scenarios[0], changeScenario) {
		t.Fatalf("focused scenario differs:\n%#v\n%#v", focusedRequirement.Scenarios, changeScenario)
	}
	changeRequirement.Scenarios, focusedRequirement.Scenarios = nil, nil
	if !reflect.DeepEqual(focusedRequirement, changeRequirement) {
		t.Fatal("the owning requirement differs between the focus and the change")
	}
	within := make([]ReviewAttentionItem, 0)
	for _, item := range change.Attention {
		if item.Target.ScenarioID == otherScenarioID {
			within = append(within, item)
		}
	}
	if !reflect.DeepEqual(focused.Attention, within) || focused.AttentionTotal != len(within) ||
		focused.AttentionTotal >= change.AttentionTotal {
		t.Fatalf("focused attention = %q; within the focus = %q", attentionSummary(focused.Attention),
			attentionSummary(within))
	}
	if focused.HumanReview.Status != "changes-requested" || focused.Status.HumanReview != "changes-requested" ||
		change.HumanReview.Status != "not-reviewed" {
		t.Fatalf("focused review = %#v; change review = %#v", focused.HumanReview, change.HumanReview)
	}

	plan := planReview(t, root, ReviewSelection{})
	focusedPlan := planReview(t, root, ReviewSelection{ScenarioID: otherScenarioID})
	planWithin := make([]ReviewAttentionItem, 0)
	for _, item := range plan.Attention {
		if item.Target.ScenarioID == otherScenarioID {
			planWithin = append(planWithin, item)
		}
	}
	if !reflect.DeepEqual(focusedPlan.Attention, planWithin) || len(focusedPlan.Plan.Entries) != 2 {
		t.Fatalf("focused plan attention = %q", attentionSummary(focusedPlan.Attention))
	}
}

func TestReviewAttentionCoversEveryReason(t *testing.T) {
	decision := &ReviewDecision{Reviewer: "Jens", Decision: "approved"}
	stale := HumanReviewState{Status: "stale", Decision: decision}
	snapshot := ReviewSnapshotV1{
		Scope: ReviewScope{Kind: "change", ID: "example"}, HumanReview: HumanReviewState{Status: "approved"},
		Implementation: &ReviewImplementation{Specifications: []ReviewSpecification{{
			Path: "spec.md", HumanReview: stale,
			Requirements: []ReviewRequirement{{
				ID: "req.one", Linkage: "missing", HumanReview: stale,
				Scenarios: []ReviewScenario{{ID: "scn.one", HumanReview: stale, Evidence: []ReviewEvidence{
					{ID: "a", Linkage: "missing"},
					{ID: "b", Linkage: "linked", Execution: ReviewExecution{Status: "not-run"}},
					{ID: "c", Linkage: "linked", Execution: ReviewExecution{Status: "cancelled"}},
					{
						ID: "d", Linkage: "linked", Execution: ReviewExecution{Status: "passed", Freshness: "stale"},
						SourceComparison: ReviewSourceComparison{Status: "changed"},
					},
					{ID: "e", Linkage: "linked", Execution: ReviewExecution{Status: "passed", Freshness: "stale"}},
				}}},
			}},
		}}},
	}
	codes := make([]string, 0)
	for _, item := range deriveReviewAttention(snapshot) {
		codes = append(codes, item.Code+" "+item.Target.ID+item.Target.Path)
	}
	if !slices.Equal(codes, []string{
		"human-review-stale spec.md", "human-review-stale req.onespec.md", "human-review-stale scn.onespec.md",
		"source-changed-since-run dspec.md", "execution-stale espec.md",
		"implementation-missing req.onespec.md", "test-missing aspec.md", "execution-not-run bspec.md",
		"execution-incomplete cspec.md",
	}) {
		t.Fatalf("codes = %q", codes)
	}
	if owner := scenarioOwner(ReviewSnapshotV1{Plan: &ReviewPlan{}}, "scn.none"); owner != "" {
		t.Fatalf("owner = %q", owner)
	}
	if owner := scenarioOwner(snapshot, "scn.none"); owner != "" {
		t.Fatalf("owner = %q", owner)
	}
	focused := focusReviewAttention(deriveReviewAttention(snapshot), snapshot, ReviewSelection{Path: "spec.md"})
	if len(focused) != len(codes) {
		t.Fatalf("path focus = %q", attentionSummary(focused))
	}
	byRequirement := focusReviewAttention(deriveReviewAttention(snapshot), snapshot,
		ReviewSelection{RequirementID: "req.one"})
	if len(byRequirement) != len(codes)-1 {
		t.Fatalf("requirement focus = %q", attentionSummary(byRequirement))
	}
}

// @verifies scn.designcoverage.ae3c18490107.unit
func TestFocusedReviewKeepsTheCoverageOfLinkedScopes(t *testing.T) {
	root := coverageReviewFixture(t)
	for _, phase := range []string{reviewPhasePlan, reviewPhaseImplementation} {
		full := checkoutReview(t, root, phase, ReviewSelection{})
		coverageOf := func(snapshot ReviewSnapshotV1) []UiDesignCoverage {
			if snapshot.Plan != nil {
				return snapshot.Plan.DesignCoverage
			}
			return snapshot.Implementation.DesignCoverage
		}
		for _, test := range []struct {
			selection ReviewSelection
			scopes    []UiDesignCoverage
			items     int
		}{
			{ReviewSelection{ScenarioID: uiJourneyScn}, coverageOf(full)[:1], 1},
			{ReviewSelection{ScenarioID: uiSystemScn}, coverageOf(full)[1:], 0},
			{ReviewSelection{RequirementID: uiSystemReq}, coverageOf(full)[1:], 0},
			{ReviewSelection{ScenarioID: uiReceiptScn}, []UiDesignCoverage{}, 0},
			{ReviewSelection{Path: "openspec/changes/checkout/specs/checkout/spec.md"}, coverageOf(full), 1},
		} {
			focused := checkoutReview(t, root, phase, test.selection)
			if !reflect.DeepEqual(coverageOf(focused), test.scopes) {
				t.Fatalf("%s %#v: coverage = %#v", phase, test.selection, coverageOf(focused))
			}
			items := designAttention(focused)
			if len(items) != test.items || (test.items == 1 && items[0] != designAttention(full)[0]) {
				t.Fatalf("%s %#v: design attention = %#v", phase, test.selection, items)
			}
		}
	}
	if focusDesignCoverage(nil, map[string]bool{uiJourneyScn: true}) != nil {
		t.Fatal("focusing a review without coverage added coverage")
	}
}
