package stele

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// deprecatedRelations are the relations of 0.1.0-rc.18 that Stele still
// removes from the end of a reference, with a warning, until Stele 0.1.0.
var deprecatedRelations = []string{"derived-from", "contradicts", "dropped", "assumption"}

// sourceNone is the reference word for behavior no source supports.
const sourceNone = "none"

// sourceNamePattern is a source name: a lowercase letter followed by
// lowercase letters, digits, or hyphens.
var sourceNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// sourceLinePattern is the visible form of a source line in format version 1.
var sourceLinePattern = regexp.MustCompile(`^Source:(.*)$`)

// SourceRef is one source reference: a source line of a requirement or
// scenario, or a change-level line of a proposal. Source is "none" for
// behavior no source supports, with an optional Note as its reason.
type SourceRef struct {
	Source string
	// Reference is the free text that names what was read.
	Reference string
	// Note is the reason of a none reference.
	Note string
	// Resolve is the resolve part as written: a link or `<source>:<locator>`.
	Resolve string
	// Link is the URL of a link resolve part.
	Link string
	// Locator is the text after `<source>:` of a locator resolve part, which
	// the source's adapter resolves.
	Locator string
	// At is where the line is.
	At Source
}

// key identifies the source and locator a reference resolves to.
func (reference SourceRef) key() string {
	return reference.Source + "\x00" + reference.Locator
}

// none reports whether the reference marks behavior no source supports.
func (reference SourceRef) none() bool {
	return reference.Source == sourceNone
}

// sourceValue is a parsed source line value: the reference, or why it is
// malformed, and the rewritten value when it uses a deprecated form.
type sourceValue struct {
	reference  SourceRef
	problem    string
	deprecated string
}

// noteSeparators are the tokens that start a reference's note: an em dash,
// or two hyphens as its ASCII spelling.
var noteSeparators = []string{"\u2014", "--"}

// noteSeparator returns the index of the first token of a value that
// separates its note, or -1. A separator inside a code span, after an odd
// number of backticks, is reference text.
//
// @implements req.specsources.924d632a1024
func noteSeparator(tokens []string) int {
	backticks := 0
	for index, token := range tokens {
		if backticks%2 == 0 && contains(noteSeparators, token) {
			return index
		}
		backticks += strings.Count(token, "`")
	}
	return -1
}

// valueNoteSeparator returns the index of the token that separates a value's
// note, or -1: the token directly after none, or the first separator outside
// a code span after a source name.
func valueNoteSeparator(tokens []string) int {
	if len(tokens) > 1 && tokens[0] == sourceNone {
		return choose2(contains(noteSeparators, tokens[1]), 1, -1)
	}
	return noteSeparator(tokens)
}

// commentNoteSeparator writes a `--` note separator of a source value as an
// em dash, which a version 2 comment can hold, and keeps every other byte.
//
// @implements req.specsources.924d632a1024
func commentNoteSeparator(value string) string {
	at := valueNoteSeparator(strings.Fields(value))
	if at < 0 {
		return value
	}
	index, start := -1, -1
	for offset, character := range value + " " {
		switch {
		case !unicode.IsSpace(character) && start < 0:
			start = offset
		case unicode.IsSpace(character) && start >= 0:
			if index++; index == at && value[start:offset] == "--" {
				return value[:start] + "\u2014" + value[offset:]
			}
			start = -1
		}
	}
	return value
}

