package stele

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The cross-change fixture: a domain change `charges` that plans fee kinds,
// and an app change `admin-charges` whose screen relies on them.
const (
	feeKindsID     = "req.domainchargesfeekinds.111111111111"
	feeKindsTitle  = "Keep one list of fee kinds"
	feeScreenID    = "req.appsadminfees.222222222222"
	feeKindsDelta  = "openspec/changes/charges/specs/domain/charges/fee-kinds/spec.md"
	feeScreenDelta = "openspec/changes/admin-charges/specs/apps/admin/fees/spec.md"
)

// feeKindsRequirement is the requirement `charges` plans.
var feeKindsRequirement = linkRequirement(feeKindsTitle, feeKindsID, "keep one list of fee kinds")

// crossChangeFixture writes the linked current specifications, the `charges`
// change, and an `admin-charges` screen whose metadata block holds meta.
func crossChangeFixture(t *testing.T, meta ...string) string {
	t.Helper()
	root := linkedFixture(t)
	writeFixture(t, root, feeKindsDelta, deltaLinkSpec("ADDED", feeKindsRequirement))
	writeFixture(t, root, feeScreenDelta, deltaLinkSpec("ADDED",
		linkRequirement("Show the fees of a property", feeScreenID, "show the fees of a property", meta...)))
	return root
}

// @verifies scn.speclinks.acd1e2f56d6d.unit
func TestRelyOnARequirementAnotherChangePlans(t *testing.T) {
	root := crossChangeFixture(t, "Relies on: "+feeKindsID+" (Keep the fee kinds)", "Relies on: "+billingID)
	parsed := parseLinked(t, root, changeScope("admin-charges"))
	links := requirementByID(t, parsed, feeScreenID).ReliesOn
	if links[0].target == nil || links[0].target.Scope != "charges" ||
		links[0].target.Capability != "domain/charges/fee-kinds" || links[0].target.Title != feeKindsTitle ||
		links[1].target == nil || links[1].target.Scope != "specs" {
		t.Fatalf("links = %#v, %#v", links[0].target, links[1].target)
	}
	found := linkDiagnostics(parsed.Diagnostics)
	if len(found) != 1 || found[0].Code != "SPEC_LINK_TITLE_STALE" ||
		!strings.Contains(found[0].Message, feeKindsTitle) {
		t.Fatalf("link diagnostics = %#v", found)
	}
	// Archive charges: its specification becomes current and its folder moves.
	writeFixture(t, root, "openspec/specs/domain/charges/fee-kinds/spec.md",
		currentLinkSpec("domain/charges/fee-kinds", feeKindsRequirement))
	archived := filepath.Join(root, "openspec", "changes", "archive", "2026-01-01-charges")
	if err := os.MkdirAll(filepath.Dir(archived), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "openspec", "changes", "charges"), archived); err != nil {
		t.Fatal(err)
	}
	after := parseLinked(t, root, changeScope("admin-charges"))
	links = requirementByID(t, after, feeScreenID).ReliesOn
	if links[0].target == nil || links[0].target.Scope != "specs" ||
		len(diagnosticsWithCode(after.Diagnostics, "SPEC_LINK_UNKNOWN")) != 0 {
		t.Fatalf("after the archive: %#v, %#v", links[0].target, linkDiagnostics(after.Diagnostics))
	}
	if after.changes.dependencies("admin-charges", false, nil) != nil {
		t.Fatal("the dependency must disappear once charges is archived")
	}
}

