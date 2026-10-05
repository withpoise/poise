package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func runApprovals(t *testing.T, root string, arguments ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"approvals", "--root", root}, arguments...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// @verifies scn.planapproval.753b8fc80ce8.unit
func TestApprovalsListWhoApprovedWhatWhenAndHow(t *testing.T) {
	root := evidenceFixture(t)
	legacy := approved(t, root, entry(evidenceScenarioID, "e2e", "The shipped binary."))
	legacy.Approval.Via = "agent-confirmed"
	integration := approved(t, root, entry(evidenceScenarioID, "integration", "The real store."))
	integration.Approval.Via = "agent-confirmed"
	older := approved(t, root, entry(otherScenarioID, "integration", "The real store."))
	older.Approval.Date = "2025-12-01"
	other := approved(t, root, entry(evidenceScenarioID, "e2e", "Second journey."))
	other.ID, other.Approval.Approver = evidenceScenarioID+".e2e.2", "Another"
	other.Approval.Digest = evidenceDigest(fixtureScenario(t, root, evidenceScenarioID), other)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic."), legacy, integration, other},
		otherScenarioID: {
			entry(otherScenarioID, "unit", "Pure logic."), entry(otherScenarioID, "e2e", "Journey."), older,
		},
	})
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes", "--level", "unit"); code != 0 {
		t.Fatalf("cli decision = %d, %q", code, stderr)
	}
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{otherScenarioID + ".e2e"}, Approver: "Ana",
		Date: "2026-09-20", Via: viaUI, ExpectedDigest: planDigest(t, root),
	}); err != nil {
		t.Fatal(err)
	}
	plan := readEvidencePlan(t, root, changePlanPath)
	reworded := plan.Scenarios[evidenceScenarioID].Evidence
	reworded[0].Rationale = "Pure logic, reworded."
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: reworded, otherScenarioID: plan.Scenarios[otherScenarioID].Evidence,
	})

	code, stdout, stderr := runApprovals(t, root, "--change", "example")
	if code != 0 {
		t.Fatalf("approvals = %d, %q", code, stderr)
	}
	log := readChangeLog(t, root)
	localReview := strings.Index(stdout, "2026-09-20  Ana  via ui  "+log.Decisions[1].ID)
	cli := strings.Index(stdout, "2026-09-17  Jens  via cli  "+log.Decisions[0].ID)
	unrecorded := strings.Index(stdout, "Approvals not recorded in a decision:\n"+
		"2026-01-01  Another  via cli\n  "+evidenceScenarioID+".e2e.2 current\n"+
		"2026-01-01  Reviewer  via agent-confirmed\n  "+evidenceScenarioID+".e2e current\n  "+
		evidenceScenarioID+".integration current\n"+
		"2025-12-01  Reviewer  via cli\n  "+otherScenarioID+".integration current\n")
	if localReview < 0 || cli < localReview || unrecorded < cli ||
		!strings.Contains(stdout, "  approved  "+evidenceScenarioID+".unit  stale\n") ||
		!strings.Contains(stdout, "  approved  "+otherScenarioID+".unit  current\n") ||
		!strings.Contains(stdout, "2 approved, 0 rejected, 0 skipped · review sha256:") {
		t.Fatalf("approvals output:\n%s", stdout)
	}
	_, first, _ := runApprovals(t, root, "--change", "example", "--json")
	_, second, _ := runApprovals(t, root, "--change", "example", "--json")
	var audit ApprovalAuditV1
	if first != second || json.Unmarshal([]byte(first), &audit) != nil || audit.SchemaVersion != 1 ||
		len(audit.Decisions) != 2 || audit.Decisions[0].Via != viaUI ||
		len(audit.Unrecorded) != 3 || audit.Unrecorded[1].Via != "agent-confirmed" {
		t.Fatalf("json = %s", first)
	}
}

