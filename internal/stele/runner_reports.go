package stele

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// reportRunner reports whether a runner writes its results to a JSON report
// file instead of streaming them.
func reportRunner(runner string) bool {
	return runner == vitestRunner || runner == jestRunner || runner == playwrightRunner || runner == swiftRunner ||
		runner == xcodebuildRunner || runner == gradleRunner
}

// commandWith starts a batch's configured command with extra arguments.
func commandWith(batch testBatch, arguments ...string) *exec.Cmd {
	command := exec.Command(batch.prefix[0], append(slices.Clone(batch.prefix[1:]), arguments...)...)
	command.Dir = batch.directory
	command.Env = configuredEnvironment(batch)
	return command
}

// configuredEnvironment is the environment of a configured runner's process:
// the Node test environment, the entry's env in name order, and the test
// file and exact selectors of the batch, for wrapper commands.
//
// @implements req.testrunners.0531332303eb
func configuredEnvironment(batch testBatch) []string {
	environment := nodeTestEnvironment()
	for _, name := range slices.Sorted(maps.Keys(batch.env)) {
		environment = append(environment, name+"="+batch.env[name])
	}
	if batch.files != nil {
		return batch.cwdEnvironment(environment)
	}
	names, _ := json.Marshal(batch.names())
	return append(environment, "STELE_TEST_FILE="+batch.path, "STELE_TEST_NAMES="+string(names))
}

// vitestBatchCommand runs the selected tests of one Vitest file and writes
// the JSON report to the batch's report file.
//
// @implements req.testrunners.2f5502b6599c
func vitestBatchCommand(batch testBatch) *exec.Cmd {
	arguments := append(batch.fileArguments(), "-t", vitestNamePattern(batch.names()),
		"--reporter=json", "--outputFile="+batch.report)
	return commandWith(batch, arguments...)
}

// vitestTitleSeparator matches where Vitest joins titles in the full name it
// filters by: a space before Vitest 4, and " > " since.
const vitestTitleSeparator = `(?: > | )`

// vitestNamePattern matches every test whose full name equals a selector or
// continues it with further titles, whichever separator the Vitest version
// joins titles with. Vitest 1 prefixes full names with a space for the file's
// unnamed suite.
func vitestNamePattern(names []string) string {
	alternatives := make([]string, 0, len(names))
	for _, name := range names {
		alternatives = append(alternatives, quotedWords(name, vitestTitleSeparator))
	}
	return "^ ?(?:" + strings.Join(alternatives, "|") + ")(?:" + vitestTitleSeparator + ".*)?$"
}

// quotedWords quotes the space-separated words of a selector and joins them
// with a pattern.
func quotedWords(name, separator string) string {
	words := strings.Split(name, " ")
	for index, word := range words {
		words[index] = regexp.QuoteMeta(word)
	}
	return strings.Join(words, separator)
}

// jestBatchCommand runs the selected tests of one Jest file, by its exact
// path, and writes the JSON report to the batch's report file.
//
// @implements req.testrunners.c4fe4e659212
func jestBatchCommand(batch testBatch) *exec.Cmd {
	arguments := append([]string{"--runTestsByPath"}, batch.fileArguments()...)
	arguments = append(arguments, "--testNamePattern", jestNamePattern(batch.names()),
		"--json", "--outputFile", batch.report, "--ci", "--watchAll=false")
	return commandWith(batch, arguments...)
}

// jestNamePattern matches every test whose full name, its describe titles
// and its own title joined by spaces, equals a selector or continues it.
func jestNamePattern(names []string) string {
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, regexp.QuoteMeta(name))
	}
	return "^(?:" + strings.Join(quoted, "|") + ")(?: .*)?$"
}

