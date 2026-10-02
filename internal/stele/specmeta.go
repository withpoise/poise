package stele

import (
	"regexp"
	"strings"
)

// Metadata forms of a specification. Format version 1 writes a heading's
// Verification-ID and a requirement's links as visible lines; version 2 writes
// them as HTML comments, which rendered Markdown does not show.
const (
	metadataVisible = "visible"
	metadataHidden  = "hidden"
)

// Metadata keys: a heading's Verification-ID and a requirement's link.
const (
	metadataID     = "id"
	metadataLink   = "relies-on"
	metadataSource = "source"
)

// hiddenMetadataPattern matches a whole-line metadata comment, such as
// `<!-- id: req.cart.2b3c4d5e6f7a -->`.
var hiddenMetadataPattern = regexp.MustCompile(`^[ \t]*<!--[ \t]*(id|relies-on|source)[ \t]*:(.*?)-->[ \t]*$`)

// metadataLine is one Verification-ID or link line of a specification, in
// either form. value is what follows the key, trimmed for a comment, and as
// written after the colon for a `Relies on:` line.
type metadataLine struct {
	key   string
	value string
	form  string
}

// readMetadataLine reads a line as metadata. A comment whose value contains
// `--`, or an ID comment whose value is empty or has whitespace inside, is not
// metadata, as a `Verification-ID:` line without exactly one token is not.
//
// @implements req.specannotation.cd84e5e20199
func readMetadataLine(text string) (metadataLine, bool) {
	if match := verificationIDPattern.FindStringSubmatch(text); match != nil {
		return metadataLine{key: metadataID, value: match[1], form: metadataVisible}, true
	}
	if match := reliesOnLinePattern.FindStringSubmatch(text); match != nil {
		return metadataLine{key: metadataLink, value: match[1], form: metadataVisible}, true
	}
	if match := sourceLinePattern.FindStringSubmatch(text); match != nil {
		return metadataLine{key: metadataSource, value: match[1], form: metadataVisible}, true
	}
	match := hiddenMetadataPattern.FindStringSubmatch(text)
	if match == nil {
		return metadataLine{}, false
	}
	value := strings.TrimSpace(match[2])
	if strings.Contains(value, "--") || (match[1] == metadataID && (value == "" || strings.ContainsAny(value, " \t"))) {
		return metadataLine{}, false
	}
	return metadataLine{key: match[1], value: value, form: metadataHidden}, true
}

// metadataText writes a metadata line in a form. It reports false when the
// value cannot be written as a comment because it contains `--`.
func metadataText(line metadataLine, form string) (string, bool) {
	value := strings.TrimSpace(line.value)
	if form == metadataVisible {
		return visibleMetadataKey[line.key] + " " + value, true
	}
	if line.key == metadataSource {
		value = commentNoteSeparator(value)
	}
	if strings.Contains(value, "--") {
		return "", false
	}
	return "<!-- " + line.key + ": " + value + " -->", true
}

// visibleMetadataKey is how version 1 writes each metadata key.
var visibleMetadataKey = map[string]string{
	metadataID: "Verification-ID:", metadataLink: "Relies on:", metadataSource: "Source:",
}

// versionForm is the metadata form of a supported format version, or "" for
// none, when the first metadata line of the file decides.
func versionForm(version string) string {
	switch version {
	case annotationVersionV1:
		return metadataVisible
	case annotationVersionV2:
		return metadataHidden
	}
	return ""
}

// formVersion is the format version that writes a metadata form.
func formVersion(form string) string {
	return choose(form == metadataVisible, annotationVersionV1, annotationVersionV2)
}

// annotationForm is the metadata form an annotation selects, "" unless the
// file is annotated with a supported version.
func annotationForm(annotation SpecAnnotation) string {
	if annotation.State != annotationAnnotated {
		return ""
	}
	return versionForm(annotation.Version)
}

// consumedMetadata is a metadata line that verification reads as a heading's
// Verification-ID or a requirement's link, with its zero-based line index.
type consumedMetadata struct {
	index int
	line  metadataLine
}

// specMetadataLines lists the lines of a specification that verification
// reads as metadata, in line order.
func specMetadataLines(content string) []consumedMetadata {
	parser := specFileParser{}
	for _, line := range splitLinesKeepEnds(content) {
		parser.line++
		parser.parseLine(lineText(line))
	}
	return parser.consumed
}

// firstMetadataForm is the form of a specification's first metadata line, or
// "" when it has none.
func firstMetadataForm(content string) string {
	if consumed := specMetadataLines(content); len(consumed) > 0 {
		return consumed[0].line.form
	}
	return ""
}

// convertMetadataForm rewrites every metadata line of another form into form,
// keeping each line's ending and every other byte. It returns the one-based
// line numbers it could not convert and, when there are any, the content
// unchanged.
func convertMetadataForm(content, form string) (string, bool, []int) {
	lines := splitLinesKeepEnds(content)
	left := make([]int, 0)
	changed := false
	for _, consumed := range specMetadataLines(content) {
		if consumed.line.form == form {
			continue
		}
		text, convertible := metadataText(consumed.line, form)
		if !convertible {
			left = append(left, consumed.index+1)
			continue
		}
		raw := lines[consumed.index]
		lines[consumed.index] = text + raw[len(lineText(raw)):]
		changed = true
	}
	if len(left) > 0 {
		return content, false, left
	}
	return strings.Join(lines, ""), changed, nil
}
