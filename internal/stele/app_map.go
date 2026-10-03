package stele

import (
	"encoding/json"
	"slices"
	"sort"
)

const appMapSchemaVersion = 1

// The most screens, flows, components, and gaps a map lists. The totals
// always report every one.
const (
	appMapMaxScreens    = 2000
	appMapMaxFlows      = 500
	appMapMaxComponents = 2000
	appMapMaxGaps       = 500
)

// The statuses of a screen.
const (
	appMapSpecified   = "specified"
	appMapPlanned     = "planned"
	appMapUnspecified = "unspecified"
)

// ProjectAppMapV1 is the canonical, transport-neutral map of a whole app:
// the screens and flows its UI verification plans present, the components,
// the gaps, and the state of the optional design catalog. A renderer draws
// it without joining or classifying anything itself.
//
// @implements req.appmap.44692cfaeee9
type ProjectAppMapV1 struct {
	SchemaVersion int               `json:"schemaVersion"`
	Project       ProjectIdentity   `json:"project"`
	Revision      string            `json:"revision,omitempty"`
	Repository    ReviewRepository  `json:"repository"`
	Digest        string            `json:"digest"`
	Counts        AppMapCounts      `json:"counts"`
	Totals        AppMapTotals      `json:"totals"`
	Catalog       AppMapCatalog     `json:"catalog"`
	Areas         []AppMapArea      `json:"areas"`
	Screens       []AppMapScreen    `json:"screens"`
	Flows         []AppMapFlow      `json:"flows"`
	Components    []AppMapComponent `json:"components"`
	Gaps          []AppMapGap       `json:"gaps"`
}

// AppMapElementCounts sums the known element counts of the map's screens,
// in total and by element type, with the number of screens that have one.
type AppMapElementCounts struct {
	Total   int            `json:"total"`
	ByType  map[string]int `json:"byType"`
	Screens int            `json:"screens"`
}

// AppMapCounts are the map's numbers: screens by status and in total, flows,
// components, and element counts.
type AppMapCounts struct {
	Screens     int                 `json:"screens"`
	Specified   int                 `json:"specified"`
	Planned     int                 `json:"planned"`
	Unspecified int                 `json:"unspecified"`
	Flows       int                 `json:"flows"`
	Components  int                 `json:"components"`
	Elements    AppMapElementCounts `json:"elements"`
}

// AppMapTotals are the complete sizes of the listed collections, which the
// bounds may cut short, and the gaps by kind.
type AppMapTotals struct {
	Screens    int            `json:"screens"`
	Flows      int            `json:"flows"`
	Components int            `json:"components"`
	Gaps       int            `json:"gaps"`
	GapsByKind map[string]int `json:"gapsByKind"`
}

// AppMapCatalog is the state of the design catalog: absent, or stored with
// the catalog's provider, revision, and number of screens. Refresh is the
// outcome of the last refresh whenever one was recorded.
type AppMapCatalog struct {
	State           string                  `json:"state"`
	Provider        string                  `json:"provider,omitempty"`
	ProviderVersion string                  `json:"providerVersion,omitempty"`
	Revision        string                  `json:"revision,omitempty"`
	Screens         int                     `json:"screens"`
	Refresh         *UiCatalogRefreshRecord `json:"refresh,omitempty"`
}

// AppMapArea is a functional area: the capability path of the behavior its
// screens and flows link, the purpose of that capability when it is a
// current specification, and its numbers of screens and flows.
type AppMapArea struct {
	Path    string `json:"path"`
	Purpose string `json:"purpose,omitempty"`
	Screens int    `json:"screens"`
	Flows   int    `json:"flows"`
}

// AppMapBehavior is a linked requirement or scenario, with the project scope
// it is resolved in.
type AppMapBehavior struct {
	ID    string      `json:"id"`
	Kind  string      `json:"kind"`
	Title string      `json:"title"`
	Scope ReviewScope `json:"scope"`
}

// AppMapOccurrence is one presentation of a screen: a member of a UI scope's
// current inventory (or an approved member the inventory lacks), with the
// scope's mapping approval and the member's change against the approved
// inventory. Change is empty for an unchanged member.
type AppMapOccurrence struct {
	Scope      ReviewScope `json:"scope"`
	UiScope    string      `json:"uiScope"`
	UiKind     string      `json:"uiKind"`
	Member     string      `json:"member"`
	MemberKind string      `json:"memberKind"`
	Order      int         `json:"order,omitempty"`
	State      string      `json:"state,omitempty"`
	Approval   string      `json:"approval"`
	Change     string      `json:"change,omitempty"`
}

