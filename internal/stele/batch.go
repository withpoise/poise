package stele

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// errBatchIncomplete marks a test without a result in a batch whose process
// never reported the end of its run.
var errBatchIncomplete = errors.New("test process did not complete")

var errBatchTimeout = errors.New("test process timed out")

// batchProcessTimeout limits one runner invocation. Tests replace it.
var batchProcessTimeout = 5 * time.Minute

// batchTailLines is how many of a batch's last output lines the human report
// shows when the batch did not complete.
const batchTailLines = 20

// exactResult is the outcome of one exact test, as the per-test runner has
// always returned it: whether it passed, whether it ran, and why it failed.
type exactResult struct {
	passed   bool
	executed bool
	err      error
}

// testBatch is the selected tests that share one test process: the tests of
// one Go package with one set of build tags, or of one Node, Vitest, or
// Playwright test file, or a configured entry and working directory.
type testBatch struct {
	runner string
	// files is non-nil only for opted-in cwd batches.
	files []batchFile
	entry int
	// path is the package directory or the test file, relative to the root.
	path string
	tags []string
	// directory and target are the working directory and the package or file
	// argument of the command.
	directory string
	target    string
	groups    []testGroup
	// prefix is a configured runner's program and leading arguments; the
	// built-in Node runner has none. env is the configured runner's
	// environment variables.
	prefix []string
	env    map[string]string
	// root and file are the repository root and the test file's absolute path.
	root string
	file string
	// report is the JSON report file of a Vitest or Playwright batch, the
	// xUnit report of a swift batch, or the result bundle of an xcodebuild
	// batch, chosen when the batch starts.
	report string
	// xcode configures an xcodebuild batch, and key, when set, groups tests
	// into batches instead of the path and build tags.
	xcode *xcodeOptions
	key   string
	// gradle holds the task of each project of a gradle batch.
	gradle *gradleOptions
	// exclusive batches never run at the same time as each other; worker is
	// the slot of the worker that runs the batch, and jobs how many workers
	// the run has.
	exclusive bool
	worker    int
	jobs      int
}

// label names the batch in progress and in the human report.
func (batch testBatch) label() string {
	if batch.files != nil {
		return batch.cwdLabel()
	}
	if len(batch.tags) == 0 {
		return batch.path
	}
	return batch.path + " (-tags=" + strings.Join(batch.tags, ",") + ")"
}

// names returns the batch's exact test names, sorted and without duplicates.
func (batch testBatch) names() []string {
	names := make([]string, 0, len(batch.groups))
	for _, group := range batch.groups {
		names = append(names, group.Key.Selector)
	}
	sort.Strings(names)
	return slices.Compact(names)
}

// namePattern matches exactly the given names and nothing else.
func namePattern(names []string) string {
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, regexp.QuoteMeta(name))
	}
	return "^(" + strings.Join(quoted, "|") + ")$"
}

// command returns the batch's test process.
func (batch testBatch) command() *exec.Cmd {
	switch batch.runner {
	case "go":
		return goBatchCommand(batch)
	case vitestRunner:
		return vitestBatchCommand(batch)
	case jestRunner:
		return jestBatchCommand(batch)
	case playwrightRunner:
		return playwrightBatchCommand(batch)
	case swiftRunner:
		return swiftBatchCommand(batch)
	case xcodebuildRunner:
		return xcodeBatchCommand(batch)
	case gradleRunner:
		return gradleBatchCommand(batch)
	default:
		return nodeBatchCommand(batch)
	}
}

// settledGroup is a selected test whose outcome is known without starting a
// process: its target is unresolved, its file has no runner or cannot be
// read, or its build constraint does not hold on this platform.
type settledGroup struct {
	group  testGroup
	result exactResult
}

type batchPlan struct {
	batches []testBatch
	settled []settledGroup
}

