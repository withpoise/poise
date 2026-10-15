package stele

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// selectTogetherMode chooses how `stele approve --together` decides its
// statements: the read-only summary, approval of exactly the shown digest,
// a confirmation given in conversation, or one question after the summary in
// a terminal. It refuses every option that would narrow a statement.
//
// @implements req.statementapproval.33508610226e
func selectTogetherMode(parsed options) (approvalMode, error) {
	for _, option := range []struct {
		name string
		set  bool
	}{
		{"--specs", parsed.specs},
		{"--level", len(parsed.levels) > 0},
		{"--target", len(parsed.approveTargets) > 0},
		{"--evidence", len(parsed.evidenceIDs) > 0},
		{"--scenario", len(parsed.scenarioIDs) > 0},
		{"--capability", len(parsed.capabilities) > 0},
		{"--skip", len(parsed.skipIDs) > 0},
		{"--group", parsed.group != ""},
		{"--all", parsed.all},
		{"--yes", parsed.yes},
	} {
		if option.set {
			return 0, fmt.Errorf("--together decides whole requirements and cannot be combined with %s", option.name)
		}
	}
	switch {
	case len(parsed.requirementIDs) == 0:
		return 0, errors.New("--together needs one or more --requirement ID")
	case parsed.show && (parsed.confirmedInChat || parsed.expectDigest != ""):
		return 0, errors.New("--show only prints the statements; it cannot be combined with --confirmed-in-chat " +
			"or --expect-digest")
	case parsed.show:
		return approveShow, nil
	case parsed.expectDigest != "" && !parsed.confirmedInChat:
		parsed.all, parsed.yes = true, true
	}
	mode, err := selectApprovalMode(parsed, "stele approve --together")
	if mode == approveInteractively {
		return approveAfterSummary, err
	}
	return mode, err
}

// checkTogetherRequirements refuses a named requirement the change does not
// have, so a mistyped ID never reads as nothing to decide.
func checkTogetherRequirements(parsed options, view decisionView) error {
	for _, id := range parsed.requirementIDs {
		if _, known := view.loaded.requirements[id]; !known {
			return fmt.Errorf("requirement %q is not part of change %s", id, parsed.changeID)
		}
	}
	return nil
}

// togetherStatements are the joint approvals of the named requirements at
// the statement digests the displayed review shows.
func togetherStatements(parsed options, view decisionView) []StatementDecision {
	statements := make([]StatementDecision, 0, len(parsed.requirementIDs))
	for _, requirement := range view.snapshot.Plan.Requirements {
		if slices.Contains(parsed.requirementIDs, requirement.ID) && requirement.Statement != nil {
			statements = append(statements, StatementDecision{
				RequirementID: requirement.ID, Outcome: outcomeApproved, StatementDigest: requirement.Statement.Digest,
			})
		}
	}
	return statements
}

// prepareTogether shows the statements or asks once about them, and fills
// the request's joint decisions. It reports whether to record the decision.
func prepareTogether(
	mode approvalMode,
	parsed options,
	view decisionView,
	request *PlanApprovalRequest,
	stdout io.Writer,
) bool {
	request.AllShown, request.Skip = false, nil
	request.RequirementIDs = nil
	request.Statements = togetherStatements(parsed, view)
	switch mode {
	case approveShow:
		renderStatementSummary(stdout, parsed, view)
		renderPolicyAssessment(stdout, parsed, view)
		return false
	case approveAfterSummary:
		renderStatementSummary(stdout, parsed, view)
		if !confirmAllShown(bufio.NewScanner(standardInput), stdout, len(request.Statements),
			"requirements together with their evidence") {
			_, _ = fmt.Fprintln(stdout, "Nothing was approved.")
			return false
		}
	}
	return true
}

