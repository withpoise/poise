package stele

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// overlayFlow is a flow scope over screen keys with the design locator of
// each key that has one.
type overlayFlow struct {
	id, title string
	behavior  []stubBehavior
	keys      []string
	designs   map[string]string
	revision  string
}

func (flow overlayFlow) scope(kind string) UiScope {
	return stubScope(flow.id, kind, flow.title, flow.behavior, "light")
}

func (flow overlayFlow) inventory(scope UiScope) *UiAdapterInventoryV1 {
	members := make([]UiInventoryMember, 0, len(flow.keys))
	for index, key := range flow.keys {
		member := stubMember("m-"+key, "checkpoint", index+1, key, "light")
		if locator, designed := flow.designs[key]; designed {
			member = withDesign(member, "light", locator, "", stubImage(strings.ReplaceAll(locator, "/", "-")))
		}
		members = append(members, member)
	}
	inventory := stubInventory(scope, members...)
	inventory.Revision = flow.revision
	return inventory
}

// currentRequirement is a requirement of the current specifications' capability of an app.
func currentRequirement(capability string) stubBehavior {
	return specBehavior(capability, "Requirement of "+capability)
}

// changeRequirement is the same requirement as seen in a change's delta specification.
func changeRequirement(change string, current stubBehavior) stubBehavior {
	return stubBehavior{
		id: current.id, kind: current.kind, title: current.title,
		path: strings.Replace(current.path, "openspec/specs/", "openspec/changes/"+change+"/specs/", 1),
	}
}

// shopOverlay composes a map of the app `shop` whose current specifications have the flow and whose
// active change `lists` has the change flow.
func shopOverlay(t *testing.T, current, proposed overlayFlow, mutate func(*appMapInput)) ProjectAppMapV1 {
	t.Helper()
	currentScope, proposedScope := current.scope("flow"), proposed.scope("flow")
	specs := stubProject(mapSpecs, "", current.behavior, stubState(currentScope, current.inventory(currentScope),
		current.inventory(currentScope), "approved"))
	change := stubProject(mapChange("lists"), stageApproved, proposed.behavior,
		stubState(proposedScope, proposed.inventory(proposedScope), nil, "pending"))
	input := appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs, change},
		identified: appsOf(t, []string{"apps/shop/main"}),
	}
	if mutate != nil {
		mutate(&input)
	}
	return composeAppMap(input)
}

func overlayOf(t *testing.T, appMap ProjectAppMapV1, change string) AppMapOverlay {
	t.Helper()
	for _, overlay := range appMap.Overlays {
		if overlay.Change == change {
			return overlay
		}
	}
	t.Fatalf("the map has no overlay of %s", change)
	return AppMapOverlay{}
}

func overlayScreen(t *testing.T, overlay AppMapOverlay, key string) AppMapOverlayScreen {
	t.Helper()
	for _, screen := range overlay.Screens {
		if screen.Key == key {
			return screen
		}
	}
	t.Fatalf("the overlay has no screen %s: %#v", key, overlay.Screens)
	return AppMapOverlayScreen{}
}

func marksOf(flow AppMapOverlayFlow) []string {
	marks := make([]string, 0, len(flow.Steps))
	for _, step := range flow.Steps {
		marks = append(marks, step.Screen+":"+strings.Join(step.Marks, "+"))
	}
	return marks
}

const (
	currentFlowID  = "ui.shop.0a1b2c3d4e5f"
	proposedFlowID = "ui.shop.1b2c3d4e5f6a"
)

// @verifies scn.appmap.c2b399a618fc.unit
func TestOverlayMarksAddedMovedAndChangedStepsOfARevisedFlow(t *testing.T) {
	requirement := currentRequirement("apps/shop/main")
	current := overlayFlow{
		id: currentFlowID, title: "Shop flow", behavior: []stubBehavior{requirement},
		keys: []string{"a", "b", "c", "d"}, designs: map[string]string{"b": "design/b-1.png"},
	}
	proposed := overlayFlow{
		id: proposedFlowID, title: "Shop flow", behavior: []stubBehavior{changeRequirement("lists",
			requirement)},
		keys: []string{"a", "b", "n", "d", "c"}, designs: map[string]string{"b": "design/b-2.png"},
	}
	overlay := overlayOf(t, shopOverlay(t, current, proposed, nil), "lists")
	if len(overlay.Flows) != 1 {
		t.Fatalf("flows = %#v", overlay.Flows)
	}
	flow := overlay.Flows[0]
	if flow.New || flow.Revises == nil || *flow.Revises != (AppMapFlowRef{Flow: currentFlowID, Scope: mapSpecs}) ||
		!slices.Equal(marksOf(flow), []string{"a:", "b:changed", "n:added", "d:moved", "c:"}) ||
		len(flow.Removed) != 0 {
		t.Fatalf("flow = %#v", flow)
	}
	if len(overlay.Apps) != 1 || overlay.Apps[0].App != "shop" || overlay.Apps[0].Footprint != (AppMapFootprint{
		RevisedFlows: 1, AddedScreens: 1, ChangedScreens: 1, MovedSteps: 1,
	}) || overlay.Apps[0].Skeleton != nil || overlay.Record != recordAbsent {
		t.Fatalf("apps = %#v record %s", overlay.Apps, overlay.Record)
	}
	if overlay.Stage != stageApproved || overlay.Evidence != overlayDesign {
		t.Fatalf("overlay = %#v", overlay)
	}
}

func TestOverlayKeepsTheEarliestStepsOfTheRevisedFlow(t *testing.T) {
	steps := func(keys ...string) []AppMapStep {
		listed := make([]AppMapStep, 0, len(keys))
		for index, key := range keys {
			listed = append(listed, AppMapStep{Order: index + 1, Screen: key, Title: key})
		}
		return listed
	}
	marks := func(revised, proposed []string) []string {
		overlaySteps, _ := markFlow(steps(revised...), steps(proposed...), nil)
		return marksOf(AppMapOverlayFlow{Steps: overlaySteps})
	}
	// Inserting a step before a screen never marks that screen moved.
	if got := marks([]string{"a", "b"}, []string{"n", "a", "b"}); !slices.Equal(got, []string{"n:added", "a:", "b:"}) {
		t.Fatalf("insertion = %v", got)
	}
	// Swapping two neighbors marks the one that was later in the revised flow.
	if got := marks([]string{"a", "b"}, []string{"b", "a"}); !slices.Equal(got, []string{"b:moved", "a:"}) {
		t.Fatalf("swap = %v", got)
	}
	// Moving a step down keeps the earliest steps.
	if got := marks([]string{"a", "b", "c", "d"}, []string{"a", "b", "n", "d", "c"}); !slices.Equal(got,
		[]string{"a:", "b:", "n:added", "d:moved", "c:"}) {
		t.Fatalf("move = %v", got)
	}
	// Dropped steps follow as removed, and the unmoved remainder stays.
	_, removed := markFlow(steps("a", "b", "c"), steps("a", "c"), nil)
	if len(removed) != 1 || removed[0] != (AppMapOverlayRemoved{Order: 2, Screen: "b", Title: "b"}) {
		t.Fatalf("removed = %#v", removed)
	}
	if got := marks(nil, []string{"x"}); !slices.Equal(got, []string{"x:added"}) {
		t.Fatalf("new = %v", got)
	}
}

