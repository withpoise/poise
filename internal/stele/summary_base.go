package stele

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
)

// summaryBase is what --summary-base found out before the run: the files
// that differ from the merge base of the reference and HEAD, or why Git
// could not compare them.
type summaryBase struct {
	ref       string
	mergeBase string
	// reason is set when Git could not compare; the summary then shows
	// every change.
	reason  string
	changed map[string]bool
}

// resolveSummaryBase lists the files changed since the merge base of ref
// and HEAD: tracked files that differ in the working tree and untracked files
// Git does not ignore, relative to the project root. It runs before the
// command, so the files the run writes never count.
//
// @implements req.prsummary.d4a766d3c4fc
func resolveSummaryBase(root, ref string) *summaryBase {
	base := &summaryBase{ref: ref}
	base.mergeBase, base.changed, base.reason = changedSince(root, ref)
	return base
}

// changedSince returns the merge base and the changed files, or a fixed
// reason that never repeats Git's own output.
func changedSince(root, ref string) (string, map[string]bool, string) {
	if inside, ok := reviewGitOutput(root, "rev-parse", "--is-inside-work-tree"); !ok || inside != "true" {
		return "", nil, "the project is not in a Git work tree"
	}
	head, ok := reviewGitOutput(root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if !ok {
		return "", nil, "HEAD has no commit"
	}
	commit := ""
	if !strings.HasPrefix(ref, "-") {
		commit, ok = reviewGitOutput(root, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	}
	if commit == "" || !ok {
		return "", nil, "it names no commit in this clone"
	}
	mergeBase, ok := reviewGitOutput(root, "merge-base", commit, head)
	if !ok {
		return "", nil, "it has no merge base with HEAD in this clone; fetch the full history"
	}
	tracked, trackedOK := reviewGitBytes(root, "diff", "--name-only", "-z", "--no-renames", "--relative",
		mergeBase, "--")
	untracked, untrackedOK := reviewGitBytes(root, "ls-files", "--others", "--exclude-standard", "-z")
	if !trackedOK || !untrackedOK {
		return "", nil, "Git could not list the changed files"
	}
	changed := make(map[string]bool)
	for path := range bytes.SplitSeq(append(append(tracked, 0), untracked...), []byte{0}) {
		if len(path) > 0 {
			changed[string(path)] = true
		}
	}
	return mergeBase, changed, ""
}

// compared reports whether Git could compare with the base.
func (base *summaryBase) compared() bool {
	return base != nil && base.reason == ""
}

// warn tells standard error why the summary shows every change.
func (base *summaryBase) warn(stderr io.Writer) {
	if base != nil && base.reason != "" {
		_, _ = fmt.Fprintf(stderr,
			"stele: warning: cannot compare with %s: %s; the pull request summary shows every change\n",
			base.ref, base.reason)
	}
}

// notice is the line that precedes a summary whose base could not be
// compared.
func (base *summaryBase) notice() string {
	return "> Stele could not determine the changes of this pull request from " + summaryCode(base.ref) + ": " +
		summaryText(base.reason) + ". Every change is shown.\n\n"
}

// classify marks a change scope as changed by the pull request when a changed
// file lies in its directory, and counts the changed files holding its
// anchors.
func (base *summaryBase) classify(scope *summaryScope) {
	prefix := scope.directory + "/"
	for path := range base.changed {
		if scope.directory != "" && strings.HasPrefix(path, prefix) {
			scope.changed = true
			break
		}
	}
	for _, path := range scope.anchored {
		scope.touched += boolCount(base.changed[path])
	}
}

// changeDirectory is a change's directory relative to the project root.
func changeDirectory(root string, scope verificationScope) string {
	plans := scope.spec().PlanPaths(root, scope)
	relative, _ := filepath.Rel(root, filepath.Dir(plans[0]))
	return filepath.ToSlash(relative)
}

// anchoredFiles lists the files of a report's resolved code and test anchors.
func anchoredFiles(report Report) []string {
	files := make([]string, 0)
	add := func(links []Link) {
		for _, link := range links {
			if link.State == "resolved" && link.Path != "" && !slices.Contains(files, link.Path) {
				files = append(files, link.Path)
			}
		}
	}
	for _, requirement := range report.Requirements {
		add(requirement.CodeLinks)
		for _, scenario := range requirement.Scenarios {
			add(scenario.TestLinks)
		}
	}
	slices.Sort(files)
	return files
}