func TestApprovalsReportEveryEntryState(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, false, "")
	if code, stdout, _ := runApprovals(t, root, "--change", "example"); code != 0 ||
		stdout != "Approvals, change example\nNo approvals are recorded.\n" {
		t.Fatalf("empty = %d, %q", code, stdout)
	}
	digest := planDigest(t, root)
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{evidenceScenarioID + ".unit"},
		Reject: []string{evidenceScenarioID + ".e2e"}, Skip: []string{otherScenarioID + ".unit"},
		Approver: "Jens", Date: "2026-09-18", Via: "cli", ExpectedDigest: digest, Note: "first pass",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{otherScenarioID + ".unit"},
		Approver: "Jens", Date: "2026-09-18", Via: "cli", ExpectedDigest: planDigest(t, root),
	}); err != nil {
		t.Fatal(err)
	}
	log := readChangeLog(t, root)
	// A decision whose approvals were never written, an edited decision, and
	// a removed entry.
	orphan := log.Decisions[1]
	orphan.Date, orphan.Entries = "2026-09-19", []DecidedEntry{{ID: otherScenarioID + ".e2e", Outcome: "approved"}}
	orphan.ID = decisionID(orphan)
	edited := log.Decisions[0]
	edited.Note = "edited by hand"
	log.Decisions = append(log.Decisions, orphan)
	log.Decisions[0] = edited
	if err := writeJSON(root+"/"+changeLogPath, log); err != nil {
		t.Fatal(err)
	}
	plan := readEvidencePlan(t, root, changePlanPath)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: plan.Scenarios[evidenceScenarioID].Evidence[1:],
		otherScenarioID: append(plan.Scenarios[otherScenarioID].Evidence,
			entry(otherScenarioID, "e2e", "Journey.")),
		"scn.demo.ffffffffffff": {entry("scn.demo.ffffffffffff", "unit", "Undeclared.")},
	})
	code, stdout, stderr := runApprovals(t, root, "--change", "example")
	if code != 0 {
		t.Fatalf("approvals = %d, %q", code, stderr)
	}
	for _, shown := range []string{
		"2026-09-19  Jens  via cli  " + orphan.ID + "\n",
		"  approved  " + otherScenarioID + ".e2e  not-applied\n",
		"(altered: it no longer matches its ID)\n",
		"  Note: edited by hand\n",
		"  approved  " + evidenceScenarioID + ".unit  removed\n",
		"  rejected  " + evidenceScenarioID + ".e2e  current\n",
		"  skipped   " + otherScenarioID + ".unit  superseded\n",
		"  approved  " + otherScenarioID + ".unit  current\n",
	} {
		if !strings.Contains(stdout, shown) {
			t.Fatalf("approvals lack %q:\n%s", shown, stdout)
		}
	}
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
		strings.Replace(evidenceSpec, "it is returned", "it is returned unchanged", 1))
	if _, stdout, _ = runApprovals(t, root, "--change", "example"); !strings.Contains(stdout,
		"  rejected  "+evidenceScenarioID+".e2e  stale\n") {
		t.Fatalf("reworded rejection:\n%s", stdout)
	}
	writeFixture(t, root, changeLogPath, "{")
	if code, _, _ := runApprovals(t, root, "--change", "example"); code != 2 {
		t.Fatalf("broken log = %d", code)
	}
	if code, _, _ := runApprovals(t, root, "--change", "absent"); code != 2 {
		t.Fatalf("unknown change = %d", code)
	}
}

func TestApprovalsOfTheCurrentSpecifications(t *testing.T) {
	archived := archivedFixture(t)
	writeFixture(t, archived, "openspec/changes/archive/2026-02-01-new/linkage-plan.json",
		`{"schemaVersion":2,"changeId":"new","scenarios":{"`+evidenceScenarioID+`":{"evidence":[{"id":"`+
			evidenceScenarioID+`.unit","level":"unit","rationale":"r"}]}}}`)
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, archived, "--specs", "--all", "--yes"); code != 0 {
		t.Fatalf("specs approval = %d, %q", code, stderr)
	}
	code, stdout, _ := runApprovals(t, archived, "--specs")
	if code != 0 || !strings.HasPrefix(stdout, "Approvals, current specifications\n") ||
		!strings.Contains(stdout, "openspec/changes/archive/2026-02-01-new/linkage-plan.json") {
		t.Fatalf("specs approvals = %d:\n%s", code, stdout)
	}
}

