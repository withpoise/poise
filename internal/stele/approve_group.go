package stele

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// groupedReviewHint is the number of entries above which the per-entry
// review names the grouped review.
const groupedReviewHint = 20

// approvalGroup is one group of the grouped review: its title and its
// entries in specification order.
type approvalGroup struct {
	title   string
	entries []pendingEntry
}

// selectGroupedMode validates `stele approve --group`: the read-only
// overview with --show, otherwise the grouped review in a terminal.
//
// @implements req.planapproval.4df8660d10cd
func selectGroupedMode(parsed options) (approvalMode, error) {
	switch {
	case !slices.Contains(approvalGroupKeys, parsed.group):
		return 0, fmt.Errorf("unknown --group %q; use capability, requirement, scenario, level, or target",
			parsed.group)
	case parsed.all || parsed.yes || parsed.confirmedInChat || parsed.expectDigest != "" || len(parsed.skipIDs) > 0:
		return 0, errors.New("--group decides one group at a time in a terminal, or with --show only prints; " +
			"it cannot be combined with --all, --yes, --confirmed-in-chat, --expect-digest, or --skip")
	case parsed.show:
		return approveShow, nil
	case !inputIsTerminal():
		return 0, errors.New("--group needs an interactive terminal; add --show to print the groups")
	}
	return approveGrouped, nil
}

// orderedCandidates lists a view's entries in specification order:
// requirement, then scenario, then plan order.
func orderedCandidates(view decisionView) []pendingEntry {
	byScenario := make(map[string][]pendingEntry)
	for _, candidate := range view.candidates {
		byScenario[candidate.scenario.ID] = append(byScenario[candidate.scenario.ID], candidate)
	}
	ordered := make([]pendingEntry, 0, len(view.candidates))
	for _, requirementID := range view.loaded.order {
		for _, scenario := range view.loaded.requirements[requirementID].Scenarios {
			ordered = append(ordered, byScenario[scenario.ID]...)
		}
	}
	return ordered
}

// approvalGroups groups a view's entries by a key: capabilities,
// requirements, and scenarios in specification order, levels from unit to
// e2e, and targets in the registry's order, by name, with untargeted
// entries last.
//
// @implements req.planapproval.4df8660d10cd
func approvalGroups(view decisionView, key string) []approvalGroup {
	groups := make([]approvalGroup, 0)
	index := make(map[string]int)
	for _, candidate := range orderedCandidates(view) {
		name, title := groupOf(view, key, candidate)
		position, seen := index[name]
		if !seen {
			position = len(groups)
			index[name] = position
			groups = append(groups, approvalGroup{title: title})
		}
		groups[position].entries = append(groups[position].entries, candidate)
	}
	var order []string
	switch key {
	case "level":
		order = evidenceLevels
	case "target":
		order = slices.Sorted(maps.Keys(index))
		if len(order) > 0 && order[0] == "" {
			order = append(order[1:], "")
		}
	default:
		return groups
	}
	sorted := make([]approvalGroup, 0, len(groups))
	for _, name := range order {
		if position, seen := index[name]; seen {
			sorted = append(sorted, groups[position])
		}
	}
	return sorted
}

// groupOf names the group of an entry and gives its title.
func groupOf(view decisionView, key string, candidate pendingEntry) (string, string) {
	evidence := candidate.evidence()
	switch key {
	case "capability":
		name := view.loaded.capabilityOf[candidate.scenario.ID]
		return name, "Capability: " + name
	case "requirement":
		requirement := view.loaded.requirements[view.loaded.requirementOf[candidate.scenario.ID]]
		return requirement.ID, fmt.Sprintf("Requirement: %s (%s)", requirement.Title, requirement.ID)
	case "scenario":
		return candidate.scenario.ID, fmt.Sprintf("Scenario: %s (%s)", candidate.scenario.Title, candidate.scenario.ID)
	case "level":
		return evidence.Level, "Level: " + evidence.Level
	}
	return evidence.Target, "Target: " + choose(evidence.Target != "", evidence.Target, "(none)")
}

