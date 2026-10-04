package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// stubArchiveOpenSpec replaces OpenSpec strict validation with a pass and
// makes any OpenSpec archive run fail the test.
// terminalActor is a person archiving at a terminal.
var terminalActor = ArchiveActor{Reviewer: "Jens", Via: "cli"}

func stubArchiveOpenSpec(t *testing.T) {
	t.Helper()
	validate, archive := validateProjectOpenSpec, runArchiveOpenSpec
	t.Cleanup(func() { validateProjectOpenSpec, runArchiveOpenSpec = validate, archive })
	validateProjectOpenSpec = func(string, verificationScope) (bool, error) { return true, nil }
	runArchiveOpenSpec = func(string, ...string) (string, error) {
		t.Error("OpenSpec archive must not run")
		return "", errors.New("unexpected archive")
	}
}

// linkBundledOpenSpec makes the repository's pinned OpenSpec the project's.
func linkBundledOpenSpec(t *testing.T, root string) {
	t.Helper()
	bundled, err := filepath.Abs(filepath.Join("..", "..", "node_modules", "@fission-ai", "openspec"))
	if err != nil || !fileExists(filepath.Join(bundled, "bin", "openspec.js")) {
		t.Fatalf("bundled OpenSpec CLI is missing at %s; run npm ci", bundled)
	}
	if err := os.MkdirAll(filepath.Join(root, "node_modules", "@fission-ai"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bundled, filepath.Join(root, "node_modules", "@fission-ai", "openspec")); err != nil {
		t.Fatal(err)
	}
}

// archiveFixture is a committed change "example" that core lets archive: an
// approved plan, passing runs on the current inputs, and a human approval of
// the current implementation review. It also has an earlier archived change.
func archiveFixture(t *testing.T) (string, string) {
	t.Helper()
	return configuredArchiveFixture(t, "")
}

// configuredArchiveFixture is archiveFixture with a stele.config.json.
func configuredArchiveFixture(t *testing.T, config string) (string, string) {
	t.Helper()
	return preparedArchiveFixture(t, config, func(string) {})
}

// preparedArchiveFixture is configuredArchiveFixture with more files that
// prepare writes before the fixture is committed and approved.
func preparedArchiveFixture(t *testing.T, config string, prepare func(root string)) (string, string) {
	t.Helper()
	root := reviewFixture(t)
	prepare(root)
	if config != "" {
		writeFixture(t, root, "stele.config.json", config)
	}
	if err := os.Remove(filepath.Join(root, "tests", "e2e", "value.test.mts")); err != nil {
		t.Fatal(err)
	}
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic."))},
		otherScenarioID:    {approved(t, root, entry(otherScenarioID, "unit", "Pure logic."))},
	})
	writeFixture(t, root, "tests/value.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+evidenceScenarioID+".unit\nvoid test(\"returns the value\", () => {});\n"+
		"// @verifies "+otherScenarioID+".unit\nvoid test(\"reports the missing value\", () => {});\n")
	writeFixture(t, root, ".gitignore", "artifacts/\nnode_modules/\n")
	writeFixture(t, root, "openspec/config.yaml", "schema: spec-driven\n")
	writeFixture(t, root, "openspec/changes/example/tasks.md", "## 1. Build\n\n- [x] 1.1 Return the value\n")
	writeFixture(t, root, "openspec/changes/archive/2026-01-01-earlier/proposal.md", "## Why\n\nEarlier.\n")
	revision := gitCommit(t, root)
	digest := mustChangeReview(t, root, ReviewSelection{}).Repository.InputDigest
	writeStoredRuns(t, root, digest, revision,
		storedRun("tests/value.test.mts", "returns the value", "passed", digest),
		storedRun("tests/value.test.mts", "reports the missing value", "passed", digest))
	return root, recordDecision(t, root, ReviewSelection{}, "approved").Digest
}

