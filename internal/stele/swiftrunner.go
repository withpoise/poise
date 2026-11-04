package stele

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// swiftBatchDirectory is the working directory of a Swift test file's batch:
// for swift, the nearest folder with one of the entry's markers, by default
// Package.swift; for xcodebuild, the folder of the entry's project or
// workspace, or the root; and the configured cwd when the entry sets one.
func swiftBatchDirectory(repo repoFiles, root string, entry *testRunnerEntry, file string) string {
	switch cwd := entry.config.Cwd; {
	case cwd == runnerCwdRoot:
		return root
	case cwd != "" && cwd != runnerCwdPackage:
		return filepath.Join(root, filepath.FromSlash(cwd))
	case entry.config.Runner == swiftRunner || cwd == runnerCwdPackage:
		markers := choose2(entry.config.Markers != nil, entry.config.Markers, runnerDefaults[swiftRunner].markers)
		return nearestMarkedFolder(repo, root, filepath.Dir(filepath.Join(root, filepath.FromSlash(file))), markers)
	}
	container := entry.config.Project
	if container == nil {
		container = entry.config.Workspace
	}
	if container == nil {
		return root
	}
	return filepath.Dir(filepath.Join(root, filepath.FromSlash(*container)))
}

// nearestMarkedFolder returns the nearest folder from a folder up to the root
// that holds one of the markers, or the root, reading through repo.
func nearestMarkedFolder(repo repoFiles, root, directory string, markers []string) string {
	for current := directory; ; current = filepath.Dir(current) {
		for _, marker := range markers {
			if repo.isFile(filepath.Join(current, marker)) {
				return current
			}
		}
		if current == root || filepath.Dir(current) == current {
			return root
		}
	}
}

// swiftTestTarget returns the test target of a Swift test file: the entry's
// target, or, for swift, the folder below Tests/ in the file's path from its
// package folder, and for xcodebuild the first folder of its path from the
// project's folder. It returns "" when the path yields none.
//
// @implements req.testrunners.acb4004d94f9 Find the test target
func swiftTestTarget(repo repoFiles, root string, entry *testRunnerEntry, file string) string {
	if entry.config.Target != nil {
		return *entry.config.Target
	}
	absolute := filepath.Join(root, filepath.FromSlash(file))
	relative, err := relativePath(swiftBatchDirectory(repo, root, entry, file), absolute)
	segments := strings.Split(filepath.ToSlash(relative), "/")
	switch {
	case err != nil || segments[0] == "..":
		return ""
	case entry.config.Runner == swiftRunner:
		if len(segments) > 2 && segments[0] == "Tests" {
			return segments[1]
		}
		return ""
	case len(segments) > 1:
		return segments[0]
	default:
		return ""
	}
}

// swiftSelector names a Swift test by its target and every title of its
// title path, joined with `/`, or reports that it has none.
//
// @implements req.testrunners.acb4004d94f9 Join the target and the title path
func swiftSelector(target string, titles []string) (string, bool) {
	if target == "" {
		return "", false
	}
	return target + "/" + strings.Join(titles, "/"), true
}

// planSwiftTest returns the batch of a Swift test file: one per package for
// swift, and one per entry, scheme, and destination for xcodebuild.
func planSwiftTest(root string, entry *testRunnerEntry, file string, command []string) testBatch {
	directory := swiftBatchDirectory(diskFiles{}, root, entry, file)
	batch := testBatch{
		runner: entry.config.Runner, directory: directory, prefix: command, env: entry.config.Env, root: root,
		file: filepath.Join(root, filepath.FromSlash(file)),
	}
	relative, _ := relativePath(root, directory)
	batch.path = filepath.ToSlash(relative)
	if entry.config.Runner == swiftRunner {
		return batch
	}
	batch.xcode = &xcodeOptions{
		scheme:      *entry.config.Scheme,
		destination: choose2(entry.config.Destination != nil, entry.config.Destination, &defaultXcodeDestination),
		project:     entry.config.Project, workspace: entry.config.Workspace,
	}
	batch.path = fmt.Sprintf("%s (scheme %s, destination %s)", batch.path, batch.xcode.scheme,
		*batch.xcode.destination)
	batch.key = fmt.Sprintf("%s\x00%d", batch.path, entry.index)
	return batch
}

// defaultXcodeDestination is the destination of an xcodebuild entry without
// one.
var defaultXcodeDestination = "platform=macOS"

// xcodeOptions are the scheme, destination, and project or workspace of an
// xcodebuild batch.
type xcodeOptions struct {
	scheme      string
	destination *string
	project     *string
	workspace   *string
}

// swiftIdentifier is a selector as SwiftPM identifies the test: the target
// and the first title joined with `.`, and the rest with `/`.
func swiftIdentifier(selector string) string {
	return strings.Replace(selector, "/", ".", 1)
}

