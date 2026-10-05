package stele

import (
	"slices"
	"strings"
	"testing"
)

// resultWith is a stored capture result carrying media.
func resultWith(edit func(*UiResultEntry)) *UiStoredCapture {
	stored := &UiStoredCapture{}
	edit(&stored.UiResultEntry)
	return stored
}

// @verifies scn.appmap.7cc44edc7e43.unit
func TestAppMapJoinsACheckpointAndAScreenThatDeclareTheSameKey(t *testing.T) {
	shelf, pages := specBehavior("shelf", "Browse the shelf"), specBehavior("pages", "Show a page")
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", []stubBehavior{shelf}, "light")
	surface := stubScope("ui.pages.1b2c3d4e5f6a", "surface-set", "Pages", []stubBehavior{pages}, "light")
	flowInventory := stubInventory(flow, stubMember("intro", "checkpoint", 1, "", "light"),
		stubMember("second", "checkpoint", 2, "screen-k", "light"))
	surfaceInventory := stubInventory(surface, stubMember("home", "screen", 0, "screen-k", "light"))
	appMap := composeStubs(stubProject(mapSpecs, "", []stubBehavior{shelf, pages},
		stubState(flow, flowInventory, flowInventory, "approved"),
		stubState(surface, surfaceInventory, surfaceInventory, "approved")))
	screen := screenOf(t, appMap, "screen-k")
	if len(screen.Occurrences) != 2 || screen.Occurrences[0].UiScope != flow.ID ||
		screen.Occurrences[0].Member != "second" ||
		screen.Occurrences[0].Order != 2 || screen.Occurrences[0].MemberKind != "checkpoint" ||
		screen.Occurrences[1].UiScope != surface.ID || screen.Occurrences[1].Member != "home" {
		t.Fatalf("occurrences = %#v", screen.Occurrences)
	}
	if screen.Title != "Second" || screen.Area != "shelf" {
		t.Fatalf("the screen takes the flow's title and area: %q %q", screen.Title, screen.Area)
	}
	if appMap.Counts.Screens != 2 {
		t.Fatalf("screens = %v", screenKeys(appMap))
	}
	// Both scopes link behavior, so the screen lists the union once each, by identifier.
	if len(screen.Behavior) != 2 || screen.Behavior[0].ID != pages.id || screen.Behavior[1].ID != shelf.id ||
		screen.Behavior[0].Title != "Show a page" || screen.Behavior[0].Scope != mapSpecs {
		t.Fatalf("behavior = %#v", screen.Behavior)
	}
}

// @verifies scn.appmap.613563505b2f.unit
func TestAppMapJoinsOccurrencesByDesignReferenceWithoutAKey(t *testing.T) {
	shelf := specBehavior("shelf", "Browse the shelf")
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", []stubBehavior{shelf}, "light", "dark")
	surface := stubScope("ui.shelf.1b2c3d4e5f6a", "surface-set", "Pages", []stubBehavior{shelf}, "light", "dark")
	first := withDesign(stubMember("one", "checkpoint", 1, "", "light", "dark"), "light", "design/page.png",
		"frame", nil)
	second := withDesign(stubMember("page", "screen", 0, "", "light", "dark"), "light", "design/page.png", "frame", nil)
	bare := stubMember("bare", "screen", 0, "", "light")
	// A not-applicable first variant is skipped for the next variant's design.
	skipping := stubMember("skip", "screen", 0, "", "light", "dark")
	skipping.Designs = map[string]UiDesignCell{"light": {NotApplicable: "none"}}
	skipping = withDesign(skipping, "dark", "design/dark.png", "", nil)
	// A member-wide design is named by its path.
	wide := stubMember("wide", "screen", 0, "", "light")
	wide.Design = &UiReference{Ref: "design/wide.png", Digest: digestOf("wide")}
	flowInventory := stubInventory(flow, first)
	surfaceInventory := stubInventory(surface, second, bare, skipping, wide)
	appMap := composeStubs(stubProject(mapSpecs, "", []stubBehavior{shelf},
		stubState(flow, flowInventory, flowInventory, "approved"),
		stubState(surface, surfaceInventory, surfaceInventory, "approved")))
	keys := screenKeys(appMap)
	slices.Sort(keys)
	want := []string{
		"design:design/dark.png", "design:design/page.png#frame", "design:design/wide.png",
		"ui.shelf.1b2c3d4e5f6a.bare",
	}
	if !slices.Equal(keys, want) {
		t.Fatalf("screens = %v, want %v", keys, want)
	}
	joined := screenOf(t, appMap, "design:design/page.png#frame")
	if len(joined.Occurrences) != 2 || joined.Occurrences[0].Member != "one" || joined.Occurrences[1].Member != "page" {
		t.Fatalf("joined occurrences = %#v", joined.Occurrences)
	}
	if len(screenOf(t, appMap, "ui.shelf.1b2c3d4e5f6a.bare").Occurrences) != 1 {
		t.Fatal("a member without a key or a design reference is its own screen")
	}
}

