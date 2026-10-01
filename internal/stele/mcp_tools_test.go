package stele

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// @verifies scn.mcpreview.115edbb2130e.unit
func TestMCPRejectsPathsAndScopesOutsideConfiguredRoot(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	writeFixture(t, outside, "spec.md", "outside")
	link := filepath.Join(root, "openspec", "changes", "example", "specs", "outside.md")
	if err := os.Symlink(filepath.Join(outside, "spec.md"), link); err != nil {
		t.Fatal(err)
	}
	base := mcpReviewInput{Scope: ReviewScope{Kind: "change", ID: "example"}}
	tests := []struct {
		name  string
		input mcpReviewInput
	}{
		{
			"absolute path",
			mcpReviewInput{
				Scope:     base.Scope,
				Selection: ReviewSelection{Path: filepath.Join(outside, "spec.md")},
			},
		},
		{"parent path", mcpReviewInput{Scope: base.Scope, Selection: ReviewSelection{Path: "../../spec.md"}}},
		{
			"symlink path",
			mcpReviewInput{
				Scope: base.Scope,
				Selection: ReviewSelection{
					Path: "openspec/changes/example/specs/outside.md",
				},
			},
		},
		{"traversal scope", mcpReviewInput{Scope: ReviewScope{Kind: "change", ID: "../../outside"}}},
		{"wrong specs identity", mcpReviewInput{Scope: ReviewScope{Kind: "specs", ID: "example"}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := backend.GetReview(context.Background(), test.input); err == nil ||
				(!strings.Contains(err.Error(), "outside") && !strings.Contains(err.Error(), "invalid")) {
				t.Fatalf("error = %v", err)
			}
		})
	}
	if _, err := backend.GetReview(context.Background(), base); err != nil {
		t.Fatalf("configured project was rejected: %v", err)
	}
}

