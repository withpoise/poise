package stele

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPProjectRunLockHelper(t *testing.T) {
	root := os.Getenv("STELE_MCP_LOCK_HELPER_ROOT")
	if root == "" {
		return
	}
	release, err := lockProjectRun(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, _ = os.Stdout.WriteString("locked\n")
	_, _ = io.ReadAll(os.Stdin)
}

func TestMCPProjectRunLockExcludesAnotherProcess(t *testing.T) {
	root := reviewFixture(t)
	canonical, err := canonicalProjectRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(os.Args[0], "-test.run=^TestMCPProjectRunLockHelper$")
	command.Env = append(os.Environ(), "STELE_MCP_LOCK_HELPER_ROOT="+canonical)
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = command.Process.Kill()
		_ = command.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || line != "locked\n" {
		t.Fatalf("lock helper = %q, %v", line, err)
	}
	if release, lockErr := lockProjectRun(canonical); !errors.Is(lockErr, errRunInProgress) {
		if release != nil {
			release()
		}
		t.Fatalf("concurrent process lock error = %v", lockErr)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, runErr := backend.RunEvidence(context.Background(), mcpRunEvidenceInput{},
		func(string, float64, float64) {}); !errors.Is(runErr, errRunInProgress) {
		t.Fatalf("backend process lock error = %v", runErr)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatal(err)
	}
	release, err := lockProjectRun(canonical)
	if err != nil {
		t.Fatalf("released project lock remained held: %v", err)
	}
	release()
}

// @verifies scn.mcpreview.8dca64f10272.integration
func TestMCPCancellationStopsProcessTreeAndWritesNoPartialEvidence(t *testing.T) {
	root := reviewFixture(t)
	pidFile, marker := filepath.Join(root, "child.pid"), filepath.Join(root, "later-batch-ran")
	writeBlockingTest(t, root, "tests/e2e/value.test.mts", evidenceScenarioID+".e2e", "shows the value", pidFile)
	quoted, _ := json.Marshal(marker)
	writeFixture(t, root, "tests/value.test.mts", "import test from \"node:test\";\n"+
		"import { writeFileSync } from \"node:fs\";\n// @verifies "+evidenceScenarioID+".unit\n"+
		"void test(\"returns the value\", () => { writeFileSync("+string(quoted)+", \"yes\"); });\n")
	lspStoredEvidence(t, root, "passed", "an-older-digest")
	before, err := os.ReadFile(filepath.Join(root, defaultEvidencePath))
	if err != nil {
		t.Fatal(err)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	first := connectMCPOverPipes(t, backend, io.Discard)
	second := connectMCPOverPipes(t, backend, io.Discard)
	scope := ReviewScope{Kind: "change", ID: "example"}
	selection := ReviewSelection{ScenarioID: evidenceScenarioID}
	snapshot := toolSnapshot(t, callMCPTool(t, first, "stele_get_review", reviewToolArguments(scope, selection)))
	if snapshot.Actions[0].Kind != "run" {
		t.Fatalf("snapshot actions = %#v", snapshot.Actions)
	}
	arguments := map[string]any{
		"scope": scope, "selection": selection,
		"evidenceIds":    []string{evidenceScenarioID + ".unit", evidenceScenarioID + ".e2e"},
		"targets":        snapshot.Actions[0].Targets,
		"expectedDigest": snapshot.Digest,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct {
		result *mcp.CallToolResult
		err    error
	}, 1)
	go func() {
		result, callErr := first.CallTool(ctx, &mcp.CallToolParams{Name: "stele_run_evidence", Arguments: arguments})
		done <- struct {
			result *mcp.CallToolResult
			err    error
		}{result, callErr}
	}()
	var content []byte
	for range 1500 {
		content, _ = os.ReadFile(pidFile)
		if len(content) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	child, err := strconv.Atoi(string(content))
	if err != nil {
		cancel()
		t.Fatalf("blocking child did not start: %q", content)
	}
	concurrent := callMCPTool(t, second, "stele_run_evidence", arguments)
	if !concurrent.IsError {
		cancel()
		t.Fatalf("concurrent run succeeded: %#v", concurrent)
	}
	cancel()
	response := <-done
	if response.err == nil && (response.result == nil || !response.result.IsError) {
		t.Fatalf("cancelled call = result %#v, error %v", response.result, response.err)
	}
	if response.err != nil && !errors.Is(response.err, context.Canceled) {
		t.Fatalf("cancelled call error = %v", response.err)
	}
	if !processGone(child) {
		t.Fatalf("child process %d survived MCP cancellation", child)
	}
	if fileExists(marker) {
		t.Fatal("a later test batch started after cancellation")
	}
	after, err := os.ReadFile(filepath.Join(root, defaultEvidencePath))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("evidence changed after cancellation:\n%s", after)
	}
}

func TestMCPSuccessfulExactRunMergesEvidenceAndRefreshesSnapshot(t *testing.T) {
	root := reviewFixture(t)
	initial, err := changeReview(root, ReviewSelection{ScenarioID: evidenceScenarioID})
	if err != nil {
		t.Fatal(err)
	}
	e2eSelector := "shows the value"
	if err := writeJSON(filepath.Join(root, defaultEvidencePath), Evidence{
		SchemaVersion: evidenceSchemaVersion,
		InputDigest:   initial.Repository.InputDigest, Executions: []TestExecution{{
			Path:     "tests/e2e/value.test.mts",
			Selector: &e2eSelector, EvidenceIDs: []string{evidenceScenarioID + ".e2e"}, Outcome: "passed",
			InputDigest: initial.Repository.InputDigest,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	selection := ReviewSelection{ScenarioID: evidenceScenarioID}
	current, err := backend.GetReview(context.Background(), mcpReviewInput{
		Scope: ReviewScope{Kind: "change", ID: "example"}, Selection: selection,
	})
	if err != nil {
		t.Fatal(err)
	}
	var unit ReviewEvidence
	for _, evidence := range current.Implementation.Specifications[0].Requirements[0].Scenarios[0].Evidence {
		if evidence.Level == "unit" {
			unit = evidence
		}
	}
	if unit.Level != "unit" || len(unit.Actions) != 1 {
		t.Fatalf("unit action = %#v", unit)
	}
	updated, err := backend.RunEvidence(context.Background(), mcpRunEvidenceInput{
		Scope: ReviewScope{Kind: "change", ID: "example"}, Selection: selection,
		EvidenceIDs: unit.Actions[0].EvidenceIDs, Targets: unit.Actions[0].Targets, ExpectedDigest: current.Digest,
	}, func(string, float64, float64) {})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Digest == current.Digest {
		t.Fatal("successful execution did not refresh the review digest")
	}
	stored := storedEvidence(t, root)
	if executionOutcome(stored, "returns the value") != "passed" ||
		executionOutcome(stored, "shows the value") != "passed" {
		t.Fatalf("merged evidence = %#v", stored.Executions)
	}
}