func mustEligibility(t *testing.T, root string) ArchiveEligibility {
	t.Helper()
	eligibility, err := ComputeArchiveEligibility(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	return eligibility
}

func blockerCodes(eligibility ArchiveEligibility) []string {
	codes := make([]string, 0, len(eligibility.Blockers))
	for _, blocker := range eligibility.Blockers {
		codes = append(codes, blocker.Code+" "+blocker.Target)
	}
	return codes
}

// projectFiles digests every project file outside .git, whose index Git may
// refresh while reading.
func projectFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := treeDigests(root)
	maps.DeleteFunc(files, func(path, _ string) bool { return strings.HasPrefix(path, ".git/") })
	return files
}

// @verifies scn.changearchive.f72656fc4676.integration
func TestArchiveEligibilityReportsAnEligibleChange(t *testing.T) {
	root, _ := archiveFixture(t)
	linkBundledOpenSpec(t, root)
	before := projectFiles(t, root)
	code, stdout, stderr := runCommand(t, "archive", "--root", root, "--change", "example", "--dry-run", "--json")
	var eligibility ArchiveEligibility
	if err := json.Unmarshal([]byte(stdout), &eligibility); err != nil || code != 0 {
		t.Fatalf("code %d, stdout %s, stderr %s", code, stdout, stderr)
	}
	_, review, _ := runCommand(t, "review", "--root", root, "--change", "example", "--json")
	var snapshot ReviewSnapshotV1
	if err := json.Unmarshal([]byte(review), &snapshot); err != nil {
		t.Fatal(err)
	}
	if !eligibility.Eligible || eligibility.Digest != snapshot.Digest || len(eligibility.Blockers) != 0 ||
		eligibility.Change != "example" {
		t.Fatalf("eligibility = %#v, review digest %s", eligibility, snapshot.Digest)
	}
	if after := projectFiles(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("a dry run changed files")
	}
	code, stdout, _ = runCommand(t, "archive", "--root", root, "--change", "example", "--dry-run")
	if code != 0 || !strings.Contains(stdout, "✓ example can be archived") {
		t.Fatalf("human dry run: %d %s", code, stdout)
	}
}

// @verifies scn.changearchive.3646e5f8ca7c.unit
func TestArchiveEligibilityBlocksOnTheVerificationPlan(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	stale := approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic."))
	stale.Rationale = "Reworded after the approval."
	agent := approved(t, root, entry(evidenceScenarioID, "e2e", "The journey."))
	agent.Approval.Via = "agent-confirmed"
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {stale, agent},
		otherScenarioID:    {entry(otherScenarioID, "unit", "Pure logic.")},
	})
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	eligibility := mustEligibility(t, root)
	codes := blockerCodes(eligibility)
	for _, want := range []string{
		"PLAN_APPROVAL_STALE " + evidenceScenarioID + ".unit", "PLAN_UNAPPROVED " + evidenceScenarioID + ".e2e",
		"PLAN_UNAPPROVED " + otherScenarioID + ".unit",
	} {
		if !contains(codes, want) {
			t.Fatalf("blockers %v lack %s", codes, want)
		}
	}
	if eligibility.Eligible || !strings.HasPrefix(codes[0], "PLAN_") {
		t.Fatalf("eligibility = %#v", eligibility)
	}
}

// @verifies scn.changearchive.6ff7a86217fb.unit
func TestArchiveEligibilityBlocksOnFailingOrStaleEvidence(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	digest := mustChangeReview(t, root, ReviewSelection{}).Repository.InputDigest
	writeStoredRuns(t, root, digest, "r1", storedRun("tests/value.test.mts", "returns the value", "failed", digest))
	codes := blockerCodes(mustEligibility(t, root))
	if !contains(codes, "EVIDENCE_FAILED "+evidenceScenarioID+".unit") ||
		!contains(codes, "EVIDENCE_NOT_RUN "+otherScenarioID+".unit") {
		t.Fatalf("blockers = %v", codes)
	}
	writeStoredRuns(t, root, digest, "r1",
		storedRun("tests/value.test.mts", "returns the value", "passed", digest),
		storedRun("tests/value.test.mts", "reports the missing value", "passed", digest))
	writeFixture(t, root, "tests/value.test.mts", readTestFile(t, root, "tests/value.test.mts")+
		"// @verifies scn.demo.999999999999.unit\n")
	codes = blockerCodes(mustEligibility(t, root))
	if !contains(codes, "EVIDENCE_STALE "+evidenceScenarioID+".unit") || !strings.Contains(strings.Join(codes, "\n"),
		"CHECK_FAILED tests/value.test.mts:6") {
		t.Fatalf("blockers = %v", codes)
	}
}

