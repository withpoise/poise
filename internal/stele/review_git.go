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
func reviewChangedFiles(root string, scope ReviewScope) []ReviewChangedFile {
	if scope.Kind != "change" {
		return nil
	}
	base := reviewDefaultBranch(root)
	if base == "" {
		return nil
	}
	mergeBase, ok := reviewGitOutput(root, "merge-base", "HEAD", base)
	if !ok || mergeBase == "" {
		return nil
	}
	tracked, ok := reviewGitBytes(root, "diff", "--name-status", "-z", "--no-renames", mergeBase, "--")
	if !ok {
		return nil
	}
	untracked, ok := reviewGitBytes(root, "ls-files", "--others", "--exclude-standard", "-z")
	if !ok {
		return nil
	}
	statuses := map[string]string{}
	fields := bytes.Split(tracked, []byte{0})
	for index := 0; index+1 < len(fields); index += 2 {
		status, path := string(fields[index]), filepath.ToSlash(string(fields[index+1]))
		if path == "" {
			continue
		}
		switch status[0] {
		case 'A':
			statuses[path] = "added"
		case 'D':
			statuses[path] = "removed"
		default:
			statuses[path] = "modified"
		}
	}
	for value := range bytes.SplitSeq(untracked, []byte{0}) {
		if path := filepath.ToSlash(string(value)); path != "" {
			statuses[path] = "added"
		}
	}
	paths := mapsKeys(statuses)
	sort.Strings(paths)
	result := make([]ReviewChangedFile, 0, len(paths))
	for _, path := range paths {
		result = append(result, ReviewChangedFile{Path: path, Status: statuses[path]})
	}
	return result
}

func reviewDefaultBranch(root string) string {
	if reference, ok := reviewGitOutput(root, "symbolic-ref", "--quiet", "refs/remotes/origin/HEAD"); ok {
		return reference
	}
	return ""
}

func reviewGitOutput(root string, arguments ...string) (string, bool) {
	output, ok := reviewGitBytes(root, arguments...)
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
