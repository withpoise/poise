package stele

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// appsInput is the identification input of a stub project.
func appsInput(specs []string, config *UiAppsConfig, changes ...appMapChange) appMapAppsInput {
	return appMapAppsInput{
		readmes: map[string]string{"apps/first": "The first app.", "shared/rules": "Rules."}, specs: specs,
		purposes: map[string]string{"apps/second/two": "Two."}, changes: changes, config: config,
	}
}

func appIDs(identified appMapIdentified) []string {
	ids := make([]string, 0, len(identified.apps))
	for _, app := range identified.apps {
		ids = append(ids, app.id+":"+app.source)
	}
	return ids
}

// @verifies scn.appmap.965c6a0a9fdf.unit
func TestAppsAreTheChildrenOfTheAppsRoot(t *testing.T) {
	identified, err := identifyApps(appsInput([]string{"apps/first/one", "apps/second/two", "shared/rules"}, nil))
	if err != nil {
		t.Fatal(err)
	}
	if got := appIDs(identified); !slices.Equal(got, []string{"first:structure", "second:structure"}) {
		t.Fatalf("apps = %v", got)
	}
	first := identified.apps[0]
	if first.title != "First" || first.path != "apps/first" || first.purpose != "The first app." || first.planned ||
		len(first.changes) != 0 {
		t.Fatalf("first = %#v", first)
	}
	// An app takes the purpose of its own specification without a README.
	if second := identified.apps[1]; second.purpose != "" || identified.apps[1].path != "apps/second" {
		t.Fatalf("second = %#v", second)
	}
	if len(identified.shared) != 1 || identified.shared[0] != (appMapSharedDef{
		path:    "shared/rules",
		purpose: "Rules.",
	}) {
		t.Fatalf("shared = %#v", identified.shared)
	}
	// A screen of an app's capability is in the app, one in the shared domain is in none, and a deeper folder is not
	// an app.
	if app := appOfArea(identified.apps, "apps/first/one"); app == nil || app.id != "first" {
		t.Fatalf("area app = %#v", app)
	}
	if appOfArea(identified.apps, "shared/rules") != nil || appOfArea(identified.apps, "") != nil ||
		appOfArea(identified.apps, "apps/firstly/one") != nil {
		t.Fatal("a screen outside the apps was given an app")
	}
	// A project that switches the apps root off has no structural app.
	off := ""
	none, err := identifyApps(appsInput([]string{"apps/first/one"}, &UiAppsConfig{Root: &off}))
	if err != nil || len(none.apps) != 0 || len(none.shared) != 3 {
		t.Fatalf("apps without a root = %v %v", none, err)
	}
	// A project may keep its apps at another root.
	root := "products"
	moved, err := identifyApps(appsInput([]string{"products/web/home", "apps/first/one"}, &UiAppsConfig{Root: &root}))
	if err != nil || !slices.Equal(appIDs(moved), []string{"web:structure"}) {
		t.Fatalf("apps at another root = %v %v", appIDs(moved), err)
	}
}

// @verifies scn.appmap.15fc67e6836b.unit
func TestAppsAreDeclaredAndOverriddenInTheConfiguration(t *testing.T) {
	config := &UiAppsConfig{
		Declare: []UiAppDeclaration{
			{Path: "ops/console", Title: "Operations console"},
			{Path: "apps/second", Title: "Second app", ID: "later"},
		},
		Exclude: []string{"apps/first"},
	}
	identified, err := identifyApps(appsInput([]string{"apps/first/one", "apps/second/two", "ops/console/jobs"},
		config))
	if err != nil {
		t.Fatal(err)
	}
	if got := appIDs(identified); !slices.Equal(got, []string{"later:config", "console:config"}) {
		t.Fatalf("apps = %v", got)
	}
	console, later := identified.apps[1], identified.apps[0]
	if console.title != "Operations console" || later.title != "Second app" || later.path != "apps/second" {
		t.Fatalf("apps = %#v", identified.apps)
	}
	// The excluded app's capabilities are shared, with the folder itself.
	paths := make([]string, 0)
	for _, shared := range identified.shared {
		paths = append(paths, shared.path)
	}
	if !slices.Equal(paths, []string{"apps/first", "apps/first/one", "shared/rules"}) {
		t.Fatalf("shared = %v", paths)
	}
}

