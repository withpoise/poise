package stele

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeAdapter replaces the adapter process with a function that receives the
// decoded request and returns the exit code.
func fakeAdapter(t *testing.T, root string, run func(UiAdapterRequestV1) int) {
	t.Helper()
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "change": "checkout", `+
		`"ui": {"adapter": {"command": ["adapter"]}, "limits": {"captures": 2}}}`)
	original := startUIAdapter
	t.Cleanup(func() { startUIAdapter = original })
	startUIAdapter = func(process uiProcess) (int, error) {
		var request UiAdapterRequestV1
		mustJSONUnmarshal(t, readTestFile(t, process.root, process.request), &request)
		return run(request), nil
	}
}

// writeManifest writes a result manifest for a request.
func writeManifest(t *testing.T, root string, request UiAdapterRequestV1, manifest any) {
	t.Helper()
	if text, raw := manifest.(string); raw {
		writeFixture(t, root, request.Result, text)
		return
	}
	content, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, request.Result, string(content))
}

func TestUIServiceJudgesManifests(t *testing.T) {
	root := discoveredFixture(t)
	for _, test := range []struct {
		name     string
		manifest func(UiAdapterRequestV1) any
		code     int
		want     string
	}{
		{
			"not JSON", func(UiAdapterRequestV1) any { return "[" }, 1,
			"the result manifest is invalid: unexpected EOF",
		},
		{"version", func(UiAdapterRequestV1) any {
			return map[string]any{
				"schemaVersion": 2, "provider": "synthetic", "providerVersion": "1", "captures": []any{},
			}
		}, 1, "schemaVersion 2 is not supported"},
		{"provider", func(UiAdapterRequestV1) any {
			return map[string]any{
				"schemaVersion": 1, "provider": "Synthetic", "providerVersion": "1", "captures": []any{},
			}
		}, 1, "must name its provider and provider version"},
		{"too many", func(request UiAdapterRequestV1) any {
			entries := make([]any, 3)
			for index := range entries {
				entries[index] = map[string]any{"capture": request.Captures[0].ID, "status": "matched"}
			}
			return map[string]any{
				"schemaVersion": 1, "provider": "synthetic", "providerVersion": "1", "captures": entries,
			}
		}, 1, "3 captures exceed the limit of 2"},
		{"status", func(request UiAdapterRequestV1) any {
			return map[string]any{
				"schemaVersion": 1, "provider": "synthetic", "providerVersion": "1",
				"captures": []any{map[string]any{"capture": request.Captures[0].ID, "status": "passed"}},
			}
		}, 1, `has status "passed"`},
		{"unplanned and missing", func(request UiAdapterRequestV1) any {
			return map[string]any{
				"schemaVersion": 1, "provider": "synthetic", "providerVersion": "1",
				"captures": []any{
					map[string]any{
						"capture": uiFlowScope + ".cart.sepia.render", "scope": uiFlowScope, "member": "cart",
						"status": "matched",
					},
					map[string]any{
						"capture": request.Captures[0].ID, "scope": uiFlowScope, "member": "payment",
						"status": "matched",
					},
				},
			}
		}, 1, "UI_PLAN_UNKNOWN_ID: the manifest reports a capture the request did not list"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fakeAdapter(t, root, func(request UiAdapterRequestV1) int {
				writeManifest(t, root, request, test.manifest(request))
				return 0
			})
			code, stdout, stderr := runUI(t, root, "capture", "--change", "checkout", cartRender)
			if code != test.code || !strings.Contains(stdout, test.want) {
				t.Fatalf("capture = %d\n%s%s", code, stdout, stderr)
			}
		})
	}
	// A selected capture the manifest omits is an error, not a pass.
	fakeAdapter(t, root, func(request UiAdapterRequestV1) int {
		writeManifest(t, root, request, map[string]any{
			"schemaVersion": 1, "provider": "synthetic",
			"providerVersion": "1", "captures": []any{},
		})
		return 0
	})
	if code, stdout, _ := runUI(t, root, "capture", "--change", "checkout", cartRender); code != 1 ||
		!strings.Contains(stdout, "UI_RESULT_ERROR: The provider reported an error for "+cartRender+
			": the result manifest has no entry for this capture") {
		t.Fatalf("omitted capture = %d\n%s", code, stdout)
	}
	// A failing exit without a manifest is unavailable with its exit code;
	// with a manifest, the manifest's statuses count.
	fakeAdapter(t, root, func(UiAdapterRequestV1) int { return 4 })
	if code, stdout, _ := runUI(t, root, "capture", "--change", "checkout", cartRender); code != 1 ||
		!strings.Contains(stdout, "the adapter exited with code 4 and wrote no manifest") {
		t.Fatalf("exit 4 = %d\n%s", code, stdout)
	}
	fakeAdapter(t, root, func(request UiAdapterRequestV1) int {
		writeManifest(t, root, request, map[string]any{
			"schemaVersion": 1, "provider": "synthetic",
			"providerVersion": "1", "captures": []any{map[string]any{
				"capture": cartRender, "scope": uiFlowScope,
				"member": "cart", "status": "error", "reason": "the browser crashed",
			}},
		})
		return 5
	})
	if code, stdout, _ := runUI(t, root, "capture", "--change", "checkout", cartRender); code != 1 ||
		!strings.Contains(stdout, "the browser crashed") {
		t.Fatalf("exit 5 with a manifest = %d\n%s", code, stdout)
	}
}

func TestUIServiceFailures(t *testing.T) {
	root := discoveredFixture(t)
	fakeAdapter(t, root, func(UiAdapterRequestV1) int { return 0 })
	for _, test := range []struct {
		name  string
		setup func()
		args  []string
		want  string
	}{
		{"unknown selection", func() {}, []string{"ui.checkout.999999999999"}, "names no UI scope, member, or capture"},
		{"not a member", func() {}, []string{uiFlowScope + ".review"}, "names no UI scope, member, or capture"},
		{"request not writable", func() { writeFixture(t, root, uiRequestsDir, "a file") }, nil, uiRequestsDir},
		{"inventory not writable", func() {
			removeFixture(t, root, uiRequestsDir)
			removeFixture(t, root, uiInventoryArtifacts)
			writeFixture(t, root, uiInventoryArtifacts, "a file")
			fakeAdapter(t, root, func(request UiAdapterRequestV1) int {
				content, _ := json.Marshal(inventoryOf(uiFlowScope, "file", flowMembers()))
				writeFixture(t, root, request.Scopes[0].Inventory, string(content))
				return 0
			})
		}, nil, uiInventoryArtifacts},
		{"specifications removed by the adapter", func() {
			removeFixture(t, root, uiInventoryArtifacts)
			fakeAdapter(t, root, func(UiAdapterRequestV1) int {
				removeFixture(t, root, "openspec/changes/checkout/specs")
				return 0
			})
		}, nil, "has no delta specs"},
		{"missing specifications", func() {}, nil, "has no delta specs"},
	} {
		test.setup()
		code, _, stderr := runUI(t, root, append([]string{"discover", "--change", "checkout"}, test.args...)...)
		if code != 2 || !strings.Contains(stderr, test.want) {
			t.Fatalf("%s: %d %s", test.name, code, stderr)
		}
	}
	captures := discoveredFixture(t)
	fakeAdapter(t, captures, func(UiAdapterRequestV1) int { return 0 })
	writeFixture(t, captures, uiResultsPath+"/child", "a directory")
	if code, _, stderr := runUI(t, captures, "capture", "--change", "checkout"); code != 2 ||
		!strings.Contains(stderr, "results.json") {
		t.Fatalf("results not writable = %d %s", code, stderr)
	}

	// Nothing to capture before any approval, and no UI plan at all.
	pending := uiFixture(t)
	writeCurrentInventory(t, pending, inventoryOf(uiFlowScope, "file", flowMembers()))
	fakeAdapter(t, pending, func(UiAdapterRequestV1) int { return 0 })
	if code, stdout, _ := runUI(t, pending, "capture", "--change", "checkout"); code != 1 ||
		!strings.Contains(stdout, "No approved UI scope to capture; run stele ui approve first.") {
		t.Fatalf("nothing approved = %d\n%s", code, stdout)
	}
	empty := evidenceFixture(t)
	for _, operation := range []string{"discover", "capture"} {
		if code, stdout, _ := runUI(t, empty, operation, "--change", "example"); code != 0 ||
			!strings.Contains(stdout, "has no UI plan") {
			t.Fatalf("%s without a plan = %d %s", operation, code, stdout)
		}
	}
	if code, _, stderr := runUI(t, empty, "draw"); code != 2 || !strings.Contains(stderr, "unknown ui command") {
		t.Fatalf("unknown subcommand = %d %s", code, stderr)
	}
	if code, _, _ := runUI(t, empty); code != 2 {
		t.Fatal("stele ui without a subcommand succeeded")
	}
	// A scan failure after the behavioral scan stops verification.
	original := scanUIAnchorFiles
	t.Cleanup(func() { scanUIAnchorFiles = original })
	scanUIAnchorFiles = func(repoFiles, string) ([]Anchor, error) { return nil, errors.New("file changed") }
	request := verifyRequest{root: captures, scope: changeScope("checkout"), mode: "proposal"}
	if _, err := verifyScope(request); err == nil {
		t.Fatal("the scan failure was ignored")
	}
	if _, err := loadIndex(captures, []verificationScope{changeScope("checkout")}); err == nil {
		t.Fatal("the index ignored the scan failure")
	}
}

func TestUIServiceEdgeCases(t *testing.T) {
	root := discoveredFixture(t)
	// A plan written for another change is refused, and a scope without an
	// identity must get one first.
	plan := readUIPlanFile(t, root)
	plan.ChangeID = "other"
	writeUIPlan(t, root, plan)
	report := verifyUI(t, root, "proposal", nil)
	if found := diagnosticsWithCode(report.Diagnostics, "UI_PLAN_INVALID"); len(found) != 1 ||
		!strings.Contains(found[0].Message, "belongs to change other, not checkout") {
		t.Fatalf("foreign plan = %#v", found)
	}
	plan.ChangeID = "checkout"
	plan.Scopes[0].ID = ""
	writeUIPlan(t, root, plan)
	report = verifyUI(t, root, "proposal", nil)
	if found := diagnosticsWithCode(report.Diagnostics, "UI_PLAN_INVALID"); len(found) != 1 ||
		!strings.Contains(found[0].Message, "has no identity; run stele ui ids") {
		t.Fatalf("scope without identity = %#v", found)
	}

	// A link to behavior the change removes is removed-behavior planning.
	removal := uiFixture(t)
	writeFixture(t, removal, "openspec/specs/checkout/spec.md", "<!-- stele: spec v1 -->\n### Requirement: Old\n"+
		"Verification-ID: req.checkout.111111111111\n\n#### Scenario: Old path\n"+
		"Verification-ID: scn.checkout.222222222222\n")
	writeFixture(t, removal, "openspec/changes/checkout/specs/checkout/spec.md", uiSpec+
		"\n## REMOVED Requirements\n\n### Requirement: Old\n")
	scope := flowScope(removal)
	scope.Links.Scenarios = append(scope.Links.Scenarios, "scn.checkout.222222222222")
	writeUIPlan(t, removal, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	report = verifyUI(t, removal, "proposal", nil)
	if found := diagnosticsWithCode(report.Diagnostics, "PLAN_REMOVED_BEHAVIOR_PLANNED"); len(found) != 1 ||
		!strings.Contains(found[0].Message, `of removed requirement "Old"`) {
		t.Fatalf("removed link = %#v", found)
	}

	// Stored media that changed after the capture fail it.
	plan.Scopes[0].ID = uiFlowScope
	writeUIPlan(t, root, plan)
	storeMatchedResults(t, root, nil)
	writeFixture(t, root, "artifacts/ui/captures/"+cartRender+".actual.png", string(pngBytes(390, 844, 9)))
	_, model := uiContext(t, root)
	if capture := flowCapture(t, model, cartRender); capture.findings[0].Code != "UI_MEDIA_DIGEST_MISMATCH" {
		t.Fatalf("changed media = %#v", capture.findings)
	}

	// Review summaries: an approved snapshot as the current inventory, and a
	// discovered inventory that differs from it.
	removeFixture(t, root, uiInventoryArtifacts)
	_, stdout, _ := runUI(t, root, "show", "--change", "checkout", "--phase", "plan")
	if !strings.Contains(stdout, "inventory   4 members · approved sha256:") {
		t.Fatalf("snapshot inventory:\n%s", stdout)
	}
	members := flowMembers()[:3]
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", members))
	_, stdout, _ = runUI(t, root, "show", "--change", "checkout", "--phase", "plan")
	if !strings.Contains(stdout, " · approved sha256:") || !strings.Contains(stdout, "removed confirmation") {
		t.Fatalf("changed inventory:\n%s", stdout)
	}
	// A selection on a scope without any inventory names no member.
	fresh := uiFixture(t)
	if code, _, _ := runUI(t, fresh, "show", "--change", "checkout", uiFlowScope+".cart"); code != 2 {
		t.Fatalf("member of an undiscovered scope = %d", code)
	}
	if index := runIndex(t, "--root", fresh, "--change", "checkout"); index.UiScopes[0].Members != 0 {
		t.Fatalf("undiscovered index scope = %#v", index.UiScopes[0])
	}
	if _, err := os.Stat(filepath.Join(fresh, uiRequestsDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("ui show or the index wrote a request")
	}
}
