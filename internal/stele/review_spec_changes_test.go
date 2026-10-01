package stele

import (
	"reflect"
	"strings"
	"testing"
)

const specChangesCurrent = `<!-- stele: spec v1 -->
# demo Specification

## Purpose

Demo.

## Requirements

### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa

The system SHALL return the stored value.

#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb

- **WHEN** a value is stored
- **THEN** it is returned

### Requirement: Forget values
Verification-ID: req.demo.dddddddddddd

The system SHALL forget values after a day.

#### Scenario: Old value is forgotten
Verification-ID: scn.demo.eeeeeeeeeeee

- **WHEN** a value is older than a day
- **THEN** it is gone

#### Scenario: Fresh value is kept
Verification-ID: scn.demo.ffffffffffff

- **WHEN** a value is younger than a day
- **THEN** it is kept

### Requirement: Count values
Verification-ID: req.demo.111111111111

The system SHALL count values.

#### Scenario: Values are counted
Verification-ID: scn.demo.222222222222

- **WHEN** two values are stored
- **THEN** the count is two
`

const specChangesDelta = `<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Clear values
Verification-ID: req.demo.333333333333

The system SHALL clear every value.

#### Scenario: Values are cleared
Verification-ID: scn.demo.444444444444

- **WHEN** values are cleared
- **THEN** none remain

## MODIFIED Requirements

### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa

The system SHALL return the stored value, trimmed.

#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb

- **WHEN** a value is stored
- **THEN** it is returned trimmed

### Requirement: Tally values
Verification-ID: req.demo.111111111111

The system SHALL tally values.

#### Scenario: Values are counted
Verification-ID: scn.demo.222222222222

- **WHEN** two values are stored
- **THEN** the tally is two

## REMOVED Requirements

### Requirement: Forget values
**Reason**: Values are kept.
**Migration**: None.

## RENAMED Requirements

- FROM: ` + "`### Requirement: Count values`" + `
- TO: ` + "`### Requirement: Tally values`" + `
`

// specChangesFixture is a change "revise" of capability demo that adds,
// modifies, removes, and renames a requirement of the current specification.
func specChangesFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/demo/spec.md", specChangesCurrent)
	writeFixture(t, root, "openspec/changes/revise/specs/demo/spec.md", specChangesDelta)
	writeFixture(t, root, "package.json", "{\"type\":\"module\"}\n")
	return root
}

