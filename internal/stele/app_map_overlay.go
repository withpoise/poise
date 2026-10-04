package stele

import (
	"slices"
	"sort"
)

// The evidence stages of an overlay, the marks of a step, a screen, and an
// edge, and the states of a design comparison.
const (
	overlayDesign  = "design"
	overlayCapture = "capture"

	markAdded   = "added"
	markMoved   = "moved"
	markChanged = "changed"
	markRemoved = "removed"

	designUnchanged = "unchanged"
	designNone      = "no-design"
)

// AppMapFootprint counts what a change does to one app.
type AppMapFootprint struct {
	NewFlows       int `json:"newFlows"`
	RevisedFlows   int `json:"revisedFlows"`
	AddedScreens   int `json:"addedScreens"`
	ChangedScreens int `json:"changedScreens"`
	RemovedScreens int `json:"removedScreens"`
	MovedSteps     int `json:"movedSteps"`
	RemovedSteps   int `json:"removedSteps"`
	AddedEdges     int `json:"addedEdges"`
	RemovedEdges   int `json:"removedEdges"`
}

// touched tells whether the change does anything to the app.
func (footprint AppMapFootprint) touched() bool {
	return footprint != AppMapFootprint{}
}

// AppMapOverlayApp is an app a change touches, with its footprint and, when
// the change has a record, the skeleton of the app as the change leaves it.
type AppMapOverlayApp struct {
	App       string          `json:"app"`
	Footprint AppMapFootprint `json:"footprint"`
	Skeleton  *AppMapSkeleton `json:"skeleton,omitempty"`
}

// AppMapFlowRef names a flow of the current specifications.
type AppMapFlowRef struct {
	Flow  string      `json:"flow"`
	Scope ReviewScope `json:"scope"`
}

// AppMapOverlayStep is a step of a change's flow with its marks, possibly
// none.
type AppMapOverlayStep struct {
	Order  int      `json:"order"`
	Screen string   `json:"screen"`
	Title  string   `json:"title"`
	Marks  []string `json:"marks"`
}

// AppMapOverlayRemoved is a step of the revised flow that the change drops.
type AppMapOverlayRemoved struct {
	Order  int    `json:"order"`
	Screen string `json:"screen"`
	Title  string `json:"title"`
}

// AppMapOverlayFlow is a flow of a change set against the flow it revises, or
// new.
type AppMapOverlayFlow struct {
	Flow    string                 `json:"flow"`
	Origin  string                 `json:"origin"`
	App     string                 `json:"app,omitempty"`
	Title   string                 `json:"title"`
	Revises *AppMapFlowRef         `json:"revises,omitempty"`
	New     bool                   `json:"new,omitempty"`
	Steps   []AppMapOverlayStep    `json:"steps"`
	Removed []AppMapOverlayRemoved `json:"removed"`
}

// AppMapDesignSide is one side of a design comparison: the design digest, its
// first stored thumbnail, the design source revision the adapter reported,
// and the project scope that references it.
type AppMapDesignSide struct {
	Digest    string       `json:"digest"`
	Thumbnail *AppMapMedia `json:"thumbnail,omitempty"`
	Revision  string       `json:"revision,omitempty"`
	Scope     ReviewScope  `json:"scope"`
}

// AppMapDesignComparison compares the base design of a screen, the one of the
// current specifications, with the proposed design of a change. It compares
// digests, never images.
type AppMapDesignComparison struct {
	State    string            `json:"state"`
	Base     *AppMapDesignSide `json:"base,omitempty"`
	Proposed *AppMapDesignSide `json:"proposed,omitempty"`
	Reason   string            `json:"reason,omitempty"`
}

// AppMapStateComparison is the design comparison of one state of a screen.
type AppMapStateComparison struct {
	Member string                 `json:"member"`
	State  string                 `json:"state"`
	Design AppMapDesignComparison `json:"design"`
}

