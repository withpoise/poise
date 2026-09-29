package stele

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
)

// languageProtocolVersion is the language-adapter protocol version this
// build speaks.
const languageProtocolVersion = 1

var (
	languageDeclarationKinds = []string{
		"function", "method", "class", "interface", "type", "enum", "variable", "constant", "field", "property",
		"namespace",
	}
	// languageTestKinds are in their sort order.
	languageTestKinds         = []string{"suite", "test", "step"}
	languageDependencyKinds   = []string{"static", "dynamic", "type"}
	languageFileErrorCodes    = []string{"syntax", "unreadable", "unsupported"}
	languageRequestErrorCodes = []string{"invalid-request", "unsupported-version", "unsupported-operation"}
	languageRoles             = []string{"code", "test"}
	languageOperations        = []string{"describe", "analyze"}

	languageAdapterNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	languageIDPattern          = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	languageExtensionPattern   = regexp.MustCompile(`^\.[a-z0-9][a-z0-9._-]*$`)
	languageTagPattern         = regexp.MustCompile(`^[a-z][a-z-]*$`)
)

// LanguageAdapterIdentity names an adapter and its version.
type LanguageAdapterIdentity struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// LanguageDescription is one language an adapter handles.
type LanguageDescription struct {
	ID         string   `json:"id"`
	Extensions []string `json:"extensions"`
}

// LanguageDescribeResponse is an adapter's answer to a describe request.
type LanguageDescribeResponse struct {
	ProtocolVersion  int                     `json:"protocolVersion"`
	Adapter          LanguageAdapterIdentity `json:"adapter"`
	ProtocolVersions []int                   `json:"protocolVersions"`
	Languages        []LanguageDescription   `json:"languages"`
}

// LanguageRequestFile is one file of an analyze request, with the unsaved
// text to analyze instead of the file on disk when Content is set.
type LanguageRequestFile struct {
	Path    string  `json:"path"`
	Content *string `json:"content,omitempty"`
}

// LanguageAnalyzeRequest asks an adapter to analyze files below Root.
type LanguageAnalyzeRequest struct {
	ProtocolVersion int                   `json:"protocolVersion"`
	Operation       string                `json:"operation"`
	Root            string                `json:"root"`
	Tags            []string              `json:"tags"`
	Files           []LanguageRequestFile `json:"files"`
}

// LanguageDeclaration is a named element that could carry an anchor.
type LanguageDeclaration struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Exported bool   `json:"exported"`
	Line     int    `json:"line"`
	EndLine  int    `json:"endLine"`
}

// LanguageTitle is one title of a test's title path: an exact title, a
// parameterized title pattern, or nil when it cannot be known statically.
type LanguageTitle struct {
	Title    *string `json:"title"`
	Template bool    `json:"template,omitempty"`
}

// LanguageTest is a suite, test, or step of a test file.
type LanguageTest struct {
	Kind      string          `json:"kind"`
	TitlePath []LanguageTitle `json:"titlePath"`
	Line      int             `json:"line"`
	EndLine   int             `json:"endLine"`
}

// LanguageBinding points an annotation at one declaration or one test of its
// file, by index.
type LanguageBinding struct {
	Declaration *int `json:"declaration,omitempty"`
	Test        *int `json:"test,omitempty"`
}

// LanguageAnnotation is one requested tag found in a comment, with the
// declaration or test it binds to, or nil.
type LanguageAnnotation struct {
	Tag     string           `json:"tag"`
	Text    string           `json:"text"`
	Line    int              `json:"line"`
	Column  int              `json:"column"`
	Binding *LanguageBinding `json:"binding"`
}

// LanguageDependency is a module a file refers to by a literal specifier,
// with its repository path when it resolves inside the root.
type LanguageDependency struct {
	Specifier string  `json:"specifier"`
	Kind      string  `json:"kind"`
	Line      int     `json:"line"`
	Resolved  *string `json:"resolved"`
}

// LanguageFileError is why an adapter could not analyze one file.
type LanguageFileError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Line    int    `json:"line,omitempty"`
}

// LanguageFileResult is the analysis of one file, or its error.
type LanguageFileResult struct {
	Path         string
	Error        *LanguageFileError
	Language     string
	Role         string
	Declarations []LanguageDeclaration
	Tests        []LanguageTest
	Annotations  []LanguageAnnotation
	Dependencies []LanguageDependency
}

