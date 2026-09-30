package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain clears every GIT_ variable, as main does, so a run from a Git hook
// never reaches the hook's repository.
func TestMain(m *testing.M) {
	unsetGitVariables()
	os.Exit(m.Run())
}

// TestCommittedFixturesAreCurrent regenerates every canonical snapshot twice
// with the real composer and requires the committed bytes both times.
func TestCommittedFixturesAreCurrent(t *testing.T) {
	repository := filepath.Join("..", "..")
	first, err := generate(filepath.Join(repository, filepath.FromSlash(fixtureDirectory)))
	if err != nil {
		t.Fatal(err)
	}
	second, err := generate(filepath.Join(repository, filepath.FromSlash(fixtureDirectory)))
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 4 {
		t.Fatalf("snapshots = %d", len(first))
	}
	for name, content := range first {
		if !bytes.Equal(content, second[name]) {
			t.Fatalf("%s is not byte-stable", name)
		}
	}
	var stderr bytes.Buffer
	if code := run([]string{"--check"}, repository, io.Discard, &stderr); code != 0 {
		t.Fatalf("check = %d: %s", code, stderr.String())
	}
}

// copyCorpora copies both committed fixture corpora into a new repository.
func copyCorpora(t *testing.T) string {
	t.Helper()
	repository := t.TempDir()
	for _, fixtures := range corpora {
		source := filepath.Join("..", "..", filepath.FromSlash(fixtures.directory))
		if err := copyTree(source, filepath.Join(repository, filepath.FromSlash(fixtures.directory))); err != nil {
			t.Fatal(err)
		}
	}
	return repository
}

