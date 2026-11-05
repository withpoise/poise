package stele

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

const uiReviewVersion = 1

// UiReviewV1 is the phase-aware UI review view that review surfaces consume.
// The plan phase shows what a reviewer approves; the implementation phase
// adds surfaces, producers, captures, and the separate behavioral evidence.
type UiReviewV1 struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Scope         UiReviewScopeRef      `json:"scope"`
	Phase         string                `json:"phase"`
	Digest        string                `json:"digest"`
	Verdict       string                `json:"verdict,omitempty"`
	UiScopes      []UiReviewScope       `json:"uiScopes"`
	Unavailable   []UiReviewUnavailable `json:"unavailable,omitempty"`
}

// UiReviewScopeRef names the change or the current specifications.
type UiReviewScopeRef struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

// UiReviewBehavior is one linked requirement or scenario.
type UiReviewBehavior struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
}

// UiReviewApproval is a mapping's approval state: approved, pending, or
// stale, with the record when there is one.
type UiReviewApproval struct {
	State    string `json:"state"`
	Approver string `json:"approver,omitempty"`
	Date     string `json:"date,omitempty"`
	Via      string `json:"via,omitempty"`
}

// UiReviewInventory summarizes a scope's inventories: where the current one
// comes from, the digests, the member delta, and the last refresh.
type UiReviewInventory struct {
	Source         string           `json:"source"`
	Members        int              `json:"members"`
	ApprovedDigest string           `json:"approvedDigest,omitempty"`
	CurrentDigest  string           `json:"currentDigest,omitempty"`
	Delta          UiInventoryDelta `json:"delta"`
	Refresh        *UiRefreshRecord `json:"refresh,omitempty"`
}

// UiReviewCapture is one capture of a member in the implementation phase.
// Member names the member of a preview capture, which is listed apart.
type UiReviewCapture struct {
	ID            string      `json:"id"`
	Member        string      `json:"member,omitempty"`
	Variant       string      `json:"variant"`
	Kind          string      `json:"kind"`
	State         string      `json:"state"`
	Current       bool        `json:"current"`
	Revision      string      `json:"revision,omitempty"`
	Reason        string      `json:"reason,omitempty"`
	Findings      []UiFinding `json:"findings,omitempty"`
	Expected      *UiMediaRef `json:"expected,omitempty"`
	Actual        *UiMediaRef `json:"actual,omitempty"`
	Diff          *UiMediaRef `json:"diff,omitempty"`
	Recording     *UiMediaRef `json:"recording,omitempty"`
	Accessibility *UiMediaRef `json:"accessibility,omitempty"`
	Interaction   *UiMediaRef `json:"interaction,omitempty"`
}

// UiReviewMember is one inventory member: an ordered checkpoint, a surface,
// or a component.
type UiReviewMember struct {
	Key      string            `json:"key"`
	Kind     string            `json:"kind"`
	Order    int               `json:"order,omitempty"`
	Title    string            `json:"title"`
	State    string            `json:"state,omitempty"`
	Captures []UiReviewCapture `json:"captures,omitempty"`
}

// UiReviewLocation is a workspace-relative anchor location.
type UiReviewLocation struct {
	Path     string  `json:"path"`
	Line     int     `json:"line"`
	Selector *string `json:"selector"`
}

// UiReviewEvidence is a linked behavioral evidence entry with its own
// approval and execution state, shown apart from the captures.
type UiReviewEvidence struct {
	ID        string         `json:"id"`
	Level     string         `json:"level"`
	Approval  string         `json:"approval"`
	Execution ExecutionState `json:"execution"`
}

// UiReviewScope is one UI scope of the review.
type UiReviewScope struct {
	ID               string             `json:"id"`
	Kind             string             `json:"kind"`
	Title            string             `json:"title,omitempty"`
	Behavior         []UiReviewBehavior `json:"behavior"`
	Design           UiDesign           `json:"design"`
	Entrypoint       UiEntrypoint       `json:"entrypoint"`
	Target           string             `json:"target,omitempty"`
	Variants         []UiRequestVariant `json:"variants"`
	Approval         UiReviewApproval   `json:"approval"`
	Inventory        UiReviewInventory  `json:"inventory"`
	Members          []UiReviewMember   `json:"members"`
	Verdict          string             `json:"verdict,omitempty"`
	Presents         []UiReviewLocation `json:"presents,omitempty"`
	Producers        []UiReviewLocation `json:"producers,omitempty"`
	BehaviorEvidence []UiReviewEvidence `json:"behaviorEvidence,omitempty"`
	// PreviewCaptures are the scope's preview captures, apart from the
	// counted captures of its members.
	PreviewCaptures []UiReviewCapture `json:"previewCaptures,omitempty"`
	// DesignCoverage is the scope's design coverage matrix for the phase.
	DesignCoverage *UiDesignCoverage `json:"designCoverage,omitempty"`
}