// AppMapOverlayScreen is a screen a change adds, changes, or removes, with its
// design comparison and, once captures exist, its captures.
type AppMapOverlayScreen struct {
	Key      string                  `json:"key"`
	Title    string                  `json:"title"`
	App      string                  `json:"app,omitempty"`
	Area     string                  `json:"area,omitempty"`
	Marks    []string                `json:"marks"`
	Design   AppMapDesignComparison  `json:"design"`
	States   []AppMapStateComparison `json:"states"`
	Capture  *AppMapCapture          `json:"capture,omitempty"`
	Captures []AppMapRecordedCapture `json:"captures,omitempty"`
}

// AppMapOverlayEdge is an edge a change adds or removes.
type AppMapOverlayEdge struct {
	Key    string       `json:"key"`
	From   string       `json:"from"`
	To     string       `json:"to,omitempty"`
	Exit   string       `json:"exit,omitempty"`
	Action AppMapAction `json:"action"`
	App    string       `json:"app,omitempty"`
	Mark   string       `json:"mark"`
}

// AppMapOverlay is an active change laid over the apps' skeletons: where it
// adds or alters UI, as a diff of its UI plan and record against the current
// specifications and record. It carries no verdict, approval, or finding.
// Evidence is the stage, design until a required capture of an approved scope
// has a stored result, then capture.
type AppMapOverlay struct {
	Change   string                `json:"change"`
	Stage    string                `json:"stage"`
	Evidence string                `json:"evidence"`
	Record   string                `json:"record"`
	Apps     []AppMapOverlayApp    `json:"apps"`
	Flows    []AppMapOverlayFlow   `json:"flows"`
	Screens  []AppMapOverlayScreen `json:"screens"`
	Edges    []AppMapOverlayEdge   `json:"edges"`
}

// lcsMatched finds which steps of the revised flow and of the change's flow
// the longest common subsequence keeps. When several subsequences are as
// long it keeps the earliest steps of the revised flow, so inserting a step
// before a screen never marks that screen moved, and swapping two neighbors
// marks the one that was later in the revised flow.
func lcsMatched(revised, proposed []string) []bool {
	lengths := make([][]int, len(revised)+1)
	for index := range lengths {
		lengths[index] = make([]int, len(proposed)+1)
	}
	for i := range slices.Backward(revised) {
		for j := range slices.Backward(proposed) {
			if revised[i] == proposed[j] {
				lengths[i][j] = lengths[i+1][j+1] + 1
			} else {
				lengths[i][j] = max(lengths[i+1][j], lengths[i][j+1])
			}
		}
	}
	kept := make([]bool, len(proposed))
	for i, j := 0, 0; i < len(revised) && j < len(proposed); {
		switch {
		case revised[i] == proposed[j]:
			kept[j] = true
			i, j = i+1, j+1
		case lengths[i+1][j] > lengths[i][j+1]:
			i++
		default:
			j++
		}
	}
	return kept
}

// markFlow marks the steps of a change's flow against the flow it revises by
// screen key: added when the revised flow lacks the screen, moved when the
// screen is outside the longest common subsequence, and changed when the
// screen's design differs. Steps of the revised flow the change drops follow
// as removed.
//
// @implements req.appmap.154c2825388a
func markFlow(revised []AppMapStep, proposed []AppMapStep, changed map[string]bool) (
	[]AppMapOverlayStep, []AppMapOverlayRemoved,
) {
	revisedKeys, proposedKeys := stepScreens(revised), stepScreens(proposed)
	kept := lcsMatched(revisedKeys, proposedKeys)
	steps := make([]AppMapOverlayStep, 0, len(proposed))
	for index, step := range proposed {
		marks := make([]string, 0)
		switch {
		case !slices.Contains(revisedKeys, step.Screen):
			marks = append(marks, markAdded)
		case !kept[index]:
			marks = append(marks, markMoved)
		}
		if changed[step.Screen] {
			marks = append(marks, markChanged)
		}
		steps = append(steps, AppMapOverlayStep{
			Order: step.Order, Screen: step.Screen, Title: step.Title,
			Marks: marks,
		})
	}
	removed := make([]AppMapOverlayRemoved, 0)
	for _, step := range revised {
		if !slices.Contains(proposedKeys, step.Screen) {
			removed = append(removed, AppMapOverlayRemoved{Order: step.Order, Screen: step.Screen, Title: step.Title})
		}
	}
	return steps, removed
}