// planTestBatches puts every selected test in exactly one batch, or settles
// it without a process. Batches are ordered by path, then build tags.
//
// @implements req.execution.5aa38806b077
func planTestBatches(root string, groups []testGroup) batchPlan {
	plan := batchPlan{}
	indexes := make(map[string]int)
	runners := configuredTestRunners(diskFiles{}, root)
	for _, group := range groups {
		if group.Selector == nil {
			plan.settled = append(plan.settled, settledGroup{group: group})
			continue
		}
		batch, result, batched := planTestGroup(root, runners, group)
		if !batched {
			plan.settled = append(plan.settled, settledGroup{group: group, result: result})
			continue
		}
		key := batch.path + "\x00" + strings.Join(batch.tags, ",")
		if batch.key != "" {
			key = batch.key
		}
		index, found := indexes[key]
		if !found {
			index = len(plan.batches)
			indexes[key] = index
			plan.batches = append(plan.batches, batch)
		}
		if found {
			plan.batches[index].files = append(plan.batches[index].files, batch.files...)
		}
		plan.batches[index].groups = append(plan.batches[index].groups, group)
		if batch.gradle != nil {
			maps.Copy(plan.batches[index].gradle.tasks, batch.gradle.tasks)
		}
		// A test that proves end-to-end evidence, or a scenario without a
		// planned level, makes its batch exclusive.
		plan.batches[index].exclusive = plan.batches[index].exclusive || endToEndEvidence(group.EvidenceIDs)
	}
	for index := range plan.batches {
		plan.batches[index].sortFiles()
	}
	sort.Slice(plan.batches, func(i, j int) bool {
		left, right := plan.batches[i], plan.batches[j]
		if left.path != right.path {
			return left.path < right.path
		}
		if left.files != nil || right.files != nil {
			return left.key < right.key
		}
		return strings.Join(left.tags, ",") < strings.Join(right.tags, ",")
	})
	return plan
}

// planTestGroup returns the batch a test belongs to, without its groups, or
// the test's settled result. A Go test always runs with Go; any other test
// runs with the first runners entry that matches its file, or else with the
// built-in Node runner.
func planTestGroup(root string, runners *testRunners, group testGroup) (testBatch, exactResult, bool) {
	path := group.Key.Path
	entry := runners.entryFor(path)
	switch {
	case strings.HasSuffix(path, "_test.go"):
		return planGoTest(root, path)
	case entry != nil:
		batch, result, batched := planConfiguredTest(root, entry, path)
		batch.exclusive = entry.config.Exclusive
		return batch, result, batched
	case filepath.Ext(path) == ".mts" || filepath.Ext(path) == ".ts":
		file := filepath.ToSlash(path)
		return testBatch{runner: "node", path: file, directory: root, target: file}, exactResult{}, true
	default:
		return testBatch{}, exactResult{err: unsupportedExtension(path)}, false
	}
}

// batchOutcome is what a batch's process reported.
type batchOutcome struct {
	results map[string]exactResult
	// attachments are the attachment files of each reported test.
	attachments map[string][]TestAttachment
	completed   bool
	// status describes how the process ended or why it could not start.
	status string
	// tail is the last output lines, for the human report only.
	tail []string
}

// resultOf returns a test's result. A test without one did not run when the
// batch completed, and has no result because of the crash otherwise.
func (outcome batchOutcome) resultOf(name string) exactResult {
	if result, found := outcome.results[name]; found {
		return result
	}
	if outcome.completed {
		return exactResult{}
	}
	return exactResult{err: errBatchIncomplete}
}

// batchLine is what one output line of a batch, or its report, reveals.
type batchLine struct {
	name    string
	result  exactResult
	found   bool
	display string
	shown   bool
	// attachments are the report's attachment files of the named test.
	attachments []TestAttachment
}

// batchReader decides per-test results and completion from a batch's output,
// one line at a time. It reports each test's first final result only.
type batchReader interface {
	read(line string) batchLine
	completed() bool
}

// batchFinisher is a batch reader that decides results from a report once
// the batch's process ended.
type batchFinisher interface {
	finish() []batchLine
}

func newBatchReader(batch testBatch) batchReader {
	names := make(map[string]bool)
	for _, name := range batch.names() {
		names[name] = name != ""
	}
	switch {
	case batch.runner == "go":
		return &goBatchReader{names: names, reported: map[string]bool{}}
	case batch.runner == swiftRunner:
		return &swiftBatchReader{batch: batch, reported: map[string]bool{}}
	case batch.runner == xcodebuildRunner:
		return &xcodeBatchReader{batch: batch}
	case batch.runner == gradleRunner:
		return &gradleBatchReader{batch: batch}
	case reportRunner(batch.runner):
		return &reportBatchReader{batch: batch}
	default:
		return &nodeBatchReader{file: batch.target, names: names, reported: map[string]bool{}}
	}
}

