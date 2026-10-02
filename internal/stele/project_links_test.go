package stele

import (
	"strings"
	"testing"
)

// @verifies scn.linkindex.3ebb467f1072.unit
func TestIndexAndReviewListCapabilityLinks(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/specs/domain/loyalty/README.md", "# Loyalty\n\nPoints for every rent paid.\n")
	paidID := "req.communitypaid.ffffffffffff"
	writeFixture(t, root, "openspec/changes/paid/specs/community/paid/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show paid rents", paidID, "show paid rents", "Relies on: domain/billing",
			"Relies on: domain/loyalty", "Relies on: domain/unknown")))
	linkedPlan(t, root, "paid", "scn.communitypaid.ffffffffffff")
	want := []IndexCapabilityLink{
		{Path: "domain/billing", Status: "linked", Scope: "specs", Purpose: billingPurpose},
		{
			Path: "domain/loyalty", Status: "linked", Scope: "specs", Planned: true,
			Purpose: "Points for every rent paid.",
		},
		{Path: "domain/unknown", Status: "unknown"},
	}
	index, err := loadIndex(root, []verificationScope{changeScope("paid"), specsScope()})
	if err != nil {
		t.Fatal(err)
	}
	for _, requirement := range index.Requirements {
		switch {
		case requirement.ID == paidID:
			if mustJSON(t, requirement.ReliesOnCapabilities) != mustJSON(t, want) || requirement.ReliesOn != nil {
				t.Fatalf("paid links = %s, %#v", mustJSON(t, requirement.ReliesOnCapabilities), requirement.ReliesOn)
			}
		case requirement.ReliesOnCapabilities != nil:
			t.Fatalf("%s has capability links %#v", requirement.ID, requirement.ReliesOnCapabilities)
		}
	}
	plan, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "paid"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Plan.Requirements[0].ReliesOnCapabilities; mustJSON(t, got) != mustJSON(t, want) {
		t.Fatalf("plan review links = %s", mustJSON(t, got))
	}
	implementation, err := ComposeReviewSnapshot(root, ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "paid"}})
	if err != nil {
		t.Fatal(err)
	}
	got := implementation.Implementation.Specifications[0].Requirements[0].ReliesOnCapabilities
	if mustJSON(t, got) != mustJSON(t, want) {
		t.Fatalf("implementation review links = %s", mustJSON(t, got))
	}
	encoded := mustJSON(t, implementation)
	if strings.Count(encoded, "reliesOnCapabilities") != 1 {
		t.Fatalf("only the relying requirement carries capability links: %s", encoded)
	}
}

// feesFixture is a project whose admin screen relies on a specified and
// a planned capability, and an active change that relies on the specified
// one.
func feesFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/domain/fees/recurring-fees/spec.md",
		currentLinkSpec("domain/fees/recurring-fees", linkRequirement("Configure a fee",
			"req.domainfeesrecurringfees.111111111111", "configure a fee")))
	writeFixture(t, root, accountingReadme, "# domain/fees/ledger-codes\n\n"+accountingPurpose+"\n")
	writeFixture(t, root, "openspec/specs/apps/admin/accounts/fees-and-budgets/spec.md",
		currentLinkSpec("apps/admin/accounts/fees-and-budgets", linkRequirement("Show the fees of an account",
			"req.appsadminaccountsfeesandbudgets.222222222222", "show the fees of an account",
			"Relies on: domain/fees/recurring-fees", "Relies on: domain/fees/ledger-codes")))
	writeFixture(t, root, "openspec/changes/admin-fees/specs/apps/admin/settings/fee-types/spec.md",
		deltaLinkSpec("ADDED", linkRequirement("List the catalogue", "req.appsadminsettingsfeetypes.333333333333",
			"list the catalogue", "Relies on: domain/fees/recurring-fees", "Relies on: domain/fees/discounts",
			"Relies on: domain/fees/unknown")))
	writeFixture(t, root, "openspec/changes/admin-fees/specs/domain/fees/discounts/spec.md",
		deltaLinkSpec("ADDED", linkRequirement("Give a discount", "req.domainfeesdiscounts.444444444444",
			"give a discount")))
	return root
}

