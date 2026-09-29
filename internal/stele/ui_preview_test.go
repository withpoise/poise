package stele

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// previewFixture is the fixture with the synthetic adapter and its flow
// inventory discovered, but no mapping approved.
func previewFixture(t *testing.T) string {
	t.Helper()
	root := uiFixture(t)
	withSyntheticAdapter(t, root, "")
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiFlowScope: flowMembers()})
	if code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout"); code != 0 {
		t.Fatalf("discover = %d\n%s%s", code, stdout, stderr)
	}
	return root
}

// withComponentScope adds the design-system component set, without an
// inventory, to the fixture's plan.
func withComponentScope(t *testing.T, root string) {
	t.Helper()
	plan := readUIPlanFile(t, root)
	plan.Scopes = append(plan.Scopes, componentScope(root))
	writeUIPlan(t, root, plan)
	writeFixture(t, root, "src/components.mts", "// @presents "+uiComponentScope+"\nexport function button() {}\n")
	writeFixture(t, root, "tests/components.test.mts", "import test from \"node:test\";\n"+
		"// @captures "+uiComponentScope+"\nvoid test(\"component captures\", () => {});\n")
}

// storePreviews stores a current matching preview for every capture of the
// flow scope's current inventory.
func storePreviews(t *testing.T, root string) {
	t.Helper()
	_, model := uiContext(t, root)
	state := model.scopes[uiFlowScope]
	stored := make([]UiStoredCapture, 0)
	for _, capture := range requiredCaptures(state.scope, state.current) {
		result := matchedResult(t, root, state, capture)
		result.InventoryDigest = state.current.Digest
		stored = append(stored, result)
	}
	if err := writeUIResultsFile(root, uiPreviewResultsPath, stored); err != nil {
		t.Fatal(err)
	}
}

// previewStates maps each judged preview of the flow scope to its state.
func previewStates(t *testing.T, root string) map[string]string {
	t.Helper()
	_, model := uiContext(t, root)
	states := make(map[string]string)
	for _, preview := range model.scopes[uiFlowScope].previews {
		states[preview.capture.ID] = preview.state
	}
	return states
}

