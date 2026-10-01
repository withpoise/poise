package stele

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// advisorFixture configures a shell advisor outside the project that copies
// its input to input.json in its directory, then runs body. It returns that
// directory.
func advisorFixture(t *testing.T, root, body string, timeoutSeconds int) string {
	t.Helper()
	directory := t.TempDir()
	script := filepath.Join(directory, "advisor.sh")
	content := "#!/bin/sh\ncat > '" + filepath.Join(directory, "input.json") + "'\n" + body + "\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	config := map[string]any{"schemaVersion": 1, "adapter": "openspec", "advisory": map[string]any{
		"command": []string{"/bin/sh", script}, "timeoutSeconds": timeoutSeconds,
	}}
	writeFixture(t, root, "stele.config.json", string(marshalAdvisory(t, config)))
	return directory
}

// advisorOutput writes the document the advisor prints and returns the
// shell line that prints it.
func advisorOutput(t *testing.T, directory string, document any) string {
	t.Helper()
	path := filepath.Join(directory, "output.json")
	if err := os.WriteFile(path, marshalAdvisory(t, document), 0o644); err != nil {
		t.Fatal(err)
	}
	return "cat '" + path + "'"
}

// fixedAdvisoryTime makes generation times deterministic.
func fixedAdvisoryTime(t *testing.T) {
	t.Helper()
	original := advisoryNow
	t.Cleanup(func() { advisoryNow = original })
	advisoryNow = func() time.Time { return time.Date(2026, 10, 1, 9, 30, 0, 0, time.UTC) }
}

// generatorDocument is what a model would print: no digest, time, or
// requester of its own beyond a stale digest it should not control.
func generatorDocument() map[string]any {
	document := advisoryDocument("sha256:" + strings.Repeat("0", 64))
	delete(document, "generatedAt")
	document["generator"] = map[string]any{"name": "fake-advisor", "model": "none", "version": "1"}
	return document
}

// @verifies scn.advisoryreview.9a7e88c61df3.unit
func TestGenerateAnAdvisoryWithAFakeAdvisor(t *testing.T) {
	fixedAdvisoryTime(t)
	root := advisoryFixture(t)
	advisor := advisorFixture(t, root, advisorOutput(t, t.TempDir(), generatorDocument()), 30)
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	code, stdout, stderr := runCommand(t, "advise", "--root", root, "--change", "example", "--json")
	if code != 0 {
		t.Fatalf("advise: %d %s %s", code, stdout, stderr)
	}
	var advisory ReviewAdvisory
	if err := json.Unmarshal([]byte(stdout), &advisory); err != nil {
		t.Fatal(err)
	}
	if advisory.State != advisoryStateCurrent || advisory.InputDigest != snapshot.Digest ||
		advisory.GeneratedAt != "2026-10-01T09:30:00Z" ||
		advisory.Generator.RequestedBy != (AdvisoryRequester{Via: "cli"}) {
		t.Fatalf("advisory = %s", stdout)
	}
	var input AdvisoryInput
	if err := json.Unmarshal([]byte(readTestFile(t, advisor, "input.json")), &input); err != nil {
		t.Fatal(err)
	}
	if input.SchemaVersion != 1 || input.Change != "example" || input.Phase != "implementation" ||
		input.Snapshot.Digest != snapshot.Digest || input.Snapshot.Advisory != nil || len(input.Diffs) != 2 ||
		input.Diffs[0].Path != "src/demo.mts" || input.Diffs[0].Status != "modified" || input.Diffs[0].Truncated ||
		!strings.Contains(input.Diffs[0].Diff, "+// changed") {
		t.Fatalf("input = %#v", input)
	}
	code, human, _ := runCommand(t, "advise", "--root", root, "--change", "example")
	if code != 0 || !strings.Contains(human, "✓ stored the implementation advisory of example (current)") ||
		!strings.Contains(human, "openspec/changes/example/advisory/implementation.json") ||
		!strings.Contains(human, "never a verdict") {
		t.Fatalf("human output: %d %s", code, human)
	}
	code, printed, _ := runCommand(t, "advise", "--root", root, "--change", "example", "--print-input")
	var echoed AdvisoryInput
	if code != 0 || json.Unmarshal([]byte(printed), &echoed) != nil || echoed.Snapshot.Digest != snapshot.Digest ||
		echoed.Snapshot.Advisory != nil || len(echoed.Diffs) != 2 {
		t.Fatalf("print input: %d %s", code, printed)
	}
}