func TestMCPCompositionDoesNotFollowRepositorySymlinksOutsideRoot(t *testing.T) {
	tests := []struct {
		name     string
		relative string
		outside  string
		assert   func(*testing.T, ReviewSnapshotV1)
	}{
		{
			name: "specification", relative: "openspec/changes/example/specs/demo/spec.md", outside: evidenceSpec,
		},
		{
			name: "implementation", relative: "src/demo.mts",
			outside: "// @implements req.demo.aaaaaaaaaaaa\nexport const outsideSecret = 'SPEC_SOURCE_SECRET';\n",
			assert: func(t *testing.T, snapshot ReviewSnapshotV1) {
				t.Helper()
				if len(snapshot.Implementation.Specifications[0].Requirements[0].Implementations) != 0 {
					t.Fatal("outside implementation was included")
				}
			},
		},
		{
			name: "test", relative: "tests/value.test.mts",
			outside: "import test from 'node:test';\n// @verifies " + evidenceScenarioID +
				".unit\nvoid test('outside secret test', () => {});\n",
			assert: func(t *testing.T, snapshot ReviewSnapshotV1) {
				t.Helper()
				scenario := snapshot.Implementation.Specifications[0].Requirements[0].Scenarios[0]
				if len(scenario.Evidence[0].Tests) != 0 {
					t.Fatal("outside test was included")
				}
			},
		},
		{
			name: "plan", relative: changePlanPath,
			outside: `{"schemaVersion":2,"changeId":"example","scenarios":{` +
				`"scn.demo.bbbbbbbbbbbb":{"evidence":[{"id":"scn.demo.bbbbbbbbbbbb.unit",` +
				`"level":"unit","rationale":"PLAN_SECRET"}]}}}`,
			assert: func(t *testing.T, snapshot ReviewSnapshotV1) {
				t.Helper()
				scenario := snapshot.Implementation.Specifications[0].Requirements[0].Scenarios[0]
				for _, evidence := range scenario.Evidence {
					if evidence.Approval != "unplanned" || evidence.Placement != "" {
						t.Fatalf("outside plan was included: %#v", evidence)
					}
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := reviewFixture(t)
			outside := filepath.Join(t.TempDir(), filepath.Base(test.relative))
			if err := os.WriteFile(outside, []byte(test.outside), 0o600); err != nil {
				t.Fatal(err)
			}
			inside := filepath.Join(root, filepath.FromSlash(test.relative))
			if err := os.Remove(inside); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, inside); err != nil {
				t.Fatal(err)
			}
			backend, err := newDiskMCPReviewBackend(root)
			if err != nil {
				t.Fatal(err)
			}
			if test.name == "plan" && backend.files.isFile(inside) {
				t.Fatal("rooted repository files accepted an outside plan symlink")
			}
			snapshot, err := backend.GetReview(context.Background(), mcpReviewInput{
				Scope: ReviewScope{Kind: "change", ID: "example"},
			})
			if test.name == "specification" {
				if err == nil || !strings.Contains(err.Error(), "no delta specs") {
					t.Fatalf("outside specification error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			content, _ := json.Marshal(snapshot)
			if strings.Contains(string(content), "SECRET") || strings.Contains(string(content), "outside secret") {
				t.Fatalf("snapshot disclosed outside content: %s", content)
			}
			if test.assert != nil {
				test.assert(t, snapshot)
			}
		})
	}
}

func TestMCPListsChangesWithNestedCapabilities(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, "openspec/changes/nested/specs/platform/auth/spec.md", strings.ReplaceAll(
		evidenceSpec, "req.demo.aaaaaaaaaaaa", "req.nested.111111111111"))
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	reviews, err := backend.ListReviews(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, review := range reviews {
		if review.Scope == (ReviewScope{Kind: "change", ID: "nested"}) {
			return
		}
	}
	t.Fatalf("nested capability change was not listed: %#v", reviews)
}

func TestMCPRunAndApprovalReturnCurrentDigestOnStaleSnapshot(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		run  func(ReviewSnapshotV1) error
	}{
		{"run", func(snapshot ReviewSnapshotV1) error {
			action := snapshot.Actions[0]
			_, runErr := backend.RunEvidence(context.Background(), mcpRunEvidenceInput{
				Scope: snapshot.Scope, Selection: snapshot.Selection, EvidenceIDs: action.EvidenceIDs,
				Targets: action.Targets, ExpectedDigest: snapshot.Digest,
			}, func(string, float64, float64) {})
			return runErr
		}},
		{"approve", func(snapshot ReviewSnapshotV1) error {
			_, approveErr := backend.ApprovePlan(context.Background(), mcpApprovePlanInput{
				Scope: snapshot.Scope, Selection: snapshot.Selection,
				EvidenceIDs: []string{otherScenarioID + ".unit"}, Reviewer: "Jens",
				ExpectedDigest: snapshot.Digest,
			})
			return approveErr
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			selection := ReviewSelection{ScenarioID: evidenceScenarioID}
			if test.name == "approve" {
				selection = ReviewSelection{ScenarioID: otherScenarioID}
			}
			current, getErr := backend.GetReview(context.Background(), mcpReviewInput{
				Scope: ReviewScope{Kind: "change", ID: "example"}, Selection: selection,
			})
			if getErr != nil {
				t.Fatal(getErr)
			}
			writeFixture(t, root, "src/demo.mts", readTestFile(t, root, "src/demo.mts")+"// changed\n")
			staleErr := test.run(current)
			var conflict *ReviewConflict
			if !errors.As(staleErr, &conflict) || conflict.CurrentDigest == "" ||
				conflict.CurrentDigest == current.Digest {
				t.Fatalf("stale error = %#v", staleErr)
			}
		})
	}
}

func mcpRealBackend(t *testing.T, root string) (*diskMCPReviewBackend, *mcp.ClientSession) {
	t.Helper()
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	return backend, connectMCPOverPipes(t, backend, io.Discard)
}

func toolSnapshot(t *testing.T, result *mcp.CallToolResult) ReviewSnapshotV1 {
	t.Helper()
	if result.IsError {
		t.Fatalf("tool failed: %#v", result)
	}
	snapshot, err := mcpResultSnapshot(result)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func reviewToolArguments(scope ReviewScope, selection ReviewSelection) map[string]any {
	return map[string]any{"scope": scope, "selection": selection}
}

// @verifies scn.mcpreview.a600bdb6097f.integration
// @verifies scn.mcpreview.98143b94daa2.unit
func TestMCPApprovesOnlySelectedEntriesAndKeepsHumanReviewSeparate(t *testing.T) {
	root := planReviewFixture(t)
	_, session := mcpRealBackend(t, root)
	scope := ReviewScope{Kind: "change", ID: "example"}
	arguments := map[string]any{"phase": reviewPhasePlan, "scope": scope}
	current := toolSnapshot(t, callMCPTool(t, session, "stele_get_review", arguments))
	selected := []string{evidenceScenarioID + ".e2e", otherScenarioID + ".unit"}
	updated := toolSnapshot(t, callMCPTool(t, session, "stele_approve_plan", map[string]any{
		"phase": reviewPhasePlan, "scope": scope, "evidenceIds": selected,
		"reviewer": "Jens", "expectedDigest": current.Digest,
	}))
	states := make(map[string]string)
	for _, item := range updated.Plan.Entries {
		states[item.EvidenceID] = item.Approval
		if slices.Contains(selected, item.EvidenceID) &&
			(item.ApprovalRecord == nil || item.ApprovalRecord.Via != "mcp-ui" ||
				item.ApprovalRecord.Approver != "Jens") {
			t.Fatalf("selected entry = %#v", item)
		}
	}
	if states[selected[0]] != "approved" || states[selected[1]] != "approved" ||
		states["scn.demo.eeeeeeeeeeee.unit"] != "unapproved" || states[evidenceScenarioID+".unit"] != "approved" {
		t.Fatalf("entry states = %#v", states)
	}
	if entries := planEntries(t, root, otherScenarioID); entries[0].Approval == nil ||
		entries[0].Approval.Via != "mcp-ui" {
		t.Fatalf("stored approval = %#v", entries)
	}
	if updated.Status.HumanReview != "not-reviewed" || updated.HumanReview.Decision != nil ||
		fileExists(filepath.Join(root, defaultReviewRecordPath)) {
		t.Fatalf("plan approval implied human review: %#v", updated.HumanReview)
	}
	implementation := toolSnapshot(t, callMCPTool(t, session, "stele_get_review",
		reviewToolArguments(scope, ReviewSelection{})))
	if implementation.HumanReview.Status != "not-reviewed" {
		t.Fatalf("implementation review = %#v", implementation.HumanReview)
	}
}

// @verifies scn.mcpreview.10395bd2b780.integration
func TestMCPRequestChangesLeavesVerificationPlanUntouched(t *testing.T) {
	root := reviewFixture(t)
	_, session := mcpRealBackend(t, root)
	scope := ReviewScope{Kind: "change", ID: "example"}
	selection := ReviewSelection{ScenarioID: otherScenarioID}
	current := toolSnapshot(t, callMCPTool(t, session, "stele_get_review", reviewToolArguments(scope, selection)))
	before := readTestFile(t, root, changePlanPath)
	updated := toolSnapshot(t, callMCPTool(t, session, "stele_record_review", map[string]any{
		"scope": scope, "selection": selection, "reviewer": "Jens", "decision": "changes-requested",
		"note": "Please cover the error state", "expectedDigest": current.Digest,
	}))
	if updated.HumanReview.Status != "changes-requested" || updated.HumanReview.Decision == nil ||
		updated.HumanReview.Decision.Note != "Please cover the error state" {
		t.Fatalf("human review = %#v", updated.HumanReview)
	}
	if after := readTestFile(t, root, changePlanPath); after != before {
		t.Fatal("requesting changes modified the verification plan")
	}
}

// @verifies scn.mcpreview.cc87184ed9de.integration
func TestMCPRefusesSecondClientActionAfterSnapshotChanges(t *testing.T) {
	root := reviewFixture(t)
	_, first := mcpRealBackend(t, root)
	_, second := mcpRealBackend(t, root)
	scope := ReviewScope{Kind: "change", ID: "example"}
	selection := ReviewSelection{ScenarioID: otherScenarioID}
	arguments := reviewToolArguments(scope, selection)
	one := toolSnapshot(t, callMCPTool(t, first, "stele_get_review", arguments))
	two := toolSnapshot(t, callMCPTool(t, second, "stele_get_review", arguments))
	if one.Digest != two.Digest {
		t.Fatalf("clients saw different snapshots: %s %s", one.Digest, two.Digest)
	}
	toolSnapshot(t, callMCPTool(t, first, "stele_approve_plan", map[string]any{
		"scope": scope, "selection": selection, "evidenceIds": []string{otherScenarioID + ".unit"},
		"reviewer": "First", "expectedDigest": one.Digest,
	}))
	result := callMCPTool(t, second, "stele_record_review", map[string]any{
		"scope": scope, "selection": selection, "reviewer": "Second", "decision": "approved",
		"expectedDigest": two.Digest,
	})
	if !result.IsError {
		t.Fatalf("stale action succeeded: %#v", result)
	}
	content, _ := json.Marshal(result.StructuredContent)
	var conflict map[string]any
	_ = json.Unmarshal(content, &conflict)
	if conflict["code"] != "stale-snapshot" || conflict["currentDigest"] == "" ||
		conflict["currentDigest"] == two.Digest {
		t.Fatalf("conflict = %#v", conflict)
	}
	if fileExists(filepath.Join(root, defaultReviewRecordPath)) {
		t.Fatal("stale action wrote a review decision")
	}
}

func TestMCPReviewerAndEvidenceValidationHappenBeforeMutation(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	input := mcpReviewInput{
		Scope:     ReviewScope{Kind: "change", ID: "example"},
		Selection: ReviewSelection{ScenarioID: otherScenarioID},
	}
	snapshot, err := backend.GetReview(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	before := readTestFile(t, root, changePlanPath)
	_, err = backend.ApprovePlan(context.Background(), mcpApprovePlanInput{
		Scope:     input.Scope,
		Selection: input.Selection, EvidenceIDs: []string{evidenceScenarioID + ".unit"}, Reviewer: "Jens",
		ExpectedDigest: snapshot.Digest,
	})
	if err == nil || !strings.Contains(err.Error(), "not a pending entry of the displayed review") {
		t.Fatalf("outside evidence error = %v", err)
	}
	_, err = backend.RecordReview(context.Background(), mcpRecordReviewInput{
		Scope:     input.Scope,
		Selection: input.Selection, Reviewer: "\n", Decision: "approved", ExpectedDigest: snapshot.Digest,
	})
	if err == nil || !strings.Contains(err.Error(), "reviewer") {
		t.Fatalf("reviewer error = %v", err)
	}
	if after := readTestFile(t, root, changePlanPath); after != before ||
		fileExists(filepath.Join(root, defaultReviewRecordPath)) {
		t.Fatal("invalid mutation changed project state")
	}
}

func TestMCPCurrentDigestErrorCarriesRefreshState(t *testing.T) {
	result := mcpErrorResult(&ReviewConflict{CurrentDigest: "sha256:" + strings.Repeat("c", 64)})
	if !result.IsError {
		t.Fatal("conflict result is not an error")
	}
	var payload map[string]any
	content, _ := json.Marshal(result.StructuredContent)
	if err := json.Unmarshal(content, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["code"] != "stale-snapshot" || payload["currentDigest"] == nil {
		t.Fatalf("payload = %#v", payload)
	}
}

// @verifies scn.planapproval.fb2ae0af0b16.unit
func TestMCPPlanApprovalIsRefusedInAHumanOnlyProject(t *testing.T) {
	root := planReviewFixture(t)
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	before := readTestFile(t, root, changePlanPath)
	_, session := mcpRealBackend(t, root)
	scope := ReviewScope{Kind: "change", ID: "example"}
	current := toolSnapshot(t, callMCPTool(t, session, "stele_get_review",
		map[string]any{"phase": reviewPhasePlan, "scope": scope}))
	result := callMCPTool(t, session, "stele_approve_plan", map[string]any{
		"phase": reviewPhasePlan, "scope": scope, "evidenceIds": []string{otherScenarioID + ".unit"},
		"reviewer": "Jens", "expectedDigest": current.Digest,
	})
	text := ""
	for _, content := range result.Content {
		if item, ok := content.(*mcp.TextContent); ok {
			text += item.Text
		}
	}
	if !result.IsError || !strings.Contains(text, "requires a human to approve") {
		t.Fatalf("result = %#v, %q", result, text)
	}
	if readTestFile(t, root, changePlanPath) != before {
		t.Fatal("a refused MCP approval changed the plan")
	}
}

// mcpPayload is a tool result's structured content as JSON fields.
func mcpPayload(t *testing.T, result *mcp.CallToolResult) map[string]json.RawMessage {
	t.Helper()
	content, _ := json.Marshal(result.StructuredContent)
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(content, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

// @verifies scn.advisoryreview.804c31bb65d1.unit
func TestMCPRecordsAnAdvisoryForTheDisplayedDigest(t *testing.T) {
	fixedAdvisoryTime(t)
	root := advisoryFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	session := connectMCPOverPipes(t, backend, io.Discard)
	digest := wholeReview(t, root, reviewPhaseImplementation).Digest
	call := func(digest string, document map[string]any) *mcp.CallToolResult {
		return callMCPTool(t, session, "stele_record_advisory", map[string]any{
			"change": "example", "phase": "implementation", "digest": digest, "advisory": document,
		})
	}
	result := call(digest, advisoryDocument(digest))
	var advisory ReviewAdvisory
	content, _ := json.Marshal(result.StructuredContent)
	if result.IsError || json.Unmarshal(content, &advisory) != nil || advisory.State != advisoryStateCurrent ||
		advisory.Generator.RequestedBy != (AdvisoryRequester{Via: "mcp"}) {
		t.Fatalf("record = %s", content)
	}
	stored := readTestFile(t, root, advisoryRelativePath("example", "implementation"))
	stale := call("sha256:"+strings.Repeat("0", 64), advisoryDocument(digest))
	if !stale.IsError || string(mcpPayload(t, stale)["code"]) != `"stale-snapshot"` ||
		string(mcpPayload(t, stale)["currentDigest"]) != `"`+digest+`"` {
		t.Fatalf("stale = %#v", stale.StructuredContent)
	}
	document := advisoryDocument(digest)
	advisoryPart(t, document, "overview")["summary"] = "[link](https://example.com)"
	invalid := call(digest, document)
	if !invalid.IsError || string(mcpPayload(t, invalid)["code"]) != `"invalid-advisory"` ||
		!strings.Contains(string(mcpPayload(t, invalid)["problems"]), "ADVISORY_MARKDOWN") {
		t.Fatalf("invalid = %#v", invalid.StructuredContent)
	}
	missing := callMCPTool(t, session, "stele_record_advisory", map[string]any{
		"change": "example", "phase": "implementation", "advisory": advisoryDocument(digest),
	})
	if !missing.IsError || !strings.Contains(mcpResultText(t, missing), "needs the digest") {
		t.Fatalf("missing digest = %#v", missing.StructuredContent)
	}
	if readTestFile(t, root, advisoryRelativePath("example", "implementation")) != stored {
		t.Fatal("a refused MCP record changed the stored advisory")
	}
}
