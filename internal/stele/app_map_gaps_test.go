package stele

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"
)

// @verifies scn.appmap.f0c8cabcc2f8.unit
func TestAppMapPromptsASpecificationForADesignedButUnspecifiedScreen(t *testing.T) {
	shelf := specBehavior("shelf", "Browse the shelf")
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", []stubBehavior{shelf}, "light")
	inventory := stubInventory(flow,
		withDesign(stubMember("intro", "checkpoint", 1, "", "light"), "light", "design/intro.png", "frame-1", nil),
		withDesign(stubMember("keyed", "checkpoint", 2, "known-key", "light"), "light", "design/keyed.png", "", nil))
	catalog := &UiDesignCatalogV1{
		SchemaVersion: 1, Provider: "file", ProviderVersion: "1.0.0", Revision: "etag-9", Screens: []UiCatalogScreen{
			{
				Key: "author-profile", Title: "Author profile", Group: "Authors",
				Design: UiCatalogDesign{
					Locator: "design/author.png", Selector: "frame-9",
					Digest: digestOf("author"),
				},
				Thumbnail: stubImage("author"), Elements: map[string]int{"button": 1, "text": 4},
			},
			{Key: "intro-page", Title: "Intro page", Design: UiCatalogDesign{
				Locator: "design/intro.png", Selector: "frame-1", Digest: digestOf("intro"),
			}},
			{Key: "known-key", Title: "Known key", Design: UiCatalogDesign{
				Locator: "design/other.png",
				Digest:  digestOf("o"),
			}},
			{Key: "keyed-page", Title: "Keyed page", Design: UiCatalogDesign{
				Locator: "design/keyed.png",
				Digest:  digestOf("k"),
			}},
			{Key: "other-selector", Title: "Other selector", Design: UiCatalogDesign{
				Locator: "design/intro.png", Selector: "frame-2", Digest: digestOf("intro"),
			}},
		},
	}
	refresh := &UiCatalogRefreshRecord{SchemaVersion: 1, Status: "current"}
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, catalog: catalog, refresh: refresh,
		scopes: []appMapScope{stubProject(mapSpecs, "", []stubBehavior{shelf}, stubState(flow, inventory, inventory,
			"approved"))},
	})
	unspecified := []string{}
	for _, screen := range appMap.Screens {
		if screen.Status == appMapUnspecified {
			unspecified = append(unspecified, screen.Key)
		}
	}
	if !slices.Equal(unspecified, []string{"author-profile", "other-selector"}) {
		t.Fatalf("unspecified screens = %v", unspecified)
	}
	author := screenOf(t, appMap, "author-profile")
	if author.Area != "" || author.Group != "Authors" || author.Title != "Author profile" ||
		author.Presence != "design-only" ||
		author.Capture.State != "none" || author.Design.Reference == nil ||
		*author.Design.Reference != (AppMapDesignRef{
			Locator: "design/author.png", Selector: "frame-9",
			Digest: digestOf("author"),
		}) ||
		author.Design.Thumbnail == nil || author.Design.Thumbnail.Scope != nil || author.Elements == nil ||
		author.Elements.Total != 5 || len(author.Occurrences) != 0 || author.Behavior == nil || author.Changes == nil {
		t.Fatalf("unspecified screen = %#v", author)
	}
	// The unspecified screens come last, and the gap names the first.
	if last := appMap.Screens[len(appMap.Screens)-1].Key; last != "other-selector" {
		t.Fatalf("screens = %v", screenKeys(appMap))
	}
	gaps := appMap.Gaps
	if len(gaps) != 2 || gaps[0].Kind != gapUnspecifiedScreen || gaps[0].Target != "author-profile" ||
		gaps[0].Scope != nil || gaps[0].Link != nil || !strings.Contains(gaps[0].Reason, "author-profile") ||
		gaps[1].Target != "other-selector" {
		t.Fatalf("gaps = %#v", gaps)
	}
	if appMap.Counts.Unspecified != 2 || appMap.Counts.Screens != 4 ||
		appMap.Totals.GapsByKind[gapUnspecifiedScreen] != 2 {
		t.Fatalf("counts = %#v totals = %#v", appMap.Counts, appMap.Totals)
	}
	if appMap.Catalog != (AppMapCatalog{
		State: "stored", Provider: "file", ProviderVersion: "1.0.0", Revision: "etag-9", Screens: 5, Refresh: refresh,
	}) {
		t.Fatalf("catalog = %#v", appMap.Catalog)
	}
	// A member-wide design reference matches a catalog design with no selector.
	wide := stubMember("wide", "checkpoint", 3, "", "light")
	wide.Design = &UiReference{Ref: "design/wide.png", Digest: digestOf("wide")}
	surface := stubScope("ui.shelf.1b2c3d4e5f6a", "surface-set", "Pages", []stubBehavior{shelf}, "light")
	surfaceInventory := stubInventory(surface, wide)
	covered := composeAppMap(appMapInput{
		catalog: &UiDesignCatalogV1{Screens: []UiCatalogScreen{{
			Key: "wide-page", Title: "Wide", Design: UiCatalogDesign{Locator: "design/wide.png", Digest: digestOf("w")},
		}}},
		scopes: []appMapScope{stubProject(mapSpecs, "", []stubBehavior{shelf}, stubState(surface, surfaceInventory,
			surfaceInventory, "approved"))},
	})
	if len(covered.Gaps) != 0 || covered.Counts.Unspecified != 0 {
		t.Fatalf("gaps = %#v", covered.Gaps)
	}
}

