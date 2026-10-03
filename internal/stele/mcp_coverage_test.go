package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPBackendConstructionRejectsInvalidProjects(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	file := filepath.Join(t.TempDir(), "project.txt")
	if err := os.WriteFile(file, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		root string
		want string
	}{
		{name: "empty root", want: "explicit --root"},
		{name: "missing root", root: missing, want: "resolve MCP project root"},
		{name: "file root", root: file, want: "not a directory"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := newDiskMCPReviewBackend(test.root)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("newDiskMCPReviewBackend(%q) error = %v", test.root, err)
			}
		})
	}

	invalidConfig := reviewFixture(t)
	writeFixture(t, invalidConfig, "stele.config.json", "{")
	if _, err := newDiskMCPReviewBackend(invalidConfig); err == nil ||
		!strings.Contains(err.Error(), "invalid stele.config.json") {
		t.Fatalf("invalid configuration error = %v", err)
	}

	unsupported := reviewFixture(t)
	writeFixture(t, unsupported, "stele.config.json", `{"adapter":"unsupported"}`)
	if _, err := newDiskMCPReviewBackend(unsupported); err == nil ||
		!strings.Contains(err.Error(), "unsupported adapter") {
		t.Fatalf("unsupported adapter error = %v", err)
	}
}

func TestMCPRootedFilesRejectEscapesAndBrokenPaths(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := newRootedDiskFiles(missing); err == nil {
		t.Fatal("missing root was accepted")
	}
	root := t.TempDir()
	files, err := newRootedDiskFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(root, "broken")
	if err := os.Symlink(filepath.Join(root, "missing"), broken); err != nil {
		t.Fatal(err)
	}
	outsideLink := filepath.Join(root, "outside")
	if err := os.Symlink(outside, outsideLink); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{outside, broken, outsideLink} {
		if _, err := files.resolve(path); err == nil {
			t.Fatalf("resolve(%q) succeeded", path)
		}
		if files.isFile(path) {
			t.Fatalf("isFile(%q) = true", path)
		}
	}
	if got := files.walk(outside, func(string) bool { return true }); got != nil {
		t.Fatalf("outside walk = %#v", got)
	}
	regular, directories := files.children(outside)
	if regular != nil || directories != nil {
		t.Fatalf("outside children = %#v, %#v", regular, directories)
	}

	directory := filepath.Join(files.root, "content")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "regular.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(directory, "escaped.txt")); err != nil {
		t.Fatal(err)
	}
	regular, directories = files.children(directory)
	if len(regular) != 1 || regular[0] != "regular.txt" || len(directories) != 0 {
		t.Fatalf("confined children = %#v, %#v", regular, directories)
	}
}

