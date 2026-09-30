package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// canonicalLanguageFixtures is the repository's fixtures/language-adapter/v1.
func canonicalLanguageFixtures(t *testing.T) string {
	t.Helper()
	fixtures, err := filepath.Abs(filepath.Join("..", "..", filepath.FromSlash(languageFixturesPath)))
	if err != nil {
		t.Fatal(err)
	}
	return fixtures
}

// useLanguageStub makes the test binary, started as a command, the stub
// adapter of mode, describing languages, and returns the command.
func useLanguageStub(t *testing.T, mode string, languages ...string) []string {
	t.Helper()
	t.Setenv(languageStubModeVariable, mode)
	t.Setenv(languageStubLanguagesVariable, strings.Join(languages, ","))
	t.Setenv(languageStubCasesVariable, filepath.Join(canonicalLanguageFixtures(t), "cases"))
	return []string{os.Args[0]}
}

func runConformance(t *testing.T, arguments ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"language", "conformance"}, arguments...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func conformanceJSON(t *testing.T, stdout string) LanguageConformanceResult {
	t.Helper()
	var result LanguageConformanceResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("conformance output = %q: %v", stdout, err)
	}
	return result
}

func caseResult(t *testing.T, result LanguageConformanceResult, id string) LanguageCaseResult {
	t.Helper()
	for _, item := range result.Cases {
		if item.ID == id {
			return item
		}
	}
	t.Fatalf("no result for case %s in %#v", id, result.Cases)
	return LanguageCaseResult{}
}