// MarshalJSON writes a file error with only its path and error, and an
// analyzed file with every list, empty or not.
func (file LanguageFileResult) MarshalJSON() ([]byte, error) {
	if file.Error != nil {
		return json.Marshal(struct {
			Path  string             `json:"path"`
			Error *LanguageFileError `json:"error"`
		}{file.Path, file.Error})
	}
	return json.Marshal(struct {
		Path         string                `json:"path"`
		Language     string                `json:"language"`
		Role         string                `json:"role"`
		Declarations []LanguageDeclaration `json:"declarations"`
		Tests        []LanguageTest        `json:"tests"`
		Annotations  []LanguageAnnotation  `json:"annotations"`
		Dependencies []LanguageDependency  `json:"dependencies"`
	}{
		file.Path, file.Language, file.Role, protocolList(file.Declarations), protocolList(file.Tests),
		protocolList(file.Annotations), protocolList(file.Dependencies),
	})
}

func protocolList[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

// LanguageAnalyzeResponse is an adapter's answer to an analyze request.
type LanguageAnalyzeResponse struct {
	ProtocolVersion int                     `json:"protocolVersion"`
	Adapter         LanguageAdapterIdentity `json:"adapter"`
	Files           []LanguageFileResult    `json:"files"`
	Inputs          []string                `json:"inputs"`
}

// LanguageRequestError is why an adapter refused a request.
type LanguageRequestError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// LanguageErrorResponse is an adapter's answer to a refused request.
type LanguageErrorResponse struct {
	ProtocolVersions []int                `json:"protocolVersions"`
	Error            LanguageRequestError `json:"error"`
}

// languageAnalyzeContext is what an analyze response is validated against:
// the request, the described adapter and languages (nil when unknown), and
// the number of lines of each file whose text is known.
type languageAnalyzeContext struct {
	request   LanguageAnalyzeRequest
	adapter   *LanguageAdapterIdentity
	languages map[string]bool
	lines     map[string]int
}

// languageLineCount is the number of lines of a file's text: a trailing
// newline starts one more, empty, line.
func languageLineCount(text string) int {
	return strings.Count(text, "\n") + 1
}

// protocolReader reads decoded JSON strictly and collects every problem
// with the path of the value it concerns.
type protocolReader struct {
	problems []string
}

func (reader *protocolReader) fail(where, format string, values ...any) {
	reader.problems = append(reader.problems, where+": "+fmt.Sprintf(format, values...))
}

// protocolObject is one JSON object being read; close reports the fields no
// read asked for.
type protocolObject struct {
	reader *protocolReader
	path   string
	fields map[string]any
	seen   map[string]bool
}

// decodeProtocolJSON parses one JSON value, keeping numbers exact, and
// rejects trailing content.
func decodeProtocolJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("not JSON: %w", err)
	}
	if decoder.More() {
		return nil, fmt.Errorf("not JSON: content after the first value")
	}
	return value, nil
}

func (reader *protocolReader) object(where string, value any) (protocolObject, bool) {
	fields, ok := value.(map[string]any)
	if !ok {
		reader.fail(where, "must be an object")
		return protocolObject{}, false
	}
	return protocolObject{reader: reader, path: where, fields: fields, seen: map[string]bool{}}, true
}

// document reads the top-level object of a request or response, named label
// only when it is not an object; its fields are named without a prefix.
func (reader *protocolReader) document(label string, value any) (protocolObject, bool) {
	object, ok := reader.object(label, value)
	object.path = ""
	return object, ok
}

func (object protocolObject) at(name string) string {
	if object.path == "" {
		return name
	}
	return object.path + "." + name
}

// value returns a field, reporting it when required and missing.
func (object protocolObject) value(name string, required bool) (any, bool) {
	object.seen[name] = true
	value, present := object.fields[name]
	if !present && required {
		object.reader.fail(object.at(name), "is required")
	}
	return value, present
}

func (object protocolObject) text(name string) string {
	value, present := object.value(name, true)
	text, ok := value.(string)
	if present && !ok {
		object.reader.fail(object.at(name), "must be a string")
	}
	return text
}

// optionalText returns a string field that may be null or absent.
func (object protocolObject) optionalText(name string) *string {
	value, _ := object.value(name, true)
	if value == nil {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		object.reader.fail(object.at(name), "must be a string or null")
		return nil
	}
	return &text
}

func (object protocolObject) integer(name string, required bool) int {
	value, present := object.value(name, required)
	if !present {
		return 0
	}
	number, ok := value.(json.Number)
	integer, err := number.Int64()
	if !ok || err != nil {
		object.reader.fail(object.at(name), "must be an integer")
		return 0
	}
	return int(integer)
}

