package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Advisory assessments are model-authored guidance for a human reviewer:
// what deserves attention in a change and why. Stele validates and stores
// them and shows them beside the review, bound to the snapshot digest they
// were produced for, and never lets them change a verdict.

const (
	advisorySchemaVersion = 1
	advisoryDirectory     = "advisory"
	advisoryDocumentLimit = 256 * 1024
	advisoryNameLimit     = 100
	advisorySummaryLimit  = 4000
	advisoryFocusLimit    = 300
	advisoryFocusCount    = 8
	advisoryRequirements  = 500
	advisoryReasonLimit   = 500
	advisoryReasonCount   = 5
	advisoryPathCount     = 20

	advisoryStateCurrent = "current"
	advisoryStateStale   = "stale"
	advisoryStateInvalid = "invalid"
)

// Problem codes of advisory validation.
const (
	advisoryUnreadable           = "ADVISORY_UNREADABLE"
	advisorySchema               = "ADVISORY_SCHEMA"
	advisoryUnknownField         = "ADVISORY_UNKNOWN_FIELD"
	advisoryLimit                = "ADVISORY_LIMIT"
	advisoryText                 = "ADVISORY_TEXT"
	advisoryMarkdown             = "ADVISORY_MARKDOWN"
	advisoryScope                = "ADVISORY_SCOPE"
	advisoryUnknownRequirement   = "ADVISORY_UNKNOWN_REQUIREMENT"
	advisoryDuplicateRequirement = "ADVISORY_DUPLICATE_REQUIREMENT"
	advisoryPath                 = "ADVISORY_PATH"
	advisoryStale                = "ADVISORY_STALE"
)

// AdvisoryV1 is one model-authored assessment of a change in one phase.
type AdvisoryV1 struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Change        string                `json:"change"`
	Phase         string                `json:"phase"`
	InputDigest   string                `json:"inputDigest"`
	GeneratedAt   string                `json:"generatedAt"`
	Generator     AdvisoryGenerator     `json:"generator"`
	Overview      AdvisoryOverview      `json:"overview"`
	Requirements  []AdvisoryRequirement `json:"requirements"`
}

// AdvisoryGenerator names what produced an advisory and who asked for it.
type AdvisoryGenerator struct {
	Name        string            `json:"name"`
	Model       string            `json:"model"`
	Version     string            `json:"version,omitempty"`
	RequestedBy AdvisoryRequester `json:"requestedBy"`
}

// AdvisoryRequester is how an advisory was requested; core sets it.
type AdvisoryRequester struct {
	Via      string `json:"via"`
	Reviewer string `json:"reviewer,omitempty"`
	Login    string `json:"login,omitempty"`
}

// AdvisoryOverview is the change-level part of an advisory.
type AdvisoryOverview struct {
	Summary string   `json:"summary"`
	Focus   []string `json:"focus"`
	Impact  string   `json:"impact,omitempty"`
}

// AdvisoryRequirement is the assessment of one requirement.
type AdvisoryRequirement struct {
	ID          string   `json:"id"`
	Impact      string   `json:"impact"`
	Reasons     []string `json:"reasons"`
	ReviewFocus []string `json:"reviewFocus"`
	Paths       []string `json:"paths"`
}

// AdvisoryProblem is one reason an advisory is invalid.
type AdvisoryProblem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Path    string `json:"path,omitempty"`
}

// ReviewAdvisory is the advisory a snapshot carries: the stored document's
// fields beside its state, or the problems of an invalid one.
type ReviewAdvisory struct {
	State string `json:"state"`
	*AdvisoryV1
	Problems []AdvisoryProblem `json:"problems,omitempty"`
}

// AdvisoryInvalidError refuses an advisory that fails validation.
type AdvisoryInvalidError struct {
	Problems []AdvisoryProblem
}

func (err *AdvisoryInvalidError) Error() string {
	lines := make([]string, 0, len(err.Problems))
	for _, problem := range err.Problems {
		lines = append(lines, problem.String())
	}
	return "the advisory is invalid: " + strings.Join(lines, "; ")
}