// swiftFilter matches exactly the SwiftPM identifiers of the selectors, and
// the cases of a parameterized test below them.
func swiftFilter(names []string) string {
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, regexp.QuoteMeta(swiftIdentifier(name)))
	}
	return "^(?:" + strings.Join(quoted, "|") + ")(?:/|$)"
}

// swiftBatchCommand runs the selected tests of one package and writes the
// Swift Testing xUnit report.
//
// @implements req.testrunners.7c6691271f2b Run one package's selected tests in one process
func swiftBatchCommand(batch testBatch) *exec.Cmd {
	return commandWith(batch, "--filter", swiftFilter(batch.names()), "--xunit-output", batch.report)
}

// xcodeBatchCommand runs the selected tests of one scheme and destination
// and writes a result bundle.
//
// @implements req.testrunners.e6cd2676575a Run one scheme's selected tests in one process
// @implements req.testrunners.177a00000003 Forward Simulator destinations for XCTest and XCUITest
func xcodeBatchCommand(batch testBatch) *exec.Cmd {
	arguments := make([]string, 0)
	options := batch.xcode
	if options.project != nil {
		arguments = append(arguments, "-project", filepath.Join(batch.root, filepath.FromSlash(*options.project)))
	}
	if options.workspace != nil {
		arguments = append(arguments, "-workspace", filepath.Join(batch.root, filepath.FromSlash(*options.workspace)))
	}
	arguments = append(arguments, "-scheme", options.scheme, "-destination", *options.destination)
	for _, name := range batch.names() {
		arguments = append(arguments, "-only-testing:"+name)
	}
	return commandWith(batch, append(arguments, "-resultBundlePath", batch.report)...)
}

// reportFileName is the report a runner writes in its batch's temporary
// folder: an xUnit file for swift, a result bundle for xcodebuild, and a
// JSON report otherwise.
func reportFileName(runner string) string {
	switch runner {
	case swiftRunner:
		return "report.xml"
	case xcodebuildRunner:
		return "result.xcresult"
	case gradleRunner:
		return "reports"
	default:
		return "report.json"
	}
}

// xctestCasePattern is XCTest's result line on Apple platforms,
// `Test Case '-[Module.Class method]' passed (…)`, and xctestLinuxPattern
// the form elsewhere, `Test Case 'Class.method' passed (…)`.
var (
	xctestCasePattern  = regexp.MustCompile(`^Test Case '-\[([^ .\]]+)\.([^ \]]+) ([^ \]]+)\]' (passed|failed|skipped)`)
	xctestLinuxPattern = regexp.MustCompile(`^Test Case '([^ .']+)\.([^ ']+)' (passed|failed|skipped)`)
)

// swiftBatchReader reads a swift batch: XCTest results from its result
// lines as they stream, and Swift Testing results from the xUnit report once
// the process ended. The batch completed when that report could be read.
type swiftBatchReader struct {
	batch    testBatch
	reported map[string]bool
	done     bool
}

// read decides the result of a selected XCTest method from its result line.
//
// @implements req.testrunners.7c6691271f2b Read XCTest results
func (reader *swiftBatchReader) read(line string) batchLine {
	result := batchLine{display: line, shown: true}
	name, status := "", ""
	if match := xctestCasePattern.FindStringSubmatch(line); match != nil {
		name, status = match[1]+"/"+match[2]+"/"+match[3], match[4]
	} else if match := xctestLinuxPattern.FindStringSubmatch(line); match != nil {
		name, status = reader.byClassAndMethod(match[1], match[2]), match[3]
	}
	if name == "" || reader.reported[name] || !slices.Contains(reader.batch.names(), name) {
		return result
	}
	reader.reported[name] = true
	result.name, result.found, result.result = name, true, statusResult(status)
	return result
}

// byClassAndMethod finds the selector of an XCTest method that the result
// line names without its module.
func (reader *swiftBatchReader) byClassAndMethod(class, method string) string {
	for _, name := range reader.batch.names() {
		if strings.HasSuffix(name, "/"+class+"/"+method) {
			return name
		}
	}
	return ""
}

func (reader *swiftBatchReader) completed() bool {
	return reader.done
}

// finish reads the Swift Testing xUnit report that `--xunit-output` writes
// beside the given path.
//
// @implements req.testrunners.7c6691271f2b Read Swift Testing results
func (reader *swiftBatchReader) finish() []batchLine {
	report := strings.TrimSuffix(reader.batch.report, ".xml") + "-swift-testing.xml"
	content, err := os.ReadFile(report)
	if err != nil {
		return nil
	}
	tests, read := readSwiftTestingReport(content)
	reader.done = read
	return reportedLines(reader.batch.names(), tests, reader.reported)
}