// @verifies scn.languageadapters.9bfe5cad8da3.unit
func TestConformanceUsesTheDescribedLanguages(t *testing.T) {
	command := useLanguageStub(t, "replay", "go")
	describe, err := describeLanguageAdapter(languageConformanceOptions{command: command, timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	want := []LanguageDescription{{ID: "go", Extensions: []string{".go"}}}
	if describe.Adapter != stubIdentity || !protocolJSONEqual(describe.Languages, want) {
		t.Fatalf("description = %#v", describe)
	}
}

// @verifies scn.languageadapters.2d29588109cc.unit
func TestConformancePassesAnAdapterThatAnswersEveryCase(t *testing.T) {
	command := useLanguageStub(t, "replay", "go")
	code, stdout, stderr := runConformance(t, append([]string{
		"--fixtures", canonicalLanguageFixtures(t), "--json", "--",
	}, command...)...)
	if code != 0 {
		t.Fatalf("conformance = %d, %s %s", code, stdout, stderr)
	}
	result := conformanceJSON(t, stdout)
	languages := map[string]int{}
	for _, item := range result.Cases {
		languages[item.Language]++
		if !item.Passed {
			t.Errorf("case %s failed: %#v", item.ID, item)
		}
	}
	if languages[""] == 0 || languages["go"] == 0 || languages["typescript"] != 0 || !result.Passed {
		t.Fatalf("cases by language = %v, result %#v", languages, result)
	}
	if digest := caseResult(t, result, "go/declarations").Digest; !strings.HasPrefix(digest, "sha256:") {
		t.Fatalf("digest = %q", digest)
	}
}

// @verifies scn.languageadapters.fb4b912c346c.unit
func TestConformanceNamesTheDifferencesOfAFailedCase(t *testing.T) {
	command := useLanguageStub(t, "rename", "go")
	code, stdout, _ := runConformance(t, append([]string{"--fixtures", canonicalLanguageFixtures(t), "--"},
		command...)...)
	if code != 1 {
		t.Fatalf("conformance = %d, %s", code, stdout)
	}
	want := `files[0].declarations[10].name: expected "Cart.Add", got "Cart.add"`
	if !strings.Contains(stdout, markFail+" go/declarations") || !strings.Contains(stdout, want) ||
		!strings.Contains(stdout, markPass+" go/tests") {
		t.Fatalf("report = %s", stdout)
	}
}

// @verifies scn.languageadapters.36848aba0b48.unit
func TestConformanceRefusesAnAdapterThatCannotBeDescribed(t *testing.T) {
	command := useLanguageStub(t, "fail-describe", "go")
	code, stdout, stderr := runConformance(t, append([]string{"--fixtures", canonicalLanguageFixtures(t), "--"},
		command...)...)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "exited with code 1") ||
		!strings.Contains(stderr, "the stub adapter is broken") {
		t.Fatalf("conformance = %d, %q, %q", code, stdout, stderr)
	}
}

// @verifies scn.languageadapters.5eb969a6e60b.unit
func TestConformanceRejectsAnAdapterWithoutVersion1(t *testing.T) {
	command := useLanguageStub(t, "v2", "go")
	code, _, stderr := runConformance(t, append([]string{"--fixtures", canonicalLanguageFixtures(t), "--"},
		command...)...)
	if code != 2 || !strings.Contains(stderr, "does not support protocol version 1") {
		t.Fatalf("conformance = %d, %q", code, stderr)
	}
}

// @verifies scn.languageadapters.3ce596ac3f9a.unit
func TestConformanceStopsAnAdapterThatDoesNotAnswer(t *testing.T) {
	command := useLanguageStub(t, "sleep", "go")
	code, stdout, _ := runConformance(t, append([]string{
		"--fixtures", canonicalLanguageFixtures(t), "--timeout", "2s", "--json", "--",
	}, command...)...)
	result := conformanceJSON(t, stdout)
	declarations := caseResult(t, result, "go/declarations")
	if code != 1 || declarations.Passed || !slices.Contains(declarations.Problems, "timed out after 2s") {
		t.Fatalf("conformance = %d, %#v", code, declarations)
	}
	if !caseResult(t, result, "go/tests").Passed {
		t.Fatalf("the cases after a timeout did not run: %#v", result.Cases)
	}
}

// @verifies scn.languageadapters.584ffa76fa8c.unit
func TestConformanceFailsOutputThatDependsOnTheRequestOrder(t *testing.T) {
	command := useLanguageStub(t, "order", "go")
	_, stdout, _ := runConformance(t, append([]string{"--fixtures", canonicalLanguageFixtures(t), "--json", "--"},
		command...)...)
	result := conformanceJSON(t, stdout)
	errors := caseResult(t, result, "go/errors")
	if errors.Passed || !slices.ContainsFunc(errors.Problems, func(problem string) bool {
		return strings.Contains(problem, "not deterministic") && strings.Contains(problem, "reverse order")
	}) {
		t.Fatalf("go/errors = %#v", errors)
	}
	if !caseResult(t, result, "go/declarations").Passed {
		t.Fatalf("a single-file case failed: %#v", result.Cases)
	}
}

func TestConformanceRunsExtraCasesAndReportsUncoveredLanguages(t *testing.T) {
	command := useLanguageStub(t, "replay", "go", "typescript")
	extra := t.TempDir()
	writeCase(t, extra, "ruby-only", `{"description":"another language","language":"ruby",`+
		`"request":{"protocolVersion":1,"operation":"describe"},"expect":{"exitCode":0}}`)
	writeCase(t, extra, "again", `{"description":"describe again",`+
		`"request":{"protocolVersion":1,"operation":"describe"},"expect":{"exitCode":0}}`)
	fixtures := t.TempDir()
	writeCase(t, filepath.Join(fixtures, "cases"), "describe", `{"description":"describe",`+
		`"request":{"protocolVersion":1,"operation":"describe"},"expect":{"exitCode":0}}`)
	code, stdout, stderr := runConformance(t, append([]string{
		"--fixtures", fixtures, "--cases", extra, "--timeout=30s", "--",
	}, command...)...)
	if code != 0 || !strings.Contains(stdout, markPass+" local/again") || strings.Contains(stdout, "ruby-only") ||
		!strings.Contains(stdout, "no canonical cases for go") ||
		!strings.Contains(stdout, "no canonical cases for typescript") ||
		!strings.Contains(stdout, "2 cases: 2 passed") {
		t.Fatalf("conformance = %d, %s %s", code, stdout, stderr)
	}
}

func writeCase(t *testing.T, root, name, content string) {
	t.Helper()
	directory := filepath.Join(root, name)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "case.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// @verifies scn.languageadapters.b1cf3b206d37.unit
func TestCanonicalLanguageCasesAreValid(t *testing.T) {
	cases, err := loadLanguageCases(filepath.Join(canonicalLanguageFixtures(t), "cases"), "")
	if err != nil {
		t.Fatal(err)
	}
	languages := map[string]int{}
	for _, loaded := range cases {
		languages[loaded.language]++
		if loaded.exitCode == 0 && loaded.operation == "analyze" && loaded.expected == nil {
			t.Errorf("case %s has no expected response", loaded.id)
		}
	}
	for _, language := range []string{"", "go", "typescript"} {
		if languages[language] == 0 {
			t.Errorf("no %q cases in %v", language, languages)
		}
	}
	for _, schema := range []string{"request.schema.json", "response.schema.json"} {
		content, err := os.ReadFile(filepath.Join(canonicalLanguageFixtures(t), schema))
		if err != nil || !json.Valid(content) {
			t.Errorf("%s is not valid JSON: %v", schema, err)
		}
	}
}

func TestLanguageCommandRejectsInvalidArguments(t *testing.T) {
	for _, test := range []struct {
		arguments []string
		want      string
	}{
		{nil, "unknown language command"},
		{[]string{"lint"}, "unknown language command"},
		{[]string{"conformance"}, "usage: stele language conformance"},
		{[]string{"conformance", "--"}, "usage: stele language conformance"},
		{[]string{"conformance", "--verbose", "--", "adapter"}, "unknown or incomplete option --verbose"},
		{[]string{"conformance", "--cases"}, "unknown or incomplete option --cases"},
		{[]string{"conformance", "--verbose=1", "--", "adapter"}, "unknown option --verbose"},
		{[]string{"conformance", "--timeout", "soon", "--", "adapter"}, `--timeout "soon" must be a positive`},
		{[]string{"conformance", "--timeout=-1s", "--", "adapter"}, `--timeout "-1s" must be a positive`},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"language"}, test.arguments...), &stdout, &stderr); code != 2 ||
			!strings.Contains(stderr.String(), test.want) {
			t.Errorf("language %v = %d, %q", test.arguments, code, stderr.String())
		}
	}
}

func TestConformanceReportsSetupErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	code, _, stderr := runConformance(t, "--fixtures", missing, "--", "adapter")
	if code != 2 || !strings.Contains(stderr, "no conformance cases in") {
		t.Fatalf("missing fixtures = %d, %q", code, stderr)
	}
	code, _, stderr = runConformance(t, "--fixtures", canonicalLanguageFixtures(t), "--cases", missing, "--",
		"adapter")
	if code != 2 || !strings.Contains(stderr, "no conformance cases in") {
		t.Fatalf("missing extra cases = %d, %q", code, stderr)
	}
	code, _, stderr = runConformance(t, "--fixtures", canonicalLanguageFixtures(t), "--",
		filepath.Join(missing, "adapter"))
	if code != 2 || !strings.Contains(stderr, "could not be started") {
		t.Fatalf("missing adapter = %d, %q", code, stderr)
	}
	original := executablePath
	t.Cleanup(func() { executablePath = original })
	executablePath = func() (string, error) { return "", errors.New("no executable") }
	code, _, stderr = runConformance(t, "--", "adapter")
	if code != 2 || !strings.Contains(stderr, "locate the canonical cases: no executable; pass --fixtures") {
		t.Fatalf("no executable = %d, %q", code, stderr)
	}
}

func TestConformanceFindsTheCasesBesideTheExecutable(t *testing.T) {
	original := executablePath
	t.Cleanup(func() { executablePath = original })
	executablePath = func() (string, error) { return filepath.Join(t.TempDir(), "missing", "stele"), nil }
	fixtures, err := defaultLanguageFixtures()
	if err == nil {
		t.Fatalf("a missing executable resolved to %s", fixtures)
	}
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(directory, "dist", "stele")
	if err := os.WriteFile(executable, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "stele-link")
	if err := os.Symlink(executable, link); err != nil {
		t.Fatal(err)
	}
	executablePath = func() (string, error) { return link, nil }
	fixtures, err = defaultLanguageFixtures()
	resolved, _ := filepath.EvalSymlinks(directory)
	if err != nil || fixtures != filepath.Join(resolved, "fixtures", "language-adapter", "v1") {
		t.Fatalf("fixtures = %q, %v", fixtures, err)
	}
}

