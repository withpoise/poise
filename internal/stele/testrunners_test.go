package stele

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// mustRunners parses a runners array or fails the test.
func mustRunners(t *testing.T, raw string) *testRunners {
	t.Helper()
	runners, err := parseTestRunners(json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	return runners
}

// @verifies scn.testrunners.55900629ded0.unit
func TestParseTestRunnersRejectsInvalidEntries(t *testing.T) {
	for _, test := range []struct {
		raw, problem string
	}{
		{`{}`, "runners must be an array of runner entries"},
		{`[{"runner":"vitest","match":["a/*.ts"],"watch":true}]`, `runners[0]: unknown field "watch"`},
		{
			`[{"runner":"vitest","match":["a/*.ts"]},{"runner":"mocha","match":["b"]}]`,
			`runners[1]: unsupported runner "mocha"; supported runners: jest, node, playwright, vitest`,
		},
		{`[{"runner":"node"}]`, "runners[0]: match must list at least one glob pattern"},
		{`[{"runner":"node","match":["a"],"command":[]}]`, "command must list the program and its arguments"},
		{`[{"runner":"node","match":["a"],"command":[" "]}]`, "command must list the program and its arguments"},
		{`[{"runner":"node","match":["a"],"markers":["x"]}]`, `markers need "cwd": "package"`},
		{
			`[{"runner":"node","match":["a"],"cwd":"package","markers":[]}]`,
			"markers must list at least one file name",
		},
		{`[{"runner":"node","match":["a"],"cwd":"package","markers":["a/b"]}]`, `marker "a/b" must be a file name`},
		{`[{"runner":"node","match":["a"],"cwd":"/abs"}]`, `cwd "/abs" must be root, package, or a directory`},
		{`[{"runner":"node","match":["a"],"cwd":"../up"}]`, `cwd "../up" must be root, package`},
		{`[{"runner":"node","match":["a"],"cwd":".."}]`, `cwd ".." must be root, package`},
		{`[{"runner":"node","match":["a"],"cwd":"a\\b"}]`, `must be root, package`},
		{`[{"runner":"node","match":["/abs/*.ts"]}]`, `invalid match pattern "/abs/*.ts": use a slash-separated`},
		{`[{"runner":"node","match":["a/{b,**x}/c.ts"]}]`, `invalid match pattern "a/{b,**x}/c.ts": ` +
			"`**` must be a whole path segment"},
	} {
		_, err := parseTestRunners(json.RawMessage(test.raw))
		if err == nil || !strings.HasPrefix(err.Error(), "invalid runners in stele.config.json: ") ||
			!strings.Contains(err.Error(), test.problem) {
			t.Errorf("parseTestRunners(%s) = %v, want %q", test.raw, err, test.problem)
		}
	}
	for _, raw := range []string{"", `[]`} {
		if runners, err := parseTestRunners(json.RawMessage(raw)); err != nil || runners.entryFor("a.ts") != nil {
			t.Errorf("parseTestRunners(%q) = %v, %v", raw, runners, err)
		}
	}
	runners := mustRunners(t, `[{"runner":"playwright","match":["e2e/**/*.spec.ts"],"cwd":"e2e",`+
		`"command":["node","e2e/run.mts"]},{"runner":"node","match":["x"],"cwd":"root"},`+
		`{"runner":"vitest","match":["y"],"cwd":"package","markers":["package.json"]}]`)
	if len(runners.entries) != 3 {
		t.Fatalf("entries = %#v", runners.entries)
	}

	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","change":"example",`+
		`"runners":[{"runner":"mocha","match":["**/*.test.ts"]}]}`)
	for _, command := range [][]string{{"verify"}, {"test"}, {"check"}} {
		code, _, stderr := runCommand(t, append(command, "--root", root)...)
		if code != 2 || !strings.Contains(stderr, `invalid runners in stele.config.json: runners[0]: `+
			`unsupported runner "mocha"`) {
			t.Errorf("%v exit code = %d, stderr %q", command, code, stderr)
		}
	}
	writeFixture(t, root, "stele.config.json", `{"runners":`)
	if configuredTestRunners(diskFiles{}, root) != nil {
		t.Fatal("an unreadable configuration must have no runners")
	}
}

