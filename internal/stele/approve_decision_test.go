package stele

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const changeLogPath = "openspec/changes/example/approval-log.json"

var planReviewRequest = ReviewRequest{Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"}}

// threeEntryPlan writes a change plan of three pending entries.
func threeEntryPlan(t *testing.T) string {
	t.Helper()
	root := evidenceFixture(t)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {
			entry(evidenceScenarioID, "unit", "Pure logic."),
			entry(evidenceScenarioID, "e2e", "The shipped binary."),
		},
		otherScenarioID: {entry(otherScenarioID, "unit", "Pure logic.")},
	})
	return root
}

func planDigest(t *testing.T, root string) string {
	t.Helper()
	snapshot, err := ComposeReviewSnapshot(root, planReviewRequest)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot.Digest
}

// changePlanDigest is the plan review digest of a change.
func changePlanDigest(t *testing.T, root, change string) string {
	t.Helper()
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: change},
	})
	if err != nil {
		t.Fatal(err)
	}
	return snapshot.Digest
}

func readChangeLog(t *testing.T, root string) ApprovalLog {
	t.Helper()
	log, err := readApprovalLog(diskFiles{}, filepath.Join(root, changeLogPath))
	if err != nil {
		t.Fatal(err)
	}
	return log
}

// @verifies scn.planapproval.103dceec6e3c.unit
func TestDecisionApprovesEveryShownEntryAsOneDecision(t *testing.T) {
	root := threeEntryPlan(t)
	digest := planDigest(t, root)
	result, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Approver: "Jens", Date: "2026-09-30",
		Via: viaUI, ExpectedDigest: digest, Note: " looked at all three ",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{evidenceScenarioID + ".unit", evidenceScenarioID + ".e2e", otherScenarioID + ".unit"}
	if !slices.Equal(result.Approved, want) || len(result.Decisions) != 1 {
		t.Fatalf("result = %#v", result)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 1 {
		t.Fatalf("log = %#v", log)
	}
	decision := log.Decisions[0]
	if decision.ID != result.Decisions[0].ID || !decisionIntact(decision) || decision.Reviewer != "Jens" ||
		decision.Date != "2026-09-30" || decision.Via != viaUI || decision.ReviewDigest != digest ||
		decision.Note != "looked at all three" || decision.Scope.ID != "example" || len(decision.Entries) != 3 {
		t.Fatalf("decision = %#v", decision)
	}
	scenario := fixtureScenario(t, root, evidenceScenarioID)
	if decision.Scenarios[evidenceScenarioID] != normalizedScenarioText(scenario) {
		t.Fatalf("scenario wording = %q", decision.Scenarios[evidenceScenarioID])
	}
	for _, id := range []string{evidenceScenarioID, otherScenarioID} {
		for _, value := range planEntries(t, root, id) {
			decided, listed := decidedContent(decision, value.ID)
			if value.Approval == nil || value.Approval.Decision != decision.ID ||
				value.Approval.Via != viaUI ||
				!listed || decided.Outcome != outcomeApproved || decided.Digest != value.Approval.Digest ||
				decided.Level != value.Level || decided.Rationale != value.Rationale {
				t.Fatalf("entry %s = %#v, decided %#v", value.ID, value.Approval, decided)
			}
		}
	}
	report := verifyFixture(t, root, "proposal")
	if len(diagnosticsWithCode(report.Diagnostics, "PLAN_UNAPPROVED")) > 0 ||
		len(diagnosticsWithCode(report.Diagnostics, "PLAN_EVIDENCE_INVALID")) > 0 {
		t.Fatalf("approved plan reports %#v", report.Diagnostics)
	}
	tampered := decision
	tampered.Reviewer = "Someone else"
	if decisionIntact(tampered) {
		t.Fatal("an edited decision still matches its ID")
	}
}

// @verifies scn.planapproval.16f4bd50c8df.unit
func TestDecisionRefusesAPlanThatChangedSinceItWasShown(t *testing.T) {
	root := threeEntryPlan(t)
	digest := planDigest(t, root)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {
			entry(evidenceScenarioID, "unit", "Pure logic, reworded."),
			entry(evidenceScenarioID, "e2e", "The shipped binary."),
		},
		otherScenarioID: {entry(otherScenarioID, "unit", "Pure logic."), entry(otherScenarioID, "e2e", "Added.")},
	})
	before := readTestFile(t, root, changePlanPath)
	_, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Approver: "Jens", Via: "cli", ExpectedDigest: digest,
	})
	var conflict *ReviewConflict
	if !errors.As(err, &conflict) || conflict.CurrentDigest == digest || conflict.CurrentDigest != planDigest(t, root) {
		t.Fatalf("error = %v", err)
	}
	if readTestFile(t, root, changePlanPath) != before || fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused decision wrote the plan or the log")
	}
	if planEntries(t, root, otherScenarioID)[1].Approval != nil {
		t.Fatal("the added entry was approved")
	}

	stubApprovalEnvironment(t, false, "")
	code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--expect-digest", digest)
	if code != 2 || !strings.Contains(stderr, "changed since it was shown") ||
		!strings.Contains(stderr, planDigest(t, root)) || !strings.Contains(stderr, "--change example --show") {
		t.Fatalf("stale command = %d, %q", code, stderr)
	}
}