// @verifies scn.appmap.5de03dadccb5.unit
func TestAppMapKeepsComponentsApartFromScreens(t *testing.T) {
	system := specBehavior("system", "Share components")
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", []stubBehavior{system}, "light")
	components := stubScope("ui.system.1b2c3d4e5f6a", "component-set", "Components", []stubBehavior{system}, "light")
	flowInventory := stubInventory(flow, stubMember("intro", "checkpoint", 1, "", "light"))
	button := withDesign(stubMember("button", "component", 0, "", "light"), "light", "design/button.png", "",
		stubImage("button"))
	disabled := stubMember("button-disabled", "state", 0, "", "light")
	disabled.State = "disabled"
	componentInventory := stubInventory(components, button, disabled)
	appMap := composeStubs(stubProject(mapSpecs, "", []stubBehavior{system},
		stubState(flow, flowInventory, flowInventory, "approved"),
		stubState(components, componentInventory, componentInventory, "approved")))
	if len(appMap.Components) != 2 || appMap.Counts.Components != 2 || appMap.Totals.Components != 2 {
		t.Fatalf("components = %#v", appMap.Components)
	}
	got := appMap.Components[0]
	if got.UiScope != components.ID || got.Scope != mapSpecs || got.Key != "button" || got.Kind != "component" ||
		got.Title != "Button" || got.Design.Cells.Present != 1 || got.Design.Thumbnail == nil ||
		got.Design.Thumbnail.Scope == nil || *got.Design.Thumbnail.Scope != mapSpecs ||
		appMap.Components[1].State != "disabled" || appMap.Components[1].Design.Cells.MissingOptional != 1 {
		t.Fatalf("component = %#v", got)
	}
	if appMap.Counts.Screens != 1 || len(appMap.Screens) != 1 ||
		appMap.Screens[0].Key != "ui.shelf.0a1b2c3d4e5f.intro" {
		t.Fatalf("components leaked into the screens: %v", screenKeys(appMap))
	}
	// A component-set scope without an inventory lists no component.
	empty := stubScope("ui.system.2c3d4e5f6a7b", "component-set", "Later", []stubBehavior{system}, "light")
	none := composeStubs(stubProject(mapSpecs, "", []stubBehavior{system}, stubState(empty, nil, nil, "pending")))
	if len(none.Components) != 0 {
		t.Fatalf("components = %#v", none.Components)
	}
}

// @verifies scn.appmap.21f2e79d9dd8.unit
func TestAppMapDescribesASpecifiedScreenThatAChangeAlters(t *testing.T) {
	shelf, lists := specBehavior("shelf", "Browse the shelf"), changeBehavior("lists", "lists", "Keep a list")
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", []stubBehavior{shelf}, "light")
	specsInventory := stubInventory(flow, withDesign(stubMember("screen", "checkpoint", 1, "screen-k",
		"light"), "light",
		"design/specs.png", "", nil))
	render := stubCapture(flow, "screen", "light", "render", "passed", resultWith(func(entry *UiResultEntry) {
		entry.Expected, entry.Actual = stubImage("expected"), stubImage("actual")
	}))
	altered := stubScope("ui.lists.1b2c3d4e5f6a", "flow", "List flow", []stubBehavior{lists}, "light")
	approved := stubInventory(altered, stubMember("other", "checkpoint", 1, "", "light"))
	current := stubInventory(altered, stubMember("other", "checkpoint", 1, "", "light"),
		withDesign(stubMember("added", "checkpoint", 2, "screen-k", "light"), "light", "design/change.png", "", nil))
	// The change's scope is pending, so no capture of it counts.
	pending := stubCapture(altered, "added", "light", "render", "not-run", nil)
	appMap := composeStubs(
		stubProject(mapSpecs, "", []stubBehavior{shelf}, stubState(flow, specsInventory, specsInventory,
			"approved", render)),
		stubProject(mapChange("lists"), stageApproved, []stubBehavior{lists},
			stubState(altered, current, approved, "stale", pending)))
	screen := screenOf(t, appMap, "screen-k")
	if screen.Status != appMapSpecified || screen.Area != "shelf" {
		t.Fatalf("status = %s, area = %q", screen.Status, screen.Area)
	}
	if len(screen.Changes) != 1 || screen.Changes[0] != (AppMapTouchingChange{
		Change: "lists", Stage: stageApproved, MemberChange: "added",
	}) {
		t.Fatalf("changes = %#v", screen.Changes)
	}
	image := screen.Capture.Image
	if screen.Capture.State != "passed" || image == nil || image.Role != "actual" || image.State != "passed" ||
		image.Media.Digest != stubImage("actual").Digest || image.Media.Scope == nil ||
		*image.Media.Scope != mapSpecs ||
		image.Capture != flow.ID+".screen.light.render" || image.Variant != "light" {
		t.Fatalf("capture = %#v", screen.Capture)
	}
	if screen.Presence != "designed-and-captured" || screen.Design.Cells.Present != 2 {
		t.Fatalf("presence = %s, design = %#v", screen.Presence, screen.Design)
	}
	if screen.Occurrences[1].Change != "added" || screen.Occurrences[1].Approval != "stale" ||
		screen.Occurrences[0].Change != "" {
		t.Fatalf("occurrences = %#v", screen.Occurrences)
	}
}

// @verifies scn.appmap.f594c9c4cc79.unit
func TestAppMapDescribesAPlannedScreenWithoutCaptures(t *testing.T) {
	lists := changeBehavior("lists", "lists", "Keep a list")
	flow := stubScope("ui.lists.0a1b2c3d4e5f", "flow", "List flow", []stubBehavior{lists}, "light")
	inventory := stubInventory(flow, withDesign(stubMember("add", "checkpoint", 1, "add-book", "light"), "light",
		"design/add.png", "", stubImage("add-thumbnail")))
	pending := stubCapture(flow, "add", "light", "render", "not-run", nil)
	appMap := composeStubs(stubProject(mapChange("lists"), stageApproved, []stubBehavior{lists},
		stubState(flow, inventory, nil, "pending", pending)))
	screen := screenOf(t, appMap, "add-book")
	if screen.Status != appMapPlanned || screen.Capture.State != "none" || screen.Capture.Image != nil ||
		screen.Presence != "design-only" {
		t.Fatalf("screen = %#v", screen)
	}
	thumbnail := screen.Design.Thumbnail
	if thumbnail == nil || thumbnail.Digest != stubImage("add-thumbnail").Digest ||
		thumbnail.Scope == nil || *thumbnail.Scope != mapChange("lists") {
		t.Fatalf("thumbnail = %#v", thumbnail)
	}
	// Without a new inventory against an approval, the member is unchanged.
	if len(screen.Changes) != 1 || screen.Changes[0].MemberChange != "unchanged" ||
		screen.Changes[0].Stage != stageApproved {
		t.Fatalf("changes = %#v", screen.Changes)
	}
}

