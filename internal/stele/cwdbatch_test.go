package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// @verifies scn.testrunners.f95d3d33ee98.unit
func TestCwdBatchConfiguration(t *testing.T) {
	for _, runner := range []string{playwrightRunner, vitestRunner, jestRunner} {
		for _, mode := range []string{`"cwd"`, `null`, `""`, `false`, `1`, `[]`, `{}`, `"file"`} {
			raw := fmt.Sprintf(`[{"runner":%q,"match":["**/*.ts"],"batch":%s}]`, runner, mode)
			_, err := parseTestRunners(json.RawMessage(raw))
			if mode == `"cwd"` {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "runners[0]: batch must") {
				t.Fatalf("%s: %v", raw, err)
			}
		}
	}
	for _, runner := range []string{nodeRunner, swiftRunner, xcodebuildRunner, gradleRunner} {
		_, err := parseTestRunners(json.RawMessage(fmt.Sprintf(
			`[{"runner":%q,"match":["**/*"],"batch":"cwd","scheme":"tests"}]`, runner)))
		// Swift-specific fields are validated first; independently validate batch compatibility.
		config := TestRunnerConfig{Runner: runner, Match: []string{"**/*"}, Batch: "cwd"}
		if runner == xcodebuildRunner {
			scheme := "tests"
			config.Scheme = &scheme
		}
		if problem := testRunnerProblem(config); !strings.Contains(problem, "batch is supported only") {
			t.Fatalf("%s accepted batch: %s (decode %v)", runner, problem, err)
		}
	}
}

func cwdFixture(t *testing.T, runner string, paths ...string) testBatch {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", fmt.Sprintf(
		`{"runners":[{"runner":%q,"match":["**/*.ts"],"batch":"cwd","cwd":"root"}]}`, runner))
	groups := make([]testGroup, 0, len(paths))
	for _, path := range paths {
		writeFixture(t, root, path, "")
		groups = append(groups, selectedGroup(path, "same"))
	}
	plan := planTestBatches(root, groups)
	if len(plan.batches) != 1 {
		t.Fatalf("plan = %#v", plan)
	}
	batch := plan.batches[0]
	batch.report = filepath.Join(root, "report.json")
	return batch
}

