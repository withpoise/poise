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
	flows := slices.Clone(composer.collected.flows)
	if composer.current != nil {
		flows = append(flows, composer.recordFlows(composer.current, appMapSpecsScope)...)
	}
	for _, id := range sortedKeys(composer.input.changeRecords) {
		if record := composer.input.changeRecords[id].usable(); record != nil {
			flows = append(flows, composer.recordFlows(record, ReviewScope{Kind: "change", ID: id})...)
		}
	}
	for index := range flows {
		composer.completeFlow(&flows[index])
	}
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
		}
		return scopeRank(left.Scope) < scopeRank(right.Scope)
	})
	composer.flows = flows
	for _, flow := range flows {
		for _, step := range flow.Steps {
			if screen := composer.index[step.Screen]; screen != nil {
				screen.Flows = append(screen.Flows, AppMapScreenFlow{
					Flow: flow.ID, Scope: flow.Scope,
					Order: step.Order,
				})
			}
		}
	}
}

// recordFlows presents the flows of a record. A flow is a key journey when
// an approved `journey` entry of the plan names it, a proposed journey when
// an unapproved one does, and a recorded flow otherwise; the entry's linked
// behavior, area, and category apply only once approved.
func (composer *appMapComposer) recordFlows(record *appMapRecord, scope ReviewScope) []AppMapFlow {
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
			StepCount: len(recorded.Steps), Replayable: recorded.Replay != nil,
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
			if replay, found := composer.input.replays[recorded.ID]; found {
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
		if planned.entry.Kind != planKindJourney || planned.entry.ID != flow.ID {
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
