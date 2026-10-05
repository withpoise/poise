package stele

import (
	"slices"
	"sort"
)

// describeFlows lists every flow of the map: the flow scopes of the current
// specifications and of every active change, and the flows of the current
// record and of the record of every active change. Each flow gets the status
// of its steps' screens, its app, and the apps it crosses into, and each
// screen lists the flows it is a step of.
//
// @implements req.appmap.d8386d6d4515
func (composer *appMapComposer) describeFlows() {
	flows := append(slices.Clone(composer.collected.flows), composer.allRecordFlows()...)
	for index := range flows {
		composer.completeFlow(&flows[index])
	}
	flows = composer.expandFlows(flows)
	sort.SliceStable(flows, func(i, j int) bool {
		left, right := flows[i], flows[j]
		switch {
		case composer.rankOf(left.App) != composer.rankOf(right.App):
			return composer.rankOf(left.App) < composer.rankOf(right.App)
		case areaRank(left.Area) != areaRank(right.Area):
			return areaRank(left.Area) < areaRank(right.Area)
		case left.Title != right.Title:
			return left.Title < right.Title
		case left.ID != right.ID:
			return left.ID < right.ID
		case scopeRank(left.Scope) != scopeRank(right.Scope):
			return scopeRank(left.Scope) < scopeRank(right.Scope)
		}
		return composer.targetRank(left.App, left.Target) < composer.targetRank(right.App, right.Target)
	})
	composer.flows = flows
	composer.relateFlows()
	for _, flow := range flows {
		for _, step := range flow.Steps {
			if screen := composer.index[step.Screen]; screen != nil {
				screen.Flows = append(screen.Flows, AppMapScreenFlow{
					Flow: flow.ID, Scope: flow.Scope, Order: step.Order, Target: flow.Target,
				})
			}
		}
	}
}

// expandFlows gives every flow of an app that has targets its target: a flow
// scope for one target and a recorded flow of a target's record keep it, and a
// flow scope for no target applies to every target of the app and is listed
// once for each. A flow of an app without targets names none.
//
// @implements req.appmap.f57827ccc6fe
func (composer *appMapComposer) expandFlows(flows []AppMapFlow) []AppMapFlow {
	expanded := make([]AppMapFlow, 0, len(flows))
	for _, flow := range flows {
		targets := composer.appTargets[flow.App]
		switch {
		case len(targets) == 0 && flow.App != "":
			flow.Target = ""
			expanded = append(expanded, flow)
		case len(targets) > 0 && flow.Origin == flowOriginScope && !slices.Contains(targets, flow.Target):
			for _, target := range targets {
				flow.Target = target
				expanded = append(expanded, flow)
			}
		default:
			expanded = append(expanded, flow)
		}
	}
	return expanded
}

// sameJourney tells whether two flows of one app on different targets are the
// same journey: their first linked requirement or scenario is the same, or
// neither links any and they are recorded flows with the same id.
func sameJourney(left, right AppMapFlow) bool {
	switch {
	case left.Target == right.Target || left.App != right.App || left.Scope != right.Scope:
		return false
	case len(left.Behavior) > 0 && len(right.Behavior) > 0:
		return left.Behavior[0].ID == right.Behavior[0].ID
	}
	return len(left.Behavior) == 0 && len(right.Behavior) == 0 && left.Origin == flowOriginRecord &&
		right.Origin == flowOriginRecord && left.ID == right.ID
}

// relateFlows lists, on every flow of an app that has targets, its siblings:
// the flows of the same journey on the other targets, and the spread of the
// journey over the targets of the app.
//
// @implements req.appmap.f57827ccc6fe
func (composer *appMapComposer) relateFlows() {
	for index := range composer.flows {
		flow := &composer.flows[index]
		if flow.Target == "" {
			continue
		}
		on := map[string]bool{flow.Target: true}
		for _, other := range composer.flows {
			if sameJourney(*flow, other) {
				flow.Siblings = append(flow.Siblings, AppMapFlowSibling{
					Flow: other.ID, Scope: other.Scope, Target: other.Target,
				})
				on[other.Target] = true
			}
		}
		flow.Spread = spreadOf(composer.appTargets[flow.App], func(target string) bool { return on[target] })
	}
}