// @verifies scn.advisoryreview.88cb8719a7d7.unit
func TestAFailingSlowOrInvalidAdvisorWritesNothing(t *testing.T) {
	fixedAdvisoryTime(t)
	root := advisoryFixture(t)
	earlier := recordFixtureAdvisory(t, root, reviewPhaseImplementation, "Earlier assessment.")
	stored := advisoryRelativePath("example", "implementation")
	directory := t.TempDir()
	unknown := generatorDocument()
	firstRequirement(t, unknown)["id"] = "req.demo.ffffffffffff"
	pidFile := filepath.Join(directory, "sleep.pid")
	for name, test := range map[string]struct {
		body string
		want string
	}{
		"failure": {
			"head -c 6000 /dev/zero | tr '\\0' e >&2; echo 'model unavailable' >&2; exit 3",
			"it exited with status 3",
		},
		"timeout":  {"sleep 30 & echo $! > '" + pidFile + "'; wait", "it did not finish within 1s"},
		"invalid":  {advisorOutput(t, directory, unknown), "ADVISORY_UNKNOWN_REQUIREMENT requirements[0].id"},
		"too much": {"head -c 1100000 /dev/zero | tr '\\0' x", "it printed more than 1 MiB"},
		"no start": {"", "could not start"},
	} {
		advisorFixture(t, root, test.body, 1)
		if name == "no start" {
			writeFixture(t, root, "stele.config.json",
				`{"schemaVersion":1,"adapter":"openspec","advisory":{"command":["/nonexistent/advisor"]}}`)
		}
		code, stdout, stderr := runCommand(t, "advise", "--root", root, "--change", "example")
		if code != 1 || !strings.Contains(stderr, test.want) || !strings.Contains(stderr, "nothing was written") {
			t.Fatalf("%s: %d %s %s", name, code, stdout, stderr)
		}
		if name == "failure" && (!strings.Contains(stderr, "model unavailable") || len(stderr) > 4500) {
			t.Fatalf("failure stderr tail: %d bytes %q", len(stderr), stderr[len(stderr)-40:])
		}
		if readTestFile(t, root, stored) != string(earlier) {
			t.Fatalf("%s changed the stored advisory", name)
		}
	}
	pid, err := strconv.Atoi(strings.TrimSpace(readTestFile(t, directory, "sleep.pid")))
	if err != nil || !processGone(pid) {
		t.Fatalf("the slow advisor's child %d still runs (%v)", pid, err)
	}
}

// @verifies scn.advisoryreview.05f91efabd4d.unit
func TestTheAdvisorInputIsBounded(t *testing.T) {
	root := advisoryFixture(t)
	for index := range 20 {
		writeFixture(t, root, fmt.Sprintf("notes/%02d.md", index), "note\n")
	}
	original := advisoryDiff
	t.Cleanup(func() { advisoryDiff = original })
	advisoryDiff = func(_ string, _ reviewChanges, file string) (string, *hostSourceProblem) {
		switch file {
		case "notes/00.md":
			return strings.Repeat("a", advisoryDiffFileLimit-1) + "é", nil
		case "notes/01.md":
			return "", sourceUnsupported("binary")
		case "src/demo.mts":
			return "small diff", nil
		}
		return strings.Repeat("d", 70*1024), nil
	}
	input, err := ComposeAdvisoryInput(root, "example", reviewPhaseImplementation)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, diff := range input.Diffs {
		total += len(diff.Diff)
		if len(diff.Diff) > advisoryDiffFileLimit {
			t.Fatalf("%s carries %d bytes", diff.Path, len(diff.Diff))
		}
	}
	first, binary, last := input.Diffs[0], input.Diffs[1], input.Diffs[len(input.Diffs)-1]
	if len(input.Diffs) != 21 || total > advisoryDiffTotalLimit || first.Path != "notes/00.md" || !first.Truncated ||
		len(first.Diff) != advisoryDiffFileLimit-1 || binary.Diff != "" || !binary.Truncated ||
		last.Path != "src/demo.mts" || last.Diff != "" || !last.Truncated {
		t.Fatalf("diffs: %d, total %d, first %d %v, binary %#v, last %#v", len(input.Diffs), total, len(first.Diff),
			first.Truncated, binary, last)
	}
	second := input.Diffs[2]
	if len(second.Diff) != advisoryDiffFileLimit || !second.Truncated {
		t.Fatalf("a 70 KiB diff = %d bytes, truncated %v", len(second.Diff), second.Truncated)
	}
	if text, cut := boundAdvisoryText("short", 10); text != "short" || cut {
		t.Fatalf("short text = %q %v", text, cut)
	}
	plan, err := ComposeAdvisoryInput(root, "example", reviewPhasePlan)
	if err != nil || plan.Snapshot.Plan == nil || len(plan.Diffs) != 0 || plan.Diffs == nil {
		t.Fatalf("plan input = %#v, %v", plan.Diffs, err)
	}
}

