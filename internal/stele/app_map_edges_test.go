package stele

import (
	"slices"
	"testing"
)

// shopSurface is a surface set of the app `shop` presenting one screen per
// key, in the current specifications.
func shopSurface(keys ...string) (appMapScope, UiScope, *UiAdapterInventoryV1) {
	behavior := specBehavior("apps/shop/main", "Use the shop")
	scope := stubScope("ui.shop.0a1b2c3d4e5f", "surface-set", "Shop", []stubBehavior{behavior}, "light")
	members := make([]UiInventoryMember, 0, len(keys))
	for _, key := range keys {
		members = append(members, stubMember(key, "screen", 0, key, "light"))
	}
	inventory := stubInventory(scope, members...)
	return stubProject(mapSpecs, "", []stubBehavior{behavior}, stubState(scope, inventory, inventory, "approved")),
		scope, inventory
}

// composeWithRecord composes the map of a shop whose current specifications
// present the given screens and whose current record is the given text.
func composeWithRecord(t *testing.T, text string, keys ...string) ProjectAppMapV1 {
	t.Helper()
	project, _, _ := shopSurface(keys...)
	record, problems := parseAppMapRecord([]byte(text))
	if len(problems) != 0 {
		t.Fatalf("record problems = %v", problems)
	}
	return composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{project},
		identified: appsOf(t, []string{"apps/shop/main"}), record: recordLoad{state: recordRecorded, record: record},
	})
}

// @verifies scn.appmap.767ed1a7c5c3.unit
func TestEdgesLinkScreensThroughRecordedActions(t *testing.T) {
	text := jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"), screenEntry("c", "C"), screenEntry("d",
		"D"),
		recordState{Kind: "state", Screen: "b", Key: "sheet", Title: "Sheet", Presentation: "sheet"},
		edgeEntry("a", "b", "tap", "tap B"), edgeEntry("b", "c", "swipe", ""),
		recordEdge{Kind: "edge", From: "b", To: "d", State: "sheet", Action: RecordAction{Kind: "tap", Label: "tap D"}},
		recordEdge{Kind: "edge", From: "d", Exit: "opens the phone dialer", Action: RecordAction{Kind: "system"}},
		flowEntry("walk", "", RecordStep{Screen: "a"}, RecordStep{Screen: "b"}, RecordStep{Screen: "c"}))
	appMap := composeWithRecord(t, text, "a", "b", "c", "d")
	if len(appMap.Edges) != 4 || appMap.Totals.Edges != 4 {
		t.Fatalf("edges = %#v", appMap.Edges)
	}
	byTarget := map[string]AppMapEdge{}
	for _, edge := range appMap.Edges {
		byTarget[edge.From+">"+edge.To+edge.Exit] = edge
	}
	ab, bc, bd, exit := byTarget["a>b"], byTarget["b>c"], byTarget["b>d"], byTarget["d>opens the phone dialer"]
	if ab.Action != (AppMapAction{Kind: "tap", Label: "tap B"}) || !slices.Equal(ab.Flows, []string{"walk"}) ||
		!slices.Equal(bc.Flows, []string{"walk"}) || bc.Action.Kind != "swipe" || ab.App != "shop" || ab.CrossApp {
		t.Fatalf("edges a>b %#v b>c %#v", ab, bc)
	}
	if bd.State != "sheet" || len(bd.Flows) != 0 || exit.Exit != "opens the phone dialer" || exit.To != "" ||
		exit.Key != "d > exit opens the phone dialer : system" || bd.Key != "b > d @sheet : tap tap D" {
		t.Fatalf("edges b>d %#v exit %#v", bd, exit)
	}
	if a, b := screenOf(t, appMap, "a"), screenOf(t, appMap, "b"); !slices.Equal(a.LeadsTo, []string{"b"}) ||
		len(a.ReachedFrom) != 0 || !slices.Equal(b.ReachedFrom, []string{"a"}) || !slices.Equal(b.LeadsTo, []string{
		"c",
		"d",
	}) {
		t.Fatalf("screens a %#v b %#v", a, b)
	}
	// A screen without edges stays a screen of the map.
	if lone := composeWithRecord(t, jsonlOf(header(), screenEntry("a", "A")), "a", "z"); len(lone.Screens) != 2 ||
		screenOf(t, lone, "z").LeadsTo == nil || screenOf(t, lone, "z").ReachedFrom == nil {
		t.Fatalf("screens = %v", screenKeys(lone))
	}
}

func TestEdgesBetweenScreensOfDifferentAppsCrossApps(t *testing.T) {
	record, _ := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"),
		screenEntry("c", "C"), edgeEntry("a", "b", "link", "Open the other app"), edgeEntry("a", "c", "tap", ""))))
	appOf := map[string]string{"a": "one", "b": "two", "c": "one"}
	edges := composeEdges(record, appOf)
	if !edges[0].CrossApp || edges[0].App != "one" || edges[1].CrossApp {
		t.Fatalf("edges = %#v", edges)
	}
	if composeEdges(nil, appOf) == nil {
		t.Fatal("no record lists no edges, not a nil list")
	}
}

func TestAFlowWalksTheEdgeThatStartsInItsStepState(t *testing.T) {
	text := jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"),
		recordState{Kind: "state", Screen: "a", Key: "menu", Title: "Menu", Presentation: "drawer"},
		edgeEntry("a", "b", "tap", "plain"),
		recordEdge{Kind: "edge", From: "a", To: "b", State: "menu", Action: RecordAction{
			Kind:  "tap",
			Label: "from menu",
		}},
		flowEntry("lost", "", RecordStep{Screen: "b"}, RecordStep{Screen: "a"}),
		flowEntry("plain-walk", "", RecordStep{Screen: "a"}, RecordStep{Screen: "b"}),
		flowEntry("through-menu", "", RecordStep{Screen: "a", State: "menu"}, RecordStep{Screen: "b"}))
	appMap := composeWithRecord(t, text, "a", "b")
	plain, menu := appMap.Edges[0], appMap.Edges[1]
	if plain.State != "" || menu.State != "menu" || !slices.Equal(plain.Flows, []string{"plain-walk"}) ||
		!slices.Equal(menu.Flows, []string{"through-menu"}) {
		t.Fatalf("edges = %#v", appMap.Edges)
	}
	// Without a state the stateless edge is preferred, and a pair without an edge walks none.
	edges := composeEdges(&appMapRecord{edges: []recordEdge{
		{Kind: "edge", From: "a", To: "b", State: "menu", Action: RecordAction{Kind: "tap"}},
		{Kind: "edge", From: "a", To: "b", Action: RecordAction{Kind: "swipe"}},
	}}, nil)
	if walked := walkedEdges(edges, []stepRef{{screen: "a"}, {screen: "b"}, {screen: "a"}}); len(walked) != 1 ||
		walked[0] != "a > b : swipe" {
		t.Fatalf("walked = %v", walked)
	}
}
