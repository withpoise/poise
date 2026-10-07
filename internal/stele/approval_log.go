package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

const (
	approvalLogSchemaVersion = 1
	// approvalLogUIVersion is the version of a log that holds a UI mapping
	// decision, which a Stele that reads only version 1 refuses instead of
	// rewriting without the UI fields.
	approvalLogUIVersion = 2
	// approvalLogIdentityVersion is the version of a log that holds a decision
	// with an email, a request reference, or a proof, which a Stele that does
	// not know those fields refuses instead of rewriting without them.
	approvalLogIdentityVersion = 3
	// approvalLogPolicyVersion is the version of a log that holds a rating
	// decision, a decision recorded with `via: policy`, or a decision with a
	// policy object, which a Stele that does not know them refuses instead
	// of rewriting without them.
	approvalLogPolicyVersion = 4
	// approvalLogStatementVersion is the version of a log that holds a joint
	// decision about statements, which a Stele that does not know statements
	// refuses instead of rewriting a plan without its statement digests.
	approvalLogStatementVersion = 5
	approvalLogFile             = "approval-log.json"
	// decisionKindUI marks a UI mapping decision, and decisionKindRating a
	// person's override of a change's rating; a plan decision has no kind.
	decisionKindUI     = "ui-mapping"
	decisionKindRating = "rating"
)

var writeApprovalLogFile = writeJSON

// Decision outcomes of one decided plan entry.
const (
	outcomeApproved = "approved"
	outcomeRejected = "rejected"
	outcomeSkipped  = "skipped"
)

// DecidedEntry is one plan entry of a decision: its outcome, the approval
// digest it had, and the content the reviewer saw. In a UI mapping decision
// it is one UI scope with its mapping digest and inventory digest.
type DecidedEntry struct {
	ID              string `json:"id"`
	Outcome         string `json:"outcome"`
	Digest          string `json:"digest"`
	InventoryDigest string `json:"inventoryDigest,omitempty"`
	Scenario        string `json:"scenario,omitempty"`
	Level           string `json:"level,omitempty"`
	Target          string `json:"target,omitempty"`
	Rationale       string `json:"rationale,omitempty"`
}

// DecidedStatement is one statement of a joint decision: the requirement, the
// outcome, the statement digest, the title and whitespace-normalized wording
// the reviewer saw, and the reason of a rejection.
type DecidedStatement struct {
	RequirementID string `json:"requirementId"`
	Outcome       string `json:"outcome"`
	Digest        string `json:"digest"`
	Title         string `json:"title"`
	Text          string `json:"text"`
	Reason        string `json:"reason,omitempty"`
}

// DecisionProof is the proof a service's decision carries: the ID of a pinned
// key and its ed25519 signature over the canonical statement.
type DecisionProof struct {
	KeyID     string `json:"keyId"`
	Signature string `json:"signature"`
}

// PlanDecision is one recorded, attributed plan approval decision. Its ID is
// the digest of the rest of its content. Login is only read: an earlier
// remote-review decision stored a Tailscale login there, which is never
// presented and never written again.
type PlanDecision struct {
	ID string `json:"id"`
	// Kind is ui-mapping for a UI mapping decision, whose Phase is the phase
	// of the UI review it is bound to; a plan decision has neither.
	Kind         string          `json:"kind,omitempty"`
	Phase        string          `json:"phase,omitempty"`
	Reviewer     string          `json:"reviewer"`
	Email        string          `json:"email,omitempty"`
	Date         string          `json:"date"`
	Via          string          `json:"via"`
	Login        string          `json:"login,omitempty"`
	Revision     string          `json:"revision,omitempty"`
	Scope        ReviewScope     `json:"scope"`
	Selection    ReviewSelection `json:"selection,omitzero"`
	ReviewDigest string          `json:"reviewDigest"`
	Note         string          `json:"note,omitempty"`
	RequestRef   string          `json:"requestRef,omitempty"`
	Proof        *DecisionProof  `json:"proof,omitempty"`
	Entries      []DecidedEntry  `json:"entries"`
	// Policy is what allowed an approval recorded by an agent or by the
	// policy. Rating, Reason, and PlanDigest are a rating decision's rating,
	// one-line reason, and the plan content digest it applies to.
	Policy     *DecisionPolicy `json:"policy,omitempty"`
	Rating     string          `json:"rating,omitempty"`
	Reason     string          `json:"reason,omitempty"`
	PlanDigest string          `json:"planDigest,omitempty"`
	// Scenarios holds the whitespace-normalized wording of each decided
	// entry's scenario, as the reviewer saw it.
	Scenarios map[string]string `json:"scenarios,omitempty"`
	// Statements are the statements a joint decision decided; an
	// evidence-only decision has none.
	Statements []DecidedStatement `json:"statements,omitempty"`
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
	if !slices.Contains([]int{
		approvalLogSchemaVersion, approvalLogUIVersion, approvalLogIdentityVersion, approvalLogPolicyVersion,
		approvalLogStatementVersion,
	}, stored.SchemaVersion) {
		return ApprovalLog{}, fmt.Errorf(
			"unsupported approval log schema version %d in %s; expected %d, %d, %d, %d, or %d",
			stored.SchemaVersion, filepath.ToSlash(path), approvalLogSchemaVersion, approvalLogUIVersion,
			approvalLogIdentityVersion, approvalLogPolicyVersion, approvalLogStatementVersion)
	}
	if stored.Decisions == nil {
		stored.Decisions = []PlanDecision{}
	}
	return stored, nil
}

// stampLogVersion sets the schema version a log needs: version 5 once a
// decision holds statements, version 4 once a decision is a rating decision,
// is recorded with `via: policy`, or holds a policy object, version 3 once a
// decision holds an email, a request reference, or a proof, and otherwise the
// version it has. A log never goes back to an earlier version, so a Stele
// that does not know the new fields never rewrites a log that holds them.
//
// @implements req.revieweridentity.a280f1d17867
// @implements req.approvalpolicy.79f08861333d
// @implements req.statementapproval.248a5a5f27e5
func stampLogVersion(log *ApprovalLog) {
	if slices.ContainsFunc(log.Decisions, func(decision PlanDecision) bool {
		return decision.Email != "" || decision.RequestRef != "" || decision.Proof != nil
	}) {
		log.SchemaVersion = max(log.SchemaVersion, approvalLogIdentityVersion)
	}
	if slices.ContainsFunc(log.Decisions, func(decision PlanDecision) bool {
		return decision.Kind == decisionKindRating || decision.Via == viaPolicy || decision.Policy != nil
	}) {
		log.SchemaVersion = max(log.SchemaVersion, approvalLogPolicyVersion)
	}
	if slices.ContainsFunc(log.Decisions, func(decision PlanDecision) bool { return len(decision.Statements) > 0 }) {
		log.SchemaVersion = max(log.SchemaVersion, approvalLogStatementVersion)
	}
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
