package stele

import (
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
		if got := appsConfigProblem(test.config); !strings.Contains(got, test.want) ||
			(test.want == "") != (got == "") {
			t.Fatalf("%s = %q", name, got)
		}
	}
	if appIDOf("", "ops/admin") != "admin" || appIDOf("x", "ops/admin") != "x" || appTitleOf("",
		"ride-hail") != "Ride hail" {
		t.Fatal("app ids and titles")
	}
}
