package stele

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	lineageRequirement = "req.rent.111111111111"
	lineageS1          = "scn.rent.aaaaaaaaaaa1"
	lineageS2          = "scn.rent.aaaaaaaaaaa2"
	lineageS3          = "scn.rent.aaaaaaaaaaa3"
)

// lineageScenario is a scenario block.
func lineageScenario(id, title, then string) string {
	return "#### Scenario: " + title + "\n<!-- id: " + id + " -->\n- **WHEN** rent is due\n- **THEN** " + then + "\n\n"
}

// lineageRequirementBlock is a requirement block with scenarios.
func lineageRequirementBlock(title, text string, scenarios ...string) string {
	return "### Requirement: " + title + "\n<!-- id: " + lineageRequirement + " -->\n" + text + "\n\n" +
		strings.Join(scenarios, "")
}

// archiveChange writes an archived change's proposal with one reference,
// "<source> <locator>", which it gives the resolve part `<source>:<locator>`,
// and its delta spec of capability rent.
func archiveChange(t *testing.T, root, folder, reference, delta string) {
	t.Helper()
	directory := "openspec/changes/archive/" + folder + "/"
	source, locator, _ := strings.Cut(reference, " ")
	writeFixture(t, root, directory+"proposal.md", sourceProposal("- Source: "+reference+" "+source+":"+locator))
	writeFixture(t, root, directory+"specs/rent/spec.md", "<!-- stele: spec v2 -->\n"+delta)
}

// currentRent writes the current rent specification.
func currentRent(t *testing.T, root, body string) {
	t.Helper()
	writeFixture(t, root, "openspec/specs/rent/spec.md", "<!-- stele: spec v2 -->\n# rent Specification\n\n"+
		"## Purpose\n\nCharge rent.\n\n## Requirements\n\n"+body)
}

// lineageProject writes two archived changes that shaped one requirement.
func lineageProject(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{"linear": map[string]any{"adapter": "recorded"}}, "")
	s1 := lineageScenario(lineageS1, "Charge on the first", "rent is charged")
	archiveChange(t, root, "2026-09-01-rent-split", "linear ENG-1", "## ADDED Requirements\n\n"+
		lineageRequirementBlock("Charge rent", "The system SHALL charge rent.", s1,
			lineageScenario(lineageS2, "Split", "rent is split")))
	archiveChange(t, root, "2026-09-10-rent-rounding", "linear ENG-2", "## MODIFIED Requirements\n\n"+
		lineageRequirementBlock("Charge rent", "The system SHALL charge rent to the cent.", s1,
			lineageScenario(lineageS2, "Split", "rent is split to the cent"),
			lineageScenario(lineageS3, "Round", "cents go to the first tenant")))
	currentRent(t, root, lineageRequirementBlock("Charge rent", "The system SHALL charge rent to the cent.", s1,
		lineageScenario(lineageS2, "Split", "rent is split to the cent"),
		lineageScenario(lineageS3, "Round", "cents go to the first tenant")))
	writeLock(t, root, map[string]string{"linear ENG-1": "Split rent", "linear ENG-2": "Round rent"})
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
	if lineageSummary(requirement.Lineage) != "rent-split added, rent-rounding modified" {
		t.Fatalf("requirement lineage = %#v", requirement.Lineage)
	}
	first := requirement.Lineage[0]
	if first.ArchivedAs != "2026-09-01-rent-split" || first.Date != "2026-09-01" || len(first.Sources) != 1 ||
		first.Sources[0].Reference != "ENG-1" || first.Sources[0].Resolve != "linear:ENG-1" ||
		first.Sources[0].Resolved == nil || first.Sources[0].Resolved.Title != "Title of ENG-1" {
		t.Fatalf("first step = %#v", first)
	}
	for id, want := range map[string]string{
		lineageS1: "rent-split added",
		lineageS2: "rent-split added, rent-rounding modified",
		lineageS3: "rent-rounding added",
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
	s1 := lineageScenario(lineageS1, "Charge on the first", "rent is charged")
	archiveChange(t, root, "2026-09-01-a", "linear ENG-1", "## ADDED Requirements\n\n"+
		lineageRequirementBlock("Charge rent", "The system SHALL charge rent.", s1))
	archiveChange(t, root, "2026-09-02-b", "linear ENG-2", "## RENAMED Requirements\n\n"+
		"- FROM: `### Requirement: Charge rent`\n- TO: `### Requirement: Charge monthly rent`\n")
	archiveChange(t, root, "2026-09-03-c", "linear ENG-3", "## MODIFIED Requirements\n\n"+
		lineageRequirementBlock("Charge monthly rent", "The system SHALL charge rent every month.", s1))
	archiveChange(t, root, "2026-09-04-d", "linear ENG-4", "## RENAMED Requirements\n\n"+
		"- FROM: `### Requirement: Unknown title`\n- TO: `### Requirement: Anything`\n")
	currentRent(t, root, lineageRequirementBlock("Charge monthly rent", "The system SHALL charge rent every month.",
		s1))
	requirement, _ := projectItem(t, mustProject(t, root, ProjectRequest{}), lineageRequirement)
	if got := lineageSummary(requirement.Lineage); got != "a added, b renamed from Charge rent, c modified" {
		t.Fatalf("lineage = %q", got)
	}
	if !requirement.Lineage[1].Sources[0].Unresolved || requirement.Lineage[1].Sources[0].Resolved != nil {
		t.Fatalf("a reference without a lock entry must show as unresolved: %#v", requirement.Lineage[1].Sources)
	}
}