// goBatchReader reads `go test -json`: the pass, fail, or skip event of each
// exact top-level test, and the test binary's final PASS or FAIL line.
type goBatchReader struct {
	names    map[string]bool
	reported map[string]bool
	done     bool
}

func (reader *goBatchReader) read(line string) batchLine {
	var event goTestEvent
	if json.Unmarshal([]byte(line), &event) != nil {
		return batchLine{display: line, shown: true}
	}
	result := batchLine{}
	if event.Action == "output" {
		result.display, result.shown = strings.TrimSuffix(event.Output, "\n"), true
		if event.Test == "" && (event.Output == "PASS\n" || event.Output == "FAIL\n") {
			reader.done = true
		}
	}
	if !reader.names[event.Test] || reader.reported[event.Test] {
		return result
	}
	switch event.Action {
	case "pass":
		result.result = exactResult{passed: true, executed: true}
	case "fail":
		result.result = exactResult{executed: true}
	case "skip":
		result.result = exactResult{executed: true, err: errTestSkipped}
	default:
		return result
	}
	reader.reported[event.Test] = true
	result.name, result.found = event.Test, true
	return result
}

func (reader *goBatchReader) completed() bool {
	return reader.done
}

// tapResultPattern matches a TAP test point at any indentation, with an
// optional SKIP or TODO directive.
var tapResultPattern = regexp.MustCompile(`^(not )?ok \d+ - (.*?)(?: # (SKIP|TODO)\b.*)?$`)

// nodeBatchReader reads Node TAP: `ok`, `not ok`, and `# SKIP` test points,
// the `# tests` summary, and a failed entry named after the test file, which
// Node prints when the file's process ended early.
type nodeBatchReader struct {
	file       string
	names      map[string]bool
	reported   map[string]bool
	summary    bool
	fileFailed bool
}

func (reader *nodeBatchReader) read(line string) batchLine {
	result := batchLine{display: line, shown: true}
	if strings.HasPrefix(line, "# tests ") {
		reader.summary = true
	}
	match := tapResultPattern.FindStringSubmatch(strings.TrimSpace(line))
	if match == nil {
		return result
	}
	failed, name, directive := match[1] != "", unescapeTAPName(match[2]), match[3]
	if failed && (name == reader.file || strings.HasSuffix(name, "/"+reader.file)) {
		reader.fileFailed = true
	}
	if !reader.names[name] || reader.reported[name] {
		return result
	}
	switch {
	case directive == "SKIP":
		result.result = exactResult{executed: true, err: errTestSkipped}
	case failed:
		result.result = exactResult{executed: true}
	default:
		result.result = exactResult{passed: true, executed: true}
	}
	reader.reported[name] = true
	result.name, result.found = name, true
	return result
}

// unescapeTAPName reverses the escaping of a TAP test point's name: Node
// writes a backslash as `\\` and `#` as `\#`, so a title with either
// character still matches its selector.
//
// @implements req.tsanchors.a6b9da5ec3cb Match titles with escaped characters in Node output
func unescapeTAPName(name string) string {
	if !strings.Contains(name, "\\") {
		return name
	}
	var unescaped strings.Builder
	for index := 0; index < len(name); index++ {
		if name[index] == '\\' && index+1 < len(name) && (name[index+1] == '\\' || name[index+1] == '#') {
			index++
		}
		unescaped.WriteByte(name[index])
	}
	return unescaped.String()
}

func (reader *nodeBatchReader) completed() bool {
	return reader.summary && !reader.fileFailed
}

// batchProcess is a started test process: its standard output, and a wait
// that returns once the process ended and its output was read.
type batchProcess struct {
	output io.Reader
	wait   func() error
	// pid is the process ID, and 0 for a process that is not a real one.
	pid int
}

// makeReportDirectory creates the temporary folder of a batch's JSON report;
// tests replace it.
var makeReportDirectory = os.MkdirTemp

// startBatchProcess starts a batch's command, with standard error going to
// the given writer. Tests replace it with a fake output stream.
var startBatchProcess = startCommand

func startCommand(command *exec.Cmd, stderr io.Writer) (batchProcess, error) {
	output, err := command.StdoutPipe()
	if err != nil {
		return batchProcess{}, err
	}
	command.Stderr = stderr
	if err := command.Start(); err != nil {
		return batchProcess{}, err
	}
	return batchProcess{output: output, wait: command.Wait, pid: command.Process.Pid}, nil
}