func TestAppMapFoldsCapturesLikeTheUIVerdictAndPicksTheLatestImage(t *testing.T) {
	shelf := specBehavior("shelf", "Browse the shelf")
	scope := stubScope("ui.shelf.0a1b2c3d4e5f", "surface-set", "Pages", []stubBehavior{shelf}, "light", "dark")
	member := stubMember("page", "screen", 0, "", "light", "dark")
	member.Variants["dark"] = []string{"render", "recording"}
	inventory := stubInventory(scope, member)
	expectedOnly := resultWith(func(entry *UiResultEntry) { entry.Expected = stubImage("expected") })
	actual := resultWith(func(entry *UiResultEntry) { entry.Actual = stubImage("actual") })
	compose := func(approval string, captures ...uiCaptureState) AppMapScreen {
		appMap := composeStubs(stubProject(mapSpecs, "", []stubBehavior{shelf},
			stubState(scope, inventory, inventory, approval, captures...)))
		return appMap.Screens[0]
	}
	// The worst state wins, and the first render with an actual image is named.
	screen := compose("approved",
		stubCapture(scope, "page", "light", "render", "passed", expectedOnly),
		stubCapture(scope, "page", "dark", "render", "failed", actual),
		stubCapture(scope, "page", "dark", "recording", "passed", nil))
	if screen.Capture.State != "failed" || screen.Capture.Image == nil || screen.Capture.Image.Role != "actual" ||
		screen.Capture.Image.Variant != "dark" || screen.Capture.Image.State != "failed" {
		t.Fatalf("capture = %#v", screen.Capture)
	}
	// Without an actual image the expected image of the first render is named.
	screen = compose("approved", stubCapture(scope, "page", "light", "render", "passed", expectedOnly),
		stubCapture(scope, "page", "dark", "render", "passed", expectedOnly))
	if screen.Capture.State != "passed" || screen.Capture.Image == nil || screen.Capture.Image.Role != "expected" ||
		screen.Capture.Image.Variant != "light" {
		t.Fatalf("expected image = %#v", screen.Capture)
	}
	// A render without a stored result and a recording are not images; a
	// scope that is not approved folds no state but still names an image.
	screen = compose("pending", stubCapture(scope, "page", "light", "render", "stale", actual),
		stubCapture(scope, "page", "dark", "recording", "stale", actual), stubCapture(scope, "page", "dark", "render",
			"stale", nil))
	if screen.Capture.State != "none" || screen.Capture.Image == nil || screen.Presence != "captured-only" {
		t.Fatalf("pending scope = %#v presence %s", screen.Capture, screen.Presence)
	}
	for _, state := range []string{"stale", "unavailable", "not-run"} {
		stored := resultWith(func(*UiResultEntry) {})
		if got := compose("approved", stubCapture(scope, "page", "light", "render", state, stored),
			stubCapture(scope, "page", "dark", "render", "passed", nil)).Capture.State; got != state {
			t.Fatalf("%s folded to %s", state, got)
		}
	}
	if got := compose("approved").Presence; got != "design-only" && got != "none" {
		t.Fatalf("presence = %s", got)
	}
}

func TestAppMapListsTheChangesAndVariantsOfAScreen(t *testing.T) {
	shelf, lists := specBehavior("shelf", "Browse the shelf"), changeBehavior("lists", "lists", "Keep a list")
	scope := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", []stubBehavior{shelf}, "light", "dark")
	base := stubInventory(scope, stubMember("one", "checkpoint", 1, "k", "light"),
		stubMember("two", "checkpoint", 2, "z", "light"), stubMember("gone", "checkpoint", 3, "j", "light"))
	first := stubScope("ui.lists.1b2c3d4e5f6a", "flow", "First", []stubBehavior{lists}, "light")
	second := stubScope("ui.lists.2c3d4e5f6a7b", "flow", "Second", []stubBehavior{lists}, "light", "dark")
	// The first scope leaves the screen unchanged, the second changes it; a
	// third change only removes it from an approved flow.
	firstInventory := stubInventory(first, stubMember("one", "checkpoint", 1, "k", "light"))
	approvedSecond := stubInventory(second, stubMember("one", "checkpoint", 1, "k", "light"))
	changed := stubMember("one", "checkpoint", 1, "k", "light", "dark")
	changed.Title = "Renamed"
	currentSecond := stubInventory(second, changed)
	third := stubScope("ui.other.3d4e5f6a7b8c", "flow", "Third", nil, "light")
	approvedThird := stubInventory(third, stubMember("one", "checkpoint", 1, "k", "light"), stubMember("gone",
		"checkpoint", 2, "j", "light"))
	currentThird := stubInventory(third, stubMember("one", "checkpoint", 1, "k", "light"))
	alpha := stubProject(mapChange("alpha"), stagePlanned, []stubBehavior{lists},
		stubState(first, firstInventory, firstInventory, "approved"), stubState(second, currentSecond, approvedSecond,
			"stale"))
	omega := stubProject(mapChange("omega"), stageVerified, nil, stubState(third, currentThird, approvedThird, "stale"))
	appMap := composeStubs(stubProject(mapSpecs, "", []stubBehavior{shelf}, stubState(scope, base, base, "approved")),
		omega, alpha)
	screen := screenOf(t, appMap, "k")
	want := []AppMapTouchingChange{
		{Change: "alpha", Stage: stagePlanned, MemberChange: "changed"},
		{Change: "omega", Stage: stageVerified, MemberChange: "unchanged"},
	}
	if !slices.Equal(screen.Changes, want) {
		t.Fatalf("changes = %#v", screen.Changes)
	}
	if len(screen.Variants) != 2 || screen.Variants[0].Key != "dark" || screen.Variants[1].Key != "light" ||
		screen.Variants[0].Environment.Theme != "dark" {
		t.Fatalf("variants = %#v", screen.Variants)
	}
	// A screen that a change drops from its approved flow is listed with the removal.
	removed := screenOf(t, appMap, "j")
	if removed.Status != appMapSpecified || len(removed.Occurrences) != 2 ||
		removed.Occurrences[1].Change != "removed" ||
		removed.Changes[0] != (AppMapTouchingChange{Change: "omega", Stage: stageVerified, MemberChange: "removed"}) {
		t.Fatalf("removed screen = %#v", removed)
	}
}