func reviseReview(t *testing.T, root, phase string, selection ReviewSelection) ReviewSnapshotV1 {
	t.Helper()
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: phase, Scope: ReviewScope{Kind: "change", ID: "revise"}, Selection: selection,
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func specChangeTitled(t *testing.T, snapshot ReviewSnapshotV1, title string) ReviewSpecRequirementChange {
	t.Helper()
	if len(snapshot.SpecChanges) != 1 || snapshot.SpecChanges[0].Capability != "demo" {
		t.Fatalf("spec changes = %#v", snapshot.SpecChanges)
	}
	for _, change := range snapshot.SpecChanges[0].Requirements {
		if change.Title == title {
			return change
		}
	}
	t.Fatalf("no spec change %q in %#v", title, snapshot.SpecChanges)
	return ReviewSpecRequirementChange{}
}

// @verifies scn.reviewservice.ef8d65aa6641.unit
func TestSpecChangesShowAddedAndModifiedRequirementsWithTheirBaseline(t *testing.T) {
	root := specChangesFixture(t)
	var digest string
	for _, phase := range []string{reviewPhasePlan, reviewPhaseImplementation} {
		snapshot := reviseReview(t, root, phase, ReviewSelection{})
		kinds := make([]string, 0)
		for _, change := range snapshot.SpecChanges[0].Requirements {
			kinds = append(kinds, change.Kind+" "+change.Title)
		}
		if want := []string{
			"added Clear values", "modified Return value", "renamed Tally values", "removed Forget values",
		}; !reflect.DeepEqual(kinds, want) {
			t.Fatalf("%s: kinds = %v", phase, kinds)
		}
		added := specChangeTitled(t, snapshot, "Clear values")
		if added.ID != "req.demo.333333333333" || added.Before != "" ||
			added.After != "### Requirement: Clear values\n\nThe system SHALL clear every value.\n\n"+
				"#### Scenario: Values are cleared\n\n- **WHEN** values are cleared\n- **THEN** none remain" {
			t.Fatalf("%s: added = %#v", phase, added)
		}
		modified := specChangeTitled(t, snapshot, "Return value")
		if modified.ID != "req.demo.aaaaaaaaaaaa" || !strings.Contains(modified.Before, "return the stored value.\n") ||
			!strings.Contains(modified.After, "trimmed") || strings.Contains(modified.Before, "Verification-ID") {
			t.Fatalf("%s: modified = %#v", phase, modified)
		}
		if phase == reviewPhaseImplementation {
			digest = snapshot.Digest
		}
	}
	writeFixture(t, root, "openspec/specs/demo/spec.md",
		strings.Replace(specChangesCurrent, "return the stored value.", "return the saved value.", 1))
	changed := reviseReview(t, root, reviewPhaseImplementation, ReviewSelection{})
	if changed.Digest == digest || !strings.Contains(specChangeTitled(t, changed, "Return value").Before, "saved") {
		t.Fatalf("editing the baseline did not change the review: %s", changed.Digest)
	}
}

// @verifies scn.reviewservice.4620bf2829c0.unit
func TestSpecChangesKeepRemovedBehaviorVisible(t *testing.T) {
	root := specChangesFixture(t)
	removed := specChangeTitled(t, reviseReview(t, root, reviewPhasePlan, ReviewSelection{}), "Forget values")
	want := "### Requirement: Forget values\n\nThe system SHALL forget values after a day.\n\n" +
		"#### Scenario: Old value is forgotten\n\n- **WHEN** a value is older than a day\n- **THEN** it is gone\n\n" +
		"#### Scenario: Fresh value is kept\n\n- **WHEN** a value is younger than a day\n- **THEN** it is kept"
	if removed.Kind != specChangeRemoved || removed.ID != "req.demo.dddddddddddd" || removed.Before != want ||
		removed.After != "" {
		t.Fatalf("removed = %#v", removed)
	}
	focused := reviseReview(t, root, reviewPhaseImplementation,
		ReviewSelection{RequirementID: "req.demo.333333333333"})
	if len(focused.SpecChanges[0].Requirements) != 4 {
		t.Fatalf("a focused review lost specification changes: %#v", focused.SpecChanges)
	}
}

// @verifies scn.reviewservice.035f5d2186ed.unit
func TestSpecChangesShowARenamedRequirement(t *testing.T) {
	root := specChangesFixture(t)
	renamed := specChangeTitled(t, reviseReview(t, root, reviewPhasePlan, ReviewSelection{}), "Tally values")
	if renamed.Kind != specChangeRenamed || renamed.RenamedFrom != "Count values" ||
		renamed.ID != "req.demo.111111111111" || !strings.HasPrefix(renamed.Before, "### Requirement: Count values") ||
		!strings.HasPrefix(renamed.After, "### Requirement: Tally values") {
		t.Fatalf("renamed = %#v", renamed)
	}
}

// @verifies scn.reviewservice.91772b045396.unit
func TestSpecChangesAreAbsentForTheCurrentSpecifications(t *testing.T) {
	root := specChangesFixture(t)
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{Scope: ReviewScope{Kind: "specs"}})
	if err != nil {
		t.Fatal(err)
	}
	content := mustCanonical(t, snapshot)
	if snapshot.SpecChanges != nil || snapshot.SchemaVersion != 1 || strings.Contains(content, "specChanges") {
		t.Fatalf("specs snapshot = %s", content)
	}
}

func TestSpecChangeItemsCoverUnmatchedAndRenameOnlyDeltas(t *testing.T) {
	current := specBlocks(strings.Split(specChangesCurrent, "\n"))
	delta := strings.Join([]string{
		"## RENAMED Requirements",
		"- TO: `### Requirement: Orphan`",
		"- FROM: `### Requirement: Count values`",
		"- TO: `### Requirement: Total values`",
		"- FROM: `### Requirement: Dangling`",
		"## MODIFIED Requirements",
		"### Requirement: Unknown",
		"Text.",
		"## REMOVED Requirements",
		"### Requirement: Missing",
		"# Title",
	}, "\n")
	changes := specRequirementChanges(deltaItems(strings.Split(delta, "\n")), current)
	want := []ReviewSpecRequirementChange{
		{
			ID: "req.demo.111111111111", Title: "Total values", Kind: specChangeRenamed, RenamedFrom: "Count values",
			Before: current[2].text,
		},
		{Title: "Unknown", Kind: specChangeModified, After: "### Requirement: Unknown\nText."},
		{Title: "Missing", Kind: specChangeRemoved},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes = %#v", changes)
	}
	if lines := readSpecText(diskFiles{}, t.TempDir()+"/missing.md"); lines != nil {
		t.Fatalf("missing file = %v", lines)
	}
}