// @verifies scn.appmap.a91384f41777.unit
func TestOverlayListsADroppedStepAndANewFlow(t *testing.T) {
	requirement := currentRequirement("apps/shop/main")
	unrelated := currentRequirement("apps/shop/other")
	current := overlayFlow{
		id: currentFlowID, title: "Shop flow", behavior: []stubBehavior{requirement},
		keys: []string{"a", "b", "c"},
	}
	revising := overlayFlow{
		id: proposedFlowID, title: "Shop flow", behavior: []stubBehavior{changeRequirement("lists",
			requirement)},
		keys: []string{"a", "c"},
	}
	fresh := overlayFlow{
		id: "ui.shop.2c3d4e5f6a7b", title: "New flow",
		behavior: []stubBehavior{changeRequirement("lists", unrelated)},
		keys:     []string{"x", "y"},
	}
	appMap := shopOverlayWith(t, current, []overlayFlow{revising, fresh})
	overlay := overlayOf(t, appMap, "lists")
	if len(overlay.Flows) != 2 {
		t.Fatalf("flows = %#v", overlay.Flows)
	}
	first, second := overlay.Flows[0], overlay.Flows[1]
	if first.Revises == nil || len(first.Removed) != 1 || first.Removed[0].Screen != "b" ||
		first.Removed[0].Order != 2 {
		t.Fatalf("first = %#v", first)
	}
	if !second.New || second.Revises != nil || len(second.Steps) != 2 || len(second.Steps[0].Marks) != 0 {
		t.Fatalf("second = %#v", second)
	}
	if overlayScreen(t, overlay, "x").Marks[0] != markAdded || overlayScreen(t, overlay, "y").Marks[0] != markAdded {
		t.Fatalf("screens = %#v", overlay.Screens)
	}
	if got := overlay.Apps[0].Footprint; got.NewFlows != 1 || got.RevisedFlows != 1 || got.RemovedSteps != 1 ||
		got.AddedScreens != 2 {
		t.Fatalf("footprint = %#v", got)
	}
}

// shopOverlayWith composes a map with one current flow and several flows of the change `lists`.
func shopOverlayWith(t *testing.T, current overlayFlow, proposed []overlayFlow) ProjectAppMapV1 {
	t.Helper()
	currentScope := current.scope("flow")
	specs := stubProject(mapSpecs, "", current.behavior, stubState(currentScope, current.inventory(currentScope),
		current.inventory(currentScope), "approved"))
	var behavior []stubBehavior
	states := make([]*uiScopeState, 0, len(proposed))
	for _, flow := range proposed {
		scope := flow.scope("flow")
		behavior = append(behavior, flow.behavior...)
		states = append(states, stubState(scope, flow.inventory(scope), nil, "pending"))
	}
	change := stubProject(mapChange("lists"), stageApproved, behavior, states...)
	return composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs, change},
		identified: appsOf(t, []string{"apps/shop/main", "apps/shop/other"}),
	})
}

// @verifies scn.appmap.02edbebfdc8b.unit
func TestOverlayTouchesTwoAppsAndLeavesTheThirdAlone(t *testing.T) {
	first, second, third := currentRequirement("apps/first/main"), currentRequirement("apps/second/main"),
		currentRequirement("apps/third/main")
	flow := overlayFlow{id: currentFlowID, title: "First flow", behavior: []stubBehavior{first}, keys: []string{
		"a",
		"b",
	}}
	other := overlayFlow{
		id: proposedFlowID, title: "Second", behavior: []stubBehavior{second}, keys: []string{"s"},
		designs: map[string]string{"s": "design/s-1.png"},
	}
	untouched := overlayFlow{
		id: "ui.third.2c3d4e5f6a7b", title: "Third", behavior: []stubBehavior{third},
		keys: []string{"t"},
	}
	add := overlayFlow{
		id: "ui.first.3d4e5f6a7b8c", title: "First again",
		behavior: []stubBehavior{changeRequirement("lists", first)},
		keys:     []string{"a", "b", "n"},
	}
	change := overlayFlow{
		id: "ui.second.4e5f6a7b8c9d", title: "Second",
		behavior: []stubBehavior{changeRequirement("lists", second)},
		keys:     []string{"s"}, designs: map[string]string{"s": "design/s-2.png"},
	}
	var specStates []*uiScopeState
	for _, spec := range []overlayFlow{flow, other, untouched} {
		scope := spec.scope("surface-set")
		if spec.id == currentFlowID {
			scope = spec.scope("flow")
		}
		specStates = append(specStates, stubState(scope, spec.inventory(scope), spec.inventory(scope), "approved"))
	}
	specs := stubProject(mapSpecs, "", []stubBehavior{first, second, third}, specStates...)
	var changeStates []*uiScopeState
	for _, spec := range []overlayFlow{add, change} {
		scope := spec.scope("flow")
		changeStates = append(changeStates, stubState(scope, spec.inventory(scope), nil, "pending"))
	}
	changeProject := stubProject(mapChange("lists"), stageApproved, []stubBehavior{
		changeRequirement("lists", first),
		changeRequirement("lists", second),
	}, changeStates...)
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs, changeProject},
		identified: appsOf(t, []string{"apps/first/main", "apps/second/main", "apps/third/main"}),
	})
	overlay := overlayOf(t, appMap, "lists")
	if len(overlay.Apps) != 2 || overlay.Apps[0].App != "first" || overlay.Apps[1].App != "second" {
		t.Fatalf("apps = %#v", overlay.Apps)
	}
	if got := overlay.Apps[0].Footprint; got.AddedScreens != 1 || got.RevisedFlows != 1 || got.ChangedScreens != 0 {
		t.Fatalf("first footprint = %#v", got)
	}
	if got := overlay.Apps[1].Footprint; got.ChangedScreens != 1 || got.AddedScreens != 0 {
		t.Fatalf("second footprint = %#v", got)
	}
	if screen := overlayScreen(t, overlay, "s"); screen.App != "second" || screen.Marks[0] != markChanged {
		t.Fatalf("screen = %#v", screen)
	}
}

