package stele

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// hostSourceLimit is the largest source file or diff a workspace host
// serves.
const hostSourceLimit = 1 << 20

// sourceRevisionPattern is a full commit name.
var sourceRevisionPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// hostSourceProblem is why a source or diff request is refused, with the
// status and code of the workspace error.
type hostSourceProblem struct {
	status  int
	code    string
	message string
}

func sourceUnavailable(message string) *hostSourceProblem {
	return &hostSourceProblem{status: http.StatusNotFound, code: "unavailable", message: message}
}

func sourceUnsupported(message string) *hostSourceProblem {
	return &hostSourceProblem{status: http.StatusUnprocessableEntity, code: "unsupported", message: message}
}

// sourceRequestPath is a clean path relative to the project root, or false.
func sourceRequestPath(value string) (string, bool) {
	cleaned := path.Clean(value)
	return cleaned, value != "" && cleaned == value && cleaned != "." && !strings.HasPrefix(cleaned, "/") &&
		cleaned != ".." && !strings.HasPrefix(cleaned, "../") && !strings.ContainsAny(value, "\\\x00")
}

// hostText reports whether content is UTF-8 text without NUL bytes.
func hostText(content []byte) bool {
	return utf8.Valid(content) && !bytes.Contains(content, []byte{0})
}

// source serves the text of a tracked file at a commit, or of the saved
// working tree while it is dirty, with its blob name.
//
// @implements req.workspacehost.0972e8bda666
func (host *reviewHostHandler) source(response http.ResponseWriter, request *http.Request) {
	if !host.allowGet(response, request) {
		return
	}
	query := request.URL.Query()
	revision := query.Get("revision")
	file, valid := sourceRequestPath(query.Get("path"))
	if !valid || (revision != "worktree" && !sourceRevisionPattern.MatchString(revision)) {
		writeWorkspaceError(response, http.StatusBadRequest, "bad_request", "Invalid revision or path.")
		return
	}
	var content []byte
	var blob string
	var problem *hostSourceProblem
	if revision == "worktree" {
		content, blob, problem = worktreeSource(host.config.root, file)
	} else {
		content, blob, problem = revisionSource(host.config.root, revision, file)
	}
	if problem != nil {
		writeWorkspaceError(response, problem.status, problem.code, problem.message)
		return
	}
	response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	response.Header().Set("X-Stele-Blob", blob)
	_, _ = response.Write(content)
}

// revisionSource reads a regular tracked file at a commit through Git.
func revisionSource(root, revision, file string) ([]byte, string, *hostSourceProblem) {
	if kind, ok := reviewGitOutput(root, "cat-file", "-t", revision); !ok || kind != "commit" {
		return nil, "", sourceUnavailable("No such commit in this repository.")
	}
	listing, ok := reviewGitBytes(root, "ls-tree", "-z", revision, "--", file)
	entries := bytes.Split(bytes.TrimSuffix(listing, []byte{0}), []byte{0})
	if !ok || len(listing) == 0 || len(entries) != 1 {
		return nil, "", sourceUnavailable("The path is not tracked at this revision.")
	}
	meta, name, _ := strings.Cut(string(entries[0]), "\t")
	fields := strings.Fields(meta)
	if name != file || len(fields) != 3 || fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") {
		return nil, "", sourceUnavailable("The path is not a regular file at this revision.")
	}
	blob := fields[2]
	size, _ := reviewGitOutput(root, "cat-file", "-s", blob)
	if bytesCount, err := strconv.Atoi(size); err != nil || bytesCount > hostSourceLimit {
		return nil, "", sourceUnsupported("The file is larger than 1 MiB.")
	}
	content, ok := reviewGitBytes(root, "cat-file", "blob", blob)
	if !ok || !hostText(content) {
		return nil, "", sourceUnsupported("The file is not text.")
	}
	return content, blob, nil
}

