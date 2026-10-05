package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runMap(t *testing.T, root string, arguments ...string) (int, string, string) {
	t.Helper()
	return runUI(t, root, append([]string{"map"}, arguments...)...)
}

func TestUIMapPrintsASummaryOfTheMap(t *testing.T) {
	root := materializedAppMap(t)
	code, stdout, stderr := runMap(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("ui map = %d\n%s%s", code, stdout, stderr)
	}
	for _, want := range []string{
		"· ui map · ", "3 apps · 30 screens (27 specified, 1 planned, 2 unspecified) · 20 flows · 2 components · ",
		" elements\n", "  driver              7 screens · 4 flows · changes: accessible-rides (approved)\n",
		"  rider               15 screens · 12 flows · changes: accessible-rides (approved)\n",
		"  admin               6 screens · 4 flows\n", "  partner             0 screens · 0 flows · proposed\n",
		"Shared: 6 capabilities · Overlays: 1 change overlay\n",
		"Gaps: 2 unspecified-screen · 1 inventory-missing · 1 design-missing · 13 capture-missing · " +
			"2 unrecorded-route · 1 unrecorded-screen\n",
		"Record: recorded at 4f2a9c1 by route analysis + agent exploration 1.0 · 26 screens · 42 edges · 9 flows\n",
		"Catalog: stored · file 1.0.0 · 30 screens · last refresh current\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("summary lacks %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "The app map is empty") {
		t.Fatalf("a project with plans printed the empty summary:\n%s", stdout)
	}
}

func TestUIMapPrintsTheCanonicalMapAndWritesItToAFile(t *testing.T) {
	root := materializedAppMap(t)
	code, summary, _ := runMap(t, root)
	_, canonical, _ := runMap(t, root, "--json")
	fileCode, fileStdout, _ := runMap(t, root, "--json", "--output-file", "map.json")
	if code != 0 || fileCode != 0 || !strings.Contains(summary, "screens") {
		t.Fatalf("exit codes = %d %d", code, fileCode)
	}
	var appMap ProjectAppMapV1
	mustJSONUnmarshal(t, canonical, &appMap)
	want, _ := CanonicalAppMapJSON(appMap)
	if appMap.SchemaVersion != 1 || string(want) != canonical || fileStdout != canonical {
		t.Fatalf("--json is not canonical:\n%s", canonical)
	}
	if written := readTestFile(t, root, "map.json"); written != canonical {
		t.Fatalf("the file differs from --json:\n%s", written)
	}
	// An output path outside the project is honored when absolute, and a path that cannot be written fails.
	absolute := filepath.Join(t.TempDir(), "map.json")
	if code, _, _ := runMap(t, root, "--output-file", absolute); code != 0 || readTestFile(t, filepath.Dir(absolute),
		"map.json") != canonical {
		t.Fatal("the absolute output file was not written")
	}
	if code, _, stderr := runMap(t, root, "--output-file", "design"); code != 2 || !strings.Contains(stderr,
		"writing the app map") {
		t.Fatalf("unwritable file = %d %s", code, stderr)
	}
}

func TestUIMapOfAProjectWithoutUIVerificationIsEmpty(t *testing.T) {
	root := evidenceFixture(t)
	code, stdout, _ := runMap(t, root)
	if code != 0 || !strings.Contains(stdout,
		"0 apps · 0 screens (0 specified, 0 planned, 0 unspecified) · 0 flows · 0 components · 0 elements\n") ||
		!strings.Contains(stdout,
			"The app map is empty: the project has no UI verification plan and no stored design catalog.") ||
		!strings.Contains(stdout, "Catalog: absent\n") {
		t.Fatalf("empty map = %d\n%s", code, stdout)
	}
	code, stdout, _ = runMap(t, root, "--json")
	var appMap ProjectAppMapV1
	mustJSONUnmarshal(t, stdout, &appMap)
	if code != 0 || appMap.Counts.Screens != 0 || len(appMap.Screens) != 0 || appMap.Screens == nil ||
		appMap.Gaps == nil ||
		appMap.Counts.Elements.ByType == nil || appMap.Catalog.State != "absent" {
		t.Fatalf("empty --json = %d %#v", code, appMap)
	}
	// A project with only a stored catalog is not empty.
	writeFixture(t, root, uiCatalogPath, `{"schemaVersion":1,"provider":"file","providerVersion":"1","screens":[]}`)
	if _, stdout, _ := runMap(t, root); strings.Contains(stdout, "The app map is empty") ||
		!strings.Contains(stdout, "Catalog: stored · file 1 · 0 screens") {
		t.Fatalf("catalog-only map:\n%s", stdout)
	}
}

