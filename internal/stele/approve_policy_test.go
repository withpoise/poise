package stele

import (
	"bytes"
	"errors"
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
	for _, via := range []string{"agent-confirmed", "mcp-ui"} {
		if _, err := ApprovePlanEntries(PlanApprovalRequest{
			Root: root, Review: planReviewRequest, AllShown: true, Approver: "Jens", Via: via,
		}); !errors.Is(err, errHumanApprovalRequired) {
			t.Fatalf("%s = %v", via, err)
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