// parseSourceValue reads the value of a source line: `<source> <reference>
// [<resolve>] [— <note>]`, or `none` with an optional reason after an
// optional separator. The last of at least three tokens before the note is
// the resolve part when it is a link or starts with the source's own name and
// a colon.
//
// @implements req.specsources.5362cfff6707
// @implements req.specsources.924d632a1024
func parseSourceValue(value string) sourceValue {
	tokens := strings.Fields(value)
	switch {
	case len(tokens) == 0:
		return sourceValue{problem: "it names no source"}
	case len(tokens) == 2 && tokens[0] == sourceNone && tokens[1] == "assumption":
		return sourceValue{reference: SourceRef{Source: sourceNone}, deprecated: sourceNone}
	case tokens[0] == sourceNone:
		return noneValue(tokens[1:])
	case !sourceNamePattern.MatchString(tokens[0]):
		return sourceValue{problem: fmt.Sprintf("%s is not a source name: a lowercase letter followed by lowercase "+
			"letters, digits, or hyphens", tokens[0])}
	}
	note, separator := []string(nil), ""
	if at := noteSeparator(tokens); at >= 0 {
		if at == len(tokens)-1 {
			return sourceValue{problem: "the note after " + tokens[at] + " is empty"}
		}
		tokens, separator, note = tokens[:at], tokens[at], tokens[at+1:]
	}
	parsed := sourceValue{}
	if len(tokens) >= 3 && contains(deprecatedRelations, tokens[len(tokens)-1]) {
		tokens = tokens[:len(tokens)-1]
		parsed.deprecated = strings.Join(append(slices.Clone(tokens), withSeparator(separator, note)...), " ")
	}
	if len(tokens) == 1 {
		return sourceValue{problem: "it has no reference after the source name " + tokens[0]}
	}
	reference := SourceRef{Source: tokens[0], Note: strings.Join(note, " ")}
	words := tokens[1:]
	if len(tokens) >= 3 {
		problem := ""
		if reference, problem = withResolvePart(reference, tokens[len(tokens)-1]); problem != "" {
			return sourceValue{problem: problem}
		}
		if reference.Resolve != "" {
			words = tokens[1 : len(tokens)-1]
		}
	}
	reference.Reference = strings.Join(words, " ")
	parsed.reference = reference
	return parsed
}

// noneValue reads the reason of a none reference: every token after none,
// without a separator directly after it.
//
// @implements req.specsources.924d632a1024
func noneValue(reason []string) sourceValue {
	if len(reason) > 0 && contains(noteSeparators, reason[0]) {
		if len(reason) == 1 {
			return sourceValue{problem: "the note after " + reason[0] + " is empty"}
		}
		reason = reason[1:]
	}
	return sourceValue{reference: SourceRef{Source: sourceNone, Note: strings.Join(reason, " ")}}
}

// withSeparator returns a note's tokens after its separator, or none.
func withSeparator(separator string, note []string) []string {
	if separator == "" {
		return nil
	}
	return append([]string{separator}, note...)
}

// withResolvePart records the last token of a reference as its resolve part
// when it is a link or the reference's own source name and a colon, and
// reports why a token that starts like one is not valid.
func withResolvePart(reference SourceRef, last string) (SourceRef, string) {
	if link, problem, isLink := sourceLink(last); isLink {
		reference.Resolve, reference.Link = last, link
		return reference, problem
	}
	locator, isLocator := strings.CutPrefix(last, reference.Source+":")
	switch {
	case !isLocator:
		return reference, ""
	case locator == "":
		return reference, "the locator after " + last + " is empty"
	}
	reference.Resolve, reference.Locator = last, locator
	return reference, ""
}

// sourceLink reads a token that starts like a link: isLink tells whether it
// does, and problem why it is not an absolute URL with a host.
func sourceLink(token string) (link, problem string, isLink bool) {
	if !strings.HasPrefix(token, "http://") && !strings.HasPrefix(token, "https://") {
		return "", "", false
	}
	parsed, err := url.Parse(token)
	if err != nil || parsed.Host == "" {
		return "", "the link " + token + " is not an absolute URL with a host", true
	}
	return token, "", true
}

// sourceLineDiagnostics reports a parsed value's problem as malformed, or
// its deprecated form with the line rewritten in the form it was written.
func sourceLineDiagnostics(parsed sourceValue, form, path string, line int) []Diagnostic {
	if parsed.problem != "" {
		return []Diagnostic{diagnostic("SOURCE_REF_MALFORMED", "error",
			"The source line is malformed: "+parsed.problem+".", path, line, "")}
	}
	if parsed.deprecated == "" {
		return nil
	}
	rewritten, _ := metadataText(metadataLine{key: metadataSource, value: parsed.deprecated}, form)
	return []Diagnostic{diagnostic("SOURCE_REF_DEPRECATED", "warning",
		"The source line uses a relation, which Stele 0.1.0 no longer accepts; write `"+rewritten+
			"` and state a deliberate difference from the source in the text.", path, line, "")}
}

