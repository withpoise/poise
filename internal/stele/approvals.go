package stele

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

const approvalAuditSchemaVersion = 1

// loadAuditUIContext reads the UI review the audit states UI decisions
// against; tests replace it.
var loadAuditUIContext = loadUIContext

// ApprovalAuditV1 lists the recorded plan approval decisions of a scope and
// the current approvals that name no recorded decision.
type ApprovalAuditV1 struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Scope         ReviewScope          `json:"scope"`
	Decisions     []AuditDecision      `json:"decisions"`
	Unrecorded    []AuditApprovalGroup `json:"unrecorded"`
}

// AuditDecision is one recorded decision and the current state of each entry
// or UI scope it decided. Kind is plan or ui-mapping.
type AuditDecision struct {
	ID           string       `json:"id"`
	Kind         string       `json:"kind"`
	Phase        string       `json:"phase,omitempty"`
	Plan         string       `json:"plan"`
	Reviewer     string       `json:"reviewer"`
	Date         string       `json:"date"`
	Via          string       `json:"via"`
	Revision     string       `json:"revision,omitempty"`
	ReviewDigest string       `json:"reviewDigest"`
	Note         string       `json:"note,omitempty"`
	Altered      bool         `json:"altered"`
	Approved     int          `json:"approved"`
	Rejected     int          `json:"rejected"`
	Skipped      int          `json:"skipped"`
	Entries      []AuditEntry `json:"entries"`
}

// AuditEntry is one entry of an audit listing: its outcome in a decision and
// its state now.
type AuditEntry struct {
	ID      string `json:"id"`
	Outcome string `json:"outcome,omitempty"`
	State   string `json:"state"`
}

// AuditApprovalGroup gathers current approvals that name no recorded decision
// by approver, date, and provenance.
type AuditApprovalGroup struct {
	Approver string       `json:"approver"`
	Date     string       `json:"date"`
	Via      string       `json:"via"`
	Entries  []AuditEntry `json:"entries"`
}

// auditedDecision is a decision with where it is stored.
type auditedDecision struct {
	decision PlanDecision
	plan     string
	index    int
	later    map[string]bool
}

// approvalsCommand runs `stele approvals`.
//
// @implements req.planapproval.d432e14763ed
func approvalsCommand(parsed options, stdout, stderr io.Writer) int {
	audit, err := composeApprovalAudit(parsed.root, resolveScope(parsed))
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.json {
		content, _ := MarshalDeterministic(audit)
		_, _ = stdout.Write(content)
		return 0
	}
	renderApprovalAudit(stdout, audit)
	return 0
}

// composeApprovalAudit reads the scope's plans and approval logs.
//
// @implements req.planapproval.d432e14763ed
func composeApprovalAudit(root string, scope verificationScope) (ApprovalAuditV1, error) {
	loaded, err := loadApprovalDocuments(root, scope)
	if err != nil {
		return ApprovalAuditV1{}, err
	}
	audit := ApprovalAuditV1{
		SchemaVersion: approvalAuditSchemaVersion, Scope: ReviewScope{Kind: "change", ID: scope.changeID},
		Decisions: []AuditDecision{}, Unrecorded: []AuditApprovalGroup{},
	}
	if scope.currentSpecs {
		audit.Scope = ReviewScope{Kind: "specs", ID: "specs"}
	}
	decisions, recorded, uiDecided, err := readAuditedDecisions(root, scope, loaded)
	if err != nil {
		return ApprovalAuditV1{}, err
	}
	var ui *uiModel
	sort.SliceStable(decisions, func(left, right int) bool {
		a, b := decisions[left], decisions[right]
		if a.decision.Date != b.decision.Date {
			return a.decision.Date > b.decision.Date
		}
		if a.index != b.index {
			return a.index > b.index
		}
		return a.plan < b.plan
	})
	if uiDecided {
		if _, ui, err = loadAuditUIContext(root, scope); err != nil {
			return ApprovalAuditV1{}, err
		}
	}
	for _, item := range decisions {
		audit.Decisions = append(audit.Decisions, auditDecision(loaded, ui, item))
	}
	audit.Unrecorded = unrecordedApprovals(loaded, recorded)
	return audit, nil
}

