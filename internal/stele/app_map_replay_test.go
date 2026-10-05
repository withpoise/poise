package stele

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// replayProject is a git project with the replayable flow `walk` of three steps and a flow runner configuration.
func replayProject(t *testing.T) string {
	t.Helper()
	root := checkProject(t, "")
	record := jsonlOf(header(), recordScreen{Kind: "screen", ID: "a", Title: "A"}, screenEntry("b", "B"),
		screenEntry("c", "C"),
		edgeEntry("a", "b", "tap", ""), edgeEntry("b", "c", "tap", ""), flowEntry("quiet", "", RecordStep{Screen: "a"}),
		recordFlow{
			Kind: "flow", ID: "walk", Title: "Walk", Steps: []RecordStep{
				{Screen: "a"},
				{Screen: "b"},
				{Screen: "c"},
			},
			Replay: &RecordReplay{File: "flows/walk.yaml", Digest: digestOfFile(t, root, "flows/walk.yaml")},
		})
	writeFixture(t, root, appMapRecordFile, record)
	writeFixture(t, root, "stele.config.json", `{"ui": {"replay": {"command": ["flow-runner"]}}}`)
	fixtureGit(t, root, "init", "--quiet")
	fixtureGit(t, root, "add", "--all")
	fixtureGit(t, root, "commit", "--quiet", "--message", "fixture")
	return root
}

// runnerStub replaces the process runner with a flow runner that observes the given screens, or exits with the code.
func runnerStub(t *testing.T, root string, exit int, observed ...string) *int {
	t.Helper()
	original := startUIAdapter
	t.Cleanup(func() { startUIAdapter = original })
	calls := new(int)
	startUIAdapter = func(process uiProcess) (int, error) {
		*calls++
		content, err := os.ReadFile(filepath.Join(process.root, process.request))
		if err != nil {
			t.Error(err)
			return 1, nil
		}
		var request UiAdapterRequestV1
		if err := json.Unmarshal(content, &request); err != nil || request.Operation != "replay" ||
			request.Flow == nil ||
			request.Flow.File != "flows/walk.yaml" || len(request.Flow.Steps) != 3 {
			t.Errorf("request = %s %v", content, err)
		}
		if exit == uiUnavailableExit || len(observed) == 0 {
			return exit, nil
		}
		steps := make([]uiReplayStep, 0, len(observed))
		for _, screen := range observed {
			steps = append(steps, uiReplayStep{Screen: screen})
		}
		result, _ := json.Marshal(uiReplayResult{SchemaVersion: 1, Steps: steps})
		writeFixture(t, process.root, request.Result, string(result))
		return exit, nil
	}
	return calls
}

func storedReplay(t *testing.T, root string) AppMapReplayRecord {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, replayPath("walk", "")))
	if err != nil {
		t.Fatal(err)
	}
	var record AppMapReplayRecord
	if err := json.Unmarshal(content, &record); err != nil {
		t.Fatal(err)
	}
	return record
}

// @verifies scn.appmap.fe5deb26d884.unit
func TestReplayStoresAMatchedResultWithTheRevision(t *testing.T) {
	root := replayProject(t)
	runnerStub(t, root, 0, "a", "b", "c")
	before, _ := os.ReadFile(filepath.Join(root, appMapRecordFile))
	code, stdout, stderr := runCommand(t, "ui", "map", "replay", "--root", root)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "walk") || !strings.Contains(stdout, "matched") {
		t.Fatalf("replay = %d\n%s%s", code, stdout, stderr)
	}
	stored := storedReplay(t, root)
	revision := strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD"))
	if stored.Outcome != replayMatched || stored.Revision != revision || len(stored.Observed) != 3 ||
		stored.Flow != "walk" ||
		stored.Step != 0 {
		t.Fatalf("stored = %#v", stored)
	}
	if after, _ := os.ReadFile(filepath.Join(root, appMapRecordFile)); string(after) != string(before) {
		t.Fatal("the replay changed the record")
	}
	// The map lists the replay result on the flow.
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, flow := range appMap.Flows {
		if flow.ID == "walk" && (flow.Replay == nil || flow.Replay.Outcome != replayMatched ||
			flow.Replay.Revision != revision ||
			!flow.Replayable) || flow.ID == "quiet" && (flow.Replay != nil || flow.Replayable) {
			t.Fatalf("flow = %#v", flow)
		}
	}
	// --json prints the outcomes.
	if code, stdout, _ := runCommand(t, "ui", "map", "replay", "--json", "--flow", "walk", "--root", root); code != 0 ||
		!strings.Contains(stdout, `"outcome": "matched"`) {
		t.Fatalf("json = %d %s", code, stdout)
	}
}

