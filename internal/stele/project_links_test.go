package stele

import (
	"strings"
	"testing"
)

// @verifies scn.linkindex.3ebb467f1072.unit
func TestIndexAndReviewListCapabilityLinks(t *testing.T) {
	root := linkedFixture(t)
	writeFixture(t, root, "openspec/specs/domain/loyalty/README.md", "# Loyalty\n\nPoints for every book bought.\n")
	paidID := "req.storefrontcollected.ffffffffffff"
	writeFixture(t, root, "openspec/changes/paid/specs/storefront/collected/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show collected holds", paidID, "show collected holds", "Relies on: domain/holds",
			"Relies on: domain/loyalty", "Relies on: domain/unknown")))
	linkedPlan(t, root, "paid", "scn.storefrontcollected.ffffffffffff")
	want := []IndexCapabilityLink{
		{Path: "domain/holds", Status: "linked", Scope: "specs", Purpose: reservationPurpose},
		{
			Path: "domain/loyalty", Status: "linked", Scope: "specs", Planned: true,
			Purpose: "Points for every book bought.",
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
	writeFixture(t, root, "openspec/specs/domain/loyalty/earning-rules/spec.md",
		currentLinkSpec("domain/loyalty/earning-rules", linkRequirement("Configure a reward",
			"req.domainloyaltyearningrules.111111111111", "configure a reward")))
	writeFixture(t, root, tiersReadme, "# domain/loyalty/tiers\n\n"+tiersPurpose+"\n")
	writeFixture(t, root, "openspec/specs/apps/admin/members/points-and-limits/spec.md",
		currentLinkSpec("apps/admin/members/points-and-limits", linkRequirement("Show the points of a member",
			"req.appsadminmemberspointsandlimits.222222222222", "show the points of a member",
			"Relies on: domain/loyalty/earning-rules", "Relies on: domain/loyalty/tiers")))
	writeFixture(t, root, "openspec/changes/admin-rewards/specs/apps/admin/settings/reward-types/spec.md",
		deltaLinkSpec("ADDED", linkRequirement("List the catalogue", "req.appsadminsettingsrewardtypes.333333333333",
			"list the catalogue", "Relies on: domain/loyalty/earning-rules", "Relies on: domain/loyalty/deals",
			"Relies on: domain/loyalty/unknown")))
	writeFixture(t, root, "openspec/changes/admin-rewards/specs/domain/loyalty/deals/spec.md",
		deltaLinkSpec("ADDED", linkRequirement("Give a discount", "req.domainloyaltydeals.444444444444",
			"give a discount")))
	return root
}

// @verifies scn.projectsnapshot.401a4f9c8ca1.unit
func TestProjectSnapshotLinksCapabilitiesBothWays(t *testing.T) {
	root := feesFixture(t)
	complete := mustProject(t, root, ProjectRequest{})
	screen, _ := projectItem(t, complete, "req.appsadminmemberspointsandlimits.222222222222")
	want := []IndexCapabilityLink{
		{
			Path: "domain/loyalty/earning-rules", Status: "linked", Scope: "specs",
			Purpose: "Describe the domain/loyalty/earning-rules behavior that the rest of the platform builds on.",
		},
		{
			Path: "domain/loyalty/tiers", Status: "linked", Scope: "specs", Planned: true,
			Purpose: tiersPurpose,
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
	wantCapability := "specs req.appsadminmemberspointsandlimits.222222222222 " +
		"apps/admin/members/points-and-limits Show the points of a member\n" +
		"admin-rewards req.appsadminsettingsrewardtypes.333333333333 apps/admin/settings/reward-types " +
		"List the catalogue"
	wantFolder := "specs req.appsadminmemberspointsandlimits.222222222222 " +
		"apps/admin/members/points-and-limits Show the points of a member"
	outline := mustProject(t, root, ProjectRequest{Outline: true})
	for _, snapshot := range []ProjectSnapshotV1{complete, outline} {
		capability := projectCapability(t, snapshot, "domain/loyalty/earning-rules")
		folder := projectFolder(t, snapshot, "domain/loyalty/tiers")
		if ends(capability.ReliedOnBy) != wantCapability || ends(folder.ReliedOnBy) != wantFolder {
			t.Fatalf("reliedOnBy:\n%s\n--\n%s", ends(capability.ReliedOnBy), ends(folder.ReliedOnBy))
		}
		if projectCapability(t, snapshot, "apps/admin/members/points-and-limits").ReliedOnBy != nil {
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
	const priceID = "req.domaindealsofferkinds.111111111112"
	withLinks := func(links bool) string {
		meta := []string{}
		if links {
			meta = []string{"Relies on: " + dealKindsID, "Relies on: " + priceID}
		}
		root := crossChangeFixture(t, meta...)
		writeFixture(t, root, dealKindsDelta, deltaLinkSpec("ADDED", dealKindsRequirement,
			linkRequirement("Price each deal kind", priceID, "price each deal kind")))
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
	links := []ChangeDependencyLink{{dealScreenID, dealKindsID}, {dealScreenID, priceID}}
	for _, snapshot := range []ProjectSnapshotV1{complete, outline} {
		byID := changes(snapshot)
		want := []ChangeDependency{{ChangeID: "deals", Stage: byID["deals"].Stage, Links: links}}
		if mustJSON(t, byID["admin-deals"].DependsOn) != mustJSON(t, want) ||
			byID["admin-deals"].DependedOnBy != nil || byID["deals"].DependsOn != nil {
			t.Fatalf("admin-deals = %s", mustJSON(t, byID["admin-deals"]))
		}
		want[0].ChangeID, want[0].Stage = "admin-deals", byID["admin-deals"].Stage
		if mustJSON(t, byID["deals"].DependedOnBy) != mustJSON(t, want) {
			t.Fatalf("deals = %s", mustJSON(t, byID["deals"]))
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