// changeRecordedShop composes a shop whose current record and a change's record are the given texts, over
// the screens the current specifications and the change present.
func changeRecordedShop(t *testing.T, currentText, changeText string, currentKeys,
	changeKeys []string,
) ProjectAppMapV1 {
	t.Helper()
	requirement := currentRequirement("apps/shop/main")
	current := overlayFlow{
		id: currentFlowID, title: "Shop flow", behavior: []stubBehavior{requirement},
		keys:     currentKeys,
		revision: "design-v1",
	}
	proposed := overlayFlow{
		id: proposedFlowID, title: "Shop flow", behavior: []stubBehavior{changeRequirement("lists",
			requirement)},
		keys: changeKeys, revision: "design-v2",
	}
	return shopOverlay(t, current, proposed, func(input *appMapInput) {
		record, problems := parseAppMapRecord([]byte(currentText))
		changed, changeProblems := parseAppMapRecord([]byte(changeText))
		if len(problems)+len(changeProblems) != 0 {
			t.Fatalf("record problems = %v %v", problems, changeProblems)
		}
		input.record = recordLoad{state: recordRecorded, record: record}
		input.changeRecords = map[string]recordLoad{"lists": {state: recordRecorded, record: changed}}
	})
}

// @verifies scn.appmap.af8962c57c11.unit
func TestOverlayMarksAddedAndRemovedNodesOnTheSkeleton(t *testing.T) {
	currentText := jsonlOf(header(), screenEntry("e", "E"), screenEntry("r", "R"), screenEntry("x", "X"),
		edgeEntry("e", "r", "tap", "to R"), edgeEntry("e", "x", "tap", "to X"), edgeEntry("r", "x", "tap", ""),
		recordEntry{Kind: "entry", App: "shop", Screen: "e"})
	changeText := jsonlOf(header(), screenEntry("e", "E"), screenEntry("n", "N"), screenEntry("x", "X"),
		edgeEntry("e", "n", "tap", "to N"), edgeEntry("e", "x", "tap", "to X"),
		recordEntry{Kind: "entry", App: "shop", Screen: "e"})
	appMap := changeRecordedShop(t, currentText, changeText, []string{"e", "r", "x"}, []string{"e", "n", "x"})
	overlay := overlayOf(t, appMap, "lists")
	if overlay.Record != recordRecorded || len(overlay.Apps) != 1 || overlay.Apps[0].Skeleton == nil {
		t.Fatalf("overlay = %#v", overlay)
	}
	skeleton := *overlay.Apps[0].Skeleton
	marks := map[string]string{}
	for _, screen := range skeleton.Screens {
		marks[screen.Key] = screen.Mark
	}
	if marks["n"] != markAdded || marks["r"] != markRemoved || marks["e"] != "" || marks["x"] != "" || len(marks) != 4 {
		t.Fatalf("marks = %v", marks)
	}
	if n := skeletonScreen(t, skeleton, "n"); *n.Depth != 1 || n.Parent != "e" {
		t.Fatalf("n = %#v", n)
	}
	if r := skeletonScreen(t, skeleton, "r"); r.Depth == nil || *r.Depth != 1 || r.Mark != markRemoved {
		t.Fatalf("r = %#v", r)
	}
	edgeMarks := map[string]string{}
	for _, edge := range skeleton.Edges {
		edgeMarks[edge.From+">"+edge.To] = edge.Mark
	}
	if edgeMarks["e>n"] != markAdded || edgeMarks["e>r"] != markRemoved || edgeMarks["r>x"] != markRemoved ||
		edgeMarks["e>x"] != "" || len(edgeMarks) != 4 {
		t.Fatalf("edge marks = %v", edgeMarks)
	}
	screens := map[string]string{}
	for _, screen := range overlay.Screens {
		screens[screen.Key] = strings.Join(screen.Marks, "+")
	}
	if screens["n"] != markAdded || screens["r"] != markRemoved {
		t.Fatalf("overlay screens = %v", screens)
	}
	// Edges carry the action that triggers them; a removed edge keeps it but has no role, because the
	// current skeleton's role says nothing about the graph the change leaves.
	added, removed := skeletonEdge(t, skeleton, "e", "n"), skeletonEdge(t, skeleton, "e", "r")
	if added.Action.Label != "to N" || added.Role != edgeRoleTree || removed.Action.Label != "to R" ||
		removed.Role != "" {
		t.Fatalf("added = %#v, removed = %#v", added, removed)
	}
}

// A screen whose record entry is the same but whose design the change replaces is marked changed on the
// skeleton, as the overlay's screens mark it.
func TestOverlayMarksAScreenWhoseDesignChangedOnTheSkeleton(t *testing.T) {
	text := jsonlOf(header(), screenEntry("e", "E"), screenEntry("x", "X"), edgeEntry("e", "x", "tap", "to X"),
		recordEntry{Kind: "entry", App: "shop", Screen: "e"})
	requirement := currentRequirement("apps/shop/main")
	current := overlayFlow{
		id: currentFlowID, title: "Shop flow", behavior: []stubBehavior{requirement}, keys: []string{"e", "x"},
		designs: map[string]string{"x": "design/x-1.png"}, revision: "design-v1",
	}
	proposed := overlayFlow{
		id: proposedFlowID, title: "Shop flow", behavior: []stubBehavior{changeRequirement("lists", requirement)},
		keys: []string{"e", "x"}, designs: map[string]string{"x": "design/x-2.png"}, revision: "design-v2",
	}
	appMap := shopOverlay(t, current, proposed, func(input *appMapInput) {
		record, problems := parseAppMapRecord([]byte(text))
		if len(problems) != 0 {
			t.Fatalf("record problems = %v", problems)
		}
		input.record = recordLoad{state: recordRecorded, record: record}
		input.changeRecords = map[string]recordLoad{"lists": {state: recordRecorded, record: record}}
	})
	overlay := overlayOf(t, appMap, "lists")
	if len(overlay.Apps) != 1 || overlay.Apps[0].Skeleton == nil {
		t.Fatalf("overlay = %#v", overlay)
	}
	skeleton := *overlay.Apps[0].Skeleton
	if got := skeletonScreen(t, skeleton, "x").Mark; got != markChanged {
		t.Fatalf("x is marked %q", got)
	}
	if got := skeletonScreen(t, skeleton, "e").Mark; got != "" {
		t.Fatalf("e is marked %q", got)
	}
}

// @verifies scn.appmap.a5674a4dd0a4.unit
func TestOverlayShowsAddedAndRemovedEdgesOfAChangedRecord(t *testing.T) {
	currentText := jsonlOf(header(), screenEntry("b", "B"), screenEntry("c", "C"), edgeEntry("b", "c", "tap", "to C"))
	changeText := jsonlOf(header(), screenEntry("b", "B"), screenEntry("c", "C"), screenEntry("n", "N"),
		edgeEntry("b", "n", "tap", "to N"))
	overlay := overlayOf(t, changeRecordedShop(t, currentText, changeText, []string{"b", "c"}, []string{"b", "c", "n"}),
		"lists")
	if len(overlay.Edges) != 2 || overlay.Edges[0].Mark != markAdded || overlay.Edges[0].To != "n" ||
		overlay.Edges[1].Mark != markRemoved || overlay.Edges[1].To != "c" || overlay.Edges[0].App != "shop" {
		t.Fatalf("edges = %#v", overlay.Edges)
	}
	if overlayScreen(t, overlay, "n").Marks[0] != markAdded {
		t.Fatalf("screens = %#v", overlay.Screens)
	}
	if got := overlay.Apps[0].Footprint; got.AddedEdges != 1 || got.RemovedEdges != 1 || got.AddedScreens != 1 {
		t.Fatalf("footprint = %#v", got)
	}
}