// @verifies scn.appmap.0a9165bfff10.unit
func TestAppMapListsCoverageGapsInCanonicalOrder(t *testing.T) {
	shelf, lists := specBehavior("shelf", "Browse the shelf"), changeBehavior("lists", "lists", "Keep a list")
	// An approved specifications scope has a required render that never ran.
	pages := stubScope("ui.shelf.0a1b2c3d4e5f", "surface-set", "Pages", []stubBehavior{shelf}, "light")
	pagesInventory := stubInventory(pages, withDesign(stubMember("page", "screen", 0, "", "light"), "light",
		"design/page.png", "", nil))
	neverRan := stubCapture(pages, "page", "light", "render", "not-run", nil)
	unavailable := stubCapture(pages, "page", "light", "accessibility", "unavailable",
		resultWith(func(entry *UiResultEntry) {
			entry.Reason = "the provider is down"
		}))
	passed := stubCapture(pages, "page", "light", "interaction", "passed", nil)
	// A change's surface set has no inventory, and one of its flow's
	// checkpoints lacks a dark design under the optional policy.
	surface := stubScope("ui.lists.1b2c3d4e5f6a", "surface-set", "Privacy", []stubBehavior{lists}, "light")
	flow := stubScope("ui.lists.2c3d4e5f6a7b", "flow", "List flow", []stubBehavior{lists}, "light", "dark")
	dark := withDesign(stubMember("add", "checkpoint", 1, "", "light", "dark"), "light", "design/add.png", "", nil)
	flowInventory := stubInventory(flow, dark)
	appMap := composeStubs(
		stubProject(mapChange("lists"), stageApproved, []stubBehavior{lists},
			stubState(surface, nil, nil, "pending"), stubState(flow, flowInventory, nil, "pending")),
		stubProject(mapSpecs, "", []stubBehavior{shelf},
			stubState(pages, pagesInventory, pagesInventory, "approved", neverRan, unavailable, passed)))
	kinds, targets := []string{}, []string{}
	for _, gap := range appMap.Gaps {
		kinds, targets = append(kinds, gap.Kind), append(targets, gap.Target)
	}
	if !slices.Equal(kinds, []string{gapInventoryMissing, gapDesignMissing, gapCaptureMissing, gapCaptureMissing}) ||
		!slices.Equal(targets, []string{
			surface.ID, flow.ID + ".add.dark", pages.ID + ".page.light.accessibility",
			pages.ID + ".page.light.render",
		}) {
		t.Fatalf("gaps = %v %v", kinds, targets)
	}
	inventory, design, accessibility, render := appMap.Gaps[0], appMap.Gaps[1], appMap.Gaps[2], appMap.Gaps[3]
	if inventory.Scope == nil || *inventory.Scope != mapChange("lists") || inventory.Link == nil ||
		inventory.Link.ID != lists.id || inventory.Link.Title != "Keep a list" ||
		!strings.Contains(inventory.Reason, "has no current inventory") {
		t.Fatalf("inventory gap = %#v", inventory)
	}
	if !strings.Contains(design.Reason, "member add has no design for variant dark (optional)") {
		t.Fatalf("design gap = %#v", design)
	}
	if *render.Scope != mapSpecs || !strings.Contains(render.Reason, "required render capture of member page in "+
		"variant light is not-run") || !strings.Contains(accessibility.Reason, "is unavailable: the provider is down") {
		t.Fatalf("capture gaps = %#v %#v", render, accessibility)
	}
	if appMap.Totals.Gaps != 4 || appMap.Totals.GapsByKind[gapCaptureMissing] != 2 ||
		appMap.Totals.GapsByKind[gapUnspecifiedScreen] != 0 {
		t.Fatalf("totals = %#v", appMap.Totals)
	}
	// A required design is listed as required, and an unapproved scope's captures are no gap.
	required := stubScope("ui.shelf.3d4e5f6a7b8c", "surface-set", "Required", nil, "light")
	required.DesignCoverage = &UiDesignCoveragePolicy{Missing: "required"}
	requiredInventory := stubInventory(required, stubMember("bare", "screen", 0, "", "light"))
	state := stubState(required, requiredInventory, nil, "pending", stubCapture(required, "bare", "light", "render",
		"not-run", nil))
	gaps := composeStubs(stubProject(mapSpecs, "", nil, state)).Gaps
	if len(gaps) != 1 || !strings.Contains(gaps[0].Reason, "(required)") || gaps[0].Link != nil {
		t.Fatalf("required gaps = %#v", gaps)
	}
}

