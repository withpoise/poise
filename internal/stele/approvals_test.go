package stele

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func runApprovals(t *testing.T, root string, arguments ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"approvals", "--root", root}, arguments...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// @verifies scn.planapproval.753b8fc80ce8.unit
func TestApprovalsListWhoApprovedWhatWhenAndHow(t *testing.T) {
	root := evidenceFixture(t)
	legacy := approved(t, root, entry(evidenceScenarioID, "e2e", "The shipped binary."))
	legacy.Approval.Via = "agent-confirmed"
	integration := approved(t, root, entry(evidenceScenarioID, "integration", "The real store."))
	integration.Approval.Via = "agent-confirmed"
	older := approved(t, root, entry(otherScenarioID, "integration", "The real store."))
	older.Approval.Date = "2025-12-01"
	other := approved(t, root, entry(evidenceScenarioID, "e2e", "Second journey."))
	other.ID, other.Approval.Approver = evidenceScenarioID+".e2e.2", "Another"
	other.Approval.Digest = evidenceDigest(fixtureScenario(t, root, evidenceScenarioID), other)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic."), legacy, integration, other},
		otherScenarioID: {
			entry(otherScenarioID, "unit", "Pure logic."), entry(otherScenarioID, "e2e", "Journey."), older,
		},
	})
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes", "--level", "unit"); code != 0 {
		t.Fatalf("cli decision = %d, %q", code, stderr)
	}
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{otherScenarioID + ".e2e"}, Approver: "Ana",
		Date: "2026-09-20", Via: "local-review", ExpectedDigest: planDigest(t, root),
	}); err != nil {
		t.Fatal(err)
	}
	plan := readEvidencePlan(t, root, changePlanPath)
	reworded := plan.Scenarios[evidenceScenarioID].Evidence
	reworded[0].Rationale = "Pure logic, reworded."
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: reworded, otherScenarioID: plan.Scenarios[otherScenarioID].Evidence,
	})

	code, stdout, stderr := runApprovals(t, root, "--change", "example")
	if code != 0 {
		t.Fatalf("approvals = %d, %q", code, stderr)
	}
	log := readChangeLog(t, root)
	localReview := strings.Index(stdout, "2026-09-20  Ana  via local-review  "+log.Decisions[1].ID)
	cli := strings.Index(stdout, "2026-09-17  Jens  via cli  "+log.Decisions[0].ID)
	unrecorded := strings.Index(stdout, "Approvals not recorded in a decision:\n"+
		"2026-01-01  Another  via cli\n  "+evidenceScenarioID+".e2e.2 current\n"+
		"2026-01-01  Reviewer  via agent-confirmed\n  "+evidenceScenarioID+".e2e current\n  "+
		evidenceScenarioID+".integration current\n"+
		"2025-12-01  Reviewer  via cli\n  "+otherScenarioID+".integration current\n")
	if localReview < 0 || cli < localReview || unrecorded < cli ||
		!strings.Contains(stdout, "  approved  "+evidenceScenarioID+".unit  stale\n") ||
		!strings.Contains(stdout, "  approved  "+otherScenarioID+".unit  current\n") ||
		!strings.Contains(stdout, "2 approved, 0 rejected, 0 skipped · review sha256:") {
		t.Fatalf("approvals output:\n%s", stdout)
	}
	_, first, _ := runApprovals(t, root, "--change", "example", "--json")
	_, second, _ := runApprovals(t, root, "--change", "example", "--json")
	var audit ApprovalAuditV1
	if first != second || json.Unmarshal([]byte(first), &audit) != nil || audit.SchemaVersion != 1 ||
		len(audit.Decisions) != 2 || audit.Decisions[0].Via != "local-review" ||
		len(audit.Unrecorded) != 3 || audit.Unrecorded[1].Via != "agent-confirmed" {
		t.Fatalf("json = %s", first)
	}
}

