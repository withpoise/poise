package stele

import (
	"regexp"
	"slices"
	"strings"
)

// Restricted Markdown versions: version 1, and version 2, which adds pipe
// tables.
const (
	markdownVersion1 = 1
	markdownVersion2 = 2
)

var (
	// markdownContainerMarker is a block-quote marker or a list-item marker
	// at the start of a line, after any indentation.
	markdownContainerMarker = regexp.MustCompile(`^[ \t]*(>[ \t]?|[-*+][ \t]+|[0-9]{1,9}[.)][ \t]+)`)
	// markdownFenceLine opens or closes a fenced code block.
	markdownFenceLine = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	// markdownDelimiterCell is one cell of a table's delimiter row.
	markdownDelimiterCell = regexp.MustCompile(`^:?-+:?$`)
)

// markdownVersionOf is the restricted Markdown version a snapshot declares
// for its Markdown fields: version 2 when one of them holds a table, and
// version 1 otherwise.
//
// @implements req.reviewservice.110b2d1d5994
func markdownVersionOf(texts ...string) int {
	return choose2(slices.ContainsFunc(texts, hasMarkdownTable), markdownVersion2, markdownVersion1)
}

// declaredMarkdownVersion is a top-level markdownVersion field: 2 when a
// table needs it, and absent, meaning version 1, otherwise.
func declaredMarkdownVersion(texts ...string) int {
	return choose2(markdownVersionOf(texts...) == markdownVersion2, markdownVersion2, 0)
}

// hasMarkdownTable detects a pipe table lexically: outside fenced code, and
// after removing block-quote and list-item markers, a line with an unescaped
// pipe directly followed by a delimiter row with as many cells. It decides
// only the declared version; Stele never parses or rewrites a table.
//
// @implements req.reviewservice.110b2d1d5994
func hasMarkdownTable(text string) bool {
	fence := ""
	previous := ""
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		content := withoutContainerMarkers(line)
		if match := markdownFenceLine.FindStringSubmatch(content); match != nil {
			switch {
			case fence == "":
				fence = match[1]
			case match[1][0] == fence[0] && len(match[1]) >= len(fence):
				fence = ""
			}
			previous = ""
			continue
		}
		if fence != "" {
			continue
		}
		if previous != "" && isDelimiterRow(content) && len(tableCells(content)) == len(tableCells(previous)) {
			return true
		}
		previous = choose(hasUnescapedPipe(content), content, "")
	}
	return false
}

// withoutContainerMarkers removes every leading block-quote and list-item
// marker of a line.
func withoutContainerMarkers(line string) string {
	for {
		marker := markdownContainerMarker.FindString(line)
		if marker == "" {
			return line
		}
		line = line[len(marker):]
	}
}

// hasUnescapedPipe reports whether a line holds a `|` not escaped with `\`.
func hasUnescapedPipe(line string) bool {
	return len(tableCells(line)) > 1 || strings.HasPrefix(strings.TrimSpace(line), "|")
}

// isDelimiterRow reports whether a line is a table's delimiter row.
func isDelimiterRow(line string) bool {
	for _, cell := range tableCells(line) {
		if !markdownDelimiterCell.MatchString(cell) {
			return false
		}
	}
	return true
}

// tableCells splits a row into its trimmed cells at unescaped pipes, without
// the optional leading and trailing pipe.
func tableCells(line string) []string {
	row := strings.TrimSpace(line)
	row = strings.TrimPrefix(row, "|")
	if strings.HasSuffix(row, "|") && !strings.HasSuffix(row, `\|`) {
		row = strings.TrimSuffix(row, "|")
	}
	cells := make([]string, 0)
	start := 0
	for index := 0; index < len(row); index++ {
		switch row[index] {
		case '\\':
			index++
		case '|':
			cells = append(cells, strings.TrimSpace(row[start:index]))
			start = index + 1
		}
	}
	return append(cells, strings.TrimSpace(row[start:]))
}

// planMarkdown lists the Markdown fields of a plan: its document texts and
// its requirement and scenario texts.
func planMarkdown(plan *ReviewPlan) []string {
	texts := make([]string, 0, len(plan.Artifacts)+len(plan.Requirements)+len(plan.Scenarios))
	for _, artifact := range plan.Artifacts {
		if artifact.Format != "json" {
			texts = append(texts, artifact.Text)
		}
	}
	for _, requirement := range plan.Requirements {
		texts = append(texts, requirement.Text)
	}
	for _, scenario := range plan.Scenarios {
		texts = append(texts, scenario.Text)
	}
	return texts
}

// implementationMarkdown lists the requirement and scenario texts of an
// implementation-phase review.
func implementationMarkdown(specifications []ReviewSpecification) []string {
	texts := make([]string, 0)
	for _, specification := range specifications {
		for _, requirement := range specification.Requirements {
			texts = append(texts, requirement.Text)
			for _, scenario := range requirement.Scenarios {
				texts = append(texts, scenario.Text)
			}
		}
	}
	return texts
}

// projectMarkdown lists the Markdown fields of a complete project snapshot:
// capability purposes, requirement and scenario texts, and folder README
// texts and purposes.
//
// @implements req.projectsnapshot.9e85d2ddd4d7
func projectMarkdown(snapshot ProjectSnapshotV1) []string {
	texts := make([]string, 0)
	for _, capability := range snapshot.Capabilities {
		texts = append(texts, capability.Purpose)
		// The complete snapshot carries every capability's requirements.
		for _, requirement := range *capability.Requirements {
			texts = append(texts, requirement.Text)
			for _, scenario := range requirement.Scenarios {
				texts = append(texts, scenario.Text)
			}
		}
	}
	for _, folder := range snapshot.Folders {
		texts = append(texts, folder.Readme.Markdown, folder.Purpose)
	}
	return texts
}