// UiReviewUnavailable names one reason captures are unavailable and how many.
type UiReviewUnavailable struct {
	Reason   string `json:"reason"`
	Captures int    `json:"captures"`
}

var errUISelection = errors.New("unknown UI selection")

// uiReviewSelection keeps the scopes and members a selection names: scope,
// member, requirement, or scenario identities. An empty selection keeps all.
type uiReviewSelection struct {
	scopes  map[string]bool
	members map[string]bool
}

// resolveReviewSelection resolves `stele ui show` selections, and fails for
// an identity that names no scope, member, or linked behavior.
func resolveReviewSelection(model *uiModel, selections []string) (uiReviewSelection, error) {
	selection := uiReviewSelection{scopes: map[string]bool{}, members: map[string]bool{}}
	for _, value := range selections {
		matched := false
		for _, state := range model.selectedScopes() {
			member := strings.TrimPrefix(value, state.scope.ID+".")
			_, isMember := state.current.member(member)
			switch {
			case value == state.scope.ID || contains(state.scope.linkedBehavior(), value):
				selection.scopes[state.scope.ID], matched = true, true
			case member != value && isMember:
				selection.scopes[state.scope.ID], matched = true, true
				selection.members[value] = true
			}
		}
		if !matched {
			return selection, fmt.Errorf("%w: %s names no UI scope, member, requirement, or scenario", errUISelection,
				value)
		}
	}
	return selection, nil
}

// composeUIReview builds the review view of a scope from its report and UI
// model. It is pure: it reads nothing and runs nothing.
//
// @implements req.uiverification.f90c05a7d12f
// @implements req.designcoverage.b1c072b65888
func composeUIReview(report Report, model *uiModel, scope verificationScope, phase string,
	selection uiReviewSelection,
) UiReviewV1 {
	name, kind, _ := scopeName(scope)
	review := UiReviewV1{
		SchemaVersion: uiReviewVersion, Scope: UiReviewScopeRef{ID: name, Kind: kind}, Phase: phase,
		UiScopes: []UiReviewScope{},
	}
	behavior := reportBehavior(report)
	unavailable := make(map[string]int)
	for _, state := range model.selectedScopes() {
		if len(selection.scopes) > 0 && !selection.scopes[state.scope.ID] {
			continue
		}
		view := reviewScope(state, behavior, phase, selection, unavailable)
		coverage := designCoverage(state, model.config, phase, selection.members)
		view.DesignCoverage = &coverage
		review.UiScopes = append(review.UiScopes, view)
	}
	if phase == "implementation" {
		review.Verdict = model.verdict("")
		reasons := make([]string, 0, len(unavailable))
		for reason := range unavailable {
			reasons = append(reasons, reason)
		}
		sort.Strings(reasons)
		for _, reason := range reasons {
			review.Unavailable = append(review.Unavailable, UiReviewUnavailable{reason, unavailable[reason]})
		}
	}
	review.Digest = uiReviewDigest(review)
	return review
}

// uiReviewDigest fingerprints a review without its digest, so a host can
// refuse an action on a view that has changed since it was shown.
func uiReviewDigest(review UiReviewV1) string {
	review.Digest = ""
	content, _ := MarshalDeterministic(review)
	return uiContentDigest(content)
}

// reviewBehavior is what the review needs from the report per identity.
type reviewBehavior struct {
	kind, title string
	execution   ExecutionState
	evidence    map[string]PlannedEvidence
}

// reportBehavior indexes a report's requirements and scenarios.
func reportBehavior(report Report) map[string]reviewBehavior {
	behavior := make(map[string]reviewBehavior)
	for _, requirement := range report.Requirements {
		behavior[requirement.ID] = reviewBehavior{kind: "requirement", title: requirement.Title}
		for _, scenario := range requirement.Scenarios {
			entries := make(map[string]PlannedEvidence)
			for _, entry := range scenario.Evidence {
				entries[entry.ID] = entry
			}
			behavior[scenario.ID] = reviewBehavior{
				kind: "scenario", title: scenario.Title, execution: scenario.Execution, evidence: entries,
			}
		}
	}
	return behavior
}

