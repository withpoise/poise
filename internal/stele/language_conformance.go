package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	languageFixturesPath    = "fixtures/language-adapter/v1"
	languageDefaultTimeout  = 60 * time.Second
	languageDifferenceLimit = 20
	languageStderrLimit     = 2000
)

var (
	errUnknownLanguageCommand = errors.New("unknown language command; use stele language conformance")
	errLanguageUsage          = errors.New("usage: stele language conformance [--fixtures DIR] [--cases DIR] " +
		"[--timeout DURATION] [--json] -- <command> [arguments...]")
)

// languageCaseFile is a conformance case's case.json.
type languageCaseFile struct {
	Description string           `json:"description"`
	Language    string           `json:"language,omitempty"`
	Request     *json.RawMessage `json:"request,omitempty"`
	RawRequest  *string          `json:"rawRequest,omitempty"`
	Expect      struct {
		ExitCode *int   `json:"exitCode"`
		Error    string `json:"error,omitempty"`
	} `json:"expect"`
}

// languageCase is one loaded conformance case: its request as it is sent
// (without the root of an analyze request), what it expects, and the expected
// response of an analyze case.
type languageCase struct {
	id          string
	directory   string
	description string
	language    string
	operation   string
	request     map[string]any
	rawRequest  []byte
	exitCode    int
	errorCode   string
	analyze     *LanguageAnalyzeRequest
	expected    *LanguageAnalyzeResponse
}

// languageConformanceOptions are the parsed arguments of the command.
type languageConformanceOptions struct {
	fixtures string
	cases    string
	timeout  time.Duration
	json     bool
	command  []string
}

