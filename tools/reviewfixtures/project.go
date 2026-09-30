package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jensvansteen/stele/internal/stele"
)

// projectScript is the project corpus's fixture.json: the project to copy,
// its commit, and the runs, decisions, and snapshot pages the generator
// applies and composes, in order. Verification-plan approvals are committed
// in the project's plans.
type projectScript struct {
	Project string       `json:"project"`
	Commit  commitScript `json:"commit"`
	Runs    []struct {
		Path     string `json:"path"`
		Selector string `json:"selector"`
		Outcome  string `json:"outcome"`
		Scenario string `json:"scenario"`
		// Stale marks a run that used earlier inputs than the latest run.
		Stale bool `json:"stale"`
	} `json:"runs"`
	Decisions []struct {
		Phase     string                `json:"phase"`
		Scope     stele.ReviewScope     `json:"scope"`
		Selection stele.ReviewSelection `json:"selection"`
		Reviewer  string                `json:"reviewer"`
		Date      string                `json:"date"`
		Decision  string                `json:"decision"`
		Note      string                `json:"note"`
	} `json:"decisions"`
	Snapshots []struct {
		File         string   `json:"file"`
		Outline      bool     `json:"outline"`
		Capabilities []string `json:"capabilities"`
	} `json:"snapshots"`
}

// projectCorpus is the project corpus's fixture.json: one script per
// fixture project, in the same shape as the review corpus.
type projectCorpus struct {
	Projects []projectScript `json:"projects"`
}

// earlierInputs is the input digest of a run scripted as stale.
var earlierInputs = strings.Repeat("0", 64)

func readProjectCorpus(directory string) (projectCorpus, error) {
	var fixtures projectCorpus
	content, err := os.ReadFile(filepath.Join(directory, "fixture.json"))
	if err != nil {
		return fixtures, err
	}
	if err := json.Unmarshal(content, &fixtures); err != nil {
		return fixtures, fmt.Errorf("invalid fixture.json: %w", err)
	}
	return fixtures, nil
}

// generateProjectSnapshots prepares every project fixture and composes its
// scripted pages with the real project composer.
func generateProjectSnapshots(directory string) (map[string][]byte, error) {
	fixtures, err := readProjectCorpus(directory)
	if err != nil {
		return nil, err
	}
	snapshots := make(map[string][]byte)
	for _, fixture := range fixtures.Projects {
		if err := generateProjectPages(directory, fixture, snapshots); err != nil {
			return nil, err
		}
	}
	return snapshots, nil
}

func generateProjectPages(directory string, fixture projectScript, snapshots map[string][]byte) error {
	parent, err := os.MkdirTemp("", "stele-project-fixture-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(parent) }()
	// The project snapshot names a project by its directory, so the prepared
	// project keeps the committed project's directory name.
	root := filepath.Join(parent, path.Base(fixture.Project))
	if err := prepareProjectSnapshot(directory, fixture, root); err != nil {
		return err
	}
	for _, wanted := range fixture.Snapshots {
		snapshot, err := stele.ComposeProjectSnapshot(root, stele.ProjectRequest{
			Outline: wanted.Outline, Capabilities: wanted.Capabilities,
		})
		if err != nil {
			return err
		}
		if snapshots[wanted.File], err = stele.CanonicalProjectJSON(snapshot); err != nil {
			return err
		}
	}
	return nil
}

// materializeProjectSnapshot prepares the named project of the project
// corpus, or the first without a name, in root.
func materializeProjectSnapshot(directory, name, root string) (projectScript, error) {
	fixtures, err := readProjectCorpus(directory)
	if err != nil {
		return projectScript{}, err
	}
	for _, fixture := range fixtures.Projects {
		if name == "" || path.Base(fixture.Project) == name {
			return fixture, prepareProjectSnapshot(directory, fixture, root)
		}
	}
	return projectScript{}, fmt.Errorf("fixture.json has no project %q: %w", name, errUnknownProject)
}

// prepareProjectSnapshot copies a project fixture into root as a fresh
// repository with one deterministic commit, then stores the scripted runs
// and records the scripted decisions through Stele's own services.
//
// @implements req.projectsnapshot.54fad93b06e3
func prepareProjectSnapshot(directory string, fixture projectScript, root string) error {
	if err := copyTree(filepath.Join(directory, filepath.FromSlash(fixture.Project)), root); err != nil {
		return err
	}
	revision, err := commit(root, fixture.Commit)
	if err != nil {
		return err
	}
	if err := writeProjectRuns(root, revision, fixture); err != nil {
		return err
	}
	for _, decision := range fixture.Decisions {
		review := stele.ReviewRequest{Phase: decision.Phase, Scope: decision.Scope, Selection: decision.Selection}
		current, err := stele.ComposeReviewSnapshot(root, review)
		if err != nil {
			return err
		}
		if _, err := stele.RecordReviewDecision(stele.RecordReviewRequest{
			Root: root, Review: review, Reviewer: decision.Reviewer, Decision: decision.Decision,
			Note: decision.Note, ExpectedDigest: current.Digest, Date: decision.Date,
		}); err != nil {
			return err
		}
	}
	return nil
}

// writeProjectRuns stores the scripted runs as the evidence of one run at
// the committed revision, with each scenario's worst outcome.
func writeProjectRuns(root, revision string, fixture projectScript) error {
	inputDigest, err := stele.ComputeInputDigest(root)
	if err != nil {
		return err
	}
	evidence := stele.Evidence{
		SchemaVersion: 4, Runner: "stele-go/exact-scenario", TestedRevision: revision, InputDigest: inputDigest,
		Outcome: "failed", Scenarios: []stele.ScenarioOutcome{}, Executions: []stele.TestExecution{},
	}
	outcomes := map[string]string{}
	for _, scripted := range fixture.Runs {
		selector, runInputs := scripted.Selector, inputDigest
		if scripted.Stale {
			runInputs = earlierInputs
		}
		evidence.Executions = append(evidence.Executions, stele.TestExecution{
			Path: scripted.Path, Selector: &selector, ScenarioIDs: []string{scripted.Scenario},
			Outcome: scripted.Outcome, InputDigest: runInputs,
		})
		if outcomes[scripted.Scenario] != "failed" {
			outcomes[scripted.Scenario] = scripted.Outcome
		}
	}
	scenarios := make([]string, 0, len(outcomes))
	for id := range outcomes {
		scenarios = append(scenarios, id)
	}
	slices.Sort(scenarios)
	for _, id := range scenarios {
		evidence.Scenarios = append(evidence.Scenarios, stele.ScenarioOutcome{ID: id, Outcome: outcomes[id]})
	}
	content, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(root, "artifacts", "test-results.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(content, '\n'), 0o644)
}
