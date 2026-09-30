package stele

import (
	"reflect"
	"testing"
)

// deltaFixture writes a current demo specification with requirements B and
// C, and change "example", which adds A, modifies B by changing B1, keeping
// B2, and dropping B3, moves C1 into A, and removes C. It also removes a
// requirement the current specification does not have.
func deltaFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/demo/spec.md", `<!-- stele: spec v1 -->
# demo

## Requirements

### Requirement: B
Verification-ID: req.demo.bbbbbbbbbbbb

#### Scenario: B1
Verification-ID: scn.demo.b1b1b1b1b1b1
- **WHEN** one
- **THEN** old

#### Scenario: B2
Verification-ID: scn.demo.b2b2b2b2b2b2
- **WHEN** two
- **THEN** same

#### Scenario: B3
Verification-ID: scn.demo.b3b3b3b3b3b3
- **WHEN** three
- **THEN** gone

### Requirement: C
Verification-ID: req.demo.cccccccccccc

#### Scenario: C1
Verification-ID: scn.demo.c1c1c1c1c1c1
- **WHEN** moved

#### Scenario: C2
Verification-ID: scn.demo.c2c2c2c2c2c2
- **WHEN** removed
`)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", `<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: A
Verification-ID: req.demo.aaaaaaaaaaaa

#### Scenario: A1
Verification-ID: scn.demo.a1a1a1a1a1a1
- **WHEN** new

#### Scenario: C1
Verification-ID: scn.demo.c1c1c1c1c1c1
- **WHEN** moved

## MODIFIED Requirements

### Requirement: B
Verification-ID: req.demo.bbbbbbbbbbbb

#### Scenario: B1
Verification-ID: scn.demo.b1b1b1b1b1b1
- **WHEN** one
- **THEN** new

#### Scenario: B2
Verification-ID: scn.demo.b2b2b2b2b2b2
- **WHEN** two
- **THEN** same

## REMOVED Requirements

### Requirement: C

### Requirement: Never existed
`)
	return root
}

func fixtureDelta(t *testing.T, root string) ([]summaryCapability, []summaryBreaking) {
	t.Helper()
	parsed, err := parseScopeSpecs(root, changeScope("example"))
	if err != nil {
		t.Fatal(err)
	}
	return changeDelta(deltaInput{
		root: root, scope: changeScope("example"), parsed: parsed,
		scenarios: map[string]ScenarioReport{"scn.demo.b1b1b1b1b1b1": {ID: "scn.demo.b1b1b1b1b1b1"}},
		evidence:  func(ScenarioReport) (string, string) { return "approved", "unit passed" },
	})
}

// @verifies scn.prsummary.e48fca9f84ce.unit
func TestDeltaMarksAddedModifiedUnchangedAndRemovedBehavior(t *testing.T) {
	capabilities, _ := fixtureDelta(t, deltaFixture(t))
	if len(capabilities) != 1 || capabilities[0].name != "demo" {
		t.Fatalf("capabilities = %#v", capabilities)
	}
	if want := "+1 ~1 −1 requirements · +2 ~1 −2 scenarios"; capabilities[0].line != want {
		t.Fatalf("line = %q, want %q", capabilities[0].line, want)
	}
	got := make([][2]string, 0)
	for _, row := range capabilities[0].rows {
		got = append(got, [2]string{row.mark, row.title})
	}
	want := [][2]string{
		{"+", "A"},
		{"+", "A1"},
		{"+", "C1"},
		{"~", "B"},
		{"~", "B1"},
		{"=", "B2"},
		{"−", "B3"},
		{"−", "C"},
		{"−", "C2"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	if row := capabilities[0].rows[4]; row.plan != "approved" || row.evidence != "unit passed" {
		t.Fatalf("B1 plan and evidence = %q, %q", row.plan, row.evidence)
	}
	if row := capabilities[0].rows[5]; row.plan != "–" || row.evidence != "–" {
		t.Fatalf("B2 without a report = %q, %q", row.plan, row.evidence)
	}
}

func TestDeltaOfANewCapabilityIsAllAdded(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/fresh/spec.md", `## ADDED Requirements

### Requirement: New
Verification-ID: req.fresh.aaaaaaaaaaaa

#### Scenario: One
Verification-ID: scn.fresh.bbbbbbbbbbbb
- **WHEN** new
`)
	capabilities, breaking := fixtureDelta(t, root)
	if len(breaking) != 0 || len(capabilities) != 1 ||
		capabilities[0].line != "+1 ~0 −0 requirements · +1 ~0 −0 scenarios" {
		t.Fatalf("new capability = %#v, %#v", capabilities, breaking)
	}
}
