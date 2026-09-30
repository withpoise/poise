package stele

import (
	"slices"
	"strings"
	"testing"
)

// The linked fixture: a domain billing rule and cash-account rules in the
// current specifications, and rents requirements of two apps that rely on
// the billing rule.
const (
	billingID        = "req.domainbilling.aaaaaaaaaaaa"
	billingScenario  = "scn.domainbilling.aaaaaaaaaaab"
	billingTitle     = "Charge rent on the first day of the month"
	cashRecordID     = "req.domaincash.bbbbbbbbbbbb"
	cashBalanceID    = "req.domaincash.bbbbbbbbbbbc"
	communityRentsID = "req.communityrents.cccccccccccc"
	adminRentsID     = "req.adminrents.dddddddddddd"
	overviewID       = "req.communityrents.eeeeeeeeeeee"
	billingSpecPath  = "openspec/specs/domain/billing/spec.md"
	communitySpec    = "openspec/specs/community/rents/spec.md"
	adminSpec        = "openspec/specs/admin/rents/spec.md"
)

// linkRequirement writes one requirement with one scenario. The scenario ID
// is the requirement ID with its last digit replaced by f, and meta holds the
// metadata lines below the Verification-ID line.
func linkRequirement(title, id, text string, meta ...string) string {
	scenario := "scn." + strings.TrimPrefix(id[:len(id)-1], "req.") + "f"
	lines := append([]string{"### Requirement: " + title, "Verification-ID: " + id}, meta...)
	lines = append(lines, "", "The platform SHALL "+text+".", "",
		"#### Scenario: "+title, "Verification-ID: "+scenario, "",
		"- **WHEN** it happens", "- **THEN** "+text, "")
	return strings.Join(lines, "\n")
}

// currentLinkSpec writes a current specification of a capability.
func currentLinkSpec(capability string, requirements ...string) string {
	return "<!-- stele: spec v1 -->\n# " + capability + " Specification\n\n## Purpose\n" +
		"Describe the " + capability + " behavior that the rest of the platform builds on.\n\n## Requirements\n\n" +
		strings.Join(requirements, "\n")
}

// deltaLinkSpec writes a delta spec with one section.
func deltaLinkSpec(section string, requirements ...string) string {
	return "<!-- stele: spec v1 -->\n## " + section + " Requirements\n\n" + strings.Join(requirements, "\n")
}

var billingRequirement = linkRequirement(billingTitle, billingID, "charge rent on the first day of the month")

// linkedFixture writes the current specifications: billing, two cash-account
// requirements that rely on each other, and rents in two apps that rely on
// billing.
func linkedFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	billing := strings.Replace(billingRequirement, "scn.domainbilling.aaaaaaaaaaaf", billingScenario, 1)
	writeFixture(t, root, billingSpecPath, currentLinkSpec("domain/billing", billing))
	writeFixture(t, root, "openspec/specs/domain/cash/spec.md", currentLinkSpec("domain/cash",
		linkRequirement("Record every payment", cashRecordID, "record every payment", "Relies on: "+cashBalanceID),
		linkRequirement("Keep the balance", cashBalanceID, "keep the balance", "Relies on: "+cashRecordID)))
	writeFixture(t, root, communitySpec, currentLinkSpec("community/rents",
		linkRequirement("Show the rents of a tenant", communityRentsID, "show the rents of a tenant",
			"Relies on: "+billingID+" ("+billingTitle+")")))
	writeFixture(t, root, adminSpec, currentLinkSpec("admin/rents",
		linkRequirement("List overdue rents", adminRentsID, "list overdue rents", "Relies on: "+billingID)))
	return root
}

