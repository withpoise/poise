package stele

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// checkProject is a project with an app `shop`, the source files a record names, a flow file, and the given record.
func checkProject(t *testing.T, record string) string {
	t.Helper()
	root := planProject(t, AppMapPlanV1{SchemaVersion: 1})
	writeFixture(t, root, "app/home.tsx", "export const home = 1;\n")
	writeFixture(t, root, "flows/walk.yaml", "steps: []\n")
	writeFixture(t, root, appMapRecordFile, record)
	return root
}

func digestOfFile(t *testing.T, root, relative string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, relative))
	if err != nil {
		t.Fatal(err)
	}
	return contentDigest(content)
}

// consistentRecord is a record whose source file, flow file, entries, and flow edges are all current.
func consistentRecord(t *testing.T, root string) string {
	t.Helper()
	home := recordScreen{
		Kind: "screen", ID: "home", Title: "Home", Route: "/",
		Source: &RecordSource{
			Path:   "app/home.tsx",
			Digest: digestOfFile(t, root, "app/home.tsx"),
		},
	}
	list := recordScreen{Kind: "screen", ID: "list", Title: "List", Route: "/list"}
	return jsonlOf(header(), home, list, edgeEntry("home", "list", "tap", "go"),
		recordFlow{
			Kind: "flow", ID: "walk", Title: "Walk", Steps: []RecordStep{{Screen: "home"}, {Screen: "list"}},
			Replay: &RecordReplay{File: "flows/walk.yaml", Digest: digestOfFile(t, root, "flows/walk.yaml")},
		},
		recordEntry{Kind: "entry", App: "shop", Screen: "home"})
}

func checkOf(t *testing.T, root string) AppMapCheckV1 {
	t.Helper()
	report, err := checkAppMap(root, diskFiles{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func findingCodes(report AppMapCheckV1) []string {
	codes := make([]string, 0, len(report.Findings))
	for _, finding := range report.Findings {
		codes = append(codes, finding.Code)
	}
	return codes
}

func TestCheckPassesAConsistentRecord(t *testing.T) {
	root := checkProject(t, "")
	writeFixture(t, root, appMapRecordFile, consistentRecord(t, root))
	report := checkOf(t, root)
	if len(report.Findings) != 0 || len(report.Checked) != 1 || report.Checked[0] != appMapRecordFile {
		t.Fatalf("report = %#v", report)
	}
	code, stdout, stderr := runCommand(t, "ui", "map", "check", "--root", root)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "consistent with the specifications") ||
		!strings.Contains(stdout, "1 record checked: "+appMapRecordFile) {
		t.Fatalf("check = %d\n%s%s", code, stdout, stderr)
	}
	if code, stdout, _ := runCommand(t, "ui", "map", "check", "--json", "--root", root); code != 0 ||
		!strings.Contains(stdout, `"findings": []`) {
		t.Fatalf("json = %d %s", code, stdout)
	}
}

func TestCheckHasNothingToCheckWithoutAnyRecord(t *testing.T) {
	root := planProject(t, AppMapPlanV1{SchemaVersion: 1})
	code, stdout, stderr := runCommand(t, "ui", "map", "check", "--root", root)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "There is no recorded app map to check.") {
		t.Fatalf("check = %d\n%s%s", code, stdout, stderr)
	}
}

// @verifies scn.appmap.25889b3db694.unit
func TestCheckReportsARecordedSourceFileThatChanged(t *testing.T) {
	root := checkProject(t, "")
	writeFixture(t, root, appMapRecordFile, consistentRecord(t, root))
	writeFixture(t, root, "app/home.tsx", "export const home = 2;\n")
	code, stdout, _ := runCommand(t, "ui", "map", "check", "--root", root)
	report := checkOf(t, root)
	if code != 1 || len(report.Findings) != 1 || report.Findings[0].Code != findingSourceStale ||
		report.Findings[0].Target != appMapRecordFile+":2" ||
		!strings.Contains(report.Findings[0].Message, "screen home: the file app/home.tsx has changed") ||
		!strings.Contains(stdout, findingSourceStale) {
		t.Fatalf("check = %d %#v\n%s", code, report, stdout)
	}
	// A source file that is gone is stale too.
	if err := os.Remove(filepath.Join(root, "app/home.tsx")); err != nil {
		t.Fatal(err)
	}
	if report := checkOf(t, root); len(report.Findings) != 1 || !strings.Contains(report.Findings[0].Message,
		"the file app/home.tsx is missing") {
		t.Fatalf("report = %#v", report)
	}
}

// @verifies scn.appmap.88567e8c6817.unit
func TestCheckReportsAnEntryForAnUnknownApp(t *testing.T) {
	root := checkProject(t, "")
	record := strings.Replace(consistentRecord(t, root), `"app":"shop"`, `"app":"nowhere"`, 1)
	writeFixture(t, root, appMapRecordFile, record)
	writePlan(t, root, AppMapPlanV1{SchemaVersion: 1, Entries: []AppMapPlanEntry{
		proposeEntry("ghost", "home"),
		proposeEntry("shop", "home"),
	}})
	report := checkOf(t, root)
	if len(report.Findings) != 2 {
		t.Fatalf("report = %#v", report)
	}
	for _, finding := range report.Findings {
		if finding.Code != findingEntryUnknown || !strings.Contains(finding.Message, "is no app of the project") {
			t.Fatalf("finding = %#v", finding)
		}
	}
	if report.Findings[0].Target != appMapPlanFile && report.Findings[1].Target != appMapPlanFile {
		t.Fatalf("report = %#v", report)
	}
	if code, _, _ := runCommand(t, "ui", "map", "check", "--root", root); code != 1 {
		t.Fatalf("exit = %d", code)
	}
}

// @verifies scn.appmap.9cbd2b35ed61.unit
func TestCheckReportsAFlowWithAMissingEdge(t *testing.T) {
	root := checkProject(t, "")
	record := jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"), screenEntry("c", "C"),
		edgeEntry("a", "b", "tap", ""), flowEntry("walk", "", RecordStep{Screen: "a"}, RecordStep{Screen: "b"},
			RecordStep{Screen: "c"}))
	writeFixture(t, root, appMapRecordFile, record)
	report := checkOf(t, root)
	if len(report.Findings) != 1 || report.Findings[0].Code != findingFlowBroken ||
		!strings.Contains(report.Findings[0].Message, "flow walk walks b then c") {
		t.Fatalf("report = %#v", report)
	}
}

