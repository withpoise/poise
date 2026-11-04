package stele

import (
	"fmt"
	"strings"
)

// The states of a design coverage cell.
const (
	coveragePresent         = "present"
	coverageMissingRequired = "missing-required"
	coverageMissingOptional = "missing-optional"
	coverageNotApplicable   = "not-applicable"
)

// uiCoverageUnavailable says why a scope has no matrix.
const uiCoverageUnavailable = "no inventory yet; design coverage is available after stele ui discover runs"

// UiDesignCoverage is the design coverage matrix of one UI scope: a row per
// inventory member, a column per planned variant, the removed members, and
// for a flow the recording row. Without an inventory it carries only why
// coverage is unavailable.
type UiDesignCoverage struct {
	Scope       string                 `json:"scope"`
	Behavior    []string               `json:"behavior"`
	Unavailable string                 `json:"unavailable,omitempty"`
	Variants    []UiCoverageVariant    `json:"variants,omitempty"`
	Rows        []UiCoverageRow        `json:"rows,omitempty"`
	Removed     []UiCoverageRemovedRow `json:"removed,omitempty"`
	Recording   *UiCoverageRecording   `json:"recording,omitempty"`
	Counts      *UiCoverageCounts      `json:"counts,omitempty"`
}

// UiCoverageVariant is one column: a planned variant, the policy for a
// missing design, and where that policy comes from.
type UiCoverageVariant struct {
	Key          string `json:"key"`
	Policy       string `json:"policy"`
	PolicySource string `json:"policySource"`
}

// UiCoverageRow is one member of the current inventory with its cells and
// its change against the approved snapshot.
type UiCoverageRow struct {
	Key           string           `json:"key"`
	Kind          string           `json:"kind"`
	Order         int              `json:"order,omitempty"`
	Title         string           `json:"title"`
	Change        string           `json:"change,omitempty"`
	ApprovedOrder int              `json:"approvedOrder,omitempty"`
	Cells         []UiCoverageCell `json:"cells"`
}

// UiCoverageCell is one member and variant: its state, its design or
// not-applicable reason, and in the implementation phase its captures.
type UiCoverageCell struct {
	Variant  string            `json:"variant"`
	State    string            `json:"state"`
	Reason   string            `json:"reason,omitempty"`
	Design   *UiCoverageDesign `json:"design,omitempty"`
	Captures []UiReviewCapture `json:"captures,omitempty"`
}

// UiCoverageDesign is the design of a present cell. MemberWide marks a
// member's single design that serves every variant without its own.
type UiCoverageDesign struct {
	Locator    string      `json:"locator"`
	Selector   string      `json:"selector,omitempty"`
	Digest     string      `json:"digest"`
	Thumbnail  *UiMediaRef `json:"thumbnail,omitempty"`
	MemberWide bool        `json:"memberWide,omitempty"`
}

// UiCoverageRemovedRow is an approved member the current inventory lacks.
type UiCoverageRemovedRow struct {
	Key   string `json:"key"`
	Kind  string `json:"kind"`
	Order int    `json:"order,omitempty"`
	Title string `json:"title"`
}

// UiCoverageRecording is a flow's recording row: the flow's design source
// and a cell per variant.
type UiCoverageRecording struct {
	Design UiDesign                  `json:"design"`
	Cells  []UiCoverageRecordingCell `json:"cells"`
}

// UiCoverageRecordingCell lists the checkpoints whose recording the
// inventory plans for a variant, and in the implementation phase those
// recording captures.
type UiCoverageRecordingCell struct {
	Variant     string            `json:"variant"`
	State       string            `json:"state"`
	Checkpoints []string          `json:"checkpoints,omitempty"`
	Captures    []UiReviewCapture `json:"captures,omitempty"`
}

// UiCoverageCounts is the number of member cells in each state.
type UiCoverageCounts struct {
	Present         int `json:"present"`
	MissingRequired int `json:"missingRequired"`
	MissingOptional int `json:"missingOptional"`
	NotApplicable   int `json:"notApplicable"`
}

