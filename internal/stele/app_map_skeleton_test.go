package stele

import (
	"slices"
	"testing"
)

// skeletonOf is the skeleton of the app `shop` of a composed map.
func skeletonOf(t *testing.T, appMap ProjectAppMapV1, app string) AppMapSkeleton {
	t.Helper()
	for _, skeleton := range appMap.Skeletons {
		if skeleton.App == app {
			return skeleton
		}
	}
	t.Fatalf("the map has no skeleton of %s", app)
	return AppMapSkeleton{}
}

func skeletonScreen(t *testing.T, skeleton AppMapSkeleton, key string) AppMapSkeletonScreen {
	t.Helper()
	for _, screen := range skeleton.Screens {
		if screen.Key == key {
			return screen
		}
	}
	t.Fatalf("the skeleton has no screen %s", key)
	return AppMapSkeletonScreen{}
}

func skeletonEdge(t *testing.T, skeleton AppMapSkeleton, from, to string) AppMapSkeletonEdge {
	t.Helper()
	for _, edge := range skeleton.Edges {
		if edge.From == from && edge.To == to {
			return edge
		}
	}
	t.Fatalf("the skeleton has no edge %s to %s", from, to)
	return AppMapSkeletonEdge{}
}

// @verifies scn.appmap.5c6d020c1dea.unit
func TestSkeletonDerivesDepthsParentsAndRolesFromTheEntries(t *testing.T) {
	text := jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"), screenEntry("c", "C"), screenEntry("d",
		"D"),
		screenEntry("e", "E"), edgeEntry("a", "c", "tap", ""), edgeEntry("b", "c", "tap", ""),
		edgeEntry("c", "e", "back", ""), edgeEntry("e", "a", "tap", ""), edgeEntry("e", "b", "tap", ""),
		recordEntry{Kind: "entry", App: "shop", Screen: "e"})
	appMap := composeWithRecord(t, text, "a", "b", "c", "d", "e")
	skeleton := skeletonOf(t, appMap, "shop")
	depth := func(key string) int { return *skeletonScreen(t, skeleton, key).Depth }
	if depth("e") != 0 || depth("a") != 1 || depth("b") != 1 || depth("c") != 2 {
		t.Fatalf("skeleton = %#v", skeleton.Screens)
	}
	if c := skeletonScreen(t, skeleton, "c"); c.Parent != "a" || skeletonScreen(t, skeleton, "e").Parent != "" ||
		skeletonScreen(t, skeleton, "a").Parent != "e" {
		t.Fatalf("parents = %#v", skeleton.Screens)
	}
	for _, edge := range []struct{ from, to, role string }{
		{"e", "a", edgeRoleTree},
		{"e", "b", edgeRoleTree},
		{"a", "c", edgeRoleTree},
		{"b", "c", edgeRoleForward},
		{"c", "e", edgeRoleBack},
	} {
		if got := skeletonEdge(t, skeleton, edge.from, edge.to).Role; got != edge.role {
			t.Fatalf("edge %s to %s is %q, not %q", edge.from, edge.to, got, edge.role)
		}
	}
	if back := skeletonEdge(t, skeleton, "c", "e").Action; back.Kind != "back" || back.Label != "" {
		t.Fatalf("the edge from c to e carries the action %#v", back)
	}
	d := skeletonScreen(t, skeleton, "d")
	if !d.Unreachable || d.Depth != nil || !slices.Equal(skeleton.Unreachable, []string{"d"}) ||
		skeleton.EntryInferred {
		t.Fatalf("d = %#v unreachable %v", d, skeleton.Unreachable)
	}
}

