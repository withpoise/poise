package stele

import (
	"slices"
	"strings"
	"testing"
)

// The linked fixture: a domain reservation rule and stock rules in the
// current specifications, and reservations requirements of two apps that rely on
// the reservation rule.
const (
	reservationID       = "req.domainholds.aaaaaaaaaaaa"
	reservationScenario = "scn.domainholds.aaaaaaaaaaab"
	reservationTitle    = "Hold a reservation for seven days"
	stockRecordID       = "req.domainstock.bbbbbbbbbbbb"
	stockCountID        = "req.domainstock.bbbbbbbbbbbc"
	storefrontHoldsID   = "req.storefrontholds.cccccccccccc"
	adminHoldsID        = "req.adminholds.dddddddddddd"
	overviewID          = "req.storefrontholds.eeeeeeeeeeee"
	reservationSpecPath = "openspec/specs/domain/holds/spec.md"
	storefrontSpec      = "openspec/specs/storefront/holds/spec.md"
	adminSpec           = "openspec/specs/admin/holds/spec.md"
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

var reservationRequirement = linkRequirement(reservationTitle, reservationID, "hold a reservation for seven days")

// linkedFixture writes the current specifications: reservation, two cash-account
// requirements that rely on each other, and reservations in two apps that rely on
// reservation.
func linkedFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	reservation := strings.Replace(reservationRequirement, "scn.domainholds.aaaaaaaaaaaf", reservationScenario, 1)
	writeFixture(t, root, reservationSpecPath, currentLinkSpec("domain/holds", reservation))
	writeFixture(t, root, "openspec/specs/domain/stock/spec.md", currentLinkSpec("domain/stock",
		linkRequirement("Log every stock move", stockRecordID, "log every stock move", "Relies on: "+stockCountID),
		linkRequirement("Keep the stock count", stockCountID, "keep the stock count", "Relies on: "+stockRecordID)))
	writeFixture(t, root, storefrontSpec, currentLinkSpec("storefront/holds",
		linkRequirement("Show the holds of a reader", storefrontHoldsID, "show the holds of a reader",
			"Relies on: "+reservationID+" ("+reservationTitle+")")))
	writeFixture(t, root, adminSpec, currentLinkSpec("admin/holds",
		linkRequirement("List expired holds", adminHoldsID, "list expired holds", "Relies on: "+reservationID)))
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
	writeFixture(t, root, "openspec/changes/reservations/specs/storefront/collected/spec.md",
		strings.Replace(deltaLinkSpec("ADDED", linkRequirement("Show collected holds",
			"req.storefrontholds.ffffffffffff",
			"show collected holds", "Relies on: "+reservationID+" ("+reservationTitle+")", "Targets: storefront",
			"Relies on: "+stockRecordID)), "<!-- stele: spec v1 -->",
			"<!-- stele: spec v1; targets: storefront, admin -->", 1))
	parsed := parseTargetedScope(t, root, changeScope("reservations"), map[string]string{
		"storefront": "storefront/**", "admin": "admin/**",
	})
	requirement := parsed.Requirements[0]
	if len(requirement.ReliesOn) != 2 || requirement.ReliesOn[0].ID != reservationID ||
		requirement.ReliesOn[0].Title == nil || *requirement.ReliesOn[0].Title != reservationTitle ||
		requirement.ReliesOn[0].Source.Line != 6 || requirement.ReliesOn[1].ID != stockRecordID ||
		requirement.ReliesOn[1].Title != nil {
		t.Fatalf("links = %#v", requirement.ReliesOn)
	}
	if !slices.Equal(requirement.DeclaredTargets, []string{"storefront"}) ||
		strings.Contains(requirement.Text, "Relies on") ||
		requirement.Text != "The platform SHALL show collected holds." {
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
	reservation := strings.Replace(reservationRequirement, "scn.domainholds.aaaaaaaaaaaf", reservationScenario, 1)
	writeFixture(t, root, reservationSpecPath, currentLinkSpec("domain/holds", reservation))
	writeFixture(t, root, "openspec/specs/domain/stock/spec.md", currentLinkSpec("domain/stock",
		linkRequirement("Log every stock move", stockRecordID, "log every stock move")))
	directory := "openspec/changes/reservations/"
	writeFixture(t, root, directory+"proposal.md", "## Why\n\nReaders need to see the holds the platform keeps.\n\n"+
		"## What Changes\n\n- Show the holds of a reader.\n")
	writeFixture(t, root, directory+"tasks.md", "## 1. Work\n\n- [ ] 1.1 Show reservations\n")
	titled := "Relies on: " + reservationID + " (" + reservationTitle + ")"
	plain := "Relies on: " + stockRecordID
	writeFixture(t, root, directory+"specs/storefront/holds/spec.md",
		"## Purpose\n\nShow customers of the storefront app the reservations they hold and have collected.\n\n"+
			deltaLinkSpec("ADDED", linkRequirement("Show the holds of a reader", storefrontHoldsID,
				"show the holds of a reader", titled, plain))[len("<!-- stele: spec v1 -->\n"):])
	openSpec(t, root, "validate", "reservations", "--strict")
	openSpec(t, root, "archive", "reservations", "--yes")
	archived := readTestFile(t, root, storefrontSpec)
	if !strings.Contains(archived, titled+"\n"+plain+"\n") {
		t.Fatalf("the archived specification lost a link:\n%s", archived)
	}
	parsed := parseLinked(t, root, specsScope())
	if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
		t.Fatalf("link diagnostics = %#v", found)
	}
	if links := requirementByID(t, parsed, storefrontHoldsID).ReliesOn; len(links) != 2 {
		t.Fatalf("links after archive = %#v", links)
	}
}

