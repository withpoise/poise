package stele

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// planGitTimeout bounds a local Git query of the repository plans.
const planGitTimeout = 30 * time.Second

// planGitCommand runs one Git command for the repository plans from a
// directory: with no terminal prompt, without the optional locks with which
// `git status` would refresh the index, and with standard input closed. The
// error carries Git's first message line. Tests replace it.
var planGitCommand = func(ctx context.Context, directory string, arguments ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, "git", arguments...)
	command.Dir = directory
	command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		message, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return output, fmt.Errorf("git %s: %s", arguments[0], choose(message != "", message, err.Error()))
	}
	return output, nil
}

// planGit runs a local Git query with the default timeout.
func planGit(directory string, arguments ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), planGitTimeout)
	defer cancel()
	return planGitCommand(ctx, directory, arguments...)
}

// commitFiles reads the files of one commit from Git objects, without a
// checkout: the paths it serves are below a project root, which is where the
// project would be in a checkout of that commit. Only regular files are
// files; links and submodules are neither files nor directories.
//
// @implements req.repositoryplans.06bfbae6fe8d
type commitFiles struct {
	root string
	// prefix is the project's folder in the repository, "" or ending in /.
	prefix   string
	revision string
	// gitDirectory is where Git runs to read objects.
	gitDirectory string
	// blobs are the repository paths of the commit's regular files with
	// their object names, and directories the folders that hold them.
	blobs       map[string]string
	directories map[string]bool
}

// openCommitFiles lists a commit's tree. Tests replace it to count which
// revisions a listing reads.
var openCommitFiles = newCommitFiles

func newCommitFiles(gitDirectory, root, prefix, revision string) (repoFiles, error) {
	output, err := planGit(gitDirectory, "ls-tree", "-r", "-z", "--full-tree", revision)
	if err != nil {
		return nil, err
	}
	files := &commitFiles{
		root: root, prefix: prefix, revision: revision, gitDirectory: gitDirectory,
		blobs: map[string]string{}, directories: map[string]bool{"": true},
	}
	for entry := range bytes.SplitSeq(output, []byte{0}) {
		header, name, found := strings.Cut(string(entry), "\t")
		fields := strings.Fields(header)
		if !found || len(fields) != 3 || fields[1] != "blob" || fields[0] == "120000" {
			continue
		}
		files.blobs[name] = fields[2]
		for directory := path.Dir(name); directory != "."; directory = path.Dir(directory) {
			files.directories[directory] = true
		}
	}
	return files, nil
}

// repositoryPath is the commit path of an absolute path below the root, and
// false for a path outside it.
func (files *commitFiles) repositoryPath(absolute string) (string, bool) {
	relative, err := filepath.Rel(files.root, absolute)
	if err != nil || !pathWithin(files.root, absolute) {
		return "", false
	}
	if relative == "." {
		return strings.TrimSuffix(files.prefix, "/"), true
	}
	return files.prefix + filepath.ToSlash(relative), true
}

func (files *commitFiles) readFile(absolute string) ([]byte, error) {
	name, inside := files.repositoryPath(absolute)
	object := files.blobs[name]
	if !inside || object == "" {
		return nil, &fs.PathError{Op: "open", Path: absolute, Err: fs.ErrNotExist}
	}
	return planGit(files.gitDirectory, "cat-file", "blob", object)
}

func (files *commitFiles) isFile(absolute string) bool {
	name, inside := files.repositoryPath(absolute)
	return inside && files.blobs[name] != ""
}

// children lists a directory's files and subdirectories by name, in order.
func (files *commitFiles) children(directory string) ([]string, []string) {
	names, folders := make([]string, 0), make([]string, 0)
	name, inside := files.repositoryPath(directory)
	if !inside || !files.directories[name] {
		return names, folders
	}
	parent := choose(name == "", "", name+"/")
	for blob := range files.blobs {
		if rest, below := strings.CutPrefix(blob, parent); below && !strings.Contains(rest, "/") {
			names = append(names, rest)
		}
	}
	for folder := range files.directories {
		if rest, below := strings.CutPrefix(folder, parent); below && rest != "" && !strings.Contains(rest, "/") {
			folders = append(folders, rest)
		}
	}
	slices.Sort(names)
	slices.Sort(folders)
	return names, folders
}

// walk lists the accepted files below a directory in path order, skipping
// the folders every scan skips.
func (files *commitFiles) walk(directory string, accept func(string) bool) []string {
	found := make([]string, 0)
	name, inside := files.repositoryPath(directory)
	if !inside {
		return found
	}
	parent := choose(name == "", "", name+"/")
	for blob := range files.blobs {
		rest, below := strings.CutPrefix(blob, parent)
		if !below || slices.ContainsFunc(strings.Split(rest, "/")[:strings.Count(rest, "/")], ignoredScanDirectory) {
			continue
		}
		if absolute := filepath.Join(directory, filepath.FromSlash(rest)); accept(absolute) {
			found = append(found, absolute)
		}
	}
	slices.Sort(found)
	return found
}