func TestCheckReportsAFlowFileThatChangedOrIsGone(t *testing.T) {
	root := checkProject(t, "")
	writeFixture(t, root, appMapRecordFile, consistentRecord(t, root))
	writeFixture(t, root, "flows/walk.yaml", "steps: [changed]\n")
	if report := checkOf(t, root); len(findingCodes(report)) != 1 || findingCodes(report)[0] != findingFlowFileStale {
		t.Fatalf("report = %#v", report)
	}
}

// @verifies scn.appmap.65181dd0c0f2.unit
func TestCheckReportsARecordedRouteThatTheCodeDoesNotDeclare(t *testing.T) {
	root := checkProject(t, "")
	writeFixture(t, root, appMapRecordFile, consistentRecord(t, root))
	// Without a stored list there is nothing to compare with.
	if report := checkOf(t, root); len(report.Findings) != 0 {
		t.Fatalf("report = %#v", report)
	}
	routes := appMapRoutes{SchemaVersion: 1, Routes: []AppMapRoute{{
		Route: "/",
		Source: RecordSource{
			Path:   "app/home.tsx",
			Digest: digestOfFile(t, root, "app/home.tsx"),
		},
	}}}
	content, _ := json.Marshal(routes)
	writeFixture(t, root, uiMapRoutesPath, string(content))
	report := checkOf(t, root)
	if len(report.Findings) != 1 || report.Findings[0].Code != findingRouteUnknown ||
		!strings.Contains(report.Findings[0].Message, "screen list names the route /list") {
		t.Fatalf("report = %#v", report)
	}
}