// @verifies scn.appmap.90094ac9ee2d.unit
func TestAppMapShowsAFlowAsANumberedPathOfScreens(t *testing.T) {
	shelf := specBehavior("shelf", "Browse the shelf")
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", []stubBehavior{shelf}, "desktop")
	last := stubMember("c", "checkpoint", 3, "", "desktop")
	last.Variants["desktop"] = []string{"recording"}
	inventory := stubInventory(flow, stubMember("a", "checkpoint", 1, "", "desktop"), stubMember("b",
		"checkpoint", 2, "",
		"desktop"), last)
	recording := stubCapture(flow, "c", "desktop", "recording", "passed",
		resultWith(func(entry *UiResultEntry) { entry.Recording = stubImage("recording") }))
	appMap := composeStubs(stubProject(mapSpecs, "", []stubBehavior{shelf},
		stubState(flow, inventory, inventory, "approved", recording)))
	if len(appMap.Flows) != 1 {
		t.Fatalf("flows = %#v", appMap.Flows)
	}
	got := appMap.Flows[0]
	if got.StepCount != 3 || len(got.Steps) != 3 || got.Start != flow.ID+".a" || got.End != flow.ID+".c" ||
		got.UiScope != flow.ID || got.Scope != mapSpecs || got.Title != "Shelf flow" || got.Area != "shelf" ||
		got.Approval != "approved" || got.Verdict != "passed" || got.Unavailable != "" || len(got.Behavior) != 1 ||
		got.Behavior[0].Title != "Browse the shelf" {
		t.Fatalf("flow = %#v", got)
	}
	for index, step := range got.Steps {
		if step.Order != index+1 || step.Screen != flow.ID+"."+step.Member || step.Change != "" || step.Title == "" {
			t.Fatalf("step %d = %#v", index+1, step)
		}
	}
	if len(got.Recordings) != 1 || got.Recordings[0].Variant != "desktop" || got.Recordings[0].State != "passed" ||
		got.Recordings[0].Capture != flow.ID+".c.desktop.recording" || got.Recordings[0].Media == nil ||
		got.Recordings[0].Media.Digest != stubImage("recording").Digest || *got.Recordings[0].Media.Scope != mapSpecs ||
		len(got.Removed) != 0 {
		t.Fatalf("recordings = %#v", got.Recordings)
	}
}

func TestAppMapPicksARecordingWithMediaAndKeepsOneWithout(t *testing.T) {
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", nil, "light", "dark", "wide")
	inventory := stubInventory(flow, stubMember("a", "checkpoint", 1, "", "light"))
	media := resultWith(func(entry *UiResultEntry) { entry.Recording = stubImage("recording") })
	state := stubState(flow, inventory, inventory, "approved",
		stubCapture(flow, "a", "light", "recording", "stale", nil),
		stubCapture(flow, "b", "light", "recording", "passed", media),
		stubCapture(flow, "c", "light", "recording", "failed", nil),
		stubCapture(flow, "a", "dark", "recording", "not-run", nil),
		stubCapture(flow, "a", "wide", "render", "passed", nil))
	recordings := flowRecordings(mapSpecs, state)
	if len(recordings) != 2 || recordings[0].Variant != "light" || recordings[0].Media == nil ||
		recordings[0].State != "passed" || recordings[1].Variant != "dark" || recordings[1].Media != nil ||
		recordings[1].State != "not-run" {
		t.Fatalf("recordings = %#v", recordings)
	}
}

// @verifies scn.appmap.61d400b76778.unit
func TestAppMapShowsAChangesReorderedFlow(t *testing.T) {
	lists := changeBehavior("lists", "lists", "Keep a list")
	flow := stubScope("ui.lists.0a1b2c3d4e5f", "flow", "List flow", []stubBehavior{lists}, "light")
	approved := stubInventory(flow, stubMember("list", "checkpoint", 1, "reading-list", "light"),
		stubMember("details", "checkpoint", 2, "book-details", "light"), stubMember("remove", "checkpoint",
			3, "remove-book",
			"light"),
		stubMember("share", "checkpoint", 4, "share-list", "light"))
	retitled := stubMember("share", "checkpoint", 4, "share-list", "light")
	retitled.Title = "Share the list"
	current := stubInventory(flow, stubMember("list", "checkpoint", 1, "reading-list", "light"),
		stubMember("add", "checkpoint", 2, "add-book", "light"), stubMember("details", "checkpoint", 3, "book-details",
			"light"),
		retitled)
	appMap := composeStubs(stubProject(mapChange("lists"), stageApproved, []stubBehavior{lists},
		stubState(flow, current, approved, "stale")))
	got := appMap.Flows[0]
	type step struct {
		order  int
		member string
		change string
		from   int
	}
	var steps []step
	for _, item := range got.Steps {
		steps = append(steps, step{item.Order, item.Member, item.Change, item.ApprovedOrder})
	}
	want := []step{{1, "list", "", 0}, {2, "add", "added", 0}, {3, "details", "moved", 2}, {4, "share", "changed", 0}}
	if !slices.Equal(steps, want) || got.StepCount != 4 || got.Start != "reading-list" || got.End != "share-list" {
		t.Fatalf("steps = %#v", steps)
	}
	if len(got.Removed) != 1 || got.Removed[0] != (AppMapRemovedStep{
		Order: 3, Member: "remove", Title: "Remove", Screen: "remove-book",
	}) {
		t.Fatalf("removed steps = %#v", got.Removed)
	}
	// The removed checkpoint is no screen of the current inventory.
	if slices.Contains(screenKeys(appMap), "remove-book") {
		t.Fatalf("screens = %v", screenKeys(appMap))
	}
	if got.Approval != "stale" {
		t.Fatalf("approval = %s", got.Approval)
	}
}