// stepScreens lists the screen keys of steps.
func stepScreens(steps []AppMapStep) []string {
	keys := make([]string, 0, len(steps))
	for _, step := range steps {
		keys = append(keys, step.Screen)
	}
	return keys
}

// designInfo is the design of one occurrence of a screen: whether it declares
// one, its digest, its first stored thumbnail, and the design source
// revision.
type designInfo struct {
	present   bool
	digest    string
	thumbnail *UiMediaRef
	revision  string
	scope     ReviewScope
}

// occurrenceDesign reads the design of an occurrence from its coverage row:
// the first present design in variant order and the first stored thumbnail.
func occurrenceDesign(occurrence *appMapOccurrence) designInfo {
	info := designInfo{scope: occurrence.project.ref}
	if occurrence.state.current != nil {
		info.revision = occurrence.state.current.Revision
	}
	for _, cell := range occurrence.row.Cells {
		if cell.Design == nil {
			continue
		}
		if !info.present {
			info.present, info.digest = true, cell.Design.Digest
		}
		if info.thumbnail == nil {
			info.thumbnail = cell.Design.Thumbnail
		}
	}
	return info
}

// designSide presents a design of an occurrence as one side of a comparison.
func designSide(info designInfo) *AppMapDesignSide {
	side := &AppMapDesignSide{Digest: info.digest, Revision: info.revision, Scope: info.scope}
	if info.thumbnail != nil {
		scope := info.scope
		side.Thumbnail = &AppMapMedia{UiMediaRef: *info.thumbnail, Scope: &scope}
	}
	return side
}

// compareDesigns compares the base design with the proposed one by digest.
// A screen with no base design is added, one with no proposed design has no
// design, and equal digests are unchanged.
//
// @implements req.appmap.5443a71347c1
func compareDesigns(base *designInfo, proposed *designInfo, reason string) AppMapDesignComparison {
	comparison := AppMapDesignComparison{}
	if base != nil && base.present {
		comparison.Base = designSide(*base)
	}
	switch {
	case proposed == nil || !proposed.present:
		comparison.State, comparison.Reason = designNone, reason
		return comparison
	case comparison.Base == nil:
		comparison.State = markAdded
	case base.digest != proposed.digest:
		comparison.State = markChanged
	default:
		comparison.State = designUnchanged
	}
	comparison.Proposed = designSide(*proposed)
	return comparison
}

// primaryOf is the first occurrence of a screen in a project scope that a
// current inventory presents, or nil.
func primaryOf(occurrences []*appMapOccurrence, matches func(*appMapOccurrence) bool) *appMapOccurrence {
	for _, occurrence := range occurrences {
		if occurrence.row != nil && matches(occurrence) {
			return occurrence
		}
	}
	return nil
}

// overlayContext is what composing the overlays needs: the composition so far.
type overlayContext struct {
	input     appMapInput
	collected *appMapCollected
	screens   []AppMapScreen
	appOf     map[string]string
	apps      []appMapAppDef
	flows     []AppMapFlow
	current   *appMapRecord
	skeletons map[string]*AppMapSkeleton
	entries   func(app string) appMapEntryInput
}

// footprintOf returns the footprint of an app, creating it.
func footprintOf(footprints map[string]*AppMapFootprint, app string) *AppMapFootprint {
	if footprints[app] == nil {
		footprints[app] = &AppMapFootprint{}
	}
	return footprints[app]
}

