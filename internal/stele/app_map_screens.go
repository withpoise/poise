package stele

import "sort"

// appMapLink is what a project scope's report knows about a requirement or
// scenario: its kind, title, and capability path.
type appMapLink struct {
	kind, title, area string
}

// reportLinks indexes a report's requirements and scenarios by identifier.
func reportLinks(report Report) map[string]appMapLink {
	links := make(map[string]appMapLink)
	for _, requirement := range report.Requirements {
		links[requirement.ID] = appMapLink{"requirement", requirement.Title, capabilityOf(requirement.Source.Path)}
		for _, scenario := range requirement.Scenarios {
			links[scenario.ID] = appMapLink{"scenario", scenario.Title, capabilityOf(scenario.Source.Path)}
		}
	}
	return links
}

// appMapOccurrence is one occurrence of a screen with what describing the
// screen needs: its UI scope's state, its member, and its coverage row.
type appMapOccurrence struct {
	AppMapOccurrence
	key      string
	project  *appMapScope
	state    *uiScopeState
	member   UiInventoryMember
	row      *UiCoverageRow
	area     string
	behavior []AppMapBehavior
}

// appMapCollected is everything the scopes contribute before the screens
// are described: occurrences grouped by screen key in first-seen order, the
// flows, the components, and the gaps of the scopes.
type appMapCollected struct {
	order      []string
	byKey      map[string][]*appMapOccurrence
	flows      []AppMapFlow
	components []AppMapComponent
	gaps       []AppMapGap
	designRefs map[string]bool
}

// appMapScreenKey is the identity of the screen a member shows: its own
// screen key, else `design:` and its first design reference, the path of its
// member-wide design or else the locator and, after `#`, the selector of its
// first per-variant design in the scope's variant order, else its member
// identity.
//
// @implements req.appmap.fdc5658656a4
func appMapScreenKey(scope UiScope, member UiInventoryMember) string {
	if member.Screen != "" {
		return member.Screen
	}
	if member.Design != nil {
		return "design:" + member.Design.Ref
	}
	for _, variant := range scope.Variants {
		if cell, declared := member.Designs[variant.Key]; declared && cell.Locator != "" {
			return "design:" + appMapDesignName(cell.Locator, cell.Selector)
		}
	}
	return scope.ID + "." + member.Key
}

// appMapDesignName joins a design locator and its optional selector.
func appMapDesignName(locator, selector string) string {
	if selector == "" {
		return locator
	}
	return locator + "#" + selector
}

// orderedScopeStates lists a model's valid scopes in plan order: plan files
// in order, and each plan's scopes as written.
func orderedScopeStates(model *uiModel) []*uiScopeState {
	states := make([]*uiScopeState, 0, len(model.scopes))
	for _, plan := range model.plans {
		for _, planned := range plan.plan.Scopes {
			state := model.scopes[planned.ID]
			if state != nil && state.plan == plan && state.scope.extra.line == planned.extra.line && state.selected {
				states = append(states, state)
			}
		}
	}
	return states
}

// collectAppMap reads every scope of the input in the order the map ranks
// them: the current specifications before the active changes, then plan
// scope order, then canonical member order.
//
// @implements req.appmap.fdc5658656a4
func collectAppMap(input appMapInput) *appMapCollected {
	collected := &appMapCollected{
		byKey: make(map[string][]*appMapOccurrence), designRefs: make(map[string]bool),
		flows: []AppMapFlow{}, components: []AppMapComponent{}, gaps: []AppMapGap{},
	}
	for index := range input.scopes {
		project := &input.scopes[index]
		links := reportLinks(project.report)
		for _, state := range orderedScopeStates(project.model) {
			collected.collectScope(project, state, links)
		}
	}
	return collected
}

// areaOf is the capability path of the first requirement or scenario a scope
// links that resolves to a capability, or "".
func areaOf(state *uiScopeState, links map[string]appMapLink) string {
	for _, id := range state.scope.linkedBehavior() {
		if area := links[id].area; area != "" {
			return area
		}
	}
	return ""
}

// behaviorOf lists a scope's linked requirements and scenarios with their
// titles, resolved in the project scope.
func behaviorOf(project *appMapScope, state *uiScopeState, links map[string]appMapLink) []AppMapBehavior {
	behavior := make([]AppMapBehavior, 0)
	for _, id := range state.scope.linkedBehavior() {
		found := links[id]
		behavior = append(behavior, AppMapBehavior{
			ID: id, Kind: found.kind, Title: found.title, Capability: found.area, Scope: project.ref,
		})
	}
	return behavior
}

