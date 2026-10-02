package stele

import (
	"strings"
	"testing"
)

const (
	screenID          = "req.appsadmincharges.111111111111"
	accountingReadme  = "openspec/specs/domain/charges/accounting-labels/README.md"
	accountingPurpose = "Categories, cost carriers, cost units and ledgers on charges."
	billingPurpose    = "Describe the domain/billing behavior that the rest of the platform builds on."
	discountsPurpose  = "One-off and recurring discounts on a tenant's bill."
)

// capabilityLinkedChange writes a change that adds domain/discounts and an
// admin screen requirement whose metadata block holds meta.
func capabilityLinkedChange(t *testing.T, root string, version2 bool, meta ...string) {
	t.Helper()
	writeFixture(t, root, accountingReadme, "# domain/charges/accounting-labels\n\n> Placeholder.\n\n"+
		accountingPurpose+"\n")
	writeFixture(t, root, "openspec/changes/screens/specs/domain/discounts/spec.md", "<!-- stele: spec v1 -->\n"+
		"## Purpose\n\n"+discountsPurpose+"\n\n"+deltaLinkSpec("ADDED", linkRequirement("Give a discount",
		"req.domaindiscounts.222222222222", "give a discount"))[len("<!-- stele: spec v1 -->\n"):])
	content := deltaLinkSpec("ADDED", linkRequirement("Show the charges", screenID, "show the charges", meta...))
	if version2 {
		lines := strings.Split(strings.Replace(content, "spec v1", "spec v2", 1), "\n")
		for index, line := range lines {
			if meta, found := readMetadataLine(line); found {
				lines[index], _ = metadataText(meta, metadataHidden)
			}
		}
		content = strings.Join(lines, "\n")
	}
	writeFixture(t, root, "openspec/changes/screens/specs/apps/admin/charges/spec.md", content)
}

// @verifies scn.speclinks.a0f60436ad64.unit
func TestRelyOnSpecifiedNewAndPlannedCapabilities(t *testing.T) {
	for _, version2 := range []bool{false, true} {
		root := linkedFixture(t)
		capabilityLinkedChange(t, root, version2, "Relies on: domain/billing", "Relies on: domain/discounts",
			"Relies on: domain/charges/accounting-labels", "Relies on: "+billingID)
		parsed := parseLinked(t, root, changeScope("screens"))
		if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
			t.Fatalf("version 2 = %v: link diagnostics = %#v", version2, found)
		}
		requirement := requirementByID(t, parsed, screenID)
		want := []capabilityTarget{
			{Path: "domain/billing", Scope: "specs", Purpose: billingPurpose},
			{Path: "domain/discounts", Scope: "screens", Purpose: discountsPurpose},
			{Path: "domain/charges/accounting-labels", Scope: "specs", Planned: true, Purpose: accountingPurpose},
		}
		links := requirement.ReliesOnCapabilities
		if len(links) != len(want) {
			t.Fatalf("capability links = %#v", links)
		}
		for index, link := range links {
			if link.Path != want[index].Path || link.target == nil || *link.target != want[index] ||
				link.Source.Line != 6+index {
				t.Fatalf("capability link %d = %#v, target %#v", index, link, link.target)
			}
		}
		if len(requirement.ReliesOn) != 1 || requirement.ReliesOn[0].ID != billingID ||
			strings.Contains(requirement.Text, "Relies on") || strings.Contains(requirement.Text, "relies-on") {
			t.Fatalf("requirement = %#v", requirement)
		}
	}
}