// @verifies scn.appmap.74050fdc9f1b.unit
func TestAnAppThatOnlyAChangePlansIsListedAsPlanned(t *testing.T) {
	change := appMapChange{id: "third", stage: stageApproved, capabilities: []string{"apps/third/start"}}
	other := appMapChange{id: "other", stage: stagePlanned, capabilities: []string{"shared/rules"}}
	identified, err := identifyApps(appsInput([]string{"apps/first/one"}, nil, change, other))
	if err != nil {
		t.Fatal(err)
	}
	if got := appIDs(identified); !slices.Equal(got, []string{"first:structure", "third:structure"}) {
		t.Fatalf("apps = %v", got)
	}
	third := identified.apps[1]
	if !third.planned || len(third.changes) != 1 || third.changes[0] != (AppMapAppChange{
		Change: "third",
		Stage:  stageApproved,
	}) || identified.apps[0].planned {
		t.Fatalf("third = %#v", third)
	}
	appMap := composeAppMap(appMapInput{project: ProjectIdentity{Name: "shop"}, identified: identified})
	if got := appMap.Apps[1]; got.Counts.Screens != 0 || got.Counts.Flows != 0 || got.FrontEnd || !got.Planned ||
		appMap.Counts.Apps != 2 {
		t.Fatalf("app = %#v counts %#v", got, appMap.Counts)
	}
}

func TestApprovedPlanEntriesActLikeTheConfiguration(t *testing.T) {
	plan := []appMapPlanApp{
		{entry: AppMapPlanEntry{
			Kind: planKindApp, Path: "ops/console", Action: "declare", ProposedBy: "agent",
			Title: "Console",
		}, approved: true},
		{
			entry:    AppMapPlanEntry{Kind: planKindApp, Path: "apps/first", Action: "exclude", ProposedBy: "agent"},
			approved: true,
		},
		{
			entry:    AppMapPlanEntry{Kind: planKindApp, Path: "apps/second", Action: "exclude", ProposedBy: "agent"},
			approved: true,
		},
		{entry: AppMapPlanEntry{Kind: planKindApp, Path: "ops/partner", Action: "declare", ProposedBy: "agent"}},
		{entry: AppMapPlanEntry{
			Kind: planKindApp, Path: "ops/bad", ID: "Bad_Id", Action: "declare",
			ProposedBy: "human",
		}},
		{entry: AppMapPlanEntry{Kind: planKindApp, Path: "apps/third", Action: "declare", ProposedBy: "agent"}},
		{entry: AppMapPlanEntry{Kind: planKindApp, Path: "ops/side", Action: "exclude", ProposedBy: "agent"}},
	}
	input := appsInput([]string{"apps/first/one", "apps/second/two", "apps/third/three", "ops/console/jobs"},
		&UiAppsConfig{Declare: []UiAppDeclaration{{Path: "apps/second"}}})
	input.plan = plan
	identified, err := identifyApps(input)
	if err != nil {
		t.Fatal(err)
	}
	// The configuration wins over the plan for apps/second, an unapproved declaration is only proposed, and one
	// that would break the rules is left out.
	if got := appIDs(identified); !slices.Equal(got, []string{
		"second:config", "third:structure", "console:plan",
		"partner:plan",
	}) {
		t.Fatalf("apps = %v", got)
	}
	proposed := identified.apps[3]
	if !proposed.proposed || proposed.proposedBy != "agent" || identified.apps[2].proposed ||
		identified.apps[2].title != "Console" {
		t.Fatalf("apps = %#v", identified.apps)
	}
	// A proposed app owns no area, and its folder is not shared.
	if appOfArea(identified.apps, "ops/partner/x") != nil {
		t.Fatal("a proposed app owns an area")
	}
	appMap := composeAppMap(appMapInput{project: ProjectIdentity{Name: "shop"}, identified: identified})
	if appMap.Counts.Apps != 3 || len(appMap.Apps) != 4 || !appMap.Apps[3].Proposed {
		t.Fatalf("apps = %#v counts %#v", appMap.Apps, appMap.Counts)
	}
}

func TestIdentifyingAppsReportsInvalidConfigurationsAtTheFolders(t *testing.T) {
	for name, test := range map[string]struct {
		config *UiAppsConfig
		specs  []string
		want   string
	}{
		"excluding a folder that is no structural app": {
			&UiAppsConfig{Exclude: []string{"apps/missing"}},
			[]string{"apps/first/one"},
			"ui.apps.exclude names apps/missing, which is no structural app",
		},
		"a structural folder that is no valid id": {
			nil, []string{"apps/First_App/one"}, `the app at apps/First_App has the id "First_App"`,
		},
		"an id used twice": {
			&UiAppsConfig{Declare: []UiAppDeclaration{{Path: "ops/first"}}},
			[]string{"apps/first/one", "ops/first/x"},
			`the app id "first" is used by apps/first and ops/first`,
		},
		"an app below another app": {
			&UiAppsConfig{Declare: []UiAppDeclaration{{Path: "apps/first/one"}}},
			[]string{"apps/first/one"},
			"the app at apps/first/one lies below the app at apps/first",
		},
	} {
		if _, err := identifyApps(appsInput(test.specs, test.config)); err == nil || !strings.Contains(err.Error(),
			test.want) {
			t.Fatalf("%s = %v", name, err)
		}
	}
}