func parseLinked(t *testing.T, root string, scope verificationScope) ParsedSpecs {
	t.Helper()
	parsed, err := parseScopeSpecs(root, scope)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func specsScope() verificationScope {
	return verificationScope{currentSpecs: true}
}

// linkDiagnostics returns the link diagnostics of a parse.
func linkDiagnostics(diagnostics []Diagnostic) []Diagnostic {
	found := make([]Diagnostic, 0)
	for _, item := range diagnostics {
		if strings.HasPrefix(item.Code, "SPEC_LINK_") {
			found = append(found, item)
		}
	}
	return found
}

func requirementByID(t *testing.T, parsed ParsedSpecs, id string) Requirement {
	t.Helper()
	for _, requirement := range parsed.Requirements {
		if requirement.ID == id {
			return requirement
		}
	}
	t.Fatalf("no requirement %s in %#v", id, parsed.Requirements)
	return Requirement{}
}

// @verifies scn.speclinks.bba332c6460c.unit
func TestDeclareLinksWithAndWithoutTitles(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/rents/specs/community/paid/spec.md",
		strings.Replace(deltaLinkSpec("ADDED", linkRequirement("Show paid rents", "req.communityrents.ffffffffffff",
			"show paid rents", "Relies on: "+billingID+" ("+billingTitle+")", "Targets: community",
			"Relies on: "+cashRecordID)), "<!-- stele: spec v1 -->",
			"<!-- stele: spec v1; targets: community, admin -->", 1))
	parsed := parseTargetedScope(t, root, changeScope("rents"), map[string]string{
		"community": "community/**", "admin": "admin/**",
	})
	requirement := parsed.Requirements[0]
	if len(requirement.ReliesOn) != 2 || requirement.ReliesOn[0].ID != billingID ||
		requirement.ReliesOn[0].Title == nil || *requirement.ReliesOn[0].Title != billingTitle ||
		requirement.ReliesOn[0].Source.Line != 6 || requirement.ReliesOn[1].ID != cashRecordID ||
		requirement.ReliesOn[1].Title != nil {
		t.Fatalf("links = %#v", requirement.ReliesOn)
	}
	if !slices.Equal(requirement.DeclaredTargets, []string{"community"}) ||
		strings.Contains(requirement.Text, "Relies on") || requirement.Text != "The platform SHALL show paid rents." {
		t.Fatalf("requirement = %#v", requirement)
	}
	if found := append(linkDiagnostics(parsed.Diagnostics), targetDiagnostics(parsed.Diagnostics)...); len(found) != 0 {
		t.Fatalf("diagnostics = %#v", found)
	}
	for _, link := range requirement.ReliesOn {
		if link.target == nil || link.target.Scope != "specs" {
			t.Fatalf("unresolved link %#v", link)
		}
	}
}

// @verifies scn.speclinks.bba332c6460c.integration
func TestOpenSpecKeepsLinksThroughValidationAndArchive(t *testing.T) {
	root := openSpecOnlyProject(t)
	billing := strings.Replace(billingRequirement, "scn.domainbilling.aaaaaaaaaaaf", billingScenario, 1)
	writeFixture(t, root, billingSpecPath, currentLinkSpec("domain/billing", billing))
	writeFixture(t, root, "openspec/specs/domain/cash/spec.md", currentLinkSpec("domain/cash",
		linkRequirement("Record every payment", cashRecordID, "record every payment")))
	directory := "openspec/changes/rents/"
	writeFixture(t, root, directory+"proposal.md", "## Why\n\nTenants need to see the rents the platform charges.\n\n"+
		"## What Changes\n\n- Show the rents of a tenant.\n")
	writeFixture(t, root, directory+"tasks.md", "## 1. Work\n\n- [ ] 1.1 Show rents\n")
	titled := "Relies on: " + billingID + " (" + billingTitle + ")"
	plain := "Relies on: " + cashRecordID
	writeFixture(t, root, directory+"specs/community/rents/spec.md",
		"## Purpose\n\nShow tenants of the community app the rents they owe and have paid.\n\n"+
			deltaLinkSpec("ADDED", linkRequirement("Show the rents of a tenant", communityRentsID,
				"show the rents of a tenant", titled, plain))[len("<!-- stele: spec v1 -->\n"):])
	openSpec(t, root, "validate", "rents", "--strict")
	openSpec(t, root, "archive", "rents", "--yes")
	archived := readTestFile(t, root, communitySpec)
	if !strings.Contains(archived, titled+"\n"+plain+"\n") {
		t.Fatalf("the archived specification lost a link:\n%s", archived)
	}
	parsed := parseLinked(t, root, specsScope())
	if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
		t.Fatalf("link diagnostics = %#v", found)
	}
	if links := requirementByID(t, parsed, communityRentsID).ReliesOn; len(links) != 2 {
		t.Fatalf("links after archive = %#v", links)
	}
}

