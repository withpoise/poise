package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// sourceFixturesPath is where the package ships the source adapter cases.
const sourceFixturesPath = "fixtures/source-adapter/v1"

var errSourceConformanceUsage = errors.New("usage: stele sources conformance [--fixtures DIR] [--cases DIR] " +
	"[--timeout DURATION] [--json] -- <command> [arguments...]")

// sourceCaseFile is a conformance case's case.json.
type sourceCaseFile struct {
	Description string          `json:"description"`
	Request     json.RawMessage `json:"request,omitempty"`
	RawRequest  *string         `json:"rawRequest,omitempty"`
	Expect      struct {
		ExitCode *int            `json:"exitCode"`
		Response json.RawMessage `json:"response,omitempty"`
	} `json:"expect"`
}

// sourceCase is one loaded conformance case.
type sourceCase struct {
	id          string
	description string
	operation   string
	input       []byte
	exitCode    int
	resolve     *SourceResolveRequest
	expected    []SourceResolveResult
}

// SourceCaseResult is the outcome of one source conformance case.
type SourceCaseResult struct {
	ID          string               `json:"id"`
	Description string               `json:"description"`
	Passed      bool                 `json:"passed"`
	Problems    []string             `json:"problems,omitempty"`
	Differences []LanguageDifference `json:"differences,omitempty"`
}

// SourceConformanceResult is the outcome of a source conformance run.
type SourceConformanceResult struct {
	SchemaVersion   int                   `json:"schemaVersion"`
	ProtocolVersion int                   `json:"protocolVersion"`
	Adapter         SourceAdapterIdentity `json:"adapter"`
	Cases           []SourceCaseResult    `json:"cases"`
	Passed          bool                  `json:"passed"`
}

// sourceConformanceCommand runs `stele sources conformance`.
//
// @implements req.specsources.bebe16f7f1be
func sourceConformanceCommand(arguments []string, stdout, stderr io.Writer) int {
	options, err := parseConformanceOptions(arguments, errSourceConformanceUsage)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	result, err := runSourceConformance(options)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if options.json {
		writeMachineJSON(stdout, result)
	} else {
		writeSourceConformance(stdout, result)
	}
	return resultExitCode(result.Passed)
}

// defaultSourceFixtures is the package's source adapter fixtures beside the
// executable.
func defaultSourceFixtures() (string, error) {
	executable, err := executablePath()
	if err == nil {
		executable, err = filepath.EvalSymlinks(executable)
	}
	if err != nil {
		return "", fmt.Errorf("locate the canonical cases: %w; pass --fixtures", err)
	}
	return filepath.Join(filepath.Dir(executable), "..", filepath.FromSlash(sourceFixturesPath)), nil
}

// runSourceConformance describes the adapter, then runs every canonical case
// and every case of --cases.
func runSourceConformance(options languageConformanceOptions) (SourceConformanceResult, error) {
	result := SourceConformanceResult{
		SchemaVersion: 1, ProtocolVersion: sourceProtocolVersion,
		Cases: []SourceCaseResult{},
	}
	fixtures := options.fixtures
	if fixtures == "" {
		var err error
		if fixtures, err = defaultSourceFixtures(); err != nil {
			return result, err
		}
	}
	cases, err := loadSourceCases(filepath.Join(fixtures, "cases"), "")
	if err != nil {
		return result, err
	}
	if options.cases != "" {
		extra, err := loadSourceCases(options.cases, "local/")
		if err != nil {
			return result, err
		}
		cases = append(cases, extra...)
	}
	adapter, err := conformanceDescribe(options)
	if err != nil {
		return result, err
	}
	result.Adapter = adapter
	for _, testCase := range cases {
		result.Cases = append(result.Cases, runSourceCase(options, adapter, testCase))
	}
	result.Passed = !slices.ContainsFunc(result.Cases, func(item SourceCaseResult) bool { return !item.Passed })
	return result, nil
}

// conformanceDescribe describes the adapter under test.
func conformanceDescribe(options languageConformanceOptions) (SourceAdapterIdentity, error) {
	request := fmt.Appendf(nil, `{"protocolVersion":%d,"operation":"describe"}`, sourceProtocolVersion)
	exchange, err := runSourceAdapter("", options.command, request, options.timeout)
	if err != nil {
		return SourceAdapterIdentity{}, fmt.Errorf("the source adapter could not be started: %w", err)
	}
	if problem := exchangeProblem(exchange, 0, options.timeout); problem != "" {
		return SourceAdapterIdentity{}, fmt.Errorf("the source adapter could not be described: %s", problem)
	}
	description, err := validateSourceDescription(exchange.stdout)
	if err != nil {
		return SourceAdapterIdentity{}, err
	}
	return description.Adapter, nil
}

// loadSourceCases loads every case below a directory, sorted by its ID.
//
// @implements req.specsources.bebe16f7f1be
func loadSourceCases(directory, prefix string) ([]sourceCase, error) {
	paths := walkFiles(directory, func(path string) bool { return filepath.Base(path) == "case.json" })
	if len(paths) == 0 {
		return nil, fmt.Errorf("no conformance cases in %s", directory)
	}
	cases := make([]sourceCase, 0, len(paths))
	for _, path := range paths {
		relative, _ := filepath.Rel(directory, filepath.Dir(path))
		loaded, err := loadSourceCase(path, prefix+filepath.ToSlash(relative))
		if err != nil {
			return nil, err
		}
		cases = append(cases, loaded)
	}
	slices.SortFunc(cases, func(left, right sourceCase) int { return strings.Compare(left.id, right.id) })
	return cases, nil
}