// runTestBatch runs one batch and reports each test's result as soon as the
// output shows it, so a failure is known before the batch ends.
//
// @implements req.execution.5aa38806b077
func runTestBatch(batch testBatch, onResult func(name string, result exactResult)) batchOutcome {
	return runCancellableBatch(notCancellable, batch, onResult)
}

// runCancellableBatch runs one batch like runTestBatch. With a cancel
// context, the batch's process starts in its own process group, which is
// stopped when the context is cancelled.
func runCancellableBatch(
	cancel context.Context,
	batch testBatch,
	onResult func(name string, result exactResult),
) batchOutcome {
	if !reportRunner(batch.runner) {
		return runBatchProcess(cancel, batch, onResult)
	}
	directory, err := makeReportDirectory("", "stele-report-")
	if err != nil {
		return batchOutcome{results: map[string]exactResult{}, status: err.Error()}
	}
	defer func() { _ = os.RemoveAll(directory) }()
	batch.report = filepath.Join(directory, reportFileName(batch.runner))
	return runBatchProcess(cancel, batch, onResult)
}

// withWorker gives a batch's process its worker identity, so tests that run
// at the same time can use separate databases or ports.
//
// @implements req.execution.a55cbd74a923 Name the worker slot and count in every test process
func withWorker(command *exec.Cmd, batch testBatch) *exec.Cmd {
	if command.Env == nil {
		command.Env = os.Environ()
	}
	command.Env = append(command.Env, "STELE_WORKER_ID="+strconv.Itoa(batch.worker),
		"STELE_JOBS="+strconv.Itoa(max(batch.jobs, 1)))
	return command
}

// runBatchProcess starts a batch's process and reads its results from the
// output as it streams and, for a report runner, from the report at the end.
func runBatchProcess(
	cancel context.Context,
	batch testBatch,
	onResult func(name string, result exactResult),
) batchOutcome {
	outcome := batchOutcome{results: map[string]exactResult{}, attachments: map[string][]TestAttachment{}}
	var stderr bytes.Buffer
	command := withWorker(batch.command(), batch)
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	process, err := startBatchProcess(command, &stderr)
	if err != nil {
		outcome.status = err.Error()
		return outcome
	}
	if cancel == nil {
		cancel = context.Background()
	}
	limit := batchProcessTimeout
	deadline, release := context.WithTimeoutCause(cancel, limit, errBatchTimeout)
	defer release()
	stop := stopOnCancel(deadline, process.pid)
	reader := newBatchReader(batch)
	tail := outputTail(make([]string, 0, batchTailLines))
	buffered := bufio.NewReader(process.output)
	for {
		line, readErr := buffered.ReadString('\n')
		if line != "" {
			read := reader.read(strings.TrimRight(line, "\r\n"))
			if read.shown {
				tail.keep(read.display)
			}
			outcome.take(read, onResult)
		}
		if readErr != nil {
			break
		}
	}
	outcome.status = exitStatus(process.wait())
	stop()
	timedOut := errors.Is(context.Cause(deadline), errBatchTimeout)
	if timedOut {
		outcome.status = errBatchTimeout.Error() + " after " + limit.String()
	}
	for line := range strings.SplitSeq(strings.TrimRight(stderr.String(), "\n"), "\n") {
		if line != "" {
			tail.keep(line)
		}
	}
	if finisher, reports := reader.(batchFinisher); reports {
		for _, read := range finisher.finish() {
			outcome.take(read, onResult)
		}
	}
	outcome.completed, outcome.tail = !timedOut && reader.completed(), tail
	return outcome
}

// take records the result a line or report reveals and passes it on.
func (outcome *batchOutcome) take(read batchLine, onResult func(name string, result exactResult)) {
	if !read.found {
		return
	}
	outcome.results[read.name] = read.result
	if len(read.attachments) > 0 {
		outcome.attachments[read.name] = read.attachments
	}
	onResult(read.name, read.result)
}

// outputTail keeps a batch's last output lines.
type outputTail []string

func (tail *outputTail) keep(line string) {
	*tail = append(*tail, line)
	if len(*tail) > batchTailLines {
		*tail = (*tail)[1:]
	}
}

// exitStatus describes how a process ended.
func exitStatus(err error) string {
	if err == nil {
		return "exit status 0"
	}
	return err.Error()
}

