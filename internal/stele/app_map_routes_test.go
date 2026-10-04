package stele

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// routesAdapter replaces the process runner with an adapter that answers a `routes` request with the content, or
// exits with the code and writes nothing.
func routesAdapter(t *testing.T, content string, exit int) {
	t.Helper()
	original := startUIAdapter
	t.Cleanup(func() { startUIAdapter = original })
	startUIAdapter = func(process uiProcess) (int, error) {
		request, _ := os.ReadFile(filepath.Join(process.root, process.request))
		var decoded UiAdapterRequestV1
		if err := json.Unmarshal(request, &decoded); err != nil || decoded.Operation != "routes" ||
			!strings.HasPrefix(decoded.Result, uiMapResultsDir+"/routes-") || !strings.HasPrefix(decoded.OutputDir,
			uiMapMediaDir) {
			t.Errorf("request = %s %v", request, err)
		}
		if content != "" {
			writeFixture(t, process.root, decoded.Result, content)
		}
		return exit, nil
	}
}

func routesProject(t *testing.T) string {
	t.Helper()
	root := checkProject(t, "")
	writeFixture(t, root, "stele.config.json", `{"ui": {"adapter": {"command": ["adapter"]}}}`)
	return root
}

func routeList(routes ...string) string {
	listed := make([]AppMapRoute, 0, len(routes))
	for _, route := range routes {
		listed = append(listed, AppMapRoute{Route: route, Source: RecordSource{
			Path:   "app/home.tsx",
			Digest: someDigest,
		}})
	}
	content, _ := json.Marshal(appMapRoutes{SchemaVersion: 1, Routes: listed})
	return string(content)
}

// @verifies scn.appmap.46d6762be3a7.unit
func TestRoutesStoresTheStaticRoutesOfTheCode(t *testing.T) {
	root := routesProject(t)
	routesAdapter(t, routeList("/settings", "/", "/list", "/help"), 0)
	code, stdout, stderr := runCommand(t, "ui", "map", "routes", "--root", root)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "4 routes stored in "+uiMapRoutesPath) {
		t.Fatalf("routes = %d\n%s%s", code, stdout, stderr)
	}
	stored := readStoredRoutes(diskFiles{}, root)
	if stored == nil || len(stored.Routes) != 4 || stored.Routes[0].Route != "/" ||
		stored.Routes[3].Route != "/settings" {
		t.Fatalf("stored = %#v", stored)
	}
	// The next map lists as unrecorded every route that no recorded screen names.
	writeFixture(t, root, appMapRecordFile, consistentRecord(t, root))
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var targets []string
	for _, gap := range appMap.Gaps {
		if gap.Kind == gapUnrecordedRoute {
			targets = append(targets, gap.Target)
		}
	}
	if strings.Join(targets, ",") != "/help,/settings" || appMap.Totals.GapsByKind[gapUnrecordedRoute] != 2 {
		t.Fatalf("gaps = %#v", appMap.Gaps)
	}
	if code, stdout, _ := runCommand(t, "ui", "map", "routes", "--json", "--root", root); code != 0 ||
		!strings.Contains(stdout, `"routes": 4`) {
		t.Fatalf("json = %d %s", code, stdout)
	}
}

func TestRoutesKeepsThePreviousListWhenTheAdapterCannotAnswer(t *testing.T) {
	root := routesProject(t)
	routesAdapter(t, routeList("/a"), 0)
	if code, _, _ := runCommand(t, "ui", "map", "routes", "--root", root); code != 0 {
		t.Fatal("the first run failed")
	}
	stored, _ := os.ReadFile(filepath.Join(root, uiMapRoutesPath))
	for name, test := range map[string]struct {
		content string
		exit    int
		want    string
	}{
		"unavailable": {"", uiUnavailableExit, "unavailable"},
		"no output":   {"", 0, "unavailable"},
		"not JSON":    {"nonsense", 0, "the route list is invalid"},
		"a version":   {`{"schemaVersion":2,"routes":[]}`, 0, "schemaVersion 2 is not supported"},
		"a duplicate": {routeList("/a", "/a"), 0, "the route /a appears twice"},
		"no pattern":  {routeList(" "), 0, "has no route pattern"},
		"a bad path": {
			`{"schemaVersion":1,"routes":[{"route":"/a","source":{"path":"/etc/x","digest":"` + someDigest + `"}}]}`, 0,
			"source: the path is not workspace-relative",
		},
		"a bad digest": {
			`{"schemaVersion":1,"routes":[{"route":"/a","source":{"path":"a.tsx","digest":"x"}}]}`, 0,
			"source digest must be",
		},
	} {
		routesAdapter(t, test.content, test.exit)
		code, stdout, _ := runCommand(t, "ui", "map", "routes", "--root", root)
		if code != 1 || !strings.Contains(stdout, test.want) {
			t.Fatalf("%s = %d %s", name, code, stdout)
		}
		if after, _ := os.ReadFile(filepath.Join(root, uiMapRoutesPath)); string(after) != string(stored) {
			t.Fatalf("%s replaced the stored list", name)
		}
	}
	// An adapter that is not configured, or cannot start, is unavailable too.
	writeFixture(t, root, "stele.config.json", "{}")
	if code, stdout, _ := runCommand(t, "ui", "map", "routes", "--root", root); code != 1 ||
		!strings.Contains(stdout, "no ui.adapter.command") {
		t.Fatalf("no adapter = %d %s", code, stdout)
	}
	// Too many routes are refused.
	routes := appMapRoutes{SchemaVersion: 1, Routes: make([]AppMapRoute, appMapMaxRoutes+1)}
	if problem := appMapRoutesProblem(routes); !strings.Contains(problem, "exceed the limit") {
		t.Fatalf("problem = %q", problem)
	}
}

func TestRoutesFailsWhenTheRequestOrTheListCannotBeWritten(t *testing.T) {
	root := routesProject(t)
	routesAdapter(t, routeList("/a"), 0)
	original := createTemporaryFile
	t.Cleanup(func() { createTemporaryFile = original })
	createTemporaryFile = func(directory, pattern string) (*os.File, error) {
		if strings.HasSuffix(directory, "requests") {
			return nil, errors.New("no space for the request")
		}
		return original(directory, pattern)
	}
	if code, _, stderr := runCommand(t, "ui", "map", "routes", "--root", root); code != 2 ||
		!strings.Contains(stderr, "no space for the request") {
		t.Fatalf("request = %d %s", code, stderr)
	}
	createTemporaryFile = func(directory, pattern string) (*os.File, error) {
		if strings.HasSuffix(directory, "map") {
			return nil, errors.New("no space for the list")
		}
		return original(directory, pattern)
	}
	if code, _, stderr := runCommand(t, "ui", "map", "routes", "--root", root); code != 2 ||
		!strings.Contains(stderr, "no space for the list") {
		t.Fatalf("list = %d %s", code, stderr)
	}
	createTemporaryFile = func(directory, pattern string) (*os.File, error) {
		if strings.HasSuffix(directory, "map") && strings.HasPrefix(pattern, ".routes-refresh") {
			return nil, errors.New("no space for the record")
		}
		return original(directory, pattern)
	}
	if code, _, stderr := runCommand(t, "ui", "map", "routes", "--root", root); code != 2 ||
		!strings.Contains(stderr, "no space for the record") {
		t.Fatalf("record = %d %s", code, stderr)
	}
}
