package stele

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// noteProject is what annotations resolve against: the project's
// active changes and the requirement and scenario blocks its specifications
// and active changes declare.
type noteProject struct {
	root    string
	changes []string
	blocks  map[string][]noteBlock
}

// noteBlock is where a requirement or scenario is written now.
type noteBlock struct {
	kind    string
	change  string
	path    string
	line    int
	endLine int
}

// loadNoteProject reads the specifications of the project's current
// specifications and active changes through the same parser every
// verification uses. A scope that cannot be read contributes what it parsed.
func loadNoteProject(root string) (noteProject, error) {
	absolute, err := absolutePath(root)
	if err != nil {
		return noteProject{}, err
	}
	base, err := reviewVerificationScope(absolute, diskFiles{}, ReviewScope{Kind: "specs", ID: "specs"})
	if err != nil {
		return noteProject{}, err
	}
	project := noteProject{root: absolute, changes: base.spec().Changes(absolute), blocks: map[string][]noteBlock{}}
	for _, scope := range everyScope(absolute, base) {
		parsed, _ := parseScopeSpecs(absolute, scope) // A scope that cannot be read keeps what it parsed.
		for _, requirement := range parsed.Requirements {
			project.blocks[requirement.ID] = append(project.blocks[requirement.ID], noteBlock{
				kind: anchorRequirement, change: scope.changeID, path: requirement.Source.Path,
				line: requirement.Source.Line, endLine: max(requirement.endLine, requirement.Source.Line),
			})
			for _, scenario := range requirement.Scenarios {
				project.blocks[scenario.ID] = append(project.blocks[scenario.ID], noteBlock{
					kind: anchorScenario, change: scope.changeID, path: scenario.Source.Path,
					line: scenario.Source.Line, endLine: max(scenario.endLine, scenario.Source.Line),
				})
			}
		}
	}
	return project, nil
}

// block finds a requirement or scenario by its Verification-ID: in the
// annotation's change when it names one, otherwise where it is first
// declared.
func (project noteProject) block(id, change string) (noteBlock, bool) {
	candidates := project.blocks[id]
	if index := slices.IndexFunc(candidates, func(block noteBlock) bool {
		return change != "" && block.change == change
	}); index >= 0 {
		return candidates[index], true
	}
	if len(candidates) > 0 {
		return candidates[0], true
	}
	return noteBlock{}, false
}

// validate checks that a new annotation's anchor fits its kind and names
// something that exists inside the project.
func (project noteProject) validate(creation NoteCreation) error {
	anchor := creation.Anchor
	switch {
	case creation.Change != "" && !slices.Contains(project.changes, creation.Change):
		return refuseNote("%q is not an active change", creation.Change)
	case anchor.Kind == anchorChange && creation.Change == "":
		return refuseNote("a change anchor needs the annotation's change")
	case anchor.Kind == anchorRequirement && !strings.HasPrefix(anchor.ID, "req."):
		return refuseNote("a requirement anchor needs the Verification-ID of a requirement")
	case (anchor.Kind == anchorScenario || anchor.Kind == anchorStep) && !strings.HasPrefix(anchor.ID, "scn."):
		return refuseNote("a %s anchor needs the Verification-ID of a scenario", anchor.Kind)
	}
	if _, found := project.block(anchor.ID, creation.Change); anchor.ID != "" && !found {
		return refuseNote("no specification or active change declares %s", anchor.ID)
	}
	if !insideProject(project.root, anchor.Path) {
		return refuseNote("the path %q leaves the project", anchor.Path)
	}
	return nil
}

// list answers an annotation with where its text is now.
func (project noteProject) list(annotation ReviewerNote) ListedNote {
	return ListedNote{ReviewerNote: annotation, Current: project.resolve(annotation)}
}

// read reads a project file for resolution, never one that leaves the
// project.
func (project noteProject) read(path string) (string, bool) {
	if !insideProject(project.root, path) {
		return "", false
	}
	content, err := os.ReadFile(filepath.Join(project.root, filepath.FromSlash(path)))
	return string(content), err == nil
}

