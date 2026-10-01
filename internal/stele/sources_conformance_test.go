package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// canonicalSourceFixtures is the repository's fixtures/source-adapter/v1.
func canonicalSourceFixtures(t *testing.T) string {
	t.Helper()
	directory, err := filepath.Abs(filepath.Join("..", "..", filepath.FromSlash(sourceFixturesPath)))
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

// localSourceCases writes two adapter-specific resolve cases.
func localSourceCases(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	writeFixture(t, directory, "pages/found/case.json", `{"description":"A page resolves",`+
		`"request":{"protocolVersion":1,"operation":"resolve","source":"docs","options":{},"locators":["alpha"]},`+
		`"expect":{"exitCode":0,"response":{"protocolVersion":1,"adapter":{"name":"x","version":"1"},"results":[`+
		`{"locator":"alpha","title":"Page alpha","text":"Rent split","url":"https://docs.example.com/alpha",`+
		`"version":"v-alpha"}]}}}`)
	writeFixture(t, directory, "pages/missing/case.json", `{"description":"A missing page is not found",`+
		`"request":{"protocolVersion":1,"operation":"resolve","source":"docs","options":{},"locators":["nope"]},`+
		`"expect":{"exitCode":0,"response":{"protocolVersion":1,"adapter":{"name":"x","version":"1"},"results":[`+
		`{"locator":"nope","error":{"code":"not-found","message":"any message"}}]}}}`)
	return directory
}

// runSourceConformanceCommand runs the conformance command.
func runSourceConformanceCommand(t *testing.T, arguments ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"sources", "conformance"}, arguments...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// @verifies scn.specsources.161d85a82fff.unit
func TestSourceConformancePassesAConformingAdapterAndNamesDifferences(t *testing.T) {
	cases := localSourceCases(t)
	command, _ := useSourceStub(t, "replay", map[string]string{"alpha": "Rent split"})
	code, _, stderr := runSourceConformanceCommand(t, "--fixtures", canonicalSourceFixtures(t), "--cases", cases,
		"--json", "--")
	if code != 2 || !strings.Contains(stderr, "usage") {
		t.Fatalf("conformance without a command = %d, %q", code, stderr)
	}
	code, stdout, stderr := runSourceConformanceCommand(t, append([]string{
		"--fixtures", canonicalSourceFixtures(t),
		"--cases", cases, "--json", "--",
	}, command...)...)
	var result SourceConformanceResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil || code != 0 || !result.Passed ||
		len(result.Cases) != 8 || result.Adapter.Name != "stele-source-stub" {
		t.Fatalf("conformance = %d, %q, %q", code, stdout, stderr)
	}
	useSourceStub(t, "rename", map[string]string{"alpha": "Rent split"})
	code, stdout, _ = runSourceConformanceCommand(t, append([]string{
		"--fixtures", canonicalSourceFixtures(t),
		"--cases", cases, "--",
	}, command...)...)
	if code != 1 || !strings.Contains(stdout, `results[0].title: expected "Page alpha", got "PAge alpha"`) ||
		!strings.Contains(stdout, "✗ local/pages/found") || !strings.Contains(stdout, "8 cases: 7 passed, 1 failed") {
		t.Fatalf("conformance with a renamed title = %d, %q", code, stdout)
	}
}

// @verifies scn.specsources.46af2bb863d4.unit
func TestSourceConformanceRefusesAnAdapterThatCannotBeDescribed(t *testing.T) {
	command, log := useSourceStub(t, "fail-describe", nil)
	code, _, stderr := runSourceConformanceCommand(t, append([]string{
		"--fixtures", canonicalSourceFixtures(t),
		"--",
	}, command...)...)
	if code != 2 || !strings.Contains(stderr, "exited with code 1") || !strings.Contains(stderr, "cannot describe") {
		t.Fatalf("conformance = %d, %q", code, stderr)
	}
	if requests := stubRequests(t, log); len(requests) != 1 {
		t.Fatalf("cases ran after a failed describe: %d requests", len(requests))
	}
}

// @verifies scn.specsources.9b78d4f67c10.unit
func TestCanonicalSourceCasesAreValid(t *testing.T) {
	cases, err := loadSourceCases(filepath.Join(canonicalSourceFixtures(t), "cases"), "")
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(cases))
	for _, item := range cases {
		ids = append(ids, item.id)
	}
	if strings.Join(ids, ",") != "protocol/describe,protocol/invalid-json,protocol/resolve-nothing,"+
		"protocol/unknown-field,protocol/unsupported-operation,protocol/unsupported-version" {
		t.Fatalf("cases = %v", ids)
	}
	for _, name := range []string{"request.schema.json", "response.schema.json", "mcp-options.schema.json"} {
		var schema map[string]any
		content, err := os.ReadFile(filepath.Join(canonicalSourceFixtures(t), name))
		if err != nil || json.Unmarshal(content, &schema) != nil || schema["$schema"] == nil {
			t.Fatalf("%s is not a JSON Schema: %v", name, err)
		}
	}
}