// String is a problem in one line: its code, location, and message.
func (problem AdvisoryProblem) String() string {
	parts := []string{problem.Code, problem.Path, problem.Message}
	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), " ")
}

var (
	advisoryImpacts    = []string{"high", "moderate", "low"}
	advisoryRequesters = []string{"cli", "mcp", "local-review", "remote-review"}
	advisoryDigest     = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	markdownFence      = regexp.MustCompile("^ {0,3}(```|~~~)")
	markdownReference  = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:`)
	markdownTableRow   = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?\s*$`)
	markdownCodeSpan   = regexp.MustCompile("(`+)[^`]*?(`+)")
	markdownRawHTML    = regexp.MustCompile(`<[A-Za-z/!?]`)
	markdownConstructs = []struct{ name, token string }{{"a link", "]("}, {"an image", "!["}, {"a footnote", "[^"}}
)

// advisoryCheck collects the problems of one document.
type advisoryCheck struct {
	problems []AdvisoryProblem
}

func (check *advisoryCheck) add(code, location, format string, arguments ...any) {
	check.problems = append(check.problems, AdvisoryProblem{
		Code: code, Path: location, Message: fmt.Sprintf(format, arguments...),
	})
}

// sorted returns the problems by location, then code.
func (check *advisoryCheck) sorted() []AdvisoryProblem {
	sort.SliceStable(check.problems, func(i, j int) bool {
		left, right := check.problems[i], check.problems[j]
		return left.Path < right.Path || left.Path == right.Path && left.Code < right.Code
	})
	return check.problems
}

// object checks that a value is an object with exactly the allowed fields
// and every required one.
func (check *advisoryCheck) object(value any, location string, required, optional []string) map[string]any {
	object, ok := value.(map[string]any)
	if !ok {
		check.add(advisorySchema, location, "must be an object")
		return nil
	}
	for _, key := range slices.Sorted(maps.Keys(object)) {
		if !slices.Contains(required, key) && !slices.Contains(optional, key) {
			check.add(advisoryUnknownField, joinLocation(location, key), "is not a field of AdvisoryV1")
		}
	}
	for _, key := range required {
		if _, found := object[key]; !found {
			check.add(advisorySchema, joinLocation(location, key), "is required")
		}
	}
	return object
}

// text checks an optional string field: absent is nil.
func (check *advisoryCheck) text(object map[string]any, location, key string) *string {
	value, found := object[key]
	if !found {
		return nil
	}
	text, ok := value.(string)
	if !ok {
		check.add(advisorySchema, joinLocation(location, key), "must be a string")
		return nil
	}
	return &text
}

// line checks a single line of plain text of at most limit characters.
func (check *advisoryCheck) line(text, location string, limit int) {
	switch {
	case strings.TrimSpace(text) == "":
		check.add(advisoryText, location, "must not be empty")
	case strings.ContainsFunc(text, unicode.IsControl):
		check.add(advisoryText, location, "must be one line of plain text without control characters")
	case utf8.RuneCountInString(text) > limit:
		check.add(advisoryLimit, location, "must be at most %d characters", limit)
	}
}

// lines checks a list of single lines with a count range.
func (check *advisoryCheck) lines(object map[string]any, location, key string, minimum, maximum, limit int) []string {
	value, found := object[key]
	if !found {
		return nil
	}
	location = joinLocation(location, key)
	items, ok := value.([]any)
	if !ok {
		check.add(advisorySchema, location, "must be a list of strings")
		return nil
	}
	if len(items) < minimum || len(items) > maximum {
		check.add(advisoryLimit, location, "must have %d to %d items", minimum, maximum)
	}
	texts := make([]string, 0, len(items))
	for index, item := range items {
		text, ok := item.(string)
		if !ok {
			check.add(advisorySchema, fmt.Sprintf("%s[%d]", location, index), "must be a string")
			continue
		}
		check.line(text, fmt.Sprintf("%s[%d]", location, index), limit)
		texts = append(texts, text)
	}
	return texts
}

// enum checks that a present string is one of the allowed values.
func (check *advisoryCheck) enum(object map[string]any, location, key string, allowed []string) {
	if text := check.text(object, location, key); text != nil && !slices.Contains(allowed, *text) {
		check.add(advisorySchema, joinLocation(location, key), "must be one of %s", strings.Join(allowed, ", "))
	}
}