// coveragePolicy resolves a variant's policy: the scope's value for the
// variant, else the scope's, else the project's, else optional. It returns
// the policy and where it comes from.
//
// @implements req.designcoverage.b9137b924c6e
func coveragePolicy(config *UiConfig, scope UiScope, variant string) (string, string) {
	if policy := scope.DesignCoverage; policy != nil {
		if value := policy.Variants[variant]; value != "" {
			return value, "scope variant"
		}
		if policy.Missing != "" {
			return policy.Missing, "scope"
		}
	}
	if missing := config.designCoverageMissing(); missing != "" {
		return missing, "project"
	}
	return "optional", "default"
}

// designCoverage derives a scope's matrix from its stored inventories only:
// it runs no adapter and fetches no design. The implementation phase joins
// the judged captures into the cells without changing their states. A
// member selection narrows the rows and drops the recording row.
//
// @implements req.designcoverage.ead23c685814
// @implements req.designcoverage.5fbdc4497a24
func designCoverage(state *uiScopeState, config *UiConfig, phase string, members map[string]bool) UiDesignCoverage {
	scope := state.scope
	coverage := UiDesignCoverage{Scope: scope.ID, Behavior: scope.linkedBehavior()}
	if state.current == nil {
		coverage.Unavailable = uiCoverageUnavailable
		return coverage
	}
	selected := func(key string) bool { return len(members) == 0 || members[scope.ID+"."+key] }
	counts := &UiCoverageCounts{}
	coverage.Counts, coverage.Rows, coverage.Variants = counts, []UiCoverageRow{}, []UiCoverageVariant{}
	for _, variant := range scope.Variants {
		policy, source := coveragePolicy(config, scope, variant.Key)
		coverage.Variants = append(coverage.Variants, UiCoverageVariant{variant.Key, policy, source})
	}
	for _, member := range state.current.Members {
		if !selected(member.Key) {
			continue
		}
		row := coverageRow(state, member)
		for _, variant := range coverage.Variants {
			cell := coverageCell(member, variant)
			if phase == reviewPhaseImplementation {
				cell.Captures = cellCaptures(state, member.Key, variant.Key, "")
			}
			counts.add(cell.State)
			row.Cells = append(row.Cells, cell)
		}
		coverage.Rows = append(coverage.Rows, row)
	}
	for _, member := range inventoryMembers(state.approved) {
		if _, kept := state.current.member(member.Key); !kept && selected(member.Key) {
			coverage.Removed = append(coverage.Removed, UiCoverageRemovedRow{
				Key: member.Key, Kind: member.Kind, Order: member.Order, Title: member.Title,
			})
		}
	}
	if scope.Kind == "flow" && len(members) == 0 {
		coverage.Recording = recordingRow(state, phase)
	}
	return coverage
}

// coverageRow is a member's row with its change against the approved
// snapshot: added, moved with its approved position, or changed.
func coverageRow(state *uiScopeState, member UiInventoryMember) UiCoverageRow {
	row := UiCoverageRow{
		Key: member.Key, Kind: member.Kind, Order: member.Order, Title: member.Title, Cells: []UiCoverageCell{},
	}
	switch {
	case contains(state.delta.Added, member.Key):
		row.Change = "added"
	case contains(state.delta.Moved, member.Key):
		approved, _ := state.approved.member(member.Key)
		row.Change, row.ApprovedOrder = "moved", approved.Order
	case contains(state.delta.Changed, member.Key):
		row.Change = "changed"
	}
	return row
}

// coverageCell classifies one member and variant. A variant's own
// declaration takes precedence over a member-wide design; the scope's own
// design source never makes a cell present.
func coverageCell(member UiInventoryMember, variant UiCoverageVariant) UiCoverageCell {
	cell := UiCoverageCell{Variant: variant.Key}
	declared, hasDeclaration := member.Designs[variant.Key]
	switch {
	case member.Variants[variant.Key] == nil:
		cell.State = coverageNotApplicable
	case hasDeclaration && declared.NotApplicable != "":
		cell.State, cell.Reason = coverageNotApplicable, declared.NotApplicable
	case hasDeclaration:
		cell.State = coveragePresent
		cell.Design = &UiCoverageDesign{
			Locator: declared.Locator, Selector: declared.Selector, Digest: declared.Digest,
			Thumbnail: declared.Thumbnail,
		}
	case member.Design != nil:
		cell.State = coveragePresent
		cell.Design = &UiCoverageDesign{Locator: member.Design.Ref, Digest: member.Design.Digest, MemberWide: true}
	case variant.Policy == "required":
		cell.State = coverageMissingRequired
	default:
		cell.State = coverageMissingOptional
	}
	return cell
}