func TestMCPValidatesScopeSelectionAndReviewContext(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := backend.ListReviews(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled list error = %v", err)
	}
	if _, err := backend.GetReview(cancelled, mcpReviewInput{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled get error = %v", err)
	}

	invalidInputs := []mcpReviewInput{
		{Scope: ReviewScope{Kind: "unknown", ID: "example"}},
		{Scope: ReviewScope{Kind: "change", ID: "."}},
		{Scope: ReviewScope{Kind: "change", ID: "nested/change"}},
		{Scope: ReviewScope{Kind: "change", ID: "example"}, Selection: ReviewSelection{Path: "missing.md"}},
	}
	for _, input := range invalidInputs {
		if _, err := backend.GetReview(context.Background(), input); err == nil {
			t.Fatalf("invalid input succeeded: %#v", input)
		}
	}
}

func TestMCPRejectsInexactRunsAndInvalidMutations(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	input := mcpReviewInput{
		Scope:     ReviewScope{Kind: "change", ID: "example"},
		Selection: ReviewSelection{ScenarioID: evidenceScenarioID},
	}
	snapshot, err := backend.GetReview(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	action := snapshot.Actions[0]
	run := func(evidenceIDs []string, targets []ReviewRunTarget, digest string) error {
		_, runErr := backend.RunEvidence(context.Background(), mcpRunEvidenceInput{
			Scope: input.Scope, Selection: input.Selection, EvidenceIDs: evidenceIDs,
			Targets: targets, ExpectedDigest: digest,
		}, func(string, float64, float64) {})
		return runErr
	}
	tests := []struct {
		name        string
		evidenceIDs []string
		targets     []ReviewRunTarget
		digest      string
		want        string
	}{
		{name: "missing digest", evidenceIDs: action.EvidenceIDs, targets: action.Targets, want: "expectedDigest"},
		{name: "missing evidence", targets: action.Targets, digest: snapshot.Digest, want: "evidence IDs and targets"},
		{
			name: "unknown evidence", evidenceIDs: []string{"unknown.unit"}, targets: action.Targets,
			digest: snapshot.Digest, want: "do not match a run action",
		},
		{
			name: "duplicate evidence", evidenceIDs: []string{action.EvidenceIDs[0], action.EvidenceIDs[0]},
			targets: action.Targets, digest: snapshot.Digest, want: "do not match a run action",
		},
		{
			name: "missing targets", evidenceIDs: action.EvidenceIDs, digest: snapshot.Digest,
			want: "evidence IDs and targets",
		},
		{
			name: "changed targets", evidenceIDs: action.EvidenceIDs,
			targets: []ReviewRunTarget{{Path: "tests/other.test.mts"}}, digest: snapshot.Digest,
			want: "do not match a run action",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := run(test.evidenceIDs, test.targets, test.digest); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("run error = %v", err)
			}
		})
	}

	backend.runs.Lock()
	if err := run(action.EvidenceIDs, action.Targets, snapshot.Digest); !errors.Is(err, errRunInProgress) {
		t.Fatalf("concurrent run error = %v", err)
	}
	backend.runs.Unlock()
	if err := runWithInput(backend, mcpRunEvidenceInput{
		Scope: ReviewScope{Kind: "unknown", ID: "example"}, ExpectedDigest: snapshot.Digest,
	}); err == nil {
		t.Fatal("run with an invalid scope succeeded")
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := backend.ApprovePlan(cancelled, mcpApprovePlanInput{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled approval error = %v", err)
	}
	if _, err := backend.RecordReview(cancelled, mcpRecordReviewInput{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled review error = %v", err)
	}
	if _, err := backend.ApprovePlan(context.Background(), mcpApprovePlanInput{
		Scope: input.Scope, Reviewer: "\n",
	}); err == nil || !strings.Contains(err.Error(), "reviewer") {
		t.Fatalf("invalid approval reviewer error = %v", err)
	}
	if _, err := backend.ApprovePlan(context.Background(), mcpApprovePlanInput{
		Scope: ReviewScope{Kind: "unknown", ID: "example"}, Reviewer: "Jens",
	}); err == nil || !strings.Contains(err.Error(), "unknown review scope") {
		t.Fatalf("invalid approval scope error = %v", err)
	}
	if _, err := backend.RecordReview(context.Background(), mcpRecordReviewInput{
		Scope: input.Scope, Reviewer: "Jens", Decision: "changes-requested",
	}); err == nil || !strings.Contains(err.Error(), "review note") {
		t.Fatalf("missing review note error = %v", err)
	}
}

func runWithInput(backend *diskMCPReviewBackend, input mcpRunEvidenceInput) error {
	_, err := backend.RunEvidence(context.Background(), input, func(string, float64, float64) {})
	return err
}

func TestMCPApprovalSurfacesPlanWriteFailure(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	plan := filepath.Join(root, filepath.FromSlash(changePlanPath))
	if err := os.Remove(plan); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(plan, 0o755); err != nil {
		t.Fatal(err)
	}
	selection := ReviewSelection{ScenarioID: evidenceScenarioID}
	current, err := backend.GetReview(context.Background(), mcpReviewInput{
		Scope: ReviewScope{Kind: "change", ID: "example"}, Selection: selection,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = backend.ApprovePlan(context.Background(), mcpApprovePlanInput{
		Scope: current.Scope, Selection: selection, EvidenceIDs: []string{evidenceScenarioID + ".unit"},
		Reviewer: "Jens", ExpectedDigest: current.Digest,
	})
	if err == nil {
		t.Fatal("approval unexpectedly replaced a directory with a plan")
	}
}

func TestMCPVerificationScopeAndReviewerValidation(t *testing.T) {
	root := reviewFixture(t)
	canonical, err := canonicalProjectRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	files, err := newRootedDiskFiles(canonical)
	if err != nil {
		t.Fatal(err)
	}
	requests := []struct {
		request ReviewRequest
		want    string
	}{
		{request: ReviewRequest{Scope: ReviewScope{Kind: "change"}}, want: "change ID is required"},
		{request: ReviewRequest{Scope: ReviewScope{Kind: "other"}}, want: "unknown review scope"},
		{request: ReviewRequest{Phase: "later", Scope: ReviewScope{Kind: "specs"}}, want: "unknown review phase"},
		{request: ReviewRequest{Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "specs"}}, want: "needs a change"},
	}
	for _, test := range requests {
		if _, err := normalizeReviewRequest(test.request); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("request %#v error = %v", test.request, err)
		}
	}
	for _, scope := range []ReviewScope{{Kind: "change", ID: "example"}, {Kind: "specs", ID: "specs"}} {
		if _, err := reviewVerificationScope(canonical, files, scope); err != nil {
			t.Fatalf("scope %#v error = %v", scope, err)
		}
	}
	writeFixture(t, canonical, "stele.config.json", "{")
	if _, err := reviewVerificationScope(canonical, files, ReviewScope{Kind: "change", ID: "example"}); err == nil {
		t.Fatal("invalid configuration was accepted")
	}
	writeFixture(t, canonical, "stele.config.json", `{"adapter":"unsupported"}`)
	if _, err := reviewVerificationScope(canonical, files, ReviewScope{Kind: "change", ID: "example"}); err == nil {
		t.Fatal("unsupported adapter was accepted")
	}

	invalidReviewers := []struct {
		reviewer string
		want     string
	}{
		{reviewer: " ", want: "required"},
		{reviewer: strings.Repeat("x", 201), want: "at most 200"},
		{reviewer: "first\nsecond", want: "one line"},
	}
	for _, test := range invalidReviewers {
		if err := validateReviewer(test.reviewer); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Fatalf("reviewer error = %v", err)
		}
	}
	if err := validateReviewer(" Jens "); err != nil {
		t.Fatal(err)
	}
}

func TestMCPProtocolRejectsMalformedInputsForEveryTool(t *testing.T) {
	session := connectMCPOverPipes(t, &fakeMCPBackend{}, io.Discard)
	for _, name := range mcpReviewToolNames {
		result := callMCPTool(t, session, name, map[string]any{"unexpected": true})
		if !result.IsError {
			t.Fatalf("%s accepted malformed input: %#v", name, result)
		}
	}
}

func TestMCPProtocolSurfacesBackendErrors(t *testing.T) {
	backendErr := errors.New("backend unavailable")
	session := connectMCPOverPipes(t, &fakeMCPBackend{err: backendErr}, io.Discard)
	scope := map[string]any{"kind": "change", "id": "example"}
	selection := map[string]any{}
	digest := "sha256:" + strings.Repeat("a", 64)
	arguments := map[string]any{
		"stele_list_reviews": map[string]any{},
		"stele_get_review":   map[string]any{"scope": scope, "selection": selection},
		"stele_open_review":  map[string]any{"scope": scope, "selection": selection},
		"stele_get_project":  map[string]any{},
		"stele_run_evidence": map[string]any{
			"scope": scope, "selection": selection, "evidenceIds": []string{"example.unit"},
			"targets": []map[string]any{{"path": "tests/example.test.mts"}}, "expectedDigest": digest,
		},
		"stele_approve_plan": map[string]any{
			"scope": scope, "selection": selection, "evidenceIds": []string{"example.unit"},
			"reviewer": "Jens", "expectedDigest": digest,
		},
		"stele_record_review": map[string]any{
			"scope": scope, "selection": selection, "reviewer": "Jens", "decision": "approved",
			"expectedDigest": digest,
		},
		"stele_record_advisory": map[string]any{
			"change": "example", "phase": "implementation", "digest": digest, "advisory": map[string]any{},
		},
		"stele_list_events":   map[string]any{},
		"stele_list_requests": map[string]any{},
		"stele_claim_request": map[string]any{"request": "x", "claimant": "claude-code"},
		"stele_answer_request": map[string]any{
			"request": "x", "claimant": "claude-code", "state": "done",
			"summary": "x",
		},
	}
	for _, name := range mcpReviewToolNames {
		result := callMCPTool(t, session, name, arguments[name])
		want := backendErr.Error()
		if strings.Contains(name, "event") || strings.Contains(name, "request") {
			want = errMCPNoProject.Error()
		}
		if !result.IsError || !strings.Contains(mcpResultText(t, result), want) {
			t.Fatalf("%s result = %#v", name, result)
		}
	}
}

func TestMCPEncodingAndCommandErrors(t *testing.T) {
	var decoded map[string]any
	for _, raw := range []json.RawMessage{nil, json.RawMessage(`{} {}`), json.RawMessage(`{} !`)} {
		err := decodeMCPInput(raw, &decoded)
		if raw == nil && err != nil {
			t.Fatalf("empty input error = %v", err)
		}
		if raw != nil && err == nil {
			t.Fatalf("trailing input %q succeeded", raw)
		}
	}
	for _, test := range []struct {
		arguments []string
		want      string
	}{
		{arguments: []string{"--unknown"}, want: "flag provided but not defined"},
		{arguments: []string{"extra"}, want: "does not accept positional"},
		{want: "explicit --root"},
	} {
		var stderr bytes.Buffer
		if code := mcpCommand(test.arguments, strings.NewReader(""), io.Discard, &stderr); code == 0 ||
			!strings.Contains(stderr.String(), test.want) {
			t.Fatalf("mcpCommand(%q) = %d, %q", test.arguments, code, stderr.String())
		}
	}
	root := reviewFixture(t)
	var stderr bytes.Buffer
	if code := mcpCommand([]string{"--root", root}, strings.NewReader(""), io.Discard, &stderr); code != 0 {
		t.Fatalf("closed-input MCP command = %d, %q", code, stderr.String())
	}
	stderr.Reset()
	if code := mcpCommand([]string{"--root", root}, errorReader{}, io.Discard, &stderr); code == 0 ||
		!strings.Contains(stderr.String(), "read MCP") {
		t.Fatalf("failed-input MCP command = %d, %q", code, stderr.String())
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("read MCP transport") }

func mcpResultText(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	if len(result.Content) != 1 {
		t.Fatalf("result content = %#v", result.Content)
	}
	content, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("result content = %#v", result.Content[0])
	}
	return content.Text
}
