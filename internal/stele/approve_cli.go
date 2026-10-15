package stele

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

var errApprovalNeedsConfirmation = errors.New(
	"stele approve needs a human decision: run it in an interactive terminal to review each entry, " +
		"pass --all --yes to approve every pending entry, or, as an agent, pass --confirmed-in-chat " +
		"--expect-digest DIGEST only after the human explicitly confirmed the levels shown with that digest " +
		"in the conversation; stele approve --show prints the pending entries and their review digest",
)

// approvalMode says how pending entries are decided.
type approvalMode uint8

const (
	approveInteractively approvalMode = iota
	approveAll
	approveConfirmedInChat
	approveShow
	approveAfterSummary
	approveGrouped
)

// approvalGroupKeys are the keys `stele approve --group` groups entries by.
var approvalGroupKeys = []string{"capability", "requirement", "scenario", "level", "target"}

// errConfirmationNeedsDigest refuses a confirmation given in conversation
// that names no shown review digest.
func errConfirmationNeedsDigest(command string) error {
	return fmt.Errorf("--confirmed-in-chat needs --expect-digest with the review digest of the summary the human "+
		"confirmed; `%s --show` prints the summary and its digest", command)
}

// decisionView is what `stele approve` shows and decides: the scope's review,
// its plans, the selected pending entries, and what stale entries were
// approved as.
type decisionView struct {
	scope      verificationScope
	review     ReviewRequest
	snapshot   ReviewSnapshotV1
	loaded     approvalDocuments
	candidates []pendingEntry
	previous   map[string]*ReviewApprovedContent
}

// selectApprovalMode chooses how `stele approve` and `stele ui approve`
// decide. A human-only project accepts only an interactive terminal and never
// a confirmation recorded by an agent.
//
// @implements req.planapproval.acc9b136f091
// @implements req.verificationstrategy.c09342159cf0
// @implements req.uiverification.54c3d4cf9e98
func selectApprovalMode(parsed options, command string) (approvalMode, error) {
	switch {
	case parsed.yes && !parsed.all:
		return 0, errors.New("--yes requires --all")
	case parsed.confirmedInChat && parsed.all:
		return 0, errors.New("--confirmed-in-chat cannot be combined with --all")
	case (parsed.confirmedInChat || !inputIsTerminal()) && humanOnlyRefusal(parsed) != nil:
		return 0, humanOnlyRefusal(parsed)
	case parsed.confirmedInChat && parsed.expectDigest == "":
		return 0, errConfirmationNeedsDigest(command)
	case parsed.confirmedInChat:
		return approveConfirmedInChat, nil
	case parsed.all && parsed.yes:
		return approveAll, nil
	case inputIsTerminal():
		return approveInteractively, nil
	default:
		return 0, errApprovalNeedsConfirmation
	}
}

// selectPlanApprovalMode adds the plan-only modes: the read-only summary,
// approval by a shown digest, one question after the summary, and the
// grouped review.
//
// @implements req.planapproval.6a6a86f7f8e4
func selectPlanApprovalMode(parsed options) (approvalMode, error) {
	if parsed.group != "" {
		return selectGroupedMode(parsed)
	}
	if parsed.show {
		if parsed.all || parsed.yes || parsed.confirmedInChat || len(parsed.skipIDs) > 0 || parsed.expectDigest != "" {
			return 0, errors.New(
				"--show only prints the entries; it cannot be combined with --all, --yes, --confirmed-in-chat, " +
					"--skip, or --expect-digest")
		}
		return approveShow, nil
	}
	if len(parsed.skipIDs) > 0 && !parsed.all && !parsed.confirmedInChat {
		return 0, errors.New("--skip requires --all or --confirmed-in-chat")
	}
	if parsed.all && !parsed.yes && parsed.expectDigest != "" && !parsed.confirmedInChat {
		parsed.yes = true
	}
	mode, err := selectApprovalMode(parsed, "stele approve")
	if mode == approveInteractively && parsed.all {
		return approveAfterSummary, err
	}
	return mode, err
}