// @verifies scn.appmap.98f9e3906fad.unit
func TestReplayReportsADriftedFlowAndLeavesTheRecordAlone(t *testing.T) {
	root := replayProject(t)
	runnerStub(t, root, 0, "a", "c", "c")
	before, _ := os.ReadFile(filepath.Join(root, appMapRecordFile))
	code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root)
	if code != 1 || !strings.Contains(stdout, "drift at step 2") {
		t.Fatalf("replay = %d\n%s", code, stdout)
	}
	if stored := storedReplay(t, root); stored.Outcome != replayDrift || stored.Step != 2 {
		t.Fatalf("stored = %#v", stored)
	}
	if after, _ := os.ReadFile(filepath.Join(root, appMapRecordFile)); string(after) != string(before) {
		t.Fatal("the replay changed the record")
	}
	// A runner that stops early or goes on drifts at the first extra or missing step.
	for observed, step := range map[string]int{"a b": 3, "a b c a": 4} {
		runnerStub(t, root, 0, strings.Fields(observed)...)
		if code, _, _ := runCommand(t, "ui", "map", "replay", "--root", root); code != 1 || storedReplay(t,
			root).Step != step {
			t.Fatalf("observed %q: step %d", observed, storedReplay(t, root).Step)
		}
	}
}

// @verifies scn.appmap.4ef041ee2b90.unit
func TestReplayKeepsThePreviousResultWhenTheRunnerIsUnavailable(t *testing.T) {
	root := replayProject(t)
	runnerStub(t, root, 0, "a", "b", "c")
	if code, _, _ := runCommand(t, "ui", "map", "replay", "--root", root); code != 0 {
		t.Fatal("the first replay did not match")
	}
	stored, _ := os.ReadFile(filepath.Join(root, replayPath("walk", "")))
	runnerStub(t, root, uiUnavailableExit)
	code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root)
	if code != 1 || !strings.Contains(stdout, "unavailable") || !strings.Contains(stdout, "exit code 3") {
		t.Fatalf("replay = %d\n%s", code, stdout)
	}
	if after, _ := os.ReadFile(filepath.Join(root, replayPath("walk", ""))); string(after) != string(stored) {
		t.Fatal("an unavailable runner replaced the stored result")
	}
	// The map keeps showing the earlier result.
	appMap, _ := ComposeAppMap(root, AppMapRequest{})
	for _, flow := range appMap.Flows {
		if flow.ID == "walk" && (flow.Replay == nil || flow.Replay.Outcome != replayMatched) {
			t.Fatalf("flow = %#v", flow)
		}
	}
}

func TestReplayRefusesAFlowWhoseFileChangedAndUnusableResults(t *testing.T) {
	root := replayProject(t)
	calls := runnerStub(t, root, 0, "a", "b", "c")
	writeFixture(t, root, "flows/walk.yaml", "steps: [other]\n")
	code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root)
	if code != 1 || !strings.Contains(stdout, "APP_MAP_FLOW_FILE_STALE") || *calls != 0 {
		t.Fatalf("stale = %d calls %d\n%s", code, *calls, stdout)
	}
	if err := os.Remove(filepath.Join(root, "flows/walk.yaml")); err != nil {
		t.Fatal(err)
	}
	if code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root); code != 1 || !strings.Contains(stdout,
		"is missing") {
		t.Fatalf("missing = %d %s", code, stdout)
	}
	writeFixture(t, root, "flows/walk.yaml", "steps: []\n")
	// A runner that writes nothing, or something invalid, is unavailable.
	image := func(ref, digest string, extra string) string {
		return `{"schemaVersion":1,"steps":[{"screen":"a","image":{"ref":"` + ref + `","digest":"` + digest +
			`","mediaType":"image/png","bytes":1` + extra + `}}]}`
	}
	dimensions := `,"width":1,"height":1`
	for name, result := range map[string]string{
		"nothing":        "",
		"not JSON":       "nonsense",
		"no steps":       `{"schemaVersion":1,"steps":[]}`,
		"a bad screen":   `{"schemaVersion":1,"steps":[{"screen":"A b"}]}`,
		"a bad state":    `{"schemaVersion":1,"steps":[{"screen":"a","state":"S 1"}]}`,
		"a foreign path": image("images/a.png", someDigest, dimensions),
		"a bad image":    image("artifacts/ui/a.png", "x", ""),
		"a missing file": image("artifacts/ui/a.png", someDigest, dimensions),
	} {
		original := startUIAdapter
		startUIAdapter = func(process uiProcess) (int, error) {
			content, _ := os.ReadFile(filepath.Join(process.root, process.request))
			var request UiAdapterRequestV1
			_ = json.Unmarshal(content, &request)
			if result != "" {
				writeFixture(t, process.root, request.Result, result)
			}
			return 0, nil
		}
		code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root)
		startUIAdapter = original
		if code != 1 || !strings.Contains(stdout, "unavailable") {
			t.Fatalf("%s = %d %s", name, code, stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(root, replayPath("walk", ""))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an unusable result was stored: %v", err)
	}
}