func TestCheckReportsAnInvalidRecordAndAnInvalidPlan(t *testing.T) {
	root := checkProject(t, jsonlOf(header(), screenEntry("b", "B"), screenEntry("a", "A")))
	writeFixture(t, root, appMapPlanFile, `{"schemaVersion": 1, "entries": [{"kind": "tab", "proposedBy": "agent"}]}`)
	report := checkOf(t, root)
	codes := findingCodes(report)
	slices.Sort(codes)
	if !slices.Equal(codes, []string{findingPlanInvalid, findingRecordInvalid}) {
		t.Fatalf("report = %#v", report)
	}
	if code, stdout, _ := runCommand(t, "ui", "map", "check", "--root", root); code != 1 ||
		!strings.Contains(stdout, appMapRecordFile+":3") {
		t.Fatalf("check = %d %s", code, stdout)
	}
	// An invalid ui.apps declaration stops the check.
	writeFixture(t, root, "stele.config.json", `{"ui": {"apps": {"exclude": ["apps/missing"]}}}`)
	if code, _, stderr := runCommand(t, "ui", "map", "check", "--root", root); code != 2 ||
		!strings.Contains(stderr, "apps/missing") {
		t.Fatalf("config = %d %s", code, stderr)
	}
}

func TestCheckChecksTheRecordOfEachChange(t *testing.T) {
	root := checkProject(t, "")
	writeFixture(t, root, appMapRecordFile, consistentRecord(t, root))
	writeFixture(t, root, "openspec/changes/lists/specs/apps/shop/demo/spec.md", `## ADDED Requirements

### Requirement: Lists
Verification-ID: req.demo.cccccccccccc

#### Scenario: Lists scenario
Verification-ID: scn.demo.dddddddddddd

- **WHEN** x
- **THEN** y
`)
	writeFixture(t, root, "openspec/changes/lists/app-map/record.jsonl", jsonlOf(header(), recordScreen{
		Kind:  "screen",
		ID:    "n",
		Title: "N", Source: &RecordSource{Path: "app/n.tsx", Digest: someDigest},
	}))
	report := checkOf(t, root)
	if len(report.Checked) != 2 || report.Checked[1] != "openspec/changes/lists/app-map/record.jsonl" ||
		len(findingCodes(report)) != 1 || findingCodes(report)[0] != findingSourceStale {
		t.Fatalf("report = %#v", report)
	}
}

func TestCheckFailsWhenTheProjectCannotBeComposed(t *testing.T) {
	root := checkProject(t, "")
	files := failingFiles{repoFiles: diskFiles{}, suffix: "stele.config.json", reads: new(int)}
	if _, err := checkAppMap(root, files, nil); err == nil {
		t.Fatal("an unreadable configuration was ignored")
	}
	if code, _, stderr := runCommand(t, "ui", "map", "check", "--root", filepath.Join(root, "nowhere")); code == 1 ||
		stderr == "" && code != 0 {
		t.Fatalf("code = %d %s", code, stderr)
	}
}

// @verifies scn.appmap.06c3b87f6ecd.unit
func TestCheckReportsASpecifiedScreenTheRecordLacks(t *testing.T) {
	root := copyAppMapFixture(t)
	if report := checkOf(t, root); len(report.Findings) != 0 {
		t.Fatalf("the committed fixture is not consistent: %#v", report.Findings)
	}
	// The record drops the admin zones screen and its edges, while a UI scope of the current specifications
	// still presents it through its screen key.
	record := readTestFile(t, root, appMapRecordFile)
	kept := make([]string, 0)
	for line := range strings.SplitSeq(record, "\n") {
		if !strings.Contains(line, `"admin-zones"`) {
			kept = append(kept, line)
		}
	}
	writeFixture(t, root, appMapRecordFile, strings.Join(kept, "\n"))
	report := checkOf(t, root)
	if len(report.Findings) != 1 || report.Findings[0].Code != findingScreenUnrecorded ||
		!strings.Contains(report.Findings[0].Message, "screen admin-zones in UI scope ui.opsadminzones.") {
		t.Fatalf("report = %#v", report)
	}
	if code, stdout, _ := runCommand(t, "ui", "map", "check", "--root", root); code != 1 ||
		!strings.Contains(stdout, findingScreenUnrecorded) {
		t.Fatalf("check = %d %s", code, stdout)
	}
}

