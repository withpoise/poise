package stele

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// stubLines gives every stub scope its own line in its plan, as a plan file
// does.
var stubLines int

// stubBehavior is a requirement or scenario a project scope's report knows,
// with the specification path its capability comes from.
type stubBehavior struct {
	id, kind, title, path string
}

// specBehavior is a requirement of a current specification.
func specBehavior(capability, title string) stubBehavior {
	return stubBehavior{
		id: "req." + capability + ".0123456789ab", kind: "requirement", title: title,
		path: "openspec/specs/" + capability + "/spec.md",
	}
}

// changeBehavior is a scenario of a change's delta specification.
func changeBehavior(change, capability, title string) stubBehavior {
	return stubBehavior{
		id: "scn." + capability + ".0123456789ab", kind: "scenario", title: title,
		path: "openspec/changes/" + change + "/specs/" + capability + "/spec.md",
	}
}

// stubScope is a UI scope of a stub plan over a file design.
func stubScope(id, kind, title string, links []stubBehavior, variants ...string) UiScope {
	stubLines++
	scope := UiScope{
		ID: id, Kind: kind, Title: title, Design: UiDesign{Provider: "file", Locator: "design/" + id + ".png"},
		extra: uiScopeExtras{line: stubLines},
	}
	for _, link := range links {
		if link.kind == "requirement" {
			scope.Links.Requirements = append(scope.Links.Requirements, link.id)
		} else {
			scope.Links.Scenarios = append(scope.Links.Scenarios, link.id)
		}
	}
	for _, variant := range variants {
		scope.Variants = append(scope.Variants, UiVariant{Key: variant, Theme: variant})
	}
	return scope
}

// stubMember is a member that plans a render in every variant of its scope.
func stubMember(key, kind string, order int, screen string, variants ...string) UiInventoryMember {
	member := UiInventoryMember{
		Key: key, Kind: kind, Order: order, Title: strings.ToUpper(key[:1]) + key[1:], Screen: screen,
		SourceDigest: digestOf(key), Variants: map[string][]string{},
	}
	for _, variant := range variants {
		member.Variants[variant] = []string{"render"}
	}
	return member
}

// withDesign gives a member a design reference for a variant, with an
// optional thumbnail.
func withDesign(member UiInventoryMember, variant, locator, selector string, thumbnail *UiMediaRef,
) UiInventoryMember {
	designs := map[string]UiDesignCell{}
	maps.Copy(designs, member.Designs)
	designs[variant] = UiDesignCell{
		Locator: locator, Selector: selector, Digest: digestOf(locator), Thumbnail: thumbnail,
	}
	member.Designs = designs
	return member
}

// stubInventory is a canonical inventory of members.
func stubInventory(scope UiScope, members ...UiInventoryMember) *UiAdapterInventoryV1 {
	inventory := canonicalInventory(inventoryOf(scope.ID, "file", members))
	return &inventory
}

// stubState is the state of a scope: its current and approved inventories, the
// mapping approval, and its judged captures.
func stubState(scope UiScope, current, approved *UiAdapterInventoryV1, approval string,
	captures ...uiCaptureState,
) *uiScopeState {
	return &uiScopeState{
		scope: scope, current: current, approved: approved, approval: approval, captures: captures,
		selected: true, delta: compareInventories(approved, current),
	}
}

// stubCapture is a required capture with its judged state and result.
func stubCapture(scope UiScope, member, variant, kind, state string, result *UiStoredCapture) uiCaptureState {
	return uiCaptureState{
		capture: uiCapture{
			ID: strings.Join([]string{scope.ID, member, variant, kind}, "."), Scope: scope.ID, Member: member,
			Variant: variant, Kind: kind,
		},
		state: state, result: result,
	}
}

// stubImage is a media reference with a distinct digest.
func stubImage(name string) *UiMediaRef {
	return &UiMediaRef{
		Ref: "artifacts/ui/" + name + ".png", Digest: digestOf(name), MediaType: "image/png", Bytes: 33,
		Width: 390, Height: 844,
	}
}

// stubProject is a project scope loaded with its states in plan order.
func stubProject(ref ReviewScope, stage string, behavior []stubBehavior, states ...*uiScopeState) appMapScope {
	plan := &uiLoadedPlan{path: "plan.json", source: "plan.json"}
	model := &uiModel{scopes: map[string]*uiScopeState{}, plans: []*uiLoadedPlan{plan}}
	for _, state := range states {
		state.plan = plan
		plan.plan.Scopes = append(plan.plan.Scopes, state.scope)
		model.scopes[state.scope.ID] = state
	}
	report := Report{}
	for _, item := range behavior {
		if item.kind == "requirement" {
			report.Requirements = append(report.Requirements, RequirementReport{
				ID: item.id, Title: item.title, Source: Source{Path: item.path},
			})
			continue
		}
		if len(report.Requirements) == 0 {
			report.Requirements = append(report.Requirements, RequirementReport{})
		}
		last := &report.Requirements[len(report.Requirements)-1]
		last.Scenarios = append(last.Scenarios, ScenarioReport{
			ID: item.id, Title: item.title, Source: Source{Path: item.path},
		})
	}
	return appMapScope{ref: ref, stage: stage, report: report, model: model}
}