func TestAppMapShowsAFlowWithoutAnInventoryAsUnavailable(t *testing.T) {
	lists := changeBehavior("lists", "lists", "Keep a list")
	flow := stubScope("ui.lists.0a1b2c3d4e5f", "flow", "List flow", []stubBehavior{lists}, "light")
	appMap := composeStubs(stubProject(mapChange("lists"), stagePlanned, []stubBehavior{lists},
		stubState(flow, nil, nil, "pending")))
	got := appMap.Flows[0]
	if !strings.Contains(got.Unavailable, "no inventory yet") || len(got.Steps) != 0 || got.StepCount != 0 ||
		got.Start != "" || got.End != "" || got.Steps == nil || got.Removed == nil || got.Recordings == nil {
		t.Fatalf("flow = %#v", got)
	}
	if appMap.Counts.Screens != 0 || appMap.Counts.Flows != 1 || got.Area != "lists" {
		t.Fatalf("counts = %#v area %q", appMap.Counts, got.Area)
	}
}

func TestAppMapLeavesAScreenWithoutAnAreaWhenItsLinksResolveToNoCapability(t *testing.T) {
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", []stubBehavior{{
		id:   "req.unknown.0123456789ab",
		kind: "requirement",
	}}, "light")
	inventory := stubInventory(flow, stubMember("a", "checkpoint", 1, "", "light"))
	appMap := composeStubs(stubProject(mapSpecs, "", nil, stubState(flow, inventory, inventory, "approved")))
	screen := appMap.Screens[0]
	if screen.Area != "" || screen.Behavior[0].Kind != "" || appMap.Flows[0].Area != "" {
		t.Fatalf("screen = %#v", screen)
	}
}

func TestAppMapTotalsElementCountsByType(t *testing.T) {
	shelf := specBehavior("shelf", "Browse the shelf")
	scope := stubScope("ui.shelf.0a1b2c3d4e5f", "surface-set", "Pages", []stubBehavior{shelf}, "light")
	first, second := stubMember("one", "screen", 0, "", "light"), stubMember("two", "screen", 0, "", "light")
	first.Elements = map[string]int{"button": 2, "text": 5}
	second.Elements = map[string]int{"button": 1}
	inventory := stubInventory(scope, first, second, stubMember("three", "screen", 0, "", "light"))
	appMap := composeStubs(stubProject(mapSpecs, "", []stubBehavior{shelf}, stubState(scope, inventory, inventory,
		"approved")))
	elements := appMap.Counts.Elements
	if elements.Total != 8 || elements.Screens != 2 || elements.ByType["button"] != 3 || elements.ByType["text"] != 5 {
		t.Fatalf("elements = %#v", elements)
	}
	if screen := screenOf(t, appMap, scope.ID+".one"); screen.Elements == nil || screen.Elements.Total != 7 ||
		screenOf(t, appMap, scope.ID+".three").Elements != nil {
		t.Fatalf("screen elements = %#v", screen.Elements)
	}
}

func TestAppMapLeavesOutAScreenThatOnlyRemovedMembersPresent(t *testing.T) {
	lists := changeBehavior("lists", "lists", "Keep a list")
	flow := stubScope("ui.lists.0a1b2c3d4e5f", "flow", "List flow", []stubBehavior{lists}, "light")
	approved := stubInventory(flow, stubMember("list", "checkpoint", 1, "reading-list", "light"),
		stubMember("remove", "checkpoint", 2, "remove-book", "light"))
	current := stubInventory(flow, stubMember("list", "checkpoint", 1, "reading-list", "light"))
	appMap := composeStubs(stubProject(mapChange("lists"), stageApproved, []stubBehavior{lists},
		stubState(flow, current, approved, "stale")))
	if keys := screenKeys(appMap); !slices.Equal(keys, []string{"reading-list"}) || appMap.Counts.Planned != 1 {
		t.Fatalf("screens = %v", keys)
	}
}

// @verifies scn.appmap.25986214483d.unit
func TestAppMapPlacesAScreenInItsAppAndListsItsFlows(t *testing.T) {
	first, shared := specBehavior("apps/first/book", "Book"), specBehavior("shared/rules", "Rules")
	inFirst := stubScope("ui.first.0a1b2c3d4e5f", "flow", "In the app", []stubBehavior{first, shared}, "light")
	inShared := stubScope("ui.shared.1b2c3d4e5f6a", "flow", "In the shared domain", []stubBehavior{shared, first},
		"light")
	sharedMember := stubMember("z", "checkpoint", 2, "k", "light")
	sharedMember.Elements = map[string]int{"button": 9}
	inSharedInventory := stubInventory(inShared, stubMember("w", "checkpoint", 1, "j", "light"), sharedMember)
	primary := stubMember("x", "checkpoint", 1, "k", "light")
	primary.Elements = map[string]int{"button": 3, "text": 4}
	inFirstInventory := stubInventory(inFirst, primary, stubMember("y", "checkpoint", 2, "j", "light"))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, identified: appsOf(t, []string{"apps/first/book", "shared/rules"}),
		scopes: []appMapScope{stubProject(mapSpecs, "", []stubBehavior{first, shared},
			stubState(inFirst, inFirstInventory, inFirstInventory, "approved"),
			stubState(inShared, inSharedInventory, inSharedInventory, "approved"))},
	})
	screen := screenOf(t, appMap, "k")
	if screen.App != "first" || screen.Area != "apps/first/book" || len(screen.Flows) != 2 ||
		screen.Flows[0] != (AppMapScreenFlow{Flow: inFirst.ID, Scope: mapSpecs, Order: 1}) ||
		screen.Flows[1] != (AppMapScreenFlow{Flow: inShared.ID, Scope: mapSpecs, Order: 2}) ||
		screen.Elements == nil || screen.Elements.Total != 7 {
		t.Fatalf("screen = %#v", screen)
	}
	// The flow whose first linked behavior lies in the shared domain belongs to no app.
	byID := map[string]AppMapFlow{}
	for _, flow := range appMap.Flows {
		byID[flow.ID] = flow
	}
	if byID[inFirst.ID].App != "first" || byID[inShared.ID].App != "first" && byID[inShared.ID].App != "" {
		t.Fatalf("flows = %#v", byID)
	}
	// Used by the app: shared capabilities are listed with the app that links their behavior, element inventories per
	// app.
	if len(appMap.Shared) != 1 || len(appMap.Shared[0].UsedBy) != 1 || appMap.Shared[0].UsedBy[0] != "first" {
		t.Fatalf("shared = %#v", appMap.Shared)
	}
	if len(appMap.Elements) != 2 || appMap.Elements[0].Type != "button" || appMap.Elements[0].Total != 3 ||
		appMap.Elements[0].Screens != 1 || len(appMap.Elements[0].Apps) != 1 ||
		appMap.Elements[0].Apps[0] != (AppMapElementApp{
			App: "first", Total: 3, Screens: 1,
		}) {
		t.Fatalf("elements = %#v", appMap.Elements)
	}
}

