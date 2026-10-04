package stele

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The cross-change fixture: a domain change `deals` that plans offer kinds,
// and an app change `admin-deals` whose screen relies on them.
const (
	dealKindsID     = "req.domaindealsofferkinds.111111111111"
	dealKindsTitle  = "Keep one list of offer kinds"
	dealScreenID    = "req.appsadminbalances.222222222222"
	dealKindsDelta  = "openspec/changes/deals/specs/domain/deals/offer-kinds/spec.md"
	dealScreenDelta = "openspec/changes/admin-deals/specs/apps/admin/balances/spec.md"
)

// dealKindsRequirement is the requirement `deals` plans.
var dealKindsRequirement = linkRequirement(dealKindsTitle, dealKindsID, "keep one list of offer kinds")

// crossChangeFixture writes the linked current specifications, the `deals`
// change, and an `admin-deals` screen whose metadata block holds meta.
func crossChangeFixture(t *testing.T, meta ...string) string {
	t.Helper()
	root := linkedFixture(t)
	writeFixture(t, root, dealKindsDelta, deltaLinkSpec("ADDED", dealKindsRequirement))
	writeFixture(t, root, dealScreenDelta, deltaLinkSpec("ADDED",
		linkRequirement("Show the deals of a shop", dealScreenID, "show the deals of a shop", meta...)))
	return root
}

// @verifies scn.speclinks.acd1e2f56d6d.unit
func TestRelyOnARequirementAnotherChangePlans(t *testing.T) {
	root := crossChangeFixture(t, "Relies on: "+dealKindsID+" (Keep the offer kinds)", "Relies on: "+reservationID)
	parsed := parseLinked(t, root, changeScope("admin-deals"))
	links := requirementByID(t, parsed, dealScreenID).ReliesOn
	if links[0].target == nil || links[0].target.Scope != "deals" ||
		links[0].target.Capability != "domain/deals/offer-kinds" || links[0].target.Title != dealKindsTitle ||
		links[1].target == nil || links[1].target.Scope != "specs" {
		t.Fatalf("links = %#v, %#v", links[0].target, links[1].target)
	}
	found := linkDiagnostics(parsed.Diagnostics)
	if len(found) != 1 || found[0].Code != "SPEC_LINK_TITLE_STALE" ||
		!strings.Contains(found[0].Message, dealKindsTitle) {
		t.Fatalf("link diagnostics = %#v", found)
	}
	// Archive deals: its specification becomes current and its folder moves.
	writeFixture(t, root, "openspec/specs/domain/deals/offer-kinds/spec.md",
		currentLinkSpec("domain/deals/offer-kinds", dealKindsRequirement))
	archived := filepath.Join(root, "openspec", "changes", "archive", "2026-01-01-deals")
	if err := os.MkdirAll(filepath.Dir(archived), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "openspec", "changes", "deals"), archived); err != nil {
		t.Fatal(err)
	}
	after := parseLinked(t, root, changeScope("admin-deals"))
	links = requirementByID(t, after, dealScreenID).ReliesOn
	if links[0].target == nil || links[0].target.Scope != "specs" ||
		len(diagnosticsWithCode(after.Diagnostics, "SPEC_LINK_UNKNOWN")) != 0 {
		t.Fatalf("after the archive: %#v, %#v", links[0].target, linkDiagnostics(after.Diagnostics))
	}
	if after.changes.dependencies("admin-deals", false, nil) != nil {
		t.Fatal("the dependency must disappear once deals is archived")
	}
}

