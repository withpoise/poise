package stele

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

var relativePath = filepath.Rel

// digestScanRoots are the conventional folders of the repository input set.
// openspec/ is not one: a specification or plan edit changes no test result.
var digestScanRoots = []string{
	"bin",
	"cmd",
	"internal",
	"pkg",
	"src",
	"public",
	"tools",
	"tests",
	"scripts",
	"Sources",
	"Tests",
}

var digestRootFiles = []string{
	"server.mjs",
	"package.json",
	"package-lock.json",
	"go.mod",
	"go.sum",
	"docs/.stele/config.toml",
	"stele.config.json",
}

// repoFiles is how the verification read path reaches repository files. The
// CLI reads the disk; the language server reads its snapshot of the saved
// files, with the text of open documents on top. Paths are absolute.
type repoFiles interface {
	readFile(path string) ([]byte, error)
	// walk lists the accepted files below a directory like walkFiles.
	walk(directory string, accept func(string) bool) []string
	isFile(path string) bool
	// children lists the names of a directory's files and subdirectories.
	children(directory string) (files, directories []string)
}

// diskFiles reads the repository from disk.
type diskFiles struct{}

func (diskFiles) readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

func (diskFiles) walk(directory string, accept func(string) bool) []string {
	return walkFiles(directory, accept)
}

func (diskFiles) isFile(path string) bool {
	return fileExists(path)
}

func (diskFiles) children(directory string) ([]string, []string) {
	entries, _ := os.ReadDir(directory)
	files := make([]string, 0)
	directories := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			directories = append(directories, entry.Name())
		} else {
			files = append(files, entry.Name())
		}
	}
	return files, directories
}

// rootedDiskFiles exposes only existing files whose canonical path remains
// below one canonical project root. MCP uses it for every review composition
// read so a repository symlink cannot disclose content outside --root.
type rootedDiskFiles struct{ root string }

func newRootedDiskFiles(root string) (rootedDiskFiles, error) {
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return rootedDiskFiles{}, err
	}
	return rootedDiskFiles{root: filepath.Clean(canonical)}, nil
}

func (files rootedDiskFiles) resolve(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil || !pathWithin(files.root, absolute) {
		return "", fmt.Errorf("repository path %q is outside the configured project", path)
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	if !pathWithin(files.root, resolved) {
		return "", fmt.Errorf("repository path %q is outside the configured project", path)
	}
	return resolved, nil
}

func pathWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func (files rootedDiskFiles) readFile(path string) ([]byte, error) {
	resolved, err := files.resolve(path)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(resolved)
}

func (files rootedDiskFiles) walk(directory string, accept func(string) bool) []string {
	resolved, err := files.resolve(directory)
	if err != nil {
		return nil
	}
	return walkFiles(resolved, func(path string) bool {
		canonical, resolveErr := files.resolve(path)
		return resolveErr == nil && accept(canonical)
	})
}

func (files rootedDiskFiles) isFile(path string) bool {
	resolved, err := files.resolve(path)
	return err == nil && fileExists(resolved)
}

func (files rootedDiskFiles) children(directory string) ([]string, []string) {
	resolved, err := files.resolve(directory)
	if err != nil {
		return nil, nil
	}
	entries, _ := os.ReadDir(resolved)
	regular, directories := make([]string, 0), make([]string, 0)
	for _, entry := range entries {
		child, resolveErr := files.resolve(filepath.Join(resolved, entry.Name()))
		if resolveErr != nil {
			continue
		}
		// An entry that disappeared after it was resolved is neither.
		info, statErr := os.Stat(child)
		switch {
		case statErr == nil && info.IsDir():
			directories = append(directories, entry.Name())
		case statErr == nil && info.Mode().IsRegular():
			regular = append(regular, entry.Name())
		}
	}
	return regular, directories
}

func walkFiles(root string, accept func(string) bool) []string {
	files := make([]string, 0)
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // Optional scan roots may not exist in every consumer project.
		}
		if !entry.IsDir() {
			if accept(path) {
				files = append(files, path)
			}
			return nil
		}
		if ignoredScanDirectory(entry.Name()) {
			return filepath.SkipDir
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// ignoredScanDirectory reports whether a folder is skipped by every scan:
// version control, build output, dependencies, Swift build folders, and the
// contents of Xcode project and workspace bundles.
//
// @implements req.languageadapters.5bd27b3b579b Skip Swift build folders
func ignoredScanDirectory(name string) bool {
	switch name {
	case ".git", "dist", "node_modules", ".build", ".swiftpm", "DerivedData":
		return true
	default:
		return strings.HasSuffix(name, ".xcodeproj") || strings.HasSuffix(name, ".xcworkspace")
	}
}

// dataExtensions are the extensions of data files in the repository input
// set, besides the extensions a language adapter handles.
var dataExtensions = []string{".json", ".md", ".yaml", ".yml"}

// digestSource reports whether a file belongs to the repository input set:
// a file an enabled language adapter handles, or a data file.
//
// @implements req.execution.7e4755bd8f60 Fingerprint every file an adapter handles
func digestSource(set languageSet) func(string) bool {
	return func(path string) bool {
		return set.handles(path) || slices.Contains(dataExtensions, strings.ToLower(filepath.Ext(path)))
	}
}

func inputFiles(repo repoFiles, root string, set languageSet) []string {
	accept := digestSource(set)
	files := make([]string, 0)
	for _, directory := range presentFolders(repo, root, digestScanRoots) {
		files = append(files, projectWalk(repo, root, filepath.Join(root, directory), accept)...)
	}
	// Target folders outside the conventional roots are inputs too; a target
	// at the project root adds nothing, so generated artifacts stay out.
	for _, directory := range configuredTargetRoots(repo, root) {
		if directory != "." {
			files = append(files, projectWalk(repo, root, filepath.Join(root, directory), accept)...)
		}
	}
	// So are the Swift files of Xcode project folders.
	for _, directory := range xcodeProjectFolders(repo, root) {
		files = append(files, projectWalk(repo, root, filepath.Join(root, directory), isSwiftFile)...)
	}
	// So are the folders of test runners, without their test output.
	for _, directory := range configuredTestRunners(repo, root).scanRoots() {
		if directory != "." {
			files = append(files, runnerFolderFiles(repo, root, filepath.Join(root, directory), accept)...)
		}
	}
	files = append(files, rootGoFiles(repo, root)...)
	for _, name := range digestRootFiles {
		path := filepath.Join(root, name)
		if repo.isFile(path) {
			files = append(files, path)
		}
	}
	sort.Strings(files)
	return slices.Compact(files)
}

// rootGoFiles lists Go files directly in the repository root, without recursing.
func rootGoFiles(repo repoFiles, root string) []string {
	names, _ := repo.children(root)
	files := make([]string, 0)
	for _, name := range names {
		if strings.HasSuffix(name, ".go") {
			files = append(files, filepath.Join(root, name))
		}
	}
	return files
}

// ComputeInputDigest returns the digest of the repository input set.
//
// @implements req.execution.7e4755bd8f60
func ComputeInputDigest(root string) (string, error) {
	return computeInputDigest(diskFiles{}, root)
}

// computeInputDigest is the digest of the repository input set as the
// repository files give them: its files and the identity of every language
// adapter that handles one of them.
//
// @implements req.languageadapters.1c9e7e6da7a2 Make results stale when an adapter changes
func computeInputDigest(repo repoFiles, root string) (string, error) {
	inputs, err := newInputContext(repo, root)
	if err != nil {
		return "", err
	}
	return inputs.repositorySet().Digest, nil
}