// @verifies scn.changearchive.3696890315c3.unit
func TestArchiveEligibilityBlocksOnTheHumanReview(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	record := filepath.Join(root, defaultReviewRecordPath)
	approvedRecord, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if codes := blockerCodes(mustEligibility(t, root)); !reflect.DeepEqual(codes, []string{"REVIEW_MISSING example"}) {
		t.Fatalf("no decision: %v", codes)
	}
	recordDecision(t, root, ReviewSelection{Path: "openspec/changes/example/specs/demo/spec.md"}, "approved")
	recordDecision(t, root, ReviewSelection{}, "changes-requested")
	if codes := blockerCodes(mustEligibility(t, root)); !reflect.DeepEqual(codes, []string{"REVIEW_MISSING example"}) {
		t.Fatalf("only a partial approval: %v", codes)
	}
	writeFixture(t, root, defaultReviewRecordPath, string(approvedRecord))
	recordDecision(t, root, ReviewSelection{ScenarioID: otherScenarioID}, "changes-requested")
	codes := blockerCodes(mustEligibility(t, root))
	if !reflect.DeepEqual(codes, []string{"REVIEW_CHANGES_REQUESTED " + otherScenarioID}) {
		t.Fatalf("later changes requested: %v", codes)
	}
	writeFixture(t, root, defaultReviewRecordPath, string(approvedRecord))
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// newer\n")
	fixtureGit(t, root, "commit", "--quiet", "--all", "--message", "newer")
	codes = blockerCodes(mustEligibility(t, root))
	if !contains(codes, "REVIEW_STALE example") {
		t.Fatalf("stale approval: %v", codes)
	}
	for _, target := range []struct {
		selection ReviewSelection
		want      string
	}{
		{ReviewSelection{RequirementID: "req"}, "req"}, {ReviewSelection{Path: "p"}, "p"},
	} {
		if got := decisionTarget(ReviewScope{ID: "example"}, target.selection); got != target.want {
			t.Fatalf("target %#v = %s", target.selection, got)
		}
	}
}

// @verifies scn.changearchive.54a74d5bd31f.integration
func TestArchiveEligibilityBlocksOnUncommittedFiles(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
		readTestFile(t, root, "openspec/changes/example/specs/demo/spec.md")+"\n")
	writeFixture(t, root, "notes.md", "unrelated\n")
	snapshot := mustChangeReview(t, root, ReviewSelection{})
	snapshot.Implementation.ChangedFiles = []ReviewChangedFile{
		{Path: "src/demo.mts", Status: "modified"}, {Path: "artifacts/review.json", Status: "added"},
	}
	writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// edit\n")
	blockers := worktreeBlockers(root, "example", snapshot)
	codes := blockerCodes(ArchiveEligibility{Blockers: blockers})
	if !reflect.DeepEqual(codes, []string{
		"WORKTREE_DIRTY openspec/changes/example/specs/demo/spec.md", "WORKTREE_DIRTY src/demo.mts",
	}) {
		t.Fatalf("blockers = %v", codes)
	}
	original := executeReviewGit
	t.Cleanup(func() { executeReviewGit = original })
	executeReviewGit = func(string, ...string) ([]byte, bool) { return nil, false }
	if blockers := worktreeBlockers(root, "example", snapshot); len(blockers) != 1 || blockers[0].Target != "" {
		t.Fatalf("unreadable status = %#v", blockers)
	}
}