// @verifies scn.speclinks.eab918f717d5.unit
func TestAmbiguousLinksAreReported(t *testing.T) {
	root := crossChangeFixture(t, "Relies on: "+dealKindsID, "Relies on: "+reservationID)
	writeFixture(t, root, "openspec/changes/pricing/specs/domain/deals/offer-kinds/spec.md",
		deltaLinkSpec("ADDED", dealKindsRequirement))
	modifyReservation(t, root, "deals", "hold a reservation for eight days")
	writeFixture(t, root, dealKindsDelta, deltaLinkSpec("ADDED", dealKindsRequirement))
	parsed := parseLinked(t, root, changeScope("admin-deals"))
	ambiguous := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_AMBIGUOUS")
	if len(ambiguous) != 1 || ambiguous[0].Source.Line != 6 ||
		!strings.Contains(ambiguous[0].Message, "active changes deals, pricing") {
		t.Fatalf("SPEC_LINK_AMBIGUOUS = %#v", ambiguous)
	}
	links := requirementByID(t, parsed, dealScreenID).ReliesOn
	if links[0].target != nil || links[1].target == nil || links[1].target.Scope != "specs" {
		t.Fatalf("links = %#v, %#v", links[0].target, links[1].target)
	}
	if found := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_UNKNOWN"); len(found) != 0 {
		t.Fatalf("an ambiguous link is not unknown: %#v", found)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
		t.Fatal("an ambiguous link did not fail")
	}
}

// dependencySummary renders dependencies as `change:declared:link,…`.
func dependencySummary(dependencies []ChangeDependency) string {
	parts := make([]string, 0, len(dependencies))
	for _, dependency := range dependencies {
		links := make([]string, 0, len(dependency.Links))
		for _, link := range dependency.Links {
			links = append(links, link.Requirement+">"+link.ReliesOn)
		}
		parts = append(parts, dependency.ChangeID+":"+choose(dependency.Declared, "declared", "")+":"+
			strings.Join(links, ","))
	}
	return strings.Join(parts, " ")
}

// @verifies scn.speclinks.415b1de3106c.unit
func TestDependOnAChangeThroughLinksAndTheProposal(t *testing.T) {
	root := crossChangeFixture(t, "Relies on: "+dealKindsID)
	writeFixture(t, root, "openspec/changes/pricing/specs/domain/pricing/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Price a deal", "req.domainpricing.333333333333", "price a deal")))
	writeFixture(t, root, "openspec/changes/archive/2026-01-01-reservation/proposal.md", "## Why\n\nBills.\n")
	writeFixture(t, root, "openspec/changes/admin-deals/proposal.md", "## Why\n\nAdmins see deals.\n\n"+
		"## Depends on\n\nThe pricing rules must land first.\n\n- pricing\n- `reservation`\n- vanished\n"+
		"* admin-deals\n- two words\n\n## Impact\n\n- vanished2\n")
	parsed := parseLinked(t, root, changeScope("admin-deals"))
	if got := dependencySummary(parsed.changes.dependencies("admin-deals", false, nil)); got !=
		"deals::"+dealScreenID+">"+dealKindsID+" pricing:declared:" {
		t.Fatalf("dependsOn = %s", got)
	}
	unknown := diagnosticsWithCode(parsed.Diagnostics, "CHANGE_DEPENDENCY_UNKNOWN")
	if len(unknown) != 2 || unknown[0].Severity != "warning" ||
		unknown[0].Source.Path != "openspec/changes/admin-deals/proposal.md" || unknown[0].Source.Line != 11 ||
		!strings.Contains(unknown[0].Message, "vanished names no active change") || unknown[1].Source.Line != 12 ||
		!strings.Contains(unknown[1].Message, "names this change itself") {
		t.Fatalf("CHANGE_DEPENDENCY_UNKNOWN = %#v", unknown)
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict == "fail" {
		t.Fatalf("dependencies must not fail verification: %#v", parsed.Diagnostics)
	}
}

// @verifies scn.speclinks.a09cb5794ec0.unit
func TestDependencyCyclesWarn(t *testing.T) {
	root := crossChangeFixture(t, "Relies on: "+dealKindsID)
	writeFixture(t, root, dealKindsDelta, deltaLinkSpec("ADDED", linkRequirement(dealKindsTitle, dealKindsID,
		"keep one list of offer kinds", "Relies on: "+dealScreenID)))
	writeFixture(t, root, "openspec/changes/pricing/specs/domain/pricing/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Price a deal", "req.domainpricing.333333333333", "price a deal", "Relies on: "+dealKindsID)))
	for _, change := range []string{"admin-deals", "deals"} {
		parsed := parseLinked(t, root, changeScope(change))
		cycles := diagnosticsWithCode(parsed.Diagnostics, "CHANGE_DEPENDENCY_CYCLE")
		if len(cycles) != 1 || cycles[0].Severity != "warning" ||
			!strings.Contains(cycles[0].Message, "The changes admin-deals, deals depend on each other") {
			t.Fatalf("%s: CHANGE_DEPENDENCY_CYCLE = %#v", change, cycles)
		}
		if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict == "fail" {
			t.Fatalf("%s: a cycle must not fail verification: %#v", change, parsed.Diagnostics)
		}
	}
	pricing := parseLinked(t, root, changeScope("pricing"))
	if found := diagnosticsWithCode(pricing.Diagnostics, "CHANGE_DEPENDENCY_CYCLE"); len(found) != 0 {
		t.Fatalf("pricing relies on the cycle but is not part of it: %#v", found)
	}
}

