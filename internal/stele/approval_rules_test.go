package stele

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// @verifies scn.approvalpolicy.a2342ecb4b1a.unit
func TestAnInvalidApprovalPolicyIsAConfigurationError(t *testing.T) {
	longRules := make([]string, 21)
	for index := range longRules {
		longRules[index] = `{"id":"rule-` + string(rune('a'+index)) + `","maxScenarios":1}`
	}
	cases := map[string]struct{ policy, field string }{
		"no version":            {`{}`, "version is required"},
		"version zero":          {`{"version":0}`, "version must be a positive integer"},
		"version text":          {`{"version":"1"}`, "version must be a positive integer"},
		"unknown field":         {`{"version":1,"extra":true}`, `unknown field "extra"`},
		"not an object":         {`[1]`, "cannot unmarshal"},
		"classifier not a list": {`{"version":1,"classifier":{"command":"node"}}`, "classifier:"},
		"classifier empty":      {`{"version":1,"classifier":{"command":[]}}`, "classifier: command must be"},
		"unknown rating":        {`{"version":1,"ratings":{"low":["ui","cli"]}}`, "ratings.low is not a rating"},
		"unknown provenance":    {`{"version":1,"ratings":{"high":["ui","cli","root"]}}`, `ratings.high lists "root"`},
		"routine omits cli": {
			`{"version":1,"ratings":{"routine":["ui","agent-confirmed"]}}`,
			"ratings.routine must list ui and cli",
		},
		"listed twice": {
			`{"version":1,"ratings":{"high":["ui","cli","cli"]}}`,
			"ratings.high lists a provenance twice",
		},
		"no maxScenarios": {`{"version":1,"rules":[{"id":"small"}]}`, "rules[0].maxScenarios is required"},
		"zero maxScenarios": {
			`{"version":1,"rules":[{"id":"small","maxScenarios":0}]}`,
			"rules[0].maxScenarios is required",
		},
		"bad rule id":     {`{"version":1,"rules":[{"id":"Small","maxScenarios":1}]}`, "rules[0].id must be"},
		"missing rule id": {`{"version":1,"rules":[{"maxScenarios":1}]}`, "rules[0].id must be"},
		"duplicate rule id": {
			`{"version":1,"rules":[{"id":"a","maxScenarios":1},{"id":"a","maxScenarios":1}]}`,
			`rules[1].id "a" is used`,
		},
		"too many rules": {`{"version":1,"rules":[` + strings.Join(longRules, ",") + `]}`, "at most 20"},
		"zero maxRequirements": {
			`{"version":1,"rules":[{"id":"a","maxScenarios":1,"maxRequirements":0}]}`,
			"rules[0].maxRequirements must be",
		},
		"bad ui": {`{"version":1,"rules":[{"id":"a","maxScenarios":1,"ui":"some"}]}`, "rules[0].ui must be"},
		"bad requirement change": {
			`{"version":1,"rules":[{"id":"a","maxScenarios":1,"requirementChanges":["moved"]}]}`,
			"rules[0].requirementChanges names \"moved\"",
		},
		"bad level": {
			`{"version":1,"rules":[{"id":"a","maxScenarios":1,"levels":["manual"]}]}`,
			"rules[0].levels names \"manual\"",
		},
		"empty target": {
			`{"version":1,"rules":[{"id":"a","maxScenarios":1,"targets":[" "]}]}`,
			"rules[0].targets names",
		},
		"bad allow path": {
			`{"version":1,"rules":[{"id":"a","maxScenarios":1,"capabilities":{"allow":["/x"]}}]}`,
			"rules[0].capabilities.allow names \"/x\"",
		},
		"bad deny path": {
			`{"version":1,"rules":[{"id":"a","maxScenarios":1,"capabilities":{"deny":["x/"]}}]}`,
			"rules[0].capabilities.deny names \"x/\"",
		},
		"bad never path": {
			`{"version":1,"never":{"capabilities":["a//b"]}}`,
			"never.capabilities names \"a//b\"",
		},
		"never with other member": {`{"version":1,"never":{"other":1}}`, `unknown field "other"`},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := parsePolicyConfig(json.RawMessage(test.policy))
			if err == nil || !strings.Contains(err.Error(), "invalid approvalPolicy in stele.config.json") ||
				!strings.Contains(err.Error(), test.field) {
				t.Fatalf("%s = %v, want %q", test.policy, err, test.field)
			}
		})
	}
	root := policyProject(t, `{"version":1}`)
	writeFixture(t, root, "stele.config.json", policyConfigFile(`{"rules":[{"id":"a"}]}`))
	stubApprovalEnvironment(t, false, "")
	code, stdout, stderr := runApprove(t, root, "--change", "example", "--policy")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "invalid approvalPolicy") {
		t.Fatalf("approve with an invalid policy = %d, %q, %q", code, stdout, stderr)
	}
	if projectPolicy(diskFiles{}, root) != nil {
		t.Fatal("an invalid policy was read as one")
	}
}