func joinLocation(location, key string) string {
	if location == "" {
		return key
	}
	return location + "." + key
}

// decodeAdvisoryObject decodes a document as a generic JSON value, keeping
// numbers exact.
func decodeAdvisoryObject(raw []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if decoder.More() {
		return nil, errors.New("trailing data after the JSON document")
	}
	return value, nil
}

// validateAdvisoryDocument validates what does not depend on a snapshot:
// size, schema, enums, text limits, and restricted Markdown, plus that the
// document names the expected change and phase. It returns the decoded
// advisory when there is no problem.
//
// @implements req.advisoryreview.56e49150d91c Validate the contract
func validateAdvisoryDocument(raw []byte, change, phase string) (AdvisoryV1, []AdvisoryProblem) {
	check := &advisoryCheck{}
	if len(raw) > advisoryDocumentLimit {
		check.add(advisoryLimit, "", "the document must be at most %d bytes", advisoryDocumentLimit)
		return AdvisoryV1{}, check.problems
	}
	value, err := decodeAdvisoryObject(raw)
	if err != nil {
		check.add(advisoryUnreadable, "", "the document is not JSON: %v", err)
		return AdvisoryV1{}, check.problems
	}
	top := check.object(value, "", []string{
		"schemaVersion", "change", "phase", "inputDigest", "generatedAt", "generator", "overview", "requirements",
	}, nil)
	if top != nil {
		checkAdvisoryHeader(check, top, change, phase)
		for key, part := range map[string]func(*advisoryCheck, any){
			"generator": checkAdvisoryGenerator, "overview": checkAdvisoryOverview,
			"requirements": checkAdvisoryRequirements,
		} {
			if value, found := top[key]; found {
				part(check, value)
			}
		}
	}
	if len(check.problems) > 0 {
		return AdvisoryV1{}, check.sorted()
	}
	var advisory AdvisoryV1
	_ = json.Unmarshal(raw, &advisory) // The generic decode above proved every field and type.
	return advisory, nil
}

func checkAdvisoryHeader(check *advisoryCheck, top map[string]any, change, phase string) {
	if version, found := top["schemaVersion"]; found && version != json.Number("1") {
		check.add(advisorySchema, "schemaVersion", "must be 1")
	}
	if text := check.text(top, "", "change"); text != nil && *text != change {
		check.add(advisoryScope, "change", "names %q, not the change %q", *text, change)
	}
	if text := check.text(top, "", "phase"); text != nil && *text != phase {
		check.add(advisoryScope, "phase", "names %q, not the phase %q", *text, phase)
	}
	if text := check.text(top, "", "inputDigest"); text != nil && !advisoryDigest.MatchString(*text) {
		check.add(advisorySchema, "inputDigest", "must be a sha256 review digest")
	}
	if text := check.text(top, "", "generatedAt"); text != nil {
		if _, err := time.Parse(time.RFC3339, *text); err != nil {
			check.add(advisorySchema, "generatedAt", "must be an RFC 3339 time")
		}
	}
}

func checkAdvisoryGenerator(check *advisoryCheck, value any) {
	generator := check.object(value, "generator", []string{"name", "model", "requestedBy"}, []string{"version"})
	if generator == nil {
		return
	}
	for _, key := range []string{"name", "model", "version"} {
		if text := check.text(generator, "generator", key); text != nil {
			check.line(*text, "generator."+key, advisoryNameLimit)
		}
	}
	value, found := generator["requestedBy"]
	if !found {
		return
	}
	requester := check.object(value, "generator.requestedBy", []string{"via"}, []string{"reviewer", "login"})
	if requester == nil {
		return
	}
	check.enum(requester, "generator.requestedBy", "via", advisoryRequesters)
	for _, key := range []string{"reviewer", "login"} {
		if text := check.text(requester, "generator.requestedBy", key); text != nil {
			check.line(*text, "generator.requestedBy."+key, advisoryNameLimit)
		}
	}
}