func reviewScope(state *uiScopeState, behavior map[string]reviewBehavior, phase string,
	selection uiReviewSelection, unavailable map[string]int,
) UiReviewScope {
	scope := state.scope
	design := scope.Design
	design.Locator = state.locator
	view := UiReviewScope{
		ID: scope.ID, Kind: scope.Kind, Title: scope.Title, Behavior: []UiReviewBehavior{}, Design: design,
		Entrypoint: scope.Entrypoint, Target: scope.Target, Variants: requestVariants(scope),
		Approval: UiReviewApproval{State: state.approval}, Members: []UiReviewMember{},
		Inventory: UiReviewInventory{
			Source: "none", ApprovedDigest: inventoryDigestOf(state.approved),
			CurrentDigest: inventoryDigestOf(state.current), Delta: state.delta, Refresh: state.refresh,
		},
	}
	for _, id := range scope.linkedBehavior() {
		found := behavior[id]
		view.Behavior = append(view.Behavior, UiReviewBehavior{ID: id, Kind: found.kind, Title: found.title})
	}
	if approval := scope.Approval; approval != nil {
		view.Approval.Approver, view.Approval.Date = approval.Approver, approval.Date
		view.Approval.Via = presentedProvenance(approval.Via)
	}
	inventory := state.current
	switch {
	case state.discovered:
		view.Inventory.Source = "discovered"
	case state.current != nil:
		view.Inventory.Source = "approved"
	}
	if phase == "implementation" && state.approval == "approved" {
		inventory = state.approved
	}
	if inventory != nil {
		view.Inventory.Members = len(inventory.Members)
		for _, member := range inventory.Members {
			if len(selection.members) > 0 && !selection.members[scope.ID+"."+member.Key] {
				continue
			}
			view.Members = append(view.Members, UiReviewMember{
				Key: member.Key, Kind: member.Kind, Order: member.Order, Title: member.Title, State: member.State,
			})
		}
	}
	if phase == "implementation" {
		addImplementation(&view, state, behavior, unavailable)
		view.PreviewCaptures = reviewPreviews(state, selection)
	}
	return view
}

// reviewPreviews lists a scope's preview captures of the selected members,
// each naming its member.
//
// @implements req.uiverification.77b70cddbee6
func reviewPreviews(state *uiScopeState, selection uiReviewSelection) []UiReviewCapture {
	previews := make([]UiReviewCapture, 0, len(state.previews))
	for _, preview := range state.previews {
		if len(selection.members) > 0 && !selection.members[state.scope.ID+"."+preview.capture.Member] {
			continue
		}
		view := reviewCapture(preview)
		view.Member = preview.capture.Member
		previews = append(previews, view)
	}
	return previews
}

// requestVariants lists a scope's variants with their environments.
func requestVariants(scope UiScope) []UiRequestVariant {
	variants := make([]UiRequestVariant, 0, len(scope.Variants))
	for _, variant := range scope.Variants {
		variants = append(variants, UiRequestVariant{Key: variant.Key, Environment: scope.environment(variant)})
	}
	return variants
}

// addImplementation adds the implementation-phase facts to a scope view: its
// verdict, surfaces and producers, member captures, and the linked
// behavioral evidence with its own state.
func addImplementation(view *UiReviewScope, state *uiScopeState, behavior map[string]reviewBehavior,
	unavailable map[string]int,
) {
	view.Verdict = state.verdict()
	view.Presents = reviewLocations(state.anchorsOf("presents"))
	view.Producers = reviewLocations(state.anchorsOf("captures"))
	for index := range view.Members {
		member := &view.Members[index]
		for _, capture := range state.captures {
			if capture.capture.Member != member.Key {
				continue
			}
			member.Captures = append(member.Captures, reviewCapture(capture))
			if capture.state == "unavailable" {
				unavailable[captureReason(capture)]++
			}
		}
	}
	for _, id := range state.scope.Links.BehaviorEvidence {
		scenario := behavior[baseIdentityOf(id)]
		entry, planned := scenario.evidence[id]
		view.BehaviorEvidence = append(view.BehaviorEvidence, UiReviewEvidence{
			ID: id, Level: levelOf(id), Approval: choose(planned, entry.Approval, "unplanned"),
			Execution: scenario.execution,
		})
	}
}