// @verifies scn.speclinks.4d4118940ea4.unit
func TestMalformedAndMisplacedLinksAreReported(t *testing.T) {
	root := linkedFixture(t)
	own := "req.communityrents.ffffffffffff"
	writeFixture(t, root, "openspec/changes/rents/specs/community/rents/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show paid rents", own, "show paid rents",
			"Relies on: scn.domainbilling.aaaaaaaaaaab",
			"Relies on: "+own,
			"Relies on: "+billingID+" (Charge rent",
			"Relies on: "+cashRecordID,
			"Relies on: "+cashRecordID),
		strings.Replace(linkRequirement("Show open rents", "req.communityrents.ffffffffff00", "show open rents"),
			"- **WHEN** it happens", "Relies on: "+billingID+"\n- **WHEN** it happens", 1),
		strings.Replace(linkRequirement("Show late rents", "req.communityrents.ffffffffff10", "show late rents"),
			"The platform SHALL show late rents.", "The platform SHALL show late rents.\nRelies on: "+billingID, 1)))
	parsed := parseLinked(t, root, changeScope("rents"))
	lines := func(code string) []int {
		found := make([]int, 0)
		for _, item := range diagnosticsWithCode(parsed.Diagnostics, code) {
			found = append(found, item.Source.Line)
		}
		return found
	}
	if malformed := lines("SPEC_LINK_MALFORMED"); !slices.Equal(malformed, []int{6, 7, 8, 10}) {
		t.Fatalf("SPEC_LINK_MALFORMED lines = %v in %#v", malformed, parsed.Diagnostics)
	}
	if misplaced := lines("SPEC_LINK_MISPLACED"); !slices.Equal(misplaced, []int{28, 36}) {
		t.Fatalf("SPEC_LINK_MISPLACED lines = %v in %#v", misplaced, parsed.Diagnostics)
	}
	for _, item := range linkDiagnostics(parsed.Diagnostics) {
		if item.Source.Path != "openspec/changes/rents/specs/community/rents/spec.md" {
			t.Fatalf("diagnostic without its file: %#v", item)
		}
	}
	if links := requirementByID(t, parsed, own).ReliesOn; len(links) != 1 || links[0].ID != cashRecordID {
		t.Fatalf("well-formed links = %#v", links)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
		t.Fatal("malformed links did not fail")
	}
	for value, problem := range map[string]string{
		"":                             "names no requirement",
		"billing":                      "billing is not a requirement ID",
		"req.Billing.aaaaaaaaaaaa":     "is not a requirement ID",
		"scn.x.aaaaaaaaaaaa.unit":      "scenario or evidence ID",
		billingID + " Charge rent":     "enclosed in parentheses",
		billingID + " (Charge) rent)x": "enclosed in parentheses",
	} {
		if _, found := parseSpecLink(value); !strings.Contains(found, problem) {
			t.Fatalf("parseSpecLink(%q) = %q, want %q", value, found, problem)
		}
	}
}

