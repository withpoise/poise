package stele

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

const factsSpec = `<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: First added
The system SHALL do the first thing.

#### Scenario: First one
- **WHEN** a
- **THEN** b

#### Scenario: First two
- **WHEN** a
- **THEN** b

#### Scenario: First three
- **WHEN** a
- **THEN** b

### Requirement: Second added
The system SHALL do the second thing.

#### Scenario: Second one
- **WHEN** a
- **THEN** b

#### Scenario: Second two
- **WHEN** a
- **THEN** b

#### Scenario: Second three
- **WHEN** a
- **THEN** b

## MODIFIED Requirements

### Requirement: Changed
The system SHALL do something else.

#### Scenario: Changed one
- **WHEN** a
- **THEN** b

#### Scenario: Changed two
- **WHEN** a
- **THEN** b

## REMOVED Requirements

### Requirement: Gone
**Reason**: not needed.

## RENAMED Requirements

- FROM: ` + "`### Requirement: Old name`" + `
- TO: ` + "`### Requirement: New name`" + `
`

// @verifies scn.approvalpolicy.6a5d26d2f0ac.unit
func TestFactsCountRequirementChangesAndScenarios(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/shop/spec.md", factsSpec)
	facts := composePolicyFacts(root, changeScope("example"), nil)
	if facts.RequirementsAdded != 2 || facts.RequirementsModified != 1 || facts.RequirementsRemoved != 1 ||
		facts.RequirementsRenamed != 1 || facts.Scenarios != 8 || facts.requirementsTouched() != 5 {
		t.Fatalf("facts = %#v", facts)
	}
	counts := facts.requirementChangeCounts()
	if counts["added"] != 2 || counts["modified"] != 1 || counts["removed"] != 1 || counts["renamed"] != 1 {
		t.Fatalf("counts = %v", counts)
	}
	first, _ := MarshalDeterministic(facts)
	second, _ := MarshalDeterministic(composePolicyFacts(root, changeScope("example"), nil))
	if string(first) != string(second) {
		t.Fatalf("the facts differ between runs:\n%s\n%s", first, second)
	}
	if facts.UIScopes != 0 || len(facts.Levels) != 0 || !slices.Equal(facts.Capabilities, []string{"shop"}) {
		t.Fatalf("facts = %#v", facts)
	}
}

// @verifies scn.approvalpolicy.c737d6e13a32.unit
func TestFactsTakeCapabilitiesLevelsTargetsAndUIScopesFromTheChange(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/platform/auth/spec.md", factsSpec)
	writeFixture(t, root, "openspec/changes/example/specs/catalog/spec.md", factsSpec)
	writeFixture(t, root, "openspec/changes/example/ui-verification-plan.json", `{"scopes":[{},{}]}`)
	evidence := map[string][]EvidenceEntry{
		"scn.a": {
			{ID: "scn.a.web.unit", Target: "web", Level: "unit"},
			{ID: "scn.a.web.integration", Target: "web", Level: "integration"},
		},
		"scn.b": {{ID: "scn.b.api.unit", Target: "api", Level: "unit"}, {ID: "scn.b.unit", Level: "unit"}},
	}
	facts := composePolicyFacts(root, changeScope("example"), evidence)
	if !slices.Equal(facts.Capabilities, []string{"catalog", "platform/auth"}) ||
		!slices.Equal(facts.Levels, []string{"integration", "unit"}) ||
		!slices.Equal(facts.Targets, []string{"api", "web"}) || facts.UIScopes != 2 {
		t.Fatalf("facts = %#v", facts)
	}
	content, _ := MarshalDeterministic(facts)
	for _, field := range []string{`"capabilities"`, `"levels"`, `"targets"`, `"uiScopes": 2`} {
		if !strings.Contains(string(content), field) {
			t.Fatalf("%s lacks %s", content, field)
		}
	}
}