// @verifies scn.planapproval.10aa18c1b7af.unit
func TestApprovalsListUIMappingDecisions(t *testing.T) {
	root := pendingTwoScopeFixture(t)
	stubUIApproval(t)
	body := `{"change":"checkout","phase":"plan","uiId":"` + uiFlowScope + `","mappings":["` + uiComponentScope +
		`"],"digest":"` + planUIDigest(t, root) + `","reviewer":"Ada"}`
	if response := hostRecorderRequest(archiveHostHandler(t, root, "checkout"), http.MethodPost, "api/ui-approve",
		body); response.Code != http.StatusOK {
		t.Fatalf("ui approve = %d %s", response.Code, response.Body.String())
	}
	members := flowMembers()
	members[0].Title = "Basket"
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", members))
	code, stdout, stderr := runApprovals(t, root, "--change", "checkout")
	decision := readUILog(t, root).Decisions[0]
	if code != 0 || !strings.Contains(stdout, "2026-09-17  Ada  via ui  "+decision.ID+"  UI mappings\n") ||
		!strings.Contains(stdout, "  approved  "+uiFlowScope+"  stale\n") ||
		!strings.Contains(stdout, "  approved  "+uiComponentScope+"  current\n") {
		t.Fatalf("approvals = %d, %q:\n%s", code, stderr, stdout)
	}
	_, content, _ := runApprovals(t, root, "--change", "checkout", "--json")
	var audit ApprovalAuditV1
	if json.Unmarshal([]byte(content), &audit) != nil || len(audit.Decisions) != 1 ||
		audit.Decisions[0].Kind != decisionKindUI || audit.Decisions[0].Phase != reviewPhasePlan {
		t.Fatalf("json = %s", content)
	}
	original := loadAuditUIContext
	t.Cleanup(func() { loadAuditUIContext = original })
	loadAuditUIContext = func(string, verificationScope) (Report, *uiModel, error) {
		return Report{}, nil, errors.New("unreadable UI review")
	}
	if code, _, stderr := runApprovals(t, root, "--change", "checkout"); code != 2 ||
		!strings.Contains(stderr, "unreadable UI review") {
		t.Fatalf("unreadable UI review = %d, %q", code, stderr)
	}
}

func TestDecidedUIStates(t *testing.T) {
	plan := &uiLoadedPlan{plan: UiPlan{Scopes: []UiScope{
		{ID: "ui.a", Approval: &UiApproval{Approver: "Ada", Date: "2026-10-01", Digest: "m1", InventoryDigest: "i1"}},
		{ID: "ui.b"},
	}}}
	model := &uiModel{scopes: map[string]*uiScopeState{
		"ui.a": {plan: plan, approval: "approved", mapping: "m1"},
		"ui.b": {plan: plan, approval: "pending", mapping: "m2"},
	}}
	decision := PlanDecision{Reviewer: "Ada", Date: "2026-10-01"}
	approvedA := DecidedEntry{ID: "ui.a", Outcome: outcomeApproved, Digest: "m1", InventoryDigest: "i1"}
	for name, test := range map[string]struct {
		model    *uiModel
		decision PlanDecision
		entry    DecidedEntry
		later    bool
		want     string
	}{
		"current":        {model, decision, approvedA, false, "current"},
		"no UI plan":     {nil, decision, approvedA, false, "removed"},
		"removed":        {model, decision, DecidedEntry{ID: "ui.gone", Outcome: outcomeApproved}, false, "removed"},
		"another one":    {model, PlanDecision{Reviewer: "Bo", Date: "2026-10-01"}, approvedA, false, "superseded"},
		"later decision": {model, decision, DecidedEntry{ID: "ui.b", Outcome: outcomeRejected}, true, "superseded"},
		"not applied":    {model, decision, DecidedEntry{ID: "ui.b", Outcome: outcomeApproved}, false, "not-applied"},
		"skipped stays": {
			model, decision, DecidedEntry{ID: "ui.b", Outcome: outcomeSkipped, Digest: "m2"}, false, "current",
		},
		"rejected stales": {
			model, decision, DecidedEntry{ID: "ui.b", Outcome: outcomeRejected, Digest: "m0"}, false, "stale",
		},
	} {
		later := map[string]bool{test.entry.ID: test.later}
		if got := decidedUIState(test.model, test.decision, test.entry, later); got != test.want {
			t.Fatalf("%s: state = %s, want %s", name, got, test.want)
		}
	}
}