// collectScope adds one UI scope's occurrences, components, flow, and gaps.
func (collected *appMapCollected) collectScope(project *appMapScope, state *uiScopeState,
	links map[string]appMapLink,
) {
	behavior := behaviorOf(project, state, links)
	coverage := designCoverage(state, project.model.config, reviewPhasePlan, nil)
	area := areaOf(state, links)
	collected.gaps = append(collected.gaps, scopeGaps(project, state, coverage, behavior, area)...)
	if state.scope.Kind == "component-set" {
		collected.components = append(collected.components, scopeComponents(project, state, coverage)...)
		return
	}
	if state.current != nil {
		for index, member := range state.current.Members {
			collected.occurrence(project, state, member, &coverage.Rows[index], area, behavior)
		}
	}
	for _, removed := range coverage.Removed {
		approved, _ := state.approved.member(removed.Key)
		collected.occurrence(project, state, approved, nil, area, behavior)
	}
	if state.scope.Kind == "flow" {
		collected.flows = append(collected.flows, scopeFlow(project, state, area, behavior))
	}
}

// occurrence records one occurrence of a screen.
func (collected *appMapCollected) occurrence(project *appMapScope, state *uiScopeState, member UiInventoryMember,
	row *UiCoverageRow, area string, behavior []AppMapBehavior,
) {
	found := &appMapOccurrence{
		AppMapOccurrence: AppMapOccurrence{
			Scope: project.ref, UiScope: state.scope.ID, UiKind: state.scope.Kind, Member: member.Key,
			MemberKind: member.Kind, Order: member.Order, State: member.State, Approval: state.approval,
			Change: "removed",
		},
		key: appMapScreenKey(state.scope, member), project: project, state: state, member: member, row: row,
		area: area, behavior: behavior,
	}
	if row != nil {
		found.Change = row.Change
	}
	if _, listed := collected.byKey[found.key]; !listed {
		collected.order = append(collected.order, found.key)
	}
	collected.byKey[found.key] = append(collected.byKey[found.key], found)
	addDesignRefs(collected.designRefs, member)
}

// addDesignRefs adds every design reference of a member, as a locator and
// selector, to a set.
func addDesignRefs(refs map[string]bool, member UiInventoryMember) {
	if member.Design != nil {
		refs[appMapDesignName(member.Design.Ref, "")] = true
	}
	for _, cell := range member.Designs {
		if cell.Locator != "" {
			refs[appMapDesignName(cell.Locator, cell.Selector)] = true
		}
	}
}

// scopeComponents lists the members of a component-set scope as components
// with their design summary.
//
// @implements req.appmap.fdc5658656a4
func scopeComponents(project *appMapScope, state *uiScopeState, coverage UiDesignCoverage) []AppMapComponent {
	components := make([]AppMapComponent, 0, len(coverage.Rows))
	if state.current == nil {
		return components
	}
	for index, member := range state.current.Members {
		components = append(components, AppMapComponent{
			Scope: project.ref, UiScope: state.scope.ID, Key: member.Key, Kind: member.Kind, Title: member.Title,
			State: member.State, Design: designSummary(project.ref, []*UiCoverageRow{&coverage.Rows[index]},
				&coverage.Rows[index]),
		})
	}
	return components
}

// designSummary counts the cells of rows by state and names the first
// stored thumbnail of the primary row in variant order, with the project
// scope that references it.
func designSummary(scope ReviewScope, rows []*UiCoverageRow, primary *UiCoverageRow) AppMapDesign {
	design := AppMapDesign{}
	for _, row := range rows {
		for _, cell := range row.Cells {
			design.Cells.add(cell.State)
		}
	}
	for _, cell := range primary.Cells {
		if cell.Design != nil && cell.Design.Thumbnail != nil {
			design.Thumbnail = &AppMapMedia{UiMediaRef: *cell.Design.Thumbnail, Scope: &scope}
			break
		}
	}
	return design
}

// scopeFlow presents a flow scope as an ordered path of screens. The status
// and linked behavior of each step come once the screens are described. A
// flow scope is a key journey when its UI mapping is approved.
//
// @implements req.appmap.d8386d6d4515
func scopeFlow(project *appMapScope, state *uiScopeState, area string, behavior []AppMapBehavior) AppMapFlow {
	flow := AppMapFlow{
		ID: state.scope.ID, Origin: flowOriginScope, UiScope: state.scope.ID, Scope: project.ref,
		Title: state.scope.Title, Area: area, Behavior: behavior, Approval: state.approval, Verdict: state.verdict(),
		Crosses: []string{}, Steps: []AppMapStep{}, Removed: []AppMapRemovedStep{},
		Recordings: flowRecordings(project.ref, state), Target: state.scope.Target,
	}
	if state.approval == "approved" {
		flow.Journey = journeyKey
	}
	if state.current == nil {
		flow.Unavailable = uiCoverageUnavailable
		return flow
	}
	for _, member := range state.current.Members {
		row := coverageRow(state, member)
		flow.Steps = append(flow.Steps, AppMapStep{
			Order: member.Order, Member: member.Key, Title: member.Title,
			Screen: appMapScreenKey(state.scope, member), Change: row.Change, ApprovedOrder: row.ApprovedOrder,
		})
	}
	flow.StepCount = len(flow.Steps)
	flow.Start, flow.End = flow.Steps[0].Screen, flow.Steps[len(flow.Steps)-1].Screen
	for _, removed := range inventoryMembers(state.approved) {
		if _, kept := state.current.member(removed.Key); !kept {
			flow.Removed = append(flow.Removed, AppMapRemovedStep{
				Order: removed.Order, Member: removed.Key, Title: removed.Title,
				Screen: appMapScreenKey(state.scope, removed),
			})
		}
	}
	return flow
}