// @verifies scn.speclinks.a0f60436ad64.integration
func TestOpenSpecValidatesCapabilityLinks(t *testing.T) {
	root := openSpecOnlyProject(t)
	writeFixture(t, root, billingSpecPath, currentLinkSpec("domain/billing", billingRequirement))
	directory := "openspec/changes/screens/"
	writeFixture(t, root, directory+"proposal.md", "## Why\n\nAdmins need to see the charges of a property.\n\n"+
		"## What Changes\n\n- Show the charges.\n")
	writeFixture(t, root, directory+"tasks.md", "## 1. Work\n\n- [ ] 1.1 Show charges\n")
	writeFixture(t, root, directory+"specs/apps/admin/charges/spec.md",
		"## Purpose\n\nShow finance admins what a property charges every month.\n\n"+
			deltaLinkSpec("ADDED", linkRequirement("Show the charges", screenID, "show the charges",
				"Relies on: domain/billing"))[len("<!-- stele: spec v1 -->\n"):])
	writeFixture(t, root, directory+"specs/apps/admin/budgets/spec.md",
		"<!-- stele: spec v2 -->\n## Purpose\n\nShow finance admins the budgets of a property.\n\n"+
			"## ADDED Requirements\n\n### Requirement: Show the budgets\n"+
			"<!-- id: req.appsadminbudgets.333333333333 -->\n"+
			"<!-- relies-on: domain/billing -->\nThe platform SHALL show the budgets.\n\n"+
			"#### Scenario: Show the budgets\n<!-- id: scn.appsadminbudgets.333333333334 -->\n"+
			"- **WHEN** an admin opens a property\n- **THEN** the budgets are shown\n")
	openSpec(t, root, "validate", "screens", "--strict")
	parsed := parseLinked(t, root, changeScope("screens"))
	if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
		t.Fatalf("link diagnostics = %#v", found)
	}
}

// @verifies scn.speclinks.6608099936e9.unit
func TestUnknownAndMalformedCapabilityLinksAreReported(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/indexation/specs/domain/charges/indexation/spec.md",
		deltaLinkSpec("ADDED", linkRequirement("Index charges", "req.domainchargesindexation.444444444444",
			"index charges")))
	const own = "apps/admin/settings/charge-types"
	writeFixture(t, root, "openspec/changes/screens/specs/"+own+"/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("List the catalogue", screenID, "list the catalogue",
			"Relies on: domain/charges/unknown", "Relies on: domain/charges/indexation",
			"Relies on: openspec/specs/domain/charges/property-charges", "Relies on: domain/charges/",
			"Relies on: ../billing", "Relies on: Domain/Charges", "Relies on: "+own,
			"Relies on: domain/charges/property-charges (Property charges)", "Relies on: domain/billing",
			"Relies on: domain/billing")))
	parsed := parseLinked(t, root, changeScope("screens"))
	got := map[int]Diagnostic{}
	for _, item := range linkDiagnostics(parsed.Diagnostics) {
		got[item.Source.Line] = item
	}
	want := map[int]string{
		6: "SPEC_LINK_UNKNOWN", 7: "SPEC_LINK_UNKNOWN", 8: "SPEC_LINK_MALFORMED", 9: "SPEC_LINK_MALFORMED",
		10: "SPEC_LINK_MALFORMED", 11: "SPEC_LINK_MALFORMED", 12: "SPEC_LINK_MALFORMED", 13: "SPEC_LINK_MALFORMED",
		15: "SPEC_LINK_MALFORMED",
	}
	if len(got) != len(want) {
		t.Fatalf("link diagnostics = %#v", got)
	}
	for line, code := range want {
		if got[line].Code != code || got[line].Severity != "error" {
			t.Fatalf("line %d = %#v, want %s", line, got[line], code)
		}
	}
	if !strings.Contains(got[7].Message, "only the active change indexation declares") ||
		strings.Contains(got[6].Message, "active change") ||
		!strings.Contains(got[8].Message, "relative to openspec/specs/: domain/charges/property-charges") ||
		!strings.Contains(got[12].Message, "its own capability "+own) {
		t.Fatalf("messages = %q / %q / %q / %q", got[6].Message, got[7].Message, got[8].Message, got[12].Message)
	}
	if links := requirementByID(t, parsed, screenID).ReliesOnCapabilities; len(links) != 3 ||
		links[2].Path != "domain/billing" || links[2].target == nil {
		t.Fatalf("kept capability links = %#v", links)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
		t.Fatal("malformed capability links did not fail")
	}
	current := parseLinked(t, root, specsScope())
	if found := linkDiagnostics(current.Diagnostics); len(found) != 0 {
		t.Fatalf("current link diagnostics = %#v", found)
	}
}

