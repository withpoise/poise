package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var shownReviewDigest = regexp.MustCompile(`Review digest: (sha256:[0-9a-f]{64})`)

// togetherDigest runs `stele approve --together --show` and returns its
// output and the review digest it prints.
func togetherDigest(t *testing.T, root string, requirements ...string) (string, string) {
	t.Helper()
	arguments := []string{"--change", "example", "--together", "--show"}
	for _, id := range requirements {
		arguments = append(arguments, "--requirement", id)
	}
	code, stdout, stderr := runApprove(t, root, arguments...)
	match := shownReviewDigest.FindStringSubmatch(stdout)
	if code != 0 || match == nil {
		t.Fatalf("show = %d, %q, %q", code, stdout, stderr)
	}
	return stdout, match[1]
}

func TestTogetherRefusesOptionsThatNarrowAStatement(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, false, "")
	together := []string{"--requirement", firstRequirementID, "--together"}
	for _, extra := range [][]string{
		{"--change", "example", "--level", "unit"},
		{"--change", "example", "--target", "ios"},
		{"--change", "example", "--evidence", evidenceScenarioID + ".unit"},
		{"--change", "example", "--scenario", evidenceScenarioID},
		{"--change", "example", "--capability", "demo"},
		{"--change", "example", "--skip", evidenceScenarioID + ".unit"},
		{"--change", "example", "--group", "level"},
		{"--change", "example", "--all"},
		{"--change", "example", "--yes"},
		{"--specs"},
	} {
		code, _, stderr := runApprove(t, root, append(append([]string{}, together...), extra...)...)
		if code != 2 || !strings.Contains(stderr, "--together decides whole requirements and cannot be combined with") {
			t.Fatalf("%v: %d %q", extra, code, stderr)
		}
	}
	first := "--change example --requirement " + firstRequirementID + " --together"
	for arguments, message := range map[string]string{
		"--change example --together":          "--together needs one or more --requirement",
		first + " --show --expect-digest x":    "--show only prints",
		first + " --expect-digest sha256:x":    "the plan changed",
		first + " --confirmed-in-chat":         "--confirmed-in-chat needs --expect-digest",
		first:                                  "needs a human decision",
		"--change example --policy --together": "cannot be combined with --together",
		"--change example --requirement req.demo.ffffffffffff --together --show": "is not part of change",
	} {
		code, _, stderr := runApprove(t, root, strings.Fields(arguments)...)
		if code != 2 || !strings.Contains(stderr, message) {
			t.Fatalf("%s: %d %q", arguments, code, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(root, changeLogPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a refused command wrote the log (%v)", err)
	}
}

func TestTogetherApprovesWhatWasShownOrConfirmed(t *testing.T) {
	root := twoStatementPlan(t)
	stubApprovalEnvironment(t, false, "")
	shown, digest := togetherDigest(t, root, firstRequirementID, secondRequirementID)
	for _, want := range []string{
		"Joint approval, change example", "Requirement: Return value (" + firstRequirementID + ")",
		"Statement: pending · sha256:", "The system SHALL return the stored value.",
		"Scenario: Value is returned (" + evidenceScenarioID + ")",
		evidenceScenarioID + ".e2e · e2e · unapproved", "Rationale: The shipped binary.",
		"--requirement " + firstRequirementID + " --requirement " + secondRequirementID +
			" --together --expect-digest " + digest,
	} {
		if !strings.Contains(shown, want) {
			t.Fatalf("show lacks %q:\n%s", want, shown)
		}
	}
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--requirement", firstRequirementID,
		"--together", "--expect-digest", digest, "--by", "Ada")
	approvedLine := "✓ approved " + firstRequirementID + " together with its evidence by Ada (via cli)"
	if code != 0 || !strings.Contains(stdout, approvedLine) || !strings.Contains(stdout, "Review digest now: sha256:") {
		t.Fatalf("approve = %d, %q, %q", code, stdout, stderr)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 1 || log.Decisions[0].Via != viaCLI || len(log.Decisions[0].Statements) != 1 {
		t.Fatalf("log = %#v", log)
	}
	_, digest = togetherDigest(t, root, secondRequirementID)
	code, stdout, stderr = runApprove(t, root, "--change", "example", "--requirement", secondRequirementID,
		"--together", "--confirmed-in-chat", "--expect-digest", digest)
	if code != 0 || !strings.Contains(stdout, "(via agent-confirmed)") {
		t.Fatalf("confirmed = %d, %q, %q", code, stdout, stderr)
	}
	code, stdout, _ = runApprove(t, root, "--change", "example", "--show", "--requirement", secondRequirementID)
	if code != 0 || !strings.Contains(stdout, "Statements (a requirement with all of its evidence):") ||
		!regexp.MustCompile(`approved\s+`+regexp.QuoteMeta(secondRequirementID)).MatchString(stdout) ||
		strings.Contains(stdout, firstRequirementID+"  sha256") {
		t.Fatalf("statement states = %d:\n%s", code, stdout)
	}
}

func TestTogetherAsksOnceInATerminal(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, true, "n\n")
	together := []string{"--change", "example", "--requirement", firstRequirementID, "--together"}
	code, stdout, _ := runApprove(t, root, together...)
	if code != 0 || !strings.Contains(stdout, "Approve all 1 requirements together with their evidence shown? [y/N]") ||
		!strings.Contains(stdout, "Nothing was approved.") {
		t.Fatalf("declined = %d:\n%s", code, stdout)
	}
	stubApprovalEnvironment(t, true, "y\n")
	if code, stdout, stderr := runApprove(t, root, together...); code != 0 ||
		!strings.Contains(stdout, "✓ approved "+firstRequirementID+" together with its evidence by Jens (via cli)") {
		t.Fatalf("accepted = %d, %q, %q", code, stdout, stderr)
	}
}

func TestTogetherShowsEveryStatementState(t *testing.T) {
	root := twoStatementPlan(t)
	stubApprovalEnvironment(t, false, "")
	decide(t, root, rejectTogether(firstRequirementID, "Name the value."), approveTogether(secondRequirementID))
	shown, _ := togetherDigest(t, root, firstRequirementID, secondRequirementID)
	if !strings.Contains(shown, "Statement: rejected") ||
		!strings.Contains(shown, "rejected by Jens on 2026-10-06 via ui: Name the value.") {
		t.Fatalf("rejected:\n%s", shown)
	}
	writeFixture(t, root, demoSpecPath, strings.Replace(evidenceSpec, firstRequirementOld, firstRequirementNew, 1)+
		strings.Replace(secondRequirementSpec, "clear the stored value", "clear the stored value at once", 1))
	shown, _ = togetherDigest(t, root, firstRequirementID, secondRequirementID)
	for _, want := range []string{
		"Statement: pending", "Earlier: rejected by Jens on 2026-10-06 via ui: Name the value.", "Statement: stale",
		"Approved as: Clear value: The system SHALL clear the stored value.",
	} {
		if !strings.Contains(shown, want) {
			t.Fatalf("show lacks %q:\n%s", want, shown)
		}
	}
	var output bytes.Buffer
	renderStatementStates(&output, options{}, decisionView{})
	if output.Len() != 0 {
		t.Fatalf("a review without a plan printed %q", output.String())
	}
}

func TestTheAuditListsStatementOutcomes(t *testing.T) {
	root := twoStatementPlan(t)
	decide(t, root, approveTogether(firstRequirementID), rejectTogether(secondRequirementID, "Say what clearing does."))
	states := func() map[string]AuditStatement {
		t.Helper()
		code, stdout, stderr := runApprovals(t, root, "--change", "example", "--json")
		var audit ApprovalAuditV1
		if code != 0 || json.Unmarshal([]byte(stdout), &audit) != nil || len(audit.Decisions) != 1 {
			t.Fatalf("audit = %d, %q, %q", code, stdout, stderr)
		}
		listed := map[string]AuditStatement{}
		for _, statement := range audit.Decisions[0].Statements {
			listed[statement.RequirementID] = statement
		}
		return listed
	}
	listed := states()
	first, second := listed[firstRequirementID], listed[secondRequirementID]
	if first.State != "current" || second.Reason != "Say what clearing does." || second.Outcome != outcomeRejected ||
		first.Title != "Return value" {
		t.Fatalf("statements = %#v", listed)
	}
	code, stdout, _ := runApprovals(t, root, "--change", "example")
	if code != 0 || !strings.Contains(stdout, "statement approved "+firstRequirementID+"  current  Return value") ||
		!strings.Contains(stdout, "    Reason: Say what clearing does.") {
		t.Fatalf("text audit = %d:\n%s", code, stdout)
	}
	writeFixture(t, root, demoSpecPath, strings.Replace(evidenceSpec, firstRequirementOld, firstRequirementNew, 1))
	plan := readEvidencePlan(t, root, changePlanPath)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: plan.Scenarios[evidenceScenarioID].Evidence,
		otherScenarioID:    plan.Scenarios[otherScenarioID].Evidence,
	})
	listed = states()
	if listed[firstRequirementID].State != "stale" || listed[secondRequirementID].State != "removed" {
		t.Fatalf("statements after edits = %#v", listed)
	}
}