// xunitReport is the part of an xUnit report that Stele reads.
type xunitReport struct {
	Suites []struct {
		Cases []struct {
			ClassName string    `xml:"classname,attr"`
			Name      string    `xml:"name,attr"`
			Failure   *struct{} `xml:"failure"`
			Error     *struct{} `xml:"error"`
			Skipped   *struct{} `xml:"skipped"`
		} `xml:"testcase"`
	} `xml:"testsuite"`
}

// readSwiftTestingReport returns the tests of a Swift Testing xUnit report
// by selector: the class name's module and suites and the test's name,
// joined with `/`.
func readSwiftTestingReport(content []byte) (map[string]string, bool) {
	var report xunitReport
	if xml.Unmarshal(content, &report) != nil {
		return nil, false
	}
	tests := map[string]string{}
	for _, suite := range report.Suites {
		for _, test := range suite.Cases {
			status := reportPassed
			switch {
			case test.Failure != nil || test.Error != nil:
				status = reportFailed
			case test.Skipped != nil:
				status = reportSkipped
			}
			name := strings.ReplaceAll(test.ClassName, ".", "/") + "/" + test.Name
			tests[name] = worseStatus(tests[name], status)
		}
	}
	return tests, true
}

// worseStatus keeps a failure over a pass and a pass over a skip, for the
// cases of a parameterized test.
func worseStatus(current, next string) string {
	rank := map[string]int{"": 0, reportSkipped: 1, reportPassed: 2, reportFailed: 3}
	return choose(rank[next] > rank[current], next, current)
}

// statusResult is the result of a reported status.
func statusResult(status string) exactResult {
	switch status {
	case reportPassed:
		return exactResult{passed: true, executed: true}
	case reportFailed:
		return exactResult{executed: true}
	default:
		return exactResult{executed: true, err: errTestSkipped}
	}
}

// reportedLines returns the result of every selector a report lists and
// that no earlier line reported.
func reportedLines(names []string, tests map[string]string, reported map[string]bool) []batchLine {
	lines := make([]batchLine, 0)
	for _, name := range names {
		if status, found := tests[name]; found && !reported[name] {
			lines = append(lines, batchLine{name: name, found: true, result: statusResult(status)})
		}
	}
	return lines
}

// readResultBundle prints the tests of a result bundle; tests replace it.
var readResultBundle = func(bundle string) ([]byte, error) {
	return exec.Command("xcrun", "xcresulttool", "get", "test-results", "tests", "--path", bundle).Output()
}

// xcodeBatchReader reads an xcodebuild batch's results from its result
// bundle once the process ended; the output only feeds the report's tail.
type xcodeBatchReader struct {
	batch testBatch
	done  bool
}

func (reader *xcodeBatchReader) read(line string) batchLine {
	return batchLine{display: line, shown: true}
}

func (reader *xcodeBatchReader) completed() bool {
	return reader.done
}

// finish reads the result bundle with xcresulttool and maps its test cases
// to selectors.
//
// @implements req.testrunners.e6cd2676575a Read the result bundle
func (reader *xcodeBatchReader) finish() []batchLine {
	content, err := readResultBundle(reader.batch.report)
	if err != nil {
		return nil
	}
	var results xcodeTestResults
	if json.Unmarshal(content, &results) != nil {
		return nil
	}
	tests := map[string]string{}
	for _, node := range results.TestNodes {
		collectXcodeTests(node, tests)
	}
	reader.done = true
	return reportedLines(reader.batch.names(), tests, map[string]bool{})
}

// xcodeTestNode is one node of xcresulttool's test tree.
type xcodeTestNode struct {
	NodeType          string          `json:"nodeType"`
	NodeIdentifierURL string          `json:"nodeIdentifierURL"`
	Result            string          `json:"result"`
	Children          []xcodeTestNode `json:"children"`
}

// xcodeTestResults is the part of `xcresulttool get test-results tests`
// that Stele reads.
type xcodeTestResults struct {
	TestNodes []xcodeTestNode `json:"testNodes"`
}

// collectXcodeTests records every test case below a node by its selector:
// the path of its identifier URL after the scheme, which is the target, the
// suites, and the test.
func collectXcodeTests(node xcodeTestNode, tests map[string]string) {
	if node.NodeType == "Test Case" {
		path := strings.TrimPrefix(node.NodeIdentifierURL, "test://com.apple.xcode/")
		if _, selector, found := strings.Cut(path, "/"); found {
			tests[selector] = worseStatus(tests[selector], xcodeStatus(node.Result))
		}
	}
	for _, child := range node.Children {
		collectXcodeTests(child, tests)
	}
}

// xcodeStatus maps an xcresulttool result to a reported status.
func xcodeStatus(result string) string {
	switch result {
	case "Passed", "Expected Failure":
		return reportPassed
	case "Failed":
		return reportFailed
	default:
		return reportSkipped
	}
}