// @verifies scn.revieweridentity.d8c4b75083a6.unit
func TestApprovalsListWhoDecidedHowAndTheProof(t *testing.T) {
	cloud := newDecideSigner("cloud", 1)
	root := threeEntryPlan(t)
	pinKeys(t, root, false, cloud.pin(false))
	stubApprovalEnvironment(t, true, "")
	originalEmail := gitUserEmail
	t.Cleanup(func() { gitUserEmail = originalEmail })
	gitUserEmail = func(string) string { return "jens@example.com" }
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes",
		"--evidence", evidenceScenarioID+".unit"); code != 0 {
		t.Fatalf("terminal decision = %d, %q", code, stderr)
	}
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, EvidenceIDs: []string{evidenceScenarioID + ".e2e"}, Approver: "Ana",
		Date: "2026-09-20", Via: viaUI, ExpectedDigest: planDigest(t, root),
	}); err != nil {
		t.Fatal(err)
	}
	// The browser decision was recorded before this change: local-review and a login.
	log := readChangeLog(t, root)
	earlier := log.Decisions[1]
	earlier.Via, earlier.Login = "local-review", "ana@tailnet.example"
	earlier.ID = decisionID(earlier)
	log.Decisions[1] = earlier
	if err := writeJSON(filepath.Join(root, changeLogPath), log); err != nil {
		t.Fatal(err)
	}
	rewritten := map[string][]EvidenceEntry{}
	for id, scenario := range readEvidencePlan(t, root, changePlanPath).Scenarios {
		for index, value := range scenario.Evidence {
			if value.ID == evidenceScenarioID+".e2e" {
				scenario.Evidence[index].Approval.Via = "local-review"
				scenario.Evidence[index].Approval.Decision = earlier.ID
			}
		}
		rewritten[id] = scenario.Evidence
	}
	writeEvidencePlan(t, root, rewritten)
	statement := serviceStatement(t, root)
	statement.Approve, statement.Reject, statement.Skip = []string{otherScenarioID + ".unit"}, []string{}, []string{}
	if code, _, stderr := runDecide(t, root, writeEnvelope(t, statement, cloud.sign(statement))); code != 0 {
		t.Fatalf("service decision = %d, %q", code, stderr)
	}
	code, stdout, stderr := runApprovals(t, root, "--change", "example", "--json")
	var audit ApprovalAuditV1
	if code != 0 || stderr != "" || !decodeJSONString(stdout, &audit) || len(audit.Decisions) != 3 {
		t.Fatalf("approvals = %d, %q, %q", code, stdout, stderr)
	}
	byReviewer := map[string]AuditDecision{}
	for _, decision := range audit.Decisions {
		byReviewer[decision.Reviewer] = decision
	}
	terminal, browser, service := byReviewer["Jens"], byReviewer["Ana"], byReviewer["maya"]
	if terminal.Via != viaCLI || terminal.Email != "jens@example.com" || terminal.Proof != nil ||
		browser.Via != viaUI || browser.Email != "" || browser.Proof != nil || browser.Altered ||
		service.Via != viaUI || service.Email != "maya@example.com" || service.RequestRef != "cloud-req-1" ||
		service.Proof == nil || *service.Proof != (AuditProof{KeyID: "cloud", State: "valid"}) {
		t.Fatalf("audit = %#v", audit.Decisions)
	}
	if strings.Contains(stdout, "ana@tailnet.example") || strings.Contains(stdout, "local-review") {
		t.Fatalf("the audit presents an earlier value or a login: %s", stdout)
	}
	_, text, _ := runApprovals(t, root, "--change", "example")
	for _, want := range []string{
		"Jens <jens@example.com>  via cli", "Ana  via ui", "maya <maya@example.com>  via ui",
		"Request: cloud-req-1", "Proof: key cloud, valid",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
	// The proof is checked against the keys the project pins now.
	other := newDecideSigner("cloud", 2)
	invalid := func(reason string) AuditProof { return AuditProof{KeyID: "cloud", State: "invalid", Reason: reason} }
	for name, test := range map[string]struct {
		keys []string
		want AuditProof
	}{
		"key removed":   {nil, invalid(proofKeyUnknown)},
		"key retired":   {[]string{cloud.pin(true)}, invalid(proofKeyRetired)},
		"key replaced":  {[]string{other.pin(false)}, invalid(proofSignatureFails)},
		"key still set": {[]string{cloud.pin(false)}, AuditProof{KeyID: "cloud", State: "valid"}},
	} {
		pinKeys(t, root, false, test.keys...)
		_, stdout, _ := runApprovals(t, root, "--change", "example", "--json")
		var current ApprovalAuditV1
		if !decodeJSONString(stdout, &current) {
			t.Fatalf("%s: %s", name, stdout)
		}
		for _, decision := range current.Decisions {
			if decision.Reviewer == "maya" && (decision.Proof == nil || *decision.Proof != test.want) {
				t.Fatalf("%s: proof = %#v", name, decision.Proof)
			}
		}
	}
	// A hand-edited outcome breaks the signature and never panics.
	tampered := readChangeLog(t, root)
	tampered.Decisions[2].Entries[0].Outcome = "withdrawn"
	if err := writeJSON(filepath.Join(root, changeLogPath), tampered); err != nil {
		t.Fatal(err)
	}
	pinKeys(t, root, false, cloud.pin(false))
	_, stdout, _ = runApprovals(t, root, "--change", "example", "--json")
	if !strings.Contains(stdout, proofSignatureFails) {
		t.Fatalf("a tampered decision verifies: %s", stdout)
	}
}

