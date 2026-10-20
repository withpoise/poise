package stele

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
)

var errArchiveNeedsConfirmation = errors.New(
	"stele archive needs a confirmation: run it in an interactive terminal, pass --yes with the digest that " +
		"stele archive --dry-run showed as --expect-digest, or, as an agent, pass --confirmed-in-chat with " +
		"--expect-digest only after the human explicitly confirmed the archive in the conversation",
)

// selectArchiveMode chooses how `stele archive` decides, with the rules of
// `stele approve`: a dry run, an interactive terminal, --yes, or a
// confirmation given in chat, each non-interactive mode bound to a shown
// digest. A human-only project accepts only an interactive terminal.
//
// @implements req.changearchive.540af75d581b
func selectArchiveMode(parsed options) (approvalMode, error) {
	switch {
	case parsed.dryRun && (parsed.yes || parsed.confirmedInChat || parsed.expectDigest != ""):
		return 0, errors.New("--dry-run only prints the eligibility; it cannot be combined with --yes, " +
			"--confirmed-in-chat, or --expect-digest")
	case parsed.dryRun:
		return approveShow, nil
	case parsed.yes && parsed.confirmedInChat:
		return 0, errors.New("--yes cannot be combined with --confirmed-in-chat")
	case (parsed.confirmedInChat || !inputIsTerminal()) && humanOnlyRefusal(parsed) != nil:
		return 0, humanOnlyRefusal(parsed)
	case (parsed.yes || parsed.confirmedInChat) && parsed.expectDigest == "":
		return 0, errArchiveNeedsConfirmation
	case parsed.confirmedInChat:
		return approveConfirmedInChat, nil
	case parsed.yes:
		return approveAll, nil
	case inputIsTerminal():
		return approveInteractively, nil
	default:
		return 0, errArchiveNeedsConfirmation
	}
}

// archiveCommand runs `stele archive --change ID`.
//
// @implements req.changearchive.540af75d581b
func archiveCommand(parsed options, stdout, stderr io.Writer) int {
	mode, err := selectArchiveMode(parsed)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	eligibility, err := ComputeArchiveEligibility(parsed.root, parsed.changeID)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if mode == approveShow {
		renderArchiveEligibility(stdout, parsed.json, eligibility)
		return resultExitCode(eligibility.Eligible)
	}
	expected := parsed.expectDigest
	if mode == approveInteractively {
		renderArchiveEligibility(stdout, false, eligibility)
		if !eligibility.Eligible {
			return 1
		}
		_, _ = fmt.Fprintf(stdout, "Archive %s at %s? [y/N] ", eligibility.Change, eligibility.Digest)
		reader := bufio.NewScanner(standardInput)
		if !reader.Scan() || !strings.EqualFold(strings.TrimSpace(reader.Text()), "y") {
			_, _ = fmt.Fprintln(stdout, "Nothing archived.")
			return 0
		}
		expected = eligibility.Digest
	}
	approver, email := gitIdentity(parsed.root, parsed.approver)
	if approver == "" {
		return writeCommandError(stderr, errors.New("no archiver: set git config user.name or pass --by NAME"))
	}
	result, err := ArchiveChange(ArchiveRequest{
		Root: parsed.root, Change: parsed.changeID, ExpectedDigest: expected,
		Actor: ArchiveActor{
			Reviewer: approver, Email: email, Via: choose(mode == approveConfirmedInChat, viaAgentConfirmed, viaCLI),
		},
	})
	return renderArchiveResult(stdout, stderr, parsed.json, result, err)
}