// composeOverlays composes one overlay for every active change with a UI
// scope, by change ID.
//
// @implements req.appmap.154c2825388a
func composeOverlays(context overlayContext) []AppMapOverlay {
	overlays := make([]AppMapOverlay, 0)
	for index := range context.input.scopes {
		project := &context.input.scopes[index]
		if project.ref.Kind == "change" {
			overlays = append(overlays, context.overlay(project))
		}
	}
	sort.SliceStable(overlays, func(i, j int) bool { return overlays[i].Change < overlays[j].Change })
	return overlays
}

// overlay composes the overlay of one change.
func (context overlayContext) overlay(project *appMapScope) AppMapOverlay {
	id := project.ref.ID
	load := context.input.changeRecords[id]
	overlay := AppMapOverlay{
		Change: id, Stage: project.stage, Evidence: overlayEvidence(project), Record: choose(load.state != "",
			load.state,
			recordAbsent),
		Apps: []AppMapOverlayApp{}, Flows: []AppMapOverlayFlow{}, Screens: []AppMapOverlayScreen{},
		Edges: []AppMapOverlayEdge{},
	}
	footprints := make(map[string]*AppMapFootprint)
	changedDesign := context.designChanges(id)
	overlay.Flows = context.overlayFlows(id, changedDesign, footprints)
	recordMarks := context.recordMarks(load.usable())
	overlay.Screens = context.overlayScreens(project, recordMarks, footprints, overlay.Evidence == overlayCapture)
	var removedEdges, addedEdges []AppMapEdge
	if record := load.usable(); record != nil {
		addedEdges, removedEdges = context.edgeDifferences(record)
		overlay.Edges = overlayEdges(addedEdges, removedEdges)
		for _, edge := range addedEdges {
			footprintOf(footprints, context.appOf[edge.From]).AddedEdges++
		}
		for _, edge := range removedEdges {
			footprintOf(footprints, context.appOf[edge.From]).RemovedEdges++
		}
	}
	delete(footprints, "")
	for _, app := range context.apps {
		if footprint := footprints[app.id]; footprint != nil && footprint.touched() {
			entry := AppMapOverlayApp{App: app.id, Footprint: *footprint}
			if record := load.usable(); record != nil {
				entry.Skeleton = context.changeSkeleton(app.id, id, record, overlay.Screens)
			}
			overlay.Apps = append(overlay.Apps, entry)
		}
	}
	return overlay
}

// overlayEvidence is the stage of an overlay: capture once a required capture
// of an approved scope of the change has a stored result, else design.
func overlayEvidence(project *appMapScope) string {
	for _, state := range project.model.selectedScopes() {
		if state.approval != "approved" {
			continue
		}
		for _, capture := range state.captures {
			if capture.result != nil {
				return overlayCapture
			}
		}
	}
	return overlayDesign
}

// designChanges lists the screens that a change presents with a design
// digest that differs from the one of the current specifications.
func (context overlayContext) designChanges(change string) map[string]bool {
	changed := make(map[string]bool)
	for key, occurrences := range context.collected.byKey {
		base, proposed := context.designPair(occurrences, change)
		if base != nil && proposed != nil && base.present && proposed.present && base.digest != proposed.digest {
			changed[key] = true
		}
	}
	return changed
}

// designPair reads the design of a screen's primary occurrence in the current
// specifications and in a change, nil for a side that has none.
func (context overlayContext) designPair(occurrences []*appMapOccurrence, change string) (base, proposed *designInfo) {
	if occurrence := primaryOf(occurrences, func(found *appMapOccurrence) bool {
		return found.project.ref.Kind == "specs"
	}); occurrence != nil {
		info := occurrenceDesign(occurrence)
		base = &info
	}
	if occurrence := primaryOf(occurrences, func(found *appMapOccurrence) bool {
		return found.project.ref.Kind == "change" && found.project.ref.ID == change
	}); occurrence != nil {
		info := occurrenceDesign(occurrence)
		proposed = &info
	}
	return base, proposed
}

