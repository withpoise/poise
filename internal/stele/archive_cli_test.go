package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withTerminal makes standard input a terminal, or not, that reads input.
func withTerminal(t *testing.T, terminal bool, input string) {
	t.Helper()
	isTerminal, reader, user := inputIsTerminal, standardInput, gitUserName
	t.Cleanup(func() { inputIsTerminal, standardInput, gitUserName = isTerminal, reader, user })
	inputIsTerminal = func() bool { return terminal }
	standardInput = strings.NewReader(input)
	gitUserName = func(string) string { return "Jens" }
}

func TestSelectArchiveMode(t *testing.T) {
	withTerminal(t, false, "")
	humanOnly := approvalPolicy{Agents: new(bool)}
	for _, test := range []struct {
		name     string
		parsed   options
		terminal bool
		want     approvalMode
		err      string
	}{
		{name: "dry run with yes", parsed: options{dryRun: true, yes: true}, err: "--dry-run only prints"},
		{name: "dry run", parsed: options{dryRun: true}, want: approveShow},
		{name: "yes and chat", parsed: options{yes: true, confirmedInChat: true}, err: "cannot be combined"},
		{
			name: "human only", parsed: options{confirmedInChat: true, expectDigest: "d", approvalPolicy: humanOnly},
			err: "requires a human",
		},
		{name: "yes without digest", parsed: options{yes: true}, err: "needs a confirmation"},
		{name: "chat", parsed: options{confirmedInChat: true, expectDigest: "d"}, want: approveConfirmedInChat},
		{name: "yes", parsed: options{yes: true, expectDigest: "d"}, want: approveAll},
		{name: "terminal", parsed: options{approvalPolicy: humanOnly}, terminal: true, want: approveInteractively},
		{name: "no terminal", parsed: options{}, err: "needs a confirmation"},
	} {
		inputIsTerminal = func() bool { return test.terminal }
		mode, err := selectArchiveMode(test.parsed)
		if (test.err == "" && (err != nil || mode != test.want)) ||
			(test.err != "" && (err == nil || !strings.Contains(err.Error(), test.err))) {
			t.Errorf("%s: mode %d, err %v", test.name, mode, err)
		}
	}
}

// @verifies scn.changearchive.180362303f2d.unit
func TestArchiveDryRunShowsABlockedChange(t *testing.T) {
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	if err := os.Remove(filepath.Join(root, defaultReviewRecordPath)); err != nil {
		t.Fatal(err)
	}
	before := projectFiles(t, root)
	code, stdout, _ := runCommand(t, "archive", "--root", root, "--change", "example", "--dry-run")
	if code != 1 || !strings.Contains(stdout, "✗ example cannot be archived yet: 1 blocker") ||
		!strings.Contains(stdout, "REVIEW_MISSING ×1\n    → after the tests pass, a person approves the "+
			"implementation review in the browser: `stele open --change example --phase implementation`") ||
		!strings.Contains(stdout, "\n    example No human approved") ||
		!strings.Contains(stdout, "Review digest: sha256:") {
		t.Fatalf("code %d, stdout %s", code, stdout)
	}
	if !mapsEqual(before, projectFiles(t, root)) {
		t.Fatal("a dry run changed files")
	}
	code, stdout, _ = runCommand(t, "archive", "--root", root, "--change", "example", "--dry-run", "--json")
	var eligibility ArchiveEligibility
	if err := json.Unmarshal([]byte(stdout), &eligibility); err != nil || code != 1 || eligibility.Eligible {
		t.Fatalf("json dry run: %d %s", code, stdout)
	}
}

