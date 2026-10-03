package stele

import (
	"strings"
	"testing"
)

const (
	screenID           = "req.appsadminbalances.111111111111"
	tiersReadme        = "openspec/specs/domain/loyalty/tiers/README.md"
	tiersPurpose       = "Member tiers and their point thresholds."
	reservationPurpose = "Describe the domain/holds behavior that the rest of the platform builds on."
	discountsPurpose   = "Percentage and fixed discounts on a customer's order."
)

// capabilityLinkedChange writes a change that adds domain/discounts and an
// admin screen requirement whose metadata block holds meta.
func capabilityLinkedChange(t *testing.T, root string, version2 bool, meta ...string) {
	t.Helper()
	writeFixture(t, root, tiersReadme, "# domain/loyalty/tiers\n\n> Placeholder.\n\n"+
		tiersPurpose+"\n")
	writeFixture(t, root, "openspec/changes/screens/specs/domain/discounts/spec.md", "<!-- stele: spec v1 -->\n"+
		"## Purpose\n\n"+discountsPurpose+"\n\n"+deltaLinkSpec("ADDED", linkRequirement("Give a discount",
		"req.domaindiscounts.222222222222", "give a discount"))[len("<!-- stele: spec v1 -->\n"):])
	content := deltaLinkSpec("ADDED", linkRequirement("Show the points", screenID, "show the points", meta...))
	if version2 {
		lines := strings.Split(strings.Replace(content, "spec v1", "spec v2", 1), "\n")
		for index, line := range lines {
			if meta, found := readMetadataLine(line); found {
				lines[index], _ = metadataText(meta, metadataHidden)
			}
		}
		content = strings.Join(lines, "\n")
	}
	writeFixture(t, root, "openspec/changes/screens/specs/apps/admin/balances/spec.md", content)
}

// @verifies scn.speclinks.a0f60436ad64.unit
func TestRelyOnSpecifiedNewAndPlannedCapabilities(t *testing.T) {
	for _, version2 := range []bool{false, true} {
		root := linkedFixture(t)
		capabilityLinkedChange(t, root, version2, "Relies on: domain/holds", "Relies on: domain/discounts",
			"Relies on: domain/loyalty/tiers", "Relies on: "+reservationID)
		parsed := parseLinked(t, root, changeScope("screens"))
		if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
			t.Fatalf("version 2 = %v: link diagnostics = %#v", version2, found)
		}
		requirement := requirementByID(t, parsed, screenID)
		want := []capabilityTarget{
			{Path: "domain/holds", Scope: "specs", Purpose: reservationPurpose},
			{Path: "domain/discounts", Scope: "screens", Purpose: discountsPurpose},
			{Path: "domain/loyalty/tiers", Scope: "specs", Planned: true, Purpose: tiersPurpose},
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
		if len(requirement.ReliesOn) != 1 || requirement.ReliesOn[0].ID != reservationID ||
			strings.Contains(requirement.Text, "Relies on") || strings.Contains(requirement.Text, "relies-on") {
			t.Fatalf("requirement = %#v", requirement)
		}
	}
}

// @verifies scn.speclinks.a0f60436ad64.integration
func TestOpenSpecValidatesCapabilityLinks(t *testing.T) {
	root := openSpecOnlyProject(t)
	writeFixture(t, root, reservationSpecPath, currentLinkSpec("domain/holds", reservationRequirement))
	directory := "openspec/changes/screens/"
	writeFixture(t, root, directory+"proposal.md", "## Why\n\nAdmins need to see the points of a member.\n\n"+
		"## What Changes\n\n- Show the points.\n")
	writeFixture(t, root, directory+"tasks.md", "## 1. Work\n\n- [ ] 1.1 Show points\n")
	writeFixture(t, root, directory+"specs/apps/admin/balances/spec.md",
		"## Purpose\n\nShow shop admins what a member earns every month.\n\n"+
			deltaLinkSpec("ADDED", linkRequirement("Show the points", screenID, "show the points",
				"Relies on: domain/holds"))[len("<!-- stele: spec v1 -->\n"):])
	writeFixture(t, root, directory+"specs/apps/admin/limits/spec.md",
		"<!-- stele: spec v2 -->\n## Purpose\n\nShow shop admins the order limits of a member.\n\n"+
			"## ADDED Requirements\n\n### Requirement: Show the limits\n"+
			"<!-- id: req.appsadminlimits.333333333333 -->\n"+
			"<!-- relies-on: domain/holds -->\nThe platform SHALL show the limits.\n\n"+
			"#### Scenario: Show the limits\n<!-- id: scn.appsadminlimits.333333333334 -->\n"+
			"- **WHEN** an admin opens a member\n- **THEN** the limits are shown\n")
	openSpec(t, root, "validate", "screens", "--strict")
	parsed := parseLinked(t, root, changeScope("screens"))
	if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
		t.Fatalf("link diagnostics = %#v", found)
	}
}