func TestAFlowWithoutAnAreaBelongsToTheAppOfItsFirstStepAndSaysWhereItCrosses(t *testing.T) {
	record, problems := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"),
		screenEntry("c", "C"), screenEntry("z", "Z"), edgeEntry("a", "b", "tap", ""),
		flowEntry("go", "", RecordStep{Screen: "a"}, RecordStep{Screen: "b"}, RecordStep{Screen: "z"},
			RecordStep{Screen: "c"}))))
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	first, second := specBehavior("apps/first/main", "First"), specBehavior("apps/second/main", "Second")
	firstScope := stubScope("ui.first.0a1b2c3d4e5f", "surface-set", "First", []stubBehavior{first}, "light")
	secondScope := stubScope("ui.second.1b2c3d4e5f6a", "surface-set", "Second", []stubBehavior{second}, "light")
	firstInventory := stubInventory(firstScope, stubMember("a", "screen", 0, "a", "light"), stubMember("b", "screen", 0,
		"b",
		"light"), stubMember("c", "screen", 0, "c", "light"))
	secondInventory := stubInventory(secondScope, stubMember("z", "screen", 0, "z", "light"))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, identified: appsOf(t, []string{"apps/first/main", "apps/second/main"}),
		scopes: []appMapScope{stubProject(mapSpecs, "", []stubBehavior{first, second},
			stubState(firstScope, firstInventory, firstInventory, "approved"),
			stubState(secondScope, secondInventory, secondInventory, "approved"))},
		record: recordLoad{state: recordRecorded, record: record},
	})
	flow := appMap.Flows[0]
	if flow.ID != "go" || flow.App != "first" || len(flow.Crosses) != 1 || flow.Crosses[0] != "second" ||
		flow.Area != "" ||
		flow.Steps[0].Status != appMapSpecified || flow.Steps[0].Linked != 1 || flow.Steps[2].Title != "Z" {
		t.Fatalf("flow = %#v", flow)
	}
}

// @verifies scn.appmap.ca67e36759ef.unit
func TestAppMapShowsAScreensRouteSourceFileAndStatesOrSaysItIsNotRecorded(t *testing.T) {
	record, problems := parseAppMapRecord([]byte(jsonlOf(header(),
		recordScreen{Kind: "screen", ID: "k", Title: "K", Route: "/k", Source: &RecordSource{
			Path:   "app/k.tsx",
			Digest: someDigest,
		}},
		recordState{Kind: "state", Screen: "k", Key: "menu", Title: "Menu", Presentation: "modal"},
		recordState{Kind: "state", Screen: "k", Key: "picker", Title: "Picker", Presentation: "sheet"})))
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	project, _, _ := shopSurface("k", "other")
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{project}, identified: appsOf(t,
			[]string{"apps/shop/main"}),
		record: recordLoad{state: recordRecorded, record: record},
	})
	recorded, plain := screenOf(t, appMap, "k"), screenOf(t, appMap, "other")
	if !recorded.Recorded || recorded.Route != "/k" || recorded.Source == nil || recorded.Source.Path != "app/k.tsx" ||
		len(recorded.States) != 2 || recorded.States[0].Presentation != "modal" ||
		recorded.States[1].Presentation != "sheet" {
		t.Fatalf("recorded = %#v", recorded)
	}
	if plain.Recorded || plain.Route != "" || plain.Source != nil || len(plain.States) != 0 || plain.States == nil ||
		plain.Flows == nil {
		t.Fatalf("plain = %#v", plain)
	}
	// The specified screen the record lacks is a gap, only when a current record exists.
	unrecorded := func(appMap ProjectAppMapV1) []AppMapGap {
		var gaps []AppMapGap
		for _, gap := range appMap.Gaps {
			if gap.Kind == gapUnrecordedScreen {
				gaps = append(gaps, gap)
			}
		}
		return gaps
	}
	if gaps := unrecorded(appMap); len(gaps) != 1 || gaps[0].Target != "other" || gaps[0].App != "shop" ||
		gaps[0].Link == nil {
		t.Fatalf("gaps = %#v", appMap.Gaps)
	}
	none := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{project},
		identified: appsOf(t, []string{"apps/shop/main"}),
	})
	if len(unrecorded(none)) != 0 {
		t.Fatalf("gaps without a record = %#v", none.Gaps)
	}
}