// @verifies scn.approvalpolicy.d060b8ec766b.unit
func TestAnEditToThePlanMakesTheRatingMissingButATickDoesNot(t *testing.T) {
	root := policyProject(t, policyJSON)
	writeFixture(t, root, "openspec/changes/example/tasks.md", "- [ ] 1.1 Do it\n")
	stubClassifier(t, classifierRoutine, nil)
	classifyProject(t, root)
	if rating := effectiveRatingNow(t, root); rating.Rating != ratingRoutine || !rating.Current ||
		rating.Source != ratingSourceClassifier {
		t.Fatalf("rating = %#v", rating)
	}
	digest := planContentDigest(root, changeScope("example"), mustPlanEvidence(t, root))
	mutateFile(t, root, "openspec/changes/example/tasks.md", "[ ]", "[x]")
	if rating := effectiveRatingNow(t, root); rating.Rating != ratingRoutine || !rating.Current {
		t.Fatalf("a ticked task changed the rating: %#v", rating)
	}
	if planContentDigest(root, changeScope("example"), mustPlanEvidence(t, root)) != digest {
		t.Fatal("a ticked task changed the plan content digest")
	}
	mutateFile(t, root, changeSpecPath, "an error is reported", "an error is raised")
	rating := effectiveRatingNow(t, root)
	if rating.Rating != ratingUnrated || rating.Current || rating.Source != ratingSourceNone ||
		!strings.Contains(rating.Note, "earlier version of the plan") {
		t.Fatalf("rating after the edit = %#v", rating)
	}
	if planContentDigest(root, changeScope("example"), mustPlanEvidence(t, root)) == digest {
		t.Fatal("a reworded scenario kept the plan content digest")
	}
	// A reworded rationale and a changed design count too, an advisory file and a placement do not.
	changed := func(mutate func()) bool {
		before := planContentDigest(root, changeScope("example"), mustPlanEvidence(t, root))
		mutate()
		return planContentDigest(root, changeScope("example"), mustPlanEvidence(t, root)) != before
	}
	if !changed(func() { mutateFile(t, root, changePlanPath, "Pure logic.", "Pure logic, reworded.") }) {
		t.Fatal("a reworded rationale kept the digest")
	}
	if !changed(func() { writeFixture(t, root, "openspec/changes/example/design.md", "## Context\nA design.\n") }) {
		t.Fatal("a new design kept the digest")
	}
	if !changed(func() { writeFixture(t, root, "openspec/changes/example/proposal.md", "## Why\nBecause.\n") }) {
		t.Fatal("a new proposal kept the digest")
	}
	if changed(func() {
		writeFixture(t, root, "openspec/changes/example/advisory/plan.json", "{}")
		mutateFile(t, root, changePlanPath, `"rationale": "The shipped binary."`,
			`"rationale": "The shipped binary.", "placement": "tests/x.mts"`)
	}) {
		t.Fatal("an advisory file or a placement changed the digest")
	}
}

// mustPlanEvidence is the planned evidence of the fixture's change.
func mustPlanEvidence(t *testing.T, root string) map[string][]EvidenceEntry {
	t.Helper()
	plan, _ := loadScopePlan(root, changeScope("example"))
	return plan.Evidence
}

// @verifies scn.approvalpolicy.9870529e274f.unit
func TestRecordingARatingChangesNoDigestAndNoArchiveEligibility(t *testing.T) {
	root := policyProject(t, policyJSON)
	reviewBefore, planBefore := planDigest(t, root), planContentDigest(root, changeScope("example"), mustPlanEvidence(t,
		root))
	eligibilityBefore, err := ComputeArchiveEligibility(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	implementationBefore := implementationDigest(t, root)
	stubClassifier(t, classifierHigh, nil)
	classifyProject(t, root)
	if !fileExists(root + "/openspec/changes/example/classification.json") {
		t.Fatal("no classification was written")
	}
	eligibilityAfter, err := ComputeArchiveEligibility(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	if planDigest(t, root) != reviewBefore || implementationDigest(t, root) != implementationBefore ||
		planContentDigest(root, changeScope("example"), mustPlanEvidence(t, root)) != planBefore ||
		!reflect.DeepEqual(eligibilityAfter, eligibilityBefore) {
		t.Fatal("recording a rating changed a digest or the archive eligibility")
	}
	for _, path := range []string{
		"openspec/changes/example/classification.json",
		"openspec/changes/archive/2026-10-04-example/classification.json",
	} {
		if !isCoordinationPath(path) {
			t.Fatalf("%s is part of what is reviewed", path)
		}
	}
	for _, path := range []string{
		"openspec/changes/example/specs/classification.json", "openspec/classification.json",
		"openspec/changes/archive/classification.json", "openspec/changes/archive/2026/specs/a/classification.json",
	} {
		if isClassificationPath(path) {
			t.Fatalf("%s is a classification", path)
		}
	}
}

// implementationDigest is the implementation review digest of the fixture's change.
func implementationDigest(t *testing.T, root string) string {
	t.Helper()
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhaseImplementation, Scope: ReviewScope{Kind: "change", ID: "example"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot.Digest
}