func TestReplayStoresTheCapturesOfAMatchedFlow(t *testing.T) {
	root := replayProject(t)
	image := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x02\x00\x00\x00\x03\x08\x06\x00\x00\x00")
	writeFixture(t, root, "artifacts/ui/map/a.png", string(image))
	original := startUIAdapter
	t.Cleanup(func() { startUIAdapter = original })
	startUIAdapter = func(process uiProcess) (int, error) {
		content, _ := os.ReadFile(filepath.Join(process.root, process.request))
		var request UiAdapterRequestV1
		_ = json.Unmarshal(content, &request)
		media := UiMediaRef{
			Ref: "artifacts/ui/map/a.png", Digest: contentDigest(image), MediaType: "image/png",
			Bytes: int64(len(image)), Width: 2, Height: 3,
		}
		result, _ := json.Marshal(uiReplayResult{SchemaVersion: 1, Steps: []uiReplayStep{
			{Screen: "a", Image: &media},
			{Screen: "b", State: "sheet"},
			{Screen: "c"},
		}})
		writeFixture(t, process.root, request.Result, string(result))
		return 0, nil
	}
	// A recorded step without a state does not match an observed one with a state.
	code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root)
	stored := storedReplay(t, root)
	if code != 1 || stored.Outcome != replayDrift || stored.Step != 2 || len(stored.Captures) != 1 ||
		stored.Captures[0].Ref != "artifacts/ui/map/a.png" || !strings.Contains(stdout, "drift at step 2") {
		t.Fatalf("replay = %d %#v\n%s", code, stored, stdout)
	}
}

func TestReplayNeedsARunnerARecordAndAFlow(t *testing.T) {
	root := replayProject(t)
	for _, test := range []struct {
		name    string
		prepare func()
		args    []string
		want    string
	}{
		{"no runner", func() { writeFixture(t, root, "stele.config.json", "{}") }, nil, "no ui.replay.command"},
		{
			"an unknown flow", func() {
				writeFixture(t, root, "stele.config.json",
					`{"ui":{"replay":{"command":["x"]}}}`)
			},
			[]string{"--flow", "nope"},
			"has no flow with that id and a replay file",
		},
		{"a flow without a file", func() {}, []string{"--flow", "quiet"}, "has no flow with that id and a replay file"},
		{"no record", func() { _ = os.Remove(filepath.Join(root, appMapRecordFile)) }, nil, "it is absent"},
	} {
		test.prepare()
		code, _, stderr := runCommand(t, append([]string{"ui", "map", "replay", "--root", root}, test.args...)...)
		if code != 2 || !strings.Contains(stderr, test.want) {
			t.Fatalf("%s = %d %s", test.name, code, stderr)
		}
	}
	// A project without a replayable flow says so.
	writeFixture(t, root, appMapRecordFile, jsonlOf(header(), screenEntry("a", "A"), flowEntry("quiet", "",
		RecordStep{Screen: "a"})))
	if code, stdout, stderr := runCommand(t, "ui", "map", "replay", "--root", root); code != 0 ||
		!strings.Contains(stdout, "No recorded flow has a replay file.") {
		t.Fatalf("none = %d %s %s", code, stdout, stderr)
	}
}

func TestReplayReportsARunnerThatCannotStartOrAResultThatCannotBeStored(t *testing.T) {
	root := replayProject(t)
	original := startUIAdapter
	t.Cleanup(func() { startUIAdapter = original })
	startUIAdapter = func(uiProcess) (int, error) { return 0, errors.New("no such program") }
	if code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root); code != 1 ||
		!strings.Contains(stdout, "could not be started: no such program") {
		t.Fatalf("start = %d %s", code, stdout)
	}
	runnerStub(t, root, 0, "a", "b", "c")
	originalTemporary := createTemporaryFile
	t.Cleanup(func() { createTemporaryFile = originalTemporary })
	calls := 0
	createTemporaryFile = func(directory, pattern string) (*os.File, error) {
		calls++
		if strings.Contains(directory, "replay") {
			return nil, errors.New("disk full")
		}
		return originalTemporary(directory, pattern)
	}
	if code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root); code != 1 ||
		!strings.Contains(stdout, "disk full") {
		t.Fatalf("store = %d %s", code, stdout)
	}
	// A request that cannot be written leaves the flow unavailable.
	createTemporaryFile = func(string, string) (*os.File, error) { return nil, errors.New("no space") }
	if code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root); code != 1 || !strings.Contains(stdout,
		"no space") {
		t.Fatalf("request = %d %s", code, stdout)
	}
}