// fakeLanguageAdapter replaces the adapter process with answer, which gets
// each request and its run number, 1 for the first request.
func fakeLanguageAdapter(t *testing.T, answer func(request map[string]any, run int) (languageExchange, error)) {
	t.Helper()
	original := runLanguageAdapter
	t.Cleanup(func() { runLanguageAdapter = original })
	run := 0
	runLanguageAdapter = func(_ []string, input []byte, _ time.Duration) (languageExchange, error) {
		run++
		var request map[string]any
		_ = json.Unmarshal(input, &request)
		return answer(request, run)
	}
}

const fakeDescription = `{"protocolVersion":1,"adapter":{"name":"stele-stub","version":"0.0.1"},` +
	`"protocolVersions":[1],"languages":[{"id":"go","extensions":[".go"]}]}`

// fakeCases writes one describe, one refusal, and one analyze case.
func fakeCases(t *testing.T) string {
	t.Helper()
	fixtures := t.TempDir()
	cases := filepath.Join(fixtures, "cases")
	writeCase(t, cases, "describe", `{"description":"describe","request":{"protocolVersion":1,"operation":"describe"},`+
		`"expect":{"exitCode":0}}`)
	writeCase(t, cases, "refuse", `{"description":"refuse","rawRequest":"{",`+
		`"expect":{"exitCode":2,"error":"invalid-request"}}`)
	writeCase(t, cases, "analyze", `{"description":"analyze","language":"go","request":{"protocolVersion":1,`+
		`"operation":"analyze","tags":[],"files":[{"path":"a.go","content":"package a\n"},`+
		`{"path":"b.go","content":"package b\n"}]},`+
		`"expect":{"exitCode":0}}`)
	expected := `{"protocolVersion":1,"files":[` +
		`{"path":"a.go","language":"go","role":"code","declarations":[],"tests":[],"annotations":[],` +
		`"dependencies":[]},` +
		`{"path":"b.go","error":{"code":"syntax","message":"expected","line":1}}],"inputs":[]}`
	if err := os.WriteFile(filepath.Join(cases, "analyze", "expected.json"), []byte(expected), 0o644); err != nil {
		t.Fatal(err)
	}
	return fixtures
}

func fakeAnalyzeResponse(bError string) []byte {
	return []byte(`{"protocolVersion":1,"adapter":{"name":"stele-stub","version":"0.0.1"},"files":[` +
		`{"path":"a.go","language":"go","role":"code","declarations":[],"tests":[],"annotations":[],` +
		`"dependencies":[]},` +
		`{"path":"b.go","error":` + bError + `}],"inputs":[]}`)
}

