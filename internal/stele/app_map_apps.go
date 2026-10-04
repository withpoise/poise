package stele

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
)

// appMapDefaultRoot is the apps root of the specifications without
// configuration: every folder directly below it is an app.
const appMapDefaultRoot = "apps"

// UiAppDeclaration declares a capability folder as an app, optionally with
// its own id and title.
type UiAppDeclaration struct {
	Path  string `json:"path"`
	ID    string `json:"id,omitempty"`
	Title string `json:"title,omitempty"`
}

// UiAppsConfig is the ui.apps object of stele.config.json: where the apps
// root is, which folders are declared as apps, and which structural apps are
// excluded. Root is a path relative to openspec/specs/, and an empty one
// switches the apps root off.
type UiAppsConfig struct {
	Root    *string            `json:"root,omitempty"`
	Declare []UiAppDeclaration `json:"declare,omitempty"`
	Exclude []string           `json:"exclude,omitempty"`
}

// root is the apps root, or "" when it is switched off.
func (config *UiAppsConfig) root() string {
	if config == nil || config.Root == nil {
		return appMapDefaultRoot
	}
	return *config.Root
}

// appsPathProblem explains why a path is not a path relative to
// openspec/specs/, or returns "".
func appsPathProblem(value string) string {
	cleaned := path.Clean(value)
	switch {
	case strings.TrimSpace(value) == "" || value == ".":
		return "the path is empty"
	case strings.HasPrefix(value, "/") || strings.Contains(value, "\\") || strings.Contains(value, ":"):
		return "the path must be relative to openspec/specs/, not absolute"
	case cleaned == ".." || strings.HasPrefix(cleaned, "../") || cleaned != value:
		return "the path must be clean and stay inside openspec/specs/"
	}
	return ""
}

// appIDOf is the id of an app declared at a path: the configured one, else
// the last segment of the path.
func appIDOf(declaredID, appPath string) string {
	return choose(declaredID != "", declaredID, path.Base(appPath))
}

// appTitleOf is the title of an app: the configured one, else its id with
// hyphens as spaces and its first letter capitalized.
func appTitleOf(declaredTitle, id string) string {
	if declaredTitle != "" {
		return declaredTitle
	}
	words := strings.ReplaceAll(id, "-", " ")
	return strings.ToUpper(words[:1]) + words[1:]
}

// appsConfigProblem explains why a ui.apps object is invalid, or returns "".
//
// @implements req.appmap.32d73e768f2f
func appsConfigProblem(config UiAppsConfig) string {
	if config.Root != nil && *config.Root != "" {
		if problem := appsPathProblem(*config.Root); problem != "" {
			return fmt.Sprintf("ui.apps.root: %s", problem)
		}
	}
	ids, paths := make(map[string]string), make([]string, 0, len(config.Declare))
	for index, declaration := range config.Declare {
		name := fmt.Sprintf("ui.apps.declare[%d]", index)
		if problem := appsPathProblem(declaration.Path); problem != "" {
			return fmt.Sprintf("%s: %s", name, problem)
		}
		id := appIDOf(declaration.ID, declaration.Path)
		if !uiKeyPattern.MatchString(id) {
			return fmt.Sprintf("%s: the app id %q must use lowercase letters, digits, and hyphens", name, id)
		}
		if other, used := ids[id]; used {
			return fmt.Sprintf("%s: the app id %q is already used by %s", name, id, other)
		}
		ids[id] = declaration.Path
		for _, earlier := range paths {
			if declaration.Path == earlier || isBelow(declaration.Path, earlier) || isBelow(earlier, declaration.Path) {
				return fmt.Sprintf("%s: the path %s lies at or below the app at %s", name, declaration.Path, earlier)
			}
		}
		paths = append(paths, declaration.Path)
	}
	for index, excluded := range config.Exclude {
		if problem := appsPathProblem(excluded); problem != "" {
			return fmt.Sprintf("ui.apps.exclude[%d]: %s", index, problem)
		}
	}
	return ""
}

// isBelow tells whether a path lies strictly below another on a path segment
// boundary.
func isBelow(child, parent string) bool {
	return strings.HasPrefix(child, parent+"/")
}

