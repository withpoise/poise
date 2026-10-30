package stele

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	// languageStubModeVariable makes the test binary a language adapter that
	// replays the canonical expected responses, changed by its mode.
	languageStubModeVariable = "STELE_TEST_LANGUAGE_ADAPTER"
	// languageStubLanguagesVariable lists the languages it describes.
	languageStubLanguagesVariable = "STELE_TEST_LANGUAGE_LANGUAGES"
	languageStubCasesVariable     = "STELE_TEST_LANGUAGE_CASES"
)

var languageStubExtensions = map[string][]string{
	"go":         {".go"},
	"typescript": {".cts", ".mts", ".ts", ".tsx"},
}

// runLanguageStub answers one request like an adapter. Modes:
//
//   - replay answers every case with its expected response;
//   - rename answers the Go declarations case with Cart.add for Cart.Add;
//   - order writes compact JSON when the request's first file sorts after its
//     last;
//   - sleep never answers the Go declarations case;
//   - fail-describe exits with code 1 on the describe request;
//   - v2 describes an adapter that supports only protocol version 2.
func runLanguageStub(mode string, stdin io.Reader, stdout, stderr io.Writer) int {
	if generic, found := strings.CutPrefix(mode, "generic-"); found {
		return runGenericLanguageStub(generic, stdin, stdout, stderr)
	}
	input, _ := io.ReadAll(stdin)
	request, problem := decodeLanguageRequest(input)
	if problem != nil {
		writeStubJSON(stdout, LanguageErrorResponse{
			ProtocolVersions: []int{1}, Error: LanguageRequestError{Code: problem.code, Message: problem.message},
		})
		return 2
	}
	if request.Operation == "describe" {
		return describeStub(mode, stdout, stderr)
	}
	response, found := replayStub(request)
	if !found {
		_, _ = fmt.Fprintln(stderr, "no canonical case matches the request")
		return 1
	}
	switch mode {
	case "rename":
		for index, file := range response.Files {
			for position, declaration := range file.Declarations {
				if declaration.Name == "Cart.Add" {
					response.Files[index].Declarations[position].Name = "Cart.add"
				}
			}
		}
	case "order":
		if request.Files[0].Path > request.Files[len(request.Files)-1].Path {
			content, _ := json.Marshal(response)
			_, _ = stdout.Write(content)
			return 0
		}
	case "sleep":
		declarations := func(file LanguageRequestFile) bool { return file.Path == "cart/cart.go" }
		if slices.ContainsFunc(request.Files, declarations) {
			time.Sleep(time.Minute)
		}
	}
	writeStubJSON(stdout, response)
	return 0
}

func describeStub(mode string, stdout, stderr io.Writer) int {
	if mode == "fail-describe" {
		_, _ = fmt.Fprintln(stderr, "the stub adapter is broken")
		return 1
	}
	describe := LanguageDescribeResponse{
		ProtocolVersion: 1, Adapter: stubIdentity, ProtocolVersions: []int{1},
	}
	if mode == "v2" {
		describe.ProtocolVersions = []int{2}
	}
	for id := range strings.SplitSeq(os.Getenv(languageStubLanguagesVariable), ",") {
		describe.Languages = append(describe.Languages,
			LanguageDescription{ID: id, Extensions: languageStubExtensions[id]})
	}
	writeStubJSON(stdout, describe)
	return 0
}

var stubIdentity = LanguageAdapterIdentity{Name: "stele-stub", Version: "0.0.1"}

// replayStub finds the canonical case with the request's tags and files,
// whatever their order, and returns its expected response.
func replayStub(request LanguageAnalyzeRequest) (LanguageAnalyzeResponse, bool) {
	cases, _ := loadLanguageCases(os.Getenv(languageStubCasesVariable), "")
	key := stubRequestKey(request)
	for _, candidate := range cases {
		if candidate.analyze != nil && stubRequestKey(*candidate.analyze) == key {
			response := *candidate.expected
			response.Adapter = stubIdentity
			return response, true
		}
	}
	return LanguageAnalyzeResponse{}, false
}

func stubRequestKey(request LanguageAnalyzeRequest) string {
	files := slices.Clone(request.Files)
	slices.SortFunc(files, func(a, b LanguageRequestFile) int { return strings.Compare(a.Path, b.Path) })
	key, _ := json.Marshal(struct {
		Tags  []string
		Files []LanguageRequestFile
	}{request.Tags, files})
	return string(key)
}

func writeStubJSON(stdout io.Writer, value any) {
	content, _ := json.MarshalIndent(value, "", "  ")
	_, _ = stdout.Write(append(content, '\n'))
}

