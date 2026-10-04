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

// readStoredRoutes reads the stored static routes, or nil when none is stored
// or readable.
func readStoredRoutes(repo repoFiles, root string) *appMapRoutes {
	var routes appMapRoutes
	if !readJSONFrom(repo, filepath.Join(root, filepath.FromSlash(uiMapRoutesPath)), &routes) ||
		appMapRoutesProblem(routes) != "" {
		return nil
	}
	return &routes
}

// uiMapRoutesRequest is one `stele ui map routes` run.
type uiMapRoutesRequest struct {
	root   string
	config *UiConfig
	output io.Writer
}

// uiMapRoutesResult is what a routes run did: where the request lies, the
// refresh record, and the number of routes now stored.
type uiMapRoutesResult struct {
	Operation string                 `json:"operation"`
	Request   string                 `json:"request,omitempty"`
	Refresh   UiCatalogRefreshRecord `json:"refresh"`
	Routes    int                    `json:"routes"`
}

// runUIMapRoutes asks the configured adapter for the routes the project's
// code declares and stores a valid list under artifacts/ui/map/. An invalid
// list, an unavailable adapter, or no output keeps the previous list and
// records the failed refresh. It never changes verification.
//
// @implements req.appmap.599386a505f7
func runUIMapRoutes(request uiMapRoutesRequest) (uiMapRoutesResult, error) {
	result := uiMapRoutesResult{Operation: "routes"}
	revision, _ := gitState(request.root)
	adapterRequest := UiAdapterRequestV1{
		SchemaVersion: uiRequestVersion, Operation: "routes", Revision: revision, Scopes: []UiRequestScope{},
	}
	path, err := writeAdapterRequest(request.root, &adapterRequest)
	if err != nil {
		return result, err
	}
	result.Request = path
	run := runCatalogAdapter(request.root, request.config, path, request.output)
	record, routes := judgeRoutes(request.root, adapterRequest, run)
	if record.Status == "current" {
		if err := writeJSON(filepath.Join(request.root, filepath.FromSlash(uiMapRoutesPath)), routes); err != nil {
			return result, err
		}
		result.Routes = len(routes.Routes)
	} else if stored := readStoredRoutes(diskFiles{}, request.root); stored != nil {
		result.Routes = len(stored.Routes)
	}
	result.Refresh = record
	return result, writeJSON(filepath.Join(request.root, filepath.FromSlash(uiMapRoutesLog)), record)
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

// uiMapRoutesCommand runs `stele ui map routes`: exit 0 when a list was
// stored, 1 when the adapter answered with an invalid or failed list, and 2
// for invalid options.
//
// @implements req.appmap.599386a505f7
func uiMapRoutesCommand(parsed options, stdout, stderr io.Writer) int {
	result, err := runUIMapRoutes(uiMapRoutesRequest{root: parsed.root, config: parsed.uiConfig, output: stderr})
	if err != nil {
		return writeCommandError(stderr, err)
	}
	passed := result.Refresh.Status == "current"
	if parsed.json {
		writeMachineJSON(stdout, result)
		return resultExitCode(passed)
	}
	_, _ = fmt.Fprintf(stdout, "stele %s · ui map routes\n", Version)
	_, _ = fmt.Fprintf(stdout, "  %s %s  %s\n", choose(passed, markPass, markFail), pad(result.Refresh.Status, 11),
		plural(result.Routes, "route")+choose(passed, " stored in "+uiMapRoutesPath, " in the stored list"))
	if result.Refresh.Reason != "" {
		_, _ = fmt.Fprintf(stdout, "  %s\n", result.Refresh.Reason)
	}
	_, _ = fmt.Fprintf(stdout, "Request: %s\n", result.Request)
	return resultExitCode(passed)
}