// @verifies scn.planapproval.8188f186ddb0.unit
func TestDecisionsAreRecordedFromEverySurface(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, false, "")
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--confirmed-in-chat",
		"--expect-digest", planDigest(t, root), "--evidence", evidenceScenarioID+".unit")
	if code != 0 || !strings.Contains(stdout, "Recorded decision sha256:") {
		t.Fatalf("chat approval = %d, %q, %q", code, stdout, stderr)
	}
	_, session := mcpRealBackend(t, root)
	current := toolSnapshot(t, callMCPTool(t, session, "stele_get_review",
		map[string]any{"phase": reviewPhasePlan, "scope": planReviewRequest.Scope}))
	toolSnapshot(t, callMCPTool(t, session, "stele_approve_plan", map[string]any{
		"phase": reviewPhasePlan, "scope": planReviewRequest.Scope, "evidenceIds": []string{otherScenarioID + ".unit"},
		"reviewer": "Jens", "expectedDigest": current.Digest,
	}))
	log := readChangeLog(t, root)
	if len(log.Decisions) != 2 || log.Decisions[0].Via != "agent-confirmed" || log.Decisions[1].Via != viaUI ||
		len(log.Decisions[0].Entries) != 1 || log.Decisions[0].Entries[0].ID != evidenceScenarioID+".unit" ||
		len(log.Decisions[1].Entries) != 1 || log.Decisions[1].Entries[0].ID != otherScenarioID+".unit" {
		t.Fatalf("log = %#v", log)
	}
	if planEntries(t, root, evidenceScenarioID)[0].Approval.Decision != log.Decisions[0].ID ||
		planEntries(t, root, otherScenarioID)[0].Approval.Decision != log.Decisions[1].ID ||
		planEntries(t, root, evidenceScenarioID)[1].Approval != nil {
		t.Fatal("approvals do not name their own decisions")
	}
}

