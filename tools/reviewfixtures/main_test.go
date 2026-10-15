package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
// with the real composer and requires the committed bytes both times. Their
// evidence has no attachments, so presenting attachments changes none.
//
// @verifies scn.reviewservice.9d9b2be674c8.unit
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
	if len(first) != 12 {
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
	for _, fixtures := range fixtureCorpora {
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
	first, err := generateProjectSnapshots(directory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := generateProjectSnapshots(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 4 {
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
	if code := run([]string{"--materialize", prepared, "--project", "bookshop"}, repository, &stdout,
		io.Discard); code != 0 ||
		!strings.Contains(stdout.String(), "prepared "+prepared) {
		t.Fatalf("materialize project = %d %q", code, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(prepared, "artifacts", "review.json")); err != nil {
		t.Fatalf("the prepared project has no recorded decisions: %v", err)
	}
	if code := run([]string{"--materialize", t.TempDir(), "--project", "bookshop"}, t.TempDir(), io.Discard,
		io.Discard); code != 2 {
		t.Fatalf("materialize project without a fixture = %d", code)
	}
	if _, err := generateProjectSnapshots(t.TempDir()); err == nil {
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
	named := filepath.Join(t.TempDir(), "project")
	if code := run([]string{"--materialize", named, "--project", "checkout-ui"}, repository, io.Discard,
		io.Discard); code != 0 {
		t.Fatalf("materialize checkout-ui = %d", code)
	}
	if _, err := os.Stat(filepath.Join(named, "artifacts", "ui", "results.json")); err != nil {
		t.Fatalf("the prepared UI project has no stored captures: %v", err)
	}
	if code := run([]string{"--materialize", t.TempDir(), "--project", "absent"}, repository, io.Discard,
		io.Discard); code != 2 {
		t.Fatalf("materialize an unknown project = %d", code)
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
	var fixtures corpus
	if err := json.Unmarshal(content, &fixtures); err != nil {
		t.Fatal(err)
	}
	fixture := fixtures.Projects[0]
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

// @verifies scn.designcoverage.94b351106ed7.integration
func TestDesignCoverageFixturesAreAddedBesideUnchangedSnapshots(t *testing.T) {
	repository := filepath.Join("..", "..")
	directory := filepath.Join(repository, filepath.FromSlash(fixtureDirectory))
	snapshots, err := generate(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"plan-change.json", "plan-scenario.json", "implementation-change.json",
		"implementation-scenario.json",
	} {
		committed, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil || !bytes.Equal(committed, snapshots[name]) ||
			bytes.Contains(committed, []byte("designCoverage")) {
			t.Fatalf("%s changed or carries design coverage: %v", name, err)
		}
	}
	for name, body := range map[string]string{
		"plan-design-coverage.json": "plan", "implementation-design-coverage.json": "implementation",
	} {
		var snapshot map[string]json.RawMessage
		if err := json.Unmarshal(snapshots[name], &snapshot); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var content struct {
			DesignCoverage []struct {
				Rows    []json.RawMessage `json:"rows"`
				Removed []json.RawMessage `json:"removed"`
			} `json:"designCoverage"`
		}
		if err := json.Unmarshal(snapshot[body], &content); err != nil || len(content.DesignCoverage) != 2 ||
			len(content.DesignCoverage[1].Removed) != 1 || string(snapshot["schemaVersion"]) != "1" {
			t.Fatalf("%s coverage = %#v, %v", name, content, err)
		}
		for _, state := range []string{
			"present", "missing-required", "missing-optional", "not-applicable",
			`"change":"moved"`,
		} {
			if !bytes.Contains(bytes.ReplaceAll(snapshots[name], []byte(": "), []byte(":")), []byte(state)) {
				t.Fatalf("%s lacks %s", name, state)
			}
		}
	}
	if !bytes.Contains(snapshots["implementation-design-coverage.json"], []byte(`"state": "failed"`)) {
		t.Fatal("the implementation fixture has no stored capture result")
	}
}

// @verifies scn.appmap.0a9138574ce3.integration
func TestCommittedAppMapFixtureIsCurrent(t *testing.T) {
	directory := filepath.Join("..", "..", filepath.FromSlash(appMapFixtureDirectory))
	first, err := generateAppMaps(directory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := generateAppMaps(directory)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile(filepath.Join(directory, "app-map.json"))
	if err != nil || len(first) != 2 || !bytes.Equal(first["app-map.json"], committed) ||
		!bytes.Equal(second["app-map.json"], committed) {
		t.Fatalf("the generator does not reproduce the committed map: %v", err)
	}
	// A copy in which the map was edited fails the check, naming the file.
	repository := copyCorpora(t)
	edited := filepath.Join(repository, filepath.FromSlash(appMapFixtureDirectory), "app-map.json")
	if err := os.WriteFile(edited, bytes.Replace(committed, []byte(`"screens": 30`), []byte(`"screens": 31`), 1),
		0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run([]string{"--check"}, repository, io.Discard, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "fixtures/app-map/v1/app-map.json is not current") {
		t.Fatalf("check = %d: %s", code, stderr.String())
	}
	if bytes.Equal(mustRead(t, edited), committed) {
		t.Fatal("the edit changed nothing")
	}
}

// @verifies scn.appmap.e3038ca74795.integration
func TestCommittedTargetedAppMapFixtureIsCurrent(t *testing.T) {
	directory := filepath.Join("..", "..", filepath.FromSlash(appMapFixtureDirectory))
	first, err := generateAppMaps(directory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := generateAppMaps(directory)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile(filepath.Join(directory, "app-map-targets.json"))
	if err != nil || !bytes.Equal(first["app-map-targets.json"], committed) ||
		!bytes.Equal(second["app-map-targets.json"], committed) {
		t.Fatalf("the generator does not reproduce the committed targeted map: %v", err)
	}
	// The first fixture, its project, and its digest are as they were: its map states no target.
	firstMap := mustRead(t, filepath.Join(directory, "app-map.json"))
	if !bytes.Equal(first["app-map.json"], firstMap) || bytes.Contains(firstMap, []byte(`"targets"`)) ||
		bytes.Contains(firstMap, []byte(`"forTarget"`)) {
		t.Fatal("the first app map fixture changed")
	}
	// The targeted map has two targets with a record each, spreads, siblings, and the new gap kinds.
	for _, field := range []string{
		`"extent": "all"`, `"extent": "one"`, `"comparison"`, `"siblings"`, `"forTarget": "web"`, `"touches"`,
		`"occurrence"`, `"unrecorded-journey"`, `"recorded-not-specified"`, `"unrecorded-screen"`,
	} {
		if !bytes.Contains(committed, []byte(field)) {
			t.Fatalf("the targeted map lacks %s", field)
		}
	}
	// A copy in which the targeted map was edited fails the check, naming the file.
	repository := copyCorpora(t)
	edited := filepath.Join(repository, filepath.FromSlash(appMapFixtureDirectory), "app-map-targets.json")
	if err := os.WriteFile(edited, bytes.Replace(committed, []byte(`"screens": 10`), []byte(`"screens": 11`), 1),
		0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run([]string{"--check"}, repository, io.Discard, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "fixtures/app-map/v1/app-map-targets.json is not current") ||
		strings.Contains(stderr.String(), "fixtures/app-map/v1/app-map.json is not current") {
		t.Fatalf("check = %d: %s", code, stderr.String())
	}
	if bytes.Equal(mustRead(t, edited), committed) {
		t.Fatal("the edit changed nothing")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestAppMapFixtureProjectIsMaterializedAndItsScriptIsChecked(t *testing.T) {
	repository := copyCorpora(t)
	prepared := filepath.Join(t.TempDir(), "ride-hail")
	if code := run([]string{"--materialize", prepared, "--project", "ride-hail"}, repository, io.Discard,
		io.Discard); code != 0 {
		t.Fatalf("materialize ride-hail = %d", code)
	}
	for _, stored := range []string{
		"artifacts/ui/results.json", "artifacts/ui/catalog/catalog.json", "artifacts/ui/map/routes.json",
		"artifacts/ui/map/replay/book-a-ride.json", "artifacts/ui/records/4f2a9c1/rider-home.png",
	} {
		if _, err := os.Stat(filepath.Join(prepared, filepath.FromSlash(stored))); err != nil {
			t.Fatalf("the prepared project lacks %s: %v", stored, err)
		}
	}
	// The targeted project is prepared with a stored route list and replay results for each target.
	targeted := filepath.Join(t.TempDir(), "ride-hail-targets")
	if code := run([]string{"--materialize", targeted, "--project", "ride-hail-targets"}, repository, io.Discard,
		io.Discard); code != 0 {
		t.Fatalf("materialize ride-hail-targets = %d", code)
	}
	for _, stored := range []string{
		"artifacts/ui/map/routes.web.json", "artifacts/ui/map/routes.mobile.json",
		"artifacts/ui/map/replay.web/book-a-ride.json", "artifacts/ui/map/replay.mobile/book-a-ride.json",
		"artifacts/ui/records/7c3e1a9/web/rider-home.png", "artifacts/ui/records/91d03be/mobile/rider-home.png",
	} {
		if _, err := os.Stat(filepath.Join(targeted, filepath.FromSlash(stored))); err != nil {
			t.Fatalf("the prepared targeted project lacks %s: %v", stored, err)
		}
	}
	directory := filepath.Join(repository, filepath.FromSlash(appMapFixtureDirectory))
	if err := materializeAppMap(directory, "absent", t.TempDir()); !errors.Is(err, errUnknownProject) {
		t.Fatalf("an unknown project = %v", err)
	}
	if err := materializeAppMap(t.TempDir(), "ride-hail", t.TempDir()); err == nil {
		t.Fatal("a missing fixture.json was materialized")
	}
	if _, err := generateAppMaps(t.TempDir()); err == nil {
		t.Fatal("a missing app map fixture was generated")
	}
	// A script that expects another exit code fails with the command's output.
	script := filepath.Join(directory, "fixture.json")
	content := bytes.Replace(mustRead(t, script), []byte(`"exit": 1`), []byte(`"exit": 0`), 1)
	if err := os.WriteFile(script, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := generateAppMaps(directory); err == nil || !strings.Contains(err.Error(), "exited with 1, not 0") {
		t.Fatalf("a wrong exit code = %v", err)
	}
	// A project that cannot be copied or committed fails too.
	if err := os.WriteFile(script, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readAppMapCorpus(directory); err == nil || !strings.Contains(err.Error(), "invalid fixture.json") {
		t.Fatalf("an invalid script = %v", err)
	}
	if err := os.WriteFile(script, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(directory, "projects")); err != nil {
		t.Fatal(err)
	}
	if _, err := generateAppMaps(directory); err == nil {
		t.Fatal("a missing project was generated")
	}
}

// TestStatementFixtureCarriesEveryState requires the canonical statement
// fixture to show each statement state a renderer must present, decided
// through the joint decision service.
func TestStatementFixtureCarriesEveryState(t *testing.T) {
	snapshots, err := generate(filepath.Join("..", "..", filepath.FromSlash(fixtureDirectory)))
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Plan struct {
			Requirements []struct {
				Statement *struct {
					State      string            `json:"state"`
					ApprovedAs *json.RawMessage  `json:"approvedAs"`
					History    []json.RawMessage `json:"history"`
				} `json:"statement"`
			} `json:"requirements"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(snapshots["plan-statements.json"], &snapshot); err != nil {
		t.Fatal(err)
	}
	states := make([]string, 0)
	for _, requirement := range snapshot.Plan.Requirements {
		states = append(states, requirement.Statement.State)
	}
	want := []string{"pending", "approved", "stale", "rejected", "test-plan-approved"}
	if !slices.Equal(states, want) || len(snapshot.Plan.Requirements[0].Statement.History) != 1 ||
		snapshot.Plan.Requirements[2].Statement.ApprovedAs == nil {
		t.Fatalf("statements = %#v", snapshot.Plan.Requirements)
	}
}

func TestStatementScriptsRefuseAnEditThatDoesNotApply(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "spec.md"), []byte("text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fixture := script{}
	fixture.Edits = append(fixture.Edits, struct {
		Path    string `json:"path"`
		Find    string `json:"find"`
		Replace string `json:"replace"`
	}{"spec.md", "absent", "present"})
	if err := applyEdits(root, fixture); err == nil {
		t.Fatal("an edit that does not apply passed")
	}
}