func TestSourceCasesMustBeWellFormed(t *testing.T) {
	resolve := `"request":{"protocolVersion":1,"operation":"resolve","source":"d","options":{},"locators":["a"]}`
	for content, problem := range map[string]string{
		`not json`: "case.json is invalid",
		`{"description":"d","expect":{"exitCode":0}}`: "either request or rawRequest",
		`{"description":"d","request":{"protocolVersion":1,"operation":"describe"},"expect":{"exitCode":0,` +
			`"response":{}}}`: "only a resolve case",
		`{"description":"d","request":{"protocolVersion":1,"operation":"resolve","source":"d","options":{},` +
			`"locators":["b","a"]},"expect":{"exitCode":0}}`: "sorted locators",
		`{"description":"d",` + resolve + `,"expect":{"exitCode":0}}`: "needs an expected response",
		`{"description":"d",` + resolve + `,"expect":{"exitCode":0,` +
			`"response":{"results":[]}}}`: "does not validate",
	} {
		directory := t.TempDir()
		writeFixture(t, directory, "one/case.json", content)
		if _, err := loadSourceCases(directory, ""); err == nil || !strings.Contains(err.Error(), problem) {
			t.Errorf("%s: err = %v, want %q", content, err, problem)
		}
	}
	directory := t.TempDir()
	writeFixture(t, directory, "one/case.json", `{"description":"d",`+resolve+`,"expect":{"exitCode":2}}`)
	if cases, err := loadSourceCases(directory, ""); err != nil || cases[0].resolve == nil {
		t.Fatalf("a refused resolve case = %#v, %v", cases, err)
	}
	if _, err := loadSourceCases(t.TempDir(), ""); err == nil {
		t.Fatal("a directory without cases must be refused")
	}
	unreadable := t.TempDir()
	if err := os.MkdirAll(filepath.Join(unreadable, "one", "case.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSourceCase(filepath.Join(unreadable, "one", "case.json"), "one"); err == nil {
		t.Fatal("an unreadable case must be refused")
	}
}

func TestSourceConformanceReportsEveryKindOfMisbehavior(t *testing.T) {
	fixtures := canonicalSourceFixtures(t)
	for name, answer := range map[string]func(map[string]any, int) (languageExchange, error){
		"start": func(map[string]any, int) (languageExchange, error) {
			return languageExchange{}, errors.New("no such program")
		},
		"invalid description": func(map[string]any, int) (languageExchange, error) {
			return languageExchange{stdout: []byte(`{}`)}, nil
		},
		"case start": func(request map[string]any, run int) (languageExchange, error) {
			if run == 1 {
				return languageExchange{stdout: []byte(sourceStubDescription)}, nil
			}
			return languageExchange{}, errors.New("gone")
		},
		"wrong answers": func(request map[string]any, run int) (languageExchange, error) {
			switch {
			case run <= 2:
				return languageExchange{stdout: []byte(sourceStubDescription + "x")}, nil
			case request["operation"] == "resolve":
				return languageExchange{stdout: []byte(`{"protocolVersion":1}`)}, nil
			}
			return languageExchange{exitCode: 0}, nil
		},
		"not deterministic": func(request map[string]any, run int) (languageExchange, error) {
			if request["operation"] == "resolve" {
				return languageExchange{stdout: []byte(`{"protocolVersion":1,"adapter":{"name":"stele-source-stub",` +
					`"version":"0.1.0"},"results":[]}` + strings.Repeat(" ", run))}, nil
			}
			if request["operation"] == "describe" {
				return languageExchange{stdout: []byte(sourceStubDescription)}, nil
			}
			return languageExchange{exitCode: 2}, nil
		},
	} {
		run := 0
		original := runSourceAdapter
		runSourceAdapter = func(_ string, _ []string, input []byte, _ time.Duration) (languageExchange, error) {
			run++
			var request map[string]any
			_ = json.Unmarshal(input, &request)
			return answer(request, run)
		}
		code, stdout, stderr := runSourceConformanceCommand(t, "--fixtures", fixtures, "--", "stub")
		runSourceAdapter = original
		if code == 0 {
			t.Errorf("%s: conformance passed: %q %q", name, stdout, stderr)
		}
	}
	if code, _, _ := runSourceConformanceCommand(t, "--fixtures", t.TempDir(), "--", "stub"); code != 2 {
		t.Fatal("fixtures without cases must exit 2")
	}
	if code, _, _ := runSourceConformanceCommand(t, "--fixtures", fixtures, "--cases", t.TempDir(), "--",
		"stub"); code != 2 {
		t.Fatal("--cases without cases must exit 2")
	}
	original := executablePath
	t.Cleanup(func() { executablePath = original })
	executablePath = func() (string, error) { return "", errors.New("no executable") }
	if code, _, stderr := runSourceConformanceCommand(t, "--", "stub"); code != 2 || !strings.Contains(stderr,
		"pass --fixtures") {
		t.Fatalf("conformance without fixtures = %d, %q", code, stderr)
	}
}

func TestSourceConformanceFindsTheCasesBesideTheExecutable(t *testing.T) {
	installed := t.TempDir()
	if err := os.CopyFS(filepath.Join(installed, filepath.FromSlash(sourceFixturesPath)),
		os.DirFS(canonicalSourceFixtures(t))); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, installed, "bin/stele", "")
	original := executablePath
	t.Cleanup(func() { executablePath = original })
	executablePath = func() (string, error) { return filepath.Join(installed, "bin", "stele"), nil }
	command, _ := useSourceStub(t, "replay", nil)
	if code, stdout, stderr := runSourceConformanceCommand(t, append([]string{"--"}, command...)...); code != 0 ||
		!strings.Contains(stdout, "6 cases: 6 passed, 0 failed") {
		t.Fatalf("conformance = %d, %q, %q", code, stdout, stderr)
	}
}