func (object protocolObject) boolean(name string) bool {
	value, present := object.value(name, true)
	flag, ok := value.(bool)
	if present && !ok {
		object.reader.fail(object.at(name), "must be true or false")
	}
	return flag
}

func (object protocolObject) list(name string) []any {
	value, present := object.value(name, true)
	items, ok := value.([]any)
	if present && !ok {
		object.reader.fail(object.at(name), "must be an array")
	}
	return items
}

func (object protocolObject) stringList(name string) []string {
	items := object.list(name)
	texts := make([]string, 0, len(items))
	for index, item := range items {
		text, ok := item.(string)
		if !ok {
			object.reader.fail(fmt.Sprintf("%s[%d]", object.at(name), index), "must be a string")
			continue
		}
		texts = append(texts, text)
	}
	return texts
}

func (object protocolObject) close() {
	for _, name := range protocolKeys(object.fields) {
		if !object.seen[name] {
			object.reader.fail(object.at(name), "is not a field of the protocol")
		}
	}
}

func protocolKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// oneOf reports a value outside its allowed set.
func (reader *protocolReader) oneOf(where, value string, allowed []string, noun string) {
	if !slices.Contains(allowed, value) {
		reader.fail(where, "%q is not %s; use %s", value, noun, strings.Join(allowed, ", "))
	}
}

// strictlyAscending reports texts that are not sorted and unique.
func (reader *protocolReader) strictlyAscending(where string, texts []string) {
	for index := 1; index < len(texts); index++ {
		if texts[index-1] >= texts[index] {
			reader.fail(where, "must be sorted and unique; %q follows %q", texts[index], texts[index-1])
			return
		}
	}
}

