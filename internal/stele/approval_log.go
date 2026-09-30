package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	approvalLogSchemaVersion = 1
	approvalLogFile          = "approval-log.json"
)

var writeApprovalLogFile = writeJSON

// Decision outcomes of one decided plan entry.
const (
	outcomeApproved = "approved"
	outcomeRejected = "rejected"
	outcomeSkipped  = "skipped"
)

// DecidedEntry is one plan entry of a decision: its outcome, the approval
// digest it had, and the content the reviewer saw.
type DecidedEntry struct {
	ID        string `json:"id"`
	Outcome   string `json:"outcome"`
	Digest    string `json:"digest"`
	Scenario  string `json:"scenario"`
	Level     string `json:"level"`
	Target    string `json:"target,omitempty"`
	Rationale string `json:"rationale"`
}

// PlanDecision is one recorded, attributed plan approval decision. Its ID is
// the digest of the rest of its content.
type PlanDecision struct {
	ID           string          `json:"id"`
	Reviewer     string          `json:"reviewer"`
	Date         string          `json:"date"`
	Via          string          `json:"via"`
	Login        string          `json:"login,omitempty"`
	Revision     string          `json:"revision,omitempty"`
	Scope        ReviewScope     `json:"scope"`
	Selection    ReviewSelection `json:"selection,omitzero"`
	ReviewDigest string          `json:"reviewDigest"`
	Note         string          `json:"note,omitempty"`
	Entries      []DecidedEntry  `json:"entries"`
	// Scenarios holds the whitespace-normalized wording of each decided
	// entry's scenario, as the reviewer saw it.
	Scenarios map[string]string `json:"scenarios"`
}

// ApprovalLog is the Stele-written decision history stored beside a plan.
type ApprovalLog struct {
	SchemaVersion int            `json:"schemaVersion"`
	Decisions     []PlanDecision `json:"decisions"`
}

// approvalLogPath is the log beside a plan file.
func approvalLogPath(planPath string) string {
	return filepath.Join(filepath.Dir(planPath), approvalLogFile)
}

// readApprovalLog returns the log at path, or an empty one when none exists.
// A malformed log or one of another schema version is an error and is never
// silently replaced.
//
// @implements req.planapproval.0c97d5755ec9
func readApprovalLog(files repoFiles, path string) (ApprovalLog, error) {
	log := ApprovalLog{SchemaVersion: approvalLogSchemaVersion, Decisions: []PlanDecision{}}
	content, err := files.readFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return log, nil
	}
	if err != nil {
		return ApprovalLog{}, fmt.Errorf("read %s: %w", filepath.ToSlash(path), err)
	}
	var stored ApprovalLog
	if err := json.Unmarshal(content, &stored); err != nil {
		return ApprovalLog{}, fmt.Errorf("invalid %s: %w", filepath.ToSlash(path), err)
	}
	if stored.SchemaVersion != approvalLogSchemaVersion {
		return ApprovalLog{}, fmt.Errorf("unsupported approval log schema version %d in %s; expected %d",
			stored.SchemaVersion, filepath.ToSlash(path), approvalLogSchemaVersion)
	}
	if stored.Decisions == nil {
		stored.Decisions = []PlanDecision{}
	}
	return stored, nil
}

// decisionID is the digest of a decision's content without its ID.
func decisionID(decision PlanDecision) string {
	decision.ID = ""
	// A decision is strings, slices, and a map of strings; marshaling cannot fail.
	content, _ := json.Marshal(decision)
	return contentDigest(content)
}

// decisionIntact reports whether a decision still matches its ID.
func decisionIntact(decision PlanDecision) bool {
	return decision.ID == decisionID(decision)
}

// decidedContent returns what a decision recorded for an entry, and false when
// the decision does not list it.
func decidedContent(decision PlanDecision, id string) (DecidedEntry, bool) {
	for _, entry := range decision.Entries {
		if entry.ID == id {
			return entry, true
		}
	}
	return DecidedEntry{}, false
}

// findDecision returns the decision with an ID from a log.
func findDecision(log ApprovalLog, id string) (PlanDecision, bool) {
	for _, decision := range log.Decisions {
		if decision.ID == id {
			return decision, true
		}
	}
	return PlanDecision{}, false
}

// approvedContentOf returns what the decision named by a stale entry's
// approval recorded that the reviewer saw, or nil when the approval names no
// decision the log beside the plan holds.
//
// @implements req.planapproval.c1c01cb997f8
func approvedContentOf(files repoFiles, planPath string, entry EvidenceEntry) (*ReviewApprovedContent, error) {
	if entry.Approval == nil || entry.Approval.Decision == "" {
		return nil, nil
	}
	log, err := readApprovalLog(files, approvalLogPath(planPath))
	if err != nil {
		return nil, err
	}
	decision, found := findDecision(log, entry.Approval.Decision)
	if !found {
		return nil, nil
	}
	decided, listed := decidedContent(decision, entry.ID)
	if !listed {
		return nil, nil
	}
	return &ReviewApprovedContent{
		Decision: decision.ID, Level: decided.Level, Target: decided.Target, Rationale: decided.Rationale,
		ScenarioText: decision.Scenarios[decided.Scenario],
	}, nil
}
