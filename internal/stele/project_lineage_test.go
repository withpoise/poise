package stele

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	lineageRequirement = "req.holds.111111111111"
	lineageS1          = "scn.holds.aaaaaaaaaaa1"
	lineageS2          = "scn.holds.aaaaaaaaaaa2"
	lineageS3          = "scn.holds.aaaaaaaaaaa3"
)

// lineageScenario is a scenario block.
func lineageScenario(id, title, then string) string {
	return "#### Scenario: " + title + "\n<!-- id: " + id + " -->\n" +
		"- **WHEN** a book is reserved\n- **THEN** " + then + "\n\n"
}

// lineageRequirementBlock is a requirement block with scenarios.
func lineageRequirementBlock(title, text string, scenarios ...string) string {
	return "### Requirement: " + title + "\n<!-- id: " + lineageRequirement + " -->\n" + text + "\n\n" +
		strings.Join(scenarios, "")
}

// archiveChange writes an archived change's proposal with one reference,
// "<source> <locator>", which it gives the resolve part `<source>:<locator>`,
// and its delta spec of capability holds.
func archiveChange(t *testing.T, root, folder, reference, delta string) {
	t.Helper()
	directory := "openspec/changes/archive/" + folder + "/"
	source, locator, _ := strings.Cut(reference, " ")
	writeFixture(t, root, directory+"proposal.md", sourceProposal("- Source: "+reference+" "+source+":"+locator))
	writeFixture(t, root, directory+"specs/holds/spec.md", "<!-- stele: spec v2 -->\n"+delta)
}

// currentHolds writes the current holds specification.
func currentHolds(t *testing.T, root, body string) {
	t.Helper()
	writeFixture(t, root, "openspec/specs/holds/spec.md", "<!-- stele: spec v2 -->\n# holds Specification\n\n"+
		"## Purpose\n\nHold books.\n\n## Requirements\n\n"+body)
}

// lineageProject writes two archived changes that shaped one requirement.
func lineageProject(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{"linear": map[string]any{"adapter": "recorded"}}, "")
	s1 := lineageScenario(lineageS1, "Hold on reservation", "the book is held")
	archiveChange(t, root, "2026-09-01-book-holds", "linear ENG-1", "## ADDED Requirements\n\n"+
		lineageRequirementBlock("Hold books", "The system SHALL hold books.", s1,
			lineageScenario(lineageS2, "Split", "the hold is extended")))
	archiveChange(t, root, "2026-09-10-hold-extension", "linear ENG-2", "## MODIFIED Requirements\n\n"+
		lineageRequirementBlock("Hold books", "The system SHALL hold books for seven days.", s1,
			lineageScenario(lineageS2, "Split", "the hold is extended by a day"),
			lineageScenario(lineageS3, "Round", "the book returns to the shelf")))
	currentHolds(t, root, lineageRequirementBlock("Hold books", "The system SHALL hold books for seven days.", s1,
		lineageScenario(lineageS2, "Split", "the hold is extended by a day"),
		lineageScenario(lineageS3, "Round", "the book returns to the shelf")))
	writeLock(t, root, map[string]string{"linear ENG-1": "Reserve books", "linear ENG-2": "Extend the hold"})
	return root
}

// projectItem finds a requirement or scenario of a project snapshot.
func projectItem(t *testing.T, snapshot ProjectSnapshotV1, id string) (ProjectRequirement, ProjectScenario) {
	t.Helper()
	for _, capability := range snapshot.Capabilities {
		for _, requirement := range *capability.Requirements {
			if requirement.ID == id {
				return requirement, ProjectScenario{}
			}
			for _, scenario := range requirement.Scenarios {
				if scenario.ID == id {
					return requirement, scenario
				}
			}
		}
	}
	t.Fatalf("no item %s", id)
	return ProjectRequirement{}, ProjectScenario{}
}