func TestAppMapSortsGapsByKindScopeTargetAndReason(t *testing.T) {
	change, specs := mapChange("alpha"), mapSpecs
	gaps := []AppMapGap{
		{Kind: gapCaptureMissing, Scope: &specs, Target: "b"},
		{Kind: gapDesignMissing, Scope: &change, Target: "z"},
		{Kind: gapDesignMissing, Scope: &specs, Target: "z", Reason: "b"},
		{Kind: gapDesignMissing, Scope: &specs, Target: "z", Reason: "a"},
		{Kind: gapDesignMissing, Scope: &specs, Target: "a"},
		{Kind: gapUnspecifiedScreen, Target: "u"},
		{Kind: gapInventoryMissing, Scope: &change, Target: "i"},
	}
	sortGaps(gaps, func(string, string) int { return 0 })
	var order []string
	for _, gap := range gaps {
		order = append(order, gap.Kind+":"+gap.Target+gap.Reason)
	}
	want := []string{
		"unspecified-screen:u", "inventory-missing:i", "design-missing:a", "design-missing:za",
		"design-missing:zb", "design-missing:z", "capture-missing:b",
	}
	if !slices.Equal(order, want) {
		t.Fatalf("order = %v", order)
	}
}

// The map lists gaps and never changes what verification reports: the same
// project, with and without a stored catalog and after the map was composed,
// answers verify and validate with the same output and exit codes.
//
// @verifies scn.appmap.0a9165bfff10.unit
func TestAppMapGapsNeverChangeVerificationOutput(t *testing.T) {
	originalTests, originalSpecs := runProjectScenarios, validateProjectOpenSpec
	t.Cleanup(func() { runProjectScenarios, validateProjectOpenSpec = originalTests, originalSpecs })
	runProjectScenarios = func(testRequest) (testRun, error) {
		return testRun{evidence: Evidence{Outcome: "passed"}}, nil
	}
	validateProjectOpenSpec = func(string, verificationScope) (bool, error) { return true, nil }
	root := discoveredFixture(t)
	observe := func() []string {
		t.Helper()
		outputs := make([]string, 0, 4)
		for _, arguments := range [][]string{
			{"verify", "--json"},
			{"verify", "--stage", "proposal", "--json"},
			{"validate", "--json", "--color", "never"},
			{"ui", "show", "--json"},
		} {
			var stdout bytes.Buffer
			// Standard error carries progress with timings, which differ per run.
			code := Run(append(arguments, "--root", root, "--change", "checkout"), &stdout, io.Discard)
			outputs = append(outputs, strings.Join([]string{
				strings.Join(arguments, " "), stdout.String(), string(rune('0' + code)),
			}, "\x00"))
		}
		return outputs
	}
	without := observe()
	writeFixture(t, root, uiCatalogPath,
		`{"schemaVersion":1,"provider":"file","providerVersion":"1","screens":[{"key":"extra",`+
			`"title":"Extra","design":{"locator":"design/extra.png","digest":"`+digestOf("extra")+`"}}]}`)
	writeFixture(t, root, uiCatalogRefresh, `{"schemaVersion":1,"status":"unavailable","reason":"offline"}`)
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil || appMap.Totals.Gaps == 0 {
		t.Fatalf("map = %v, gaps = %d", err, appMap.Totals.Gaps)
	}
	with := observe()
	if !slices.Equal(without, with) {
		t.Fatalf("verification output changed with a catalog:\n%q\n%q", without, with)
	}
}

