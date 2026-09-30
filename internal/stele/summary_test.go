package stele

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden pull request summaries")

// assertGolden compares a rendering with testdata/summary/<name>, or
// rewrites the file with -update.
func assertGolden(t *testing.T, name, content string) {
	t.Helper()
	path := filepath.Join("testdata", "summary", name)
	if *updateGolden {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != content {
		t.Fatalf("%s differs from the rendering:\n%s", path, content)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// summaryInput is a failed validate run of change "example": three
// unapproved plan entries and one failed test.
func summaryInput(root string) humanReportInput {
	selector := "rejects empty text"
	reason := "token=abc123 at https://example.com/x?sig=1"
	scenario := ScenarioReport{
		ID: "scn.demo.bbbbbbbbbbbb", Title: "Reject empty text",
		Source: Source{Path: "openspec/changes/example/specs/demo/spec.md", Line: 7},
		TestLinks: []Link{{
			Kind: "test", Path: "tests/demo.test.mts", Line: 20, Selector: &selector, State: "resolved",
		}},
		Execution: ExecutionState{State: "run", Outcome: "failed"},
		Evidence: []PlannedEvidence{
			{ID: "scn.demo.bbbbbbbbbbbb.unit", Level: "unit", Approval: "unapproved"},
			{ID: "scn.demo.bbbbbbbbbbbb.e2e", Level: "e2e", Approval: "unapproved"},
			{ID: "scn.demo.bbbbbbbbbbbb.integration", Level: "integration", Approval: "unapproved"},
		},
	}
	identity := func(id string) *string { return &id }
	diagnostics := make([]Diagnostic, 0, 3)
	for _, entry := range scenario.Evidence {
		diagnostics = append(diagnostics, Diagnostic{
			Code: "PLAN_UNAPPROVED", Severity: "error", Message: "unapproved", IdentityID: identity(entry.ID),
			Source: &scenario.Source,
		})
	}
	report := Report{
		Mode: "implementation", Verdict: "fail",
		Verdicts:   ReportVerdicts{Linkage: "fail", Execution: "failed", Overall: "fail"},
		Repository: RepositoryMetadata{Revision: "uncommitted"},
		Stages:     VerificationStages{Review: ReviewStage{Status: "not-reviewed"}},
		Summary:    ReportSummary{Requirements: 1, Scenarios: 1, LinkedRequirements: 1, LinkedScenarios: 1},
		Requirements: []RequirementReport{{
			ID: "req.demo.aaaaaaaaaaaa", Title: "Validate todos", Source: Source{Path: scenario.Source.Path, Line: 3},
			Linkage: "linked", Scenarios: []ScenarioReport{scenario},
		}},
		Diagnostics: diagnostics,
	}
	openSpec := true
	duration := 3 * time.Second
	return humanReportInput{
		command: "validate", scope: changeScope("example"), report: &report, testsRelevant: true,
		openSpec: &openSpec, duration: &duration,
		executions: []TestExecution{{
			Path: "tests/demo.test.mts", Selector: &selector, ScenarioIDs: []string{scenario.ID},
			EvidenceIDs: []string{"scn.demo.bbbbbbbbbbbb.unit"}, Outcome: "failed", Reason: &reason,
			InputDigest: "sha256:now",
			Attachments: []TestAttachment{{Name: "video", Path: "artifacts/secret-attachment.webm"}},
		}},
	}
}

func singleScopeSummary(scopes ...summaryScope) string {
	return renderSummary(summaryDocument{table: scopes, sections: scopes}, unlimitedSummary())
}

// @verifies scn.prsummary.53be7a503206.unit
func TestSummaryExplainsAFailedVerdict(t *testing.T) {
	summary := singleScopeSummary(newSummaryScope(t.TempDir(), summaryInput(t.TempDir())))
	assertOrdered(t, summary,
		"### Stele · change `example` · FAILED\n\n",
		"**FAILED** — plan approval (3 unapproved), test execution (1 failed test)\n",
		"Linkage **fail** · Tests **failed** · Plan **0 of 3 approved** · Human review **not reviewed**\n",
		"**Needs attention**\n\n",
		"- ✗ `PLAN_UNAPPROVED` ×3 — Planned evidence has no human approval yet.\n",
		"  - `scn.demo.bbbbbbbbbbbb.e2e` Reject empty text `openspec/changes/example/specs/demo/spec.md:7`\n",
		"- ✗ Test failed: rejects empty text — `tests/demo.test.mts:20` · `scn.demo.bbbbbbbbbbbb.unit`\n",
	)
}

// @verifies scn.prsummary.ab2dcab542ff.unit
func TestSummaryShowsEachScenariosEvidenceAndApproval(t *testing.T) {
	selector := "adds"
	scenario := ScenarioReport{
		ID: "scn.demo.bbbbbbbbbbbb", Execution: ExecutionState{Outcome: "stale"},
		TestLinks: []Link{
			{EvidenceID: "scn.demo.bbbbbbbbbbbb.integration", State: "resolved"},
			{EvidenceID: "scn.demo.bbbbbbbbbbbb.unit", State: "resolved", Selector: &selector},
		},
		Evidence: []PlannedEvidence{
			{ID: "scn.demo.bbbbbbbbbbbb.unit", Level: "unit", Approval: "approved"},
			{ID: "scn.demo.bbbbbbbbbbbb.e2e", Level: "e2e", Approval: "approved"},
			{ID: "scn.demo.bbbbbbbbbbbb.integration", Level: "integration", Approval: "unapproved"},
		},
	}
	executions := []TestExecution{
		{Path: "a", EvidenceIDs: []string{"scn.demo.bbbbbbbbbbbb.unit"}, Outcome: "passed", InputDigest: "sha256:now"},
		{Path: "b", EvidenceIDs: []string{"scn.demo.bbbbbbbbbbbb.e2e"}, Outcome: "failed", InputDigest: "sha256:old"},
		{Path: "c", EvidenceIDs: []string{"scn.demo.bbbbbbbbbbbb.unit"}, Outcome: "passed", InputDigest: "sha256:old"},
	}
	input := humanReportInput{executions: executions, freshness: digestFreshness(
		&Evidence{InputDigest: "sha256:now", Executions: executions}, "sha256:now")}
	statuses := evidenceStatuses(classifyTests(input, reportIndex{}))
	if approval := scenarioApproval(scenario.Evidence); approval != "2 of 3 approved" {
		t.Fatalf("approval = %q", approval)
	}
	if evidence := scenarioEvidenceStatus(scenario, statuses, "implementation"); evidence !=
		"unit stale · e2e stale · integration not run" {
		t.Fatalf("evidence = %q", evidence)
	}
	delete(statuses, "scn.demo.bbbbbbbbbbbb.unit")
	statuses["scn.demo.bbbbbbbbbbbb.unit"] = "passed"
	if evidence := scenarioEvidenceStatus(scenario, statuses, "implementation"); evidence !=
		"unit passed · e2e stale · integration not run" {
		t.Fatalf("evidence = %q", evidence)
	}
	scenario.TestLinks = nil
	scenario.Evidence[2].Target = "ios"
	if evidence := scenarioEvidenceStatus(scenario, statuses, "implementation"); evidence !=
		"unit passed · e2e stale · ios integration missing" {
		t.Fatalf("unanchored evidence = %q", evidence)
	}
	if evidence := scenarioEvidenceStatus(scenario, map[string]string{}, "proposal"); evidence !=
		"unit not run · e2e not run · ios integration not run" {
		t.Fatalf("proposal evidence = %q", evidence)
	}
	if evidence := scenarioEvidenceStatus(ScenarioReport{Execution: ExecutionState{Outcome: "not-run"}}, statuses,
		"implementation"); evidence != "not run" {
		t.Fatalf("evidence without a plan = %q", evidence)
	}
	for evidence, want := range map[string]string{"": "–", "approved": "approved", "stale": "stale"} {
		entries := []PlannedEvidence{}
		if evidence != "" {
			entries = []PlannedEvidence{{Approval: "approved"}, {Approval: evidence}}
		}
		if got := scenarioApproval(entries); got != want {
			t.Fatalf("approval of %q = %q, want %q", evidence, got, want)
		}
	}
}

// uiSummaryReport adds a UI scope with five captures, references, and a
// finding to a report.
func uiSummaryReport(report *Report) {
	references := map[string]string{"actual": "artifacts/ui/secret-actual.png"}
	finding := []UiFinding{{Code: "PIXELS", Message: "sentinel finding https://example.com/x?sig=1"}}
	report.Verdicts.UI = "failed"
	report.UI = &UiReportSection{Verdict: "failed", Scopes: []UiReportScope{{
		ID: "ui.demo.aaaaaaaaaaaa", Kind: "flow", Approval: "approved", Verdict: "failed",
		Captures: []UiReportCapture{
			{ID: "c1", State: "passed", References: references},
			{ID: "c2", State: "passed", References: references},
			{ID: "c3", State: "unavailable", Reason: "sentinel reason"},
			{ID: "c4", State: "failed", Findings: finding, References: references},
			{ID: "c5", State: "passed", References: references},
		},
	}}}
}

// @verifies scn.prsummary.8b286767c22d.unit
func TestSummaryCountsUICapturesWithoutMedia(t *testing.T) {
	input := summaryInput(t.TempDir())
	uiSummaryReport(input.report)
	summary := singleScopeSummary(newSummaryScope(t.TempDir(), input))
	assertOrdered(t, summary, "UI **failed**",
		"- ✗ 1 failed UI capture\n",
		"**UI scopes**\n\n- `ui.demo.aaaaaaaaaaaa` flow · mapping approved · failed · "+
			"3 passed · 1 failed · 1 unavailable\n")
	for _, leaked := range []string{"secret-actual", ".png", "sentinel", "PIXELS", "https"} {
		if strings.Contains(summary, leaked) {
			t.Fatalf("the summary contains %q:\n%s", leaked, summary)
		}
	}
	if summaryUI(nil) != nil || failedCaptures(nil) != 0 {
		t.Fatal("a report without UI has UI lines")
	}
}

// staleReviewFixture is a passing change "example" with a stale implementation
// review decision that carries a note.
func staleReviewFixture(t *testing.T) string {
	t.Helper()
	root := allScopesFixture(t)
	record, err := json.Marshal(ReviewRecord{SchemaVersion: 1, Decisions: []ReviewDecision{{
		Phase: "implementation", Scope: ReviewScope{Kind: "change", ID: "example"}, Reviewer: "Ann",
		Date: "2026-09-30", Decision: "approved", Note: "note-sentinel", Digest: "sha256:old",
		Revision: "abcdef1234567890abcdef",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "artifacts/review.json", string(record))
	return root
}

// @verifies scn.prsummary.2978c6135fe4.unit
func TestSummaryShowsAStaleHumanReview(t *testing.T) {
	root := staleReviewFixture(t)
	code, _, stderr := runCommand(t, "verify", "--change", "example", "--root", root, "--summary-file", "stale.md")
	if code != 0 {
		t.Fatalf("verify = %d, %q", code, stderr)
	}
	stale := readText(t, filepath.Join(root, "stale.md"))
	assertOrdered(t, stale, "### Stele · change `example` · PASSED\n\n**PASSED**",
		"Human review **stale** at `abcdef123456`", "- ! Human review stale\n")
	if err := os.Remove(filepath.Join(root, "artifacts", "review.json")); err != nil {
		t.Fatal(err)
	}
	runCommand(t, "verify", "--change", "example", "--root", root, "--summary-file", "fresh.md")
	fresh := readText(t, filepath.Join(root, "fresh.md"))
	firstLines := func(summary string) string { return strings.Join(strings.SplitN(summary, "\n", 4)[:3], "\n") }
	if firstLines(stale) != firstLines(fresh) || !strings.Contains(fresh, "Human review **not reviewed**") {
		t.Fatalf("the review changed the verdict:\n%s\n---\n%s", stale, fresh)
	}
	input := summaryInput(t.TempDir())
	input.report.Stages.Review.Status = "changes-requested"
	empty := ""
	input.report.Stages.Review.ReviewedRevision = &empty
	summary := singleScopeSummary(newSummaryScope(t.TempDir(), input))
	if !strings.Contains(summary, "Human review **changes requested**\n") ||
		!strings.Contains(summary, "- ! Human review changes requested\n") {
		t.Fatalf("changes requested:\n%s", summary)
	}
}

// @verifies scn.prsummary.54064b7af02a.unit
func TestSummaryLeavesOutTextThatMayCarrySecrets(t *testing.T) {
	input := summaryInput(t.TempDir())
	uiSummaryReport(input.report)
	summary := singleScopeSummary(newSummaryScope(t.TempDir(), input))
	root := staleReviewFixture(t)
	runCommand(t, "verify", "--change", "example", "--root", root, "--summary-file", "summary.md")
	summary += readText(t, filepath.Join(root, "summary.md"))
	for _, leaked := range []string{
		"token=abc123", "abc123", "https", "example.com", "sig=1", "secret-attachment", "secret-actual",
		"sentinel", "note-sentinel", "Ann",
	} {
		if strings.Contains(summary, leaked) {
			t.Fatalf("the summary contains %q:\n%s", leaked, summary)
		}
	}
	assertOrdered(t, summary, "Test failed: rejects empty text — `tests/demo.test.mts:20` · "+
		"`scn.demo.bbbbbbbbbbbb.unit`")
}

// @verifies scn.prsummary.1a9ee35e170b.unit
func TestSummaryIsIdenticalForIdenticalInputs(t *testing.T) {
	first := summaryInput(t.TempDir())
	second := summaryInput(t.TempDir())
	later := 42 * time.Minute
	second.duration = &later
	second.executions = append(second.executions, TestExecution{
		Path: "tests/a.test.mts", EvidenceIDs: []string{"scn.demo.bbbbbbbbbbbb.e2e"}, Outcome: "passed",
		InputDigest: "sha256:old",
	})
	first.executions = append([]TestExecution{second.executions[1]}, first.executions...)
	diagnostics := second.report.Diagnostics
	diagnostics[0], diagnostics[2] = diagnostics[2], diagnostics[0]
	render := func(input humanReportInput) string {
		return singleScopeSummary(newSummaryScope(t.TempDir(), input))
	}
	one, two := render(first), render(second)
	if one != two {
		t.Fatalf("the summaries differ:\n%s\n---\n%s", one, two)
	}
	if regexp.MustCompile(`\d+\.\ds|42m`).MatchString(one) {
		t.Fatalf("the summary contains a duration:\n%s", one)
	}
}

// @verifies scn.prsummary.f561d62ea0be.unit
func TestSummaryShowsNoDeltaForTheCurrentSpecifications(t *testing.T) {
	root := allScopesFixture(t)
	recordTests(t)
	code, _, stderr := runCommand(t, "validate", "--specs", "--root", root, "--summary-file", "summary.md")
	if code != 0 {
		t.Fatalf("validate --specs = %d, %q", code, stderr)
	}
	summary := readText(t, filepath.Join(root, "summary.md"))
	assertOrdered(t, summary, "### Stele · current specifications · PASSED\n",
		"**Capabilities**\n\n- **demo** · 1 requirement · 1 scenario · 1 passed\n")
	for _, mark := range []string{"`+`", "`~`", "`=`", "`−`", "Behavior delta"} {
		if strings.Contains(summary, mark) {
			t.Fatalf("the current specifications show %s:\n%s", mark, summary)
		}
	}
}

// @verifies scn.prsummary.fcfb242e6ee7.unit
func TestSummaryListsRemovedBehaviorAsBreaking(t *testing.T) {
	root := deltaFixture(t)
	runCommand(t, "verify", "--change", "example", "--root", root, "--summary-file", "summary.md")
	summary := readText(t, filepath.Join(root, "summary.md"))
	assertOrdered(t, summary, "**Needs attention**\n\n"+
		"- **Breaking:** removes scenario B3 `scn.demo.b3b3b3b3b3b3` of requirement B\n"+
		"- **Breaking:** removes requirement C `req.demo.cccccccccccc`\n",
		"**Behavior delta**")
}

func TestSummaryAttentionWithoutIdentitiesAndNames(t *testing.T) {
	items := []problemItem{{location: "a.md:1"}, {id: "req.a.aaaaaaaaaaaa", title: "T"}, {}, {}, {}, {}, {}}
	human := humanReport{groups: []problemGroup{{code: "SPEC_X", severity: "warning", meaning: "m", items: items}}}
	tests := testSummary{
		failed: []TestExecution{{Path: "tests/a.test.mts"}},
		stale:  []TestExecution{{Path: "b"}, {Path: "c"}}, lines: map[string]int{},
	}
	entries := summaryAttention(nil, human, tests, Report{})
	got := make([]string, 0)
	for _, entry := range entries {
		got = append(got, entry.text)
		got = append(got, entry.items...)
	}
	want := []string{
		"! `SPEC_X` ×7 — m", "`a.md:1`", "`req.a.aaaaaaaaaaaa` T", "", "", "", "… 2 more",
		"✗ Test failed: (no exact test name) — `tests/a.test.mts`",
		"! 2 stale tests; run `stele test` to refresh the evidence",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("attention =\n%s", strings.Join(got, "\n"))
	}
}

func TestSummaryStatusAndRevision(t *testing.T) {
	revision := "0123456789abcdef"
	status := summaryStatus(Report{
		Verdicts: ReportVerdicts{Linkage: "pass", Execution: "not-run"},
		Stages:   VerificationStages{Review: ReviewStage{Status: "approved", ReviewedRevision: &revision}},
	})
	if strings.Join(status, " · ") != "Linkage **pass** · Tests **not run** · Human review **approved** at "+
		"`0123456789ab`" || shortRevision("abc") != "abc" {
		t.Fatalf("status = %q", status)
	}
}

func TestStepSummaryAppendsWithinTheLimit(t *testing.T) {
	directory := t.TempDir()
	var stderr bytes.Buffer
	path := filepath.Join(directory, "new.md")
	appendStepSummary(path, "full\n", "verdicts\n", &stderr)
	appendStepSummary(path, "again\n", "verdicts\n", &stderr)
	if content := readText(t, path); content != "full\n\nagain\n" || stderr.Len() != 0 {
		t.Fatalf("step summary = %q, %q", content, stderr.String())
	}
	appendStepSummary(directory, "full\n", "verdicts\n", &stderr)
	if !strings.Contains(stderr.String(), "stele: warning: cannot write the step summary") {
		t.Fatalf("unwritable step summary: %q", stderr.String())
	}
}
