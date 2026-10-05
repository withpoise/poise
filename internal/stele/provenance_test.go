package stele

import (
	"encoding/json"
	"strings"
	"testing"
)

// earlierProvenanceProject is a plan whose approvals, approval log, review
// record, and events were recorded before the three values existed: a
// browser, a remote browser (with the tailnet login it stored), and the MCP
// review UI.
func earlierProvenanceProject(t *testing.T) string {
	t.Helper()
	root := evidenceFixture(t)
	earlier := []struct{ id, scenario, level, via, login string }{
		{evidenceScenarioID + ".unit", evidenceScenarioID, "unit", "local-review", ""},
		{evidenceScenarioID + ".e2e", evidenceScenarioID, "e2e", "remote-review", "jens@example.com"},
		{otherScenarioID + ".unit", otherScenarioID, "unit", "mcp-ui", ""},
	}
	plan := map[string][]EvidenceEntry{}
	log := ApprovalLog{SchemaVersion: approvalLogSchemaVersion, Decisions: []PlanDecision{}}
	for _, item := range earlier {
		value := approved(t, root, entry(item.scenario, item.level, "Recorded earlier."))
		scenario := fixtureScenario(t, root, item.scenario)
		decision := PlanDecision{
			Reviewer: "Ada", Date: "2026-09-01", Via: item.via, Login: item.login,
			Scope: ReviewScope{Kind: "change", ID: "example"}, ReviewDigest: "sha256:" + strings.Repeat("0", 64),
			Entries: []DecidedEntry{{
				ID: item.id, Outcome: outcomeApproved, Digest: value.Approval.Digest, Scenario: item.scenario,
				Level: item.level, Rationale: value.Rationale,
			}},
			Scenarios: map[string]string{item.scenario: normalizedScenarioText(scenario)},
		}
		decision.ID = decisionID(decision)
		value.Approval.Approver, value.Approval.Via, value.Approval.Decision = "Ada", item.via, decision.ID
		plan[item.scenario] = append(plan[item.scenario], value)
		log.Decisions = append(log.Decisions, decision)
	}
	writeEvidencePlan(t, root, plan)
	if err := writeJSON(root+"/"+changeLogPath, log); err != nil {
		t.Fatal(err)
	}
	record := ReviewRecord{SchemaVersion: reviewRecordSchemaVersion, Decisions: []ReviewDecision{{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"}, Reviewer: "Ada",
		Date: "2026-09-01", Decision: "approved", Digest: "sha256:" + strings.Repeat("1", 64),
		Via: "remote-review", Login: "jens@example.com",
	}}}
	if err := writeJSON(root+"/"+defaultReviewRecordPath, record); err != nil {
		t.Fatal(err)
	}
	if _, err := appendEvent(root, changeEventDirectory(root, "example"), EventV1{
		Kind: eventReviewRecorded, Change: "example", Digest: "sha256:" + strings.Repeat("1", 64),
		Actor: EventActor{Via: "remote-review", Name: "Ada", Login: "jens@example.com"},
		Data:  EventData{Phase: reviewPhasePlan, Outcome: "approved"},
	}); err != nil {
		t.Fatal(err)
	}
	return root
}

// @verifies scn.revieweridentity.69fcba177d41.unit
func TestEarlierProvenanceValuesReadAsUIWithoutRewritingAnyFile(t *testing.T) {
	root := earlierProvenanceProject(t)
	before := snapshotProject(t, root)
	report := verifyFixture(t, root, "proposal")
	for _, code := range []string{"PLAN_EVIDENCE_INVALID", "PLAN_UNAPPROVED", "PLAN_APPROVAL_NOT_ALLOWED"} {
		if found := diagnosticsWithCode(report.Diagnostics, code); len(found) != 0 {
			t.Fatalf("%s = %#v", code, found)
		}
	}
	audit, err := composeApprovalAudit(root, resolveScope(options{root: root, changeID: "example"}))
	if err != nil || len(audit.Decisions) != 3 {
		t.Fatalf("audit = %#v, %v", audit, err)
	}
	for _, decision := range audit.Decisions {
		if decision.Via != viaUI || decision.Altered {
			t.Fatalf("decision = %#v", decision)
		}
	}
	snapshot, err := ComposeReviewSnapshot(root, planReviewRequest)
	if err != nil {
		t.Fatal(err)
	}
	record, err := newLocalReviewRecordStore(diskFiles{}, root).Read()
	if err != nil {
		t.Fatal(err)
	}
	scope := ReviewScope{Kind: "change", ID: "example"}
	review := humanReviewFor(record, reviewPhasePlan, scope, ReviewSelection{}, "x")
	feed := mustEvents(t, root, EventQuery{})
	var shown strings.Builder
	for _, value := range []any{report, audit, snapshot, review, feed} {
		content, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		shown.Write(content)
	}
	for _, earlier := range []string{"local-review", "remote-review", "mcp-ui", "jens@example.com", `"login"`} {
		if strings.Contains(shown.String(), earlier) {
			t.Fatalf("a surface presents %s: %s", earlier, shown.String())
		}
	}
	for _, record := range snapshot.Plan.Entries {
		if record.ApprovalRecord == nil || record.ApprovalRecord.Via != viaUI {
			t.Fatalf("approval record = %#v", record.ApprovalRecord)
		}
	}
	if len(review.History) != 1 || review.History[0].Via != viaUI || review.History[0].Login != "" ||
		feed.Events[0].Actor != (EventActor{Via: viaUI, Name: "Ada"}) {
		t.Fatalf("review = %#v, events = %#v", review, feed.Events)
	}
	after := snapshotProject(t, root)
	if len(after) != len(before) {
		t.Fatalf("files before %d, after %d", len(before), len(after))
	}
	for file, content := range before {
		if after[file] != content {
			t.Fatalf("%s was rewritten", file)
		}
	}
}

