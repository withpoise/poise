package stele

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The catalog fixture: one change with the capabilities catalog,
// catalog/search, and checkout, each with one requirement and one scenario
// planned for the targets ios and web.
const (
	catalogConfig = `{"schemaVersion":1,"change":"example","targets":{` +
		`"ios":{"paths":["ios/**"]},"web":{"paths":["web/**"]}}}`
	catalogListScenario   = "scn.catalog.bbbbbbbbbbbb"
	catalogSearchScenario = "scn.catalog.dddddddddddd"
	checkoutPayScenario   = "scn.checkout.bbbbbbbbbbbb"
)

// catalogSpec is a one-requirement specification of a targeted capability.
func catalogSpec(requirementID, requirement, scenarioID, scenario, when string) string {
	return "<!-- stele: spec v1; targets: ios, web -->\n## ADDED Requirements\n\n" +
		"### Requirement: " + requirement + "\nVerification-ID: " + requirementID + "\n\n" +
		"The app SHALL " + strings.ToLower(requirement) + ".\n\n" +
		"#### Scenario: " + scenario + "\nVerification-ID: " + scenarioID + "\n\n" +
		"- **WHEN** " + when + "\n- **THEN** the result is shown\n"
}

// catalogFixture writes the catalog change with every entry pending.
func catalogFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", catalogConfig)
	writeFixture(t, root, "openspec/changes/example/specs/catalog/spec.md", catalogSpec(
		"req.catalog.aaaaaaaaaaaa", "List products", catalogListScenario, "Products are listed", "the catalog opens"))
	writeFixture(t, root, "openspec/changes/example/specs/catalog/search/spec.md", catalogSpec(
		"req.catalog.cccccccccccc", "Search products", catalogSearchScenario, "Matches are found",
		"a term is searched"))
	writeFixture(t, root, "openspec/changes/example/specs/checkout/spec.md", catalogSpec(
		"req.checkout.aaaaaaaaaaaa", "Pay for an order", checkoutPayScenario, "An order is paid", "the order is paid"))
	plan := evidencePlanFile{SchemaVersion: 2, ChangeID: "example", Scenarios: map[string]ScenarioEvidence{}}
	for _, scenario := range []string{catalogListScenario, catalogSearchScenario, checkoutPayScenario} {
		plan.Scenarios[scenario] = ScenarioEvidence{Evidence: []EvidenceEntry{
			targetedEntry(scenario, "ios", "unit"), targetedEntry(scenario, "web", "e2e"),
		}}
	}
	content, err := MarshalDeterministic(plan)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, changePlanPath, string(content))
	return root
}

// approvedIDs lists the entries of the change plan that have an approval.
func approvedIDs(t *testing.T, root string) []string {
	t.Helper()
	ids := make([]string, 0)
	for _, scenario := range readEvidencePlan(t, root, changePlanPath).Scenarios {
		for _, value := range scenario.Evidence {
			if value.Approval != nil {
				ids = append(ids, value.ID)
			}
		}
	}
	slices.Sort(ids)
	return ids
}

// @verifies scn.planapproval.42c1cab7c414.unit
func TestDecisionNarrowsByCapabilityAndTarget(t *testing.T) {
	root := catalogFixture(t)
	stubApprovalEnvironment(t, false, "")
	before := readTestFile(t, root, changePlanPath)
	code, stdout, _ := runApprove(t, root, "--change", "example", "--show", "--capability", "catalog",
		"--target", "ios")
	if code != 0 || !strings.Contains(stdout, "2 entries to decide") ||
		!strings.Contains(stdout, "--capability catalog --target ios --all --expect-digest") {
		t.Fatalf("show = %d:\n%s", code, stdout)
	}
	for name, arguments := range map[string][]string{
		"capability": {"--capability", "payments"},
		"target":     {"--target", "android"},
	} {
		code, stdout, stderr := runApprove(t, root, append([]string{"--change", "example", "--show"}, arguments...)...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, arguments[1]) {
			t.Fatalf("%s: unknown selection = %d, %q, %q", name, code, stdout, stderr)
		}
	}
	if readTestFile(t, root, changePlanPath) != before || fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused selection wrote files")
	}
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--all", "--expect-digest",
		planDigest(t, root), "--capability", "catalog", "--target", "ios")
	if code != 0 || !strings.Contains(stdout, "Review digest now: "+planDigest(t, root)) {
		t.Fatalf("approve = %d, %q, %q", code, stdout, stderr)
	}
	want := []string{catalogListScenario + ".ios.unit", catalogSearchScenario + ".ios.unit"}
	if got := approvedIDs(t, root); !slices.Equal(got, want) {
		t.Fatalf("approved = %v", got)
	}
	if log := readChangeLog(t, root); len(log.Decisions) != 1 || len(log.Decisions[0].Entries) != 2 {
		t.Fatalf("log = %#v", log)
	}
	_, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Capabilities: []string{"payments"},
		Approver: "Jens", Via: "cli", ExpectedDigest: planDigest(t, root),
	})
	if err == nil || !strings.Contains(err.Error(), "payments") {
		t.Fatalf("service with an unknown capability: %v", err)
	}
}