// @verifies scn.planapproval.09d62c13007f.unit
func TestDecisionSkipsNamedEntries(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, false, "")
	skipped := evidenceScenarioID + ".e2e"
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--all", "--expect-digest",
		planDigest(t, root), "--skip", skipped)
	if code != 0 || !strings.Contains(stdout, "Skipped, offered again next time: "+skipped) {
		t.Fatalf("skip = %d, %q, %q", code, stdout, stderr)
	}
	decision := readChangeLog(t, root).Decisions[0]
	decided, _ := decidedContent(decision, skipped)
	if decided.Outcome != outcomeSkipped || len(decision.Entries) != 3 {
		t.Fatalf("decision = %#v", decision)
	}
	unapproved := diagnosticsWithCode(verifyFixture(t, root, "proposal").Diagnostics, "PLAN_UNAPPROVED")
	if len(unapproved) != 1 || identityOf(unapproved[0]) != skipped {
		t.Fatalf("PLAN_UNAPPROVED = %#v", unapproved)
	}
	project, err := ComposeProjectSnapshot(root, ProjectRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(project.Changes) != 1 || project.Changes[0].Stage != "planned" ||
		!slices.Contains(project.Changes[0].BlockedBy, "plan-unapproved") {
		t.Fatalf("project changes = %#v", project.Changes)
	}
	// The skipped entry is offered again.
	code, stdout, _ = runApprove(t, root, "--change", "example", "--show")
	if code != 0 || !strings.Contains(stdout, skipped) || strings.Contains(stdout, otherScenarioID+".unit") {
		t.Fatalf("next summary = %d:\n%s", code, stdout)
	}
}

// @verifies scn.planapproval.b2814ab457bd.unit
func TestDecisionNarrowsByRequirementAndLevel(t *testing.T) {
	root := planReviewFixture(t)
	stubApprovalEnvironment(t, false, "")
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--all", "--expect-digest",
		planDigest(t, root), "--requirement", "req.demo.aaaaaaaaaaaa", "--level", "unit")
	if code != 0 || strings.Count(stdout, "✓ approved") != 1 || !strings.Contains(stdout, otherScenarioID+".unit") {
		t.Fatalf("narrowed approval = %d, %q, %q", code, stdout, stderr)
	}
	if planEntries(t, root, evidenceScenarioID)[1].Approval != nil ||
		planEntries(t, root, "scn.demo.eeeeeeeeeeee")[0].Approval != nil {
		t.Fatal("an unselected entry was approved")
	}
	if entries := readChangeLog(t, root).Decisions[0].Entries; len(entries) != 1 {
		t.Fatalf("decided entries = %#v", entries)
	}
}

func TestDecisionValidatesSelectionsAndOptions(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, false, "")
	before := readTestFile(t, root, changePlanPath)
	digest := planDigest(t, root)
	for name, arguments := range map[string][]string{
		"skip alone":    {"--change", "example", "--skip", evidenceScenarioID + ".unit"},
		"show with all": {"--change", "example", "--show", "--all"},
		"unknown level": {"--change", "example", "--all", "--expect-digest", digest, "--level", "smoke"},
		"skip not selected": {
			"--change", "example", "--all", "--yes", "--level", "e2e", "--skip", otherScenarioID + ".unit",
		},
		"skip unknown":   {"--change", "example", "--all", "--yes", "--skip", "scn.demo.ffffffffffff.unit"},
		"missing change": {"--change", "absent", "--show"},
	} {
		if code, stdout, stderr := runApprove(t, root, arguments...); code != 2 {
			t.Fatalf("%s: approve = %d, %q, %q", name, code, stdout, stderr)
		}
	}
	if readTestFile(t, root, changePlanPath) != before || fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused decision wrote files")
	}
	for name, request := range map[string]PlanApprovalRequest{
		"repeated with two outcomes": {
			EvidenceIDs: []string{evidenceScenarioID + ".unit"},
			Reject:      []string{evidenceScenarioID + ".unit"},
		},
		"filtered out": {EvidenceIDs: []string{evidenceScenarioID + ".unit"}, Levels: []string{"e2e"}},
	} {
		request.Root, request.Review, request.Approver, request.Via, request.ExpectedDigest =
			root, planReviewRequest, "Jens", "cli", digest
		if _, err := ApprovePlanEntries(request); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	result, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, Skip: []string{otherScenarioID + ".unit"},
		Reject: []string{evidenceScenarioID + ".e2e"}, Approver: "Jens", Via: "cli", ExpectedDigest: digest,
	})
	if err != nil || len(result.Rejected) != 1 || len(result.Skipped) != 1 || len(result.Approved) != 0 {
		t.Fatalf("rejection = %#v, %v", result, err)
	}
	if planEntries(t, root, evidenceScenarioID)[1].Approval != nil ||
		readChangeLog(t, root).Decisions[0].Entries[0].Outcome != outcomeRejected {
		t.Fatal("a rejection approved or was not recorded")
	}
	// A decision of only skips records nothing.
	result, err = ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Skip: []string{
			evidenceScenarioID + ".unit", evidenceScenarioID + ".e2e", otherScenarioID + ".unit",
		}, Approver: "Jens", Via: "cli", ExpectedDigest: planDigest(t, root),
	})
	if err != nil || len(result.Skipped) != 0 || len(readChangeLog(t, root).Decisions) != 1 {
		t.Fatalf("skip-only decision = %#v, %v", result, err)
	}
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Levels: []string{"smoke"}, Approver: "Jens", Via: "cli",
	}); err == nil || !strings.Contains(err.Error(), "unknown level") {
		t.Fatalf("level error = %v", err)
	}
}