func TestReplayFileProblemsAreNamedForADirectoryAndAChangedFile(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "flows/dir/keep.txt", "x")
	flow := recordFlow{ID: "walk", Replay: &RecordReplay{File: "flows/dir", Digest: someDigest}}
	if message := replayFileProblem(root, flow); !strings.Contains(message, "cannot be read") {
		t.Fatalf("directory = %q", message)
	}
}

// replayTargetProject is a git project whose targets a and b have a record each with the replayable flow `walk`,
// and a flow runner of its own each.
func replayTargetProject(t *testing.T) string {
	t.Helper()
	root := targetProject(t)
	writeFixture(t, root, "flows/walk.yaml", "steps: []\n")
	record := func(target string) string {
		return jsonlOf(targetHeaderOf(target, "1"), screenEntry("a", "A"), screenEntry("b", "B"),
			edgeEntry("a", "b", "tap", ""), recordFlow{
				Kind: "flow", ID: "quiet", Title: "Quiet",
				Steps: []RecordStep{{Screen: "a"}},
			},
			recordFlow{
				Kind: "flow", ID: "walk", Title: "Walk", Steps: []RecordStep{{Screen: "a"}, {Screen: "b"}},
				Replay: &RecordReplay{File: "flows/walk.yaml", Digest: digestOfFile(t, root, "flows/walk.yaml")},
			})
	}
	writeFixture(t, root, appMapRecordDir+"/record.a.jsonl", record("a"))
	writeFixture(t, root, appMapRecordDir+"/record.b.jsonl", record("b"))
	writeFixture(t, root, "stele.config.json", `{"targets": {"a": {"paths": ["web/**"]}, "b": {"paths": ["mobile/**"]}},
	  "ui": {"replay": {"targets": {"a": {"command": ["web-runner"]}, "b": {"command": ["mobile-runner"]}}}}}`)
	fixtureGit(t, root, "init", "--quiet")
	fixtureGit(t, root, "add", "--all")
	fixtureGit(t, root, "commit", "--quiet", "--message", "fixture")
	return root
}

// targetRunners replaces the process runner with runners that observe the screens each target's runner is given.
func targetRunners(t *testing.T, observed map[string][]string) map[string][]string {
	t.Helper()
	original := startUIAdapter
	t.Cleanup(func() { startUIAdapter = original })
	asked := make(map[string][]string)
	startUIAdapter = func(process uiProcess) (int, error) {
		content, _ := os.ReadFile(filepath.Join(process.root, process.request))
		var request UiAdapterRequestV1
		if err := json.Unmarshal(content, &request); err != nil || request.Operation != "replay" {
			t.Errorf("request = %s %v", content, err)
		}
		asked[process.command[0]] = append(asked[process.command[0]], request.Target)
		steps := make([]uiReplayStep, 0)
		for _, screen := range observed[request.Target] {
			steps = append(steps, uiReplayStep{Screen: screen})
		}
		result, _ := json.Marshal(uiReplayResult{SchemaVersion: 1, Steps: steps})
		writeFixture(t, process.root, request.Result, string(result))
		return 0, nil
	}
	return asked
}