func TestConformanceReportsEveryKindOfMisbehavior(t *testing.T) {
	good := fakeAnalyzeResponse(`{"code":"syntax","message":"other words"}`)
	for _, test := range []struct {
		name   string
		answer func(operation string, run int) (languageExchange, error)
		want   map[string]string
	}{
		{"passes, ignoring error messages and lines", func(operation string, run int) (languageExchange, error) {
			switch operation {
			case "describe":
				return languageExchange{stdout: []byte(fakeDescription)}, nil
			case "analyze":
				return languageExchange{stdout: good}, nil
			}
			return languageExchange{exitCode: 2, stdout: []byte(`{"protocolVersions":[1],` +
				`"error":{"code":"invalid-request","message":"no"}}`)}, nil
		}, map[string]string{"describe": "", "refuse": "", "analyze": ""}},
		{"cannot start after describing", func(operation string, run int) (languageExchange, error) {
			if run == 1 {
				return languageExchange{stdout: []byte(fakeDescription)}, nil
			}
			return languageExchange{}, errors.New("gone")
		}, map[string]string{
			"describe": "could not be started: gone", "refuse": "could not be started",
			"analyze": "could not be started",
		}},
		{"wrong exit codes", func(operation string, run int) (languageExchange, error) {
			if run == 1 {
				return languageExchange{stdout: []byte(fakeDescription)}, nil
			}
			return languageExchange{exitCode: 3, stderr: []byte(strings.Repeat("x", languageStderrLimit+10))}, nil
		}, map[string]string{
			"describe": "exited with code 3, expected 0", "refuse": "exited with code 3, expected 2",
			"analyze": strings.Repeat("x", languageStderrLimit) + "…",
		}},
		{"invalid answers", func(operation string, run int) (languageExchange, error) {
			switch {
			case run == 1:
				return languageExchange{stdout: []byte(fakeDescription)}, nil
			case operation == "":
				return languageExchange{exitCode: 2, stdout: []byte(`{}`)}, nil
			}
			return languageExchange{stdout: []byte(`{}`)}, nil
		}, map[string]string{
			"describe": "the description is invalid", "refuse": "the error response is invalid",
			"analyze": "the response is invalid",
		}},
		{"different answers", func(operation string, run int) (languageExchange, error) {
			switch {
			case run == 1:
				return languageExchange{stdout: []byte(fakeDescription)}, nil
			case operation == "describe":
				return languageExchange{stdout: []byte(strings.Replace(fakeDescription, "[1]", "[1,2]", 1))}, nil
			case operation == "analyze":
				return languageExchange{stdout: fakeAnalyzeResponse(`{"code":"unreadable","message":"m"}`)}, nil
			}
			return languageExchange{exitCode: 2, stdout: []byte(`{"protocolVersions":[1],` +
				`"error":{"code":"unsupported-version","message":"no"}}`)}, nil
		}, map[string]string{
			"describe": "differs from the first describe", "refuse": `error code "unsupported-version", expected`,
			"analyze": `files[1].error.code: expected "syntax", got "unreadable"`,
		}},
		{"second run fails", func(operation string, run int) (languageExchange, error) {
			switch {
			case operation == "describe":
				return languageExchange{stdout: []byte(fakeDescription)}, nil
			case operation != "analyze":
				return languageExchange{exitCode: 2, stdout: []byte(`{"protocolVersions":[1],` +
					`"error":{"code":"invalid-request","message":"no"}}`)}, nil
			case run == 3:
				return languageExchange{}, errors.New("gone")
			}
			return languageExchange{stdout: good}, nil
		}, map[string]string{"analyze": "could not be started again: gone"}},
		{"second run times out", func(operation string, run int) (languageExchange, error) {
			switch {
			case operation == "describe":
				return languageExchange{stdout: []byte(fakeDescription)}, nil
			case operation != "analyze":
				return languageExchange{exitCode: 2, stdout: []byte(`{"protocolVersions":[1],` +
					`"error":{"code":"invalid-request","message":"no"}}`)}, nil
			case run == 3:
				return languageExchange{timedOut: true}, nil
			}
			return languageExchange{stdout: good}, nil
		}, map[string]string{"analyze": "the second run, with the files in reverse order, timed out"}},
	} {
		fixtures := fakeCases(t)
		// After the describe request, the cases run in ID order: analyze twice, describe, refuse.
		fakeLanguageAdapter(t, func(request map[string]any, run int) (languageExchange, error) {
			operation, _ := request["operation"].(string)
			return test.answer(operation, run)
		})
		code, stdout, stderr := runConformance(t, "--fixtures", fixtures, "--json", "--", "adapter")
		result := conformanceJSON(t, stdout)
		for id, want := range test.want {
			item := caseResult(t, result, id)
			text := strings.Join(item.Problems, "\n")
			for _, difference := range item.Differences {
				text += "\n" + difference.Path + ": expected " + difference.Expected + ", got " + difference.Actual
			}
			if (want == "") != item.Passed || !strings.Contains(text, want) {
				t.Errorf("%s: %s = %#v, want %q (exit %d, %s)", test.name, id, item, want, code, stderr)
			}
		}
	}
}