func TestSkeletonRolesCoverLateralEdgesAndEdgesOfUnreachableScreens(t *testing.T) {
	text := jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"), screenEntry("c", "C"), screenEntry("x",
		"X"),
		screenEntry("y", "Y"), edgeEntry("a", "b", "tap", "first"), edgeEntry("a", "b", "tap", "second"),
		edgeEntry("a", "c", "tap", ""), edgeEntry("a", "x", "tap", ""), edgeEntry("b", "c", "tap", ""),
		edgeEntry("x", "y", "tap", ""), edgeEntry("y", "a", "tap", ""))
	// x is reached from a, so only an unreachable screen can have no role: z is outside every edge walk.
	appMap := composeWithRecord(t, text, "a", "b", "c", "x", "y", "z")
	skeleton := skeletonOf(t, appMap, "shop")
	roles := map[string]string{}
	for _, edge := range skeleton.Edges {
		roles[edge.Key] = edge.Role
	}
	if roles["a > b : tap first"] != edgeRoleTree || roles["a > b : tap second"] != edgeRoleForward ||
		roles["b > c : tap"] != edgeRoleLateral || roles["y > a : tap"] != edgeRoleBack {
		t.Fatalf("roles = %v", roles)
	}
	// The first screen in canonical order is the inferred entry, and a lone screen is unreachable.
	if !skeleton.EntryInferred || skeleton.Entries[0] != (AppMapEntry{Screen: "a", Source: entryInferred}) ||
		!skeletonScreen(t, skeleton, "z").Unreachable {
		t.Fatalf("skeleton = %#v", skeleton)
	}
}

func TestSkeletonEdgesOfUnreachableScreensHaveNoRole(t *testing.T) {
	text := jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"), screenEntry("c", "C"),
		edgeEntry("b", "c", "tap", ""), edgeEntry("c", "a", "tap", ""), recordEntry{
			Kind: "entry", App: "shop",
			Screen: "a",
		})
	skeleton := skeletonOf(t, composeWithRecord(t, text, "a", "b", "c"), "shop")
	if skeletonEdge(t, skeleton, "b", "c").Role != "" || skeletonEdge(t, skeleton, "c", "a").Role != "" {
		t.Fatalf("edges = %#v", skeleton.Edges)
	}
}

// entryPlan is a plan whose entries give an app's entry screens.
func entryPlan(states map[string]string) appMapPlanLoad {
	load := appMapPlanLoad{present: true}
	for _, screen := range sortedKeys(states) {
		entry := AppMapPlanEntry{Kind: planKindEntry, ProposedBy: "agent", App: "shop", Screen: screen}
		load.entries = append(load.entries, plannedEntry{
			entry: entry, key: entry.key(), digest: entry.digest(),
			state: states[screen],
		})
	}
	return load
}

// @verifies scn.appmap.e980c31718e9.unit
func TestSkeletonInfersTheFirstScreenAsEntryAndListsProposedEntries(t *testing.T) {
	project, _, _ := shopSurface("a", "b")
	input := appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{project}, identified: appsOf(t,
			[]string{"apps/shop/main"}),
		plan: entryPlan(map[string]string{"b": planPending}),
	}
	skeleton := skeletonOf(t, composeAppMap(input), "shop")
	if !skeleton.EntryInferred || len(skeleton.Entries) != 2 || skeleton.Entries[0] != (AppMapEntry{
		Screen: "a",
		Source: entryInferred,
	}) || skeleton.Entries[1] != (AppMapEntry{Screen: "b", Source: entryProposed}) {
		t.Fatalf("entries = %#v inferred %v", skeleton.Entries, skeleton.EntryInferred)
	}
	// The proposed entry takes no effect: b is not at depth 0.
	if b := skeletonScreen(t, skeleton, "b"); b.Depth != nil || !b.Unreachable {
		t.Fatalf("b = %#v", b)
	}
}

