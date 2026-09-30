package stele

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ladderFixture has five active changes, one at every lifecycle stage.
func ladderFixture(t *testing.T) string {
	t.Helper()
	return ladderFixtureWith(t, func(string) {})
}

// ladderFixtureWith is ladderFixture with a change made before the runs are
// stored, so the stored evidence stays current.
func ladderFixtureWith(t *testing.T, beforeRuns func(root string)) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "package.json", "{\"type\":\"module\"}\n")
	writeProjectChange(t, root, "alpha", 0, 2, false)
	writeProjectChange(t, root, "bravo", 0, 2, false)
	_, charlie := writeProjectChange(t, root, "charlie", 2, 4, true)
	_, delta := writeProjectChange(t, root, "delta", 3, 3, true)
	_, echo := writeProjectChange(t, root, "echo", 1, 1, true)
	for _, change := range []string{"bravo", "charlie", "delta", "echo"} {
		approveProjectChange(t, root, change)
	}
	beforeRuns(root)
	writeProjectRuns(t, root, map[string]string{
		"tests/charlie.test.ts#charlie works": "failed",
		"tests/delta.test.ts#delta works":     "passed",
		"tests/echo.test.ts#echo works":       "passed",
	}, map[string]string{charlie: "failed", delta: "passed", echo: "passed"})
	review := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "echo"}}
	current, err := ComposeReviewSnapshot(root, review)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordReviewDecision(RecordReviewRequest{
		Root: root, Review: review, Reviewer: "Reviewer", Decision: "approved", ExpectedDigest: current.Digest,
		Date: "2026-09-30T12:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	return root
}

// @verifies scn.projectsnapshot.385cf72e1017.unit
func TestProjectSnapshotPlacesEachChangeOnTheLadder(t *testing.T) {
	snapshot := mustProject(t, ladderFixture(t), ProjectRequest{})
	want := map[string]struct {
		stage    string
		blockers []string
	}{
		"alpha": {stagePlanned, []string{
			"plan-unapproved", "not-started", "tasks-incomplete", "linkage-failing", "evidence-not-run",
			"human-review-pending",
		}},
		"bravo": {stageApproved, []string{
			"not-started", "tasks-incomplete", "linkage-failing", "evidence-not-run", "human-review-pending",
		}},
		"charlie": {stageImplementing, []string{"tasks-incomplete", "evidence-failing", "human-review-pending"}},
		"delta":   {stageVerified, []string{"human-review-pending"}},
		"echo":    {stageReviewed, []string{}},
	}
	for id, expected := range want {
		change := projectChange(t, snapshot, id)
		if change.Stage != expected.stage || !slices.Equal(change.BlockedBy, expected.blockers) {
			t.Errorf("%s = %s %q, want %s %q", id, change.Stage, change.BlockedBy, expected.stage, expected.blockers)
		}
	}
	delta := projectChange(t, snapshot, "delta")
	basis := delta.Basis
	if basis.PlanApproval != (ProjectPlanApproval{Status: "approved", Approved: 1, Total: 1}) ||
		basis.Tasks != (ProjectTasks{Done: 3, Total: 3}) || !basis.Anchored || basis.Verdicts.Overall != "pass" ||
		basis.HumanReview != "not-reviewed" || delta.Counts != (ProjectChangeCounts{Requirements: 1, Scenarios: 1}) ||
		delta.AttentionTotal == 0 || !slices.Equal(delta.Capabilities, []string{"delta"}) {
		t.Fatalf("delta = %#v %#v", delta, basis)
	}
	if alpha := projectChange(t, snapshot, "alpha"); alpha.Basis.PlanApproval.Status != "unapproved" ||
		alpha.Basis.Anchored {
		t.Fatalf("alpha = %#v", alpha.Basis)
	}
}

// @verifies scn.projectsnapshot.6e377c8ed0d3.unit
func TestProjectSnapshotNeverReportsAStageWhoseConditionsNoLongerHold(t *testing.T) {
	root := ladderFixture(t)
	path := filepath.Join(root, "tests", "echo.test.ts")
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("// edited after the run\n"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	echo := projectChange(t, mustProject(t, root, ProjectRequest{}), "echo")
	if echo.Stage != stageImplementing || echo.Basis.HumanReview != "stale" ||
		!slices.Equal(echo.BlockedBy, []string{"evidence-stale", "human-review-stale"}) {
		t.Fatalf("echo = %s %q %#v", echo.Stage, echo.BlockedBy, echo.Basis)
	}
}

// @verifies scn.projectsnapshot.b001af4a695c.unit
func TestProjectSnapshotKeepsAnUnreadableChangeVisible(t *testing.T) {
	root := ladderFixtureWith(t, func(root string) {
		writeFixture(t, root, "openspec/changes/bravo/linkage-plan.json", "{ not json")
	})
	snapshot := mustProject(t, root, ProjectRequest{})
	bravo := projectChange(t, snapshot, "bravo")
	if bravo.Stage != stagePlanned || !slices.Equal(bravo.BlockedBy, []string{"unreadable"}) || bravo.Basis != nil ||
		bravo.Error == nil || !strings.Contains(bravo.Error.Reason, "openspec/changes/bravo/linkage-plan.json") ||
		!slices.Equal(bravo.Capabilities, []string{"bravo"}) {
		t.Fatalf("bravo = %#v", bravo)
	}
	if projectChange(t, snapshot, "delta").Stage != stageVerified {
		t.Fatal("an unreadable change changed another change's stage")
	}
	found := slices.IndexFunc(snapshot.Attention, func(item ProjectAttentionItem) bool {
		return item.Code == "change-unreadable" && item.Scope.ID == "bravo"
	})
	if found < 0 || snapshot.Attention[found].Class != attentionFailure {
		t.Fatalf("attention = %#v", snapshot.Attention)
	}
}

func TestProjectSnapshotStagesAChangeWithoutSpecifications(t *testing.T) {
	root := fixtureWithoutGit(t)
	writeFixture(t, root, "openspec/changes/docs/proposal.md", "# Docs\n")
	writeFixture(t, root, "openspec/changes/docs/tasks.md", "- [x] 1.1 Write\n- [X] 1.2 Review\n")
	docs := projectChange(t, mustProject(t, root, ProjectRequest{}), "docs")
	if docs.Stage != stageVerified || !slices.Equal(docs.BlockedBy, []string{"human-review-pending"}) ||
		docs.Basis.Verdicts.Overall != verdictNone || docs.Basis.PlanApproval.Status != "approved" ||
		len(docs.Capabilities) != 0 {
		t.Fatalf("docs = %#v %#v", docs, docs.Basis)
	}
}

func TestProjectSnapshotReportsChangesItCannotCompose(t *testing.T) {
	root := ladderFixture(t)
	writeFixture(t, root, "openspec/changes/delta/specs/delta/spec.md",
		"<!-- stele: spec v1 -->\n## ADDED Requirements\n")
	delta := projectChange(t, mustProject(t, root, ProjectRequest{}), "delta")
	if delta.Error == nil && delta.Stage == stageVerified {
		t.Fatalf("a change without requirements is still verified: %#v", delta)
	}

	original := loadProjectVerifyInput
	t.Cleanup(func() { loadProjectVerifyInput = original })
	loadProjectVerifyInput = func(string, verificationScope, repoFiles) (sharedVerifyInput, error) {
		return sharedVerifyInput{}, errors.New("languages failed")
	}
	if _, err := ComposeProjectSnapshot(root, ProjectRequest{}); err == nil ||
		!strings.Contains(err.Error(), "languages failed") {
		t.Fatalf("shared input error = %v", err)
	}
	if _, err := ComposeProjectSnapshot(uiFixture(t), ProjectRequest{}); err == nil {
		t.Fatal("a shared input error for a UI scope was ignored")
	}
}

func TestProjectStageRules(t *testing.T) {
	passing := ReportVerdicts{Linkage: "pass", Execution: "passed", Overall: "pass"}
	cases := []struct {
		basis    ProjectStageBasis
		stage    string
		blockers []string
	}{
		{
			ProjectStageBasis{
				PlanApproval: ProjectPlanApproval{Approved: 1, Stale: 1, Total: 2}, Tasks: ProjectTasks{},
				Verdicts: ReportVerdicts{Linkage: "fail", Execution: "stale", Overall: "fail"}, HumanReview: "stale",
			},
			stagePlanned,
			[]string{
				"plan-approval-stale", "not-started", "tasks-missing", "linkage-failing", "evidence-stale",
				"human-review-stale",
			},
		},
		{
			ProjectStageBasis{
				Tasks: ProjectTasks{Done: 1, Total: 1}, Verdicts: passing, HumanReview: "changes-requested",
			},
			stageVerified,
			[]string{"changes-requested"},
		},
	}
	for _, test := range cases {
		stage, blockers := deriveProjectStage(test.basis)
		if stage != test.stage || !slices.Equal(blockers, test.blockers) {
			t.Errorf("%#v = %s %q, want %s %q", test.basis, stage, blockers, test.stage, test.blockers)
		}
	}
	approval := planApprovalOf(ReviewSnapshotV1{Implementation: &ReviewImplementation{
		Specifications: []ReviewSpecification{{Requirements: []ReviewRequirement{{Scenarios: []ReviewScenario{{
			Evidence: []ReviewEvidence{{Approval: "stale"}, {Approval: "unplanned"}, {Approval: "unapproved"}},
		}}}}}},
	}})
	if approval != (ProjectPlanApproval{Status: "stale", Stale: 1, Total: 2}) {
		t.Fatalf("approval = %#v", approval)
	}
}