// Blockers of one code are grouped under it with what clears them, at most
// five shown; an eligible change lists none as an empty list, not null.
//
// @verifies scn.changearchive.3c48d973026d.unit
func TestArchiveDryRunGroupsBlockers(t *testing.T) {
	blockers := []ArchiveBlocker{{Code: "CHECK_FAILED", Message: "m"}}
	for index := range 7 {
		blockers = append(blockers, ArchiveBlocker{
			Code: "EVIDENCE_NOT_RUN", Target: fmt.Sprintf("e%d", index), Message: "has no stored run.",
		})
	}
	var out strings.Builder
	renderArchiveEligibility(&out, false, ArchiveEligibility{Change: "c", Blockers: blockers, Digest: "d"})
	want := "✗ c cannot be archived yet: 8 blockers\n  CHECK_FAILED ×1\n    → `stele check --change c` lists these " +
		"findings\n    - m\n  EVIDENCE_NOT_RUN ×7\n    → run `stele test --change c`"
	tail := "    e4 has no stored run.\n    … 2 more (--json)\nReview digest: d\n"
	if !strings.HasPrefix(out.String(), want) || !strings.Contains(out.String(), tail) ||
		strings.Contains(out.String(), "e5") {
		t.Fatalf("dry run:\n%s", out.String())
	}
	stubArchiveOpenSpec(t)
	root, _ := archiveFixture(t)
	if eligibility := mustEligibility(t, root); !eligibility.Eligible || eligibility.Blockers == nil {
		t.Fatalf("eligible = %#v", eligibility)
	}
}

func mapsEqual(first, second map[string]string) bool {
	if len(first) != len(second) {
		return false
	}
	for key, value := range first {
		if second[key] != value {
			return false
		}
	}
	return true
}

// @verifies scn.changearchive.30ebdd8a368d.unit
func TestArchiveRefusesWithoutAConfirmation(t *testing.T) {
	stubArchiveOpenSpec(t)
	withTerminal(t, false, "")
	root, digest := archiveFixture(t)
	before := projectFiles(t, root)
	for _, arguments := range [][]string{
		{},
		{"--yes"},
		{"--confirmed-in-chat"},
	} {
		code, _, stderr := runCommand(t, append([]string{"archive", "--root", root, "--change", "example"},
			arguments...)...)
		if code != 2 || !strings.Contains(stderr, "stele archive needs a confirmation") {
			t.Fatalf("%v: code %d, stderr %s", arguments, code, stderr)
		}
	}
	if !mapsEqual(before, projectFiles(t, root)) {
		t.Fatal("a refused archive changed files")
	}
	code, _, stderr := runCommand(t, "archive", "--root", root)
	if code != 2 || !strings.Contains(stderr, "no OpenSpec change selected") {
		t.Fatalf("no change: %d %s", code, stderr)
	}
	code, _, stderr = runCommand(t, "archive", "--root", root, "--change", "missing", "--dry-run")
	if code != 2 || !strings.Contains(stderr, "no active change") {
		t.Fatalf("unknown change: %d %s", code, stderr)
	}
	gitUserName = func(string) string { return "" }
	code, _, stderr = runCommand(t, "archive", "--root", root, "--change", "example", "--yes",
		"--expect-digest", digest)
	if code != 2 || !strings.Contains(stderr, "no archiver") {
		t.Fatalf("no archiver: %d %s", code, stderr)
	}
}

// @verifies scn.changearchive.b55e43bfcf0e.unit
func TestArchiveRefusesAnAgentInAHumanOnlyProject(t *testing.T) {
	stubArchiveOpenSpec(t)
	withTerminal(t, false, "")
	root, digest := archiveFixture(t)
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	fixtureGit(t, root, "add", "stele.config.json")
	fixtureGit(t, root, "commit", "--quiet", "--message", "human only")
	before := projectFiles(t, root)
	code, _, stderr := runCommand(t, "archive", "--root", root, "--change", "example", "--confirmed-in-chat",
		"--expect-digest", digest)
	if code != 2 || !strings.Contains(stderr, "requires a human to approve") {
		t.Fatalf("code %d, stderr %s", code, stderr)
	}
	if after := projectFiles(t, root); !mapsEqual(before, after) ||
		!fileExists(filepath.Join(root, "openspec/changes/example/tasks.md")) {
		t.Fatalf("a refused archive changed files: %v\n%v", before, after)
	}
}