// gapsOfKind lists the gaps of a kind as `subject for target`.
func gapsOfKind(appMap ProjectAppMapV1, kind string) []string {
	listed := make([]string, 0)
	for _, gap := range appMap.Gaps {
		if gap.Kind == kind {
			listed = append(listed, gap.Target+" for "+gap.ForTarget)
		}
	}
	return listed
}

// @verifies scn.appmap.e4392e013d84.integration
func TestTheMapShowsWhereASpecificationCoversATargetAndTheRecordingLacksIt(t *testing.T) {
	// A screen that an untargeted scope specifies for the targets a, b, and c: the record of a has it, the record
	// of b exists without it, and c has no record.
	scope := stubScope("ui.rider.0a1b2c3d4e5f", "flow", "Rider", []stubBehavior{riderBehavior}, "light")
	specs := specsOf(targetState(scope, targetMemberOf("k", "k", 1)))
	appMap := composeTargets(t, []appMapScope{specs}, map[string]recordLoad{
		"a": targetRecordOf(t, "a", screenEntry("k", "K")), "b": targetRecordOf(t, "b", screenEntry("other", "Other")),
	}, "a", "b", "c")
	if got := gapsOfKind(appMap, gapUnrecordedScreen); !slices.Equal(got, []string{"k for b"}) {
		t.Fatalf("unrecorded screens = %v", got)
	}
	if got := gapsOfKind(appMap, gapUnrecordedTarget); !slices.Equal(got, []string{"c for c"}) {
		t.Fatalf("unrecorded targets = %v", got)
	}
	if appMap.Totals.GapsByKind[gapUnrecordedScreen] != 1 || appMap.Totals.GapsByKind[gapUnrecordedTarget] != 1 ||
		appMap.Totals.GapsByKind[gapUnrecordedJourney] != 2 || appMap.Totals.GapsByKind[gapDesignMissing] != 1 {
		t.Fatalf("gaps = %#v", appMap.Gaps)
	}
	// An untargeted project reports no kind of this change, and an invalid record is no gap of its target.
	plain := composeStubs(stubProject(mapSpecs, "", []stubBehavior{riderBehavior},
		targetState(scope, targetMemberOf("k", "k", 1))))
	if _, listed := plain.Totals.GapsByKind[gapUnrecordedTarget]; listed || len(plain.Totals.GapsByKind) != 6 {
		t.Fatalf("totals = %#v", plain.Totals.GapsByKind)
	}
	broken := composeTargets(t, []appMapScope{specs}, map[string]recordLoad{
		"a": targetRecordOf(t, "a", screenEntry("k", "K")),
		"b": {state: recordInvalid, problems: []recordProblem{{1, "broken", false}}},
	}, "a", "b")
	if len(gapsOfKind(broken, gapUnrecordedTarget)) != 0 || len(gapsOfKind(broken, gapUnrecordedScreen)) != 0 {
		t.Fatalf("gaps = %#v", broken.Gaps)
	}
	// Verification and validation report what they reported without the records, in one Git repository.
	originalTests, originalSpecs := runProjectScenarios, validateProjectOpenSpec
	t.Cleanup(func() { runProjectScenarios, validateProjectOpenSpec = originalTests, originalSpecs })
	runProjectScenarios = func(testRequest) (testRun, error) {
		return testRun{evidence: Evidence{Outcome: "passed"}}, nil
	}
	validateProjectOpenSpec = func(string, verificationScope) (bool, error) { return true, nil }
	root := targetProject(t)
	fixtureGit(t, root, "init", "--quiet")
	observe := func() string {
		t.Helper()
		outputs := make([]string, 0, 2)
		for _, arguments := range [][]string{{"verify", "--specs", "--json"}, {
			"validate", "--specs", "--json",
			"--color", "never",
		}} {
			var stdout bytes.Buffer
			code := Run(append(arguments, "--root", root), &stdout, io.Discard)
			outputs = append(outputs, strings.Join(arguments, " ")+"\x00"+stdout.String()+"\x00"+string(rune('0'+code)))
		}
		return strings.Join(outputs, "\x01")
	}
	without := observe()
	writeFixture(t, root, appMapRecordDir+"/record.a.jsonl", jsonlOf(targetHeaderOf("a", "1"), screenEntry("k", "K")))
	writeFixture(t, root, appMapRecordDir+"/record.b.jsonl", jsonlOf(targetHeaderOf("b", "1")))
	if mapped, err := ComposeAppMap(root, AppMapRequest{}); err != nil || len(gapsOfKind(mapped,
		gapUnrecordedTarget)) != 0 {
		t.Fatalf("map = %v %v", err, mapped.Gaps)
	}
	if with := observe(); with != without {
		t.Fatalf("verification output changed with the records:\n%q\n%q", without, with)
	}
}