func TestUIMapRefusesAScopedRequest(t *testing.T) {
	root := materializedAppMap(t)
	for _, test := range []struct {
		arguments []string
		want      string
	}{
		{[]string{"--change", "accessible-rides"}, "--change selects one scope"},
		{[]string{"--change", ""}, "--change selects one scope"},
		{[]string{"ui.appsriderbookride.8038620e7ba3"}, "covers the whole project: ui.appsriderbookride.8038620e7ba3"},
		{[]string{"--specs"}, "flag provided but not defined: -specs"},
		{[]string{"--all"}, "flag provided but not defined: -all"},
		{[]string{"--phase", "plan"}, "flag provided but not defined: -phase"},
	} {
		code, stdout, stderr := runMap(t, root, test.arguments...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, test.want) {
			t.Fatalf("%v = %d\nstdout %q\nstderr %q", test.arguments, code, stdout, stderr)
		}
	}
}

func TestUIMapFailsWhenTheMapCannotBeComposed(t *testing.T) {
	root := materializedAppMap(t)
	originalMarshal, originalInput := marshalJSON, loadProjectVerifyInput
	t.Cleanup(func() { marshalJSON, loadProjectVerifyInput = originalMarshal, originalInput })
	loadProjectVerifyInput = func(string, verificationScope, repoFiles) (sharedVerifyInput, error) {
		return sharedVerifyInput{}, errors.New("languages failed")
	}
	if code, stdout, stderr := runMap(t, root); code != 2 || stdout != "" || !strings.Contains(stderr,
		"languages failed") {
		t.Fatalf("unreadable project = %d %q %q", code, stdout, stderr)
	}
	loadProjectVerifyInput = originalInput
	// A map that cannot be serialized prints nothing.
	marshalJSON = func(value any, prefix, indent string) ([]byte, error) {
		if _, isMap := value.(ProjectAppMapV1); isMap {
			return nil, errors.New("marshal failed")
		}
		return originalMarshal(value, prefix, indent)
	}
	if code, stdout, stderr := runMap(t, root); code != 2 || stdout != "" || !strings.Contains(stderr,
		"marshal failed") {
		t.Fatalf("unserializable map = %d %q %q", code, stdout, stderr)
	}
}

func TestUIMapNormalizeRewritesARecordAndExplainsWhatItCannotRepair(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "stele.config.json", "{}\n")
	run := func(arguments ...string) (int, string, string) {
		return runUI(t, root, append([]string{"map", "normalize"}, arguments...)...)
	}
	if code, _, stderr := run(); code != 2 || !strings.Contains(stderr, "there is no record at "+appMapRecordFile) {
		t.Fatalf("no record = %d %s", code, stderr)
	}
	scrambled := strings.Join([]string{
		`{"kind":"screen","id":"b","title":"B"}`,
		`{"kind":"header","schemaVersion":1,"revision":"r","explorer":"e"}`,
		`{"kind":"screen","id":"a","title":"A"}`,
	}, "\n") + "\n"
	writeFixture(t, root, appMapRecordFile, scrambled)
	if code, stdout, _ := run(); code != 0 || !strings.Contains(stdout,
		"Normalized "+appMapRecordFile+": 3 lines rewritten.") {
		t.Fatalf("normalize = %d %s", code, stdout)
	}
	if code, stdout, _ := run(); code != 0 || !strings.Contains(stdout, "is already canonical.") {
		t.Fatalf("again = %d %s", code, stdout)
	}
	// The record of a change is named with --change.
	changeRecord := "openspec/changes/lists/" + appMapRecordTail
	writeFixture(t, root, changeRecord, scrambled)
	if code, stdout, _ := run("--change", "lists"); code != 0 || !strings.Contains(stdout, "Normalized "+changeRecord) {
		t.Fatalf("change = %d %s", code, stdout)
	}
	// An invalid record is reported and left alone, and the map shows the problem.
	writeFixture(t, root, appMapRecordFile, "nonsense\n")
	if code, stdout, _ := run(); code != 1 || !strings.Contains(stdout, "cannot be normalized: line 1:") {
		t.Fatalf("invalid = %d %s", code, stdout)
	}
	if _, stdout, _ := runMap(t, root); !strings.Contains(stdout, "Record: invalid · line 1:") {
		t.Fatalf("summary:\n%s", stdout)
	}
	// An unreadable record is an error, and a selection or another subcommand's flag is refused.
	if code, _, stderr := runUI(t, root, "map", "normalize", "extra"); code != 2 || !strings.Contains(stderr,
		"covers the whole project") {
		t.Fatalf("selection = %d %s", code, stderr)
	}
	if code, _, stderr := runUI(t, root, "map", "check", "--change", "lists"); code != 2 || !strings.Contains(stderr,
		"--change selects one scope") {
		t.Fatalf("change = %d %s", code, stderr)
	}
	if err := os.Remove(filepath.Join(root, appMapRecordFile)); err != nil || os.Mkdir(filepath.Join(root,
		appMapRecordFile), 0o755) != nil {
		t.Fatal(err)
	}
	if code, _, stderr := run(); code != 2 || stderr == "" {
		t.Fatalf("directory = %d %s", code, stderr)
	}
}

