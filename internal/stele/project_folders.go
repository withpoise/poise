package stele

import (
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// ProjectFolder is a directory under openspec/specs with a README.md, listed
// for navigation only. A planned folder is a capability folder without a
// specification yet. A folder is never a capability: it takes no part in
// verification, counts, attention, or lifecycle stages.
type ProjectFolder struct {
	Path    string        `json:"path"`
	Planned bool          `json:"planned"`
	Readme  ProjectReadme `json:"readme"`
}

// ProjectReadme is a folder's README.md as restricted Markdown version 1,
// bounded to projectReadmeLimit bytes. The digest covers the complete file.
// Outline and capability pages leave out the Markdown.
type ProjectReadme struct {
	Markdown  string `json:"markdown,omitempty"`
	Digest    string `json:"digest"`
	Truncated bool   `json:"truncated,omitempty"`
}

const (
	projectReadmeFile  = "README.md"
	projectReadmeLimit = 16 * 1024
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
		folders = append(folders, ProjectFolder{
			Path:    directory,
			Planned: directory != "." && !specified[directory],
			Readme:  projectReadme(content),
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
	if len(content) > projectReadmeLimit {
		cut := projectReadmeLimit
		for cut > 0 && !utf8.RuneStart(content[cut]) {
			cut--
		}
		content, readme.Truncated = content[:cut], true
	}
	readme.Markdown = string(content)
	return readme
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