// overlayFlows sets each flow of the change against the flow it revises.
func (context overlayContext) overlayFlows(change string, changed map[string]bool,
	footprints map[string]*AppMapFootprint,
) []AppMapOverlayFlow {
	flows := make([]AppMapOverlayFlow, 0)
	for _, flow := range context.flows {
		if flow.Scope.Kind != "change" || flow.Scope.ID != change {
			continue
		}
		listed := AppMapOverlayFlow{
			Flow: flow.ID, Origin: flow.Origin, App: flow.App, Title: flow.Title, Steps: []AppMapOverlayStep{},
			Removed: []AppMapOverlayRemoved{},
		}
		revised := context.revisedFlow(flow)
		if revised == nil {
			listed.New = true
			for _, step := range flow.Steps {
				listed.Steps = append(listed.Steps, AppMapOverlayStep{
					Order: step.Order, Screen: step.Screen,
					Title: step.Title, Marks: []string{},
				})
			}
			footprintOf(footprints, flow.App).NewFlows++
		} else {
			listed.Revises = &AppMapFlowRef{Flow: revised.ID, Scope: revised.Scope}
			listed.Steps, listed.Removed = markFlow(revised.Steps, flow.Steps, changed)
			footprint := footprintOf(footprints, flow.App)
			moved := 0
			altered := len(listed.Removed) > 0
			for _, step := range listed.Steps {
				moved += boolCount(slices.Contains(step.Marks, markMoved))
				altered = altered || len(step.Marks) > 0
			}
			// A flow the change leaves as it is does not touch the app.
			footprint.RevisedFlows += boolCount(altered)
			footprint.RemovedSteps += len(listed.Removed)
			footprint.MovedSteps += moved
		}
		flows = append(flows, listed)
	}
	return flows
}

// revisedFlow finds the flow of the current specifications that a change's
// flow revises. A recorded flow revises the current record's flow with its
// ID. A flow scope revises the first flow scope of the current specifications
// that links the first requirement or scenario its own scope links. Flows are
// in canonical order, so the first match is the first in that order.
func (context overlayContext) revisedFlow(flow AppMapFlow) *AppMapFlow {
	for index := range context.flows {
		candidate := &context.flows[index]
		if candidate.Scope.Kind != "specs" || candidate.Origin != flow.Origin {
			continue
		}
		if flow.Origin == flowOriginRecord && candidate.ID == flow.ID {
			return candidate
		}
		if flow.Origin == flowOriginScope && len(flow.Behavior) > 0 &&
			slices.ContainsFunc(candidate.Behavior, func(behavior AppMapBehavior) bool {
				return behavior.ID == flow.Behavior[0].ID
			}) {
			return candidate
		}
	}
	return nil
}

// recordMarks diffs a change's record against the current record by screen:
// added when the current record lacks the id, removed when the change's
// record lacks it, and changed when the route, the source digest, or the
// states differ. A change without a valid record marks nothing.
func (context overlayContext) recordMarks(changeRecord *appMapRecord) map[string]string {
	marks := make(map[string]string)
	if changeRecord == nil {
		return marks
	}
	current := make(map[string]recordScreen)
	if context.current != nil {
		for _, screen := range context.current.screens {
			current[screen.ID] = screen
		}
	}
	proposed := make(map[string]bool, len(changeRecord.screens))
	for _, screen := range changeRecord.screens {
		proposed[screen.ID] = true
		before, found := current[screen.ID]
		switch {
		case !found:
			marks[screen.ID] = markAdded
		case !sameRecordScreen(before, screen, context.current, changeRecord):
			marks[screen.ID] = markChanged
		}
	}
	for id := range current {
		if !proposed[id] {
			marks[id] = markRemoved
		}
	}
	return marks
}