// playwrightBatchCommand runs the selected tests of one Playwright file and
// writes the JSON report to the batch's report file.
//
// @implements req.testrunners.a99f6574e9e0
func playwrightBatchCommand(batch testBatch) *exec.Cmd {
	files := []string{playwrightFilePattern(batch.file)}
	if batch.files != nil {
		files = nil
		for _, file := range batch.files {
			files = append(files, playwrightFilePattern(file.absolute))
		}
	}
	files = append(files, "--grep", playwrightGrepPattern(batch.names()), "--reporter=json")
	command := commandWith(batch, files...)
	command.Env = append(command.Env, "PLAYWRIGHT_JSON_OUTPUT_FILE="+batch.report)
	return command
}

// playwrightFilePattern matches exactly one test file, by its absolute path
// and, when it differs, the path with symbolic links resolved.
func playwrightFilePattern(file string) string {
	paths := []string{regexp.QuoteMeta(file)}
	if resolved, err := filepath.EvalSymlinks(file); err == nil && resolved != file {
		paths = append(paths, regexp.QuoteMeta(resolved))
	}
	return "^(?:" + strings.Join(paths, "|") + ")$"
}

// playwrightGrepPattern matches the grep title of every test whose title
// path equals a selector or continues it. Playwright's grep title joins the
// project, file, describe, and test titles and their tags with spaces, so
// tags may follow every word.
func playwrightGrepPattern(names []string) string {
	alternatives := make([]string, 0, len(names))
	for _, name := range names {
		alternatives = append(alternatives, quotedWords(name, `(?: @\S+)* `))
	}
	return "(?:^| )(?:" + strings.Join(alternatives, "|") + ")(?: |$)"
}

// reportedTest is one test of a JSON report: its title path without the file
// and unnamed suites, its status, and its attachment files.
type reportedTest struct {
	titles      []string
	status      string
	attachments []TestAttachment
}

// Statuses of a reported test.
const (
	reportPassed  = "passed"
	reportFailed  = "failed"
	reportSkipped = "skipped"
)

// reportBatchReader reads the JSON report of a Vitest or Playwright batch
// once its process ended; the output lines only feed the report's tail.
type reportBatchReader struct {
	batch testBatch
	done  bool
}

func (reader *reportBatchReader) read(line string) batchLine {
	return batchLine{display: line, shown: true}
}

func (reader *reportBatchReader) completed() bool {
	return reader.done
}

// finish reads the batch's report and returns the result of every selector
// that matched a reported test.
func (reader *reportBatchReader) finish() []batchLine {
	content, err := os.ReadFile(reader.batch.report)
	if err != nil {
		return nil
	}
	if reader.batch.files != nil {
		return reader.finishCwd(content)
	}
	var tests []reportedTest
	switch reader.batch.runner {
	case vitestRunner:
		tests, reader.done = readVitestReport(content, reader.batch.file)
	case jestRunner:
		tests, reader.done = readJestReport(content, reader.batch.file)
	default:
		tests, reader.done = readPlaywrightReport(content, reader.batch)
	}
	lines := make([]batchLine, 0)
	for _, name := range reader.batch.names() {
		if line, found := selectorResult(name, tests); found {
			lines = append(lines, line)
		}
	}
	return lines
}

// selectorResult decides a selector's result from the reported tests whose
// title path equals it or continues it: failed when one failed, passed when
// one passed, and skipped otherwise.
func selectorResult(name string, tests []reportedTest) (batchLine, bool) {
	line := batchLine{name: name}
	statuses := make(map[string]bool)
	for _, test := range tests {
		if !titlePathSelects(test.titles, name) {
			continue
		}
		line.found = true
		statuses[test.status] = true
		for _, attachment := range test.attachments {
			if !slices.Contains(line.attachments, attachment) {
				line.attachments = append(line.attachments, attachment)
			}
		}
	}
	switch {
	case statuses[reportFailed]:
		line.result = exactResult{executed: true}
	case statuses[reportPassed]:
		line.result = exactResult{passed: true, executed: true}
	default:
		line.result = exactResult{executed: true, err: errTestSkipped}
	}
	return line, line.found
}

