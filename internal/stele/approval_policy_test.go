package stele

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// evaluated runs the pure evaluation for a provenance over a policy given as
// configuration JSON.
func evaluated(t *testing.T, policy string, humanOnly bool, rating EffectiveRating, facts PolicyFacts,
	provenance string,
) PolicyEvaluation {
	t.Helper()
	config, err := parsePolicyConfig([]byte(policy))
	if err != nil {
		t.Fatal(err)
	}
	return evaluatePolicy(config, humanOnly, rating, facts, provenance)
}

var routineRating = EffectiveRating{
	Rating: ratingRoutine, Source: ratingSourceClassifier, Current: true, Reason: "Small.",
}

// @verifies scn.approvalpolicy.02464d796e9d.unit
func TestARuleAcceptsOnlyAdditionsUnlessItListsMoreKinds(t *testing.T) {
	facts := PolicyFacts{RequirementsAdded: 1, RequirementsModified: 1, Scenarios: 3, Capabilities: []string{"shop"}}
	policy := `{"version":1,"ratings":{"routine":["ui","cli","policy"]},"rules":[` +
		`{"id":"additions","maxScenarios":5},` +
		`{"id":"edits","maxScenarios":5,"requirementChanges":["added","modified"]}]}`
	evaluation := evaluated(t, policy, false, routineRating, facts, viaPolicy)
	if !evaluation.Allowed || evaluation.Rule != "edits" || len(evaluation.Rules) != 2 || evaluation.Rules[0].Met ||
		!evaluation.Rules[1].Met {
		t.Fatalf("evaluation = %#v", evaluation)
	}
	failed := evaluation.Rules[0].Conditions[1]
	if failed.Condition != "requirement changes" || failed.Met || !strings.Contains(failed.Actual, "modified 1") ||
		failed.Limit != "only added" {
		t.Fatalf("condition = %#v", failed)
	}
	only := evaluated(t, `{"version":1,"ratings":{"routine":["ui","cli","policy"]},"rules":[{"id":"additions",`+
		`"maxScenarios":5}]}`, false, routineRating, facts, viaPolicy)
	if only.Allowed || only.Rule != "" || !strings.Contains(only.refusal(), "rule additions: requirement changes") ||
		!strings.Contains(only.refusal(), "modified 1") {
		t.Fatalf("evaluation = %#v, refusal %q", only, only.refusal())
	}
}

// @verifies scn.approvalpolicy.49a7c7cc7b8f.unit
func TestAHighRatingNeedsAPerson(t *testing.T) {
	high := EffectiveRating{Rating: ratingHigh, Source: ratingSourceClassifier, Current: true, Reason: "A shared rule."}
	policy := `{"version":1,"rules":[{"id":"any","maxScenarios":9}]}`
	for _, provenance := range []string{viaAgentConfirmed, viaPolicy} {
		evaluation := evaluated(t, policy, false, high, PolicyFacts{Scenarios: 1}, provenance)
		if evaluation.Allowed || !strings.Contains(evaluation.refusal(), "rating high") ||
			!strings.Contains(evaluation.refusal(), "ratings.high lists ui, cli") || !evaluation.Rules[0].Met {
			t.Fatalf("%s = %#v", provenance, evaluation)
		}
	}
	for _, provenance := range []string{viaUI, viaCLI} {
		evaluation := evaluated(t, policy, true, high, PolicyFacts{Scenarios: 100}, provenance)
		if !evaluation.Allowed || len(evaluation.Conditions) != 0 || len(evaluation.Rules) != 0 {
			t.Fatalf("%s = %#v", provenance, evaluation)
		}
	}
	if message := high.describe(); message != "high by the classifier: A shared rule." {
		t.Fatalf("describe = %q", message)
	}
}