func TestRunnerGlobsExpandBraces(t *testing.T) {
	runners := mustRunners(t, `[{"runner":"vitest","match":["apps/**/*.test.{ts,tsx}","packages/{a,b}/x.test.ts"]},`+
		`{"runner":"node","match":["**/*.spec.ts"]}]`)
	for file, want := range map[string]string{
		"apps/web/src/a.test.ts":   vitestRunner,
		"apps/web/src/a.test.tsx":  vitestRunner,
		"apps/a.test.mts":          "",
		"packages/b/x.test.ts":     vitestRunner,
		"packages/c/x.test.ts":     "",
		"tools/deep/check.spec.ts": nodeRunner,
	} {
		got := ""
		if entry := runners.entryFor(file); entry != nil {
			got = entry.config.Runner
		}
		if got != want {
			t.Errorf("entryFor(%s) = %q, want %q", file, got, want)
		}
	}
	if !runners.titlePaths("apps/a.test.ts") || runners.titlePaths("x/y.spec.ts") || runners.titlePaths("z.ts") {
		t.Fatal("only Vitest and Playwright files are named by their title path")
	}
	if got := runners.scanRoots(); !slices.Equal(got, []string{".", "apps", "packages/a", "packages/b"}) {
		t.Fatalf("scanRoots = %v", got)
	}
	var none *testRunners
	if none.scanRoots() != nil || none.titlePaths("a.ts") {
		t.Fatal("a project without runners has no runner folders")
	}
}

// planOne plans one selected test and returns its batch or settled result.
func planOne(t *testing.T, root, path, selector string) (testBatch, exactResult, bool) {
	t.Helper()
	plan := planTestBatches(root, []testGroup{selectedGroup(path, selector)})
	if len(plan.batches) == 1 {
		return plan.batches[0], exactResult{}, true
	}
	return testBatch{}, plan.settled[0].result, false
}