// @verifies scn.speclinks.09272a05a3d6.unit
func TestLinksResolveAcrossCapabilitiesAndTargets(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/rents/specs/community/paid/spec.md",
		"<!-- stele: spec v1; targets: community, admin -->\n## ADDED Requirements\n\n"+
			linkRequirement("Show paid rents", "req.communityrents.ffffffffffff", "show paid rents",
				"Relies on: "+billingID))
	parsed := parseTargetedScope(t, root, changeScope("rents"), map[string]string{
		"community": "community/**", "admin": "admin/**",
	})
	link := parsed.Requirements[0].ReliesOn[0]
	if link.target == nil || *link.target != (specLinkEnd{
		ID: billingID, Title: billingTitle, Scope: "specs", Capability: "domain/billing",
		Source: Source{Path: billingSpecPath, Line: 9},
	}) {
		t.Fatalf("resolved link = %#v", link.target)
	}
	if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
		t.Fatalf("change link diagnostics = %#v", found)
	}
	current := parseLinked(t, root, specsScope())
	if found := linkDiagnostics(current.Diagnostics); len(found) != 0 {
		t.Fatalf("current link diagnostics = %#v", found)
	}
	record := requirementByID(t, current, cashRecordID).ReliesOn[0]
	balance := requirementByID(t, current, cashBalanceID).ReliesOn[0]
	if record.target == nil || record.target.ID != cashBalanceID || record.target.Capability != "domain/cash" ||
		balance.target == nil || balance.target.ID != cashRecordID {
		t.Fatalf("cycle = %#v, %#v", record.target, balance.target)
	}
	if capability := linkCapability(specsScope(), "openspec/specs/billing.md"); capability != "billing" {
		t.Fatalf("flat capability = %q", capability)
	}
}

// @verifies scn.speclinks.99b0f34c27a6.unit
func TestDanglingLinksAreReported(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/other/specs/domain/deposits/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Hold a deposit", "req.domaindeposits.999999999999", "hold a deposit")))
	writeFixture(t, root, "openspec/changes/rents/specs/community/rents/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show paid rents", "req.communityrents.ffffffffffff", "show paid rents",
			"Relies on: req.nothing.123456789abc", "Relies on: req.domaindeposits.999999999999")))
	parsed := parseLinked(t, root, changeScope("rents"))
	unknown := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_UNKNOWN")
	if len(unknown) != 2 || unknown[0].Source.Line != 6 || unknown[1].Source.Line != 7 ||
		!strings.Contains(unknown[0].Message, "req.nothing.123456789abc, which no requirement") ||
		!strings.Contains(unknown[1].Message, "only the active change other declares; archive other first") {
		t.Fatalf("SPEC_LINK_UNKNOWN = %#v", unknown)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
		t.Fatal("dangling links did not fail")
	}
	writeFixture(t, root, adminSpec, currentLinkSpec("admin/rents",
		linkRequirement("List overdue rents", adminRentsID, "list overdue rents",
			"Relies on: req.domaindeposits.999999999999")))
	current := parseLinked(t, root, specsScope())
	if found := diagnosticsWithCode(current.Diagnostics, "SPEC_LINK_UNKNOWN"); len(found) != 1 ||
		!strings.Contains(found[0].Message, "active change other") {
		t.Fatalf("current SPEC_LINK_UNKNOWN = %#v", found)
	}
}

// @verifies scn.speclinks.4d59d0b0d9e8.unit
func TestStaleLinkTitlesWarn(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/rents/specs/community/rents/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show paid rents", "req.communityrents.ffffffffffff", "show paid rents",
			"Relies on: "+billingID+" (Charge rent monthly)")))
	parsed := parseLinked(t, root, changeScope("rents"))
	stale := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_TITLE_STALE")
	if len(stale) != 1 || stale[0].Severity != "warning" ||
		!strings.Contains(stale[0].Message, `titled "`+billingTitle+`"`) {
		t.Fatalf("SPEC_LINK_TITLE_STALE = %#v", stale)
	}
	if parsed.Requirements[0].ReliesOn[0].target == nil {
		t.Fatal("a link with a stale title did not resolve")
	}
	if _, _, verdict := diagnosticSummary(linkDiagnostics(parsed.Diagnostics)); verdict == "fail" {
		t.Fatal("a stale title failed verification")
	}
}

