package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// fixtureRepositoryTests are tests that create, commit to, and rename the
// branches of fixture Git repositories, and read them through Stele.
var fixtureRepositoryTests = []string{
	"TestReviewNamesFilesChangedFromDefaultBranchThroughWorktree",
	"TestReviewCarriesOnlyRepositoryProvenance",
	"TestReviewComparesSourcesSeparatelyFromExecution",
	"TestUIWarnsAboutCommittedGeneratedMedia",
	"TestSummaryLeadsWithTheChangeThePullRequestChanges",
	"TestSummarySaysThePullRequestChangesNoActiveChange",
	"TestSummaryCollapsesAnUnchangedChangeToOneLine",
	"TestSummaryFallsBackWhenTheBaseCannotBeCompared",
	"TestSummaryIgnoresFilesTheRunWrites",
	"TestSummaryBaseReasons",
	"TestSummaryBaseListsChangedFilesFromTheProjectRoot",
}

// redirectingGitEnvironments are the Git variables that point Git at the
// sentinel repository at gitDirectory with work tree root: the ones Git
// exports to a commit hook, and every location variable Git reads.
func redirectingGitEnvironments(root, gitDirectory string) map[string][]string {
	return map[string][]string{
		"hook": {"GIT_DIR=" + gitDirectory, "GIT_INDEX_FILE=" + filepath.Join(gitDirectory, "index")},
		"every location": {
			"GIT_DIR=" + gitDirectory, "GIT_WORK_TREE=" + root, "GIT_COMMON_DIR=" + gitDirectory,
			"GIT_INDEX_FILE=" + filepath.Join(gitDirectory, "index"),
			"GIT_OBJECT_DIRECTORY=" + filepath.Join(gitDirectory, "objects"),
			"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + filepath.Join(gitDirectory, "objects"),
			"GIT_NAMESPACE=sentinel", "GIT_CEILING_DIRECTORIES=" + filepath.Dir(root),
		},
	}
}

// TestFixtureGitNeverReachesTheInheritedRepository reruns the tests that
// create fixture repositories in a child process whose environment points
// Git at a sentinel repository, as Git does for the hooks of a linked
// worktree, and requires every file of the sentinel to be unchanged.
func TestFixtureGitNeverReachesTheInheritedRepository(t *testing.T) {
	sentinel := t.TempDir()
	writeFixture(t, sentinel, "tracked.txt", "sentinel\n")
	fixtureGit(t, sentinel, "init", "--quiet")
	// The setup commit can start detached maintenance, whose transient lock
	// changes the sentinel independently of the fixture tests. Keep maintenance
	// off here so every later file or mode change still fails the comparison.
	fixtureGit(t, sentinel, "config", "maintenance.auto", "false")
	fixtureGit(t, sentinel, "add", ".")
	fixtureGit(t, sentinel, "commit", "--quiet", "--message", "sentinel")
	before := treeDigest(t, sentinel)

	for name, redirect := range redirectingGitEnvironments(sentinel, filepath.Join(sentinel, ".git")) {
		command := exec.Command(os.Args[0], "-test.run=^("+strings.Join(fixtureRepositoryTests, "|")+")$",
			"-test.count=1", "-test.v")
		command.Env = append(withoutGitVariables(os.Environ()), redirect...)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture tests failed under the %s environment: %v\n%s", name, err, output)
		}
		for _, test := range fixtureRepositoryTests {
			if !strings.Contains(string(output), "--- PASS: "+test+" ") {
				t.Fatalf("%s did not pass under the %s environment:\n%s", test, name, output)
			}
		}
		if after := treeDigest(t, sentinel); !reflect.DeepEqual(after, before) {
			var changed []string
			for path, digest := range before {
				if after[path] != digest {
					changed = append(changed, path)
				}
			}
			for path := range after {
				if _, exists := before[path]; !exists {
					changed = append(changed, path)
				}
			}
			slices.Sort(changed)
			t.Logf("changed sentinel paths: %v", changed)
			t.Fatalf("fixture tests changed the sentinel repository the %s environment named:\n%s", name, output)
		}
	}
}

// treeDigest hashes the path, mode, and content of every file under root.
func treeDigest(t *testing.T, root string) map[string]string {
	t.Helper()
	digests := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		hash := sha256.New()
		relative, _ := filepath.Rel(root, path)
		hash.Write([]byte(relative + "\x00" + info.Mode().String() + "\x00"))
		if entry.Type().IsRegular() {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			hash.Write(content)
		}
		digests[relative] = hex.EncodeToString(hash.Sum(nil))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return digests
}