func TestOverlayMarksAScreenWhoseRecordChanged(t *testing.T) {
	withSource := func(route, digest string, states ...recordState) string {
		entries := []any{header(), recordScreen{
			Kind: "screen", ID: "a", Title: "A", Route: route,
			Source: &RecordSource{Path: "a.tsx", Digest: digest},
		}, screenEntry("b", "B")}
		for _, state := range states {
			entries = append(entries, state)
		}
		return jsonlOf(entries...)
	}
	sheet := recordState{Kind: "state", Screen: "a", Key: "s", Title: "Sheet", Presentation: "sheet"}
	other := "sha256:" + strings.Repeat("b", 64)
	base := withSource("/", someDigest)
	for name, test := range map[string]struct {
		change string
		marked bool
	}{
		"the same":         {withSource("/", someDigest), false},
		"another route":    {withSource("/home", someDigest), true},
		"another digest":   {withSource("/", other), true},
		"a new state":      {withSource("/", someDigest, sheet), true},
		"a dropped source": {jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B")), true},
		"a source and state": {withSource("/", someDigest, recordState{
			Kind: "state", Screen: "a", Key: "s",
			Title: "Sheet", Presentation: "modal",
		}), true},
	} {
		appMap := changeRecordedShop(t, base, test.change, []string{"a", "b"}, []string{"a", "b"})
		overlay := overlayOf(t, appMap, "lists")
		marked := len(overlay.Screens) == 1 && overlay.Screens[0].Marks[0] == markChanged
		if marked != test.marked {
			t.Fatalf("%s: overlay screens = %#v", name, overlay.Screens)
		}
	}
	// A change record that drops the source of a screen the current record gives one differs, and so does the
	// reverse.
	appMap := changeRecordedShop(t, jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B")), base,
		[]string{"a", "b"}, []string{"a", "b"})
	if screens := overlayOf(t, appMap, "lists").Screens; len(screens) != 1 || screens[0].Marks[0] != markChanged {
		t.Fatalf("screens = %#v", screens)
	}
}

// @verifies scn.appmap.6feaec668d7b.unit
func TestOverlayShowsProposedDesignsFirstInAPlanReview(t *testing.T) {
	requirement := currentRequirement("apps/shop/main")
	current := overlayFlow{
		id: currentFlowID, title: "Shop flow", behavior: []stubBehavior{requirement},
		keys: []string{"a", "b"}, designs: map[string]string{"b": "design/b-1.png"}, revision: "v1",
	}
	proposed := overlayFlow{
		id: proposedFlowID, title: "Shop flow", behavior: []stubBehavior{changeRequirement("lists",
			requirement)},
		keys: []string{"a", "b", "n"}, designs: map[string]string{"b": "design/b-2.png", "n": "design/n-1.png"},
		revision: "v2",
	}
	overlay := overlayOf(t, shopOverlay(t, current, proposed, nil), "lists")
	if overlay.Evidence != overlayDesign {
		t.Fatalf("evidence = %s", overlay.Evidence)
	}
	changed, added := overlayScreen(t, overlay, "b"), overlayScreen(t, overlay, "n")
	if changed.Design.State != markChanged || changed.Design.Base == nil || changed.Design.Proposed == nil ||
		changed.Design.Base.Revision != "v1" || changed.Design.Proposed.Revision != "v2" ||
		changed.Design.Base.Thumbnail == nil || changed.Design.Proposed.Thumbnail == nil ||
		changed.Design.Base.Digest == changed.Design.Proposed.Digest || changed.Design.Base.Scope != mapSpecs ||
		changed.Design.Proposed.Scope != mapChange("lists") ||
		*changed.Design.Proposed.Thumbnail.Scope != mapChange("lists") {
		t.Fatalf("changed = %#v", changed.Design)
	}
	if added.Design.State != markAdded || added.Design.Base != nil || added.Design.Proposed == nil {
		t.Fatalf("added = %#v", added.Design)
	}
	if changed.Capture != nil || added.Capture != nil || changed.Captures != nil {
		t.Fatalf("a plan review carries captures: %#v %#v", changed, added)
	}
}

// @verifies scn.appmap.d4a0a3c73992.unit
func TestOverlayAddsCapturesInAnImplementationReview(t *testing.T) {
	requirement := currentRequirement("apps/shop/main")
	current := overlayFlow{
		id: currentFlowID, title: "Shop flow", behavior: []stubBehavior{requirement},
		keys: []string{"a", "b"}, designs: map[string]string{"b": "design/b-1.png"}, revision: "v1",
	}
	proposed := overlayFlow{
		id: proposedFlowID, title: "Shop flow", behavior: []stubBehavior{changeRequirement("lists",
			requirement)},
		keys: []string{"a", "b", "n"}, designs: map[string]string{"b": "design/b-2.png", "n": "design/n-1.png"},
		revision: "v2",
	}
	currentScope, proposedScope := current.scope("flow"), proposed.scope("flow")
	render := stubCapture(proposedScope, "m-b", "light", "render", "passed", resultWith(func(entry *UiResultEntry) {
		entry.Expected, entry.Actual = stubImage("expected"), stubImage("actual")
	}))
	pending := stubCapture(proposedScope, "m-n", "light", "render", "not-run", nil)
	specs := stubProject(mapSpecs, "", current.behavior, stubState(currentScope, current.inventory(currentScope),
		current.inventory(currentScope), "approved"))
	change := stubProject(mapChange("lists"), stageApproved, proposed.behavior, stubState(proposedScope,
		proposed.inventory(proposedScope), proposed.inventory(proposedScope), "approved", render, pending))
	// The change's record and the current record hold a capture of the changed screen per revision.
	currentRecord := jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"),
		recordCapture{Kind: "capture", Screen: "b", Revision: "r1", Variant: "light", Image: RecordImage{
			Ref: "artifacts/ui/b-1.png", Digest: someDigest, MediaType: "image/png", Bytes: 5,
		}})
	changeRecord := jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"), screenEntry("n", "N"),
		recordCapture{Kind: "capture", Screen: "b", Revision: "r2", Variant: "light", Image: RecordImage{
			Ref: "artifacts/ui/b-2.png", Digest: someDigest, MediaType: "image/png", Bytes: 5,
		}})
	currentLoaded, _ := parseAppMapRecord([]byte(currentRecord))
	changeLoaded, _ := parseAppMapRecord([]byte(changeRecord))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs, change},
		identified:    appsOf(t, []string{"apps/shop/main"}),
		record:        recordLoad{state: recordRecorded, record: currentLoaded},
		changeRecords: map[string]recordLoad{"lists": {state: recordRecorded, record: changeLoaded}},
	})
	overlay := overlayOf(t, appMap, "lists")
	if overlay.Evidence != overlayCapture {
		t.Fatalf("evidence = %s", overlay.Evidence)
	}
	changed, added := overlayScreen(t, overlay, "b"), overlayScreen(t, overlay, "n")
	if changed.Design.State != markChanged || changed.Capture == nil || changed.Capture.State != "passed" ||
		changed.Capture.Image == nil || changed.Capture.Image.Role != "actual" {
		t.Fatalf("changed = %#v", changed)
	}
	if len(changed.Captures) != 2 || changed.Captures[0].Revision != "r1" || changed.Captures[0].Record != mapSpecs ||
		changed.Captures[1].Revision != "r2" || changed.Captures[1].Record != mapChange("lists") {
		t.Fatalf("captures = %#v", changed.Captures)
	}
	if added.Capture != nil || added.Captures == nil {
		t.Fatalf("added = %#v", added)
	}
}