// isAtOrBelow tells whether a path is a folder or lies below it.
func isAtOrBelow(child, parent string) bool {
	return child == parent || isBelow(child, parent)
}

// appMapChange is an active change with its lifecycle stage and the
// capability paths of its delta specifications.
type appMapChange struct {
	id           string
	stage        string
	capabilities []string
}

// appMapPlanApp is an `app` entry of the app map plan with whether a human
// approved it.
type appMapPlanApp struct {
	entry    AppMapPlanEntry
	approved bool
}

// appMapAppsInput is what identifying apps needs, all read from saved state:
// the folders with a README and their purposes, the capability paths of the
// current specifications, the purposes of those capabilities, the active
// changes, the configuration, and the `app` entries of the plan.
type appMapAppsInput struct {
	readmes  map[string]string
	specs    []string
	purposes map[string]string
	changes  []appMapChange
	config   *UiAppsConfig
	plan     []appMapPlanApp
}

// appMapAppDef is an identified app before its screens and flows are known.
type appMapAppDef struct {
	id, title, path, source, purpose string
	planned, proposed                bool
	proposedBy                       string
	changes                          []AppMapAppChange
}

// appMapSharedDef is a capability folder of the shared domain.
type appMapSharedDef struct {
	path, purpose string
}

// appMapIdentified is the apps of a project in path order and its shared
// domain in path order.
type appMapIdentified struct {
	apps   []appMapAppDef
	shared []appMapSharedDef
}

// folderSets collects the capability folders of the input: the holders, which
// are the folders with a README or a specification and the capability paths
// of active changes, and the folders, which also count each of their
// ancestors.
func (input appMapAppsInput) folderSets() (holders, folders map[string]bool) {
	holders, folders = make(map[string]bool), make(map[string]bool)
	add := func(folder string) {
		holders[folder] = true
		for current := folder; current != "." && current != "/"; current = path.Dir(current) {
			folders[current] = true
		}
	}
	for folder := range input.readmes {
		if folder != "." {
			add(folder)
		}
	}
	for _, capability := range input.specs {
		add(capability)
	}
	for _, change := range input.changes {
		for _, capability := range change.capabilities {
			add(capability)
		}
	}
	return holders, folders
}

// identifyApps finds the apps of a project: by structure, by configuration,
// and by approved plan entry, with the unapproved declarations as proposed
// apps, and the shared domain.
//
// @implements req.appmap.32d73e768f2f
func identifyApps(input appMapAppsInput) (appMapIdentified, error) {
	holders, folders := input.folderSets()
	apps := make(map[string]*appMapAppDef)
	if root := input.config.root(); root != "" {
		for folder := range folders {
			if path.Dir(folder) == root {
				apps[folder] = &appMapAppDef{path: folder, source: "structure"}
			}
		}
	}
	configured := make(map[string]bool)
	if input.config != nil {
		for _, excluded := range input.config.Exclude {
			if apps[excluded] == nil {
				return appMapIdentified{},
					fmt.Errorf("invalid ui object in stele.config.json: ui.apps.exclude names %s, "+
						"which is no structural app", excluded)
			}
			delete(apps, excluded)
			configured[excluded] = true
		}
		for _, declaration := range input.config.Declare {
			apps[declaration.Path] = &appMapAppDef{
				path: declaration.Path, source: "config", id: declaration.ID, title: declaration.Title,
			}
			configured[declaration.Path] = true
		}
	}
	proposed := input.applyPlan(apps, configured)
	if err := finishApps(apps, proposed); err != nil {
		return appMapIdentified{}, err
	}
	identified := appMapIdentified{}
	for _, appPath := range sortedKeys(apps) {
		app := apps[appPath]
		app.purpose = input.readmes[appPath]
		if app.purpose == "" {
			app.purpose = input.purposes[appPath]
		}
		app.planned = !slices.ContainsFunc(input.specs, func(capability string) bool {
			return isAtOrBelow(capability, appPath)
		})
		app.changes = input.changesBelow(appPath)
		identified.apps = append(identified.apps, *app)
	}
	identified.shared = input.sharedDomain(holders, apps)
	return identified, nil
}