// @verifies scn.speclinks.eab918f717d5.unit
func TestAmbiguousLinksAreReported(t *testing.T) {
	root := crossChangeFixture(t, "Relies on: "+feeKindsID, "Relies on: "+billingID)
	writeFixture(t, root, "openspec/changes/pricing/specs/domain/charges/fee-kinds/spec.md",
		deltaLinkSpec("ADDED", feeKindsRequirement))
	modifyBilling(t, root, "charges", "charge rent on the second day of the month")
	writeFixture(t, root, feeKindsDelta, deltaLinkSpec("ADDED", feeKindsRequirement))
	parsed := parseLinked(t, root, changeScope("admin-charges"))
	ambiguous := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_AMBIGUOUS")
	if len(ambiguous) != 1 || ambiguous[0].Source.Line != 6 ||
		!strings.Contains(ambiguous[0].Message, "active changes charges, pricing") {
		t.Fatalf("SPEC_LINK_AMBIGUOUS = %#v", ambiguous)
	}
	links := requirementByID(t, parsed, feeScreenID).ReliesOn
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
	root := crossChangeFixture(t, "Relies on: "+feeKindsID)
	writeFixture(t, root, "openspec/changes/pricing/specs/domain/pricing/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Price a fee", "req.domainpricing.333333333333", "price a fee")))
	writeFixture(t, root, "openspec/changes/archive/2026-01-01-billing/proposal.md", "## Why\n\nBills.\n")
	writeFixture(t, root, "openspec/changes/admin-charges/proposal.md", "## Why\n\nAdmins see fees.\n\n"+
		"## Depends on\n\nThe pricing rules must land first.\n\n- pricing\n- `billing`\n- vanished\n"+
		"* admin-charges\n- two words\n\n## Impact\n\n- vanished2\n")
	parsed := parseLinked(t, root, changeScope("admin-charges"))
	if got := dependencySummary(parsed.changes.dependencies("admin-charges", false, nil)); got !=
		"charges::"+feeScreenID+">"+feeKindsID+" pricing:declared:" {
		t.Fatalf("dependsOn = %s", got)
	}
	unknown := diagnosticsWithCode(parsed.Diagnostics, "CHANGE_DEPENDENCY_UNKNOWN")
	if len(unknown) != 2 || unknown[0].Severity != "warning" ||
		unknown[0].Source.Path != "openspec/changes/admin-charges/proposal.md" || unknown[0].Source.Line != 11 ||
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
	root := crossChangeFixture(t, "Relies on: "+feeKindsID)
	writeFixture(t, root, feeKindsDelta, deltaLinkSpec("ADDED", linkRequirement(feeKindsTitle, feeKindsID,
		"keep one list of fee kinds", "Relies on: "+feeScreenID)))
	writeFixture(t, root, "openspec/changes/pricing/specs/domain/pricing/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Price a fee", "req.domainpricing.333333333333", "price a fee", "Relies on: "+feeKindsID)))
	for _, change := range []string{"admin-charges", "charges"} {
		parsed := parseLinked(t, root, changeScope(change))
		cycles := diagnosticsWithCode(parsed.Diagnostics, "CHANGE_DEPENDENCY_CYCLE")
		if len(cycles) != 1 || cycles[0].Severity != "warning" ||
			!strings.Contains(cycles[0].Message, "The changes admin-charges, charges depend on each other") {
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
	const secondID = "req.domainbilling.aaaaaaaaaaac"
	billing := strings.Replace(billingRequirement, "scn.domainbilling.aaaaaaaaaaaf", billingScenario, 1)
	writeFixture(t, root, billingSpecPath, currentLinkSpec("domain/billing", billing,
		linkRequirement("Remind late payers", secondID, "remind late payers")))
	writeFixture(t, root, feeScreenDelta, deltaLinkSpec("ADDED", linkRequirement("Show the fees of a property",
		feeScreenID, "show the fees of a property", "Relies on: "+billingID, "Relies on: "+secondID)))
	modifyBilling(t, root, "reprice", "charge rent on the fifth day of the month")
	delta := readTestFile(t, root, "openspec/changes/reprice/specs/domain/billing/spec.md")
	writeFixture(t, root, "openspec/changes/reprice/specs/domain/billing/spec.md", delta+
		"\n## REMOVED Requirements\n\n### Requirement: Remind late payers\n**Reason**: Reminders move to the bank."+
		"\n**Migration**: None.\n")
	parsed := parseLinked(t, root, changeScope("reprice"))
	upstream := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_UPSTREAM_CHANGED")
	removed := diagnosticsWithCode(parsed.Diagnostics, "SPEC_LINK_REMOVED_ELSEWHERE")
	if len(upstream) != 1 || !strings.Contains(upstream[0].Message, "of the active change admin-charges") ||
		upstream[0].detail != `relied on by `+feeScreenID+` "Show the fees of a property" (apps/admin/fees, change `+
			`admin-charges)` || len(removed) != 1 || removed[0].Severity != "warning" ||
		*removed[0].IdentityID != secondID || !strings.Contains(removed[0].Message, "SPEC_LINK_UNKNOWN") {
		t.Fatalf("upstream = %#v, removed = %#v", upstream, removed)
	}
	if impact := parsed.links.impact[billingID]; len(impact) != 1 || impact[0].Scope != "admin-charges" {
		t.Fatalf("impact = %#v", impact)
	}
	index := reportIndex{behaviors: map[string]behavior{billingID: {title: billingTitle}, secondID: {
		title: "Remind late payers",
	}}}
	var out strings.Builder
	renderGroups(&out, "Warnings", "warning", problemGroups(index, append(upstream, removed...), "--change reprice"),
		reportStyle{})
	for _, want := range []string{
		billingID + "  " + billingTitle, secondID + "  Remind late payers",
		"      relied on by " + feeScreenID + ` "Show the fees of a property" (apps/admin/fees, change admin-charges)`,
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
	root := crossChangeFixture(t, "Relies on: "+feeKindsID)
	writeFixture(t, root, "openspec/changes/admin-charges/proposal.md", "## Why\n\nAdmins see fees.\n\n"+
		"## Depends on\n\n- charges\n")
	linkedPlan(t, root, "charges", "scn.domainchargesfeekinds.11111111111f")
	linkedPlan(t, root, "admin-charges", "scn.appsadminfees.22222222222f")
	review := func(change string) ReviewSnapshotV1 {
		snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
			Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: change},
		})
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	before := review("charges")
	dependent, err := loadIndex(root, []verificationScope{changeScope("admin-charges")})
	if err != nil {
		t.Fatal(err)
	}
	upstream, err := loadIndex(root, []verificationScope{changeScope("charges")})
	if err != nil {
		t.Fatal(err)
	}
	link := dependent.Requirements[0].ReliesOn[0]
	if link.Status != "linked" || link.Scope != "charges" || link.Capability != "domain/charges/fee-kinds" {
		t.Fatalf("reliesOn = %#v", link)
	}
	if reverse := upstream.Requirements[0].ReliedOnBy; len(reverse) != 1 || reverse[0].Scope != "admin-charges" ||
		reverse[0].ID != feeScreenID || reverse[0].Capability != "apps/admin/fees" {
		t.Fatalf("reliedOnBy = %#v", reverse)
	}
	stages := mustProject(t, root, ProjectRequest{Outline: true})
	want := []ChangeDependency{{
		ChangeID: "charges", Stage: projectStage(t, stages, "charges"), Declared: true,
		Links: []ChangeDependencyLink{{Requirement: feeScreenID, ReliesOn: feeKindsID}},
	}}
	relying, upstreamReview := review("admin-charges"), review("charges")
	if mustJSON(t, relying.DependsOn) != mustJSON(t, want) || relying.DependedOnBy != nil {
		t.Fatalf("dependsOn = %s", mustJSON(t, relying.DependsOn))
	}
	want[0].ChangeID, want[0].Stage = "admin-charges", projectStage(t, stages, "admin-charges")
	if mustJSON(t, upstreamReview.DependedOnBy) != mustJSON(t, want) || upstreamReview.DependsOn != nil ||
		upstreamReview.Plan.Requirements[0].ReliedOnBy[0].Scope != "admin-charges" {
		t.Fatalf("dependedOnBy = %s", mustJSON(t, upstreamReview.DependedOnBy))
	}
	if err := os.RemoveAll(filepath.Join(root, "openspec", "changes", "admin-charges")); err != nil {
		t.Fatal(err)
	}
	if alone := review("charges"); alone.Digest != upstreamReview.Digest || alone.DependedOnBy != nil {
		t.Fatal("a dependent change must not change the upstream change's review digest")
	}
	if before.Digest != upstreamReview.Digest {
		t.Fatal("the digest must not depend on the review order")
	}
}

func TestDependenciesOfAReviewReportStageFailuresAndListDependentsOnce(t *testing.T) {
	root := crossChangeFixture(t, "Relies on: "+feeKindsID)
	both, err := loadIndex(root, []verificationScope{changeScope("admin-charges"), changeScope("charges")})
	if err != nil {
		t.Fatal(err)
	}
	for _, requirement := range both.Requirements {
		if requirement.ID == feeKindsID && (len(requirement.ReliedOnBy) != 1 ||
			requirement.ReliedOnBy[0].Scope != "admin-charges") {
			t.Fatalf("reliedOnBy = %#v", requirement.ReliedOnBy)
		}
	}
	original := loadProjectVerifyInput
	t.Cleanup(func() { loadProjectVerifyInput = original })
	loadProjectVerifyInput = func(string, verificationScope, repoFiles) (sharedVerifyInput, error) {
		return sharedVerifyInput{}, errors.New("adapters unavailable")
	}
	request := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "admin-charges"}}
	if _, err := ComposeReviewSnapshot(root, request); err == nil ||
		!strings.Contains(err.Error(), "adapters unavailable") {
		t.Fatalf("review = %v", err)
	}
}