func TestArchiveCommandArchivesInATerminalAndWithADigest(t *testing.T) {
	stubArchiveOpenSpec(t)
	withTerminal(t, true, "n\n")
	root, digest := archiveFixture(t)
	code, stdout, _ := runCommand(t, "archive", "--root", root, "--change", "example")
	if code != 0 || !strings.Contains(stdout, "Archive example at "+digest+"? [y/N] Nothing archived.") {
		t.Fatalf("declined: %d %s", code, stdout)
	}
	runArchiveOpenSpec = movingArchive(func(string) error { return nil })
	standardInput = strings.NewReader("y\n")
	code, stdout, _ = runCommand(t, "archive", "--root", root, "--change", "example")
	if code != 0 || !strings.Contains(stdout,
		"✓ archived example to openspec/changes/archive/2026-10-01-example by Jens (via cli)") ||
		!strings.Contains(stdout, "nothing was committed") {
		t.Fatalf("confirmed: %d %s", code, stdout)
	}
	var by archivedByRecord
	if !readJSON(filepath.Join(root, "openspec/changes/archive/2026-10-01-example", archivedByFile), &by) ||
		by.Date == "" || by.Actor.Via != "cli" {
		t.Fatalf("archived-by = %#v", by)
	}

	other, _ := archiveFixture(t)
	writeFixture(t, other, "openspec/specs/demo/spec.md", "<!-- stele: spec v1 -->\n# demo\n")
	fixtureGit(t, other, "add", ".")
	fixtureGit(t, other, "commit", "--quiet", "--message", "current spec")
	otherDigest := recordDecision(t, other, ReviewSelection{}, "approved").Digest
	runArchiveOpenSpec = movingArchive(func(directory string) error {
		return os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(directory))), "specs", "demo",
			"spec.md"), []byte("<!-- stele: spec v1 -->\n# demo\n\nchanged\n"), 0o644)
	})
	code, stdout, _ = runCommand(t, "archive", "--root", other, "--change", "example", "--confirmed-in-chat",
		"--expect-digest", otherDigest)
	if code != 0 || !strings.Contains(stdout, "via agent-confirmed") ||
		!strings.Contains(stdout, "updated openspec/specs/demo/spec.md") {
		t.Fatalf("in chat: %d %s", code, stdout)
	}
}

func TestArchiveCommandReportsRefusals(t *testing.T) {
	stubArchiveOpenSpec(t)
	withTerminal(t, true, "y\n")
	root, digest := archiveFixture(t)
	code, _, stderr := runCommand(t, "archive", "--root", root, "--change", "example", "--yes",
		"--expect-digest", "sha256:old")
	if code != 1 || !strings.Contains(stderr, "Current digest: "+digest) {
		t.Fatalf("stale: %d %s", code, stderr)
	}
	if err := os.Remove(filepath.Join(root, defaultReviewRecordPath)); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := runCommand(t, "archive", "--root", root, "--change", "example")
	if code != 1 || !strings.Contains(stdout, "REVIEW_MISSING") || strings.Contains(stdout, "[y/N]") {
		t.Fatalf("blocked in a terminal: %d %s", code, stdout)
	}
	code, stdout, _ = runCommand(t, "archive", "--root", root, "--change", "example", "--yes", "--json",
		"--expect-digest", digest)
	var eligibility ArchiveEligibility
	if err := json.Unmarshal([]byte(stdout), &eligibility); err != nil || code != 1 || eligibility.Eligible {
		t.Fatalf("blocked json: %d %s", code, stdout)
	}
	var out, errs bytes.Buffer
	if code := renderArchiveResult(&out, &errs, false, ArchiveResult{}, errors.New("broken")); code != 2 ||
		!strings.Contains(errs.String(), "broken") {
		t.Fatalf("failure: %d %s", code, errs.String())
	}
	out.Reset()
	archived := ArchiveResult{Archived: true, Specs: []string{}}
	if code := renderArchiveResult(&out, &errs, true, archived, nil); code != 0 ||
		!strings.Contains(out.String(), `"archived": true`) {
		t.Fatalf("json result: %d %s", code, out.String())
	}
}