// approveCommand runs `stele approve`: it shows the selected pending entries
// and records one decision through the shared decision service.
//
// @implements req.planapproval.6a6a86f7f8e4
// @implements req.planapproval.524b803089d8
func approveCommand(parsed options, stdout, stderr io.Writer) int {
	if parsed.start && parsed.noStart {
		return writeCommandError(stderr, errors.New("--start cannot be combined with --no-start"))
	}
	if parsed.policy {
		return policyApproveCommand(parsed, stdout, stderr)
	}
	mode, err := selectPlanApprovalMode(parsed)
	if parsed.together {
		mode, err = selectTogetherMode(parsed)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	approver, email := gitIdentity(parsed.root, parsed.approver)
	if approver == "" && mode != approveShow {
		return writeCommandError(stderr, errors.New("no approver: set git config user.name or pass --by NAME"))
	}
	view, err := loadDecisionView(parsed)
	if err == nil && parsed.together {
		err = checkTogetherRequirements(parsed, view)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.expectDigest != "" && parsed.expectDigest != view.snapshot.Digest {
		return writeCommandError(stderr, staleApprovalView(parsed, view.snapshot.Digest))
	}
	request := PlanApprovalRequest{
		Root: parsed.root, Review: view.review, AllShown: true, Skip: parsed.skipIDs,
		Levels: parsed.levels, RequirementIDs: parsed.requirementIDs, ScenarioIDs: parsed.scenarioIDs,
		EvidenceFilter: parsed.evidenceIDs, Capabilities: parsed.capabilities, Targets: parsed.approveTargets,
		Approver: approver, Email: email, Date: approvalDate(),
		Via: choose(mode == approveConfirmedInChat, viaAgentConfirmed, viaCLI), ExpectedDigest: view.snapshot.Digest,
		Unattended:          !inputIsTerminal(),
		StartImplementation: startFlag(parsed),
	}
	prepare := prepareDecision
	if parsed.together {
		prepare = prepareTogether
	}
	if !prepare(mode, parsed, view, &request, stdout) {
		return 0
	}
	result, err := ApprovePlanEntries(request)
	var conflict *ReviewConflict
	if errors.As(err, &conflict) {
		err = staleApprovalView(parsed, conflict.CurrentDigest)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	renderStatementResults(stdout, result, request.Via, approver)
	renderApprovals(stdout, result, request.Via, approver)
	if len(result.Decisions) > 0 {
		if now, err := ComposeReviewSnapshot(parsed.root, view.review); err == nil {
			_, _ = fmt.Fprintf(stdout, "Review digest now: %s\n", now.Digest)
		}
	}
	return 0
}

// startFlag is the start-implementation intent the command line gives, or
// nil to leave it to the project default.
//
// @implements req.agentevents.cff08479c452
func startFlag(parsed options) *bool {
	if !parsed.start && !parsed.noStart {
		return nil
	}
	return &parsed.start
}

// prepareDecision shows or asks what the mode needs and fills the request.
// It reports whether to record the decision.
func prepareDecision(
	mode approvalMode,
	parsed options,
	view decisionView,
	request *PlanApprovalRequest,
	stdout io.Writer,
) bool {
	reader := bufio.NewScanner(standardInput)
	switch mode {
	case approveShow:
		if parsed.group != "" {
			renderGroupOverview(stdout, parsed, view)
		} else {
			renderApprovalSummary(stdout, parsed, view)
			renderStatementStates(stdout, parsed, view)
		}
		renderPolicyAssessment(stdout, parsed, view)
		return false
	case approveGrouped:
		if !reviewByGroup(reader, stdout, parsed, view, request) {
			_, _ = fmt.Fprintln(stdout, "Nothing was approved.")
			return false
		}
	case approveAfterSummary:
		renderApprovalSummary(stdout, parsed, view)
		if len(view.candidates) == 0 {
			return false
		}
		if !confirmAllShown(reader, stdout, len(view.candidates), "entries") {
			_, _ = fmt.Fprintln(stdout, "Nothing was approved.")
			return false
		}
	case approveInteractively:
		if len(view.candidates) > groupedReviewHint {
			_, _ = fmt.Fprintf(stdout, "%d entries: `stele approve %s --group requirement` decides them "+
				"a group at a time.\n", len(view.candidates), scopeFlagOf(parsed))
		}
		if !reviewEachEntry(reader, stdout, view, request) {
			_, _ = fmt.Fprintln(stdout, "No pending or stale evidence entries were decided.")
			return false
		}
	}
	return true
}

// staleApprovalView refuses a decision on entries that changed since shown.
func staleApprovalView(parsed options, current string) error {
	return fmt.Errorf("the plan changed since it was shown; current review digest is %s; "+
		"run `stele approve %s --show` to see the current entries", current, scopeFlagOf(parsed))
}

// scopeFlagOf is the scope option of a command line.
func scopeFlagOf(parsed options) string {
	if parsed.specs {
		return "--specs"
	}
	return "--change " + parsed.changeID
}

// loadDecisionView composes the review of the scope and selects its pending
// entries.
func loadDecisionView(parsed options) (decisionView, error) {
	scope := resolveScope(parsed)
	loaded, err := loadApprovalDocuments(parsed.root, scope)
	if err != nil {
		return decisionView{}, err
	}
	review := ReviewRequest{Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: parsed.changeID}}
	if scope.currentSpecs {
		review = ReviewRequest{Phase: reviewPhaseImplementation, Scope: ReviewScope{Kind: "specs", ID: "specs"}}
	}
	snapshot, err := ComposeReviewSnapshot(parsed.root, review)
	if err != nil {
		return decisionView{}, err
	}
	filters := decisionFilters{
		evidence: parsed.evidenceIDs, scenarios: parsed.scenarioIDs, requirements: parsed.requirementIDs,
		levels: parsed.levels, capabilities: parsed.capabilities, targets: parsed.approveTargets,
	}
	if err := checkSelectionNames(loaded, filters); err != nil {
		return decisionView{}, err
	}
	view := decisionView{
		scope: scope, review: review, snapshot: snapshot, loaded: loaded,
		candidates: decisionCandidates(loaded, approvableEvidence(snapshot), filters),
		previous:   map[string]*ReviewApprovedContent{},
	}
	for _, candidate := range view.candidates {
		if candidate.state != "stale" {
			continue
		}
		previous, err := approvedContentOf(scope.files(), candidate.document.path, *candidate.evidence())
		if err != nil {
			return decisionView{}, err
		}
		view.previous[candidate.evidence().ID] = previous
	}
	return view, nil
}

// confirmAllShown asks once whether to approve every entry of the summary.
func confirmAllShown(reader *bufio.Scanner, output io.Writer, count int, noun string) bool {
	_, _ = fmt.Fprintf(output, "Approve all %d %s shown? [y/N] ", count, noun)
	if !reader.Scan() {
		_, _ = fmt.Fprintln(output)
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(reader.Text()))
	return answer == "y" || answer == "yes"
}

// reviewEachEntry asks about every selected entry and turns the answers into
// one explicit decision. It reports whether anything was approved or
// rejected.
func reviewEachEntry(reader *bufio.Scanner, output io.Writer, view decisionView, request *PlanApprovalRequest) bool {
	request.AllShown, request.Skip = false, []string{}
	if len(view.candidates) > 0 {
		_, _ = fmt.Fprintf(output, "%s\n", summaryCounts(view.candidates))
	}
	for _, candidate := range view.candidates {
		evidence := candidate.evidence()
		switch askDecision(reader, output, candidate, *evidence, view.previous[evidence.ID]) {
		case "approve":
			request.EvidenceIDs = append(request.EvidenceIDs, evidence.ID)
		case "reject":
			request.Reject = append(request.Reject, evidence.ID)
		case "skip":
			request.Skip = append(request.Skip, evidence.ID)
		}
	}
	return len(request.EvidenceIDs) > 0 || len(request.Reject) > 0
}

// askDecision shows one entry and reads approve, reject, or skip. The end of
// input stops the review without deciding the remaining entries.
func askDecision(
	reader *bufio.Scanner,
	output io.Writer,
	entry pendingEntry,
	evidence EvidenceEntry,
	previous *ReviewApprovedContent,
) string {
	_, _ = fmt.Fprintf(output, "\n%s %s (%s)\n", entry.scenario.ID, entry.scenario.Title, entry.state)
	_, _ = fmt.Fprintf(output, "  %s\n", strings.ReplaceAll(strings.TrimSpace(entry.scenario.Text), "\n", "\n  "))
	_, _ = fmt.Fprintf(output, "Evidence:  %s\nLevel:     %s\nRationale: %s\n", evidence.ID, evidence.Level,
		evidence.Rationale)
	if evidence.Placement != "" {
		_, _ = fmt.Fprintf(output, "Placement: %s (advisory)\n", evidence.Placement)
	}
	if entry.state == "stale" {
		writeApprovedAs(output, "", entry.scenario, evidence, previous)
	}
	for {
		_, _ = fmt.Fprint(output, "Approve, reject, or skip? [a/r/s] ")
		if !reader.Scan() {
			_, _ = fmt.Fprintln(output)
			return "end"
		}
		switch strings.ToLower(strings.TrimSpace(reader.Text())) {
		case "a", "approve", "y", "yes":
			return "approve"
		case "r", "reject":
			return "reject"
		case "", "s", "skip":
			return "skip"
		}
	}
}

// renderApprovals names every decided entry of a decision.
func renderApprovals(stdout io.Writer, result approvalResult, via, approver string) {
	if len(result.Approved) == 0 && len(result.Rejected) == 0 {
		_, _ = fmt.Fprintln(stdout, "No pending or stale evidence entries were decided.")
		return
	}
	for _, id := range result.Approved {
		_, _ = fmt.Fprintf(stdout, "✓ approved %s by %s (via %s)\n", id, approver, via)
	}
	if len(result.Rejected) > 0 {
		_, _ = fmt.Fprintf(stdout, "Rejected, revise these entries and ask again: %s\n",
			strings.Join(result.Rejected, ", "))
	}
	if len(result.Skipped) > 0 {
		_, _ = fmt.Fprintf(stdout, "Skipped, offered again next time: %s\n", strings.Join(result.Skipped, ", "))
	}
	for _, decision := range result.Decisions {
		_, _ = fmt.Fprintf(stdout, "Recorded decision %s in %s\n", decision.ID, approvalLogFile)
	}
}