// parseSourceLine records a source line in a heading's metadata block and
// returns true. A line elsewhere is reported as misplaced, with the line to
// write below the heading, and stays text.
//
// @implements req.specsources.5362cfff6707
func (parser *specFileParser) parseSourceLine(meta metadataLine) bool {
	if !parser.metadata || parser.target == noIdentityTarget {
		parser.diagnostics = append(parser.diagnostics, misplacedSourceLine(meta, parser.path, parser.line))
		return false
	}
	parsed := parseSourceValue(meta.value)
	references := &parser.currentRequirement.Sources
	if parser.target == scenarioIdentityTarget {
		references = &parser.currentScenario.Sources
	}
	if parsed.problem == "" && repeatsSource(*references, parsed.reference) {
		parsed.problem = "it repeats the source and reference of another source line of this heading"
	}
	parser.diagnostics = append(parser.diagnostics, sourceLineDiagnostics(parsed, meta.form, parser.path,
		parser.line)...)
	if parsed.problem != "" {
		return true
	}
	parsed.reference.At = Source{Path: parser.path, Line: parser.line}
	*references = append(*references, parsed.reference)
	return true
}

// misplacedSourceLine warns about a source line outside a heading's metadata
// block, showing it as a reference to move below the heading: unchanged when
// it starts with a source name or none, and otherwise prefixed with
// `<source>`.
//
// @implements req.specsources.5362cfff6707
func misplacedSourceLine(meta metadataLine, path string, line int) Diagnostic {
	value := strings.TrimSpace(meta.value)
	first, _, _ := strings.Cut(value, " ")
	if first != sourceNone && !sourceNamePattern.MatchString(first) {
		value = "<source> " + value
	}
	// A misplaced comment has no `--` in its value, or it would not be metadata,
	// so the rewritten line can always be written in the form of the line.
	rewritten, _ := metadataText(metadataLine{key: metadataSource, value: value}, meta.form)
	return diagnostic("SOURCE_REF_MISPLACED", "warning", "A source line is outside the metadata block of a "+
		"requirement or scenario heading, so it stays text; to record it as a reference, write `"+rewritten+
		"` directly below the heading.", path, line, "")
}

// repeatsSource reports whether references already name a reference's
// source and reference, whatever its note, or a none reference's reason.
func repeatsSource(references []SourceRef, reference SourceRef) bool {
	for _, existing := range references {
		if existing.Source == reference.Source && existing.Reference == reference.Reference &&
			(!reference.none() || existing.Note == reference.Note) {
			return true
		}
	}
	return false
}

// proposalListMarker is an optional list marker before a proposal's source
// line.
var proposalListMarker = regexp.MustCompile(`^[-*][ \t]+`)

// proposalSources reads the change-level references of a proposal: the
// source lines of its `## Sources` section, in either form and optionally
// after a list marker. Other lines of the section are prose, and source
// lines elsewhere are ordinary text.
//
// @implements req.specsources.1afc3ec53695
func proposalSources(content, path string) ([]SourceRef, []Diagnostic) {
	references := make([]SourceRef, 0)
	diagnostics := make([]Diagnostic, 0)
	inside := false
	for index, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") {
			inside = strings.TrimSpace(line) == "## Sources"
			continue
		}
		if !inside {
			continue
		}
		meta, isMetadata := readMetadataLine(proposalListMarker.ReplaceAllString(strings.TrimSpace(line), ""))
		if !isMetadata || meta.key != metadataSource {
			continue
		}
		parsed := parseSourceValue(meta.value)
		if parsed.problem == "" && repeatsSource(references, parsed.reference) {
			parsed.problem = "it repeats the source and reference of another source line of this proposal"
		}
		diagnostics = append(diagnostics, sourceLineDiagnostics(parsed, meta.form, path, index+1)...)
		if parsed.problem != "" {
			continue
		}
		parsed.reference.At = Source{Path: path, Line: index + 1}
		references = append(references, parsed.reference)
	}
	return references, diagnostics
}

// proposalPath is the proposal of a change.
func proposalPath(root, changeID string) string {
	return filepath.Join(root, "openspec", "changes", changeID, "proposal.md")
}

// readChangeSources reads a change's change-level references through the
// scope's files. A change without a proposal has none.
func readChangeSources(root string, scope verificationScope) ([]SourceRef, []Diagnostic) {
	path := proposalPath(root, scope.changeID)
	content, err := scope.files().readFile(path)
	if err != nil {
		return []SourceRef{}, nil
	}
	return proposalSources(string(content), repositoryPath(root, path))
}
