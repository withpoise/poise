package stele

import "slices"

// Statement states of a requirement in a plan review.
const (
	statementPending          = "pending"
	statementApproved         = "approved"
	statementTestPlanApproved = "test-plan-approved"
	statementStale            = "stale"
	statementRejected         = "rejected"
)

// ReviewStatement is a requirement's joint decision state in a plan review:
// its current statement digest, its state, the decision behind the state,
// what a stale joint approval approved, and the requirement's other
// statement decisions, newest first.
type ReviewStatement struct {
	Digest     string                    `json:"digest"`
	State      string                    `json:"state"`
	Decision   *ReviewStatementDecision  `json:"decision,omitempty"`
	ApprovedAs *ReviewStatementContent   `json:"approvedAs,omitempty"`
	History    []ReviewStatementDecision `json:"history,omitempty"`
}

// ReviewStatementDecision is one recorded joint decision about a statement:
// who decided, when, through which provenance, the outcome, and a
// rejection's reason.
type ReviewStatementDecision struct {
	ID       string `json:"id"`
	Outcome  string `json:"outcome"`
	Reviewer string `json:"reviewer"`
	Date     string `json:"date"`
	Via      string `json:"via"`
	Reason   string `json:"reason,omitempty"`
}

// ReviewStatementContent is the title and whitespace-normalized wording of a
// requirement as a joint decision recorded them.
type ReviewStatementContent struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// statementRecord is one logged joint decision about a requirement.
type statementRecord struct {
	decision  PlanDecision
	statement DecidedStatement
}

// statementRecords lists a log's joint decisions about each requirement, in
// log order.
func statementRecords(log ApprovalLog) map[string][]statementRecord {
	records := map[string][]statementRecord{}
	for _, decision := range log.Decisions {
		for _, statement := range decision.Statements {
			records[statement.RequirementID] = append(records[statement.RequirementID],
				statementRecord{decision: decision, statement: statement})
		}
	}
	return records
}

// reviewStatement derives a requirement's statement state from its entries
// and its logged joint decisions: a current rejection, then any joint
// approval bound to another statement digest, then every entry approved with
// the current statement digest, then every entry approved by evidence-only
// decisions, and otherwise pending.
//
// @implements req.statementapproval.33508610226e
// @implements req.statementapproval.248a5a5f27e5
// @implements req.statementapproval.80f14c756674
func reviewStatement(digest string, entries []ReviewPlanEntry, records []statementRecord) *ReviewStatement {
	statement := &ReviewStatement{Digest: digest, State: statementPending}
	var deciding *statementRecord
	approvedTogether, approved := len(entries) > 0, len(entries) > 0
	staleDecision := ""
	for _, entry := range entries {
		record := entry.ApprovalRecord
		if record != nil && record.StatementDigest != "" && record.StatementDigest != digest && staleDecision == "" {
			staleDecision = record.Decision
		}
		approved = approved && entry.Approval == "approved"
		approvedTogether = approvedTogether && entry.Approval == "approved" && record.StatementDigest == digest
	}
	newest := len(records) - 1
	switch {
	case newest >= 0 && records[newest].statement.Outcome == outcomeRejected &&
		records[newest].statement.Digest == digest:
		statement.State, deciding = statementRejected, &records[newest]
	case staleDecision != "":
		statement.State, deciding = statementStale, findStatementRecord(records, staleDecision)
		if deciding != nil {
			statement.ApprovedAs = &ReviewStatementContent{
				Title: deciding.statement.Title, Text: deciding.statement.Text,
			}
		}
	case approvedTogether:
		statement.State = statementApproved
		deciding = findStatementRecord(records, entries[0].ApprovalRecord.Decision)
	case approved:
		statement.State = statementTestPlanApproved
	}
	if deciding != nil {
		decision := presentedStatementDecision(*deciding)
		statement.Decision = &decision
	}
	for _, record := range slices.Backward(records) {
		if deciding == nil || record.decision.ID != deciding.decision.ID {
			statement.History = append(statement.History, presentedStatementDecision(record))
		}
	}
	return statement
}

// findStatementRecord finds a requirement's joint decision by decision ID.
func findStatementRecord(records []statementRecord, id string) *statementRecord {
	for index := range records {
		if records[index].decision.ID == id {
			return &records[index]
		}
	}
	return nil
}

// presentedStatementDecision is a logged joint decision as a review shows it.
func presentedStatementDecision(record statementRecord) ReviewStatementDecision {
	return ReviewStatementDecision{
		ID: record.decision.ID, Outcome: record.statement.Outcome, Reviewer: record.decision.Reviewer,
		Date: record.decision.Date, Via: presentedProvenance(record.decision.Via), Reason: record.statement.Reason,
	}
}