// applyPlan applies the approved `app` entries of the plan to the apps, for
// the paths the configuration does not decide, and returns the unapproved
// declarations that name no app as proposed apps.
func (input appMapAppsInput) applyPlan(apps map[string]*appMapAppDef, configured map[string]bool) []*appMapAppDef {
	proposed := make([]*appMapAppDef, 0)
	for _, planned := range input.plan {
		entry := planned.entry
		if configured[entry.Path] {
			continue
		}
		switch {
		case planned.approved && entry.Action == "exclude":
			delete(apps, entry.Path)
		case planned.approved:
			apps[entry.Path] = &appMapAppDef{path: entry.Path, source: "plan", id: entry.ID, title: entry.Title}
		case entry.Action == "declare" && apps[entry.Path] == nil:
			proposed = append(proposed, &appMapAppDef{
				path: entry.Path, source: "plan", id: entry.ID, title: entry.Title, proposed: true,
				proposedBy: entry.ProposedBy,
			})
		}
	}
	return proposed
}

// finishApps gives every app its id and title and checks the apps together:
// ids are valid and unique, and no app lies below another. Proposed apps join
// the map by path, unless their id is taken or invalid, and then they are left
// out.
func finishApps(apps map[string]*appMapAppDef, proposed []*appMapAppDef) error {
	for _, appPath := range sortedKeys(apps) {
		app := apps[appPath]
		app.id = appIDOf(app.id, appPath)
		app.title = appTitleOf(app.title, app.id)
		if !uiKeyPattern.MatchString(app.id) {
			return fmt.Errorf("invalid ui object in stele.config.json: the app at %s has the id %q, which must use "+
				"lowercase letters, digits, and hyphens", appPath, app.id)
		}
	}
	taken := make(map[string]string)
	for _, appPath := range sortedKeys(apps) {
		app := apps[appPath]
		if other, used := taken[app.id]; used {
			return fmt.Errorf("invalid ui object in stele.config.json: the app id %q is used by %s and %s", app.id,
				other, appPath)
		}
		taken[app.id] = appPath
		for _, otherPath := range sortedKeys(apps) {
			if isBelow(appPath, otherPath) {
				return fmt.Errorf("invalid ui object in stele.config.json: the app at %s lies below the app at %s",
					appPath, otherPath)
			}
		}
	}
	for _, app := range proposed {
		app.id = appIDOf(app.id, app.path)
		app.title = appTitleOf(app.title, app.id)
		if _, idTaken := taken[app.id]; !idTaken && uiKeyPattern.MatchString(app.id) {
			apps[app.path] = app
			taken[app.id] = app.path
		}
	}
	return nil
}

// changesBelow lists the active changes with a delta specification at or
// below a path, with their stages, by change ID.
func (input appMapAppsInput) changesBelow(appPath string) []AppMapAppChange {
	changes := make([]AppMapAppChange, 0)
	for _, change := range input.changes {
		if slices.ContainsFunc(change.capabilities, func(capability string) bool {
			return isAtOrBelow(capability, appPath)
		}) {
			changes = append(changes, AppMapAppChange{Change: change.id, Stage: change.stage})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Change < changes[j].Change })
	return changes
}

// sharedDomain lists the capability folders that lie at or below no app and
// are not a parent of one, with their purposes, by path.
func (input appMapAppsInput) sharedDomain(holders map[string]bool, apps map[string]*appMapAppDef) []appMapSharedDef {
	shared := make([]appMapSharedDef, 0)
	for _, folder := range sortedKeys(holders) {
		inApp := false
		for appPath, app := range apps {
			inApp = inApp || (!app.proposed && (isAtOrBelow(folder, appPath) || isBelow(appPath, folder)))
		}
		if inApp {
			continue
		}
		purpose := input.readmes[folder]
		if purpose == "" {
			purpose = input.purposes[folder]
		}
		shared = append(shared, appMapSharedDef{path: folder, purpose: purpose})
	}
	return shared
}

// appOfArea is the app whose path is the longest prefix of an area, on a
// path segment boundary, or nil. Proposed apps own nothing.
func appOfArea(apps []appMapAppDef, area string) *appMapAppDef {
	var found *appMapAppDef
	for index := range apps {
		app := &apps[index]
		if !app.proposed && area != "" && isAtOrBelow(area, app.path) &&
			(found == nil || len(app.path) > len(found.path)) {
			found = app
		}
	}
	return found
}