// flowRecordings lists, per variant with a planned recording, its recording
// capture: the first with a stored recording, else the first.
func flowRecordings(scope ReviewScope, state *uiScopeState) []AppMapRecording {
	recordings := make([]AppMapRecording, 0)
	for _, variant := range state.scope.Variants {
		var chosen *uiCaptureState
		for index := range state.captures {
			capture := &state.captures[index]
			if capture.capture.Variant != variant.Key || capture.capture.Kind != "recording" {
				continue
			}
			if chosen == nil || (chosen.result == nil || chosen.result.Recording == nil) &&
				capture.result != nil && capture.result.Recording != nil {
				chosen = capture
			}
		}
		if chosen == nil {
			continue
		}
		recording := AppMapRecording{Variant: variant.Key, Capture: chosen.capture.ID, State: chosen.state}
		if chosen.result != nil && chosen.result.Recording != nil {
			recording.Media = &AppMapMedia{UiMediaRef: *chosen.result.Recording, Scope: &scope}
		}
		recordings = append(recordings, recording)
	}
	return recordings
}

// screens describes every collected screen, in first-seen order.
func (collected *appMapCollected) screens(input appMapInput) []AppMapScreen {
	screens := make([]AppMapScreen, 0, len(collected.order))
	stages := make(map[string]string, len(input.scopes))
	for _, scope := range input.scopes {
		stages[scope.ref.ID] = scope.stage
	}
	for _, key := range collected.order {
		if occurrences := presented(collected.byKey[key]); len(occurrences) > 0 {
			screens = append(screens, describeScreen(key, occurrences, collected.byKey[key], stages))
		}
	}
	return screens
}

// presented keeps the occurrences in a current inventory. A screen that only
// approved members the inventories lack present is gone, and stays visible
// as a removed step of its flow.
func presented(occurrences []*appMapOccurrence) []*appMapOccurrence {
	kept := make([]*appMapOccurrence, 0, len(occurrences))
	for _, occurrence := range occurrences {
		if occurrence.row != nil {
			kept = append(kept, occurrence)
		}
	}
	return kept
}

// describeScreen gathers a screen's occurrences into its description: its
// primary occurrence is the first one in a current inventory, and the
// occurrences of approved members the inventories lack are listed after the
// ones that remain, each marked removed.
//
// @implements req.appmap.51ffb8a49ff1
func describeScreen(key string, presented, all []*appMapOccurrence, stages map[string]string) AppMapScreen {
	primary := presented[0]
	screen := AppMapScreen{
		Key: key, Title: primary.member.Title, Area: primary.area, Status: appMapPlanned,
		Occurrences: make([]AppMapOccurrence, 0, len(all)),
	}
	rows := make([]*UiCoverageRow, 0, len(presented))
	for _, occurrence := range presented {
		rows = append(rows, occurrence.row)
		screen.Occurrences = append(screen.Occurrences, occurrence.AppMapOccurrence)
	}
	for _, occurrence := range all {
		if occurrence.row == nil {
			screen.Occurrences = append(screen.Occurrences, occurrence.AppMapOccurrence)
		}
		if occurrence.project.ref.Kind == "specs" {
			screen.Status = appMapSpecified
		}
	}
	screen.Behavior = unionBehavior(all)
	screen.Changes = touchingChanges(all, stages)
	screen.Variants = screenVariants(all)
	screen.Design = designSummary(primary.project.ref, rows, primary.row)
	screen.Capture = captureSummary(presented)
	screen.Presence = screenPresence(screen.Design, screen.Capture)
	if len(primary.member.Elements) > 0 {
		screen.Elements = elementsOf(primary.member.Elements)
	}
	return screen
}

// elementsOf totals declared element counts.
func elementsOf(counts map[string]int) *AppMapElements {
	elements := &AppMapElements{ByType: make(map[string]int, len(counts))}
	for name, count := range counts {
		elements.ByType[name] = count
		elements.Total += count
	}
	return elements
}