// titlePathSelects reports whether a selector names a title path or one of
// its describe blocks: the selector equals the titles, or a leading part of
// them, joined by spaces.
//
// @implements req.testrunners.b2de2f9c99c0 Match selectors against reported title paths
func titlePathSelects(titles []string, selector string) bool {
	for count := 1; count <= len(titles); count++ {
		if strings.Join(titles[:count], " ") == selector {
			return true
		}
	}
	return false
}

// vitestReport is the part of Vitest's JSON report that Stele reads.
type vitestReport struct {
	TestResults []struct {
		Name             string `json:"name"`
		Message          string `json:"message"`
		AssertionResults []struct {
			AncestorTitles []string `json:"ancestorTitles"`
			Title          string   `json:"title"`
			Status         string   `json:"status"`
		} `json:"assertionResults"`
	} `json:"testResults"`
}

// readVitestReport returns the tests of one file from a Vitest JSON report,
// and whether the file ran to its end: it is listed without a file error.
func readVitestReport(content []byte, file string) ([]reportedTest, bool) {
	var report vitestReport
	if json.Unmarshal(content, &report) != nil {
		return nil, false
	}
	return report.fileTests(file)
}

func (report vitestReport) fileTests(file string) ([]reportedTest, bool) {
	for _, result := range report.TestResults {
		if !sameFile(result.Name, file) {
			continue
		}
		tests := make([]reportedTest, 0, len(result.AssertionResults))
		for _, assertion := range result.AssertionResults {
			titles := withoutEmptyTitles(append(slices.Clone(assertion.AncestorTitles), assertion.Title))
			tests = append(tests, reportedTest{titles: titles, status: vitestStatus(assertion.Status)})
		}
		return tests, result.Message == ""
	}
	return nil, false
}

// jestReport is the part of Jest's JSON report that Stele reads.
type jestReport struct {
	TestResults []struct {
		Name             string          `json:"name"`
		Message          string          `json:"message"`
		TestExecError    json.RawMessage `json:"testExecError"`
		AssertionResults []struct {
			AncestorTitles []string `json:"ancestorTitles"`
			Title          string   `json:"title"`
			Status         string   `json:"status"`
		} `json:"assertionResults"`
	} `json:"testResults"`
}

// readJestReport returns the tests of one file from a Jest JSON report, and
// whether the file ran: it is listed without an execution error, and a
// failure message comes with test results. Jest reports a file that could
// not run as failed with a message and no test results.
//
// @implements req.testrunners.c4fe4e659212
func readJestReport(content []byte, file string) ([]reportedTest, bool) {
	var report jestReport
	if json.Unmarshal(content, &report) != nil {
		return nil, false
	}
	return report.fileTests(file)
}

func (report jestReport) fileTests(file string) ([]reportedTest, bool) {
	for _, result := range report.TestResults {
		if !sameFile(result.Name, file) {
			continue
		}
		tests := make([]reportedTest, 0, len(result.AssertionResults))
		for _, assertion := range result.AssertionResults {
			titles := withoutEmptyTitles(append(slices.Clone(assertion.AncestorTitles), assertion.Title))
			tests = append(tests, reportedTest{titles: titles, status: vitestStatus(assertion.Status)})
		}
		executionError := len(result.TestExecError) > 0 && string(result.TestExecError) != "null"
		return tests, !executionError && (result.Message == "" || len(tests) > 0)
	}
	return nil, false
}

// vitestStatus maps a Vitest or Jest test status to a reported status: any
// status but passed and failed, such as skipped, pending, or todo, is a skip.
func vitestStatus(status string) string {
	switch status {
	case reportPassed, reportFailed:
		return status
	default:
		return reportSkipped
	}
}