const (
	// languageStubNameVariable and languageStubVersionVariable name the
	// adapter the generic stub describes.
	languageStubNameVariable    = "STELE_TEST_LANGUAGE_NAME"
	languageStubVersionVariable = "STELE_TEST_LANGUAGE_VERSION"
	// languageStubLogVariable is a file the generic stub appends each
	// request to, one JSON line per request.
	languageStubLogVariable = "STELE_TEST_LANGUAGE_LOG"
	// languageStubInputsVariable lists, comma-separated, the files the
	// generic stub reports reading.
	languageStubInputsVariable = "STELE_TEST_LANGUAGE_INPUTS"
)

var (
	stubAnnotationPattern  = regexp.MustCompile(`(?:#|//)\s*@(captures|implements|presents|verifies)\s+(\S.*?)\s*$`)
	stubDeclarationPattern = regexp.MustCompile(`^\s*(?:def|func|function|class)\s+([A-Za-z_]\w*)`)
	stubTestPattern        = regexp.MustCompile(`^\s*(?:def|func|function|test\()\s*"?((?:test|Test)\w*)`)
	// stubImportPattern reads `import "x"`, `import type "x"`, and
	// `import("x")` as a static, type, or dynamic dependency.
	stubImportPattern = regexp.MustCompile(`^\s*import\s*(type\s+)?(\()?\s*"([^"]+)"`)
)

// runGenericLanguageStub is an adapter for any language: it describes the
// name, version, and languages its environment gives, logs every request,
// and reports every commented annotation, binding it to a function or class
// on the next line. Modes: generic answers; drop leaves out the last file;
// fail exits with code 1 on analyze, and fail-outside when a file below lib/
// is requested; syntax reports a file that contains
// SYNTAX as a syntax error.
func runGenericLanguageStub(mode string, stdin io.Reader, stdout, stderr io.Writer) int {
	input, _ := io.ReadAll(stdin)
	if log := os.Getenv(languageStubLogVariable); log != "" {
		file, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		_, _ = file.Write(append(bytes.TrimSpace(input), '\n'))
		_ = file.Close()
	}
	request, _ := decodeLanguageRequest(input)
	name, described := os.Getenv(languageStubNameVariable), os.Getenv(languageStubLanguagesVariable)
	for _, argument := range os.Args[1:] {
		if spec, found := strings.CutPrefix(argument, "stub="); found {
			name, described, _ = strings.Cut(spec, ":")
		}
	}
	identity := LanguageAdapterIdentity{Name: name, Version: cmp.Or(os.Getenv(languageStubVersionVariable), "0.0.1")}
	languages := make([]LanguageDescription, 0)
	for id := range strings.SplitSeq(described, ",") {
		languages = append(languages, LanguageDescription{ID: id, Extensions: genericStubExtensions[id]})
	}
	if request.Operation == "describe" {
		writeStubJSON(stdout, LanguageDescribeResponse{
			ProtocolVersion: 1, Adapter: identity, ProtocolVersions: []int{1}, Languages: languages,
		})
		return 0
	}
	outside := func(file LanguageRequestFile) bool { return strings.HasPrefix(file.Path, "lib/") }
	if mode == "fail" || (mode == "fail-outside" && slices.ContainsFunc(request.Files, outside)) {
		_, _ = fmt.Fprintln(stderr, "the stub adapter failed")
		return 1
	}
	response := LanguageAnalyzeResponse{ProtocolVersion: 1, Adapter: identity, Inputs: []string{}}
	if inputs := os.Getenv(languageStubInputsVariable); inputs != "" {
		response.Inputs = strings.Split(inputs, ",")
	}
	files := slices.Clone(request.Files)
	slices.SortFunc(files, func(a, b LanguageRequestFile) int { return strings.Compare(a.Path, b.Path) })
	for _, file := range files {
		response.Files = append(response.Files, genericStubFile(mode, request.Root, file, languages))
	}
	if mode == "drop" {
		response.Files = response.Files[:len(response.Files)-1]
	}
	writeStubJSON(stdout, response)
	return 0
}

var genericStubExtensions = map[string][]string{
	"go":         {".go"},
	"javascript": {".js"},
	"kotlin":     {".kt"},
	"python":     {".py"},
	"swift":      {".swift"},
	"typescript": {".ts", ".tsx"},
}

