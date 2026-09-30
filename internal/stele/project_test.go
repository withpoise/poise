package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// projectSpecText is a specification with one requirement and one scenario,
// written as a current specification or as a change's delta.
func projectSpecText(capability, requirement, scenario string, current bool) string {
	header := "<!-- stele: spec v1 -->\n## ADDED Requirements\n\n"
	if current {
		header = "<!-- stele: spec v1 -->\n# " + capability + " Specification\n\n## Purpose\n\n" +
			"Describe how " + capability + " behaves.\n\n## Requirements\n\n"
	}
	return header + "### Requirement: " + capability + " works\nVerification-ID: " + requirement + "\n\n" +
		"The system SHALL make " + capability + " work.\n\n#### Scenario: " + capability + " is used\n" +
		"Verification-ID: " + scenario + "\n\n- **WHEN** " + capability + " is used\n- **THEN** it works\n"
}

// projectIDs are the requirement and scenario IDs of a named fixture item.
func projectIDs(name string) (string, string) {
	requirement, scenario := sha256.Sum256([]byte("req"+name)), sha256.Sum256([]byte("scn"+name))
	return "req." + name + "." + hex.EncodeToString(requirement[:])[:12],
		"scn." + name + "." + hex.EncodeToString(scenario[:])[:12]
}

// writeProjectPlan writes a version 2 plan with one unapproved unit entry for
// every scenario.
func writeProjectPlan(t *testing.T, root, path, changeID string, scenarios ...string) {
	t.Helper()
	file := evidencePlanFile{SchemaVersion: 2, ChangeID: changeID, Scenarios: map[string]ScenarioEvidence{}}
	for _, scenario := range scenarios {
		file.Scenarios[scenario] = ScenarioEvidence{Evidence: []EvidenceEntry{entry(scenario, "unit", "Pure logic.")}}
	}
	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, path, string(content)+"\n")
}

// approveProjectChange approves every entry of a change's plan for the
// scenarios' current text, as `stele approve` records it.
func approveProjectChange(t *testing.T, root, changeID string) {
	t.Helper()
	parsed, err := ParseSpecs(root, changeID)
	if err != nil {
		t.Fatal(err)
	}
	path := "openspec/changes/" + changeID + "/linkage-plan.json"
	file := readEvidencePlan(t, root, path)
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			planned := file.Scenarios[scenario.ID]
			for position := range planned.Evidence {
				planned.Evidence[position].Approval = &EvidenceApproval{
					Approver: "Reviewer", Date: "2026-09-30", Via: "cli",
					Digest: evidenceDigest(scenario, planned.Evidence[position]),
				}
			}
		}
	}
	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, path, string(content)+"\n")
}

// writeProjectChange writes a change with one requirement and scenario, its
// plan, its tasks, and, when anchored, its implementation and test.
func writeProjectChange(t *testing.T, root, id string, done, total int, anchored bool) (string, string) {
	t.Helper()
	requirement, scenario := projectIDs(id)
	writeFixture(t, root, "openspec/changes/"+id+"/specs/"+id+"/spec.md",
		projectSpecText(id, requirement, scenario, false))
	writeProjectPlan(t, root, "openspec/changes/"+id+"/linkage-plan.json", id, scenario)
	tasks := "## 1. Work\n\n"
	for task := range total {
		tasks += fmt.Sprintf("- [%s] 1.%d Do part %d\n", choose(task < done, "x", " "), task+1, task+1)
	}
	writeFixture(t, root, "openspec/changes/"+id+"/tasks.md", tasks)
	if anchored {
		writeFixture(t, root, "src/"+id+".ts", "// @implements "+requirement+"\nexport function "+id+
			"() { return 1; }\n")
		writeEvidenceTest(t, root, "tests/"+id+".test.ts", scenario+".unit", id+" works")
	}
	return requirement, scenario
}

