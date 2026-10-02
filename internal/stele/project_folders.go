package stele

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// ProjectFolder is a directory under openspec/specs with a README.md, listed
// for navigation only. A planned folder is a capability folder without a
// specification yet. A folder is never a capability: it takes no part in
// verification, counts, attention, or lifecycle stages.
type ProjectFolder struct {
	Path    string `json:"path"`
	Planned bool   `json:"planned"`
	// Changes lists the active changes whose delta specs declare this
	// folder's capability, with their stages; every page carries it.
	Changes []ProjectFolderChange `json:"changes,omitempty"`
	// Purpose is the first paragraph of the README, bounded to
	// projectPurposeLimit bytes; every page carries it.
	Purpose          string        `json:"purpose,omitempty"`
	PurposeTruncated bool          `json:"purposeTruncated,omitempty"`
	Readme           ProjectReadme `json:"readme"`
	// ReliedOnBy lists the requirements whose capability links resolve to
	// this planned folder.
	ReliedOnBy []IndexSpecLinkEnd `json:"reliedOnBy,omitempty"`
}

// ProjectReadme is a folder's README.md as restricted Markdown, in the
// version the snapshot declares, bounded to projectReadmeLimit bytes. The digest covers the complete file.
// Outline and capability pages leave out the Markdown.
type ProjectReadme struct {
	Markdown  string `json:"markdown,omitempty"`
	Digest    string `json:"digest"`
	Truncated bool   `json:"truncated,omitempty"`
}

const (
	projectReadmeFile   = "README.md"
	projectReadmeLimit  = 16 * 1024
	projectPurposeLimit = 1024
)

// projectFolders lists every directory under openspec/specs, and the specs
// root itself as ".", that contains a README.md, ordered by path.
//
// @implements req.projectsnapshot.c4699b7984e9
func projectFolders(files repoFiles, root string) []ProjectFolder {
	specs := filepath.Join(root, "openspec", "specs")
	specified := map[string]bool{}
	readmes := map[string]string{}
	for _, file := range files.walk(specs, func(file string) bool {
		name := filepath.Base(file)
		return name == projectReadmeFile || name == specFileName
	}) {
		relative, _ := filepath.Rel(specs, file)
		directory := path.Dir(filepath.ToSlash(relative))
		if filepath.Base(file) == specFileName {
			specified[directory] = true
		} else {
			readmes[directory] = file
		}
	}
	folders := make([]ProjectFolder, 0, len(readmes))
	for directory, file := range readmes {
		content, err := files.readFile(file)
		if err != nil {
			continue // An unreadable README is left out, as an absent one.
		}
		purpose, truncated := boundedText(readmePurpose(string(content)), projectPurposeLimit)
		folders = append(folders, ProjectFolder{
			Path:    directory,
			Planned: directory != "." && !specified[directory],
			Purpose: purpose, PurposeTruncated: truncated,
			Readme: projectReadme(content),
		})
	}
	slices.SortFunc(folders, func(a, b ProjectFolder) int {
		return strings.Compare(a.Path, b.Path)
	})
	return folders
}

// projectReadme bounds a README to projectReadmeLimit bytes, cutting at a
// UTF-8 character boundary, and digests the complete file.
func projectReadme(content []byte) ProjectReadme {
	readme := ProjectReadme{Digest: contentDigest(content)}
	readme.Markdown, readme.Truncated = boundedText(string(content), projectReadmeLimit)
	return readme
}

// boundedText cuts text to at most limit bytes at a UTF-8 character
// boundary and reports whether it was cut.
func boundedText(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut], true
}

var (
	// readmeFence opens a fenced code block: three or more backticks or
	// tildes after up to three spaces.
	readmeFence = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	// readmeHeading is an ATX heading line.
	readmeHeading = regexp.MustCompile(`^ {0,3}#{1,6}([ \t]|$)`)
	// readmeNotParagraph opens a block that is not a paragraph: a
	// blockquote, a table row, HTML, a list item, or indented code.
	readmeNotParagraph = regexp.MustCompile(`^( {0,3}([>|<]|[-*+]([ \t]|$)|[0-9]{1,9}[.)]([ \t]|$))| {4}|\t)`)
	// readmeThematicBreak is three or more of one of -, *, or _.
	readmeThematicBreak = regexp.MustCompile(`^ {0,3}(([-][ \t]*){3,}|([*][ \t]*){3,}|([_][ \t]*){3,})$`)
	// readmeSetextUnderline underlines a setext heading.
	readmeSetextUnderline = regexp.MustCompile(`^ {0,3}(=+|-+)[ \t]*$`)
)

