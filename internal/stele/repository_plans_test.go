package stele

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// countingCommitFiles counts the file reads of one revision.
type countingCommitFiles struct {
	repoFiles
	revision string
	reads    *revisionReads
}

func (files countingCommitFiles) readFile(path string) ([]byte, error) {
	files.reads.add(files.revision)
	return files.repoFiles.readFile(path)
}

// revisionReads records which revisions a listing opened and read.
type revisionReads struct {
	mutex  sync.Mutex
	opened []string
	read   map[string]int
}

func (reads *revisionReads) add(revision string) {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	reads.read[revision]++
}

func (reads *revisionReads) take() ([]string, map[string]int) {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	opened, read := reads.opened, reads.read
	reads.opened, reads.read = nil, map[string]int{}
	slices.Sort(opened)
	return opened, read
}

// countCommitReads replaces the commit reader with a counting stand-in.
func countCommitReads(t *testing.T) *revisionReads {
	t.Helper()
	reads := &revisionReads{read: map[string]int{}}
	original := openCommitFiles
	t.Cleanup(func() { openCommitFiles = original })
	openCommitFiles = func(gitDirectory, root, prefix, revision string) (repoFiles, error) {
		reads.mutex.Lock()
		reads.opened = append(reads.opened, revision)
		reads.mutex.Unlock()
		files, err := original(gitDirectory, root, prefix, revision)
		return countingCommitFiles{repoFiles: files, revision: revision, reads: reads}, err
	}
	return reads
}

// @verifies scn.repositoryplans.ac76a087876c.unit
func TestUnchangedHeadsAreNotReadAgain(t *testing.T) {
	fixture := newPlanFixture(t)
	main := fixture.git(fixture.root, "rev-parse", "HEAD")
	other := fixture.branchWithChange("other", "beta")
	reads := countCommitReads(t)
	service := newPlanCatalogService()

	fixture.list(service)
	if opened, read := reads.take(); !slices.Equal(opened, sortedStrings(main, other)) || read[main] == 0 ||
		read[other] == 0 {
		t.Fatalf("first listing opened %v and read %v", opened, read)
	}
	fixture.list(service)
	if opened, read := reads.take(); len(opened) != 0 || len(read) != 0 {
		t.Fatalf("second listing opened %v and read %v", opened, read)
	}
	tree := fixture.git(fixture.root, "rev-parse", other+"^{tree}")
	moved := fixture.git(fixture.root, "commit-tree", tree, "-p", other, "-m", "later")
	fixture.git(fixture.root, "update-ref", "refs/heads/other", moved)
	fixture.list(service)
	if opened, read := reads.take(); !slices.Equal(opened, []string{moved}) || len(read) != 1 || read[moved] == 0 {
		t.Fatalf("third listing opened %v and read %v", opened, read)
	}
}

func sortedStrings(values ...string) []string {
	slices.Sort(values)
	return values
}

// @verifies scn.repositoryplans.c3af32de5082.unit
func TestPullRequestDiscoveryLeavesSnapshotsUnchanged(t *testing.T) {
	fixture := newPlanFixture(t)
	fixture.addRemote()
	compose := func() (string, string, string, string) {
		project, err := ComposeProjectSnapshot(fixture.root, ProjectRequest{})
		if err != nil {
			t.Fatal(err)
		}
		projectJSON, err := CanonicalProjectJSON(project)
		if err != nil {
			t.Fatal(err)
		}
		review, err := ComposeReviewSnapshot(fixture.root, ReviewRequest{
			Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "alpha"},
		})
		if err != nil {
			t.Fatal(err)
		}
		reviewJSON, _ := json.Marshal(review)
		return string(projectJSON), project.Digest, string(reviewJSON), review.Digest
	}
	original := lookGitHubCLI
	t.Cleanup(func() { lookGitHubCLI = original })
	lookGitHubCLI = func(string) (string, error) { return "", exec.ErrNotFound }
	without := fixture.list(newPlanCatalogService())
	projectBefore, projectDigest, reviewBefore, reviewDigest := compose()

	lookGitHubCLI = original
	standInGitHub(t, pullsJSON(t, pullJSON(9, "feature", fixture.git(fixture.root, "rev-parse", "HEAD"), false,
		"alpha")), "")
	with := fixture.list(newPlanCatalogService())
	projectAfter, projectDigestAfter, reviewAfter, reviewDigestAfter := compose()
	switch {
	case without.Sources.PullRequests.State != planSourceUnavailable ||
		with.Sources.PullRequests.State != planSourceAvailable:
		t.Fatalf("discovery = %#v and %#v", without.Sources.PullRequests, with.Sources.PullRequests)
	case projectAfter != projectBefore || projectDigestAfter != projectDigest:
		t.Fatal("pull request discovery changed the project snapshot")
	case reviewAfter != reviewBefore || reviewDigestAfter != reviewDigest:
		t.Fatal("pull request discovery changed the review snapshot")
	}
	if planItem(t, with, planSourcePullRequest, "feature", "alpha").Inspection != planInspected {
		t.Fatal("a present pull request head was not inspected")
	}
}

func TestCommitFilesReadOnlyTheCommit(t *testing.T) {
	fixture := newPlanFixture(t)
	fixture.write(fixture.root, map[string]string{"node_modules/skip.json": "{}", "openspec/link": ""})
	head := fixture.commit(fixture.root, "more")
	if err := exec.Command("ln", "-sf", "/etc/hosts", filepath.Join(fixture.root, "linked")).Run(); err != nil {
		t.Fatal(err)
	}
	fixture.commit(fixture.root, "link")
	files, err := newCommitFiles(fixture.root, fixture.root, "", head)
	if err != nil {
		t.Fatal(err)
	}
	names, folders := files.children(fixture.root)
	if !slices.Equal(names, []string{}) || !slices.Equal(folders, []string{"node_modules", "openspec"}) {
		t.Fatalf("children = %v %v", names, folders)
	}
	if names, folders := files.children(filepath.Dir(fixture.root)); len(names)+len(folders) != 0 {
		t.Fatal("a directory outside the root has children")
	}
	walked := files.walk(fixture.root, func(string) bool { return true })
	if slices.Contains(walked, filepath.Join(fixture.root, "node_modules", "skip.json")) || len(walked) != 5 {
		t.Fatalf("walk = %v", walked)
	}
	if len(files.walk(filepath.Dir(fixture.root), func(string) bool { return true })) != 0 {
		t.Fatal("a walk outside the root found files")
	}
	if _, err := files.readFile(filepath.Join(fixture.root, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing = %v", err)
	}
	if files.isFile(filepath.Join(fixture.root, "openspec")) || !files.isFile(filepath.Join(fixture.root,
		"openspec", "link")) {
		t.Fatal("isFile")
	}
	nested, err := newCommitFiles(fixture.root, filepath.Join(fixture.root, "openspec"), "openspec/", head)
	if err != nil {
		t.Fatal(err)
	}
	if _, folders := nested.children(filepath.Join(fixture.root, "openspec")); !slices.Equal(folders,
		[]string{"changes"}) {
		t.Fatalf("nested children = %v", folders)
	}
	if _, err := newCommitFiles(fixture.root, fixture.root, "", strings.Repeat("0", 40)); err == nil {
		t.Fatal("an unknown revision was listed")
	}
}
