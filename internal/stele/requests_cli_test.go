package stele

import (
	"errors"
	"strings"
	"testing"
)

func TestTheRequestsCommandCreatesClaimsAnswersAndWithdraws(t *testing.T) {
	withTerminal(t, false, "")
	root := threeEntryPlan(t)
	code, stdout, stderr := runCommand(t, "requests", "--root", root)
	if code != 0 || stdout != "No requests.\n" {
		t.Fatalf("empty list: %d %q %s", code, stdout, stderr)
	}
	code, stdout, stderr = runCommand(t, "requests", "create", "--root", root, "--change", "example", "--phase", "plan",
		"--kind", "implement", "--target", "scenario:"+evidenceScenarioID, "--note", "Implement the hold rule",
		"--expect-digest", planDigest(t, root), "--json")
	var created ListedRequest
	if code != 0 || !decodeJSONString(stdout, &created) || created.Requester != (EventActor{Via: "cli", Name: "Jens"}) {
		t.Fatalf("create: %d %s %s", code, stdout, stderr)
	}
	code, stdout, stderr = runCommand(t, "requests", "claim", created.ID, "--root", root, "--by", "claude-code")
	if code != 0 || !strings.Contains(stdout, "claimed by claude-code") || !strings.Contains(stdout,
		evidenceScenarioID) {
		t.Fatalf("claim: %d %s %s", code, stdout, stderr)
	}
	code, _, stderr = runCommand(t, "requests", "claim", created.ID, "--root", root, "--by", "codex")
	if code != 1 || !strings.Contains(stderr, "already claimed by claude-code; nothing was written") {
		t.Fatalf("second claim: %d %s", code, stderr)
	}
	code, stdout, stderr = runCommand(t, "requests", "answer", created.ID, "--root", root, "--by", "claude-code",
		"--state", "done", "--summary", "Holds are kept\nin order", "--commit", strings.Repeat("b", 40),
		"--evidence", evidenceScenarioID+".unit")
	if code != 0 || !strings.Contains(stdout, "answer: Holds are kept\n  in order") {
		t.Fatalf("answer: %d %s %s", code, stdout, stderr)
	}
	code, stdout, _ = runCommand(t, "requests", "--root", root, "--state", "done", "--json")
	var list RequestList
	if code != 0 || !decodeJSONString(stdout, &list) || len(list.Requests) != 1 ||
		list.Requests[0].State != requestDone {
		t.Fatalf("list: %d %s", code, stdout)
	}
	code, stdout, _ = runCommand(t, "requests", "create", "--root", root, "--change", "example", "--phase", "plan",
		"--kind", "plan", "--target", "change", "--note", "Plan it", "--expect-digest", planDigest(t, root))
	if code != 0 || !strings.Contains(stdout, "the change") {
		t.Fatalf("plan request: %d %s", code, stdout)
	}
	id := strings.Fields(stdout)[0]
	code, stdout, _ = runCommand(t, "requests", "withdraw", id, "--root", root, "--json")
	if code != 0 || !strings.Contains(stdout, `"state": "withdrawn"`) {
		t.Fatalf("withdraw: %d %s", code, stdout)
	}
	code, _, stderr = runCommand(t, "requests", "create", "--root", root, "--change", "example", "--phase", "plan",
		"--kind", "plan", "--target", "change", "--note", "Plan it", "--expect-digest", "sha256:"+strings.Repeat("0",
			64))
	if code != 1 || !strings.Contains(stderr, "its digest is now") {
		t.Fatalf("stale create: %d %s", code, stderr)
	}
	code, _, stderr = runCommand(t, "requests", "create", "--root", root, "--change", "example", "--phase", "plan",
		"--kind", "implement", "--target", "requirement:req.demo.000000000000", "--note", "x",
		"--expect-digest", planDigest(t, root))
	if code != 1 || !strings.Contains(stderr, "does not declare") {
		t.Fatalf("unresolved create: %d %s", code, stderr)
	}
}

func TestTheRequestsCommandRejectsBadInvocations(t *testing.T) {
	withTerminal(t, false, "")
	root := threeEntryPlan(t)
	for _, arguments := range [][]string{
		{"--state", "finished"},
		{"--bogus"},
		{"claim", "x", "extra"},
		{"claim"},
		{"create", "--target", "nothing"},
		{"create", "--target", "{bad"},
		{
			"create", "--kind", "plan", "--target", "change", "--change", "example",
			"--note", "x", "--phase", "review",
		},
		{"answer", "x", "--state", "done", "--summary", "x", "--commit", "zz"},
	} {
		if code, _, stderr := runCommand(t, append(append([]string{"requests"}, arguments...), "--root",
			root)...); code != 2 {
			t.Errorf("requests %v exited %d: %s", arguments, code, stderr)
		}
	}
	gitless := gitUserName
	t.Cleanup(func() { gitUserName = gitless })
	gitUserName = func(string) string { return "" }
	if code, _, _ := runCommand(t, "requests", "withdraw", "x", "--root", root); code != 2 {
		t.Fatalf("no requester exited %d", code)
	}
	original := currentWorkingDirectory
	t.Cleanup(func() { currentWorkingDirectory = original })
	currentWorkingDirectory = func() (string, error) { return "", errors.New("cwd failed") }
	if code, _, _ := runCommand(t, "requests"); code != 2 {
		t.Fatalf("no working directory exited %d", code)
	}
}

func TestRequestTargetsAreParsedAndLabelled(t *testing.T) {
	for value, want := range map[string]RequestTarget{
		"change":         {Kind: "change"},
		"scenario:scn.x": {Kind: "scenario", ID: "scn.x"},
		"review:20261003T100000.000Z-000000000000": {Kind: "review", Event: "20261003T100000.000Z-000000000000"},
		`{"kind":"attention","code":"X","subject":{"kind":"scenario","id":"scn.x"}}`: {
			Kind: "attention", Code: "X", Subject: &ReviewTarget{Kind: "scenario", ID: "scn.x"},
		},
	} {
		got, err := parseRequestTarget(value)
		if err != nil || requestTargetLabel(got) != requestTargetLabel(want) || got.Kind != want.Kind {
			t.Errorf("parseRequestTarget(%q) = %#v, %v", value, got, err)
		}
	}
	if label := requestTargetLabel(RequestTarget{Kind: "review", Event: "e"}); label != "review e" {
		t.Fatalf("review label = %q", label)
	}
}