// @verifies scn.appmap.02ee44217bc2.integration
func TestReplayRunsEachTargetsFlowThroughItsOwnRunner(t *testing.T) {
	root := replayTargetProject(t)
	// The flow of a matches, and the flow of b drifts.
	asked := targetRunners(t, map[string][]string{"a": {"a", "b"}, "b": {"a", "a"}})
	code, stdout, stderr := runCommand(t, "ui", "map", "replay", "--root", root)
	if code != 1 || !strings.Contains(stdout, "walk (a)") || !strings.Contains(stdout, "matched") ||
		!strings.Contains(stdout, "walk (b)") || !strings.Contains(stdout, "drift at step 2") {
		t.Fatalf("replay = %d\n%s%s", code, stdout, stderr)
	}
	if !slices.Equal(asked["web-runner"], []string{"a"}) || !slices.Equal(asked["mobile-runner"], []string{"b"}) ||
		len(asked) != 2 {
		t.Fatalf("runners = %v", asked)
	}
	// Each result is stored under its target, and the map attaches it to the flow of that target.
	for target, outcome := range map[string]string{"a": replayMatched, "b": replayDrift} {
		content, err := os.ReadFile(filepath.Join(root, replayPath("walk", target)))
		var stored AppMapReplayRecord
		if err != nil || json.Unmarshal(content, &stored) != nil || stored.Outcome != outcome ||
			stored.Target != target {
			t.Fatalf("stored for %s = %s %v", target, content, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, replayPath("walk", ""))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a result was stored for the project: %v", err)
	}
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	outcomes := map[string]string{}
	for _, flow := range appMap.Flows {
		if flow.ID == "walk" && flow.Replay != nil {
			outcomes[flow.Target] = flow.Replay.Outcome
		}
		if flow.ID == "quiet" && flow.Replay != nil {
			t.Fatalf("a flow without a file has a replay: %#v", flow)
		}
	}
	if outcomes["a"] != replayMatched || outcomes["b"] != replayDrift || len(outcomes) != 2 {
		t.Fatalf("outcomes = %v", outcomes)
	}
	// A target selects its runner alone, and --json names the target.
	asked = targetRunners(t, map[string][]string{"a": {"a", "b"}})
	if code, stdout, _ := runCommand(t, "ui", "map", "replay", "--target", "a", "--flow", "walk", "--json",
		"--root", root); code != 0 || !strings.Contains(stdout, `"target": "a"`) || len(asked) != 1 {
		t.Fatalf("a = %d %s %v", code, stdout, asked)
	}
}

func TestReplayOfTargetsNeedsARunnerAndARecordForEach(t *testing.T) {
	root := replayTargetProject(t)
	targetRunners(t, nil)
	// A target without a program of its own and no single command has no runner.
	writeFixture(t, root, "stele.config.json", `{"targets": {"a": {"paths": ["web/**"]}, "b": {"paths": ["mobile/**"]}},
	  "ui": {"replay": {"targets": {"a": {"command": ["web-runner"]}}}}}`)
	if code, _, stderr := runCommand(t, "ui", "map", "replay", "--root", root); code != 2 ||
		!strings.Contains(stderr, "no ui.replay.command") {
		t.Fatalf("no runner = %d %s", code, stderr)
	}
	// The single command serves the target without one, and the project's own record is replayed beside the targets'.
	writeFixture(t, root, "stele.config.json", `{"targets": {"a": {"paths": ["web/**"]}, "b": {"paths": ["mobile/**"]}},
	  "ui": {"replay": {"command": ["any-runner"], "targets": {"a": {"command": ["web-runner"]}}}}}`)
	writeFixture(t, root, appMapRecordFile, jsonlOf(header(), screenEntry("a", "A"), screenEntry("b", "B"),
		edgeEntry("a", "b", "tap", ""), recordFlow{
			Kind: "flow", ID: "walk", Title: "Walk", Steps: []RecordStep{{Screen: "a"}, {Screen: "b"}},
			Replay: &RecordReplay{File: "flows/walk.yaml", Digest: digestOfFile(t, root, "flows/walk.yaml")},
		}))
	asked := targetRunners(t, map[string][]string{"": {"a", "b"}, "a": {"a", "b"}, "b": {"a", "b"}})
	if code, stdout, _ := runCommand(t, "ui", "map", "replay", "--root", root); code != 0 ||
		!slices.Equal(asked["any-runner"], []string{"", "b"}) || !slices.Equal(asked["web-runner"], []string{"a"}) {
		t.Fatalf("replay = %d %s %v", code, stdout, asked)
	}
	// A selected target without a record cannot be replayed, and an unknown flow is no flow of any record.
	if code, _, stderr := runCommand(t, "ui", "map", "replay", "--target", "b", "--target", "a", "--root",
		root); code != 0 {
		t.Fatalf("both = %d %s", code, stderr)
	}
	if err := os.Remove(filepath.Join(root, appMapRecordDir, "record.b.jsonl")); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCommand(t, "ui", "map", "replay", "--target", "b", "--root", root); code != 2 ||
		!strings.Contains(stderr, "the current record of the target b cannot be replayed: it is absent") {
		t.Fatalf("no record = %d %s", code, stderr)
	}
	if code, _, stderr := runCommand(t, "ui", "map", "replay", "--flow", "nope", "--root", root); code != 2 ||
		!strings.Contains(stderr, "has no flow with that id") {
		t.Fatalf("no flow = %d %s", code, stderr)
	}
}
