package stele

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const advisoryRequirementID = "req.demo.aaaaaaaaaaaa"

// advisoryFixture is the change "example" committed on a repository whose
// default branch is main, with src/demo.mts changed in the worktree, so the
// implementation review lists it as a changed file.
func advisoryFixture(t *testing.T) string {
	t.Helper()
	root := reviewFixture(t)
	writeFixture(t, root, ".gitignore", "artifacts/\nnode_modules/\n")
	gitCommit(t, root)
	fixtureGit(t, root, "branch", "-M", "main")
	fixtureGit(t, root, "update-ref", "refs/remotes/origin/main", "refs/heads/main")
	fixtureGit(t, root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// changed\n")
	return root
}

// wholeReview is the whole-change review of example in a phase.
func wholeReview(t *testing.T, root, phase string) ReviewSnapshotV1 {
	t.Helper()
	snapshot, err := wholeChangeReview(root, "example", phase)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// advisoryDocument is a valid implementation advisory of example for a
// digest.
func advisoryDocument(digest string) map[string]any {
	return map[string]any{
		"schemaVersion": 1, "change": "example", "phase": "implementation", "inputDigest": digest,
		"generatedAt": "2026-10-01T08:00:00Z",
		"generator": map[string]any{
			"name": "fake-advisor", "model": "none", "version": "1", "requestedBy": map[string]any{"via": "cli"},
		},
		"overview": map[string]any{
			"summary": "Check **the stored value** and `value()`.\n\n- the return path",
			"focus":   []any{"The returned value"},
		},
		"requirements": []any{map[string]any{
			"id": advisoryRequirementID, "impact": "high",
			"reasons":     []any{"It returns stored data.", "A mistake loses values."},
			"reviewFocus": []any{"Check the return path."}, "paths": []any{"src/demo.mts"},
		}},
	}
}

// advisoryPart is the object a document holds under key.
func advisoryPart(t *testing.T, document map[string]any, key string) map[string]any {
	t.Helper()
	object, ok := document[key].(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object", key)
	}
	return object
}

// firstRequirement is the first requirement assessment of a document.
func firstRequirement(t *testing.T, document map[string]any) map[string]any {
	t.Helper()
	requirements, ok := document["requirements"].([]any)
	if !ok || len(requirements) == 0 {
		t.Fatal("the document assesses no requirement")
	}
	requirement, ok := requirements[0].(map[string]any)
	if !ok {
		t.Fatal("the first requirement is not an object")
	}
	return requirement
}

func marshalAdvisory(t *testing.T, document any) []byte {
	t.Helper()
	content, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// problemKeys are a validation's problems as "CODE path".
func problemKeys(problems []AdvisoryProblem) []string {
	keys := make([]string, 0, len(problems))
	for _, problem := range problems {
		keys = append(keys, strings.TrimSpace(problem.Code+" "+problem.Path))
	}
	return keys
}

// validateAll runs both validation layers as recording does.
func validateAll(raw []byte, snapshot ReviewSnapshotV1) []AdvisoryProblem {
	advisory, problems := validateAdvisoryDocument(raw, snapshot.Scope.ID, snapshot.Phase)
	if len(problems) > 0 {
		return problems
	}
	return validateAdvisoryAgainst(advisory, snapshot)
}

// @verifies scn.advisoryreview.cf838173accd.unit
func TestAdvisoryValidationAcceptsAValidImplementationAdvisory(t *testing.T) {
	root := advisoryFixture(t)
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	if !slices.Equal(snapshot.Implementation.ChangedFiles,
		[]ReviewChangedFile{{Path: "src/demo.mts", Status: "modified"}}) {
		t.Fatalf("changed files = %#v", snapshot.Implementation.ChangedFiles)
	}
	raw := marshalAdvisory(t, advisoryDocument(snapshot.Digest))
	if problems := validateAll(raw, snapshot); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	advisory, _ := validateAdvisoryDocument(raw, "example", "implementation")
	if advisory.Requirements[0].Impact != "high" || advisory.Generator.Version != "1" {
		t.Fatalf("decoded = %#v", advisory)
	}
	plan := wholeReview(t, root, reviewPhasePlan)
	document := advisoryDocument(plan.Digest)
	document["phase"] = "plan"
	firstRequirement(t, document)["paths"] = []any{
		"openspec/changes/example/specs/demo/spec.md",
	}
	if problems := validateAll(marshalAdvisory(t, document), plan); len(problems) != 0 {
		t.Fatalf("plan problems = %v", problems)
	}
	firstRequirement(t, document)["paths"] = []any{"openspec/changes/example/proposal.md"}
	if keys := problemKeys(validateAll(marshalAdvisory(t, document), plan)); !slices.Equal(keys,
		[]string{"ADVISORY_PATH requirements[0].paths[0]"}) {
		t.Fatalf("absent plan artifact = %v", keys)
	}
}

// @verifies scn.advisoryreview.b038aed71ac3.unit
func TestAdvisoryValidationAcceptsAChangeLevelImpact(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	for impact, want := range map[string][]string{
		"moderate": nil, "": nil, "critical": {"ADVISORY_SCHEMA overview.impact"},
	} {
		document := advisoryDocument(digest)
		if impact != "" {
			advisoryPart(t, document, "overview")["impact"] = impact
		}
		advisory, problems := validateAdvisoryDocument(marshalAdvisory(t, document), "example", "implementation")
		if keys := problemKeys(problems); !slices.Equal(keys, want) {
			t.Fatalf("impact %q: problems = %v", impact, keys)
		}
		if want == nil && advisory.Overview.Impact != impact {
			t.Fatalf("impact %q decoded as %q", impact, advisory.Overview.Impact)
		}
	}
}

// @verifies scn.advisoryreview.72711f37dc9a.unit
func TestAdvisoryValidationRejectsWhatDoesNotMatchTheSnapshotOrTheContract(t *testing.T) {
	root := advisoryFixture(t)
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	document := advisoryDocument(snapshot.Digest)
	requirement := firstRequirement(t, document)
	requirement["id"] = "req.demo.ffffffffffff"
	requirement["paths"] = []any{"src/other.mts"}
	advisory, problems := validateAdvisoryDocument(marshalAdvisory(t, document), "example", "implementation")
	if len(problems) != 0 {
		t.Fatalf("document problems = %v", problems)
	}
	if keys := problemKeys(validateAdvisoryAgainst(advisory, snapshot)); !slices.Equal(keys, []string{
		"ADVISORY_UNKNOWN_REQUIREMENT requirements[0].id", "ADVISORY_PATH requirements[0].paths[0]",
	}) {
		t.Fatalf("snapshot problems = %v", keys)
	}
	document = advisoryDocument(snapshot.Digest)
	document["schemaVersion"] = 2
	document["extra"] = true
	advisoryPart(t, document, "overview")["summary"] = "See [the docs](https://example.com) and <b>this</b>."
	firstRequirement(t, document)["reasons"] = []any{strings.Repeat("x", 501)}
	_, problems = validateAdvisoryDocument(marshalAdvisory(t, document), "example", "implementation")
	if keys := problemKeys(problems); !slices.Equal(keys, []string{
		"ADVISORY_UNKNOWN_FIELD extra",
		"ADVISORY_MARKDOWN overview.summary", "ADVISORY_MARKDOWN overview.summary",
		"ADVISORY_LIMIT requirements[0].reasons[0]",
		"ADVISORY_SCHEMA schemaVersion",
	}) {
		t.Fatalf("contract problems = %v", keys)
	}
	for _, problem := range problems {
		if problem.Message == "" {
			t.Fatalf("problem without a message: %#v", problem)
		}
	}
	before := projectFiles(t, root)
	_, err := RecordAdvisory(context.Background(), RecordAdvisoryRequest{
		Root: root, Raw: marshalAdvisory(t, document), RequestedBy: AdvisoryRequester{Via: "cli"},
	})
	var invalid *AdvisoryInvalidError
	if !errors.As(err, &invalid) || !reflect.DeepEqual(invalid.Problems, problems) ||
		!strings.Contains(err.Error(), "ADVISORY_SCHEMA schemaVersion must be 1") {
		t.Fatalf("record error = %v", err)
	}
	if after := projectFiles(t, root); !reflect.DeepEqual(before, after) {
		t.Fatal("an invalid advisory changed files")
	}
}

// TestAdvisoryValidationCoversEveryRule walks the remaining rules of the
// contract one mutation at a time.
func TestAdvisoryValidationCoversEveryRule(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	mutate := func(change func(map[string]any)) []byte {
		document := advisoryDocument(digest)
		change(document)
		raw, _ := json.Marshal(document)
		return raw
	}
	overview := func(document map[string]any) map[string]any { return advisoryPart(t, document, "overview") }
	generator := func(document map[string]any) map[string]any { return advisoryPart(t, document, "generator") }
	first := func(document map[string]any) map[string]any {
		return firstRequirement(t, document)
	}
	summary := func(text string) []byte {
		return mutate(func(document map[string]any) { overview(document)["summary"] = text })
	}
	tooMany := make([]any, advisoryRequirements+1)
	for index := range tooMany {
		tooMany[index] = "not an object"
	}
	cases := map[string]struct {
		raw  []byte
		want []string
	}{
		"oversize":   {[]byte(`"` + strings.Repeat("x", advisoryDocumentLimit) + `"`), []string{"ADVISORY_LIMIT"}},
		"not JSON":   {[]byte(`{`), []string{"ADVISORY_UNREADABLE"}},
		"trailing":   {[]byte(`{} {}`), []string{"ADVISORY_UNREADABLE"}},
		"not object": {[]byte(`[]`), []string{"ADVISORY_SCHEMA"}},
		"empty object": {[]byte(`{}`), []string{
			"ADVISORY_SCHEMA change", "ADVISORY_SCHEMA generatedAt", "ADVISORY_SCHEMA generator",
			"ADVISORY_SCHEMA inputDigest", "ADVISORY_SCHEMA overview", "ADVISORY_SCHEMA phase",
			"ADVISORY_SCHEMA requirements", "ADVISORY_SCHEMA schemaVersion",
		}},
		"header": {mutate(func(document map[string]any) {
			document["change"], document["phase"], document["inputDigest"] = "other", "plan", "abc"
			document["generatedAt"] = "yesterday"
		}), []string{
			"ADVISORY_SCOPE change", "ADVISORY_SCHEMA generatedAt", "ADVISORY_SCHEMA inputDigest",
			"ADVISORY_SCOPE phase",
		}},
		"wrong types": {mutate(func(document map[string]any) {
			document["change"], document["generator"], document["overview"], document["requirements"] = 1, "x", 2, "x"
		}), []string{
			"ADVISORY_SCHEMA change", "ADVISORY_SCHEMA generator", "ADVISORY_SCHEMA overview",
			"ADVISORY_SCHEMA requirements",
		}},
		"generator": {mutate(func(document map[string]any) {
			generator(document)["name"] = ""
			generator(document)["model"] = "two\nlines"
			generator(document)["version"] = strings.Repeat("v", 101)
			generator(document)["requestedBy"] = map[string]any{"via": "browser", "reviewer": "\t", "login": "jens"}
		}), []string{
			"ADVISORY_LIMIT generator.version", "ADVISORY_TEXT generator.model", "ADVISORY_TEXT generator.name",
			"ADVISORY_SCHEMA generator.requestedBy.via", "ADVISORY_TEXT generator.requestedBy.reviewer",
		}},
		"unstamped": {
			marshalAdvisory(t, generatorDocument()),
			[]string{"ADVISORY_SCHEMA generatedAt", "ADVISORY_SCHEMA generator.requestedBy"},
		},
		"empty requirement": {
			mutate(func(document map[string]any) { document["requirements"] = []any{map[string]any{}} }),
			[]string{
				"ADVISORY_SCHEMA requirements[0].id", "ADVISORY_SCHEMA requirements[0].impact",
				"ADVISORY_SCHEMA requirements[0].paths", "ADVISORY_SCHEMA requirements[0].reasons",
				"ADVISORY_SCHEMA requirements[0].reviewFocus",
			},
		},
		"requester": {
			mutate(func(document map[string]any) { generator(document)["requestedBy"] = "cli" }),
			[]string{"ADVISORY_SCHEMA generator.requestedBy"},
		},
		"focus": {mutate(func(document map[string]any) {
			overview(document)["focus"] = []any{1, "a", "b", "c", "d", "e", "f", "g", "h"}
		}), []string{"ADVISORY_LIMIT overview.focus", "ADVISORY_SCHEMA overview.focus[0]"}},
		"focus type": {
			mutate(func(document map[string]any) { overview(document)["focus"] = "x" }),
			[]string{"ADVISORY_SCHEMA overview.focus"},
		},
		"requirements": {mutate(func(document map[string]any) {
			document["requirements"] = []any{"x", first(advisoryDocument(digest)), map[string]any{
				"id": advisoryRequirementID, "impact": "none", "reasons": []any{},
				"reviewFocus": []any{}, "paths": []any{"/abs", "a/../b", "..", ".", "a\\b", ""},
			}}
		}), []string{
			"ADVISORY_SCHEMA requirements[0]", "ADVISORY_DUPLICATE_REQUIREMENT requirements[2].id",
			"ADVISORY_SCHEMA requirements[2].impact", "ADVISORY_PATH requirements[2].paths[0]",
			"ADVISORY_PATH requirements[2].paths[1]", "ADVISORY_PATH requirements[2].paths[2]",
			"ADVISORY_PATH requirements[2].paths[3]", "ADVISORY_PATH requirements[2].paths[4]",
			"ADVISORY_TEXT requirements[2].paths[5]", "ADVISORY_PATH requirements[2].paths[5]",
			"ADVISORY_LIMIT requirements[2].reasons",
		}},
		"too many":        {mutate(func(document map[string]any) { document["requirements"] = tooMany }), nil},
		"empty summary":   {summary(" "), []string{"ADVISORY_TEXT overview.summary"}},
		"control summary": {summary("a\x01b"), []string{"ADVISORY_TEXT overview.summary"}},
		"long summary": {
			summary(strings.Repeat("s", advisorySummaryLimit+1)), []string{"ADVISORY_LIMIT overview.summary"},
		},
		"summary type": {
			mutate(func(document map[string]any) { overview(document)["summary"] = 3 }),
			[]string{"ADVISORY_SCHEMA overview.summary"},
		},
		"constructs": {summary("![image](x.png)\n[^1]\n[ref]: https://example.com\n| a | b |\n| --- | --- |\n" +
			"<https://example.com>"), []string{
			"ADVISORY_MARKDOWN overview.summary", "ADVISORY_MARKDOWN overview.summary",
			"ADVISORY_MARKDOWN overview.summary", "ADVISORY_MARKDOWN overview.summary",
			"ADVISORY_MARKDOWN overview.summary", "ADVISORY_MARKDOWN overview.summary",
		}},
		"code is literal": {summary("Use `[a](b)` here.\n\n```\n<div>[x](y)</div>\n```\n\n- a < b, *and* **c**"), nil},
	}
	for name, test := range cases {
		_, problems := validateAdvisoryDocument(test.raw, "example", "implementation")
		keys := problemKeys(problems)
		if name == "too many" {
			if !slices.Contains(keys, "ADVISORY_LIMIT requirements") {
				t.Fatalf("%s: problems = %v", name, keys)
			}
			continue
		}
		if name == "oversize" || name == "not JSON" || name == "trailing" || name == "not object" {
			if len(keys) != 1 || !strings.HasPrefix(keys[0], test.want[0]) {
				t.Fatalf("%s: problems = %v", name, keys)
			}
			continue
		}
		slices.Sort(keys)
		want := slices.Clone(test.want)
		slices.Sort(want)
		if !slices.Equal(keys, want) {
			t.Fatalf("%s: problems = %v, want %v", name, keys, want)
		}
	}
	if text := (AdvisoryProblem{Code: "X", Message: "m"}).String(); text != "X m" {
		t.Fatalf("problem string = %q", text)
	}
}

func TestAdvisoryPathsAreRecognized(t *testing.T) {
	for file, want := range map[string]bool{
		"openspec/changes/example/advisory/implementation.json":            true,
		"openspec/changes/example/advisory/plan.json":                      true,
		"openspec/changes/archive/2026-01-01-example/advisory/plan.json":   true,
		"openspec/changes/archive/2026-01-01-example/proposal.md":          false,
		"openspec/changes/archive/advisory/plan.json":                      false,
		"openspec/changes/example/specs/advisory/spec.md":                  false,
		"openspec/changes/example/proposal.md":                             false,
		"docs/changes/example/advisory/plan.json":                          false,
		"openspec/specs/example/advisory/plan.json":                        false,
		"advisory/plan.json":                                               false,
		"openspec/changes/archive/2026-01-01-example/advisory":             false,
		"openspec/changes/example/advisory":                                false,
		"openspec/changes/archive/2026-01-01-example/specs/advisory/a.md":  false,
		"openspec/changes/archive/2026-01-01-example/advisory/nested/a.md": true,
	} {
		if got := isCoordinationPath(file); got != want {
			t.Errorf("isCoordinationPath(%q) = %v", file, got)
		}
	}
}

// recordFixtureAdvisory records a valid advisory of a phase for its current
// digest and returns the stored file's bytes.
func recordFixtureAdvisory(t *testing.T, root, phase, summary string) []byte {
	t.Helper()
	snapshot := wholeReview(t, root, phase)
	document := advisoryDocument(snapshot.Digest)
	document["phase"] = phase
	advisoryPart(t, document, "overview")["summary"] = summary
	if phase == reviewPhasePlan {
		firstRequirement(t, document)["paths"] = []any{}
	}
	if _, err := RecordAdvisory(context.Background(), RecordAdvisoryRequest{
		Root: root, Raw: marshalAdvisory(t, document), RequestedBy: AdvisoryRequester{Via: "cli"},
	}); err != nil {
		t.Fatal(err)
	}
	return []byte(readTestFile(t, root, advisoryRelativePath("example", phase)))
}

// @verifies scn.advisoryreview.cae59cb56ace.unit
func TestRecordingAnAdvisoryReplacesOnlyItsPhase(t *testing.T) {
	root := advisoryFixture(t)
	recordFixtureAdvisory(t, root, reviewPhaseImplementation, "First assessment.")
	plan := recordFixtureAdvisory(t, root, reviewPhasePlan, "Plan assessment.")
	second := recordFixtureAdvisory(t, root, reviewPhaseImplementation, "Second assessment.")
	if readTestFile(t, root, advisoryRelativePath("example", "plan")) != string(plan) {
		t.Fatal("recording the implementation advisory changed the plan advisory")
	}
	var stored AdvisoryV1
	if err := json.Unmarshal(second, &stored); err != nil || stored.Overview.Summary != "Second assessment." {
		t.Fatalf("stored = %s", second)
	}
	entries, err := os.ReadDir(filepath.Join(root, "openspec", "changes", "example", "advisory"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("advisory directory = %v %v", entries, err)
	}
}

// @verifies scn.advisoryreview.ec11b585655f.unit
func TestACurrentAdvisoryLeavesTheDigestUnchanged(t *testing.T) {
	root := advisoryFixture(t)
	before := wholeReview(t, root, reviewPhaseImplementation)
	if before.Advisory != nil {
		t.Fatalf("advisory before recording = %#v", before.Advisory)
	}
	recordFixtureAdvisory(t, root, reviewPhaseImplementation, "Check the value.")
	after := wholeReview(t, root, reviewPhaseImplementation)
	if after.Digest != before.Digest || after.Repository.InputDigest != before.Repository.InputDigest ||
		!slices.Equal(after.Implementation.ChangedFiles, before.Implementation.ChangedFiles) {
		t.Fatalf("digest %s -> %s, changed files %v -> %v", before.Digest, after.Digest,
			before.Implementation.ChangedFiles, after.Implementation.ChangedFiles)
	}
	if after.Advisory == nil || after.Advisory.State != advisoryStateCurrent ||
		after.Advisory.InputDigest != after.Digest {
		t.Fatalf("advisory = %#v", after.Advisory)
	}
	focused := mustChangeReview(t, root, ReviewSelection{RequirementID: advisoryRequirementID})
	if focused.Digest == after.Digest || !reflect.DeepEqual(focused.Advisory, after.Advisory) {
		t.Fatalf("focused advisory = %#v", focused.Advisory)
	}
	content, err := json.Marshal(after.Advisory)
	if err != nil || !strings.HasPrefix(string(content), `{"state":"current","schemaVersion":1,"change":"example"`) {
		t.Fatalf("flat advisory = %s", content)
	}
	if plan := wholeReview(t, root, reviewPhasePlan); plan.Advisory != nil {
		t.Fatalf("plan advisory = %#v", plan.Advisory)
	}
	specs, err := ComposeReviewSnapshot(root, ReviewRequest{Scope: ReviewScope{Kind: "specs", ID: "specs"}})
	if err == nil && specs.Advisory != nil {
		t.Fatalf("specification advisory = %#v", specs.Advisory)
	}
}

// @verifies scn.advisoryreview.858f23e41ef9.unit
func TestAnAdvisoryTurnsStaleWhenTheChangeMovesOn(t *testing.T) {
	root := advisoryFixture(t)
	recordFixtureAdvisory(t, root, reviewPhaseImplementation, "Check the value.")
	before := wholeReview(t, root, reviewPhaseImplementation)
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"export const more = 2;\n")
	after := wholeReview(t, root, reviewPhaseImplementation)
	if after.Digest == before.Digest || after.Advisory == nil || after.Advisory.State != advisoryStateStale ||
		after.Advisory.InputDigest != before.Digest || after.Advisory.Overview.Summary != "Check the value." {
		t.Fatalf("advisory after the change moved = %#v", after.Advisory)
	}
	writeFixture(t, root, advisoryRelativePath("example", "implementation"),
		strings.Replace(readTestFile(t, root, advisoryRelativePath("example", "implementation")),
			`"impact": "high"`, `"impact": "huge"`, 1))
	if invalid := wholeReview(t, root, reviewPhaseImplementation).Advisory; invalid.State != advisoryStateInvalid {
		t.Fatalf("stale advisory breaking the contract = %#v", invalid)
	}
}

// @verifies scn.advisoryreview.a99a35bcf145.unit
func TestAnUnreadableAdvisoryIsReportedAsInvalid(t *testing.T) {
	root := advisoryFixture(t)
	without := wholeReview(t, root, reviewPhaseImplementation)
	stored := advisoryRelativePath("example", "implementation")
	writeFixture(t, root, stored, "{not json")
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	if snapshot.Advisory == nil || snapshot.Advisory.State != advisoryStateInvalid ||
		snapshot.Advisory.AdvisoryV1 != nil ||
		!slices.Equal(problemKeys(snapshot.Advisory.Problems), []string{"ADVISORY_UNREADABLE"}) {
		t.Fatalf("advisory = %#v", snapshot.Advisory)
	}
	snapshot.Advisory = nil
	if !reflect.DeepEqual(snapshot, without) {
		t.Fatal("an invalid advisory changed the rest of the snapshot")
	}
	document := advisoryDocument(without.Digest)
	firstRequirement(t, document)["id"] = "req.demo.ffffffffffff"
	writeFixture(t, root, stored, string(marshalAdvisory(t, document)))
	if keys := problemKeys(wholeReview(t, root, reviewPhaseImplementation).Advisory.Problems); !slices.Equal(keys,
		[]string{"ADVISORY_UNKNOWN_REQUIREMENT requirements[0].id"}) {
		t.Fatalf("unknown requirement = %v", keys)
	}
	path := filepath.Join(root, filepath.FromSlash(stored))
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	unreadable := wholeReview(t, root, reviewPhaseImplementation).Advisory
	if unreadable.State != advisoryStateInvalid ||
		unreadable.Problems[0].Code != advisoryUnreadable {
		t.Fatalf("unreadable advisory = %#v", unreadable)
	}
}

// @verifies scn.advisoryreview.1fe66a0e51c0.unit
func TestAnAdvisoryChangesNoVerdict(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	type verdicts struct {
		code        int
		check       string
		status      ReviewAggregate
		attention   []ReviewAttentionItem
		actions     []ReviewAction
		human       HumanReviewState
		eligibility ArchiveEligibility
	}
	observe := func() verdicts {
		code, stdout, _ := runCommand(t, "check", "--root", root, "--change", "example", "--json")
		snapshot := wholeReview(t, root, reviewPhaseImplementation)
		return verdicts{
			code: code, check: stdout, status: snapshot.Status, attention: snapshot.Attention,
			actions: snapshot.Actions, human: snapshot.HumanReview, eligibility: mustEligibility(t, root),
		}
	}
	before := observe()
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	document := advisoryDocument(snapshot.Digest)
	firstRequirement(t, document)["paths"] = []any{}
	advisoryPart(t, document, "overview")["impact"] = "high"
	if _, err := RecordAdvisory(context.Background(), RecordAdvisoryRequest{
		Root: root, Raw: marshalAdvisory(t, document), RequestedBy: AdvisoryRequester{Via: "cli"},
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fixtureGit(t, root, "status", "--porcelain"), "advisory/") {
		t.Fatal("the advisory is not an uncommitted file")
	}
	after := observe()
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("an advisory changed a verdict:\nbefore %#v\nafter  %#v", before, after)
	}
	if !before.eligibility.Eligible {
		t.Fatalf("fixture not eligible: %#v", before.eligibility)
	}
}