// allRecordFlows lists the flows of every usable record: the current record
// and the record of each target, and the records of each active change.
func (composer *appMapComposer) allRecordFlows() []AppMapFlow {
	flows := make([]AppMapFlow, 0)
	if composer.current != nil {
		flows = append(flows, composer.recordFlows(composer.current, appMapSpecsScope, "")...)
	}
	for _, target := range composer.targetOrder {
		if record := composer.records[target]; record != nil {
			flows = append(flows, composer.recordFlows(record, appMapSpecsScope, target)...)
		}
	}
	changes := sortedKeys(composer.input.changeRecords)
	for id := range composer.input.changeTargetRecords {
		changes = appendUnique(changes, id)
	}
	slices.Sort(changes)
	for _, id := range changes {
		scope := ReviewScope{Kind: "change", ID: id}
		if record := composer.input.changeRecords[id].usable(); record != nil {
			flows = append(flows, composer.recordFlows(record, scope, "")...)
		}
		for _, target := range composer.targetOrder {
			if record := composer.input.changeTargetRecords[id][target].usable(); record != nil {
				flows = append(flows, composer.recordFlows(record, scope, target)...)
			}
		}
	}
	return flows
}

// recordFlows presents the flows of a record. A flow is a key journey when
// an approved `journey` entry of the plan names it, a proposed journey when
// an unapproved one does, and a recorded flow otherwise; the entry's linked
// behavior, area, and category apply only once approved.
func (composer *appMapComposer) recordFlows(record *appMapRecord, scope ReviewScope, target string) []AppMapFlow {
	flows := make([]AppMapFlow, 0, len(record.flows))
	titles := make(map[string]string, len(record.screens))
	for _, screen := range record.screens {
		titles[screen.ID] = screen.Title
	}
	for _, recorded := range record.flows {
		flow := AppMapFlow{
			ID: recorded.ID, Origin: flowOriginRecord, Scope: scope, Title: recorded.Title,
			Category: recorded.Category, Journey: journeyRecorded, Crosses: []string{}, Behavior: []AppMapBehavior{},
			Steps: []AppMapStep{}, Removed: []AppMapRemovedStep{}, Recordings: []AppMapRecording{},
			StepCount: len(recorded.Steps), Replayable: recorded.Replay != nil, Target: target,
		}
		for number, step := range recorded.Steps {
			title := titles[step.Screen]
			if screen := composer.index[step.Screen]; screen != nil {
				title = screen.Title
			}
			flow.Steps = append(flow.Steps, AppMapStep{
				Order: number + 1, Title: title, Screen: step.Screen,
				State: step.State,
			})
		}
		flow.Start, flow.End = recorded.Steps[0].Screen, recorded.Steps[len(recorded.Steps)-1].Screen
		composer.applyJourney(&flow)
		if scope.Kind == "specs" {
			replays := composer.input.replays
			if target != "" {
				replays = composer.input.targetReplays[target]
			}
			if replay, found := replays[recorded.ID]; found {
				flow.Replay = &replay
			}
		}
		flows = append(flows, flow)
	}
	return flows
}

// applyJourney sets the journey state of a recorded flow from the plan, and
// the behavior, area, title, and category of an approved journey.
func (composer *appMapComposer) applyJourney(flow *AppMapFlow) {
	for _, planned := range composer.input.plan.entries {
		if planned.entry.Kind != planKindJourney || planned.entry.ID != flow.ID ||
			planned.entry.Target != "" && planned.entry.Target != flow.Target {
			continue
		}
		if planned.state != planApproved {
			flow.Journey = journeyProposed
			return
		}
		flow.Journey, flow.Title = journeyKey, planned.entry.Title
		flow.Category = choose(planned.entry.Category != "", planned.entry.Category, flow.Category)
		for _, id := range planned.entry.Links {
			found := composer.input.links[id]
			flow.Behavior = append(flow.Behavior, AppMapBehavior{
				ID: id, Kind: found.kind, Title: found.title, Capability: found.area, Scope: appMapSpecsScope,
			})
			if flow.Area == "" {
				flow.Area = found.area
			}
		}
	}
}

// completeFlow gives each step the status of its screen and the number of
// requirements and scenarios the screen links, and places the flow in an app:
// the app of its area, else the app of its first step's screen. A flow lists
// the other apps its steps lie in as crossed into.
func (composer *appMapComposer) completeFlow(flow *AppMapFlow) {
	if app := appOfArea(composer.apps, flow.Area); app != nil {
		flow.App = app.id
	}
	for index := range flow.Steps {
		step := &flow.Steps[index]
		step.Status = appMapUnspecified
		if screen := composer.index[step.Screen]; screen != nil {
			step.Status, step.Linked = screen.Status, len(screen.Behavior)
		}
	}
	if flow.App == "" && len(flow.Steps) > 0 {
		flow.App = composer.appOf[flow.Steps[0].Screen]
	}
	crossed := make(map[string]bool)
	for _, step := range flow.Steps {
		if app := composer.appOf[step.Screen]; app != "" && app != flow.App {
			crossed[app] = true
		}
	}
	for _, app := range composer.apps {
		if crossed[app.id] {
			flow.Crosses = append(flow.Crosses, app.id)
		}
	}
}
