package stele

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInvalidReviewRecordIsNeverSilentlyReplaced(t *testing.T) {
	for _, test := range []struct {
		name, content, want string
	}{
		{"malformed", "{not-json\n", "invalid"},
		{"future schema", "{\"schemaVersion\":99,\"decisions\":[]}\n", "unsupported review record schema version 99"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := reviewFixture(t)
			review := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}}
			before, err := ComposeReviewSnapshot(root, review)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, defaultReviewRecordPath)
			writeFixture(t, root, defaultReviewRecordPath, test.content)
			original := []byte(test.content)
			if _, err := ComposeReviewSnapshot(root, review); err == nil || !strings.Contains(err.Error(), test.want) ||
				!bytes.Equal(readReviewBytes(t, path), original) {
				t.Fatalf("snapshot error = %v", err)
			}
			_, err = RecordReviewDecision(RecordReviewRequest{
				Root: root, Review: review, Reviewer: "Jens",
				Decision: "approved", ExpectedDigest: before.Digest,
			})
			if err == nil || !bytes.Equal(readReviewBytes(t, path), original) {
				t.Fatalf("mutation error = %v; record changed", err)
			}
			verification := verifyRequest{root: root, scope: changeScope("example"), mode: "implementation"}
			if _, err = verifyScope(verification); err == nil {
				t.Fatal("verification silently ignored the invalid review record")
			}
			if !bytes.Equal(readReviewBytes(t, path), original) {
				t.Fatal("verification changed the invalid review record")
			}
		})
	}
}

func readReviewBytes(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func recordDecision(t *testing.T, root string, selection ReviewSelection, decision string) ReviewSnapshotV1 {
	t.Helper()
	review := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}, Selection: selection}
	snapshot, err := ComposeReviewSnapshot(root, review)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := RecordReviewDecision(RecordReviewRequest{
		Root: root, Review: review, Reviewer: "Jens", Decision: decision, Note: "reviewed",
		ExpectedDigest: snapshot.Digest, Date: "2026-09-19T10:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	return updated
}

// @verifies scn.reviewservice.ca2ce4c5180c.unit
func TestCurrentChangeReviewIsPersistedAndProjectedIntoReport(t *testing.T) {
	root := reviewFixture(t)
	updated := recordDecision(t, root, ReviewSelection{}, "approved")
	if updated.HumanReview.Status != "approved" || updated.HumanReview.Decision == nil ||
		updated.HumanReview.Decision.Reviewer != "Jens" {
		t.Fatalf("human review = %#v", updated.HumanReview)
	}
	var record ReviewRecord
	if !readJSON(filepath.Join(root, defaultReviewRecordPath), &record) || len(record.Decisions) != 1 {
		t.Fatalf("record = %#v", record)
	}
	report := verifyFixture(t, root, "implementation")
	if report.Stages.Review.Status != "approved" {
		t.Fatalf("report review = %#v", report.Stages.Review)
	}
}

// @verifies scn.reviewservice.359322ee3081.unit
func TestStaleReviewDecisionIsRejectedWithoutWriting(t *testing.T) {
	root := reviewFixture(t)
	review := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}}
	snapshot, err := ComposeReviewSnapshot(root, review)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// newer\n")
	_, err = RecordReviewDecision(RecordReviewRequest{
		Root: root, Review: review, Reviewer: "Jens",
		Decision: "approved", ExpectedDigest: snapshot.Digest,
	})
	var conflict *ReviewConflict
	if !errors.As(err, &conflict) || conflict.CurrentDigest == snapshot.Digest {
		t.Fatalf("stale decision error = %v", err)
	}
	if fileExists(filepath.Join(root, defaultReviewRecordPath)) {
		t.Fatal("stale decision wrote a review record")
	}
}