// @verifies scn.appmap.bd6ec5b2735d.unit
func TestAppMapDistinguishesKeyProposedAndRecordedJourneys(t *testing.T) {
	record, problems := parseAppMapRecord([]byte(jsonlOf(header(), screenEntry("a", "A"),
		flowEntry("approved", "booking", RecordStep{Screen: "a"}), flowEntry("plain", "support",
			RecordStep{Screen: "a"}),
		flowEntry("proposed", "", RecordStep{Screen: "a"}))))
	if len(problems) != 0 {
		t.Fatal(problems)
	}
	entry := func(flow, category string, links ...string) AppMapPlanEntry {
		return AppMapPlanEntry{
			Kind: planKindJourney, ProposedBy: "agent", ID: flow, Title: "Journey " + flow,
			Category: category,
			Links:    links,
		}
	}
	approvedJourney, proposedJourney := entry("approved", "", planRequirement), entry("proposed", "other", planScenario)
	load := appMapPlanLoad{present: true}
	for _, item := range []struct {
		entry AppMapPlanEntry
		state string
	}{{approvedJourney, planApproved}, {proposedJourney, planPending}} {
		load.entries = append(load.entries, plannedEntry{entry: item.entry, key: item.entry.key(), state: item.state})
	}
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, plan: load, links: knownLinks,
		identified: appsOf(t, []string{"apps/shop/demo"}), record: recordLoad{state: recordRecorded, record: record},
	})
	byID := map[string]AppMapFlow{}
	for _, flow := range appMap.Flows {
		byID[flow.ID] = flow
		if flow.Origin != flowOriginRecord {
			t.Fatalf("flow = %#v", flow)
		}
	}
	if byID["approved"].Journey != journeyKey || byID["plain"].Journey != journeyRecorded ||
		byID["proposed"].Journey != journeyProposed {
		t.Fatalf("journeys = %#v", byID)
	}
	// Only the approved journey takes the entry's behavior and area, and its category is the entry's else the record's.
	if got := byID["approved"]; len(got.Behavior) != 1 || got.Behavior[0].Capability != "apps/shop/demo" ||
		got.Area != "apps/shop/demo" || got.Category != "booking" || got.App != "shop" ||
		got.Title != "Journey approved" {
		t.Fatalf("approved = %#v", got)
	}
	if got := byID["proposed"]; len(got.Behavior) != 0 || got.Area != "" || got.Category != "" ||
		got.Title != "Proposed" {
		t.Fatalf("proposed = %#v", got)
	}
	if byID["plain"].Category != "support" {
		t.Fatalf("plain = %#v", byID["plain"])
	}
}

func TestAppMapFlowsOfAChangesRecordAreFlowsOfTheMapToo(t *testing.T) {
	text := jsonlOf(header(), screenEntry("a", "A"), flowEntry("go", "", RecordStep{Screen: "a"}))
	record, _ := parseAppMapRecord([]byte(text))
	project, _, _ := shopSurface("a")
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{project}, identified: appsOf(t,
			[]string{"apps/shop/main"}),
		record: recordLoad{state: recordRecorded, record: record},
		changeRecords: map[string]recordLoad{
			"lists": {state: recordRecorded, record: record},
			"bad":   {state: recordInvalid},
		},
	})
	if len(appMap.Flows) != 2 || appMap.Flows[0].Scope != mapSpecs || appMap.Flows[1].Scope != mapChange("lists") ||
		appMap.Counts.Flows != 2 || appMap.Flows[0].ID != "go" || appMap.Flows[1].ID != "go" {
		t.Fatalf("flows = %#v", appMap.Flows)
	}
	if len(appMap.Screens[0].Flows) != 2 {
		t.Fatalf("screen flows = %#v", appMap.Screens[0].Flows)
	}
}

// sourced is a recorded screen with a route and a source file.
func sourced(id, title, route, source string) recordScreen {
	screen := screenEntry(id, title)
	screen.Route, screen.Source = route, &RecordSource{Path: source, Digest: someDigest}
	return screen
}

// @verifies scn.appmap.e2d2a7582f92.unit
func TestAScreenOfAnUntargetedSpecificationIsSpecifiedForEveryTargetOfItsApp(t *testing.T) {
	// One specification declares the targets a and b, and another declares none; a screen that the second one's
	// behavior presents is specified for both.
	scope := stubScope("ui.rider.0a1b2c3d4e5f", "flow", "Rate", []stubBehavior{extraBehavior}, "light")
	appMap := composeTargets(t, []appMapScope{stubProject(mapSpecs, "", []stubBehavior{extraBehavior},
		targetState(scope, targetMemberOf("rate", "rate", 1)))}, nil, "a", "b")
	screen := screenOf(t, appMap, "rate")
	if got := sideTargets(screen); !slices.Equal(got, []string{"a", "b"}) || !sideOf(t, screen, "a").Specified ||
		!sideOf(t, screen, "b").Specified || sideOf(t, screen, "a").Recorded {
		t.Fatalf("sides = %#v", screen.Targets)
	}
	// A scope for one target specifies the screen for that target only.
	narrowed := targetScope("ui.rider.1b2c3d4e5f6a", "flow", "b")
	appMap = composeTargets(t, []appMapScope{specsOf(targetState(narrowed, targetMemberOf("rate", "rate", 1)))}, nil,
		"a", "b")
	if got := sideTargets(screenOf(t, appMap, "rate")); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("narrowed sides = %v", got)
	}
}