// @verifies scn.projectsnapshot.faa675e79c62.integration
func TestCommittedProjectFixturesAreCurrent(t *testing.T) {
	directory := filepath.Join("..", "..", filepath.FromSlash(projectFixtureDirectory))
	first, err := generateProject(directory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := generateProject(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 3 {
		t.Fatalf("project snapshots = %d", len(first))
	}
	for name, content := range first {
		committed, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil || !bytes.Equal(content, second[name]) || !bytes.Equal(content, committed) {
			t.Fatalf("%s is not byte-stable and committed: %v", name, err)
		}
	}
	repository := copyCorpora(t)
	edited := filepath.Join(repository, filepath.FromSlash(projectFixtureDirectory), "project-outline.json")
	if err := os.WriteFile(edited, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run([]string{"--check"}, repository, io.Discard, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "fixtures/project-snapshot/v1/project-outline.json is not current") ||
		strings.Contains(stderr.String(), "project.json is not current") {
		t.Fatalf("check = %d: %s", code, stderr.String())
	}
	prepared := filepath.Join(t.TempDir(), "bookshop")
	var stdout bytes.Buffer
	if code := run([]string{"--materialize-project", prepared}, repository, &stdout, io.Discard); code != 0 ||
		!strings.Contains(stdout.String(), "prepared "+prepared) {
		t.Fatalf("materialize project = %d %q", code, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(prepared, "artifacts", "review.json")); err != nil {
		t.Fatalf("the prepared project has no recorded decisions: %v", err)
	}
	if code := run([]string{"--materialize-project", prepared}, t.TempDir(), io.Discard, io.Discard); code != 2 {
		t.Fatalf("materialize project without a fixture = %d", code)
	}
	if _, err := generateProject(t.TempDir()); err == nil {
		t.Fatal("a missing project fixture was generated")
	}
}

func TestCheckReportsAndWriteReplacesAStaleFixture(t *testing.T) {
	repository := copyCorpora(t)
	target := filepath.Join(repository, filepath.FromSlash(fixtureDirectory))
	stale := filepath.Join(target, "plan-change.json")
	if err := os.WriteFile(stale, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run([]string{"--check"}, repository, io.Discard, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "plan-change.json is not current") {
		t.Fatalf("check = %d: %s", code, stderr.String())
	}
	var stdout bytes.Buffer
	if code := run(nil, repository, &stdout, io.Discard); code != 0 ||
		!strings.Contains(stdout.String(), "wrote fixtures/review-snapshot/v1/plan-change.json") {
		t.Fatalf("write = %d: %s", code, stdout.String())
	}
	if code := run([]string{"--check"}, repository, io.Discard, io.Discard); code != 0 {
		t.Fatalf("check after write = %d", code)
	}
	if code := run([]string{"--unknown"}, repository, io.Discard, io.Discard); code != 2 {
		t.Fatalf("unknown flag = %d", code)
	}
	if code := run(nil, t.TempDir(), io.Discard, io.Discard); code != 2 {
		t.Fatalf("missing fixture = %d", code)
	}
	prepared := filepath.Join(t.TempDir(), "project")
	stdout.Reset()
	if code := run([]string{"--materialize", prepared}, repository, &stdout, io.Discard); code != 0 ||
		!strings.Contains(stdout.String(), "prepared") {
		t.Fatalf("materialize = %d %q", code, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(prepared, "artifacts", "test-results.json")); err != nil {
		t.Fatalf("the prepared project has no stored runs: %v", err)
	}
	if code := run([]string{"--materialize", prepared}, t.TempDir(), io.Discard, io.Discard); code != 2 {
		t.Fatalf("materialize without a fixture = %d", code)
	}
}

// TestFixtureCommitNeverWritesToTheInheritedRepository points every Git
// location variable at a sentinel repository, as Git does for the hooks of a
// linked worktree, then commits the fixture project: the commit lands in the
// prepared project, and the sentinel is unchanged.
func TestFixtureCommitNeverWritesToTheInheritedRepository(t *testing.T) {
	sentinel := t.TempDir()
	if err := os.WriteFile(filepath.Join(sentinel, "tracked.txt"), []byte("sentinel\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, arguments := range [][]string{
		{"init", "--quiet"},
		{"add", "."},
		{"-c", "user.name=Sentinel", "-c", "user.email=sentinel@example.com", "commit", "--quiet", "-m", "sentinel"},
	} {
		// Auto-maintenance would run detached after the commit and write to the
		// sentinel while its digest is taken.
		setup := []string{"-C", sentinel, "-c", "maintenance.auto=false", "-c", "gc.auto=0"}
		command := exec.Command("git", append(setup, arguments...)...)
		command.Env = append(withoutGitVariables(os.Environ()),
			"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", arguments, err, output)
		}
	}
	before := treeDigest(t, sentinel)
	gitDirectory := filepath.Join(sentinel, ".git")
	for name, redirect := range map[string]map[string]string{
		"hook": {"GIT_DIR": gitDirectory, "GIT_INDEX_FILE": filepath.Join(gitDirectory, "index")},
		"every location": {
			"GIT_DIR": gitDirectory, "GIT_WORK_TREE": sentinel, "GIT_COMMON_DIR": gitDirectory,
			"GIT_INDEX_FILE":       filepath.Join(gitDirectory, "index"),
			"GIT_OBJECT_DIRECTORY": filepath.Join(gitDirectory, "objects"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			for variable, value := range redirect {
				t.Setenv(variable, value)
			}
			prepared, revision := commitFixtureProject(t)
			if after := treeDigest(t, sentinel); after != before {
				t.Fatal("committing the fixture project changed the sentinel repository the environment named")
			}
			head, err := os.ReadFile(filepath.Join(prepared, ".git", "refs", "heads", "fixture-change"))
			if err != nil || strings.TrimSpace(string(head)) != revision {
				t.Fatalf("the prepared project does not hold the fixture commit %s: %q %v", revision, head, err)
			}
		})
	}
}

// commitFixtureProject copies the fixture project into a new directory,
// commits it there, and returns the directory and the commit.
func commitFixtureProject(t *testing.T) (string, string) {
	t.Helper()
	directory := filepath.Join("..", "..", filepath.FromSlash(fixtureDirectory))
	content, err := os.ReadFile(filepath.Join(directory, "fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture script
	if err := json.Unmarshal(content, &fixture); err != nil {
		t.Fatal(err)
	}
	prepared := t.TempDir()
	if err := copyTree(filepath.Join(directory, filepath.FromSlash(fixture.Project)), prepared); err != nil {
		t.Fatal(err)
	}
	revision, err := commit(prepared, fixture.Commit)
	if err != nil {
		t.Fatal(err)
	}
	return prepared, revision
}

// treeDigest hashes the path, mode, and content of every file under root.
func treeDigest(t *testing.T, root string) string {
	t.Helper()
	hash := sha256.New()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, path)
		hash.Write([]byte(relative + "\x00" + info.Mode().String() + "\x00"))
		if entry.Type().IsRegular() {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			hash.Write(content)
		}
		hash.Write([]byte{0})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(hash.Sum(nil))
}