// @verifies scn.approvalpolicy.8fc404a2f9ea.unit
func TestARoutineRatingIsAllowedThroughTheListedProvenances(t *testing.T) {
	policy := `{"version":1,"ratings":{"routine":["ui","cli","agent-confirmed","policy"]},"rules":[` +
		`{"id":"tiny","maxScenarios":1},{"id":"small","maxScenarios":5,"maxRequirements":2,"levels":["unit"]}]}`
	facts := PolicyFacts{
		RequirementsAdded: 1, Scenarios: 3, Levels: []string{"unit"}, Capabilities: []string{"shop"},
	}
	for _, provenance := range []string{viaAgentConfirmed, viaPolicy} {
		evaluation := evaluated(t, policy, false, routineRating, facts, provenance)
		if !evaluation.Allowed || evaluation.Rule != "small" || evaluation.Rules[0].Met || !evaluation.Rules[1].Met {
			t.Fatalf("%s = %#v", provenance, evaluation)
		}
		first := evaluation.Rules[0].Conditions[0]
		if first.Condition != "scenarios" || first.Limit != "at most 1" || first.Actual != "3" || first.Met {
			t.Fatalf("first rule = %#v", first)
		}
	}
	// Every condition of a rule is reported, with its limit and actual value.
	full := evaluated(t,
		`{"version":1,"ratings":{"routine":["ui","cli","policy"]},"rules":[{"id":"all","maxScenarios":9,`+
			`"maxRequirements":2,"levels":["unit","e2e"],"targets":["web"],"ui":"none",`+
			`"capabilities":{"allow":["shop"],`+
			`"deny":["shop/legacy"]}}]}`, false, routineRating, PolicyFacts{
			Scenarios: 1, Levels: []string{"integration"}, Targets: []string{"api"}, UIScopes: 1,
			Capabilities: []string{"shop", "shop/legacy", "billing"},
		}, viaPolicy)
	if full.Allowed {
		t.Fatalf("evaluation = %#v", full)
	}
	met := map[string]bool{}
	for _, condition := range full.Rules[0].Conditions {
		met[condition.Condition] = condition.Met
	}
	want := map[string]bool{
		"scenarios": true, "requirements": true, "requirement changes": true, "levels": false, "targets": false,
		"UI scopes": false, "capabilities allowed": false, "capabilities denied": false,
	}
	if !reflect.DeepEqual(met, want) {
		t.Fatalf("conditions = %v, want %v", met, want)
	}
	passing := evaluated(t,
		`{"version":1,"ratings":{"routine":["ui","cli","policy"]},"rules":[{"id":"all","maxScenarios":9,`+
			`"ui":"allow","capabilities":{"allow":["shop"],"deny":["billing"]}}]}`, false, routineRating, PolicyFacts{
			Scenarios: 1, UIScopes: 2, Capabilities: []string{"shop", "shop/catalog"},
		}, viaPolicy)
	if !passing.Allowed || passing.Rule != "all" {
		t.Fatalf("evaluation = %#v", passing)
	}
	tooMany := evaluated(t,
		`{"version":1,"ratings":{"routine":["ui","cli","policy"]},"rules":[{"id":"a","maxScenarios":9,`+
			`"maxRequirements":1}]}`, false, routineRating, PolicyFacts{RequirementsAdded: 2}, viaPolicy)
	if tooMany.Allowed || !strings.Contains(tooMany.refusal(), "requirements (limit at most 1, actual 2)") {
		t.Fatalf("evaluation = %#v", tooMany)
	}
}

// @verifies scn.approvalpolicy.5c01ba4012aa.unit
func TestAMissingOrStaleRatingIsUnrated(t *testing.T) {
	missing := policyProject(t, policyJSON)
	rating := effectiveRatingNow(t, missing)
	if rating.Rating != ratingUnrated || rating.Current || rating.Source != ratingSourceNone ||
		!strings.Contains(rating.Note, "no classification is recorded") ||
		!strings.Contains(rating.describe(), "unrated (no classification is recorded") {
		t.Fatalf("rating = %#v", rating)
	}
	state := policyStateNow(t, missing)
	if evaluation := state.evaluate(viaAgentConfirmed); evaluation.Allowed ||
		!strings.Contains(evaluation.refusal(), "rating unrated") {
		t.Fatalf("agent-confirmed = %#v", evaluation)
	}
	for _, provenance := range []string{viaUI, viaCLI} {
		if !state.evaluate(provenance).Allowed {
			t.Fatalf("%s was refused", provenance)
		}
	}
	stale := ratedProject(t, policyJSON, classifierRoutine)
	mutateFile(t, stale, changeSpecPath, "an error is reported", "an error is raised")
	if rating := effectiveRatingNow(t, stale); rating.Rating != ratingUnrated || !strings.Contains(rating.Note,
		"earlier version") {
		t.Fatalf("stale rating = %#v", rating)
	}
	code, _, stderr := approveByPolicy(t, stale)
	if code != 2 || !strings.Contains(stderr, "unrated") {
		t.Fatalf("approve --policy = %d, %q", code, stderr)
	}
	stubApprovalEnvironment(t, false, "")
	code, _, stderr = runApprove(t, stale, "--change", "example", "--confirmed-in-chat", "--expect-digest",
		planDigest(t,
			stale))
	if code != 2 || !strings.Contains(stderr, "does not allow agent-confirmed") || !strings.Contains(stderr,
		"a person approves") {
		t.Fatalf("confirmed in chat = %d, %q", code, stderr)
	}
}