func TestCheckOrdersFindingsOfOneLineByCodeAndReportsUnreadableFiles(t *testing.T) {
	root := checkProject(t, "")
	writeFixture(t, root, appMapRecordFile, consistentRecord(t, root))
	writeFixture(t, root, "app/home.tsx", "export const home = 2;\n")
	routes := appMapRoutes{SchemaVersion: 1, Routes: []AppMapRoute{{
		Route: "/other",
		Source: RecordSource{
			Path:   "app/home.tsx",
			Digest: someDigest,
		},
	}}}
	content, _ := json.Marshal(routes)
	writeFixture(t, root, uiMapRoutesPath, string(content))
	report := checkOf(t, root)
	codes := findingCodes(report)
	// The screen "home" has a changed source file and an unknown route on one line: the code orders them.
	if len(codes) < 2 || codes[0] != findingRouteUnknown || codes[1] != findingSourceStale {
		t.Fatalf("report = %#v", report)
	}
	if message := fileDigestProblem(root, failingFiles{repoFiles: diskFiles{}, suffix: "home.tsx", reads: new(int)},
		"app/home.tsx", someDigest); !strings.Contains(message, "cannot be read") {
		t.Fatalf("message = %q", message)
	}
	if message := replayFileProblem(root, recordFlow{ID: "walk", Replay: &RecordReplay{
		File:   "../x",
		Digest: someDigest,
	}}); !strings.Contains(
		message, "is unsafe") {
		t.Fatalf("message = %q", message)
	}
}

// writeSourceFor writes a source file and returns the record entry of a screen
// that names it.
func writeSourceFor(t *testing.T, root, id, path string) recordScreen {
	t.Helper()
	writeFixture(t, root, path, "export const "+id+" = 1;\n")
	screen := screenEntry(id, strings.ToUpper(id))
	screen.Source = &RecordSource{Path: path, Digest: digestOfFile(t, root, path)}
	return screen
}

// @verifies scn.appmap.d6a58db61a5c.unit
func TestCheckReportsASourceFileOutsideThePathsOfItsTarget(t *testing.T) {
	root := targetProject(t)
	writeFixture(t, root, appMapRecordDir+"/record.a.jsonl",
		jsonlOf(targetHeaderOf("a", "1"), writeSourceFor(t, root, "k", "mobile/k.tsx")))
	writeFixture(t, root, appMapRecordDir+"/record.b.jsonl",
		jsonlOf(targetHeaderOf("b", "1"), writeSourceFor(t, root, "m", "shared/m.tsx")))
	report := checkOf(t, root)
	if len(report.Findings) != 1 {
		t.Fatalf("findings = %#v", report.Findings)
	}
	finding := report.Findings[0]
	if finding.Code != findingSourceOutside || finding.Target != appMapRecordDir+"/record.a.jsonl:2 (target a)" ||
		finding.Message != "screen k: the source file mobile/k.tsx is outside the paths of the target a "+
			"(web/**, shared/**)" {
		t.Fatalf("finding = %#v", finding)
	}
	if !slices.Equal(report.Checked, []string{
		appMapRecordDir + "/record.a.jsonl",
		appMapRecordDir + "/record.b.jsonl",
	}) {
		t.Fatalf("checked = %v", report.Checked)
	}
	if code, stdout, _ := runCommand(t, "ui", "map", "check", "--root", root); code != 1 ||
		!strings.Contains(stdout, findingSourceOutside) {
		t.Fatalf("check = %d\n%s", code, stdout)
	}
}

