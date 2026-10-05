package stele

import (
	"slices"
	"strings"
	"testing"
)

// The helpers of the tests of an app with targets: the app `rider` whose
// specifications declare the targets a and b, its UI scopes per target, and
// the record of each target.

// riderBehavior is a requirement of the rider app's specification, and
// extraBehavior one of its specification that declares no targets.
var (
	riderBehavior = specBehavior("apps/rider/book", "Book a ride")
	extraBehavior = specBehavior("apps/rider/extra", "Rate a ride")
)

// targetApps identifies the apps of a project whose rider specification
// declares the listed targets and another app, `driver`, declares none.
func targetApps(t *testing.T, declared ...string) appMapIdentified {
	t.Helper()
	identified, err := identifyApps(appMapAppsInput{
		readmes: map[string]string{}, specs: []string{"apps/rider/book", "apps/rider/extra", "apps/driver/trips"},
		purposes:    map[string]string{},
		specTargets: []appMapSpecTargets{{path: "apps/rider/book", targets: declared}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return identified
}

// targetScope is a UI scope of the rider app for a target, or for none.
func targetScope(id, kind, target string) UiScope {
	scope := stubScope(id, kind, "Scope "+id, []stubBehavior{riderBehavior}, "light")
	scope.Target = target
	return scope
}

// targetMemberOf is a member that presents the screen key in the light variant.
func targetMemberOf(key, screen string, order int) UiInventoryMember {
	return stubMember("m-"+key, "checkpoint", order, screen, "light")
}

// targetState is the state of a scope over members, approved.
func targetState(scope UiScope, members ...UiInventoryMember) *uiScopeState {
	inventory := stubInventory(scope, members...)
	return stubState(scope, inventory, inventory, "approved")
}

// targetRecordOf is the record of a target with its header and the entries.
func targetRecordOf(t *testing.T, target string, entries ...any) recordLoad {
	t.Helper()
	head := header()
	head.Target = target
	record, problems := parseAppMapRecordFor([]byte(jsonlOf(append([]any{head}, entries...)...)), target)
	if len(problems) > 0 {
		t.Fatalf("the record of %s has problems: %v", target, problems)
	}
	return recordLoad{target: target, state: recordRecorded, record: record}
}

// composeTargets composes the map of the rider app and the driver app from
// scopes and the records of the targets.
func composeTargets(t *testing.T, scopes []appMapScope, records map[string]recordLoad, declared ...string,
) ProjectAppMapV1 {
	t.Helper()
	return composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "ride"}, scopes: scopes, identified: targetApps(t, declared...),
		targetRecords: records,
	})
}

// specsOf is the project scope of the current specifications over states.
func specsOf(states ...*uiScopeState) appMapScope {
	return stubProject(mapSpecs, "", []stubBehavior{riderBehavior}, states...)
}

// sideOf is the side of a screen for a target.
func sideOf(t *testing.T, screen AppMapScreen, target string) AppMapScreenSide {
	t.Helper()
	for _, side := range screen.Targets {
		if side.Target == target {
			return side
		}
	}
	t.Fatalf("the screen %s has no side for %s: %#v", screen.Key, target, screen.Targets)
	return AppMapScreenSide{}
}

func sideTargets(screen AppMapScreen) []string {
	targets := make([]string, 0, len(screen.Targets))
	for _, side := range screen.Targets {
		targets = append(targets, side.Target)
	}
	return targets
}

func TestSpreadNamesTheTargetsInTheOrderOfTheApp(t *testing.T) {
	targets := []string{"web", "mobile", "tv"}
	on := func(names ...string) func(string) bool {
		return func(target string) bool { return slices.Contains(names, target) }
	}
	for name, test := range map[string]struct {
		present func(string) bool
		want    *AppMapSpread
	}{
		"all":  {on("tv", "web", "mobile"), &AppMapSpread{Targets: targets, Extent: extentAll}},
		"some": {on("tv", "web"), &AppMapSpread{Targets: []string{"web", "tv"}, Extent: extentSome}},
		"one":  {on("mobile"), &AppMapSpread{Targets: []string{"mobile"}, Extent: extentOne}},
		"none": {on(), nil},
	} {
		got := spreadOf(targets, test.present)
		if test.want == nil && got != nil || test.want != nil && (got == nil || got.Extent != test.want.Extent ||
			!slices.Equal(got.Targets, test.want.Targets)) {
			t.Fatalf("%s: spread = %#v, want %#v", name, got, test.want)
		}
	}
	// An app with a single target has every target.
	if got := spreadOf([]string{"web"}, on("web")); got.Extent != extentAll {
		t.Fatalf("one target = %#v", got)
	}
}