// @verifies scn.approvalpolicy.87c61f011d09.unit
func TestANeverCapabilityAllowsOnlyAPerson(t *testing.T) {
	policy := `{"version":1,"ratings":{"routine":["ui","cli","agent-confirmed","policy"]},` +
		`"never":{"capabilities":["accounts","payments/cards"]}}`
	nested := PolicyFacts{Capabilities: []string{"accounts/login", "shop"}}
	for _, provenance := range []string{viaAgentConfirmed, viaPolicy} {
		evaluation := evaluated(t, policy, false, routineRating, nested, provenance)
		if evaluation.Allowed || !strings.Contains(evaluation.refusal(), "never capabilities") ||
			!strings.Contains(evaluation.refusal(), "accounts/login") {
			t.Fatalf("%s = %#v", provenance, evaluation)
		}
	}
	for _, provenance := range []string{viaUI, viaCLI} {
		if !evaluated(t, policy, false, routineRating, nested, provenance).Allowed {
			t.Fatalf("%s was refused", provenance)
		}
	}
	prefix := PolicyFacts{Capabilities: []string{"accounts-archive", "payments", "payments/cardsharp"}}
	if evaluation := evaluated(t, policy, false, routineRating, prefix, viaPolicy); !evaluation.Allowed {
		t.Fatalf("a capability that only shares a prefix = %#v", evaluation)
	}
	if got := touchedCapabilities([]string{"payments/cards/visa"}, []string{"payments/cards"}); len(got) != 1 {
		t.Fatalf("a nested capability = %v", got)
	}
}

// @verifies scn.approvalpolicy.f713808c973f.unit
func TestTheAdvisoryAssessmentNeverChangesTheResult(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	advisory := "openspec/changes/example/advisory/plan.json"
	record := func() ([]byte, PolicyEvaluation) {
		stubApprovalEnvironment(t, false, "")
		approvalDate = func() string { return "2026-10-04" }
		code, _, stderr := runApprove(t, root, "--change", "example", "--policy")
		if code != 0 {
			t.Fatalf("approve --policy = %d, %q", code, stderr)
		}
		plan := readTestFile(t, root, changePlanPath) + readTestFile(t, root, changeLogPath)
		evaluation := policyStateNow(t, root).evaluate(viaPolicy)
		fixtureGit(t, root, "checkout", "--", changePlanPath)
		if err := os.Remove(filepath.Join(root, changeLogPath)); err != nil {
			t.Fatal(err)
		}
		return []byte(plan), evaluation
	}
	withoutBytes, without := record()
	writeFixture(t, root, advisory,
		`{"schemaVersion":1,"change":"example","phase":"plan","overview":{"summary":"High impact."},`+
			`"requirements":[{"id":"req.demo.aaaaaaaaaaaa","impact":"high"}]}`)
	invalidBytes, invalid := record()
	writeFixture(t, root, advisory, "not json")
	brokenBytes, broken := record()
	if !reflect.DeepEqual(without, invalid) || !reflect.DeepEqual(without, broken) ||
		string(withoutBytes) != string(invalidBytes) || string(withoutBytes) != string(brokenBytes) {
		t.Fatalf("the advisory changed an evaluation or the written bytes:\n%s\n%s", withoutBytes, invalidBytes)
	}
}

// decidedByThreeSurfaces approves one entry as a person at a terminal, one by
// an agent's confirmation, and the rest by the policy, in a project whose
// policy accepts only additions.
func decidedByThreeSurfaces(t *testing.T) string {
	t.Helper()
	policy := `{"version":1,"classifier":{"command":["node","classify.mjs"]},` +
		`"ratings":{"routine":["ui","cli","agent-confirmed","policy"]},"rules":[{"id":"additions","maxScenarios":9}]}`
	root := ratedProject(t, policy, classifierRoutine)
	stubApprovalEnvironment(t, true, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--yes", "--evidence",
		otherScenarioID+".unit"); code != 0 {
		t.Fatalf("person = %d, %q", code, stderr)
	}
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--confirmed-in-chat", "--evidence",
		evidenceScenarioID+".e2e", "--expect-digest", planDigest(t, root)); code != 0 {
		t.Fatalf("agent = %d, %q", code, stderr)
	}
	if code, _, stderr := runApprove(t, root, "--change", "example", "--policy"); code != 0 {
		t.Fatalf("policy = %d, %q", code, stderr)
	}
	return root
}

