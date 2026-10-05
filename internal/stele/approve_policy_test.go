package stele

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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
}

// policyDecisions are the plan decisions of the fixture's log, in order.
func policyDecisions(t *testing.T, root string) []PlanDecision {
	t.Helper()
	return readChangeLog(t, root).Decisions
}

// @verifies scn.approvalpolicy.95762d47cfdd.unit
func TestApprovingByPolicyRecordsOneDecisionWithItsEvidence(t *testing.T) {
	policy := `{"version":2,"classifier":{"command":["node","classify.mjs"]},` +
		`"ratings":{"routine":["ui","cli","policy"]},"rules":[{"id":"small","maxScenarios":9}]}`
	root := ratedProject(t, policy, classifierRoutine)
	code, stdout, stderr := approveByPolicy(t, root)
	if code != 0 || strings.Count(stdout, "✓ approved") != 3 || !strings.Contains(stdout,
		"by Stele policy (via policy)") {
		t.Fatalf("approve --policy = %d, %q, %q", code, stdout, stderr)
	}
	decisions := policyDecisions(t, root)
	if len(decisions) != 1 {
		t.Fatalf("decisions = %#v", decisions)
	}
	decision := decisions[0]
	if decision.Via != viaPolicy || decision.Reviewer != "Stele policy" || decision.Email != "" ||
		decision.Login != "" || decision.Policy == nil || decision.Policy.Version != 2 ||
		decision.Policy.Rating != ratingRoutine || decision.Policy.Rule != "small" ||
		decision.Policy.Source.Kind != ratingSourceClassifier ||
		decision.Policy.Source.Generator.Name != "classifier" ||
		decision.Policy.Source.CommandDigest == "" || decision.Policy.Digest == "" ||
		decision.Policy.PlanDigest == "" ||
		decision.Policy.Facts.Scenarios != 2 || !decisionIntact(decision) {
		t.Fatalf("decision = %#v", decision)
	}
	if readChangeLog(t, root).SchemaVersion != approvalLogPolicyVersion {
		t.Fatalf("log version = %d", readChangeLog(t, root).SchemaVersion)
	}
	for _, id := range []string{evidenceScenarioID + ".unit", evidenceScenarioID + ".e2e", otherScenarioID + ".unit"} {
		approval := planApproval(t, root, id)
		if approval.Via != viaPolicy || approval.Approver != "Stele policy" || approval.Decision != decision.ID {
			t.Fatalf("approval of %s = %#v", id, approval)
		}
	}
	if !strings.Contains(stdout, "Review digest now: "+planDigest(t, root)) {
		t.Fatalf("digest not printed:\n%s", stdout)
	}
	if report := verifyFixture(t, root, "proposal"); len(diagnosticsWithCode(report.Diagnostics,
		"PLAN_UNAPPROVED")) != 0 ||
		len(diagnosticsWithCode(report.Diagnostics, "PLAN_POLICY_NOT_MET")) != 0 {
		t.Fatalf("diagnostics = %#v", report.Diagnostics)
	}
	again, _, stderr := approveByPolicy(t, root)
	if again != 0 {
		t.Fatalf("a second run = %d, %q", again, stderr)
	}
}

// planApproval is the approval of an entry of the fixture's plan.
func planApproval(t *testing.T, root, id string) EvidenceApproval {
	t.Helper()
	for _, planned := range readEvidencePlan(t, root, changePlanPath).Scenarios {
		for _, entry := range planned.Evidence {
			if entry.ID == id && entry.Approval != nil {
				return *entry.Approval
			}
		}
	}
	t.Fatalf("%s has no approval", id)
	return EvidenceApproval{}
}

