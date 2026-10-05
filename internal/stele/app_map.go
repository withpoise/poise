package stele

import (
	"encoding/json"
	"slices"
	"sort"
)

// appMapDependency is a link from a requirement of one capability to a
// requirement or capability of another: a `Relies on` link.
type appMapDependency struct {
	from, to string
}

// scopeInputLoader loads one scope's implementation-stage verification input;
// tests replace it to fail a scope's load.
var scopeInputLoader = (*projectComposition).verifyInput

// appMapScope is one project scope's loaded UI verification: the current
// specifications or an active change with its lifecycle stage.
type appMapScope struct {
	ref    ReviewScope
	stage  string
	report Report
	model  *uiModel
}

// appMapInput is what the composer needs, all read from saved state: the
// UI scopes, the identified apps, the plan, the records, the stored static
// routes and replay results, the stored design catalog, and the links the
// shared domain is derived from.
type appMapInput struct {
	project       ProjectIdentity
	scopes        []appMapScope
	purposes      map[string]string
	catalog       *UiDesignCatalogV1
	refresh       *UiCatalogRefreshRecord
	identified    appMapIdentified
	plan          appMapPlanLoad
	links         map[string]appMapLink
	record        recordLoad
	changeRecords map[string]recordLoad
	routes        *appMapRoutes
	replays       map[string]AppMapReplay
	dependencies  []appMapDependency
	// The records, stored route lists, and replay results of each target, and
	// the records of each change by target.
	targetRecords       map[string]recordLoad
	changeTargetRecords map[string]map[string]recordLoad
	targetRoutes        map[string]*appMapRoutes
	targetReplays       map[string]map[string]AppMapReplay
}

// AppMapRequest is a request to compose the app map.
type AppMapRequest struct {
	files repoFiles
}

// ComposeAppMap composes the app map from saved repository state: the apps
// of the specification folders, the UI verification plans of the current
// specifications and every active change, each scope's current inventory,
// the records, the plan, the stored captures, and the stored design catalog.
// It runs no adapter or test, makes no network request, and writes no file.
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
	input  appMapInput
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
	input := appMapInput{
		project: snapshot.Project, scopes: scopes, purposes: purposes, links: composition.specsLinks(),
		dependencies: composition.dependencies, replays: readStoredReplays(composition.files, composition.root, ""),
		routes: readStoredRoutes(composition.files, composition.root, ""),
	}
	input.catalog, input.refresh = readStoredCatalog(composition.files, composition.root)
	input.plan = loadAppMapPlan(composition.files, composition.root, input.links)
	input.record = loadAppMapRecord(composition.files, composition.root, appMapRecordFile, "")
	input.targetRecords = loadTargetRecords(composition.files, composition.root, appMapRecordDir)
	input.changeRecords = make(map[string]recordLoad)
	input.changeTargetRecords = make(map[string]map[string]recordLoad)
	changes := make([]appMapChange, 0, len(snapshot.Changes))
	for _, change := range snapshot.Changes {
		input.changeRecords[change.ID] = loadAppMapRecord(composition.files, composition.root,
			"openspec/changes/"+change.ID+"/"+appMapRecordTail, "")
		input.changeTargetRecords[change.ID] = loadTargetRecords(composition.files, composition.root,
			"openspec/changes/"+change.ID+"/"+appMapRecordTailDir)
		changes = append(changes, appMapChange{
			id: change.ID, stage: change.Stage, capabilities: composition.changeCapabilities(change.ID),
		})
	}
	input.identified, err = identifyApps(appMapAppsInput{
		readmes: folderPurposes(snapshot.Folders), specs: capabilityPaths(snapshot.Capabilities),
		purposes: purposes, changes: changes, config: composition.base.ui.appsConfig(), plan: input.plan.appEntries(),
		specTargets: composition.specTargets(changes),
	})
	if err != nil {
		return appMapLoaded{}, err
	}
	input.targetRoutes, input.targetReplays = make(map[string]*appMapRoutes), make(map[string]map[string]AppMapReplay)
	for _, app := range input.identified.apps {
		for _, target := range app.targets {
			input.targetRoutes[target.name] = readStoredRoutes(composition.files, composition.root, target.name)
			input.targetReplays[target.name] = readStoredReplays(composition.files, composition.root, target.name)
		}
	}
	appMap := composeAppMap(input)
	revision, dirty := gitStateFrom(composition.files, composition.root)
	if revision != "uncommitted" {
		appMap.Revision = revision
	}
	appMap.Repository.Dirty = dirty
	return appMapLoaded{appMap: appMap, scopes: scopes, base: composition.base, input: input}, nil
}