func TestPresentedProvenanceKeepsAnUnknownValue(t *testing.T) {
	for stored, want := range map[string]string{
		"local-review": viaUI, "remote-review": viaUI, "mcp-ui": viaUI, "ui": viaUI, "cli": viaCLI,
		"agent-confirmed": viaAgentConfirmed, "": "", "email": "email",
	} {
		if got := presentedProvenance(stored); got != want {
			t.Fatalf("%q presents as %q, want %q", stored, got, want)
		}
	}
	if recordableProvenance("mcp-ui") || !recordableProvenance("ui") || knownProvenance("email") ||
		!knownProvenance("remote-review") {
		t.Fatal("the table lets an earlier value be recorded or an unknown one be read")
	}
	if names := strings.Join(provenanceNames(false), ","); names != "ui,cli,agent-confirmed,policy" {
		t.Fatalf("names = %s", names)
	}
}

// @verifies scn.revieweridentity.159803d3005f.unit
func TestAnUnknownProvenanceIsInvalidEvidence(t *testing.T) {
	root := evidenceFixture(t)
	value := approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic."))
	value.Approval.Via = "email"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{evidenceScenarioID: {value}})
	invalid := diagnosticsWithCode(verifyFixture(t, root, "proposal").Diagnostics, "PLAN_EVIDENCE_INVALID")
	if len(invalid) != 1 || identityOf(invalid[0]) != evidenceScenarioID+".unit" ||
		!strings.Contains(invalid[0].Message, "via ui, cli, or agent-confirmed") {
		t.Fatalf("PLAN_EVIDENCE_INVALID = %#v", invalid)
	}
	// An earlier value is never recorded again by any service.
	for _, via := range []string{"local-review", "remote-review", "mcp-ui", "email", ""} {
		if _, err := ApprovePlanEntries(PlanApprovalRequest{
			Root: root, Review: planReviewRequest, AllShown: true, Approver: "Jens", Via: via,
		}); err == nil || !strings.Contains(err.Error(), "unsupported plan approval provenance") {
			t.Fatalf("approve via %q = %v", via, err)
		}
	}
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhaseImplementation, Scope: ReviewScope{Kind: "change", ID: "example"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordReviewDecision(RecordReviewRequest{
		Root: root, Review: ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}}, Reviewer: "Ada",
		Decision: "approved", ExpectedDigest: snapshot.Digest, Via: "mcp-ui",
	}); err == nil || !strings.Contains(err.Error(), "unsupported review provenance") {
		t.Fatalf("review via mcp-ui = %v", err)
	}
	if _, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", Actor: ArchiveActor{Reviewer: "Ada", Via: "remote-review"},
	}); err == nil || !strings.Contains(err.Error(), "unsupported archive provenance") {
		t.Fatalf("archive via remote-review = %v", err)
	}
	if problem := uiApprovalProblem(&UiApproval{Approver: "Ada", Date: "2026-09-01", Via: "email"}); problem == "" ||
		!strings.Contains(problem, "via ui, cli, or agent-confirmed") {
		t.Fatalf("UI approval problem = %q", problem)
	}
	earlierUI := &UiApproval{
		Approver: "Ada", Date: "2026-09-01", Via: "local-review",
		Digest: "sha256:" + strings.Repeat("2", 64), InventoryDigest: "sha256:" + strings.Repeat("3", 64),
	}
	if problem := uiApprovalProblem(earlierUI); problem != "" {
		t.Fatalf("an earlier UI approval = %q", problem)
	}
}
