package stele

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// StatementDecision is one joint decision of a request: the requirement, the
// statement digest the reviewer saw, the outcome, and the reason a rejection
// needs.
type StatementDecision struct {
	RequirementID   string `json:"requirementId"`
	Outcome         string `json:"outcome"`
	StatementDigest string `json:"statementDigest"`
	Reason          string `json:"reason,omitempty"`
}

// jointDecision is what a joint request decides beyond its entries: the
// statements and each decided entry's statement digest. A change has one
// plan, so a joint decision is one decision in one log.
type jointDecision struct {
	statements []DecidedStatement
	digests    map[string]string
}

// template adds the statements to the decision. A nil joint decision changes
// nothing.
func (joint *jointDecision) template(template PlanDecision) PlanDecision {
	if joint != nil {
		template.Statements = joint.statements
	}
	return template
}

// digestOf is the statement digest an approved entry is bound to, or empty
// outside a joint decision.
func (joint *jointDecision) digestOf(id string) string {
	if joint == nil {
		return ""
	}
	return joint.digests[id]
}

// validateStatementRequest refuses, before any file is read, a joint request
// that is mixed with evidence-level choices or filters, names a requirement
// twice, has an unknown outcome or no digest, or rejects without a reason.
//
// @implements req.statementapproval.3e9fcb0ed0e5
// @implements req.statementapproval.87fb56ea4d85
func validateStatementRequest(request PlanApprovalRequest) error {
	if request.AllShown || len(request.EvidenceIDs) > 0 || len(request.Skip) > 0 || len(request.Reject) > 0 {
		return errors.New("a joint decision decides whole statements; it cannot name evidence IDs, skips, " +
			"rejected entries, or every shown entry")
	}
	if len(request.Levels) > 0 || len(request.RequirementIDs) > 0 || len(request.ScenarioIDs) > 0 ||
		len(request.EvidenceFilter) > 0 || len(request.Capabilities) > 0 || len(request.Targets) > 0 {
		return errors.New("a joint decision decides whole statements; it cannot be narrowed by level, target, " +
			"requirement, scenario, capability, or evidence filters")
	}
	if request.Proof != nil {
		return errors.New("a decision with a proof decides evidence entries only")
	}
	seen := make(map[string]bool, len(request.Statements))
	for _, statement := range request.Statements {
		switch {
		case strings.TrimSpace(statement.RequirementID) == "":
			return errors.New("every statement needs a requirementId")
		case seen[statement.RequirementID]:
			return fmt.Errorf("requirement %q is named more than once", statement.RequirementID)
		case statement.Outcome != outcomeApproved && statement.Outcome != outcomeRejected:
			return fmt.Errorf("statement %s has outcome %q; use approved or rejected", statement.RequirementID,
				statement.Outcome)
		case statement.StatementDigest == "":
			return fmt.Errorf("statement %s needs the statementDigest that was shown", statement.RequirementID)
		case statement.Outcome == outcomeRejected && strings.TrimSpace(statement.Reason) == "":
			return fmt.Errorf("disapproving %s needs a reason", statement.RequirementID)
		case statement.Outcome == outcomeApproved && statement.Reason != "":
			return fmt.Errorf("statement %s is approved; only a rejection has a reason", statement.RequirementID)
		}
		seen[statement.RequirementID] = true
	}
	return nil
}