// sameRecordScreen tells whether a screen has the same route, source digest,
// and states in two records.
func sameRecordScreen(before, after recordScreen, beforeRecord, afterRecord *appMapRecord) bool {
	if before.Route != after.Route || (before.Source == nil) != (after.Source == nil) ||
		before.Source != nil && before.Source.Digest != after.Source.Digest {
		return false
	}
	return slices.Equal(recordStates(beforeRecord, before.ID), recordStates(afterRecord, after.ID))
}

// recordStates lists a screen's states of a record as text.
func recordStates(record *appMapRecord, screen string) []string {
	states := make([]string, 0)
	for _, state := range record.states {
		if state.Screen == screen {
			states = append(states, state.Key+"\x00"+state.Title+"\x00"+state.Presentation)
		}
	}
	return states
}

// edgeDifferences diffs the edges of a change's record against the current
// record by identity: the edges the change adds and the ones it removes.
func (context overlayContext) edgeDifferences(changeRecord *appMapRecord) (added, removed []AppMapEdge) {
	proposed := composeEdges(changeRecord, context.appOf)
	current := composeEdges(context.current, context.appOf)
	known := func(edges []AppMapEdge, edge AppMapEdge) bool {
		return slices.ContainsFunc(edges, func(other AppMapEdge) bool { return other.Key == edge.Key })
	}
	for _, edge := range proposed {
		if !known(current, edge) {
			added = append(added, edge)
		}
	}
	for _, edge := range current {
		if !known(proposed, edge) {
			removed = append(removed, edge)
		}
	}
	return added, removed
}

// overlayEdges lists the added edges and then the removed ones.
func overlayEdges(added, removed []AppMapEdge) []AppMapOverlayEdge {
	edges := make([]AppMapOverlayEdge, 0, len(added)+len(removed))
	for _, group := range []struct {
		mark  string
		edges []AppMapEdge
	}{{markAdded, added}, {markRemoved, removed}} {
		for _, edge := range group.edges {
			edges = append(edges, AppMapOverlayEdge{
				Key: edge.Key, From: edge.From, To: edge.To, Exit: edge.Exit, Action: edge.Action, App: edge.App,
				Mark: group.mark,
			})
		}
	}
	return edges
}

// overlayScreens lists the screens a change adds, changes, or removes: the
// ones its UI scopes present with no counterpart in the current
// specifications or with another design digest, and the ones its record adds,
// changes, or drops. In the capture stage each carries its captures.
func (context overlayContext) overlayScreens(project *appMapScope, recordMarks map[string]string,
	footprints map[string]*AppMapFootprint, captured bool,
) []AppMapOverlayScreen {
	change := project.ref.ID
	screens := make([]AppMapOverlayScreen, 0)
	for index := range context.screens {
		screen := &context.screens[index]
		occurrences := context.collected.byKey[screen.Key]
		base, proposed := context.designPair(occurrences, change)
		marks := make([]string, 0)
		if proposed != nil && base == nil {
			marks = append(marks, markAdded)
		}
		if proposed != nil && base != nil && base.present && proposed.present && base.digest != proposed.digest {
			marks = append(marks, markChanged)
		}
		if recordMark, marked := recordMarks[screen.Key]; marked && !slices.Contains(marks, recordMark) {
			marks = append(marks, recordMark)
		}
		if len(marks) == 0 {
			continue
		}
		slices.SortFunc(marks, func(left, right string) int {
			return slices.Index([]string{markAdded, markChanged, markRemoved}, left) -
				slices.Index([]string{markAdded, markChanged, markRemoved}, right)
		})
		listed := AppMapOverlayScreen{
			Key: screen.Key, Title: screen.Title, App: screen.App, Area: screen.Area, Marks: marks,
			Design: compareDesigns(base, proposed, "the change declares no design for this screen"),
			States: context.stateComparisons(occurrences, change),
		}
		if captured {
			listed.Capture, listed.Captures = context.captureComparison(occurrences, change),
				context.screenCaptures(screen.Key,
					change)
		}
		screens = append(screens, listed)
		footprint := footprintOf(footprints, screen.App)
		footprint.AddedScreens += boolCount(slices.Contains(marks, markAdded))
		footprint.ChangedScreens += boolCount(slices.Contains(marks, markChanged))
		footprint.RemovedScreens += boolCount(slices.Contains(marks, markRemoved))
	}
	return screens
}

