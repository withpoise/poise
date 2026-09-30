// Command reviewfixtures regenerates the canonical ReviewSnapshotV1 and
// ProjectSnapshotV1 fixtures from their committed fixture projects with the
// real composers, or checks that the committed snapshots are current.
//
//	go run ./tools/reviewfixtures                            # write both corpora
//	go run ./tools/reviewfixtures --check                    # fail when a committed snapshot differs
//	go run ./tools/reviewfixtures --materialize DIR          # prepare the review fixture project in DIR
//	go run ./tools/reviewfixtures --materialize-project DIR  # prepare the project fixture project in DIR
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jensvansteen/stele/internal/stele"
)

const (
	fixtureDirectory        = "fixtures/review-snapshot/v1"
	projectFixtureDirectory = "fixtures/project-snapshot/v1"
)

// commitScript is the fixed identity, date, and message of a fixture commit.
type commitScript struct {
	Author  string `json:"author"`
	Date    string `json:"date"`
	Message string `json:"message"`
}

// script is fixture.json: the project to copy and the approvals, runs,
// decisions, and snapshots the generator applies and composes, in order.
type script struct {
	Project string       `json:"project"`
	Change  string       `json:"change"`
	Commit  commitScript `json:"commit"`
	Approve struct {
		Approver    string   `json:"approver"`
		Date        string   `json:"date"`
		EvidenceIDs []string `json:"evidenceIds"`
	} `json:"approve"`
	Runs []struct {
		Path          string `json:"path"`
		Selector      string `json:"selector"`
		Outcome       string `json:"outcome"`
		SourceChanged bool   `json:"sourceChanged"`
	} `json:"runs"`
	Decisions []struct {
		Phase     string                `json:"phase"`
		Selection stele.ReviewSelection `json:"selection"`
		Reviewer  string                `json:"reviewer"`
		Date      string                `json:"date"`
		Decision  string                `json:"decision"`
		Note      string                `json:"note"`
	} `json:"decisions"`
	Snapshots []struct {
		File      string                `json:"file"`
		Phase     string                `json:"phase"`
		Selection stele.ReviewSelection `json:"selection"`
	} `json:"snapshots"`
}

func main() {
	unsetGitVariables()
	os.Exit(run(os.Args[1:], ".", os.Stdout, os.Stderr))
}

// unsetGitVariables removes every GIT_ variable from the process. Git exports
// GIT_DIR, GIT_INDEX_FILE, and others to its hooks, pointing at the repository
// being committed to, so Stele's own Git reads of a fixture repository would
// otherwise read that repository instead.
func unsetGitVariables() {
	for _, variable := range os.Environ() {
		if name, _, _ := strings.Cut(variable, "="); strings.HasPrefix(name, "GIT_") {
			_ = os.Unsetenv(name)
		}
	}
}

// withoutGitVariables returns environment without any GIT_ variable.
func withoutGitVariables(environment []string) []string {
	kept := make([]string, 0, len(environment))
	for _, variable := range environment {
		if name, _, _ := strings.Cut(variable, "="); !strings.HasPrefix(name, "GIT_") {
			kept = append(kept, variable)
		}
	}
	return kept
}

// corpus is one fixture directory and how its snapshots are generated.
type corpus struct {
	directory string
	generate  func(directory string) (map[string][]byte, error)
}

var corpora = []corpus{
	{directory: fixtureDirectory, generate: generate},
	{directory: projectFixtureDirectory, generate: generateProject},
}