// @verifies scn.planapproval.9ef10d220fb3.unit
func TestGroupedReviewRecordsOneDecision(t *testing.T) {
	root := catalogFixture(t)
	digest := planDigest(t, root)
	// Approve the first group, review the second entry by entry (after one
	// unknown answer), skip the third, and confirm.
	stubApprovalEnvironment(t, true, "a\nx\ne\na\nr\ns\ny\n")
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--group", "requirement")
	if code != 0 {
		t.Fatalf("grouped review = %d, %q, %q", code, stdout, stderr)
	}
	for _, shown := range []string{
		"6 entries to decide: 6 unapproved · 3 unit, 3 e2e in 3 groups\n",
		"\n[1/3] Requirement: Search products (req.catalog.cccccccccccc)\n  2 entries to decide",
		"  ○ " + catalogSearchScenario + ".ios.unit · Matches are found · unit · ios · unapproved\n",
		"\n[2/3] Requirement: List products (req.catalog.aaaaaaaaaaaa)\n",
		"\n[3/3] Requirement: Pay for an order (req.checkout.aaaaaaaaaaaa)\n",
		"Approve all 2, reject all, skip, review each, or stop? [a/r/s/e/q] ",
		"This decision approves 3, rejects 1, and skips 2 entries.\nRecord this decision? [y/N] ",
	} {
		if !strings.Contains(stdout, shown) {
			t.Fatalf("grouped review lacks %q:\n%s", shown, stdout)
		}
	}
	want := []string{
		catalogListScenario + ".ios.unit", catalogSearchScenario + ".ios.unit",
		catalogSearchScenario + ".web.e2e",
	}
	if got := approvedIDs(t, root); !slices.Equal(got, want) {
		t.Fatalf("approved = %v", got)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 1 || log.Decisions[0].Via != "cli" || log.Decisions[0].ReviewDigest != digest {
		t.Fatalf("log = %#v", log)
	}
	outcomes := map[string]string{}
	for _, decided := range log.Decisions[0].Entries {
		outcomes[decided.ID] = decided.Outcome
	}
	if len(outcomes) != 6 || outcomes[catalogListScenario+".web.e2e"] != outcomeRejected ||
		outcomes[checkoutPayScenario+".ios.unit"] != outcomeSkipped ||
		outcomes[checkoutPayScenario+".web.e2e"] != outcomeSkipped ||
		outcomes[catalogSearchScenario+".web.e2e"] != outcomeApproved {
		t.Fatalf("outcomes = %v", outcomes)
	}
	// Rejecting a whole group is one answer.
	stubApprovalEnvironment(t, true, "r\nq\ny\n")
	if code, stdout, _ := runApprove(t, root, "--change", "example", "--group", "level"); code != 0 ||
		!strings.Contains(stdout, "[1/2] Level: unit") || !strings.Contains(stdout, "rejects 1, and skips 0") {
		t.Fatalf("reject group = %d:\n%s", code, stdout)
	}
}

// @verifies scn.planapproval.d3470a14a5de.unit
func TestGroupedReviewWithoutAYesWritesNothing(t *testing.T) {
	root := catalogFixture(t)
	before := readTestFile(t, root, changePlanPath)
	for name, input := range map[string]string{
		"declined":          "a\nq\nn\n",
		"input ends":        "a\n",
		"ends in each":      "a\ne\na\n",
		"ends at the final": "a\nq\n",
		"only skips":        "s\ns\ns\n",
	} {
		stubApprovalEnvironment(t, true, input)
		code, stdout, stderr := runApprove(t, root, "--change", "example", "--group", "capability")
		if code != 0 || !strings.Contains(stdout, "Nothing was approved.") {
			t.Fatalf("%s: grouped review = %d, %q, %q", name, code, stdout, stderr)
		}
		if readTestFile(t, root, changePlanPath) != before || fileExists(filepath.Join(root, changeLogPath)) {
			t.Fatalf("%s: a grouped review without a yes wrote files", name)
		}
	}
}

// @verifies scn.planapproval.26fef4d053f9.unit
func TestGroupOverviewShowsCountsAndStaleChanges(t *testing.T) {
	root := catalogFixture(t)
	stubApprovalEnvironment(t, false, "")
	stale := catalogSearchScenario + ".ios.unit"
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--expect-digest",
		planDigest(t, root), "--evidence", stale); code != 0 {
		t.Fatalf("approve = %d, %q", code, stderr)
	}
	plan := readEvidencePlan(t, root, changePlanPath)
	entries := plan.Scenarios[catalogSearchScenario].Evidence
	entries[0].Rationale = "Search logic, reviewed again."
	plan.Scenarios[catalogSearchScenario] = ScenarioEvidence{Evidence: entries}
	content, err := MarshalDeterministic(plan)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, changePlanPath, string(content))
	before, log := readTestFile(t, root, changePlanPath), readTestFile(t, root, changeLogPath)
	digest := planDigest(t, root)
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--show", "--group", "capability")
	if code != 0 {
		t.Fatalf("overview = %d, %q", code, stderr)
	}
	for _, shown := range []string{
		"Plan approval by capability, change example\n6 entries to decide: 5 unapproved, 1 stale · 3 unit, 3 e2e\n",
		"\nCapability: catalog\n  2 entries to decide: 2 unapproved · 1 unit, 1 e2e\n",
		"\nCapability: catalog/search\n  2 entries to decide: 1 unapproved, 1 stale · 1 unit, 1 e2e\n" +
			"  ~ " + stale + " · Matches are found · unit · ios · stale\n" +
			"      Rationale: Search logic, reviewed again.\n",
		"        Rationale was: Pure logic.\n        Rationale now: Search logic, reviewed again.\n",
		"\nCapability: checkout\n",
		"\nReview digest: " + digest + "\n",
		"Approve exactly these entries: stele approve --change example --all --expect-digest " + digest + "\n",
	} {
		if !strings.Contains(stdout, shown) {
			t.Fatalf("overview lacks %q:\n%s", shown, stdout)
		}
	}
	if strings.Contains(stdout, catalogListScenario+".ios.unit") {
		t.Fatalf("the overview lists a pending entry that did not change:\n%s", stdout)
	}
	if readTestFile(t, root, changePlanPath) != before || readTestFile(t, root, changeLogPath) != log {
		t.Fatal("the overview wrote files")
	}
}