// unionBehavior is the union of the requirements and scenarios the
// occurrences' scopes link, once each per project scope, in order.
func unionBehavior(occurrences []*appMapOccurrence) []AppMapBehavior {
	seen := make(map[string]bool)
	union := make([]AppMapBehavior, 0)
	for _, occurrence := range occurrences {
		for _, behavior := range occurrence.behavior {
			name := scopeRank(behavior.Scope) + "\x00" + behavior.ID
			if !seen[name] {
				seen[name] = true
				union = append(union, behavior)
			}
		}
	}
	sort.SliceStable(union, func(i, j int) bool {
		if union[i].ID != union[j].ID {
			return union[i].ID < union[j].ID
		}
		return scopeRank(union[i].Scope) < scopeRank(union[j].Scope)
	})
	return union
}

// touchingChanges lists the active changes with an occurrence of a screen,
// each with its stage and member change, the first change of its occurrences
// or unchanged.
func touchingChanges(occurrences []*appMapOccurrence, stages map[string]string) []AppMapTouchingChange {
	touching := make(map[string]string)
	for _, occurrence := range occurrences {
		scope := occurrence.project.ref
		if scope.Kind != "change" {
			continue
		}
		if change, seen := touching[scope.ID]; !seen || change == "unchanged" {
			touching[scope.ID] = choose(occurrence.Change != "", occurrence.Change, "unchanged")
		}
	}
	changes := make([]AppMapTouchingChange, 0, len(touching))
	for _, id := range sortedKeys(touching) {
		changes = append(changes, AppMapTouchingChange{Change: id, Stage: stages[id], MemberChange: touching[id]})
	}
	return changes
}

// screenVariants lists the distinct variants of the occurrences, by key and
// environment.
func screenVariants(occurrences []*appMapOccurrence) []AppMapVariant {
	seen := make(map[string]bool)
	variants := make([]AppMapVariant, 0)
	for _, occurrence := range occurrences {
		scope := occurrence.state.scope
		for _, variant := range requestVariants(scope) {
			name := variant.Key + "\x00" + environmentText(variant.Environment)
			if occurrence.member.Variants[variant.Key] != nil && !seen[name] {
				seen[name] = true
				variants = append(variants, AppMapVariant(variant))
			}
		}
	}
	sort.SliceStable(variants, func(i, j int) bool {
		if variants[i].Key != variants[j].Key {
			return variants[i].Key < variants[j].Key
		}
		return environmentText(variants[i].Environment) < environmentText(variants[j].Environment)
	})
	return variants
}

// captureSummary folds the required captures of the occurrences in approved
// scopes with the UI verdict's order, or none, and names the latest image of
// the primary occurrence.
func captureSummary(occurrences []*appMapOccurrence) AppMapCapture {
	states := make([]string, 0)
	for _, occurrence := range occurrences {
		if occurrence.state.approval != "approved" {
			continue
		}
		for _, capture := range occurrence.state.captures {
			if capture.capture.Member == occurrence.member.Key {
				states = append(states, capture.state)
			}
		}
	}
	summary := AppMapCapture{State: "none"}
	if len(states) > 0 {
		summary.State = foldUIStates(states)
	}
	summary.Image = latestImage(occurrences[0])
	return summary
}

// latestImage is the actual image of the primary occurrence's first render
// capture that has one, else its first expected image.
func latestImage(primary *appMapOccurrence) *AppMapCaptureImage {
	var fallback *AppMapCaptureImage
	for _, capture := range primary.state.captures {
		if capture.capture.Member != primary.member.Key || capture.capture.Kind != "render" || capture.result == nil {
			continue
		}
		image := func(role string, media *UiMediaRef) *AppMapCaptureImage {
			return &AppMapCaptureImage{
				Role: role, Capture: capture.capture.ID, Variant: capture.capture.Variant, State: capture.state,
				Media: AppMapMedia{UiMediaRef: *media, Scope: &primary.project.ref},
			}
		}
		if capture.result.Actual != nil {
			return image("actual", capture.result.Actual)
		}
		if fallback == nil && capture.result.Expected != nil {
			fallback = image("expected", capture.result.Expected)
		}
	}
	return fallback
}

// screenPresence says whether a screen is designed and captured: from
// whether a design cell is present and whether a capture image is named.
func screenPresence(design AppMapDesign, capture AppMapCapture) string {
	designed, captured := design.Cells.Present > 0, capture.Image != nil
	switch {
	case designed && captured:
		return "designed-and-captured"
	case designed:
		return "design-only"
	case captured:
		return "captured-only"
	}
	return "none"
}