// @verifies scn.testrunners.7fee7c024aa7.unit
func TestCwdBatchPlanning(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"runners":[
  {"runner":"playwright","match":["separate/*.ts"],"batch":"cwd","cwd":"root"},
  {"runner":"playwright","match":["**/*.ts"],"batch":"cwd","cwd":"package","markers":["marker"]},
  {"runner":"jest","match":["**/*.ts"],"batch":"cwd"}]}`)
	writeFixture(t, root, "package/marker", "")
	groups := []testGroup{
		selectedGroup("b.ts", "same"), selectedGroup("a.ts", "other"),
		selectedGroup("a.ts", "same"), selectedGroup("package/x.ts", "same"), selectedGroup("separate/x.ts", "same"),
	}
	for index := range groups {
		groups[index].EvidenceIDs = []string{"scn.demo.aaaaaaaaaaaa.unit"}
	}
	groups[2].EvidenceIDs = []string{"scn.demo.aaaaaaaaaaaa.e2e"}
	first := planTestBatches(root, groups)
	slices.Reverse(groups)
	second := planTestBatches(root, groups)
	if len(first.batches) != 3 {
		t.Fatalf("batches = %#v", first.batches)
	}
	for index, batch := range first.batches {
		other := second.batches[index]
		if batch.label() != other.label() || batch.key != other.key ||
			!reflect.DeepEqual(batch.command().Args, other.command().Args) || batch.exclusive != other.exclusive {
			t.Fatalf("order changed batch %d: %#v / %#v", index, batch, other)
		}
	}
	batch := first.batches[1]
	if !batch.exclusive || batch.entry != 1 || len(batch.files) != 2 ||
		batch.files[0].path != "a.ts" || batch.files[1].path != "b.ts" ||
		!slices.Equal(batch.fileNames("a.ts"), []string{"other", "same"}) {
		t.Fatalf("merged batch = %#v", batch)
	}
	// Explicit directories with different spellings resolve to the same cleaned directory.
	runners := mustRunners(t, `[{"runner":"jest","match":["**/*.ts"],"batch":"cwd","cwd":"package/../package"}]`)
	explicit, _, _ := planConfiguredTest(root, &runners.entries[0], "package/a.ts")
	if explicit.directory != filepath.Join(root, "package") || explicit.files[0].target != "a.ts" {
		t.Fatalf("explicit cwd = %#v", explicit)
	}
}

// @verifies scn.testrunners.33cba1b53aa1.unit
func TestCwdBatchWrapperEnvironmentAndArguments(t *testing.T) {
	t.Setenv("STELE_TEST_FILE", "inherited.ts")
	t.Setenv("STELE_TEST_FILES", "stale")
	t.Setenv("STELE_TEST_SELECTIONS", "stale")
	t.Setenv("STELE_TEST_NAMES", "stale")
	for _, runner := range []string{playwrightRunner, vitestRunner, jestRunner} {
		for _, paths := range [][]string{{"b.ts", "a.ts"}, {"a.ts"}} {
			batch := cwdFixture(t, runner, paths...)
			batch.prefix = []string{"wrapper", "prefix"}
			batch.env = map[string]string{"CUSTOM": "value"}
			command := batch.command()
			values := map[string]string{}
			for _, pair := range command.Env {
				name, value, _ := strings.Cut(pair, "=")
				values[name] = value
			}
			if _, found := values["STELE_TEST_FILE"]; found {
				t.Fatalf("singular metadata: %v", command.Env)
			}
			sortedPaths := slices.Clone(paths)
			slices.Sort(sortedPaths)
			files, _ := json.Marshal(sortedPaths)
			if values["STELE_TEST_FILES"] != string(files) || values["STELE_TEST_NAMES"] != `["same"]` ||
				values["CUSTOM"] != "value" {
				t.Fatalf("metadata = %v", values)
			}
			var selections []struct {
				Path      string   `json:"path"`
				Selectors []string `json:"selectors"`
			}
			if err := json.Unmarshal([]byte(values["STELE_TEST_SELECTIONS"]), &selections); err != nil {
				t.Fatal(err)
			}
			for i, file := range batch.files {
				if selections[i].Path != file.path || !slices.Equal(selections[i].Selectors, []string{"same"}) {
					t.Fatal(selections)
				}
				argument := file.target
				if runner == playwrightRunner {
					argument = playwrightFilePattern(file.absolute)
				}
				if !slices.Contains(command.Args, argument) {
					t.Fatalf("missing %s: %q", argument, command.Args)
				}
			}
			if !slices.Equal(command.Args[:2], []string{"wrapper", "prefix"}) || command.Dir != batch.root {
				t.Fatal(command)
			}
		}
	}
}

// @verifies scn.testrunners.d16b2037927c.unit
func TestCwdBatchIncompleteFiles(t *testing.T) {
	for _, runner := range []string{vitestRunner, jestRunner} {
		batch := cwdFixture(t, runner, "a.ts", "b.ts", "missing.ts")
		batch.groups = append(batch.groups, selectedGroup("a.ts", "absent"))
		report := fmt.Sprintf(`{"testResults":[
   {"name":%q,"assertionResults":[{"title":"same","status":"passed"}]},
   {"name":%q,"message":"cannot load","testExecError":{},"assertionResults":[]}]}`,
			batch.files[0].absolute, batch.files[1].absolute)
		writeFixture(t, batch.root, "report.json", report)
		lines, completed := finishedResults(batch)
		if completed || len(lines) != 2 {
			t.Fatalf("%s: %v, %v", runner, lines, completed)
		}
		outcome := batchOutcome{
			results: map[string]exactResult{}, attachments: map[string][]TestAttachment{}, completed: completed,
		}
		for _, line := range lines {
			outcome.take(line, func(string, exactResult) {})
		}
		if result := outcome.resultOf("a.ts\x00same"); !result.passed || !result.executed {
			t.Fatal(result)
		}
		if result := outcome.resultOf("a.ts\x00absent"); result != (exactResult{}) {
			t.Fatal(result)
		}
		for _, key := range []string{"b.ts\x00same", "missing.ts\x00same"} {
			if !errors.Is(outcome.resultOf(key).err, errBatchIncomplete) {
				t.Fatal(outcome.resultOf(key))
			}
		}
		for _, content := range []string{"malformed", "{}"} {
			writeFixture(t, batch.root, "report.json", content)
			lines, completed = finishedResults(batch)
			if completed || len(lines) != 0 {
				t.Fatalf("%s: %#v / %v", content, lines, completed)
			}
		}
	}
}

// @verifies scn.testrunners.815cf619e3d3.unit
func TestCwdBatchPlaywrightResultsAndErrors(t *testing.T) {
	batch := cwdFixture(t, playwrightRunner, "a.ts", "b.ts")
	report := fmt.Sprintf(`{"config":{"rootDir":%q},"errors":[{"message":"global teardown failed"}],"suites":[
  {"file":"a.ts","specs":[{"title":"same","tests":[{"status":"expected","results":[
   {"attachments":[{"name":"a","path":%q}]}]}]}]},
  {"file":"b.ts","specs":[{"title":"same","tests":[{"status":"unexpected","results":[
   {"attachments":[{"name":"b","path":%q}]}]}]}]}]}`,
		batch.root, filepath.Join(batch.root, "a.png"), filepath.Join(batch.root, "b.png"))
	writeFixture(t, batch.root, "report.json", report)
	lines, completed := finishedResults(batch)
	if completed || len(lines) != 2 || !lines["a.ts\x00same"].result.passed || lines["b.ts\x00same"].result.passed {
		t.Fatalf("results = %#v / %v", lines, completed)
	}
	for _, name := range []string{"a", "b"} {
		got := lines[name+".ts\x00same"].attachments
		if !slices.Equal(got, []TestAttachment{{Name: name, Path: name + ".png"}}) {
			t.Fatal(got)
		}
	}
	batch.groups = append(batch.groups, selectedGroup("a.ts", "absent"))
	for _, content := range []string{"malformed", `{"errors":[{"message":"Error: No tests found"}]}`} {
		writeFixture(t, batch.root, "report.json", content)
		lines, completed = finishedResults(batch)
		if content == "malformed" {
			if completed || len(lines) != 0 {
				t.Fatal(lines, completed)
			}
		} else if !completed || len(lines) != 3 {
			t.Fatal(lines, completed)
		}
	}
}

// @verifies scn.testrunners.8c1f5ca71b25.unit
func TestCwdBatchPlaywrightFileIdentity(t *testing.T) {
	batch := cwdFixture(t, playwrightRunner, "a.ts", "nested/a.ts")
	link := filepath.Join(fixtureRoot(t), "root")
	if err := os.Symlink(batch.root, link); err != nil {
		t.Fatal(err)
	}
	report := fmt.Sprintf(`{"config":{"rootDir":%q},"suites":[
 {"file":"a.ts","specs":[{"title":"same","tests":[{"status":"expected"}]}]},
 {"file":"nested/a.ts","specs":[{"title":"same","tests":[{"status":"unexpected"}]}]}]}`, link)
	writeFixture(t, batch.root, "report.json", report)
	results, completed := finishedResults(batch)
	if !completed || len(results) != 2 || !results["a.ts\x00same"].result.passed ||
		results["nested/a.ts\x00same"].result.passed {
		t.Fatalf("overlapping file results = %#v, completed %v", results, completed)
	}
	for _, test := range []struct {
		root, reported, file string
		want                 bool
	}{
		{batch.root, "a.ts", batch.files[0].absolute, true},
		{batch.root, "nested/a.ts", batch.files[0].absolute, false},
		{link, "nested/a.ts", batch.files[1].absolute, true},
		{"", batch.files[0].absolute, batch.files[0].absolute, true},
		{"", "a.ts", batch.files[0].absolute, false},
		{"", "nested/a.ts", batch.files[1].absolute, true},
		{"", "missing.ts", batch.files[0].absolute, false},
		{batch.root, "", batch.files[0].absolute, false},
	} {
		batch.file = test.file
		if got := batch.matchesPlaywrightFile(test.root, test.reported); got != test.want {
			t.Fatalf("%+v = %v", test, got)
		}
	}
}