// @verifies scn.speclinks.4d4118940ea4.unit
func TestMalformedAndMisplacedLinksAreReported(t *testing.T) {
	root := linkedFixture(t)
	own := "req.storefrontholds.ffffffffffff"
	writeFixture(t, root, "openspec/changes/reservations/specs/storefront/holds/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show collected holds", own, "show collected holds",
			"Relies on: scn.domainholds.aaaaaaaaaaab",
			"Relies on: "+own,
			"Relies on: "+reservationID+" (Hold a reservation",
			"Relies on: "+stockRecordID,
			"Relies on: "+stockRecordID),
		strings.Replace(linkRequirement("Show open holds", "req.storefrontholds.ffffffffff00", "show open holds"),
			"- **WHEN** it happens", "Relies on: "+reservationID+"\n- **WHEN** it happens", 1),
		strings.Replace(linkRequirement("Show late holds", "req.storefrontholds.ffffffffff10", "show late holds"),
			"The platform SHALL show late holds.",
			"The platform SHALL show late holds.\nRelies on: "+reservationID, 1)))
	parsed := parseLinked(t, root, changeScope("reservations"))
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
		if item.Source.Path != "openspec/changes/reservations/specs/storefront/holds/spec.md" {
			t.Fatalf("diagnostic without its file: %#v", item)
		}
	}
	if links := requirementByID(t, parsed, own).ReliesOn; len(links) != 1 || links[0].ID != stockRecordID {
		t.Fatalf("well-formed links = %#v", links)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
		t.Fatal("malformed links did not fail")
	}
	for value, problem := range map[string]string{
		"":                                    "names no requirement",
		"reservation":                         "reservation is not a requirement ID",
		"req.Reservations.aaaaaaaaaaaa":       "is not a requirement ID",
		"scn.x.aaaaaaaaaaaa.unit":             "scenario or evidence ID",
		reservationID + " Hold a reservation": "enclosed in parentheses",
		reservationID + " (Hold) a reservation)x": "enclosed in parentheses",
	} {
		if _, found := parseSpecLink(value); !strings.Contains(found, problem) {
			t.Fatalf("parseSpecLink(%q) = %q, want %q", value, found, problem)
		}
	}
}

// @verifies scn.speclinks.09272a05a3d6.unit
func TestLinksResolveAcrossCapabilitiesAndTargets(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/reservations/specs/storefront/collected/spec.md",
		"<!-- stele: spec v1; targets: storefront, admin -->\n## ADDED Requirements\n\n"+
			linkRequirement("Show collected holds", "req.storefrontholds.ffffffffffff", "show collected holds",
				"Relies on: "+reservationID))
	parsed := parseTargetedScope(t, root, changeScope("reservations"), map[string]string{
		"storefront": "storefront/**", "admin": "admin/**",
	})
	link := parsed.Requirements[0].ReliesOn[0]
	if link.target == nil || *link.target != (specLinkEnd{
		ID: reservationID, Title: reservationTitle, Scope: "specs", Capability: "domain/holds",
		Source: Source{Path: reservationSpecPath, Line: 9},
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
	record := requirementByID(t, current, stockRecordID).ReliesOn[0]
	balance := requirementByID(t, current, stockCountID).ReliesOn[0]
	if record.target == nil || record.target.ID != stockCountID || record.target.Capability != "domain/stock" ||
		balance.target == nil || balance.target.ID != stockRecordID {
		t.Fatalf("cycle = %#v, %#v", record.target, balance.target)
	}
	if capability := linkCapability(specsScope(), "openspec/specs/reservation/spec.md"); capability != "reservation" {
		t.Fatalf("capability = %q", capability)
	}
}

// @verifies scn.speclinks.99b0f34c27a6.unit
func TestDanglingLinksAreReported(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/other/specs/domain/gift-cards/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Issue a gift card", "req.domaingiftcards.999999999999", "issue a gift card")))
	writeFixture(t, root, "openspec/changes/reservations/specs/storefront/holds/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show collected holds", "req.storefrontholds.ffffffffffff", "show collected holds",
			"Relies on: req.nothing.123456789abc")))
	parsed := parseLinked(t, root, changeScope("reservations"))
	unknown := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_UNKNOWN")
	if len(unknown) != 1 || unknown[0].Source.Line != 6 ||
		!strings.Contains(unknown[0].Message, "req.nothing.123456789abc, which no requirement") {
		t.Fatalf("SPEC_LINK_UNKNOWN = %#v", unknown)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
		t.Fatal("dangling links did not fail")
	}
	writeFixture(t, root, adminSpec, currentLinkSpec("admin/holds",
		linkRequirement("List expired holds", adminHoldsID, "list expired holds",
			"Relies on: req.domaingiftcards.999999999999")))
	current := parseLinked(t, root, specsScope())
	if found := diagnosticsWithCode(current.Diagnostics, "SPEC_LINK_UNKNOWN"); len(found) != 1 ||
		!strings.Contains(found[0].Message, "active change other") {
		t.Fatalf("current SPEC_LINK_UNKNOWN = %#v", found)
	}
}