const modifiedRequirement = `
## MODIFIED Requirements

### Requirement: Existing rule
Verification-ID: req.demo.dddddddddddd

The system SHALL keep the existing rule.

#### Scenario: Existing rule holds
Verification-ID: scn.demo.eeeeeeeeeeee

- **WHEN** the rule is used
- **THEN** it holds
`

// policyDiagnostics are the PLAN_POLICY_NOT_MET findings of the fixture's change, by evidence ID.
func policyDiagnostics(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	for _, diagnostic := range diagnosticsWithCode(verifyFixture(t, root, "proposal").Diagnostics,
		"PLAN_POLICY_NOT_MET") {
		found[*diagnostic.IdentityID] = diagnostic.Message
	}
	return found
}

// @verifies scn.approvalpolicy.8ae708b22ac0.unit
func TestApprovalsAreNotMetWhenThePlanOutgrowsThePolicy(t *testing.T) {
	root := decidedByThreeSurfaces(t)
	if found := policyDiagnostics(t, root); len(found) != 0 {
		t.Fatalf("diagnostics before the edit = %v", found)
	}
	mutateFile(t, root, changeSpecPath, "## ADDED Requirements", modifiedRequirement[1:]+"\n## ADDED Requirements")
	plan := readEvidencePlan(t, root, changePlanPath)
	plan.Scenarios["scn.demo.eeeeeeeeeeee"] = ScenarioEvidence{Evidence: []EvidenceEntry{
		entry("scn.demo.eeeeeeeeeeee", "unit", "Pure logic."),
	}}
	writePlanFile := func() {
		content, _ := MarshalDeterministic(plan)
		writeFixture(t, root, changePlanPath, string(content))
	}
	writePlanFile()
	policyEntry, agentEntry, personEntry := evidenceScenarioID+".unit", evidenceScenarioID+".e2e",
		otherScenarioID+".unit"
	found := policyDiagnostics(t, root)
	if len(found) != 2 || !strings.Contains(found[policyEntry], "approved via policy") ||
		!strings.Contains(found[agentEntry], "approved via agent-confirmed") ||
		!strings.Contains(found[policyEntry], "rating unrated") || found[personEntry] != "" {
		t.Fatalf("diagnostics = %v", found)
	}
	// The entries still match their approval digests, and count as unapproved.
	report := verifyFixture(t, root, "proposal")
	if len(diagnosticsWithCode(report.Diagnostics, "PLAN_APPROVAL_STALE")) != 0 {
		t.Fatalf("the entries went stale: %#v", report.Diagnostics)
	}
	snapshot, err := ComposeReviewSnapshot(root, planReviewRequest)
	if err != nil {
		t.Fatal(err)
	}
	states := map[string]string{}
	for _, entry := range snapshot.Plan.Entries {
		states[entry.EvidenceID] = entry.Approval
	}
	if states[policyEntry] != "unapproved" || states[agentEntry] != "unapproved" || states[personEntry] != "approved" {
		t.Fatalf("states = %v", states)
	}
	// A new rating makes the rating current, and the modified requirement fails the rule.
	stubClassifier(t, classifierRoutine, nil)
	classifyProject(t, root)
	found = policyDiagnostics(t, root)
	if len(found) != 2 || !strings.Contains(found[policyEntry], "rule additions: requirement changes") ||
		!strings.Contains(found[policyEntry], "modified 1") {
		t.Fatalf("diagnostics after a new rating = %v", found)
	}
	if blockers := blockerCodes(mustEligibility(t, root)); !contains(blockers, "PLAN_UNAPPROVED "+policyEntry) {
		t.Fatalf("blockers = %v", blockers)
	}
	// A person approves again, and only the entries of the policy are offered.
	stubApprovalEnvironment(t, true, "")
	code, stdout, _ := runApprove(t, root, "--change", "example", "--show")
	if code != 0 || !strings.Contains(stdout, policyEntry) || !strings.Contains(stdout, agentEntry) ||
		strings.Contains(stdout, personEntry+" ·") {
		t.Fatalf("show = %d:\n%s", code, stdout)
	}
}