// @verifies scn.testrunners.899405d30eff.unit
func TestFirstMatchingRunnerEntryWins(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"runners":[`+
		`{"runner":"vitest","match":["packages/**/*.test.ts"],"command":["pnpm","exec","vitest","run"]},`+
		`{"runner":"node","match":["packages/**"]}]}`)
	writeFixture(t, root, "packages/cart/package.json", "{}")
	batch, _, batched := planOne(t, root, "packages/cart/src/cart.test.ts", "Cart adds")
	if !batched || batch.runner != vitestRunner {
		t.Fatalf("batch = %#v", batch)
	}
	batch.report = "/tmp/report.json"
	want := []string{
		"pnpm", "exec", "vitest", "run", "src/cart.test.ts", "-t",
		`^ ?(?:Cart(?: > | )adds)(?:(?: > | ).*)?$`, "--reporter=json", "--outputFile=/tmp/report.json",
	}
	if command := batch.command(); !slices.Equal(command.Args, want) ||
		command.Dir != filepath.Join(root, "packages", "cart") {
		t.Fatalf("command = %q in %s", command.Args, command.Dir)
	}
	batch, _, _ = planOne(t, root, "packages/cart/src/cart.spec.ts", "adds")
	if batch.runner != nodeRunner || batch.directory != root ||
		strings.Join(batch.command().Args, " ") != `node --test --test-reporter=tap --test-name-pattern=^(adds)$ `+
			`packages/cart/src/cart.spec.ts` {
		t.Fatalf("second entry = %#v", batch)
	}
}

// @verifies scn.testrunners.282f769e4f80.unit
func TestBuiltInNodeRunnerIsUnchanged(t *testing.T) {
	want := `node --test --test-reporter=tap --test-name-pattern=^(a\.b|x)$ tests/a.test.mts`
	for _, config := range []string{"", `{"runners":[{"runner":"vitest","match":["apps/**/*.test.ts"]}]}`} {
		root := fixtureRoot(t)
		if config != "" {
			writeFixture(t, root, "stele.config.json", config)
		}
		plan := planTestBatches(root, []testGroup{
			selectedGroup("tests/a.test.mts", "x"), selectedGroup("tests/a.test.mts", "a.b"),
			selectedGroup("tests/b.test.tsx", "y"),
		})
		command := plan.batches[0].command()
		if len(plan.batches) != 1 || strings.Join(command.Args, " ") != want || command.Dir != root ||
			plan.batches[0].prefix != nil {
			t.Fatalf("config %q: command = %q in %s", config, command.Args, command.Dir)
		}
		if !errors.Is(plan.settled[0].result.err, errUnsupportedTestExtension) {
			t.Fatalf("config %q: a .tsx file without a runner = %#v", config, plan.settled)
		}
	}
}

// @verifies scn.testrunners.a64bfc9970c4.unit
func TestRunnerWorkingDirectories(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"runners":[`+
		`{"runner":"vitest","match":["packages/**/*.test.ts"],"cwd":"package"},`+
		`{"runner":"vitest","match":["libs/**/*.test.ts"]},`+
		`{"runner":"playwright","match":["e2e/**/*.spec.ts"]},`+
		`{"runner":"playwright","match":["qa/**/*.spec.ts"],"cwd":"qa/config"},`+
		`{"runner":"node","match":["tools/**/*.test.ts"],"cwd":"package","markers":["deno.json"],`+
		`"command":["node","--import","tsx","--test"]},`+
		`{"runner":"node","match":["scripts/**/*.test.tsx"]}]}`)
	writeFixture(t, root, "packages/cart/package.json", "{}")
	writeFixture(t, root, "packages/cart/vitest.config.ts", "")
	writeFixture(t, root, "libs/core/vite.config.mts", "")
	writeFixture(t, root, "e2e/playwright.config.ts", "")
	writeFixture(t, root, "e2e/apps/web/journeys/package.json", "{}")
	writeFixture(t, root, "tools/lint/deno.json", "{}")
	for _, test := range []struct {
		path, directory, target string
	}{
		{"packages/cart/src/cart.test.ts", "packages/cart", "src/cart.test.ts"},
		{"libs/core/src/deep/core.test.ts", "libs/core", "src/deep/core.test.ts"},
		{"e2e/apps/web/journeys/pay.spec.ts", "e2e", "apps/web/journeys/pay.spec.ts"},
		{"qa/flows/pay.spec.ts", "qa/config", "../flows/pay.spec.ts"},
		{"tools/lint/rules/rule.test.ts", "tools/lint", "rules/rule.test.ts"},
		{"packages/none.test.ts", ".", "packages/none.test.ts"},
	} {
		batch, result, batched := planOne(t, root, test.path, "name")
		if !batched || batch.directory != filepath.Join(root, test.directory) || batch.target != test.target {
			t.Errorf("%s: batch %#v, %#v", test.path, batch, result)
		}
	}
	batch, _, _ := planOne(t, root, "tools/lint/rules/rule.test.ts", "name")
	if got := strings.Join(batch.command().Args, " "); got !=
		"node --import tsx --test --test-reporter=tap --test-name-pattern=^(name)$ rules/rule.test.ts" {
		t.Fatalf("configured node command = %s", got)
	}
	_, result, batched := planOne(t, root, "scripts/ui/button.test.tsx", "name")
	if batched || !errors.Is(result.err, errUnsupportedTestExtension) ||
		!strings.Contains(result.err.Error(), "the node runner supports .mts, .ts") {
		t.Fatalf("a .tsx file of the node runner = %v", result.err)
	}
	if got := nearestMarkedDirectory(root, "/", []string{"no-such-marker"}); got != root {
		t.Fatalf("a folder outside the root = %s", got)
	}
}

