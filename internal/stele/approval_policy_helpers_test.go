package stele

import (
	"context"
	"strings"
	"testing"
	"time"
)

// policyJSON is a policy whose routine plans may be approved by an agent's
// confirmation or by the policy itself, rated by a classifier command.
const policyJSON = `{"version":1,"classifier":{"command":["node","classify.mjs"]},` +
	`"ratings":{"routine":["ui","cli","agent-confirmed","policy"]}}`

// policyConfigFile is a stele.config.json holding an approvalPolicy.
func policyConfigFile(policy string) string {
	return `{"schemaVersion":1,"adapter":"openspec","approvalPolicy":` + policy + "}\n"
}

// commitFixture makes the fixture a Git repository with everything committed.
func commitFixture(t *testing.T, root string) {
	t.Helper()
	fixtureGit(t, root, "init", "-q")
	fixtureGit(t, root, "add", "-A")
	fixtureGit(t, root, "commit", "-q", "-m", "fixture")
}

// policyProject returns the three-entry plan with the policy committed at
// HEAD, so commands that need no person accept it.
func policyProject(t *testing.T, policy string) string {
	t.Helper()
	root := threeEntryPlan(t)
	writeFixture(t, root, "classify.mjs", "// the classifier\n")
	writeFixture(t, root, "stele.config.json", policyConfigFile(policy))
	commitFixture(t, root)
	return root
}

const classifierRoutine = `{"schemaVersion":1,"rating":"routine","reason":"A small addition.",` +
	`"generator":{"name":"classifier","model":"stub-1"}}`

const classifierHigh = `{"schemaVersion":1,"rating":"high","reason":"It changes a rule others rely on.",` +
	`"generator":{"name":"classifier","model":"stub-1"}}`

// classifierRun is what a stubbed classifier command saw.
type classifierRun struct {
	runs    int
	command []string
	input   []byte
}

// stubClassifier replaces the classifier command with one that prints output,
// or fails with err, and records its runs.
func stubClassifier(t *testing.T, output string, err error) *classifierRun {
	t.Helper()
	seen := &classifierRun{}
	original, originalNow := runClassifierCommand, classifyNow
	t.Cleanup(func() { runClassifierCommand, classifyNow = original, originalNow })
	classifyNow = func() time.Time { return time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC) }
	runClassifierCommand = func(_ context.Context, _ string, command []string, input []byte,
		_ time.Duration,
	) ([]byte, error) {
		seen.runs++
		seen.command, seen.input = command, input
		return []byte(output), err
	}
	return seen
}

// classifyProject runs the stubbed classifier on the fixture's change.
func classifyProject(t *testing.T, root string) ClassificationV1 {
	t.Helper()
	classification, err := ClassifyChange(t.Context(), ClassifyRequest{
		Root: root, Change: "example", RequestedBy: ClassificationRequester{Via: viaCLI},
	})
	if err != nil {
		t.Fatal(err)
	}
	return classification
}

// ratedProject is a policy project whose plan carries a current rating.
func ratedProject(t *testing.T, policy, rating string) string {
	t.Helper()
	root := policyProject(t, policy)
	stubClassifier(t, rating, nil)
	classifyProject(t, root)
	return root
}

// effectiveRatingNow is the effective rating of the fixture's change.
func effectiveRatingNow(t *testing.T, root string) EffectiveRating {
	t.Helper()
	state := policyStateNow(t, root)
	return state.rating
}

// policyStateNow loads the policy state of the fixture's change as it is now.
func policyStateNow(t *testing.T, root string) policyState {
	t.Helper()
	scope := changeScope("example")
	plan, _ := loadScopePlan(root, scope)
	config := projectPolicy(scope.files(), root)
	if config == nil {
		t.Fatal("the project sets no approval policy")
	}
	return loadPolicyState(root, scope, plan.Evidence, config)
}

// approveByPolicy runs `stele approve --policy` in process.
func approveByPolicy(t *testing.T, root string, arguments ...string) (int, string, string) {
	t.Helper()
	stubApprovalEnvironment(t, false, "")
	return runApprove(t, root, append([]string{"--change", "example", "--policy"}, arguments...)...)
}

// mutateFile rewrites a fixture file with a replacement.
func mutateFile(t *testing.T, root, relative, old, replacement string) {
	t.Helper()
	content := readTestFile(t, root, relative)
	if !strings.Contains(content, old) {
		t.Fatalf("%s lacks %q", relative, old)
	}
	writeFixture(t, root, relative, strings.Replace(content, old, replacement, 1))
}

const changeSpecPath = "openspec/changes/example/specs/demo/spec.md"