func TestDecisionLogFailuresWriteNothing(t *testing.T) {
	root := threeEntryPlan(t)
	before := readTestFile(t, root, changePlanPath)
	request := func() PlanApprovalRequest {
		return PlanApprovalRequest{
			Root: root, Review: planReviewRequest, AllShown: true, Approver: "Jens", Via: "cli",
			ExpectedDigest: planDigest(t, root),
		}
	}
	for name, content := range map[string]string{
		"malformed": "{",
		"newer":     `{"schemaVersion":6,"decisions":[]}`,
	} {
		writeFixture(t, root, changeLogPath, content)
		if _, err := ApprovePlanEntries(request()); err == nil || readTestFile(t, root, changePlanPath) != before ||
			readTestFile(t, root, changeLogPath) != content {
			t.Fatalf("%s log: %v", name, err)
		}
	}
	writeFixture(t, root, changeLogPath, `{"schemaVersion":1}`)
	if log := readChangeLog(t, root); log.Decisions == nil {
		t.Fatal("an empty log has no decision list")
	}
	if err := os.Remove(filepath.Join(root, changeLogPath)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, changeLogPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ApprovePlanEntries(request()); err == nil {
		t.Fatal("an unreadable log was accepted")
	}
	if err := os.Remove(filepath.Join(root, changeLogPath)); err != nil {
		t.Fatal(err)
	}

	failure := errors.New("log disk full")
	original := writeApprovalLogFile
	t.Cleanup(func() { writeApprovalLogFile = original })
	writeApprovalLogFile = func(string, any) error { return failure }
	if _, err := ApprovePlanEntries(request()); !errors.Is(err, failure) ||
		readTestFile(t, root, changePlanPath) != before {
		t.Fatalf("log write failure = %v", err)
	}
	writeApprovalLogFile = original

	originalPlan := writePlanFile
	t.Cleanup(func() { writePlanFile = originalPlan })
	writePlanFile = func(string, any) error { return failure }
	if _, err := ApprovePlanEntries(request()); !errors.Is(err, failure) {
		t.Fatalf("plan write failure = %v", err)
	}
	writePlanFile = originalPlan
	var stored ApprovalLog
	if err := json.Unmarshal([]byte(readTestFile(t, root, changeLogPath)), &stored); err != nil ||
		len(stored.Decisions) != 1 || readTestFile(t, root, changePlanPath) != before {
		t.Fatalf("a failed plan write left %#v, %v", stored, err)
	}
}

func TestDecisionsSplitAcrossArchivedPlans(t *testing.T) {
	archived := archivedFixture(t)
	writeFixture(t, archived, "openspec/specs/demo/spec.md", `# demo Specification

## Purpose
Return values.

## Requirements
### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa
#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb
- **WHEN** a value is stored
- **THEN** it is returned
#### Scenario: Missing value is reported
Verification-ID: scn.demo.cccccccccccc
- **WHEN** no value is stored
- **THEN** an error is reported
`)
	plan := func(scenario string) string {
		return `{"schemaVersion":2,"changeId":"x","scenarios":{"` + scenario + `":{"evidence":[{"id":"` + scenario +
			`.unit","level":"unit","rationale":"r"}]}}}`
	}
	writeFixture(t, archived, "openspec/changes/archive/2026-01-01-first/linkage-plan.json", plan(evidenceScenarioID))
	writeFixture(t, archived, "openspec/changes/archive/2026-02-01-second/linkage-plan.json", plan(otherScenarioID))
	stubApprovalEnvironment(t, false, "")
	code, stdout, stderr := runApprove(t, archived, "--specs", "--all", "--yes")
	if code != 0 || strings.Count(stdout, "Recorded decision") != 2 {
		t.Fatalf("specs decision = %d, %q, %q", code, stdout, stderr)
	}
	for _, directory := range []string{"2026-01-01-first", "2026-02-01-second"} {
		log, err := readApprovalLog(diskFiles{},
			filepath.Join(archived, "openspec/changes/archive", directory, approvalLogFile))
		if err != nil || len(log.Decisions) != 1 || len(log.Decisions[0].Entries) != 1 ||
			log.Decisions[0].Scope.Kind != "specs" {
			t.Fatalf("%s log = %#v, %v", directory, log, err)
		}
	}
	code, stdout, _ = runApprove(t, archived, "--specs", "--show")
	if code != 0 || !strings.Contains(stdout, "No pending or stale evidence entries to decide in specs.") {
		t.Fatalf("specs summary = %d:\n%s", code, stdout)
	}
	code, stdout, _ = runApprovals(t, archived, "--specs", "--json")
	var audit ApprovalAuditV1
	if code != 0 || json.Unmarshal([]byte(stdout), &audit) != nil || len(audit.Decisions) != 2 ||
		audit.Decisions[0].Plan != "openspec/changes/archive/2026-01-01-first/linkage-plan.json" {
		t.Fatalf("specs approvals = %d:\n%s", code, stdout)
	}
}

// editingReader edits a file the first time the review is answered.
type editingReader struct {
	answers io.Reader
	edit    func()
}

func (reader *editingReader) Read(buffer []byte) (int, error) {
	if reader.edit != nil {
		reader.edit()
		reader.edit = nil
	}
	return reader.answers.Read(buffer)
}

func TestApproveRefusesAnswersToAReviewThatChanged(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, true, "")
	standardInput = &editingReader{answers: strings.NewReader("a\na\na\n"), edit: func() {
		writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
			strings.Replace(evidenceSpec, "it is returned", "it is returned unchanged", 1))
	}}
	code, _, stderr := runApprove(t, root, "--change", "example")
	if code != 2 || !strings.Contains(stderr, "changed since it was shown") ||
		fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatalf("changed during review = %d, %q", code, stderr)
	}
	writeFixture(t, root, "artifacts/review.json", "{")
	if code, _, _ := runApprove(t, root, "--change", "example", "--show"); code != 2 {
		t.Fatalf("unreadable review record = %d", code)
	}
}

