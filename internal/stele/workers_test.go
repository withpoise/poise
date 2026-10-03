package stele

import (
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeBatch is one batch process the fake runner started: its test file,
// its worker variables, and when it started and ended on a logical clock.
type fakeBatch struct {
	file, worker, jobs string
	start, end         int
}

// fakeBatches replaces the batch process with one that passes its test after
// hold returns, and records every batch it started.
type fakeBatches struct {
	mutex   sync.Mutex
	clock   int
	running int
	most    int
	batches []*fakeBatch
	started *sync.Cond
}

func runFakeBatches(t *testing.T, hold func(batches *fakeBatches, batch *fakeBatch)) *fakeBatches {
	t.Helper()
	fake := &fakeBatches{}
	fake.started = sync.NewCond(&fake.mutex)
	original := startBatchProcess
	t.Cleanup(func() { startBatchProcess = original })
	startBatchProcess = func(command *exec.Cmd, _ io.Writer) (batchProcess, error) {
		batch := &fakeBatch{file: command.Args[len(command.Args)-1]}
		for _, variable := range command.Env {
			if value, found := strings.CutPrefix(variable, "STELE_WORKER_ID="); found {
				batch.worker = value
			}
			if value, found := strings.CutPrefix(variable, "STELE_JOBS="); found {
				batch.jobs = value
			}
		}
		fake.mutex.Lock()
		fake.clock++
		batch.start = fake.clock
		fake.running++
		fake.most = max(fake.most, fake.running)
		fake.batches = append(fake.batches, batch)
		fake.started.Broadcast()
		fake.mutex.Unlock()
		output, input := io.Pipe()
		go func() {
			hold(fake, batch)
			fake.mutex.Lock()
			fake.clock++
			batch.end = fake.clock
			fake.running--
			fake.started.Broadcast()
			fake.mutex.Unlock()
			name := strings.TrimSuffix(batch.file[strings.LastIndex(batch.file, "/")+1:], ".test.mts")
			_, _ = io.WriteString(input, "ok 1 - "+name+"\n# tests 1\n")
			_ = input.Close()
		}()
		return batchProcess{output: output, wait: func() error { return nil }}, nil
	}
	return fake
}

// waitUntil blocks until the condition holds for the started batches, or
// fails the test after five seconds.
func (fake *fakeBatches) waitUntil(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.AfterFunc(5*time.Second, func() {
		fake.mutex.Lock()
		defer fake.mutex.Unlock()
		fake.started.Broadcast()
	})
	defer deadline.Stop()
	limit := time.Now().Add(5 * time.Second)
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	for !condition() {
		if time.Now().After(limit) {
			t.Error("the expected batches never ran at the same time")
			return
		}
		fake.started.Wait()
	}
}

// workersFixture is a change whose scenarios each have one Node test file.
func workersFixture(t *testing.T, tests map[string]string) string {
	t.Helper()
	root := fixtureRoot(t)
	spec := "## ADDED Requirements\n### Requirement: Work\nVerification-ID: req.work.ffffffffffff\n"
	files := slices.Sorted(func(yield func(string) bool) {
		for file := range tests {
			if !yield(file) {
				return
			}
		}
	})
	for index, file := range files {
		scenario := fmt.Sprintf("scn.work.%012d", index+1)
		spec += "#### Scenario: " + file + "\nVerification-ID: " + scenario + "\n"
		name := strings.TrimSuffix(file[strings.LastIndex(file, "/")+1:], ".test.mts")
		writeEvidenceTest(t, root, file, scenario+"."+tests[file], name)
	}
	writeFixture(t, root, "openspec/changes/example/specs/work/spec.md", spec)
	return root
}

// @verifies scn.execution.25ac3b9eca64.unit
func TestIndependentBatchesRunAtMostNAtATime(t *testing.T) {
	tests := map[string]string{}
	for index := range 6 {
		tests[fmt.Sprintf("tests/t%d.test.mts", index)] = "unit"
	}
	root := workersFixture(t, tests)
	arrived, generation := 0, 0
	fake := runFakeBatches(t, func(fake *fakeBatches, _ *fakeBatch) {
		// Three batches meet before any of them ends, so a run that starts
		// fewer at once never gets past the first meeting.
		fake.mutex.Lock()
		mine := generation
		arrived++
		if arrived == 3 {
			arrived, generation = 0, generation+1
			fake.started.Broadcast()
		}
		fake.mutex.Unlock()
		fake.waitUntil(t, func() bool { return generation != mine })
	})
	code, stdout, _ := runCommand(t, "test", "--change", "example", "--jobs", "3", "--root", root)
	if code != 0 || len(fake.batches) != 6 || fake.most != 3 {
		t.Fatalf("test = %d with %d batches, at most %d at once:\n%s", code, len(fake.batches), fake.most, stdout)
	}
	for _, batch := range fake.batches {
		if batch.jobs != "3" || !slices.Contains([]string{"0", "1", "2"}, batch.worker) {
			t.Fatalf("batch %s ran as worker %q of %q", batch.file, batch.worker, batch.jobs)
		}
		for _, other := range fake.batches {
			overlap := other != batch && other.start < batch.end && batch.start < other.end
			if overlap && other.worker == batch.worker {
				t.Fatalf("%s and %s share worker %s", batch.file, other.file, batch.worker)
			}
		}
	}
}

// @verifies scn.execution.e050d14646a9.unit
func TestEndToEndAndExclusiveBatchesRunOneAtATime(t *testing.T) {
	root := workersFixture(t, map[string]string{
		"tests/a.test.mts": "e2e", "tests/b.test.mts": "e2e", "tests/c.test.mts": "unit",
		"tests/d.test.mts": "unit", "tests/x/e.test.mts": "unit",
	})
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "runners": [`+
		`{"runner": "node", "match": ["tests/x/**/*.test.mts"], "exclusive": true}]}`)
	units := func(fake *fakeBatches) bool {
		count := 0
		for _, batch := range fake.batches {
			if strings.HasSuffix(batch.file, "c.test.mts") || strings.HasSuffix(batch.file, "d.test.mts") {
				count++
			}
		}
		return count == 2
	}
	fake := runFakeBatches(t, func(fake *fakeBatches, batch *fakeBatch) {
		if strings.HasSuffix(batch.file, "/a.test.mts") {
			fake.waitUntil(t, func() bool { return units(fake) })
		}
	})
	code, stdout, _ := runCommand(t, "test", "--change", "example", "--jobs", "4", "--root", root)
	if code != 0 || len(fake.batches) != 5 {
		t.Fatalf("test = %d with %d batches:\n%s", code, len(fake.batches), stdout)
	}
	exclusive := make([]*fakeBatch, 0)
	for _, batch := range fake.batches {
		if !strings.HasSuffix(batch.file, "c.test.mts") && !strings.HasSuffix(batch.file, "d.test.mts") {
			exclusive = append(exclusive, batch)
		}
	}
	for index, batch := range exclusive {
		if want := []string{"/a.test.mts", "/b.test.mts", "/e.test.mts"}[index]; !strings.HasSuffix(batch.file, want) {
			t.Fatalf("exclusive batch %d is %s, want %s", index, batch.file, want)
		}
		if index > 0 && exclusive[index-1].end > batch.start {
			t.Fatalf("%s started before %s ended", batch.file, exclusive[index-1].file)
		}
	}
}

// @verifies scn.execution.2d9ea36dc72d.unit
func TestAnInvalidWorkerCountStopsBeforeAnyTest(t *testing.T) {
	root := workersFixture(t, map[string]string{"tests/a.test.mts": "unit"})
	ran := recordTests(t)
	for _, arguments := range [][]string{{"--jobs", "0"}, {"--jobs", "many"}} {
		base := []string{"test", "--change", "example", "--root", root}
		code, _, stderr := runCommand(t, append(base, arguments...)...)
		if code != 2 || !strings.Contains(stderr, `"`+arguments[1]+`" is not a positive number of workers`) {
			t.Fatalf("%v = %d: %s", arguments, code, stderr)
		}
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "execution": {"jobs": -2}}`)
	code, _, stderr := runCommand(t, "test", "--change", "example", "--root", root)
	if code != 2 || !strings.Contains(stderr, `execution.jobs: "-2" is not a positive number of workers`) {
		t.Fatalf("execution.jobs = %d: %s", code, stderr)
	}
	for _, config := range []string{`{"jobs": 2, "groups": []}`, `[]`} {
		writeFixture(t, root, "stele.config.json",
			`{"schemaVersion": 1, "adapter": "openspec", "execution": `+config+`}`)
		if code, _, stderr := runCommand(t, "test", "--change", "example", "--root", root); code != 2 ||
			!strings.Contains(stderr, "invalid execution in stele.config.json") {
			t.Fatalf("%s = %d: %s", config, code, stderr)
		}
	}
	if len(*ran) != 0 {
		t.Fatalf("tests ran: %v", *ran)
	}
}