// AppMapTouchingChange is an active change with an occurrence of a screen:
// its lifecycle stage and the occurrence's member change, or unchanged.
type AppMapTouchingChange struct {
	Change       string `json:"change"`
	Stage        string `json:"stage"`
	MemberChange string `json:"memberChange"`
}

// AppMapVariant is a variant of a screen with its environment.
type AppMapVariant struct {
	Key         string        `json:"key"`
	Environment UiEnvironment `json:"environment"`
}

// AppMapMedia is a media reference with the project scope that references
// it, absent for a catalog thumbnail, which no project scope owns.
type AppMapMedia struct {
	UiMediaRef
	Scope *ReviewScope `json:"scope,omitempty"`
}

// AppMapDesignRef is the design reference of a catalog screen.
type AppMapDesignRef struct {
	Locator  string `json:"locator"`
	Selector string `json:"selector,omitempty"`
	Digest   string `json:"digest"`
}

// AppMapDesign summarizes the design coverage cells of a screen's or
// component's occurrences by state, names its thumbnail, and for an
// unspecified screen carries the catalog's design reference.
type AppMapDesign struct {
	Cells     UiCoverageCounts `json:"cells"`
	Thumbnail *AppMapMedia     `json:"thumbnail,omitempty"`
	Reference *AppMapDesignRef `json:"reference,omitempty"`
}

// AppMapCaptureImage is the latest image of a screen: the actual image of
// its primary occurrence's first render capture with one, else the expected
// image, with the capture and its state.
type AppMapCaptureImage struct {
	Role    string      `json:"role"`
	Capture string      `json:"capture"`
	Variant string      `json:"variant"`
	State   string      `json:"state"`
	Media   AppMapMedia `json:"media"`
}

// AppMapCapture is the aggregate state of a screen's required captures in
// approved scopes (or none) and its latest image.
type AppMapCapture struct {
	State string              `json:"state"`
	Image *AppMapCaptureImage `json:"image,omitempty"`
}

// AppMapElements are the declared element counts of a screen and their total.
type AppMapElements struct {
	Total  int            `json:"total"`
	ByType map[string]int `json:"byType"`
}

// AppMapScreen is one screen of the app.
type AppMapScreen struct {
	Key         string                 `json:"key"`
	Title       string                 `json:"title"`
	Area        string                 `json:"area,omitempty"`
	Group       string                 `json:"group,omitempty"`
	Status      string                 `json:"status"`
	Behavior    []AppMapBehavior       `json:"behavior"`
	Occurrences []AppMapOccurrence     `json:"occurrences"`
	Changes     []AppMapTouchingChange `json:"changes"`
	Variants    []AppMapVariant        `json:"variants"`
	Design      AppMapDesign           `json:"design"`
	Capture     AppMapCapture          `json:"capture"`
	Presence    string                 `json:"presence"`
	Elements    *AppMapElements        `json:"elements,omitempty"`
}

// AppMapStep is one checkpoint of a flow's current inventory. Change is
// empty for an unchanged checkpoint, and ApprovedOrder names the position a
// moved checkpoint had.
type AppMapStep struct {
	Order         int    `json:"order"`
	Member        string `json:"member"`
	Title         string `json:"title"`
	Screen        string `json:"screen"`
	Change        string `json:"change,omitempty"`
	ApprovedOrder int    `json:"approvedOrder,omitempty"`
}

// AppMapRemovedStep is an approved checkpoint the current inventory lacks.
type AppMapRemovedStep struct {
	Order  int    `json:"order"`
	Member string `json:"member"`
	Title  string `json:"title"`
	Screen string `json:"screen"`
}

// AppMapRecording is a flow's recording capture for one variant.
type AppMapRecording struct {
	Variant string       `json:"variant"`
	Capture string       `json:"capture"`
	State   string       `json:"state"`
	Media   *AppMapMedia `json:"media,omitempty"`
}