// batchEvent reports the end of a batch's process to the observer and, when
// the batch did not complete, to the human report. It never reaches evidence.
type batchEvent struct {
	label     string
	status    string
	completed bool
	// unreported is how many tests had no result when the process ended.
	unreported int
	tail       []string
}

// executeGroupsInBatches runs the groups in batches, at most the reporter's
// jobs at a time: every test of a batch starts with its process, and finishes
// as soon as its result appears. Executions are collected by test, so the
// order in which batches finish never reaches evidence, and incomplete
// batches are reported in batch order.
//
// @implements req.execution.5aa38806b077 Start batches in order on a bounded number of workers
func executeGroupsInBatches(
	root string,
	groups []testGroup,
	reporter groupReporter,
) (map[testGroupKey]TestExecution, []batchEvent) {
	plan := planTestBatches(root, groups)
	executions := &batchExecutions{byKey: make(map[testGroupKey]TestExecution, len(groups))}
	for _, settled := range plan.settled {
		reporter.started(settled.group, settled.group.Key.Path)
		execution := groupExecution(settled.group, settled.result)
		executions.byKey[settled.group.Key] = execution
		reporter.finished(settled.group, settled.group.Key.Path, execution)
	}
	events := make([]*batchEvent, len(plan.batches))
	runOnWorkers(plan.batches, max(reporter.jobs, 1), reporter.cancelled, func(index, slot int) {
		batch := plan.batches[index]
		batch.worker, batch.jobs = slot, max(reporter.jobs, 1)
		event := executeBatch(batch, executions, reporter)
		events[index] = &event
	})
	incomplete := make([]batchEvent, 0)
	for _, event := range events {
		if event != nil && !event.completed {
			incomplete = append(incomplete, *event)
		}
	}
	return executions.byKey, incomplete
}

// batchExecutions collects executions from batches that may run at once.
type batchExecutions struct {
	mutex sync.Mutex
	byKey map[testGroupKey]TestExecution
}

func (executions *batchExecutions) get(key testGroupKey) (TestExecution, bool) {
	executions.mutex.Lock()
	defer executions.mutex.Unlock()
	execution, found := executions.byKey[key]
	return execution, found
}

func (executions *batchExecutions) set(key testGroupKey, execution TestExecution) {
	executions.mutex.Lock()
	defer executions.mutex.Unlock()
	executions.byKey[key] = execution
}

// runOnWorkers runs every batch on at most jobs workers. A free worker takes
// the first remaining batch it may start: any batch that is not exclusive,
// and an exclusive one only while no other exclusive batch runs, so exclusive
// batches run one at a time in batch order. run receives the batch's index
// and the worker's slot. No batch starts once stop reports true.
//
// @implements req.execution.a55cbd74a923 Run independent batches on parallel workers, exclusive ones one at a time
func runOnWorkers(batches []testBatch, jobs int, stop func() bool, run func(index, slot int)) {
	queue := newBatchQueue(batches, stop)
	var workers sync.WaitGroup
	for slot := range min(jobs, max(len(batches), 1)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index, found := queue.next(); found; index, found = queue.next() {
				run(index, slot)
				queue.done(index)
			}
		}()
	}
	workers.Wait()
}

// batchQueue hands out the batches of a run in order, holding back an
// exclusive batch while another exclusive batch runs.
type batchQueue struct {
	mutex         sync.Mutex
	changed       *sync.Cond
	batches       []testBatch
	pending       []int
	exclusiveBusy bool
	stop          func() bool
}

func newBatchQueue(batches []testBatch, stop func() bool) *batchQueue {
	queue := &batchQueue{batches: batches, pending: make([]int, len(batches)), stop: stop}
	queue.changed = sync.NewCond(&queue.mutex)
	for index := range queue.pending {
		queue.pending[index] = index
	}
	return queue
}

// next waits for the next batch a worker may start, and reports false when
// none is left or the run stopped.
func (queue *batchQueue) next() (int, bool) {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	for len(queue.pending) > 0 && !queue.stop() {
		if position := queue.startable(); position >= 0 {
			index := queue.pending[position]
			queue.pending = slices.Delete(queue.pending, position, position+1)
			queue.exclusiveBusy = queue.exclusiveBusy || queue.batches[index].exclusive
			return index, true
		}
		queue.changed.Wait()
	}
	return 0, false
}

