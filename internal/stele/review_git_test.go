package stele

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func reviewGitCommand(t *testing.T, root string, arguments ...string) {
	t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = root
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", arguments, err, output)
	}
}

// @verifies scn.reviewservice.a5654c5ec0aa.integration
func TestReviewNamesFilesChangedFromDefaultBranchThroughWorktree(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, "removed.txt", "remove me\n")
	gitCommit(t, root)
	reviewGitCommand(t, root, "branch", "-M", "main")
	reviewGitCommand(t, root, "update-ref", "refs/remotes/origin/main", "refs/heads/main")
	reviewGitCommand(t, root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	reviewGitCommand(t, root, "switch", "-c", "feature")
	writeFixture(t, root, "committed.txt", "committed\n")
	reviewGitCommand(t, root, "add", "committed.txt")
	reviewGitCommand(t, root, "-c", "user.name=Stele", "-c", "user.email=stele@example.com",
		"-c", "commit.gpgsign=false", "commit", "--quiet", "-m", "feature")
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// unstaged\n")
	writeFixture(t, root, "staged.txt", "staged\n")
	reviewGitCommand(t, root, "add", "staged.txt")
	if err := os.Remove(filepath.Join(root, "removed.txt")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "untracked.txt", "untracked\n")

	want := []ReviewChangedFile{
		{Path: "committed.txt", Status: "added"},
		{Path: "removed.txt", Status: "removed"},
		{Path: "src/demo.mts", Status: "modified"},
		{Path: "staged.txt", Status: "added"},
		{Path: "untracked.txt", Status: "added"},
	}
	snapshot := mustChangeReview(t, root, ReviewSelection{})
	if !slices.Equal(snapshot.Implementation.ChangedFiles, want) {
		t.Fatalf("changed files = %#v", snapshot.Implementation.ChangedFiles)
	}
	focused := mustChangeReview(t, root, ReviewSelection{ScenarioID: evidenceScenarioID})
	if !slices.Equal(focused.Implementation.ChangedFiles, want) {
		t.Fatalf("focused changed files = %#v", focused.Implementation.ChangedFiles)
	}
	before := snapshot.Digest
	writeFixture(t, root, "another.txt", "another\n")
	if after := mustChangeReview(t, root, ReviewSelection{}).Digest; after == before {
		t.Fatal("changed-file mutation did not change the snapshot digest")
	}
}

func TestReviewOmitsChangedFilesWithoutResolvableBase(t *testing.T) {
	snapshot := mustChangeReview(t, reviewFixture(t), ReviewSelection{})
	if snapshot.Implementation.ChangedFiles != nil {
		t.Fatalf("changed files without Git base = %#v", snapshot.Implementation.ChangedFiles)
	}
}

func TestReviewChangedFilesOmitsUnavailableGitStates(t *testing.T) {
	original := executeReviewGit
	t.Cleanup(func() { executeReviewGit = original })
	responses := map[string]struct {
		output []byte
		ok     bool
	}{
		"symbolic-ref": {[]byte("refs/remotes/origin/main\n"), true},
		"merge-base":   {nil, false},
	}
	executeReviewGit = func(_ string, arguments ...string) ([]byte, bool) {
		response := responses[arguments[0]]
		return response.output, response.ok
	}
	change := ReviewScope{Kind: "change", ID: "example"}
	if files := reviewChangedFiles(t.TempDir(), change); files != nil {
		t.Fatalf("merge-base failure = %#v", files)
	}
	responses["merge-base"] = struct {
		output []byte
		ok     bool
	}{[]byte("base\n"), true}
	responses["diff"] = struct {
		output []byte
		ok     bool
	}{nil, false}
	if files := reviewChangedFiles(t.TempDir(), change); files != nil {
		t.Fatalf("diff failure = %#v", files)
	}
	responses["diff"] = struct {
		output []byte
		ok     bool
	}{[]byte("A\x00\x00"), true}
	responses["ls-files"] = struct {
		output []byte
		ok     bool
	}{nil, false}
	if files := reviewChangedFiles(t.TempDir(), change); files != nil {
		t.Fatalf("untracked failure = %#v", files)
	}
	responses["ls-files"] = struct {
		output []byte
		ok     bool
	}{[]byte{0}, true}
	if files := reviewChangedFiles(t.TempDir(), change); len(files) != 0 {
		t.Fatalf("empty paths = %#v", files)
	}
}
