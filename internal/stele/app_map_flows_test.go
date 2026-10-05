package stele

import (
	"slices"
	"testing"
)

// flowsOfTarget lists the flows of a map on a target as origin and ID.
func flowsOfTarget(appMap ProjectAppMapV1, target string) []AppMapFlow {
	flows := make([]AppMapFlow, 0)
	for _, flow := range appMap.Flows {
		if flow.Target == target {
			flows = append(flows, flow)
		}
	}
	return flows
}

// @verifies scn.appmap.f966f2a71126.unit
func TestFlowsOfOneJourneyOnSeveralTargetsAreSiblings(t *testing.T) {
	scopeA, scopeB := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a"), targetScope("ui.rider.1b2c3d4e5f6a", "flow",
		"b")
	specs := specsOf(targetState(scopeA, targetMemberOf("k", "k", 1), targetMemberOf("l", "l", 2)),
		targetState(scopeB, targetMemberOf("k", "k", 1), targetMemberOf("m", "m", 2)))
	// A recorded flow with the title of the journey exists on target a only.
	recorded := recordFlow{
		Kind: "flow", ID: "book-a-ride", Title: "Scope " + scopeA.ID,
		Steps: []RecordStep{{Screen: "k"}},
	}
	appMap := composeTargets(t, []appMapScope{specs}, map[string]recordLoad{
		"a": targetRecordOf(t, "a", screenEntry("k", "K"), recorded),
	}, "a", "b")
	var flowA, flowB, recordedA AppMapFlow
	for _, flow := range appMap.Flows {
		switch {
		case flow.Origin == flowOriginRecord:
			recordedA = flow
		case flow.Target == "a":
			flowA = flow
		default:
			flowB = flow
		}
	}
	if flowA.UiScope != scopeA.ID || flowB.UiScope != scopeB.ID {
		t.Fatalf("flows = %#v", appMap.Flows)
	}
	if want := []AppMapFlowSibling{{Flow: scopeB.ID, Scope: mapSpecs, Target: "b"}}; !slices.Equal(flowA.Siblings,
		want) {
		t.Fatalf("siblings of a = %#v", flowA.Siblings)
	}
	if want := []AppMapFlowSibling{{Flow: scopeA.ID, Scope: mapSpecs, Target: "a"}}; !slices.Equal(flowB.Siblings,
		want) {
		t.Fatalf("siblings of b = %#v", flowB.Siblings)
	}
	for _, flow := range []AppMapFlow{flowA, flowB} {
		if flow.Spread == nil || flow.Spread.Extent != extentAll || !slices.Equal(flow.Spread.Targets, []string{
			"a",
			"b",
		}) {
			t.Fatalf("spread = %#v", flow.Spread)
		}
	}
	if len(recordedA.Siblings) != 0 || recordedA.Target != "a" || recordedA.Spread == nil ||
		recordedA.Spread.Extent != extentOne {
		t.Fatalf("recorded = %#v", recordedA)
	}
}

// @verifies scn.appmap.0cf143a80edc.unit
func TestAJourneyOfOneTargetIsMarkedAsOnThatTargetOnly(t *testing.T) {
	other := specBehavior("apps/rider/book", "Pay for a ride")
	other.id = "req.apps/rider/book.fedcba987654"
	scopeA := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a")
	scopeB := targetScope("ui.rider.1b2c3d4e5f6a", "flow", "b")
	scopeB.Links = UiLinks{Requirements: []string{other.id}}
	specs := stubProject(mapSpecs, "", []stubBehavior{riderBehavior, other},
		targetState(scopeA, targetMemberOf("k", "k", 1)), targetState(scopeB, targetMemberOf("k", "k", 1)))
	appMap := composeTargets(t, []appMapScope{specs}, nil, "a", "b")
	for _, flow := range appMap.Flows {
		if len(flow.Siblings) != 0 || flow.Spread == nil || flow.Spread.Extent != extentOne ||
			!slices.Equal(flow.Spread.Targets, []string{flow.Target}) {
			t.Fatalf("flow = %#v", flow)
		}
	}
	if len(appMap.Flows) != 2 {
		t.Fatalf("flows = %#v", appMap.Flows)
	}
}