// @verifies scn.uiverification.fd486743fca9.integration
func TestUIPreviewCapturesAPendingMapping(t *testing.T) {
	root := previewFixture(t)
	code, stdout, stderr := runUI(t, root, "capture", "--preview", "--change", "checkout")
	if code != 0 || !strings.HasPrefix(stdout, "stele "+Version+" · ui capture --preview · change checkout\n"+
		"Preview of current inventories, stored in artifacts/ui/preview/results.json; it never counts toward "+
		"the UI verdict or approves a mapping.\n") ||
		!strings.Contains(stdout, "  ✓ passed       preview "+cartRender+"\n") {
		t.Fatalf("preview = %d\n%s%s", code, stdout, stderr)
	}
	calls := adapterCalls(t, root)
	if !strings.HasPrefix(calls[len(calls)-1], "capture artifacts/ui/preview/requests/") {
		t.Fatalf("adapter calls = %v", calls)
	}
	var request UiAdapterRequestV1
	mustJSONUnmarshal(t, readTestFile(t, root, lineAfter(stdout, "Request: ")), &request)
	_, model := uiContext(t, root)
	state := model.scopes[uiFlowScope]
	if !request.Preview || state.approval != "pending" || request.Scopes[0].InventoryDigest != state.current.Digest ||
		!strings.HasPrefix(request.OutputDir, "artifacts/ui/preview/captures/") ||
		!strings.HasPrefix(request.Result, "artifacts/ui/preview/results/") {
		t.Fatalf("preview request = %#v", request)
	}
	want := captureIDs(requiredCaptures(state.scope, state.current))
	got := make([]string, 0, len(request.Captures))
	for _, capture := range request.Captures {
		got = append(got, capture.ID)
		if capture.InventoryDigest != state.current.Digest || capture.InputDigest != state.input {
			t.Fatalf("preview capture = %#v", capture)
		}
	}
	slices.Sort(want)
	if !slices.Equal(got, want) || len(got) != 7 {
		t.Fatalf("preview captures = %v, want %v", got, want)
	}
	if results := readUIResultsFile(diskFiles{}, root, uiPreviewResultsPath); len(results) != 7 {
		t.Fatalf("stored previews = %d", len(results))
	}
	for _, preview := range state.previews {
		if preview.state != "passed" || !strings.HasPrefix(preview.result.MappingDigest, "sha256:") {
			t.Fatalf("preview %s = %s %#v", preview.capture.ID, preview.state, preview.findings)
		}
	}
	// A plain request never carries the field.
	if content := readTestFile(t, root, lineAfter(stdout, "Request: ")); !strings.Contains(content, `"preview": true`) {
		t.Fatalf("preview request file:\n%s", content)
	}
	for _, name := range mustReadDir(t, root, "artifacts/ui/requests") {
		if strings.Contains(readTestFile(t, root, "artifacts/ui/requests/"+name), `"preview"`) {
			t.Fatalf("request %s carries the preview field", name)
		}
	}
	// JSON names the preview; a member selection previews only that member.
	code, stdout, _ = runUI(t, root, "capture", "--preview", "--change", "checkout", uiFlowScope+".cart", "--json")
	var result uiServiceResult
	mustJSONUnmarshal(t, stdout, &result)
	if code != 0 || !result.Preview || !result.Passed || len(result.Outcomes) != 2 || result.Skipped != nil ||
		!strings.Contains(stdout, `"preview": true`) {
		t.Fatalf("member preview = %d\n%s", code, stdout)
	}
	// A difference fails the preview and the command.
	writeFixture(t, root, "adapter-mode.txt", "mismatched")
	if code, stdout, _ := runUI(t, root, "capture", "--preview", "--change", "checkout", cartRender); code != 1 ||
		!strings.Contains(stdout, "✗ failed       preview "+cartRender+" — UI_RESULT_MISMATCHED") {
		t.Fatalf("mismatched preview = %d\n%s", code, stdout)
	}
	// --preview belongs to ui capture only.
	for _, command := range []string{"discover", "show", "approve", "ids"} {
		if code, _, stderr := runUI(t, root, command, "--preview", "--change", "checkout"); code != 2 ||
			!strings.Contains(stderr, "flag provided but not defined: -preview") {
			t.Fatalf("ui %s --preview = %d %s", command, code, stderr)
		}
	}
}

func mustReadDir(t *testing.T, root, relative string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// @verifies scn.uiverification.591571e21987.integration
func TestUIPreviewLeavesVerdictsAndApprovalsUnchanged(t *testing.T) {
	root := previewFixture(t)
	evidence := passingEvidence(t, root)
	before := verifyUI(t, root, "implementation", evidence)
	plan := readTestFile(t, root, uiPlanPath)
	inventory := readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json")
	if code, stdout, stderr := runUI(t, root, "capture", "--preview", "--change", "checkout"); code != 0 {
		t.Fatalf("preview = %d\n%s%s", code, stdout, stderr)
	}
	after := verifyUI(t, root, "implementation", passingEvidence(t, root))
	if after.Verdicts.UI != before.Verdicts.UI || after.Verdict != before.Verdict ||
		!slices.Equal(diagnosticCodes(after.Diagnostics), diagnosticCodes(before.Diagnostics)) ||
		len(diagnosticsWithCode(after.Diagnostics, "UI_MAPPING_UNAPPROVED")) != 1 {
		t.Fatalf("verdicts %#v -> %#v\n%v -> %v", before.Verdicts, after.Verdicts, diagnosticCodes(before.Diagnostics),
			diagnosticCodes(after.Diagnostics))
	}
	for _, unchanged := range []struct{ path, content string }{
		{uiPlanPath, plan}, {uiInventoryArtifacts + "/" + uiFlowScope + ".json", inventory},
	} {
		if readTestFile(t, root, unchanged.path) != unchanged.content {
			t.Fatalf("the preview changed %s", unchanged.path)
		}
	}
	for _, absent := range []string{uiResultsPath, "openspec/changes/checkout/" + uiInventoriesDir} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(absent))); !os.IsNotExist(err) {
			t.Fatalf("the preview wrote %s: %v", absent, err)
		}
	}
	calls := len(adapterCalls(t, root))
	code, _, stderr := runUI(t, root, "capture", "--change", "checkout", uiFlowScope)
	if code != 2 || !strings.Contains(stderr, "UI scope is not approved: "+uiFlowScope+"; review and approve it "+
		"before capturing, or preview it with --preview") || len(adapterCalls(t, root)) != calls {
		t.Fatalf("capture of the pending scope = %d %s", code, stderr)
	}
}