func TestAStatementWithoutItsLoggedDecisionNamesNone(t *testing.T) {
	root := threeEntryPlan(t)
	decide(t, root, approveTogether(firstRequirementID))
	if err := os.Remove(filepath.Join(root, changeLogPath)); err != nil {
		t.Fatal(err)
	}
	if state := statementOf(t, root, firstRequirementID); state.State != statementApproved || state.Decision != nil {
		t.Fatalf("approved without a log = %#v", state)
	}
	writeFixture(t, root, demoSpecPath, strings.Replace(evidenceSpec, firstRequirementOld, firstRequirementNew, 1))
	if state := statementOf(t, root, firstRequirementID); state.State != statementStale || state.Decision != nil ||
		state.ApprovedAs != nil {
		t.Fatalf("stale without a log = %#v", state)
	}
}

func TestJointDecisionsRefuseOtherShapesAndScopes(t *testing.T) {
	root := threeEntryPlan(t)
	before := planAndLog(t, root)
	for name, change := range map[string]func(*PlanApprovalRequest){
		"blank requirement": func(r *PlanApprovalRequest) { r.Statements[0].RequirementID = " " },
		"approval reason":   func(r *PlanApprovalRequest) { r.Statements[0].Reason = "Looks right." },
		"proof":             func(r *PlanApprovalRequest) { r.Proof = &DecisionProof{KeyID: "k", Signature: "s"} },
	} {
		request := jointRequest(t, root, approveTogether(firstRequirementID))
		change(&request)
		if _, err := ApprovePlanEntries(request); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	implementation := ReviewRequest{Phase: reviewPhaseImplementation, Scope: planReviewRequest.Scope}
	shown, err := ComposeReviewSnapshot(root, implementation)
	if err != nil {
		t.Fatal(err)
	}
	request := jointRequest(t, root, approveTogether(firstRequirementID))
	request.Review, request.ExpectedDigest = implementation, shown.Digest
	if _, err := ApprovePlanEntries(request); err == nil || !strings.Contains(err.Error(), "plan review of a change") {
		t.Fatalf("implementation review = %v", err)
	}
	focused := ReviewRequest{
		Phase: reviewPhasePlan, Scope: planReviewRequest.Scope,
		Selection: ReviewSelection{ScenarioID: evidenceScenarioID},
	}
	if shown, err = ComposeReviewSnapshot(root, focused); err != nil {
		t.Fatal(err)
	}
	request = jointRequest(t, root, approveTogether(firstRequirementID))
	request.Review, request.ExpectedDigest = focused, shown.Digest
	if _, err := ApprovePlanEntries(request); err == nil || !strings.Contains(err.Error(), "does not show all of") {
		t.Fatalf("focused review = %v", err)
	}
	if planAndLog(t, root) != before {
		t.Fatal("a refused request wrote files")
	}

	invalid := evidenceFixture(t)
	writeEvidencePlan(t, invalid, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic.")},
		otherScenarioID:    {{ID: otherScenarioID + ".unit", Level: "unit"}},
	})
	if _, err := ApprovePlanEntries(jointRequest(t, invalid, approveTogether(firstRequirementID))); err == nil ||
		!strings.Contains(err.Error(), "missing rationale") {
		t.Fatalf("invalid entry = %v", err)
	}
}