// @verifies scn.speclinks.4d59d0b0d9e8.unit
func TestStaleLinkTitlesWarn(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/reservations/specs/storefront/holds/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show collected holds", "req.storefrontholds.ffffffffffff", "show collected holds",
			"Relies on: "+reservationID+" (Hold a reservation weekly)")))
	parsed := parseLinked(t, root, changeScope("reservations"))
	stale := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_TITLE_STALE")
	if len(stale) != 1 || stale[0].Severity != "warning" ||
		!strings.Contains(stale[0].Message, `titled "`+reservationTitle+`"`) {
		t.Fatalf("SPEC_LINK_TITLE_STALE = %#v", stale)
	}
	if parsed.Requirements[0].ReliesOn[0].target == nil {
		t.Fatal("a link with a stale title did not resolve")
	}
	if _, _, verdict := diagnosticSummary(linkDiagnostics(parsed.Diagnostics)); verdict == "fail" {
		t.Fatal("a stale title failed verification")
	}
}

// removeReservationDelta removes the reservation requirement.
const removeReservationDelta = "<!-- stele: spec v1 -->\n## REMOVED Requirements\n\n### Requirement: " +
	reservationTitle +
	"\n**Reason**: Holds are managed by the stock service.\n**Migration**: None.\n"

// @verifies scn.speclinks.0e0b59ed27fa.unit
func TestRemovingAReliedOnRequirementFails(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/drop/specs/domain/holds/spec.md", removeReservationDelta)
	parsed := parseLinked(t, root, changeScope("drop"))
	removed := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_REMOVED")
	if len(removed) != 2 {
		t.Fatalf("SPEC_LINK_REMOVED = %#v", removed)
	}
	for index, want := range []string{
		adminHoldsID + ` "List expired holds" in admin/holds`,
		storefrontHoldsID + ` "Show the holds of a reader" in storefront/holds`,
	} {
		item := removed[index]
		if item.Source.Path != "openspec/changes/drop/specs/domain/holds/spec.md" || item.Source.Line != 4 ||
			!strings.Contains(item.Message, want) || !strings.Contains(item.Message, reservationID) {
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
	writeFixture(t, root, "openspec/changes/drop/specs/domain/holds/spec.md", removeReservationDelta)
	writeFixture(t, root, "openspec/changes/drop/specs/storefront/holds/spec.md", deltaLinkSpec("MODIFIED",
		linkRequirement("Show the holds of a reader", storefrontHoldsID, "show the holds of a reader")))
	writeFixture(t, root, "openspec/changes/drop/specs/admin/holds/spec.md",
		"<!-- stele: spec v1 -->\n## REMOVED Requirements\n\n- `### Requirement: List expired holds`\n")
	parsed := parseLinked(t, root, changeScope("drop"))
	if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
		t.Fatalf("link diagnostics = %#v", found)
	}
}

func TestAChangeCannotKeepALinkToWhatItRemoves(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/changes/drop/specs/domain/holds/spec.md", removeReservationDelta)
	writeFixture(t, root, "openspec/changes/drop/specs/storefront/holds/spec.md", deltaLinkSpec("MODIFIED",
		linkRequirement("Show the holds of a reader", storefrontHoldsID, "show the holds of a reader",
			"Relies on: "+reservationID)))
	writeFixture(t, root, adminSpec, currentLinkSpec("admin/holds",
		linkRequirement("List expired holds", adminHoldsID, "list expired holds",
			"Relies on: "+reservationID, "Relies on: req.nothing.123456789abc")))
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

// modifyReservation writes a change that modifies the reservation requirement with
// the given text, and more requirements.
func modifyReservation(t *testing.T, root, change, text string, more ...string) {
	t.Helper()
	reservation := strings.Replace(linkRequirement(reservationTitle, reservationID, text),
		"scn.domainholds.aaaaaaaaaaaf", reservationScenario, 1)
	writeFixture(t, root, "openspec/changes/"+change+"/specs/domain/holds/spec.md",
		deltaLinkSpec("MODIFIED", reservation))
	for index := 0; index+1 < len(more); index += 2 {
		writeFixture(t, root, "openspec/changes/"+change+"/specs/"+more[index]+"/spec.md", more[index+1])
	}
}

func TestUpstreamChangesAreReportedPerRelyingRequirement(t *testing.T) {
	root := linkedFixture(t)
	modifyReservation(t, root, "reprice", "hold a reservation for ten days")
	parsed := parseLinked(t, root, changeScope("reprice"))
	upstream := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_UPSTREAM_CHANGED")
	if len(upstream) != 2 || upstream[0].Severity != "warning" || *upstream[0].IdentityID != reservationID ||
		upstream[0].Source.Path != "openspec/changes/reprice/specs/domain/holds/spec.md" ||
		!strings.Contains(upstream[0].Message, adminHoldsID+` "List expired holds" in admin/holds`) ||
		upstream[1].detail != `relied on by `+storefrontHoldsID+` "Show the holds of a reader" (storefront/holds)` {
		t.Fatalf("SPEC_LINK_UPSTREAM_CHANGED = %#v", upstream)
	}
	impact := parsed.links.impact[reservationID]
	if len(impact) != 2 || impact[0].ID != adminHoldsID || impact[1].ID != storefrontHoldsID {
		t.Fatalf("impact = %#v", impact)
	}
	index := reportIndex{behaviors: map[string]behavior{reservationID: {title: reservationTitle}}}
	var out strings.Builder
	renderGroups(&out, "Warnings", "warning", problemGroups(index, upstream, "--change reprice"), reportStyle{})
	want := "    " + reservationID + "  " + reservationTitle +
		"  openspec/changes/reprice/specs/domain/holds/spec.md:4\n" +
		"      relied on by " + adminHoldsID + ` "List expired holds" (admin/holds)` + "\n" +
		"      relied on by " + storefrontHoldsID + ` "Show the holds of a reader" (storefront/holds)` + "\n"
	if !strings.HasSuffix(out.String(), want) || strings.Count(out.String(), reservationID+"  ") != 1 {
		t.Fatalf("grouped warnings:\n%s", out.String())
	}
}

// @verifies scn.speclinks.ccca6509963f.unit
func TestUnchangedAndUpdatedDependentsStaySilent(t *testing.T) {
	root := linkedFixture(t)
	overview := linkRequirement("Show a reservation overview", overviewID, "show a reservation overview",
		"Relies on: "+storefrontHoldsID)
	reservations := linkRequirement("Show the holds of a reader", storefrontHoldsID, "show the holds of a reader",
		"Relies on: "+reservationID+" ("+reservationTitle+")")
	writeFixture(t, root, storefrontSpec, currentLinkSpec("storefront/holds", reservations, overview))
	writeFixture(t, root, adminSpec, currentLinkSpec("admin/holds",
		linkRequirement("List expired holds", adminHoldsID, "list expired holds")))
	modifyReservation(t, root, "same", "hold a reservation  for seven\ndays")
	modifyReservation(t, root, "both", "hold a reservation for ten days",
		"storefront/holds", deltaLinkSpec("MODIFIED", reservations))
	for _, change := range []string{"same", "both"} {
		parsed := parseLinked(t, root, changeScope(change))
		if found := linkDiagnostics(parsed.Diagnostics); len(found) != 0 {
			t.Fatalf("%s: link diagnostics = %#v", change, found)
		}
		if len(parsed.links.impact) != 0 {
			t.Fatalf("%s: impact = %#v", change, parsed.links.impact)
		}
	}
	current := requirementByID(t, parseLinked(t, root, specsScope()), storefrontHoldsID)
	changed := requirementByID(t, parseLinked(t, root, changeScope("both")), storefrontHoldsID)
	entry := EvidenceEntry{ID: current.Scenarios[0].ID + ".unit", Level: "unit", Rationale: "Pure logic."}
	if evidenceDigest(current.Scenarios[0], entry) != evidenceDigest(changed.Scenarios[0], entry) {
		t.Fatal("the approval digest of a relying scenario changed")
	}
}
