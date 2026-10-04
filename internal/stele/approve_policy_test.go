package stele

import (
	"bytes"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

const humanOnlyConfig = `{"schemaVersion":1,"adapter":"openspec","approval":{"agents":false}}`

// @verifies scn.planapproval.cbd3fdbf2fd0.unit
func TestHumanOnlyPolicyRefusesApprovalsRecordedByAnAgent(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	before := readTestFile(t, root, changePlanPath)
	for _, terminal := range []bool{false, true} {
		stubApprovalEnvironment(t, terminal, "")
		for _, command := range [][]string{
			{"approve", "--change", "example", "--confirmed-in-chat"},
			{"ui", "approve", "--change", "example", "--confirmed-in-chat"},
		} {
			var stdout, stderr bytes.Buffer
			code := Run(append(command, "--root", root), &stdout, &stderr)
			message := stderr.String()
			if code != 2 || stdout.Len() != 0 || !strings.Contains(message, "requires a human to approve") ||
				!strings.Contains(message, "interactive terminal") || !strings.Contains(message, "stele open") ||
				strings.Contains(message, "--confirmed-in-chat") {
				t.Fatalf("%v (terminal %v) = %d, %q", command, terminal, code, message)
			}
		}
	}
	if readTestFile(t, root, changePlanPath) != before || fileExists(filepath.Join(root, changeLogPath)) ||
		fileExists(filepath.Join(root, "openspec/changes/example/ui-inventories")) {
		t.Fatal("a refused approval wrote files")
	}
	// The service refuses the provenance itself, before the digest check.
	for name, request := range map[string]PlanApprovalRequest{
		"agent-confirmed": {Via: viaAgentConfirmed}, "MCP tool call": {Via: viaUI, Agent: true},
	} {
		request.Root, request.Review, request.AllShown, request.Approver = root, planReviewRequest, true, "Jens"
		if _, err := ApprovePlanEntries(request); !errors.Is(err, errHumanApprovalRequired) {
			t.Fatalf("%s = %v", name, err)
		}
	}
}

// @verifies scn.planapproval.a3c1b7555041.unit
func TestHumanOnlyPolicyRequiresATerminal(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	before := readTestFile(t, root, changePlanPath)
	stubApprovalEnvironment(t, false, "y\n")
	for _, arguments := range [][]string{
		{"--change", "example", "--all", "--yes"},
		{"--change", "example", "--all", "--expect-digest", planDigest(t, root)},
		{"--change", "example"},
	} {
		code, stdout, stderr := runApprove(t, root, arguments...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "requires a human to approve") {
			t.Fatalf("%v = %d, %q, %q", arguments, code, stdout, stderr)
		}
	}
	if readTestFile(t, root, changePlanPath) != before {
		t.Fatal("a refused approval changed the plan")
	}
	if code, stdout, _ := runApprove(t, root, "--change", "example", "--show"); code != 0 ||
		!strings.Contains(stdout, "Review digest:") {
		t.Fatalf("show under the policy = %d:\n%s", code, stdout)
	}
	stubApprovalEnvironment(t, true, "y\n")
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--all")
	if code != 0 || strings.Count(stdout, "✓ approved") != 3 {
		t.Fatalf("terminal approval = %d, %q, %q", code, stdout, stderr)
	}
}

func TestApprovalPolicyConfiguration(t *testing.T) {
	for _, raw := range []string{`{"agents":"no"}`, `{"agents":false,"via":["cli"]}`, `{}`, `false`} {
		if _, err := parseApprovalPolicy([]byte(raw)); err == nil {
			t.Fatalf("%s was accepted", raw)
		}
	}
	allowed, err := parseApprovalPolicy([]byte(`{"agents":true}`))
	if err != nil || allowed.humanOnly() {
		t.Fatalf("agents true = %#v, %v", allowed, err)
	}
	root := threeEntryPlan(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"approval":{"agents":0}}`)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"verify", "--change", "example", "--root", root}, &stdout, &stderr); code != 2 ||
		!strings.Contains(stderr.String(), "invalid approval") {
		t.Fatalf("invalid policy = %d, %q", code, stderr.String())
	}
	if projectApprovalPolicy(diskFiles{}, root).humanOnly() {
		t.Fatal("an invalid configuration made the project human-only")
	}
}

// @verifies scn.revieweridentity.5a7c8436b3eb.unit
func TestHumanOnlyProjectAcceptsUIAndCLIDecisions(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	stubApprovalEnvironment(t, true, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes",
		"--evidence", evidenceScenarioID+".unit"); code != 0 {
		t.Fatalf("terminal approval = %d, %q", code, stderr)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	handler := newReviewHostHandler(reviewHostConfig{backend: backend, workspace: true, root: backend.root},
		"http://127.0.0.1:43210", "secret")
	body := `{"phase":"plan","scope":{"kind":"change","id":"example"},"selection":{},"reviewer":"Ada",` +
		`"evidenceIds":["` + evidenceScenarioID + `.e2e","` + otherScenarioID + `.unit"],"expectedDigest":"` +
		planDigest(t, root) + `"}`
	if response := hostRecorderRequest(handler, http.MethodPost, "api/approve", body); response.Code != http.StatusOK {
		t.Fatalf("browser approval %d %s", response.Code, response.Body.String())
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 2 || log.Decisions[0].Via != viaCLI || log.Decisions[1].Via != viaUI {
		t.Fatalf("log = %#v", log)
	}
	report := verifyFixture(t, root, "proposal")
	for _, code := range []string{"PLAN_APPROVAL_NOT_ALLOWED", "PLAN_UNAPPROVED", "PLAN_EVIDENCE_INVALID"} {
		if found := diagnosticsWithCode(report.Diagnostics, code); len(found) != 0 {
			t.Fatalf("%s = %#v", code, found)
		}
	}
}

// @verifies scn.revieweridentity.89243ea14fdd.unit
func TestHumanOnlyProjectStillRefusesAgentConfirmedAndTheMCPTool(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	before := readTestFile(t, root, changePlanPath)
	stubApprovalEnvironment(t, false, "")
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--confirmed-in-chat",
		"--expect-digest", planDigest(t, root))
	if code != 2 || stdout != "" || !strings.Contains(stderr, "requires a human to approve") {
		t.Fatalf("--confirmed-in-chat = %d, %q, %q", code, stdout, stderr)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	tool := mcpApprovePlanInput{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
		EvidenceIDs: []string{evidenceScenarioID + ".unit"}, Reviewer: "Ada", ExpectedDigest: planDigest(t, root),
	}
	if _, err := backend.ApprovePlan(t.Context(), tool); !errors.Is(err, errHumanApprovalRequired) {
		t.Fatalf("MCP approval tool = %v", err)
	}
	// The surface decides, not the recorded value: a tool call that records ui is refused too.
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Approver: "Ada", Via: viaUI, Agent: true,
		ExpectedDigest: planDigest(t, root),
	}); !errors.Is(err, errHumanApprovalRequired) {
		t.Fatalf("an agent path recording ui = %v", err)
	}
	if readTestFile(t, root, changePlanPath) != before || fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused approval wrote files")
	}
	// While a request is claimed the same paths are refused and a person is not.
	other := threeEntryPlan(t)
	request := createScenarioRequest(t, other)
	if _, err := claimAs(other, request.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	claimedTool := tool
	claimedTool.ExpectedDigest = planDigest(t, other)
	otherBackend, err := newDiskMCPReviewBackend(other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := otherBackend.ApprovePlan(t.Context(), claimedTool); err == nil ||
		!strings.Contains(err.Error(), request.ID) {
		t.Fatalf("MCP approval tool while claimed = %v", err)
	}
	claimedTool.Via = viaUI
	if _, err := otherBackend.ApprovePlan(t.Context(), claimedTool); err != nil {
		t.Fatalf("a person's browser approval while claimed = %v", err)
	}
}