// @verifies scn.speclinks.107add572ddc.unit
func TestEditsThatAffectOtherChangesWarn(t *testing.T) {
	root := fixtureRoot(t)
	const secondID = "req.domainholds.aaaaaaaaaaac"
	reservation := strings.Replace(reservationRequirement, "scn.domainholds.aaaaaaaaaaaf", reservationScenario, 1)
	writeFixture(t, root, reservationSpecPath, currentLinkSpec("domain/holds", reservation,
		linkRequirement("Remind late payers", secondID, "remind late payers")))
	writeFixture(t, root, dealScreenDelta, deltaLinkSpec("ADDED", linkRequirement("Show the deals of a shop",
		dealScreenID, "show the deals of a shop", "Relies on: "+reservationID, "Relies on: "+secondID)))
	modifyReservation(t, root, "reprice", "hold a reservation for ten days")
	delta := readTestFile(t, root, "openspec/changes/reprice/specs/domain/holds/spec.md")
	writeFixture(t, root, "openspec/changes/reprice/specs/domain/holds/spec.md", delta+
		"\n## REMOVED Requirements\n\n### Requirement: Remind late payers\n**Reason**: Reminders move to the bank."+
		"\n**Migration**: None.\n")
	parsed := parseLinked(t, root, changeScope("reprice"))
	upstream := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_UPSTREAM_CHANGED")
	removed := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_REMOVED_ELSEWHERE")
	if len(upstream) != 1 || !strings.Contains(upstream[0].Message, "of the active change admin-deals") ||
		upstream[0].detail != `relied on by `+dealScreenID+` "Show the deals of a shop" (apps/admin/balances, change `+
			`admin-deals)` || len(removed) != 1 || removed[0].Severity != "warning" ||
		*removed[0].IdentityID != secondID || !strings.Contains(removed[0].Message, "SPEC_LINK_UNKNOWN") {
		t.Fatalf("upstream = %#v, removed = %#v", upstream, removed)
	}
	if impact := parsed.links.impact[reservationID]; len(impact) != 1 || impact[0].Scope != "admin-deals" {
		t.Fatalf("impact = %#v", impact)
	}
	index := reportIndex{behaviors: map[string]behavior{reservationID: {title: reservationTitle}, secondID: {
		title: "Remind late payers",
	}}}
	var out strings.Builder
	renderGroups(&out, "Warnings", "warning", problemGroups(index, append(upstream, removed...), "--change reprice"),
		reportStyle{})
	for _, want := range []string{
		reservationID + "  " + reservationTitle, secondID + "  Remind late payers",
		"      relied on by " + dealScreenID + ` "Show the deals of a shop" (apps/admin/balances, change admin-deals)`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("grouped warnings lack %q:\n%s", want, out.String())
		}
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict == "fail" {
		t.Fatalf("edits elsewhere must not fail verification: %#v", parsed.Diagnostics)
	}
}

// projectStage returns a change's stage in a project snapshot.
func projectStage(t *testing.T, snapshot ProjectSnapshotV1, id string) string {
	t.Helper()
	for _, change := range snapshot.Changes {
		if change.ID == id {
			return change.Stage
		}
	}
	t.Fatalf("no change %s", id)
	return ""
}