// LanguageDifference is one value in which a response differs from the
// expected one, by its path.
type LanguageDifference struct {
	Path     string `json:"path"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
}

// LanguageCaseResult is the outcome of one conformance case.
type LanguageCaseResult struct {
	ID          string               `json:"id"`
	Language    string               `json:"language,omitempty"`
	Description string               `json:"description"`
	Passed      bool                 `json:"passed"`
	Problems    []string             `json:"problems,omitempty"`
	Differences []LanguageDifference `json:"differences,omitempty"`
	// Digest is the output digest of a passed analyze case.
	Digest string `json:"digest,omitempty"`
}

// LanguageConformanceResult is the outcome of a conformance run.
type LanguageConformanceResult struct {
	SchemaVersion   int                     `json:"schemaVersion"`
	ProtocolVersion int                     `json:"protocolVersion"`
	Adapter         LanguageAdapterIdentity `json:"adapter"`
	Languages       []LanguageDescription   `json:"languages"`
	Cases           []LanguageCaseResult    `json:"cases"`
	Uncovered       []string                `json:"uncovered,omitempty"`
	Passed          bool                    `json:"passed"`
	// Protocol is the protocol version the cases check, and its status.
	Protocol LanguageProtocolStatus `json:"protocol"`
}

// LanguageProtocolStatus is a protocol version and whether it is frozen.
type LanguageProtocolStatus struct {
	Version int    `json:"version"`
	Status  string `json:"status"`
}

// languageProtocolFrozen is protocol version 1's status: frozen, so a
// change to its requests, responses, or rules needs a new version.
var languageProtocolFrozen = LanguageProtocolStatus{Version: languageProtocolVersion, Status: "frozen"}

// languageExchange is what one adapter run wrote and how it ended.
type languageExchange struct {
	exitCode int
	stdout   []byte
	stderr   []byte
	timedOut bool
}

// runLanguageAdapter runs the adapter command once with the request on
// standard input, from the current directory, and stops it after timeout.
// It returns an error only when the command could not be started.
var runLanguageAdapter = func(command []string, input []byte, timeout time.Duration) (languageExchange, error) {
	return execLanguageAdapter("", command, input, timeout)
}

// languageCommand runs `stele language <subcommand>`.
func languageCommand(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) == 0 || arguments[0] != "conformance" {
		return writeCommandError(stderr, errUnknownLanguageCommand)
	}
	options, err := parseLanguageConformance(arguments[1:])
	if err != nil {
		return writeCommandError(stderr, err)
	}
	result, err := runLanguageConformance(options)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if options.json {
		writeMachineJSON(stdout, result)
	} else {
		writeLanguageConformance(stdout, result)
	}
	return resultExitCode(result.Passed)
}

func parseLanguageConformance(arguments []string) (languageConformanceOptions, error) {
	return parseConformanceOptions(arguments, errLanguageUsage)
}

// parseConformanceOptions reads the options of a conformance command, whose
// usage names the command.
func parseConformanceOptions(arguments []string, usage error) (languageConformanceOptions, error) {
	options := languageConformanceOptions{timeout: languageDefaultTimeout}
	for index := 0; index < len(arguments); index++ {
		argument := arguments[index]
		if argument == "--" {
			options.command = arguments[index+1:]
			break
		}
		name, value, inline := strings.Cut(argument, "=")
		if name == "--json" && !inline {
			options.json = true
			continue
		}
		if !inline {
			if index+1 >= len(arguments) || !slices.Contains([]string{"--fixtures", "--cases", "--timeout"}, name) {
				return options, fmt.Errorf("unknown or incomplete option %s; %w", argument, usage)
			}
			index++
			value = arguments[index]
		}
		switch name {
		case "--fixtures":
			options.fixtures = value
		case "--cases":
			options.cases = value
		case "--timeout":
			timeout, err := time.ParseDuration(value)
			if err != nil || timeout <= 0 {
				return options, fmt.Errorf("--timeout %q must be a positive duration such as 30s", value)
			}
			options.timeout = timeout
		default:
			return options, fmt.Errorf("unknown option %s; %w", name, usage)
		}
	}
	if len(options.command) == 0 {
		return options, usage
	}
	return options, nil
}

// defaultLanguageFixtures is the package's fixtures/language-adapter/v1,
// beside the executable in dist/.
func defaultLanguageFixtures() (string, error) {
	executable, err := executablePath()
	if err == nil {
		executable, err = filepath.EvalSymlinks(executable)
	}
	if err != nil {
		return "", fmt.Errorf("locate the canonical cases: %w; pass --fixtures", err)
	}
	return filepath.Join(filepath.Dir(executable), "..", filepath.FromSlash(languageFixturesPath)), nil
}

// runLanguageConformance describes the adapter, loads the canonical cases and
// any extra cases, and runs every case of a protocol or described language.
//
// @implements req.languageadapters.88fea658fdc5
// @implements req.languageadapters.2ba744f9531b Report the frozen protocol version
func runLanguageConformance(options languageConformanceOptions) (LanguageConformanceResult, error) {
	result := LanguageConformanceResult{
		SchemaVersion: 1, ProtocolVersion: languageProtocolVersion,
		Cases: []LanguageCaseResult{}, Protocol: languageProtocolFrozen,
	}
	fixtures := options.fixtures
	if fixtures == "" {
		var err error
		if fixtures, err = defaultLanguageFixtures(); err != nil {
			return result, err
		}
	}
	cases, err := loadLanguageCases(filepath.Join(fixtures, "cases"), "")
	if err != nil {
		return result, err
	}
	if options.cases != "" {
		extra, err := loadLanguageCases(options.cases, "local/")
		if err != nil {
			return result, err
		}
		cases = append(cases, extra...)
	}
	describe, err := describeLanguageAdapter(options)
	if err != nil {
		return result, err
	}
	result.Adapter, result.Languages = describe.Adapter, describe.Languages
	described := map[string]bool{}
	covered := map[string]bool{}
	for _, language := range describe.Languages {
		described[language.ID] = true
	}
	for _, testCase := range cases {
		if testCase.language != "" && !described[testCase.language] {
			continue
		}
		covered[testCase.language] = true
		result.Cases = append(result.Cases, runLanguageCase(options, describe, testCase))
	}
	for _, language := range describe.Languages {
		if !covered[language.ID] {
			result.Uncovered = append(result.Uncovered, language.ID)
		}
	}
	result.Passed = !slices.ContainsFunc(result.Cases, func(item LanguageCaseResult) bool { return !item.Passed })
	return result, nil
}

// describeLanguageAdapter runs the describe request and validates its answer.
//
// @implements req.languageadapters.a0b86dbb15ef
func describeLanguageAdapter(options languageConformanceOptions) (LanguageDescribeResponse, error) {
	request := fmt.Appendf(nil, `{"protocolVersion":%d,"operation":"describe"}`, languageProtocolVersion)
	exchange, err := runLanguageAdapter(options.command, request, options.timeout)
	if err != nil {
		return LanguageDescribeResponse{}, fmt.Errorf("the language adapter could not be started: %w", err)
	}
	if problem := exchangeProblem(exchange, 0, options.timeout); problem != "" {
		return LanguageDescribeResponse{}, fmt.Errorf("the language adapter could not be described: %s", problem)
	}
	describe, problems := decodeLanguageDescribe(exchange.stdout)
	if len(problems) > 0 {
		return describe, fmt.Errorf("the language adapter's description is invalid: %s", strings.Join(problems, "; "))
	}
	return describe, nil
}

// exchangeProblem describes an exchange that did not end with the expected
// exit code, with the adapter's standard error.
func exchangeProblem(exchange languageExchange, exitCode int, timeout time.Duration) string {
	switch {
	case exchange.timedOut:
		return fmt.Sprintf("timed out after %s", timeout)
	case exchange.exitCode != exitCode:
		message := fmt.Sprintf("exited with code %d, expected %d", exchange.exitCode, exitCode)
		if text := strings.TrimSpace(string(exchange.stderr)); text != "" {
			if len(text) > languageStderrLimit {
				text = text[:languageStderrLimit] + "…"
			}
			message += "; standard error: " + text
		}
		return message
	}
	return ""
}

// loadLanguageCases loads every case below a directory, sorted by its ID,
// the case directory's slash path prefixed with prefix.
//
// @implements req.languageadapters.8d486fdec35b
func loadLanguageCases(directory, prefix string) ([]languageCase, error) {
	paths := walkFiles(directory, func(path string) bool { return filepath.Base(path) == "case.json" })
	if len(paths) == 0 {
		return nil, fmt.Errorf("no conformance cases in %s", directory)
	}
	cases := make([]languageCase, 0, len(paths))
	for _, path := range paths {
		caseDirectory := filepath.Dir(path)
		relative, _ := filepath.Rel(directory, caseDirectory)
		loaded, err := loadLanguageCase(caseDirectory, prefix+filepath.ToSlash(relative))
		if err != nil {
			return nil, err
		}
		cases = append(cases, loaded)
	}
	return cases, nil
}

func loadLanguageCase(directory, id string) (languageCase, error) {
	loaded := languageCase{id: id, directory: directory}
	fail := func(format string, values ...any) (languageCase, error) {
		return loaded, fmt.Errorf("conformance case %s: %s", id, fmt.Sprintf(format, values...))
	}
	content, err := os.ReadFile(filepath.Join(directory, "case.json"))
	if err != nil {
		return fail("%v", err)
	}
	var file languageCaseFile
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return fail("case.json: %v", err)
	}
	loaded.description, loaded.language = file.Description, file.Language
	switch {
	case file.Description == "":
		return fail("case.json needs a description")
	case file.Expect.ExitCode == nil:
		return fail("case.json needs expect.exitCode")
	case (file.Request == nil) == (file.RawRequest == nil):
		return fail("case.json needs exactly one of request and rawRequest")
	case (*file.Expect.ExitCode == 0) == (file.Expect.Error != ""):
		return fail("case.json expects an error code exactly when the exit code is not 0")
	}
	loaded.exitCode, loaded.errorCode = *file.Expect.ExitCode, file.Expect.Error
	if file.RawRequest != nil {
		loaded.rawRequest = []byte(*file.RawRequest)
		return loaded, nil
	}
	if err := json.Unmarshal(*file.Request, &loaded.request); err != nil {
		return fail("request must be an object: %v", err)
	}
	loaded.operation, _ = loaded.request["operation"].(string)
	if loaded.exitCode != 0 {
		return loaded, nil
	}
	return loadExpectedResponse(loaded, fail)
}

// loadExpectedResponse checks the request of a case that expects an answer
// and, for an analyze case, reads and validates its expected response.
func loadExpectedResponse(loaded languageCase, fail func(string, ...any) (languageCase, error)) (languageCase, error) {
	request := withRoot(loaded.request, "/conformance")
	encoded, _ := json.Marshal(request)
	analyze, problem := decodeLanguageRequest(encoded)
	if problem != nil {
		return fail("the request is invalid: %s", problem.message)
	}
	if loaded.operation != "analyze" {
		return loaded, nil
	}
	loaded.analyze = &analyze
	content, err := os.ReadFile(filepath.Join(loaded.directory, "expected.json"))
	if err != nil {
		return fail("%v", err)
	}
	lines := projectLineCounts(filepath.Join(loaded.directory, "project"), analyze.Files)
	languages := map[string]bool{loaded.language: loaded.language != ""}
	expected, problems := decodeLanguageAnalyze(content, languageAnalyzeContext{
		request: analyze, languages: languages, lines: lines,
	})
	if len(problems) > 0 {
		return fail("expected.json is invalid: %s", strings.Join(problems, "; "))
	}
	for _, file := range expected.Files {
		if _, known := lines[file.Path]; !known && (file.Error == nil || file.Error.Code != "unreadable") {
			return fail("%s is neither in the project nor given as content", file.Path)
		}
	}
	loaded.expected = &expected
	return loaded, nil
}

// withRoot returns a request with root set when it is an analyze request.
func withRoot(request map[string]any, root string) map[string]any {
	copied := make(map[string]any, len(request)+1)
	maps.Copy(copied, request)
	if copied["operation"] == "analyze" {
		copied["root"] = root
	}
	return copied
}

// projectLineCounts counts the lines of each requested file whose text is
// known: its content in the request, or the project file.
func projectLineCounts(project string, files []LanguageRequestFile) map[string]int {
	lines := map[string]int{}
	for _, file := range files {
		if file.Content != nil {
			lines[file.Path] = languageLineCount(*file.Content)
			continue
		}
		if content, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(file.Path))); err == nil {
			lines[file.Path] = languageLineCount(string(content))
		}
	}
	return lines
}

// runLanguageCase runs one case in a fresh copy of its project.
func runLanguageCase(options languageConformanceOptions, describe LanguageDescribeResponse,
	testCase languageCase,
) LanguageCaseResult {
	result := LanguageCaseResult{ID: testCase.id, Language: testCase.language, Description: testCase.description}
	root, cleanup, err := materializeLanguageProject(testCase.directory)
	if err != nil {
		result.Problems = []string{err.Error()}
		return result
	}
	defer cleanup()
	input := testCase.rawRequest
	if input == nil {
		input, _ = json.Marshal(withRoot(testCase.request, root))
	}
	exchange, err := runLanguageAdapter(options.command, input, options.timeout)
	switch {
	case err != nil:
		result.Problems = []string{fmt.Sprintf("the adapter could not be started: %v", err)}
	case testCase.exitCode != 0:
		result.Problems = checkRefusal(exchange, testCase, options.timeout)
	case testCase.operation == "describe":
		result.Problems = checkDescribeCase(exchange, describe, options.timeout)
	default:
		result.Problems, result.Differences, result.Digest = checkAnalyzeCase(options, describe, testCase, root,
			exchange)
	}
	result.Passed = len(result.Problems) == 0 && len(result.Differences) == 0
	return result
}

// materializeLanguageProject copies a case's project into a new temporary
// directory and returns the directory's canonical path.
func materializeLanguageProject(caseDirectory string) (string, func(), error) {
	temporary, err := os.MkdirTemp("", "stele-language-case-")
	if err != nil {
		return "", nil, fmt.Errorf("create the case project: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(temporary) }
	root, _ := filepath.EvalSymlinks(temporary)
	project := filepath.Join(caseDirectory, "project")
	err = filepath.WalkDir(project, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, _ := filepath.Rel(project, path)
		target := filepath.Join(root, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		return os.WriteFile(target, content, 0o644)
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		cleanup()
		return "", nil, fmt.Errorf("copy the case project: %w", err)
	}
	return root, cleanup, nil
}

// checkRefusal checks the exit code and error code of a refused request.
func checkRefusal(exchange languageExchange, testCase languageCase, timeout time.Duration) []string {
	if problem := exchangeProblem(exchange, testCase.exitCode, timeout); problem != "" {
		return []string{problem}
	}
	response, problems := decodeLanguageError(exchange.stdout)
	if len(problems) > 0 {
		return prefixed("the error response is invalid: ", problems)
	}
	if response.Error.Code != testCase.errorCode {
		return []string{fmt.Sprintf("error code %q, expected %q", response.Error.Code, testCase.errorCode)}
	}
	return nil
}

func prefixed(prefix string, problems []string) []string {
	result := make([]string, 0, len(problems))
	for _, problem := range problems {
		result = append(result, prefix+problem)
	}
	return result
}

// checkDescribeCase requires the same description as the first describe.
func checkDescribeCase(exchange languageExchange, describe LanguageDescribeResponse, timeout time.Duration) []string {
	if problem := exchangeProblem(exchange, 0, timeout); problem != "" {
		return []string{problem}
	}
	again, problems := decodeLanguageDescribe(exchange.stdout)
	if len(problems) > 0 {
		return prefixed("the description is invalid: ", problems)
	}
	if !protocolJSONEqual(again, describe) {
		return []string{"the description differs from the first describe request's"}
	}
	return nil
}

// checkAnalyzeCase validates an analyze response, compares it with the
// expected one, and requires the same bytes for the files in reverse order.
func checkAnalyzeCase(options languageConformanceOptions, describe LanguageDescribeResponse, testCase languageCase,
	root string, exchange languageExchange,
) ([]string, []LanguageDifference, string) {
	if problem := exchangeProblem(exchange, 0, options.timeout); problem != "" {
		return []string{problem}, nil, ""
	}
	request := *testCase.analyze
	request.Root = root
	languages := map[string]bool{}
	for _, language := range describe.Languages {
		languages[language.ID] = true
	}
	actual, problems := decodeLanguageAnalyze(exchange.stdout, languageAnalyzeContext{
		request: request, adapter: &describe.Adapter, languages: languages,
		lines: projectLineCounts(filepath.Join(testCase.directory, "project"), request.Files),
	})
	if len(problems) > 0 {
		return prefixed("the response is invalid: ", problems), nil, ""
	}
	differences := languageDifferences(*testCase.expected, actual)
	if problem := checkDeterminism(options, testCase, root, exchange.stdout); problem != "" {
		problems = append(problems, problem)
	}
	return problems, differences, languageOutputDigest(actual)
}

// checkDeterminism runs an analyze case again with the files in reverse
// order and requires byte-identical output.
//
// @implements req.languageadapters.030a5f4d1f9d
func checkDeterminism(options languageConformanceOptions, testCase languageCase, root string, first []byte) string {
	reversed := withRoot(testCase.request, root)
	files, _ := reversed["files"].([]any)
	backward := slices.Clone(files)
	slices.Reverse(backward)
	reversed["files"] = backward
	input, _ := json.Marshal(reversed)
	exchange, err := runLanguageAdapter(options.command, input, options.timeout)
	if err != nil {
		return fmt.Sprintf("the adapter could not be started again: %v", err)
	}
	if problem := exchangeProblem(exchange, 0, options.timeout); problem != "" {
		return "the second run, with the files in reverse order, " + problem
	}
	if !bytes.Equal(first, exchange.stdout) {
		return "not deterministic: the output changed when the files were requested in reverse order"
	}
	return ""
}

// languageDifferences compares an actual response with the expected one,
// ignoring the adapter's identity and the message and line of file errors.
func languageDifferences(expected, actual LanguageAnalyzeResponse) []LanguageDifference {
	var expectedValue, actualValue any
	_ = json.Unmarshal(comparableResponse(expected), &expectedValue)
	_ = json.Unmarshal(comparableResponse(actual), &actualValue)
	differences := make([]LanguageDifference, 0)
	collectDifferences("", expectedValue, actualValue, &differences)
	return differences
}

func comparableResponse(response LanguageAnalyzeResponse) []byte {
	response.Adapter = LanguageAdapterIdentity{}
	response.Files = slices.Clone(response.Files)
	for index, file := range response.Files {
		if file.Error != nil {
			response.Files[index].Error = &LanguageFileError{Code: file.Error.Code}
		}
	}
	content, _ := json.Marshal(response)
	return content
}

// absentValue stands for a list entry one side does not have.
type absentValue struct{}

// collectDifferences walks two decoded JSON values and records where they
// differ, by path.
func collectDifferences(path string, expected, actual any, differences *[]LanguageDifference) {
	expectedObject, expectedIsObject := expected.(map[string]any)
	actualObject, actualIsObject := actual.(map[string]any)
	expectedList, expectedIsList := expected.([]any)
	actualList, actualIsList := actual.([]any)
	switch {
	case expectedIsObject && actualIsObject:
		keys := protocolKeys(expectedObject)
		for _, key := range protocolKeys(actualObject) {
			if _, known := expectedObject[key]; !known {
				keys = append(keys, key)
			}
		}
		for _, key := range keys {
			collectDifferences(joinPath(path, key), expectedObject[key], actualObject[key], differences)
		}
	case expectedIsList && actualIsList:
		for index := range max(len(expectedList), len(actualList)) {
			collectDifferences(fmt.Sprintf("%s[%d]", path, index), listEntry(expectedList, index),
				listEntry(actualList, index), differences)
		}
	default:
		if expectedText, actualText := differenceText(expected), differenceText(actual); expectedText != actualText {
			*differences = append(*differences,
				LanguageDifference{Path: path, Expected: expectedText, Actual: actualText})
		}
	}
}

func listEntry(list []any, index int) any {
	if index < len(list) {
		return list[index]
	}
	return absentValue{}
}

// differenceText renders a value of a difference as compact JSON, and an
// absent list entry as "(none)".
func differenceText(value any) string {
	if _, absent := value.(absentValue); absent {
		return "(none)"
	}
	text, _ := json.Marshal(value)
	return string(text)
}

func joinPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// writeLanguageConformance writes the human report of a conformance run.
func writeLanguageConformance(stdout io.Writer, result LanguageConformanceResult) {
	_, _ = fmt.Fprintf(stdout, "stele %s · language conformance · %s %s · protocol version %d (%s)\n", Version,
		result.Adapter.Name, result.Adapter.Version, result.Protocol.Version, result.Protocol.Status)
	for _, language := range result.Languages {
		_, _ = fmt.Fprintf(stdout, "  %s: %s\n", language.ID, strings.Join(language.Extensions, " "))
	}
	failed := 0
	for _, item := range result.Cases {
		if item.Passed {
			_, _ = fmt.Fprintf(stdout, "  %s %s\n", markPass, item.ID)
			continue
		}
		failed++
		_, _ = fmt.Fprintf(stdout, "  %s %s — %s\n", markFail, item.ID, item.Description)
		for _, problem := range item.Problems {
			_, _ = fmt.Fprintf(stdout, "      %s\n", problem)
		}
		for index, difference := range item.Differences {
			if index == languageDifferenceLimit {
				_, _ = fmt.Fprintf(stdout, "      %s not shown; use --json to list every one\n",
					plural(len(item.Differences)-index, "more difference"))
				break
			}
			_, _ = fmt.Fprintf(stdout, "      %s: expected %s, got %s\n", difference.Path, difference.Expected,
				difference.Actual)
		}
	}
	for _, language := range result.Uncovered {
		_, _ = fmt.Fprintf(stdout, "  Stele ships no canonical cases for %s; add your own with --cases.\n", language)
	}
	_, _ = fmt.Fprintf(stdout, "%s: %d passed, %d failed\n", plural(len(result.Cases), "case"),
		len(result.Cases)-failed, failed)
}