// @verifies scn.changearchive.a3f7c7ce034c.integration
func TestArchiveAnEligibleChangeKeepsEveryPieceOfHistory(t *testing.T) {
	root, digest := archiveFixture(t)
	linkBundledOpenSpec(t, root)
	changeFiles := treeDigests(filepath.Join(root, "openspec", "changes", "example"))
	earlier := treeDigests(filepath.Join(root, "openspec", "changes", "archive", "2026-01-01-earlier"))
	record, err := os.ReadFile(filepath.Join(root, defaultReviewRecordPath))
	if err != nil {
		t.Fatal(err)
	}
	result, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", ExpectedDigest: digest, Date: "2026-10-01T06:00:00Z",
		Actor: ArchiveActor{Reviewer: "Jens", Via: "cli"},
	})
	if err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(root, filepath.FromSlash(result.ArchiveDir))
	if !result.Archived || !strings.HasSuffix(result.ArchiveDir, "-example") ||
		!reflect.DeepEqual(result.Specs, []string{"openspec/specs/demo/spec.md"}) || result.Digest != digest {
		t.Fatalf("result = %#v", result)
	}
	archived := treeDigests(directory)
	delete(archived, archivedByFile)
	for name := range archived {
		if _, kept := changeFiles[name]; !kept && strings.HasPrefix(name, "events/") {
			delete(archived, name)
		}
	}
	if !reflect.DeepEqual(archived, changeFiles) ||
		fileExists(filepath.Join(root, "openspec", "changes", "example", "tasks.md")) {
		t.Fatalf("archived files = %v, want %v", archived, changeFiles)
	}
	got := treeDigests(filepath.Join(root, "openspec", "changes", "archive", "2026-01-01-earlier"))
	if !reflect.DeepEqual(got, earlier) {
		t.Fatalf("the earlier archive changed")
	}
	if after, _ := os.ReadFile(filepath.Join(root, defaultReviewRecordPath)); !bytes.Equal(after, record) {
		t.Fatalf("the review record changed")
	}
	spec := readTestFile(t, root, "openspec/specs/demo/spec.md")
	if !strings.HasPrefix(spec, "<!-- stele: spec v") || !strings.Contains(spec, "req.demo.aaaaaaaaaaaa") {
		t.Fatalf("current specification = %s", spec)
	}
	var by archivedByRecord
	if !readJSON(filepath.Join(directory, archivedByFile), &by) || by.Digest != digest ||
		by.Actor != (ArchiveActor{Reviewer: "Jens", Via: "cli"}) || by.Revision == "" {
		t.Fatalf("archived-by = %#v", by)
	}
	code, _, stderr := runCommand(t, "annotate", "--root", root, "--specs", "--check")
	if code != 0 {
		t.Fatalf("current specifications need repair: %s", stderr)
	}
}

// @verifies scn.changearchive.3dde2c09af7e.unit
func TestArchiveRefusesAStaleDigest(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, digest := archiveFixture(t)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", strings.Replace(
		readTestFile(t, root, "openspec/changes/example/specs/demo/spec.md"), "stored value", "saved value", 1))
	fixtureGit(t, root, "commit", "--quiet", "--all", "--message", "reword")
	before := projectFiles(t, root)
	_, err := ArchiveChange(ArchiveRequest{Root: root, Change: "example", ExpectedDigest: digest, Actor: terminalActor})
	var conflict *ReviewConflict
	if !errors.As(err, &conflict) || conflict.CurrentDigest == digest {
		t.Fatalf("err = %v", err)
	}
	if !reflect.DeepEqual(before, projectFiles(t, root)) {
		t.Fatalf("a refused archive changed files")
	}
}