// lineageSummary renders lineage steps as "change kind", one per step.
func lineageSummary(steps []ReviewLineageStep) string {
	parts := make([]string, 0, len(steps))
	for _, step := range steps {
		part := step.ChangeID + " " + step.Kind
		if step.RenamedFrom != "" {
			part += " from " + step.RenamedFrom
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ", ")
}

// @verifies scn.projectsnapshot.069e6635f50b.unit
func TestLineageTracesARequirementThroughTwoArchivedChanges(t *testing.T) {
	snapshot := mustProject(t, lineageProject(t), ProjectRequest{})
	requirement, _ := projectItem(t, snapshot, lineageRequirement)
	if lineageSummary(requirement.Lineage) != "book-holds added, hold-extension modified" {
		t.Fatalf("requirement lineage = %#v", requirement.Lineage)
	}
	first := requirement.Lineage[0]
	if first.ArchivedAs != "2026-09-01-book-holds" || first.Date != "2026-09-01" || len(first.Sources) != 1 ||
		first.Sources[0].Reference != "ENG-1" || first.Sources[0].Resolve != "linear:ENG-1" ||
		first.Sources[0].Resolved == nil || first.Sources[0].Resolved.Title != "Title of ENG-1" {
		t.Fatalf("first step = %#v", first)
	}
	for id, want := range map[string]string{
		lineageS1: "book-holds added",
		lineageS2: "book-holds added, hold-extension modified",
		lineageS3: "hold-extension added",
	} {
		_, scenario := projectItem(t, snapshot, id)
		if got := lineageSummary(scenario.Lineage); got != want {
			t.Errorf("%s lineage = %q, want %q", id, got, want)
		}
	}
}

// @verifies scn.projectsnapshot.f0ba740e560f.unit
func TestLineageKeepsARenamedRequirement(t *testing.T) {
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{"linear": map[string]any{"adapter": "recorded"}}, "")
	s1 := lineageScenario(lineageS1, "Hold on reservation", "the book is held")
	archiveChange(t, root, "2026-09-01-a", "linear ENG-1", "## ADDED Requirements\n\n"+
		lineageRequirementBlock("Hold books", "The system SHALL hold books.", s1))
	archiveChange(t, root, "2026-09-02-b", "linear ENG-2", "## RENAMED Requirements\n\n"+
		"- FROM: `### Requirement: Hold books`\n- TO: `### Requirement: Hold books weekly`\n")
	archiveChange(t, root, "2026-09-03-c", "linear ENG-3", "## MODIFIED Requirements\n\n"+
		lineageRequirementBlock("Hold books weekly", "The system SHALL hold books for a week.", s1))
	archiveChange(t, root, "2026-09-04-d", "linear ENG-4", "## RENAMED Requirements\n\n"+
		"- FROM: `### Requirement: Unknown title`\n- TO: `### Requirement: Anything`\n")
	currentHolds(t, root, lineageRequirementBlock("Hold books weekly", "The system SHALL hold books for a week.",
		s1))
	requirement, _ := projectItem(t, mustProject(t, root, ProjectRequest{}), lineageRequirement)
	if got := lineageSummary(requirement.Lineage); got != "a added, b renamed from Hold books, c modified" {
		t.Fatalf("lineage = %q", got)
	}
	if !requirement.Lineage[1].Sources[0].Unresolved || requirement.Lineage[1].Sources[0].Resolved != nil {
		t.Fatalf("a reference without a lock entry must show as unresolved: %#v", requirement.Lineage[1].Sources)
	}
}