// @verifies scn.reviewservice.c2aca226a7c3.unit
func TestScenarioChangesRequestedRemainsNarrowAndDoesNotChangeVerdicts(t *testing.T) {
	root := reviewFixture(t)
	before := verifyFixture(t, root, "implementation")
	updated := recordDecision(t, root, ReviewSelection{ScenarioID: evidenceScenarioID}, "changes-requested")
	if updated.HumanReview.Status != "changes-requested" || updated.HumanReview.Decision.Note != "reviewed" {
		t.Fatalf("scenario review = %#v", updated.HumanReview)
	}
	full, err := changeReview(root, ReviewSelection{})
	if err != nil {
		t.Fatal(err)
	}
	if full.HumanReview.Status != "not-reviewed" ||
		full.Implementation.Specifications[0].Requirements[0].Scenarios[0].HumanReview.Status != "changes-requested" {
		t.Fatalf("narrow projection = %#v", full)
	}
	after := verifyFixture(t, root, "implementation")
	if after.Stages.Review.Status != "not-reviewed" || after.Verdicts != before.Verdicts {
		t.Fatalf("review altered deterministic report: before=%#v after=%#v", before.Verdicts, after)
	}
}

// @verifies scn.reviewservice.8edfa7db35c4.unit
func TestHumanApprovalBecomesStaleAfterReviewedInputChanges(t *testing.T) {
	root := reviewFixture(t)
	recordDecision(t, root, ReviewSelection{}, "approved")
	mutations := []struct{ name, path, suffix string }{
		{"specification", "openspec/changes/example/specs/demo/spec.md", "\n<!-- changed -->\n"},
		{"plan", "openspec/changes/example/linkage-plan.json", " \n"},
		{"implementation", "src/demo.mts", "\n// changed\n"},
		{"test", "tests/value.test.mts", "\n// changed\n"},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			original := ""
			if fileExists(filepath.Join(root, mutation.path)) {
				original = readTestFile(t, root, mutation.path)
			}
			writeFixture(t, root, mutation.path, original+mutation.suffix)
			snapshot, err := changeReview(root, ReviewSelection{})
			if err != nil {
				t.Fatal(err)
			}
			if snapshot.HumanReview.Status != "stale" || snapshot.HumanReview.Decision == nil {
				t.Fatalf("state = %#v", snapshot.HumanReview)
			}
			if report := verifyFixture(t, root, "implementation"); report.Stages.Review.Status != "stale" {
				t.Fatalf("report review = %#v", report.Stages.Review)
			}
			writeFixture(t, root, mutation.path, original)
		})
	}
	t.Run("execution", func(t *testing.T) {
		current, err := changeReview(root, ReviewSelection{})
		if err != nil {
			t.Fatal(err)
		}
		selector := "returns the value"
		evidence := Evidence{
			SchemaVersion: 3, InputDigest: current.Repository.InputDigest,
			Executions: []TestExecution{{
				Path: "tests/value.test.mts", Selector: &selector,
				Outcome: "passed", InputDigest: current.Repository.InputDigest,
			}},
		}
		if err := writeJSON(filepath.Join(root, defaultEvidencePath), evidence); err != nil {
			t.Fatal(err)
		}
		snapshot, err := changeReview(root, ReviewSelection{})
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.HumanReview.Status != "stale" {
			t.Fatalf("state = %#v", snapshot.HumanReview)
		}
	})
}

func TestRecordReviewDecisionValidatesAndPreservesFailures(t *testing.T) {
	for _, test := range []struct {
		name, reviewer, decision, want string
	}{
		{"reviewer", " \n", "approved", "reviewer is required"},
		{"decision", "Jens", "rejected", "unknown review decision"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := RecordReviewDecision(RecordReviewRequest{Reviewer: test.reviewer, Decision: test.decision})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v", err)
			}
		})
	}

	root := reviewFixture(t)
	review := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}}
	snapshot, err := ComposeReviewSnapshot(root, review)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("record read", func(t *testing.T) {
		reads := new(int)
		files := failingFiles{
			repoFiles: diskFiles{}, suffix: defaultReviewRecordPath, after: 1, reads: reads,
		}
		_, recordErr := RecordReviewDecision(RecordReviewRequest{
			Root: root, Review: ReviewRequest{Scope: review.Scope, files: files},
			Reviewer: "Jens", Decision: "approved", ExpectedDigest: snapshot.Digest,
		})
		if recordErr == nil || !strings.Contains(recordErr.Error(), "read failed") {
			t.Fatalf("error = %v", recordErr)
		}
	})

	t.Run("record write", func(t *testing.T) {
		original := writeReviewRecord
		t.Cleanup(func() { writeReviewRecord = original })
		writeReviewRecord = func(string, any) error { return errors.New("write failed") }
		_, recordErr := RecordReviewDecision(RecordReviewRequest{
			Root: root, Review: review, Reviewer: "Jens", Decision: "approved",
			ExpectedDigest: snapshot.Digest,
		})
		if recordErr == nil || !strings.Contains(recordErr.Error(), "write failed") {
			t.Fatalf("error = %v", recordErr)
		}
	})
}

