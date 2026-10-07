package stele

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	firstRequirementID  = "req.demo.aaaaaaaaaaaa"
	secondRequirementID = "req.demo.dddddddddddd"
	secondScenarioID    = "scn.demo.eeeeeeeeeeee"
	demoSpecPath        = "openspec/changes/example/specs/demo/spec.md"
	firstRequirementOld = "The system SHALL return the stored value."
	firstRequirementNew = "The system SHALL return the most recently stored value."
)

const secondRequirementSpec = `
### Requirement: Clear value
Verification-ID: req.demo.dddddddddddd

The system SHALL clear the stored value.

#### Scenario: Value is cleared
Verification-ID: scn.demo.eeeeeeeeeeee

- **WHEN** a stored value is cleared
- **THEN** no value is stored
`

// twoStatementPlan is threeEntryPlan with a second requirement, statement B,
// whose one scenario has one pending entry.
func twoStatementPlan(t *testing.T) string {
	t.Helper()
	root := threeEntryPlan(t)
	writeFixture(t, root, demoSpecPath, evidenceSpec+secondRequirementSpec)
	plan := readEvidencePlan(t, root, changePlanPath)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: plan.Scenarios[evidenceScenarioID].Evidence,
		otherScenarioID:    plan.Scenarios[otherScenarioID].Evidence,
		secondScenarioID:   {entry(secondScenarioID, "unit", "Pure logic.")},
	})
	return root
}

// statementOf is a requirement's statement in the change's plan review.
func statementOf(t *testing.T, root, requirementID string) ReviewStatement {
	t.Helper()
	snapshot, err := ComposeReviewSnapshot(root, planReviewRequest)
	if err != nil {
		t.Fatal(err)
	}
	for _, requirement := range snapshot.Plan.Requirements {
		if requirement.ID == requirementID && requirement.Statement != nil {
			return *requirement.Statement
		}
	}
	t.Fatalf("no statement for %s", requirementID)
	return ReviewStatement{}
}

// jointRequest is a joint request at the current review digest, with the
// current statement digest for each statement that names none.
func jointRequest(t *testing.T, root string, statements ...StatementDecision) PlanApprovalRequest {
	t.Helper()
	for index := range statements {
		if statements[index].StatementDigest == "" {
			statements[index].StatementDigest = statementOf(t, root, statements[index].RequirementID).Digest
		}
	}
	return PlanApprovalRequest{
		Root: root, Review: planReviewRequest, Approver: "Jens", Date: "2026-10-06", Via: viaUI,
		ExpectedDigest: planDigest(t, root), Statements: statements,
	}
}

func approveTogether(requirementID string) StatementDecision {
	return StatementDecision{RequirementID: requirementID, Outcome: outcomeApproved}
}

func rejectTogether(requirementID, reason string) StatementDecision {
	return StatementDecision{RequirementID: requirementID, Outcome: outcomeRejected, Reason: reason}
}