var mapSpecs = ReviewScope{Kind: "specs", ID: "specs"}

func mapChange(id string) ReviewScope { return ReviewScope{Kind: "change", ID: id} }

// composeStubs composes a map from stub project scopes.
func composeStubs(scopes ...appMapScope) ProjectAppMapV1 {
	return composeAppMap(appMapInput{project: ProjectIdentity{Name: "shop"}, scopes: scopes})
}

func screenOf(t *testing.T, appMap ProjectAppMapV1, key string) AppMapScreen {
	t.Helper()
	for _, screen := range appMap.Screens {
		if screen.Key == key {
			return screen
		}
	}
	t.Fatalf("the map has no screen %s: %v", key, screenKeys(appMap))
	return AppMapScreen{}
}

func screenKeys(appMap ProjectAppMapV1) []string {
	keys := make([]string, 0, len(appMap.Screens))
	for _, screen := range appMap.Screens {
		keys = append(keys, screen.Key)
	}
	return keys
}

// appsOf identifies the apps of a stub project from capability paths.
func appsOf(t *testing.T, specs []string, changes ...appMapChange) appMapIdentified {
	t.Helper()
	identified, err := identifyApps(appMapAppsInput{
		readmes: map[string]string{}, specs: specs, purposes: map[string]string{"shared/rules": "Shared rules."},
		changes: changes,
	})
	if err != nil {
		t.Fatal(err)
	}
	return identified
}

// @verifies scn.appmap.38a39cc0699a.unit
func TestAppMapCountsAndOrdersAProjectsScreensAndFlows(t *testing.T) {
	shelf, pages, lists := specBehavior("apps/first/shelf", "Browse the shelf"),
		specBehavior("apps/second/pages", "Show a page"), changeBehavior("lists", "apps/first/lists", "Keep a list")
	rules := specBehavior("shared/rules", "Apply the rules")
	flow := stubScope("ui.shelf.0a1b2c3d4e5f", "flow", "Shelf flow", []stubBehavior{shelf, rules}, "light")
	surface := stubScope("ui.pages.1b2c3d4e5f6a", "surface-set", "Pages", []stubBehavior{pages}, "light")
	flowInventory := stubInventory(flow, stubMember("a", "checkpoint", 1, "screen-a", "light"),
		stubMember("b", "checkpoint", 2, "screen-b", "light"))
	surfaceInventory := stubInventory(surface, stubMember("c", "screen", 0, "screen-c", "light"))
	specs := stubProject(mapSpecs, "", []stubBehavior{shelf, pages, rules},
		stubState(flow, flowInventory, flowInventory, "approved"),
		stubState(surface, surfaceInventory, surfaceInventory, "approved"))
	planned := stubScope("ui.lists.2c3d4e5f6a7b", "flow", "List flow", []stubBehavior{lists}, "light")
	plannedInventory := stubInventory(planned, stubMember("a", "checkpoint", 1, "screen-a", "light"),
		stubMember("d", "checkpoint", 2, "screen-d", "light"))
	change := stubProject(mapChange("lists"), stageApproved, []stubBehavior{lists},
		stubState(planned, plannedInventory, nil, "pending"))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs, change},
		purposes: map[string]string{"apps/first/shelf": "Browse the shelf.", "apps/second/pages": "Show pages."},
		identified: appsOf(t, []string{"apps/first/shelf", "apps/second/pages", "shared/rules"},
			appMapChange{id: "lists", stage: stageApproved, capabilities: []string{"apps/first/lists"}}),
	})
	counts := appMap.Counts
	if counts.Apps != 2 || counts.Screens != 4 || counts.Specified != 3 || counts.Planned != 1 ||
		counts.Unspecified != 0 || counts.Flows != 2 || counts.Components != 0 || appMap.Totals.Screens != 4 ||
		appMap.Totals.Flows != 2 || appMap.Totals.Apps != 2 {
		t.Fatalf("counts = %#v totals = %#v", counts, appMap.Totals)
	}
	if got := screenKeys(appMap); !slices.Equal(got, []string{"screen-d", "screen-a", "screen-b", "screen-c"}) {
		t.Fatalf("screens = %v", got)
	}
	first, second := appMap.Apps[0], appMap.Apps[1]
	if first.ID != "first" || second.ID != "second" || first.Counts.Screens != 3 || first.Counts.Flows != 2 ||
		second.Counts.Screens != 1 || second.Counts.Flows != 0 || !first.FrontEnd ||
		second.Counts.Elements.ByType == nil {
		t.Fatalf("apps = %#v", appMap.Apps)
	}
	if areas := first.Areas; len(areas) != 2 || areas[0] != (AppMapArea{
		Path: "apps/first/lists", Screens: 1,
		Flows: 1,
	}) ||
		areas[1] != (AppMapArea{Path: "apps/first/shelf", Purpose: "Browse the shelf.", Screens: 2, Flows: 1}) {
		t.Fatalf("areas = %#v", areas)
	}
	if len(appMap.Shared) != 1 || appMap.Shared[0].Path != "shared/rules" ||
		appMap.Shared[0].Purpose != "Shared rules." ||
		!slices.Equal(appMap.Shared[0].UsedBy, []string{"first"}) {
		t.Fatalf("shared = %#v", appMap.Shared)
	}
	if len(appMap.Flows) != 2 || appMap.Flows[0].UiScope != planned.ID || appMap.Flows[1].UiScope != flow.ID ||
		appMap.Flows[0].App != "first" || appMap.Flows[1].App != "first" {
		t.Fatalf("flows = %#v", appMap.Flows)
	}
	if status := screenOf(t, appMap, "screen-d").Status; status != appMapPlanned {
		t.Fatalf("screen D is %s", status)
	}
	if status := screenOf(t, appMap, "screen-a").Status; status != appMapSpecified {
		t.Fatalf("screen A is %s", status)
	}
	if appMap.Project.Name != "shop" || appMap.SchemaVersion != 1 || !strings.HasPrefix(appMap.Digest, "sha256:") ||
		appMap.Catalog.State != "absent" || appMap.Record.State != "absent" {
		t.Fatalf("map = %#v", appMap)
	}
}