func TestGroupedReviewOptionsAndEdges(t *testing.T) {
	root := catalogFixture(t)
	stubApprovalEnvironment(t, false, "")
	for name, arguments := range map[string][]string{
		"unknown key":     {"--group", "owner"},
		"with all":        {"--group", "level", "--all"},
		"with yes":        {"--group", "level", "--yes"},
		"with chat":       {"--group", "level", "--confirmed-in-chat"},
		"with digest":     {"--group", "level", "--expect-digest", "sha256:x"},
		"with skip":       {"--group", "level", "--skip", catalogListScenario + ".ios.unit"},
		"without a pty":   {"--group", "level"},
		"unknown capable": {"--group", "level", "--show", "--capability", "payments"},
	} {
		code, stdout, stderr := runApprove(t, root, append([]string{"--change", "example"}, arguments...)...)
		if code != 2 || stdout != "" || stderr == "" {
			t.Fatalf("%s: = %d, %q, %q", name, code, stdout, stderr)
		}
	}
	// Groups by target and scenario follow their orders.
	code, stdout, _ := runApprove(t, root, "--change", "example", "--show", "--group", "target")
	if code != 0 || strings.Index(stdout, "Target: ios") > strings.Index(stdout, "Target: web") {
		t.Fatalf("target overview = %d:\n%s", code, stdout)
	}
	code, stdout, _ = runApprove(t, root, "--change", "example", "--show", "--group", "scenario")
	if code != 0 || !strings.Contains(stdout, "Scenario: Matches are found ("+catalogSearchScenario+")") {
		t.Fatalf("scenario overview = %d:\n%s", code, stdout)
	}
	// Nothing left to decide.
	if code, _, _ := runApprove(t, root, "--change", "example", "--all", "--yes"); code != 0 {
		t.Fatal("approve all failed")
	}
	if code, stdout, _ := runApprove(t, root, "--change", "example", "--show", "--group", "level"); code != 0 ||
		!strings.Contains(stdout, "No pending or stale evidence entries to decide in change example.") {
		t.Fatalf("empty overview = %d:\n%s", code, stdout)
	}
	stubApprovalEnvironment(t, true, "")
	if code, stdout, _ := runApprove(t, root, "--change", "example", "--group", "level"); code != 0 ||
		!strings.Contains(stdout, "Nothing was approved.") {
		t.Fatalf("empty grouped review = %d:\n%s", code, stdout)
	}
}

