package stele

import "slices"

// The sources of an entry screen.
const (
	entryRecorded = "recorded"
	entryApproved = "approved"
	entryProposed = "proposed"
	entryInferred = "inferred"
)

// appMapEntryInput is what choosing an app's entries needs: the entries of
// the record, the approved entries of the plan, which win, and the proposed
// ones, which only show.
type appMapEntryInput struct {
	recorded, approved, proposed []string
}

// skeletonInput is one app's skeleton before it is composed: the screens of
// the app in canonical order, the edges of the record in canonical order, the
// entries, and the flows the journeys come from.
type skeletonInput struct {
	app string
	// target is the target the skeleton is for, empty for an app without
	// targets, and unrecorded says its record is absent or invalid.
	target     string
	unrecorded bool
	screens    []string
	edges      []AppMapEdge
	appOf      map[string]string
	entries    appMapEntryInput
	flows      []AppMapFlow
}

// chooseEntries picks the entries of an app among its screens: the approved
// plan entries, else the recorded ones, else the app's first screen. Proposed
// entries are listed after them and take no effect.
func chooseEntries(input skeletonInput) (entries []AppMapEntry, inferred bool) {
	inApp := func(screen string) bool { return slices.Contains(input.screens, screen) }
	keep := func(screens []string) []string {
		kept := make([]string, 0, len(screens))
		for _, screen := range screens {
			if inApp(screen) && !slices.Contains(kept, screen) {
				kept = append(kept, screen)
			}
		}
		return kept
	}
	source, effective := entryApproved, keep(input.entries.approved)
	if len(effective) == 0 {
		source, effective = entryRecorded, keep(input.entries.recorded)
	}
	if len(effective) == 0 {
		source, effective, inferred = entryInferred, []string{input.screens[0]}, true
	}
	slices.Sort(effective)
	for _, screen := range effective {
		entries = append(entries, AppMapEntry{Screen: screen, Source: source})
	}
	for _, screen := range keep(input.entries.proposed) {
		entries = append(entries, AppMapEntry{Screen: screen, Source: entryProposed})
	}
	return entries, inferred
}

// composeSkeleton composes the skeleton of an app: its entries, the depth and
// parent of each screen by breadth-first search from the entries along the
// edges between the app's screens, the role of each edge, the exits, and the
// journeys. It returns nil for an app without screens.
//
// @implements req.appmap.fa84b8953f3e
func composeSkeleton(input skeletonInput) *AppMapSkeleton {
	if len(input.screens) == 0 {
		return nil
	}
	entries, inferred := chooseEntries(input)
	skeleton := &AppMapSkeleton{
		App: input.app, Target: input.target, Entries: entries, EntryInferred: inferred,
		Screens: []AppMapSkeletonScreen{},
		Edges:   []AppMapSkeletonEdge{}, Unreachable: []string{}, Journeys: []AppMapJourney{},
	}
	inApp := make(map[string]bool, len(input.screens))
	for _, screen := range input.screens {
		inApp[screen] = true
	}
	internal := make([]AppMapEdge, 0, len(input.edges))
	for _, edge := range input.edges {
		if edge.To != "" && inApp[edge.From] && inApp[edge.To] {
			internal = append(internal, edge)
		}
	}
	depth, parentEdge := skeletonDepths(input, entries, internal)
	if input.unrecorded {
		depth, parentEdge = map[string]int{}, map[string]AppMapEdge{}
	}
	for _, screen := range input.screens {
		listed := AppMapSkeletonScreen{Key: screen, Exits: screenExits(input, screen)}
		if reached, ok := depth[screen]; ok {
			listed.Depth = &reached
			if edge, tree := parentEdge[screen]; tree {
				listed.Parent = edge.From
			}
		} else {
			listed.Unreachable = true
			skeleton.Unreachable = append(skeleton.Unreachable, screen)
		}
		skeleton.Screens = append(skeleton.Screens, listed)
	}
	for _, edge := range internal {
		skeleton.Edges = append(skeleton.Edges, AppMapSkeletonEdge{
			Key: edge.Key, From: edge.From, To: edge.To, Role: edgeRole(edge, depth, parentEdge), Action: edge.Action,
		})
	}
	skeleton.Journeys = composeJourneys(input)
	return skeleton
}

