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
	sortGaps(gaps)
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
