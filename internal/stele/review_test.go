package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func reviewFixture(t *testing.T) string {
	t.Helper()
	root := linkedChangeFixture(t)
	long := make([]string, 0, 35)
	long = append(long, "// @implements req.demo.aaaaaaaaaaaa", "export function value() {")
	for range 30 {
		long = append(long, "  // implementation line")
	}
	long = append(long, "  return 1", "}")
	writeFixture(t, root, "src/demo.mts", strings.Join(long, "\n")+"\n")
	return root
}

func changeReview(root string, selection ReviewSelection) (ReviewSnapshotV1, error) {
	return ComposeReviewSnapshot(root, ReviewRequest{
		Scope: ReviewScope{Kind: "change", ID: "example"}, Selection: selection,
	})
}

func mustChangeReview(t *testing.T, root string, selection ReviewSelection) ReviewSnapshotV1 {
	t.Helper()
	snapshot, err := changeReview(root, selection)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// storedRun is a stored execution of one exact test.
func storedRun(path, selector, outcome, inputDigest string) TestExecution {
	return TestExecution{Path: path, Selector: &selector, Outcome: outcome, InputDigest: inputDigest}
}

// writeStoredRuns stores the executions as the evidence of one run at a
// revision with the given inputs.
func writeStoredRuns(t *testing.T, root, inputDigest, revision string, executions ...TestExecution) {
	t.Helper()
	evidence := recordedNow(t, root, Evidence{
		SchemaVersion: evidenceSchemaVersion, InputDigest: inputDigest, TestedRevision: revision,
		Executions: executions,
	})
	if err := writeJSON(filepath.Join(root, defaultEvidencePath), evidence); err != nil {
		t.Fatal(err)
	}
}

// gitCommit records every file of root in a new commit and returns it.
func gitCommit(t *testing.T, root string) string {
	t.Helper()
	fixtureGit(t, root, "init", "--quiet")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "--quiet", "--message", "fixture")
	return strings.TrimSpace(fixtureGit(t, root, "rev-parse", "HEAD"))
}

func scenarioEvidence(t *testing.T, scenario ReviewScenario, level string) ReviewEvidence {
	t.Helper()
	index := slices.IndexFunc(scenario.Evidence, func(item ReviewEvidence) bool { return item.Level == level })
	if index < 0 {
		t.Fatalf("scenario %s has no %s evidence: %#v", scenario.ID, level, scenario.Evidence)
	}
	return scenario.Evidence[index]
}

// @verifies scn.reviewservice.7011d5e54483.unit
func TestReviewScenarioIncludesIndependentEvidenceAndBoundedExcerpts(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, "tests/e2e/value.test.mts", "// @verifies "+evidenceScenarioID+".e2e\n")
	current := mustChangeReview(t, root, ReviewSelection{})
	writeStoredRuns(t, root, current.Repository.InputDigest, "r1",
		storedRun("tests/value.test.mts", "returns the value", "passed", current.Repository.InputDigest))
	snapshot := mustChangeReview(t, root, ReviewSelection{ScenarioID: evidenceScenarioID})
	body := snapshot.Implementation
	if snapshot.SchemaVersion != 1 || snapshot.Phase != reviewPhaseImplementation || snapshot.Scope.ID != "example" ||
		!strings.HasPrefix(snapshot.Digest, "sha256:") || snapshot.Plan != nil ||
		len(body.Specifications) != 1 || len(body.Specifications[0].Requirements) != 1 {
		t.Fatalf("snapshot header = %#v", snapshot)
	}
	requirement := body.Specifications[0].Requirements[0]
	if requirement.ID != "req.demo.aaaaaaaaaaaa" || requirement.Title != "Return value" ||
		requirement.Text != "The system SHALL return the stored value." || len(requirement.Implementations) != 1 ||
		requirement.Implementations[0].Summary != "value at src/demo.mts:1" {
		t.Fatalf("requirement = %#v", requirement)
	}
	excerpt := requirement.Implementations[0].Excerpt
	tooLong := excerpt != nil && len(strings.Split(excerpt.Text, "\n")) > reviewExcerptLines
	if excerpt == nil || excerpt.Availability != "available" || excerpt.StartLine != 2 ||
		strings.Contains(excerpt.Text, "@implements") || tooLong || !excerpt.Truncated {
		t.Fatalf("bounded excerpt = %#v", excerpt)
	}
	scenario := requirement.Scenarios[0]
	if scenario.ID != evidenceScenarioID || scenario.Title != "Value is returned" || len(scenario.Steps) != 2 ||
		len(scenario.Evidence) != 2 || scenario.HumanReview.Status != "not-reviewed" {
		t.Fatalf("scenario = %#v", scenario)
	}
	unit := scenarioEvidence(t, scenario, "unit")
	if unit.Approval != "approved" || unit.Suggestion || unit.Execution.Status != "passed" ||
		unit.Execution.RunRevision != "r1" || len(unit.Tests) != 1 ||
		unit.Tests[0].Summary != `unit test "returns the value" at tests/value.test.mts:2` ||
		len(unit.Actions) != 1 || len(unit.Actions[0].Targets) != 1 {
		t.Fatalf("unit evidence = %#v", unit)
	}
	e2e := scenarioEvidence(t, scenario, "e2e")
	if e2e.Approval != "approved" || e2e.Linkage != "missing" || e2e.Execution.Status != "not-run" ||
		len(e2e.Tests) != 1 || e2e.Tests[0].Excerpt.Availability != "unavailable" ||
		e2e.Tests[0].Excerpt.Reason != "unresolved declaration" || len(e2e.Actions) != 0 {
		t.Fatalf("unavailable evidence = %#v", e2e)
	}
	run := snapshot.Actions[0]
	if run.Kind != "run" || !slices.Equal(run.EvidenceIDs, []string{unit.ID}) ||
		pointerValue(run.Targets[0].Selector) != "returns the value" || snapshot.HumanReview.Status != "not-reviewed" {
		t.Fatalf("snapshot run action = %#v, review = %#v", run, snapshot.HumanReview)
	}
}