// @verifies scn.projectsnapshot.99447ecece53.unit
func TestActiveChangesAreListedAsPending(t *testing.T) {
	root := lineageProject(t)
	other := "### Requirement: Refund deposits\n<!-- id: req.rent.222222222222 -->\nThe system SHALL refund.\n\n" +
		lineageScenario("scn.rent.bbbbbbbbbbb1", "Refund", "the deposit is refunded")
	currentRent(t, root, lineageRequirementBlock("Charge rent", "The system SHALL charge rent to the cent.",
		lineageScenario(lineageS1, "Charge on the first", "rent is charged"),
		lineageScenario(lineageS2, "Split", "rent is split to the cent"),
		lineageScenario(lineageS3, "Round", "cents go to the first tenant"))+other)
	writeFixture(t, root, "openspec/changes/d/proposal.md", sourceProposal("- Source: linear ENG-9 linear:ENG-9"))
	writeFixture(t, root, "openspec/changes/d/specs/rent/spec.md", "<!-- stele: spec v2 -->\n"+
		"## MODIFIED Requirements\n\n"+lineageRequirementBlock("Charge rent", "The system SHALL charge rent weekly.",
		lineageScenario(lineageS1, "Charge on the first", "rent is charged weekly"),
		lineageScenario(lineageS2, "Split", "rent is split to the cent")))
	writeFixture(t, root, "openspec/changes/e/proposal.md", "## Why\n\nNo deposits.\n")
	writeFixture(t, root, "openspec/changes/e/specs/rent/spec.md", "<!-- stele: spec v2 -->\n"+
		"## REMOVED Requirements\n\n### Requirement: Refund deposits\n**Reason**: none\n**Migration**: none\n")
	snapshot := mustProject(t, root, ProjectRequest{})
	requirement, _ := projectItem(t, snapshot, lineageRequirement)
	if lineageSummary(requirement.Lineage) != "rent-split added, rent-rounding modified" ||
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
	refund, _ := projectItem(t, snapshot, "req.rent.222222222222")
	if len(refund.Pending) != 1 || refund.Pending[0].ChangeID != "e" || refund.Pending[0].Kind != "removed" ||
		refund.Lineage != nil {
		t.Fatalf("refund = %#v", refund)
	}
	_, refundScenario := projectItem(t, snapshot, "scn.rent.bbbbbbbbbbb1")
	if len(refundScenario.Pending) != 1 || refundScenario.Pending[0].Kind != "removed" {
		t.Fatalf("refund scenario = %#v", refundScenario.Pending)
	}
}