// sameFile reports whether a reported path names a file, directly or after
// resolving symbolic links.
func sameFile(reported, file string) bool {
	if reported == file {
		return true
	}
	left, leftErr := filepath.EvalSymlinks(reported)
	right, rightErr := filepath.EvalSymlinks(file)
	return leftErr == nil && rightErr == nil && left == right
}

func withoutEmptyTitles(values []string) []string {
	return slices.DeleteFunc(values, func(value string) bool { return value == "" })
}

// playwrightSuite is a file or describe suite of Playwright's JSON report.
type playwrightSuite struct {
	Title string `json:"title"`
	File  string `json:"file"`
	Specs []struct {
		Title string `json:"title"`
		Tests []struct {
			Status  string `json:"status"`
			Results []struct {
				Attachments []struct {
					Name        string `json:"name"`
					ContentType string `json:"contentType"`
					Path        string `json:"path"`
				} `json:"attachments"`
			} `json:"results"`
		} `json:"tests"`
	} `json:"specs"`
	Suites []playwrightSuite `json:"suites"`
}

// playwrightReport is the part of Playwright's JSON report that Stele reads.
type playwrightReport struct {
	Config struct {
		RootDir string `json:"rootDir"`
	} `json:"config"`
	Suites []playwrightSuite `json:"suites"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// readPlaywrightReport returns the tests of a batch's file from a Playwright
// JSON report, in every project, and whether the run ended without an error
// other than finding no test.
func readPlaywrightReport(content []byte, batch testBatch) ([]reportedTest, bool) {
	var report playwrightReport
	if json.Unmarshal(content, &report) != nil {
		return nil, false
	}
	return report.fileTests(batch)
}

func (report playwrightReport) fileTests(batch testBatch) ([]reportedTest, bool) {
	completed := true
	for _, reportError := range report.Errors {
		if !strings.HasPrefix(reportError.Message, "Error: No tests found") {
			completed = false
		}
	}
	roots := []string{batch.root}
	if resolved, err := filepath.EvalSymlinks(batch.root); err == nil && resolved != batch.root {
		roots = append(roots, resolved)
	}
	tests := make([]reportedTest, 0)
	for _, suite := range report.Suites {
		if batch.matchesPlaywrightFile(report.Config.RootDir, suite.File) {
			tests = appendPlaywrightTests(tests, suite, nil, roots)
		}
	}
	return tests, completed
}

// repositoryAttachment returns the repository-relative path of an attachment
// file below one of the root's spellings, or false.
func repositoryAttachment(roots []string, file string) (string, bool) {
	for _, root := range roots {
		if relative, err := relativePath(root, file); err == nil && filepath.IsLocal(relative) {
			return filepath.ToSlash(relative), true
		}
	}
	return "", false
}

// appendPlaywrightTests adds the tests of a suite and its describe suites,
// below the given describe titles; file suites add no title.
func appendPlaywrightTests(tests []reportedTest, suite playwrightSuite, titles, roots []string) []reportedTest {
	for _, spec := range suite.Specs {
		for _, test := range spec.Tests {
			reported := reportedTest{titles: withoutEmptyTitles(append(slices.Clone(titles), spec.Title))}
			switch test.Status {
			case "expected", "flaky":
				reported.status = reportPassed
			case "unexpected":
				reported.status = reportFailed
			default:
				reported.status = reportSkipped
			}
			for _, result := range test.Results {
				for _, attachment := range result.Attachments {
					relative, below := repositoryAttachment(roots, attachment.Path)
					if !below {
						continue
					}
					reported.attachments = append(reported.attachments, TestAttachment{
						Name: attachment.Name, ContentType: attachment.ContentType, Path: relative,
					})
				}
			}
			tests = append(tests, reported)
		}
	}
	for _, child := range suite.Suites {
		childTitles := withoutEmptyTitles(append(slices.Clone(titles), child.Title))
		tests = appendPlaywrightTests(tests, child, childTitles, roots)
	}
	return tests
}