func TestArchivedJointApprovalsKeepTheirArchivedWording(t *testing.T) {
	root := threeEntryPlan(t)
	decide(t, root, approveTogether(firstRequirementID))
	archive := filepath.Join(root, "openspec/changes/archive/2026-10-06-example")
	if err := os.MkdirAll(filepath.Dir(archive), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "openspec/changes/example"), archive); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "openspec/specs/demo/spec.md", `# demo Specification

## Purpose
Return values.

## Requirements
### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa

The system SHALL return the most recently stored value.

#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb

- **WHEN** a value is stored
- **THEN** it is returned

#### Scenario: Missing value is reported
Verification-ID: scn.demo.cccccccccccc

- **WHEN** no value is stored
- **THEN** an error is reported
`)
	code, stdout, stderr := runApprovals(t, root, "--specs", "--json")
	var audit ApprovalAuditV1
	if code != 0 || json.Unmarshal([]byte(stdout), &audit) != nil || len(audit.Decisions) != 1 {
		t.Fatalf("specs audit = %d, %q, %q", code, stdout, stderr)
	}
	for _, decided := range audit.Decisions[0].Entries {
		if decided.State != "current" {
			t.Fatalf("archived entry = %#v", decided)
		}
	}
	var report bytes.Buffer
	if code := Run([]string{"verify", "--specs", "--stage", "proposal", "--json", "--root", root}, &report,
		io.Discard); !strings.Contains(report.String(), `"verdicts"`) ||
		strings.Contains(report.String(), "PLAN_APPROVAL_STALE") {
		t.Fatalf("specs verification = %d:\n%s", code, report.String())
	}
}