// reviewCapture is a capture's review entry: its state, its references
// whether or not it is current, and why it did not pass.
func reviewCapture(capture uiCaptureState) UiReviewCapture {
	view := UiReviewCapture{
		ID: capture.capture.ID, Variant: capture.capture.Variant, Kind: capture.capture.Kind, State: capture.state,
		Current: capture.state != "stale", Reason: captureReason(capture), Findings: capture.findings,
	}
	if result := capture.result; result != nil {
		view.Revision = result.Revision
		view.Expected, view.Actual, view.Diff = result.Expected, result.Actual, result.Diff
		view.Recording, view.Accessibility = result.Recording, result.Accessibility
		view.Interaction = result.Interaction
	}
	return view
}

// reviewLocations lists anchor locations once each.
func reviewLocations(anchors []Anchor) []UiReviewLocation {
	locations := make([]UiReviewLocation, 0, len(anchors))
	for _, anchor := range uniqueAnchors(anchors) {
		locations = append(locations, UiReviewLocation{Path: anchor.Path, Line: anchor.Line, Selector: anchor.Selector})
	}
	return locations
}

// uniqueAnchors keeps the first anchor at each location.
func uniqueAnchors(anchors []Anchor) []Anchor {
	unique := make([]Anchor, 0, len(anchors))
	seen := make(map[string]bool)
	for _, anchor := range anchors {
		key := fmt.Sprintf("%s:%d", anchor.Path, anchor.Line)
		if !seen[key] {
			seen[key] = true
			unique = append(unique, anchor)
		}
	}
	return unique
}

// inventoryMembers lists an inventory's members, none without one.
func inventoryMembers(inventory *UiAdapterInventoryV1) []UiInventoryMember {
	if inventory == nil {
		return nil
	}
	return inventory.Members
}

// uiStateMarks are the terminal marks of capture states.
var uiStateMarks = map[string]string{
	"passed": markPass, "failed": markFail, "stale": "~", "unavailable": markWarn, "not-run": "○",
}

// renderUIReview prints a review as plain text: one block per scope and one
// line per capture with workspace-relative references.
//
// @implements req.uiverification.f90c05a7d12f
func renderUIReview(writer io.Writer, review UiReviewV1, style reportStyle) {
	var out strings.Builder
	label := review.Scope.Kind + " " + review.Scope.ID
	if review.Scope.Kind == "specs" {
		label = "current specifications"
	}
	fmt.Fprintf(&out, "stele %s · ui show · %s · %s phase\n", Version, label, review.Phase)
	for _, scope := range review.UiScopes {
		renderReviewScope(&out, scope, style)
	}
	if len(review.Unavailable) > 0 {
		out.WriteString("\nUnavailable providers\n")
		for _, item := range review.Unavailable {
			fmt.Fprintf(&out, "  %s %s (%s)\n", style.paint(markWarn), item.Reason, plural(item.Captures, "capture"))
		}
	}
	if review.Verdict != "" {
		fmt.Fprintf(&out, "\nUI verdict: %s\n", review.Verdict)
	}
	_, _ = io.WriteString(writer, out.String())
}