func TestTheConfiguredWorkerCountApplies(t *testing.T) {
	root := workersFixture(t, map[string]string{"tests/a.test.mts": "unit"})
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "execution": {"jobs": 2}}`)
	fake := runFakeBatches(t, func(*fakeBatches, *fakeBatch) {})
	if code, stdout, _ := runCommand(t, "test", "--change", "example", "--root", root); code != 0 ||
		len(fake.batches) != 1 || fake.batches[0].jobs != "2" {
		t.Fatalf("test = %d, batches %v:\n%s", code, fake.batches, stdout)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "execution": {}}`)
	if code, _, _ := runCommand(t, "test", "--change", "example", "--force", "--root", root); code != 0 ||
		fake.batches[len(fake.batches)-1].jobs != "1" {
		t.Fatalf("test = %d, batches %v", code, fake.batches)
	}
}

func TestACancelledRunStartsNoFurtherBatch(t *testing.T) {
	stopped := 0
	runOnWorkers([]testBatch{{}, {}, {}}, 2, func() bool { return true }, func(int, int) { stopped++ })
	if stopped != 0 {
		t.Fatalf("%d batches started after the run stopped", stopped)
	}
}

func TestTheWorkerVariablesKeepTheEnvironment(t *testing.T) {
	t.Setenv("STELE_WORKERS_TEST_MARK", "kept")
	command := withWorker(exec.Command("true"), testBatch{worker: 2, jobs: 3})
	for _, want := range []string{"STELE_WORKERS_TEST_MARK=kept", "STELE_WORKER_ID=2", "STELE_JOBS=3"} {
		if !slices.Contains(command.Env, want) {
			t.Fatalf("environment lacks %s: %v", want, command.Env)
		}
	}
	if command := withWorker(exec.Command("true"), testBatch{}); !slices.Contains(command.Env, "STELE_JOBS=1") {
		t.Fatalf("a batch without a worker count = %v", command.Env)
	}
}