// @verifies scn.approvalpolicy.e039b6ca33de.unit
func TestAHandEditedPolicyApprovalOrClassificationIsNotMet(t *testing.T) {
	approvedByPolicy := func(t *testing.T) string {
		root := ratedProject(t, policyJSON, classifierRoutine)
		if code, _, stderr := approveByPolicy(t, root); code != 0 {
			t.Fatalf("approve --policy = %d, %q", code, stderr)
		}
		if found := policyDiagnostics(t, root); len(found) != 0 {
			t.Fatalf("before the edit = %v", found)
		}
		return root
	}
	entryID := evidenceScenarioID + ".unit"
	cases := map[string]func(t *testing.T, root string){
		"an approval edited to policy": func(t *testing.T, root string) {
			ordinary := ratedProject(t, policyJSON, classifierRoutine)
			stubApprovalEnvironment(t, true, "")
			if code, _, _ := runApprove(t, ordinary, "--change", "example", "--all", "--yes"); code != 0 {
				t.Fatal("approve failed")
			}
			writeFixture(t, ordinary, changePlanPath,
				strings.ReplaceAll(readTestFile(t, ordinary, changePlanPath), `"via": "cli"`, `"via": "policy"`))
			if found := policyDiagnostics(t, ordinary); len(found) != 3 ||
				!strings.Contains(found[entryID], "missing from the approval log") {
				t.Fatalf("diagnostics = %v", found)
			}
		},
		"an edited decision": func(t *testing.T, root string) {
			log := readChangeLog(t, root)
			log.Decisions[0].Policy.Rule = "forged"
			if err := writeJSON(filepath.Join(root, changeLogPath), log); err != nil {
				t.Fatal(err)
			}
			if found := policyDiagnostics(t, root); len(found) != 3 || !strings.Contains(found[entryID], "was edited") {
				t.Fatalf("diagnostics = %v", found)
			}
		},
		"a decision without a policy record": func(t *testing.T, root string) {
			log := readChangeLog(t, root)
			old := log.Decisions[0].ID
			log.Decisions[0].Policy = nil
			log.Decisions[0].ID = decisionID(log.Decisions[0])
			if err := writeJSON(filepath.Join(root, changeLogPath), log); err != nil {
				t.Fatal(err)
			}
			writeFixture(t, root, changePlanPath,
				strings.ReplaceAll(readTestFile(t, root, changePlanPath), old, log.Decisions[0].ID))
			if found := policyDiagnostics(t, root); len(found) != 3 {
				t.Fatalf("diagnostics = %v", found)
			}
		},
		"a missing log": func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, changeLogPath)); err != nil {
				t.Fatal(err)
			}
			if found := policyDiagnostics(t, root); len(found) != 3 || !strings.Contains(found[entryID], "missing") {
				t.Fatalf("diagnostics = %v", found)
			}
		},
		"an unreadable log": func(t *testing.T, root string) {
			writeFixture(t, root, changeLogPath, "not json")
			if found := policyDiagnostics(t, root); len(found) != 3 ||
				!strings.Contains(found[entryID], "approval log cannot be read") {
				t.Fatalf("diagnostics = %v", found)
			}
		},
		"an edited classification": func(t *testing.T, root string) {
			mutateFile(t, root, classificationPathOfExample, `"rating": "routine"`, `"rating": "high"`)
			if found := policyDiagnostics(t, root); len(found) != 3 ||
				!strings.Contains(found[entryID], "classification.json was edited") {
				t.Fatalf("diagnostics = %v", found)
			}
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			edit(t, approvedByPolicy(t))
		})
	}
}