func renderReviewScope(out *strings.Builder, scope UiReviewScope, style reportStyle) {
	fmt.Fprintf(out, "\n%s  %s%s\n", scope.ID, scope.Kind, choose(scope.Title != "", "  "+scope.Title, ""))
	behavior := make([]string, 0, len(scope.Behavior))
	for _, item := range scope.Behavior {
		behavior = append(behavior, strings.TrimSpace(item.ID+" "+item.Title))
	}
	line := func(name, value string) {
		if value != "" {
			fmt.Fprintf(out, "  %s %s\n", pad(name, 11), value)
		}
	}
	line("behavior", strings.Join(behavior, "; "))
	design := strings.Join(nonEmpty(scope.Design.Provider, scope.Design.Locator,
		choose(scope.Design.Selector != "", "selector "+scope.Design.Selector, ""), scope.Design.Digest), " · ")
	line("design", design)
	line("preview", scope.Design.Preview)
	line("entrypoint", strings.Join(nonEmpty(scope.Entrypoint.Kind+" "+scope.Entrypoint.Ref,
		choose(scope.Target != "", "target "+scope.Target, "")), " · "))
	variants := make([]string, 0, len(scope.Variants))
	for _, variant := range scope.Variants {
		variants = append(variants, variant.Key+" ("+environmentText(variant.Environment)+")")
	}
	line("variants", strings.Join(variants, "; "))
	line("approval", strings.Join(nonEmpty(scope.Approval.State,
		choose(scope.Approval.Approver != "", "by "+scope.Approval.Approver, ""),
		choose(scope.Approval.Date != "", "on "+scope.Approval.Date, ""),
		choose(scope.Approval.Via != "", "via "+presentedProvenance(scope.Approval.Via), "")), " "))
	line("inventory", inventoryText(scope.Inventory))
	if refresh := scope.Inventory.Refresh; refresh != nil && refresh.Status != "current" {
		line("refresh", refresh.Status+" — "+refresh.Reason)
	}
	if scope.DesignCoverage != nil {
		renderDesignCoverage(out, *scope.DesignCoverage, style)
	}
	for _, location := range scope.Presents {
		line("presents", fmt.Sprintf("%s:%d %s", location.Path, location.Line, pointerValue(location.Selector)))
	}
	for _, location := range scope.Producers {
		line("captures", fmt.Sprintf("%s:%d %s", location.Path, location.Line, pointerValue(location.Selector)))
	}
	for _, evidence := range scope.BehaviorEvidence {
		outcome := strings.ReplaceAll(evidence.Execution.Outcome, "-", " ")
		line("evidence", fmt.Sprintf("%s %s (%s)", evidence.ID, outcome, evidence.Approval))
	}
	for _, member := range scope.Members {
		order := choose(member.Order > 0, fmt.Sprintf("%d. ", member.Order), "")
		fmt.Fprintf(out, "  %s%s  %s  %s\n", order, member.Key, member.Kind, member.Title)
		for _, capture := range member.Captures {
			fmt.Fprintf(out, "    %s\n", strings.TrimRight(captureLine(capture, style), " "))
		}
	}
	if len(scope.PreviewCaptures) > 0 {
		fmt.Fprintf(out, "  Preview captures (%s)\n", choose(scope.Approval.State == "approved",
			"not counted in the UI verdict", "mapping not approved"))
		for _, capture := range scope.PreviewCaptures {
			capture.Variant = capture.Member + " · " + capture.Variant
			fmt.Fprintf(out, "    %s\n", strings.TrimRight(captureLine(capture, style), " "))
		}
	}
}

// captureLine is one capture: its mark and state, variant and kind, its
// references, and why it did not pass.
func captureLine(capture UiReviewCapture, style reportStyle) string {
	parts := []string{
		style.paint(uiStateMarks[capture.State]) + " " + pad(capture.State, 11),
		capture.Variant + " · " + capture.Kind,
	}
	for _, reference := range []struct {
		name  string
		media *UiMediaRef
	}{
		{"expected", capture.Expected},
		{"actual", capture.Actual},
		{"diff", capture.Diff},
		{"recording", capture.Recording},
		{"accessibility", capture.Accessibility},
		{"interaction", capture.Interaction},
	} {
		if reference.media != nil {
			parts = append(parts, reference.name+" "+reference.media.Ref)
		}
	}
	if capture.Reason != "" {
		parts = append(parts, "— "+capture.Reason)
	}
	for _, finding := range capture.Findings {
		parts = append(parts, "— "+finding.Code+": "+finding.Message)
	}
	return strings.Join(parts, "  ")
}

// environmentText renders an environment's set values.
func environmentText(environment UiEnvironment) string {
	parts := make([]string, 0, 5)
	for _, field := range []struct{ name, value string }{
		{"theme", environment.Theme},
		{"device", environment.Device},
		{"locale", environment.Locale},
		{"fixture", environment.Fixture},
		{"platform", environment.Platform},
	} {
		if field.value != "" {
			parts = append(parts, field.name+" "+field.value)
		}
	}
	if environment.Viewport != nil {
		parts = append(parts, "viewport "+viewportText(environment.Viewport))
	}
	return choose(len(parts) > 0, strings.Join(parts, ", "), "defaults")
}

// inventoryText summarizes an inventory and its member delta.
func inventoryText(inventory UiReviewInventory) string {
	if inventory.Source == "none" {
		return "not discovered"
	}
	parts := []string{plural(inventory.Members, "member"), inventory.Source + " " + inventory.CurrentDigest}
	if inventory.ApprovedDigest != "" && inventory.ApprovedDigest != inventory.CurrentDigest {
		parts = append(parts, "approved "+inventory.ApprovedDigest)
	}
	if summary := inventory.Delta.summary(); summary != "" {
		parts = append(parts, summary)
	}
	return strings.Join(parts, " · ")
}

// nonEmpty drops empty values.
func nonEmpty(values ...string) []string {
	kept := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			kept = append(kept, value)
		}
	}
	return kept
}