// targetConfig is the stele.config.json of a project that configures the
// targets a and b, which hold the code of web and mobile, and c, which only
// proves behavior.
const targetConfig = `{"targets": {
  "a": {"paths": ["web/**", "shared/**"]},
  "b": {"paths": ["mobile/**", "shared/**"]},
  "c": {"paths": ["e2e/**"], "evidenceOnly": true}
}}
`

// writeTargetSpec writes the specification of a capability with the annotation
// and a requirement of its own.
func writeTargetSpec(t *testing.T, root, capability, annotation string) {
	t.Helper()
	name := strings.NewReplacer("/", "", "-", "").Replace(capability)
	writeFixture(t, root, "openspec/specs/"+capability+"/spec.md", annotation+`
# `+name+` Specification

## Purpose

The `+name+`.

## Requirements

### Requirement: Do `+name+`
Verification-ID: req.`+name+`.aaaaaaaaaaaa

The app SHALL do `+name+`.

#### Scenario: Do `+name+` once
Verification-ID: scn.`+name+`.bbbbbbbbbbbb

- **WHEN** a thing happens
- **THEN** another thing happens
`)
}

// targetProject is a project with the apps `first` and `second`: the first has
// two specifications that declare the targets a, b, and c, and one with none,
// and the second declares none.
func targetProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "stele.config.json", targetConfig)
	writeTargetSpec(t, root, "apps/first/one", "<!-- stele: spec v1; targets: a, b -->")
	writeTargetSpec(t, root, "apps/first/two", "<!-- stele: spec v1; targets: b, c, nope -->")
	writeTargetSpec(t, root, "apps/first/three", "<!-- stele: spec v1 -->")
	writeTargetSpec(t, root, "apps/second/one", "<!-- stele: spec v1 -->")
	return root
}

// targetNamesOf lists the names of an app's targets in the composed map.
func targetNamesOf(app AppMapApp) []string {
	names := make([]string, 0, len(app.Targets))
	for _, target := range app.Targets {
		names = append(names, target.Name)
	}
	return names
}

func appOfMap(t *testing.T, appMap ProjectAppMapV1, id string) AppMapApp {
	t.Helper()
	for _, app := range appMap.Apps {
		if app.ID == id {
			return app
		}
	}
	t.Fatalf("the map has no app %s", id)
	return AppMapApp{}
}

func TestTheEdgesOfTheProjectAndOfATargetAreListedApart(t *testing.T) {
	scope := stubScope("ui.rider.0a1b2c3d4e5f", "flow", "Rider", []stubBehavior{riderBehavior}, "light")
	specs := specsOf(targetState(scope, targetMemberOf("k", "k", 1), targetMemberOf("l", "l", 2)))
	untargeted, problems := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("k", "K"), screenEntry("l", "L"),
		edgeEntry("k", "l", "tap", ""))))
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "ride"}, scopes: []appMapScope{specs}, identified: targetApps(t, "a", "b"),
		record: recordLoad{state: recordRecorded, record: untargeted},
		targetRecords: map[string]recordLoad{
			"a": targetRecordOf(t, "a", screenEntry("k", "K"), screenEntry("l", "L"), edgeEntry("k", "l", "tap", "")),
		},
	})
	// The same edge in the project's record and in the record of a is two edges, the project's first.
	if len(appMap.Edges) != 2 || appMap.Edges[0].Target != "" || appMap.Edges[1].Target != "a" {
		t.Fatalf("edges = %#v", appMap.Edges)
	}
	// The screens of an app with targets take their edges from the sides, so the project's record gives them none.
	if screen := screenOf(t, appMap, "k"); len(screen.LeadsTo) != 0 || !slices.Equal(sideOf(t, screen, "a").LeadsTo,
		[]string{"l"}) {
		t.Fatalf("screen = %#v", screen)
	}
}