// @verifies scn.changearchive.b238359747b2.unit
func TestArchiveRefusesABlockedChange(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic."))},
		otherScenarioID:    {entry(otherScenarioID, "unit", "Pure logic.")},
	})
	fixtureGit(t, root, "commit", "--quiet", "--all", "--message", "unapprove")
	current := mustEligibility(t, root)
	before := projectFiles(t, root)
	_, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", ExpectedDigest: current.Digest, Actor: terminalActor,
	})
	var blocked *ArchiveBlockedError
	if !errors.As(err, &blocked) || !contains(blockerCodes(blocked.Eligibility), "PLAN_UNAPPROVED "+otherScenarioID+
		".unit") || !strings.Contains(err.Error(), "cannot be archived yet: PLAN_UNAPPROVED") {
		t.Fatalf("err = %v", err)
	}
	if !reflect.DeepEqual(before, projectFiles(t, root)) {
		t.Fatalf("a refused archive changed files")
	}
}

func TestArchiveReportsFailuresWithoutLosingHistory(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, digest := archiveFixture(t)
	if _, err := ComputeArchiveEligibility(root, "archive"); !errors.Is(err, errArchiveUnknownChange) {
		t.Fatalf("archive directory: %v", err)
	}
	if _, err := ComputeArchiveEligibility(root, "missing"); !errors.Is(err, errArchiveUnknownChange) {
		t.Fatalf("missing change: %v", err)
	}
	runArchiveOpenSpec = func(string, ...string) (string, error) { return "invalid change", errors.New("exit 1") }
	request := ArchiveRequest{Root: root, Change: "example", ExpectedDigest: digest, Actor: terminalActor}
	if _, err := ArchiveChange(request); err == nil || !strings.Contains(err.Error(), "invalid change") {
		t.Fatalf("OpenSpec failure: %v", err)
	}
	runArchiveOpenSpec = func(string, ...string) (string, error) { return "", nil }
	if _, err := ArchiveChange(request); err == nil || !strings.Contains(err.Error(), "found 0") {
		t.Fatalf("no archive directory: %v", err)
	}
	runArchiveOpenSpec = func(root string, _ ...string) (string, error) {
		history := filepath.Join(root, "openspec", "changes", "archive")
		if err := os.Rename(filepath.Join(root, "openspec", "changes", "example"),
			filepath.Join(history, "2026-10-01-example")); err != nil {
			return "", err
		}
		return "", os.Remove(filepath.Join(history, "2026-01-01-earlier", "proposal.md"))
	}
	if _, err := ArchiveChange(request); err == nil ||
		!strings.Contains(err.Error(), "lost history: openspec/changes/archive/2026-01-01-earlier/proposal.md") {
		t.Fatalf("lost history: %v", err)
	}
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	request.Actor.Via = "agent-confirmed"
	if _, err := ArchiveChange(request); !errors.Is(err, errHumanApprovalRequired) {
		t.Fatalf("agent archive in a human-only project: %v", err)
	}
	if got := errorText(nil); got != "no details" {
		t.Fatalf("error text = %q", got)
	}
}

// movingArchive stands in for OpenSpec's archive: it moves the change into
// the archive, then applies more to the moved directory.
func movingArchive(then func(directory string) error) func(string, ...string) (string, error) {
	return func(root string, arguments ...string) (string, error) {
		directory := filepath.Join(root, "openspec", "changes", "archive", "2026-10-01-"+arguments[1])
		if err := os.Rename(filepath.Join(root, "openspec", "changes", arguments[1]), directory); err != nil {
			return "", err
		}
		return "", then(directory)
	}
}