// @verifies scn.appmap.ecfa755c1b48.unit
func TestOverlayKeepsAScreenWithoutAProposedDesignVisible(t *testing.T) {
	requirement := currentRequirement("apps/shop/main")
	current := overlayFlow{
		id: currentFlowID, title: "Shop flow", behavior: []stubBehavior{requirement},
		keys: []string{"a"},
	}
	proposed := overlayFlow{
		id: proposedFlowID, title: "Shop flow", behavior: []stubBehavior{changeRequirement("lists",
			requirement)},
		keys: []string{"a", "n"},
	}
	overlay := overlayOf(t, shopOverlay(t, current, proposed, nil), "lists")
	screen := overlayScreen(t, overlay, "n")
	if screen.Marks[0] != markAdded || screen.Design.State != designNone || screen.Design.Proposed != nil ||
		!strings.Contains(screen.Design.Reason, "declares no design") {
		t.Fatalf("screen = %#v", screen)
	}
	// A design without a stored thumbnail still compares by digest.
	if got := compareDesigns(&designInfo{present: true, digest: "x"}, &designInfo{present: true, digest: "x"},
		""); got.State != designUnchanged ||
		got.Proposed.Thumbnail != nil || got.Base.Thumbnail != nil {
		t.Fatalf("comparison = %#v", got)
	}
}

func TestOverlayComparesTheStatesOfAScreen(t *testing.T) {
	requirement := currentRequirement("apps/shop/main")
	currentScope := stubScope(currentFlowID, "surface-set", "Shop", []stubBehavior{requirement}, "light")
	state := func(key, kindState, locator string) UiInventoryMember {
		member := stubMember(key, "state", 0, "s", "light")
		member.State = kindState
		return withDesign(member, "light", locator, "", nil)
	}
	screen := withDesign(stubMember("screen", "screen", 0, "s", "light"), "light", "design/s.png", "", nil)
	currentInventory := stubInventory(currentScope, screen, state("empty", "empty", "design/empty-1.png"))
	proposedScope := stubScope(proposedFlowID, "surface-set", "Shop", []stubBehavior{changeRequirement("lists",
		requirement)},
		"light")
	proposedInventory := stubInventory(proposedScope, screen, state("empty", "empty", "design/empty-2.png"),
		state("loading", "loading", "design/loading.png"))
	specs := stubProject(mapSpecs, "", []stubBehavior{requirement},
		stubState(currentScope, currentInventory, currentInventory, "approved"))
	change := stubProject(mapChange("lists"), stageApproved, []stubBehavior{changeRequirement("lists", requirement)},
		stubState(proposedScope, proposedInventory, nil, "pending"))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs, change},
		identified: appsOf(t, []string{"apps/shop/main"}),
	})
	overlay := overlayOf(t, appMap, "lists")
	listed := overlayScreen(t, overlay, "s")
	if len(listed.States) != 2 || listed.States[0].State != "empty" || listed.States[0].Design.State != markChanged ||
		listed.States[1].State != "loading" || listed.States[1].Design.State != markAdded {
		t.Fatalf("states = %#v", listed.States)
	}
}

func TestOverlayOfAChangeWithoutAUIScopeDoesNotExist(t *testing.T) {
	requirement := currentRequirement("apps/shop/main")
	current := overlayFlow{
		id: currentFlowID, title: "Shop flow", behavior: []stubBehavior{requirement},
		keys: []string{"a"},
	}
	scope := current.scope("flow")
	specs := stubProject(mapSpecs, "", current.behavior, stubState(scope, current.inventory(scope),
		current.inventory(scope),
		"approved"))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs},
		identified: appsOf(t, []string{"apps/shop/main"}),
	})
	if len(appMap.Overlays) != 0 || appMap.Totals.Overlays != 0 {
		t.Fatalf("overlays = %#v", appMap.Overlays)
	}
}

