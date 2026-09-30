package stele

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRunVerificationResolvesPlannedAnchors(t *testing.T) {
	root := completeFixture(t, false)
	report, err := RunVerification(root, "example", "implementation", "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdicts.Linkage != "pass" || report.Summary.LinkedRequirements != 1 ||
		report.Summary.LinkedScenarios != 1 {
		t.Fatalf("unexpected report: %#v", report)
	}
}

// @verifies scn.verify.c4db6a432869.unit
func TestRunVerificationRejectsMismatchedTarget(t *testing.T) {
	root := completeFixture(t, false)
	plan := `{"requirements":{"req.demo.aaaaaaaaaaaa":"src/demo.mts#wrong"},` +
		`"scenarios":{"scn.demo.bbbbbbbbbbbb":"tests/demo.test.mts#wrong"}}`
	writeFixture(t, root, "artifacts/linkage-plan.json", plan)
	report, err := RunVerification(root, "example", "implementation", "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdicts.Linkage != "fail" || !hasDiagnostic(report.Diagnostics, "LINK_TARGET_MISMATCH") {
		t.Fatalf("expected target mismatch, got %#v", report.Diagnostics)
	}
}

func TestRunVerificationLoadsExistingEvidence(t *testing.T) {
	root := completeFixture(t, false)
	digest, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	evidence := recordedNow(t, root, Evidence{
		InputDigest:    digest,
		TestedRevision: "tested",
		Scenarios: []ScenarioOutcome{
			{ID: "scn.demo.bbbbbbbbbbbb", Outcome: "passed"},
		},
	})
	if err := writeJSON(filepath.Join(root, "artifacts", "test-results.json"), evidence); err != nil {
		t.Fatal(err)
	}
	report, err := RunVerification(root, "example", "implementation", "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.PassedScenarios != 1 || report.Stages.Execution.Status != "passed" {
		t.Fatalf("existing evidence was not loaded: %#v", report)
	}
}

func TestRunVerificationReportsMissingAndInvalidLinks(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", `### Requirement: Demo
Verification-ID: req.demo.aaaaaaaaaaaa
#### Scenario: Works
Verification-ID: scn.demo.bbbbbbbbbbbb
`)
	writeFixture(t, root, "src/demo.mts", `// @implements req.demo.aaaaaaaaaaaa
if (unresolved) start();
// @implements scn.demo.bbbbbbbbbbbb
function wrongKind() {}
// @implements req.demo.cccccccccccc
function dangling() {}
`)
	writeFixture(t, root, "tests/demo.test.mts", `// @verifies req.demo.aaaaaaaaaaaa
test("wrong kind", () => {});
`)
	report, err := RunVerification(root, "example", "implementation", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"ANCHOR_DANGLING", "ANCHOR_KIND", "ANCHOR_TARGET_MISSING", "LINK_TEST_MISSING"} {
		if !hasDiagnostic(report.Diagnostics, code) {
			t.Errorf("missing %s in %#v", code, report.Diagnostics)
		}
	}
	if report.Verdicts.Linkage != "fail" || report.Stages.Linkage.Status != "fail" {
		t.Fatalf("unexpected failure report: %#v", report)
	}
}

// @verifies scn.verify.14c6b4fe39bc.unit
func TestRunVerificationProposalPlans(t *testing.T) {
	root := completeFixture(t, false)
	writeFixture(t, root, "artifacts/linkage-plan.json", `{"requirements":{},"scenarios":{}}`)
	report, err := RunVerification(root, "example", "proposal", "")
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnostic(report.Diagnostics, "PLAN_CODE_MISSING") ||
		!hasDiagnostic(report.Diagnostics, "PLAN_TEST_MISSING") {
		t.Fatalf("expected missing plan diagnostics: %#v", report.Diagnostics)
	}
	if report.Requirements[0].Linkage != "missing" || report.Requirements[0].Scenarios[0].Linkage != "missing" {
		t.Fatalf("expected missing proposal linkage: %#v", report.Requirements)
	}

	plan := `{"requirements":{"req.demo.aaaaaaaaaaaa":"future.ts#value"},` +
		`"scenarios":{"scn.demo.bbbbbbbbbbbb":"future.test.ts#returns value"}}`
	writeFixture(t, root, "artifacts/linkage-plan.json", plan)
	report, err = RunVerification(root, "example", "proposal", "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdicts.Linkage != "pass" ||
		report.Stages.Linkage.Status != "planned" ||
		report.Requirements[0].Linkage != "planned" ||
		report.Requirements[0].Scenarios[0].Linkage != "planned" {
		t.Fatalf("unexpected planned report: %#v", report)
	}
}

func TestRunVerificationReturnsDependencyAndOutputErrors(t *testing.T) {
	t.Run("spec", func(t *testing.T) {
		root := fixtureRoot(t)
		writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", string(make([]byte, 70_000)))
		if _, err := RunVerification(root, "example", "implementation", ""); err == nil {
			t.Fatal("expected spec error")
		}
	})
	t.Run("anchor", func(t *testing.T) {
		root := fixtureRoot(t)
		writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", "### Requirement: Demo\n")
		if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, "missing.ts"), filepath.Join(root, "src", "broken.ts")); err != nil {
			t.Fatal(err)
		}
		if _, err := RunVerification(root, "example", "implementation", ""); err == nil {
			t.Fatal("expected anchor error")
		}
	})
	t.Run("digest", func(t *testing.T) {
		root := fixtureRoot(t)
		writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", "### Requirement: Demo\n")
		writeFixture(t, root, "stele.config.json", `{"inputs":[{"tests":["**"],"files":["/etc/**"]}]}`)
		if _, err := RunVerification(root, "example", "implementation", ""); err == nil {
			t.Fatal("expected an inputs error")
		}
	})
	t.Run("report", func(t *testing.T) {
		root := completeFixture(t, false)
		writeFixture(t, root, "blocked", "file")
		if _, err := RunVerification(root, "example", "implementation", "blocked/report.json"); err == nil {
			t.Fatal("expected report write error")
		}
	})
	t.Run("absolute report", func(t *testing.T) {
		root := completeFixture(t, false)
		reportPath := filepath.Join(root, "elsewhere", "report.json")
		if _, err := RunVerification(root, "example", "implementation", reportPath); err != nil {
			t.Fatal(err)
		}
		if !fileExists(reportPath) {
			t.Fatal("absolute report was not written")
		}
	})
}

// @verifies scn.execution.a70f24b45cfe.unit
func TestBuildReportTracksEvidenceAndDiagnostics(t *testing.T) {
	req := Requirement{
		ID:     "req.demo.aaaaaaaaaaaa",
		Title:  "Demo",
		Source: Source{Path: "spec.md", Line: 1},
		Scenarios: []Scenario{
			{ID: "scn.demo.bbbbbbbbbbbb", Title: "Works", Source: Source{Path: "spec.md", Line: 2}},
		},
	}
	parsed := ParsedSpecs{
		Requirements: []Requirement{req},
		Diagnostics:  []Diagnostic{{Code: "SHAPE", Severity: "error"}},
	}
	selector, line := "demo", 2
	anchors := []Anchor{{ID: req.ID, Kind: "code", Path: "src/demo.go", Selector: &selector, DeclarationLine: &line}}
	diagnostics := []Diagnostic{{Code: "WARN", Severity: "warning"}}

	current := &Evidence{
		InputDigest:    "digest",
		TestedRevision: "abc",
		Scenarios: []ScenarioOutcome{
			{ID: req.Scenarios[0].ID, Outcome: "passed"},
		},
	}
	report := BuildReport(
		t.TempDir(),
		"example",
		"implementation",
		"digest",
		parsed,
		anchors,
		LinkagePlan{},
		diagnostics,
		current,
	)
	if report.Stages.Proposal.Status != "fail" ||
		report.Summary.Warnings != 1 ||
		report.Summary.PassedScenarios != 1 ||
		report.Stages.Execution.Status != "passed" ||
		report.Requirements[0].Scenarios[0].Linkage != "missing" {
		t.Fatalf("unexpected current report: %#v", report)
	}

	stale := BuildReport(
		t.TempDir(),
		"example",
		"implementation",
		"new",
		ParsedSpecs{Requirements: []Requirement{req}},
		nil,
		LinkagePlan{},
		[]Diagnostic{{Severity: "error"}},
		current,
	)
	if stale.Verdicts.Linkage != "fail" ||
		stale.Stages.Execution.Status != "stale" ||
		stale.Requirements[0].Linkage != "missing" {
		t.Fatalf("unexpected stale report: %#v", stale)
	}
	failed := BuildReport(
		t.TempDir(),
		"example",
		"implementation",
		"digest",
		ParsedSpecs{Requirements: []Requirement{req}},
		nil,
		LinkagePlan{},
		nil,
		&Evidence{
			InputDigest: "digest",
			Scenarios: []ScenarioOutcome{
				{ID: req.Scenarios[0].ID, Outcome: "failed"},
			},
		},
	)
	if failed.Stages.Execution.Status != "failed" {
		t.Fatalf("unexpected failed report: %#v", failed)
	}
}

func TestVerificationHelpers(t *testing.T) {
	if path, selector := plannedTarget("src/demo.go"); path != "src/demo.go" || selector != "" {
		t.Fatalf("plannedTarget without selector = %q, %q", path, selector)
	}
	for _, test := range []struct {
		outcomes []string
		want     string
	}{
		{[]string{"passed", "passed"}, "passed"},
		{[]string{"passed", "failed"}, "failed"},
		{[]string{"stale"}, "stale"},
		{nil, "not-run"},
	} {
		if got := aggregateExecution(test.outcomes); got != test.want {
			t.Fatalf("aggregateExecution(%v) = %q", test.outcomes, got)
		}
	}
	if !every(nil, "passed") {
		t.Fatal("every on empty slice should be true")
	}

	root := fixtureRoot(t)
	writeFixture(t, root, "parent", "file")
	if err := writeJSON(filepath.Join(root, "parent", "result.json"), struct{}{}); err == nil {
		t.Fatal("expected directory creation error")
	}
	directoryTarget := filepath.Join(root, "directory.json")
	if err := os.Mkdir(directoryTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(directoryTarget, struct{}{}); err == nil {
		t.Fatal("expected file write error")
	}
	originalMarshal := marshalJSON
	t.Cleanup(func() { marshalJSON = originalMarshal })
	marshalJSON = func(any, string, string) ([]byte, error) { return nil, errors.New("marshal failed") }
	if err := writeJSON(filepath.Join(root, "result.json"), make(chan int)); err == nil {
		t.Fatal("expected marshal error")
	}
}

func TestGitState(t *testing.T) {
	root := fixtureRoot(t)
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	git := filepath.Join(bin, "git")
	writeScript := func(content string) {
		t.Helper()
		if err := os.WriteFile(git, []byte("#!/bin/sh\n"+content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	writeScript("exit 1\n")
	if revision, dirty := gitState(root); revision != "uncommitted" || !dirty {
		t.Fatalf("failed git state = %q, %v", revision, dirty)
	}
	writeScript("if [ \"$1\" = rev-parse ]; then echo abc; exit 0; fi\necho changed\n")
	if revision, dirty := gitState(root); revision != "abc" || !dirty {
		t.Fatalf("dirty git state = %q, %v", revision, dirty)
	}
	writeScript("if [ \"$1\" = rev-parse ]; then echo abc; exit 0; fi\nexit 1\n")
	if revision, dirty := gitState(root); revision != "abc" || !dirty {
		t.Fatalf("status error state = %q, %v", revision, dirty)
	}
	writeScript("if [ \"$1\" = rev-parse ]; then echo abc; fi\n")
	if revision, dirty := gitState(root); revision != "abc" || dirty {
		t.Fatalf("clean git state = %q, %v", revision, dirty)
	}
}

func TestDeterministicReportBytesAreIdentical(t *testing.T) {
	root := completeFixture(t, false)
	first, err := RunVerification(root, "example", "implementation", "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := RunVerification(root, "example", "implementation", "")
	if err != nil {
		t.Fatal(err)
	}
	firstBytes, _ := MarshalDeterministic(first)
	secondBytes, _ := MarshalDeterministic(second)
	if !bytes.Equal(firstBytes, secondBytes) {
		t.Fatalf("deterministic reports differ")
	}
}

func TestRunScenarioTestsMapsPassAndFailure(t *testing.T) {
	for _, failing := range []bool{false, true} {
		root := completeFixture(t, failing)
		evidence, err := RunScenarioTests(root, "example", filepath.Join("artifacts", "test-results.json"))
		if err != nil {
			t.Fatal(err)
		}
		expected := "passed"
		if failing {
			expected = "failed"
		}
		if evidence.Outcome != expected || len(evidence.Scenarios) != 1 || evidence.Scenarios[0].Outcome != expected {
			t.Fatalf("expected %s evidence, got %#v", expected, evidence)
		}
	}
}

func completeFixture(t *testing.T, failing bool) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", `<!-- stele: spec v1 -->
### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa
#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb
`)
	writeFixture(
		t,
		root,
		"src/demo.mts",
		"// @implements "+"req.demo.aaaaaaaaaaaa\nexport function value() { return 1; }\n",
	)
	want := "1"
	if failing {
		want = "2"
	}
	testSource := "import assert from \"node:assert/strict\";\n" +
		"import test from \"node:test\";\n" +
		"// @verifies " + "scn.demo.bbbbbbbbbbbb\n" +
		"test(\"returns value\", () => assert.equal(1, " + want + "));\n"
	writeFixture(t, root, "tests/demo.test.mts", testSource)
	plan := `{"requirements":{"req.demo.aaaaaaaaaaaa":"src/demo.mts#value"},` +
		`"scenarios":{"scn.demo.bbbbbbbbbbbb":"tests/demo.test.mts#returns value"}}`
	writeFixture(t, root, "artifacts/linkage-plan.json", plan)
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte("{\"type\":\"module\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// verdictInputs returns a linked requirement with two scenarios; it passes
// no linkage diagnostics.
func verdictInputs() (ParsedSpecs, []Anchor) {
	requirement := Requirement{
		ID:     "req.demo.aaaaaaaaaaaa",
		Title:  "Demo",
		Source: Source{Path: "spec.md", Line: 1},
		Scenarios: []Scenario{
			{ID: "scn.demo.bbbbbbbbbbbb", Title: "Works", Source: Source{Path: "spec.md", Line: 2}},
			{ID: "scn.demo.cccccccccccc", Title: "Fails", Source: Source{Path: "spec.md", Line: 3}},
		},
	}
	selector := "demo"
	anchors := []Anchor{{ID: requirement.ID, Kind: "code", Path: "src/demo.go", Selector: &selector}}
	return ParsedSpecs{Requirements: []Requirement{requirement}}, anchors
}

// renderVerification prints a report as `stele verify` does.
func renderVerification(output *bytes.Buffer, report Report) {
	input := humanReportInput{
		command: "verify", scope: changeScope("example"), report: &report,
		passed: report.Verdicts.Linkage == "pass",
	}
	if report.Mode == "implementation" {
		input.testsRelevant = true
		input.notes = []string{"overall " + report.Verdicts.Overall +
			" (test execution " + report.Verdicts.Execution + ")"}
	}
	renderHumanReport(output, buildHumanReport(input), reportStyle{})
}

// @verifies scn.verify.140b21cbc3f0.unit
func TestReportSeparatesExecutionVerdict(t *testing.T) {
	parsed, anchors := verdictInputs()
	evidence := &Evidence{InputDigest: "digest", Scenarios: []ScenarioOutcome{
		{ID: "scn.demo.bbbbbbbbbbbb", Outcome: "passed"},
		{ID: "scn.demo.cccccccccccc", Outcome: "failed"},
	}}
	report := BuildReport(t.TempDir(), "example", "implementation", "digest", parsed, anchors,
		emptyLinkagePlan(), []Diagnostic{}, evidence)
	want := ReportVerdicts{Linkage: "pass", Execution: "failed", Overall: "fail"}
	if report.Verdicts != want || report.Verdict != "fail" || report.SchemaVersion != "2.1" {
		t.Fatalf("verdicts = %#v, verdict = %s, schema %s", report.Verdicts, report.Verdict, report.SchemaVersion)
	}
	var output bytes.Buffer
	renderVerification(&output, report)
	for _, line := range []string{
		"✓ Linkage (anchors)",
		"✗ Test execution",
		"1/2 scenarios passed; failed",
		"Fails\n      scn.demo.cccccccccccc",
		"overall fail (test execution failed)",
	} {
		if !strings.Contains(output.String(), line) {
			t.Fatalf("human summary lacks %q: %q", line, output.String())
		}
	}

	proposal := BuildReport(t.TempDir(), "example", "proposal", "digest", parsed, anchors,
		emptyLinkagePlan(), []Diagnostic{}, evidence)
	if proposal.Verdicts.Overall != "pass" || proposal.Verdict != "pass" {
		t.Fatalf("the proposal stage did not follow linkage: %#v", proposal.Verdicts)
	}
	output.Reset()
	renderVerification(&output, proposal)
	if strings.Contains(output.String(), "Test execution") {
		t.Fatalf("the proposal summary names execution: %q", output.String())
	}
	failing := BuildReport(t.TempDir(), "example", "implementation", "digest", parsed, anchors,
		emptyLinkagePlan(), []Diagnostic{{Code: "FAIL", Severity: "error"}}, nil)
	if failing.Verdicts != (ReportVerdicts{Linkage: "fail", Execution: "not-run", Overall: "fail"}) {
		t.Fatalf("failed linkage = %#v", failing.Verdicts)
	}
}

// @verifies scn.verify.a7ae8afade0a.unit
func TestReportMarksMissingEvidenceIncomplete(t *testing.T) {
	parsed, anchors := verdictInputs()
	report := BuildReport(t.TempDir(), "example", "implementation", "digest", parsed, anchors,
		emptyLinkagePlan(), []Diagnostic{}, nil)
	want := ReportVerdicts{Linkage: "pass", Execution: "not-run", Overall: "incomplete"}
	if report.Verdicts != want || report.Verdict != "incomplete" {
		t.Fatalf("missing evidence = %#v, %s", report.Verdicts, report.Verdict)
	}
	stale := BuildReport(t.TempDir(), "example", "implementation", "digest", parsed, anchors,
		emptyLinkagePlan(), []Diagnostic{}, &Evidence{InputDigest: "old", Scenarios: []ScenarioOutcome{
			{ID: "scn.demo.bbbbbbbbbbbb", Outcome: "passed"},
			{ID: "scn.demo.cccccccccccc", Outcome: "passed"},
		}})
	if stale.Verdicts.Execution != "stale" || stale.Verdict != "incomplete" {
		t.Fatalf("stale evidence = %#v", stale.Verdicts)
	}
	passing := BuildReport(t.TempDir(), "example", "implementation", "old", parsed, anchors,
		emptyLinkagePlan(), []Diagnostic{}, &Evidence{InputDigest: "old", Scenarios: []ScenarioOutcome{
			{ID: "scn.demo.bbbbbbbbbbbb", Outcome: "passed"},
			{ID: "scn.demo.cccccccccccc", Outcome: "passed"},
		}})
	if passing.Verdicts != (ReportVerdicts{Linkage: "pass", Execution: "passed", Overall: "pass"}) {
		t.Fatalf("passing evidence = %#v", passing.Verdicts)
	}
}

func TestWriteJSONIsAtomic(t *testing.T) {
	root := fixtureRoot(t)
	path := filepath.Join(root, "artifacts", "test-results.json")
	if err := writeJSON(path, map[string]int{"run": 1}); err != nil {
		t.Fatal(err)
	}
	previous, _ := os.ReadFile(path)
	originalRename, originalCreate := renameFile, createTemporaryFile
	t.Cleanup(func() { renameFile, createTemporaryFile = originalRename, originalCreate })
	renameFile = func(string, string) error { return errors.New("interrupted") }
	if err := writeJSON(path, map[string]int{"run": 2}); err == nil {
		t.Fatal("an interrupted write succeeded")
	}
	if content, _ := os.ReadFile(path); string(content) != string(previous) {
		t.Fatalf("an interrupted write changed the file: %s", content)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Fatalf("an interrupted write left files: %v", entries)
	}
	renameFile = originalRename
	createTemporaryFile = func(string, string) (*os.File, error) { return nil, errors.New("no space") }
	if err := writeJSON(path, map[string]int{"run": 3}); err == nil {
		t.Fatal("a failed temporary file succeeded")
	}
	createTemporaryFile = originalCreate
	if err := writeJSON(path, map[string]int{"run": 4}); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(path); string(content) != "{\n  \"run\": 4\n}\n" {
		t.Fatalf("content = %q", content)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v", info.Mode())
	}
}

// flowEvidenceFixture returns approvedEvidenceFixture with a test for every
// approved evidence entry and the given source for src/demo.mts.
func flowEvidenceFixture(t *testing.T, source string) string {
	t.Helper()
	root := approvedEvidenceFixture(t)
	writeFixture(t, root, "src/demo.mts", source)
	writeEvidenceTest(t, root, "tests/value.test.mts", evidenceScenarioID+".unit", "returns the value")
	writeEvidenceTest(t, root, "tests/e2e/value.test.mts", evidenceScenarioID+".e2e", "shows the value")
	writeEvidenceTest(t, root, "tests/other.test.mts", otherScenarioID+".unit", "reports a missing value")
	return root
}

// @verifies scn.implementationflow.1f06b4fc2efd.unit
func TestVerifyReportsEveryMalformedFlowStep(t *testing.T) {
	source := strings.Builder{}
	for index, suffix := range invalidFlowSuffixes {
		source.WriteString("// @implements req.demo.aaaaaaaaaaaa" + suffix + " Described\n")
		source.WriteString("export function step" + string(rune('a'+index)) + "() {}\n")
	}
	root := flowEvidenceFixture(t, source.String())
	for _, stage := range []string{"proposal", "implementation"} {
		report := verifyFixture(t, root, stage)
		invalid := diagnosticsWithCode(report.Diagnostics, "ANCHOR_FLOW_INVALID")
		if len(invalid) != len(invalidFlowSuffixes) || report.Verdicts.Linkage != "fail" {
			t.Fatalf("%s diagnostics = %#v", stage, report.Diagnostics)
		}
		for index, item := range invalid {
			if item.Source == nil || item.Source.Path != "src/demo.mts" || item.Source.Line != 2*index+1 ||
				pointerValue(item.IdentityID) != "req.demo.aaaaaaaaaaaa" ||
				!strings.Contains(item.Message, "req.demo.aaaaaaaaaaaa"+invalidFlowSuffixes[index]+" ") {
				t.Fatalf("%s finding %d = %#v", stage, index, item)
			}
		}
		for _, code := range []string{"ANCHOR_DANGLING", "ANCHOR_KIND", "ANCHOR_TARGET_MISSING"} {
			if hasDiagnostic(report.Diagnostics, code) {
				t.Fatalf("%s also reports %s: %#v", stage, code, report.Diagnostics)
			}
		}
	}
	// The malformed anchors do not satisfy the requirement.
	report := verifyFixture(t, root, "implementation")
	if !hasDiagnostic(report.Diagnostics, "LINK_CODE_MISSING") || len(report.Requirements[0].CodeLinks) != 0 {
		t.Fatalf("malformed anchors linked the requirement: %#v", report.Requirements[0])
	}
	index := runIndex(t, "--root", root, "--change", "example")
	if len(index.Requirements[0].Implementations) != 0 || len(indexedAnchors(index, "req.demo.aaaaaaaaaaaa")) != 0 ||
		index.Requirements[0].ImplementationFlow != nil {
		t.Fatalf("malformed anchors indexed: %#v", index.Requirements[0])
	}
}

// @verifies scn.implementationflow.6a2ec64cc38c.unit
func TestVerifyLeavesFlowNumberingAdvisory(t *testing.T) {
	root := flowEvidenceFixture(t, "// @implements req.demo.aaaaaaaaaaaa.1 Read the value\n"+
		"export function read() {}\n"+
		"// @implements req.demo.aaaaaaaaaaaa.3 Return it\n"+
		"export function value() { return 1; }\n")
	writeFixture(t, root, "src/cache.mts", "// @implements req.demo.aaaaaaaaaaaa.3 Keep it cached\n"+
		"export function cache() {}\n")
	report := verifyFixture(t, root, "implementation")
	if report.Verdicts.Linkage != "pass" || len(report.Diagnostics) != 0 || len(report.Requirements[0].CodeLinks) != 3 {
		t.Fatalf("advisory numbering failed verification: %#v", report.Diagnostics)
	}
	flow := runIndex(t, "--root", root, "--change", "example").Requirements[0].ImplementationFlow
	if flow == nil || len(flow.Steps) != 2 || flow.Steps[0].Step != 1 || flow.Steps[1].Step != 3 ||
		len(flow.Steps[1].Contributors) != 2 {
		t.Fatalf("flow = %#v", flow)
	}
}

// @verifies scn.implementationflow.85458f0dc457.unit
func TestVerifyKeepsStepsOutOfIdentities(t *testing.T) {
	root := flowEvidenceFixture(t, "// @implements req.demo.aaaaaaaaaaaa.1 Return the value\n"+
		"export function value() { return 1; }\n")
	ran := recordTests(t)
	runTargets(t, root)
	if len(*ran) != 3 {
		t.Fatalf("tests run = %v", *ran)
	}
	report := verifyFixture(t, root, "implementation")
	requirement := report.Requirements[0]
	if report.Verdict != "pass" || requirement.ID != "req.demo.aaaaaaaaaaaa" || requirement.Linkage != "linked" ||
		len(requirement.CodeLinks) != 1 || requirement.CodeLinks[0].ID != "req.demo.aaaaaaaaaaaa" ||
		stepNumber(requirement.CodeLinks[0].Step) != 1 || requirement.CodeLinks[0].Description != "Return the value" {
		t.Fatalf("report = %s, %#v, %#v", report.Verdict, requirement, report.Diagnostics)
	}
	var content bytes.Buffer
	writeMachineJSON(&content, report)
	index := runIndex(t, "--root", root, "--change", "example")
	var indexed bytes.Buffer
	writeMachineJSON(&indexed, index)
	evidence := readTestFile(t, root, defaultEvidencePath)
	plan := readTestFile(t, root, changePlanPath)
	for name, text := range map[string]string{
		"report": content.String(), "index": indexed.String(), "evidence": evidence, "plan": plan,
	} {
		if strings.Contains(text, "req.demo.aaaaaaaaaaaa.1") || strings.Contains(text, "scn.demo.bbbbbbbbbbbb.1") {
			t.Fatalf("the %s holds a step identity:\n%s", name, text)
		}
	}
}

// @verifies scn.implementationflow.ac2124c8f667.unit
func TestVerifyDoesNotLetNarrativeReplaceTests(t *testing.T) {
	root := flowEvidenceFixture(t, "// @implements req.demo.aaaaaaaaaaaa.1 Read the value\n"+
		"export function read() {}\n"+
		"// @implements req.demo.aaaaaaaaaaaa.2 Return it\n"+
		"export function value() { return 1; }\n")
	if err := os.Remove(filepath.Join(root, "tests/e2e/value.test.mts")); err != nil {
		t.Fatal(err)
	}
	report := verifyFixture(t, root, "implementation")
	missing := diagnosticsWithCode(report.Diagnostics, "LINK_EVIDENCE_MISSING")
	if report.Verdicts.Linkage != "fail" || len(missing) != 1 || report.Requirements[0].Linkage != "linked" {
		t.Fatalf("report = %s, %#v", report.Verdicts.Linkage, report.Diagnostics)
	}
}

// @verifies scn.execution.d87717cf8b1a.unit
func TestEvidenceWithOneFailedTestFails(t *testing.T) {
	root := flowEvidenceFixture(t, "// @implements req.demo.aaaaaaaaaaaa\nexport function value() { return 1; }\n")
	writeEvidenceTest(t, root, "tests/value-again.test.mts", evidenceScenarioID+".unit", "returns it again")
	recordTests(t, "returns it again")
	runTargets(t, root)
	report := verifyFixture(t, root, "implementation")
	scenario := report.Requirements[0].Scenarios[0]
	if report.Verdicts.Execution != "failed" || report.Verdict != "fail" || scenario.Execution.Outcome != "failed" {
		t.Fatalf("report = %#v, scenario %#v", report.Verdicts, scenario)
	}
	evidence := indexedScenario(t, runIndex(t, "--root", root, "--change", "example"), "example",
		evidenceScenarioID).Evidence
	unit := evidence[slices.IndexFunc(evidence, func(item IndexEvidence) bool { return item.Level == "unit" })]
	if len(unit.Tests) != 2 || unit.Execution.Outcome != "failed" {
		t.Fatalf("unit evidence = %#v", unit)
	}
}

// storedPassingEvidence stores evidence of a schema version saying that the scenario of
// languagesFixture passed for the input digest.
func storedPassingEvidence(t *testing.T, root string, schemaVersion int, inputDigest string) {
	t.Helper()
	evidence := Evidence{
		SchemaVersion: schemaVersion, Runner: "stele-go/exact-scenario", InputDigest: inputDigest, Outcome: "passed",
		Scenarios:  []ScenarioOutcome{{ID: "scn.demo.bbbbbbbbbbbb", Outcome: "passed"}},
		Executions: []TestExecution{},
	}
	if schemaVersion == evidenceSchemaVersion {
		evidence = recordedNow(t, root, evidence)
	}
	if err := writeJSON(filepath.Join(root, defaultEvidencePath), evidence); err != nil {
		t.Fatal(err)
	}
}

// @verifies scn.languageadapters.205f5315b4a0.unit
// @verifies scn.execution.7973cc8fff5b.unit
func TestEvidenceIsStaleWhenAnAdapterChanges(t *testing.T) {
	root, _ := stubbedLanguageProject(t, "generic", "stele-go", "go")
	writeFixture(t, root, "internal/cart/cart.go", goCartSource)
	writeFixture(t, root, "src/total.mts", "export const total = 1;\n")
	t.Setenv(languageStubVersionVariable, "0.1.0")
	describeMemo.Clear()
	evidence := recordedNow(t, root, Evidence{
		InputDigest: currentDigest(t, root), Outcome: "passed",
		Scenarios: []ScenarioOutcome{{ID: "scn.demo.bbbbbbbbbbbb", Outcome: "passed"}},
		Executions: []TestExecution{
			{
				Path: "internal/cart/cart.go", Selector: stringPointer("TestAdd"), Outcome: "passed",
				ScenarioIDs: []string{"scn.demo.bbbbbbbbbbbb"},
			},
			{
				Path: "src/total.mts", Selector: stringPointer("totals"), Outcome: "passed",
				ScenarioIDs: []string{"scn.demo.bbbbbbbbbbbb"},
			},
		},
	})
	if err := writeJSON(filepath.Join(root, defaultEvidencePath), evidence); err != nil {
		t.Fatal(err)
	}
	report, err := RunVerification(root, "example", "implementation", "")
	if err != nil || report.Verdicts.Execution != "passed" {
		t.Fatalf("with the same adapter = %#v, %v", report.Verdicts, err)
	}
	t.Setenv(languageStubVersionVariable, "0.2.0")
	describeMemo.Clear()
	report, err = RunVerification(root, "example", "implementation", "")
	if err != nil || report.Verdicts.Execution != "stale" {
		t.Fatalf("with another adapter version = %#v, %v", report.Verdicts, err)
	}
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	freshness, err := inputs.judge(&evidence)
	if err != nil {
		t.Fatal(err)
	}
	goReason, tsReason := freshness.reason(evidence.Executions[0]), freshness.reason(evidence.Executions[1])
	if goReason == nil || !slices.Equal(goReason.Codes, []string{staleAdaptersChanged}) ||
		goReason.summary() != "stale: stele-go changed from 0.1.0 to 0.2.0" || tsReason != nil {
		t.Fatalf("reasons = %#v, %#v", goReason, tsReason)
	}
}

// @verifies scn.execution.14299b803987.unit
func TestEvidenceRecordedBeforeScopedInputsIsStale(t *testing.T) {
	root := languagesFixture(t)
	writeFixture(t, root, "internal/cart/cart.go", goCartSource)
	digest := currentDigest(t, root)
	if err := writeJSON(filepath.Join(root, defaultEvidencePath), Evidence{
		SchemaVersion: 4, InputDigest: digest, Outcome: "passed",
		Scenarios: []ScenarioOutcome{{ID: "scn.demo.bbbbbbbbbbbb", Outcome: "passed"}},
		Executions: []TestExecution{{
			Path: "internal/cart/cart.go", Selector: stringPointer("TestAdd"), Outcome: "passed",
			ScenarioIDs: []string{"scn.demo.bbbbbbbbbbbb"}, InputDigest: digest,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	report, err := RunVerification(root, "example", "implementation", "")
	if err != nil || report.Verdicts.Execution != "stale" {
		t.Fatalf("version 4 evidence = %#v, %v", report.Verdicts, err)
	}
	reason := report.Requirements[0].Scenarios[0].Execution.Reason
	if reason == nil || reason.summary() != "stale: recorded before scoped inputs (evidence schema 4)" {
		t.Fatalf("reason = %#v", reason)
	}
}

// @verifies scn.languageadapters.68816f943f6e.unit
func TestEvidenceFromBeforeLanguageAdaptersIsStale(t *testing.T) {
	root := languagesFixture(t)
	writeFixture(t, root, "internal/cart/cart.go", goCartSource)
	storedPassingEvidence(t, root, 3, strings.Repeat("0", 64))
	report, err := RunVerification(root, "example", "implementation", "")
	if err != nil || report.Verdicts.Execution != "stale" {
		t.Fatalf("version 3 evidence = %#v, %v", report.Verdicts, err)
	}
}
