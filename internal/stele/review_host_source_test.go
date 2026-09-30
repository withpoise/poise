package stele

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sourceFixture is a committed project whose notes changed in a second
// commit, and returns the root and both revisions.
func sourceFixture(t *testing.T) (string, string, string) {
	t.Helper()
	root := reviewFixture(t)
	writeFixture(t, root, "notes/readme.txt", "first\n")
	writeFixture(t, root, "notes/tool.sh", "#!/bin/sh\necho tool\n")
	if err := os.Chmod(filepath.Join(root, "notes/tool.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	first := gitCommit(t, root)
	writeFixture(t, root, "notes/readme.txt", "second\n")
	writeFixture(t, root, "notes/later.txt", "later\n")
	second := gitCommit(t, root)
	return root, first, second
}

// hostSource requests a source file and returns its status, body, and blob.
func hostSource(t *testing.T, page, revision, file string) (int, string, string) {
	t.Helper()
	response, body := hostMediaRequest(t, page, "api/source?revision="+revision+"&path="+file, "")
	return response.StatusCode, string(body), response.Header.Get("X-Stele-Blob")
}

// @verifies scn.workspacehost.0fa839620063.integration
func TestWorkspaceHostServesATrackedFileAtACommit(t *testing.T) {
	root, first, second := sourceFixture(t)
	_, page := diskWorkspaceHost(t, root)
	for _, want := range []struct{ revision, file, content string }{
		{first, "notes/readme.txt", "first\n"},
		{second, "notes/readme.txt", "second\n"},
		{first, "notes/tool.sh", "#!/bin/sh\necho tool\n"},
	} {
		status, body, blob := hostSource(t, page, want.revision, want.file)
		name := strings.TrimSpace(fixtureGit(t, root, "rev-parse", want.revision+":"+want.file))
		if status != http.StatusOK || body != want.content || blob != name {
			t.Fatalf("%s at %s: %d %q blob %q, want %q", want.file, want.revision, status, body, blob, name)
		}
	}
	writeFixture(t, root, "notes/readme.txt", "dirty\n")
	writeFixture(t, root, "notes/new.txt", "new\n")
	for file, content := range map[string]string{"notes/readme.txt": "dirty\n", "notes/new.txt": "new\n"} {
		status, body, blob := hostSource(t, page, "worktree", file)
		name := strings.TrimSpace(fixtureGit(t, root, "hash-object", "--", file))
		if status != http.StatusOK || body != content || blob != name {
			t.Fatalf("worktree %s: %d %q blob %q, want %q", file, status, body, blob, name)
		}
	}
}

// @verifies scn.workspacehost.5c71cd0b6e8d.integration
func TestWorkspaceHostRefusesUnsafeOrUnsupportedSourceRequests(t *testing.T) {
	root, first, _ := sourceFixture(t)
	_, page := diskWorkspaceHost(t, root)
	if status, body, _ := hostSource(t, page, "worktree", "notes/readme.txt"); status != http.StatusNotFound ||
		workspaceErrorCode(t, []byte(body)) != "unavailable" {
		t.Fatalf("worktree while clean: %d %s", status, body)
	}
	writeFixture(t, root, "binary.dat", "a\x00b")
	writeFixture(t, root, "large.txt", strings.Repeat("x", hostSourceLimit+1))
	if err := os.Symlink("notes/readme.txt", filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	blob := strings.TrimSpace(fixtureGit(t, root, "rev-parse", first+":notes/readme.txt"))
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "update-index", "--add", "--cacheinfo", "160000,"+first+",vendored")
	fixtureGit(t, root, "commit", "--quiet", "--message", "more")
	head := strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD"))
	for _, request := range []struct {
		revision, file string
		status         int
		code           string
	}{
		{head, "../outside.txt", http.StatusBadRequest, "bad_request"},
		{head, "/etc/hosts", http.StatusBadRequest, "bad_request"},
		{head, "notes/./readme.txt", http.StatusBadRequest, "bad_request"},
		{head, "", http.StatusBadRequest, "bad_request"},
		{first[:12], "notes/readme.txt", http.StatusBadRequest, "bad_request"},
		{"HEAD", "notes/readme.txt", http.StatusBadRequest, "bad_request"},
		{strings.Repeat("0", 40), "notes/readme.txt", http.StatusNotFound, "unavailable"},
		{blob, "notes/readme.txt", http.StatusNotFound, "unavailable"},
		{first, "notes/later.txt", http.StatusNotFound, "unavailable"},
		{head, "notes", http.StatusNotFound, "unavailable"},
		{head, "notes/*", http.StatusNotFound, "unavailable"},
		{head, "link.txt", http.StatusNotFound, "unavailable"},
		{head, "vendored", http.StatusNotFound, "unavailable"},
		{head, "binary.dat", http.StatusUnprocessableEntity, "unsupported"},
		{head, "large.txt", http.StatusUnprocessableEntity, "unsupported"},
	} {
		status, body, blob := hostSource(t, page, request.revision, request.file)
		if status != request.status || workspaceErrorCode(t, []byte(body)) != request.code || blob != "" {
			t.Fatalf("%s at %s: %d %s", request.file, request.revision, status, body)
		}
	}
	writeFixture(t, root, ".gitignore", "ignored.txt\n")
	writeFixture(t, root, "ignored.txt", "ignored\n")
	writeFixture(t, root, "worktree-binary.dat", "a\x00b")
	if err := os.Symlink("notes/tool.sh", filepath.Join(root, "worktree-link.txt")); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]int{
		"ignored.txt": http.StatusNotFound, "missing.txt": http.StatusNotFound,
		"worktree-link.txt": http.StatusNotFound, "worktree-binary.dat": http.StatusUnprocessableEntity,
	} {
		if status, body, _ := hostSource(t, page, "worktree", file); status != want {
			t.Fatalf("worktree %s: %d %s", file, status, body)
		}
	}
	if status, _ := hostPost(t, page, "api/source", map[string]any{}); status != http.StatusMethodNotAllowed {
		t.Fatalf("POST source: %d", status)
	}
}

// diffFixture is a change on a feature branch with a modified, an added
// untracked, and an empty untracked file, and returns the root and the base.
func diffFixture(t *testing.T) (string, string) {
	t.Helper()
	root := reviewFixture(t)
	writeFixture(t, root, "notes/big.txt", "small\n")
	gitCommit(t, root)
	fixtureGit(t, root, "branch", "-M", "main")
	fixtureGit(t, root, "update-ref", "refs/remotes/origin/main", "refs/heads/main")
	fixtureGit(t, root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	base := strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD"))
	fixtureGit(t, root, "switch", "--quiet", "-c", "feature")
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// changed\n")
	writeFixture(t, root, "added.txt", "one\ntwo")
	writeFixture(t, root, "empty.txt", "")
	return root, base
}

// hostDiff requests a changed file's diff.
func hostDiff(t *testing.T, page, change, file string) (int, workspaceDiff, []byte) {
	t.Helper()
	status, body := hostGet(t, page, "api/diff?change="+change+"&path="+file)
	var diff workspaceDiff
	if status == http.StatusOK {
		if err := json.Unmarshal(body, &diff); err != nil {
			t.Fatal(err)
		}
	}
	return status, diff, body
}

// @verifies scn.workspacehost.608cd4cdcfdc.integration
func TestWorkspaceHostDiffsAModifiedAndAnAddedFile(t *testing.T) {
	root, base := diffFixture(t)
	_, page := diskWorkspaceHost(t, root)
	head := strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD"))
	for file, want := range map[string]struct{ status, contains string }{
		"src/demo.mts": {"modified", "+// changed\n"},
		"added.txt": {
			"added", "--- /dev/null\n+++ b/added.txt\n@@ -0,0 +1,2 @@\n+one\n+two\n\\ No newline at end of file\n",
		},
		"empty.txt": {"added", "+++ b/empty.txt\n"},
	} {
		status, diff, body := hostDiff(t, page, "example", file)
		if status != http.StatusOK || diff.Base != base || diff.Revision != head || diff.Path != file ||
			diff.Status != want.status || !strings.Contains(diff.Diff, want.contains) {
			t.Fatalf("%s: %d %s", file, status, body)
		}
	}
	if _, diff, _ := hostDiff(t, page, "example", "empty.txt"); strings.Contains(diff.Diff, "@@") {
		t.Fatalf("empty file diff = %q", diff.Diff)
	}
}

// @verifies scn.workspacehost.336fda5cbe14.integration
func TestWorkspaceHostRefusesADiffOfAnUnchangedPath(t *testing.T) {
	root, _ := diffFixture(t)
	writeFixture(t, root, "binary.dat", "a\x00b")
	writeFixture(t, root, "notes/big.txt", strings.Repeat("line\n", hostSourceLimit/4))
	if err := os.Symlink("added.txt", filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	_, page := diskWorkspaceHost(t, root)
	for _, request := range []struct {
		change, file string
		status       int
		code         string
	}{
		{"example", "notes/unchanged.txt", http.StatusNotFound, "unavailable"},
		{"example", "src/../src/demo.mts", http.StatusNotFound, "unavailable"},
		{"missing", "src/demo.mts", http.StatusNotFound, "unavailable"},
		{"example", "link.txt", http.StatusNotFound, "unavailable"},
		{"example", "binary.dat", http.StatusUnprocessableEntity, "unsupported"},
		{"example", "notes/big.txt", http.StatusUnprocessableEntity, "unsupported"},
	} {
		status, _, body := hostDiff(t, page, request.change, request.file)
		if status != request.status || workspaceErrorCode(t, body) != request.code {
			t.Fatalf("%s %s: %d %s", request.change, request.file, status, body)
		}
	}
	if status, _ := hostPost(t, page, "api/diff", map[string]any{}); status != http.StatusMethodNotAllowed {
		t.Fatalf("POST diff: %d", status)
	}
}
