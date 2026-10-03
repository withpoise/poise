package stele

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// projectConfigFile is the file that makes a folder the root of a Stele
// project.
const projectConfigFile = "stele.config.json"

// nestedProjects finds the nested Stele projects of a project: the folders
// below its root that directly hold their own stele.config.json, read through
// the same repository files as the scan. Answers are kept per folder.
type nestedProjects struct {
	repo  repoFiles
	root  string
	known map[string]string
}

func newNestedProjects(repo repoFiles, root string) *nestedProjects {
	return &nestedProjects{repo: repo, root: filepath.Clean(root), known: map[string]string{}}
}

// holding returns the outermost nested project that a folder is or lies in,
// as an absolute path, or "" when the folder belongs to the project itself.
// The root is never a nested project.
//
// @implements req.verificationscope.aea4dec07fe8 Recognize nested Stele projects
func (nested *nestedProjects) holding(folder string) string {
	folder = filepath.Clean(folder)
	if folder == nested.root || !pathWithin(nested.root, folder) {
		return ""
	}
	if project, known := nested.known[folder]; known {
		return project
	}
	project := nested.holding(filepath.Dir(folder))
	if project == "" && nested.repo.isFile(filepath.Join(folder, projectConfigFile)) {
		project = folder
	}
	nested.known[folder] = project
	return project
}

// projectWalk lists the accepted files below a folder of the project at
// root, like repoFiles.walk, without the files of nested Stele projects.
//
// @implements req.verificationscope.aea4dec07fe8 Skip nested Stele projects
func projectWalk(repo repoFiles, root, directory string, accept func(string) bool) []string {
	nested := newNestedProjects(repo, root)
	return repo.walk(directory, func(file string) bool {
		return accept(file) && nested.holding(filepath.Dir(file)) == ""
	})
}

// nestedPathDiagnostics reports every target paths pattern and runner match
// pattern whose folder before its first wildcard is a nested Stele project or
// lies inside one: Stele skips the nested project, so the pattern can never
// contribute a file. A project without targets and runners, or with an
// unreadable configuration, has none; commands report configuration problems
// before they scan.
//
// @implements req.verificationscope.aea4dec07fe8 Warn about configured paths inside nested projects
func nestedPathDiagnostics(repo repoFiles, root string) []Diagnostic {
	config, err := readConfigFrom(repo, root)
	if err != nil {
		return nil
	}
	content, _ := repo.readFile(filepath.Join(root, projectConfigFile))
	nested := newNestedProjects(repo, root)
	diagnostics := make([]Diagnostic, 0)
	reported := map[string]bool{}
	check := func(pattern, alternative, owner string) {
		project := nested.holding(filepath.Join(root, filepath.FromSlash(literalGlobRoot(alternative))))
		folder := repositoryPath(root, project)
		if project == "" || reported[owner+"\x00"+pattern+"\x00"+folder] {
			return
		}
		reported[owner+"\x00"+pattern+"\x00"+folder] = true
		diagnostics = append(diagnostics, diagnostic("CONFIG_PATH_NESTED_PROJECT", "warning",
			fmt.Sprintf("%s pattern %s lies inside the nested Stele project %s, which this project never scans; "+
				"run Stele in %s, or remove the pattern.", owner, pattern, folder, folder),
			projectConfigFile, patternLine(content, pattern), ""))
	}
	if targets, _ := parseProjectTargets(config.Targets); targets != nil {
		for _, name := range targets.names {
			for _, pattern := range targets.definitions[name].Paths {
				check(pattern, pattern, "target "+name)
			}
		}
	}
	if runners, _ := parseTestRunners(config.Runners); runners != nil {
		for _, entry := range runners.entries {
			for _, pattern := range entry.config.Match {
				for _, alternative := range expandBraces(pattern) {
					check(pattern, alternative, fmt.Sprintf("runners[%d]", entry.index))
				}
			}
		}
	}
	return diagnostics
}

// patternLine is the line of a pattern's first occurrence as a JSON string
// in the configuration, or 1 when it is written another way.
func patternLine(content []byte, pattern string) int {
	quoted, _ := json.Marshal(pattern)
	before, _, found := strings.Cut(string(content), string(quoted))
	if !found {
		return 1
	}
	return strings.Count(before, "\n") + 1
}