// specTargets lists the `targets` of the first-line annotation of every
// specification that declares some, without the targets that only prove
// behavior and the names the project does not configure: the current
// specifications in path order, then the delta specification of each active
// change by change ID and path.
//
// @implements req.appmap.e8b4de34b53e
func (composition *projectComposition) specTargets(changes []appMapChange) []appMapSpecTargets {
	listed := make([]appMapSpecTargets, 0)
	read := func(scope verificationScope) {
		files := scope.spec().SpecFiles(composition.root, scope)
		slices.Sort(files)
		for _, file := range files {
			// The composition has read every specification already and failed on one it cannot read.
			content, _ := composition.files.readFile(file)
			names := make([]string, 0)
			for _, name := range classifyAnnotation(file, string(content)).result().Targets {
				if composition.base.targets.configured(name) && !composition.base.targets.evidenceOnly(name) {
					names = append(names, name)
				}
			}
			if len(names) > 0 {
				listed = append(listed, appMapSpecTargets{
					path: capabilityOf(repositoryPath(composition.root, file)), targets: names,
				})
			}
		}
	}
	read(composition.base)
	ids := make([]string, 0, len(changes))
	for _, change := range changes {
		ids = append(ids, change.id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		scope := composition.base
		scope.currentSpecs, scope.changeID = false, id
		read(scope)
	}
	return listed
}

// folderPurposes lists the folders with a README and their purposes.
func folderPurposes(folders []ProjectFolder) map[string]string {
	purposes := make(map[string]string, len(folders))
	for _, folder := range folders {
		purposes[folder.Path] = folder.Purpose
	}
	return purposes
}

// capabilityPaths lists the paths of the current capabilities.
func capabilityPaths(capabilities []ProjectCapability) []string {
	paths := make([]string, 0, len(capabilities))
	for _, capability := range capabilities {
		paths = append(paths, capability.ID)
	}
	return paths
}

// specsLinks indexes the requirements and scenarios of the current
// specifications by identifier, as the last composition saw them.
func (composition *projectComposition) specsLinks() map[string]appMapLink {
	if composition.specsReport == nil {
		return map[string]appMapLink{}
	}
	return reportLinks(*composition.specsReport)
}

// specsLinks loads the requirements and scenarios of the current
// specifications by identifier.
func specsLinks(root string, files repoFiles) (map[string]appMapLink, error) {
	composition, err := newProjectComposition(root, files)
	if err != nil {
		return nil, err
	}
	input, _, err := scopeInputLoader(composition, composition.base)
	if err != nil {
		return nil, err
	}
	return reportLinks(verifyLoaded(input)), nil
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
// lists it unreadable. The report of the current specifications is kept even
// without a UI plan, for the requirements the plan's journeys link.
func (composition *projectComposition) loadAppMapScope(ref ReviewScope, scope verificationScope) (*appMapScope,
	bool, error,
) {
	input, fatal, err := scopeInputLoader(composition, scope)
	if err != nil {
		return nil, fatal, err
	}
	if ref.Kind != "specs" && input.ui == nil {
		return nil, false, nil
	}
	report := verifyLoaded(input)
	if ref.Kind == "specs" {
		composition.specsReport = &report
	}
	if input.ui == nil {
		return nil, false, nil
	}
	return &appMapScope{ref: ref, report: report, model: input.ui}, false, nil
}

// appMapComposer is the composition in progress.
type appMapComposer struct {
	input     appMapInput
	collected *appMapCollected
	apps      []appMapAppDef
	appRank   map[string]int
	screens   []AppMapScreen
	index     map[string]*AppMapScreen
	appOf     map[string]string
	flows     []AppMapFlow
	edges     []AppMapEdge
	current   *appMapRecord
	// The targets of the apps that have some: the targets of each app, all
	// targets in the map's order, the usable current record of each target,
	// and the edges of each target's record.
	appTargets  map[string][]string
	targetOrder []string
	records     map[string]*appMapRecord
	targetEdges map[string][]AppMapEdge
}

// composeAppMap composes the map from loaded scopes and everything stored
// beside them. It is pure: it reads nothing and runs nothing.
//
// @implements req.appmap.44692cfaeee9
func composeAppMap(input appMapInput) ProjectAppMapV1 {
	composer := &appMapComposer{input: input, collected: collectAppMap(input), current: input.record.usable()}
	composer.apps = slices.Clone(input.identified.apps)
	composer.appRank = make(map[string]int, len(composer.apps))
	for index, app := range composer.apps {
		composer.appRank[app.id] = index
	}
	composer.prepareTargets()
	composer.describeScreens()
	composer.describeFlows()
	composer.composeAllEdges()
	skeletons := composer.skeletons()
	overlays := composeOverlays(overlayContext{
		input: input, collected: composer.collected, screens: composer.screens, appOf: composer.appOf,
		apps: composer.apps, flows: composer.flows, current: composer.current, skeletons: skeletons,
		entries: composer.entries, composer: composer,
	})
	skeletonList := make([]AppMapSkeleton, 0, len(skeletons))
	for _, app := range composer.apps {
		for _, target := range composer.skeletonTargets(app.id) {
			if skeleton := skeletons[laneKey(app.id, target)]; skeleton != nil {
				skeletonList = append(skeletonList, *skeleton)
			}
		}
	}
	appMap := ProjectAppMapV1{
		SchemaVersion: appMapSchemaVersion, Project: input.project, Record: composer.recordState(),
		Catalog: appMapCatalog(input), Apps: composer.appList(), Shared: composer.sharedList(),
		Flows: composer.flows, Screens: composer.screens, Edges: composer.allEdges(), Skeletons: skeletonList,
		Components: composer.collected.components, Elements: composer.elementInventory(), Overlays: overlays,
		Gaps: composer.gaps(),
	}
	appMap.Counts = composer.counts()
	appMap.Totals = appMapTotals(appMap)
	appMap.Digest = appMapDigest(appMap)
	return boundAppMap(appMap)
}

// describeScreens describes every screen, places it in its app, joins it with
// the record, and orders the screens by app, area, title, and key.
func (composer *appMapComposer) describeScreens() {
	input := composer.input
	screens := composer.collected.screens(input)
	if input.catalog != nil {
		screens = append(screens, appendUnspecified(input.catalog, composer.collected, screens)...)
	}
	composer.appOf = make(map[string]string, len(screens))
	for index := range screens {
		if app := appOfArea(composer.apps, screens[index].Area); app != nil {
			screens[index].App = app.id
		}
		composer.appOf[screens[index].Key] = screens[index].App
		screens[index].Flows = []AppMapScreenFlow{}
		composer.attachRecord(&screens[index])
		if composer.targeted(screens[index].App) {
			composer.describeSides(&screens[index])
		}
	}
	sort.SliceStable(screens, func(i, j int) bool {
		left, right := screens[i], screens[j]
		if composer.rankOf(left.App) != composer.rankOf(right.App) {
			return composer.rankOf(left.App) < composer.rankOf(right.App)
		}
		if areaRank(left.Area) != areaRank(right.Area) {
			return areaRank(left.Area) < areaRank(right.Area)
		}
		if left.Title != right.Title {
			return left.Title < right.Title
		}
		return left.Key < right.Key
	})
	composer.screens = screens
	composer.index = make(map[string]*AppMapScreen, len(screens))
	for index := range composer.screens {
		composer.index[composer.screens[index].Key] = &composer.screens[index]
	}
}

// rankOf is the position of an app in the map's order; screens and flows
// without an app come last.
func (composer *appMapComposer) rankOf(app string) int {
	if rank, found := composer.appRank[app]; found {
		return rank
	}
	return len(composer.apps)
}

// attachRecord gives a screen what the current record knows of it: its
// route, source file, states, and captures per revision.
//
// @implements req.appmap.51ffb8a49ff1
func (composer *appMapComposer) attachRecord(screen *AppMapScreen) {
	screen.States, screen.RecordedCaptures = []AppMapState{}, []AppMapRecordedCapture{}
	record := composer.current
	// A screen of an app that has targets is recorded by each target apart,
	// so the untargeted record says nothing of it.
	if record == nil || composer.targeted(screen.App) {
		return
	}
	for _, recorded := range record.screens {
		if recorded.ID == screen.Key {
			screen.Recorded, screen.Route = true, recorded.Route
			if recorded.Source != nil {
				screen.Source = &AppMapSource{Path: recorded.Source.Path, Digest: recorded.Source.Digest}
			}
		}
	}
	for _, state := range record.states {
		if state.Screen == screen.Key {
			screen.States = append(screen.States, AppMapState{
				Key: state.Key, Title: state.Title,
				Presentation: state.Presentation,
			})
		}
	}
	screen.RecordedCaptures = recordedCaptures(record, screen.Key, appMapSpecsScope)
}

// flowsOf lists the flows of one project scope on a target, or on none, in the
// composer's order.
func (composer *appMapComposer) flowsOf(scope ReviewScope, target string) []AppMapFlow {
	flows := make([]AppMapFlow, 0)
	for _, flow := range composer.flows {
		if flow.Scope == scope && flow.Target == target {
			flows = append(flows, flow)
		}
	}
	return flows
}

// entries is the entry input of an app on a target, or of an untargeted app:
// the entries of the current record, which is the target's, and the entries of
// the plan, approved and proposed, that name the target.
func (composer *appMapComposer) entries(app, target string) appMapEntryInput {
	entries := appMapEntryInput{}
	record := composer.current
	if target != "" {
		record = composer.records[target]
	}
	if record != nil {
		entries.recorded = recordedEntries(record, app)
	}
	for _, planned := range composer.input.plan.entries {
		if planned.entry.Kind != planKindEntry || planned.entry.App != app || planned.entry.Target != target {
			continue
		}
		if planned.state == planApproved {
			entries.approved = append(entries.approved, planned.entry.Screen)
		} else {
			entries.proposed = append(entries.proposed, planned.entry.Screen)
		}
	}
	return entries
}

// skeletonTargets lists the targets an app has a skeleton on: its targets, or
// none for an app without.
func (composer *appMapComposer) skeletonTargets(app string) []string {
	if composer.targeted(app) {
		return composer.appTargets[app]
	}
	return []string{""}
}

// skeletons composes the skeleton of every app that has a screen, and for an
// app that has targets, of every target of it that has a screen: the app's
// screens that the target specifies or records, with the edges and entries of
// the target's record.
//
// @implements req.appmap.cc141a6eab11
func (composer *appMapComposer) skeletons() map[string]*AppMapSkeleton {
	skeletons := make(map[string]*AppMapSkeleton)
	for _, app := range composer.apps {
		for _, target := range composer.skeletonTargets(app.id) {
			screens := make([]string, 0)
			for _, screen := range composer.screens {
				if screen.App == app.id && screen.on(target) {
					screens = append(screens, screen.Key)
				}
			}
			flows := make([]AppMapFlow, 0)
			for _, flow := range composer.flowsOf(appMapSpecsScope, target) {
				if flow.App == app.id {
					flows = append(flows, flow)
				}
			}
			skeletons[laneKey(app.id, target)] = composeSkeleton(skeletonInput{
				app: app.id, target: target, unrecorded: target != "" && composer.records[target] == nil,
				screens: screens, edges: composer.edgesOf(target),
				appOf: composer.appOf, entries: composer.entries(app.id, target), flows: flows,
			})
		}
	}
	return skeletons
}

// on tells whether a screen belongs on a target: every screen belongs on no
// target, and a screen of an app that has targets belongs on the targets that
// specify or record it.
func (screen AppMapScreen) on(target string) bool {
	return target == "" || slices.ContainsFunc(screen.Targets, func(side AppMapScreenSide) bool {
		return side.Target == target
	})
}

// recordState is the state of the current record for the map, with the state
// of the record of each target of the apps.
func (composer *appMapComposer) recordState() AppMapRecordState {
	state := appMapRecordState(composer.input.record)
	for _, target := range composer.targetOrder {
		listed := appMapRecordState(composer.input.targetRecords[target])
		listed.Target = target
		state.Targets = append(state.Targets, listed)
	}
	return state
}

// appMapRecordState is the state of one record for the map.
func appMapRecordState(load recordLoad) AppMapRecordState {
	state := AppMapRecordState{State: choose(load.state != "", load.state, recordAbsent)}
	if load.state == recordInvalid {
		state.Problem = load.problems[0].String()
	}
	if record := load.usable(); record != nil {
		state.Revision, state.Explorer = record.header.Revision, record.header.Explorer
		state.Screens, state.States, state.Edges = len(record.screens), len(record.states), len(record.edges)
		state.Flows, state.Entries, state.Captures = len(record.flows), len(record.entries), len(record.captures)
	}
	return state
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

// addScreen counts a screen into counts.
func (counts *AppMapAppCounts) addScreen(screen AppMapScreen) {
	counts.Screens++
	switch screen.Status {
	case appMapSpecified:
		counts.Specified++
	case appMapPlanned:
		counts.Planned++
	default:
		counts.Unspecified++
	}
	if screen.Elements == nil {
		return
	}
	counts.Elements.Screens++
	counts.Elements.Total += screen.Elements.Total
	for name, count := range screen.Elements.ByType {
		counts.Elements.ByType[name] += count
	}
}

// newAppCounts are empty counts.
func newAppCounts() AppMapAppCounts {
	return AppMapAppCounts{Elements: AppMapElementCounts{ByType: map[string]int{}}}
}

// counts counts the complete collections, in total and per app.
func (composer *appMapComposer) counts() AppMapCounts {
	counts := AppMapCounts{AppMapAppCounts: newAppCounts(), Components: len(composer.collected.components)}
	for _, app := range composer.apps {
		counts.Apps += boolCount(!app.proposed)
	}
	for _, screen := range composer.screens {
		counts.addScreen(screen)
	}
	counts.Flows = len(composer.flows)
	return counts
}

// appList lists the apps with their counts and areas.
func (composer *appMapComposer) appList() []AppMapApp {
	apps := make([]AppMapApp, 0, len(composer.apps))
	for _, app := range composer.apps {
		listed := AppMapApp{
			ID: app.id, Title: app.title, Path: app.path, Source: app.source, Purpose: app.purpose,
			Planned: app.planned, Proposed: app.proposed, ProposedBy: app.proposedBy, Changes: app.changes,
			Counts: newAppCounts(), Areas: []AppMapArea{},
		}
		areas := make(map[string]*AppMapArea)
		area := func(path string) *AppMapArea {
			if areas[path] == nil {
				areas[path] = &AppMapArea{Path: path, Purpose: composer.input.purposes[path]}
			}
			return areas[path]
		}
		for _, screen := range composer.screensOf(app.id) {
			listed.Counts.addScreen(screen)
			if screen.Area != "" {
				area(screen.Area).Screens++
			}
		}
		for _, flow := range composer.flowsOfApp(app.id) {
			listed.Counts.Flows++
			if flow.Area != "" {
				area(flow.Area).Flows++
			}
		}
		for _, path := range sortedKeys(areas) {
			listed.Areas = append(listed.Areas, *areas[path])
		}
		listed.FrontEnd = listed.Counts.Screens+listed.Counts.Flows > 0
		listed.Targets = composer.appTargetList(app)
		apps = append(apps, listed)
	}
	return apps
}

// appTargetList lists the targets of an app with the sources that name them,
// the state of their records, and the numbers of the app's screens, flows, and
// edges on each.
//
// @implements req.appmap.e8b4de34b53e
func (composer *appMapComposer) appTargetList(app appMapAppDef) []AppMapAppTarget {
	var listed []AppMapAppTarget
	for _, target := range app.targets {
		entry := AppMapAppTarget{
			Name: target.name, Source: target.source,
			Record: appMapRecordState(composer.input.targetRecords[target.name]),
		}
		entry.Record.Target = target.name
		for _, screen := range composer.screensOf(app.id) {
			entry.Screens += boolCount(screen.on(target.name))
		}
		for _, flow := range composer.flowsOfApp(app.id) {
			entry.Flows += boolCount(flow.Target == target.name)
		}
		for _, edge := range composer.targetEdges[target.name] {
			entry.Edges += boolCount(edge.App == app.id)
		}
		listed = append(listed, entry)
	}
	return listed
}

// screensOf lists the screens of an app in the map's order.
func (composer *appMapComposer) screensOf(app string) []AppMapScreen {
	screens := make([]AppMapScreen, 0)
	for _, screen := range composer.screens {
		if screen.App == app {
			screens = append(screens, screen)
		}
	}
	return screens
}

// flowsOfApp lists the flows of an app in the map's order.
func (composer *appMapComposer) flowsOfApp(app string) []AppMapFlow {
	flows := make([]AppMapFlow, 0)
	for _, flow := range composer.flows {
		if flow.App == app {
			flows = append(flows, flow)
		}
	}
	return flows
}

// sharedList lists the shared domain with the apps that use each capability:
// through the behavior that an app's screens and flows link, and through the
// links from requirements at or below the app to the capability.
//
// @implements req.appmap.32d73e768f2f
func (composer *appMapComposer) sharedList() []AppMapShared {
	shared := make([]AppMapShared, 0, len(composer.input.identified.shared))
	for _, definition := range composer.input.identified.shared {
		listed := AppMapShared{Path: definition.path, Purpose: definition.purpose, UsedBy: []string{}}
		for _, app := range composer.apps {
			if !app.proposed && composer.uses(app, definition.path) {
				listed.UsedBy = append(listed.UsedBy, app.id)
			}
		}
		shared = append(shared, listed)
	}
	return shared
}

// uses tells whether an app uses a shared capability.
func (composer *appMapComposer) uses(app appMapAppDef, shared string) bool {
	linksShared := func(behavior []AppMapBehavior) bool {
		return slices.ContainsFunc(behavior, func(item AppMapBehavior) bool {
			return item.Capability != "" && isAtOrBelow(item.Capability, shared)
		})
	}
	for _, screen := range composer.screens {
		if screen.App == app.id && linksShared(screen.Behavior) {
			return true
		}
	}
	for _, flow := range composer.flows {
		if flow.App == app.id && linksShared(flow.Behavior) {
			return true
		}
	}
	return slices.ContainsFunc(composer.input.dependencies, func(dependency appMapDependency) bool {
		return isAtOrBelow(dependency.from, app.path) && isAtOrBelow(dependency.to, shared)
	})
}

// elementInventory lists every element type with its total, the number of
// screens that declare it, and the same two numbers per app.
func (composer *appMapComposer) elementInventory() []AppMapElement {
	byType := make(map[string]*AppMapElement)
	perApp := make(map[string]map[string]*AppMapElementApp)
	for _, screen := range composer.screens {
		if screen.Elements == nil {
			continue
		}
		for name, count := range screen.Elements.ByType {
			if byType[name] == nil {
				byType[name], perApp[name] = &AppMapElement{Type: name, Apps: []AppMapElementApp{}},
					make(map[string]*AppMapElementApp)
			}
			byType[name].Total += count
			byType[name].Screens++
			if screen.App == "" {
				continue
			}
			if perApp[name][screen.App] == nil {
				perApp[name][screen.App] = &AppMapElementApp{App: screen.App}
			}
			perApp[name][screen.App].Total += count
			perApp[name][screen.App].Screens++
		}
	}
	elements := make([]AppMapElement, 0, len(byType))
	for _, name := range sortedKeys(byType) {
		element := byType[name]
		for _, app := range composer.apps {
			if found := perApp[name][app.id]; found != nil {
				element.Apps = append(element.Apps, *found)
			}
		}
		elements = append(elements, *element)
	}
	return elements
}

// appMapTotals reports the complete size of each collection and the gaps by
// kind.
func appMapTotals(appMap ProjectAppMapV1) AppMapTotals {
	totals := AppMapTotals{
		Apps: appMap.Counts.Apps, Screens: len(appMap.Screens), Flows: len(appMap.Flows),
		Components: len(appMap.Components), Edges: len(appMap.Edges), Overlays: len(appMap.Overlays),
		Gaps: len(appMap.Gaps), GapsByKind: map[string]int{},
	}
	kinds := appMapGapKinds
	if len(appMap.Record.Targets) == 0 {
		kinds = slices.DeleteFunc(slices.Clone(kinds), func(kind string) bool {
			return slices.Contains(appMapTargetGapKinds, kind)
		})
	}
	for _, kind := range kinds {
		totals.GapsByKind[kind] = 0
	}
	for _, gap := range appMap.Gaps {
		totals.GapsByKind[gap.Kind]++
	}
	return totals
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
	appMap.Apps = appMap.Apps[:min(len(appMap.Apps), appMapMaxApps)]
	appMap.Screens = appMap.Screens[:min(len(appMap.Screens), appMapMaxScreens)]
	appMap.Flows = appMap.Flows[:min(len(appMap.Flows), appMapMaxFlows)]
	appMap.Components = appMap.Components[:min(len(appMap.Components), appMapMaxComponents)]
	appMap.Gaps = appMap.Gaps[:min(len(appMap.Gaps), appMapMaxGaps)]
	appMap.Edges = appMap.Edges[:min(len(appMap.Edges), appMapMaxEdges)]
	appMap.Overlays = appMap.Overlays[:min(len(appMap.Overlays), appMapMaxOverlays)]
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
