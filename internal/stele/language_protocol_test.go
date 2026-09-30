package stele

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// validAnalyzeResponse is a valid response to validAnalyzeRequest, as
// decoded JSON, for tests to change one value at a time.
func validAnalyzeResponse() map[string]any {
	var response map[string]any
	_ = json.Unmarshal([]byte(`{
  "protocolVersion": 1,
  "adapter": {"name": "stele-stub", "version": "0.0.1"},
  "files": [
    {
      "path": "a.go",
      "language": "go",
      "role": "code",
      "declarations": [
        {"kind": "type", "name": "Cart", "exported": true, "line": 3, "endLine": 5},
        {"kind": "method", "name": "Cart.Add", "exported": true, "line": 7, "endLine": 7}
      ],
      "tests": [],
      "annotations": [
        {"tag": "implements", "text": "req.cart.1a2b3c4d5e6f", "line": 2, "column": 4, "binding": {"declaration": 0}},
        {"tag": "implements", "text": "req.cart.2b3c4d5e6f7a", "line": 6, "column": 4, "binding": null}
      ],
      "dependencies": [
        {"specifier": "example.com/shop/cart", "kind": "static", "line": 1, "resolved": "cart"},
        {"specifier": "fmt", "kind": "static", "line": 1, "resolved": null}
      ]
    },
    {
      "path": "a_test.go",
      "language": "go",
      "role": "test",
      "declarations": [],
      "tests": [
        {"kind": "suite", "titlePath": [{"title": "cart"}], "line": 2, "endLine": 6},
        {"kind": "test", "titlePath": [{"title": "cart"}, {"title": "adds %s", "template": true}],
         "line": 3, "endLine": 3},
        {"kind": "test", "titlePath": [{"title": "cart"}, {"title": null}], "line": 4, "endLine": 4}
      ],
      "annotations": [
        {"tag": "verifies", "text": "scn.cart.3c4d5e6f7a8b.unit", "line": 1, "column": 1, "binding": {"test": 0}}
      ],
      "dependencies": []
    },
    {"path": "broken.go", "error": {"code": "syntax", "message": "expected declaration", "line": 2}}
  ],
  "inputs": ["go.mod"]
}`), &response)
	return response
}

func validAnalyzeContext() languageAnalyzeContext {
	return languageAnalyzeContext{
		request: LanguageAnalyzeRequest{
			ProtocolVersion: 1, Operation: "analyze", Root: "/work", Tags: []string{"implements", "verifies"},
			Files: []LanguageRequestFile{{Path: "a_test.go"}, {Path: "broken.go"}, {Path: "a.go"}},
		},
		adapter:   &stubIdentity,
		languages: map[string]bool{"go": true},
		lines:     map[string]int{"a.go": 8, "a_test.go": 7},
	}
}

// jsonAt returns the object or list at a dotted path of decoded JSON, where
// numeric segments index lists.
func jsonAt(value any, path string) any {
	if path == "" {
		return value
	}
	for segment := range strings.SplitSeq(path, ".") {
		switch typed := value.(type) {
		case map[string]any:
			value = typed[segment]
		case []any:
			index := 0
			for _, digit := range segment {
				index = index*10 + int(digit-'0')
			}
			value = typed[index]
		}
	}
	return value
}

func objectAt(value any, path string) map[string]any {
	object, _ := jsonAt(value, path).(map[string]any)
	return object
}

func listAt(value any, path string) []any {
	list, _ := jsonAt(value, path).([]any)
	return list
}

