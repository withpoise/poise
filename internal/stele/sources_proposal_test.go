package stele

import (
	"strings"
	"testing"
)

// @verifies scn.specsources.1980f6ff755c.unit
func TestChangeSourcesApplyToTheChangesBehavior(t *testing.T) {
	root := fixtureRoot(t)
	fixedSourceClock(t, "2026-10-01T09:00:00Z")
	writeFixture(t, root, "openspec/specs/rent/spec.md", "<!-- stele: spec v2 -->\n### Requirement: Charge rent\n"+
		"<!-- id: req.rent.111111111111 -->\nThe system SHALL charge rent.\n\n#### Scenario: Charge monthly\n"+
		"<!-- id: scn.rent.222222222222 -->\n- **THEN** rent is charged\n")
	writeFixture(t, root, "openspec/changes/split/proposal.md", sourceProposal(
		"The ticket and the product document that asked for it:", "- Source: linear ENG-412",
		"<!-- source: notion 3f2a9c -->", "- Source: legacy app/exports/csv.rb dropped"))
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil, nil)+
		"\n## MODIFIED Requirements\n\n### Requirement: Charge rent\n<!-- id: req.rent.111111111111 -->\n"+
		"The system SHALL charge rent on the first day.\n\n#### Scenario: Charge monthly\n"+
		"<!-- id: scn.rent.222222222222 -->\n- **THEN** rent is charged\n")
	writeLock(t, root, map[string]string{
		"linear ENG-412": "Split", "notion 3f2a9c": "PRD",
		"legacy app/exports/csv.rb": "csv",
	})
	scope := verificationScope{changeID: "split", sources: recordedSources("legacy", "linear", "notion")}
	scope.sources.require = requireSourcesError
	parsed, err := parseScopeSpecs(root, scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.ChangeSources) != 3 || parsed.ChangeSources[0].Source != "linear" ||
		parsed.ChangeSources[0].At != (Source{Path: "openspec/changes/split/proposal.md", Line: 12}) ||
		parsed.ChangeSources[1].Source != "notion" || parsed.ChangeSources[2].Relation != relationDropped {
		t.Fatalf("change sources = %#v", parsed.ChangeSources)
	}
	if found := codes(parsed.Diagnostics, "SOURCE_"); len(found) != 0 {
		t.Fatalf("source findings = %v", found)
	}
	// Only the dropped reference left: it applies to no requirement.
	writeFixture(t, root, "openspec/changes/split/proposal.md", sourceProposal(
		"- Source: legacy app/exports/csv.rb dropped"))
	parsed, err = parseScopeSpecs(root, scope)
	if err != nil {
		t.Fatal(err)
	}
	if found := codes(parsed.Diagnostics, "SOURCE_MISSING"); len(found) != 4 {
		t.Fatalf("a dropped reference must cover nothing: %v", found)
	}
}

// @verifies scn.specsources.1980f6ff755c.integration
func TestOpenSpecValidatesAProposalWithSources(t *testing.T) {
	root := openSpecOnlyProject(t)
	directory := "openspec/changes/split/"
	writeFixture(t, root, directory+"proposal.md", sourceProposal(
		"The ticket and the product document that asked for it:", "- Source: linear ENG-412",
		"<!-- source: notion 3f2a9c -->", "- Source: legacy app/exports/csv.rb dropped"))
	writeFixture(t, root, directory+"tasks.md", "## 1. Work\n\n- [ ] 1.1 Split rent\n")
	writeFixture(t, root, directory+"specs/rent/spec.md", "## Purpose\n\nSplit the rent of shared homes fairly "+
		"between the tenants.\n\n"+strings.TrimPrefix(sourceSpecV2(nil, nil), "<!-- stele: spec v2 -->\n"))
	openSpec(t, root, "validate", "split", "--strict")
}

// @verifies scn.specsources.e8f249a7d09f.unit
func TestMalformedChangeLevelReferenceIsReported(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/split/proposal.md", "# Proposal\n\n## Why\n\n"+
		"Source: customer interviews\n\n## Sources\n\n- Source: linear\n* Source: linear ENG-1\n"+
		"- Source: linear ENG-1\n\n### Notes\n\nSource: linear ENG-2\n\n## Impact\n\nSource: linear ENG-3\n")
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil, nil))
	parsed, err := parseScopeSpecs(root, verificationScope{changeID: "split", sources: recordedSources("linear")})
	if err != nil {
		t.Fatal(err)
	}
	malformed := make([]int, 0)
	for _, item := range parsed.Diagnostics {
		if item.Code == "SOURCE_REF_MALFORMED" {
			if item.Source.Path != "openspec/changes/split/proposal.md" {
				t.Fatalf("finding path = %#v", item.Source)
			}
			malformed = append(malformed, item.Source.Line)
		}
	}
	if len(malformed) != 2 || malformed[0] != 9 || malformed[1] != 11 {
		t.Fatalf("malformed lines = %v", malformed)
	}
	if len(parsed.ChangeSources) != 2 || parsed.ChangeSources[1].Locator != "ENG-2" {
		t.Fatalf("change sources = %#v", parsed.ChangeSources)
	}
}