func TestOverlayOrdersSeveralMarksCapturesWithoutACurrentRecordAndKeepsAnEmptiedApp(t *testing.T) {
	requirement := currentRequirement("apps/shop/main")
	current := overlayFlow{
		id: currentFlowID, title: "Shop flow", behavior: []stubBehavior{requirement},
		keys: []string{"x"},
	}
	proposed := overlayFlow{
		id: proposedFlowID, title: "Shop flow", behavior: []stubBehavior{changeRequirement("lists",
			requirement)},
		keys: []string{"x", "n"},
	}
	image := RecordImage{Ref: "artifacts/ui/n.png", Digest: someDigest, MediaType: "image/png", Bytes: 5}
	// The screen n is added by the design and changed by the record, with two captures of one revision. The
	// change has no current record to compare with, so every record screen is added, and the change's record
	// drops nothing.
	changeText := jsonlOf(header(), screenEntry("n", "N"), screenEntry("x", "X"),
		recordCapture{Kind: "capture", Screen: "n", Revision: "r1", Variant: "dark", Image: image},
		recordCapture{Kind: "capture", Screen: "n", Revision: "r1", Variant: "light", Image: image})
	changed, problems := parseAppMapRecord([]byte(changeText))
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	currentScope, proposedScope := current.scope("flow"), proposed.scope("flow")
	render := stubCapture(proposedScope, "m-n", "light", "render", "passed", resultWith(func(entry *UiResultEntry) {
		entry.Actual = stubImage("actual")
	}))
	specs := stubProject(mapSpecs, "", current.behavior, stubState(currentScope, current.inventory(currentScope),
		current.inventory(currentScope), "approved"))
	change := stubProject(mapChange("lists"), stageApproved, proposed.behavior, stubState(proposedScope,
		proposed.inventory(proposedScope), proposed.inventory(proposedScope), "approved", render))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs, change},
		identified:    appsOf(t, []string{"apps/shop/main"}),
		changeRecords: map[string]recordLoad{"lists": {state: recordRecorded, record: changed}},
	})
	overlay := overlayOf(t, appMap, "lists")
	listed := overlayScreen(t, overlay, "n")
	if len(listed.Captures) != 2 || listed.Captures[0].Variant != "dark" || listed.Captures[1].Variant != "light" ||
		listed.Captures[0].Record != mapChange("lists") {
		t.Fatalf("captures = %#v", listed.Captures)
	}
	// A screen that is both added by the design and changed by a record comes out in a fixed order.
	currentRecord, _ := parseAppMapRecord([]byte(jsonlOf(header(), recordScreen{
		Kind: "screen", ID: "n", Title: "N",
		Route: "/old",
	})))
	changeRecord, _ := parseAppMapRecord([]byte(jsonlOf(header(), recordScreen{
		Kind: "screen", ID: "n", Title: "N",
		Route: "/new",
	})))
	both := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs, change},
		identified:    appsOf(t, []string{"apps/shop/main"}),
		record:        recordLoad{state: recordRecorded, record: currentRecord},
		changeRecords: map[string]recordLoad{"lists": {state: recordRecorded, record: changeRecord}},
	})
	if screen := overlayScreen(t, overlayOf(t, both, "lists"), "n"); !slices.Equal(screen.Marks, []string{
		markAdded,
		markChanged,
	}) {
		t.Fatalf("marks = %v", screen.Marks)
	}
	// When the change's record drops every screen the app has, the app keeps an empty skeleton.
	emptied, _ := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("other", "Other"))))
	dropped := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs},
		identified: appsOf(t, []string{"apps/shop/main"}),
		record: recordLoad{state: recordRecorded, record: func() *appMapRecord {
			r, _ := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("x", "X"))))
			return r
		}()},
		changeRecords: map[string]recordLoad{"lists": {state: recordRecorded, record: emptied}},
	})
	if len(dropped.Overlays) != 0 {
		t.Fatalf("a change without a UI scope has an overlay: %#v", dropped.Overlays)
	}
	onlyX := stubProject(mapChange("lists"), stageApproved, proposed.behavior, stubState(proposedScope,
		proposed.inventory(proposedScope), nil, "pending"))
	emptiedMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs, onlyX},
		identified: appsOf(t, []string{"apps/shop/main"}),
		record: recordLoad{state: recordRecorded, record: func() *appMapRecord {
			r, _ := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("n", "N"), screenEntry("x", "X"))))
			return r
		}()},
		changeRecords: map[string]recordLoad{"lists": {state: recordRecorded, record: emptied}},
	})
	skeleton := overlayOf(t, emptiedMap, "lists").Apps[0].Skeleton
	if skeleton == nil || len(skeleton.Entries) != 0 || len(skeleton.Screens) != 2 {
		t.Fatalf("skeleton = %#v", skeleton)
	}
}

// targetOverlay composes the rider app on the targets a and b with a change
// `later` over the current specifications.
type targetOverlayCase struct {
	t       *testing.T
	current []*uiScopeState
	change  []*uiScopeState
	records map[string]recordLoad
	changed map[string]map[string]recordLoad
}

func (c targetOverlayCase) compose() ProjectAppMapV1 {
	c.t.Helper()
	changeBehavior := changeRequirement("later", riderBehavior)
	return composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "ride"}, identified: targetApps(c.t, "a", "b"),
		scopes: []appMapScope{
			specsOf(c.current...),
			stubProject(mapChange("later"), stageApproved, []stubBehavior{changeBehavior}, c.change...),
		},
		targetRecords: c.records, changeTargetRecords: c.changed,
	})
}

// laterScope is a UI scope of the change `later`, linking the rider behavior as
// the change's delta specification sees it.
func laterScope(id, kind, target string) UiScope {
	scope := targetScope(id, kind, target)
	scope.Links = UiLinks{Requirements: []string{riderBehavior.id}}
	return scope
}

// designedMember is a member of a screen with a design of a file.
func designedMember(key, screen string, order int, design string) UiInventoryMember {
	return withDesign(targetMemberOf(key, screen, order), "light", "design/"+design+".png", "", stubImage(design))
}

func overlayAppsOf(overlay AppMapOverlay) []string {
	apps := make([]string, 0, len(overlay.Apps))
	for _, app := range overlay.Apps {
		apps = append(apps, app.App+"/"+app.Target)
	}
	return apps
}

// @verifies scn.appmap.37464dcdd342.unit
func TestAChangeThatTouchesOneTargetListsOnlyThatTarget(t *testing.T) {
	currentA, currentB := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a"), targetScope("ui.rider.1b2c3d4e5f6a",
		"flow", "b")
	changeA := laterScope("ui.rider.2c3d4e5f6a7b", "flow", "a")
	appMap := targetOverlayCase{
		t: t,
		current: []*uiScopeState{
			targetState(currentA, targetMemberOf("k", "k", 1), targetMemberOf("l", "l", 2), targetMemberOf("m", "m",
				3)),
			targetState(currentB, targetMemberOf("k", "k", 1), targetMemberOf("l", "l", 2), targetMemberOf("m", "m",
				3)),
		},
		change: []*uiScopeState{stubState(changeA, stubInventory(changeA, targetMemberOf("k", "k", 1),
			targetMemberOf("m", "m", 2), targetMemberOf("l", "l", 3), targetMemberOf("n", "n", 4)), nil, "pending")},
	}.compose()
	overlay := overlayOf(t, appMap, "later")
	if got := overlayAppsOf(overlay); !slices.Equal(got, []string{"rider/a"}) ||
		overlay.Apps[0].Footprint != (AppMapFootprint{RevisedFlows: 1, AddedScreens: 1, MovedSteps: 1}) {
		t.Fatalf("apps = %#v", overlay.Apps)
	}
	if len(overlay.Flows) != 1 || overlay.Flows[0].Target != "a" || overlay.Flows[0].Revises == nil ||
		overlay.Flows[0].Revises.Flow != currentA.ID {
		t.Fatalf("flows = %#v", overlay.Flows)
	}
	if len(overlay.Screens) != 1 || overlay.Screens[0].Key != "n" || overlay.Screens[0].Target != "a" {
		t.Fatalf("screens = %#v", overlay.Screens)
	}
	if want := []AppMapTouch{{
		App: "rider", Targets: []string{"a"},
		Extent: extentOne,
	}}; !slices.EqualFunc(overlay.Touches,
		want, func(left, right AppMapTouch) bool {
			return left.App == right.App && left.Extent == right.Extent && slices.Equal(left.Targets, right.Targets)
		}) {
		t.Fatalf("touches = %#v", overlay.Touches)
	}
	if want := []AppMapOverlayRecord{{"a", recordAbsent}, {"b", recordAbsent}}; !slices.Equal(overlay.Records, want) {
		t.Fatalf("records = %#v", overlay.Records)
	}
}