// decide records a joint request and fails the test on an error.
func decide(t *testing.T, root string, statements ...StatementDecision) PlanApprovalResult {
	t.Helper()
	result, err := ApprovePlanEntries(jointRequest(t, root, statements...))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// planAndLog is the plan's bytes and the log's bytes, empty when absent.
func planAndLog(t *testing.T, root string) string {
	t.Helper()
	log, err := os.ReadFile(filepath.Join(root, changeLogPath))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return readTestFile(t, root, changePlanPath) + "\x00" + string(log)
}

// firstRequirementEntries are the three entries of statement A.
func firstRequirementEntries(t *testing.T, root string) []EvidenceEntry {
	t.Helper()
	return append(planEntries(t, root, evidenceScenarioID), planEntries(t, root, otherScenarioID)...)
}

// diagnosedIDs are the identities of the diagnostics with a code.
func diagnosedIDs(report Report, code string) []string {
	ids := make([]string, 0)
	for _, found := range diagnosticsWithCode(report.Diagnostics, code) {
		ids = append(ids, identityOf(found))
	}
	slices.Sort(ids)
	return ids
}

// firstRequirementIDs are the evidence IDs of statement A, sorted.
var firstRequirementIDs = []string{
	evidenceScenarioID + ".e2e", evidenceScenarioID + ".unit", otherScenarioID + ".unit",
}

// @verifies scn.statementapproval.ca11e14bea75.unit
func TestApproveOneStatementWithAllOfItsEvidence(t *testing.T) {
	root := threeEntryPlan(t)
	digest := statementOf(t, root, firstRequirementID).Digest
	result := decide(t, root, approveTogether(firstRequirementID))
	if len(result.Approved) != 3 || len(result.Decisions) != 1 {
		t.Fatalf("result = %#v", result)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 1 || log.SchemaVersion != approvalLogStatementVersion {
		t.Fatalf("log = %#v", log)
	}
	decision := log.Decisions[0]
	want := []DecidedStatement{{
		RequirementID: firstRequirementID, Outcome: outcomeApproved, Digest: digest, Title: "Return value",
		Text: firstRequirementOld,
	}}
	if !reflect.DeepEqual(decision.Statements, want) || !decisionIntact(decision) || len(decision.Entries) != 3 {
		t.Fatalf("decision = %#v", decision)
	}
	for _, decided := range decision.Entries {
		if decided.Outcome != outcomeApproved {
			t.Fatalf("decided entry = %#v", decided)
		}
	}
	for _, value := range firstRequirementEntries(t, root) {
		scenario := fixtureScenario(t, root, value.ID[:len(evidenceScenarioID)])
		if value.Approval == nil || value.Approval.Digest != evidenceDigest(scenario, value) ||
			value.Approval.StatementDigest != digest || value.Approval.Decision != decision.ID {
			t.Fatalf("entry %s approval = %#v", value.ID, value.Approval)
		}
	}
	if state := statementOf(t, root, firstRequirementID); state.State != statementApproved ||
		state.Decision == nil || state.Decision.ID != decision.ID {
		t.Fatalf("statement = %#v", state)
	}
	if ids := diagnosedIDs(verifyFixture(t, root, "proposal"), "PLAN_UNAPPROVED"); len(ids) > 0 {
		t.Fatalf("PLAN_UNAPPROVED = %v", ids)
	}
}

// @verifies scn.statementapproval.d3f916730f03.unit
func TestRefuseAJointDecisionOnContentThatChanged(t *testing.T) {
	root := threeEntryPlan(t)
	shown := jointRequest(t, root, approveTogether(firstRequirementID))
	writeFixture(t, root, demoSpecPath, strings.Replace(evidenceSpec, firstRequirementOld, firstRequirementNew, 1))
	before := planAndLog(t, root)
	current := planDigest(t, root)
	_, err := ApprovePlanEntries(shown)
	var conflict *ReviewConflict
	if !errors.As(err, &conflict) || conflict.CurrentDigest != current || current == shown.ExpectedDigest {
		t.Fatalf("error = %v", err)
	}
	// A current review digest with the earlier statement digest is refused the
	// same way.
	mixed := jointRequest(t, root, approveTogether(firstRequirementID))
	mixed.Statements[0].StatementDigest = shown.Statements[0].StatementDigest
	if _, err := ApprovePlanEntries(mixed); !errors.As(err, &conflict) || conflict.CurrentDigest != current {
		t.Fatalf("earlier statement digest = %v", err)
	}
	if planAndLog(t, root) != before {
		t.Fatal("a refused joint decision wrote files")
	}
}

// @verifies scn.statementapproval.b05a73c73a96.unit
func TestRefuseAPartialOrMixedJointDecision(t *testing.T) {
	root := threeEntryPlan(t)
	before := planAndLog(t, root)
	cases := map[string]func(*PlanApprovalRequest){
		"evidence ID":     func(r *PlanApprovalRequest) { r.EvidenceIDs = []string{evidenceScenarioID + ".unit"} },
		"rejected entry":  func(r *PlanApprovalRequest) { r.Reject = []string{evidenceScenarioID + ".unit"} },
		"every shown":     func(r *PlanApprovalRequest) { r.AllShown = true },
		"skip":            func(r *PlanApprovalRequest) { r.Skip = []string{evidenceScenarioID + ".e2e"} },
		"level filter":    func(r *PlanApprovalRequest) { r.Levels = []string{"unit"} },
		"target filter":   func(r *PlanApprovalRequest) { r.Targets = []string{"ios"} },
		"scenario filter": func(r *PlanApprovalRequest) { r.ScenarioIDs = []string{evidenceScenarioID} },
		"evidence filter": func(r *PlanApprovalRequest) { r.EvidenceFilter = []string{evidenceScenarioID + ".unit"} },
		"capability":      func(r *PlanApprovalRequest) { r.Capabilities = []string{"demo"} },
		"requirement":     func(r *PlanApprovalRequest) { r.RequirementIDs = []string{firstRequirementID} },
		"repeated requirement": func(r *PlanApprovalRequest) {
			r.Statements = append(r.Statements, r.Statements[0])
		},
		"unknown outcome": func(r *PlanApprovalRequest) { r.Statements[0].Outcome = "skipped" },
		"no digest":       func(r *PlanApprovalRequest) { r.Statements[0].StatementDigest = "" },
		"unknown requirement": func(r *PlanApprovalRequest) {
			r.Statements[0].RequirementID = "req.demo.ffffffffffff"
		},
	}
	for name, change := range cases {
		request := jointRequest(t, root, approveTogether(firstRequirementID))
		change(&request)
		_, err := ApprovePlanEntries(request)
		var conflict *ReviewConflict
		if err == nil || errors.As(err, &conflict) {
			t.Fatalf("%s: error = %v", name, err)
		}
		if planAndLog(t, root) != before {
			t.Fatalf("%s: a refused request wrote files", name)
		}
	}

	unplanned := evidenceFixture(t)
	writeEvidencePlan(t, unplanned, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic.")},
	})
	before = planAndLog(t, unplanned)
	if _, err := ApprovePlanEntries(jointRequest(t, unplanned, approveTogether(firstRequirementID))); err == nil ||
		!strings.Contains(err.Error(), "no planned evidence entry") {
		t.Fatalf("scenario without an entry: %v", err)
	}
	if planAndLog(t, unplanned) != before {
		t.Fatal("a statement with an unplanned scenario wrote files")
	}
}

// @verifies scn.statementapproval.902f5a932727.unit
func TestApproveAStatementWhoseEntriesWereApprovedOneByOne(t *testing.T) {
	root := threeEntryPlan(t)
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Approver: "Ada", Date: "2026-10-05", Via: viaCLI,
		ExpectedDigest: planDigest(t, root),
	}); err != nil {
		t.Fatal(err)
	}
	earlier := readChangeLog(t, root).Decisions[0]
	if state := statementOf(t, root, firstRequirementID).State; state != statementTestPlanApproved {
		t.Fatalf("state after evidence-only approval = %s", state)
	}
	result := decide(t, root, approveTogether(firstRequirementID))
	log := readChangeLog(t, root)
	if len(log.Decisions) != 2 || !reflect.DeepEqual(log.Decisions[0], earlier) || len(result.Approved) != 3 {
		t.Fatalf("log = %#v", log)
	}
	digest := statementOf(t, root, firstRequirementID).Digest
	for _, value := range firstRequirementEntries(t, root) {
		if value.Approval.Decision != log.Decisions[1].ID || value.Approval.StatementDigest != digest ||
			value.Approval.Approver != "Jens" {
			t.Fatalf("entry %s approval = %#v", value.ID, value.Approval)
		}
	}
	if state := statementOf(t, root, firstRequirementID).State; state != statementApproved {
		t.Fatalf("state after joint approval = %s", state)
	}
}

