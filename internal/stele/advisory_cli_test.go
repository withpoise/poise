package stele

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

// writeAgentAdvisory writes an agent's advisory outside the project and
// returns its path.
func writeAgentAdvisory(t *testing.T, document map[string]any) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "advisory.json")
	if err := os.WriteFile(path, marshalAdvisory(t, document), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// @verifies scn.advisoryreview.81c583302cd1.unit
func TestRecordAnAgentsAdvisoryAtTheCurrentDigest(t *testing.T) {
	fixedAdvisoryTime(t)
	root := advisoryFixture(t)
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	document := advisoryDocument(snapshot.Digest)
	delete(document, "generatedAt")
	advisoryPart(t, document, "generator")["requestedBy"] = map[string]any{"via": "mcp"}
	path := writeAgentAdvisory(t, document)
	code, stdout, stderr := runCommand(t, "advise", "--root", root, "--record", path, "--json")
	var advisory ReviewAdvisory
	if code != 0 || json.Unmarshal([]byte(stdout), &advisory) != nil {
		t.Fatalf("record: %d %s %s", code, stdout, stderr)
	}
	if advisory.State != advisoryStateCurrent || advisory.Generator.RequestedBy != (AdvisoryRequester{Via: "cli"}) ||
		advisory.GeneratedAt != "2026-10-01T09:30:00Z" {
		t.Fatalf("advisory = %s", stdout)
	}
	if shown := wholeReview(t, root, reviewPhaseImplementation).Advisory; !reflect.DeepEqual(*shown, advisory) {
		t.Fatalf("snapshot advisory = %#v", shown)
	}
	code, _, stderr = runCommand(t, "advise", "--root", root, "--record", path, "--change", "example",
		"--phase", "implementation")
	if code != 0 {
		t.Fatalf("record with matching options: %d %s", code, stderr)
	}
}

// @verifies scn.advisoryreview.a77ed97c0111.unit
func TestRefuseAStaleOrInvalidRecordedAdvisory(t *testing.T) {
	root := advisoryFixture(t)
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	before := projectFiles(t, root)
	stale := writeAgentAdvisory(t, advisoryDocument("sha256:"+strings.Repeat("0", 64)))
	code, _, stderr := runCommand(t, "advise", "--root", root, "--record", stale)
	if code != 1 || !strings.Contains(stderr, "ADVISORY_STALE inputDigest") ||
		!strings.Contains(stderr, "produced for another review") || !strings.Contains(stderr, snapshot.Digest) {
		t.Fatalf("stale: %d %s", code, stderr)
	}
	document := advisoryDocument(snapshot.Digest)
	advisoryPart(t, document, "overview")["summary"] = "<script>alert(1)</script>"
	code, _, stderr = runCommand(t, "advise", "--root", root, "--record", writeAgentAdvisory(t, document))
	if code != 1 || !strings.Contains(stderr, "ADVISORY_MARKDOWN overview.summary") {
		t.Fatalf("invalid: %d %s", code, stderr)
	}
	code, _, stderr = runCommand(t, "advise", "--root", root, "--record", writeAgentAdvisory(t, document),
		"--phase", "plan")
	if code != 1 || !strings.Contains(stderr, "ADVISORY_STALE inputDigest") {
		t.Fatalf("other phase: %d %s", code, stderr)
	}
	if after := projectFiles(t, root); !reflect.DeepEqual(before, after) {
		t.Fatal("a refused advisory changed files")
	}
}

func TestAdviseCommandUsage(t *testing.T) {
	root := advisoryFixture(t)
	for _, test := range []struct {
		arguments []string
		code      int
		want      string
	}{
		{[]string{"advise", "--root", root}, 2, "needs --change ID, or --record FILE"},
		{[]string{"advise", "--root", root, "--change", "example", "extra"}, 2, "unknown option: extra"},
		{[]string{"advise", "--bogus"}, 2, "flag provided but not defined"},
		{[]string{"advise", "--root", root, "--record", "x.json", "--print-input"}, 2, "cannot be combined"},
		{[]string{"advise", "--root", root, "--record", "missing.json"}, 2, "reading the advisory"},
		{[]string{"advise", "--root", root, "--change", "missing", "--print-input"}, 2, "no active change"},
		{[]string{"advise", "--root", root, "--change", "example"}, 2, "no advisory command is configured"},
		{[]string{"advise", "--root", root, "--change", "example", "--phase", "review"}, 2, "plan or implementation"},
	} {
		code, _, stderr := runCommand(t, test.arguments...)
		if code != test.code || !strings.Contains(stderr, test.want) {
			t.Fatalf("%v: %d %s", test.arguments, code, stderr)
		}
	}
	original := currentWorkingDirectory
	t.Cleanup(func() { currentWorkingDirectory = original })
	currentWorkingDirectory = func() (string, error) { return "", errors.New("cwd failed") }
	if code, _, stderr := runCommand(t, "advise"); code != 2 || !strings.Contains(stderr, "cwd failed") {
		t.Fatalf("cwd failure: %d %s", code, stderr)
	}
}

func TestAdviseCommandReportsBusyCancelledAndStaleRuns(t *testing.T) {
	fixedAdvisoryTime(t)
	root := advisoryFixture(t)
	directory := t.TempDir()
	advisorFixture(t, root, advisorOutput(t, directory, generatorDocument()), 5)
	unlock, err := lockProject(root, "advisory", syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		t.Fatal(err)
	}
	code, _, stderr := runCommand(t, "advise", "--root", root, "--change", "example")
	unlock()
	if code != 1 || !strings.Contains(stderr, "another advisory command is running") {
		t.Fatalf("busy: %d %s", code, stderr)
	}
	original := adviseSignalContext
	t.Cleanup(func() { adviseSignalContext = original })
	adviseSignalContext = func() (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		return ctx, cancel
	}
	code, _, stderr = runCommand(t, "advise", "--root", root, "--change", "example")
	if code != 1 || !strings.Contains(stderr, "context canceled") || fileExists(advisoryFile(root, "example",
		"implementation")) {
		t.Fatalf("cancelled: %d %s", code, stderr)
	}
	adviseSignalContext = original
	// The advisor edits the change while it runs, so its advisory is stale.
	moving := advisorOutput(t, directory, generatorDocument()) + "\necho '// moved' >> '" +
		filepath.Join(root, "src", "demo.mts") + "'"
	advisorFixture(t, root, moving, 5)
	code, stdout, stderr := runCommand(t, "advise", "--root", root, "--change", "example")
	if code != 0 || !strings.Contains(stdout, "(stale)") || !strings.Contains(stdout, "shown as stale") {
		t.Fatalf("moved: %d %s %s", code, stdout, stderr)
	}
}