// readmePurpose is the first paragraph of a README: the first run of
// non-blank lines outside fenced code and HTML comments that is not a
// heading, blockquote, list, table, HTML block, indented code, or thematic
// break, with each line trimmed and the lines joined by line feeds.
//
// @implements req.projectsnapshot.4fdeaaec4a24
func readmePurpose(content string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	for index := 0; index < len(lines); {
		line := lines[index]
		switch {
		case strings.TrimSpace(line) == "" || readmeHeading.MatchString(line):
			index++
		case readmeFence.MatchString(line):
			index = readmeFenceEnd(lines, index)
		case strings.HasPrefix(strings.TrimLeft(line, " "), "<!--") && len(line)-len(strings.TrimLeft(line, " ")) <= 3:
			index = readmeCommentEnd(lines, index)
		default:
			end := readmeRunEnd(lines, index)
			if paragraph := readmeParagraph(lines[index:end]); paragraph != "" {
				return paragraph
			}
			index = end
		}
	}
	return ""
}

// readmeFenceEnd returns the line after the fence that closes the fenced
// code block opened at start, or the end of the file.
func readmeFenceEnd(lines []string, start int) int {
	fence := readmeFence.FindStringSubmatch(lines[start])[1]
	for index := start + 1; index < len(lines); index++ {
		if closing := readmeFence.FindStringSubmatch(lines[index]); closing != nil &&
			closing[1][0] == fence[0] && len(closing[1]) >= len(fence) {
			return index + 1
		}
	}
	return len(lines)
}

// readmeCommentEnd returns the line after the one that closes the HTML
// comment opened at start, or the end of the file.
func readmeCommentEnd(lines []string, start int) int {
	for index := start; index < len(lines); index++ {
		if strings.Contains(lines[index], "-->") {
			return index + 1
		}
	}
	return len(lines)
}

// readmeRunEnd returns the end of the run of non-blank lines at start,
// before a blank line or a line that opens a heading, a fence, or a comment.
func readmeRunEnd(lines []string, start int) int {
	for index := start + 1; index < len(lines); index++ {
		line := lines[index]
		if strings.TrimSpace(line) == "" || readmeHeading.MatchString(line) || readmeFence.MatchString(line) ||
			strings.HasPrefix(strings.TrimLeft(line, " "), "<!--") && len(line)-len(strings.TrimLeft(line, " ")) <= 3 {
			return index
		}
	}
	return len(lines)
}

// readmeParagraph returns a run as a paragraph, or "" when it is another
// kind of block.
func readmeParagraph(run []string) string {
	if readmeNotParagraph.MatchString(run[0]) || readmeThematicBreak.MatchString(run[0]) {
		return ""
	}
	trimmed := make([]string, 0, len(run))
	for _, line := range run {
		if readmeSetextUnderline.MatchString(line) {
			return ""
		}
		trimmed = append(trimmed, strings.TrimSpace(line))
	}
	return strings.Join(trimmed, "\n")
}

// ProjectFolderChange is an active change that fills in a folder.
type ProjectFolderChange struct {
	ChangeID string `json:"changeId"`
	Stage    string `json:"stage"`
}

// attachFolderChanges gives each folder but the specs root the active
// changes whose delta specs declare its capability, in change ID order.
//
// @implements req.projectsnapshot.b89e416c4958
func attachFolderChanges(snapshot *ProjectSnapshotV1) {
	for index := range snapshot.Folders {
		folder := &snapshot.Folders[index]
		for _, change := range snapshot.Changes {
			if folder.Path != "." && slices.Contains(change.Capabilities, folder.Path) {
				folder.Changes = append(folder.Changes, ProjectFolderChange{ChangeID: change.ID, Stage: change.Stage})
			}
		}
	}
}

// withoutReadmeText returns the folders without their README text, for
// outline and capability pages.
func withoutReadmeText(folders []ProjectFolder) []ProjectFolder {
	stripped := make([]ProjectFolder, len(folders))
	for index, folder := range folders {
		folder.Readme.Markdown = ""
		stripped[index] = folder
	}
	return stripped
}
