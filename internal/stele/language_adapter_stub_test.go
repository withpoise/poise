package stele

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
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
