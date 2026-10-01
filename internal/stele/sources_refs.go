package stele

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// Relations of a source reference to the behavior that holds it.
const (
	relationDerivedFrom = "derived-from"
	relationContradicts = "contradicts"
	relationDropped     = "dropped"
	relationAssumption  = "assumption"
)

// sourceNone is the reference word for behavior no source supports.
const sourceNone = "none"

// sourceRelations are the relations a reference may name.
var sourceRelations = []string{relationDerivedFrom, relationContradicts, relationDropped, relationAssumption}

// sourceNamePattern is a source name: a lowercase letter followed by
// lowercase letters, digits, or hyphens.
var sourceNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// sourceLinePattern is the visible form of a source line in format version 1.
var sourceLinePattern = regexp.MustCompile(`^Source:(.*)$`)

// SourceRef is one source reference: a source line of a requirement or
// scenario, or a change-level line of a proposal. Source is "none" and
// Locator empty for `none assumption`.
type SourceRef struct {
	Source   string
	Locator  string
	Relation string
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

// parseSourceValue reads the value of a source line: a source name, a
// locator, and an optional relation, or `none assumption`. It returns a
// problem description for a malformed value.
//
// @implements req.specsources.5362cfff6707
func parseSourceValue(value string) (SourceRef, string) {
	tokens := strings.Fields(value)
	switch {
	case len(tokens) == 0:
		return SourceRef{}, "it names no source"
	case tokens[0] == sourceNone:
		if len(tokens) != 2 || tokens[1] != relationAssumption {
			return SourceRef{}, "none must be followed by exactly the relation assumption"
		}
		return SourceRef{Source: sourceNone, Relation: relationAssumption}, ""
	case !sourceNamePattern.MatchString(tokens[0]):
		return SourceRef{}, fmt.Sprintf("%s is not a source name: a lowercase letter followed by lowercase "+
			"letters, digits, or hyphens", tokens[0])
	case len(tokens) == 1:
		return SourceRef{}, "it has no locator after the source name " + tokens[0]
	case len(tokens) > 3:
		return SourceRef{}, "it has more than a source, a locator, and a relation"
	}
	reference := SourceRef{Source: tokens[0], Locator: tokens[1], Relation: relationDerivedFrom}
	if len(tokens) == 3 {
		if !contains(sourceRelations, tokens[2]) {
			return SourceRef{}, fmt.Sprintf("%s is not a relation; use %s", tokens[2],
				strings.Join(sourceRelations, ", "))
		}
		reference.Relation = tokens[2]
	}
	return reference, ""
}

// parseSourceLine records a source line in a heading's metadata block and
// returns true. A line elsewhere is reported as misplaced and stays text.
//
// @implements req.specsources.5362cfff6707
func (parser *specFileParser) parseSourceLine(value string) bool {
	if !parser.metadata || parser.target == noIdentityTarget {
		parser.diagnostics = append(parser.diagnostics, diagnostic("SOURCE_REF_MISPLACED", "error",
			"A source line must be in the metadata block directly below a requirement or scenario heading.",
			parser.path, parser.line, ""))
		return false
	}
	reference, problem := parseSourceValue(value)
	references := &parser.currentRequirement.Sources
	if parser.target == scenarioIdentityTarget {
		references = &parser.currentScenario.Sources
	}
	if problem == "" && repeatsSource(*references, reference) {
		problem = "it repeats the source and locator of another source line of this heading"
	}
	if problem != "" {
		parser.diagnostics = append(parser.diagnostics, diagnostic("SOURCE_REF_MALFORMED", "error",
			"The source line is malformed: "+problem+".", parser.path, parser.line, ""))
		return true
	}
	reference.At = Source{Path: parser.path, Line: parser.line}
	*references = append(*references, reference)
	return true
}

// repeatsSource reports whether references already name a reference's
// source and locator.
func repeatsSource(references []SourceRef, reference SourceRef) bool {
	for _, existing := range references {
		if existing.key() == reference.key() {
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
		reference, problem := parseSourceValue(meta.value)
		if problem == "" && repeatsSource(references, reference) {
			problem = "it repeats the source and locator of another source line of this proposal"
		}
		if problem != "" {
			diagnostics = append(diagnostics, diagnostic("SOURCE_REF_MALFORMED", "error",
				"The source line is malformed: "+problem+".", path, index+1, ""))
			continue
		}
		reference.At = Source{Path: path, Line: index + 1}
		references = append(references, reference)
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

// appliesToItems reports whether a change-level reference applies to the
// change's requirements and scenarios: every relation except dropped, which
// records material the change does not carry over.
func (reference SourceRef) appliesToItems() bool {
	return reference.Relation != relationDropped
}