// @verifies scn.appmap.4083f2c6929f.unit
func TestAScreenOfOneTargetIsNoGapForTheOther(t *testing.T) {
	scope := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a")
	appMap := composeTargets(t, []appMapScope{specsOf(targetState(scope, targetMemberOf("share", "share", 1)))},
		map[string]recordLoad{
			"a": targetRecordOf(t, "a", screenEntry("share", "Share")), "b": targetRecordOf(t, "b", screenEntry("x",
				"X")),
		}, "a", "b")
	for _, gap := range appMap.Gaps {
		if gap.Target == "share" {
			t.Fatalf("a gap names the screen: %#v", gap)
		}
	}
	// A scope of a change does not specify a screen for a target, so the current record may lack it.
	change := targetScope("ui.rider.1b2c3d4e5f6a", "flow", "b")
	later := stubProject(mapChange("later"), stagePlanned, []stubBehavior{riderBehavior},
		targetState(change, targetMemberOf("fresh", "fresh", 1)))
	appMap = composeTargets(t, []appMapScope{specsOf(targetState(scope, targetMemberOf("share", "share", 1))), later},
		map[string]recordLoad{"a": targetRecordOf(t, "a", screenEntry("share", "Share")), "b": targetRecordOf(t, "b")},
		"a", "b")
	if got := gapsOfKind(appMap, gapUnrecordedScreen); len(got) != 0 {
		t.Fatalf("gaps = %v", got)
	}
}