// stateComparisons compares the designs of each state occurrence of a screen
// in a change with the current specifications' state of the same name.
func (context overlayContext) stateComparisons(occurrences []*appMapOccurrence, change string) []AppMapStateComparison {
	comparisons := make([]AppMapStateComparison, 0)
	for _, occurrence := range occurrences {
		if occurrence.row == nil || occurrence.MemberKind != "state" || occurrence.project.ref.Kind != "change" ||
			occurrence.project.ref.ID != change {
			continue
		}
		var base *designInfo
		if counterpart := primaryOf(occurrences, func(found *appMapOccurrence) bool {
			return found.project.ref.Kind == "specs" && found.MemberKind == "state" && found.State == occurrence.State
		}); counterpart != nil {
			info := occurrenceDesign(counterpart)
			base = &info
		}
		proposed := occurrenceDesign(occurrence)
		comparisons = append(comparisons, AppMapStateComparison{
			Member: occurrence.Member, State: occurrence.State,
			Design: compareDesigns(base, &proposed, "the change declares no design for this state"),
		})
	}
	return comparisons
}

// captureComparison is the capture summary of a change's occurrences of a
// screen when one has a stored capture result, else nil.
func (context overlayContext) captureComparison(occurrences []*appMapOccurrence, change string) *AppMapCapture {
	presented := make([]*appMapOccurrence, 0)
	for _, occurrence := range occurrences {
		if occurrence.row != nil && occurrence.project.ref.Kind == "change" && occurrence.project.ref.ID == change {
			presented = append(presented, occurrence)
		}
	}
	for _, occurrence := range presented {
		for _, capture := range occurrence.state.captures {
			if capture.capture.Member == occurrence.member.Key && capture.result != nil {
				summary := captureSummary(presented)
				return &summary
			}
		}
	}
	return nil
}

// screenCaptures lists the recorded captures of a screen in the current
// record and in the record of a change, by revision.
func (context overlayContext) screenCaptures(screen, change string) []AppMapRecordedCapture {
	captures := make([]AppMapRecordedCapture, 0)
	captures = append(captures, recordedCaptures(context.current, screen, appMapSpecsScope)...)
	if load := context.input.changeRecords[change]; load.usable() != nil {
		captures = append(captures, recordedCaptures(load.usable(), screen, ReviewScope{Kind: "change", ID: change})...)
	}
	sort.SliceStable(captures, func(i, j int) bool {
		if captures[i].Revision != captures[j].Revision {
			return captures[i].Revision < captures[j].Revision
		}
		return captures[i].Variant < captures[j].Variant
	})
	return captures
}

// recordedCaptures lists the captures a record holds for a screen.
func recordedCaptures(record *appMapRecord, screen string, source ReviewScope) []AppMapRecordedCapture {
	captures := make([]AppMapRecordedCapture, 0)
	if record == nil {
		return captures
	}
	for _, capture := range record.captures {
		if capture.Screen == screen {
			captures = append(captures, AppMapRecordedCapture{
				Revision: capture.Revision, Variant: capture.Variant, State: capture.State, Flow: capture.Flow,
				Step: capture.Step, Record: source, Image: AppMapMedia{UiMediaRef: UiMediaRef{
					Ref: capture.Image.Ref, Digest: capture.Image.Digest, MediaType: capture.Image.MediaType,
					Bytes: capture.Image.Bytes, Width: capture.Image.Width, Height: capture.Image.Height,
				}},
			})
		}
	}
	return captures
}