func TestConformanceTextReportLimitsDifferences(t *testing.T) {
	differences := make([]LanguageDifference, languageDifferenceLimit+3)
	for index := range differences {
		differences[index] = LanguageDifference{Path: "files[0].path", Expected: `"a"`, Actual: `"b"`}
	}
	var stdout bytes.Buffer
	writeLanguageConformance(&stdout, LanguageConformanceResult{
		Adapter: stubIdentity, Cases: []LanguageCaseResult{{
			ID: "go/a", Description: "a", Problems: []string{"timed out after 1s"}, Differences: differences,
		}},
	})
	if strings.Count(stdout.String(), `files[0].path: expected "a", got "b"`) != languageDifferenceLimit ||
		!strings.Contains(stdout.String(), "3 more differences not shown; use --json") ||
		!strings.Contains(stdout.String(), "      timed out after 1s\n") ||
		!strings.Contains(stdout.String(), "1 case: 0 passed, 1 failed") {
		t.Fatalf("report = %s", stdout.String())
	}
}

func TestLanguageDifferencesNameMissingAndExtraValues(t *testing.T) {
	syntax := LanguageAnalyzeResponse{Files: []LanguageFileResult{
		{Path: "a.go", Error: &LanguageFileError{Code: "syntax"}},
	}}
	analyzed := LanguageAnalyzeResponse{Files: []LanguageFileResult{
		{Path: "a.go", Language: "go", Role: "code"}, {Path: "b.go", Language: "go", Role: "code"},
	}}
	texts := make([]string, 0)
	for _, difference := range languageDifferences(syntax, analyzed) {
		texts = append(texts, difference.Path+"="+difference.Expected+"→"+difference.Actual)
	}
	for _, want := range []string{
		`files[0].error={"code":"syntax","message":""}→null`, `files[0].language=null→"go"`,
		`files[0].declarations=null→[]`, `files[1]=(none)→{`,
	} {
		if !slices.ContainsFunc(texts, func(text string) bool { return strings.HasPrefix(text, want) }) {
			t.Errorf("differences %v lack %s", texts, want)
		}
	}
	if content, _ := json.Marshal(LanguageFileResult{Path: "a.go", Language: "go", Role: "code"}); !strings.Contains(
		string(content), `"declarations":[],"tests":[],"annotations":[],"dependencies":[]`) {
		t.Fatalf("an analyzed file without lists = %s", content)
	}
}