// @verifies scn.uiverification.562d488f653a.unit
func TestUIShowListsPreviewsApart(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	storePreviews(t, root)
	code, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--color", "never")
	cartPreview := "    ✓ passed       cart · light-wide · render  expected artifacts/ui/captures/" + cartRender +
		".expected.png  actual artifacts/ui/captures/" + cartRender + ".actual.png\n"
	members := "  1. cart  checkpoint  Cart\n    ○ not-run      light-wide · render\n"
	if code != 0 || !strings.Contains(stdout, members) ||
		!strings.Contains(stdout, "  Preview captures (mapping not approved)\n"+cartPreview) {
		t.Fatalf("ui show = %d\n%s", code, stdout)
	}
	var review UiReviewV1
	_, stdout, _ = runUI(t, root, "show", "--change", "checkout", uiFlowScope+".cart", "--json")
	mustJSONUnmarshal(t, stdout, &review)
	previews := review.UiScopes[0].PreviewCaptures
	if len(previews) != 2 || previews[0].ID != cartRender || previews[0].Member != "cart" ||
		previews[0].State != "passed" || !previews[0].Current || previews[0].Expected == nil ||
		review.UiScopes[0].Members[0].Captures[0].Member != "" || review.Verdict != "not-run" {
		t.Fatalf("previewCaptures = %#v", review.UiScopes[0])
	}
	_, stdout, _ = runUI(t, root, "show", "--change", "checkout", "--phase", "plan", "--json")
	if strings.Contains(stdout, "previewCaptures") {
		t.Fatalf("the plan phase shows previews:\n%s", stdout)
	}
	// An approved scope's previews are listed as not counted.
	approved := discoveredFixture(t)
	storePreviews(t, approved)
	if _, stdout, _ := runUI(t, approved, "show", "--change", "checkout", "--color", "never"); !strings.Contains(stdout,
		"  Preview captures (not counted in the UI verdict)\n"+cartPreview) {
		t.Fatalf("approved ui show:\n%s", stdout)
	}
}