// @verifies scn.revieweridentity.3c35fa57522c.unit
func TestTerminalAndConfirmedDecisionsRecordAsBefore(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, true, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes",
		"--evidence", evidenceScenarioID+".unit"); code != 0 {
		t.Fatalf("terminal approval = %d, %q", code, stderr)
	}
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--confirmed-in-chat",
		"--expect-digest", planDigest(t, root), "--evidence", evidenceScenarioID+".e2e"); code != 0 {
		t.Fatalf("confirmed approval = %d, %q", code, stderr)
	}
	log := readChangeLog(t, root)
	if log.SchemaVersion != approvalLogSchemaVersion || len(log.Decisions) != 2 {
		t.Fatalf("log = %#v", log)
	}
	for index, via := range []string{viaCLI, viaAgentConfirmed} {
		decision := log.Decisions[index]
		if decision.Via != via || decision.Reviewer != "Jens" || decision.Email != "" || decision.Login != "" ||
			decision.RequestRef != "" || decision.Proof != nil || !decisionIntact(decision) {
			t.Fatalf("decision %d = %#v", index, decision)
		}
	}
	for _, field := range []string{`"email"`, `"requestRef"`, `"proof"`, `"login"`} {
		if strings.Contains(readTestFile(t, root, changeLogPath), field) {
			t.Fatalf("the log holds %s", field)
		}
	}
}