// @verifies scn.appmap.edc9ea48dbef.unit
func TestAChangeThatTouchesBothTargetsCountsEachTargetApart(t *testing.T) {
	currentA, currentB := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a"), targetScope("ui.rider.1b2c3d4e5f6a",
		"flow", "b")
	changeA, changeB := laterScope("ui.rider.2c3d4e5f6a7b", "flow", "a"), laterScope("ui.rider.3d4e5f6a7b8c", "flow",
		"b")
	other := changeRequirement("later", specBehavior("apps/rider/extra", "Other"))
	changeB.Links = UiLinks{Requirements: []string{other.id}}
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "ride"}, identified: targetApps(t, "a", "b"),
		scopes: []appMapScope{
			specsOf(targetState(currentA, designedMember("k", "k", 1, "k-a")),
				targetState(currentB, designedMember("k", "k", 1, "k-b-1"))),
			stubProject(mapChange("later"), stageApproved, []stubBehavior{
				changeRequirement("later", riderBehavior),
				other,
			},
				stubState(changeA, stubInventory(changeA, designedMember("k", "k", 1, "k-a"), designedMember("n", "n",
					2, "n-a")),
					nil, "pending"),
				stubState(changeB, stubInventory(changeB, designedMember("k", "k", 1, "k-b-2")), nil, "pending")),
		},
	})
	overlay := overlayOf(t, appMap, "later")
	if got := overlayAppsOf(overlay); !slices.Equal(got, []string{"rider/a", "rider/b"}) {
		t.Fatalf("apps = %v", got)
	}
	a, b := overlay.Apps[0].Footprint, overlay.Apps[1].Footprint
	if a.AddedScreens != 1 || a.ChangedScreens != 0 || b.ChangedScreens != 1 || b.AddedScreens != 0 {
		t.Fatalf("footprints = %#v %#v", a, b)
	}
	if len(overlay.Touches) != 1 || overlay.Touches[0].Extent != extentAll ||
		!slices.Equal(overlay.Touches[0].Targets, []string{"a", "b"}) {
		t.Fatalf("touches = %#v", overlay.Touches)
	}
	// Each screen entry is the screen on its target, with the design comparison of that target.
	n, k := overlayScreen(t, overlay, "n"), overlayScreen(t, overlay, "k")
	if n.Target != "a" || n.Design.State != markAdded || k.Target != "b" || k.Design.State != markChanged ||
		k.Occurrence == nil || k.Occurrence.UiScope != changeB.ID || k.Occurrence.Member != "m-k" {
		t.Fatalf("n = %#v k = %#v", n, k)
	}
}

// @verifies scn.appmap.324a18119660.unit
func TestAChangeDiffsItsRecordAgainstTheCurrentRecordOfTheSameTarget(t *testing.T) {
	currentA, changeA := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a"), laterScope("ui.rider.2c3d4e5f6a7b",
		"flow", "a")
	screens := []any{screenEntry("k", "K"), screenEntry("l", "L"), screenEntry("m", "M")}
	both := edgeEntry("k", "l", "tap", "")
	current := map[string]recordLoad{
		"a": targetRecordOf(t, "a", append(screens, both, edgeEntry("k", "m", "tap", ""))...),
		"b": targetRecordOf(t, "b", append(screens, both)...),
	}
	// The change drops the screen l and the edge to it, adds a flow, and keeps the edge to m.
	changed := map[string]map[string]recordLoad{
		"later": {"a": targetRecordOf(t, "a", screenEntry("k", "K"), screenEntry("m", "M"), edgeEntry("k", "m", "tap",
			""),
			flowEntry("walk", "", RecordStep{Screen: "k"}, RecordStep{Screen: "m"}))},
	}
	appMap := targetOverlayCase{
		t: t, current: []*uiScopeState{targetState(currentA, targetMemberOf("k", "k", 1), targetMemberOf("l", "l", 2),
			targetMemberOf("m", "m", 3))},
		change:  []*uiScopeState{targetState(changeA, targetMemberOf("k", "k", 1), targetMemberOf("m", "m", 2))},
		records: current, changed: changed,
	}.compose()
	overlay := overlayOf(t, appMap, "later")
	if len(overlay.Edges) != 1 || overlay.Edges[0].Key != "k > l : tap" || overlay.Edges[0].Mark != markRemoved ||
		overlay.Edges[0].Target != "a" {
		t.Fatalf("edges = %#v", overlay.Edges)
	}
	if got := overlayAppsOf(overlay); !slices.Equal(got, []string{"rider/a"}) ||
		overlay.Apps[0].Footprint.RemovedEdges != 1 || overlay.Apps[0].Footprint.RemovedScreens != 1 ||
		overlay.Apps[0].Skeleton == nil || overlay.Apps[0].Skeleton.Target != "a" {
		t.Fatalf("apps = %#v", overlay.Apps)
	}
	// The screen the record drops is removed on a, with no occurrence of the change, and b is untouched.
	removed := overlayScreen(t, overlay, "l")
	if removed.Target != "a" || !slices.Equal(removed.Marks, []string{markRemoved}) || removed.Occurrence != nil {
		t.Fatalf("l = %#v", removed)
	}
	// The skeleton the change leaves lists the dropped edge as removed.
	count := 0
	for _, edge := range overlay.Apps[0].Skeleton.Edges {
		count += boolCount(edge.Mark == markRemoved && edge.Key == "k > l : tap")
	}
	if count != 1 || overlay.Records[0].State != recordRecorded || overlay.Records[1].State != recordAbsent {
		t.Fatalf("skeleton = %#v records %#v", overlay.Apps[0].Skeleton, overlay.Records)
	}
	// The change's flow of the target is a flow of the map on that target.
	found := false
	for _, flow := range appMap.Flows {
		found = found || flow.ID == "walk" && flow.Target == "a" && flow.Scope == mapChange("later")
	}
	if !found {
		t.Fatalf("flows = %#v", appMap.Flows)
	}
}