func TestApprovalGroupsPutUntargetedEntriesLast(t *testing.T) {
	document := &planDocument{file: evidencePlanFile{Scenarios: map[string]ScenarioEvidence{
		"scn.a": {Evidence: []EvidenceEntry{{ID: "scn.a.unit", Level: "unit"}, {ID: "scn.a.web.unit", Target: "web"}}},
	}}}
	scenario := Scenario{ID: "scn.a", Title: "A"}
	view := decisionView{
		loaded: approvalDocuments{
			order: []string{"req.a"}, requirements: map[string]Requirement{"req.a": {
				ID:        "req.a",
				Scenarios: []Scenario{scenario},
			}},
			requirementOf: map[string]string{"scn.a": "req.a"}, capabilityOf: map[string]string{"scn.a": "a"},
		},
		candidates: []pendingEntry{
			{document: document, scenario: scenario, index: 0, state: "unapproved"},
			{document: document, scenario: scenario, index: 1, state: "unapproved"},
		},
	}
	groups := approvalGroups(view, "target")
	if len(groups) != 2 || groups[0].title != "Target: web" || groups[1].title != "Target: (none)" {
		t.Fatalf("groups = %#v", groups)
	}
}

func TestPerEntryReviewNamesTheGroupedReviewForLargePlans(t *testing.T) {
	root := fixtureRoot(t)
	var spec strings.Builder
	spec.WriteString("<!-- stele: spec v1 -->\n## ADDED Requirements\n\n### Requirement: Many\n" +
		"Verification-ID: req.demo.aaaaaaaaaaaa\n\nThe system SHALL do many things.\n")
	plan := evidencePlanFile{SchemaVersion: 2, ChangeID: "example", Scenarios: map[string]ScenarioEvidence{}}
	for index := range groupedReviewHint + 1 {
		id := fmt.Sprintf("scn.demo.%012x", index+1)
		fmt.Fprintf(&spec, "\n#### Scenario: Thing %d\nVerification-ID: %s\n\n- **WHEN** thing %d\n- **THEN** done\n",
			index, id, index)
		plan.Scenarios[id] = ScenarioEvidence{Evidence: []EvidenceEntry{entry(id, "unit", "Pure logic.")}}
	}
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", spec.String())
	content, err := MarshalDeterministic(plan)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, changePlanPath, string(content))
	stubApprovalEnvironment(t, true, "")
	code, stdout, _ := runApprove(t, root, "--change", "example")
	if code != 0 || !strings.HasPrefix(stdout,
		"21 entries: `stele approve --change example --group requirement` decides them a group at a time.\n") {
		t.Fatalf("per-entry review = %d:\n%s", code, stdout)
	}
}