// @verifies scn.approvalpolicy.7a5c43057fc8.unit
func TestTheAuditListsAPolicyDecisionAnOverrideAndWhatIsNotMet(t *testing.T) {
	root := decidedByThreeSurfaces(t)
	stubApprovalEnvironment(t, true, "")
	if code, _, stderr := runClassify(t, root, "--change", "example", "--override", "routine", "--reason",
		"A person read it"); code != 0 {
		t.Fatalf("override = %d, %q", code, stderr)
	}
	mutateFile(t, root, changeSpecPath, "## ADDED Requirements", modifiedRequirement[1:]+"\n## ADDED Requirements")
	plan := readEvidencePlan(t, root, changePlanPath)
	plan.Scenarios["scn.demo.eeeeeeeeeeee"] = ScenarioEvidence{Evidence: []EvidenceEntry{
		entry("scn.demo.eeeeeeeeeeee", "unit", "Pure logic."),
	}}
	content, _ := MarshalDeterministic(plan)
	writeFixture(t, root, changePlanPath, string(content))
	code, stdout, stderr := runApprovals(t, root, "--change", "example", "--json")
	var audit ApprovalAuditV1
	if code != 0 || json.Unmarshal([]byte(stdout), &audit) != nil || len(audit.Decisions) != 4 {
		t.Fatalf("approvals = %d, %q, %q", code, stdout, stderr)
	}
	byVia := map[string]AuditDecision{}
	var override AuditDecision
	for _, decision := range audit.Decisions {
		if decision.Kind == decisionKindRating {
			override = decision
		} else {
			byVia[decision.Via] = decision
		}
	}
	policyDecision := byVia[viaPolicy]
	if policyDecision.Policy == nil || policyDecision.Policy.Rating != ratingRoutine ||
		policyDecision.Policy.Version != 1 ||
		policyDecision.Entries[0].State != "not-met" || policyDecision.Reviewer != policyReviewer {
		t.Fatalf("policy decision = %#v", policyDecision)
	}
	if agent := byVia[viaAgentConfirmed]; agent.Policy == nil || agent.Entries[0].State != "not-met" {
		t.Fatalf("agent decision = %#v", agent)
	}
	if person := byVia[viaCLI]; person.Policy != nil || person.Entries[0].State != "current" {
		t.Fatalf("person decision = %#v", person)
	}
	if override.Reviewer != "Jens" || override.Via != viaCLI || override.Rating != ratingRoutine ||
		override.Reason != "A person read it" || override.Current == nil || *override.Current ||
		override.PlanDigest == "" || override.Altered {
		t.Fatalf("override = %#v", override)
	}
	_, text, _ := runApprovals(t, root, "--change", "example")
	for _, want := range []string{
		"via policy", "Policy: version 1, rating routine from classifier classifier stub-1", "rating override",
		"Rating: routine, A person read it (not current)", "not-met",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("audit lacks %q:\n%s", want, text)
		}
	}
	// A rating decision of a fresh plan is current, and the audit of the specifications has none.
	fresh := ratedProject(t, policyJSON, classifierHigh)
	stubApprovalEnvironment(t, true, "")
	if code, _, _ := runClassify(t, fresh, "--change", "example", "--override", "routine", "--reason", "x"); code != 0 {
		t.Fatal("override failed")
	}
	audit = mustAudit(t, fresh)
	if len(audit.Decisions) != 1 || audit.Decisions[0].Current == nil || !*audit.Decisions[0].Current {
		t.Fatalf("audit = %#v", audit)
	}
	if digest := currentPlanDigest(fresh, verificationScope{currentSpecs: true}, approvalDocuments{},
		nil); digest != "" {
		t.Fatalf("specs digest = %q", digest)
	}
}
