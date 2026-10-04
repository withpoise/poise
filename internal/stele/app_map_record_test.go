package stele

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var someDigest = "sha256:" + strings.Repeat("a", 64)

// jsonlOf is the canonical text of entries, one per line.
func jsonlOf(entries ...any) string {
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		content, _ := json.Marshal(entry)
		lines = append(lines, string(content))
	}
	return strings.Join(lines, "\n") + "\n"
}

func header() recordHeader {
	return recordHeader{Kind: "header", SchemaVersion: 1, Revision: "4f2a9c1", Explorer: "explorer 1.0"}
}

func screenEntry(id, title string) recordScreen {
	return recordScreen{Kind: "screen", ID: id, Title: title}
}

func edgeEntry(from, to, kind, label string) recordEdge {
	return recordEdge{Kind: "edge", From: from, To: to, Action: RecordAction{Kind: kind, Label: label}}
}

func flowEntry(id, category string, steps ...RecordStep) recordFlow {
	return recordFlow{Kind: "flow", ID: id, Title: strings.ToUpper(id[:1]) + id[1:], Category: category, Steps: steps}
}

// sampleRecord is a canonical record of three screens: one with a route and
// a source file, a sheet state, two edges, a flow with a category, and an
// entry.
func sampleRecord() string {
	home := screenEntry("home", "Home")
	home.Route, home.Source = "/", &RecordSource{Path: "app/home.tsx", Digest: someDigest}
	return jsonlOf(header(), screenEntry("detail", "Detail"), home, screenEntry("list", "List"),
		recordState{Kind: "state", Screen: "list", Key: "filter", Title: "Filter sheet", Presentation: "sheet"},
		edgeEntry("home", "list", "tap", "tap List"), edgeEntry("list", "detail", "swipe", ""),
		flowEntry("browse", "booking", RecordStep{Screen: "home"}, RecordStep{Screen: "list", State: "filter"},
			RecordStep{Screen: "detail"}),
		recordEntry{Kind: "entry", App: "shop", Screen: "home"},
		recordCapture{Kind: "capture", Screen: "home", Revision: "4f2a9c1", Variant: "light", Image: RecordImage{
			Ref: "artifacts/ui/records/home.png", Digest: someDigest, MediaType: "image/png", Bytes: 10, Width: 2,
			Height: 3,
		}})
}

