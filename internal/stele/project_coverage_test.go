package stele

import (
	"errors"
	"strings"
	"testing"
)

func TestProjectSnapshotSummarizesArchivedUIScopes(t *testing.T) {
	root := uiFixture(t)
	archive := "openspec/changes/archive/2026-09-21-checkout/"
	writeFixture(t, root, "openspec/specs/checkout/spec.md", uiSpec)
	writeFixture(t, root, archive+"specs/checkout/spec.md", uiSpec)
	writeFixture(t, root, archive+"linkage-plan.json",
		readTestFile(t, root, "openspec/changes/checkout/linkage-plan.json"))
	writeFixture(t, root, archive+uiPlanFile, readTestFile(t, root, uiPlanPath))
	removeFixture(t, root, "openspec/changes/checkout")
	snapshot := mustProject(t, root, ProjectRequest{})
	if snapshot.UI == nil || len(snapshot.UI.Scopes) != 1 ||
		snapshot.UI.Scopes[0].Scope != (ReviewScope{Kind: "specs", ID: "specs"}) {
		t.Fatalf("archived ui = %#v", snapshot.UI)
	}
	original := loadProjectVerifyInput
	t.Cleanup(func() { loadProjectVerifyInput = original })
	loadProjectVerifyInput = func(string, verificationScope, repoFiles) (sharedVerifyInput, error) {
		return sharedVerifyInput{}, errors.New("languages failed")
	}
	if _, err := ComposeProjectSnapshot(root, ProjectRequest{}); err == nil {
		t.Fatal("a shared input error for the current specifications was ignored")
	}
}

func TestProjectSnapshotStagesChangesWithoutAPlanOrImplementation(t *testing.T) {
	root := fixtureWithoutGit(t)
	requirement, scenario := projectIDs("tested")
	writeFixture(t, root, "openspec/changes/tested/specs/tested/spec.md",
		projectSpecText("tested", requirement, scenario, false))
	writeEvidenceTest(t, root, "tests/tested.test.ts", scenario+".unit", "tested works")
	tested := projectChange(t, mustProject(t, root, ProjectRequest{}), "tested")
	if tested.Stage != stageImplementing || !tested.Basis.Anchored || tested.Basis.PlanApproval.Total != 0 {
		t.Fatalf("tested = %s %#v", tested.Stage, tested.Basis)
	}
}

func TestProjectCapabilityCountsEveryExecution(t *testing.T) {
	scenarios := []ProjectScenario{}
	for _, execution := range []string{"passed", "failed", "stale", "not-run"} {
		scenarios = append(scenarios, ProjectScenario{ReviewScenario: ReviewScenario{Execution: execution}})
	}
	counts := capabilityCounts([]ProjectRequirement{{Scenarios: scenarios}})
	want := ProjectExecutionCounts{Passed: 1, Failed: 1, Stale: 1, NotRun: 1}
	if counts.Execution != want || counts.Scenarios != 4 {
		t.Fatalf("counts = %#v", counts)
	}
}

// TestProjectSnapshotSurvivesEveryReadFailure fails each read of some
// files in turn: the snapshot either fails with the read error or is
// composed, with a change that cannot be read listed as unreadable. It does
// so for a composition that shares its reads, where a file is read once, and
// for one in which every scope reads on its own, where every read can fail.
func TestProjectSnapshotSurvivesEveryReadFailure(t *testing.T) {
	root := ladderFixture(t)
	writeFixture(t, root, "openspec/specs/alpha/spec.md", projectSpecText("alpha", must(projectIDs("alpha")),
		scenarioOf(projectIDs("alpha")), true))
	for _, shared := range []bool{true, false} {
		shareCompositionInputs = shared
		failed, unreadable := survivesEveryReadFailure(t, root)
		shareCompositionInputs = true
		if failed == 0 || unreadable == 0 {
			t.Fatalf("shared %v: failed = %d, unreadable = %d", shared, failed, unreadable)
		}
	}
	original := absolutePath
	t.Cleanup(func() { absolutePath = original })
	absolutePath = func(string) (string, error) { return "", errors.New("absolute failed") }
	if _, err := ComposeProjectSnapshot(root, ProjectRequest{}); err == nil {
		t.Fatal("an unresolvable root was accepted")
	}
}

func survivesEveryReadFailure(t *testing.T, root string) (int, int) {
	t.Helper()
	failed, unreadable := 0, 0
	for _, suffix := range []string{"spec.md", ".ts", "linkage-plan.json", "review.json", "stele.config.json"} {
		reads := new(int)
		counting := failingFiles{repoFiles: diskFiles{}, suffix: suffix, after: 1 << 30, reads: reads}
		if _, err := ComposeProjectSnapshot(root, ProjectRequest{files: counting}); err != nil {
			t.Fatal(err)
		}
		for after := range *reads {
			files := failingFiles{repoFiles: diskFiles{}, suffix: suffix, after: after, reads: new(int)}
			snapshot, err := ComposeProjectSnapshot(root, ProjectRequest{files: files})
			switch {
			case err != nil:
				if !strings.Contains(err.Error(), "read failed") {
					t.Fatalf("%s after %d reads: %v", suffix, after, err)
				}
				failed++
			default:
				for _, change := range snapshot.Changes {
					if change.Error != nil {
						unreadable++
					}
				}
			}
		}
	}
	return failed, unreadable
}

func scenarioOf(_, scenario string) string { return scenario }