// @verifies scn.statementapproval.c00d5505d257.unit
func TestRefuseADisapprovalWithoutAReason(t *testing.T) {
	root := threeEntryPlan(t)
	before := planAndLog(t, root)
	for _, reason := range []string{"", "   "} {
		_, err := ApprovePlanEntries(jointRequest(t, root, rejectTogether(firstRequirementID, reason)))
		if err == nil || !strings.Contains(err.Error(), "needs a reason") {
			t.Fatalf("reason %q: %v", reason, err)
		}
		if planAndLog(t, root) != before {
			t.Fatalf("reason %q wrote files", reason)
		}
	}
	// The reason is checked before any file is read.
	missing := PlanApprovalRequest{
		Root: filepath.Join(t.TempDir(), "missing"), Review: planReviewRequest, Approver: "Jens", Via: viaUI,
		Statements: []StatementDecision{{
			RequirementID: firstRequirementID, Outcome: outcomeRejected, StatementDigest: "sha256:x", Reason: " ",
		}},
	}
	if _, err := ApprovePlanEntries(missing); err == nil || !strings.Contains(err.Error(), "needs a reason") {
		t.Fatalf("missing project: %v", err)
	}
}

// @verifies scn.statementapproval.39524624b650.unit
func TestRecordADisapprovalWithItsReason(t *testing.T) {
	annotationStore(t)
	root := threeEntryPlan(t)
	const reason = "Returning a value is not enough; say which value."
	result := decide(t, root, rejectTogether(firstRequirementID, "  "+reason+" "))
	if len(result.Rejected) != 3 || len(result.Approved) != 0 {
		t.Fatalf("result = %#v", result)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 1 {
		t.Fatalf("log = %#v", log)
	}
	decision := log.Decisions[0]
	if len(decision.Statements) != 1 || decision.Statements[0].Outcome != outcomeRejected ||
		decision.Statements[0].Reason != reason || decision.Note != "" {
		t.Fatalf("decision = %#v", decision)
	}
	decided := make([]string, 0)
	for _, value := range decision.Entries {
		if value.Outcome != outcomeRejected {
			t.Fatalf("entry = %#v", value)
		}
		decided = append(decided, value.ID)
	}
	slices.Sort(decided)
	if !slices.Equal(decided, firstRequirementIDs) {
		t.Fatalf("decided = %v", decided)
	}
	for _, value := range firstRequirementEntries(t, root) {
		if value.Approval != nil {
			t.Fatalf("entry %s has approval %#v", value.ID, value.Approval)
		}
	}
	state := statementOf(t, root, firstRequirementID)
	if state.State != statementRejected || state.Decision == nil || state.Decision.Reviewer != "Jens" ||
		state.Decision.Date != "2026-10-06" || state.Decision.Reason != reason || state.Decision.Via != viaUI {
		t.Fatalf("statement = %#v", state)
	}
	notes, err := ListNotes(root, "")
	if err != nil || len(notes.Annotations) != 0 {
		t.Fatalf("notes = %#v, %v", notes, err)
	}
}

// @verifies scn.statementapproval.bd80dc6ef913.unit
func TestWithdrawApprovalWhenAnApprovedStatementIsDisapproved(t *testing.T) {
	root := threeEntryPlan(t)
	decide(t, root, approveTogether(firstRequirementID))
	approving := readChangeLog(t, root).Decisions[0]
	decide(t, root, rejectTogether(firstRequirementID, "The value needs a name."))
	for _, value := range firstRequirementEntries(t, root) {
		if value.Approval != nil {
			t.Fatalf("entry %s keeps approval %#v", value.ID, value.Approval)
		}
	}
	if ids := diagnosedIDs(verifyFixture(t, root, "proposal"), "PLAN_UNAPPROVED"); !slices.Equal(ids,
		firstRequirementIDs) {
		t.Fatalf("PLAN_UNAPPROVED = %v", ids)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 2 || !reflect.DeepEqual(log.Decisions[0], approving) {
		t.Fatalf("log = %#v", log)
	}
}

// @verifies scn.statementapproval.72063414679c.unit
func TestLeaveUnselectedStatementsUndecided(t *testing.T) {
	root := twoStatementPlan(t)
	untouched := planEntries(t, root, secondScenarioID)
	if state := statementOf(t, root, secondRequirementID).State; state != statementPending {
		t.Fatalf("B before = %s", state)
	}
	decide(t, root, approveTogether(firstRequirementID))
	if after := planEntries(t, root, secondScenarioID); !reflect.DeepEqual(after, untouched) {
		t.Fatalf("B entries = %#v", after)
	}
	if state := statementOf(t, root, secondRequirementID); state.State != statementPending || state.Decision != nil ||
		len(state.History) != 0 {
		t.Fatalf("B after = %#v", state)
	}
	decision := readChangeLog(t, root).Decisions[0]
	for _, statement := range decision.Statements {
		if statement.RequirementID == secondRequirementID {
			t.Fatalf("decision mentions B: %#v", decision.Statements)
		}
	}
	for _, value := range decision.Entries {
		if strings.HasPrefix(value.ID, secondScenarioID) {
			t.Fatalf("decision decides %s", value.ID)
		}
	}
}

// @verifies scn.statementapproval.c3221504b788.unit
func TestStaleAJointApprovalWhenTheRequirementIsReworded(t *testing.T) {
	root := threeEntryPlan(t)
	decide(t, root, approveTogether(firstRequirementID))
	writeFixture(t, root, demoSpecPath, strings.Replace(evidenceSpec, firstRequirementOld, firstRequirementNew, 1))
	state := statementOf(t, root, firstRequirementID)
	if state.State != statementStale || state.ApprovedAs == nil || state.ApprovedAs.Text != firstRequirementOld ||
		state.ApprovedAs.Title != "Return value" || state.Decision == nil || state.Decision.Outcome != outcomeApproved {
		t.Fatalf("statement = %#v", state)
	}
	snapshot, err := ComposeReviewSnapshot(root, planReviewRequest)
	if err != nil || normalizedText(snapshot.Plan.Requirements[0].Text) != firstRequirementNew {
		t.Fatalf("current wording = %#v, %v", snapshot.Plan.Requirements[0].Text, err)
	}
	report := verifyFixture(t, root, "proposal")
	if ids := diagnosedIDs(report, "PLAN_APPROVAL_STALE"); !slices.Equal(ids, firstRequirementIDs) {
		t.Fatalf("PLAN_APPROVAL_STALE = %v", ids)
	}
	if ids := diagnosedIDs(report, "PLAN_UNAPPROVED"); len(ids) > 0 {
		t.Fatalf("PLAN_UNAPPROVED = %v", ids)
	}
}

// @verifies scn.statementapproval.76279498bf4e.unit
func TestStaleAJointApprovalWhenItsEvidenceSetGrows(t *testing.T) {
	root := threeEntryPlan(t)
	decide(t, root, approveTogether(firstRequirementID))
	plan := readEvidencePlan(t, root, changePlanPath)
	added := entry(otherScenarioID, "integration", "Needs the real store.")
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: plan.Scenarios[evidenceScenarioID].Evidence,
		otherScenarioID:    append(plan.Scenarios[otherScenarioID].Evidence, added),
	})
	report := verifyFixture(t, root, "proposal")
	if ids := diagnosedIDs(report, "PLAN_UNAPPROVED"); !slices.Equal(ids, []string{added.ID}) {
		t.Fatalf("PLAN_UNAPPROVED = %v", ids)
	}
	if ids := diagnosedIDs(report, "PLAN_APPROVAL_STALE"); !slices.Equal(ids, firstRequirementIDs) {
		t.Fatalf("PLAN_APPROVAL_STALE = %v", ids)
	}
	if state := statementOf(t, root, firstRequirementID).State; state != statementStale {
		t.Fatalf("state = %s", state)
	}
}

