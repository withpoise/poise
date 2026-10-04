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
	report, err := checkAppMap(root, diskFiles{})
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
	if _, err := checkAppMap(root, files); err == nil {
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