func run(arguments []string, repository string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("reviewfixtures", flag.ContinueOnError)
	flags.SetOutput(stderr)
	check := flags.Bool("check", false, "fail when a committed snapshot is not current")
	materialized := flags.String("materialize", "", "prepare the review fixture project in this new directory")
	materializedProject := flags.String("materialize-project", "",
		"prepare the project fixture project in this new directory")
	if err := flags.Parse(arguments); err != nil {
		return 2
	}
	if *materialized != "" || *materializedProject != "" {
		return materializeCommand(repository, *materialized, *materializedProject, stdout, stderr)
	}
	stale := 0
	for _, fixtures := range corpora {
		directory := filepath.Join(repository, filepath.FromSlash(fixtures.directory))
		snapshots, err := fixtures.generate(directory)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "reviewfixtures: %v\n", err)
			return 2
		}
		for _, name := range sortedNames(snapshots) {
			path := filepath.Join(directory, name)
			published := filepath.ToSlash(filepath.Join(fixtures.directory, name))
			if *check {
				committed, readErr := os.ReadFile(path)
				if readErr != nil || !bytes.Equal(committed, snapshots[name]) {
					_, _ = fmt.Fprintf(stderr, "reviewfixtures: %s is not current; run go run ./tools/reviewfixtures\n",
						published)
					stale++
				}
				continue
			}
			if err := os.WriteFile(path, snapshots[name], 0o644); err != nil {
				_, _ = fmt.Fprintf(stderr, "reviewfixtures: %v\n", err)
				return 2
			}
			_, _ = fmt.Fprintf(stdout, "wrote %s\n", published)
		}
	}
	if stale > 0 {
		return 1
	}
	return 0
}

// materializeCommand prepares the review or the project fixture project in
// a new directory.
func materializeCommand(repository, review, project string, stdout, stderr io.Writer) int {
	target, err := review, error(nil)
	if review != "" {
		_, err = materialize(filepath.Join(repository, filepath.FromSlash(fixtureDirectory)), review)
	} else {
		target = project
		_, err = materializeProject(filepath.Join(repository, filepath.FromSlash(projectFixtureDirectory)), project)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "reviewfixtures: %v\n", err)
		return 2
	}
	_, _ = fmt.Fprintf(stdout, "prepared %s\n", target)
	return 0
}

func sortedNames(snapshots map[string][]byte) []string {
	return slices.Sorted(maps.Keys(snapshots))
}

// generate prepares the fixture project in a temporary directory and composes
// every scripted snapshot with the real composer.
func generate(directory string) (map[string][]byte, error) {
	root, err := os.MkdirTemp("", "stele-review-fixture-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(root) }()
	fixture, err := materialize(directory, root)
	if err != nil {
		return nil, err
	}
	scope := stele.ReviewScope{Kind: "change", ID: fixture.Change}
	snapshots := make(map[string][]byte, len(fixture.Snapshots))
	for _, wanted := range fixture.Snapshots {
		snapshot, err := stele.ComposeReviewSnapshot(root, stele.ReviewRequest{
			Phase: wanted.Phase, Scope: scope, Selection: wanted.Selection,
		})
		if err != nil {
			return nil, err
		}
		if snapshots[wanted.File], err = stele.CanonicalReviewJSON(snapshot); err != nil {
			return nil, err
		}
	}
	return snapshots, nil
}

// materialize copies the fixture project into root as a fresh repository with
// one deterministic commit, then applies the scripted approvals, runs, and
// decisions through Stele's own services.
func materialize(directory, root string) (script, error) {
	var fixture script
	content, err := os.ReadFile(filepath.Join(directory, "fixture.json"))
	if err != nil {
		return fixture, err
	}
	if err := json.Unmarshal(content, &fixture); err != nil {
		return fixture, fmt.Errorf("invalid fixture.json: %w", err)
	}
	if err := copyTree(filepath.Join(directory, filepath.FromSlash(fixture.Project)), root); err != nil {
		return fixture, err
	}
	revision, err := commit(root, fixture.Commit)
	if err != nil {
		return fixture, err
	}
	scope := stele.ReviewScope{Kind: "change", ID: fixture.Change}
	if err := approve(root, scope, fixture); err != nil {
		return fixture, err
	}
	if err := writeRuns(root, revision, fixture); err != nil {
		return fixture, err
	}
	for _, decision := range fixture.Decisions {
		review := stele.ReviewRequest{Phase: decision.Phase, Scope: scope, Selection: decision.Selection}
		current, err := stele.ComposeReviewSnapshot(root, review)
		if err != nil {
			return fixture, err
		}
		if _, err := stele.RecordReviewDecision(stele.RecordReviewRequest{
			Root: root, Review: review, Reviewer: decision.Reviewer, Decision: decision.Decision,
			Note: decision.Note, ExpectedDigest: current.Digest, Date: decision.Date,
		}); err != nil {
			return fixture, err
		}
	}
	return fixture, nil
}

func copyTree(source, target string) error {
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, content, 0o644)
	})
}

