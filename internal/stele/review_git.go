package stele

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// reviewChangedFiles reports saved-worktree changes relative to the local
// default-branch merge base. Missing local Git context is not an error.
func reviewChangedFiles(files repoFiles, root string, scope ReviewScope) []ReviewChangedFile {
	changes := reviewChangeSetFrom(files, root, scope)
	if changes.statuses == nil {
		return nil
	}
	paths := mapsKeys(changes.statuses)
	sort.Strings(paths)
	result := make([]ReviewChangedFile, 0, len(paths))
	for _, path := range paths {
		result = append(result, ReviewChangedFile{Path: path, Status: changes.statuses[path]})
	}
	return result
}

// reviewChanges is a change's changed files: the merge base they are
// relative to, each path's status, and the added paths Git does not track.
// statuses is nil without local Git context.
type reviewChanges struct {
	base      string
	statuses  map[string]string
	untracked map[string]bool
}

// reviewChangeSet computes the saved-worktree changes of a change against
// the merge base of HEAD and the default branch, with paths relative to the
// project root. Advisory files are not changes under review.
//
// @implements req.advisoryreview.7c019f15b49a
func reviewChangeSet(root string, scope ReviewScope) reviewChanges {
	return reviewChangeSetFrom(diskFiles{}, root, scope)
}

// reviewChangeSetFrom is reviewChangeSet over the files of a composition,
// which ask Git once for every change: the answer does not depend on it.
func reviewChangeSetFrom(files repoFiles, root string, scope ReviewScope) reviewChanges {
	if scope.Kind != "change" {
		return reviewChanges{}
	}
	return memoized(files, "reviewChangeSet\x00"+root, func() reviewChanges { return computeChangeSet(files, root) })
}

func computeChangeSet(files repoFiles, root string) reviewChanges {
	base := reviewDefaultBranchFrom(files, root)
	if base == "" {
		return reviewChanges{}
	}
	mergeBase, ok := reviewGitOutputFrom(files, root, "merge-base", "HEAD", base)
	if !ok || mergeBase == "" {
		return reviewChanges{}
	}
	tracked, ok := repoGit(files, root, "diff", "--relative", "--name-status", "-z", "--no-renames", mergeBase, "--")
	if !ok {
		return reviewChanges{}
	}
	untracked, ok := repoGit(files, root, "ls-files", "--others", "--exclude-standard", "-z")
	if !ok {
		return reviewChanges{}
	}
	changes := reviewChanges{base: mergeBase, statuses: map[string]string{}, untracked: map[string]bool{}}
	fields := bytes.Split(tracked, []byte{0})
	for index := 0; index+1 < len(fields); index += 2 {
		status, path := string(fields[index]), filepath.ToSlash(string(fields[index+1]))
		if path == "" || isCoordinationPath(path) {
			continue
		}
		switch status[0] {
		case 'A':
			changes.statuses[path] = "added"
		case 'D':
			changes.statuses[path] = "removed"
		default:
			changes.statuses[path] = "modified"
		}
	}
	for value := range bytes.SplitSeq(untracked, []byte{0}) {
		if path := filepath.ToSlash(string(value)); path != "" && !isCoordinationPath(path) {
			changes.statuses[path] = "added"
			changes.untracked[path] = true
		}
	}
	return changes
}

func reviewDefaultBranchFrom(files repoFiles, root string) string {
	if reference, ok := reviewGitOutputFrom(files, root, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); ok {
		return reference
	}
	return ""
}

func reviewGitOutput(root string, arguments ...string) (string, bool) {
	return reviewGitOutputFrom(diskFiles{}, root, arguments...)
}

func reviewGitOutputFrom(files repoFiles, root string, arguments ...string) (string, bool) {
	output, ok := repoGit(files, root, arguments...)
	return strings.TrimSpace(string(output)), ok
}

func reviewGitBytes(root string, arguments ...string) ([]byte, bool) {
	return executeReviewGit(root, arguments...)
}

var executeReviewGit = func(root string, arguments ...string) ([]byte, bool) {
	command := exec.Command("git", arguments...)
	command.Dir = root
	output, err := command.Output()
	return output, err == nil
}

func mapsKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}
