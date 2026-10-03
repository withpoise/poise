package stele

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// summaryCounts states how many entries a decision covers, by state and level.
func summaryCounts(candidates []pendingEntry) string {
	return entryCounts(candidates, "to decide")
}

// entryCounts states how many entries there are, by state and level.
func entryCounts(candidates []pendingEntry, verb string) string {
	states := map[string]int{}
	levels := map[string]int{}
	for _, candidate := range candidates {
		states[candidate.state]++
		levels[candidate.evidence().Level]++
	}
	parts := make([]string, 0, 2)
	for _, state := range []string{"unapproved", "stale"} {
		if states[state] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", states[state], state))
		}
	}
	byLevel := make([]string, 0, len(evidenceLevels))
	for _, level := range evidenceLevels {
		if levels[level] > 0 {
			byLevel = append(byLevel, fmt.Sprintf("%d %s", levels[level], level))
		}
	}
	return fmt.Sprintf("%d %s %s: %s · %s", len(candidates), choose(len(candidates) == 1, "entry", "entries"),
		verb, strings.Join(parts, ", "), strings.Join(byLevel, ", "))
}

// renderApprovalSummary prints the selected pending entries grouped by
// capability, requirement, and scenario, the review digest, and the command
// that approves exactly what was shown.
//
// @implements req.planapproval.6a6a86f7f8e4
func renderApprovalSummary(output io.Writer, parsed options, view decisionView) {
	scope := scopeFlagOf(parsed)
	if len(view.candidates) == 0 {
		_, _ = fmt.Fprintf(output, "No pending or stale evidence entries to decide in %s.\n",
			strings.TrimPrefix(scope, "--"))
		return
	}
	_, _ = fmt.Fprintf(output, "Plan approval, %s\n%s\n", strings.TrimPrefix(scope, "--"),
		summaryCounts(view.candidates))
	byScenario := make(map[string][]pendingEntry)
	for _, candidate := range view.candidates {
		byScenario[candidate.scenario.ID] = append(byScenario[candidate.scenario.ID], candidate)
	}
	capability := ""
	for _, requirementID := range view.loaded.order {
		requirement := view.loaded.requirements[requirementID]
		shown := false
		for _, scenario := range requirement.Scenarios {
			entries := byScenario[scenario.ID]
			if len(entries) == 0 {
				continue
			}
			if name := view.scope.spec().Capability(view.scope, scenario.Source.Path); name != capability {
				capability = name
				_, _ = fmt.Fprintf(output, "\n%s · %s\n", name, scenario.Source.Path)
			}
			if !shown {
				_, _ = fmt.Fprintf(output, "  Requirement: %s (%s)\n", requirement.Title, requirement.ID)
				shown = true
			}
			writeSummaryScenario(output, scenario, entries, view.previous)
		}
	}
	_, _ = fmt.Fprintf(output, "\nReview digest: %s\n", view.snapshot.Digest)
	_, _ = fmt.Fprintf(output, "Approve exactly these entries: stele approve %s%s --all --expect-digest %s\n",
		scope, filterFlags(parsed), view.snapshot.Digest)
}

// writeSummaryScenario prints one scenario's wording and its selected entries.
func writeSummaryScenario(
	output io.Writer,
	scenario Scenario,
	entries []pendingEntry,
	previous map[string]*ReviewApprovedContent,
) {
	_, _ = fmt.Fprintf(output, "    Scenario: %s (%s)\n", scenario.Title, scenario.ID)
	for line := range strings.SplitSeq(strings.TrimSpace(scenario.Body), "\n") {
		if strings.TrimSpace(line) != "" {
			_, _ = fmt.Fprintf(output, "      %s\n", strings.TrimSpace(line))
		}
	}
	for _, entry := range entries {
		evidence := entry.evidence()
		mark := choose(entry.state == "stale", "~", "○")
		target := choose(evidence.Target != "", " · "+evidence.Target, "")
		_, _ = fmt.Fprintf(output, "      %s %s · %s%s · %s\n", mark, evidence.ID, evidence.Level, target, entry.state)
		_, _ = fmt.Fprintf(output, "          Rationale: %s\n", evidence.Rationale)
		if evidence.Placement != "" {
			_, _ = fmt.Fprintf(output, "          Placement: %s (advisory)\n", evidence.Placement)
		}
		if entry.state == "stale" {
			writeApprovedAs(output, "          ", entry.scenario, *evidence, previous[evidence.ID])
		}
	}
}

// writeApprovedAs prints what a stale entry was approved as, next to the
// current content, or that the earlier content was not recorded.
//
// @implements req.planapproval.c1c01cb997f8
func writeApprovedAs(
	output io.Writer,
	indent string,
	scenario Scenario,
	evidence EvidenceEntry,
	previous *ReviewApprovedContent,
) {
	if previous == nil {
		_, _ = fmt.Fprintf(output, "%sChanged since approval; the earlier content was not recorded.\n", indent)
		return
	}
	_, _ = fmt.Fprintf(output, "%sChanged since approval (decision %s):\n", indent, previous.Decision)
	fields := []struct{ name, was, now string }{
		{"Level", previous.Level, evidence.Level},
		{"Target", previous.Target, evidence.Target},
		{"Rationale", previous.Rationale, evidence.Rationale},
	}
	for _, field := range fields {
		if field.was != field.now {
			_, _ = fmt.Fprintf(output, "%s  %s was: %s\n%s  %s now: %s\n", indent, field.name, field.was, indent,
				field.name, field.now)
		}
	}
	if current := normalizedScenarioText(scenario); current != previous.ScenarioText {
		_, _ = fmt.Fprintf(output, "%s  Scenario wording: %s\n", indent, wordDiff(previous.ScenarioText, current))
	}
}

// filterFlags repeats a command line's selection options.
func filterFlags(parsed options) string {
	var flags strings.Builder
	for _, group := range []struct {
		name   string
		values []string
	}{
		{"requirement", parsed.requirementIDs},
		{"scenario", parsed.scenarioIDs},
		{"evidence", parsed.evidenceIDs},
		{"level", parsed.levels},
		{"capability", parsed.capabilities},
		{"target", parsed.approveTargets},
	} {
		for _, value := range group.values {
			_, _ = fmt.Fprintf(&flags, " --%s %s", group.name, value)
		}
	}
	return flags.String()
}

// wordDiff marks the words removed from before as [-words-] and the words
// added in after as {+words+}, over their longest common subsequence.
//
// @implements req.planapproval.c1c01cb997f8
func wordDiff(before, after string) string {
	old, updated := strings.Fields(before), strings.Fields(after)
	common := make([][]int, len(old)+1)
	for index := range common {
		common[index] = make([]int, len(updated)+1)
	}
	for i := range slices.Backward(old) {
		for j := range slices.Backward(updated) {
			if old[i] == updated[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	var parts []string
	var removed, added []string
	flush := func() {
		if len(removed) > 0 {
			parts = append(parts, "[-"+strings.Join(removed, " ")+"-]")
		}
		if len(added) > 0 {
			parts = append(parts, "{+"+strings.Join(added, " ")+"+}")
		}
		removed, added = nil, nil
	}
	i, j := 0, 0
	for i < len(old) || j < len(updated) {
		switch {
		case i < len(old) && j < len(updated) && old[i] == updated[j]:
			flush()
			parts = append(parts, old[i])
			i, j = i+1, j+1
		case j == len(updated) || (i < len(old) && common[i+1][j] >= common[i][j+1]):
			removed = append(removed, old[i])
			i++
		default:
			added = append(added, updated[j])
			j++
		}
	}
	flush()
	return strings.Join(parts, " ")
}