func TestApprovalsReportEveryEntryState(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, false, "")
	if code, stdout, _ := runApprovals(t, root, "--change", "example"); code != 0 ||
		stdout != "Approvals, change example\nNo approvals are recorded.\n" {
		t.Fatalf("empty = %d, %q", code, stdout)
	}
	digest := planDigest(t, root)
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{evidenceScenarioID + ".unit"},
		Reject: []string{evidenceScenarioID + ".e2e"}, Skip: []string{otherScenarioID + ".unit"},
		Approver: "Jens", Date: "2026-09-18", Via: "cli", ExpectedDigest: digest, Note: "first pass",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{otherScenarioID + ".unit"},
		Approver: "Jens", Date: "2026-09-18", Via: "cli", ExpectedDigest: planDigest(t, root),
	}); err != nil {
		t.Fatal(err)
	}
	log := readChangeLog(t, root)
	// A decision whose approvals were never written, an edited decision, and
	// a removed entry.
	orphan := log.Decisions[1]
	orphan.Date, orphan.Entries = "2026-09-19", []DecidedEntry{{ID: otherScenarioID + ".e2e", Outcome: "approved"}}
	orphan.ID = decisionID(orphan)
	edited := log.Decisions[0]
	edited.Note = "edited by hand"
	log.Decisions = append(log.Decisions, orphan)
	log.Decisions[0] = edited
	if err := writeJSON(root+"/"+changeLogPath, log); err != nil {
		t.Fatal(err)
	}
	plan := readEvidencePlan(t, root, changePlanPath)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: plan.Scenarios[evidenceScenarioID].Evidence[1:],
		otherScenarioID: append(plan.Scenarios[otherScenarioID].Evidence,
			entry(otherScenarioID, "e2e", "Journey.")),
		"scn.demo.ffffffffffff": {entry("scn.demo.ffffffffffff", "unit", "Undeclared.")},
	})
	code, stdout, stderr := runApprovals(t, root, "--change", "example")
	if code != 0 {
		t.Fatalf("approvals = %d, %q", code, stderr)
	}
	for _, shown := range []string{
		"2026-09-19  Jens  via cli  " + orphan.ID + "\n",
		"  approved  " + otherScenarioID + ".e2e  not-applied\n",
		"(altered: it no longer matches its ID)\n",
		"  Note: edited by hand\n",
		"  approved  " + evidenceScenarioID + ".unit  removed\n",
		"  rejected  " + evidenceScenarioID + ".e2e  current\n",
		"  skipped   " + otherScenarioID + ".unit  superseded\n",
		"  approved  " + otherScenarioID + ".unit  current\n",
	} {
		if !strings.Contains(stdout, shown) {
			t.Fatalf("approvals lack %q:\n%s", shown, stdout)
		}
	}
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
		strings.Replace(evidenceSpec, "it is returned", "it is returned unchanged", 1))
	if _, stdout, _ = runApprovals(t, root, "--change", "example"); !strings.Contains(stdout,
		"  rejected  "+evidenceScenarioID+".e2e  stale\n") {
		t.Fatalf("reworded rejection:\n%s", stdout)
	}
	writeFixture(t, root, changeLogPath, "{")
	if code, _, _ := runApprovals(t, root, "--change", "example"); code != 2 {
		t.Fatalf("broken log = %d", code)
	}
	if code, _, _ := runApprovals(t, root, "--change", "absent"); code != 2 {
		t.Fatalf("unknown change = %d", code)
	}
}

func TestApprovalsOfTheCurrentSpecifications(t *testing.T) {
	archived := archivedFixture(t)
	writeFixture(t, archived, "openspec/changes/archive/2026-02-01-new/linkage-plan.json",
		`{"schemaVersion":2,"changeId":"new","scenarios":{"`+evidenceScenarioID+`":{"evidence":[{"id":"`+
			evidenceScenarioID+`.unit","level":"unit","rationale":"r"}]}}}`)
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, archived, "--specs", "--all", "--yes"); code != 0 {
		t.Fatalf("specs approval = %d, %q", code, stderr)
	}
	code, stdout, _ := runApprovals(t, archived, "--specs")
	if code != 0 || !strings.HasPrefix(stdout, "Approvals, current specifications\n") ||
		!strings.Contains(stdout, "openspec/changes/archive/2026-02-01-new/linkage-plan.json") {
		t.Fatalf("specs approvals = %d:\n%s", code, stdout)
	}
}