// @verifies scn.linkindex.b1ce96f42277.unit
func TestIndexAndReviewADependencyInBothDirections(t *testing.T) {
	root := crossChangeFixture(t, "Relies on: "+dealKindsID)
	writeFixture(t, root, "openspec/changes/admin-deals/proposal.md", "## Why\n\nAdmins see deals.\n\n"+
		"## Depends on\n\n- deals\n")
	linkedPlan(t, root, "deals", "scn.domaindealsofferkinds.11111111111f")
	linkedPlan(t, root, "admin-deals", "scn.appsadminbalances.22222222222f")
	review := func(change string) ReviewSnapshotV1 {
		snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
			Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: change},
		})
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	before := review("deals")
	dependent, err := loadIndex(root, []verificationScope{changeScope("admin-deals")})
	if err != nil {
		t.Fatal(err)
	}
	upstream, err := loadIndex(root, []verificationScope{changeScope("deals")})
	if err != nil {
		t.Fatal(err)
	}
	link := dependent.Requirements[0].ReliesOn[0]
	if link.Status != "linked" || link.Scope != "deals" || link.Capability != "domain/deals/offer-kinds" {
		t.Fatalf("reliesOn = %#v", link)
	}
	if reverse := upstream.Requirements[0].ReliedOnBy; len(reverse) != 1 || reverse[0].Scope != "admin-deals" ||
		reverse[0].ID != dealScreenID || reverse[0].Capability != "apps/admin/balances" {
		t.Fatalf("reliedOnBy = %#v", reverse)
	}
	stages := mustProject(t, root, ProjectRequest{Outline: true})
	want := []ChangeDependency{{
		ChangeID: "deals", Stage: projectStage(t, stages, "deals"), Declared: true,
		Links: []ChangeDependencyLink{{Requirement: dealScreenID, ReliesOn: dealKindsID}},
	}}
	relying, upstreamReview := review("admin-deals"), review("deals")
	if mustJSON(t, relying.DependsOn) != mustJSON(t, want) || relying.DependedOnBy != nil {
		t.Fatalf("dependsOn = %s", mustJSON(t, relying.DependsOn))
	}
	want[0].ChangeID, want[0].Stage = "admin-deals", projectStage(t, stages, "admin-deals")
	if mustJSON(t, upstreamReview.DependedOnBy) != mustJSON(t, want) || upstreamReview.DependsOn != nil ||
		upstreamReview.Plan.Requirements[0].ReliedOnBy[0].Scope != "admin-deals" {
		t.Fatalf("dependedOnBy = %s", mustJSON(t, upstreamReview.DependedOnBy))
	}
	if err := os.RemoveAll(filepath.Join(root, "openspec", "changes", "admin-deals")); err != nil {
		t.Fatal(err)
	}
	if alone := review("deals"); alone.Digest != upstreamReview.Digest || alone.DependedOnBy != nil {
		t.Fatal("a dependent change must not change the upstream change's review digest")
	}
	if before.Digest != upstreamReview.Digest {
		t.Fatal("the digest must not depend on the review order")
	}
}

func TestDependenciesOfAReviewReportStageFailuresAndListDependentsOnce(t *testing.T) {
	root := crossChangeFixture(t, "Relies on: "+dealKindsID)
	both, err := loadIndex(root, []verificationScope{changeScope("admin-deals"), changeScope("deals")})
	if err != nil {
		t.Fatal(err)
	}
	for _, requirement := range both.Requirements {
		if requirement.ID == dealKindsID && (len(requirement.ReliedOnBy) != 1 ||
			requirement.ReliedOnBy[0].Scope != "admin-deals") {
			t.Fatalf("reliedOnBy = %#v", requirement.ReliedOnBy)
		}
	}
	original := loadProjectVerifyInput
	t.Cleanup(func() { loadProjectVerifyInput = original })
	loadProjectVerifyInput = func(string, verificationScope, repoFiles) (sharedVerifyInput, error) {
		return sharedVerifyInput{}, errors.New("adapters unavailable")
	}
	request := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "admin-deals"}}
	if _, err := ComposeReviewSnapshot(root, request); err == nil ||
		!strings.Contains(err.Error(), "adapters unavailable") {
		t.Fatalf("review = %v", err)
	}
}