// @verifies scn.approvalpolicy.bc74845c5876.unit
func TestApprovingByPolicyIsRefusedWhenThePolicyDoesNotAllowIt(t *testing.T) {
	policy := `{"version":1,"classifier":{"command":["node","classify.mjs"]},` +
		`"ratings":{"routine":["ui","cli","policy"]},"rules":[{"id":"tiny","maxScenarios":1}]}`
	cases := map[string]func(t *testing.T) string{
		"rated high": func(t *testing.T) string {
			return ratedProject(t, `{"version":1,"classifier":{"command":["node","classify.mjs"]},`+
				`"ratings":{"routine":["ui","cli","policy"]}}`, classifierHigh)
		},
		"no current rating": func(t *testing.T) string { return policyProject(t, policy) },
		"meets no rule":     func(t *testing.T) string { return ratedProject(t, policy, classifierRoutine) },
	}
	wants := map[string]string{
		"rated high": "rating high", "no current rating": "unrated", "meets no rule": "rule tiny",
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			root := setup(t)
			plan := readTestFile(t, root, changePlanPath)
			code, stdout, stderr := approveByPolicy(t, root)
			if code != 2 || stdout != "" || !strings.Contains(stderr, wants[name]) ||
				!strings.Contains(stderr, "does not allow policy to approve") ||
				!strings.Contains(stderr, "a person approves this plan") || strings.Contains(stderr, "--policy") {
				t.Fatalf("approve --policy = %d, %q, %q", code, stdout, stderr)
			}
			if readTestFile(t, root, changePlanPath) != plan || fileExists(filepath.Join(root, changeLogPath)) {
				t.Fatal("a refused approval wrote files")
			}
		})
	}
}

// @verifies scn.approvalpolicy.7a188a1ca925.unit
func TestApprovingByPolicyReadsOnlyThePolicyAtHEAD(t *testing.T) {
	root := ratedProject(t, `{"version":1,"classifier":{"command":["node","classify.mjs"]},`+
		`"ratings":{"routine":["ui","cli","policy"]},"rules":[{"id":"tiny","maxScenarios":1}]}`, classifierRoutine)
	// The rule is loosened in the working tree without being committed.
	mutateFile(t, root, "stele.config.json", `"maxScenarios":1`, `"maxScenarios":9`)
	plan := readTestFile(t, root, changePlanPath)
	code, stdout, stderr := approveByPolicy(t, root)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "commits it") ||
		!strings.Contains(stderr, "differs from the one at HEAD") {
		t.Fatalf("uncommitted policy = %d, %q, %q", code, stdout, stderr)
	}
	if readTestFile(t, root, changePlanPath) != plan || fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused approval wrote files")
	}
	// Outside a Git repository there is no committed policy at all.
	outside := ratedProject(t, `{"version":1,"classifier":{"command":["node","classify.mjs"]},`+
		`"ratings":{"routine":["ui","cli","policy"]}}`, classifierRoutine)
	if err := os.RemoveAll(filepath.Join(outside, ".git")); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := approveByPolicy(t, outside); code != 2 || !strings.Contains(stderr, "not a Git repository") {
		t.Fatalf("outside Git = %d, %q", code, stderr)
	}
}

// @verifies scn.approvalpolicy.8cb7946bd7e7.unit
func TestApprovingByPolicyRefusesAChangedPlanAndAnIncompletePlan(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	code, stdout, stderr := approveByPolicy(t, root, "--expect-digest", "sha256:old")
	current := planDigest(t, root)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "current review digest is "+current) {
		t.Fatalf("stale digest = %d, %q, %q", code, stdout, stderr)
	}
	if code, _, stderr := approveByPolicy(t, root, "--expect-digest", current); code != 0 {
		t.Fatalf("the shown digest = %d, %q", code, stderr)
	}
	incomplete := ratedProject(t, policyJSON, classifierRoutine)
	writeEvidencePlan(t, incomplete, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic.")},
	})
	before := readTestFile(t, incomplete, changePlanPath)
	stubClassifier(t, classifierRoutine, nil)
	classifyProject(t, incomplete)
	code, stdout, stderr = approveByPolicy(t, incomplete)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "PLAN_EVIDENCE_MISSING") ||
		readTestFile(t, incomplete, changePlanPath) != before || fileExists(filepath.Join(incomplete, changeLogPath)) {
		t.Fatalf("incomplete plan = %d, %q, %q", code, stdout, stderr)
	}
}