// statementOutcomes checks each named statement against the current plan
// under the mutation lock and decides every evidence entry under it: all
// approved, including entries already approved or stale, or all rejected.
// A statement digest that moved since it was shown is a review conflict.
//
// @implements req.statementapproval.3e9fcb0ed0e5
// @implements req.statementapproval.87fb56ea4d85
func statementOutcomes(
	request PlanApprovalRequest,
	current ReviewSnapshotV1,
	scope verificationScope,
	loaded approvalDocuments,
) ([]pendingEntry, map[string]string, *jointDecision, error) {
	if scope.currentSpecs || current.Scope.Kind != "change" || current.Phase != reviewPhasePlan {
		return nil, nil, nil, errors.New("joint decisions apply to the plan review of a change")
	}
	evidence := approvalEvidence(loaded)
	candidates := make([]pendingEntry, 0)
	outcomes := make(map[string]string)
	joint := &jointDecision{statements: []DecidedStatement{}, digests: map[string]string{}}
	for _, statement := range request.Statements {
		requirement, known := loaded.requirements[statement.RequirementID]
		if !known {
			return nil, nil, nil, fmt.Errorf("requirement %q is not part of change %s", statement.RequirementID,
				current.Scope.ID)
		}
		digest := statementDigest(requirement, evidence)
		if statement.StatementDigest != digest {
			return nil, nil, nil, &ReviewConflict{CurrentDigest: current.Digest}
		}
		entries, err := statementEntries(loaded, current, requirement)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, entry := range entries {
			id := entry.evidence().ID
			outcomes[id] = statement.Outcome
			joint.digests[id] = digest
		}
		candidates = append(candidates, entries...)
		joint.statements = append(joint.statements, DecidedStatement{
			RequirementID: requirement.ID, Outcome: statement.Outcome, Digest: digest,
			Title: normalizedText(requirement.Title), Text: normalizedText(requirement.Text),
			Reason: strings.TrimSpace(statement.Reason),
		})
	}
	sort.SliceStable(candidates, func(left, right int) bool {
		a, b := candidates[left], candidates[right]
		if a.scenario.ID != b.scenario.ID {
			return a.scenario.ID < b.scenario.ID
		}
		return a.index < b.index
	})
	slices.SortFunc(joint.statements, func(a, b DecidedStatement) int {
		return strings.Compare(a.RequirementID, b.RequirementID)
	})
	return candidates, outcomes, joint, nil
}

// statementEntries lists every evidence entry under a requirement. Every
// scenario needs a planned entry, every entry must be valid, and the
// displayed review must show the whole requirement.
func statementEntries(
	loaded approvalDocuments,
	current ReviewSnapshotV1,
	requirement Requirement,
) ([]pendingEntry, error) {
	entries := make([]pendingEntry, 0)
	for _, scenario := range requirement.Scenarios {
		if !selectionIncludes(current.Selection, scenario.Source.Path, requirement.ID, scenario.ID) {
			return nil, fmt.Errorf("the displayed review does not show all of %s; "+
				"a joint decision needs the whole requirement", requirement.ID)
		}
		document := documentOf(loaded, scenario.ID)
		if document == nil || len(document.file.Scenarios[scenario.ID].Evidence) == 0 {
			return nil, fmt.Errorf("scenario %s of %s has no planned evidence entry; plan one before "+
				"deciding the statement", scenario.ID, requirement.ID)
		}
		seen := map[string]bool{}
		for index, entry := range document.file.Scenarios[scenario.ID].Evidence {
			if problem := evidenceEntryProblem(scenario, entry, seen); problem != "" {
				return nil, fmt.Errorf("evidence %s is invalid: %s", entry.ID, problem)
			}
			seen[entry.ID] = true
			entries = append(entries, pendingEntry{
				document: document, scenario: scenario, index: index, state: approvalState(scenario, entry),
			})
		}
	}
	return entries, nil
}

// documentOf is the plan document that plans a scenario, or nil.
func documentOf(loaded approvalDocuments, scenarioID string) *planDocument {
	for _, document := range loaded.documents {
		if _, planned := document.file.Scenarios[scenarioID]; planned {
			return document
		}
	}
	return nil
}

// approvalEvidence gathers the planned entries of the loaded plans by
// scenario.
func approvalEvidence(loaded approvalDocuments) map[string][]EvidenceEntry {
	evidence := map[string][]EvidenceEntry{}
	for _, document := range loaded.documents {
		for id, planned := range document.file.Scenarios {
			evidence[id] = planned.Evidence
		}
	}
	return evidence
}