// @verifies scn.reviewservice.cea247479790.unit
func TestReviewChangeAggregatesEveryScenarioWithoutConflatingStates(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, "openspec/changes/example/specs/another/spec.md", strings.NewReplacer(
		"req.demo.aaaaaaaaaaaa", "req.demo.dddddddddddd", evidenceScenarioID, "scn.demo.eeeeeeeeeeee",
		otherScenarioID, "scn.demo.ffffffffffff").Replace(evidenceSpec))
	snapshot := mustChangeReview(t, root, ReviewSelection{})
	paths := make([]string, 0)
	for _, specification := range snapshot.Implementation.Specifications {
		paths = append(paths, specification.Path)
	}
	if !slices.Equal(paths, []string{
		"openspec/changes/example/specs/another/spec.md", "openspec/changes/example/specs/demo/spec.md",
	}) {
		t.Fatalf("specification order = %q", paths)
	}
	requirement := snapshot.Implementation.Specifications[1].Requirements[0]
	if len(requirement.Scenarios) != 2 || requirement.Scenarios[0].ID != evidenceScenarioID ||
		requirement.Scenarios[1].ID != otherScenarioID {
		t.Fatalf("scenario order = %#v", requirement.Scenarios)
	}
	if snapshot.Status != (ReviewAggregate{
		PlanApproval: "unapproved", Linkage: "missing", Execution: "not-run", HumanReview: "not-reviewed",
	}) {
		t.Fatalf("independent states = %#v", snapshot.Status)
	}

	// Linked, passing, and approved evidence still is not a human review.
	complete := reviewFixture(t)
	writeEvidencePlan(t, complete, map[string][]EvidenceEntry{
		evidenceScenarioID: {approved(t, complete, entry(evidenceScenarioID, "unit", "Pure logic."))},
		otherScenarioID:    {approved(t, complete, entry(otherScenarioID, "unit", "Pure logic."))},
	})
	writeFixture(t, complete, "tests/value.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+evidenceScenarioID+".unit\nvoid test(\"returns the value\", () => {});\n"+
		"// @verifies "+otherScenarioID+".unit\nvoid test(\"reports the missing value\", () => {});\n")
	before := mustChangeReview(t, complete, ReviewSelection{})
	digest := before.Repository.InputDigest
	writeStoredRuns(t, complete, digest, "r1",
		storedRun("tests/value.test.mts", "returns the value", "passed", digest),
		storedRun("tests/value.test.mts", "reports the missing value", "passed", digest))
	passing := mustChangeReview(t, complete, ReviewSelection{})
	if passing.Status != (ReviewAggregate{
		PlanApproval: "approved", Linkage: "linked", Execution: "passed", HumanReview: "not-reviewed",
	}) || passing.HumanReview.Status != "not-reviewed" {
		t.Fatalf("complete states = %#v, %#v", passing.Status, passing.HumanReview)
	}
}

// @verifies scn.reviewservice.b4ecec656e30.unit
func TestReviewPreservesTheOrderedImplementationFlow(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, "src/demo.mts", "// @implements req.demo.aaaaaaaaaaaa.1 Validate the value\n"+
		"export function value() { return 1; }\n")
	writeFixture(t, root, "src/store/write.mts", "// @implements req.demo.aaaaaaaaaaaa.2 Write the value\n"+
		"export function write() {}\n")
	writeFixture(t, root, "src/store/index.mts", "// @implements req.demo.aaaaaaaaaaaa.2 Index the value\n"+
		"export function index() {}\n")
	writeFixture(t, root, "src/audit.mts", "// @implements req.demo.aaaaaaaaaaaa Records reads\n"+
		"export function audit() {}\n")
	requirement := mustChangeReview(t, root, ReviewSelection{}).Implementation.Specifications[0].Requirements[0]
	flow := requirement.ImplementationFlow
	if flow == nil || len(flow.Steps) != 2 || flow.Steps[0].Step != 1 || flow.Steps[1].Step != 2 ||
		len(flow.Unnumbered) != 1 {
		t.Fatalf("flow = %#v", flow)
	}
	contributors := func(values []IndexFlowContributor) []string {
		names := make([]string, 0, len(values))
		for _, value := range values {
			names = append(names, fmt.Sprintf("%s:%d %s %s", value.Path, value.Line, pointerValue(value.Selector),
				value.Description))
		}
		return names
	}
	if got := contributors(flow.Steps[0].Contributors); !slices.Equal(got, []string{
		"src/demo.mts:1 value Validate the value",
	}) {
		t.Fatalf("step 1 = %q", got)
	}
	if got := contributors(flow.Steps[1].Contributors); !slices.Equal(got, []string{
		"src/store/index.mts:1 index Index the value", "src/store/write.mts:1 write Write the value",
	}) {
		t.Fatalf("step 2 = %q", got)
	}
	if got := contributors(flow.Unnumbered); !slices.Equal(got, []string{"src/audit.mts:1 audit Records reads"}) {
		t.Fatalf("unnumbered = %q", got)
	}
	flat := make([]string, 0, len(requirement.Implementations))
	for _, source := range requirement.Implementations {
		flat = append(flat, source.Path)
	}
	if !slices.Equal(flat, []string{"src/audit.mts", "src/demo.mts", "src/store/index.mts", "src/store/write.mts"}) ||
		stepNumber(requirement.Implementations[1].Step) != 1 ||
		requirement.Implementations[1].Description != "Validate the value" {
		t.Fatalf("flat implementation sources = %q, %#v", flat, requirement.Implementations[1])
	}
}