func TestAdvisoryConfigurationIsStrict(t *testing.T) {
	for raw, want := range map[string]string{
		`{"command":["a"],"extra":1}`:             "unknown field",
		`{"command":[]}`:                          "non-empty list",
		`{"command":["a"," "]}`:                   "non-empty list",
		`{"command":["a"],"timeoutSeconds":0}`:    "between 1 and 3600",
		`{"command":["a"],"timeoutSeconds":3601}`: "between 1 and 3600",
	} {
		if _, err := parseAdvisoryConfig(json.RawMessage(raw)); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v", raw, err)
		}
	}
	config, err := parseAdvisoryConfig(json.RawMessage(`{"command":["a","b"],"timeoutSeconds":7}`))
	if err != nil || config.timeout() != 7*time.Second || !slices.Equal(config.Command, []string{"a", "b"}) {
		t.Fatalf("config = %#v %v", config, err)
	}
	if empty, err := parseAdvisoryConfig(nil); err != nil || empty.timeout() != 300*time.Second {
		t.Fatalf("default = %#v %v", empty, err)
	}
	root := t.TempDir()
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","advisory":{"command":[]}}`)
	if _, err := readConfig(root); err == nil || !strings.Contains(err.Error(), "invalid advisory") {
		t.Fatalf("readConfig = %v", err)
	}
}

func TestAdvisoryServicesReportEveryFailure(t *testing.T) {
	fixedAdvisoryTime(t)
	root := advisoryFixture(t)
	ctx := context.Background()
	generate := func(change, phase, digest string) error {
		_, err := GenerateAdvisory(ctx, AdvisoryRequest{
			Root: root, Change: change, Phase: phase, ExpectedDigest: digest,
			RequestedBy: AdvisoryRequester{Via: "cli"},
		})
		return err
	}
	if err := generate("example", "review", ""); !errors.Is(err, errAdvisoryPhase) {
		t.Fatalf("bad phase = %v", err)
	}
	if err := generate("missing", "plan", ""); !errors.Is(err, errArchiveUnknownChange) {
		t.Fatalf("unknown change = %v", err)
	}
	if err := generate("example", "plan", ""); !errors.Is(err, errAdvisoryUnavailable) {
		t.Fatalf("no command = %v", err)
	}
	writeFixture(t, root, "stele.config.json", "{")
	if err := generate("example", "plan", ""); err == nil || !strings.Contains(err.Error(), "stele.config.json") {
		t.Fatalf("invalid configuration = %v", err)
	}
	directory := t.TempDir()
	advisorFixture(t, root, advisorOutput(t, directory, generatorDocument()), 5)
	var conflict *ReviewConflict
	if err := generate("example", "implementation", "sha256:old"); !errors.As(err, &conflict) ||
		conflict.CurrentDigest != wholeReview(t, root, reviewPhaseImplementation).Digest {
		t.Fatalf("stale digest = %v", err)
	}
	unlock, err := lockProject(root, "advisory", syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		t.Fatal(err)
	}
	if err := generate("example", "implementation", ""); !errors.Is(err, errAdvisoryBusy) {
		t.Fatalf("busy = %v", err)
	}
	unlock()
	writeFixture(t, root, "openspec/changes/empty/proposal.md", "## Why\n\nNothing yet.\n")
	if err := generate("empty", "implementation", ""); err == nil {
		t.Fatal("a change without specifications composed an input")
	}
	lockDirectory := projectLockDirectory
	t.Cleanup(func() { projectLockDirectory = lockDirectory })
	blocked := filepath.Join(t.TempDir(), "file")
	writeFixture(t, filepath.Dir(blocked), "file", "")
	projectLockDirectory = func() string { return filepath.Join(blocked, "locks") }
	if err := generate("example", "implementation", ""); err == nil || errors.Is(err, errAdvisoryBusy) {
		t.Fatalf("lock failure = %v", err)
	}
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	if _, err := storeAdvisory(ctx, root, marshalAdvisory(t, advisoryDocument(snapshot.Digest)), snapshot); err == nil {
		t.Fatal("stored without the mutation lock")
	}
	projectLockDirectory = lockDirectory
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := storeAdvisory(cancelled, root, marshalAdvisory(t, advisoryDocument(snapshot.Digest)),
		snapshot); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled store = %v", err)
	}
	writeFixture(t, root, "openspec/changes/example/advisory", "a file, not a folder")
	if _, err := storeAdvisory(ctx, root, marshalAdvisory(t, advisoryDocument(snapshot.Digest)), snapshot); err == nil {
		t.Fatal("stored into a file")
	}
	if err := os.Remove(filepath.Join(root, "openspec", "changes", "example", "advisory")); err != nil {
		t.Fatal(err)
	}
	if _, err := currentAdvisory(root, "example", "implementation"); !errors.Is(err, errAdvisoryMissing) {
		t.Fatalf("missing advisory = %v", err)
	}
	if _, err := currentAdvisory(root, "missing", "implementation"); !errors.Is(err, errArchiveUnknownChange) {
		t.Fatalf("missing change = %v", err)
	}
	if raw := stampAdvisory([]byte(`[1]`), snapshot.Digest, AdvisoryRequester{Via: "cli"}); string(raw) != `[1]` {
		t.Fatalf("stamped list = %s", raw)
	}
	stamped := stampAdvisory([]byte(`{"generator":"x"}`), snapshot.Digest, AdvisoryRequester{Via: "cli"})
	if !strings.Contains(string(stamped), `"generator":"x"`) || !strings.Contains(string(stamped), snapshot.Digest) {
		t.Fatalf("stamped = %s", stamped)
	}
	failed := &AdvisoryFailedError{Reason: "it exited"}
	if failed.Error() != "the advisory command failed: it exited" {
		t.Fatalf("failure = %q", failed.Error())
	}
}