func TestApprovingByPolicyRefusesOptionsThatNarrowTheDecision(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	for option, arguments := range map[string][]string{
		"--all": {"--all"}, "--yes": {"--yes"}, "--confirmed-in-chat": {"--confirmed-in-chat"},
		"--show": {"--show"}, "--group": {"--group", "level"}, "--skip": {"--skip", "x"},
		"--level": {"--level", "unit"}, "--requirement": {"--requirement", "r"},
		"--scenario": {"--scenario", "s"}, "--evidence": {"--evidence", "e"},
		"--capability": {"--capability", "c"}, "--target": {"--target", "t"}, "--by": {"--by", "Ada"},
	} {
		code, _, stderr := approveByPolicy(t, root, arguments...)
		if code != 2 || !strings.Contains(stderr, "cannot be combined with "+option) {
			t.Fatalf("%s = %d, %q", option, code, stderr)
		}
	}
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, root, "--specs", "--policy"); code != 2 ||
		!strings.Contains(stderr, "--policy needs --change ID") {
		t.Fatalf("--specs = %d, %q", code, stderr)
	}
	if code, _, stderr := runApprove(t, root, "--change", "example", "--policy", "--start", "--no-start"); code != 2 ||
		!strings.Contains(stderr, "--start cannot be combined") {
		t.Fatalf("--start --no-start = %d, %q", code, stderr)
	}
	if fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused approval wrote files")
	}
}

// @verifies scn.approvalpolicy.13cf921318ae.unit
func TestAnAgentsApprovalOfAHighRatedChangeIsRefused(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierHigh)
	plan := readTestFile(t, root, changePlanPath)
	stubApprovalEnvironment(t, false, "")
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--confirmed-in-chat", "--expect-digest",
		planDigest(t, root))
	if code != 2 || stdout != "" || !strings.Contains(stderr,
		"high by the classifier: It changes a rule others rely on.") ||
		!strings.Contains(stderr, "interactive terminal") || !strings.Contains(stderr, "browser review") ||
		!strings.Contains(stderr, "overrides the rating") || strings.Contains(stderr, "--override") ||
		strings.Contains(stderr, "classify") {
		t.Fatalf("confirmed in chat = %d, %q, %q", code, stdout, stderr)
	}
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes"); code != 2 ||
		!strings.Contains(stderr, "does not allow agent-confirmed") {
		t.Fatalf("non-interactive approval = %d, %q", code, stderr)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = backend.ApprovePlan(t.Context(), mcpApprovePlanInput{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
		EvidenceIDs: []string{evidenceScenarioID + ".unit"}, Reviewer: "Ada", ExpectedDigest: planDigest(t, root),
	})
	var refused *PolicyRefusedError
	if !errors.As(err, &refused) || refused.Rating.Rating != ratingHigh {
		t.Fatalf("MCP approval tool = %v", err)
	}
	if readTestFile(t, root, changePlanPath) != plan || fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused approval wrote files")
	}
	// A person is never gated: a terminal approval of the same plan records no policy.
	stubApprovalEnvironment(t, true, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes"); code != 0 {
		t.Fatalf("terminal approval = %d, %q", code, stderr)
	}
	if decisions := policyDecisions(t, root); len(decisions) != 1 || decisions[0].Via != viaCLI ||
		decisions[0].Policy != nil || readChangeLog(t, root).SchemaVersion >= approvalLogPolicyVersion {
		t.Fatalf("decisions = %#v", decisions)
	}
}

// @verifies scn.approvalpolicy.d5eca802bceb.unit
func TestAnAgentConfirmedApprovalOfARoutineChangeRecordsItsRating(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	stubApprovalEnvironment(t, false, "")
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--confirmed-in-chat", "--expect-digest",
		planDigest(t, root))
	if code != 0 || strings.Count(stdout, "✓ approved") != 3 {
		t.Fatalf("confirmed in chat = %d, %q, %q", code, stdout, stderr)
	}
	decision := policyDecisions(t, root)[0]
	if decision.Via != viaAgentConfirmed || decision.Reviewer != "Jens" || decision.Policy == nil ||
		decision.Policy.Rating != ratingRoutine || decision.Policy.Source.Generator.Model != "stub-1" ||
		decision.Policy.Version != 1 || decision.Policy.PlanDigest == "" || decision.Policy.Rule != "" ||
		!decisionIntact(decision) {
		t.Fatalf("decision = %#v", decision)
	}
	if report := verifyFixture(t, root, "proposal"); len(diagnosticsWithCode(report.Diagnostics,
		"PLAN_POLICY_NOT_MET")) != 0 ||
		len(diagnosticsWithCode(report.Diagnostics, "PLAN_UNAPPROVED")) != 0 {
		t.Fatalf("diagnostics = %#v", report.Diagnostics)
	}
}