// @verifies scn.appmap.9f14bf1b2629.unit
func TestAppMapRecordIsReadWithItsScreensStatesEdgesFlowsAndEntries(t *testing.T) {
	record, problems := parseAppMapRecord([]byte(sampleRecord()))
	if len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	if len(record.screens) != 3 || len(record.states) != 1 || len(record.edges) != 2 || len(record.flows) != 1 ||
		len(record.entries) != 1 || len(record.captures) != 1 || record.header.Revision != "4f2a9c1" {
		t.Fatalf("record = %#v", record)
	}
	// The map lists the screen's route and source file, its sheet, the edges with their actions, the flow with its
	// category, and the entry, and states the record's revision and explorer.
	scope := stubScope("ui.shop.0a1b2c3d4e5f", "flow", "Browse", []stubBehavior{specBehavior("apps/shop/browse",
		"Browse")},
		"light")
	inventory := stubInventory(scope, stubMember("a", "checkpoint", 1, "home", "light"),
		stubMember("b", "checkpoint", 2, "list", "light"), stubMember("c", "checkpoint", 3, "detail", "light"))
	specs := stubProject(mapSpecs, "", []stubBehavior{specBehavior("apps/shop/browse", "Browse")},
		stubState(scope, inventory, inventory, "approved"))
	appMap := composeAppMap(appMapInput{
		project: ProjectIdentity{Name: "shop"}, scopes: []appMapScope{specs},
		identified: appsOf(t, []string{"apps/shop/browse"}),
		record:     recordLoad{state: recordRecorded, record: record},
	})
	home := screenOf(t, appMap, "home")
	if !home.Recorded || home.Route != "/" || home.Source == nil || home.Source.Path != "app/home.tsx" ||
		len(home.RecordedCaptures) != 1 || home.RecordedCaptures[0].Revision != "4f2a9c1" {
		t.Fatalf("home = %#v", home)
	}
	list := screenOf(t, appMap, "list")
	if len(list.States) != 1 || list.States[0] != (AppMapState{
		Key: "filter", Title: "Filter sheet",
		Presentation: "sheet",
	}) ||
		list.Source != nil {
		t.Fatalf("list = %#v", list)
	}
	if len(appMap.Edges) != 2 || appMap.Edges[0].Action != (AppMapAction{Kind: "tap", Label: "tap List"}) {
		t.Fatalf("edges = %#v", appMap.Edges)
	}
	if got := appMap.Record; got.State != recordRecorded || got.Revision != "4f2a9c1" ||
		got.Explorer != "explorer 1.0" ||
		got.Screens != 3 || got.States != 1 || got.Edges != 2 || got.Flows != 1 || got.Entries != 1 ||
		got.Captures != 1 {
		t.Fatalf("record state = %#v", got)
	}
	var recorded AppMapFlow
	for _, flow := range appMap.Flows {
		if flow.Origin == flowOriginRecord {
			recorded = flow
		}
	}
	if recorded.Category != "booking" || recorded.StepCount != 3 || recorded.Steps[1].State != "filter" ||
		recorded.Journey != journeyRecorded {
		t.Fatalf("recorded flow = %#v", recorded)
	}
	if skeleton := appMap.Skeletons[0]; len(skeleton.Entries) != 1 ||
		skeleton.Entries[0] != (AppMapEntry{
			Screen: "home",
			Source: entryRecorded,
		}) {
		t.Fatalf("skeleton = %#v", skeleton)
	}
}

// @verifies scn.appmap.8206913b196f.unit
func TestAppMapRecordReportsEveryProblemWithItsLine(t *testing.T) {
	text := jsonlOf(header(), screenEntry("b", "B"), screenEntry("a", "A"),
		edgeEntry("a", "zzz", "tap", ""),
		flowEntry("f", "", RecordStep{Screen: "a", State: "missing"}))
	_, problems := parseAppMapRecord([]byte(text))
	found := recordProblemsText(problems)
	for _, want := range []string{
		"line 3: the entry is out of canonical order",
		"line 4: the edge goes to screen zzz, which no screen entry defines",
		"line 5: flow f step 1 names state missing, which screen a does not have",
	} {
		if !strings.Contains(found, want) {
			t.Fatalf("problems lack %q: %s", want, found)
		}
	}
	// An invalid record composes no map content.
	load := loadFromText(t, text)
	if load.state != recordInvalid || load.usable() != nil {
		t.Fatalf("load = %#v", load)
	}
	state := appMapRecordState(load)
	if state.State != recordInvalid || !strings.HasPrefix(state.Problem, "line 3:") || state.Screens != 0 {
		t.Fatalf("state = %#v", state)
	}
}

// loadFromText loads a record of a project directory holding the text.
func loadFromText(t *testing.T, text string) recordLoad {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, appMapRecordFile, text)
	return loadAppMapRecord(diskFiles{}, root, appMapRecordFile)
}