// @verifies scn.uiverification.f86f5df31395.integration
func TestUIPreviewSkipsScopesThatCannotBePreviewed(t *testing.T) {
	root := previewFixture(t)
	withComponentScope(t, root)
	code, stdout, stderr := runUI(t, root, "capture", "--preview", "--change", "checkout")
	skipped := "  ○ skipped      " + uiComponentScope + " — no current inventory; run stele ui discover first\n"
	if code != 0 || strings.Count(stdout, "✓ passed       preview "+uiFlowScope) != 7 ||
		!strings.Contains(stdout, skipped+"Request: ") {
		t.Fatalf("preview = %d\n%s%s", code, stdout, stderr)
	}
	var result uiServiceResult
	_, stdout, _ = runUI(t, root, "capture", "--preview", "--change", "checkout", "--json")
	mustJSONUnmarshal(t, stdout, &result)
	if len(result.Skipped) != 1 || result.Skipped[0] != (uiOutcome{
		ID: uiComponentScope, State: "skipped", Reason: "no current inventory; run stele ui discover first",
	}) {
		t.Fatalf("skipped = %#v", result.Skipped)
	}
	calls := len(adapterCalls(t, root))
	code, _, stderr = runUI(t, root, "capture", "--preview", "--change", "checkout", uiComponentScope)
	if code != 2 || stderr != "stele: UI scope has no current inventory: "+uiComponentScope+
		"; run stele ui discover before previewing it\n" || len(adapterCalls(t, root)) != calls {
		t.Fatalf("named scope without inventory = %d %s", code, stderr)
	}
	// An unsafe design locator is skipped too, and refused when named.
	plan := readUIPlanFile(t, root)
	plan.Scopes[0].Design.Locator = "../outside.png"
	writeUIPlan(t, root, plan)
	code, stdout, _ = runUI(t, root, "capture", "--preview", "--change", "checkout")
	if code != 1 || !strings.Contains(stdout, "No UI scope with a current inventory to preview; run stele ui "+
		"discover first.\n  ○ skipped      "+uiFlowScope+" — its design locator is unsafe; fix it first\n") {
		t.Fatalf("unsafe preview = %d\n%s", code, stdout)
	}
	code, _, stderr = runUI(t, root, "capture", "--preview", "--change", "checkout", uiFlowScope)
	if code != 2 || !strings.Contains(stderr, "has an unsafe design locator; fix it first") {
		t.Fatalf("named unsafe scope = %d %s", code, stderr)
	}
}

// @verifies scn.uiverification.14dfab8b1532.unit
func TestUIPreviewBecomesStaleWhenItsInputsChange(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(t *testing.T, root string)
	}{
		{"approval", approveUIFixture},
		{"discovery", func(t *testing.T, root string) {
			t.Helper()
			members := flowMembers()
			members[0].SourceDigest = digestOf("cart v2")
			writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", members))
		}},
		{"source", func(t *testing.T, root string) {
			t.Helper()
			writeFixture(t, root, "src/checkout.mts", readTestFile(t, root, "src/checkout.mts")+"// edited\n")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := uiFixture(t)
			writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
			storePreviews(t, root)
			// The confirmation checkpoint has no stored preview and is left out.
			stored := readUIResultsFile(diskFiles{}, root, uiPreviewResultsPath)
			delete(stored, uiFlowScope+".confirmation.light-wide.render")
			kept := make([]UiStoredCapture, 0, len(stored))
			for _, capture := range stored {
				kept = append(kept, capture)
			}
			removeFixture(t, root, uiPreviewResultsPath)
			if err := writeUIResultsFile(root, uiPreviewResultsPath, kept); err != nil {
				t.Fatal(err)
			}
			before := previewStates(t, root)
			if len(before) != 6 || before[cartRender] != "passed" {
				t.Fatalf("previews before = %v", before)
			}
			test.change(t, root)
			after := previewStates(t, root)
			if after[cartRender] != "stale" {
				t.Fatalf("previews after the %s = %v", test.name, after)
			}
			var review UiReviewV1
			_, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--json")
			mustJSONUnmarshal(t, stdout, &review)
			if preview := review.UiScopes[0].PreviewCaptures[0]; preview.Current || preview.Expected == nil {
				t.Fatalf("stale preview = %#v", preview)
			}
		})
	}
}

// @verifies scn.uiverification.9b56cfd81246.unit
func TestPlanSkillOffersAUIPreview(t *testing.T) {
	content, err := readSkillTemplate("templates/stele-plan.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	preview := strings.Index(text, "run `stele ui capture --preview --change <change>` and point to the "+
		"\"Preview captures\" section of `stele ui show --change <change>`. A preview never counts as a capture "+
		"and never approves a mapping.")
	approval := strings.Index(text, "Ask: \"Approve these UI mappings?\"")
	if preview < 0 || approval < 0 || preview > approval {
		t.Fatalf("the stele-plan skill does not offer a preview before the UI approval:\n%s", text)
	}
}
