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

// chargesFixture is a project whose admin screen relies on a specified and
// a planned capability, and an active change that relies on the specified
// one.
func chargesFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/domain/charges/property-charges/spec.md",
		currentLinkSpec("domain/charges/property-charges", linkRequirement("Configure a charge",
			"req.domainchargespropertycharges.111111111111", "configure a charge")))
	writeFixture(t, root, accountingReadme, "# domain/charges/accounting-labels\n\n"+accountingPurpose+"\n")
	writeFixture(t, root, "openspec/specs/apps/admin/properties/charges-and-budgets/spec.md",
		currentLinkSpec("apps/admin/properties/charges-and-budgets", linkRequirement("Show what the property charges",
			"req.appsadminpropertieschargesandbudgets.222222222222", "show what the property charges",
			"Relies on: domain/charges/property-charges", "Relies on: domain/charges/accounting-labels")))
	writeFixture(t, root, "openspec/changes/admin-charges/specs/apps/admin/settings/charge-types/spec.md",
		deltaLinkSpec("ADDED", linkRequirement("List the catalogue", "req.appsadminsettingschargetypes.333333333333",
			"list the catalogue", "Relies on: domain/charges/property-charges", "Relies on: domain/charges/discounts",
			"Relies on: domain/charges/unknown")))
	writeFixture(t, root, "openspec/changes/admin-charges/specs/domain/charges/discounts/spec.md",
		deltaLinkSpec("ADDED", linkRequirement("Give a discount", "req.domainchargesdiscounts.444444444444",
			"give a discount")))
	return root
}

// @verifies scn.projectsnapshot.401a4f9c8ca1.unit
func TestProjectSnapshotLinksCapabilitiesBothWays(t *testing.T) {
	root := chargesFixture(t)
	complete := mustProject(t, root, ProjectRequest{})
	screen, _ := projectItem(t, complete, "req.appsadminpropertieschargesandbudgets.222222222222")
	want := []IndexCapabilityLink{
		{
			Path: "domain/charges/property-charges", Status: "linked", Scope: "specs",
			Purpose: "Describe the domain/charges/property-charges behavior that the rest of the platform builds on.",
		},
		{
			Path: "domain/charges/accounting-labels", Status: "linked", Scope: "specs", Planned: true,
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
	wantCapability := "specs req.appsadminpropertieschargesandbudgets.222222222222 " +
		"apps/admin/properties/charges-and-budgets Show what the property charges\n" +
		"admin-charges req.appsadminsettingschargetypes.333333333333 apps/admin/settings/charge-types " +
		"List the catalogue"
	wantFolder := "specs req.appsadminpropertieschargesandbudgets.222222222222 " +
		"apps/admin/properties/charges-and-budgets Show what the property charges"
	outline := mustProject(t, root, ProjectRequest{Outline: true})
	for _, snapshot := range []ProjectSnapshotV1{complete, outline} {
		capability := projectCapability(t, snapshot, "domain/charges/property-charges")
		folder := projectFolder(t, snapshot, "domain/charges/accounting-labels")
		if ends(capability.ReliedOnBy) != wantCapability || ends(folder.ReliedOnBy) != wantFolder {
			t.Fatalf("reliedOnBy:\n%s\n--\n%s", ends(capability.ReliedOnBy), ends(folder.ReliedOnBy))
		}
		if projectCapability(t, snapshot, "apps/admin/properties/charges-and-budgets").ReliedOnBy != nil {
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