// @verifies scn.approvalpolicy.c960dbb50ce7.unit
func TestChangingThePolicyInvalidatesTheApprovalsItAllowed(t *testing.T) {
	entryID := evidenceScenarioID + ".unit"
	configs := map[string]string{
		"a lower limit": policyConfigFile(`{"version":2,"classifier":{"command":["node","classify.mjs"]},` +
			`"ratings":{"routine":["ui","cli","agent-confirmed","policy"]},` +
			`"rules":[{"id":"additions","maxScenarios":1}]}`),
		"policy dropped from ratings": policyConfigFile(
			`{"version":2,"classifier":{"command":["node","classify.mjs"]},` +
				`"ratings":{"routine":["ui","cli","agent-confirmed"]},"rules":[{"id":"additions","maxScenarios":9}]}`),
	}
	for name, config := range configs {
		t.Run(name, func(t *testing.T) {
			root := decidedByThreeSurfaces(t)
			writeFixture(t, root, "stele.config.json", config)
			found := policyDiagnostics(t, root)
			if name == "a lower limit" && (len(found) != 2 || !strings.Contains(found[entryID],
				"rule additions: scenarios")) {
				t.Fatalf("diagnostics = %v", found)
			}
			if name != "a lower limit" && (len(found) != 1 || found[entryID] == "") {
				t.Fatalf("diagnostics = %v", found)
			}
		})
	}
	root := decidedByThreeSurfaces(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec"}`+"\n")
	report := verifyFixture(t, root, "proposal")
	if len(diagnosticsWithCode(report.Diagnostics, "PLAN_POLICY_NOT_MET")) != 0 ||
		len(diagnosticsWithCode(report.Diagnostics, "PLAN_UNAPPROVED")) != 0 {
		t.Fatalf("diagnostics after the policy was removed = %#v", report.Diagnostics)
	}
}

func TestAnOverriddenRatingIsRecordedAsTheSourceOfAnAgentsApproval(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierHigh)
	if _, err := RecordRatingOverride(RatingOverrideRequest{
		Root: root, Change: "example", Rating: ratingRoutine, Reason: "A person read it", Reviewer: "Ada",
		Email: "ada@example.com", Via: viaUI, Date: "2026-10-04",
	}); err != nil {
		t.Fatal(err)
	}
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--confirmed-in-chat", "--expect-digest",
		planDigest(t, root)); code != 0 {
		t.Fatalf("confirmed = %d, %q", code, stderr)
	}
	var decision PlanDecision
	for _, candidate := range policyDecisions(t, root) {
		if candidate.Kind == "" {
			decision = candidate
		}
	}
	source := decision.Policy.Source
	if source.Kind != ratingSourceOverride || source.Reviewer != "Ada" || source.Email != "ada@example.com" ||
		source.Via != viaUI || source.Generator != nil || decision.Policy.Rating != ratingRoutine {
		t.Fatalf("source = %#v", source)
	}
	if message := policyStateNow(t, root).rating.describe(); message != "routine by Ada: A person read it" {
		t.Fatalf("describe = %q", message)
	}
}

func TestRefusalIsEmptyForAnAllowedEvaluation(t *testing.T) {
	allowed := evaluated(t, `{"version":1,"ratings":{"routine":["ui","cli","policy"]}}`, false, routineRating,
		PolicyFacts{}, viaPolicy)
	if !allowed.Allowed || allowed.refusal() != "" {
		t.Fatalf("evaluation = %#v", allowed)
	}
}

func TestThePlanContentDigestCoversAnEntryOfAnUndeclaredScenario(t *testing.T) {
	root := policyProject(t, policyJSON)
	evidence := mustPlanEvidence(t, root)
	before := planContentDigest(root, changeScope("example"), evidence)
	evidence["scn.demo.ffffffffffff"] = []EvidenceEntry{entry("scn.demo.ffffffffffff", "unit", "Pure logic.")}
	if planContentDigest(root, changeScope("example"), evidence) == before {
		t.Fatal("an entry of an undeclared scenario kept the digest")
	}
}

func TestThePolicyAssessmentIsLeftOutForTheCurrentSpecifications(t *testing.T) {
	root := policyProject(t, policyJSON)
	var output bytes.Buffer
	renderPolicyAssessment(&output, options{root: root}, decisionView{scope: verificationScope{currentSpecs: true}})
	if output.Len() != 0 {
		t.Fatalf("assessment = %q", output.String())
	}
}

func TestApprovingByPolicyReportsAVerificationItCannotRunAndAPlanThatMoved(t *testing.T) {
	root := ratedProject(t, policyJSON, classifierRoutine)
	original := verifyPolicyPlan
	t.Cleanup(func() { verifyPolicyPlan = original })
	verifyPolicyPlan = func(string, string, string, string) (Report, error) {
		return Report{}, errors.New("verification failed")
	}
	if code, _, stderr := approveByPolicy(t, root); code != 2 || !strings.Contains(stderr, "verification failed") {
		t.Fatalf("verification error = %d, %q", code, stderr)
	}
	// The plan moves between the check and the decision.
	verifyPolicyPlan = func(root, change, mode, report string) (Report, error) {
		mutateFile(t, root, changePlanPath, "The shipped binary.", "The shipped binary, reworded.")
		return original(root, change, mode, report)
	}
	code, stdout, stderr := approveByPolicy(t, root)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "the plan changed since it was shown") ||
		fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatalf("moved plan = %d, %q, %q", code, stdout, stderr)
	}
}