// loadSourceCase reads one case and checks that Stele can run it: its
// request is a describe or resolve request or a raw request, and its
// expected response validates against the request.
func loadSourceCase(path, id string) (sourceCase, error) {
	fail := func(format string, arguments ...any) (sourceCase, error) {
		return sourceCase{}, fmt.Errorf("conformance case %s: %s", id, fmt.Sprintf(format, arguments...))
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return fail("%v", err)
	}
	var file sourceCaseFile
	if err := decodeStrict(content, &file); err != nil {
		return fail("case.json is invalid: %v", err)
	}
	if file.Description == "" || file.Expect.ExitCode == nil || (file.Request == nil) == (file.RawRequest == nil) {
		return fail("case.json needs a description, expect.exitCode, and either request or rawRequest")
	}
	loaded := sourceCase{id: id, description: file.Description, exitCode: *file.Expect.ExitCode}
	if file.RawRequest != nil {
		loaded.input = []byte(*file.RawRequest)
		return loaded, nil
	}
	loaded.input = compactJSON(file.Request)
	var header struct {
		ProtocolVersion int    `json:"protocolVersion"`
		Operation       string `json:"operation"`
	}
	_ = json.Unmarshal(file.Request, &header)
	loaded.operation = header.Operation
	if header.ProtocolVersion != sourceProtocolVersion || header.Operation != "resolve" {
		if file.Expect.Response != nil {
			return fail("only a resolve case of protocol version %d may expect a response", sourceProtocolVersion)
		}
		return loaded, nil
	}
	var request SourceResolveRequest
	if err := decodeStrict(file.Request, &request); err != nil || !slices.IsSorted(request.Locators) ||
		request.Locators == nil || !jsonObject(request.Options) {
		return fail("the resolve request needs a source, options, and sorted locators")
	}
	loaded.resolve = &request
	if file.Expect.Response == nil {
		if loaded.exitCode == 0 {
			return fail("a resolve case that exits with code 0 needs an expected response")
		}
		return loaded, nil
	}
	expected, err := validateSourceResolution(file.Expect.Response, request, expectedAdapter(file.Expect.Response))
	if err != nil {
		return fail("the expected response does not validate: %v", err)
	}
	loaded.expected = expected
	return loaded, nil
}

// expectedAdapter is the adapter an expected response names.
func expectedAdapter(response json.RawMessage) SourceAdapterIdentity {
	var named struct {
		Adapter SourceAdapterIdentity `json:"adapter"`
	}
	_ = json.Unmarshal(response, &named)
	return named.Adapter
}

// runSourceCase runs one case and compares the outcome with its expectation.
func runSourceCase(options languageConformanceOptions, adapter SourceAdapterIdentity, testCase sourceCase,
) SourceCaseResult {
	result := SourceCaseResult{ID: testCase.id, Description: testCase.description}
	exchange, err := runSourceAdapter("", options.command, testCase.input, options.timeout)
	switch {
	case err != nil:
		result.Problems = []string{err.Error()}
	case exchangeProblem(exchange, testCase.exitCode, options.timeout) != "":
		result.Problems = []string{exchangeProblem(exchange, testCase.exitCode, options.timeout)}
	case testCase.exitCode != 0:
	case testCase.operation == "describe":
		if _, err := validateSourceDescription(exchange.stdout); err != nil {
			result.Problems = []string{err.Error()}
		}
	case testCase.resolve != nil:
		result.Problems, result.Differences = checkResolveCase(options, adapter, testCase, exchange.stdout)
	}
	result.Passed = len(result.Problems) == 0 && len(result.Differences) == 0
	return result
}

// checkResolveCase validates a resolve answer, compares it with the expected
// results, and runs the case again to require byte-identical output.
//
// @implements req.specsources.bebe16f7f1be
func checkResolveCase(options languageConformanceOptions, adapter SourceAdapterIdentity, testCase sourceCase,
	output []byte,
) ([]string, []LanguageDifference) {
	actual, err := validateSourceResolution(output, *testCase.resolve, adapter)
	if err != nil {
		return []string{err.Error()}, nil
	}
	differences := make([]LanguageDifference, 0)
	var expectedValue, actualValue any
	_ = json.Unmarshal(comparableResults(testCase.expected), &expectedValue)
	_ = json.Unmarshal(comparableResults(actual), &actualValue)
	collectDifferences("results", expectedValue, actualValue, &differences)
	again, err := runSourceAdapter("", options.command, testCase.input, options.timeout)
	if err != nil || again.timedOut || string(again.stdout) != string(output) {
		return []string{"the adapter is not deterministic: a second run of the same request wrote other output"},
			differences
	}
	return nil, differences
}

// comparableResults drops error messages, which the comparison ignores.
func comparableResults(results []SourceResolveResult) []byte {
	cleaned := slices.Clone(results)
	for index, result := range cleaned {
		if result.Error != nil {
			cleaned[index].Error = &SourceResultError{Code: result.Error.Code}
		}
	}
	content, _ := json.Marshal(cleaned)
	return content
}

// writeSourceConformance writes the human report of a conformance run.
func writeSourceConformance(stdout io.Writer, result SourceConformanceResult) {
	_, _ = fmt.Fprintf(stdout, "stele %s · source conformance · %s %s · protocol version %d\n", Version,
		result.Adapter.Name, result.Adapter.Version, result.ProtocolVersion)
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
		for _, difference := range item.Differences {
			_, _ = fmt.Fprintf(stdout, "      %s: expected %s, got %s\n", difference.Path, difference.Expected,
				difference.Actual)
		}
	}
	_, _ = fmt.Fprintf(stdout, "%s: %d passed, %d failed\n", plural(len(result.Cases), "case"),
		len(result.Cases)-failed, failed)
}
