package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jensvansteen/stele/internal/stele"
)

// TestMain clears every GIT_ variable, as main does, and lets the test binary
// act as the fixture runner or UI adapter when Stele starts it as one.
func TestMain(m *testing.M) {
	unsetGitVariables()
	switch os.Getenv(roleVariable) {
	case "runner":
		os.Exit(runnerRole(os.Args[1:]))
	case "ui-adapter":
		os.Exit(uiAdapterRole(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// TestCommittedFixturesAreCurrent regenerates every recorded file with the
// real CLI and requires the committed bytes.
//
// @verifies scn.adaptercontracts.8fd6f41751e4.unit
func TestCommittedFixturesAreCurrent(t *testing.T) {
	var stderr bytes.Buffer
	if code := run([]string{"--check"}, filepath.Join("..", ".."), io.Discard, &stderr); code != 0 {
		t.Fatalf("check = %d: %s", code, stderr.String())
	}
}

// @verifies scn.adaptercontracts.c7af0ba2faef.unit
func TestCheckReportsAndWriteReplacesAStaleFixture(t *testing.T) {
	repository := t.TempDir()
	for _, directory := range []string{runnerDirectory, uiDirectory} {
		if err := copyTree(filepath.Join("..", "..", filepath.FromSlash(directory)),
			filepath.Join(repository, filepath.FromSlash(directory))); err != nil {
			t.Fatal(err)
		}
	}
	stale := filepath.Join(repository, filepath.FromSlash(runnerDirectory), "outcomes.json")
	if err := os.WriteFile(stale, []byte("[]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run([]string{"--check"}, repository, io.Discard, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "outcomes.json is not current") {
		t.Fatalf("check = %d: %s", code, stderr.String())
	}
	var stdout bytes.Buffer
	if code := run(nil, repository, &stdout, io.Discard); code != 0 ||
		!strings.Contains(stdout.String(), "wrote fixtures/test-runner/v1/outcomes.json") {
		t.Fatalf("write = %d: %s", code, stdout.String())
	}
	if code := run([]string{"--check"}, repository, io.Discard, io.Discard); code != 0 {
		t.Fatalf("check after write = %d", code)
	}
	if code := run([]string{"--unknown"}, repository, io.Discard, io.Discard); code != 2 {
		t.Fatalf("unknown flag = %d", code)
	}
	if code := run(nil, t.TempDir(), io.Discard, io.Discard); code != 2 {
		t.Fatalf("missing fixtures = %d", code)
	}
}

// TestRunnerFixtureRecordsTheInvocationAndOutcomes checks what the runner
// fixture recorded against what the contract promises.
//
// @verifies scn.adaptercontracts.ee9e3872f10a.unit
func TestRunnerFixtureRecordsTheInvocationAndOutcomes(t *testing.T) {
	directory := filepath.Join("..", "..", filepath.FromSlash(runnerDirectory))
	var invocation runnerInvocation
	if err := readJSON(filepath.Join(directory, "invocation.json"), &invocation); err != nil {
		t.Fatal(err)
	}
	if len(invocation.Arguments) != 4 || invocation.Arguments[0] != `^(?:{root}/e2e/journeys/checkout\.spec\.ts)$` ||
		invocation.Arguments[1] != "--grep" || invocation.Arguments[3] != "--reporter=json" ||
		invocation.Directory != "{root}/e2e" ||
		!strings.HasPrefix(invocation.Environment["PLAYWRIGHT_JSON_OUTPUT_FILE"], "{reportDir}/") ||
		invocation.Environment["STELE_TEST_FILE"] != "e2e/journeys/checkout.spec.ts" {
		t.Fatalf("invocation = %#v", invocation)
	}
	var outcomes []runnerOutcome
	if err := readJSON(filepath.Join(directory, "outcomes.json"), &outcomes); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, outcome := range outcomes {
		got[outcome.Selector] = outcome.Outcome + ":" + outcome.Reason + ":" + strconv.Itoa(len(outcome.Attachments))
	}
	want := map[string]string{
		"pays": "passed::2", "declines": "failed:test-process-failed:2", "refunds": "failed:test-skipped:0",
		"hidden": "failed:test-not-executed:0", "Wallet": "passed::0",
	}
	if !maps.Equal(got, want) {
		t.Fatalf("outcomes = %v, want %v", got, want)
	}
}

// TestUIFixtureRecordsTheRequestsAndOutcomes checks what the UI fixture
// recorded against what the contract promises.
//
// @verifies scn.adaptercontracts.17575e75d615.unit
func TestUIFixtureRecordsTheRequestsAndOutcomes(t *testing.T) {
	directory := filepath.Join("..", "..", filepath.FromSlash(uiDirectory))
	var discovered []map[string]string
	if err := readJSON(filepath.Join(directory, "discover-outcomes.json"), &discovered); err != nil ||
		len(discovered) != 1 || discovered[0]["state"] != "current" {
		t.Fatalf("discover outcomes = %v %v", discovered, err)
	}
	var request stele.UiAdapterRequestV1
	if err := readJSON(filepath.Join(directory, "capture-request.json"), &request); err != nil ||
		request.SchemaVersion != 1 || request.Operation != "capture" || len(request.Captures) != 5 {
		t.Fatalf("capture request = %#v %v", request, err)
	}
	for _, item := range request.Captures {
		if !strings.HasPrefix(item.InventoryDigest, "sha256:") || !strings.HasPrefix(item.InputDigest, "sha256:") {
			t.Fatalf("capture without digests: %#v", item)
		}
	}
	var captured []map[string]string
	if err := readJSON(filepath.Join(directory, "capture-outcomes.json"), &captured); err != nil {
		t.Fatal(err)
	}
	states := map[string]int{}
	for _, outcome := range captured {
		states[outcome["state"]]++
		if outcome["state"] == "failed" && !strings.Contains(outcome["reason"], "UI_RESULT_MISMATCHED") {
			t.Fatalf("the failed capture is not the mismatch: %v", outcome)
		}
	}
	if states["passed"] != 4 || states["failed"] != 1 {
		t.Fatalf("capture outcomes = %v", captured)
	}
}

func TestRolesRefuseWhatStelePassesWrongly(t *testing.T) {
	if code := uiAdapterRole([]string{"--request"}); code != 2 {
		t.Fatalf("ui adapter without a request path = %d", code)
	}
	t.Setenv("STELE_UI_REQUEST", filepath.Join(t.TempDir(), "missing.json"))
	if code := uiAdapterRole([]string{"--request", os.Getenv("STELE_UI_REQUEST")}); code != 2 {
		t.Fatalf("ui adapter with a missing request = %d", code)
	}
	t.Setenv(fixtureVariable, t.TempDir())
	if code := runnerRole(nil); code != 2 {
		t.Fatalf("runner without a report = %d", code)
	}
}

// TestFixtureCommitNeverWritesToTheInheritedRepository points every Git
// location variable at a sentinel repository, as Git does for the hooks of a
// linked worktree, then prepares a fixture project: the commit lands in the
// prepared project, and the sentinel is unchanged.
//
// @verifies scn.adaptercontracts.a36d1e99404c.unit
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
		command.Env = append(withoutGitVariables(os.Environ()), "GIT_CONFIG_NOSYSTEM=1",
			"GIT_CONFIG_GLOBAL="+os.DevNull)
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
			root, cleanup, err := prepare(filepath.Join("..", ".."), uiDirectory, "ui-adapter")
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			if after := treeDigest(t, sentinel); after != before {
				t.Fatal("preparing the fixture project changed the sentinel repository the environment named")
			}
			if _, err := os.Stat(filepath.Join(root, ".git", "refs", "heads", "main")); err != nil {
				t.Fatalf("the prepared project holds no commit: %v", err)
			}
		})
	}
}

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