// @verifies scn.reviewservice.486326f92e9b.unit
func TestReviewSnapshotIsCanonicalAndDigestTracksReviewedInputs(t *testing.T) {
	root := reviewFixture(t)
	first := mustChangeReview(t, root, ReviewSelection{})
	second := mustChangeReview(t, root, ReviewSelection{})
	firstJSON, _ := CanonicalReviewJSON(first)
	secondJSON, _ := CanonicalReviewJSON(second)
	if string(firstJSON) != string(secondJSON) || first.Digest != second.Digest {
		t.Fatal("identical saved state did not produce identical canonical bytes")
	}
	for _, volatile := range []string{`"time"`, `"generatedAt"`, `"timestamp"`, `"respondedAt"`, `"duration"`} {
		if strings.Contains(string(firstJSON), volatile) {
			t.Fatalf("snapshot carries the volatile field %s", volatile)
		}
	}
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// changed\n")
	changed := mustChangeReview(t, root, ReviewSelection{})
	if changed.Digest == first.Digest {
		t.Fatal("implementation mutation did not invalidate snapshot digest")
	}
	// Human review history is intentionally outside the digest.
	record := ReviewRecord{SchemaVersion: 1, Decisions: []ReviewDecision{{
		Phase: reviewPhaseImplementation, Scope: first.Scope, Reviewer: "Jens", Date: "2026-09-19",
		Decision: "approved", Digest: changed.Digest,
	}}}
	if err := writeJSON(filepath.Join(root, defaultReviewRecordPath), record); err != nil {
		t.Fatal(err)
	}
	if again := mustChangeReview(t, root, ReviewSelection{}); again.Digest != changed.Digest {
		t.Fatal("review record changed the reviewed-input digest")
	}
	plan, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
	})
	if err != nil || plan.Digest == changed.Digest {
		t.Fatalf("a plan-phase digest equals the implementation digest: %v", err)
	}
}