func TestAppsConfigurationProblemsAreNamed(t *testing.T) {
	empty := ""
	escaping := "../apps"
	for name, test := range map[string]struct {
		config UiAppsConfig
		want   string
	}{
		"a root that escapes": {UiAppsConfig{Root: &escaping}, "ui.apps.root: the path must be clean and stay inside"},
		"a switched off root": {UiAppsConfig{Root: &empty}, ""},
		"an empty declared path": {
			UiAppsConfig{Declare: []UiAppDeclaration{{Path: ""}}},
			"ui.apps.declare[0]: the path is empty",
		},
		"an absolute declared path": {
			UiAppsConfig{Declare: []UiAppDeclaration{{Path: "/ops/admin"}}},
			"ui.apps.declare[0]: the path must be relative",
		},
		"an invalid id": {
			UiAppsConfig{Declare: []UiAppDeclaration{{Path: "ops/admin", ID: "Admin"}}},
			`the app id "Admin" must use lowercase letters`,
		},
		"a duplicate id": {
			UiAppsConfig{Declare: []UiAppDeclaration{{Path: "ops/admin"}, {Path: "tools/admin"}}},
			`ui.apps.declare[1]: the app id "admin" is already used by ops/admin`,
		},
		"a path below another app": {
			UiAppsConfig{Declare: []UiAppDeclaration{{Path: "ops"}, {Path: "ops/admin"}}},
			"ui.apps.declare[1]: the path ops/admin lies at or below the app at ops",
		},
		"a path above another app": {
			UiAppsConfig{Declare: []UiAppDeclaration{{Path: "ops/admin"}, {Path: "ops"}}},
			"ui.apps.declare[1]: the path ops lies at or below the app at ops/admin",
		},
		"an invalid exclusion": {
			UiAppsConfig{Exclude: []string{"./apps/first"}},
			"ui.apps.exclude[0]: the path must be clean",
		},
	} {
		if got := appsConfigProblem(test.config, nil); !strings.Contains(got, test.want) ||
			(test.want == "") != (got == "") {
			t.Fatalf("%s = %q", name, got)
		}
	}
	if appIDOf("", "ops/admin") != "admin" || appIDOf("x", "ops/admin") != "x" || appTitleOf("",
		"ride-hail") != "Ride hail" {
		t.Fatal("app ids and titles")
	}
}

// @verifies scn.appmap.dd0f81586e84.unit
func TestAnAppHasTheTargetsItsSpecificationsDeclare(t *testing.T) {
	root := targetProject(t)
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	// The first app has a and b from its specifications and not c, which only proves behavior, and not the name
	// the project does not configure; the second app has none.
	first, second := appOfMap(t, appMap, "first"), appOfMap(t, appMap, "second")
	if got := targetNamesOf(first); !slices.Equal(got, []string{"a", "b"}) || len(second.Targets) != 0 {
		t.Fatalf("targets = %v and %v", got, second.Targets)
	}
	for _, target := range first.Targets {
		if target.Source != targetSourceSpecifications || target.Record.State != recordAbsent ||
			target.Record.Target != target.Name || target.Screens != 0 || target.Flows != 0 || target.Edges != 0 {
			t.Fatalf("target = %#v", target)
		}
	}
	// The map lists each target's record once, and the second app is as before.
	if got := appMap.Record.Targets; len(got) != 2 || got[0].Target != "a" || got[1].Target != "b" ||
		got[0].State != recordAbsent {
		t.Fatalf("record targets = %#v", got)
	}
	// A project that configures a target keeps every list in the map and every untargeted app unchanged.
	if second.Counts.Screens != 0 || len(appMap.Apps) != 2 {
		t.Fatalf("apps = %#v", appMap.Apps)
	}
}

