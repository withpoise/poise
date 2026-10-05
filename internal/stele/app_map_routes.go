package stele

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

const (
	appMapRoutesVersion = 1
	appMapMaxRoutes     = 5000
	// uiMapDir holds what `stele ui map` stores: the static routes, the replay
	// results, and the requests' results and media.
	uiMapDir        = "artifacts/ui/map"
	uiMapRoutesPath = uiMapDir + "/routes.json"
	uiMapRoutesLog  = uiMapDir + "/routes-refresh.json"
	uiMapResultsDir = uiMapDir + "/results"
	uiMapMediaDir   = uiMapDir + "/media"
	uiMapReplayDir  = uiMapDir + "/replay"
)

// AppMapRoute is a route the code declares: its pattern and the file that
// declares it, with the digest of that file.
type AppMapRoute struct {
	Route  string       `json:"route"`
	Source RecordSource `json:"source"`
}

// appMapRoutes is the list of static routes an adapter writes when asked for
// `routes`: the routes of the code, found without running the app.
type appMapRoutes struct {
	SchemaVersion int           `json:"schemaVersion"`
	Routes        []AppMapRoute `json:"routes"`
}

// appMapRoutesProblem explains why a decoded route list breaks the contract,
// or returns "".
func appMapRoutesProblem(routes appMapRoutes) string {
	if routes.SchemaVersion != appMapRoutesVersion {
		return fmt.Sprintf("schemaVersion %d is not supported", routes.SchemaVersion)
	}
	if len(routes.Routes) > appMapMaxRoutes {
		return fmt.Sprintf("%d routes exceed the limit of %d", len(routes.Routes), appMapMaxRoutes)
	}
	seen := make(map[string]bool, len(routes.Routes))
	for index, route := range routes.Routes {
		name := fmt.Sprintf("route %d", index+1)
		switch {
		case strings.TrimSpace(route.Route) == "":
			return name + " has no route pattern"
		case seen[route.Route]:
			return fmt.Sprintf("the route %s appears twice", route.Route)
		case recordPathProblem(route.Source.Path) != "":
			return fmt.Sprintf("route %s source: %s", route.Route, recordPathProblem(route.Source.Path))
		case !uiDigestPattern.MatchString(route.Source.Digest):
			return fmt.Sprintf("route %s source digest must be sha256:<64 lowercase hex>", route.Route)
		}
		seen[route.Route] = true
	}
	return ""
}

// canonicalRoutes orders a route list by pattern.
func canonicalRoutes(routes appMapRoutes) appMapRoutes {
	listed := slices.Clone(routes.Routes)
	sort.Slice(listed, func(i, j int) bool { return listed[i].Route < listed[j].Route })
	routes.Routes = listed
	return routes
}

// routesPath is where the static routes are stored: the list of the project,
// or the list of one target.
func routesPath(target string) string {
	if target == "" {
		return uiMapRoutesPath
	}
	return uiMapDir + "/routes." + target + ".json"
}

// readStoredRoutes reads the stored static routes of the project, or of a
// target, or nil when none is stored or readable.
func readStoredRoutes(repo repoFiles, root, target string) *appMapRoutes {
	var routes appMapRoutes
	if !readJSONFrom(repo, filepath.Join(root, filepath.FromSlash(routesPath(target))), &routes) ||
		appMapRoutesProblem(routes) != "" {
		return nil
	}
	return &routes
}

// uiMapRoutesRequest is one `stele ui map routes` run, for a target or for
// the project.
type uiMapRoutesRequest struct {
	root   string
	config *UiConfig
	target string
	output io.Writer
}

// uiMapRoutesResult is what a routes run did: where the request lies, the
// refresh record, and the number of routes now stored.
type uiMapRoutesResult struct {
	Operation string                 `json:"operation"`
	Target    string                 `json:"target,omitempty"`
	Request   string                 `json:"request,omitempty"`
	Refresh   UiCatalogRefreshRecord `json:"refresh"`
	Routes    int                    `json:"routes"`
}