// renderArchiveEligibility prints the archive eligibility: blockers grouped
// by code, each code with what clears it.
//
// @implements req.changearchive.3de4bafac5b3
func renderArchiveEligibility(stdout io.Writer, json bool, eligibility ArchiveEligibility) {
	if json {
		writeMachineJSON(stdout, eligibility)
		return
	}
	if eligibility.Eligible {
		_, _ = fmt.Fprintf(stdout, "✓ %s can be archived\n", eligibility.Change)
	} else {
		_, _ = fmt.Fprintf(stdout, "✗ %s cannot be archived yet: %s\n", eligibility.Change,
			plural(len(eligibility.Blockers), "blocker"))
	}
	for _, group := range archiveBlockerGroups(eligibility.Blockers) {
		_, _ = fmt.Fprintf(stdout, "  %s ×%d\n", group[0].Code, len(group))
		if next := archiveNextSteps[group[0].Code]; next != "" {
			_, _ = fmt.Fprintf(stdout, "    → %s\n", strings.ReplaceAll(next, "{change}", eligibility.Change))
		}
		shown := min(len(group), reportItemLimit)
		for _, blocker := range group[:shown] {
			_, _ = fmt.Fprintf(stdout, "    %s %s\n", choose(blocker.Target == "", "-", blocker.Target),
				blocker.Message)
		}
		if hidden := len(group) - shown; hidden > 0 {
			_, _ = fmt.Fprintf(stdout, "    … %d more (--json)\n", hidden)
		}
	}
	_, _ = fmt.Fprintf(stdout, "Review digest: %s\n", eligibility.Digest)
}

// archiveNextSteps says, per blocker code, what clears it. The tests and UI
// captures run where the archive runs, because their results stay in the
// gitignored artifacts directory; the implementation review comes after
// them, because it covers their results.
var archiveNextSteps = map[string]string{
	blockerPlanUnapproved:    "a person approves the plan: `stele approve --change {change}`",
	blockerPlanApprovalStale: "a person approves the plan again: `stele approve --change {change}`",
	blockerEvidenceFailed: "fix the code or test, then run `stele test --change {change}` " +
		"(UI scopes: `stele ui capture --change {change}`)",
	blockerEvidenceNotRun: "run `stele test --change {change}` (UI scopes: `stele ui capture --change {change}`) " +
		"on this machine; runs are stored in artifacts/, which Git does not share",
	blockerEvidenceStale: "run `stele test --change {change}` again",
	blockerCheckFailed:   "`stele check --change {change}` lists these findings",
	blockerReviewMissing: "after the tests pass, a person approves the implementation review in the browser: " +
		"`stele open --change {change} --phase implementation`; no terminal command records it",
	blockerReviewStale: "the change or its results changed after the review; approve it again in " +
		"`stele open --change {change} --phase implementation`",
	blockerReviewChangesRequired: "address the requested changes, then approve the review again in `stele open`",
	blockerWorktreeDirty:         "commit these paths",
}

// archiveBlockerGroups groups blockers by code, in the order the codes first
// appear.
func archiveBlockerGroups(blockers []ArchiveBlocker) [][]ArchiveBlocker {
	groups := make([][]ArchiveBlocker, 0)
	index := map[string]int{}
	for _, blocker := range blockers {
		position, seen := index[blocker.Code]
		if !seen {
			position = len(groups)
			index[blocker.Code] = position
			groups = append(groups, nil)
		}
		groups[position] = append(groups[position], blocker)
	}
	return groups
}

func renderArchiveResult(stdout, stderr io.Writer, json bool, result ArchiveResult, err error) int {
	var conflict *ReviewConflict
	var blocked *ArchiveBlockedError
	switch {
	case errors.As(err, &conflict):
		_, _ = fmt.Fprintf(stderr, "stele: the change changed since its digest was shown; nothing archived. "+
			"Current digest: %s\n", conflict.CurrentDigest)
		return 1
	case errors.As(err, &blocked):
		renderArchiveEligibility(stdout, json, blocked.Eligibility)
		return 1
	case err != nil:
		return writeCommandError(stderr, err)
	case json:
		writeMachineJSON(stdout, result)
	default:
		_, _ = fmt.Fprintf(stdout, "✓ archived %s to %s by %s (via %s)\n", result.Change, result.ArchiveDir,
			result.Actor.Reviewer, result.Actor.Via)
		for _, path := range result.Specs {
			_, _ = fmt.Fprintf(stdout, "  updated %s\n", path)
		}
		_, _ = fmt.Fprintln(stdout, "Review and commit the archive; nothing was committed.")
	}
	return 0
}
