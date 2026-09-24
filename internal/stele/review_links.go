package stele

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// reviewRequirementLinks returns exact saved design/task occurrences for each
// requirement in deterministic artifact, line order.
func reviewRequirementLinks(context reviewContext) map[string][]ReviewArtifactLink {
	links := make(map[string][]ReviewArtifactLink, len(context.index.Requirements))
	if context.request.Scope.Kind != "change" {
		return links
	}
	for _, artifact := range context.scope.spec().PlanArtifacts(context.root, context.scope) {
		if (artifact.Kind != "design" && artifact.Kind != "tasks") || !context.files.isFile(artifact.Path) {
			continue
		}
		content, err := context.files.readFile(artifact.Path)
		if err != nil {
			continue
		}
		relative, err := relativePath(context.root, artifact.Path)
		if err != nil {
			continue
		}
		path := filepath.ToSlash(relative)
		for lineNumber, line := range strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n") {
			for _, requirement := range context.index.Requirements {
				if containsExactVerificationID(line, requirement.ID) {
					links[requirement.ID] = append(links[requirement.ID], ReviewArtifactLink{
						Kind: artifact.Kind, Path: path, Line: lineNumber + 1,
					})
				}
			}
		}
	}
	for id := range links {
		links[id] = slices.Compact(links[id])
	}
	return links
}

func containsExactVerificationID(line, id string) bool {
	for offset := 0; ; {
		index := strings.Index(line[offset:], id)
		if index < 0 {
			return false
		}
		index += offset
		before, _ := utf8.DecodeLastRuneInString(line[:index])
		beforeOK := index == 0 || !verificationIDCharacter(before)
		after := index + len(id)
		afterRune, _ := utf8.DecodeRuneInString(line[after:])
		afterOK := after == len(line) || !verificationIDCharacter(afterRune)
		if beforeOK && afterOK {
			return true
		}
		offset = index + len(id)
	}
}

func verificationIDCharacter(value rune) bool {
	return unicode.IsLetter(value) || unicode.IsDigit(value) || value == '.' || value == '_' || value == '-'
}