// writeProjectRuns stores one run of the given tests and scenario outcomes
// at the current inputs; a test named in stale ran on earlier inputs.
func writeProjectRuns(t *testing.T, root string, runs map[string]string, scenarios map[string]string,
	stale ...string,
) {
	t.Helper()
	inputDigest, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	evidence := Evidence{
		SchemaVersion: evidenceSchemaVersion, InputDigest: inputDigest, TestedRevision: "r1",
		Executions: []TestExecution{}, Scenarios: []ScenarioOutcome{},
	}
	for _, key := range sortedKeys(runs) {
		path, selector, _ := strings.Cut(key, "#")
		execution := storedRun(path, selector, runs[key], inputDigest)
		// Every fixture test proves the scenario named like its file.
		name, _, _ := strings.Cut(filepath.Base(path), ".")
		_, scenario := projectIDs(name)
		execution.ScenarioIDs = []string{scenario}
		if contains(stale, key) {
			execution.InputDigest = strings.Repeat("0", 64)
		}
		evidence.Executions = append(evidence.Executions, execution)
	}
	for _, id := range sortedKeys(scenarios) {
		evidence.Scenarios = append(evidence.Scenarios, ScenarioOutcome{ID: id, Outcome: scenarios[id]})
	}
	evidence = recordedNow(t, root, evidence)
	if err := writeJSON(filepath.Join(root, defaultEvidencePath), evidence); err != nil {
		t.Fatal(err)
	}
}

// bookFixture has two current capabilities, alpha with an ordered flow and a
// scenario proved by passing unit evidence and stale e2e evidence, and beta
// without evidence, and one active change, grow, that modifies alpha.
func bookFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "package.json", "{\"type\":\"module\"}\n")
	alphaReq, alphaScn := projectIDs("alpha")
	betaReq, betaScn := projectIDs("beta")
	writeFixture(t, root, "openspec/specs/alpha/spec.md", projectSpecText("alpha", alphaReq, alphaScn, true))
	writeFixture(t, root, "openspec/specs/beta/spec.md", projectSpecText("beta", betaReq, betaScn, true))
	writeFixture(t, root, "src/alpha.mts", "// @implements "+alphaReq+".1 Validate the input\n"+
		"export function validate() { return 1; }\n\n// @implements "+alphaReq+".2 Store it\n"+
		"export function store() { return 2; }\n")
	writeFixture(t, root, "src/beta.mts", "// @implements "+betaReq+"\nexport function beta() { return 1; }\n")
	writeEvidenceTest(t, root, "tests/alpha.test.mts", alphaScn+".unit", "alpha works")
	writeEvidenceTest(t, root, "tests/e2e/alpha.test.mts", alphaScn+".e2e", "alpha works end to end")
	parsed, err := parseScopeSpecs(root, verificationScope{currentSpecs: true})
	if err != nil {
		t.Fatal(err)
	}
	scenario := parsed.Requirements[0].Scenarios[0]
	file := evidencePlanFile{SchemaVersion: 2, ChangeID: "alpha", Scenarios: map[string]ScenarioEvidence{}}
	entries := []EvidenceEntry{entry(alphaScn, "unit", "Pure logic."), entry(alphaScn, "e2e", "The journey.")}
	for position := range entries {
		entries[position].Approval = &EvidenceApproval{
			Approver: "Reviewer", Date: "2026-09-30", Digest: evidenceDigest(scenario, entries[position]), Via: "cli",
		}
	}
	file.Scenarios[alphaScn] = ScenarioEvidence{Evidence: entries}
	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "openspec/changes/archive/2026-09-01-alpha/linkage-plan.json", string(content)+"\n")
	growReq, growScn := projectIDs("grow")
	writeFixture(t, root, "openspec/changes/grow/specs/alpha/spec.md", projectSpecText("grow", growReq, growScn, false))
	writeProjectPlan(t, root, "openspec/changes/grow/linkage-plan.json", "grow", growScn)
	writeProjectRuns(t, root, map[string]string{
		"tests/alpha.test.mts#alpha works": "passed", "tests/e2e/alpha.test.mts#alpha works end to end": "passed",
	}, map[string]string{alphaScn: "passed"}, "tests/e2e/alpha.test.mts#alpha works end to end")
	return root
}