func TestArchiveEligibilityPropagatesFailures(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	writeFixture(t, root, "openspec/changes/empty/proposal.md", "## Why\n")
	if _, err := ComputeArchiveEligibility(root, "empty"); err == nil {
		t.Fatal("a change without specifications has an eligibility")
	}
	original := absolutePath
	absolutePath = func(string) (string, error) { return "", errors.New("absolute failed") }
	_, err := ComputeArchiveEligibility("relative", "example")
	absolutePath = original
	if err == nil {
		t.Fatal("an unresolvable root has an eligibility")
	}
	verify := verifyArchiveScope
	t.Cleanup(func() { verifyArchiveScope = verify })
	verifyArchiveScope = func(verifyRequest) (Report, error) { return Report{}, errors.New("verify failed") }
	if _, err := ComputeArchiveEligibility(root, "example"); err == nil || err.Error() != "verify failed" {
		t.Fatalf("verification failure: %v", err)
	}
	verifyArchiveScope = verify
	validateProjectOpenSpec = func(string, verificationScope) (bool, error) { return false, errors.New("bad spec") }
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
		strings.Replace(readTestFile(t, root, "openspec/changes/example/specs/demo/spec.md"),
			"<!-- stele: spec v1 -->\n", "", 1)+"\n#### Scenario: Without ID\n- **WHEN** x\n- **THEN** y\n")
	codes := strings.Join(blockerCodes(mustEligibility(t, root)), "\n")
	eligibility := mustEligibility(t, root)
	messages := make([]string, 0)
	for _, blocker := range eligibility.Blockers {
		messages = append(messages, blocker.Message)
	}
	joined := strings.Join(messages, "\n")
	if !strings.Contains(joined, "OpenSpec strict validation failed: bad spec") ||
		!strings.Contains(joined, "Verification-IDs: ") || !strings.Contains(joined, "Annotations: ") {
		t.Fatalf("check blockers = %s\n%s", codes, joined)
	}
	writeFixture(t, root, "stele.config.json", "{")
	if _, err := ComputeArchiveEligibility(root, "example"); err == nil {
		t.Fatal("an invalid configuration has an eligibility")
	}
}

func TestArchiveUIBlockersFollowTheCaptureVerdicts(t *testing.T) {
	if blockers := uiBlockers(nil); len(blockers) != 0 {
		t.Fatalf("no UI plan = %#v", blockers)
	}
	scopes := []UiReportScope{
		{ID: "ui.a", Verdict: "passed"},
		{ID: "ui.b", Verdict: "failed"},
		{ID: "ui.c", Verdict: "stale"},
		{ID: "ui.d", Verdict: "missing"},
	}
	blockers := uiBlockers(&UiReportSection{Scopes: scopes})
	if codes := blockerCodes(ArchiveEligibility{Blockers: blockers}); !reflect.DeepEqual(codes, []string{
		"EVIDENCE_FAILED ui.b", "EVIDENCE_STALE ui.c", "EVIDENCE_NOT_RUN ui.d",
	}) {
		t.Fatalf("UI blockers = %v", codes)
	}
	if got := decisionTarget(ReviewScope{ID: "example"}, ReviewSelection{}); got != "example" {
		t.Fatalf("whole change target = %s", got)
	}
}

func TestArchiveReportsRepairAndRecordFailures(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, digest := archiveFixture(t)
	request := ArchiveRequest{Root: root, Change: "example", ExpectedDigest: digest, Actor: terminalActor}
	lockDirectory := projectLockDirectory
	t.Cleanup(func() { projectLockDirectory = lockDirectory })
	blocked := filepath.Join(t.TempDir(), "file")
	writeFixture(t, filepath.Dir(blocked), "file", "")
	projectLockDirectory = func() string { return filepath.Join(blocked, "locks") }
	if _, err := ArchiveChange(request); err == nil || !strings.Contains(err.Error(), "project lock") {
		t.Fatalf("lock failure: %v", err)
	}
	projectLockDirectory = lockDirectory
	if _, err := ArchiveChange(ArchiveRequest{Root: root, Change: "missing", Actor: terminalActor}); !errors.Is(err,
		errArchiveUnknownChange) {
		t.Fatalf("unknown change: %v", err)
	}
	runArchiveOpenSpec = movingArchive(func(directory string) error {
		return os.Remove(filepath.Join(directory, "tasks.md"))
	})
	if _, err := ArchiveChange(request); err == nil || !strings.Contains(err.Error(),
		"lost history: openspec/changes/archive/2026-10-01-example/tasks.md") {
		t.Fatalf("lost change file: %v", err)
	}
}