func TestReviewRecordDefaultsAndReadEdgeCases(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, defaultReviewRecordPath, `{"schemaVersion":1}`)
	record, err := newLocalReviewRecordStore(diskFiles{}, root).Read()
	if err != nil || record.Decisions == nil || len(record.Decisions) != 0 {
		t.Fatalf("record = %#v, %v", record, err)
	}
	reads := new(int)
	_, err = newLocalReviewRecordStore(failingFiles{
		repoFiles: diskFiles{}, suffix: defaultReviewRecordPath, after: 0, reads: reads,
	}, root).Read()
	if err == nil || !strings.Contains(err.Error(), "read ") {
		t.Fatalf("read error = %v", err)
	}

	if err := os.Remove(filepath.Join(root, defaultReviewRecordPath)); err != nil {
		t.Fatal(err)
	}
	review := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}}
	snapshot, err := ComposeReviewSnapshot(root, review)
	if err != nil {
		t.Fatal(err)
	}
	_, err = RecordReviewDecision(RecordReviewRequest{
		Root: root, Review: review, Reviewer: " Jens ", Decision: "approved",
		ExpectedDigest: snapshot.Digest,
	})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := newLocalReviewRecordStore(diskFiles{}, root).Read()
	if err != nil || len(stored.Decisions) != 1 {
		t.Fatalf("stored record = %#v, %v", stored, err)
	}
	decision := stored.Decisions[0]
	if decision.Reviewer != "Jens" {
		t.Fatalf("reviewer = %q", decision.Reviewer)
	}
	if _, err := time.Parse(time.RFC3339, decision.Date); err != nil {
		t.Fatalf("default date = %q: %v", decision.Date, err)
	}
}

func TestReportProjectsReviewedRevisionAndIgnoresSpecifications(t *testing.T) {
	root := reviewFixture(t)
	review := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}}
	snapshot, err := ComposeReviewSnapshot(root, review)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, defaultReviewRecordPath,
		`{"schemaVersion":1,"decisions":[{"phase":"implementation","scope":{"kind":"change","id":"example"},`+
			`"reviewer":"Jens","date":"2026-09-19","decision":"approved",`+
			`"snapshotDigest":"`+snapshot.Digest+`","revision":"abc123"}]}`)
	report := verifyFixture(t, root, "implementation")
	if report.Stages.Review.ReviewedRevision == nil || *report.Stages.Review.ReviewedRevision != "abc123" {
		t.Fatalf("review stage = %#v", report.Stages.Review)
	}
	unchanged := Report{Stages: VerificationStages{Review: ReviewStage{Status: "not-reviewed"}}}
	if err := projectReportReview(root, verificationScope{currentSpecs: true}, &unchanged); err != nil ||
		unchanged.Stages.Review.Status != "not-reviewed" {
		t.Fatalf("specification review = %#v, %v", unchanged.Stages.Review, err)
	}
}

func TestReviewSpecificationFilterSkipsOtherPaths(t *testing.T) {
	specifications := []ReviewSpecification{
		{Path: "one.md", Requirements: []ReviewRequirement{{ID: "req.one"}}},
		{Path: "two.md", Requirements: []ReviewRequirement{{ID: "req.two"}}},
	}
	filtered := filterReviewSpecifications(specifications, ReviewSelection{Path: "two.md"})
	if len(filtered) != 1 || filtered[0].Path != "two.md" {
		t.Fatalf("filtered = %#v", filtered)
	}
}