func TestAFlowScopeOfNoTargetIsListedOnceForEveryTargetOfItsApp(t *testing.T) {
	scope := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "")
	driver := stubScope("ui.driver.1b2c3d4e5f6a", "flow", "Accept", []stubBehavior{specBehavior("apps/driver/trips",
		"Accept a trip")}, "light")
	foreign := targetScope("ui.rider.2c3d4e5f6a7b", "flow", "tv")
	foreign.Links = UiLinks{Requirements: []string{extraBehavior.id}}
	specs := stubProject(mapSpecs, "", []stubBehavior{riderBehavior, extraBehavior, specBehavior("apps/driver/trips",
		"Accept a trip")},
		targetState(scope, targetMemberOf("k", "k", 1)), targetState(driver, targetMemberOf("d", "d", 1)),
		targetState(foreign, targetMemberOf("f", "f", 1)))
	appMap := composeTargets(t, []appMapScope{specs}, nil, "b", "a")
	// The app's targets are in declared order, so the flow of target b comes first.
	rider := make([]string, 0)
	for _, flow := range appMap.Flows {
		if flow.App == "rider" && flow.UiScope == scope.ID {
			rider = append(rider, flow.Target)
			if len(flow.Siblings) != 1 || flow.Spread.Extent != extentAll {
				t.Fatalf("flow = %#v", flow)
			}
		}
	}
	if !slices.Equal(rider, []string{"b", "a"}) {
		t.Fatalf("targets = %v", rider)
	}
	// A flow scope for a target that the app does not have is listed for every target, and a flow of an app
	// without targets names none.
	if got := flowsOfTarget(appMap, ""); len(got) != 1 || got[0].App != "driver" || got[0].Spread != nil {
		t.Fatalf("untargeted flows = %#v", got)
	}
	if got := len(flowsOfTarget(appMap, "a")) + len(flowsOfTarget(appMap, "b")); got != 4 {
		t.Fatalf("flows = %d", got)
	}
}

func TestTheSameJourneyRulesFollowTheLinkedBehaviorAndTheRecordID(t *testing.T) {
	flow := func(origin, id, target, link string) AppMapFlow {
		listed := AppMapFlow{ID: id, Origin: origin, App: "rider", Scope: mapSpecs, Target: target}
		if link != "" {
			listed.Behavior = []AppMapBehavior{{ID: link}}
		}
		return listed
	}
	for name, test := range map[string]struct {
		left, right AppMapFlow
		want        bool
	}{
		"the same first link": {
			flow(flowOriginScope, "x", "a", "r1"), flow(flowOriginScope, "y", "b", "r1"),
			true,
		},
		"another first link": {
			flow(flowOriginScope, "x", "a", "r1"), flow(flowOriginScope, "y", "b", "r2"),
			false,
		},
		"recorded with the same id": {flow(flowOriginRecord, "walk", "a", ""), flow(flowOriginRecord, "walk", "b",
			""), true},
		"recorded with another id": {flow(flowOriginRecord, "walk", "a", ""), flow(flowOriginRecord, "run", "b",
			""), false},
		"a scope with the same id": {
			flow(flowOriginScope, "walk", "a", ""), flow(flowOriginScope, "walk", "b", ""),
			false,
		},
		"one links and one does not": {flow(flowOriginRecord, "walk", "a", "r1"), flow(flowOriginRecord, "walk", "b",
			""), false},
		"the same target": {
			flow(flowOriginScope, "x", "a", "r1"), flow(flowOriginScope, "y", "a", "r1"),
			false,
		},
		"another app": {
			flow(flowOriginScope, "x", "a", "r1"),
			func() AppMapFlow { f := flow(flowOriginScope, "y", "b", "r1"); f.App = "driver"; return f }(), false,
		},
		"another project scope": {
			flow(flowOriginScope, "x", "a", "r1"),
			func() AppMapFlow {
				f := flow(flowOriginScope, "y", "b",
					"r1")
				f.Scope = mapChange("c")
				return f
			}(), false,
		},
	} {
		if got := sameJourney(test.left, test.right); got != test.want {
			t.Fatalf("%s = %v", name, got)
		}
	}
}
