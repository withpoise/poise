package stele

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestProjectLocksReportEveryFailure(t *testing.T) {
	root := reviewFixture(t)
	originalDirectory, originalLock, originalAbsolute := projectLockDirectory, lockFile, absolutePath
	t.Cleanup(func() {
		projectLockDirectory, lockFile, absolutePath = originalDirectory, originalLock, originalAbsolute
	})

	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	projectLockDirectory = func() string { return filepath.Join(blocked, "locks") }
	if _, err := lockProjectMutations(root); err == nil || !strings.Contains(err.Error(), "create project lock") {
		t.Fatalf("directory error = %v", err)
	}
	directory := t.TempDir()
	projectLockDirectory = func() string { return directory }
	release, err := lockProjectMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	release()
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		t.Fatalf("lock files = %v, %v", entries, err)
	}
	lockPath := filepath.Join(directory, entries[0].Name())
	if err := os.Remove(lockPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lockPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := lockProjectMutations(root); err == nil || !strings.Contains(err.Error(), "open project lock") {
		t.Fatalf("open error = %v", err)
	}
	projectLockDirectory = originalDirectory
	lockFile = func(int, int) error { return syscall.EINVAL }
	if _, err := lockProjectMutations(root); err == nil || !strings.Contains(err.Error(), "acquire project lock") {
		t.Fatalf("lock error = %v", err)
	}
	lockFile = originalLock
	absolutePath = func(string) (string, error) { return "", errors.New("absolute failed") }
	for name, mutate := range map[string]func() error{
		"record": func() error {
			_, err := RecordReviewDecision(RecordReviewRequest{Root: root, Reviewer: "Jens", Decision: "approved"})
			return err
		},
		"approve": func() error {
			_, err := ApprovePlanEntries(PlanApprovalRequest{
				Root: root, Approver: "Jens", Via: "mcp-ui", EvidenceIDs: []string{"entry"},
			})
			return err
		},
	} {
		if err := mutate(); err == nil || !strings.Contains(err.Error(), "absolute failed") {
			t.Fatalf("%s lock error = %v", name, err)
		}
	}
}

func TestSharedApprovalServiceRejectsRepeatedEntries(t *testing.T) {
	document := &planDocument{file: evidencePlanFile{Scenarios: map[string]ScenarioEvidence{
		"s": {Evidence: []EvidenceEntry{{ID: "a"}}},
	}}}
	candidates := []pendingEntry{{document: document, scenario: Scenario{ID: "s"}}}
	snapshot := ReviewSnapshotV1{Plan: &ReviewPlan{Entries: []ReviewPlanEntry{{EvidenceID: "a", Approval: "stale"}}}}
	for _, request := range []PlanApprovalRequest{
		{EvidenceIDs: []string{"a", "a"}},
		{EvidenceIDs: []string{"a"}, Skip: []string{"a"}},
	} {
		if _, err := decisionOutcomes(request, snapshot, candidates); err == nil ||
			!strings.Contains(err.Error(), "repeated") {
			t.Fatalf("repeated error = %v", err)
		}
	}
	outcomes, err := decisionOutcomes(PlanApprovalRequest{EvidenceIDs: []string{"a"}}, snapshot, candidates)
	if err != nil || outcomes["a"] != outcomeApproved {
		t.Fatalf("a stale entry is approvable: %v, %v", outcomes, err)
	}
}