func TestAChangeRecordIsDiffedAgainstTheProjectsRecordOnlyForAppsWithoutTargets(t *testing.T) {
	scope := stubScope("ui.rider.0a1b2c3d4e5f", "flow", "Driver", []stubBehavior{specBehavior("apps/driver/trips",
		"Trips")},
		"light")
	later := stubScope("ui.driver.1b2c3d4e5f6a", "flow", "Driver", []stubBehavior{changeRequirement("later",
		specBehavior("apps/driver/trips", "Trips"))}, "light")
	rider := laterScope("ui.rider.2c3d4e5f6a7b", "flow", "a")
	screens := []any{screenEntry("d", "D"), screenEntry("e", "E"), screenEntry("k", "K")}
	currentRecord := jsonlOf(append(append([]any{header()}, screens...), edgeEntry("d", "e", "tap", ""),
		edgeEntry("k", "d", "tap", ""))...)
	changeRecord := jsonlOf(append(append([]any{header()}, screens...), edgeEntry("d", "e", "swipe", ""),
		edgeEntry("k", "d", "swipe", ""))...)
	load := func(text string) recordLoad {
		record, problems := parseAppMapRecord([]byte(text))
		if len(problems) > 0 {
			t.Fatal(problems)
		}
		return recordLoad{state: recordRecorded, record: record}
	}
	driverMember := func(key string) UiInventoryMember { return stubMember("m-"+key, "checkpoint", 1, key, "light") }
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "ride"}, identified: targetApps(t, "a", "b"),
		scopes: []appMapScope{
			stubProject(mapSpecs, "", []stubBehavior{specBehavior("apps/driver/trips", "Trips"), riderBehavior},
				targetState(scope, driverMember("d"),
					driverMember("e")), targetState(targetScope("ui.rider.3d4e5f6a7b8c", "flow", "a"),
					targetMemberOf("k", "k", 1))),
			stubProject(mapChange("later"), stageApproved, []stubBehavior{changeRequirement("later",
				specBehavior("apps/driver/trips", "Trips")), changeRequirement("later", riderBehavior)},
				targetState(later, driverMember("d")), targetState(rider, targetMemberOf("k", "k", 1))),
		},
		record: load(currentRecord), changeRecords: map[string]recordLoad{"later": load(changeRecord)},
	})
	overlay := overlayOf(t, appMap, "later")
	// The driver app has no targets, so its edges are diffed; the rider app has targets, and the project's record
	// says nothing of it.
	edges := make([]string, 0)
	for _, edge := range overlay.Edges {
		edges = append(edges, edge.Mark+" "+edge.Key)
	}
	if !slices.Equal(edges, []string{"added d > e : swipe", "removed d > e : tap"}) {
		t.Fatalf("edges = %v", edges)
	}
}

// @verifies scn.appmap.b05a4438d8fc.unit
func TestTheOverlayListsEveryUIScopeOfTheChange(t *testing.T) {
	flowA := laterScope("ui.rider.0a1b2c3d4e5f", "flow", "a")
	surfaces := laterScope("ui.rider.1b2c3d4e5f6a", "surface-set", "b")
	components := laterScope("ui.rider.2c3d4e5f6a7b", "component-set", "")
	components.Links = UiLinks{}
	withoutInventory := stubState(components, nil, nil, "pending")
	appMap := targetOverlayCase{
		t: t,
		change: []*uiScopeState{
			targetState(flowA, targetMemberOf("k", "k", 1), targetMemberOf("l", "l", 2)),
			targetState(surfaces, targetMemberOf("s", "s", 1)), withoutInventory,
		},
	}.compose()
	overlay := overlayOf(t, appMap, "later")
	if len(overlay.Scopes) != 3 {
		t.Fatalf("scopes = %#v", overlay.Scopes)
	}
	first, second, third := overlay.Scopes[0], overlay.Scopes[1], overlay.Scopes[2]
	if first.UiScope != flowA.ID || first.Kind != "flow" || first.Target != "a" || first.App != "rider" ||
		!slices.Equal(first.Screens, []string{"k", "l"}) || len(first.Components) != 0 || !first.Inventory ||
		first.Title != "Scope "+flowA.ID {
		t.Fatalf("first = %#v", first)
	}
	if second.Kind != "surface-set" || second.Target != "b" || !slices.Equal(second.Screens, []string{"s"}) {
		t.Fatalf("second = %#v", second)
	}
	if third.Kind != "component-set" || third.Target != "" || third.App != "" || third.Inventory ||
		len(third.Screens) != 0 || len(third.Components) != 0 {
		t.Fatalf("third = %#v", third)
	}
	// A component set lists the keys of its components, and each overlay screen names the scope and member.
	inventory := stubInventory(components, stubMember("button", "component", 1, "", "light"))
	withInventory := stubState(components, inventory, nil, "pending")
	overlay = overlayOf(t, targetOverlayCase{t: t, change: []*uiScopeState{
		targetState(flowA, targetMemberOf("k", "k", 1)), withInventory,
	}}.compose(), "later")
	if got := overlay.Scopes[1]; !got.Inventory || !slices.Equal(got.Components, []string{"m-button"}) &&
		!slices.Equal(got.Components, []string{"button"}) {
		t.Fatalf("component set = %#v", got)
	}
	screen := overlayScreen(t, overlay, "k")
	if screen.Occurrence == nil || *screen.Occurrence != (AppMapOverlayOccurrence{
		UiScope: flowA.ID, Member: "m-k", MemberKind: "checkpoint", Order: 1,
	}) {
		t.Fatalf("occurrence = %#v", screen.Occurrence)
	}
}

// @verifies scn.appmap.b11601c997ee.unit
func TestTheOverlayCarriesNoApprovalOrVerdict(t *testing.T) {
	pending := laterScope("ui.rider.0a1b2c3d4e5f", "flow", "a")
	failing := laterScope("ui.rider.1b2c3d4e5f6a", "flow", "b")
	failed := stubState(failing, stubInventory(failing, targetMemberOf("k", "k", 1)),
		stubInventory(failing, targetMemberOf("k", "k", 1)), "approved",
		stubCapture(failing, "m-k", "light", "render", "failed",
			&UiStoredCapture{UiResultEntry: UiResultEntry{Actual: stubImage("k-actual")}}))
	appMap := targetOverlayCase{
		t: t, change: []*uiScopeState{
			stubState(pending, stubInventory(pending, targetMemberOf("k", "k", 1)), nil, "pending"), failed,
		},
	}.compose()
	overlay := overlayOf(t, appMap, "later")
	if len(overlay.Scopes) != 2 {
		t.Fatalf("scopes = %#v", overlay.Scopes)
	}
	scopes, err := json.Marshal(overlay.Scopes)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"approval", "verdict", "pending", "failed", "approved", "state"} {
		if strings.Contains(string(scopes), forbidden) {
			t.Fatalf("the scope list holds %q: %s", forbidden, scopes)
		}
	}
	whole, _ := json.Marshal(overlay)
	if strings.Contains(string(whole), `"verdict"`) || strings.Contains(string(whole), `"approval"`) {
		t.Fatalf("the overlay holds an approval or a verdict: %s", whole)
	}
}

func TestAnOverlayOfAProjectWithoutTargetsHasNoTargetFields(t *testing.T) {
	current := overlayFlow{id: currentFlowID, title: "Shop flow", keys: []string{"a", "b"}, behavior: []stubBehavior{
		currentRequirement("apps/shop/main"),
	}}
	proposed := overlayFlow{
		id: proposedFlowID, title: "Shop flow", keys: []string{"a", "b", "c"},
		behavior: []stubBehavior{
			changeRequirement("lists", currentRequirement("apps/shop/main")),
		},
	}
	overlay := overlayOf(t, shopOverlay(t, current, proposed, nil), "lists")
	content, _ := json.Marshal(overlay)
	for _, field := range []string{`"touches"`, `"records"`, `"scopes"`, `"occurrence"`, `"target"`} {
		if strings.Contains(string(content), field) {
			t.Fatalf("the overlay holds %s: %s", field, content)
		}
	}
}