// AppMapFlow is one flow scope as an ordered path of screens. Unavailable
// says why a flow without a current inventory has no steps.
type AppMapFlow struct {
	UiScope     string              `json:"uiScope"`
	Scope       ReviewScope         `json:"scope"`
	Title       string              `json:"title"`
	Area        string              `json:"area,omitempty"`
	Behavior    []AppMapBehavior    `json:"behavior"`
	Approval    string              `json:"approval"`
	Verdict     string              `json:"verdict"`
	Unavailable string              `json:"unavailable,omitempty"`
	Start       string              `json:"start,omitempty"`
	End         string              `json:"end,omitempty"`
	StepCount   int                 `json:"stepCount"`
	Steps       []AppMapStep        `json:"steps"`
	Removed     []AppMapRemovedStep `json:"removed"`
	Recordings  []AppMapRecording   `json:"recordings"`
}

// AppMapComponent is a member of a component-set scope, listed apart from
// the screens.
type AppMapComponent struct {
	Scope   ReviewScope  `json:"scope"`
	UiScope string       `json:"uiScope"`
	Key     string       `json:"key"`
	Kind    string       `json:"kind"`
	Title   string       `json:"title"`
	State   string       `json:"state,omitempty"`
	Design  AppMapDesign `json:"design"`
}

// The kinds of gap, in canonical order.
const (
	gapUnspecifiedScreen = "unspecified-screen"
	gapInventoryMissing  = "inventory-missing"
	gapDesignMissing     = "design-missing"
	gapCaptureMissing    = "capture-missing"
)

var appMapGapKinds = []string{gapUnspecifiedScreen, gapInventoryMissing, gapDesignMissing, gapCaptureMissing}

// AppMapGap is an informational gap: it never changes a finding, a verdict,
// or an exit code. Scope is absent for a designed screen no scope presents.
type AppMapGap struct {
	Kind   string          `json:"kind"`
	Scope  *ReviewScope    `json:"scope,omitempty"`
	Target string          `json:"target"`
	Link   *AppMapBehavior `json:"link,omitempty"`
	Reason string          `json:"reason"`
}

// appMapScope is one project scope's loaded UI verification: the current
// specifications or an active change with its lifecycle stage.
type appMapScope struct {
	ref    ReviewScope
	stage  string
	report Report
	model  *uiModel
}

// appMapInput is what the composer needs, all read from saved state.
type appMapInput struct {
	project  ProjectIdentity
	scopes   []appMapScope
	purposes map[string]string
	catalog  *UiDesignCatalogV1
	refresh  *UiCatalogRefreshRecord
}

// AppMapRequest is a request to compose the app map.
type AppMapRequest struct {
	files repoFiles
}

// ComposeAppMap composes the app map from saved repository state: the UI
// verification plans of the current specifications and every active change,
// each scope's current inventory, the stored captures, and the stored design
// catalog. It runs no adapter or test, makes no network request, and writes
// no file.
//
// @implements req.appmap.44692cfaeee9
func ComposeAppMap(root string, request AppMapRequest) (ProjectAppMapV1, error) {
	loaded, err := loadAppMap(root, request.files)
	return loaded.appMap, err
}

// appMapLoaded is a composed map with the loaded scopes and the
// specifications' verification scope it was composed from, which the host's
// media route reads references from.
type appMapLoaded struct {
	appMap ProjectAppMapV1
	scopes []appMapScope
	base   verificationScope
}

// loadAppMap composes the app map and keeps what it was composed from.
func loadAppMap(root string, files repoFiles) (appMapLoaded, error) {
	composition, err := newProjectComposition(root, files)
	if err != nil {
		return appMapLoaded{}, err
	}
	snapshot, err := composition.compose()
	if err != nil {
		return appMapLoaded{}, err
	}
	scopes, err := composition.uiScopes()
	if err != nil {
		return appMapLoaded{}, err
	}
	stages := make(map[string]string, len(snapshot.Changes))
	for _, change := range snapshot.Changes {
		stages[change.ID] = change.Stage
	}
	for index := range scopes {
		scopes[index].stage = stages[scopes[index].ref.ID]
	}
	purposes := make(map[string]string, len(snapshot.Capabilities))
	for _, capability := range snapshot.Capabilities {
		purposes[capability.ID] = capability.Purpose
	}
	input := appMapInput{project: snapshot.Project, scopes: scopes, purposes: purposes}
	input.catalog, input.refresh = readStoredCatalog(composition.files, composition.root)
	appMap := composeAppMap(input)
	revision, dirty := gitState(composition.root)
	if revision != "uncommitted" {
		appMap.Revision = revision
	}
	appMap.Repository.Dirty = dirty
	return appMapLoaded{appMap: appMap, scopes: scopes, base: composition.base}, nil
}

