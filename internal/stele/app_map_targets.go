package stele

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// laneKey names one skeleton of the map: an app, or an app on a target.
func laneKey(app, target string) string {
	if target == "" {
		return app
	}
	return app + "\x00" + target
}

// spreadOf says on which of an app's targets something exists, in the app's
// order, and whether that is all of them, one, or some. Something that exists
// on no target has no spread.
//
// @implements req.appmap.4140ea182b5a
func spreadOf(appTargets []string, present func(target string) bool) *AppMapSpread {
	on := make([]string, 0, len(appTargets))
	for _, target := range appTargets {
		if present(target) {
			on = append(on, target)
		}
	}
	if len(on) == 0 {
		return nil
	}
	return &AppMapSpread{Targets: on, Extent: extentOf(len(on), len(appTargets))}
}

// extentOf is `all` when something exists on every target, `one` when on
// exactly one, and `some` otherwise.
func extentOf(on, of int) string {
	switch on {
	case of:
		return extentAll
	case 1:
		return extentOne
	}
	return extentSome
}

// prepareTargets reads which apps have targets and which of their records can
// be used: the targets of the apps in the map's order, each once, and the
// usable current record of each.
func (composer *appMapComposer) prepareTargets() {
	composer.appTargets = make(map[string][]string)
	composer.records = make(map[string]*appMapRecord)
	for _, app := range composer.apps {
		if len(app.targets) == 0 {
			continue
		}
		composer.appTargets[app.id] = app.targetNames()
		for _, name := range app.targetNames() {
			if !slices.Contains(composer.targetOrder, name) {
				composer.targetOrder = append(composer.targetOrder, name)
			}
			composer.records[name] = composer.input.targetRecords[name].usable()
		}
	}
}

// targeted tells whether an app has targets.
func (composer *appMapComposer) targeted(app string) bool {
	return len(composer.appTargets[app]) > 0
}

// targetRank is the position of a target among the targets of an app, and
// after them, in the order of all targets. An entry without a target comes
// first.
func (composer *appMapComposer) targetRank(app, target string) int {
	if target == "" {
		return -1
	}
	if position := slices.Index(composer.appTargets[app], target); position >= 0 {
		return position
	}
	return len(composer.appTargets[app]) + slices.Index(composer.targetOrder, target)
}

// forTarget tells whether an occurrence presents a screen on a target: its UI
// scope is for that target or for none.
func (occurrence *appMapOccurrence) forTarget(target string) bool {
	scopeTarget := occurrence.state.scope.Target
	return scopeTarget == "" || scopeTarget == target
}

// describeSides gives a screen of an app that has targets a side for every
// target that specifies it or whose record has it. A side lists the record's
// route, source file, states, and captures, and the design, capture, and
// elements of the target's occurrence. The edges, the spread, and the
// comparison follow once the edges are composed.
//
// @implements req.appmap.4140ea182b5a
func (composer *appMapComposer) describeSides(screen *AppMapScreen) {
	presentedAll := presented(composer.collected.byKey[screen.Key])
	for _, target := range composer.appTargets[screen.App] {
		var occurrences []*appMapOccurrence
		for _, occurrence := range presentedAll {
			if occurrence.forTarget(target) {
				occurrences = append(occurrences, occurrence)
			}
		}
		side := AppMapScreenSide{
			Target: target, Specified: len(occurrences) > 0, States: []AppMapState{}, LeadsTo: []string{},
			ReachedFrom: []string{}, RecordedCaptures: []AppMapRecordedCapture{},
		}
		if record := composer.records[target]; record != nil {
			composer.recordSide(&side, record, screen.Key)
		}
		if !side.Specified && !side.Recorded {
			continue
		}
		if side.Specified {
			rows := make([]*UiCoverageRow, 0, len(occurrences))
			for _, occurrence := range occurrences {
				rows = append(rows, occurrence.row)
			}
			design, capture := designSummary(occurrences[0].project.ref, rows, occurrences[0].row),
				captureSummary(occurrences)
			side.Design, side.Capture = &design, &capture
			if len(occurrences[0].member.Elements) > 0 {
				side.Elements = elementsOf(occurrences[0].member.Elements)
			}
			side.Title = choose(side.Recorded, side.Title, occurrences[0].member.Title)
		}
		screen.Targets = append(screen.Targets, side)
	}
}

// recordSide fills a side with what the target's record knows of the screen.
func (composer *appMapComposer) recordSide(side *AppMapScreenSide, record *appMapRecord, key string) {
	for _, recorded := range record.screens {
		if recorded.ID == key {
			side.Recorded, side.Title, side.Route = true, recorded.Title, recorded.Route
			if recorded.Source != nil {
				side.Source = &AppMapSource{Path: recorded.Source.Path, Digest: recorded.Source.Digest}
			}
		}
	}
	if !side.Recorded {
		return
	}
	for _, state := range record.states {
		if state.Screen == key {
			side.States = append(side.States, AppMapState{
				Key: state.Key, Title: state.Title, Presentation: state.Presentation,
			})
		}
	}
	side.RecordedCaptures = recordedCaptures(record, key, appMapSpecsScope)
}