func (counts *UiCoverageCounts) add(state string) {
	switch state {
	case coveragePresent:
		counts.Present++
	case coverageMissingRequired:
		counts.MissingRequired++
	case coverageMissingOptional:
		counts.MissingOptional++
	default:
		counts.NotApplicable++
	}
}

// cellCaptures lists the judged captures of a member and variant, of one
// kind when kind is set, as the UI verdict judged them.
func cellCaptures(state *uiScopeState, member, variant, kind string) []UiReviewCapture {
	var captures []UiReviewCapture
	for _, capture := range state.captures {
		if capture.capture.Member == member && capture.capture.Variant == variant &&
			(kind == "" || capture.capture.Kind == kind) {
			captures = append(captures, reviewCapture(capture))
		}
	}
	return captures
}

// recordingRow lists per variant the checkpoints whose recording the current
// inventory plans. A variant without one is not applicable.
func recordingRow(state *uiScopeState, phase string) *UiCoverageRecording {
	design := state.scope.Design
	design.Locator = state.locator
	row := &UiCoverageRecording{Design: design, Cells: []UiCoverageRecordingCell{}}
	for _, variant := range state.scope.Variants {
		cell := UiCoverageRecordingCell{Variant: variant.Key, State: coverageNotApplicable}
		for _, member := range state.current.Members {
			if contains(member.Variants[variant.Key], "recording") {
				cell.State = coveragePresent
				cell.Checkpoints = append(cell.Checkpoints, member.Key)
				if phase == reviewPhaseImplementation {
					cell.Captures = append(cell.Captures, cellCaptures(state, member.Key, variant.Key, "recording")...)
				}
			}
		}
		row.Cells = append(row.Cells, cell)
	}
	return row
}

// designMissingDiagnostics reports each missing-required cell of a scope as
// UI_DESIGN_MISSING, in both stages. Optional gaps are never findings.
//
// @implements req.designcoverage.b9137b924c6e
func designMissingDiagnostics(state *uiScopeState, config *UiConfig) []Diagnostic {
	diagnostics := make([]Diagnostic, 0)
	coverage := designCoverage(state, config, reviewPhasePlan, nil)
	for _, gap := range coverage.requiredGaps() {
		diagnostics = append(diagnostics, diagnostic("UI_DESIGN_MISSING", "error",
			fmt.Sprintf("UI scope %s has no design for member %s in variant %s, which the %s policy requires.",
				state.scope.ID, gap.member, gap.variant, gap.source),
			state.source, state.scope.extra.line, state.scope.ID))
	}
	return diagnostics
}

// coverageGap is one missing-required cell with the source of its policy.
type coverageGap struct {
	member, variant, source string
}

// requiredGaps lists the missing-required cells in row and variant order.
func (coverage UiDesignCoverage) requiredGaps() []coverageGap {
	sources := make(map[string]string, len(coverage.Variants))
	for _, variant := range coverage.Variants {
		sources[variant.Key] = variant.PolicySource
	}
	gaps := make([]coverageGap, 0)
	for _, row := range coverage.Rows {
		for _, cell := range row.Cells {
			if cell.State == coverageMissingRequired {
				gaps = append(gaps, coverageGap{row.Key, cell.Variant, sources[cell.Variant]})
			}
		}
	}
	return gaps
}

