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

func (files diskFiles) children(directory string) ([]string, []string) {
	listing := files.childTree(directory, readDirEntries)
	return listing.files, listing.directories
}

// dirLister lists the entries of a directory in name order; a directory that
// cannot be read lists none.
type dirLister func(directory string) []fs.DirEntry

func readDirEntries(directory string) []fs.DirEntry {
	entries, _ := os.ReadDir(directory)
	return entries
}

func (diskFiles) readDir(directory string) []fs.DirEntry { return readDirEntries(directory) }

func (rootedDiskFiles) readDir(directory string) []fs.DirEntry { return readDirEntries(directory) }

// childTree lists a directory like children, and names the entries that are
// symbolic links.
func (diskFiles) childTree(directory string, list dirLister) childTree {
	entries := list(directory)
	listing := childTree{files: make([]string, 0), directories: make([]string, 0)}
	for _, entry := range entries {
		if entry.IsDir() {
			listing.directories = append(listing.directories, entry.Name())
		} else {
			listing.files = append(listing.files, entry.Name())
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			listing.links = append(listing.links, entry.Name())
		}
	}
	return listing
}

// walkTree lists the files below a directory for every accept predicate.
func (diskFiles) walkTree(directory string, list dirLister) walkTree {
	return scanTree(directory, list, func(path string, _ bool) (string, bool) { return path, true })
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
	return files.walkTree(directory, readDirEntries).accepted(accept)
}

func (files rootedDiskFiles) isFile(path string) bool {
	resolved, err := files.resolve(path)
	return err == nil && fileExists(resolved)
}

func (files rootedDiskFiles) children(directory string) ([]string, []string) {
	listing := files.childTree(directory, readDirEntries)
	return listing.files, listing.directories
}

// childTree lists a directory like children, and names the entries that are
// symbolic links.
func (files rootedDiskFiles) childTree(directory string, list dirLister) childTree {
	resolved, err := files.resolve(directory)
	if err != nil {
		return childTree{}
	}
	listing := childTree{files: make([]string, 0), directories: make([]string, 0)}
	for _, entry := range list(resolved) {
		child, resolveErr := files.resolve(filepath.Join(resolved, entry.Name()))
		if resolveErr != nil {
			continue
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			listing.links = append(listing.links, entry.Name())
		}
		// An entry that disappeared after it was resolved is neither.
		info, statErr := os.Stat(child)
		switch {
		case statErr == nil && info.IsDir():
			listing.directories = append(listing.directories, entry.Name())
		case statErr == nil && info.Mode().IsRegular():
			listing.files = append(listing.files, entry.Name())
		}
	}
	return listing
}

// walkTree lists the files below a directory for every accept predicate.
func (files rootedDiskFiles) walkTree(directory string, list dirLister) walkTree {
	resolved, err := files.resolve(directory)
	if err != nil {
		return walkTree{unreachable: true}
	}
	// Below a canonical directory, only a symbolic link has another canonical path.
	return scanTree(resolved, list, func(path string, link bool) (string, bool) {
		if !link {
			return path, true
		}
		canonical, resolveErr := files.resolve(path)
		return canonical, resolveErr == nil
	})
}

func walkFiles(root string, accept func(string) bool) []string {
	tree := scanTree(root, readDirEntries, func(path string, _ bool) (string, bool) { return path, true })
	return tree.accepted(accept)
}

// childTree is the names a directory lists: its files and subdirectories,
// and which of the entries are symbolic links.
type childTree struct {
	files, directories, links []string
}

// walkItem is one file a walk reached: its path as the walk reached it, and
// its canonical path, which an accept predicate sees.
type walkItem struct{ path, canonical string }

// walkTree is everything a walk of a directory found, before any accept
// predicate is applied: the files in path order, and the paths of the files
// that are symbolic links.
type walkTree struct {
	items []walkItem
	links []string
	// unreachable is set when the directory itself cannot be reached.
	unreachable bool
}

// accepted returns the paths of the files whose canonical path is accepted.
func (tree walkTree) accepted(accept func(string) bool) []string {
	if tree.unreachable {
		return nil
	}
	files := make([]string, 0)
	for _, item := range tree.items {
		if accept(item.canonical) {
			files = append(files, item.path)
		}
	}
	return files
}

// scanTree walks a directory without following links, skipping the folders
// every scan skips, and lists each directory through list. canonical gives a
// file's canonical path, or false for a file that cannot be reached.
func scanTree(root string, list dirLister, canonical func(path string, link bool) (string, bool)) walkTree {
	var tree walkTree
	// Optional scan roots may not exist in every consumer project.
	if info, err := os.Lstat(root); err == nil {
		tree.visit(root, fs.FileInfoToDirEntry(info), list, canonical)
	}
	sort.Slice(tree.items, func(left, right int) bool { return tree.items[left].path < tree.items[right].path })
	return tree
}

func (tree *walkTree) visit(path string, entry fs.DirEntry, list dirLister,
	canonical func(path string, link bool) (string, bool),
) {
	if entry.IsDir() {
		if ignoredScanDirectory(entry.Name()) {
			return
		}
		children := list(path)
		names := make([]string, 0, len(children))
		for _, child := range children {
			names = append(names, child.Name())
		}
		for _, child := range children {
			if !child.IsDir() || !gradleOutputFolder(child.Name(), names) {
				tree.visit(filepath.Join(path, child.Name()), child, list, canonical)
			}
		}
		return
	}
	link := entry.Type()&fs.ModeSymlink != 0
	if link {
		tree.links = append(tree.links, path)
	}
	if resolved, reachable := canonical(path, link); reachable {
		tree.items = append(tree.items, walkItem{path: path, canonical: resolved})
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// ignoredScanDirectory reports whether a folder is skipped by every scan:
// version control, build output, dependencies, Swift build folders, Gradle
// and Kotlin caches, and the contents of Xcode project and workspace bundles.
//
// @implements req.languageadapters.5bd27b3b579b Skip Swift build folders
// @implements req.languageadapters.0ff3e9d526a0 Skip Gradle and Kotlin caches
func ignoredScanDirectory(name string) bool {
	switch name {
	case ".git", "dist", "node_modules", ".build", ".swiftpm", "DerivedData", ".gradle", ".kotlin":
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
	ignored := gitIgnoredPaths(repo, root)
	files = slices.DeleteFunc(files, func(file string) bool { return ignored.covers(repositoryPath(root, file)) })
	sort.Strings(files)
	return slices.Compact(files)
}

// ignoredPaths are the untracked files and folders Git ignores below a
// root, relative to it; a folder ends with a slash and covers everything
// below it.
type ignoredPaths map[string]bool

// gitIgnoredPaths asks Git which untracked files below the root it ignores.
// Git lists a folder once when everything in it is ignored, so a folder of
// test output or dependencies costs one entry. A root outside a Git
// worktree, or a Git that cannot run, ignores nothing.
//
// @implements req.execution.2378720ec667 Leave files Git ignores out of the repository input set
func gitIgnoredPaths(repo repoFiles, root string) ignoredPaths {
	output, _ := repoGit(repo, root, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z")
	ignored := ignoredPaths{}
	for path := range strings.SplitSeq(string(output), "\x00") {
		ignored[path] = path != ""
	}
	return ignored
}

// covers reports whether Git ignores a file: the file itself, or a folder
// above it, is ignored.
func (ignored ignoredPaths) covers(relative string) bool {
	for path := relative; ; path = path[:strings.LastIndex(path, "/")] {
		if ignored[path] || ignored[path+"/"] {
			return true
		}
		if !strings.Contains(path, "/") {
			return false
		}
	}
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