// @verifies scn.appmap.6ab3264f13a9.unit
func TestCheckReportsAScreenSpecifiedForATargetAndMissingFromItsRecord(t *testing.T) {
	scopeA := targetScope("ui.rider.0a1b2c3d4e5f", "flow", "a")
	scopeB := targetScope("ui.rider.1b2c3d4e5f6a", "flow", "b")
	untargeted := targetScope("ui.rider.2c3d4e5f6a7b", "flow", "")
	untargeted.Links = UiLinks{}
	loaded := appMapLoaded{
		scopes: []appMapScope{
			specsOf(targetState(scopeA, targetMemberOf("k", "k", 1), targetMemberOf("k2", "k", 2)),
				targetState(scopeB, targetMemberOf("n", "n", 1)),
				targetState(untargeted, targetMemberOf("u", "u", 1), targetMemberOf("u2", "", 2))),
			stubProject(mapChange("later"), stagePlanned, nil),
		},
		input: appMapInput{
			identified: targetApps(t, "a", "b"),
			targetRecords: map[string]recordLoad{
				"a": {path: "record.a.jsonl", state: recordRecorded, record: targetRecordOf(t, "a", screenEntry("u",
					"U")).record},
				"b": {
					path: "record.b.jsonl", state: recordRecorded,
					record: targetRecordOf(t, "b", screenEntry("k", "K"), screenEntry("n", "N"), screenEntry("u",
						"U")).record,
				},
			},
		},
	}
	findings := unrecordedFindings(loaded, nil)
	if len(findings) != 1 || findings[0].Code != findingScreenUnrecorded || findings[0].Target != "record.a.jsonl" ||
		!strings.Contains(findings[0].Message, "screen k in UI scope "+scopeA.ID+" for the target a") {
		t.Fatalf("findings = %#v", findings)
	}
	// The selection leaves out the records of the targets it does not name.
	if got := unrecordedFindings(loaded, targetSelection{"b"}); len(got) != 0 {
		t.Fatalf("findings for b = %#v", got)
	}
	if got := unrecordedFindings(loaded, targetSelection{"a"}); len(got) != 1 {
		t.Fatalf("findings for a = %#v", got)
	}
	// A scope of no target is specified for every target and is reported once for each record that lacks it, and a
	// scope for a target that the app does not have is specified for every target of the app.
	loaded.scopes[0].model.scopes[untargeted.ID].scope.Links = UiLinks{Requirements: []string{riderBehavior.id}}
	loaded.input.targetRecords["b"] = recordLoad{
		path: "record.b.jsonl", state: recordRecorded,
		record: targetRecordOf(t, "b").record,
	}
	if got := unrecordedFindings(loaded, nil); len(got) != 3 || !strings.Contains(got[2].Message, "screen u") {
		t.Fatalf("findings = %#v", got)
	}
	// An app without targets keeps the check against the project's record, and a scope without a link has no app.
	untargetedApps, err := identifyApps(appMapAppsInput{
		specs:   []string{"apps/rider/book"},
		readmes: map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded.input.identified = untargetedApps
	loaded.input.record = recordLoad{path: appMapRecordFile, state: recordRecorded, record: targetRecordOf(t,
		"").record}
	if got := unrecordedFindings(loaded, nil); len(got) == 0 || got[0].Target != appMapRecordFile {
		t.Fatalf("untargeted findings = %#v", got)
	}
}

// @verifies scn.appmap.4dd36f843ee3.unit
func TestCheckReportsARecordThatIsNotSplitByTarget(t *testing.T) {
	root := targetProject(t)
	writeFixture(t, root, appMapRecordFile, jsonlOf(header(), screenEntry("k", "K"),
		recordEntry{Kind: "entry", App: "first", Screen: "k"}, recordEntry{Kind: "entry", App: "second", Screen: "k"}))
	writeFixture(t, root, appMapRecordDir+"/record.d.jsonl", jsonlOf(targetHeaderOf("d", "1"), screenEntry("k", "K")))
	writeFixture(t, root, appMapRecordDir+"/record.a.jsonl", jsonlOf(targetHeaderOf("a", "1"), screenEntry("k", "K"),
		recordEntry{Kind: "entry", App: "first", Screen: "k"}, recordEntry{Kind: "entry", App: "nobody", Screen: "k"},
		recordEntry{Kind: "entry", App: "second", Screen: "k"}))
	report := checkOf(t, root)
	got := make([]string, 0)
	for _, finding := range report.Findings {
		got = append(got, finding.Code+" "+finding.Target+" "+finding.Message)
	}
	slices.Sort(got)
	for _, want := range []string{
		"record.d.jsonl is the record of the target d, which no app has",
		"record.a.jsonl:4 (target a) the entry names app nobody, which is no app of the project",
		"record.a.jsonl:5 (target a) the entry names app second, which has no target a",
		"record.jsonl:3 the entry names app first, which has targets, so a record of each target holds it",
	} {
		if !strings.Contains(strings.Join(got, "\n"), want) {
			t.Fatalf("findings lack %q: %q", want, got)
		}
	}
	if len(got) != 4 {
		t.Fatalf("findings = %q", got)
	}
	// A screen of the project's record that the map places in an app with targets is reported with its app.
	loaded := appMapLoaded{
		appMap: ProjectAppMapV1{Screens: []AppMapScreen{{Key: "k", App: "first"}, {Key: "own", App: "second"}}},
		input:  appMapInput{identified: targetApps(t, "a", "b")},
	}
	loaded.input.identified.apps[1].id = "first"
	loaded.input.identified.apps[0].id = "second"
	findings := screenFindings("", nil, checkedRecord{}, screenEntry("k", "K"), "record.jsonl:2", nil, loaded)
	if len(findings) != 1 || findings[0].Code != findingTargetMissing ||
		!strings.Contains(findings[0].Message, "screen k belongs to app first, which has targets") {
		t.Fatalf("findings = %#v", findings)
	}
	if got := screenFindings("", nil, checkedRecord{}, screenEntry("own", "Own"), "record.jsonl:3", nil,
		loaded); len(got) != 0 {
		t.Fatalf("a screen of an app without targets = %#v", got)
	}
	if got := screenFindings("", nil, checkedRecord{}, screenEntry("elsewhere", "E"), "record.jsonl:4", nil,
		loaded); len(got) != 0 {
		t.Fatalf("a screen of no app = %#v", got)
	}
}

func TestCheckSelectsTheRecordsOfTheTargetsItIsGiven(t *testing.T) {
	root := targetProject(t)
	writeFixture(t, root, appMapRecordDir+"/record.a.jsonl", jsonlOf(targetHeaderOf("a", "1"), screenEntry("k", "K")))
	stale := writeSourceFor(t, root, "m", "mobile/m.tsx")
	writeFixture(t, root, appMapRecordDir+"/record.b.jsonl", jsonlOf(targetHeaderOf("b", "1"), stale))
	writeFixture(t, root, "mobile/m.tsx", "changed\n")
	// The record of b has a stale source file; selecting a leaves it out.
	if report, err := checkAppMap(root, diskFiles{}, targetSelection{"a"}); err != nil || len(report.Findings) != 0 ||
		!slices.Equal(report.Checked, []string{appMapRecordDir + "/record.a.jsonl"}) {
		t.Fatalf("a = %#v %v", report, err)
	}
	if code, stdout, _ := runCommand(t, "ui", "map", "check", "--target", "a", "--root", root); code != 0 ||
		!strings.Contains(stdout, "consistent") {
		t.Fatalf("a = %d %s", code, stdout)
	}
	if code, stdout, _ := runCommand(t, "ui", "map", "check", "--target", "b", "--root", root); code != 1 ||
		!strings.Contains(stdout, findingSourceStale) {
		t.Fatalf("b = %d %s", code, stdout)
	}
	// A target the configuration does not name, and any target in a project without targets, stop before anything.
	if code, _, stderr := runCommand(t, "ui", "map", "check", "--target", "z", "--root", root); code != 2 ||
		!strings.Contains(stderr, `unknown target "z"`) {
		t.Fatalf("z = %d %s", code, stderr)
	}
	plain := checkProject(t, "")
	if code, _, stderr := runCommand(t, "ui", "map", "check", "--target", "a", "--root", plain); code != 2 ||
		!strings.Contains(stderr, "--target needs targets in stele.config.json") {
		t.Fatalf("a project without targets = %d %s", code, stderr)
	}
	// The record of a project that lists records of its own is unaffected.
	if report, err := checkAppMap(root, diskFiles{}, nil); err != nil || len(report.Findings) != 1 {
		t.Fatalf("all = %#v %v", report, err)
	}
}

func TestCheckChecksTheTargetRecordsOfEachChange(t *testing.T) {
	root := targetProject(t)
	writeFixture(t, root, "openspec/changes/later/proposal.md", "# Later\n")
	writeFixture(t, root, "openspec/changes/later/specs/apps/first/one/spec.md", `<!-- stele: spec v1; targets: a, b -->
## ADDED Requirements

### Requirement: Do later
Verification-ID: req.later.cccccccccccc

The app SHALL do later.

#### Scenario: Do later once
Verification-ID: scn.later.dddddddddddd

- **WHEN** a thing happens
- **THEN** another thing happens
`)
	record := "openspec/changes/later/app-map/record.a.jsonl"
	writeFixture(t, root, record, jsonlOf(targetHeaderOf("b", "1")))
	writeFixture(t, root, "openspec/changes/later/app-map/record.b.jsonl", jsonlOf(targetHeaderOf("b", "1"),
		screenEntry("k", "K")))
	report := checkOf(t, root)
	if len(report.Findings) != 1 || report.Findings[0].Code != findingRecordInvalid ||
		report.Findings[0].Target != record+":1 (target a)" ||
		!slices.Equal(report.Checked, []string{
			"openspec/changes/later/app-map/record.a.jsonl",
			"openspec/changes/later/app-map/record.b.jsonl",
		}) {
		t.Fatalf("report = %#v", report)
	}
}
