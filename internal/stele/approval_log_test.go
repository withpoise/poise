package stele

import (
	"bytes"
	"encoding/json"
	"testing"
)

// rawLog is an approval log with each decision's bytes as written.
type rawLog struct {
	SchemaVersion int               `json:"schemaVersion"`
	Decisions     []json.RawMessage `json:"decisions"`
}

func readRawLog(t *testing.T, root string) rawLog {
	t.Helper()
	var log rawLog
	if err := json.Unmarshal([]byte(readTestFile(t, root, changeLogPath)), &log); err != nil {
		t.Fatal(err)
	}
	return log
}

// @verifies scn.statementapproval.7acba873c806.unit
func TestTheLogTakesTheStatementVersionOnlyForAJointDecision(t *testing.T) {
	evidenceOnly := threeEntryPlan(t)
	approveOne := func(id string) {
		t.Helper()
		if _, err := ApprovePlanEntries(PlanApprovalRequest{
			Root: evidenceOnly, Review: planReviewRequest, EvidenceIDs: []string{id}, Approver: "Ada",
			Date: "2026-10-06", Via: viaUI, ExpectedDigest: planDigest(t, evidenceOnly),
		}); err != nil {
			t.Fatal(err)
		}
	}
	approveOne(evidenceScenarioID + ".unit")
	before := readTestFile(t, evidenceOnly, changeLogPath)
	approveOne(otherScenarioID + ".unit")
	first, second := readRawLog(t, evidenceOnly), readTestFile(t, evidenceOnly, changeLogPath)
	earlier := rawLog{}
	if err := json.Unmarshal([]byte(before), &earlier); err != nil {
		t.Fatal(err)
	}
	if first.SchemaVersion != approvalLogSchemaVersion || len(first.Decisions) != 2 ||
		!bytes.Equal(first.Decisions[0], earlier.Decisions[0]) {
		t.Fatalf("evidence-only log = %s", second)
	}
	// Removing the appended decision gives back the earlier log byte for byte.
	appended := ",\n    " + string(first.Decisions[1])
	if index := bytes.Index([]byte(second), []byte(appended)); index < 0 ||
		second[:index]+second[index+len(appended):] != before {
		t.Fatalf("the earlier log changed beyond the appended decision:\n%s\n---\n%s", before, second)
	}

	joint := threeEntryPlan(t)
	decide(t, joint, approveTogether(firstRequirementID))
	if log := readRawLog(t, joint); log.SchemaVersion != approvalLogStatementVersion {
		t.Fatalf("joint log version = %d", log.SchemaVersion)
	}
	stamped := ApprovalLog{SchemaVersion: approvalLogPolicyVersion, Decisions: []PlanDecision{{Reviewer: "Ada"}}}
	stampLogVersion(&stamped)
	if stamped.SchemaVersion != approvalLogPolicyVersion {
		t.Fatalf("a decision without statements raised the version to %d", stamped.SchemaVersion)
	}
	stamped.Decisions = append(stamped.Decisions, PlanDecision{Statements: []DecidedStatement{{RequirementID: "r"}}})
	stampLogVersion(&stamped)
	if stamped.SchemaVersion != approvalLogStatementVersion {
		t.Fatalf("a joint decision left version %d", stamped.SchemaVersion)
	}
}