// @verifies scn.statementapproval.67e188fb7556.unit
func TestPresentEarlierApprovalsAsEvidenceOnly(t *testing.T) {
	root := evidenceFixture(t)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {
			approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic.")),
			approved(t, root, entry(evidenceScenarioID, "e2e", "The shipped binary.")),
		},
		otherScenarioID: {approved(t, root, entry(otherScenarioID, "unit", "Pure logic."))},
	})
	writeFixture(t, root, demoSpecPath, strings.Replace(evidenceSpec, firstRequirementOld, firstRequirementNew, 1))
	report := verifyFixture(t, root, "proposal")
	for _, code := range []string{"PLAN_UNAPPROVED", "PLAN_APPROVAL_STALE"} {
		if ids := diagnosedIDs(report, code); len(ids) > 0 {
			t.Fatalf("%s = %v", code, ids)
		}
	}
	state := statementOf(t, root, firstRequirementID)
	if state.State != statementTestPlanApproved || state.Decision != nil {
		t.Fatalf("statement = %#v", state)
	}
	for _, value := range firstRequirementEntries(t, root) {
		if value.Approval.StatementDigest != "" {
			t.Fatalf("entry %s gained a statement digest", value.ID)
		}
	}
}

// @verifies scn.statementapproval.c5aac939c6b8.unit
func TestApproveAStatementWithoutTouchingExecutionOrImplementationReview(t *testing.T) {
	root := threeEntryPlan(t)
	implementation := ReviewRequest{Phase: reviewPhaseImplementation, Scope: planReviewRequest.Scope}
	executions := func() ([]string, string) {
		t.Helper()
		snapshot, err := ComposeReviewSnapshot(root, implementation)
		if err != nil {
			t.Fatal(err)
		}
		states := make([]string, 0)
		for _, evidence := range reviewEvidenceOf(snapshot) {
			states = append(states, evidence.ID+"="+evidence.Execution.Status+"/"+evidence.Execution.Freshness)
		}
		return states, snapshot.Status.HumanReview
	}
	statesBefore, reviewBefore := executions()
	decide(t, root, approveTogether(firstRequirementID))
	statesAfter, reviewAfter := executions()
	if !slices.Equal(statesBefore, statesAfter) || reviewBefore != reviewAfter || reviewAfter != "not-reviewed" {
		t.Fatalf("execution %v → %v, review %s → %s", statesBefore, statesAfter, reviewBefore, reviewAfter)
	}
	for _, state := range statesAfter {
		if !strings.Contains(state, "=not-run/") {
			t.Fatalf("execution states = %v", statesAfter)
		}
	}
	for _, path := range []string{defaultReviewRecordPath, "artifacts/test-results.json"} {
		if _, err := os.Stat(filepath.Join(root, path)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s was written (%v)", path, err)
		}
	}
	snapshot, err := ComposeReviewSnapshot(root, planReviewRequest)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Plan.Requirements[0].Statement.State != statementApproved ||
		snapshot.Status.Execution != "not-applicable" || snapshot.Status.HumanReview != "not-reviewed" {
		t.Fatalf("plan statement %#v, status %#v", snapshot.Plan.Requirements[0].Statement, snapshot.Status)
	}
}