func encodeJSON(t *testing.T, value any) []byte {
	t.Helper()
	content, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestValidAnalyzeResponseDecodes(t *testing.T) {
	response, problems := decodeLanguageAnalyze(encodeJSON(t, validAnalyzeResponse()), validAnalyzeContext())
	if len(problems) > 0 {
		t.Fatalf("problems = %v", problems)
	}
	if len(response.Files) != 3 || response.Files[2].Error.Line != 2 ||
		!response.Files[1].Tests[1].TitlePath[1].Template ||
		response.Files[1].Tests[2].TitlePath[1].Title != nil || *response.Files[0].Dependencies[0].Resolved != "cart" {
		t.Fatalf("response = %#v", response)
	}
	encoded := encodeJSON(t, response)
	fileError := `{"path":"broken.go","error":{"code":"syntax","message":"expected declaration","line":2}}`
	if !strings.Contains(string(encoded), fileError) ||
		!strings.Contains(string(encoded), `"tests":[],"annotations"`) {
		t.Fatalf("canonical JSON = %s", encoded)
	}
}

// @verifies scn.languageadapters.93d90a2ded34.unit
func TestAnalyzeResponseMissingARequestedFileIsRejected(t *testing.T) {
	response := validAnalyzeResponse()
	files := listAt(response, "files")
	response["files"] = files[:2]
	_, problems := decodeLanguageAnalyze(encodeJSON(t, response), validAnalyzeContext())
	if !slices.Contains(problems, `files: "broken.go" is missing`) {
		t.Fatalf("problems = %v", problems)
	}
}

// @verifies scn.languageadapters.a804a93f3043.unit
func TestAnalyzeResponseBindingToTheWrongInventoryIsRejected(t *testing.T) {
	response := validAnalyzeResponse()
	objectAt(response, "files.0.annotations.0")["binding"] = map[string]any{"test": 0}
	_, problems := decodeLanguageAnalyze(encodeJSON(t, response), validAnalyzeContext())
	want := "files[0] (a.go).annotations[0].binding: an annotation in a code file binds only to a declaration"
	if !slices.Contains(problems, want) {
		t.Fatalf("problems = %v", problems)
	}
}

// @verifies scn.languageadapters.1b447280282f.unit
func TestAnalyzeResponseWithAnUnknownFieldIsRejected(t *testing.T) {
	response := validAnalyzeResponse()
	objectAt(response, "files.0.declarations.1")["visibility"] = "public"
	_, problems := decodeLanguageAnalyze(encodeJSON(t, response), validAnalyzeContext())
	want := "files[0] (a.go).declarations[1].visibility: is not a field of the protocol"
	if !slices.Contains(problems, want) {
		t.Fatalf("problems = %v", problems)
	}
}

func TestAnalyzeResponseValidationFindings(t *testing.T) {
	set := func(path, field string, value any) func(map[string]any) {
		return func(response map[string]any) { objectAt(response, path)[field] = value }
	}
	remove := func(path, field string) func(map[string]any) {
		return func(response map[string]any) { delete(objectAt(response, path), field) }
	}
	swap := func(path string) func(map[string]any) {
		return func(response map[string]any) {
			list := listAt(response, path)
			list[0], list[1] = list[1], list[0]
		}
	}
	for _, test := range []struct {
		name   string
		change func(map[string]any)
		want   string
	}{
		{"version", set("", "protocolVersion", 2), "protocolVersion: must be the requested version 1"},
		{"version type", set("", "protocolVersion", "1"), "protocolVersion: must be an integer"},
		{"no version", remove("", "protocolVersion"), "protocolVersion: is required"},
		{"adapter", set("adapter", "version", "0.0.2"), "adapter: stele-stub 0.0.2 is not the described adapter"},
		{"adapter name", set("adapter", "name", "Stele"), `adapter.name: "Stele" must be lowercase`},
		{"adapter version", set("adapter", "version", "1 2"), `adapter.version: "1 2" must be non-empty`},
		{"adapter type", set("", "adapter", "stub"), "adapter: must be an object"},
		{"no adapter", remove("", "adapter"), "adapter: is required"},
		{"files type", set("", "files", "a.go"), "files: must be an array"},
		{"file type", set("", "files", []any{"a.go"}), "files[0]: must be an object"},
		{"extra file", func(response map[string]any) {
			response["files"] = append(listAt(response, "files"), map[string]any{
				"path": "c.go", "error": map[string]any{"code": "unreadable", "message": "gone"},
			})
		}, `files: "c.go" was not requested`},
		{"file order", swap("files"), `files: must be sorted and unique; "a.go" follows "a_test.go"`},
		{"path type", set("files.0", "path", 1), "files[0].path: must be a string"},
		{"language", set("files.0", "language", "rust"), `files[0] (a.go).language: "rust" is not a language`},
		{"role", set("files.0", "role", "fixture"), `files[0] (a.go).role: "fixture" is not a role`},
		{"no tests", remove("files.0", "tests"), "files[0] (a.go).tests: is required"},
		{
			"tests in code", set("files.0", "tests", jsonAt(validAnalyzeResponse(), "files.1.tests")),
			"files[0] (a.go).tests: a code file has no tests",
		},
		{"file error type", set("files.2", "error", "broken"), "files[2] (broken.go).error: must be an object"},
		{"file error code", set("files.2.error", "code", "crash"), `error.code: "crash" is not a file error code`},
		{"file error message", set("files.2.error", "message", ""), "error.message: must not be empty"},
		{"file error line", set("files.2.error", "line", 0), "error.line: must be at least 1"},
		{"file error and language", set("files.2", "language", "go"), "files[2] (broken.go).language: is not a field"},
		{"declaration type", set("files.0", "declarations", []any{1}), "declarations[0]: must be an object"},
		{"declaration kind", set("files.0.declarations.0", "kind", "struct"), `"struct" is not a declaration kind`},
		{"declaration name", set("files.0.declarations.0", "name", ""), "declarations[0].name: must not be empty"},
		{"exported type", set("files.0.declarations.0", "exported", "yes"), "exported: must be true or false"},
		{"line zero", set("files.0.declarations.0", "line", 0), "declarations[0].line: must be at least 1"},
		{"line beyond", set("files.0.declarations.1", "endLine", 9), "endLine: 9 is beyond the file's last line 8"},
		{"end before line", set("files.0.declarations.0", "endLine", 2), "endLine: 2 precedes line 3"},
		{"declaration order", swap("files.0.declarations"), "declarations[1]: is out of order"},
		{"ambiguous order", func(response map[string]any) {
			declarations := listAt(response, "files.0.declarations")
			twin := map[string]any{"kind": "type", "name": "Cart", "exported": false, "line": 3, "endLine": 5}
			objectAt(response, "files.0")["declarations"] = append(declarations[:1], twin)
		}, "declarations[1]: has the sort key of the entry before it but differs"},
		{"test type", set("files.1", "tests", []any{"TestAdd"}), "tests[0]: must be an object"},
		{"test kind", set("files.1.tests.0", "kind", "case"), `"case" is not a test kind`},
		{"test order", swap("files.1.tests"), "tests[1]: is out of order"},
		{"no titles", set("files.1.tests.0", "titlePath", []any{}), "titlePath: must list at least one title"},
		{"title type", set("files.1.tests.0", "titlePath", []any{"cart"}), "titlePath[0]: must be an object"},
		{"title value", set("files.1.tests.0.titlePath.0", "title", 3), "title: must be a string or null"},
		{"empty title", set("files.1.tests.0.titlePath.0", "title", ""), "title: must not be empty; use null"},
		{"template false", set("files.1.tests.0.titlePath.0", "template", false), "template: is written only as true"},
		{"template null", set("files.1.tests.2.titlePath.1", "template", true), "template: needs a title"},
		{"annotation type", set("files.0", "annotations", []any{[]any{}}), "annotations[0]: must be an object"},
		{"tag", set("files.0.annotations.0", "tag", "presents"), `tag: "presents" was not requested`},
		{"text", set("files.0.annotations.0", "text", " req"), `text: " req" must be non-empty, trimmed`},
		{"column", set("files.0.annotations.0", "column", 0), "annotations[0].column: must be at least 1"},
		{"annotation order", swap("files.0.annotations"), "annotations[1]: is out of order or at the same position"},
		{"no binding", remove("files.0.annotations.0", "binding"), "annotations[0].binding: is required"},
		{"binding type", set("files.0.annotations.0", "binding", 0), "annotations[0].binding: must be an object"},
		{
			"binding both", set("files.0.annotations.0", "binding", map[string]any{"declaration": 0, "test": 0}),
			"binding: must name exactly one of declaration and test",
		},
		{
			"binding neither", set("files.0.annotations.0", "binding", map[string]any{}),
			"binding: must name exactly one of declaration and test",
		},
		{"binding to a declaration in a test file", set("files.1.annotations.0", "binding",
			map[string]any{"declaration": 0}), "an annotation in a test file binds only to a test"},
		{
			"missing declaration", set("files.0.annotations.0", "binding", map[string]any{"declaration": 5}),
			"binding: declaration 5 does not exist",
		},
		{
			"missing test", set("files.1.annotations.0", "binding", map[string]any{"test": -1}),
			"binding: test -1 does not exist",
		},
		{
			"binding before", set("files.0.annotations.1", "binding", map[string]any{"declaration": 0}),
			"declaration 0 starts on line 3, not after the annotation on line 6",
		},
		{"dependency type", set("files.0", "dependencies", []any{1}), "dependencies[0]: must be an object"},
		{"specifier", set("files.0.dependencies.0", "specifier", ""), "specifier: must not be empty"},
		{"dependency kind", set("files.0.dependencies.0", "kind", "weak"), `"weak" is not a dependency kind`},
		{"dependency line", set("files.0.dependencies.0", "line", 30), "line: 30 is beyond the file's last line 8"},
		{"resolved", set("files.0.dependencies.0", "resolved", "../cart"), `resolved: "../cart" must be a clean`},
		{"dependency order", swap("files.0.dependencies"), "dependencies[1]: is out of order"},
		{"inputs", set("", "inputs", []any{"b.mod", "a.mod"}), `inputs: must be sorted and unique`},
		{"input path", set("", "inputs", []any{"/go.mod"}), `inputs: "/go.mod" must be a clean relative path`},
		{"input requested", set("", "inputs", []any{"a.go"}), `inputs: "a.go" is a requested file`},
		{"input type", set("", "inputs", []any{1}), "inputs[0]: must be a string"},
		{"unknown", set("", "cache", true), "cache: is not a field of the protocol"},
	} {
		response := validAnalyzeResponse()
		test.change(response)
		_, problems := decodeLanguageAnalyze(encodeJSON(t, response), validAnalyzeContext())
		if !slices.ContainsFunc(problems, func(problem string) bool { return strings.Contains(problem, test.want) }) {
			t.Errorf("%s: problems = %v, want %q", test.name, problems, test.want)
		}
	}
}

func TestAnalyzeResponseThatIsNotAnObject(t *testing.T) {
	for _, input := range []string{`{`, `{} {}`, `[]`} {
		if _, problems := decodeLanguageAnalyze([]byte(input), validAnalyzeContext()); len(problems) == 0 {
			t.Errorf("%s decoded", input)
		}
	}
}

func TestExpectedResponsesIgnoreTheAdapter(t *testing.T) {
	context := validAnalyzeContext()
	context.adapter, context.lines = nil, nil
	response := validAnalyzeResponse()
	delete(response, "adapter")
	// Without the file's text, lines are not checked against it.
	objectAt(response, "files.0.declarations.1")["endLine"] = 99
	if _, problems := decodeLanguageAnalyze(encodeJSON(t, response), context); len(problems) > 0 {
		t.Fatalf("problems = %v", problems)
	}
}

// @verifies scn.languageadapters.bfaf8bd6e987.unit
func TestOutputDigestIgnoresFormatting(t *testing.T) {
	compact := encodeJSON(t, validAnalyzeResponse())
	var reordered strings.Builder
	reordered.WriteString("{\n  \"inputs\": [\"go.mod\"],\n")
	files, _ := json.MarshalIndent(validAnalyzeResponse()["files"], "  ", "    ")
	reordered.WriteString("  \"files\": " + string(files) + ",\n")
	reordered.WriteString("  \"adapter\": {\"version\": \"0.0.1\", \"name\": \"stele-stub\"},\n")
	reordered.WriteString("  \"protocolVersion\": 1\n}\n")
	first, problems := decodeLanguageAnalyze(compact, validAnalyzeContext())
	second, otherProblems := decodeLanguageAnalyze([]byte(reordered.String()), validAnalyzeContext())
	if len(problems)+len(otherProblems) > 0 {
		t.Fatalf("problems = %v %v", problems, otherProblems)
	}
	if string(compact) == reordered.String() || languageOutputDigest(first) != languageOutputDigest(second) ||
		!strings.HasPrefix(languageOutputDigest(first), "sha256:") || len(languageOutputDigest(first)) != 71 {
		t.Fatalf("digests = %s %s", languageOutputDigest(first), languageOutputDigest(second))
	}
	changed := validAnalyzeResponse()
	objectAt(changed, "files.0.declarations.0")["exported"] = false
	third, _ := decodeLanguageAnalyze(encodeJSON(t, changed), validAnalyzeContext())
	if languageOutputDigest(third) == languageOutputDigest(first) {
		t.Fatal("a changed value kept the digest")
	}
}

func TestDescribeResponseValidation(t *testing.T) {
	valid := `{"protocolVersion":1,"adapter":{"name":"stele-go","version":"0.1.0"},"protocolVersions":[1,2],` +
		`"languages":[{"id":"go","extensions":[".go"]},{"id":"templ","extensions":[".templ"]}]}`
	if describe, problems := decodeLanguageDescribe([]byte(valid)); len(problems) > 0 || len(describe.Languages) != 2 {
		t.Fatalf("valid describe = %#v, %v", describe, problems)
	}
	for _, test := range []struct{ input, want string }{
		{`[`, "not JSON"},
		{`"stele"`, "response: must be an object"},
		{strings.Replace(valid, `"protocolVersion":1`, `"protocolVersion":2`, 1), "protocolVersion: must be 1"},
		{strings.Replace(valid, `[1,2]`, `[]`, 1), "protocolVersions: must list at least one version"},
		{strings.Replace(valid, `[1,2]`, `[2,1]`, 1), "protocolVersions: must be sorted and unique"},
		{strings.Replace(valid, `[1,2]`, `[1,"2"]`, 1), "protocolVersions[1]: must be a positive integer"},
		{strings.Replace(valid, `[1,2]`, `[0,1]`, 1), "protocolVersions[0]: must be a positive integer"},
		{strings.Replace(valid, `"adapter":{"name":"stele-go","version":"0.1.0"},`, ``, 1), "adapter: is required"},
		{strings.Replace(valid, `"languages":[`, `"languages":["go",`, 1), "languages[0]: must be an object"},
		{strings.Replace(valid, `"id":"go"`, `"id":"Go"`, 1), `languages[0].id: "Go" must be lowercase`},
		{strings.Replace(valid, `[".go"]`, `[]`, 1), "languages[0].extensions: must list at least one extension"},
		{strings.Replace(valid, `[".go"]`, `["go"]`, 1), `"go" must be a lowercase extension`},
		{strings.Replace(valid, `[".go"]`, `[".go",1]`, 1), "languages[0].extensions[1]: must be a string"},
		{strings.Replace(valid, `".templ"`, `".go"`, 1), `languages[1].extensions: ".go" already belongs to go`},
		{strings.Replace(valid, `"id":"templ"`, `"id":"a"`, 1), `languages: must be sorted and unique`},
		{
			`{"protocolVersion":1,"adapter":{"name":"a","version":"1"},"protocolVersions":[1],"languages":[]}`,
			"languages: must list at least one language",
		},
		{
			strings.Replace(valid, `"protocolVersion":1,`, `"protocolVersion":1,"cache":1,`, 1),
			"cache: is not a field of the protocol",
		},
	} {
		if _, problems := decodeLanguageDescribe([]byte(test.input)); !slices.ContainsFunc(problems,
			func(problem string) bool { return strings.Contains(problem, test.want) }) {
			t.Errorf("%s: problems = %v, want %q", test.input, problems, test.want)
		}
	}
}

func TestLanguageRequestValidation(t *testing.T) {
	analyze := `{"protocolVersion":1,"operation":"analyze","root":"/work","tags":["implements"],` +
		`"files":[{"path":"a.go","content":"package a\n"}]}`
	request, problem := decodeLanguageRequest([]byte(analyze))
	if problem != nil || request.Root != "/work" || *request.Files[0].Content != "package a\n" {
		t.Fatalf("analyze = %#v, %v", request, problem)
	}
	if _, problem := decodeLanguageRequest([]byte(`{"protocolVersion":1,"operation":"describe"}`)); problem != nil {
		t.Fatalf("describe = %v", problem)
	}
	for _, test := range []struct{ input, code, want string }{
		{`{`, "invalid-request", "not JSON"},
		{`[]`, "invalid-request", "request: must be an object"},
		{`{"operation":"describe"}`, "invalid-request", "protocolVersion: is required"},
		{`{"protocolVersion":3,"operation":"analyze","more":1}`, "unsupported-version", "protocol version 3"},
		{`{"protocolVersion":1}`, "invalid-request", "operation: is required"},
		{`{"protocolVersion":1,"operation":"format","style":1}`, "unsupported-operation", `operation "format"`},
		{`{"protocolVersion":1,"operation":"describe","root":"/"}`, "invalid-request", "root: is not a field"},
		{strings.Replace(analyze, `"/work"`, `"work"`, 1), "invalid-request", `root: "work" must be an absolute path`},
		{
			strings.Replace(analyze, `["implements"]`, `["verifies","implements"]`, 1), "invalid-request",
			"tags: must be sorted and unique",
		},
		{strings.Replace(analyze, `["implements"]`, `["Implements"]`, 1), "invalid-request", `"Implements" must be`},
		{
			strings.Replace(analyze, `[{"path":"a.go","content":"package a\n"}]`, `[]`, 1), "invalid-request",
			"files: must list at least one file",
		},
		{
			strings.Replace(analyze, `{"path":"a.go","content":"package a\n"}`, `"a.go"`, 1), "invalid-request",
			"files[0]: must be an object",
		},
		{
			strings.Replace(analyze, `"content":"package a\n"`, `"content":1`, 1), "invalid-request",
			"files[0].content: must be a string",
		},
		{
			strings.Replace(analyze, `"a.go"`, `"./a.go"`, 1), "invalid-request",
			`"./a.go" must be a clean relative path`,
		},
		{
			strings.Replace(analyze, `{"path":"a.go","content":"package a\n"}`, `{"path":"a.go"},{"path":"a.go"}`, 1),
			"invalid-request", `files[1].path: "a.go" is listed twice`,
		},
	} {
		_, problem := decodeLanguageRequest([]byte(test.input))
		if problem == nil || problem.code != test.code || !strings.Contains(problem.message, test.want) {
			t.Errorf("%s: problem = %#v, want %s %q", test.input, problem, test.code, test.want)
		}
	}
}

func TestLanguageErrorResponseValidation(t *testing.T) {
	response, problems := decodeLanguageError([]byte(
		`{"protocolVersions":[1],"error":{"code":"unsupported-version","message":"no"}}`))
	if len(problems) > 0 || response.Error.Code != "unsupported-version" {
		t.Fatalf("error response = %#v, %v", response, problems)
	}
	for _, test := range []struct{ input, want string }{
		{`{`, "not JSON"},
		{`1`, "response: must be an object"},
		{`{"protocolVersions":["1"],"error":{"code":"invalid-request","message":""}}`, "protocolVersions[0]: must be"},
		{`{"protocolVersions":[1],"error":"no"}`, "error: must be an object"},
		{`{"protocolVersions":[1],"error":{"code":"crash","message":""}}`, `"crash" is not an error code`},
		{`{"protocolVersions":[1]}`, "error: is required"},
	} {
		if _, problems := decodeLanguageError([]byte(test.input)); !slices.ContainsFunc(problems,
			func(problem string) bool { return strings.Contains(problem, test.want) }) {
			t.Errorf("%s: problems = %v, want %q", test.input, problems, test.want)
		}
	}
}

func TestProtocolPathsAndTitles(t *testing.T) {
	for name, want := range map[string]bool{
		"a.go": true, "src/a.ts": true, ".": false, "": false, "/a": false, "a/../b": false, "../a": false, "..": false,
		"a/": false, "a//b": false, `a\b`: false, "./a": false,
	} {
		if protocolPath(name, false) != want {
			t.Errorf("protocolPath(%q) = %v", name, !want)
		}
	}
	if !protocolPath(".", true) {
		t.Error("the root is not a resolved path")
	}
	exact, other := "b", "a"
	for _, test := range []struct {
		a, b LanguageTitle
		want int
	}{
		{LanguageTitle{}, LanguageTitle{Title: &exact}, -1},
		{LanguageTitle{Title: &exact}, LanguageTitle{}, 1},
		{LanguageTitle{}, LanguageTitle{}, 0},
		{LanguageTitle{Title: &other}, LanguageTitle{Title: &exact}, -1},
		{LanguageTitle{Title: &exact}, LanguageTitle{Title: &exact, Template: true}, -1},
	} {
		if got := compareTitles(test.a, test.b); got != test.want {
			t.Errorf("compareTitles(%#v, %#v) = %d", test.a, test.b, got)
		}
	}
}

// The JSON Schemas list the same values as the validator.
func TestLanguageSchemasMatchTheValidator(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(canonicalLanguageFixtures(t), "response.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(content, &schema); err != nil {
		t.Fatal(err)
	}
	enum := func(path string) []string {
		values := make([]string, 0)
		for _, value := range listAt(schema, path+".enum") {
			text, _ := value.(string)
			values = append(values, text)
		}
		return values
	}
	for path, want := range map[string][]string{
		"$defs.declaration.properties.kind":                languageDeclarationKinds,
		"$defs.test.properties.kind":                       languageTestKinds,
		"$defs.dependency.properties.kind":                 languageDependencyKinds,
		"$defs.file.properties.role":                       languageRoles,
		"$defs.fileError.properties.error.properties.code": languageFileErrorCodes,
		"$defs.error.properties.error.properties.code":     languageRequestErrorCodes,
	} {
		if got := enum(path); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", path, got, want)
		}
	}
}

// frozenLanguageSchemas are the SHA-256 digests of the version 1 schemas as
// the release that froze the protocol ships them.
var frozenLanguageSchemas = map[string]string{
	"request.schema.json":  "ad126c6a42ee0b4143830f29207fa42baf39ced82e0dd05bcc7d6da1836a1f33",
	"response.schema.json": "bbc941a95e8484fc3a1f5ec1a35c0c328de3bf1d1bcdd3bf8de467093680e56b",
}

// @verifies scn.languageadapters.a45835c34fa3.unit
func TestTheVersion1SchemasAreFrozen(t *testing.T) {
	for name, digest := range frozenLanguageSchemas {
		content, err := os.ReadFile(filepath.Join(canonicalLanguageFixtures(t), name))
		if err != nil {
			t.Fatal(err)
		}
		if sha256Hex(content) != digest {
			t.Errorf("%s changed; protocol version 1 is frozen, so a change needs protocol version 2", name)
		}
	}
}