// appMapTreeDigest fingerprints every file below a directory.
func appMapTreeDigest(t *testing.T, root string) string {
	t.Helper()
	hash := sha256.New()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		relative, _ := filepath.Rel(root, path)
		_, _ = hash.Write(append([]byte(relative+"\x00"), content...))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// copyDirectory copies a directory tree.
func copyDirectory(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(source, path)
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, content, 0o644)
	})
}

// copyAppMapFixture copies the committed ride-hail fixture project into a
// new directory, so only its committed state is saved.
func copyAppMapFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join("..", "..", "fixtures", "app-map", "v1", "projects", "ride-hail")
	if err := copyDirectory(source, root); err != nil {
		t.Fatal(err)
	}
	return root
}

type failingTransport struct{ t *testing.T }

func (transport failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	transport.t.Error("composing the app map made a network request")
	return nil, errors.New("network is not available")
}

// @verifies scn.appmap.3edac3dde21a.unit
func TestAppMapIsDeterministicAndOffline(t *testing.T) {
	root := copyAppMapFixture(t)
	originalTransport, originalAdapter := http.DefaultTransport, startUIAdapter
	t.Cleanup(func() { http.DefaultTransport, startUIAdapter = originalTransport, originalAdapter })
	http.DefaultTransport = failingTransport{t}
	startUIAdapter = func(uiProcess) (int, error) {
		t.Error("composing the app map ran an adapter")
		return 0, nil
	}
	before := appMapTreeDigest(t, root)
	first, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	second, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	firstJSON, _ := CanonicalAppMapJSON(first)
	secondJSON, _ := CanonicalAppMapJSON(second)
	if !bytes.Equal(firstJSON, secondJSON) || first.Digest != second.Digest || first.Digest == "" {
		t.Fatalf("two compositions differ:\n%s\n%s", firstJSON, secondJSON)
	}
	for _, volatile := range []string{"generatedAt", "timestamp", "duration", "elapsed", "responseTime"} {
		if strings.Contains(strings.ToLower(string(firstJSON)), strings.ToLower(volatile)) {
			t.Fatalf("the map carries a volatile field %s", volatile)
		}
	}
	if first.Counts.Screens == 0 || first.Counts.Flows != 20 {
		t.Fatalf("the committed state composed an empty map: %#v", first.Counts)
	}
	if after := appMapTreeDigest(t, root); after != before {
		t.Fatal("composing the map changed a file of the project")
	}
	if _, err := os.Stat(filepath.Join(root, "artifacts")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("composing the map wrote artifacts: %v", err)
	}
	// Neither the revision nor the worktree state is part of the digest.
	moved := second
	moved.Revision, moved.Repository.Dirty = "abc123", !moved.Repository.Dirty
	if appMapDigest(moved) != second.Digest {
		t.Fatal("the revision or the worktree state changed the digest")
	}
}