func TestAppMapRecordParsingRejectsEveryMalformedLine(t *testing.T) {
	good := jsonlOf(header(), screenEntry("a", "A"))
	for name, test := range map[string]struct {
		text, want string
	}{
		"an empty file":           {"", "line 1: the record has no header entry"},
		"no line feed at the end": {strings.TrimSuffix(good, "\n"), "does not end with a line feed"},
		"not JSON":                {"nonsense\n", "not a JSON object with a kind"},
		"an unknown kind":         {`{"kind":"widget"}` + "\n", `unknown entry kind "widget"`},
		"an unknown field": {
			good + `{"kind":"screen","id":"b","title":"B","note":"x"}` + "\n",
			"a screen entry is invalid",
		},
		"a blank line":         {good + "\n", "not a JSON object with a kind"},
		"spaces inside a line": {strings.Replace(good, `"id":"a"`, `"id": "a"`, 1), "not in canonical form"},
		"no header first": {
			jsonlOf(screenEntry("a", "A"), header()),
			"the header entry is not the first line",
		},
		"two headers": {good + jsonlOf(header()), "more than one header entry"},
		"an unsupported version": {
			strings.Replace(good, `"schemaVersion":1`, `"schemaVersion":2`, 1),
			"schemaVersion 2 is not supported",
		},
		"a header without a name": {
			strings.Replace(good, `"explorer":"explorer 1.0"`, `"explorer":""`, 1),
			"the header must name the revision and the explorer",
		},
		"a duplicate identity": {
			jsonlOf(header(), screenEntry("a", "A"), screenEntry("a", "A again")),
			"repeats an identity",
		},
		"a bad screen id":        {jsonlOf(header(), screenEntry("A_B", "A")), `screen id "A_B"`},
		"a screen without title": {jsonlOf(header(), screenEntry("a", " ")), "screen a has no title"},
		"an absolute source path": {jsonlOf(header(), recordScreen{
			Kind: "screen", ID: "a", Title: "A",
			Source: &RecordSource{Path: "/etc/x", Digest: someDigest},
		}), "source: the path is not workspace-relative"},
		"an escaping source path": {jsonlOf(header(), recordScreen{
			Kind: "screen", ID: "a", Title: "A",
			Source: &RecordSource{Path: "../x", Digest: someDigest},
		}), "source: the path climbs out"},
		"a bad source digest": {jsonlOf(header(), recordScreen{
			Kind: "screen", ID: "a", Title: "A",
			Source: &RecordSource{Path: "x", Digest: "sha256:1"},
		}), "source digest must be"},
		"a state without a screen": {jsonlOf(header(), recordState{
			Kind: "state", Screen: "x", Key: "s", Title: "S",
			Presentation: "modal",
		}), "belongs to screen x"},
		"a bad state key": {jsonlOf(header(), screenEntry("a", "A"), recordState{
			Kind:   "state",
			Screen: "a", Key: "S 1", Title: "S", Presentation: "modal",
		}), `state key "S 1"`},
		"a state without a title": {jsonlOf(header(), screenEntry("a", "A"), recordState{
			Kind:   "state",
			Screen: "a", Key: "s", Presentation: "modal",
		}), "state s has no title"},
		"a bad presentation": {jsonlOf(header(), screenEntry("a", "A"), recordState{
			Kind:   "state",
			Screen: "a", Key: "s", Title: "S", Presentation: "page",
		}), `presentation "page"`},
		"a bad action": {
			jsonlOf(header(), screenEntry("a", "A"), edgeEntry("a", "a", "poke", "")),
			`action kind "poke"`,
		},
		"both a target and an exit": {jsonlOf(header(), screenEntry("a", "A"), recordEdge{
			Kind: "edge", From: "a",
			To: "a", Exit: "x", Action: RecordAction{Kind: "tap"},
		}), "either a target screen"},
		"neither a target nor an exit": {jsonlOf(header(), screenEntry("a", "A"), recordEdge{
			Kind: "edge", From: "a",
			Action: RecordAction{Kind: "tap"},
		}), "either a target screen"},
		"an edge from nowhere": {jsonlOf(header(), screenEntry("a", "A"), recordEdge{
			Kind: "edge", From: "x",
			To: "a", Action: RecordAction{Kind: "tap"},
		}), "starts at screen x"},
		"an edge from a missing state": {jsonlOf(header(), screenEntry("a", "A"), recordEdge{
			Kind: "edge", From: "a",
			To: "a", State: "s", Action: RecordAction{Kind: "tap"},
		}), "starts in state s"},
		"a flow without steps": {jsonlOf(header(), flowEntry("f", "")), "needs a title and at least one step"},
		"a bad flow id": {jsonlOf(header(), screenEntry("a", "A"), flowEntry("F 1", "",
			RecordStep{Screen: "a"})), `flow id "F 1"`},
		"a bad category": {jsonlOf(header(), screenEntry("a", "A"), flowEntry("f", "Cat egory",
			RecordStep{Screen: "a"})), "category"},
		"a flow step on nothing": {
			jsonlOf(header(), flowEntry("f", "", RecordStep{Screen: "x"})),
			"names screen x",
		},
		"an unsafe flow file": {jsonlOf(header(), screenEntry("a", "A"), recordFlow{
			Kind: "flow", ID: "f",
			Title: "F", Steps: []RecordStep{{Screen: "a"}}, Replay: &RecordReplay{
				File:   "/x.yaml",
				Digest: someDigest,
			},
		}), "replay file"},
		"a bad flow file digest": {
			jsonlOf(header(), screenEntry("a", "A"), recordFlow{
				Kind: "flow", ID: "f",
				Title: "F", Steps: []RecordStep{{Screen: "a"}}, Replay: &RecordReplay{File: "x.yaml", Digest: "x"},
			}),
			"replay digest",
		},
		"a bad entry app": {jsonlOf(header(), screenEntry("a", "A"), recordEntry{
			Kind: "entry",
			App:  "Shop", Screen: "a",
		}), `app "Shop"`},
		"an entry screen missing": {
			jsonlOf(header(), recordEntry{Kind: "entry", App: "shop", Screen: "a"}),
			"names screen a",
		},
	} {
		_, problems := parseAppMapRecord([]byte(test.text))
		if found := recordProblemsText(problems); !strings.Contains(found, test.want) {
			t.Fatalf("%s: %q does not contain %q", name, found, test.want)
		}
	}
}