func checkAdvisoryOverview(check *advisoryCheck, value any) {
	overview := check.object(value, "overview", []string{"summary", "focus"}, []string{"impact"})
	if overview == nil {
		return
	}
	if summary := check.text(overview, "overview", "summary"); summary != nil {
		checkRestrictedMarkdown(check, *summary, "overview.summary")
	}
	check.lines(overview, "overview", "focus", 0, advisoryFocusCount, advisoryFocusLimit)
	check.enum(overview, "overview", "impact", advisoryImpacts)
}

func checkAdvisoryRequirements(check *advisoryCheck, value any) {
	items, ok := value.([]any)
	if !ok {
		check.add(advisorySchema, "requirements", "must be a list")
		return
	}
	if len(items) > advisoryRequirements {
		check.add(advisoryLimit, "requirements", "must have at most %d items", advisoryRequirements)
	}
	seen := map[string]bool{}
	for index, item := range items {
		location := fmt.Sprintf("requirements[%d]", index)
		requirement := check.object(item, location, []string{"id", "impact", "reasons", "reviewFocus", "paths"}, nil)
		if requirement == nil {
			continue
		}
		if id := check.text(requirement, location, "id"); id != nil {
			if seen[*id] {
				check.add(advisoryDuplicateRequirement, location+".id", "assesses %s more than once", *id)
			}
			seen[*id] = true
		}
		check.enum(requirement, location, "impact", advisoryImpacts)
		check.lines(requirement, location, "reasons", 1, advisoryReasonCount, advisoryReasonLimit)
		check.lines(requirement, location, "reviewFocus", 0, advisoryReasonCount, advisoryReasonLimit)
		for offset, file := range check.lines(requirement, location, "paths", 0, advisoryPathCount, 1024) {
			if !cleanRepositoryPath(file) {
				check.add(advisoryPath, fmt.Sprintf("%s.paths[%d]", location, offset),
					"must be a clean repository-relative path")
			}
		}
	}
}

// cleanRepositoryPath reports whether a path is relative, slash-separated,
// clean, and stays inside the project.
func cleanRepositoryPath(file string) bool {
	return file != "" && path.Clean(file) == file && !path.IsAbs(file) && file != "." &&
		!strings.HasPrefix(file, "../") && file != ".." && !strings.Contains(file, "\\")
}

// checkRestrictedMarkdown rejects the constructs outside restricted
// Markdown version 1 in text: links, images, footnotes, reference
// definitions, raw HTML and autolinks, and tables. Code spans and fenced
// blocks are literal. The check is lexical and conservative.
//
// @implements req.advisoryreview.56e49150d91c Restricted Markdown
func checkRestrictedMarkdown(check *advisoryCheck, text, location string) {
	switch {
	case strings.TrimSpace(text) == "":
		check.add(advisoryText, location, "must not be empty")
		return
	case strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }):
		check.add(advisoryText, location, "must not contain control characters")
	case utf8.RuneCountInString(text) > advisorySummaryLimit:
		check.add(advisoryLimit, location, "must be at most %d characters", advisorySummaryLimit)
	}
	found := map[string]bool{}
	fenced := false
	for line := range strings.SplitSeq(text, "\n") {
		if markdownFence.MatchString(line) {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		prose := markdownCodeSpan.ReplaceAllString(line, "")
		for _, construct := range markdownConstructs {
			found[construct.name] = found[construct.name] || strings.Contains(prose, construct.token)
		}
		found["a reference definition"] = found["a reference definition"] || markdownReference.MatchString(prose)
		found["raw HTML or an autolink"] = found["raw HTML or an autolink"] || markdownRawHTML.MatchString(prose)
		found["a table"] = found["a table"] || markdownTableRow.MatchString(prose) && strings.Contains(prose, "|")
	}
	for _, name := range slices.Sorted(maps.Keys(found)) {
		if found[name] {
			check.add(advisoryMarkdown, location,
				"contains %s, which restricted Markdown version 1 does not allow", name)
		}
	}
}