// @verifies scn.projectsnapshot.401a4f9c8ca1.unit
func TestProjectSnapshotLinksCapabilitiesBothWays(t *testing.T) {
	root := feesFixture(t)
	complete := mustProject(t, root, ProjectRequest{})
	screen, _ := projectItem(t, complete, "req.appsadminaccountsfeesandbudgets.222222222222")
	want := []IndexCapabilityLink{
		{
			Path: "domain/fees/recurring-fees", Status: "linked", Scope: "specs",
			Purpose: "Describe the domain/fees/recurring-fees behavior that the rest of the platform builds on.",
		},
		{
			Path: "domain/fees/ledger-codes", Status: "linked", Scope: "specs", Planned: true,
			Purpose: accountingPurpose,
		},
	}
	if mustJSON(t, screen.ReliesOnCapabilities) != mustJSON(t, want) || screen.ReliesOn != nil ||
		screen.ReliedOnBy != nil {
		t.Fatalf("screen links = %s", mustJSON(t, screen.ReliesOnCapabilities))
	}
	ends := func(list []IndexSpecLinkEnd) string {
		parts := make([]string, 0, len(list))
		for _, end := range list {
			parts = append(parts, end.Scope+" "+end.ID+" "+end.Capability+" "+end.Title)
		}
		return strings.Join(parts, "\n")
	}
	wantCapability := "specs req.appsadminaccountsfeesandbudgets.222222222222 " +
		"apps/admin/accounts/fees-and-budgets Show the fees of an account\n" +
		"admin-fees req.appsadminsettingsfeetypes.333333333333 apps/admin/settings/fee-types " +
		"List the catalogue"
	wantFolder := "specs req.appsadminaccountsfeesandbudgets.222222222222 " +
		"apps/admin/accounts/fees-and-budgets Show the fees of an account"
	outline := mustProject(t, root, ProjectRequest{Outline: true})
	for _, snapshot := range []ProjectSnapshotV1{complete, outline} {
		capability := projectCapability(t, snapshot, "domain/fees/recurring-fees")
		folder := projectFolder(t, snapshot, "domain/fees/ledger-codes")
		if ends(capability.ReliedOnBy) != wantCapability || ends(folder.ReliedOnBy) != wantFolder {
			t.Fatalf("reliedOnBy:\n%s\n--\n%s", ends(capability.ReliedOnBy), ends(folder.ReliedOnBy))
		}
		if projectCapability(t, snapshot, "apps/admin/accounts/fees-and-budgets").ReliedOnBy != nil {
			t.Fatal("a capability nothing relies on must have no reliedOnBy")
		}
	}
	if outline.Digest != complete.Digest {
		t.Fatal("the outline must carry the digest of the complete snapshot")
	}
	plain := mustProject(t, bookFixture(t), ProjectRequest{})
	if encoded := mustJSON(t, plain); strings.Contains(encoded, "reliedOnBy") ||
		strings.Contains(encoded, "reliesOnCapabilities") {
		t.Fatalf("a project without capability links gained fields: %s", encoded)
	}
}

// @verifies scn.projectsnapshot.55679897ec14.unit
func TestProjectSnapshotShowsWhichChangeWaitsForWhich(t *testing.T) {
	const priceID = "req.domainchargesfeekinds.111111111112"
	withLinks := func(links bool) string {
		meta := []string{}
		if links {
			meta = []string{"Relies on: " + feeKindsID, "Relies on: " + priceID}
		}
		root := crossChangeFixture(t, meta...)
		writeFixture(t, root, feeKindsDelta, deltaLinkSpec("ADDED", feeKindsRequirement,
			linkRequirement("Price each fee kind", priceID, "price each fee kind")))
		return root
	}
	linked := withLinks(true)
	complete := mustProject(t, linked, ProjectRequest{})
	outline := mustProject(t, linked, ProjectRequest{Outline: true})
	plain := mustProject(t, withLinks(false), ProjectRequest{})
	changes := func(snapshot ProjectSnapshotV1) map[string]ProjectChange {
		found := map[string]ProjectChange{}
		for _, change := range snapshot.Changes {
			found[change.ID] = change
		}
		return found
	}
	links := []ChangeDependencyLink{{feeScreenID, feeKindsID}, {feeScreenID, priceID}}
	for _, snapshot := range []ProjectSnapshotV1{complete, outline} {
		byID := changes(snapshot)
		want := []ChangeDependency{{ChangeID: "charges", Stage: byID["charges"].Stage, Links: links}}
		if mustJSON(t, byID["admin-charges"].DependsOn) != mustJSON(t, want) ||
			byID["admin-charges"].DependedOnBy != nil || byID["charges"].DependsOn != nil {
			t.Fatalf("admin-charges = %s", mustJSON(t, byID["admin-charges"]))
		}
		want[0].ChangeID, want[0].Stage = "admin-charges", byID["admin-charges"].Stage
		if mustJSON(t, byID["charges"].DependedOnBy) != mustJSON(t, want) {
			t.Fatalf("charges = %s", mustJSON(t, byID["charges"]))
		}
		for id, change := range changes(plain) {
			if byID[id].Stage != change.Stage || mustJSON(t, byID[id].BlockedBy) != mustJSON(t, change.BlockedBy) {
				t.Fatalf("%s: a dependency changed the stage: %#v", id, byID[id])
			}
		}
	}
	if outline.Digest != complete.Digest || plain.Changes[0].DependsOn != nil {
		t.Fatal("the outline must carry the complete digest, and a project without links no dependencies")
	}
}