// protocolPath reports whether a path is repository-relative and clean. The
// root itself, ".", is allowed only where allowRoot is set.
func protocolPath(name string, allowRoot bool) bool {
	if name == "." {
		return allowRoot
	}
	return name != "" && !strings.HasPrefix(name, "/") && !strings.Contains(name, `\`) &&
		path.Clean(name) == name && name != ".." && !strings.HasPrefix(name, "../")
}

// decodeLanguageDescribe reads a describe response strictly.
//
// @implements req.languageadapters.a0b86dbb15ef
func decodeLanguageDescribe(data []byte) (LanguageDescribeResponse, []string) {
	var response LanguageDescribeResponse
	value, err := decodeProtocolJSON(data)
	if err != nil {
		return response, []string{err.Error()}
	}
	reader := &protocolReader{}
	object, ok := reader.document("response", value)
	if !ok {
		return response, reader.problems
	}
	response.ProtocolVersion = object.integer("protocolVersion", true)
	response.Adapter = readAdapterIdentity(reader, object)
	versions := object.list("protocolVersions")
	for index, item := range versions {
		number, isNumber := item.(json.Number)
		version, err := number.Int64()
		if !isNumber || err != nil || version < 1 {
			reader.fail(fmt.Sprintf("protocolVersions[%d]", index), "must be a positive integer")
			continue
		}
		response.ProtocolVersions = append(response.ProtocolVersions, int(version))
	}
	if !slices.IsSorted(response.ProtocolVersions) || len(slices.Compact(slices.Clone(response.ProtocolVersions))) !=
		len(response.ProtocolVersions) {
		reader.fail("protocolVersions", "must be sorted and unique")
	}
	if len(versions) == 0 {
		reader.fail("protocolVersions", "must list at least one version")
	} else if !slices.Contains(response.ProtocolVersions, languageProtocolVersion) {
		reader.fail("protocolVersions", "the adapter does not support protocol version %d", languageProtocolVersion)
	}
	if response.ProtocolVersion != languageProtocolVersion {
		reader.fail("protocolVersion", "must be %d", languageProtocolVersion)
	}
	response.Languages = readLanguages(reader, object.list("languages"))
	object.close()
	return response, reader.problems
}

func readAdapterIdentity(reader *protocolReader, parent protocolObject) LanguageAdapterIdentity {
	var identity LanguageAdapterIdentity
	value, present := parent.value("adapter", true)
	if !present {
		return identity
	}
	object, ok := reader.object("adapter", value)
	if !ok {
		return identity
	}
	identity.Name, identity.Version = object.text("name"), object.text("version")
	object.close()
	if !languageAdapterNamePattern.MatchString(identity.Name) {
		reader.fail("adapter.name", "%q must be lowercase letters, digits, '.', '_', and '-'", identity.Name)
	}
	if identity.Version == "" || strings.ContainsFunc(identity.Version, protocolWhitespace) {
		reader.fail("adapter.version", "%q must be non-empty without whitespace", identity.Version)
	}
	return identity
}

func protocolWhitespace(character rune) bool {
	return strings.ContainsRune(" \t\r\n\v\f", character)
}

func readLanguages(reader *protocolReader, items []any) []LanguageDescription {
	languages := make([]LanguageDescription, 0, len(items))
	owners := map[string]string{}
	for index, item := range items {
		where := fmt.Sprintf("languages[%d]", index)
		object, ok := reader.object(where, item)
		if !ok {
			continue
		}
		language := LanguageDescription{ID: object.text("id"), Extensions: object.stringList("extensions")}
		object.close()
		if !languageIDPattern.MatchString(language.ID) {
			reader.fail(where+".id", "%q must be lowercase letters, digits, and '-'", language.ID)
		}
		if len(language.Extensions) == 0 {
			reader.fail(where+".extensions", "must list at least one extension")
		}
		reader.strictlyAscending(where+".extensions", language.Extensions)
		for _, extension := range language.Extensions {
			if !languageExtensionPattern.MatchString(extension) {
				reader.fail(where+".extensions", "%q must be a lowercase extension starting with '.'", extension)
			}
			if owner, taken := owners[extension]; taken {
				reader.fail(where+".extensions", "%q already belongs to %s", extension, owner)
			}
			owners[extension] = language.ID
		}
		languages = append(languages, language)
	}
	if len(items) == 0 {
		reader.fail("languages", "must list at least one language")
	}
	ids := make([]string, 0, len(languages))
	for _, language := range languages {
		ids = append(ids, language.ID)
	}
	reader.strictlyAscending("languages", ids)
	return languages
}

// languageRequestProblem is why a request is refused, with the error code an
// adapter answers it with.
type languageRequestProblem struct {
	code    string
	message string
}

// decodeLanguageRequest reads a describe or analyze request strictly, as an
// adapter must, and returns the analyze request or why it is refused.
func decodeLanguageRequest(data []byte) (LanguageAnalyzeRequest, *languageRequestProblem) {
	var request LanguageAnalyzeRequest
	value, err := decodeProtocolJSON(data)
	if err != nil {
		return request, &languageRequestProblem{code: "invalid-request", message: err.Error()}
	}
	reader := &protocolReader{}
	object, ok := reader.document("request", value)
	if !ok {
		return request, &languageRequestProblem{code: "invalid-request", message: reader.problems[0]}
	}
	invalid := func() *languageRequestProblem {
		return &languageRequestProblem{code: "invalid-request", message: strings.Join(reader.problems, "; ")}
	}
	// The version is checked first: another version's request may have other
	// fields. An unknown operation may have other fields too.
	if request.ProtocolVersion = object.integer("protocolVersion", true); len(reader.problems) > 0 {
		return request, invalid()
	}
	if request.ProtocolVersion != languageProtocolVersion {
		return request, &languageRequestProblem{
			code:    "unsupported-version",
			message: fmt.Sprintf("protocol version %d is not supported", request.ProtocolVersion),
		}
	}
	if request.Operation = object.text("operation"); len(reader.problems) > 0 {
		return request, invalid()
	}
	if !slices.Contains(languageOperations, request.Operation) {
		return request, &languageRequestProblem{
			code: "unsupported-operation", message: fmt.Sprintf("operation %q is not supported", request.Operation),
		}
	}
	if request.Operation == "analyze" {
		request.Root = object.text("root")
		request.Tags = object.stringList("tags")
		request.Files = readRequestFiles(reader, object.list("files"))
		validateAnalyzeRequest(reader, request)
	}
	if object.close(); len(reader.problems) > 0 {
		return request, invalid()
	}
	return request, nil
}

func readRequestFiles(reader *protocolReader, items []any) []LanguageRequestFile {
	files := make([]LanguageRequestFile, 0, len(items))
	for index, item := range items {
		object, ok := reader.object(fmt.Sprintf("files[%d]", index), item)
		if !ok {
			continue
		}
		file := LanguageRequestFile{Path: object.text("path")}
		if value, present := object.value("content", false); present {
			content, isText := value.(string)
			if !isText {
				reader.fail(object.at("content"), "must be a string")
			}
			file.Content = &content
		}
		object.close()
		files = append(files, file)
	}
	return files
}

func validateAnalyzeRequest(reader *protocolReader, request LanguageAnalyzeRequest) {
	if !strings.HasPrefix(request.Root, "/") {
		reader.fail("root", "%q must be an absolute path", request.Root)
	}
	reader.strictlyAscending("tags", request.Tags)
	for _, tag := range request.Tags {
		if !languageTagPattern.MatchString(tag) {
			reader.fail("tags", "%q must be lowercase letters and '-'", tag)
		}
	}
	if len(request.Files) == 0 {
		reader.fail("files", "must list at least one file")
	}
	seen := map[string]bool{}
	for index, file := range request.Files {
		if !protocolPath(file.Path, false) {
			reader.fail(fmt.Sprintf("files[%d].path", index), "%q must be a clean relative path", file.Path)
		}
		if seen[file.Path] {
			reader.fail(fmt.Sprintf("files[%d].path", index), "%q is listed twice", file.Path)
		}
		seen[file.Path] = true
	}
}

// decodeLanguageError reads the error response of a refused request.
func decodeLanguageError(data []byte) (LanguageErrorResponse, []string) {
	var response LanguageErrorResponse
	value, err := decodeProtocolJSON(data)
	if err != nil {
		return response, []string{err.Error()}
	}
	reader := &protocolReader{}
	object, ok := reader.document("response", value)
	if !ok {
		return response, reader.problems
	}
	for index, item := range object.list("protocolVersions") {
		number, isNumber := item.(json.Number)
		version, err := number.Int64()
		if !isNumber || err != nil {
			reader.fail(fmt.Sprintf("protocolVersions[%d]", index), "must be an integer")
			continue
		}
		response.ProtocolVersions = append(response.ProtocolVersions, int(version))
	}
	if value, present := object.value("error", true); present {
		if errorObject, isObject := reader.object("error", value); isObject {
			response.Error = LanguageRequestError{Code: errorObject.text("code"), Message: errorObject.text("message")}
			errorObject.close()
			reader.oneOf("error.code", response.Error.Code, languageRequestErrorCodes, "an error code")
		}
	}
	object.close()
	return response, reader.problems
}

// decodeLanguageAnalyze reads an analyze response strictly against its
// request: every requested file once and in order, only protocol values,
// entries in protocol order, lines inside their files, and bindings to the
// right inventory after their annotation.
//
// @implements req.languageadapters.f30bde2029f3
func decodeLanguageAnalyze(data []byte, context languageAnalyzeContext) (LanguageAnalyzeResponse, []string) {
	var response LanguageAnalyzeResponse
	value, err := decodeProtocolJSON(data)
	if err != nil {
		return response, []string{err.Error()}
	}
	reader := &protocolReader{}
	object, ok := reader.document("response", value)
	if !ok {
		return response, reader.problems
	}
	response.ProtocolVersion = object.integer("protocolVersion", true)
	if response.ProtocolVersion != context.request.ProtocolVersion {
		reader.fail("protocolVersion", "must be the requested version %d", context.request.ProtocolVersion)
	}
	if context.adapter == nil {
		// An expected response carries no adapter; the conformance runner
		// ignores the adapter's identity.
		object.seen["adapter"] = true
	} else {
		response.Adapter = readAdapterIdentity(reader, object)
		if response.Adapter != *context.adapter {
			reader.fail("adapter", "%s %s is not the described adapter %s %s", response.Adapter.Name,
				response.Adapter.Version, context.adapter.Name, context.adapter.Version)
		}
	}
	response.Files = readFileResults(reader, object.list("files"), context)
	response.Inputs = object.stringList("inputs")
	validateInputs(reader, response.Inputs, context.request.Files)
	object.close()
	return response, reader.problems
}

func validateInputs(reader *protocolReader, inputs []string, requested []LanguageRequestFile) {
	reader.strictlyAscending("inputs", inputs)
	for _, input := range inputs {
		if !protocolPath(input, false) {
			reader.fail("inputs", "%q must be a clean relative path inside the root", input)
		}
		for _, file := range requested {
			if file.Path == input {
				reader.fail("inputs", "%q is a requested file", input)
			}
		}
	}
}

func readFileResults(reader *protocolReader, items []any, context languageAnalyzeContext) []LanguageFileResult {
	files := make([]LanguageFileResult, 0, len(items))
	for index, item := range items {
		if file, ok := readFileResult(reader, fmt.Sprintf("files[%d]", index), item, context); ok {
			files = append(files, file)
		}
	}
	requested := make([]string, 0, len(context.request.Files))
	for _, file := range context.request.Files {
		requested = append(requested, file.Path)
	}
	slices.Sort(requested)
	listed := make([]string, 0, len(files))
	for _, file := range files {
		listed = append(listed, file.Path)
		if !slices.Contains(requested, file.Path) {
			reader.fail("files", "%q was not requested", file.Path)
		}
	}
	for _, name := range requested {
		if !slices.Contains(listed, name) {
			reader.fail("files", "%q is missing", name)
		}
	}
	reader.strictlyAscending("files", listed)
	return files
}

func readFileResult(reader *protocolReader, where string, item any, context languageAnalyzeContext) (LanguageFileResult,
	bool,
) {
	object, ok := reader.object(where, item)
	if !ok {
		return LanguageFileResult{}, false
	}
	file := LanguageFileResult{Path: object.text("path")}
	object.path = fmt.Sprintf("%s (%s)", where, file.Path)
	if value, present := object.value("error", false); present {
		file.Error = readFileError(reader, object.at("error"), value)
		object.close()
		return file, true
	}
	file.Language, file.Role = object.text("language"), object.text("role")
	if context.languages != nil && !context.languages[file.Language] {
		reader.fail(object.at("language"), "%q is not a language the adapter described", file.Language)
	}
	reader.oneOf(object.at("role"), file.Role, languageRoles, "a role")
	// A file whose text is unknown has 0 lines, and its lines go unchecked.
	lines := context.lines[file.Path]
	file.Declarations = readDeclarations(reader, object, lines)
	file.Tests = readTests(reader, object, lines, file.Role)
	file.Annotations = readAnnotations(reader, object, context.request.Tags, lines)
	file.Dependencies = readDependencies(reader, object, lines)
	validateBindings(reader, object, file)
	object.close()
	return file, true
}

func readFileError(reader *protocolReader, where string, value any) *LanguageFileError {
	object, ok := reader.object(where, value)
	if !ok {
		return &LanguageFileError{}
	}
	fileError := &LanguageFileError{Code: object.text("code"), Message: object.text("message")}
	fileError.Line = object.integer("line", false)
	object.close()
	reader.oneOf(object.at("code"), fileError.Code, languageFileErrorCodes, "a file error code")
	if fileError.Message == "" {
		reader.fail(object.at("message"), "must not be empty")
	}
	if _, present := object.fields["line"]; present && fileError.Line < 1 {
		reader.fail(object.at("line"), "must be at least 1")
	}
	return fileError
}

// readProtocolLines reads an entry's line and endLine, and reports lines outside the
// file of lines lines, when that is known.
func readProtocolLines(reader *protocolReader, object protocolObject, lines int) (int, int) {
	line, endLine := object.integer("line", true), object.integer("endLine", true)
	checkProtocolLine(reader, object, "line", line, lines)
	checkProtocolLine(reader, object, "endLine", endLine, lines)
	if endLine < line {
		reader.fail(object.at("endLine"), "%d precedes line %d", endLine, line)
	}
	return line, endLine
}

func checkProtocolLine(reader *protocolReader, object protocolObject, name string, line, lines int) {
	switch {
	case line < 1:
		reader.fail(object.at(name), "must be at least 1")
	case lines > 0 && line > lines:
		reader.fail(object.at(name), "%d is beyond the file's last line %d", line, lines)
	}
}

func readDeclarations(reader *protocolReader, file protocolObject, lines int) []LanguageDeclaration {
	declarations := make([]LanguageDeclaration, 0)
	for index, item := range file.list("declarations") {
		object, ok := reader.object(fmt.Sprintf("%s[%d]", file.at("declarations"), index), item)
		if !ok {
			continue
		}
		declaration := LanguageDeclaration{Kind: object.text("kind"), Name: object.text("name")}
		declaration.Exported = object.boolean("exported")
		declaration.Line, declaration.EndLine = readProtocolLines(reader, object, lines)
		object.close()
		reader.oneOf(object.at("kind"), declaration.Kind, languageDeclarationKinds, "a declaration kind")
		if declaration.Name == "" {
			reader.fail(object.at("name"), "must not be empty")
		}
		declarations = append(declarations, declaration)
	}
	checkProtocolOrder(reader, file.at("declarations"), declarations, func(a, b LanguageDeclaration) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(b.EndLine, a.EndLine), strings.Compare(a.Name, b.Name),
			strings.Compare(a.Kind, b.Kind))
	})
	return declarations
}

// checkProtocolOrder reports entries out of the protocol's order, and entries with
// the same sort key that differ, whose order would be ambiguous.
func checkProtocolOrder[T any](reader *protocolReader, where string, entries []T, compare func(a, b T) int) {
	for index := 1; index < len(entries); index++ {
		switch order := compare(entries[index-1], entries[index]); {
		case order > 0:
			reader.fail(fmt.Sprintf("%s[%d]", where, index), "is out of order")
			return
		case order == 0 && !protocolJSONEqual(entries[index-1], entries[index]):
			reader.fail(fmt.Sprintf("%s[%d]", where, index), "has the sort key of the entry before it but differs")
			return
		}
	}
}

func protocolJSONEqual(a, b any) bool {
	first, _ := json.Marshal(a)
	second, _ := json.Marshal(b)
	return bytes.Equal(first, second)
}

func readTests(reader *protocolReader, file protocolObject, lines int, role string) []LanguageTest {
	tests := make([]LanguageTest, 0)
	items := file.list("tests")
	if len(items) > 0 && role == "code" {
		reader.fail(file.at("tests"), "a code file has no tests")
	}
	for index, item := range items {
		object, ok := reader.object(fmt.Sprintf("%s[%d]", file.at("tests"), index), item)
		if !ok {
			continue
		}
		test := LanguageTest{Kind: object.text("kind")}
		test.TitlePath = readTitlePath(reader, object)
		test.Line, test.EndLine = readProtocolLines(reader, object, lines)
		object.close()
		reader.oneOf(object.at("kind"), test.Kind, languageTestKinds, "a test kind")
		tests = append(tests, test)
	}
	checkProtocolOrder(reader, file.at("tests"), tests, func(a, b LanguageTest) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(b.EndLine, a.EndLine),
			cmp.Compare(slices.Index(languageTestKinds, a.Kind), slices.Index(languageTestKinds, b.Kind)),
			slices.CompareFunc(a.TitlePath, b.TitlePath, compareTitles))
	})
	return tests
}

// compareTitles orders an unknown title first, then titles by their text,
// and an exact title before a template with the same text.
func compareTitles(a, b LanguageTitle) int {
	switch {
	case a.Title == nil || b.Title == nil:
		return cmp.Compare(protocolRank(a.Title != nil), protocolRank(b.Title != nil))
	default:
		return cmp.Or(strings.Compare(*a.Title, *b.Title),
			cmp.Compare(protocolRank(a.Template), protocolRank(b.Template)))
	}
}

func protocolRank(value bool) int {
	if value {
		return 1
	}
	return 0
}

func readTitlePath(reader *protocolReader, test protocolObject) []LanguageTitle {
	items := test.list("titlePath")
	if len(items) == 0 {
		reader.fail(test.at("titlePath"), "must list at least one title")
	}
	titles := make([]LanguageTitle, 0, len(items))
	for index, item := range items {
		object, ok := reader.object(fmt.Sprintf("%s[%d]", test.at("titlePath"), index), item)
		if !ok {
			continue
		}
		title := LanguageTitle{Title: object.optionalText("title")}
		if value, present := object.value("template", false); present {
			if value != true {
				reader.fail(object.at("template"), "is written only as true")
			}
			title.Template = true
		}
		object.close()
		if title.Title != nil && *title.Title == "" {
			reader.fail(object.at("title"), "must not be empty; use null for an unknown title")
		}
		if title.Template && title.Title == nil {
			reader.fail(object.at("template"), "needs a title")
		}
		titles = append(titles, title)
	}
	return titles
}

func readAnnotations(reader *protocolReader, file protocolObject, tags []string, lines int) []LanguageAnnotation {
	annotations := make([]LanguageAnnotation, 0)
	for index, item := range file.list("annotations") {
		object, ok := reader.object(fmt.Sprintf("%s[%d]", file.at("annotations"), index), item)
		if !ok {
			continue
		}
		annotation := LanguageAnnotation{Tag: object.text("tag"), Text: object.text("text")}
		annotation.Line, annotation.Column = object.integer("line", true), object.integer("column", true)
		annotation.Binding = readBinding(reader, object)
		object.close()
		if !slices.Contains(tags, annotation.Tag) {
			reader.fail(object.at("tag"), "%q was not requested", annotation.Tag)
		}
		if annotation.Text == "" || annotation.Text != strings.TrimSpace(annotation.Text) ||
			strings.ContainsAny(annotation.Text, "\r\n") {
			reader.fail(object.at("text"), "%q must be non-empty, trimmed, and on one line", annotation.Text)
		}
		checkProtocolLine(reader, object, "line", annotation.Line, lines)
		if annotation.Column < 1 {
			reader.fail(object.at("column"), "must be at least 1")
		}
		annotations = append(annotations, annotation)
	}
	for index := 1; index < len(annotations); index++ {
		previous, current := annotations[index-1], annotations[index]
		if cmp.Or(cmp.Compare(previous.Line, current.Line), cmp.Compare(previous.Column, current.Column)) >= 0 {
			reader.fail(fmt.Sprintf("%s[%d]", file.at("annotations"), index), "is out of order or at the same position")
			break
		}
	}
	return annotations
}

func readBinding(reader *protocolReader, annotation protocolObject) *LanguageBinding {
	value, present := annotation.value("binding", true)
	if !present || value == nil {
		return nil
	}
	object, ok := reader.object(annotation.at("binding"), value)
	if !ok {
		return nil
	}
	binding := &LanguageBinding{}
	for _, name := range []string{"declaration", "test"} {
		if _, present := object.fields[name]; present {
			index := object.integer(name, true)
			if name == "declaration" {
				binding.Declaration = &index
			} else {
				binding.Test = &index
			}
		}
	}
	object.close()
	if (binding.Declaration == nil) == (binding.Test == nil) {
		reader.fail(object.path, "must name exactly one of declaration and test")
		return nil
	}
	return binding
}

// validateBindings checks that each annotation binds, in a code file, to a
// declaration and, in a test file, to a test that exists and starts after
// the annotation's line.
func validateBindings(reader *protocolReader, file protocolObject, result LanguageFileResult) {
	for index, annotation := range result.Annotations {
		binding := annotation.Binding
		if binding == nil {
			continue
		}
		where := fmt.Sprintf("%s[%d].binding", file.at("annotations"), index)
		target, line := "", 0
		switch {
		case binding.Declaration != nil && result.Role == "test":
			reader.fail(where, "an annotation in a test file binds only to a test")
			continue
		case binding.Test != nil && result.Role == "code":
			reader.fail(where, "an annotation in a code file binds only to a declaration")
			continue
		case binding.Declaration != nil:
			target = fmt.Sprintf("declaration %d", *binding.Declaration)
			if *binding.Declaration >= 0 && *binding.Declaration < len(result.Declarations) {
				line = result.Declarations[*binding.Declaration].Line
			}
		default:
			target = fmt.Sprintf("test %d", *binding.Test)
			if *binding.Test >= 0 && *binding.Test < len(result.Tests) {
				line = result.Tests[*binding.Test].Line
			}
		}
		switch {
		case line == 0:
			reader.fail(where, "%s does not exist", target)
		case line <= annotation.Line:
			reader.fail(where, "%s starts on line %d, not after the annotation on line %d", target, line,
				annotation.Line)
		}
	}
}

func readDependencies(reader *protocolReader, file protocolObject, lines int) []LanguageDependency {
	dependencies := make([]LanguageDependency, 0)
	for index, item := range file.list("dependencies") {
		object, ok := reader.object(fmt.Sprintf("%s[%d]", file.at("dependencies"), index), item)
		if !ok {
			continue
		}
		dependency := LanguageDependency{Specifier: object.text("specifier"), Kind: object.text("kind")}
		dependency.Line = object.integer("line", true)
		dependency.Resolved = object.optionalText("resolved")
		object.close()
		if dependency.Specifier == "" {
			reader.fail(object.at("specifier"), "must not be empty")
		}
		reader.oneOf(object.at("kind"), dependency.Kind, languageDependencyKinds, "a dependency kind")
		checkProtocolLine(reader, object, "line", dependency.Line, lines)
		if dependency.Resolved != nil && !protocolPath(*dependency.Resolved, true) {
			reader.fail(object.at("resolved"), "%q must be a clean relative path inside the root", *dependency.Resolved)
		}
		dependencies = append(dependencies, dependency)
	}
	checkProtocolOrder(reader, file.at("dependencies"), dependencies, func(a, b LanguageDependency) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), strings.Compare(a.Specifier, b.Specifier),
			strings.Compare(a.Kind, b.Kind))
	})
	return dependencies
}

// languageOutputDigest is the digest of a validated analyze response: the
// SHA-256 of its canonical JSON, in the protocol's field order without
// insignificant whitespace.
//
// @implements req.languageadapters.96b7ad7e0d4b
func languageOutputDigest(response LanguageAnalyzeResponse) string {
	canonical, _ := json.Marshal(response)
	sum := sha256.Sum256(canonical)
	return "sha256:" + hex.EncodeToString(sum[:])
}