// @verifies scn.appmap.1bfdea549c86.unit
func TestAScreenSharedByTargetsHasASideAndAComparisonForEach(t *testing.T) {
	web, mobile := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a"), targetScope("ui.rider.1b2c3d4e5f6a", "flow", "b")
	designed := func(member UiInventoryMember, name string, buttons int) UiInventoryMember {
		member.Elements = map[string]int{"button": buttons}
		return withDesign(member, "light", "design/"+name+".png", "", stubImage(name))
	}
	specs := specsOf(targetState(web, designed(targetMemberOf("k", "k", 1), "k-a", 2)),
		targetState(mobile, designed(targetMemberOf("k", "k", 1), "k-b", 3)))
	sheet := recordState{Kind: "state", Screen: "k", Key: "sheet", Title: "Sheet", Presentation: "sheet"}
	appMap := composeTargets(t, []appMapScope{specs}, map[string]recordLoad{
		"a": targetRecordOf(t, "a", sourced("k", "K", "/k", "web/k.tsx"), screenEntry("l", "L"), sheet,
			recordEdge{Kind: "edge", From: "k", Exit: "Open the map app", Action: RecordAction{Kind: "system"}},
			edgeEntry("k", "l", "tap", "go"), edgeEntry("l", "k", "back", "")),
		"b": targetRecordOf(t, "b", sourced("k", "K", "k", "mobile/k.tsx"), screenEntry("m", "M"), sheet,
			edgeEntry("k", "m", "tap", "go")),
	}, "a", "b")
	screen := screenOf(t, appMap, "k")
	web1, mobile1 := sideOf(t, screen, "a"), sideOf(t, screen, "b")
	if !web1.Specified || !web1.Recorded || web1.Route != "/k" || web1.Source.Path != "web/k.tsx" ||
		!slices.Equal(web1.LeadsTo, []string{"l"}) || !slices.Equal(web1.ReachedFrom, []string{"l"}) ||
		web1.Design == nil || web1.Design.Cells.Present != 1 || web1.Design.Thumbnail == nil ||
		web1.Capture == nil || len(web1.States) != 1 || web1.Title != "K" {
		t.Fatalf("a = %#v", web1)
	}
	if mobile1.Route != "k" || mobile1.Source.Path != "mobile/k.tsx" || !slices.Equal(mobile1.LeadsTo, []string{"m"}) ||
		len(mobile1.ReachedFrom) != 0 || mobile1.Design == nil {
		t.Fatalf("b = %#v", mobile1)
	}
	// The top level holds nothing of the untargeted record, and the spread and the comparison are the sides'.
	if screen.Recorded || screen.Route != "" || screen.Source != nil || len(screen.States) != 0 ||
		len(screen.LeadsTo) != 0 || len(screen.ReachedFrom) != 0 || len(screen.RecordedCaptures) != 0 {
		t.Fatalf("screen = %#v", screen)
	}
	if screen.Spread == nil || screen.Spread.Extent != extentAll ||
		!slices.Equal(screen.Spread.Targets, []string{"a", "b"}) {
		t.Fatalf("spread = %#v", screen.Spread)
	}
	// The sides differ in where the screen leads to and in where it is reached from; the routes and the designs
	// differ and are no aspect.
	if web1.Elements == nil || web1.Elements.Total != 2 || mobile1.Elements.Total != 3 {
		t.Fatalf("elements = %#v %#v", web1.Elements, mobile1.Elements)
	}
	if !slices.Equal(screen.Comparison, []string{aspectLeadsTo, aspectReachedFrom, aspectElements}) {
		t.Fatalf("comparison = %v", screen.Comparison)
	}
}

func TestTheComparisonOfASideNamesEveryAspectThatDiffers(t *testing.T) {
	side := func(target, title string) AppMapScreenSide {
		return AppMapScreenSide{
			Target: target, Specified: true, Recorded: true, Title: title, States: []AppMapState{},
			LeadsTo: []string{"x", "y"}, ReachedFrom: []string{},
			Elements: &AppMapElements{Total: 2, ByType: map[string]int{"button": 2}},
		}
	}
	same := []AppMapScreenSide{side("a", "Title"), side("b", "Title")}
	if got := compareSides(same); len(got) != 0 {
		t.Fatalf("equal sides differ in %v", got)
	}
	left, right := side("a", "One"), side("b", "Two")
	right.States = []AppMapState{{Key: "sheet", Title: "Sheet", Presentation: "sheet"}}
	right.LeadsTo = []string{"y", "x"}
	right.ReachedFrom = []string{"z"}
	right.Elements = &AppMapElements{Total: 3, ByType: map[string]int{"button": 2, "input": 1}}
	want := []string{aspectTitle, aspectStates, aspectReachedFrom, aspectElements}
	if got := compareSides([]AppMapScreenSide{left, right}); !slices.Equal(got, want) {
		t.Fatalf("aspects = %v, want %v", got, want)
	}
	// A side that lacks the record or the specification takes no part in the aspects that need it.
	right.Recorded, right.Specified, right.Elements = false, false, nil
	if got := compareSides([]AppMapScreenSide{left, right}); !slices.Equal(got, []string{aspectTitle}) {
		t.Fatalf("aspects without a record = %v", got)
	}
	right.Specified = true
	if got := compareSides([]AppMapScreenSide{left, right}); !slices.Equal(got, []string{aspectTitle, aspectElements}) {
		t.Fatalf("aspects with elements on one side = %v", got)
	}
}

// @verifies scn.appmap.b794030ec45a.unit
func TestAScreenOfOneTargetIsMarkedAsOnThatTargetOnly(t *testing.T) {
	scope := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a")
	appMap := composeTargets(t, []appMapScope{specsOf(targetState(scope, targetMemberOf("share", "share", 1)))},
		map[string]recordLoad{
			"a": targetRecordOf(t, "a", screenEntry("share", "Share")), "b": targetRecordOf(t, "b"),
		}, "a", "b")
	screen := screenOf(t, appMap, "share")
	if got := sideTargets(screen); !slices.Equal(got, []string{"a"}) || screen.Spread == nil ||
		screen.Spread.Extent != extentOne || !slices.Equal(screen.Spread.Targets, []string{"a"}) ||
		len(screen.Comparison) != 0 {
		t.Fatalf("screen = %#v", screen)
	}
}

// @verifies scn.appmap.807d110bcbd7.unit
func TestAScreenRecordedWhereNoScopePlacesItIsRecordedAndNotSpecified(t *testing.T) {
	scope := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a")
	appMap := composeTargets(t, []appMapScope{specsOf(targetState(scope, targetMemberOf("share", "share", 1)))},
		map[string]recordLoad{
			"a": targetRecordOf(t, "a", screenEntry("share", "Share")),
			"b": targetRecordOf(t, "b", screenEntry("share", "Share sheet")),
		}, "a", "b")
	screen := screenOf(t, appMap, "share")
	b := sideOf(t, screen, "b")
	if !b.Recorded || b.Specified || b.Design != nil || b.Capture != nil || b.Title != "Share sheet" ||
		screen.Spread == nil || !slices.Equal(screen.Spread.Targets, []string{"a", "b"}) ||
		!slices.Equal(screen.Comparison, []string{aspectTitle}) {
		t.Fatalf("screen = %#v", screen)
	}
	// The gap is information only.
	found := false
	for _, gap := range appMap.Gaps {
		found = found || gap.Kind == gapRecordedNotSpecified && gap.ForTarget == "b" && gap.Target == "share"
	}
	if !found || appMap.Totals.GapsByKind[gapRecordedNotSpecified] != 1 {
		t.Fatalf("gaps = %#v", appMap.Gaps)
	}
}