// readAuditedDecisions reads the decisions of the logs beside the scope's
// plans, the IDs it recorded, and whether any decided UI mappings.
func readAuditedDecisions(
	root string,
	scope verificationScope,
	loaded approvalDocuments,
) ([]auditedDecision, map[string]bool, bool, error) {
	decisions := make([]auditedDecision, 0)
	recorded := make(map[string]bool)
	uiDecided := false
	for _, document := range loaded.documents {
		log, err := readApprovalLog(scope.files(), approvalLogPath(document.path))
		if err != nil {
			return nil, nil, false, err
		}
		plan := repositoryPath(root, document.path)
		for index, decision := range log.Decisions {
			recorded[decision.ID] = true
			uiDecided = uiDecided || decision.Kind == decisionKindUI
			later := make(map[string]bool)
			for _, next := range log.Decisions[index+1:] {
				for _, entry := range next.Entries {
					later[entry.ID] = true
				}
			}
			decisions = append(decisions, auditedDecision{decision: decision, plan: plan, index: index, later: later})
		}
	}
	return decisions, recorded, uiDecided, nil
}

// auditDecision states each decided entry or UI scope now.
func auditDecision(loaded approvalDocuments, ui *uiModel, item auditedDecision) AuditDecision {
	decision := item.decision
	result := AuditDecision{
		ID: decision.ID, Kind: choose(decision.Kind == "", "plan", decision.Kind), Phase: decision.Phase,
		Plan: item.plan, Reviewer: decision.Reviewer, Date: decision.Date, Via: decision.Via,
		Revision: decision.Revision, ReviewDigest: decision.ReviewDigest, Note: decision.Note,
		Altered: !decisionIntact(decision), Entries: []AuditEntry{},
	}
	for _, decided := range decision.Entries {
		switch decided.Outcome {
		case outcomeApproved:
			result.Approved++
		case outcomeRejected:
			result.Rejected++
		default:
			result.Skipped++
		}
		state := ""
		if decision.Kind == decisionKindUI {
			state = decidedUIState(ui, decision, decided, item.later)
		} else {
			state = decidedState(loaded, decision, decided, item.later)
		}
		result.Entries = append(result.Entries, AuditEntry{ID: decided.ID, Outcome: decided.Outcome, State: state})
	}
	return result
}

// decidedState is the state now of an entry a decision decided.
func decidedState(loaded approvalDocuments, decision PlanDecision, decided DecidedEntry, later map[string]bool) string {
	scenario, entry, found := findPlanEntry(loaded, decided.ID)
	switch {
	case !found:
		return "removed"
	case decided.Outcome == outcomeApproved && entry.Approval != nil && entry.Approval.Decision == decision.ID:
		return choose(entry.Approval.Digest == evidenceDigest(scenario, entry), "current", "stale")
	case later[decided.ID] || (entry.Approval != nil && entry.Approval.Decision != decision.ID):
		return "superseded"
	case decided.Outcome == outcomeApproved:
		return "not-applied"
	}
	return choose(decided.Digest == evidenceDigest(scenario, entry), "current", "stale")
}

// decidedUIState is the state now of a UI scope a UI mapping decision
// decided. UI approvals name no decision, so an approval belongs to the
// decision whose mapping and inventory digests, reviewer, and date it
// records.
//
// @implements req.planapproval.d432e14763ed
func decidedUIState(ui *uiModel, decision PlanDecision, decided DecidedEntry, later map[string]bool) string {
	var state *uiScopeState
	if ui != nil {
		state = ui.scopes[decided.ID]
	}
	if state == nil {
		return "removed"
	}
	var approval *UiApproval
	for _, scope := range state.plan.plan.Scopes {
		if scope.ID == decided.ID {
			approval = scope.Approval
		}
	}
	matches := approval != nil && approval.Digest == decided.Digest &&
		approval.InventoryDigest == decided.InventoryDigest && approval.Approver == decision.Reviewer &&
		approval.Date == decision.Date
	switch {
	case decided.Outcome == outcomeApproved && matches:
		return choose(state.approval == "approved", "current", "stale")
	case later[decided.ID] || approval != nil && decided.Outcome == outcomeApproved:
		return "superseded"
	case decided.Outcome == outcomeApproved:
		return "not-applied"
	}
	return choose(decided.Digest == state.mapping, "current", "stale")
}