func TestLanguageCasesMustBeWellFormed(t *testing.T) {
	for _, test := range []struct {
		name, caseJSON, expected string
		project                  map[string]string
		want                     string
	}{
		{"not JSON", `{`, "", nil, "case.json:"},
		{
			"unknown field", `{"description":"d","expect":{"exitCode":0},"rawRequest":"","level":1}`, "", nil,
			"unknown field",
		},
		{"no description", `{"expect":{"exitCode":0},"rawRequest":""}`, "", nil, "needs a description"},
		{"no exit code", `{"description":"d","expect":{},"rawRequest":""}`, "", nil, "needs expect.exitCode"},
		{"two requests", `{"description":"d","expect":{"exitCode":2,"error":"invalid-request"},"rawRequest":"",` +
			`"request":{}}`, "", nil, "exactly one of request and rawRequest"},
		{
			"error with exit 0",
			`{"description":"d","expect":{"exitCode":0,"error":"invalid-request"},"rawRequest":""}`,
			"", nil, "an error code exactly when",
		},
		{
			"request not an object", `{"description":"d","expect":{"exitCode":0},"request":[]}`, "", nil,
			"request must be an object",
		},
		{"invalid request", `{"description":"d","expect":{"exitCode":0},"request":{"protocolVersion":1,` +
			`"operation":"analyze","tags":[],"files":[]}}`, "", nil, "the request is invalid"},
		{
			"no expected response", `{"description":"d","language":"go","expect":{"exitCode":0},"request":` +
				`{"protocolVersion":1,"operation":"analyze","tags":[],"files":[{"path":"a.go"}]}}`, "", nil,
			"expected.json",
		},
		{
			"invalid expected response", `{"description":"d","language":"go","expect":{"exitCode":0},"request":` +
				`{"protocolVersion":1,"operation":"analyze","tags":[],"files":[{"path":"a.go"}]}}`,
			`{"protocolVersion":1,"files":[],"inputs":[]}`, nil, `expected.json is invalid: files: "a.go" is missing`,
		},
		{
			"file not in the project", `{"description":"d","language":"go","expect":{"exitCode":0},"request":` +
				`{"protocolVersion":1,"operation":"analyze","tags":[],"files":[{"path":"a.go"}]}}`,
			`{"protocolVersion":1,"files":[{"path":"a.go","error":{"code":"syntax","message":"m"}}],"inputs":[]}`, nil,
			"a.go is neither in the project nor given as content",
		},
	} {
		root := t.TempDir()
		writeCase(t, root, "case", test.caseJSON)
		if test.expected != "" {
			expected := filepath.Join(root, "case", "expected.json")
			if err := os.WriteFile(expected, []byte(test.expected), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := loadLanguageCases(root, ""); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: err = %v, want %q", test.name, err, test.want)
		}
	}
}

func TestLanguageCaseThatCannotBeReadIsReported(t *testing.T) {
	root := t.TempDir()
	writeCase(t, root, "locked", `{}`)
	if err := os.Chmod(filepath.Join(root, "locked", "case.json"), 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLanguageCases(root, ""); err == nil || !strings.Contains(err.Error(), "conformance case locked") {
		t.Fatalf("err = %v", err)
	}
}

func TestConformanceReportsAProjectThatCannotBeCopied(t *testing.T) {
	fakeLanguageAdapter(t, func(map[string]any, int) (languageExchange, error) {
		return languageExchange{stdout: []byte(fakeDescription)}, nil
	})
	fixtures := t.TempDir()
	writeCase(t, filepath.Join(fixtures, "cases"), "file-project", `{"description":"d",`+
		`"request":{"protocolVersion":1,"operation":"describe"},"expect":{"exitCode":0}}`)
	if err := os.WriteFile(filepath.Join(fixtures, "cases", "file-project", "project"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	writeCase(t, filepath.Join(fixtures, "cases"), "unreadable", `{"description":"d",`+
		`"request":{"protocolVersion":1,"operation":"describe"},"expect":{"exitCode":0}}`)
	unreadable := filepath.Join(fixtures, "cases", "unreadable", "project", "a.go")
	if err := os.MkdirAll(filepath.Dir(unreadable), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unreadable, nil, 0o000); err != nil {
		t.Fatal(err)
	}
	_, stdout, _ := runConformance(t, "--fixtures", fixtures, "--json", "--", "adapter")
	result := conformanceJSON(t, stdout)
	for _, id := range []string{"file-project", "unreadable"} {
		item := caseResult(t, result, id)
		if item.Passed || !strings.Contains(item.Problems[0], "copy the case project") {
			t.Errorf("%s = %#v", id, item)
		}
	}
	t.Setenv("TMPDIR", filepath.Join(fixtures, "missing"))
	_, stdout, _ = runConformance(t, "--fixtures", fixtures, "--json", "--", "adapter")
	if item := caseResult(t, conformanceJSON(t, stdout), "unreadable"); !strings.Contains(item.Problems[0],
		"create the case project") {
		t.Errorf("unreadable = %#v", item)
	}
}

// @verifies scn.languageadapters.54e4b28dd69c.unit
func TestConformanceReportsTheFrozenProtocol(t *testing.T) {
	command := useLanguageStub(t, "replay", "go")
	arguments := append([]string{"--fixtures", canonicalLanguageFixtures(t), "--"}, command...)
	code, stdout, _ := runConformance(t, append([]string{"--json"}, arguments...)...)
	if result := conformanceJSON(t, stdout); code != 0 || result.Protocol != (LanguageProtocolStatus{
		Version: 1, Status: "frozen",
	}) {
		t.Fatalf("conformance = %d, %#v", code, result.Protocol)
	}
	if _, text, _ := runConformance(t, arguments...); !strings.Contains(text, "protocol version 1 (frozen)") {
		t.Fatalf("text = %s", text)
	}
}