func TestAppMapRecordCapturesAreChecked(t *testing.T) {
	image := RecordImage{Ref: "artifacts/ui/x.png", Digest: someDigest, MediaType: "image/png", Bytes: 1}
	base := []any{
		header(), screenEntry("a", "A"),
		recordState{Kind: "state", Screen: "a", Key: "s", Title: "S", Presentation: "modal"},
		flowEntry("f", "", RecordStep{Screen: "a"}),
	}
	capture := func(mutate func(*recordCapture)) string {
		entry := recordCapture{Kind: "capture", Screen: "a", Revision: "r1", Variant: "light", Image: image}
		mutate(&entry)
		return jsonlOf(append(append([]any{}, base...), entry)...)
	}
	for name, test := range map[string]struct {
		mutate func(*recordCapture)
		want   string
	}{
		"a good capture":          {func(*recordCapture) {}, ""},
		"a state and a flow step": {func(c *recordCapture) { c.State, c.Flow, c.Step = "s", "f", 1 }, ""},
		"no revision":             {func(c *recordCapture) { c.Revision = "" }, "names its revision and a variant"},
		"a bad variant":           {func(c *recordCapture) { c.Variant = "Light" }, "names its revision and a variant"},
		"an image outside":        {func(c *recordCapture) { c.Image.Ref = "images/x.png" }, "under artifacts/ui/"},
		"an escaping image": {
			func(c *recordCapture) { c.Image.Ref = "artifacts/ui/../../x.png" },
			"under artifacts/ui/",
		},
		"no image size": {
			func(c *recordCapture) { c.Image.Bytes = 0 },
			"a sha256 digest, a media type, and a size",
		},
		"no media type": {
			func(c *recordCapture) { c.Image.MediaType = "" },
			"a sha256 digest, a media type, and a size",
		},
		"an unknown screen":      {func(c *recordCapture) { c.Screen = "x" }, "names screen x"},
		"an unknown state":       {func(c *recordCapture) { c.State = "t" }, "names state t"},
		"a step without a flow":  {func(c *recordCapture) { c.Step = 1 }, "only together with its flow"},
		"an unknown flow":        {func(c *recordCapture) { c.Flow, c.Step = "g", 1 }, "names step 1 of flow g"},
		"a step beyond the flow": {func(c *recordCapture) { c.Flow, c.Step = "f", 2 }, "names step 2 of flow f"},
		"a flow without a step":  {func(c *recordCapture) { c.Flow = "f" }, "names step 0 of flow f"},
	} {
		_, problems := parseAppMapRecord([]byte(capture(test.mutate)))
		found := recordProblemsText(problems)
		if (test.want == "") != (found == "") || !strings.Contains(found, test.want) {
			t.Fatalf("%s: %q does not contain %q", name, found, test.want)
		}
	}
}