func TestAValidApprovalPolicyGetsItsDefaults(t *testing.T) {
	policy, err := parsePolicyConfig(json.RawMessage(`{"version":3,"classifier":{"command":["a"],"timeoutSeconds":9},` +
		`"ratings":{"routine":["ui","cli","policy"]},"rules":[{"id":"small","maxScenarios":4,"maxRequirements":2,` +
		`"requirementChanges":["added","modified"],"levels":["unit"],"targets":["web"],"ui":"allow",` +
		`"capabilities":{"allow":["catalog"],"deny":["catalog/legacy"]}}],"never":{"capabilities":["accounts"]}}`))
	if err != nil || policy.Version != 3 || policy.Classifier == nil || policy.Classifier.timeout().Seconds() != 9 {
		t.Fatalf("policy = %#v, %v", policy, err)
	}
	rule := policy.Rules[0]
	if rule.ID != "small" || rule.MaxScenarios != 4 || *rule.MaxRequirements != 2 || rule.UI != uiAllow ||
		!slices.Equal(rule.RequirementChanges, []string{"added", "modified"}) ||
		!slices.Equal(rule.Allow, []string{"catalog"}) || !slices.Equal(rule.Deny, []string{"catalog/legacy"}) ||
		!slices.Equal(policy.Never, []string{"accounts"}) {
		t.Fatalf("rule = %#v", rule)
	}
	if got := policy.ratingProvenances(ratingRoutine); !slices.Equal(got, []string{"ui", "cli", "policy"}) {
		t.Fatalf("routine = %v", got)
	}
	if got := policy.ratingProvenances(ratingHigh); !slices.Equal(got, []string{"ui", "cli"}) {
		t.Fatalf("high = %v", got)
	}
	minimal, err := parsePolicyConfig(json.RawMessage(`{"version":1,"rules":[{"id":"a","maxScenarios":1}]}`))
	if err != nil || minimal.Rules[0].UI != uiNone || !slices.Equal(minimal.Rules[0].RequirementChanges,
		[]string{"added"}) ||
		minimal.Rules[0].Levels != nil || minimal.ratingsWritten || minimal.Classifier != nil {
		t.Fatalf("minimal = %#v, %v", minimal, err)
	}
	if !slices.Equal(minimal.ratingProvenances(ratingUnrated), []string{"ui", "cli"}) ||
		!slices.Equal(minimal.ratingProvenances(ratingRoutine), []string{"ui", "cli", "agent-confirmed"}) {
		t.Fatalf("defaults = %v", minimal.Ratings)
	}
	// The digest does not depend on the order of the members as written.
	reordered, _ := parsePolicyConfig(json.RawMessage(`{"rules":[{"maxScenarios":1,"id":"a"}],"version":1}`))
	if reordered.Digest != minimal.Digest || !strings.HasPrefix(minimal.Digest, "sha256:") {
		t.Fatalf("digests = %s, %s", reordered.Digest, minimal.Digest)
	}
}

// @verifies scn.approvalpolicy.7cd20c07d3c7.unit
func TestAProjectWithoutAPolicyBehavesAsBefore(t *testing.T) {
	root := threeEntryPlan(t)
	policy, err := parsePolicyConfig(nil)
	if policy != nil || err != nil {
		t.Fatalf("no policy = %#v, %v", policy, err)
	}
	stubApprovalEnvironment(t, false, "")
	for name, run := range map[string]func() (int, string, string){
		"approve --policy": func() (int, string, string) {
			return runApprove(t, root, "--change", "example", "--policy")
		},
		"classify": func() (int, string, string) {
			return runClassify(t, root, "--change", "example")
		},
		"classify --print-input": func() (int, string, string) {
			return runClassify(t, root, "--change", "example", "--print-input")
		},
		"classify --override": func() (int, string, string) {
			stubApprovalEnvironment(t, true, "")
			return runClassify(t, root, "--change", "example", "--override", "routine", "--reason", "small")
		},
	} {
		code, stdout, stderr := run()
		if code != 2 || stdout != "" || !strings.Contains(stderr, "sets no approval policy") {
			t.Fatalf("%s = %d, %q, %q", name, code, stdout, stderr)
		}
	}
	before := readTestFile(t, root, changePlanPath)
	stubApprovalEnvironment(t, true, "")
	code, stdout, _ := runApprove(t, root, "--change", "example", "--show")
	if code != 0 || strings.Contains(stdout, "Approval policy") {
		t.Fatalf("show without a policy = %d:\n%s", code, stdout)
	}
	if snapshot, err := ComposeReviewSnapshot(root, planReviewRequest); err != nil || snapshot.Policy != nil ||
		snapshot.PlanApprovedBy != nil {
		t.Fatalf("snapshot = %#v, %v", snapshot.Policy, err)
	}
	if readTestFile(t, root, changePlanPath) != before {
		t.Fatal("a command wrote the plan")
	}
	if got := mustAudit(t, root); len(got.Decisions) != 0 {
		t.Fatalf("audit = %#v", got)
	}
}

// runClassify runs `stele classify` in process.
func runClassify(t *testing.T, root string, arguments ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"classify", "--root", root}, arguments...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// mustAudit composes the approval audit of the fixture's change.
func mustAudit(t *testing.T, root string) ApprovalAuditV1 {
	t.Helper()
	audit, err := composeApprovalAudit(root, changeScope("example"))
	if err != nil {
		t.Fatal(err)
	}
	return audit
}