// @verifies scn.appmap.d7bdfc58bfd9.unit
func TestTheTargetsOfAnAppAreInTheOrderTheSpecificationsDeclareThem(t *testing.T) {
	specs := []string{"apps/first/one", "apps/first/two", "apps/second/one"}
	input := appsInput(specs, nil)
	input.specTargets = []appMapSpecTargets{
		{path: "apps/first/one", targets: []string{"b", "a"}},
		{path: "apps/first/two", targets: []string{"a", "c"}},
		{path: "apps/second/one", targets: []string{"d"}},
	}
	identified, err := identifyApps(input)
	if err != nil {
		t.Fatal(err)
	}
	if got := identified.apps[0].targetNames(); !slices.Equal(got, []string{"b", "a", "c"}) ||
		!slices.Equal(identified.apps[1].targetNames(), []string{"d"}) {
		t.Fatalf("targets = %v and %v", got, identified.apps[1].targetNames())
	}
	// The map keeps the order wherever it lists the targets.
	appMap := composeAppMap(appMapInput{project: ProjectIdentity{Name: "ride"}, identified: identified})
	if got := targetNamesOf(appMap.Apps[0]); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("app targets = %v", got)
	}
	got := make([]string, 0)
	for _, state := range appMap.Record.Targets {
		got = append(got, state.Target)
	}
	if !slices.Equal(got, []string{"b", "a", "c", "d"}) {
		t.Fatalf("record states = %v", got)
	}
	// The specifications read in path order, then the delta specifications by change and path, so a change's
	// target comes after every current one.
	root := targetProject(t)
	writeFixture(t, root, "stele.config.json", `{"targets": {"a": {"paths": ["a/**"]}, "b": {"paths": ["b/**"]},
	  "c": {"paths": ["c/**"]}, "d": {"paths": ["d/**"]}}}`)
	writeTargetSpec(t, root, "apps/first/two", "<!-- stele: spec v1; targets: b, a -->")
	writeTargetSpec(t, root, "apps/first/one", "<!-- stele: spec v1; targets: a, c -->")
	writeFixture(t, root, "openspec/changes/later/proposal.md", "# Later\n")
	writeFixture(t, root, "openspec/changes/later/specs/apps/first/one/spec.md", `<!-- stele: spec v1; targets: d, b -->
## ADDED Requirements

### Requirement: Do later
Verification-ID: req.later.cccccccccccc

The app SHALL do later.

#### Scenario: Do later once
Verification-ID: scn.later.dddddddddddd

- **WHEN** a thing happens
- **THEN** another thing happens
`)
	loaded, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got := targetNamesOf(appOfMap(t, loaded, "first")); !slices.Equal(got, []string{"a", "c", "b", "d"}) {
		t.Fatalf("loaded targets = %v", got)
	}
}

// @verifies scn.appmap.543e88994632.unit
func TestTheConfigurationSplitsAnAppByTargetWithoutChangingTheSpecifications(t *testing.T) {
	input := appsInput([]string{"apps/first/one", "apps/first/two"}, &UiAppsConfig{
		Declare: []UiAppDeclaration{{Path: "apps/first", Targets: []string{"b", "a"}}},
	})
	input.specTargets = []appMapSpecTargets{{path: "apps/first/two", targets: []string{"c", "a"}}}
	identified, err := identifyApps(input)
	if err != nil {
		t.Fatal(err)
	}
	first := identified.apps[0]
	want := []appMapTargetDef{
		{"b", targetSourceConfiguration}, {"a", targetSourceBoth}, {"c", targetSourceSpecifications},
	}
	if !slices.Equal(first.targets, want) || first.source != "config" {
		t.Fatalf("targets = %v", first.targets)
	}
	// The listed targets alone make an app targeted, in a project whose specifications declare none.
	input.specTargets = nil
	only, _ := identifyApps(input)
	if got := only.apps[0].targetNames(); !slices.Equal(got, []string{"b", "a"}) {
		t.Fatalf("configured targets = %v", got)
	}
	// Nothing is added to a specification and verification reports what it reported without the setting.
	root := targetProject(t)
	before := verifyOf(t, root)
	writeFixture(t, root, "stele.config.json", `{"targets": {"a": {"paths": ["web/**"]}, "b": {"paths": ["mobile/**"]},
	  "c": {"paths": ["e2e/**"], "evidenceOnly": true}},
	  "ui": {"apps": {"declare": [{"path": "apps/second", "targets": ["b", "a"]}]}}}`)
	specBefore, _ := os.ReadFile(filepath.Join(root, "openspec/specs/apps/second/one/spec.md"))
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	second := appOfMap(t, appMap, "second")
	if got := targetNamesOf(second); !slices.Equal(got, []string{"b", "a"}) ||
		second.Targets[0].Source != targetSourceConfiguration {
		t.Fatalf("second targets = %v", second.Targets)
	}
	specAfter, _ := os.ReadFile(filepath.Join(root, "openspec/specs/apps/second/one/spec.md"))
	if string(specBefore) != string(specAfter) || verifyOf(t, root) != before {
		t.Fatal("the setting changed a specification or what verify reports")
	}
}

// verifyOf is the output of `stele verify --specs` of a project.
func verifyOf(t *testing.T, root string) string {
	t.Helper()
	_, stdout, stderr := runCommand(t, "verify", "--specs", "--root", root, "--color", "never")
	return stdout + stderr
}