func TestATerminalDecisionRecordsGitsEmailExceptForANameGivenWithBy(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, true, "")
	originalEmail := gitUserEmail
	t.Cleanup(func() { gitUserEmail = originalEmail })
	gitUserEmail = func(string) string { return "jens@example.com" }
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes",
		"--evidence", evidenceScenarioID+".unit"); code != 0 {
		t.Fatalf("approval = %d, %q", code, stderr)
	}
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes", "--by", "Ada",
		"--evidence", evidenceScenarioID+".e2e"); code != 0 {
		t.Fatalf("approval by Ada = %d, %q", code, stderr)
	}
	log := readChangeLog(t, root)
	if log.SchemaVersion != approvalLogIdentityVersion || len(log.Decisions) != 2 ||
		log.Decisions[0].Reviewer != "Jens" || log.Decisions[0].Email != "jens@example.com" ||
		log.Decisions[1].Reviewer != "Ada" || log.Decisions[1].Email != "" {
		t.Fatalf("log = %#v", log)
	}
	// A log of version 3 stays version 3 when a later decision has no email.
	stubApprovalEnvironment(t, true, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes"); code != 0 {
		t.Fatalf("last approval = %d, %q", code, stderr)
	}
	if readChangeLog(t, root).SchemaVersion != approvalLogIdentityVersion {
		t.Fatal("the log went back to an earlier version")
	}
}

func TestTheLogVersionRisesOnlyWhenADecisionHoldsANewField(t *testing.T) {
	log := ApprovalLog{SchemaVersion: approvalLogUIVersion, Decisions: []PlanDecision{{Reviewer: "Ada"}}}
	stampLogVersion(&log)
	if log.SchemaVersion != approvalLogUIVersion {
		t.Fatalf("version = %d", log.SchemaVersion)
	}
	for _, decision := range []PlanDecision{
		{Email: "ada@example.com"}, {RequestRef: "ref"}, {Proof: &DecisionProof{KeyID: "k"}},
	} {
		log := ApprovalLog{SchemaVersion: approvalLogSchemaVersion, Decisions: []PlanDecision{decision}}
		stampLogVersion(&log)
		if log.SchemaVersion != approvalLogIdentityVersion {
			t.Fatalf("%#v has version %d", decision, log.SchemaVersion)
		}
	}
	for _, decision := range []PlanDecision{
		{Kind: decisionKindRating}, {Via: viaPolicy}, {Policy: &DecisionPolicy{Version: 1}},
	} {
		log := ApprovalLog{SchemaVersion: approvalLogSchemaVersion, Decisions: []PlanDecision{decision}}
		stampLogVersion(&log)
		if log.SchemaVersion != approvalLogPolicyVersion {
			t.Fatalf("%#v has version %d", decision, log.SchemaVersion)
		}
	}
	root := threeEntryPlan(t)
	writeFixture(t, root, changeLogPath, `{"schemaVersion":6,"decisions":[]}`)
	if _, err := readApprovalLog(diskFiles{}, filepath.Join(root, changeLogPath)); err == nil ||
		!strings.Contains(err.Error(), "expected 1, 2, 3, 4, or 5") {
		t.Fatalf("version 6 = %v", err)
	}
	for _, version := range []string{"4", "5"} {
		writeFixture(t, root, changeLogPath, `{"schemaVersion":`+version+`,"decisions":[]}`)
		if _, err := readApprovalLog(diskFiles{}, filepath.Join(root, changeLogPath)); err != nil {
			t.Fatalf("version %s = %v", version, err)
		}
	}
}
