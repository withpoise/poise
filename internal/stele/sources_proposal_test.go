package stele

import (
	"strings"
	"testing"
)

// @verifies scn.specsources.1980f6ff755c.unit
func TestChangeSourcesApplyToTheChangesBehavior(t *testing.T) {
	root := fixtureRoot(t)
	fixedSourceClock(t, "2026-10-01T09:00:00Z")
	writeFixture(t, root, "openspec/specs/holds/spec.md", "<!-- stele: spec v2 -->\n### Requirement: Hold books\n"+
		"<!-- id: req.holds.111111111111 -->\nThe system SHALL hold books.\n\n#### Scenario: Hold weekly\n"+
		"<!-- id: scn.holds.222222222222 -->\n- **THEN** the book is held\n")
	writeFixture(t, root, "openspec/changes/hold/proposal.md", sourceProposal(
		"The ticket and the product document that asked for it:", "- Source: linear ENG-412",
		"<!-- source: notion BOOK-001 https://www.notion.so/acme/BOOK-001 -->",
		"- Source: notion pricing page notion:3f2a9c"))
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil)+
		"\n## MODIFIED Requirements\n\n### Requirement: Hold books\n<!-- id: req.holds.111111111111 -->\n"+
		"The system SHALL hold books for the first week.\n\n#### Scenario: Hold weekly\n"+
		"<!-- id: scn.holds.222222222222 -->\n- **THEN** the book is held\n")
	writeLock(t, root, map[string]string{"notion 3f2a9c": "PRD"})
	scope := verificationScope{changeID: "hold", sources: recordedSources("linear", "notion")}
	scope.sources.require = requireSourcesError
	parsed, err := parseScopeSpecs(root, scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.ChangeSources) != 3 || parsed.ChangeSources[0].Source != "linear" ||
		parsed.ChangeSources[0].At != (Source{Path: "openspec/changes/hold/proposal.md", Line: 12}) ||
		parsed.ChangeSources[1].Link != "https://www.notion.so/acme/BOOK-001" ||
		parsed.ChangeSources[2].Locator != "3f2a9c" || parsed.ChangeSources[2].Reference != "pricing page" {
		t.Fatalf("change sources = %#v", parsed.ChangeSources)
	}
	if found := codes(parsed.Diagnostics, "SOURCE_"); len(found) != 0 {
		t.Fatalf("source findings = %v", found)
	}
}

// @verifies scn.specsources.1980f6ff755c.integration
func TestOpenSpecValidatesAProposalWithSources(t *testing.T) {
	root := openSpecOnlyProject(t)
	directory := "openspec/changes/hold/"
	writeFixture(t, root, directory+"proposal.md", sourceProposal(
		"The ticket and the product document that asked for it:", "- Source: linear ENG-412",
		"<!-- source: notion BOOK-001 https://www.notion.so/acme/BOOK-001 -->",
		"- Source: notion pricing page notion:3f2a9c"))
	writeFixture(t, root, directory+"tasks.md", "## 1. Work\n\n- [ ] 1.1 Reserve books\n")
	writeFixture(t, root, directory+"specs/holds/spec.md", "## Purpose\n\nHold books for customers fairly "+
		"between the customers.\n\n"+strings.TrimPrefix(sourceSpecV2(nil, nil), "<!-- stele: spec v2 -->\n"))
	openSpec(t, root, "validate", "hold", "--strict")
}

// @verifies scn.specsources.e8f249a7d09f.unit
func TestMalformedChangeLevelReferenceIsReported(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/hold/proposal.md", "# Proposal\n\n## Why\n\n"+
		"Source: customer interviews\n\n## Sources\n\n- Source: linear\n* Source: linear ENG-1\n"+
		"- Source: linear ENG-1\n\n### Notes\n\nSource: linear ENG-2\n\n## Impact\n\nSource: linear ENG-3\n")
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, nil))
	parsed, err := parseScopeSpecs(root, verificationScope{changeID: "hold", sources: recordedSources("linear")})
	if err != nil {
		t.Fatal(err)
	}
	malformed := make([]int, 0)
	for _, item := range parsed.Diagnostics {
		if item.Code == "SOURCE_REF_MALFORMED" {
			if item.Source.Path != "openspec/changes/hold/proposal.md" {
				t.Fatalf("finding path = %#v", item.Source)
			}
			malformed = append(malformed, item.Source.Line)
		}
	}
	if len(malformed) != 2 || malformed[0] != 9 || malformed[1] != 11 {
		t.Fatalf("malformed lines = %v", malformed)
	}
	if len(parsed.ChangeSources) != 2 || parsed.ChangeSources[1].Reference != "ENG-2" {
		t.Fatalf("change sources = %#v", parsed.ChangeSources)
	}
}
