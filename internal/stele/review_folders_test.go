package stele

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// folderFixture is a project whose change `charges` specifies two
// capabilities below domain/charges and one beside it, and whose current
// specifications hold domain/charges/fee-kinds and catalog.
func folderFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	for capability, id := range map[string]string{
		"domain/charges/fee-kinds": "req.domainchargesfeekinds.111111111111",
		"catalog":                  "req.catalog.222222222222",
	} {
		writeFixture(t, root, "openspec/specs/"+capability+"/spec.md", currentLinkSpec(capability,
			linkRequirement("Describe "+capability, id, "describe "+capability)))
	}
	for capability, id := range map[string]string{
		"domain/charges/fee-kinds": "req.domainchargesfeekinds.333333333333",
		"domain/charges/discounts": "req.domainchargesdiscounts.444444444444",
		"domain/charges-archive":   "req.domainchargesarchive.555555555555",
	} {
		writeFixture(t, root, "openspec/changes/charges/specs/"+capability+"/spec.md", deltaLinkSpec("ADDED",
			linkRequirement("Plan "+capability, id, "plan "+capability)))
	}
	return root
}

// specificationPaths lists the specifications of a review snapshot.
func specificationPaths(snapshot ReviewSnapshotV1) []string {
	paths := make([]string, 0)
	if snapshot.Implementation != nil {
		for _, specification := range snapshot.Implementation.Specifications {
			paths = append(paths, specification.Path)
		}
	}
	if snapshot.Plan != nil {
		for _, requirement := range snapshot.Plan.Requirements {
			paths = append(paths, requirement.Source.Path)
		}
	}
	return paths
}

// @verifies scn.reviewservice.67c561e94e26.unit
func TestReviewAFolderOfAChangeAndOfTheCurrentSpecifications(t *testing.T) {
	root := folderFixture(t)
	code, stdout, stderr := runCommand(t, "review", "--root", root, "--change", "charges", "--path",
		"domain/charges", "--json")
	var change ReviewSnapshotV1
	if code != 0 || json.Unmarshal([]byte(stdout), &change) != nil {
		t.Fatalf("review = %d, %s, %s", code, stdout, stderr)
	}
	if got := strings.Join(specificationPaths(change), " "); got !=
		"openspec/changes/charges/specs/domain/charges/discounts/spec.md "+
			"openspec/changes/charges/specs/domain/charges/fee-kinds/spec.md" ||
		change.Selection.Path != "domain/charges" {
		t.Fatalf("change folder = %s, selection %#v", got, change.Selection)
	}
	plan, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "charges"},
		Selection: ReviewSelection{Path: "domain/charges/"},
	})
	if err != nil || len(plan.Plan.Scenarios) != 2 || plan.Selection.Path != "domain/charges" {
		t.Fatalf("plan folder = %v, %#v", err, plan.Selection)
	}
	specs, err := ComposeReviewSnapshot(root, ReviewRequest{
		Scope: ReviewScope{Kind: "specs", ID: "specs"}, Selection: ReviewSelection{Path: "domain/charges"},
	})
	if err != nil || strings.Join(specificationPaths(specs), " ") != "openspec/specs/domain/charges/fee-kinds/spec.md" {
		t.Fatalf("specs folder = %v, %v", err, specificationPaths(specs))
	}
	exact, err := ComposeReviewSnapshot(root, ReviewRequest{
		Scope:     ReviewScope{Kind: "change", ID: "charges"},
		Selection: ReviewSelection{Path: "openspec/changes/charges/specs/domain/charges-archive/spec.md"},
	})
	if err != nil || len(specificationPaths(exact)) != 1 {
		t.Fatalf("an exact file path must keep its meaning: %v, %v", err, specificationPaths(exact))
	}
}

// @verifies scn.reviewservice.67c561e94e26.unit.2
func TestTheHostServesAFolderAsTheCommandLineDoes(t *testing.T) {
	root := folderFixture(t)
	_, page := diskWorkspaceHost(t, root)
	_, cli, _ := runCommand(t, "review", "--root", root, "--change", "charges", "--path", "domain/charges", "--json")
	var want ReviewSnapshotV1
	if err := json.Unmarshal([]byte(cli), &want); err != nil {
		t.Fatal(err)
	}
	status, body := hostGet(t, page, "api/snapshot?change=charges&phase=implementation&path=domain/charges/")
	var served ReviewSnapshotV1
	if status != http.StatusOK || json.Unmarshal(body, &served) != nil || served.Digest != want.Digest ||
		mustJSON(t, served.Implementation) != mustJSON(t, want.Implementation) ||
		served.Selection.Path != "domain/charges" {
		t.Fatalf("host = %d %s", status, body)
	}
	status, body = hostGet(t, page, "api/snapshot?specs=1&phase=implementation&path=domain/charges")
	var specs ReviewSnapshotV1
	if status != http.StatusOK || json.Unmarshal(body, &specs) != nil ||
		strings.Join(specificationPaths(specs), " ") != "openspec/specs/domain/charges/fee-kinds/spec.md" {
		t.Fatalf("host specs = %d %s", status, body)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.validateSelection(ReviewSelection{Path: "domain/charges"}); err != nil {
		t.Fatalf("MCP refused a folder: %v", err)
	}
}

// @verifies scn.reviewservice.a9588959296c.unit
func TestAFolderThatSelectsNothingIsRejected(t *testing.T) {
	root := folderFixture(t)
	for _, arguments := range [][]string{
		{"--path", "domain/billing"},
		{"--path", "domain/charges", "--requirement", "req.domainchargesarchive.555555555555"},
	} {
		code, stdout, stderr := runCommand(t, append([]string{
			"review", "--root", root, "--change", "charges",
			"--json",
		}, arguments...)...)
		if code == 0 || stdout != "" || !strings.Contains(stderr, "review") {
			t.Fatalf("%v = %d, %q, %q", arguments, code, stdout, stderr)
		}
	}
	if reviewPathCovers("domain/charges", "openspec/changes/charges/specs/domain/charges-archive/spec.md") {
		t.Fatal("a folder must match on segment boundaries")
	}
}