// @verifies scn.reviewservice.e3029424031e.unit
func TestPlanDecisionKeepsSuggestionsDistinctFromPlanApproval(t *testing.T) {
	root := planReviewFixture(t)
	planBefore := readTestFile(t, root, changePlanPath)
	reportBefore := verifyFixture(t, root, "implementation")
	plan := planReview(t, root, ReviewSelection{})
	review := ReviewRequest{Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"}}
	updated, err := RecordReviewDecision(RecordReviewRequest{
		Root: root, Review: review, Reviewer: "Jens", Decision: "approved", ExpectedDigest: plan.Digest,
		Date: "2026-09-22T10:00:00Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.HumanReview.Status != "approved" || updated.HumanReview.Decision.Phase != reviewPhasePlan {
		t.Fatalf("plan review = %#v", updated.HumanReview)
	}
	pending := 0
	for _, item := range updated.Plan.Entries {
		if item.Approval != "approved" {
			pending++
			if !item.Suggestion || item.ApprovalRecord != nil {
				t.Fatalf("a pending entry lost its suggestion label: %#v", item)
			}
		}
	}
	if pending != 3 || updated.Status.PlanApproval != "unapproved" {
		t.Fatalf("pending entries = %d, plan approval = %q", pending, updated.Status.PlanApproval)
	}
	if readTestFile(t, root, changePlanPath) != planBefore {
		t.Fatal("a plan-phase decision wrote the linkage plan")
	}
	implementation := mustChangeReview(t, root, ReviewSelection{})
	if implementation.HumanReview.Status != "not-reviewed" {
		t.Fatalf("implementation review = %#v", implementation.HumanReview)
	}
	reportAfter := verifyFixture(t, root, "implementation")
	if reportAfter.Stages.Review.Status != "not-reviewed" || reportAfter.Verdicts != reportBefore.Verdicts {
		t.Fatalf("report review = %#v", reportAfter.Stages.Review)
	}
	// A plan-phase digest can never authorize an implementation-phase decision.
	_, err = RecordReviewDecision(RecordReviewRequest{
		Root: root, Review: ReviewRequest{Scope: review.Scope}, Reviewer: "Jens", Decision: "approved",
		ExpectedDigest: plan.Digest,
	})
	var conflict *ReviewConflict
	if !errors.As(err, &conflict) || conflict.CurrentDigest != implementation.Digest {
		t.Fatalf("cross-phase decision error = %v", err)
	}
}

func TestReportProjectsOnlyCurrentChangeLevelImplementationApproval(t *testing.T) {
	root := reviewFixture(t)
	recordDecision(t, root, ReviewSelection{RequirementID: "req.demo.aaaaaaaaaaaa"}, "approved")
	if report := verifyFixture(t, root, "implementation"); report.Stages.Review.Status != "not-reviewed" {
		t.Fatalf("a narrow approval signed off the change: %#v", report.Stages.Review)
	}
	recordDecision(t, root, ReviewSelection{}, "changes-requested")
	if report := verifyFixture(t, root, "implementation"); report.Stages.Review.Status != "changes-requested" {
		t.Fatalf("requested changes = %#v", report.Stages.Review)
	}
	recordDecision(t, root, ReviewSelection{}, "approved")
	requirement := mustChangeReview(t, root, ReviewSelection{}).Implementation.Specifications[0].Requirements[0]
	if requirement.HumanReview.Status != "approved" || len(requirement.HumanReview.History) != 1 {
		t.Fatalf("requirement review = %#v", requirement.HumanReview)
	}
	if report := verifyFixture(t, root, "implementation"); report.Stages.Review.Status != "approved" {
		t.Fatalf("change approval = %#v", report.Stages.Review)
	}
	history := mustChangeReview(t, root, ReviewSelection{}).HumanReview.History
	if len(history) != 2 || history[0].Decision != "changes-requested" || history[1].Decision != "approved" {
		t.Fatalf("history = %#v", history)
	}
}