// uiScopes loads the UI verification of the current specifications, when
// there are any, and of every active change that can be read, in the order
// the map lists them: the specifications, then the changes by identifier. A
// scope without a UI plan is left out, and a change Stele cannot read is
// skipped, as the project snapshot lists it unreadable.
func (composition *projectComposition) uiScopes() ([]appMapScope, error) {
	scopes := make([]appMapScope, 0)
	if len(composition.base.spec().SpecFiles(composition.root, composition.base)) > 0 {
		loaded, _, err := composition.loadAppMapScope(ReviewScope{Kind: "specs", ID: "specs"}, composition.base)
		if err != nil {
			return nil, err
		}
		scopes = appendLoaded(scopes, loaded)
	}
	changeIDs := composition.base.spec().Changes(composition.root)
	slices.Sort(changeIDs)
	for _, id := range changeIDs {
		if len(composition.changeCapabilities(id)) == 0 || composition.planProblem(id) != "" {
			continue
		}
		scope := composition.base
		scope.currentSpecs, scope.changeID = false, id
		loaded, fatal, err := composition.loadAppMapScope(ReviewScope{Kind: "change", ID: id}, scope)
		if err != nil && fatal {
			return nil, err
		}
		scopes = appendLoaded(scopes, loaded)
	}
	return scopes, nil
}

// appendLoaded adds a loaded scope that has a UI plan.
func appendLoaded(scopes []appMapScope, loaded *appMapScope) []appMapScope {
	if loaded == nil {
		return scopes
	}
	return append(scopes, *loaded)
}

// loadAppMapScope loads one scope's verification from stored evidence, or nil
// for a scope without a UI plan. A failure of the input every scope shares is
// fatal; any other failure only leaves a change out, as the project snapshot
// lists it unreadable.
func (composition *projectComposition) loadAppMapScope(ref ReviewScope, scope verificationScope) (*appMapScope,
	bool, error,
) {
	input, fatal, err := composition.verifyInput(scope)
	if err != nil || input.ui == nil {
		return nil, fatal, err
	}
	return &appMapScope{ref: ref, report: verifyLoaded(input), model: input.ui}, false, nil
}

// composeAppMap composes the map from loaded scopes and the stored catalog.
// It is pure: it reads nothing and runs nothing.
func composeAppMap(input appMapInput) ProjectAppMapV1 {
	collected := collectAppMap(input)
	screens := collected.screens(input)
	flows := collected.flows
	sortFlows(flows)
	gaps := collected.gaps
	if input.catalog != nil {
		var unspecified []AppMapScreen
		unspecified, gaps = appendUnspecified(input.catalog, collected, screens, gaps)
		screens = append(screens, unspecified...)
	}
	sortScreens(screens)
	sortGaps(gaps)
	appMap := ProjectAppMapV1{
		SchemaVersion: appMapSchemaVersion, Project: input.project, Catalog: appMapCatalog(input),
		Areas: appMapAreas(screens, flows, input.purposes), Screens: screens, Flows: flows,
		Components: collected.components, Gaps: gaps,
	}
	appMap.Counts = appMapCounts(screens, flows, collected.components)
	appMap.Totals = appMapTotals(screens, flows, collected.components, gaps)
	appMap.Digest = appMapDigest(appMap)
	return boundAppMap(appMap)
}

// appMapCatalog is the catalog's state: absent, or the stored catalog.
func appMapCatalog(input appMapInput) AppMapCatalog {
	catalog := AppMapCatalog{State: "absent", Refresh: input.refresh}
	if input.catalog != nil {
		catalog.State, catalog.Provider = "stored", input.catalog.Provider
		catalog.ProviderVersion, catalog.Revision = input.catalog.ProviderVersion, input.catalog.Revision
		catalog.Screens = len(input.catalog.Screens)
	}
	return catalog
}

// appMapCounts counts the complete collections.
func appMapCounts(screens []AppMapScreen, flows []AppMapFlow, components []AppMapComponent) AppMapCounts {
	counts := AppMapCounts{
		Screens: len(screens), Flows: len(flows), Components: len(components),
		Elements: AppMapElementCounts{ByType: map[string]int{}},
	}
	for _, screen := range screens {
		switch screen.Status {
		case appMapSpecified:
			counts.Specified++
		case appMapPlanned:
			counts.Planned++
		default:
			counts.Unspecified++
		}
		if screen.Elements == nil {
			continue
		}
		counts.Elements.Screens++
		counts.Elements.Total += screen.Elements.Total
		for name, count := range screen.Elements.ByType {
			counts.Elements.ByType[name] += count
		}
	}
	return counts
}