func TestArchiveReportsAFailedRepairOrRecord(t *testing.T) {
	for _, failure := range []string{"repair", "record"} {
		t.Run(failure, func(t *testing.T) {
			stubArchiveOpenSpec(t)
			root, digest := archiveFixture(t)
			repair, write := repairArchivedSpecs, writeArchivedBy
			t.Cleanup(func() { repairArchivedSpecs, writeArchivedBy = repair, write })
			if failure == "repair" {
				repairArchivedSpecs = func(string, verificationScope, string) error {
					return errors.New("repair failed")
				}
			} else {
				writeArchivedBy = func(string, any) error { return errors.New("write failed") }
			}
			runArchiveOpenSpec = movingArchive(func(string) error { return nil })
			_, err := ArchiveChange(ArchiveRequest{
				Root: root, Change: "example", ExpectedDigest: digest, Actor: terminalActor,
			})
			want := choose(failure == "repair", "repair failed", "write failed")
			if err == nil || !strings.Contains(err.Error(), want) ||
				(failure == "repair" && !strings.Contains(err.Error(),
					"stele annotate --specs --targets-from openspec/changes/archive/2026-10-01-example")) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// @verifies scn.approvalpolicy.c30e4e7e2205.unit
func TestAPolicyApprovalDoesNotWaiveTheImplementationReviewOrTheArchive(t *testing.T) {
	root := reviewFixture(t)
	if err := os.Remove(filepath.Join(root, "tests", "e2e", "value.test.mts")); err != nil {
		t.Fatal(err)
	}
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic.")},
		otherScenarioID:    {entry(otherScenarioID, "unit", "Pure logic.")},
	})
	writeFixture(t, root, "tests/value.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+evidenceScenarioID+".unit\nvoid test(\"returns the value\", () => {});\n"+
		"// @verifies "+otherScenarioID+".unit\nvoid test(\"reports the missing value\", () => {});\n")
	writeFixture(t, root, ".gitignore", "artifacts/\nnode_modules/\n")
	writeFixture(t, root, "openspec/config.yaml", "schema: spec-driven\n")
	writeFixture(t, root, "openspec/changes/example/tasks.md", "## 1. Build\n\n- [x] 1.1 Return the value\n")
	writeFixture(t, root, "classify.mjs", "// the classifier\n")
	writeFixture(t, root, "stele.config.json", policyConfigFile(policyJSON))
	gitCommit(t, root)
	stubClassifier(t, classifierRoutine, nil)
	classifyProject(t, root)
	if code, _, stderr := approveByPolicy(t, root); code != 0 {
		t.Fatalf("approve --policy = %d, %q", code, stderr)
	}
	revision := gitCommit(t, root)
	digest := mustChangeReview(t, root, ReviewSelection{}).Repository.InputDigest
	writeStoredRuns(t, root, digest, revision,
		storedRun("tests/value.test.mts", "returns the value", "passed", digest),
		storedRun("tests/value.test.mts", "reports the missing value", "passed", digest))
	// Implemented and verified, but no person has reviewed the implementation.
	stubArchiveOpenSpec(t)
	eligibility := mustEligibility(t, root)
	codes := blockerCodes(eligibility)
	if eligibility.Eligible || !contains(codes, "REVIEW_MISSING example") || len(codes) != 1 {
		t.Fatalf("blockers = %v", codes)
	}
	if _, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", ExpectedDigest: eligibility.Digest, Actor: terminalActor,
	}); err == nil {
		t.Fatal("a change without an implementation review was archived")
	}
	if _, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", ExpectedDigest: eligibility.Digest,
		Actor: ArchiveActor{Reviewer: policyReviewer, Via: viaPolicy},
	}); err == nil || !strings.Contains(err.Error(), "unsupported archive provenance") {
		t.Fatalf("a policy archive = %v", err)
	}
	recorded := recordDecision(t, root, ReviewSelection{}, "approved")
	if eligible := mustEligibility(t, root); !eligible.Eligible || eligible.Digest != recorded.Digest {
		t.Fatalf("after a person reviewed: %#v", eligible)
	}
}