// validateAdvisoryAgainst checks an advisory against the whole-change
// snapshot it claims: every requirement is one of the snapshot's, and every
// path one of its changed files or present plan artifacts.
//
// @implements req.advisoryreview.56e49150d91c Validate against the snapshot
func validateAdvisoryAgainst(advisory AdvisoryV1, snapshot ReviewSnapshotV1) []AdvisoryProblem {
	requirements, files := advisoryTargets(snapshot)
	check := &advisoryCheck{}
	for index, requirement := range advisory.Requirements {
		location := fmt.Sprintf("requirements[%d]", index)
		if !requirements[requirement.ID] {
			check.add(advisoryUnknownRequirement, location+".id", "%s is not a requirement of this review",
				requirement.ID)
		}
		for offset, file := range requirement.Paths {
			if !files[file] {
				check.add(advisoryPath, fmt.Sprintf("%s.paths[%d]", location, offset),
					"%s is not among the files this review presents", file)
			}
		}
	}
	return check.sorted()
}

// advisoryTargets are the requirement IDs and file paths of a snapshot that
// an advisory may name.
func advisoryTargets(snapshot ReviewSnapshotV1) (map[string]bool, map[string]bool) {
	requirements, files := map[string]bool{}, map[string]bool{}
	if snapshot.Plan != nil {
		for _, requirement := range snapshot.Plan.Requirements {
			requirements[requirement.ID] = true
		}
		for _, artifact := range snapshot.Plan.Artifacts {
			files[artifact.Path] = artifact.Presence == "present"
		}
	}
	if snapshot.Implementation != nil {
		for _, specification := range snapshot.Implementation.Specifications {
			for _, requirement := range specification.Requirements {
				requirements[requirement.ID] = true
			}
		}
		for _, file := range snapshot.Implementation.ChangedFiles {
			files[file.Path] = true
		}
	}
	return requirements, files
}

// advisoryFile is where the latest advisory of a change's phase is stored.
func advisoryFile(root, change, phase string) string {
	return filepath.Join(root, filepath.FromSlash(advisoryRelativePath(change, phase)))
}

// advisoryRelativePath is the project-relative path of a stored advisory.
func advisoryRelativePath(change, phase string) string {
	return path.Join("openspec", "changes", change, advisoryDirectory, phase+".json")
}

// isAdvisoryPath reports whether a slash-separated, project-relative path is
// below the advisory folder of an active or archived change.
//
// @implements req.advisoryreview.7c019f15b49a Keep advisory files out of what is reviewed
func isAdvisoryPath(file string) bool {
	parts := strings.Split(file, "/")
	if len(parts) < 5 || parts[0] != "openspec" || parts[1] != "changes" {
		return false
	}
	if parts[2] == "archive" {
		return len(parts) >= 6 && parts[4] == advisoryDirectory
	}
	return parts[3] == advisoryDirectory
}

// projectReviewAdvisory reads the stored advisory of a change snapshot's
// phase and states whether it is current for the whole-change snapshot,
// stale, or invalid. It returns nil when none is stored or the scope is not
// a change.
//
// @implements req.advisoryreview.7c019f15b49a
func projectReviewAdvisory(files repoFiles, root string, full ReviewSnapshotV1) *ReviewAdvisory {
	if full.Scope.Kind != "change" {
		return nil
	}
	stored := advisoryFile(root, full.Scope.ID, full.Phase)
	if !files.isFile(stored) {
		return nil
	}
	raw, err := files.readFile(stored)
	if err != nil {
		return &ReviewAdvisory{State: advisoryStateInvalid, Problems: []AdvisoryProblem{{
			Code: advisoryUnreadable, Message: "the stored advisory cannot be read: " + err.Error(),
		}}}
	}
	advisory, problems := validateAdvisoryDocument(raw, full.Scope.ID, full.Phase)
	if len(problems) > 0 {
		return &ReviewAdvisory{State: advisoryStateInvalid, Problems: problems}
	}
	if advisory.InputDigest != full.Digest {
		return &ReviewAdvisory{State: advisoryStateStale, AdvisoryV1: &advisory}
	}
	if problems := validateAdvisoryAgainst(advisory, full); len(problems) > 0 {
		return &ReviewAdvisory{State: advisoryStateInvalid, Problems: problems}
	}
	return &ReviewAdvisory{State: advisoryStateCurrent, AdvisoryV1: &advisory}
}