// @verifies scn.testrunners.9ad39f3ab13d.unit
func TestPlaywrightRunsThroughAWrapperCommand(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"runners":[{"runner":"playwright","match":["e2e/**/*.spec.ts"],`+
		`"cwd":"e2e","command":["node","tooling/with-stack.mts","--app","web"]}]}`)
	batch, _, _ := planOne(t, root, "e2e/apps/web/checkout.spec.ts", "Checkout pays")
	batch.report = "/tmp/report.json"
	command := batch.command()
	file := filepath.Join(root, "e2e", "apps", "web", "checkout.spec.ts")
	want := []string{
		"node", "tooling/with-stack.mts", "--app", "web", playwrightFilePattern(file), "--grep",
		`(?:^| )(?:Checkout(?: @\S+)* pays)(?: |$)`, "--reporter=json",
	}
	if !slices.Equal(command.Args, want) || command.Dir != filepath.Join(root, "e2e") ||
		!slices.Contains(command.Env, "PLAYWRIGHT_JSON_OUTPUT_FILE=/tmp/report.json") ||
		!slices.Contains(command.Env, "STELE_CHILD_TEST=1") {
		t.Fatalf("command = %q in %s", command.Args, command.Dir)
	}
	if !strings.HasPrefix(want[4], "^(?:"+regexp.QuoteMeta(file)) {
		t.Fatalf("file pattern = %s", want[4])
	}
}

func TestPlaywrightFilePatternNamesBothSpellings(t *testing.T) {
	directory := fixtureRoot(t)
	writeFixture(t, directory, "a.spec.ts", "")
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(fixtureRoot(t), "link")
	if err := os.Symlink(resolved, link); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(link, "a.spec.ts")
	want := `^(?:` + regexp.QuoteMeta(file) + `|` + regexp.QuoteMeta(filepath.Join(resolved, "a.spec.ts")) + `)$`
	if got := playwrightFilePattern(file); got != want {
		t.Fatalf("pattern = %s, want %s", got, want)
	}
	missing := filepath.Join(resolved, "missing.spec.ts")
	if got := playwrightFilePattern(missing); got != "^(?:"+regexp.QuoteMeta(missing)+")$" {
		t.Fatalf("pattern of a missing file = %s", got)
	}
	if !sameFile(file, filepath.Join(resolved, "a.spec.ts")) || sameFile(missing, file) || !sameFile(file, file) {
		t.Fatal("sameFile")
	}
}

func TestTitlePathPatterns(t *testing.T) {
	if got := vitestNamePattern([]string{"a.b c", "d"}); got != `^ ?(?:a\.b(?: > | )c|d)(?:(?: > | ).*)?$` {
		t.Fatalf("vitest pattern = %s", got)
	}
	if got := playwrightGrepPattern([]string{"a  b"}); got != `(?:^| )(?:a(?: @\S+)* (?: @\S+)* b)(?: |$)` {
		t.Fatalf("playwright pattern = %s", got)
	}
	for _, test := range []struct {
		titles   []string
		selector string
		want     bool
	}{
		{[]string{"Cart", "adds"}, "Cart adds", true},
		{[]string{"Cart", "adds"}, "Cart", true},
		{[]string{"Cart adds"}, "Cart", false},
		{[]string{"Cart", "adds twice"}, "Cart adds", false},
		{nil, "", false},
	} {
		if got := titlePathSelects(test.titles, test.selector); got != test.want {
			t.Errorf("titlePathSelects(%q, %q) = %v", test.titles, test.selector, got)
		}
	}
}

// reportBatch is a Vitest or Playwright batch of the given selectors whose
// report file holds the given content.
func reportBatch(t *testing.T, runner, report string, names ...string) testBatch {
	t.Helper()
	root := fixtureRoot(t)
	batch := testBatch{
		runner: runner, root: root, file: filepath.Join(root, "e2e", "a.spec.ts"),
		report: filepath.Join(root, "report.json"),
	}
	for _, name := range names {
		batch.groups = append(batch.groups, selectedGroup("e2e/a.spec.ts", name))
	}
	if report != "" {
		writeFixture(t, root, "report.json", strings.ReplaceAll(report, "ROOT", root))
	}
	return batch
}

// finishedResults reads a report batch's results by name.
func finishedResults(batch testBatch) (map[string]batchLine, bool) {
	reader := newBatchReader(batch)
	if line := reader.read("progress"); line.found || line.display != "progress" || !line.shown {
		panic("report output lines only feed the tail")
	}
	results := map[string]batchLine{}
	finisher, reports := reader.(batchFinisher)
	if !reports {
		panic("a report batch reader finishes from its report")
	}
	for _, line := range finisher.finish() {
		results[line.name] = line
	}
	return results, reader.completed()
}

func TestReadVitestReports(t *testing.T) {
	report := `{"testResults":[{"name":"ROOT/other.test.ts","message":"","assertionResults":[
		{"ancestorTitles":[],"title":"passes","status":"failed"}]},
		{"name":"ROOT/e2e/a.spec.ts","message":"","assertionResults":[
		{"ancestorTitles":[""],"title":"passes","status":"passed"},
		{"ancestorTitles":["Cart"],"title":"fails","status":"failed"},
		{"ancestorTitles":["Cart"],"title":"skips","status":"skipped"},
		{"ancestorTitles":["Cart"],"title":"waits","status":"todo"},
		{"ancestorTitles":["Cart"],"title":"pending","status":"pending"},
		{"ancestorTitles":["Totals"],"title":"sums","status":"passed"},
		{"ancestorTitles":["Totals"],"title":"rounds","status":"skipped"}]}]}`
	results, completed := finishedResults(reportBatch(t, vitestRunner, report,
		"passes", "Cart fails", "Cart skips", "Cart waits", "Totals", "Cart", "missing"))
	want := map[string]exactResult{
		"passes":     {passed: true, executed: true},
		"Cart fails": {executed: true},
		"Cart skips": {executed: true, err: errTestSkipped},
		"Cart waits": {executed: true, err: errTestSkipped},
		"Totals":     {passed: true, executed: true},
		"Cart":       {executed: true},
	}
	if !completed || len(results) != len(want) {
		t.Fatalf("results = %#v, completed %v", results, completed)
	}
	for name, result := range want {
		if results[name].result != result || !results[name].found {
			t.Errorf("%s = %#v, want %#v", name, results[name], result)
		}
	}
	for _, test := range []struct {
		report    string
		completed bool
	}{
		{"", false},
		{"not json", false},
		{`{"testResults":[{"name":"ROOT/other.test.ts","message":"","assertionResults":[]}]}`, false},
		{`{"testResults":[{"name":"ROOT/e2e/a.spec.ts","message":"boom","assertionResults":[]}]}`, false},
	} {
		results, completed := finishedResults(reportBatch(t, vitestRunner, test.report, "passes"))
		if completed != test.completed || len(results) != 0 {
			t.Errorf("report %q: results %#v, completed %v", test.report, results, completed)
		}
	}
}

// @verifies scn.testrunners.93c8b324bedb.unit
func TestReadPlaywrightReportsAndAttachments(t *testing.T) {
	report := `{"errors":[],"suites":[{"title":"other.spec.ts","file":"other.spec.ts","specs":[
		{"title":"pays","tests":[{"status":"unexpected","results":[]}]}]},
		{"title":"a.spec.ts","file":"a.spec.ts","specs":[
		{"title":"pays","tests":[
			{"status":"expected","results":[{"attachments":[
				{"name":"video","contentType":"video/webm","path":"ROOT/e2e/test-results/pays/video.webm"},
				{"name":"note","contentType":"text/plain"},
				{"name":"outside","contentType":"text/plain","path":"/elsewhere/trace.zip"}]}]},
			{"status":"flaky","results":[{"attachments":[
				{"name":"video","contentType":"video/webm","path":"ROOT/e2e/test-results/pays/video.webm"},
				{"name":"trace","path":"ROOT/e2e/test-results/pays/trace.zip"}]}]}]},
		{"title":"declines","tests":[{"status":"unexpected","results":[]},{"status":"expected","results":[]}]},
		{"title":"refunds","tests":[{"status":"skipped","results":[]}]}],
		"suites":[{"title":"Wallet","specs":[{"title":"tops up","tests":[{"status":"expected","results":[]}]}],
			"suites":[{"title":"","specs":[{"title":"spends","tests":[{"status":"skipped","results":[]}]}]}]}]}]}`
	results, completed := finishedResults(reportBatch(t, playwrightRunner, report,
		"pays", "declines", "refunds", "Wallet", "Wallet spends", "missing"))
	if !completed || len(results) != 5 {
		t.Fatalf("results = %#v, completed %v", results, completed)
	}
	for name, result := range map[string]exactResult{
		"pays":          {passed: true, executed: true},
		"declines":      {executed: true},
		"refunds":       {executed: true, err: errTestSkipped},
		"Wallet":        {passed: true, executed: true},
		"Wallet spends": {executed: true, err: errTestSkipped},
	} {
		if results[name].result != result {
			t.Errorf("%s = %#v, want %#v", name, results[name].result, result)
		}
	}
	wantAttachments := []TestAttachment{
		{Name: "video", ContentType: "video/webm", Path: "e2e/test-results/pays/video.webm"},
		{Name: "trace", Path: "e2e/test-results/pays/trace.zip"},
	}
	if !slices.Equal(results["pays"].attachments, wantAttachments) || len(results["declines"].attachments) != 0 {
		t.Fatalf("attachments = %#v", results["pays"].attachments)
	}

	for _, test := range []struct {
		report    string
		completed bool
	}{
		{"not json", false},
		{`{"errors":[{"message":"Error: No tests found.\nMake sure"}],"suites":[]}`, true},
		{`{"errors":[{"message":"Error: global setup failed"}],"suites":[]}`, false},
	} {
		results, completed := finishedResults(reportBatch(t, playwrightRunner, test.report, "pays"))
		if completed != test.completed || len(results) != 0 {
			t.Errorf("report %q: results %#v, completed %v", test.report, results, completed)
		}
	}

	// Attachments below the root's resolved spelling are repository files too.
	batch := reportBatch(t, playwrightRunner, "", "pays")
	resolved, err := filepath.EvalSymlinks(batch.root)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(fixtureRoot(t), "link")
	if err := os.Symlink(resolved, link); err != nil {
		t.Fatal(err)
	}
	batch.root, batch.file = link, filepath.Join(link, "e2e", "a.spec.ts")
	writeFixture(t, resolved, "report.json", `{"suites":[{"file":"a.spec.ts","specs":[{"title":"pays","tests":[`+
		`{"status":"expected","results":[{"attachments":[{"name":"shot","path":"`+
		filepath.Join(resolved, "e2e", "shot.png")+`"}]}]}]}]}]}`)
	results, _ = finishedResults(batch)
	if !slices.Equal(results["pays"].attachments, []TestAttachment{{Name: "shot", Path: "e2e/shot.png"}}) {
		t.Fatalf("attachments below the resolved root = %#v", results["pays"].attachments)
	}
}

func TestReportBatchesRecordAttachmentsAndReportDirectories(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"runners":[{"runner":"playwright","match":["e2e/*.spec.ts"],`+
		`"cwd":"root"}]}`)
	groups := []testGroup{selectedGroup("e2e/a.spec.ts", "pays"), selectedGroup("e2e/a.spec.ts", "declines")}
	original := startBatchProcess
	t.Cleanup(func() { startBatchProcess = original })
	var reportPath string
	startBatchProcess = func(command *exec.Cmd, _ io.Writer) (batchProcess, error) {
		for _, entry := range command.Env {
			if value, found := strings.CutPrefix(entry, "PLAYWRIGHT_JSON_OUTPUT_FILE="); found {
				reportPath = value
			}
		}
		report := `{"suites":[{"file":"e2e/a.spec.ts","specs":[` +
			`{"title":"pays","tests":[{"status":"expected","results":[{"attachments":[` +
			`{"name":"video","contentType":"video/webm","path":"` + filepath.Join(root, "e2e", "v.webm") + `"}]}]}]},` +
			`{"title":"declines","tests":[{"status":"unexpected","results":[]}]}]}]}`
		if err := os.WriteFile(reportPath, []byte(report), 0o600); err != nil {
			return batchProcess{}, err
		}
		return batchProcess{output: strings.NewReader("Running 2 tests\n"), wait: func() error {
			return errors.New("exit status 1")
		}}, nil
	}
	executions := runBatched(root, groups...)
	if got := reasonsOf(executions); !slices.Equal(got, []string{"passed:", "failed:test-process-failed"}) {
		t.Fatalf("outcomes = %v", got)
	}
	if !slices.Equal(executions[0].Attachments, []TestAttachment{
		{Name: "video", ContentType: "video/webm", Path: "e2e/v.webm"},
	}) || executions[1].Attachments != nil {
		t.Fatalf("attachments = %#v", executions)
	}
	if reportPath == "" || fileExists(reportPath) || fileExists(filepath.Dir(reportPath)) {
		t.Fatalf("the report folder %q was not removed", reportPath)
	}

	originalDirectory := makeReportDirectory
	t.Cleanup(func() { makeReportDirectory = originalDirectory })
	makeReportDirectory = func(string, string) (string, error) { return "", errors.New("no temporary folder") }
	_, incomplete := executeTestGroups(root, groups, "", silentProgress{}, ParsedSpecs{})
	if len(incomplete) != 1 || incomplete[0].status != "no temporary folder" {
		t.Fatalf("incomplete = %#v", incomplete)
	}
}

// scanTestAnchors scans a project and returns its test anchors' selectors by
// scenario ID, "<none>" for an anchor without one.
func scanTestAnchors(t *testing.T, root string) map[string]string {
	t.Helper()
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	selectors := map[string]string{}
	for _, anchor := range anchors {
		if anchor.Kind == "test" {
			selectors[anchor.ID] = choose(anchor.Selector == nil, "<none>", pointerValue(anchor.Selector))
		}
	}
	return selectors
}

func wantSelectors(t *testing.T, got, want map[string]string) {
	t.Helper()
	for identity, selector := range want {
		if got[identity] != selector {
			t.Errorf("%s = %q, want %q", identity, got[identity], selector)
		}
	}
}

const titlePathRunners = `{"runners":[{"runner":"vitest","match":["tests/unit/**"]},` +
	`{"runner":"playwright","match":["tests/e2e/**"]},{"runner":"node","match":["tests/node/**"]}]}`

// @verifies scn.testrunners.e73d7c7f602e.unit
func TestTitlePathsNameNestedTests(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", titlePathRunners)
	writeFixture(t, root, "tests/unit/cart.test.tsx", `import { describe, it } from "vitest";
// @verifies scn.demo.000000000001
it("stands alone", () => {});
describe("Checkout", () => {
  describe.concurrent('Cart', () => {
    const labels = { title: "describe(\"Fake\", () => {" };
    // @verifies scn.demo.000000000002
    it("adds an item", () => { const nested = [(1), {a: [2]}]; });
    // @verifies scn.demo.000000000003
    await it(`+"`"+`removes an item`+"`"+`, async () => {});
  });
  /* describe("Commented", () => { */
  // @verifies scn.demo.000000000004
  it("pays", () => {});
});
describe("Receipt", () => { it("prints", () => {}); });
// @verifies scn.demo.000000000005
it("follows", () => {
  const text = `+"`"+`${ { describe: "x" }.describe } (`+"`"+`;
});
// @verifies scn.demo.000000000006
test("runs last", () => {});
`)
	wantSelectors(t, scanTestAnchors(t, root), map[string]string{
		"scn.demo.000000000001": "stands alone",
		"scn.demo.000000000002": "Checkout Cart adds an item",
		"scn.demo.000000000003": "Checkout Cart removes an item",
		"scn.demo.000000000004": "Checkout pays",
		"scn.demo.000000000005": "follows",
		"scn.demo.000000000006": "runs last",
	})
}

// @verifies scn.testrunners.fdbb5ad11325.unit
func TestTitlePathsAnchorDescribeBlocks(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", titlePathRunners)
	writeFixture(t, root, "tests/e2e/checkout.spec.ts", `import { test } from "@playwright/test";
// @verifies scn.demo.000000000001
test.describe("Checkout", { tag: "@smoke" }, () => {
  // @verifies scn.demo.000000000002
  test.describe.serial("Payment", () => {
    test.describe(() => {
      // @verifies scn.demo.000000000003
      test("pays @fast", async () => {});
    });
  });
  // @verifies scn.demo.000000000004
  test.describe(() => {});
});
// @verifies scn.demo.000000000005
void describe.only("Totals", () => {});
`)
	wantSelectors(t, scanTestAnchors(t, root), map[string]string{
		"scn.demo.000000000001": "Checkout",
		"scn.demo.000000000002": "Checkout Payment",
		"scn.demo.000000000003": "Checkout Payment pays @fast",
		"scn.demo.000000000004": "<none>",
		"scn.demo.000000000005": "Totals",
	})
}

// @verifies scn.testrunners.3928e42140d3.unit
func TestTitlePathsLeaveInexactBlocksUnresolved(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", titlePathRunners)
	writeFixture(t, root, "tests/unit/rows.test.ts", `import { describe, it } from "vitest";
describe.each(rows)("row %s", (row) => {
  // @verifies scn.demo.000000000001
  it("adds", () => {});
});
describe(`+"`"+`${name} suite`+"`"+`, () => {
  // @verifies scn.demo.000000000002
  it("removes", () => {});
});
// @verifies scn.demo.000000000003
describe(title, () => {});
test.describe.configure({ mode: "serial" });
// @verifies scn.demo.000000000004
it("after the blocks", () => {});
// @verifies scn.demo.000000000005
run("not a test");
`)
	wantSelectors(t, scanTestAnchors(t, root), map[string]string{
		"scn.demo.000000000001": "<none>",
		"scn.demo.000000000002": "<none>",
		"scn.demo.000000000003": "<none>",
		"scn.demo.000000000004": "after the blocks",
		"scn.demo.000000000005": "<none>",
	})
}

// @verifies scn.testrunners.891bc7efce2d.unit
func TestNodeTestFilesKeepTheirTitles(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", titlePathRunners)
	for _, file := range []string{"tests/node/cart.test.ts", "tests/cart.test.ts"} {
		writeFixture(t, root, file, `import { describe, it } from "node:test";
describe("Cart", () => {
  // @verifies scn.demo.00000000000`+choose(strings.Contains(file, "node"), "1", "2")+`
  it("adds an item", () => {});
});
`)
	}
	wantSelectors(t, scanTestAnchors(t, root), map[string]string{
		"scn.demo.000000000001": "adds an item",
		"scn.demo.000000000002": "adds an item",
	})
}

// @verifies scn.testrunners.96344d49ff15.unit
func TestRunnerFoldersAreScannedWithoutTestOutput(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"runners":[{"runner":"vitest","match":["apps/**/*.test.tsx"]},`+
		`{"runner":"node","match":["**/*.check.ts"]}]}`)
	writeFixture(t, root, "apps/web/src/cart.test.tsx", "describe(\"Cart\", () => {\n"+
		"  // @verifies scn.demo.000000000001\n  it(\"adds\", () => {});\n});\n")
	writeFixture(t, root, "apps/web/src/cart.ts", "// @implements req.demo.000000000001\nexport function add() {}\n")
	writeFixture(t, root, "apps/web/test-results/leak.test.tsx", "// @verifies scn.demo.000000000002\n"+
		"it(\"leaks\", () => {});\n")
	writeFixture(t, root, "apps/web/test-results/report.json", `{"run":1}`)
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, anchor := range anchors {
		found[anchor.ID] = anchor.Kind + ":" + anchor.Path + "#" + pointerValue(anchor.Selector)
	}
	want := map[string]string{
		"req.demo.000000000001": "code:apps/web/src/cart.ts#add",
		"scn.demo.000000000001": "test:apps/web/src/cart.test.tsx#Cart adds",
	}
	if len(found) != len(want) {
		t.Fatalf("anchors = %v", found)
	}
	for identity, location := range want {
		if found[identity] != location {
			t.Errorf("%s = %q, want %q", identity, found[identity], location)
		}
	}
	before, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "apps/web/test-results/report.json", `{"run":2}`)
	writeFixture(t, root, "apps/web/coverage/nested/out.json", `{}`)
	if after, _ := ComputeInputDigest(root); after != before {
		t.Fatal("test output changed the input digest")
	}
	writeFixture(t, root, "apps/web/src/cart.ts", "export function add() { return 1; }\n")
	if after, _ := ComputeInputDigest(root); after == before {
		t.Fatal("a source file of a runner folder is not an input")
	}
}

func TestTitlePathScansAreCachedPerNamingMode(t *testing.T) {
	test := anchorFile{path: "a.test.ts", kind: "test"}
	named := anchorFile{path: "a.test.ts", kind: "test", titlePaths: true}
	if test.cacheKind() != "test" || named.cacheKind() != "test+title-paths" {
		t.Fatalf("cache kinds = %q, %q", test.cacheKind(), named.cacheKind())
	}
}