// commit records the copied project in one commit whose identity, date, and
// content are fixed, so its revision is the same on every machine. Git runs
// without any inherited GIT_ variable and pinned to root's own repository, so
// it can never write to a repository that a Git hook's environment names.
func commit(root string, fixture commitScript) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	name, email, _ := strings.Cut(strings.TrimSuffix(fixture.Author, ">"), " <")
	environment := append(withoutGitVariables(os.Environ()),
		"GIT_DIR="+filepath.Join(root, ".git"), "GIT_WORK_TREE="+root,
		"GIT_AUTHOR_NAME="+name, "GIT_AUTHOR_EMAIL="+email, "GIT_AUTHOR_DATE="+fixture.Date,
		"GIT_COMMITTER_NAME="+name, "GIT_COMMITTER_EMAIL="+email, "GIT_COMMITTER_DATE="+fixture.Date,
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
	)
	for _, arguments := range [][]string{
		{"init", "--quiet", "--object-format=sha1"},
		{"add", "--all"},
		{"commit", "--quiet", "--no-verify", "--message", fixture.Message},
		{"branch", "--move", "main"},
		{"update-ref", "refs/remotes/origin/main", "refs/heads/main"},
		{"symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main"},
		{"switch", "--quiet", "--create", "fixture-change"},
	} {
		command := exec.CommandContext(context.Background(), "git", arguments...)
		command.Dir, command.Env = root, environment
		if output, err := command.CombinedOutput(); err != nil {
			return "", fmt.Errorf("git %s: %w\n%s", strings.Join(arguments, " "), err, output)
		}
	}
	command := exec.CommandContext(context.Background(), "git", "rev-parse", "HEAD")
	command.Dir, command.Env = root, environment
	output, err := command.Output()
	return strings.TrimSpace(string(output)), err
}

func approve(root string, scope stele.ReviewScope, fixture script) error {
	if len(fixture.Approve.EvidenceIDs) == 0 {
		return nil
	}
	review := stele.ReviewRequest{Scope: scope}
	current, err := stele.ComposeReviewSnapshot(root, review)
	if err != nil {
		return err
	}
	_, err = stele.ApprovePlanEntries(stele.PlanApprovalRequest{
		Root: root, Review: review, EvidenceIDs: fixture.Approve.EvidenceIDs, Approver: fixture.Approve.Approver,
		Date: fixture.Approve.Date, Via: "mcp-ui", ExpectedDigest: current.Digest,
	})
	return err
}

// writeRuns stores the scripted test runs as the evidence of one run at the
// committed revision with the current inputs. A run marked sourceChanged then
// has its test source edited, so the snapshot reports that the source changed
// since the run.
func writeRuns(root, revision string, fixture script) error {
	inputDigest, err := stele.ComputeInputDigest(root)
	if err != nil {
		return err
	}
	evidence := stele.Evidence{
		SchemaVersion: 3, Runner: "stele-go/exact-scenario", TestedRevision: revision, InputDigest: inputDigest,
		Outcome: "failed", Scenarios: []stele.ScenarioOutcome{}, Executions: []stele.TestExecution{},
	}
	changed := make([]string, 0)
	for _, scripted := range fixture.Runs {
		selector := scripted.Selector
		evidence.Executions = append(evidence.Executions, stele.TestExecution{
			Path: scripted.Path, Selector: &selector, ScenarioIDs: []string{}, Outcome: scripted.Outcome,
			InputDigest: inputDigest,
		})
		if scripted.SourceChanged {
			changed = append(changed, scripted.Path)
		}
	}
	content, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(root, "artifacts", "test-results.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, append(content, '\n'), 0o644); err != nil {
		return err
	}
	for _, source := range changed {
		file, err := os.OpenFile(filepath.Join(root, filepath.FromSlash(source)), os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		_, err = file.WriteString("// edited after the recorded run\n")
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	return nil
}