// worktreeSource reads a tracked or not-ignored file of the saved working
// tree while it is dirty, inside the project and without a symbolic link.
func worktreeSource(root, file string) ([]byte, string, *hostSourceProblem) {
	if _, dirty := gitState(root); !dirty {
		return nil, "", sourceUnavailable("The working tree is clean; request a revision.")
	}
	listed, ok := reviewGitBytes(root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", file)
	if !ok || !bytes.Equal(listed, []byte(file+"\x00")) {
		return nil, "", sourceUnavailable("The path is not a tracked or unignored file.")
	}
	content, problem := regularProjectText(root, file)
	if problem != nil {
		return nil, "", problem
	}
	blob, _ := reviewGitOutput(root, "hash-object", "--no-filters", "--", file) // Git names any readable file.
	return content, blob, nil
}

// workspaceDiff is the diff of one changed file of a change.
type workspaceDiff struct {
	Base     string `json:"base"`
	Revision string `json:"revision"`
	Path     string `json:"path"`
	Status   string `json:"status"`
	Diff     string `json:"diff"`
}

// diff serves the unified diff of a path in a change's changed-file list
// against the merge base that list uses.
//
// @implements req.workspacehost.e5715d9859fa
func (host *reviewHostHandler) diff(response http.ResponseWriter, request *http.Request) {
	if !host.allowGet(response, request) {
		return
	}
	query := request.URL.Query()
	scope := ReviewScope{Kind: "change", ID: query.Get("change")}
	file := query.Get("path")
	if !host.knownScope(scope) {
		writeWorkspaceError(response, http.StatusNotFound, "unavailable", "No such change in this project.")
		return
	}
	changes := reviewChangeSet(host.config.root, scope)
	status, listed := changes.statuses[file]
	if !listed {
		writeWorkspaceError(response, http.StatusNotFound, "unavailable", "The path is not a changed file.")
		return
	}
	revision, _ := gitState(host.config.root)
	result := workspaceDiff{Base: changes.base, Revision: revision, Path: file, Status: status}
	var problem *hostSourceProblem
	result.Diff, problem = changedFileDiff(host.config.root, changes, file)
	if problem != nil {
		writeWorkspaceError(response, problem.status, problem.code, problem.message)
		return
	}
	writeHostJSON(response, result)
}

// changedFileDiff is the unified diff of one of a change's changed files
// against the merge base of its changed-file list.
func changedFileDiff(root string, changes reviewChanges, file string) (string, *hostSourceProblem) {
	if changes.untracked[file] {
		return untrackedDiff(root, file)
	}
	output, ok := reviewGitBytes(root, "diff", "--relative", "--no-color", "--no-ext-diff",
		"--no-textconv", "--no-renames", changes.base, "--", file)
	if !ok || len(output) > hostSourceLimit || !utf8.Valid(output) {
		return "", sourceUnsupported("Git could not diff the path within 1 MiB of text.")
	}
	return string(output), nil
}

// untrackedDiff is the unified diff of an added untracked text file against
// an empty file.
func untrackedDiff(root, file string) (string, *hostSourceProblem) {
	content, problem := regularProjectText(root, file)
	if problem != nil {
		return "", problem
	}
	lines := strings.SplitAfter(string(content), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var diff strings.Builder
	fmt.Fprintf(&diff, "diff --git a/%s b/%s\nnew file\n--- /dev/null\n+++ b/%s\n", file, file, file)
	if len(lines) == 0 {
		return diff.String(), nil
	}
	fmt.Fprintf(&diff, "@@ -0,0 +1,%d @@\n", len(lines))
	for _, line := range lines {
		diff.WriteString("+" + line)
		if !strings.HasSuffix(line, "\n") {
			diff.WriteString("\n\\ No newline at end of file\n")
		}
	}
	return diff.String(), nil
}

// regularProjectText reads a regular file of the project that is no symbolic
// link, holding at most 1 MiB of text.
func regularProjectText(root, file string) ([]byte, *hostSourceProblem) {
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil || !info.Mode().IsRegular() {
		return nil, sourceUnavailable("The path is not a regular file in this project.")
	}
	content, problem, err := readContained(root, file, hostSourceLimit)
	if problem != "" || err != nil || !hostText(content) {
		return nil, sourceUnsupported("The file is larger than 1 MiB or not text.")
	}
	return content, nil
}