func TestTheGapsOfATargetNameTheJourneyTheRouteAndTheScope(t *testing.T) {
	flow := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a")
	other := targetScope("ui.rider.1b2c3d4e5f6a", "flow", "b")
	other.Design.Locator = ""
	unlinked := targetScope("ui.rider.2c3d4e5f6a7b", "flow", "a")
	unlinked.Links = UiLinks{}
	state := stubState(other, nil, nil, "pending")
	specs := specsOf(targetState(flow, targetMemberOf("k", "k", 1)), state,
		targetState(unlinked, targetMemberOf("u", "u", 1)))
	// Target a records the journey through an approved key journey of the plan, target b records no flow.
	journey := recordFlow{Kind: "flow", ID: "book", Title: "Book", Steps: []RecordStep{{Screen: "k"}}}
	input := appMapInput{
		project: ProjectIdentity{Name: "ride"}, scopes: []appMapScope{specs}, identified: targetApps(t, "a", "b"),
		targetRecords: map[string]recordLoad{
			"a": targetRecordOf(t, "a", screenEntry("home", "Home"), screenEntry("k", "K"), journey),
			"b": targetRecordOf(t, "b", screenEntry("home", "Home")),
		},
		targetRoutes: map[string]*appMapRoutes{
			"a": {Routes: []AppMapRoute{{Route: "/home", Source: RecordSource{Path: "web/home.tsx"}}}},
			"b": {Routes: []AppMapRoute{{Route: "/home", Source: RecordSource{Path: "mobile/home.tsx"}}}},
		},
		plan: appMapPlanLoad{entries: []plannedEntry{{
			entry: AppMapPlanEntry{Kind: planKindJourney, ID: "book", Title: "Book", Links: []string{riderBehavior.id}},
			state: planApproved,
		}}},
		links: map[string]appMapLink{riderBehavior.id: {
			kind: "requirement", title: "Book a ride",
			area: "apps/rider/book",
		}},
	}
	appMap := composeAppMap(input)
	if got := gapsOfKind(appMap, gapUnrecordedJourney); !slices.Equal(got, []string{other.ID + " for b"}) {
		t.Fatalf("journeys = %v", got)
	}
	// The static routes are compared with the record of their own target, and a scope of a target names it.
	routes := gapsOfKind(appMap, gapUnrecordedRoute)
	slices.Sort(routes)
	if !slices.Equal(routes, []string{"/home for a", "/home for b"}) {
		t.Fatalf("routes = %v", routes)
	}
	if got := gapsOfKind(appMap, gapInventoryMissing); !slices.Equal(got, []string{other.ID + " for b"}) {
		t.Fatalf("inventory = %v", got)
	}
}

func TestGapsOfOneKindAndSubjectAreOrderedByTheTargetsOfTheirApp(t *testing.T) {
	gaps := []AppMapGap{
		{Kind: gapUnrecordedScreen, App: "rider", Target: "k", ForTarget: "b", Reason: "same"},
		{Kind: gapUnrecordedScreen, App: "rider", Target: "k", ForTarget: "a", Reason: "same"},
		{Kind: gapUnrecordedScreen, App: "rider", Target: "k", Reason: "same"},
	}
	rank := func(app, target string) int {
		return slices.Index([]string{"", "b", "a"}, target)
	}
	sortGaps(gaps, rank)
	if gaps[0].ForTarget != "" || gaps[1].ForTarget != "b" || gaps[2].ForTarget != "a" {
		t.Fatalf("gaps = %#v", gaps)
	}
}