func genericStubFile(mode, root string, file LanguageRequestFile, languages []LanguageDescription) LanguageFileResult {
	text := ""
	if file.Content != nil {
		text = *file.Content
	} else {
		content, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(file.Path)))
		text = string(content)
	}
	if mode == "syntax" && strings.Contains(text, "SYNTAX") {
		return LanguageFileResult{Path: file.Path, Error: &LanguageFileError{
			Code: "syntax", Message: "unexpected SYNTAX",
			Line: 2,
		}}
	}
	result := LanguageFileResult{Path: file.Path, Role: "code"}
	for _, language := range languages {
		if slices.Contains(language.Extensions, filepath.Ext(file.Path)) {
			result.Language = language.ID
		}
	}
	if strings.Contains(filepath.Base(file.Path), "test") {
		result.Role = "test"
	}
	lines := strings.Split(text, "\n")
	if result.Language == "swift" {
		swiftStubFile(root, &result, lines)
		return withStubAnnotations(result, lines)
	}
	if result.Language == "kotlin" {
		kotlinStubFile(&result, lines)
		return withStubAnnotations(result, lines)
	}
	for index, line := range lines {
		number := index + 1
		if match := stubDeclarationPattern.FindStringSubmatch(line); match != nil && result.Role == "code" {
			result.Declarations = append(result.Declarations, LanguageDeclaration{
				Kind: "function", Name: match[1], Exported: true, Line: number, EndLine: number,
			})
		}
		if match := stubTestPattern.FindStringSubmatch(line); match != nil && result.Role == "test" {
			title := match[1]
			result.Tests = append(result.Tests, LanguageTest{
				Kind: "test", TitlePath: []LanguageTitle{{Title: &title}}, Line: number, EndLine: number,
			})
		}
	}
	result.Dependencies = stubDependencies(root, file.Path, lines)
	return withStubAnnotations(result, lines)
}

// withStubAnnotations reports every commented annotation, bound to the
// declaration or test on the next line.
func withStubAnnotations(result LanguageFileResult, lines []string) LanguageFileResult {
	for index, line := range lines {
		match := stubAnnotationPattern.FindStringSubmatchIndex(line)
		if match == nil {
			continue
		}
		annotation := LanguageAnnotation{
			Tag: line[match[2]:match[3]], Text: line[match[4]:match[5]], Line: index + 1, Column: match[2],
		}
		for position, declaration := range result.Declarations {
			if declaration.Line == index+2 {
				annotation.Binding = &LanguageBinding{Declaration: &position}
			}
		}
		for position, test := range result.Tests {
			if test.Line == index+2 {
				annotation.Binding = &LanguageBinding{Test: &position}
			}
		}
		result.Annotations = append(result.Annotations, annotation)
	}
	return result
}

// stubDependencies reports each import line as a dependency: a relative
// specifier resolves against the file's folder, as itself or with .ts or .go
// appended, and any other to the repository path it names; each only when
// that file or folder exists.
func stubDependencies(root, file string, lines []string) []LanguageDependency {
	dependencies := make([]LanguageDependency, 0)
	for index, line := range lines {
		match := stubImportPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		specifier := match[3]
		dependency := LanguageDependency{Specifier: specifier, Kind: "static", Line: index + 1}
		switch {
		case match[1] != "":
			dependency.Kind = "type"
		case match[2] != "":
			dependency.Kind = "dynamic"
		}
		candidates := []string{specifier}
		if strings.HasPrefix(specifier, ".") {
			base := path.Join(path.Dir(file), specifier)
			candidates = []string{base, base + ".ts", base + ".go"}
		}
		for _, candidate := range candidates {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(candidate))); err == nil {
				resolved := candidate
				dependency.Resolved = &resolved
				break
			}
		}
		dependencies = append(dependencies, dependency)
	}
	return dependencies
}

// configureLanguageStub makes the test binary the generic stub adapter for
// the rest of the test, describing name and languages, and returns its
// command and the file its requests are logged to.
func configureLanguageStub(t *testing.T, mode, name, languages string) ([]string, string) {
	t.Helper()
	log := filepath.Join(t.TempDir(), "requests.jsonl")
	t.Setenv(languageStubModeVariable, "generic-"+mode)
	t.Setenv(languageStubNameVariable, name)
	t.Setenv(languageStubLanguagesVariable, languages)
	t.Setenv(languageStubLogVariable, log)
	return []string{os.Args[0]}, log
}

// loggedLanguageRequests reads the requests the generic stub logged.
func loggedLanguageRequests(t *testing.T, log string) []LanguageAnalyzeRequest {
	t.Helper()
	content, err := os.ReadFile(log)
	if err != nil {
		return nil
	}
	requests := make([]LanguageAnalyzeRequest, 0)
	for line := range strings.SplitSeq(strings.TrimSpace(string(content)), "\n") {
		var request LanguageAnalyzeRequest
		if err := json.Unmarshal([]byte(line), &request); err != nil {
			t.Fatal(err)
		}
		if request.Operation == "analyze" {
			requests = append(requests, request)
		}
	}
	return requests
}
