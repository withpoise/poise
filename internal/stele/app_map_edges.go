package stele

import (
	"slices"
	"sort"
)

// edgeKey names an edge: its source, its target or exit, the state it starts
// in, and its action. It is unique within a record.
func edgeKey(edge recordEdge) string {
	target := edge.To
	if target == "" {
		target = "exit " + edge.Exit
	}
	key := edge.From + " > " + target
	if edge.State != "" {
		key += " @" + edge.State
	}
	key += " : " + edge.Action.Kind
	if edge.Action.Label != "" {
		key += " " + edge.Action.Label
	}
	return key
}

// composeEdges lists the edges of a record in canonical order, each with the
// app of its source screen and whether it crosses into another app. Flows
// are attached by walkFlows.
//
// @implements req.appmap.fec6973b0ed6
func composeEdges(record *appMapRecord, appOf map[string]string) []AppMapEdge {
	edges := make([]AppMapEdge, 0)
	if record == nil {
		return edges
	}
	for _, edge := range record.edges {
		listed := AppMapEdge{
			Key: edgeKey(edge), From: edge.From, To: edge.To, Exit: edge.Exit, State: edge.State,
			Action: AppMapAction{Kind: edge.Action.Kind, Label: edge.Action.Label}, App: appOf[edge.From],
			Flows: []string{},
		}
		target := appOf[edge.To]
		listed.CrossApp = edge.To != "" && listed.App != "" && target != "" && target != listed.App
		edges = append(edges, listed)
	}
	sort.SliceStable(edges, func(i, j int) bool {
		left, right := edges[i], edges[j]
		if left.From != right.From {
			return left.From < right.From
		}
		return left.Key < right.Key
	})
	return edges
}

// stepRef is a step of a flow as walking edges needs it.
type stepRef struct {
	screen, state string
}

// walkedEdges lists the keys of the edges a path of steps walks, in order:
// for each pair of consecutive steps the first edge between their screens,
// preferring one that starts in the first step's state. A pair without an
// edge walks none.
func walkedEdges(edges []AppMapEdge, steps []stepRef) []string {
	walked := make([]string, 0)
	for index := 1; index < len(steps); index++ {
		if edge := edgeBetween(edges, steps[index-1], steps[index].screen); edge != nil {
			walked = append(walked, edge.Key)
		}
	}
	return walked
}

// edgeBetween finds the edge a step walks to a screen, or nil.
func edgeBetween(edges []AppMapEdge, from stepRef, to string) *AppMapEdge {
	var found *AppMapEdge
	for index := range edges {
		edge := &edges[index]
		if edge.From != from.screen || edge.To != to {
			continue
		}
		if edge.State == from.state && from.state != "" {
			return edge
		}
		if found == nil || edge.State == "" && found.State != "" {
			found = edge
		}
	}
	return found
}

// attachFlows lists, on every edge, the IDs of the flows that walk it.
func attachFlows(edges []AppMapEdge, flows []AppMapFlow) {
	byKey := make(map[string]int, len(edges))
	for index, edge := range edges {
		byKey[edge.Key] = index
	}
	for _, flow := range flows {
		for _, key := range walkedEdges(edges, flowStepRefs(flow)) {
			listed := &edges[byKey[key]]
			if !slices.Contains(listed.Flows, flow.ID) {
				listed.Flows = append(listed.Flows, flow.ID)
			}
		}
	}
	for index := range edges {
		slices.Sort(edges[index].Flows)
	}
}

// flowStepRefs are the steps of a flow as a path.
func flowStepRefs(flow AppMapFlow) []stepRef {
	refs := make([]stepRef, 0, len(flow.Steps))
	for _, step := range flow.Steps {
		refs = append(refs, stepRef{screen: step.Screen, state: step.State})
	}
	return refs
}

// attachScreenEdges lists, on every screen, the keys of the screens it leads
// to and is reached from, in order.
func attachScreenEdges(screens []AppMapScreen, edges []AppMapEdge) {
	leads, reached := make(map[string][]string), make(map[string][]string)
	for _, edge := range edges {
		if edge.To == "" {
			continue
		}
		leads[edge.From] = appendUnique(leads[edge.From], edge.To)
		reached[edge.To] = appendUnique(reached[edge.To], edge.From)
	}
	for index := range screens {
		screens[index].LeadsTo = choose2(leads[screens[index].Key] != nil, leads[screens[index].Key], []string{})
		screens[index].ReachedFrom = choose2(reached[screens[index].Key] != nil, reached[screens[index].Key],
			[]string{})
	}
}

// appendUnique appends a value that the list does not hold yet.
func appendUnique(values []string, value string) []string {
	if slices.Contains(values, value) {
		return values
	}
	return append(values, value)
}