// renderStatementSummary prints each named requirement as a statement: its
// state and digest, its wording, and every scenario with all of its planned
// evidence, then the review digest and the command that approves exactly what
// was shown.
//
// @implements req.statementapproval.33508610226e
func renderStatementSummary(output io.Writer, parsed options, view decisionView) {
	_, _ = fmt.Fprintf(output, "Joint approval, change %s\n", parsed.changeID)
	for _, requirement := range view.snapshot.Plan.Requirements {
		if !slices.Contains(parsed.requirementIDs, requirement.ID) {
			continue
		}
		_, _ = fmt.Fprintf(output, "\nRequirement: %s (%s)\n", requirement.Title, requirement.ID)
		// A version 2 plan gives every requirement a statement.
		writeStatementState(output, "  ", *requirement.Statement)
		for line := range strings.SplitSeq(strings.TrimSpace(requirement.Text), "\n") {
			if strings.TrimSpace(line) != "" {
				_, _ = fmt.Fprintf(output, "  %s\n", strings.TrimSpace(line))
			}
		}
		for _, scenario := range requirement.Scenarios {
			_, _ = fmt.Fprintf(output, "  Scenario: %s (%s)\n", scenario.Title, scenario.ID)
			for _, entry := range view.snapshot.Plan.Entries {
				if entry.ScenarioID != scenario.ID {
					continue
				}
				target := choose(entry.Target != "", " · "+entry.Target, "")
				_, _ = fmt.Fprintf(output, "    %s · %s%s · %s\n", entry.EvidenceID, entry.Level, target,
					entry.Approval)
				_, _ = fmt.Fprintf(output, "        Rationale: %s\n", entry.Rationale)
			}
		}
	}
	_, _ = fmt.Fprintf(output, "\nReview digest: %s\n", view.snapshot.Digest)
	var requirements strings.Builder
	for _, id := range parsed.requirementIDs {
		requirements.WriteString(" --requirement " + id)
	}
	_, _ = fmt.Fprintf(output, "Approve these requirements together with their evidence: "+
		"stele approve --change %s%s --together --expect-digest %s\n", parsed.changeID, requirements.String(),
		view.snapshot.Digest)
}

// writeStatementState prints a statement's state and digest, the decision
// behind it, what a stale one approved, and its earlier decisions.
func writeStatementState(output io.Writer, indent string, statement ReviewStatement) {
	_, _ = fmt.Fprintf(output, "%sStatement: %s · %s\n", indent, statement.State, statement.Digest)
	if decision := statement.Decision; decision != nil {
		_, _ = fmt.Fprintf(output, "%s  %s by %s on %s via %s%s\n", indent, decision.Outcome, decision.Reviewer,
			decision.Date, decision.Via, choose(decision.Reason != "", ": "+decision.Reason, ""))
	}
	if statement.ApprovedAs != nil {
		_, _ = fmt.Fprintf(output, "%s  Approved as: %s: %s\n", indent, statement.ApprovedAs.Title,
			statement.ApprovedAs.Text)
	}
	for _, earlier := range statement.History {
		_, _ = fmt.Fprintf(output, "%s  Earlier: %s by %s on %s via %s%s\n", indent, earlier.Outcome,
			earlier.Reviewer, earlier.Date, earlier.Via, choose(earlier.Reason != "", ": "+earlier.Reason, ""))
	}
}

// renderStatementStates lists the state and digest of every statement of the
// change, or of the --requirement ones.
//
// @implements req.statementapproval.33508610226e
func renderStatementStates(output io.Writer, parsed options, view decisionView) {
	if view.snapshot.Plan == nil {
		return
	}
	shown := false
	for _, requirement := range view.snapshot.Plan.Requirements {
		if requirement.Statement == nil ||
			(len(parsed.requirementIDs) > 0 && !slices.Contains(parsed.requirementIDs, requirement.ID)) {
			continue
		}
		if !shown {
			_, _ = fmt.Fprintln(output, "\nStatements (a requirement with all of its evidence):")
			shown = true
		}
		_, _ = fmt.Fprintf(output, "  %-18s %s  %s  %s\n", requirement.Statement.State, requirement.ID,
			requirement.Statement.Digest, requirement.Title)
	}
}

// renderStatementResults names the statements a joint decision decided.
func renderStatementResults(stdout io.Writer, result approvalResult, via, approver string) {
	for _, decision := range result.Decisions {
		for _, statement := range decision.Statements {
			_, _ = fmt.Fprintf(stdout, "✓ %s %s together with its evidence by %s (via %s)\n", statement.Outcome,
				statement.RequirementID, approver, via)
		}
	}
}