// @verifies scn.appmap.8310412f8a71.unit
func TestAnApprovedEntryReplacesTheRecordedOne(t *testing.T) {
	project, _, _ := shopSurface("a", "b", "c")
	record, _ := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"),
		screenEntry("c", "C"),
		edgeEntry("a", "b", "tap", ""), edgeEntry("b", "c", "tap", ""), recordEntry{
			Kind: "entry", App: "shop",
			Screen: "a",
		})))
	input := func(plan appMapPlanLoad) appMapInput {
		return appMapInput{
			project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{project}, identified: appsOf(t,
				[]string{"apps/shop/main"}),
			record: recordLoad{state: recordRecorded, record: record}, plan: plan,
		}
	}
	// Before the approval the entry is proposed and the recorded entry stays.
	before := skeletonOf(t, composeAppMap(input(entryPlan(map[string]string{"c": planPending}))), "shop")
	if len(before.Entries) != 2 || before.Entries[0] != (AppMapEntry{Screen: "a", Source: entryRecorded}) ||
		before.Entries[1] != (AppMapEntry{Screen: "c", Source: entryProposed}) || *skeletonScreen(t, before,
		"c").Depth != 2 {
		t.Fatalf("before = %#v", before.Entries)
	}
	// After it the approved entry wins, and a stale one only shows.
	after := skeletonOf(t, composeAppMap(input(entryPlan(map[string]string{"c": planApproved, "x": planApproved}))),
		"shop")
	if len(after.Entries) != 1 || after.Entries[0] != (AppMapEntry{Screen: "c", Source: entryApproved}) ||
		*skeletonScreen(t, after, "c").Depth != 0 || !skeletonScreen(t, after, "a").Unreachable {
		t.Fatalf("after = %#v", after.Entries)
	}
}

// @verifies scn.appmap.f4fcc434268f.unit
func TestSkeletonListsExitsAndEdgesIntoOtherApps(t *testing.T) {
	first, _, _ := shopSurface("a", "b")
	behavior := specBehavior("apps/other/main", "Use the other app")
	scope := stubScope("ui.other.1b2c3d4e5f6a", "surface-set", "Other", []stubBehavior{behavior}, "light")
	inventory := stubInventory(scope, stubMember("z", "screen", 0, "z", "light"))
	second := stubProject(ReviewScope{Kind: "specs", ID: "specs"}, "", []stubBehavior{behavior},
		stubState(scope, inventory, inventory, "approved"))
	first.model.plans[0].plan.Scopes = append(first.model.plans[0].plan.Scopes, scope)
	first.model.scopes[scope.ID] = second.model.scopes[scope.ID]
	first.model.scopes[scope.ID].plan = first.model.plans[0]
	first.report.Requirements = append(first.report.Requirements, second.report.Requirements...)
	record, problems := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"),
		screenEntry("z", "Z"), edgeEntry("a", "b", "tap", ""), edgeEntry("a", "z", "link", "Open the other app"),
		recordEdge{Kind: "edge", From: "b", Exit: "opens the phone dialer", Action: RecordAction{Kind: "system"}},
		edgeEntry("b", "z", "link", ""))))
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{first},
		identified: appsOf(t, []string{"apps/shop/main", "apps/other/main"}),
		record:     recordLoad{state: recordRecorded, record: record},
	})
	skeleton := skeletonOf(t, appMap, "shop")
	a, b := skeletonScreen(t, skeleton, "a"), skeletonScreen(t, skeleton, "b")
	if len(a.Exits) != 1 || a.Exits[0] != (AppMapExit{
		Edge:  "a > z : link Open the other app",
		Label: "Open the other app",
		App:   "other", To: "z",
	}) || len(b.Exits) != 2 {
		t.Fatalf("exits a %#v b %#v", a.Exits, b.Exits)
	}
	if b.Exits[1].Label != "z" || b.Exits[1].App != "other" ||
		b.Exits[0] != (AppMapExit{Edge: "b > exit opens the phone dialer : system", Label: "opens the phone dialer"}) {
		t.Fatalf("exits of b = %#v", b.Exits)
	}
	// Neither is an edge of the app's skeleton, so neither is a tree edge.
	if len(skeleton.Edges) != 1 || skeleton.Edges[0].Role != edgeRoleTree && skeleton.Edges[0].To != "b" {
		t.Fatalf("edges = %#v", skeleton.Edges)
	}
	if appMap.Edges[1].CrossApp != true || appMap.Edges[0].CrossApp {
		t.Fatalf("edges = %#v", appMap.Edges)
	}
}