// @verifies scn.projectsnapshot.1a639227cfcf.unit
func TestCoverageListsTheReferencesOfEachSource(t *testing.T) {
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{
		"legacy": map[string]any{"adapter": "git", "repository": "../legacy", "revision": sourceTestRevision},
		"notion": map[string]any{"title": "Colochousing Notion", "adapter": "recorded"},
	}, "")
	currentRent(t, root, "### Requirement: Charge rent\n<!-- id: req.rent.111111111111 -->\n"+
		"<!-- source: legacy rent split legacy:app/models/rent.rb#L10-L42 -->\nThe system SHALL charge rent.\n\n"+
		"#### Scenario: Charge\n<!-- id: "+lineageS1+" -->\n<!-- source: notion ADM-CHG-03 -->\n"+
		"- **WHEN** rent is due\n- **THEN** rent is charged\n\n"+
		"### Requirement: Refund deposits\n<!-- id: req.rent.222222222222 -->\n"+
		"<!-- source: legacy rounding legacy:app/models/rent.rb#L44-L51 -->\nThe system SHALL refund.\n\n"+
		lineageScenario("scn.rent.bbbbbbbbbbb1", "Refund", "the deposit is refunded"))
	directory := "openspec/changes/archive/2026-09-01-rent/"
	writeFixture(t, root, directory+"proposal.md", sourceProposal("- Source: notion ADM-CHG-01 notion:3f2a9c"))
	writeFixture(t, root, directory+"specs/rent/spec.md", "<!-- stele: spec v2 -->\n## ADDED Requirements\n\n"+
		lineageRequirementBlock("Charge rent", "The system SHALL charge rent.",
			lineageScenario(lineageS1, "Charge", "rent is charged")))
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil,
		[]string{"<!-- source: notion ADM-CHG-02 notion:9d8e7f -->"}))
	lock := writeLock(t, root, map[string]string{
		"notion 3f2a9c": "PRD", "legacy app/models/rent.rb#L10-L42": "a", "legacy app/models/rent.rb#L44-L51": "b",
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
			`"rent split","resolve":"legacy:app/models/rent.rb#L10-L42","resolved":{"title":` +
			`"Title of app/models/rent.rb#L10-L42"`,
		`"referencedBy":[{"kind":"requirement","id":"req.rent.111111111111","scope":"specs"}]`,
		`{"reference":"rounding","resolve":"legacy:app/models/rent.rb#L44-L51"`,
		`{"source":"notion","title":"Colochousing Notion","adapter":"recorded","references":[{"reference":` +
			`"ADM-CHG-01","resolve":"notion:3f2a9c","resolved":{"title":"Title of 3f2a9c"`,
		`"drift":{"status":"changed","observedAt":"2026-10-03T07:00:00Z"}},"referencedBy":[{"kind":"change",` +
			`"id":"rent","scope":"2026-09-01-rent","archived":true}]}`,
		`{"reference":"ADM-CHG-02","resolve":"notion:9d8e7f","unresolved":true,"referencedBy":[{"kind":"scenario",` +
			`"id":"scn.rent.444444444444","scope":"split"}]}`,
		`{"reference":"ADM-CHG-03","referencedBy":[{"kind":"scenario","id":"` + lineageS1 + `","scope":"specs"}]}`,
	} {
		if !strings.Contains(string(encoded), want) {
			t.Fatalf("coverage %s lacks %s", encoded, want)
		}
	}
	drifts := 0
	for _, item := range snapshot.Attention {
		if item.Code == "source-drift" {
			drifts++
			if item.Class != attentionStaleness || item.Target.RequirementID != "req.rent.111111111111" ||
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
		if change.ID == "split" && change.Stage == "" {
			t.Fatalf("change = %#v", change)
		}
	}
}