// @verifies scn.appmap.ac538b12a9fd.unit
func TestAppMapRecordNormalizationIsIdempotent(t *testing.T) {
	root := t.TempDir()
	canonical := jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"), edgeEntry("a", "b", "tap", "Go"))
	// The same entries in another order and form.
	scrambled := strings.Join([]string{
		`{"kind": "edge", "from": "a", "to": "b", "action": {"kind": "tap", "label": "Go"}}`,
		`{"kind":"screen","id":"b","title":"B"}`,
		`{"kind":"header","schemaVersion":1,"revision":"4f2a9c1","explorer":"explorer 1.0"}`,
		`{"kind":"screen","id":"a","title":"A"}`,
	}, "\n")
	writeFixture(t, root, appMapRecordFile, scrambled)
	changed, problems, err := normalizeAppMapRecord(root, appMapRecordFile)
	if err != nil || len(problems) != 0 || changed != 4 {
		t.Fatalf("first run = %d %v %v", changed, problems, err)
	}
	content, _ := os.ReadFile(filepath.Join(root, appMapRecordFile))
	if string(content) != canonical {
		t.Fatalf("normalized = %q", content)
	}
	changed, problems, err = normalizeAppMapRecord(root, appMapRecordFile)
	again, _ := os.ReadFile(filepath.Join(root, appMapRecordFile))
	if err != nil || len(problems) != 0 || changed != 0 || string(again) != canonical {
		t.Fatalf("second run = %d %v %v", changed, problems, err)
	}
	// A record with a problem normalizing cannot repair is left alone.
	broken := canonical + `{"kind":"edge","from":"a","to":"nowhere","action":{"kind":"tap"}}` + "\n"
	writeFixture(t, root, appMapRecordFile, broken)
	changed, problems, err = normalizeAppMapRecord(root, appMapRecordFile)
	left, _ := os.ReadFile(filepath.Join(root, appMapRecordFile))
	if err != nil || changed != 0 || len(problems) != 1 || string(left) != broken {
		t.Fatalf("broken run = %d %v %v", changed, problems, err)
	}
	if _, _, err := normalizeAppMapRecord(root, "openspec/missing.jsonl"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing record = %v", err)
	}
}

func TestAppMapRecordLoadingDistinguishesAbsentUnreadableAndInvalid(t *testing.T) {
	root := t.TempDir()
	if load := loadAppMapRecord(diskFiles{}, root, appMapRecordFile); load.state != recordAbsent ||
		load.usable() != nil {
		t.Fatalf("absent = %#v", load)
	}
	writeFixture(t, root, appMapRecordFile, sampleRecord())
	if load := loadAppMapRecord(diskFiles{}, root, appMapRecordFile); load.state != recordRecorded ||
		load.usable() == nil {
		t.Fatalf("recorded = %#v", load)
	}
	unreadable := failingFiles{repoFiles: diskFiles{}, suffix: "record.jsonl", reads: new(int)}
	if load := loadAppMapRecord(unreadable, root, appMapRecordFile); load.state != recordInvalid ||
		!strings.Contains(load.problems[0].Message, "cannot be read") {
		t.Fatalf("unreadable = %#v", load)
	}
	if state := appMapRecordState(recordLoad{}); state.State != recordAbsent {
		t.Fatalf("state = %#v", state)
	}
	if recordPathProblem("a/b.tsx") != "" || recordPathProblem("a//b") == "" || recordPathProblem("") == "" ||
		recordPathProblem("https://x/y") == "" || recordPathProblem("a\\b") == "" {
		t.Fatal("record paths")
	}
}