// removeBillingDelta removes the billing requirement.
const removeBillingDelta = "<!-- stele: spec v1 -->\n## REMOVED Requirements\n\n### Requirement: " + billingTitle +
	"\n**Reason**: Rent is charged by the payment provider.\n**Migration**: None.\n"

// @verifies scn.speclinks.0e0b59ed27fa.unit
func TestRemovingAReliedOnRequirementFails(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/drop/specs/domain/billing/spec.md", removeBillingDelta)
	parsed := parseLinked(t, root, changeScope("drop"))
	removed := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_REMOVED")
	if len(removed) != 2 {
		t.Fatalf("SPEC_LINK_REMOVED = %#v", removed)
	}
	for index, want := range []string{
		adminRentsID + ` "List overdue rents" in admin/rents`,
		communityRentsID + ` "Show the rents of a tenant" in community/rents`,
	} {
		item := removed[index]
		if item.Source.Path != "openspec/changes/drop/specs/domain/billing/spec.md" || item.Source.Line != 4 ||
			!strings.Contains(item.Message, want) || !strings.Contains(item.Message, billingID) {
			t.Fatalf("SPEC_LINK_REMOVED[%d] = %#v", index, item)
		}
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
		t.Fatal("removing relied-on behavior did not fail")
	}
}

// @verifies scn.speclinks.713eb0e74ae4.unit
func TestRemovalPassesWhenDependentsChangeWithIt(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/drop/specs/domain/billing/spec.md", removeBillingDelta)
	writeFixture(t, root, "openspec/changes/drop/specs/community/rents/spec.md", deltaLinkSpec("MODIFIED",
		linkRequirement("Show the rents of a tenant", communityRentsID, "show the rents of a tenant")))
	writeFixture(t, root, "openspec/changes/drop/specs/admin/rents/spec.md",
		"<!-- stele: spec v1 -->\n## REMOVED Requirements\n\n- `### Requirement: List overdue rents`\n")
	parsed := parseLinked(t, root, changeScope("drop"))
	if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
		t.Fatalf("link diagnostics = %#v", found)
	}
}

func TestAChangeCannotKeepALinkToWhatItRemoves(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/drop/specs/domain/billing/spec.md", removeBillingDelta)
	writeFixture(t, root, "openspec/changes/drop/specs/community/rents/spec.md", deltaLinkSpec("MODIFIED",
		linkRequirement("Show the rents of a tenant", communityRentsID, "show the rents of a tenant",
			"Relies on: "+billingID)))
	writeFixture(t, root, adminSpec, currentLinkSpec("admin/rents",
		linkRequirement("List overdue rents", adminRentsID, "list overdue rents",
			"Relies on: "+billingID, "Relies on: req.nothing.123456789abc")))
	parsed := parseLinked(t, root, changeScope("drop"))
	unknown := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_UNKNOWN")
	if len(unknown) != 1 || !strings.Contains(unknown[0].Message, "which this change removes") ||
		len(diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_REMOVED")) != 1 {
		t.Fatalf("link diagnostics = %#v", linkDiagnostics(parsed.Diagnostics))
	}
	if message := (&linkResolver{scope: specsScope(), elsewhere: map[string]string{}}).unknownMessage(
		Requirement{Title: "Draft"}, "req.x.aaaaaaaaaaaa"); !strings.Contains(message, `"Draft" relies on`) ||
		!strings.Contains(message, "current specifications declares") {
		t.Fatalf("unknownMessage = %q", message)
	}
}

// modifyBilling writes a change that modifies the billing requirement with
// the given text, and more requirements.
func modifyBilling(t *testing.T, root, change, text string, more ...string) {
	t.Helper()
	billing := strings.Replace(linkRequirement(billingTitle, billingID, text),
		"scn.domainbilling.aaaaaaaaaaaf", billingScenario, 1)
	writeFixture(t, root, "openspec/changes/"+change+"/specs/domain/billing/spec.md",
		deltaLinkSpec("MODIFIED", billing))
	for index := 0; index+1 < len(more); index += 2 {
		writeFixture(t, root, "openspec/changes/"+change+"/specs/"+more[index]+"/spec.md", more[index+1])
	}
}

