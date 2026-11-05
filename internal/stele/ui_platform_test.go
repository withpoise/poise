package stele

import (
	"encoding/json"
	"strings"
	"testing"
)

// @verifies scn.uiverification.603fde07dfaa.unit
func TestUIPlatformOmissionKeepsLegacyDigests(t *testing.T) {
	root := discoveredFixture(t)
	_, model := uiContext(t, root)
	state := model.scopes[uiFlowScope]
	if state.mapping != "sha256:ed5c31e2226ffafd07903d163524a86fe6cb99bc4d91e75f5a2aa51462066fc7" ||
		state.input != "sha256:a8350955fdb7c960cea94b8354d49696d0560d678dee58d522188f7a3932cf8a" ||
		state.approval != "approved" {
		t.Fatalf("legacy defaults changed: %s %s %s", state.mapping, state.input, state.approval)
	}
	for _, variant := range state.scope.Variants {
		content, err := json.Marshal(state.scope.environment(variant))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(content), "platform") {
			t.Fatalf("omitted platform serialized: %s", content)
		}
	}
	storeMatchedResults(t, root, nil)
	_, current := uiContext(t, root)
	if capture := flowCapture(t, current, cartRender); capture.state != "passed" {
		t.Fatalf("legacy provider platform rejected: %#v", capture)
	}
	plan := readUIPlanFile(t, root)
	plan.Scopes[0].Defaults = nil
	writeUIPlan(t, root, plan)
	_, model = uiContext(t, root)
	state = model.scopes[uiFlowScope]
	if state.mapping != "sha256:77e77b98139364a2ad6a0e8f53b10f309631fbc8279e9e7002fe6f891be14666" ||
		state.input != "sha256:73a7a0cc9ccfa103d7a975dc166c321f4c3834ea7c179a69ca63c872988c0dac" {
		t.Fatalf("legacy no-defaults changed: %s %s", state.mapping, state.input)
	}
}

// @verifies scn.uiverification.03107224c826.unit
func TestUIPlatformInheritance(t *testing.T) {
	for _, inherited := range []string{"", "web", "ios", "android"} {
		for _, override := range []string{"", "web", "ios", "android"} {
			scope := UiScope{Defaults: &UiDefaults{Platform: inherited}}
			got := scope.environment(UiVariant{Platform: override}).Platform
			want := inherited
			if override != "" {
				want = override
			}
			if got != want {
				t.Fatalf("default %q override %q = %q, want %q", inherited, override, got, want)
			}
		}
	}
	if got := (UiScope{}).environment(UiVariant{}).Platform; got != "" {
		t.Fatalf("omitted platform = %q", got)
	}
	if got := environmentText(UiEnvironment{Platform: "ios"}); got != "platform ios" {
		t.Fatalf("review environment = %q", got)
	}
}

// @verifies scn.uiverification.45fc678f5ec8.unit
func TestUIPlatformValidation(t *testing.T) {
	root := uiFixture(t)
	for _, platform := range []string{"web", "ios", "android", "windows", "IOS"} {
		for _, defaults := range []bool{true, false} {
			scope := flowScope(root)
			if defaults {
				scope.Defaults.Platform = platform
			} else {
				scope.Variants[0].Platform = platform
			}
			writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
			_, diagnostics := parseUIPlan([]byte(readTestFile(t, root, uiPlanPath)), uiPlanPath)
			valid := platform == "web" || platform == "ios" || platform == "android"
			if valid && len(diagnostics) != 0 {
				t.Fatalf("%s rejected: %#v", platform, diagnostics)
			}
			if !valid && (len(diagnostics) != 1 || diagnostics[0].Code != "UI_PLAN_INVALID" ||
				!strings.Contains(diagnostics[0].Message, "platform")) {
				t.Fatalf("%s diagnostics: %#v", platform, diagnostics)
			}
		}
	}
	scope := flowScope(root)
	content, err := json.Marshal(scope)
	if err != nil {
		t.Fatal(err)
	}
	nested := strings.Replace(string(content), `"key":"light-wide"`,
		`"key":"light-wide","environment":{"platform":"ios"}`, 1)
	_, diagnostics := parseUIPlan([]byte(`{"schemaVersion":1,"changeId":"checkout","scopes":[`+nested+`]}`), uiPlanPath)
	if len(diagnostics) != 1 || !strings.Contains(diagnostics[0].Message, `unknown field "environment"`) {
		t.Fatalf("nested environment diagnostics: %#v", diagnostics)
	}
}

// @verifies scn.uiverification.7c773675325c.unit
func TestUIPlatformChangesInvalidateApprovalAndCaptures(t *testing.T) {
	for _, defaults := range []bool{false, true} {
		root := discoveredFixture(t)
		storeMatchedResults(t, root, nil)
		_, before := uiContext(t, root)
		plan := readUIPlanFile(t, root)
		if defaults {
			plan.Scopes[0].Defaults.Platform = "ios"
		} else {
			plan.Scopes[0].Variants[0].Platform = "ios"
		}
		writeUIPlan(t, root, plan)
		report, after := uiContext(t, root)
		state := after.scopes[uiFlowScope]
		if state.mapping == before.scopes[uiFlowScope].mapping ||
			state.input == before.scopes[uiFlowScope].input ||
			state.approval != "stale" ||
			len(diagnosticsWithCode(report.Diagnostics, "UI_MAPPING_APPROVAL_STALE")) != 1 {
			t.Fatal("platform change did not invalidate mapping/input/approval")
		}
		for _, capture := range state.captures {
			if capture.state != "stale" {
				t.Fatalf("old capture = %s", capture.state)
			}
		}
		approveUIFixture(t, root)
		for _, observed := range []string{"ios", "android", ""} {
			storeMatchedResults(t, root, func(result *UiStoredCapture) { result.Environment.Platform = observed })
			_, model := uiContext(t, root)
			capture := flowCapture(t, model, cartRender)
			if observed == "ios" {
				if capture.state != "passed" {
					t.Fatalf("matching platform = %#v", capture)
				}
			} else if capture.state != "failed" || len(capture.findings) != 1 ||
				capture.findings[0].Code != "UI_RESULT_ENVIRONMENT_MISMATCH" {
				t.Fatalf("wrong platform = %#v", capture)
			}
		}
	}
}

// @verifies scn.uiverification.efdbfba360fc.integration
func TestUIPlatformReachesExternalAdapter(t *testing.T) {
	for _, platform := range []string{"ios", "android", "web"} {
		t.Run(platform, func(t *testing.T) {
			root := capturedFixture(t)
			plan := readUIPlanFile(t, root)
			plan.Scopes[0].Variants[0].Platform = platform
			writeUIPlan(t, root, plan)
			approveUIFixture(t, root)
			code, stdout, stderr := runUI(t, root, "capture", "--change", "checkout", cartRender)
			if code != 0 {
				t.Fatalf("capture = %d\n%s%s", code, stdout, stderr)
			}
			var request UiAdapterRequestV1
			mustJSONUnmarshal(t, readTestFile(t, root, lineAfter(stdout, "Request: ")), &request)
			if len(request.Captures) != 1 || request.Captures[0].Environment.Platform != platform {
				t.Fatalf("adapter request: %#v", request.Captures)
			}
			results := readUIResultsFile(diskFiles{}, root, uiResultsPath)
			if results[cartRender].Environment.Platform != platform {
				t.Fatalf("adapter did not echo platform: %#v", results[cartRender])
			}
		})
	}
}