// @verifies scn.appmap.0f2af9431cae.unit
func TestAppMapBoundsALargeMapAndDisclosesTheTotals(t *testing.T) {
	build := func(count int) ProjectAppMapV1 {
		scope := stubScope("ui.shelf.0a1b2c3d4e5f", "surface-set", "Screens",
			[]stubBehavior{specBehavior("shelf", "x")},
			"light")
		members := make([]UiInventoryMember, 0, count)
		for index := range count {
			members = append(members, stubMember(fmt.Sprintf("screen-%04d", index), "screen", 0, "", "light"))
		}
		inventory := stubInventory(scope, members...)
		return composeStubs(stubProject(mapSpecs, "", []stubBehavior{specBehavior("shelf", "x")},
			stubState(scope, inventory, inventory, "approved")))
	}
	large, exact := build(2300), build(2000)
	if len(large.Screens) != 2000 || large.Counts.Screens != 2300 || large.Totals.Screens != 2300 ||
		large.Counts.Specified != 2300 {
		t.Fatalf("listed %d screens; counts %#v totals %#v", len(large.Screens), large.Counts, large.Totals)
	}
	// The listed screens are the first in canonical order, and the digest
	// still covers the complete map.
	if large.Screens[0].Title != "Screen-0000" || large.Screens[1999].Title != "Screen-1999" {
		t.Fatalf("first and last listed: %s %s", large.Screens[0].Title, large.Screens[1999].Title)
	}
	if large.Digest == exact.Digest || large.Digest == "" {
		t.Fatalf("the digest ignores the screens beyond the bound: %s", large.Digest)
	}
	// The other collections are bound too, and the totals stay complete.
	oversized := ProjectAppMapV1{
		Screens: make([]AppMapScreen, 2001), Flows: make([]AppMapFlow, 501), Components: make([]AppMapComponent, 2001),
		Gaps: make([]AppMapGap, 501), Digest: "sha256:digest",
	}
	bounded := boundAppMap(oversized)
	if len(bounded.Screens) != 2000 || len(bounded.Flows) != 500 || len(bounded.Components) != 2000 ||
		len(bounded.Gaps) != 500 || bounded.Digest != "sha256:digest" {
		t.Fatalf("bounds = %d %d %d %d", len(bounded.Screens), len(bounded.Flows), len(bounded.Components),
			len(bounded.Gaps))
	}
}

// @verifies scn.appmap.9b8cfc908d55.unit
func TestAnUntargetedProjectKeepsTheBytesAndTheDigestOfItsMap(t *testing.T) {
	// The committed map was composed before targets existed. Reading it into the map's types and writing it again
	// gives its bytes, so no field of this change appears in it, and the digest of what was read is the digest the
	// committed map states.
	committed, err := os.ReadFile(filepath.Join("..", "..", "fixtures", "app-map", "v1", "app-map.json"))
	if err != nil {
		t.Fatal(err)
	}
	var appMap ProjectAppMapV1
	if err := json.Unmarshal(committed, &appMap); err != nil {
		t.Fatal(err)
	}
	again, err := CanonicalAppMapJSON(appMap)
	if err != nil || !bytes.Equal(again, committed) {
		t.Fatalf("the committed map did not survive a round trip: %v", err)
	}
	if appMapDigest(appMap) != appMap.Digest {
		t.Fatalf("the digest of the committed map changed: %s", appMapDigest(appMap))
	}
	// A map composed from the project of the fixture has none of the fields either.
	composed, err := ComposeAppMap(copyAppMapFixture(t), AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	content, _ := CanonicalAppMapJSON(composed)
	for _, field := range []string{
		`"targets"`, `"spread"`, `"extent"`, `"comparison"`, `"siblings"`, `"forTarget"`, `"touches"`, `"occurrence"`,
		`"records"`,
	} {
		if strings.Contains(string(content), field) {
			t.Fatalf("the untargeted map holds %s", field)
		}
	}
	// No overlay lists its UI scopes, and the gaps total lists only the kinds of the project before this change.
	for _, overlay := range composed.Overlays {
		if overlay.Scopes != nil || overlay.Touches != nil || overlay.Records != nil {
			t.Fatalf("overlay = %#v", overlay)
		}
	}
	if len(composed.Totals.GapsByKind) != 6 {
		t.Fatalf("gap kinds = %v", composed.Totals.GapsByKind)
	}
}