// @verifies scn.appmap.ed5c24213869.unit
func TestUIMapPrintsTheTargetsOfAnApp(t *testing.T) {
	root := targetProject(t)
	writeFixture(t, root, appMapRecordDir+"/record.a.jsonl", jsonlOf(targetHeaderOf("a", "4f2a9c1"), screenEntry("k",
		"K"),
		screenEntry("l", "L"), edgeEntry("k", "l", "tap", ""), flowEntry("walk", "", RecordStep{Screen: "k"})))
	code, stdout, stderr := runMap(t, root)
	if code != 0 || stderr != "" {
		t.Fatalf("ui map = %d\n%s%s", code, stdout, stderr)
	}
	for _, want := range []string{
		"  first               0 screens · 0 flows\n" +
			"    a                 recorded at 4f2a9c1 by explorer 1.0 · 0 screens · 0 flows · 0 edges\n" +
			"    b                 unrecorded · 0 screens · 0 flows · 0 edges\n",
		"Gaps: 0 unspecified-screen · 0 inventory-missing · 0 design-missing · 0 capture-missing · " +
			"0 unrecorded-route · 0 unrecorded-screen · 1 unrecorded-target · 0 unrecorded-journey · " +
			"0 recorded-not-specified\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("summary lacks %q:\n%s", want, stdout)
		}
	}
	// --json lists the same targets.
	_, canonical, _ := runMap(t, root, "--json")
	var appMap ProjectAppMapV1
	if err := json.Unmarshal([]byte(canonical), &appMap); err != nil {
		t.Fatal(err)
	}
	first := appOfMap(t, appMap, "first")
	if len(first.Targets) != 2 || first.Targets[0].Name != "a" || first.Targets[0].Record.State != recordRecorded ||
		first.Targets[1].Record.State != recordAbsent || first.Targets[0].Record.Edges != 1 {
		t.Fatalf("targets = %#v", first.Targets)
	}
	// An invalid record of a target, and the targets a change touches, are printed.
	writeFixture(t, root, appMapRecordDir+"/record.b.jsonl", jsonlOf(targetHeaderOf("a", "1")))
	if _, stdout, _ := runMap(t, root); !strings.Contains(stdout,
		"    b                 invalid · line 1: the header names the target a") {
		t.Fatalf("invalid target:\n%s", stdout)
	}
	var out bytes.Buffer
	renderAppMap(&out, ProjectAppMapV1{
		Apps: []AppMapApp{{ID: "rider"}}, Overlays: []AppMapOverlay{{Change: "later", Touches: []AppMapTouch{{
			App: "rider", Targets: []string{"a", "b"}, Extent: extentAll,
		}}}},
	})
	if !strings.Contains(out.String(), "Change later touches rider on a, b (all)\n") {
		t.Fatalf("overlay line:\n%s", out.String())
	}
}