// @verifies scn.speclinks.924b635ea18d.unit
func TestCapabilityLinksStayOutOfRemovalAndImpact(t *testing.T) {
	root := fixtureRoot(t)
	const secondID = "req.domainbilling.aaaaaaaaaaac"
	billing := strings.Replace(billingRequirement, "scn.domainbilling.aaaaaaaaaaaf", billingScenario, 1)
	second := linkRequirement("Remind late payers", secondID, "remind late payers")
	writeFixture(t, root, billingSpecPath, currentLinkSpec("domain/billing", billing, second))
	writeFixture(t, root, communitySpec, currentLinkSpec("community/rents",
		linkRequirement("Show the rents of a tenant", communityRentsID, "show the rents of a tenant",
			"Relies on: domain/billing")))
	writeFixture(t, root, "openspec/changes/rework/specs/domain/billing/spec.md", removeBillingDelta+
		"\n## MODIFIED Requirements\n\n"+linkRequirement("Remind late payers", secondID, "remind late payers twice"))
	parsed := parseLinked(t, root, changeScope("rework"))
	if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
		t.Fatalf("link diagnostics = %#v", found)
	}
	links := requirementByID(t, parseLinked(t, root, specsScope()), communityRentsID).ReliesOnCapabilities
	if len(links) != 1 || links[0].target == nil || links[0].target.Path != "domain/billing" {
		t.Fatalf("capability link = %#v", links)
	}
	if !strings.Contains(requirementContent(requirementByID(t, parseLinked(t, root, specsScope()), communityRentsID)),
		"capability domain/billing") {
		t.Fatal("capability links must count among a requirement's links")
	}
}

// @verifies scn.speclinks.e2ae679729c0.unit
func TestDependsOnLinesSuggestLinks(t *testing.T) {
	root := fixtureRoot(t)
	version1 := strings.Replace(currentLinkSpec("apps/admin/charges",
		linkRequirement("Show the charges", screenID, "show the charges")),
		"The platform SHALL show the charges.",
		"The platform SHALL show the charges.\n\nDepends-On: domain/charges/property-charges, "+
			"domain/charges/accounting-labels", 1)
	version1 = strings.Replace(version1, "- **THEN** show the charges",
		"- **THEN** show the charges\n\ndepends on: req.domainchargeschargetypes.d6de4b0a7f23", 1)
	version1 = strings.Replace(version1, "builds on.\n", "builds on.\nDepends-On: domain/billing\n", 1)
	writeFixture(t, root, "openspec/specs/apps/admin/charges/spec.md", version1)
	writeFixture(t, root, "openspec/specs/apps/admin/spaces/spec.md", "<!-- stele: spec v2 -->\n## Requirements\n\n"+
		"### Requirement: Show the spaces\n<!-- id: req.appsadminspaces.555555555555 -->\n"+
		"The platform SHALL show the spaces.\nDepends-On: domain/charges/allocation-rules\n\n"+
		"#### Scenario: Show the spaces\n<!-- id: scn.appsadminspaces.555555555556 -->\n"+
		"- **WHEN** an admin opens a property\n- **THEN** the spaces are shown\n")
	parsed := parseLinked(t, root, specsScope())
	prose := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_PROSE")
	if len(prose) != 3 {
		t.Fatalf("SPEC_LINK_PROSE = %#v", prose)
	}
	for index, want := range []struct {
		path    string
		message string
	}{
		{"openspec/specs/apps/admin/charges/spec.md", "write `Relies on: domain/charges/property-charges` and " +
			"`Relies on: domain/charges/accounting-labels` in the metadata block"},
		{"openspec/specs/apps/admin/charges/spec.md", "`Relies on: req.domainchargeschargetypes.d6de4b0a7f23`"},
		{"openspec/specs/apps/admin/spaces/spec.md", "`<!-- relies-on: domain/charges/allocation-rules -->`"},
	} {
		if prose[index].Severity != "warning" || prose[index].Source.Path != want.path ||
			!strings.Contains(prose[index].Message, want.message) {
			t.Fatalf("SPEC_LINK_PROSE[%d] = %#v", index, prose[index])
		}
	}
	requirement := requirementByID(t, parsed, screenID)
	if !strings.Contains(requirement.Text, "Depends-On: domain/charges/property-charges") ||
		!strings.Contains(requirement.Scenarios[0].Body, "depends on: req.") ||
		len(requirement.ReliesOnCapabilities) != 0 {
		t.Fatalf("the lines must stay text: %#v", requirement)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict == "fail" {
		t.Fatalf("SPEC_LINK_PROSE failed verification: %#v", parsed.Diagnostics)
	}
}