// changeSkeleton composes the skeleton of an app as a change's record leaves
// it, with every screen and edge marked added, removed, changed, or
// unchanged against the current skeleton and the removed ones kept. A screen
// the record leaves as it is takes the mark of the overlay's screens, so a
// change of design shows on the map as a change of record does.
//
// @implements req.appmap.154c2825388a
func (context overlayContext) changeSkeleton(app, change string, record *appMapRecord,
	overlayScreens []AppMapOverlayScreen,
) *AppMapSkeleton {
	marks := context.recordMarks(record)
	for _, screen := range overlayScreens {
		if _, marked := marks[screen.Key]; !marked {
			marks[screen.Key] = screen.Marks[0]
		}
	}
	base := context.skeletons[app]
	screens := make([]string, 0)
	for _, screen := range context.screens {
		if screen.App == app && marks[screen.Key] != markRemoved {
			screens = append(screens, screen.Key)
		}
	}
	edges := composeEdges(record, context.appOf)
	entries := context.entries(app)
	entries.recorded = recordedEntries(record, app)
	flows := make([]AppMapFlow, 0)
	for _, flow := range context.flows {
		if flow.App == app && flow.Scope.Kind == "change" && flow.Scope.ID == change {
			flows = append(flows, flow)
		}
	}
	skeleton := composeSkeleton(skeletonInput{
		app: app, screens: screens, edges: edges, appOf: context.appOf, entries: entries, flows: flows,
	})
	if skeleton == nil {
		skeleton = &AppMapSkeleton{
			App: app, Entries: []AppMapEntry{}, Screens: []AppMapSkeletonScreen{}, Edges: []AppMapSkeletonEdge{},
			Unreachable: []string{}, Journeys: []AppMapJourney{},
		}
	}
	for index := range skeleton.Screens {
		skeleton.Screens[index].Mark = marks[skeleton.Screens[index].Key]
	}
	removedEdges := context.markSkeletonEdges(skeleton, base, record)
	if base != nil {
		for _, screen := range base.Screens {
			if marks[screen.Key] == markRemoved {
				screen.Mark = markRemoved
				skeleton.Screens = append(skeleton.Screens, screen)
			}
		}
	}
	skeleton.Edges = append(skeleton.Edges, removedEdges...)
	return skeleton
}

// recordedEntries lists the entry screens a record names for an app.
func recordedEntries(record *appMapRecord, app string) []string {
	screens := make([]string, 0)
	for _, entry := range record.entries {
		if entry.App == app {
			screens = append(screens, entry.Screen)
		}
	}
	return screens
}

// markSkeletonEdges marks the edges of a change's skeleton added when the
// current skeleton lacks them, and returns the current skeleton's edges that
// the change's record drops, marked removed.
func (context overlayContext) markSkeletonEdges(skeleton, base *AppMapSkeleton,
	record *appMapRecord,
) []AppMapSkeletonEdge {
	current := make(map[string]AppMapSkeletonEdge)
	if base != nil {
		for _, edge := range base.Edges {
			current[edge.Key] = edge
		}
	}
	for index := range skeleton.Edges {
		if _, known := current[skeleton.Edges[index].Key]; !known {
			skeleton.Edges[index].Mark = markAdded
		}
	}
	kept := make(map[string]bool, len(record.edges))
	for _, edge := range composeEdges(record, context.appOf) {
		kept[edge.Key] = true
	}
	removed := make([]AppMapSkeletonEdge, 0)
	for _, key := range sortedKeys(current) {
		if edge := current[key]; !kept[key] {
			edge.Mark, edge.Role = markRemoved, ""
			removed = append(removed, edge)
		}
	}
	return removed
}
