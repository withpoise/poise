package stele

import (
	"path/filepath"
	"strings"
)

// Kinds of a specification change.
const (
	specChangeAdded    = "added"
	specChangeModified = "modified"
	specChangeRemoved  = "removed"
	specChangeRenamed  = "renamed"
)

// ReviewSpecChange is what a change does to the current specification of one
// capability, requirement by requirement, in delta file order.
type ReviewSpecChange struct {
	Capability   string                        `json:"capability"`
	Requirements []ReviewSpecRequirementChange `json:"requirements"`
}

// ReviewSpecRequirementChange is one requirement a change adds, modifies,
// removes, or renames, with its Markdown before and after the change. Before
// comes from the current specification and After from the delta; both omit
// metadata lines.
type ReviewSpecRequirementChange struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Kind        string `json:"kind"`
	Before      string `json:"before,omitempty"`
	After       string `json:"after,omitempty"`
	RenamedFrom string `json:"renamedFrom,omitempty"`
}

// specBlock is one requirement block of a specification file: its title, its
// Verification-ID, and its Markdown from the heading through its last line.
type specBlock struct {
	title, id, text string
}

// deltaItem is one requirement a delta file names, in file order.
type deltaItem struct {
	kind  string
	title string
	from  string
	block *specBlock
}

// reviewSpecChanges projects a change's delta specifications against the
// current specifications of the saved state, per capability in delta file
// order. The current specifications have none.
//
// @implements req.reviewservice.4f2991310ce4
func reviewSpecChanges(context reviewContext) []ReviewSpecChange {
	if context.scope.currentSpecs {
		return nil
	}
	changes := make([]ReviewSpecChange, 0)
	for _, file := range context.index.SpecFiles {
		capability := context.scope.spec().Capability(context.scope, file.Path)
		delta := readSpecText(context.files, filepath.Join(context.root, filepath.FromSlash(file.Path)))
		currentFile := context.scope.spec().CurrentSpecFile(context.root, capability)
		current := specBlocks(readSpecText(context.files, currentFile))
		requirements := specRequirementChanges(deltaItems(delta), current)
		if len(requirements) > 0 {
			changes = append(changes, ReviewSpecChange{Capability: capability, Requirements: requirements})
		}
	}
	return changes
}

// readSpecText reads a saved specification, or nothing when it is missing.
func readSpecText(files repoFiles, path string) []string {
	content, err := files.readFile(path)
	if err != nil {
		return nil
	}
	return strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
}

// endsRequirementBlock reports whether a line ends the requirement block
// before it: another requirement or a heading of a higher level.
func endsRequirementBlock(line string) bool {
	return requirementPattern.MatchString(line) || strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ")
}

// readBlock reads the requirement block that starts at a heading line and
// returns it with the index of the first line after it.
func readBlock(lines []string, start int) (specBlock, int) {
	block := specBlock{title: strings.TrimSpace(requirementPattern.FindStringSubmatch(lines[start])[1])}
	text := []string{lines[start]}
	end := start + 1
	for ; end < len(lines) && !endsRequirementBlock(lines[end]); end++ {
		meta, isMeta := readMetadataLine(lines[end])
		if !isMeta {
			text = append(text, lines[end])
		} else if meta.key == metadataID && block.id == "" && len(text) == 1 {
			block.id = meta.value
		}
	}
	block.text = strings.TrimRight(strings.Join(text, "\n"), "\n \t")
	return block, end
}

// specBlocks lists the requirement blocks of a current specification.
func specBlocks(lines []string) []specBlock {
	blocks := make([]specBlock, 0)
	for index := 0; index < len(lines); {
		if !requirementPattern.MatchString(lines[index]) {
			index++
			continue
		}
		var block specBlock
		block, index = readBlock(lines, index)
		blocks = append(blocks, block)
	}
	return blocks
}

// deltaItems lists the requirements a delta file names under its ADDED,
// MODIFIED, REMOVED, and RENAMED sections, in file order.
func deltaItems(lines []string) []deltaItem {
	items := make([]deltaItem, 0)
	section := ""
	for index := 0; index < len(lines); {
		line := lines[index]
		if match := deltaSectionPattern.FindStringSubmatch(line); match != nil {
			section = strings.ToUpper(match[1])
			index++
			continue
		}
		switch {
		case (section == "ADDED" || section == "MODIFIED") && requirementPattern.MatchString(line):
			block, next := readBlock(lines, index)
			items = append(items, deltaItem{
				kind:  choose(section == "ADDED", specChangeAdded, specChangeModified),
				title: block.title, block: &block,
			})
			index = next
			continue
		case section == "REMOVED" && requirementPattern.MatchString(line):
			items = append(items, deltaItem{
				kind: specChangeRemoved, title: strings.TrimSpace(requirementPattern.FindStringSubmatch(line)[1]),
			})
		case section == "RENAMED" && renameFromPattern.MatchString(line):
			items = append(items, deltaItem{
				kind: specChangeRenamed, from: strings.TrimSpace(renameFromPattern.FindStringSubmatch(line)[1]),
			})
		case section == "RENAMED" && renameToPattern.MatchString(line) && len(items) > 0 &&
			items[len(items)-1].kind == specChangeRenamed && items[len(items)-1].title == "":
			items[len(items)-1].title = strings.TrimSpace(renameToPattern.FindStringSubmatch(line)[1])
		}
		index++
	}
	return items
}

// specRequirementChanges resolves delta items against the current blocks. A
// modification of a renamed requirement joins its rename, at whichever comes
// first.
func specRequirementChanges(items []deltaItem, current []specBlock) []ReviewSpecRequirementChange {
	renamedTo := make(map[string]string)
	modifiedBlock := make(map[string]*specBlock)
	for _, item := range items {
		if item.kind == specChangeRenamed && item.title != "" {
			renamedTo[item.title] = item.from
		}
		if item.kind == specChangeModified {
			modifiedBlock[item.title] = item.block
		}
	}
	changes := make([]ReviewSpecRequirementChange, 0, len(items))
	joined := make(map[string]bool)
	for _, item := range items {
		if item.kind == specChangeRenamed && item.title == "" {
			continue
		}
		from, renamed := renamedTo[item.title]
		if renamed && (item.kind == specChangeModified || item.kind == specChangeRenamed) {
			if joined[item.title] {
				continue
			}
			joined[item.title] = true
			item = deltaItem{kind: specChangeRenamed, title: item.title, from: from, block: modifiedBlock[item.title]}
		}
		changes = append(changes, specRequirementChange(item, current))
	}
	return changes
}

func specRequirementChange(item deltaItem, current []specBlock) ReviewSpecRequirementChange {
	change := ReviewSpecRequirementChange{Title: item.title, Kind: item.kind, RenamedFrom: item.from}
	if item.block != nil {
		change.ID, change.After = item.block.id, item.block.text
	}
	if item.kind == specChangeAdded {
		return change
	}
	baseline, found := baselineBlock(item, change.ID, current)
	if !found {
		return change
	}
	change.Before = baseline.text
	if change.ID == "" {
		change.ID = baseline.id
	}
	return change
}

// baselineBlock finds the current block of a delta item: by Verification-ID,
// then by its previous name for a rename, then by name.
func baselineBlock(item deltaItem, id string, current []specBlock) (specBlock, bool) {
	name := choose(item.kind == specChangeRenamed, item.from, item.title)
	for _, block := range current {
		if id != "" && block.id == id {
			return block, true
		}
	}
	for _, block := range current {
		if block.title == name {
			return block, true
		}
	}
	return specBlock{}, false
}