// withoutCoverageThumbnails drops the thumbnails of a matrix, as the
// verification report carries it.
func withoutCoverageThumbnails(coverage UiDesignCoverage) UiDesignCoverage {
	rows := make([]UiCoverageRow, 0, len(coverage.Rows))
	for _, row := range coverage.Rows {
		cells := make([]UiCoverageCell, 0, len(row.Cells))
		for _, cell := range row.Cells {
			if cell.Design != nil && cell.Design.Thumbnail != nil {
				design := *cell.Design
				design.Thumbnail = nil
				cell.Design = &design
			}
			cells = append(cells, cell)
		}
		row.Cells = cells
		rows = append(rows, row)
	}
	if coverage.Rows != nil {
		coverage.Rows = rows
	}
	return coverage
}

// uiCoverageMarks are the terminal marks of coverage states.
var uiCoverageMarks = map[string]string{
	coveragePresent: markPass, coverageMissingRequired: markFail, coverageMissingOptional: "○",
	coverageNotApplicable: "–",
}

// renderDesignCoverage prints a matrix: its counts, one line per row with a
// mark and state per variant, the recording row, each removed row, and one
// line per missing-required cell with the policy that requires it.
//
// @implements req.designcoverage.b1c072b65888
func renderDesignCoverage(out *strings.Builder, coverage UiDesignCoverage, style reportStyle) {
	if coverage.Unavailable != "" {
		fmt.Fprintf(out, "  %s %s\n", pad("coverage", 11), coverage.Unavailable)
		return
	}
	policies := make([]string, 0, len(coverage.Variants))
	for _, variant := range coverage.Variants {
		policies = append(policies, variant.Key+" "+variant.Policy)
	}
	counts := coverage.Counts
	fmt.Fprintf(out, "  %s %d present · %d missing-required · %d missing-optional · %d not-applicable (%s)\n",
		pad("coverage", 11), counts.Present, counts.MissingRequired, counts.MissingOptional, counts.NotApplicable,
		strings.Join(policies, ", "))
	for _, row := range coverage.Rows {
		cells := make([]string, 0, len(row.Cells))
		for _, cell := range row.Cells {
			cells = append(cells, coverageCellText(cell, style))
		}
		fmt.Fprintf(out, "    %s  %s\n", coverageRowLabel(row), strings.Join(cells, " · "))
	}
	if recording := coverage.Recording; recording != nil {
		cells := make([]string, 0, len(recording.Cells))
		for _, cell := range recording.Cells {
			text := cell.Variant + " " + style.paint(uiCoverageMarks[cell.State]) + " " + cell.State
			if len(cell.Checkpoints) > 0 {
				text += " (" + strings.Join(cell.Checkpoints, ", ") + ")"
			}
			cells = append(cells, text+captureStates(cell.Captures))
		}
		fmt.Fprintf(out, "    recording  %s · design %s\n", strings.Join(cells, " · "), recording.Design.Locator)
	}
	for _, removed := range coverage.Removed {
		fmt.Fprintf(out, "    %s%s  removed\n", choose(removed.Order > 0, fmt.Sprintf("%d. ", removed.Order), ""),
			removed.Key)
	}
	for _, gap := range coverage.requiredGaps() {
		fmt.Fprintf(out, "  %s missing design %s · %s · %s — required by the %s policy\n", style.paint(markFail),
			coverage.Scope, gap.member, gap.variant, gap.source)
	}
}

func coverageRowLabel(row UiCoverageRow) string {
	label := choose(row.Order > 0, fmt.Sprintf("%d. ", row.Order), "") + row.Key
	switch row.Change {
	case "moved":
		return fmt.Sprintf("%s (moved from %d)", label, row.ApprovedOrder)
	case "":
		return label
	}
	return label + " (" + row.Change + ")"
}

func coverageCellText(cell UiCoverageCell, style reportStyle) string {
	text := cell.Variant + " " + style.paint(uiCoverageMarks[cell.State]) + " " + cell.State
	if cell.Reason != "" {
		text += " (" + cell.Reason + ")"
	}
	return text + captureStates(cell.Captures)
}

// captureStates summarizes a cell's captures as kind and state.
func captureStates(captures []UiReviewCapture) string {
	if len(captures) == 0 {
		return ""
	}
	states := make([]string, 0, len(captures))
	for _, capture := range captures {
		states = append(states, capture.Kind+" "+capture.State)
	}
	return " [" + strings.Join(states, ", ") + "]"
}