// renderGroupOverview prints one line per group with its counts, every stale
// entry with what changed, the review digest, and the approving command.
//
// @implements req.planapproval.4df8660d10cd
func renderGroupOverview(output io.Writer, parsed options, view decisionView) {
	scope := scopeFlagOf(parsed)
	if len(view.candidates) == 0 {
		_, _ = fmt.Fprintf(output, "No pending or stale evidence entries to decide in %s.\n",
			strings.TrimPrefix(scope, "--"))
		return
	}
	_, _ = fmt.Fprintf(output, "Plan approval by %s, %s\n%s\n", parsed.group, strings.TrimPrefix(scope, "--"),
		summaryCounts(view.candidates))
	for _, group := range approvalGroups(view, parsed.group) {
		_, _ = fmt.Fprintf(output, "\n%s\n  %s\n", group.title, summaryCounts(group.entries))
		for _, entry := range group.entries {
			if entry.state == "stale" {
				writeGroupEntry(output, entry, view.previous)
			}
		}
	}
	_, _ = fmt.Fprintf(output, "\nReview digest: %s\n", view.snapshot.Digest)
	_, _ = fmt.Fprintf(output, "Approve exactly these entries: stele approve %s%s --all --expect-digest %s\n",
		scope, filterFlags(parsed), view.snapshot.Digest)
}

// writeGroupEntry prints one entry of a group on a line, its rationale, and
// for a stale entry what changed since its approval.
func writeGroupEntry(output io.Writer, entry pendingEntry, previous map[string]*ReviewApprovedContent) {
	evidence := entry.evidence()
	target := choose(evidence.Target != "", " · "+evidence.Target, "")
	_, _ = fmt.Fprintf(output, "  %s %s · %s · %s%s · %s\n      Rationale: %s\n",
		choose(entry.state == "stale", "~", "○"), evidence.ID, entry.scenario.Title, evidence.Level, target,
		entry.state, evidence.Rationale)
	if entry.state == "stale" {
		writeApprovedAs(output, "      ", entry.scenario, *evidence, previous[evidence.ID])
	}
}

// reviewByGroup asks once per group and turns the answers into one explicit
// decision, after a tally and a final yes. It reports whether to record it;
// the end of input records nothing.
//
// @implements req.planapproval.4df8660d10cd
func reviewByGroup(
	reader *bufio.Scanner,
	output io.Writer,
	parsed options,
	view decisionView,
	request *PlanApprovalRequest,
) bool {
	request.AllShown, request.Skip = false, []string{}
	groups := approvalGroups(view, parsed.group)
	if len(groups) == 0 {
		return false
	}
	_, _ = fmt.Fprintf(output, "%s in %d groups\n", summaryCounts(view.candidates), len(groups))
	decide := func(id, answer string) {
		switch answer {
		case "approve":
			request.EvidenceIDs = append(request.EvidenceIDs, id)
		case "reject":
			request.Reject = append(request.Reject, id)
		default:
			request.Skip = append(request.Skip, id)
		}
	}
group:
	for number, group := range groups {
		_, _ = fmt.Fprintf(output, "\n[%d/%d] %s\n  %s\n", number+1, len(groups), group.title,
			summaryCounts(group.entries))
		for _, entry := range group.entries {
			writeGroupEntry(output, entry, view.previous)
		}
		switch answer := askGroupDecision(reader, output, len(group.entries)); answer {
		case "end":
			return false
		case "stop":
			break group
		case "each":
			for _, entry := range group.entries {
				evidence := entry.evidence()
				answer := askDecision(reader, output, entry, *evidence, view.previous[evidence.ID])
				if answer == "end" {
					return false
				}
				decide(evidence.ID, answer)
			}
		default:
			for _, entry := range group.entries {
				decide(entry.evidence().ID, answer)
			}
		}
	}
	return confirmGroupedDecision(reader, output, request)
}

// askGroupDecision reads approve, reject, skip, each, or stop for a group.
func askGroupDecision(reader *bufio.Scanner, output io.Writer, count int) string {
	for {
		_, _ = fmt.Fprintf(output, "Approve all %d, reject all, skip, review each, or stop? [a/r/s/e/q] ", count)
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
		case "e", "each":
			return "each"
		case "q", "stop", "quit":
			return "stop"
		}
	}
}

// confirmGroupedDecision prints the tally and asks once whether to record
// it. A decision without an approval or a rejection is not asked about.
func confirmGroupedDecision(reader *bufio.Scanner, output io.Writer, request *PlanApprovalRequest) bool {
	_, _ = fmt.Fprintf(output, "\nThis decision approves %d, rejects %d, and skips %d entries.\n",
		len(request.EvidenceIDs), len(request.Reject), len(request.Skip))
	if len(request.EvidenceIDs) == 0 && len(request.Reject) == 0 {
		return false
	}
	_, _ = fmt.Fprint(output, "Record this decision? [y/N] ")
	if !reader.Scan() {
		_, _ = fmt.Fprintln(output)
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(reader.Text()))
	return answer == "y" || answer == "yes"
}