// appMapTotals reports the complete size of each collection and the gaps by
// kind.
func appMapTotals(screens []AppMapScreen, flows []AppMapFlow, components []AppMapComponent,
	gaps []AppMapGap,
) AppMapTotals {
	totals := AppMapTotals{
		Screens: len(screens), Flows: len(flows), Components: len(components), Gaps: len(gaps),
		GapsByKind: map[string]int{},
	}
	for _, kind := range appMapGapKinds {
		totals.GapsByKind[kind] = 0
	}
	for _, gap := range gaps {
		totals.GapsByKind[gap.Kind]++
	}
	return totals
}

// appMapAreas lists the distinct areas of the screens and flows with their
// numbers, by capability path. The purpose is the capability's when it is a
// current specification.
func appMapAreas(screens []AppMapScreen, flows []AppMapFlow, purposes map[string]string) []AppMapArea {
	byPath := make(map[string]*AppMapArea)
	area := func(path string) *AppMapArea {
		if byPath[path] == nil {
			byPath[path] = &AppMapArea{Path: path, Purpose: purposes[path]}
		}
		return byPath[path]
	}
	for _, screen := range screens {
		if screen.Area != "" {
			area(screen.Area).Screens++
		}
	}
	for _, flow := range flows {
		if flow.Area != "" {
			area(flow.Area).Flows++
		}
	}
	areas := make([]AppMapArea, 0, len(byPath))
	for _, path := range sortedKeys(byPath) {
		areas = append(areas, *byPath[path])
	}
	return areas
}

// appMapDigest hashes the complete map without its digest, revision, and
// worktree state, so every composition of one saved state agrees.
//
// @implements req.appmap.44692cfaeee9
func appMapDigest(appMap ProjectAppMapV1) string {
	appMap.Digest, appMap.Revision, appMap.Repository.Dirty = "", "", false
	// The map holds only strings, numbers, booleans, and slices of them.
	content, _ := json.Marshal(appMap)
	return contentDigest(content)
}

// boundAppMap cuts each collection to its bound, in canonical order. The
// digest stays that of the complete map and the totals stay complete.
//
// @implements req.appmap.44692cfaeee9
func boundAppMap(appMap ProjectAppMapV1) ProjectAppMapV1 {
	appMap.Screens = appMap.Screens[:min(len(appMap.Screens), appMapMaxScreens)]
	appMap.Flows = appMap.Flows[:min(len(appMap.Flows), appMapMaxFlows)]
	appMap.Components = appMap.Components[:min(len(appMap.Components), appMapMaxComponents)]
	appMap.Gaps = appMap.Gaps[:min(len(appMap.Gaps), appMapMaxGaps)]
	return appMap
}

// CanonicalAppMapJSON returns the exact stable bytes every surface uses.
func CanonicalAppMapJSON(appMap ProjectAppMapV1) ([]byte, error) {
	return MarshalDeterministic(appMap)
}

// scopeRank orders project scopes: the current specifications, then the
// active changes by identifier.
func scopeRank(scope ReviewScope) string {
	if scope.Kind == "specs" {
		return "0"
	}
	return "1" + scope.ID
}

// areaRank orders areas by capability path, with no area last.
func areaRank(area string) string {
	if area == "" {
		return "\xff"
	}
	return area
}

// sortScreens orders screens by area, then title, then key, the screens
// without an area last.
func sortScreens(screens []AppMapScreen) {
	sort.SliceStable(screens, func(i, j int) bool {
		left, right := screens[i], screens[j]
		if areaRank(left.Area) != areaRank(right.Area) {
			return areaRank(left.Area) < areaRank(right.Area)
		}
		if left.Title != right.Title {
			return left.Title < right.Title
		}
		return left.Key < right.Key
	})
}

// sortFlows orders flows by area, then title, then UI scope identifier.
func sortFlows(flows []AppMapFlow) {
	sort.SliceStable(flows, func(i, j int) bool {
		left, right := flows[i], flows[j]
		if areaRank(left.Area) != areaRank(right.Area) {
			return areaRank(left.Area) < areaRank(right.Area)
		}
		if left.Title != right.Title {
			return left.Title < right.Title
		}
		return left.UiScope < right.UiScope
	})
}