// skeletonDepths runs the breadth-first search: the depth of every screen an
// entry reaches, and for each screen below an entry the first edge in
// canonical order that ends a shortest path to it.
func skeletonDepths(input skeletonInput, entries []AppMapEntry, internal []AppMapEdge,
) (map[string]int, map[string]AppMapEdge) {
	depth := make(map[string]int)
	queue := make([]string, 0, len(input.screens))
	for _, entry := range entries {
		if entry.Source != entryProposed {
			depth[entry.Screen] = 0
			queue = append(queue, entry.Screen)
		}
	}
	for head := 0; head < len(queue); head++ {
		for _, edge := range internal {
			if _, seen := depth[edge.To]; edge.From == queue[head] && !seen {
				depth[edge.To] = depth[queue[head]] + 1
				queue = append(queue, edge.To)
			}
		}
	}
	parentEdge := make(map[string]AppMapEdge)
	for _, edge := range internal {
		from, fromReached := depth[edge.From]
		to, toReached := depth[edge.To]
		if _, claimed := parentEdge[edge.To]; fromReached && toReached && !claimed && to == from+1 {
			parentEdge[edge.To] = edge
		}
	}
	return depth, parentEdge
}

// edgeRole is the role of an edge between two screens of an app: tree for the
// edge from a screen's parent, forward for another edge to a deeper screen,
// lateral between screens at one depth, and back to a shallower one. An edge
// into or out of an unreachable screen has none.
func edgeRole(edge AppMapEdge, depth map[string]int, parentEdge map[string]AppMapEdge) string {
	from, fromReached := depth[edge.From]
	to, toReached := depth[edge.To]
	switch {
	case !fromReached || !toReached:
		return ""
	case parentEdge[edge.To].Key == edge.Key:
		return edgeRoleTree
	case to > from:
		return edgeRoleForward
	case to == from:
		return edgeRoleLateral
	}
	return edgeRoleBack
}

// screenExits lists the ways out of the app from a screen: its exit edges and
// its edges into screens of other apps.
func screenExits(input skeletonInput, screen string) []AppMapExit {
	exits := make([]AppMapExit, 0)
	for _, edge := range input.edges {
		if edge.From != screen {
			continue
		}
		target := input.appOf[edge.To]
		switch {
		case edge.Exit != "":
			exits = append(exits, AppMapExit{Edge: edge.Key, Label: edge.Exit})
		case target != "" && target != input.app:
			exits = append(exits, AppMapExit{
				Edge: edge.Key, Label: choose(edge.Action.Label != "", edge.Action.Label, edge.To), App: target,
				To: edge.To,
			})
		}
	}
	return exits
}

// composeJourneys prepares the flows of an app for highlighting.
func composeJourneys(input skeletonInput) []AppMapJourney {
	byKey := make(map[string]AppMapEdge, len(input.edges))
	for _, edge := range input.edges {
		byKey[edge.Key] = edge
	}
	journeys := make([]AppMapJourney, 0)
	for _, flow := range input.flows {
		walked := walkedEdges(input.edges, flowStepRefs(flow))
		journey := AppMapJourney{
			Flow: flow.ID, Scope: flow.Scope, Title: flow.Title, Category: flow.Category, Start: flow.Start,
			End: flow.End, Screens: flow.StepCount, Edges: walked, Spread: flow.Spread,
		}
		if len(walked) > 0 {
			journey.Via = byKey[walked[0]].Action.Label
		}
		journeys = append(journeys, journey)
	}
	return journeys
}