func mustProject(t *testing.T, root string, request ProjectRequest) ProjectSnapshotV1 {
	t.Helper()
	snapshot, err := ComposeProjectSnapshot(root, request)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func projectCapability(t *testing.T, snapshot ProjectSnapshotV1, id string) ProjectCapability {
	t.Helper()
	for _, capability := range snapshot.Capabilities {
		if capability.ID == id {
			return capability
		}
	}
	t.Fatalf("capability %s is missing: %#v", id, snapshot.Capabilities)
	return ProjectCapability{}
}

func projectChange(t *testing.T, snapshot ProjectSnapshotV1, id string) ProjectChange {
	t.Helper()
	for _, change := range snapshot.Changes {
		if change.ID == id {
			return change
		}
	}
	t.Fatalf("change %s is missing: %#v", id, snapshot.Changes)
	return ProjectChange{}
}

// @verifies scn.projectsnapshot.9da53b623100.unit
func TestProjectSnapshotReadsTheCurrentSpecificationsAsABook(t *testing.T) {
	root := bookFixture(t)
	snapshot := mustProject(t, root, ProjectRequest{})
	if snapshot.SchemaVersion != 1 || !slices.Equal(capabilityIDs(snapshot), []string{"alpha", "beta"}) {
		t.Fatalf("capabilities = %#v", snapshot.Capabilities)
	}
	alpha := projectCapability(t, snapshot, "alpha")
	if alpha.Path != "openspec/specs/alpha/spec.md" || alpha.Purpose != "Describe how alpha behaves." ||
		!slices.Equal(alpha.Changes, []string{"grow"}) || alpha.Requirements == nil ||
		len(*alpha.Requirements) != 1 || alpha.Counts.Requirements != 1 || alpha.Counts.Scenarios != 1 ||
		alpha.Counts.Execution.Stale != 1 || alpha.HumanReview.Status != "not-reviewed" {
		t.Fatalf("alpha = %#v", alpha)
	}
	requirement := (*alpha.Requirements)[0]
	alphaReq, alphaScn := projectIDs("alpha")
	flow := requirement.ImplementationFlow
	if requirement.ID != alphaReq || requirement.Title != "alpha works" ||
		requirement.Text != "The system SHALL make alpha work." || len(requirement.Implementations) != 2 ||
		pointerValue(requirement.Implementations[0].Selector) != "validate" ||
		requirement.Implementations[0].Path != "src/alpha.mts" || requirement.Implementations[0].Line != 1 ||
		flow == nil || len(flow.Steps) != 2 || flow.Steps[1].Contributors[0].Description != "Store it" {
		t.Fatalf("requirement = %#v", requirement)
	}
	scenario := requirement.Scenarios[0]
	if scenario.ID != alphaScn || scenario.Title != "alpha is used" || len(scenario.Steps) != 2 ||
		scenario.Execution != "stale" || len(scenario.Evidence) != 2 {
		t.Fatalf("scenario = %#v", scenario)
	}
	unit := scenarioEvidence(t, scenario.ReviewScenario, "unit")
	e2e := scenarioEvidence(t, scenario.ReviewScenario, "e2e")
	current := ReviewExecution{Status: "passed", Freshness: "current", RunRevision: "r1"}
	if unit.Approval != "approved" || unit.Execution != current || unit.Tests[0].Path != "tests/alpha.test.mts" ||
		pointerValue(unit.Tests[0].Selector) != "alpha works" || unit.SourceComparison.Status == "" {
		t.Fatalf("unit evidence = %#v", unit)
	}
	if e2e.Execution.Status != "passed" || e2e.Execution.Freshness != "stale" {
		t.Fatalf("e2e evidence = %#v", e2e)
	}
	beta := projectCapability(t, snapshot, "beta")
	if len(beta.Changes) != 0 || beta.Counts.Execution.NotRun != 1 {
		t.Fatalf("beta = %#v", beta)
	}
	grow := projectChange(t, snapshot, "grow")
	if !slices.Equal(grow.Capabilities, []string{"alpha"}) || grow.Stage != stagePlanned {
		t.Fatalf("grow = %#v", grow)
	}
}

func capabilityIDs(snapshot ProjectSnapshotV1) []string {
	ids := make([]string, 0, len(snapshot.Capabilities))
	for _, capability := range snapshot.Capabilities {
		ids = append(ids, capability.ID)
	}
	return ids
}

// @verifies scn.projectsnapshot.7d2788949eba.unit
func TestProjectSnapshotIsDeterministic(t *testing.T) {
	root := bookFixture(t)
	first, err := CanonicalProjectJSON(mustProject(t, root, ProjectRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	second, err := CanonicalProjectJSON(mustProject(t, root, ProjectRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("snapshots differ:\n%s\n%s", first, second)
	}
	var fields map[string]any
	if err := json.Unmarshal(first, &fields); err != nil {
		t.Fatal(err)
	}
	for _, volatile := range []string{"generatedAt", "time", "date", "timestamp"} {
		if _, found := fields[volatile]; found {
			t.Fatalf("snapshot has the volatile field %s", volatile)
		}
	}
	if digest, _ := fields["digest"].(string); !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("digest = %v", fields["digest"])
	}
}

// @verifies scn.projectsnapshot.e2e7b04814d9.unit
func TestProjectSnapshotCarriesOnlyLocalRepositoryIdentity(t *testing.T) {
	root := bookFixture(t)
	revision := gitCommit(t, root)
	writeFixture(t, root, "src/beta.mts", "// @implements "+must(projectIDs("beta"))+
		"\nexport function beta() { return 2; }\n")
	snapshot := mustProject(t, root, ProjectRequest{})
	if snapshot.Project.Name != filepath.Base(root) || snapshot.Revision != revision || !snapshot.Repository.Dirty ||
		!strings.HasPrefix(snapshot.Repository.InputDigest, "sha256:") {
		t.Fatalf("identity = %#v %q %#v", snapshot.Project, snapshot.Revision, snapshot.Repository)
	}
	content, err := CanonicalProjectJSON(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{root, `"remote"`, `"pullRequest"`, `"url"`, `"branch"`, `"host"`} {
		if strings.Contains(string(content), forbidden) {
			t.Fatalf("snapshot contains %s", forbidden)
		}
	}
	unversioned := mustProject(t, fixtureWithoutGit(t), ProjectRequest{})
	if unversioned.Revision != "" {
		t.Fatalf("revision without a repository = %q", unversioned.Revision)
	}
}

func must(first, _ string) string { return first }

func fixtureWithoutGit(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "package.json", "{\"type\":\"module\"}\n")
	return root
}

// @verifies scn.projectsnapshot.a8c6f9883c15.unit
func TestProjectSnapshotLeavesExcerptsAndHistoryToTheReview(t *testing.T) {
	root := bookFixture(t)
	_, alphaScn := projectIDs("alpha")
	review := ReviewRequest{Scope: ReviewScope{Kind: "specs", ID: "specs"}, Selection: ReviewSelection{
		ScenarioID: alphaScn,
	}}
	for _, decision := range []string{"changes-requested", "approved"} {
		current, err := ComposeReviewSnapshot(root, review)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := RecordReviewDecision(RecordReviewRequest{
			Root: root, Review: review, Reviewer: "Reviewer", Decision: decision, ExpectedDigest: current.Digest,
			Date: "2026-09-30T12:00:00Z",
		}); err != nil {
			t.Fatal(err)
		}
	}
	snapshot := mustProject(t, root, ProjectRequest{})
	requirement := (*projectCapability(t, snapshot, "alpha").Requirements)[0]
	scenario := requirement.Scenarios[0]
	if requirement.Implementations[0].Excerpt != nil || scenario.Evidence[0].Tests[0].Excerpt != nil ||
		requirement.Implementations[0].Path == "" {
		t.Fatalf("excerpts were kept: %#v", requirement)
	}
	if scenario.HumanReview.Status != "approved" || scenario.HumanReview.History != nil ||
		scenario.HumanReview.Decision == nil || scenario.HumanReview.Decision.Decision != "approved" {
		t.Fatalf("human review = %#v", scenario.HumanReview)
	}
	content, err := CanonicalProjectJSON(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{`"excerpt"`, `"history"`, "export function validate"} {
		if strings.Contains(string(content), forbidden) {
			t.Fatalf("snapshot contains %s", forbidden)
		}
	}
}

// @verifies scn.projectsnapshot.2d6473e314e0.unit
func TestProjectSnapshotPagesByCapability(t *testing.T) {
	root := bookFixture(t)
	complete := mustProject(t, root, ProjectRequest{})
	outline := mustProject(t, root, ProjectRequest{Outline: true})
	page := mustProject(t, root, ProjectRequest{Capabilities: []string{"beta", "beta"}})
	if complete.Digest != outline.Digest || complete.Digest != page.Digest {
		t.Fatalf("digests differ: %s %s %s", complete.Digest, outline.Digest, page.Digest)
	}
	if !outline.Selection.Outline || !slices.Equal(page.Selection.Capabilities, []string{"beta"}) ||
		complete.Selection.Outline || complete.Selection.Capabilities != nil {
		t.Fatalf("selections = %#v %#v %#v", complete.Selection, outline.Selection, page.Selection)
	}
	for _, capability := range outline.Capabilities {
		if capability.Requirements != nil || capability.Counts.Requirements != 1 || capability.Purpose == "" {
			t.Fatalf("outline capability = %#v", capability)
		}
	}
	alpha, beta := projectCapability(t, page, "alpha"), projectCapability(t, page, "beta")
	if alpha.Requirements != nil || beta.Requirements == nil {
		t.Fatalf("page = %#v", page.Capabilities)
	}
	if len(page.Changes) != len(complete.Changes) || page.AttentionTotal != complete.AttentionTotal {
		t.Fatalf("page lost project-wide content: %#v", page)
	}
	if _, err := ComposeProjectSnapshot(root, ProjectRequest{Capabilities: []string{"missing"}}); err == nil ||
		!strings.Contains(err.Error(), `"missing"`) {
		t.Fatalf("unknown capability error = %v", err)
	}
	both := ProjectRequest{Outline: true, Capabilities: []string{"beta"}}
	if _, err := ComposeProjectSnapshot(root, both); err == nil {
		t.Fatal("outline with a capability was accepted")
	}
}

// @verifies scn.projectsnapshot.00ab69838bda.unit
func TestProjectSnapshotSummarizesAChangesUIScope(t *testing.T) {
	root := uiFixture(t)
	snapshot := mustProject(t, root, ProjectRequest{})
	if snapshot.UI == nil || len(snapshot.UI.Scopes) != 1 {
		t.Fatalf("ui = %#v", snapshot.UI)
	}
	scope := snapshot.UI.Scopes[0]
	owner := ReviewScope{Kind: "change", ID: "checkout"}
	if scope.Scope != owner || scope.ID != uiFlowScope || scope.Kind != "flow" ||
		len(scope.Links.Scenarios)+len(scope.Links.Requirements) == 0 || scope.Approval == "" || scope.Verdict == "" {
		t.Fatalf("ui scope = %#v", scope)
	}
}

func TestProjectSnapshotCountsDiscoveredDesignCoverage(t *testing.T) {
	snapshot := mustProject(t, discoveredFixture(t), ProjectRequest{})
	if snapshot.UI == nil || len(snapshot.UI.Scopes) == 0 {
		t.Fatalf("ui = %#v", snapshot.UI)
	}
	counts := snapshot.UI.Scopes[0].DesignCoverage
	if counts == nil || counts.Present+counts.MissingRequired+counts.MissingOptional+counts.NotApplicable == 0 {
		t.Fatalf("design coverage counts = %#v", counts)
	}
}

// @verifies scn.projectsnapshot.0a7766c6a4c2.unit
func TestProjectSnapshotOmitsTheUISectionWithoutUIPlans(t *testing.T) {
	content, err := CanonicalProjectJSON(mustProject(t, bookFixture(t), ProjectRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), `"ui"`) {
		t.Fatalf("snapshot without UI plans has a UI section:\n%s", content)
	}
}

func TestProjectSnapshotWithoutCurrentSpecificationsOrChanges(t *testing.T) {
	snapshot := mustProject(t, fixtureWithoutGit(t), ProjectRequest{})
	if len(snapshot.Capabilities) != 0 || len(snapshot.Changes) != 0 || snapshot.Attention == nil ||
		snapshot.AttentionTotal != 0 {
		t.Fatalf("empty project = %#v", snapshot)
	}
	root := bookFixture(t)
	writeFixture(t, root, "openspec/specs/empty/spec.md", "<!-- stele: spec v1 -->\n# empty Specification\n")
	empty := projectCapability(t, mustProject(t, root, ProjectRequest{}), "empty")
	if empty.Requirements == nil || len(*empty.Requirements) != 0 || empty.Purpose != "" ||
		empty.HumanReview.Status != "not-reviewed" {
		t.Fatalf("empty capability = %#v", empty)
	}
	if err := os.WriteFile(filepath.Join(root, "stele.config.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ComposeProjectSnapshot(root, ProjectRequest{}); err == nil {
		t.Fatal("an invalid configuration was accepted")
	}
}

// @verifies scn.execution.4b89406cc9f8.unit
func TestProjectSnapshotCarriesTheStaleReason(t *testing.T) {
	root := bookFixture(t)
	writeFixture(t, root, "src/config.json", "{}\n")
	_, alphaScn := projectIDs("alpha")
	unit := storedRun("tests/alpha.test.mts", "alpha works", "passed", "")
	e2e := storedRun("tests/e2e/alpha.test.mts", "alpha works end to end", "passed", "")
	e2e.EndToEnd = true
	evidence := recordedNow(t, root, Evidence{
		InputDigest: currentDigest(t, root), TestedRevision: "r1", Executions: []TestExecution{unit, e2e},
		Scenarios: []ScenarioOutcome{{ID: alphaScn, Outcome: "passed"}},
	})
	if err := writeJSON(filepath.Join(root, defaultEvidencePath), evidence); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "src/config.json", "{\"changed\":true}\n")
	snapshot := mustProject(t, root, ProjectRequest{})
	scenario := (*projectCapability(t, snapshot, "alpha").Requirements)[0].Scenarios[0]
	widened := scenarioEvidence(t, scenario.ReviewScenario, "e2e").Execution
	if widened.Freshness != "stale" || widened.StaleReason == nil ||
		!slices.Equal(widened.StaleReason.Codes, []string{staleInputsChanged}) ||
		!slices.Contains(widened.StaleReason.Changed.Files, "src/config.json") {
		t.Fatalf("e2e execution = %#v", widened)
	}
	if scoped := scenarioEvidence(t, scenario.ReviewScenario, "unit").Execution; scoped.Freshness != "current" {
		t.Fatalf("unit execution = %#v", scoped)
	}
	if !slices.ContainsFunc(snapshot.Attention, func(item ProjectAttentionItem) bool {
		return item.Code == "execution-stale" && item.Target.ID == alphaScn+".e2e" &&
			strings.HasSuffix(item.Reason, "is stale: src/config.json changed")
	}) {
		t.Fatalf("attention = %#v", snapshot.Attention)
	}
}