func TestMCPCommandRoutesAndServesAValidatedSelection(t *testing.T) {
	root := reviewFixture(t)
	original := standardInput
	t.Cleanup(func() { standardInput = original })
	standardInput = strings.NewReader("")
	var stderr bytes.Buffer
	if code := Run([]string{"mcp", "--root", root}, io.Discard, &stderr); code != 0 {
		t.Fatalf("stele mcp = %d, %q", code, stderr.String())
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	path := "openspec/changes/example/specs/demo/spec.md"
	snapshot, err := backend.GetReview(context.Background(), mcpReviewInput{
		Scope: ReviewScope{Kind: "change", ID: "example"}, Selection: ReviewSelection{Path: path},
	})
	if err != nil || snapshot.Selection.Path != path {
		t.Fatalf("path review = %#v, %v", snapshot.Selection, err)
	}
	plan, err := backend.GetReview(context.Background(), mcpReviewInput{
		Phase: reviewPhasePlan, Scope: snapshot.Scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = backend.RunEvidence(context.Background(), mcpRunEvidenceInput{
		Phase: reviewPhasePlan, Scope: plan.Scope, ExpectedDigest: plan.Digest,
		EvidenceIDs: []string{evidenceScenarioID + ".unit"}, Targets: []ReviewRunTarget{{Path: "tests/value.test.mts"}},
	}, func(string, float64, float64) {})
	if err == nil || !strings.Contains(err.Error(), "do not match a run action") {
		t.Fatalf("plan-phase run error = %v", err)
	}
	writeFixture(t, root, "stele.config.json", `{"targets":{"web":{"paths":[]}}}`)
	if _, err := backend.RunEvidence(context.Background(), mcpRunEvidenceInput{Scope: plan.Scope},
		func(string, float64, float64) {}); err == nil {
		t.Fatal("a run with an invalid configuration started")
	}
}

func TestReviewCoversRelativeEscapesFallbackDigestsAndArtifactReads(t *testing.T) {
	if _, err := validatedReviewPath(t.TempDir(), nil, "../outside.md"); err == nil ||
		!strings.Contains(err.Error(), "outside the project") {
		t.Fatalf("relative escape error = %v", err)
	}
	root := reviewFixture(t)
	current := mustChangeReview(t, root, ReviewSelection{})
	run := storedRun("tests/value.test.mts", "returns the value", "passed", "")
	writeStoredRuns(t, root, current.Repository.InputDigest, "latest-run", run)
	unit := scenarioEvidence(t, mustChangeReview(t, root, ReviewSelection{}).
		Implementation.Specifications[0].Requirements[0].Scenarios[0], "unit")
	if unit.Execution != (ReviewExecution{Status: "passed", Freshness: "current", RunRevision: "latest-run"}) {
		t.Fatalf("execution without its own digest = %#v", unit.Execution)
	}

	plan := planReviewFixture(t)
	request := ReviewRequest{Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"}}
	reads := new(int)
	request.files = failingFiles{repoFiles: diskFiles{}, suffix: "design.md", after: 100, reads: reads}
	if _, err := ComposeReviewSnapshot(plan, request); err != nil {
		t.Fatal(err)
	}
	request.files = failingFiles{repoFiles: diskFiles{}, suffix: "design.md", after: *reads - 2, reads: new(int)}
	if _, err := ComposeReviewSnapshot(plan, request); err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("artifact read error = %v", err)
	}
}

func TestCatFileBatchParsingKeepsOnlyCompleteBlobs(t *testing.T) {
	paths := []string{"a.ts", "b.ts", "c.ts"}
	output := []byte("r:./a.ts missing\n" + "0123 blob 5\nhello\n" + "0456 blob 3\nhi")
	files := parseCatFileBatch(output, paths)
	if len(files) != 1 || string(files["b.ts"]) != "hello" {
		t.Fatalf("files = %q", files)
	}
	for _, malformed := range []string{"", "0123 blob\n", "0123 blob x\nabc\n", "0123 tree 3\nabc\n"} {
		if files := parseCatFileBatch([]byte(malformed), paths); len(files) != 0 {
			t.Fatalf("%q = %q", malformed, files)
		}
	}
	if files := revisionFiles(t.TempDir(), "HEAD", nil); len(files) != 0 {
		t.Fatalf("no paths = %q", files)
	}
	if files := revisionFiles(t.TempDir(), "HEAD", paths); len(files) != 0 {
		t.Fatalf("outside a repository = %q", files)
	}
}

func TestImplementationReviewPropagatesInputDigestFailures(t *testing.T) {
	root := reviewFixture(t)
	_, err := composeImplementationReview(reviewContext{
		root: root, files: failingFiles{repoFiles: diskFiles{}, suffix: "spec.md", after: 0, reads: new(int)},
	})
	if err == nil || !strings.Contains(err.Error(), "read failed") {
		t.Fatalf("input digest error = %v", err)
	}
}