// startable returns the position of the first pending batch that may start,
// or -1.
func (queue *batchQueue) startable() int {
	return slices.IndexFunc(queue.pending, func(index int) bool {
		return !queue.batches[index].exclusive || !queue.exclusiveBusy
	})
}

// done marks a batch as finished and wakes the waiting workers.
func (queue *batchQueue) done(index int) {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	if queue.batches[index].exclusive {
		queue.exclusiveBusy = false
	}
	queue.changed.Broadcast()
}

// executeBatch runs one batch, records the execution of each of its tests,
// and returns the end of its process.
func executeBatch(batch testBatch, executions *batchExecutions, reporter groupReporter) batchEvent {
	label := batch.label()
	record := func(group testGroup, result exactResult) {
		execution := groupExecution(group, result)
		executions.set(group.Key, execution)
		reporter.finished(group, label, execution)
	}
	for _, group := range batch.groups {
		reporter.started(group, label)
	}
	stopWatching := watchBatch(reporter, label)
	outcome := runCancellableBatch(reporter.cancel, batch, func(name string, result exactResult) {
		for _, group := range batch.groups {
			if batch.resultName(group.Key) == name {
				record(group, result)
			}
		}
	})
	stopWatching()
	unreported := make([]testGroup, 0)
	for _, group := range batch.groups {
		execution, done := executions.get(group.Key)
		if !done {
			unreported = append(unreported, group)
			continue
		}
		if attachments := outcome.attachments[batch.resultName(group.Key)]; len(attachments) > 0 {
			execution.Attachments = attachments
			executions.set(group.Key, execution)
		}
	}
	event := batchEvent{
		label: label, status: outcome.status, completed: outcome.completed,
		unreported: len(unreported), tail: outcome.tail,
	}
	reporter.batchEnded(event)
	for _, group := range unreported {
		record(group, outcome.resultOf(batch.resultName(group.Key)))
	}
	return event
}

// batchHeartbeatInterval is how often progress reports a batch that is still
// running, such as a Playwright batch that first provisions an application
// stack.
const batchHeartbeatInterval = 30 * time.Second

// batchHeartbeat returns the ticks of a running batch's heartbeat and a stop
// function; tests replace it.
var batchHeartbeat = func() (<-chan time.Time, func()) {
	ticker := time.NewTicker(batchHeartbeatInterval)
	return ticker.C, ticker.Stop
}

// batchRunningObserver is an observer that shows that a batch still runs.
type batchRunningObserver interface {
	batchRunning(label string, elapsed time.Duration)
}

// watchBatch reports a running batch to observers that show it, on every
// heartbeat, until the returned function is called.
//
// @implements req.testrunners.c8fee05cc23e
func watchBatch(reporter groupReporter, label string) func() {
	observer, shows := reporter.observer.(batchRunningObserver)
	if !shows {
		return func() {}
	}
	ticks, stopTicks := batchHeartbeat()
	started := now()
	done, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-done:
				return
			case <-ticks:
				observer.batchRunning(label, now().Sub(started))
			}
		}
	}()
	return func() {
		stopTicks()
		close(done)
		<-finished
	}
}

// batchCancelGrace is how long a cancelled batch's process group has to end
// after SIGTERM before it gets SIGKILL.
var batchCancelGrace = 2 * time.Second

// signalProcessGroup sends a signal to a process group; tests replace it.
var signalProcessGroup = func(pid int, signal syscall.Signal) error {
	return syscall.Kill(-pid, signal)
}

// stopOnCancel watches a cancel context while a batch runs. On cancellation
// it sends SIGTERM to the batch's process group and, when the group still
// exists after the grace period, SIGKILL. The returned function ends the
// watch once the batch's process has ended.
//
// @implements req.languageserver.e3ab377dc59f
func stopOnCancel(cancel context.Context, pid int) func() {
	ended := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		select {
		case <-ended:
			return
		case <-cancel.Done():
		}
		if pid <= 0 || signalProcessGroup(pid, syscall.SIGTERM) != nil {
			return
		}
		deadline := time.After(batchCancelGrace)
		for signalProcessGroup(pid, 0) == nil {
			select {
			case <-deadline:
				_ = signalProcessGroup(pid, syscall.SIGKILL)
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	return func() {
		close(ended)
		<-finished
	}
}