// @verifies scn.appmap.f38e4f87ad67.unit
func TestSkeletonDescribesAJourneyForHighlighting(t *testing.T) {
	text := jsonlOf(header(), screenEntry("a", "A"), screenEntry("c", "C"), screenEntry("e", "E"),
		edgeEntry("a", "c", "swipe", "swipe to C"), edgeEntry("e", "a", "tap", "tap A"),
		flowEntry("go", "booking", RecordStep{Screen: "e"}, RecordStep{Screen: "a"}, RecordStep{Screen: "c"}),
		flowEntry("lost", "", RecordStep{Screen: "c"}),
		recordEntry{Kind: "entry", App: "shop", Screen: "e"})
	skeleton := skeletonOf(t, composeWithRecord(t, text, "a", "c", "e"), "shop")
	if len(skeleton.Journeys) != 2 {
		t.Fatalf("journeys = %#v", skeleton.Journeys)
	}
	journey := skeleton.Journeys[0]
	if journey.Flow != "go" || journey.Category != "booking" || journey.Start != "e" || journey.End != "c" ||
		journey.Screens != 3 || journey.Via != "tap A" ||
		!slices.Equal(journey.Edges, []string{"e > a : tap tap A", "a > c : swipe swipe to C"}) {
		t.Fatalf("journey = %#v", journey)
	}
	if lost := skeleton.Journeys[1]; lost.Via != "" || len(lost.Edges) != 0 || lost.Screens != 1 ||
		lost.Category != "" {
		t.Fatalf("journey = %#v", lost)
	}
}

func TestAnAppWithoutScreensHasNoSkeleton(t *testing.T) {
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, identified: appsOf(t, []string{"apps/shop/main"}),
	})
	if len(appMap.Skeletons) != 0 || composeSkeleton(skeletonInput{app: "shop"}) != nil {
		t.Fatalf("skeletons = %#v", appMap.Skeletons)
	}
}

// targetSkeletonOf is the skeleton of the rider app on a target.
func targetSkeletonOf(t *testing.T, appMap ProjectAppMapV1, target string) AppMapSkeleton {
	t.Helper()
	for _, skeleton := range appMap.Skeletons {
		if skeleton.App == "rider" && skeleton.Target == target {
			return skeleton
		}
	}
	t.Fatalf("the map has no skeleton of rider on %s: %#v", target, appMap.Skeletons)
	return AppMapSkeleton{}
}