// @verifies scn.projectsnapshot.99447ecece53.unit
func TestActiveChangesAreListedAsPending(t *testing.T) {
	root := lineageProject(t)
	other := "### Requirement: Refund returned books\n<!-- id: req.holds.222222222222 -->\n" +
		"The system SHALL refund.\n\n" +
		lineageScenario("scn.holds.bbbbbbbbbbb1", "Refund", "the order is refunded")
	currentHolds(t, root, lineageRequirementBlock("Hold books", "The system SHALL hold books for seven days.",
		lineageScenario(lineageS1, "Hold on reservation", "the book is held"),
		lineageScenario(lineageS2, "Split", "the hold is extended by a day"),
		lineageScenario(lineageS3, "Round", "the book returns to the shelf"))+other)
	writeFixture(t, root, "openspec/changes/d/proposal.md", sourceProposal("- Source: linear ENG-9 linear:ENG-9"))
	writeFixture(t, root, "openspec/changes/d/specs/holds/spec.md", "<!-- stele: spec v2 -->\n"+
		"## MODIFIED Requirements\n\n"+lineageRequirementBlock("Hold books",
		"The system SHALL hold books for two weeks.",
		lineageScenario(lineageS1, "Hold on reservation", "the book is held for two weeks"),
		lineageScenario(lineageS2, "Split", "the hold is extended by a day")))
	writeFixture(t, root, "openspec/changes/e/proposal.md", "## Why\n\nNo gift cards.\n")
	writeFixture(t, root, "openspec/changes/e/specs/holds/spec.md", "<!-- stele: spec v2 -->\n"+
		"## REMOVED Requirements\n\n### Requirement: Refund returned books\n**Reason**: none\n**Migration**: none\n")
	snapshot := mustProject(t, root, ProjectRequest{})
	requirement, _ := projectItem(t, snapshot, lineageRequirement)
	if lineageSummary(requirement.Lineage) != "book-holds added, hold-extension modified" ||
		len(requirement.Pending) != 1 ||
		requirement.Pending[0].ChangeID != "d" || requirement.Pending[0].Kind != "modified" ||
		requirement.Pending[0].Sources[0].Resolve != "linear:ENG-9" {
		t.Fatalf("requirement = %#v, %#v", requirement.Lineage, requirement.Pending)
	}
	for id, want := range map[string]string{lineageS1: "d modified", lineageS3: "d removed", lineageS2: ""} {
		_, scenario := projectItem(t, snapshot, id)
		got := ""
		if len(scenario.Pending) > 0 {
			got = scenario.Pending[0].ChangeID + " " + scenario.Pending[0].Kind
		}
		if got != want {
			t.Errorf("%s pending = %q, want %q", id, got, want)
		}
	}
	refund, _ := projectItem(t, snapshot, "req.holds.222222222222")
	if len(refund.Pending) != 1 || refund.Pending[0].ChangeID != "e" || refund.Pending[0].Kind != "removed" ||
		refund.Lineage != nil {
		t.Fatalf("refund = %#v", refund)
	}
	_, refundScenario := projectItem(t, snapshot, "scn.holds.bbbbbbbbbbb1")
	if len(refundScenario.Pending) != 1 || refundScenario.Pending[0].Kind != "removed" {
		t.Fatalf("refund scenario = %#v", refundScenario.Pending)
	}
}