// runUIMapRoutes asks the configured adapter, the target's own or the single
// one, for the routes the project's code declares and stores a valid list
// under artifacts/ui/map/, apart for each target. An invalid list, an
// unavailable adapter, or no output keeps the previous list and records the
// failed refresh. It never changes verification.
//
// @implements req.appmap.599386a505f7
// @implements req.appmap.493fb91589ef
func runUIMapRoutes(request uiMapRoutesRequest) (uiMapRoutesResult, error) {
	result := uiMapRoutesResult{Operation: "routes", Target: request.target}
	revision, _ := gitState(request.root)
	adapterRequest := UiAdapterRequestV1{
		SchemaVersion: uiRequestVersion, Operation: "routes", Revision: revision, Scopes: []UiRequestScope{},
		Target: request.target,
	}
	path, err := writeAdapterRequest(request.root, &adapterRequest)
	if err != nil {
		return result, err
	}
	result.Request = path
	run := runTargetAdapter(request.root, request.config, request.target, path, request.output)
	record, routes := judgeRoutes(request.root, adapterRequest, run)
	if record.Status == "current" {
		if err := writeJSON(filepath.Join(request.root, filepath.FromSlash(routesPath(request.target))),
			routes); err != nil {
			return result, err
		}
		result.Routes = len(routes.Routes)
	} else if stored := readStoredRoutes(diskFiles{}, request.root, request.target); stored != nil {
		result.Routes = len(stored.Routes)
	}
	result.Refresh = record
	return result, writeJSON(filepath.Join(request.root, filepath.FromSlash(routesLogPath(request.target))), record)
}

// routesLogPath is where the outcome of the last routes refresh is stored.
func routesLogPath(target string) string {
	if target == "" {
		return uiMapRoutesLog
	}
	return uiMapDir + "/routes-refresh." + target + ".json"
}

// judgeRoutes reads and validates what the adapter wrote and returns the
// refresh record with the canonical route list when it is valid.
func judgeRoutes(root string, request UiAdapterRequestV1, run adapterRun) (UiCatalogRefreshRecord, appMapRoutes) {
	record := UiCatalogRefreshRecord{SchemaVersion: 1, Status: "current"}
	var routes appMapRoutes
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(request.Result)))
	if run.unavailable || err != nil {
		record.Status, record.Reason = "unavailable", run.missing("route list")
		return record, routes
	}
	problem := ""
	if err := decodeStrict(content, &routes); err != nil {
		problem = jsonProblem(err)
	} else {
		problem = appMapRoutesProblem(routes)
	}
	if problem != "" {
		record.Status, record.Reason = "invalid", "the route list is invalid: "+problem
		return record, appMapRoutes{}
	}
	return record, canonicalRoutes(routes)
}

// routeTargets lists the targets a routes run is for: the selected ones, or
// the targets of the project's apps, or none when the apps have none, which is
// one run for the project.
func routeTargets(parsed options) ([]string, error) {
	if len(parsed.selectedTargets) > 0 {
		return parsed.selectedTargets, nil
	}
	loaded, err := loadAppMap(parsed.root, diskFiles{})
	if err != nil {
		return nil, err
	}
	targets := make([]string, 0)
	for _, app := range loaded.input.identified.apps {
		for _, name := range app.targetNames() {
			targets = appendUnique(targets, name)
		}
	}
	return choose2(len(targets) > 0, targets, []string{""}), nil
}

// uiMapRoutesCommand runs `stele ui map routes`, once for the project or once
// per target: exit 0 when every list was stored, 1 when the adapter answered
// with an invalid or failed list, and 2 for invalid options.
//
// @implements req.appmap.599386a505f7
// @implements req.appmap.493fb91589ef
func uiMapRoutesCommand(parsed options, stdout, stderr io.Writer) int {
	targets, err := routeTargets(parsed)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	results := make([]uiMapRoutesResult, 0, len(targets))
	passed := true
	for _, target := range targets {
		result, err := runUIMapRoutes(uiMapRoutesRequest{
			root: parsed.root, config: parsed.uiConfig, target: target, output: stderr,
		})
		if err != nil {
			return writeCommandError(stderr, err)
		}
		results = append(results, result)
		passed = passed && result.Refresh.Status == "current"
	}
	if parsed.json {
		if len(results) == 1 {
			writeMachineJSON(stdout, results[0])
		} else {
			writeMachineJSON(stdout, map[string]any{"schemaVersion": 1, "routes": results})
		}
		return resultExitCode(passed)
	}
	_, _ = fmt.Fprintf(stdout, "stele %s · ui map routes\n", Version)
	for _, result := range results {
		ok := result.Refresh.Status == "current"
		_, _ = fmt.Fprintf(stdout, "  %s %s  %s%s\n", choose(ok, markPass, markFail), pad(result.Refresh.Status, 11),
			plural(result.Routes, "route")+choose(ok, " stored in "+routesPath(result.Target), " in the stored list"),
			choose(result.Target == "", "", " · target "+result.Target))
		if result.Refresh.Reason != "" {
			_, _ = fmt.Fprintf(stdout, "  %s\n", result.Refresh.Reason)
		}
		_, _ = fmt.Fprintf(stdout, "Request: %s\n", result.Request)
	}
	return resultExitCode(passed)
}