// @verifies scn.reviewservice.7d8d325fce31.unit
func TestReviewCarriesOnlyRepositoryProvenance(t *testing.T) {
	root := reviewFixture(t)
	head := gitCommit(t, root)
	snapshot := mustChangeReview(t, root, ReviewSelection{})
	if snapshot.Phase != reviewPhaseImplementation || snapshot.Scope != (ReviewScope{Kind: "change", ID: "example"}) ||
		snapshot.Revision != head || snapshot.Repository.Dirty {
		t.Fatalf("provenance = %q %#v %q %#v", snapshot.Phase, snapshot.Scope, snapshot.Revision, snapshot.Repository)
	}
	content, _ := CanonicalReviewJSON(snapshot)
	lower := strings.ToLower(string(content))
	for _, invented := range []string{"pull", "hosted", "branch", "\"pr\"", "remote", "github"} {
		if strings.Contains(lower, invented) {
			t.Fatalf("snapshot invented %s provenance: %s", invented, content)
		}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(content, &fields); err != nil {
		t.Fatal(err)
	}
	var repository map[string]any
	if err := json.Unmarshal(fields["repository"], &repository); err != nil || len(repository) != 2 {
		t.Fatalf("repository provenance = %s", fields["repository"])
	}
	uncommitted := mustChangeReview(t, reviewFixture(t), ReviewSelection{})
	if strings.Contains(mustCanonical(t, uncommitted), `"revision"`) {
		t.Fatal("an unavailable revision was guessed instead of omitted")
	}
}

func mustCanonical(t *testing.T, snapshot ReviewSnapshotV1) string {
	t.Helper()
	content, err := CanonicalReviewJSON(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// @verifies scn.reviewservice.e32a76a85bf4.unit
func TestReviewComparesSourcesSeparatelyFromExecution(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, ".gitignore", "artifacts/\n")
	earlier := gitCommit(t, root)
	digest := mustChangeReview(t, root, ReviewSelection{}).Repository.InputDigest
	writeStoredRuns(t, root, digest, earlier, storedRun("tests/value.test.mts", "returns the value", "passed", digest))
	unit := func() ReviewEvidence {
		t.Helper()
		snapshot := mustChangeReview(t, root, ReviewSelection{ScenarioID: evidenceScenarioID})
		return scenarioEvidence(t, snapshot.Implementation.Specifications[0].Requirements[0].Scenarios[0], "unit")
	}
	unchanged := unit()
	if unchanged.Execution != (ReviewExecution{Status: "passed", Freshness: "current", RunRevision: earlier}) ||
		unchanged.SourceComparison.Status != "unchanged" {
		t.Fatalf("before the change = %#v", unchanged)
	}
	writeFixture(t, root, "tests/value.test.mts", readTestFile(t, root, "tests/value.test.mts")+"// newer\n")
	changed := unit()
	if changed.Execution.Status != "passed" || changed.Execution.RunRevision != earlier {
		t.Fatalf("stored execution = %#v", changed.Execution)
	}
	if changed.SourceComparison.Status != "changed" ||
		!slices.Equal(changed.SourceComparison.Changed, []string{"tests/value.test.mts"}) ||
		changed.Tests[0].Run.Outcome != "passed" || changed.Tests[0].Run.Comparison != "changed" ||
		changed.Tests[0].Run.Revision != earlier {
		t.Fatalf("source comparison = %#v, run = %#v", changed.SourceComparison, changed.Tests[0].Run)
	}
}

func TestReviewExecutionStatesAndComparisonVocabulary(t *testing.T) {
	selector := "returns the value"
	location := IndexLocation{Path: "tests/value.test.mts", Selector: &selector}
	other := IndexLocation{Path: "tests/other.test.mts", Selector: &selector}
	runs := reviewRuns{
		executions: map[testGroupKey]TestExecution{
			{Path: location.Path, Selector: selector}: {Outcome: "cancelled", InputDigest: "latest"},
			{Path: other.Path, Selector: selector}:    {Outcome: "failed", InputDigest: "older"},
		},
		revision: "r1", latestInput: "latest", files: diskFiles{}, root: t.TempDir(),
		atRevision: map[string][]byte{},
	}
	runs.freshness = digestFreshness(&Evidence{Executions: []TestExecution{
		{Path: location.Path, Selector: &selector, InputDigest: "latest"},
		{Path: other.Path, Selector: &selector, InputDigest: "older"},
	}}, "now")
	if got := reviewEvidenceExecution(runs, []IndexLocation{location}); got.Status != "cancelled" ||
		got.Freshness != "stale" || got.RunRevision != "r1" || got.StaleReason == nil {
		t.Fatalf("cancelled = %#v", got)
	}
	if got := reviewEvidenceExecution(runs, []IndexLocation{location, other}); got.Status != "failed" ||
		got.RunRevision != "" {
		t.Fatalf("mixed = %#v", got)
	}
	missing := []IndexLocation{{Path: "tests/missing.test.mts"}}
	if got := reviewEvidenceExecution(runs, missing); got.Status != "not-run" {
		t.Fatalf("missing = %#v", got)
	}
	if run := runs.sourceRun(other); run.Revision != "" || run.Comparison != "unknown" {
		t.Fatalf("a run from an earlier evidence file = %#v", run)
	}
	runs.atRevision["r1\x00"+location.Path] = []byte("earlier")
	if run := runs.sourceRun(location); run.Comparison != "changed" {
		t.Fatalf("an unreadable current source = %#v", run)
	}
	for _, test := range []struct {
		execution ReviewExecution
		want      string
	}{
		{ReviewExecution{Status: "failed"}, "failed"},
		{ReviewExecution{Status: "passed", Freshness: "stale"}, "stale"},
		{ReviewExecution{Status: "passed", Freshness: "current"}, "passed"},
		{ReviewExecution{Status: "cancelled"}, "not-run"},
	} {
		if got := evidenceExecutionOutcome(test.execution); got != test.want {
			t.Errorf("outcome(%#v) = %q, want %q", test.execution, got, test.want)
		}
	}
	for _, test := range []struct {
		comparisons []string
		want        string
	}{
		{nil, "not-run"},
		{[]string{"unchanged", "not-run"}, "not-run"},
		{[]string{"unchanged", "unknown"}, "unknown"},
		{[]string{"unchanged"}, "unchanged"},
	} {
		sources := make([]ReviewSource, 0, len(test.comparisons))
		for _, comparison := range test.comparisons {
			sources = append(sources, ReviewSource{Run: &ReviewSourceRun{Comparison: comparison}})
		}
		if got := reviewSourceComparison(sources); got.Status != test.want {
			t.Errorf("comparison(%q) = %q, want %q", test.comparisons, got.Status, test.want)
		}
	}
	unresolved := IndexLocation{Path: "tests/value.test.mts", Line: 4}
	if got := reviewTestSummary("", unresolved); got != "Unresolved test anchor at tests/value.test.mts:4" {
		t.Fatalf("unresolved test summary = %q", got)
	}
	if got := implementationSummary(unresolved); got != "Unresolved implementation anchor at tests/value.test.mts:4" {
		t.Fatalf("unresolved implementation summary = %q", got)
	}
}

func TestReviewCompositionRejectsInvalidInputs(t *testing.T) {
	t.Run("absolute root", func(t *testing.T) {
		original := absolutePath
		t.Cleanup(func() { absolutePath = original })
		absolutePath = func(string) (string, error) { return "", errors.New("absolute failed") }
		_, err := ComposeReviewSnapshot(".", ReviewRequest{Scope: ReviewScope{Kind: "specs"}})
		if err == nil || !strings.Contains(err.Error(), "absolute failed") {
			t.Fatalf("error = %v", err)
		}
	})

	for _, test := range []struct {
		name, config, kind, id, want string
	}{
		{"invalid config", "{", "change", "example", "invalid stele.config.json"},
		{"unsupported adapter", `{"adapter":"other"}`, "change", "example", "unsupported adapter"},
		{"missing change ID", "{}", "change", "", "change ID is required"},
		{"unknown scope", "{}", "other", "example", "unknown review scope"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := reviewFixture(t)
			writeFixture(t, root, "stele.config.json", test.config)
			_, err := ComposeReviewSnapshot(root, ReviewRequest{Scope: ReviewScope{Kind: test.kind, ID: test.id}})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v", err)
			}
		})
	}

	t.Run("missing scope", func(t *testing.T) {
		root := reviewFixture(t)
		_, err := ComposeReviewSnapshot(root, ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "absent"}})
		if err == nil {
			t.Fatal("missing change was accepted")
		}
	})
}