// @verifies scn.approvalpolicy.06b324890dfb.unit
func TestHumanOnlyProjectRefusesPolicyAndAgentApprovals(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "classify.mjs", "// the classifier\n")
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","approval":{"agents":false},`+
		`"approvalPolicy":`+policyJSON+"}\n")
	commitFixture(t, root)
	stubClassifier(t, classifierRoutine, nil)
	classifyProject(t, root)
	plan := readTestFile(t, root, changePlanPath)
	for name, arguments := range map[string][]string{
		"--policy":            {"--change", "example", "--policy"},
		"--confirmed-in-chat": {"--change", "example", "--confirmed-in-chat", "--expect-digest", planDigest(t, root)},
	} {
		stubApprovalEnvironment(t, false, "")
		code, stdout, stderr := runApprove(t, root, arguments...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "requires a human to approve") {
			t.Fatalf("%s = %d, %q, %q", name, code, stdout, stderr)
		}
	}
	if _, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: root, Review: planReviewRequest, AllShown: true, Approver: policyReviewer, Via: viaPolicy,
		ExpectedDigest: planDigest(t, root),
	}); !errors.Is(err, errHumanApprovalRequired) {
		t.Fatalf("the service = %v", err)
	}
	if readTestFile(t, root, changePlanPath) != plan || fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused approval wrote files")
	}
	scenario := fixtureScenario(t, root, evidenceScenarioID)
	forged := entry(evidenceScenarioID, "unit", "Pure logic.")
	forged.Approval = &EvidenceApproval{
		Approver: policyReviewer, Date: "2026-10-04", Via: viaPolicy, Digest: evidenceDigest(scenario, forged),
	}
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {forged, entry(evidenceScenarioID, "e2e", "The shipped binary.")},
		otherScenarioID:    {entry(otherScenarioID, "unit", "Pure logic.")},
	})
	report := verifyFixture(t, root, "proposal")
	found := diagnosticsWithCode(report.Diagnostics, "PLAN_APPROVAL_NOT_ALLOWED")
	if len(found) != 1 || !strings.Contains(found[0].Message, "approved via policy") ||
		len(diagnosticsWithCode(report.Diagnostics, "PLAN_POLICY_NOT_MET")) != 0 {
		t.Fatalf("diagnostics = %#v", report.Diagnostics)
	}
}

// @verifies scn.approvalpolicy.051109e9999f.unit
func TestThePolicyProvenanceIsValidOnlyForPlanApprovals(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	if _, err := RecordReviewDecision(RecordReviewRequest{
		Root: root, Reviewer: "Stele policy", Via: viaPolicy, Decision: "approved",
	}); err == nil || !strings.Contains(err.Error(), "unsupported review provenance") ||
		strings.Contains(err.Error(), "policy,") {
		t.Fatalf("review record = %v", err)
	}
	if _, err := ArchiveChange(ArchiveRequest{
		Root: root, Change: "example", Actor: ArchiveActor{Reviewer: "Stele policy", Via: viaPolicy},
	}); err == nil || !strings.Contains(err.Error(), "unsupported archive provenance") {
		t.Fatalf("archive = %v", err)
	}
	if _, err := RecordRatingOverride(RatingOverrideRequest{
		Root: root, Change: "example", Rating: ratingRoutine, Reason: "small", Reviewer: "Stele policy", Via: viaPolicy,
	}); err == nil || !strings.Contains(err.Error(), "overridden by a person") {
		t.Fatalf("override = %v", err)
	}
	ui := uiFixture(t)
	if _, err := approveUIMappings(uiApprovalRequest{
		root: ui, scope: changeScope("checkout"),
		via: viaPolicy,
	}); err == nil ||
		!strings.Contains(err.Error(), "unsupported UI approval provenance") {
		t.Fatalf("UI mapping = %v", err)
	}
	// Hand-edited files with the provenance are invalid.
	writeFixture(t, root, defaultReviewRecordPath,
		`{"schemaVersion":1,"decisions":[{"scope":{"kind":"change","id":"example"},`+
			`"reviewer":"Stele policy","date":"2026-10-04","decision":"approved",`+
			`"snapshotDigest":"sha256:x","via":"policy"}]}`)
	if _, err := ComposeReviewSnapshot(root, planReviewRequest); err == nil ||
		!strings.Contains(err.Error(), "cannot be recorded with via policy") {
		t.Fatalf("review record = %v", err)
	}
	if problem := uiApprovalProblem(&UiApproval{
		Approver: "x", Date: "2026-10-04", Via: viaPolicy, Digest: digestOf("a"), InventoryDigest: digestOf("b"),
	}); problem == "" {
		t.Fatal("a UI approval with via policy is valid")
	}
	for _, via := range []string{viaUI, "local-review", viaAgentConfirmed} {
		if !knownOutsidePlan(via) {
			t.Fatalf("%s is refused outside plan approvals", via)
		}
	}
	if knownOutsidePlan("elsewhere") || knownOutsidePlan(viaPolicy) || recordableOutsidePlan(viaPolicy) {
		t.Fatal("an unknown or plan-only provenance is accepted outside plan approvals")
	}
	if names := provenanceNames(true); !slices.Equal(names, []string{"ui", "cli", "agent-confirmed"}) {
		t.Fatalf("names = %v", names)
	}
}