// findPlanEntry finds an entry of the scope's plans by evidence ID.
func findPlanEntry(loaded approvalDocuments, id string) (Scenario, EvidenceEntry, bool) {
	for _, document := range loaded.documents {
		for scenarioID, planned := range document.file.Scenarios {
			scenario, declared := loaded.scenarios[scenarioID]
			if !declared {
				continue
			}
			for _, entry := range planned.Evidence {
				if entry.ID == id {
					return scenario, entry, true
				}
			}
		}
	}
	return Scenario{}, EvidenceEntry{}, false
}

// unrecordedApprovals groups the approvals that name no recorded decision.
func unrecordedApprovals(loaded approvalDocuments, recorded map[string]bool) []AuditApprovalGroup {
	groups := make(map[[3]string]*AuditApprovalGroup)
	for _, document := range loaded.documents {
		for scenarioID, planned := range document.file.Scenarios {
			if scenario, declared := loaded.scenarios[scenarioID]; declared {
				groupUnrecorded(groups, scenario, planned.Evidence, recorded)
			}
		}
	}
	keys := make([][3]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(left, right int) bool {
		if keys[left][0] != keys[right][0] {
			return keys[left][0] > keys[right][0]
		}
		return keys[left][1]+"\x00"+keys[left][2] < keys[right][1]+"\x00"+keys[right][2]
	})
	result := make([]AuditApprovalGroup, 0, len(keys))
	for _, key := range keys {
		group := *groups[key]
		sort.Slice(group.Entries, func(left, right int) bool {
			return group.Entries[left].ID < group.Entries[right].ID
		})
		result = append(result, group)
	}
	return result
}

// groupUnrecorded adds a scenario's approvals without a recorded decision to
// their groups, keyed by date, approver, and provenance.
func groupUnrecorded(
	groups map[[3]string]*AuditApprovalGroup,
	scenario Scenario,
	entries []EvidenceEntry,
	recorded map[string]bool,
) {
	for _, entry := range entries {
		approval := entry.Approval
		if approval == nil || recorded[approval.Decision] {
			continue
		}
		key := [3]string{approval.Date, approval.Approver, approval.Via}
		if groups[key] == nil {
			groups[key] = &AuditApprovalGroup{Approver: approval.Approver, Date: approval.Date, Via: approval.Via}
		}
		groups[key].Entries = append(groups[key].Entries, AuditEntry{
			ID: entry.ID, State: choose(approval.Digest == evidenceDigest(scenario, entry), "current", "stale"),
		})
	}
}

// renderApprovalAudit prints the audit for a person.
func renderApprovalAudit(output io.Writer, audit ApprovalAuditV1) {
	name := audit.Scope.Kind + " " + audit.Scope.ID
	if audit.Scope.Kind == "specs" {
		name = "current specifications"
	}
	_, _ = fmt.Fprintf(output, "Approvals, %s\n", name)
	if len(audit.Decisions) == 0 && len(audit.Unrecorded) == 0 {
		_, _ = fmt.Fprintln(output, "No approvals are recorded.")
		return
	}
	for _, decision := range audit.Decisions {
		altered := choose(decision.Altered, "  (altered: it no longer matches its ID)", "")
		kind := choose(decision.Kind == decisionKindUI, "  UI mappings", "")
		_, _ = fmt.Fprintf(output, "\n%s  %s  via %s  %s%s%s\n", decision.Date, decision.Reviewer, decision.Via,
			decision.ID, kind, altered)
		_, _ = fmt.Fprintf(output, "  %d approved, %d rejected, %d skipped · review %s · %s\n", decision.Approved,
			decision.Rejected, decision.Skipped, decision.ReviewDigest, decision.Plan)
		if decision.Note != "" {
			_, _ = fmt.Fprintf(output, "  Note: %s\n", decision.Note)
		}
		for _, entry := range decision.Entries {
			_, _ = fmt.Fprintf(output, "  %-9s %s  %s\n", entry.Outcome, entry.ID, entry.State)
		}
	}
	if len(audit.Unrecorded) > 0 {
		_, _ = fmt.Fprintln(output, "\nApprovals not recorded in a decision:")
	}
	for _, group := range audit.Unrecorded {
		ids := make([]string, 0, len(group.Entries))
		for _, entry := range group.Entries {
			ids = append(ids, entry.ID+" "+entry.State)
		}
		_, _ = fmt.Fprintf(output, "%s  %s  via %s\n  %s\n", group.Date, group.Approver, group.Via,
			strings.Join(ids, "\n  "))
	}
}