func TestReviewSelectionValidationAndFiltering(t *testing.T) {
	index := Index{
		SpecFiles:    []IndexSpecFile{{Path: "spec.md"}},
		Requirements: []IndexRequirement{{ID: "req.one", Source: Source{Path: "spec.md"}}},
		Scenarios:    []IndexScenario{{ID: "scn.one", Source: Source{Path: "spec.md"}}},
	}
	root := t.TempDir()
	for _, test := range []struct {
		name      string
		selection ReviewSelection
		want      string
	}{
		{"two IDs", ReviewSelection{RequirementID: "req.one", ScenarioID: "scn.one"}, "one of"},
		{"missing path", ReviewSelection{Path: "missing.md"}, "selected scope"},
		{"outside path", ReviewSelection{Path: filepath.Join(filepath.Dir(root), "outside.md")}, "outside the project"},
		{"missing requirement", ReviewSelection{RequirementID: "req.missing"}, "0 matches"},
		{"missing scenario", ReviewSelection{ScenarioID: "scn.missing"}, "0 matches"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validateReviewSelection(root, index, test.selection); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestBoundedReviewExcerptUnavailableStates(t *testing.T) {
	root := t.TempDir()
	selector := "declaration"
	assertReason := func(name string, location IndexLocation, want string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			excerpt := boundedReviewExcerpt(diskFiles{}, root, location)
			if excerpt.Availability != "unavailable" || excerpt.Reason != want ||
				excerpt.DocumentState != "saved" {
				t.Fatalf("excerpt = %#v", excerpt)
			}
		})
	}
	assertReason("unresolved", IndexLocation{Path: "source.go"}, "unresolved declaration")
	assertReason("outside", IndexLocation{Path: "../source.go", Selector: &selector}, "outside project")
	assertReason("unreadable", IndexLocation{Path: "missing.go", Selector: &selector}, "unreadable source")
	writeFixture(t, root, "binary.go", "\x00binary")
	assertReason("binary", IndexLocation{Path: "binary.go", Selector: &selector}, "binary source")
	writeFixture(t, root, "short.go", "package short\n")
	assertReason("line", IndexLocation{Path: "short.go", Line: 20, Selector: &selector}, "source line is unavailable")

	excerpt := boundedReviewExcerpt(diskFiles{}, root,
		IndexLocation{Path: "short.go", Line: 0, Selector: &selector})
	if excerpt.Availability != "available" || excerpt.StartLine != 1 || excerpt.Truncated {
		t.Fatalf("available excerpt = %#v", excerpt)
	}
	if err := os.WriteFile(filepath.Join(root, "invalid.go"), []byte{0xff}, 0o600); err != nil {
		t.Fatal(err)
	}
	assertReason("invalid UTF-8", IndexLocation{Path: "invalid.go", Selector: &selector}, "binary source")
}

func TestReviewLanguageRecognizesSourceExtensions(t *testing.T) {
	for path, want := range map[string]string{
		"main.go": "go", "main.js": "javascript", "main.mjs": "javascript",
		"main.cjs": "javascript", "main.ts": "typescript", "main.mts": "typescript",
		"main.cts": "typescript", "main.tsx": "tsx", "main.jsx": "jsx",
		"main.py": "python", "README.md": "markdown", "script.rb": "rb", "LICENSE": "",
	} {
		if got := reviewLanguage(path); got != want {
			t.Errorf("reviewLanguage(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestReviewSnapshotCompositionPropagatesReadAndDigestFailures(t *testing.T) {
	root := reviewFixture(t)
	review := ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "example"}}

	t.Run("index read", func(t *testing.T) {
		reads := new(int)
		request := review
		request.files = failingFiles{
			repoFiles: diskFiles{}, suffix: "spec.md", after: 0, reads: reads,
		}
		if _, err := ComposeReviewSnapshot(root, request); err == nil || !strings.Contains(err.Error(), "read failed") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestReviewAcceptsAbsoluteInScopePathAndPropagatesRelativeFailure(t *testing.T) {
	root := reviewFixture(t)
	relative := "openspec/changes/example/specs/demo/spec.md"
	snapshot, err := changeReview(root, ReviewSelection{Path: filepath.Join(root, relative)})
	if err != nil || snapshot.Selection.Path != relative {
		t.Fatalf("snapshot = %#v, %v", snapshot.Selection, err)
	}

	original := relativePath
	t.Cleanup(func() { relativePath = original })
	relativePath = func(string, string) (string, error) { return "", errors.New("relative failed") }
	_, err = validatedReviewPath(root, []IndexSpecFile{{Path: relative}}, filepath.Join(root, relative))
	if err == nil || !strings.Contains(err.Error(), "outside the project") {
		t.Fatalf("error = %v", err)
	}
}

// @verifies scn.execution.c6e57ee2839d.unit
func TestReviewCarriesTheStaleReason(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, "src/money.mts", "export const money = 1;\n")
	writeFixture(t, root, "tests/value.test.mts", "import { money } from \"../src/money.mts\";\n"+
		readTestFile(t, root, "tests/value.test.mts")+"void money;\n")
	current := mustChangeReview(t, root, ReviewSelection{})
	writeStoredRuns(t, root, current.Repository.InputDigest, "r1",
		storedRun("tests/value.test.mts", "returns the value", "passed", ""))
	unit := scenarioEvidence(t, mustChangeReview(t, root, ReviewSelection{}).
		Implementation.Specifications[0].Requirements[0].Scenarios[0], "unit")
	if unit.Execution.Freshness != "current" || unit.Execution.StaleReason != nil {
		t.Fatalf("recorded execution = %#v", unit.Execution)
	}
	writeFixture(t, root, "src/money.mts", "export const money = 2;\n")
	stale := mustChangeReview(t, root, ReviewSelection{})
	unit = scenarioEvidence(t, stale.Implementation.Specifications[0].Requirements[0].Scenarios[0], "unit")
	reason := unit.Execution.StaleReason
	if unit.Execution.Freshness != "stale" || reason == nil ||
		!slices.Equal(reason.Codes, []string{staleInputsChanged}) ||
		!slices.Equal(reason.Changed.Files, []string{"src/money.mts"}) {
		t.Fatalf("stale execution = %#v", unit.Execution)
	}
	if !slices.ContainsFunc(stale.Attention, func(item ReviewAttentionItem) bool {
		return item.Code == "execution-stale" && strings.HasSuffix(item.Reason, "is stale: src/money.mts changed")
	}) {
		t.Fatalf("attention = %#v", stale.Attention)
	}
	before := reviewSnapshotDigest(stale)
	reason.Changed.Files = []string{"src/other.mts"}
	if reviewSnapshotDigest(stale) == before {
		t.Fatal("the digest does not cover the stale reason")
	}
}

// @verifies scn.designcoverage.29c81f77ea5e.unit
func TestImplementationReviewCarriesDesignCoverageWithCaptures(t *testing.T) {
	root := coverageReviewFixture(t)
	storeMatchedResults(t, root, nil)
	snapshot := checkoutReview(t, root, reviewPhaseImplementation, ReviewSelection{})
	code, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--phase", "implementation", "--json")
	var review UiReviewV1
	mustJSONUnmarshal(t, stdout, &review)
	coverage := snapshot.Implementation.DesignCoverage
	if code != 0 || len(coverage) != 2 || len(review.UiScopes) != 2 {
		t.Fatalf("coverage = %#v", coverage)
	}
	for index, scope := range review.UiScopes {
		if !reflect.DeepEqual(*scope.DesignCoverage, coverage[index]) {
			t.Fatalf("snapshot coverage of %s differs from ui show", scope.ID)
		}
	}
	if captures := coverage[0].Rows[0].Cells[0].Captures; len(captures) != 1 || captures[0].State != "passed" {
		t.Fatalf("cart light-wide captures = %#v", captures)
	}
	if items := designAttention(snapshot); len(items) != 1 || items[0].Target.Path !=
		"openspec/changes/checkout/specs/checkout/spec.md" {
		t.Fatalf("design attention = %#v", items)
	}
	if path := requirementPath(snapshot, "req.checkout.000000000000"); path != "" {
		t.Fatalf("unknown requirement path = %q", path)
	}
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Capture == uiFlowScope+".cart.light-wide.render" {
			result.Status = uiStatusMismatch
			result.Diff = writeMedia(t, root, "artifacts/ui/captures/cart.diff.png", "image/png", pngBytes(390, 844, 3))
		}
	})
	changed := checkoutReview(t, root, reviewPhaseImplementation, ReviewSelection{})
	if changed.Digest == snapshot.Digest ||
		changed.Implementation.DesignCoverage[0].Rows[0].Cells[0].Captures[0].State != "failed" {
		t.Fatalf("a capture state change kept the digest %s", changed.Digest)
	}
}

func TestReviewPropagatesADesignCoverageFailure(t *testing.T) {
	root := coverageReviewFixture(t)
	original := scanUIAnchorFiles
	t.Cleanup(func() { scanUIAnchorFiles = original })
	// The index scans first and succeeds; the coverage scan fails.
	calls := 0
	scanUIAnchorFiles = func(files repoFiles, root string) ([]Anchor, error) {
		calls++
		if calls%2 == 0 {
			return nil, errors.New("scan failed")
		}
		return original(files, root)
	}
	for _, phase := range []string{reviewPhasePlan, reviewPhaseImplementation} {
		_, err := ComposeReviewSnapshot(root, ReviewRequest{
			Phase: phase, Scope: ReviewScope{Kind: "change", ID: "checkout"},
		})
		if err == nil || err.Error() != "scan failed" {
			t.Fatalf("%s error = %v", phase, err)
		}
	}
}

// linkedPlan writes a change's plan with one unapproved unit entry per
// scenario.
func linkedPlan(t *testing.T, root, change string, scenarios ...string) {
	t.Helper()
	planned := make(map[string]any, len(scenarios))
	for _, scenario := range scenarios {
		planned[scenario] = map[string]any{"evidence": []EvidenceEntry{entry(scenario, "unit", "Pure logic.")}}
	}
	changeID := strings.TrimPrefix(change, "archive/2026-01-01-")
	writeFixture(t, root, "openspec/changes/"+change+"/linkage-plan.json", mustJSON(t, map[string]any{
		"schemaVersion": 2, "changeId": changeID, "scenarios": planned,
	}))
}

// upstreamItems returns the upstream-changed attention items of a snapshot,
// and fails when one comes before a failure, staleness, or missing item.
func upstreamItems(t *testing.T, snapshot ReviewSnapshotV1) []ReviewAttentionItem {
	t.Helper()
	found := make([]ReviewAttentionItem, 0)
	for _, item := range snapshot.Attention {
		switch {
		case item.Code == "upstream-changed":
			found = append(found, item)
		case len(found) > 0 && slices.Contains([]string{attentionFailure, attentionStaleness, attentionMissing},
			item.Class):
			t.Fatalf("%s comes after an upstream-changed item: %#v", item.Code, snapshot.Attention)
		}
	}
	return found
}

// @verifies scn.reviewservice.eb8639ec8e30.unit
func TestReviewShowsTheImpactOfModifyingAReliedOnRequirement(t *testing.T) {
	root := linkedFixture(t)
	modifyReservation(t, root, "reprice", "hold a reservation for ten days")
	linkedPlan(t, root, "reprice", reservationScenario)
	scope := ReviewScope{Kind: "change", ID: "reprice"}
	relying := []string{adminHoldsID + " admin/holds", storefrontHoldsID + " storefront/holds"}
	ends := func(values []IndexSpecLinkEnd) []string {
		listed := make([]string, 0, len(values))
		for _, end := range values {
			listed = append(listed, end.ID+" "+end.Capability)
		}
		return listed
	}
	digests := make([]string, 0)
	for _, phase := range []string{reviewPhasePlan, reviewPhaseImplementation} {
		snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{Phase: phase, Scope: scope})
		if err != nil {
			t.Fatal(err)
		}
		var reliedOnBy, impact []IndexSpecLinkEnd
		if snapshot.Plan != nil {
			reliedOnBy, impact = snapshot.Plan.Requirements[0].ReliedOnBy, snapshot.Plan.Requirements[0].Impact
		} else {
			requirement := snapshot.Implementation.Specifications[0].Requirements[0]
			reliedOnBy, impact = requirement.ReliedOnBy, requirement.Impact
			digests = append(digests, snapshot.Digest)
		}
		if !slices.Equal(ends(reliedOnBy), relying) || !slices.Equal(ends(impact), relying) {
			t.Fatalf("%s: reliedOnBy %v, impact %v", phase, ends(reliedOnBy), ends(impact))
		}
		items := upstreamItems(t, snapshot)
		if len(items) != 2 || items[0].Class != attentionDecision || items[0].Target.RequirementID != reservationID ||
			!strings.Contains(items[1].Reason, storefrontHoldsID+` "Show the holds of a reader" in storefront/holds`) {
			t.Fatalf("%s: upstream items = %#v", phase, items)
		}
		focused, err := ComposeReviewSnapshot(root, ReviewRequest{
			Phase: phase, Scope: scope, Selection: ReviewSelection{ScenarioID: reservationScenario},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(upstreamItems(t, focused)) != 2 {
			t.Fatalf("%s: the scenario lens lost the upstream items: %#v", phase, focused.Attention)
		}
	}
	writeFixture(t, root, adminSpec, currentLinkSpec("admin/holds",
		linkRequirement("List expired holds", adminHoldsID, "list expired holds")))
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{Phase: reviewPhaseImplementation, Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Digest == digests[0] || len(snapshot.Implementation.Specifications[0].Requirements[0].Impact) != 1 {
		t.Fatalf("dropping a link did not change the review: %s", snapshot.Digest)
	}
}

// reviewEvidenceByID finds one evidence entry of an implementation snapshot.
func reviewEvidenceByID(t *testing.T, snapshot ReviewSnapshotV1, id string) ReviewEvidence {
	t.Helper()
	for _, specification := range snapshot.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			for _, scenario := range requirement.Scenarios {
				for _, evidence := range scenario.Evidence {
					if evidence.ID == id {
						return evidence
					}
				}
			}
		}
	}
	t.Fatalf("no evidence %s", id)
	return ReviewEvidence{}
}

// @verifies scn.reviewservice.5a08b0bb34ed.unit
func TestImplementationReviewCarriesThePlanWithItsEvidence(t *testing.T) {
	targeted := targetedFixture(t)
	iosUnit := targetedEntry(shareTextID, "ios", "unit")
	writeTargetedPlan(t, targeted, true, iosUnit, targetedEntry(shareTextID, "android", "unit"),
		targetedEntry(shareSheetID, "ios", "unit"))
	evidence := reviewEvidenceByID(t, mustChangeReview(t, targeted, ReviewSelection{}), iosUnit.ID)
	if evidence.Target != "ios" || evidence.Rationale != "Pure logic." || evidence.Approval != "approved" ||
		evidence.ApprovalRecord == nil || evidence.ApprovalRecord.Approver != "reviewer" ||
		evidence.ApprovalRecord.Via != "cli" || evidence.Linkage == "" || evidence.Execution.Status == "" {
		t.Fatalf("targeted evidence = %#v", evidence)
	}
	untargeted := mustChangeReview(t, reviewFixture(t), ReviewSelection{})
	pending := reviewEvidenceByID(t, untargeted, otherScenarioID+".unit")
	if pending.Target != "" || pending.Rationale != "Pure logic." || pending.ApprovalRecord != nil ||
		pending.Approval != "unapproved" {
		t.Fatalf("untargeted evidence = %#v", pending)
	}
	content := mustCanonical(t, untargeted)
	if strings.Contains(content, `"target": "`) || !strings.Contains(content, `"rationale": "The user journey."`) {
		t.Fatalf("untargeted snapshot fields:\n%s", content)
	}
}

// @verifies scn.reviewservice.db23fa27cea1.unit
func TestReviewSnapshotPresentsTestAttachments(t *testing.T) {
	root := uiFixture(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"artifactStorage": {"type": "s3", "region": "eu-west-1", "bucket": "b-1", "upload": "manual"}}`)
	original := runTestGroups
	t.Cleanup(func() { runTestGroups = original })
	runTestGroups = func(root string, groups []testGroup, _ groupReporter) (map[testGroupKey]TestExecution,
		[]batchEvent,
	) {
		executions := make(map[testGroupKey]TestExecution, len(groups))
		for _, group := range groups {
			execution := groupExecution(group, exactResult{passed: true, executed: true})
			switch group.Key.Selector {
			case "journey":
				writeFixture(t, root, "test-results/journey/video.webm", "video")
				writeFixture(t, root, "test-results/journey/trace.zip", "trace")
				execution.Attachments = []TestAttachment{
					{Name: "video", ContentType: "video/webm", Path: "test-results/journey/video.webm"},
					{Name: "trace", ContentType: "application/zip", Path: "test-results/journey/trace.zip"},
				}
			case "system":
				execution.Attachments = []TestAttachment{
					{Name: "screenshot", ContentType: "image/png", Path: "test-results/system/missing.png"},
				}
			}
			executions[group.Key] = execution
		}
		return executions, nil
	}
	if code, stdout, stderr := runCommand(t, "test", "--root", root, "--change", "checkout"); code != 0 {
		t.Fatalf("test = %d\n%s%s", code, stdout, stderr)
	}
	// Stele marks the stored video; the snapshot never shows where.
	var evidence Evidence
	mustJSONUnmarshal(t, readTestFile(t, root, defaultEvidencePath), &evidence)
	for index := range evidence.Executions {
		for attachment := range evidence.Executions[index].Attachments {
			evidence.Executions[index].Attachments[attachment].Remote = &ArtifactRemote{
				Endpoint: "https://s3.eu-west-1.amazonaws.com", Bucket: "b-1", Key: "sha256/x",
			}
		}
	}
	if err := writeJSON(filepath.Join(root, defaultEvidencePath), evidence); err != nil {
		t.Fatal(err)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	scope := ReviewScope{Kind: "change", ID: "checkout"}
	snapshot, err := backend.GetReview(t.Context(), mcpReviewInput{Phase: reviewPhaseImplementation, Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	runs := map[string]*ReviewSourceRun{}
	for _, specification := range snapshot.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			for _, scenario := range requirement.Scenarios {
				for _, evidence := range scenario.Evidence {
					for _, test := range evidence.Tests {
						runs[pointerValue(test.Selector)] = test.Run
					}
				}
			}
		}
	}
	want := []ReviewAttachment{
		{
			Name: "video", ContentType: "video/webm", Path: "test-results/journey/video.webm",
			Digest: uiContentDigest([]byte("video")), Bytes: 5,
		},
		{
			Name: "trace", ContentType: "application/zip", Path: "test-results/journey/trace.zip",
			Digest: uiContentDigest([]byte("trace")), Bytes: 5,
		},
	}
	if !reflect.DeepEqual(runs["journey"].Attachments, want) {
		t.Fatalf("journey attachments = %#v", runs["journey"].Attachments)
	}
	if !reflect.DeepEqual(runs["system"].Attachments, []ReviewAttachment{
		{Name: "screenshot", ContentType: "image/png", Path: "test-results/system/missing.png"},
	}) || runs["receipt"].Attachments != nil {
		t.Fatalf("other attachments = %#v %#v", runs["system"], runs["receipt"])
	}
	content, _ := json.Marshal(snapshot)
	if strings.Contains(string(content), "remote") || strings.Contains(string(content), "sha256/x") {
		t.Fatal("the snapshot shows where storage keeps an attachment")
	}
	plan, err := backend.GetReview(t.Context(), mcpReviewInput{Phase: reviewPhasePlan, Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	if content, _ := json.Marshal(plan); strings.Contains(string(content), "attachments") {
		t.Fatal("a plan snapshot presents attachments")
	}
}

// A run on a dirty worktree records its exact source in its input set even
// when its tested revision names the last commit.
// @verifies scn.execution.a7d508e9a6ea.integration
func TestReviewComparesTestSourceAgainstRecordedDirtyInputs(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, ".gitignore", "artifacts/\n")
	revision := gitCommit(t, root)
	path := "tests/value.test.mts"
	writeFixture(t, root, path, readTestFile(t, root, path)+"// dirty before test run\n")
	digest := mustChangeReview(t, root, ReviewSelection{}).Repository.InputDigest
	writeStoredRuns(t, root, digest, revision, storedRun(path, "returns the value", "passed", digest))
	unit := func() ReviewEvidence {
		snapshot := mustChangeReview(t, root, ReviewSelection{ScenarioID: evidenceScenarioID})
		evidence := scenarioEvidence(t, snapshot.Implementation.Specifications[0].Requirements[0].Scenarios[0], "unit")
		blocked := false
		for _, blocker := range evidenceBlockers(snapshot) {
			if blocker.Target == evidence.ID && blocker.Code == blockerEvidenceStale {
				blocked = true
			}
		}
		wantBlocked := evidence.Execution.Freshness == "stale" || evidence.SourceComparison.Status == "changed"
		if blocked != wantBlocked {
			t.Fatalf("archive stale blocker = %v, want %v", blocked, wantBlocked)
		}
		return evidence
	}
	if got := unit().SourceComparison.Status; got != "unchanged" {
		t.Fatalf("dirty source as run = %s, want unchanged", got)
	}
	writeFixture(t, root, path, readTestFile(t, root, path)+"// changed after test run\n")
	if got := unit().SourceComparison.Status; got != "changed" {
		t.Fatalf("changed source = %s, want changed", got)
	}

	if err := os.Remove(filepath.Join(root, path)); err != nil {
		t.Fatal(err)
	}
	snapshot := mustChangeReview(t, root, ReviewSelection{})
	for _, blocker := range evidenceBlockers(snapshot) {
		if blocker.Target == evidenceScenarioID+".unit" && blocker.Code == blockerEvidenceNotRun {
			return
		}
	}
	t.Fatal("missing test source did not block archive")
}
