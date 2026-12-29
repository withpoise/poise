package poise

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type workflowFixture struct {
	Client
	root string
	t    *testing.T
}

func fixtureRun(_ context.Context, req Request) (Response, error) {
	ok := true
	result := Response{Schema: 1}
	for _, check := range req.Checks {
		result.Runs = append(result.Runs, Execution{Key: check.Key, Passed: &ok})
	}
	for _, j := range req.Journeys {
		result.Runs = append(result.Runs, Execution{Key: j.Key, Passed: &ok})
	}
	return result, nil
}

func (f workflowFixture) call(code int, cmd string, args ...string) object {
	f.t.Helper()
	result, err := f.Command(f.root, cmd, args, true)
	if err != nil || ExitCode(cmd, result) != code {
		f.t.Fatalf("%s %v: %v (state %v, approval %v)", cmd, args, err, result["state"], result["approval"])
	}
	return asObject(result)
}

func nativeFixture(t *testing.T) workflowFixture {
	t.Helper()
	for _, key := range []string{"POISE_INTEGRATION", "POISE_REVIEW_POLICY", "POISE_REVIEW_KEY"} {
		t.Setenv(key, "")
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../poise/example/journeys")); err != nil {
		t.Fatal(err)
	}
	return workflowFixture{Client: Client{Execute: fixtureRun, Identity: "test-only"}, t: t, root: root}
}

func (f workflowFixture) configure() {
	t := f.t
	t.Helper()
	folder := t.TempDir()
	remote := filepath.Join(folder, "local.git")
	if err := exec.Command("git", "init", "-q", "--bare", remote).Run(); err != nil {
		t.Fatal(err)
	}
	ledger := f.call(0, "reviews", "init", "--remote", remote)["ledger"]
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	put(t, folder, "key", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})))
	data, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	reviewer := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: data}))
	put(t, folder, "policy", pretty(object{
		"version": 1, "repo": "trips", "mode": "self", "ledger": ledger,
		"reviewers": object{"pilot": reviewer},
	}))
	t.Setenv("POISE_REVIEW_POLICY", filepath.Join(folder, "policy"))
	t.Setenv("POISE_REVIEW_KEY", filepath.Join(folder, "key"))
}

func TestNativeApprovalHistory(t *testing.T) {
	f := nativeFixture(t)
	f.configure()
	f.call(0, "change", "Update price", "--rule", "rounding", "--text", "The trip organiser pays a spare cent.")
	f.call(1, "check", "--save")
	const id = "update-price"
	review := f.call(1, "review", id)
	if !truth(review["canApprove"]) {
		t.Fatal(review["approval"], review["evidence"])
	}
	if _, err := f.Command(f.root, "approve", []string{id}, true); err == nil || !strings.Contains(err.Error(),
		"interactive") {
		t.Fatal(err)
	}
	f.Confirm = func(_, prompt string) (string, error) {
		if !strings.Contains(prompt, "approve "+id) {
			t.Fatalf("unexpected prompt %s", prompt)
		}
		return "approve " + id, nil
	}
	if v := f.call(0, "approve", id); v["state"] != "pending merge" ||
		!strings.Contains(field(v, "message"), "Commit the reviewed changes, approval receipt and updated links") {
		t.Fatal(v)
	}
	v := f.call(0, "review", id)
	if v["status"] != "archived" || v["revision"] != review["revision"] {
		t.Fatal(v["status"], v["revision"])
	}
	file := filepath.Join(f.root, decisionName(id, 0))
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Command(f.root, "review", []string{id}, true); err == nil {
		t.Fatal("accepted removed decision")
	}
	if m := f.call(0, "reviews", "sync", id); number(m["restored"]) != 1 {
		t.Fatal(m)
	}
	f.call(0, "review", id)
	f.call(0, "change", "Next change", "--rule", "rounding", "--text", "The payer pays a spare cent.")
	if v := f.call(1, "review", "next-change"); v["canApprove"] == true {
		t.Fatal("reused old approval for new proposal")
	}
}

func TestNativeConflictAndResolution(t *testing.T) {
	f := nativeFixture(t)
	t.Setenv("PATH", "/nonexistent")
	for _, id := range []string{"first", "second"} {
		f.call(0, "change", "open", id, "--title", id, "--rule", "rounding", "--text", "Use "+id+".")
	}
	f.call(1, "changes", "--check")
	if _, err := f.Command(f.root, "change", []string{"apply", "first"}, true); err == nil {
		t.Fatal("applied conflicting change")
	}
	f.call(0, "change", "resolve", "first", "second", "--as", "together", "--title", "Resolve", "--rule",
		"rounding", "--text", "Use both.")
	f.call(0, "changes", "--check")
	f.call(0, "change", "apply", "together")
	f.call(1, "check", "--save")
	v := f.call(1, "review", "together")
	if v["state"] != "review required" || v["evidence"] != "passed" {
		t.Fatal(v["state"], v["evidence"])
	}
	f.call(0, "coverage", "--last")
	f.call(0, "screens", "--rule", "rounding")
}

func TestMultiProject(t *testing.T) {
	roots := []string{"../../poise/example/api", "../../poise/example/product"}
	clients := []Client{{Execute: fixtureRun}, {Execute: fixtureRun}}
	m, err := MultiProject(roots, clients, "check", roots)
	if err != nil || m["passed"] != true {
		t.Fatal(err, m["diagnostics"])
	}
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(roots[1])); err != nil {
		t.Fatal(err)
	}
	roots[1] = root
	put(t, root, "docs/adr-012.md", "Edited")
	if _, err := MultiProject(roots, clients, "check", roots); err == nil || !strings.Contains(err.Error(),
		"snapshot mismatch") {
		t.Fatal(err)
	}
}