// @verifies scn.speclinks.6608099936e9.unit
func TestUnknownAndMalformedCapabilityLinksAreReported(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/indexation/specs/domain/loyalty/point-expiry/spec.md",
		deltaLinkSpec("ADDED", linkRequirement("Update prices", "req.domainloyaltypointexpiry.444444444444",
			"update prices")))
	const own = "apps/admin/settings/reward-types"
	writeFixture(t, root, "openspec/changes/screens/specs/"+own+"/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("List the catalogue", screenID, "list the catalogue",
			"Relies on: domain/loyalty/unknown", "Relies on: domain/loyalty/point-expiry",
			"Relies on: openspec/specs/domain/loyalty/earning-rules", "Relies on: domain/loyalty/",
			"Relies on: ../orders", "Relies on: Domain/Loyalty", "Relies on: "+own,
			"Relies on: domain/loyalty/earning-rules (Earning rules)", "Relies on: domain/holds",
			"Relies on: domain/holds")))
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
		!strings.Contains(got[8].Message, "relative to openspec/specs/: domain/loyalty/earning-rules") ||
		!strings.Contains(got[12].Message, "its own capability "+own) {
		t.Fatalf("messages = %q / %q / %q / %q", got[6].Message, got[7].Message, got[8].Message, got[12].Message)
	}
	if links := requirementByID(t, parsed, screenID).ReliesOnCapabilities; len(links) != 3 ||
		links[2].Path != "domain/holds" || links[2].target == nil {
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
	const secondID = "req.domainholds.aaaaaaaaaaac"
	reservation := strings.Replace(reservationRequirement, "scn.domainholds.aaaaaaaaaaaf", reservationScenario, 1)
	second := linkRequirement("Remind late payers", secondID, "remind late payers")
	writeFixture(t, root, reservationSpecPath, currentLinkSpec("domain/holds", reservation, second))
	writeFixture(t, root, storefrontSpec, currentLinkSpec("storefront/holds",
		linkRequirement("Show the holds of a reader", storefrontHoldsID, "show the holds of a reader",
			"Relies on: domain/holds")))
	writeFixture(t, root, "openspec/changes/rework/specs/domain/holds/spec.md", removeReservationDelta+
		"\n## MODIFIED Requirements\n\n"+linkRequirement("Remind late payers", secondID, "remind late payers twice"))
	parsed := parseLinked(t, root, changeScope("rework"))
	if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
		t.Fatalf("link diagnostics = %#v", found)
	}
	links := requirementByID(t, parseLinked(t, root, specsScope()), storefrontHoldsID).ReliesOnCapabilities
	if len(links) != 1 || links[0].target == nil || links[0].target.Path != "domain/holds" {
		t.Fatalf("capability link = %#v", links)
	}
	if !strings.Contains(requirementContent(requirementByID(t, parseLinked(t, root, specsScope()), storefrontHoldsID)),
		"capability domain/holds") {
		t.Fatal("capability links must count among a requirement's links")
	}
}

// @verifies scn.speclinks.e2ae679729c0.unit
func TestDependsOnLinesSuggestLinks(t *testing.T) {
	root := fixtureRoot(t)
	version1 := strings.Replace(currentLinkSpec("apps/admin/balances",
		linkRequirement("Show the points", screenID, "show the points")),
		"The platform SHALL show the points.",
		"The platform SHALL show the points.\n\nDepends-On: domain/loyalty/earning-rules, "+
			"domain/loyalty/tiers", 1)
	version1 = strings.Replace(version1, "- **THEN** show the points",
		"- **THEN** show the points\n\ndepends on: req.domainloyaltyrewardtypes.5c2e8a1f9b04", 1)
	version1 = strings.Replace(version1, "builds on.\n", "builds on.\nDepends-On: domain/holds\n", 1)
	writeFixture(t, root, "openspec/specs/apps/admin/balances/spec.md", version1)
	writeFixture(t, root, "openspec/specs/apps/admin/members/spec.md", "<!-- stele: spec v2 -->\n## Requirements\n\n"+
		"### Requirement: Show the members\n<!-- id: req.appsadminmembers.555555555555 -->\n"+
		"The platform SHALL show the members.\nDepends-On: domain/loyalty/bonus-rules\n\n"+
		"#### Scenario: Show the members\n<!-- id: scn.appsadminmembers.555555555556 -->\n"+
		"- **WHEN** an admin opens a member\n- **THEN** the members are shown\n")
	parsed := parseLinked(t, root, specsScope())
	prose := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_PROSE")
	if len(prose) != 3 {
		t.Fatalf("SPEC_LINK_PROSE = %#v", prose)
	}
	for index, want := range []struct {
		path    string
		message string
	}{
		{"openspec/specs/apps/admin/balances/spec.md", "write `Relies on: domain/loyalty/earning-rules` and " +
			"`Relies on: domain/loyalty/tiers` in the metadata block"},
		{"openspec/specs/apps/admin/balances/spec.md", "`Relies on: req.domainloyaltyrewardtypes.5c2e8a1f9b04`"},
		{"openspec/specs/apps/admin/members/spec.md", "`<!-- relies-on: domain/loyalty/bonus-rules -->`"},
	} {
		if prose[index].Severity != "warning" || prose[index].Source.Path != want.path ||
			!strings.Contains(prose[index].Message, want.message) {
			t.Fatalf("SPEC_LINK_PROSE[%d] = %#v", index, prose[index])
		}
	}
	requirement := requirementByID(t, parsed, screenID)
	if !strings.Contains(requirement.Text, "Depends-On: domain/loyalty/earning-rules") ||
		!strings.Contains(requirement.Scenarios[0].Body, "depends on: req.") ||
		len(requirement.ReliesOnCapabilities) != 0 {
		t.Fatalf("the lines must stay text: %#v", requirement)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict == "fail" {
		t.Fatalf("SPEC_LINK_PROSE failed verification: %#v", parsed.Diagnostics)
	}
}