func TestRecordAdvisoryRefusesWhatItCannotBind(t *testing.T) {
	root := advisoryFixture(t)
	ctx := context.Background()
	record := func(request RecordAdvisoryRequest) error {
		request.Root, request.RequestedBy = root, AdvisoryRequester{Via: "cli"}
		_, err := RecordAdvisory(ctx, request)
		return err
	}
	var invalid *AdvisoryInvalidError
	if err := record(RecordAdvisoryRequest{Raw: []byte(`{"phase":"plan"}`)}); !errors.As(err, &invalid) ||
		!slices.Contains(problemKeys(invalid.Problems), "ADVISORY_SCHEMA change") {
		t.Fatalf("no change = %v", err)
	}
	if err := record(RecordAdvisoryRequest{Raw: []byte(`{}`), Change: "missing", Phase: "plan"}); !errors.Is(err,
		errArchiveUnknownChange) {
		t.Fatalf("unknown change = %v", err)
	}
	snapshot := wholeReview(t, root, reviewPhaseImplementation)
	raw := marshalAdvisory(t, advisoryDocument(snapshot.Digest))
	var conflict *ReviewConflict
	if err := record(RecordAdvisoryRequest{Raw: raw, ExpectedDigest: "sha256:old"}); !errors.As(err, &conflict) {
		t.Fatalf("stale displayed digest = %v", err)
	}
	stale := marshalAdvisory(t, advisoryDocument("sha256:"+strings.Repeat("0", 64)))
	if err := record(RecordAdvisoryRequest{Raw: stale}); !errors.As(err, &invalid) ||
		!slices.Equal(problemKeys(invalid.Problems), []string{"ADVISORY_STALE inputDigest"}) {
		t.Fatalf("stale advisory = %v", err)
	}
	if err := record(RecordAdvisoryRequest{
		Raw: raw, Change: "example", Phase: "implementation",
		ExpectedDigest: snapshot.Digest,
	}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(wholeReview(t, root, reviewPhaseImplementation).Advisory.Requirements,
		[]AdvisoryRequirement{{
			ID: advisoryRequirementID, Impact: "high",
			Reasons:     []string{"It returns stored data.", "A mistake loses values."},
			ReviewFocus: []string{"Check the return path."}, Paths: []string{"src/demo.mts"},
		}}) {
		t.Fatal("the recorded advisory is not the stored one")
	}
}