// @verifies scn.projectsnapshot.1a639227cfcf.unit
func TestCoverageListsTheReferencesOfEachSource(t *testing.T) {
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{
		"legacy": map[string]any{"adapter": "git", "repository": "../legacy", "revision": sourceTestRevision},
		"notion": map[string]any{"title": "Product Notion", "adapter": "recorded"},
	}, "")
	currentHolds(t, root, "### Requirement: Hold books\n<!-- id: req.holds.111111111111 -->\n"+
		"<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L42 -->\nThe system SHALL hold books.\n\n"+
		"#### Scenario: Hold\n<!-- id: "+lineageS1+" -->\n<!-- source: notion BOOK-003 -->\n"+
		"- **WHEN** a book is reserved\n- **THEN** the book is held\n\n"+
		"### Requirement: Refund returned books\n<!-- id: req.holds.222222222222 -->\n"+
		"<!-- source: legacy rounding legacy:app/models/hold.rb#L44-L51 -->\nThe system SHALL refund.\n\n"+
		lineageScenario("scn.holds.bbbbbbbbbbb1", "Refund", "the order is refunded"))
	directory := "openspec/changes/archive/2026-09-01-holds/"
	writeFixture(t, root, directory+"proposal.md", sourceProposal("- Source: notion BOOK-001 notion:3f2a9c"))
	writeFixture(t, root, directory+"specs/holds/spec.md", "<!-- stele: spec v2 -->\n## ADDED Requirements\n\n"+
		lineageRequirementBlock("Hold books", "The system SHALL hold books.",
			lineageScenario(lineageS1, "Hold", "the book is held")))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil,
		[]string{"<!-- source: notion BOOK-002 notion:9d8e7f -->"}))
	lock := writeLock(t, root, map[string]string{
		"notion 3f2a9c": "PRD", "legacy app/models/hold.rb#L10-L42": "a", "legacy app/models/hold.rb#L44-L51": "b",
	})
	for index := range lock.Entries {
		if lock.Entries[index].Locator == "3f2a9c" {
			lock.Entries[index].Drift = &SourceDrift{
				Status: driftChanged, ObservedAt: "2026-10-03T07:00:00Z",
				Title: "PRD v2", Digest: sourceDigest("PRD v2"),
			}
		}
	}
	if err := writeSourceLock(root, lock); err != nil {
		t.Fatal(err)
	}
	snapshot := mustProject(t, root, ProjectRequest{})
	encoded, _ := json.Marshal(snapshot.SourceCoverage)
	for _, want := range []string{
		`{"source":"legacy","adapter":"git","revision":"` + sourceTestRevision + `","references":[{"reference":` +
			`"reserve rule","resolve":"legacy:app/models/hold.rb#L10-L42","resolved":{"title":` +
			`"Title of app/models/hold.rb#L10-L42"`,
		`"referencedBy":[{"kind":"requirement","id":"req.holds.111111111111","scope":"specs"}]`,
		`{"reference":"rounding","resolve":"legacy:app/models/hold.rb#L44-L51"`,
		`{"source":"notion","title":"Product Notion","adapter":"recorded","references":[{"reference":` +
			`"BOOK-001","resolve":"notion:3f2a9c","resolved":{"title":"Title of 3f2a9c"`,
		`"drift":{"status":"changed","observedAt":"2026-10-03T07:00:00Z"}},"referencedBy":[{"kind":"change",` +
			`"id":"holds","scope":"2026-09-01-holds","archived":true}]}`,
		`{"reference":"BOOK-002","resolve":"notion:9d8e7f","unresolved":true,"referencedBy":[{"kind":"scenario",` +
			`"id":"scn.holds.444444444444","scope":"hold"}]}`,
		`{"reference":"BOOK-003","referencedBy":[{"kind":"scenario","id":"` + lineageS1 + `","scope":"specs"}]}`,
	} {
		if !strings.Contains(string(encoded), want) {
			t.Fatalf("coverage %s lacks %s", encoded, want)
		}
	}
	drifts := 0
	for _, item := range snapshot.Attention {
		if item.Code == "source-drift" {
			drifts++
			if item.Class != attentionStaleness || item.Target.RequirementID != "req.holds.111111111111" ||
				item.Scope.Kind != "specs" {
				t.Fatalf("drift item = %#v", item)
			}
		}
	}
	if drifts != 1 {
		t.Fatalf("attention = %#v", snapshot.Attention)
	}
	outline := mustProject(t, root, ProjectRequest{Outline: true})
	if outline.SourceCoverage != nil || outline.Digest != snapshot.Digest ||
		len(outline.Attention) != len(snapshot.Attention) {
		t.Fatalf("outline coverage = %#v, digest %s", outline.SourceCoverage, outline.Digest)
	}
	for _, change := range snapshot.Changes {
		if change.ID == "hold" && change.Stage == "" {
			t.Fatalf("change = %#v", change)
		}
	}
}