func TestUpstreamChangesAreReportedPerRelyingRequirement(t *testing.T) {
	root := linkedFixture(t)
	modifyBilling(t, root, "reprice", "charge rent on the fifth day of the month")
	parsed := parseLinked(t, root, changeScope("reprice"))
	upstream := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_UPSTREAM_CHANGED")
	if len(upstream) != 2 || upstream[0].Severity != "warning" || *upstream[0].IdentityID != billingID ||
		upstream[0].Source.Path != "openspec/changes/reprice/specs/domain/billing/spec.md" ||
		!strings.Contains(upstream[0].Message, adminRentsID+` "List overdue rents" in admin/rents`) ||
		upstream[1].detail != `relied on by `+communityRentsID+` "Show the rents of a tenant" (community/rents)` {
		t.Fatalf("SPEC_LINK_UPSTREAM_CHANGED = %#v", upstream)
	}
	impact := parsed.links.impact[billingID]
	if len(impact) != 2 || impact[0].ID != adminRentsID || impact[1].ID != communityRentsID {
		t.Fatalf("impact = %#v", impact)
	}
	index := reportIndex{behaviors: map[string]behavior{billingID: {title: billingTitle}}}
	var out strings.Builder
	renderGroups(&out, "Warnings", "warning", problemGroups(index, upstream, "--change reprice"), reportStyle{})
	want := "    " + billingID + "  " + billingTitle + "  openspec/changes/reprice/specs/domain/billing/spec.md:4\n" +
		"      relied on by " + adminRentsID + ` "List overdue rents" (admin/rents)` + "\n" +
		"      relied on by " + communityRentsID + ` "Show the rents of a tenant" (community/rents)` + "\n"
	if !strings.HasSuffix(out.String(), want) || strings.Count(out.String(), billingID+"  ") != 1 {
		t.Fatalf("grouped warnings:\n%s", out.String())
	}
}

// @verifies scn.speclinks.ccca6509963f.unit
func TestUnchangedAndUpdatedDependentsStaySilent(t *testing.T) {
	root := linkedFixture(t)
	overview := linkRequirement("Show a rent overview", overviewID, "show a rent overview",
		"Relies on: "+communityRentsID)
	rents := linkRequirement("Show the rents of a tenant", communityRentsID, "show the rents of a tenant",
		"Relies on: "+billingID+" ("+billingTitle+")")
	writeFixture(t, root, communitySpec, currentLinkSpec("community/rents", rents, overview))
	writeFixture(t, root, adminSpec, currentLinkSpec("admin/rents",
		linkRequirement("List overdue rents", adminRentsID, "list overdue rents")))
	modifyBilling(t, root, "same", "charge rent  on the first\nday of the month")
	modifyBilling(t, root, "both", "charge rent on the fifth day of the month",
		"community/rents", deltaLinkSpec("MODIFIED", rents))
	for _, change := range []string{"same", "both"} {
		parsed := parseLinked(t, root, changeScope(change))
		if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
			t.Fatalf("%s: link diagnostics = %#v", change, found)
		}
		if len(parsed.links.impact) != 0 {
			t.Fatalf("%s: impact = %#v", change, parsed.links.impact)
		}
	}
	current := requirementByID(t, parseLinked(t, root, specsScope()), communityRentsID)
	changed := requirementByID(t, parseLinked(t, root, changeScope("both")), communityRentsID)
	entry := EvidenceEntry{ID: current.Scenarios[0].ID + ".unit", Level: "unit", Rationale: "Pure logic."}
	if evidenceDigest(current.Scenarios[0], entry) != evidenceDigest(changed.Scenarios[0], entry) {
		t.Fatal("the approval digest of a relying scenario changed")
	}
}