// @verifies scn.appmap.fedcab28c982.unit
func TestEachTargetHasASkeletonOfItsOwnRecord(t *testing.T) {
	scope := stubScope("ui.rider.0a1b2c3d4e5f", "flow", "Rider", []stubBehavior{riderBehavior}, "light")
	members := []UiInventoryMember{
		targetMemberOf("p", "p", 1), targetMemberOf("q", "q", 2),
		targetMemberOf("r", "r", 3), targetMemberOf("s", "s", 4),
	}
	entry := func(screen string) recordEntry { return recordEntry{Kind: "entry", App: "rider", Screen: screen} }
	screens := []any{screenEntry("p", "P"), screenEntry("q", "Q"), screenEntry("r", "R"), screenEntry("s", "S")}
	web := targetRecordOf(t, "a", append(screens, edgeEntry("p", "q", "tap", ""), edgeEntry("q", "r", "tap", ""),
		entry("p"), entry("q"), entry("s"))...)
	mobile := targetRecordOf(t, "b", append(screens, edgeEntry("p", "s", "swipe", ""), edgeEntry("q", "p", "back", ""),
		edgeEntry("r", "q", "tap", ""), entry("r"))...)
	appMap := composeTargets(t, []appMapScope{specsOf(targetState(scope, members...))},
		map[string]recordLoad{"a": web, "b": mobile}, "a", "b")
	if len(appMap.Skeletons) != 2 || appMap.Skeletons[0].Target != "a" || appMap.Skeletons[1].Target != "b" {
		t.Fatalf("skeletons = %#v", appMap.Skeletons)
	}
	a, b := targetSkeletonOf(t, appMap, "a"), targetSkeletonOf(t, appMap, "b")
	if len(a.Entries) != 3 || len(b.Entries) != 1 || b.Entries[0].Screen != "r" ||
		b.Entries[0].Source != entryRecorded || a.EntryInferred || b.EntryInferred {
		t.Fatalf("entries = %#v %#v", a.Entries, b.Entries)
	}
	depth := func(skeleton AppMapSkeleton, key string) int { return *skeletonScreen(t, skeleton, key).Depth }
	if depth(a, "q") != 0 || depth(a, "r") != 1 || skeletonScreen(t, a, "r").Parent != "q" ||
		depth(b, "q") != 1 || depth(b, "p") != 2 || depth(b, "s") != 3 || skeletonScreen(t, b, "s").Parent != "p" {
		t.Fatalf("depths: a %#v b %#v", a.Screens, b.Screens)
	}
	if skeletonEdge(t, a, "p", "q").Role != edgeRoleLateral || skeletonEdge(t, b, "q", "p").Role != edgeRoleTree ||
		skeletonEdge(t, b, "r", "q").Role != edgeRoleTree {
		t.Fatalf("roles: a %#v b %#v", a.Edges, b.Edges)
	}
	// Neither lists the other's edges, and the map's edges name their target.
	for _, edge := range a.Edges {
		if edge.From == "r" || edge.From == "p" && edge.To == "s" {
			t.Fatalf("a lists an edge of b: %#v", edge)
		}
	}
	if len(a.Edges) != 2 || len(b.Edges) != 3 || len(appMap.Edges) != 5 {
		t.Fatalf("edges: a %d b %d all %d", len(a.Edges), len(b.Edges), len(appMap.Edges))
	}
	// The same input gives the same bytes.
	again := composeTargets(t, []appMapScope{specsOf(targetState(scope, members...))},
		map[string]recordLoad{"a": web, "b": mobile}, "a", "b")
	if again.Digest != appMap.Digest {
		t.Fatal("the digest changed")
	}
}

// @verifies scn.appmap.8797bda4e187.unit
func TestATargetWithoutARecordHasASkeletonOfItsSpecifiedScreens(t *testing.T) {
	scopeA, scopeB := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a"), targetScope("ui.rider.1b2c3d4e5f6a", "flow",
		"b")
	specs := specsOf(targetState(scopeA, targetMemberOf("p", "p", 1)),
		targetState(scopeB, targetMemberOf("p", "p", 1), targetMemberOf("q", "q", 2)))
	appMap := composeTargets(t, []appMapScope{specs}, map[string]recordLoad{
		"a": targetRecordOf(t, "a", screenEntry("p", "P"), recordEntry{Kind: "entry", App: "rider", Screen: "p"}),
	}, "a", "b")
	b := targetSkeletonOf(t, appMap, "b")
	if !b.EntryInferred || len(b.Entries) != 1 || b.Entries[0].Screen != "p" || b.Entries[0].Source != entryInferred ||
		!slices.Equal(b.Unreachable, []string{"p", "q"}) || len(b.Edges) != 0 {
		t.Fatalf("b = %#v", b)
	}
	for _, screen := range b.Screens {
		if !screen.Unreachable || screen.Depth != nil {
			t.Fatalf("screen = %#v", screen)
		}
	}
	a := targetSkeletonOf(t, appMap, "a")
	if a.EntryInferred || *skeletonScreen(t, a, "p").Depth != 0 || len(a.Unreachable) != 0 {
		t.Fatalf("a = %#v", a)
	}
	// A target with no screen has no skeleton, and an invalid record is no record.
	appMap = composeTargets(t, []appMapScope{specsOf(targetState(scopeA, targetMemberOf("p", "p", 1)))},
		map[string]recordLoad{"b": {state: recordInvalid, problems: []recordProblem{{1, "broken", false}}}}, "a", "b")
	if len(appMap.Skeletons) != 1 || appMap.Skeletons[0].Target != "a" || !appMap.Skeletons[0].EntryInferred {
		t.Fatalf("skeletons = %#v", appMap.Skeletons)
	}
}