// resolve finds where an annotation's text is now, from the working tree:
// the block of its Verification-ID wherever it is written, then its quote
// inside that block (or the file) with the text around it. It writes
// nothing.
//
// @implements req.reviewerannotations.d9fc0d8a4669
func (project noteProject) resolve(annotation ReviewerNote) NoteCurrent {
	anchor := annotation.Anchor
	var block noteBlock
	found := false
	if anchor.ID != "" {
		if block, found = project.block(anchor.ID, annotation.Change); !found {
			return NoteCurrent{Status: anchorMissing}
		}
	}
	path := anchor.Path
	if found {
		path = block.path
	}
	data, readable := project.read(path)
	if !readable {
		return NoteCurrent{Status: anchorMissing}
	}
	view := newTextView(data)
	from, to := 0, len(data)
	if found {
		from, to = view.lineStart(block.line), view.lineEnd(block.endLine)
	}
	blockText := strings.TrimRight(data[from:to], "\r\n")
	if anchor.Quote == "" {
		if found {
			return NoteCurrent{Status: anchorMatches, Path: path, Line: block.line, Text: blockText}
		}
		return NoteCurrent{
			Status: anchorMatches, Path: path, Line: anchor.Line, Text: view.lines(anchor.Line, anchor.Line),
		}
	}
	if offset, ok := view.findQuote(anchor, from, to); ok {
		first, last := view.lineOf(offset), view.lineOf(offset+len(anchor.Quote)-1)
		status := choose(anchor.Line == 0 || first == anchor.Line, anchorMatches, anchorMoved)
		return NoteCurrent{Status: status, Path: path, Line: first, Text: view.lines(first, last)}
	}
	if found {
		return NoteCurrent{
			Status: anchorChanged, Path: path, Line: block.line, Text: blockText, Fallback: block.kind,
		}
	}
	return NoteCurrent{Status: anchorChanged, Path: path, Line: anchor.Line}
}

// textView reads a file's text by line.
type textView struct {
	data   string
	starts []int
}

// newTextView records where each line of data starts.
func newTextView(data string) textView {
	starts := []int{0}
	for index, character := range data {
		if character == '\n' {
			starts = append(starts, index+1)
		}
	}
	return textView{data: data, starts: starts}
}

// lineStart is the offset of the start of a 1-based line, at most the end
// of the text.
func (view textView) lineStart(line int) int {
	if line < 1 || line > len(view.starts) {
		return len(view.data)
	}
	return view.starts[line-1]
}

// lineEnd is the offset of the end of a 1-based line, without its line
// break.
func (view textView) lineEnd(line int) int {
	if line < 1 || line >= len(view.starts) {
		return len(view.data)
	}
	return view.starts[line] - 1
}

// lines is the text of the 1-based lines first to last.
func (view textView) lines(first, last int) string {
	if first < 1 || first > len(view.starts) {
		return ""
	}
	return strings.TrimRight(view.data[view.lineStart(first):view.lineEnd(last)], "\r")
}

// lineOf is the 1-based line that holds an offset.
func (view textView) lineOf(offset int) int {
	return sort.Search(len(view.starts), func(index int) bool { return view.starts[index] > offset })
}

// findQuote finds the occurrence of an anchor's quote between two offsets
// whose preceding text ends with the anchor's prefix and whose following
// text starts with its suffix, the one nearest the stored line.
func (view textView) findQuote(anchor NoteAnchor, from, to int) (int, bool) {
	best, bestDistance := -1, 0
	for offset := from; offset < to; {
		index := strings.Index(view.data[offset:to], anchor.Quote)
		if index < 0 {
			break
		}
		at := offset + index
		offset = at + 1
		if !strings.HasSuffix(view.data[:at], anchor.Prefix) ||
			!strings.HasPrefix(view.data[at+len(anchor.Quote):], anchor.Suffix) {
			continue
		}
		distance := 0
		if anchor.Line > 0 {
			distance = max(view.lineOf(at)-anchor.Line, anchor.Line-view.lineOf(at))
		}
		if best < 0 || distance < bestDistance {
			best, bestDistance = at, distance
		}
	}
	return best, best >= 0
}