func TestAPolicyApprovalLeavesTheUIMappingsPending(t *testing.T) {
	root := uiFixture(t)
	parsed, _ := ParseSpecs(root, "checkout")
	file := evidencePlanFile{SchemaVersion: 2, ChangeID: "checkout", Scenarios: map[string]ScenarioEvidence{}}
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			file.Scenarios[scenario.ID] = ScenarioEvidence{Evidence: []EvidenceEntry{
				{ID: scenario.ID + ".unit", Level: "unit", Rationale: "Pure logic."},
			}}
		}
	}
	content, _ := MarshalDeterministic(file)
	writeFixture(t, root, "openspec/changes/checkout/linkage-plan.json", string(content))
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	writeFixture(t, root, "classify.mjs", "// the classifier\n")
	writeFixture(t, root, "stele.config.json", policyConfigFile(policyJSON))
	commitFixture(t, root)
	stubClassifier(t, classifierRoutine, nil)
	if _, err := ClassifyChange(t.Context(), ClassifyRequest{Root: root, Change: "checkout"}); err != nil {
		t.Fatal(err)
	}
	stubApprovalEnvironment(t, false, "")
	if code, stdout, stderr := runApprove(t, root, "--change", "checkout", "--policy"); code != 0 ||
		!strings.Contains(stdout, "via policy") {
		t.Fatalf("approve --policy = %d, %q, %q", code, stdout, stderr)
	}
	for _, scope := range readUIPlanFile(t, root).Scopes {
		if scope.Approval != nil {
			t.Fatalf("a policy approval approved the UI mapping %s", scope.ID)
		}
	}
	log, err := readApprovalLog(diskFiles{}, filepath.Join(root, "openspec/changes/checkout/approval-log.json"))
	if err != nil || len(log.Decisions) != 1 || log.Decisions[0].Kind != "" {
		t.Fatalf("log = %#v, %v", log, err)
	}
}

func TestApprovingByPolicyNeedsAnActiveChangeAndRecordsOnlyAsThePolicy(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	stubApprovalEnvironment(t, false, "")
	if code, stdout, stderr := runApprove(t, root, "--change", "missing", "--policy"); code != 2 || stdout != "" ||
		stderr == "" {
		t.Fatalf("unknown change = %d, %q, %q", code, stdout, stderr)
	}
	for name, request := range map[string]PlanApprovalRequest{
		"another reviewer": {Approver: "Ada"}, "an email": {Approver: policyReviewer, Email: "policy@example.com"},
	} {
		request.Root, request.Review, request.AllShown, request.Via = root, planReviewRequest, true, viaPolicy
		request.ExpectedDigest = planDigest(t, root)
		if _, err := ApprovePlanEntries(request); err == nil || !strings.Contains(err.Error(), "recorded as") {
			t.Fatalf("%s = %v", name, err)
		}
	}
	if fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatal("a refused approval wrote the log")
	}
}