// finishSides gives the sides of every screen of an app that has targets the
// screens they lead to and are reached from, in their target's edges, and the
// screen its spread and comparison.
//
// @implements req.appmap.4140ea182b5a
func (composer *appMapComposer) finishSides() {
	for index := range composer.screens {
		screen := &composer.screens[index]
		if !composer.targeted(screen.App) {
			continue
		}
		screen.LeadsTo, screen.ReachedFrom = []string{}, []string{}
		for side := range screen.Targets {
			composer.attachSideEdges(screen.Key, &screen.Targets[side])
		}
		screen.Spread = spreadOf(composer.appTargets[screen.App], func(target string) bool {
			return slices.ContainsFunc(screen.Targets, func(side AppMapScreenSide) bool {
				return side.Target == target
			})
		})
		if len(screen.Targets) >= 2 {
			screen.Comparison = compareSides(screen.Targets)
		}
	}
}

// attachSideEdges lists the screens a side leads to and is reached from in the
// edges of its target's record.
func (composer *appMapComposer) attachSideEdges(key string, side *AppMapScreenSide) {
	for _, edge := range composer.targetEdges[side.Target] {
		if edge.To == "" {
			continue
		}
		if edge.From == key {
			side.LeadsTo = appendUnique(side.LeadsTo, edge.To)
		}
		if edge.To == key {
			side.ReachedFrom = appendUnique(side.ReachedFrom, edge.From)
		}
	}
}

// compareSides names the aspects in which the sides of a screen differ, in the
// order of the aspects: the titles of the sides, and among the sides that the
// record has, their states, the screens they lead to, and the screens they are
// reached from, and among the sides that a UI scope specifies, their element
// counts. It compares no image and treats a route or a design that differs as
// no aspect.
//
// @implements req.appmap.4140ea182b5a
func compareSides(sides []AppMapScreenSide) []string {
	var recorded, specified []AppMapScreenSide
	for _, side := range sides {
		if side.Recorded {
			recorded = append(recorded, side)
		}
		if side.Specified {
			specified = append(specified, side)
		}
	}
	differs := map[string]bool{
		aspectTitle: differAcross(sides, func(side AppMapScreenSide) string { return side.Title }),
		aspectStates: differAcross(recorded, func(side AppMapScreenSide) string {
			keys := make([]string, 0, len(side.States))
			for _, state := range side.States {
				keys = append(keys, state.Key+"\x00"+state.Title+"\x00"+state.Presentation)
			}
			return setText(keys)
		}),
		aspectLeadsTo: differAcross(recorded, func(side AppMapScreenSide) string { return setText(side.LeadsTo) }),
		aspectReachedFrom: differAcross(recorded,
			func(side AppMapScreenSide) string { return setText(side.ReachedFrom) }),
		aspectElements: differAcross(specified, func(side AppMapScreenSide) string {
			if side.Elements == nil {
				return ""
			}
			parts := []string{}
			for _, name := range sortedKeys(side.Elements.ByType) {
				parts = append(parts, fmt.Sprintf("%s=%d", name, side.Elements.ByType[name]))
			}
			return setText(parts)
		}),
	}
	aspects := make([]string, 0, len(appMapAspects))
	for _, aspect := range appMapAspects {
		if differs[aspect] {
			aspects = append(aspects, aspect)
		}
	}
	return aspects
}

// differAcross tells whether two or more sides give different values.
func differAcross(sides []AppMapScreenSide, value func(AppMapScreenSide) string) bool {
	for index := 1; index < len(sides); index++ {
		if value(sides[index]) != value(sides[0]) {
			return true
		}
	}
	return false
}

// setText is a canonical text of a set of strings.
func setText(values []string) string {
	sorted := slices.Clone(values)
	sort.Strings(sorted)
	var text strings.Builder
	for _, value := range sorted {
		text.WriteString(value + "\x01")
	}
	return text.String()
}

// composeAllEdges composes the edges of the untargeted record and of each
// target's record, attaches the flows that walk them, and gives each screen
// the screens it leads to and is reached from. The screens of an app that has
// targets get theirs from the target sides.
//
// @implements req.appmap.cc141a6eab11
func (composer *appMapComposer) composeAllEdges() {
	composer.edges = composeEdges(composer.current, composer.appOf)
	attachFlows(composer.edges, composer.flowsOf(appMapSpecsScope, ""))
	composer.targetEdges = make(map[string][]AppMapEdge)
	for _, target := range composer.targetOrder {
		edges := targetEdges(composer.records[target], composer.appOf, target)
		attachFlows(edges, composer.flowsOf(appMapSpecsScope, target))
		composer.targetEdges[target] = edges
	}
	attachScreenEdges(composer.screens, composer.edges)
	composer.finishSides()
}

// targetEdges lists the edges of a target's record, each naming the target.
func targetEdges(record *appMapRecord, appOf map[string]string, target string) []AppMapEdge {
	edges := composeEdges(record, appOf)
	for index := range edges {
		edges[index].Target = target
	}
	return edges
}

// edgesOf lists the edges of a target's record, or of the untargeted record.
func (composer *appMapComposer) edgesOf(target string) []AppMapEdge {
	if target == "" {
		return composer.edges
	}
	return composer.targetEdges[target]
}

// allEdges lists every edge of the map in canonical order: by source screen
// and key, and then by the order of the edge's target, the untargeted record's
// edges first.
func (composer *appMapComposer) allEdges() []AppMapEdge {
	edges := slices.Clone(composer.edges)
	for _, target := range composer.targetOrder {
		edges = append(edges, composer.targetEdges[target]...)
	}
	sort.SliceStable(edges, func(i, j int) bool {
		left, right := edges[i], edges[j]
		switch {
		case left.From != right.From:
			return left.From < right.From
		case left.Key != right.Key:
			return left.Key < right.Key
		}
		return composer.targetRank(left.App, left.Target) < composer.targetRank(right.App, right.Target)
	})
	return edges
}
