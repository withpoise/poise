package stele

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// object returns a nested JSON object of a decoded scope.
func object(scope map[string]any, name string) map[string]any {
	nested, _ := scope[name].(map[string]any)
	return nested
}

// @verifies scn.uiverification.fb6ba4142c6a.unit
func TestUIPlanRequiresOnlyThePlannedVariants(t *testing.T) {
	root := uiFixture(t)
	scope := flowScope(root)
	inventory := canonicalInventory(inventoryOf(uiFlowScope, "file", flowMembers()))
	got := captureIDs(requiredCaptures(scope, &inventory))
	want := []string{
		uiFlowScope + ".cart.light-wide.render",
		uiFlowScope + ".cart.dark-compact.render",
		uiFlowScope + ".address.light-wide.render",
		uiFlowScope + ".payment.light-wide.render",
		uiFlowScope + ".payment.dark-compact.render",
		uiFlowScope + ".payment.dark-compact.recording",
		uiFlowScope + ".confirmation.light-wide.render",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("required captures = %v, want %v", got, want)
	}
	// Two variants and four kinds would make 32 combinations; only the seven
	// the inventory declares are required.
	for _, absent := range []string{
		"address.dark-compact.render", "cart.light-wide.recording",
		"cart.light-wide.accessibility",
	} {
		if contains(got, uiFlowScope+"."+absent) {
			t.Fatalf("%s is required although the inventory does not declare it", absent)
		}
	}
	if captures := requiredCaptures(scope, nil); len(captures) != 0 {
		t.Fatalf("captures without an inventory = %v", captures)
	}
}

// @verifies scn.uiverification.fc10ea964edd.unit
func TestUIPlanRejectsMalformedScopesAndInventories(t *testing.T) {
	root := uiFixture(t)
	valid := flowScope(root)
	for _, test := range []struct {
		name, want string
		edit       func(map[string]any)
	}{
		{"unknown kind", "field kind \"journey\"", func(scope map[string]any) { scope["kind"] = "journey" }},
		{"duplicate variant", "variant key \"light-wide\" is used twice", func(scope map[string]any) {
			variants, _ := scope["variants"].([]any)
			scope["variants"] = append(variants, variants[0])
		}},
		{"level field", "unknown field \"level\"", func(scope map[string]any) { scope["level"] = "e2e" }},
		{"design digest", "field design.digest \"sha256:abc\"", func(scope map[string]any) {
			object(scope, "design")["digest"] = "sha256:abc"
		}},
		{"identity", "field id \"ui.checkout.xyz\"", func(scope map[string]any) { scope["id"] = "ui.checkout.xyz" }},
		{"links", "at least one requirement or scenario", func(scope map[string]any) {
			scope["links"] = map[string]any{}
		}},
		{"provider", "field design.provider \"Figma\"", func(scope map[string]any) {
			object(scope, "design")["provider"] = "Figma"
		}},
		{"locator", "field design.locator is empty", func(scope map[string]any) {
			object(scope, "design")["locator"] = " "
		}},
		{"entrypoint kind", "field entrypoint.kind", func(scope map[string]any) {
			object(scope, "entrypoint")["kind"] = "Web"
		}},
		{"entrypoint ref", "field entrypoint.ref is empty", func(scope map[string]any) {
			object(scope, "entrypoint")["ref"] = ""
		}},
		{"target", "field target \"Web\"", func(scope map[string]any) { scope["target"] = "Web" }},
		{"defaults", "field defaults sets both viewport and device", func(scope map[string]any) {
			scope["defaults"] = map[string]any{"device": "ipad", "viewport": map[string]any{"width": 1, "height": 1}}
		}},
		{"no variants", "at least one variant", func(scope map[string]any) { scope["variants"] = []any{} }},
		{"link form", "which is not a requirement or scenario ID", func(scope map[string]any) {
			scope["links"] = map[string]any{"scenarios": []any{"checkout"}}
		}},
		{"requirement slot", "links.requirements names scenario", func(scope map[string]any) {
			scope["links"] = map[string]any{"requirements": []any{uiJourneyScn}}
		}},
		{"scenario slot", "links.scenarios names requirement", func(scope map[string]any) {
			scope["links"] = map[string]any{"scenarios": []any{uiJourneyReq}}
		}},
		{"evidence form", "which is not an evidence ID", func(scope map[string]any) {
			scope["links"] = map[string]any{"scenarios": []any{uiJourneyScn}, "behaviorEvidence": []any{uiJourneyScn}}
		}},
		{"variant key", "variant key \"Wide\"", func(scope map[string]any) {
			scope["variants"] = []any{map[string]any{"key": "Wide"}}
		}},
		{"variant viewport and device", "variant wide sets both", func(scope map[string]any) {
			scope["variants"] = []any{map[string]any{
				"key": "wide", "device": "ipad",
				"viewport": map[string]any{"width": 1, "height": 1},
			}}
		}},
		{"variant viewport size", "variant wide has a viewport without", func(scope map[string]any) {
			scope["variants"] = []any{map[string]any{
				"key": "wide", "viewport": map[string]any{"width": 0, "height": 1},
			}}
		}},
		{"approval", "field approval needs", func(scope map[string]any) {
			scope["approval"] = map[string]any{
				"approver": "A", "date": "2026-01-01", "via": "mcp",
				"digest": digestOf("a"), "inventoryDigest": digestOf("b"),
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var scope map[string]any
			content, _ := json.Marshal(valid)
			_ = json.Unmarshal(content, &scope)
			test.edit(scope)
			plan, _ := json.Marshal(map[string]any{"schemaVersion": 1, "changeId": "checkout", "scopes": []any{scope}})
			_, diagnostics := parseUIPlan(plan, uiPlanPath)
			if len(diagnostics) != 1 || diagnostics[0].Code != "UI_PLAN_INVALID" ||
				!strings.Contains(diagnostics[0].Message, test.want) {
				t.Fatalf("diagnostics = %#v, want UI_PLAN_INVALID with %q", diagnostics, test.want)
			}
		})
	}

	members := flowMembers()
	for _, test := range []struct {
		name, want string
		edit       func([]UiInventoryMember) []UiInventoryMember
	}{
		{
			"duplicate member", "member cart: duplicate member key",
			func(members []UiInventoryMember) []UiInventoryMember { return append(members, members[0]) },
		},
		{
			"unordered checkpoint", "member address: flow checkpoints must be ordered 1 to 4",
			func(members []UiInventoryMember) []UiInventoryMember {
				members[1].Order, members[2].Order = 3, 2
				return members
			},
		},
		{"member key", "member 1: key must use", func(members []UiInventoryMember) []UiInventoryMember {
			members[0].Key = ""
			return members
		}},
		{
			"member kind", "kind \"screen\" does not belong to a flow",
			func(members []UiInventoryMember) []UiInventoryMember {
				members[0].Kind = "screen"
				return members
			},
		},
		{"member title", "title is empty", func(members []UiInventoryMember) []UiInventoryMember {
			members[0].Title = ""
			return members
		}},
		{"source digest", "sourceDigest must be", func(members []UiInventoryMember) []UiInventoryMember {
			members[0].SourceDigest = "abc"
			return members
		}},
		{"no variants", "variants must list", func(members []UiInventoryMember) []UiInventoryMember {
			members[0].Variants = nil
			return members
		}},
		{"reference digest", "needs a sha256 digest", func(members []UiInventoryMember) []UiInventoryMember {
			members[0].Design = &UiReference{Ref: "design/cart.png", Digest: "abc"}
			return members
		}},
		{"unplanned variant", "variant \"sepia\" is not planned", func(
			members []UiInventoryMember,
		) []UiInventoryMember {
			members[0].Variants = map[string][]string{"sepia": {"render"}}
			return members
		}},
		{"no kinds", "variant light-wide lists no capture kinds", func(
			members []UiInventoryMember,
		) []UiInventoryMember {
			members[0].Variants = map[string][]string{"light-wide": {}}
			return members
		}},
		{"unknown kind", "lists capture kind \"visual\"", func(members []UiInventoryMember) []UiInventoryMember {
			members[0].Variants = map[string][]string{"light-wide": {"visual"}}
			return members
		}},
		{"repeated kind", "lists capture kind render twice", func(members []UiInventoryMember) []UiInventoryMember {
			members[0].Variants = map[string][]string{"light-wide": {"render", "render"}}
			return members
		}},
		{"no members", "the inventory has no members", func([]UiInventoryMember) []UiInventoryMember { return nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			copied := append([]UiInventoryMember{}, members...)
			content, _ := json.Marshal(inventoryOf(uiFlowScope, "file", test.edit(copied)))
			if _, problem := parseUIInventory(content, valid); !strings.Contains(problem, test.want) {
				t.Fatalf("problem = %q, want %q", problem, test.want)
			}
		})
	}
	component := componentScope(root)
	ordered := []UiInventoryMember{{
		Key: "button", Kind: "component", Order: 1, Title: "Button",
		SourceDigest: digestOf("button"), Variants: map[string][]string{"light": {"render"}},
	}}
	content, _ := json.Marshal(inventoryOf(uiComponentScope, "file", ordered))
	if _, problem := parseUIInventory(content, component); !strings.Contains(problem, "order applies only") {
		t.Fatalf("problem = %q", problem)
	}
	for _, test := range []struct{ name, content, want string }{
		{
			"version", `{"schemaVersion": 2, "scope": "` + uiFlowScope + `", "provider": "file", "members": []}`,
			"schemaVersion 2",
		},
		{
			"scope", `{"schemaVersion": 1, "scope": "ui.other.0a1b2c3d4e5f", "provider": "file", "members": []}`,
			"not " + uiFlowScope,
		},
		{
			"provider", `{"schemaVersion": 1, "scope": "` + uiFlowScope + `", "provider": "figma", "members": []}`,
			"differs from the planned provider",
		},
		{"decoding", `{"schemaVersion": 1, "extra": true}`, "unknown field"},
	} {
		if _, problem := parseUIInventory([]byte(test.content), valid); !strings.Contains(problem, test.want) {
			t.Fatalf("%s: problem = %q, want %q", test.name, problem, test.want)
		}
	}

	// The whole plan: an unsupported version, malformed JSON, and plan-level
	// problems, and verification fails on them in both stages.
	for _, test := range []struct{ content, code, want string }{
		{`{"schemaVersion": 2, "changeId": "checkout", "scopes": []}`, "UI_PLAN_UNSUPPORTED", "schema version 2"},
		{`{"schemaVersion": 3, "later": true}`, "UI_PLAN_UNSUPPORTED", "schema version 3"},
		{`{"schemaVersion": 1, "scopes": [}`, "UI_PLAN_INVALID", "is invalid"},
		{`{"schemaVersion": 1, "scopes": []} {}`, "UI_PLAN_INVALID", "unexpected data"},
		{`{"schemaVersion": 1, "baselines": "shared", "scopes": []}`, "UI_PLAN_INVALID", "baselines must be"},
		{`{"schemaVersion": 1, "baselines": "committed", "scopes": []}`, "UI_PLAN_INVALID", "needs a baselineDir"},
		{`{"schemaVersion": 1, "baselineDir": "design", "scopes": []}`, "UI_PLAN_INVALID", "needs baselines committed"},
		{`{"schemaVersion": 1, "scopes": [{"kind": "flow", "level": "e2e"}]}`, "UI_PLAN_INVALID", "UI scope scope 1"},
	} {
		_, diagnostics := parseUIPlan([]byte(test.content), uiPlanPath)
		if len(diagnostics) != 1 || diagnostics[0].Code != test.code ||
			!strings.Contains(diagnostics[0].Message, test.want) {
			t.Fatalf("%s: diagnostics = %#v", test.content, diagnostics)
		}
	}
	twice := UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{valid, valid}}
	if _, diagnostics := parseUIPlan(canonicalUIPlan(twice), uiPlanPath); len(diagnostics) != 1 ||
		!strings.Contains(diagnostics[0].Message, "used by two scopes") {
		t.Fatalf("duplicate identity diagnostics = %#v", diagnostics)
	}
	writeFixture(t, root, uiPlanPath, `{"schemaVersion": 1, "changeId": "checkout", "scopes": [`+
		`{"id": "`+uiFlowScope+`", "kind": "journey", "level": "e2e"}]}`)
	for _, stage := range []string{"proposal", "implementation"} {
		report := verifyUI(t, root, stage, nil)
		invalid := diagnosticsWithCode(report.Diagnostics, "UI_PLAN_INVALID")
		if report.Verdicts.Linkage != "fail" || len(invalid) != 1 || identityOf(invalid[0]) != uiFlowScope ||
			!strings.Contains(invalid[0].Message, "level") || invalid[0].Source.Line != 1 {
			t.Fatalf("%s: UI_PLAN_INVALID = %#v", stage, invalid)
		}
	}
}

// @verifies scn.uiverification.50b4054eebcf.unit
func TestUIPlanRejectsUnknownIdentities(t *testing.T) {
	root := uiFixture(t)
	scope := flowScope(root)
	scope.Links.Requirements = append(scope.Links.Requirements, "req.checkout.999999999999")
	scope.Links.Scenarios = append(scope.Links.Scenarios, "scn.checkout.888888888888")
	scope.Links.BehaviorEvidence = []string{uiJourneyScn + ".e2e"}
	scope.Target = "web"
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	for _, stage := range []string{"proposal", "implementation"} {
		report := verifyUI(t, root, stage, nil)
		unknown := diagnosticsWithCode(report.Diagnostics, "UI_PLAN_UNKNOWN_ID")
		messages := make([]string, 0)
		for _, item := range unknown {
			if identityOf(item) != uiFlowScope {
				t.Fatalf("diagnostic names %s, not the scope", identityOf(item))
			}
			messages = append(messages, item.Message)
			if item.detail == "" || strings.Contains(item.detail, uiFlowScope) {
				t.Fatalf("%s: the report line of %q repeats the scope or says nothing: %q", stage, item.Message,
					item.detail)
			}
		}
		joined := strings.Join(messages, "\n")
		for _, value := range []string{
			"req.checkout.999999999999", "scn.checkout.888888888888",
			uiJourneyScn + ".e2e", "target web",
		} {
			if !strings.Contains(joined, value) {
				t.Fatalf("%s: no UI_PLAN_UNKNOWN_ID names %s:\n%s", stage, value, joined)
			}
		}
		if report.Verdicts.Linkage != "fail" {
			t.Fatalf("%s: linkage = %s", stage, report.Verdicts.Linkage)
		}
	}

	// With targets configured, a target the linked behavior does not apply
	// to is unknown, and targeted behavior needs a target.
	targeted := uiFixture(t)
	writeFixture(t, targeted, "stele.config.json", `{"schemaVersion": 1, "targets": {"web": {"paths": ["src/**", `+
		`"tests/**"]}, "ios": {"paths": ["ios/**"]}}}`)
	writeFixture(t, targeted, "openspec/changes/checkout/specs/checkout/spec.md",
		strings.Replace(uiSpec, "<!-- stele: spec v1 -->", "<!-- stele: spec v1; targets: web, ios -->", 1))
	writeUIEvidencePlan(t, targeted)
	inapplicable := flowScope(targeted)
	inapplicable.Target = "android"
	missing := componentScope(targeted)
	writeUIPlan(t, targeted, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{inapplicable, missing}})
	writeFixture(t, targeted, "openspec/changes/checkout/specs/checkout/spec.md", strings.Replace(
		strings.Replace(uiSpec, "<!-- stele: spec v1 -->", "<!-- stele: spec v1; targets: web, ios -->", 1),
		"Verification-ID: scn.checkout.bbbbbbbbbbbb\n",
		"Verification-ID: scn.checkout.bbbbbbbbbbbb\nTargets: ios\n", 1))
	writeFixture(t, targeted, "stele.config.json", `{"schemaVersion": 1, "targets": {"web": {"paths": ["src/**", `+
		`"tests/**"]}, "ios": {"paths": ["ios/**"]}, "android": {"paths": ["android/**"]}}}`)
	report := verifyUI(t, targeted, "proposal", nil)
	var text []string
	for _, item := range uiDiagnostics(report, "UI_PLAN") {
		text = append(text, item.Code+" "+item.Message)
	}
	joined := strings.Join(text, "\n")
	for _, want := range []string{
		"UI_PLAN_UNKNOWN_ID UI scope " + uiFlowScope + " is for target android, which " + uiJourneyReq,
		"UI_PLAN_INVALID UI scope " + uiComponentScope + " is invalid: field target is missing",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in\n%s", want, joined)
		}
	}
	unconfigured := uiFixture(t)
	scope = flowScope(unconfigured)
	scope.Target = "web"
	writeUIPlan(t, unconfigured, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	report = verifyUI(t, unconfigured, "proposal", nil)
	if unknown := diagnosticsWithCode(report.Diagnostics, "UI_PLAN_UNKNOWN_ID"); len(unknown) != 1 ||
		!strings.Contains(unknown[0].Message, "does not configure") {
		t.Fatalf("unconfigured target = %#v", unknown)
	}
}

// @verifies scn.uiverification.3b955bb096ab.unit
func TestUIPlanLeavesBehaviorWithoutScopesUntouched(t *testing.T) {
	root := discoveredFixture(t)
	evidence := passingEvidence(t, root)
	withPlan := verifyUI(t, root, "implementation", evidence)
	withoutPlan := uiFixture(t)
	removeFixture(t, withoutPlan, uiPlanPath)
	without := verifyUI(t, withoutPlan, "implementation", passingEvidence(t, withoutPlan))
	for _, requirement := range []int{1, 2} {
		got, _ := json.Marshal(withPlan.Requirements[requirement])
		want, _ := json.Marshal(without.Requirements[requirement])
		if string(got) != string(want) {
			t.Fatalf("requirement %d changed with a UI plan:\n%s\n%s", requirement, got, want)
		}
	}
	for _, item := range withPlan.Diagnostics {
		if id := identityOf(item); strings.Contains(id, "dddddddddddd") || strings.Contains(id, "ffffffffffff") ||
			strings.Contains(id, "eeeeeeeeeeee") || strings.Contains(id, "cccccccccccc") {
			t.Fatalf("a UI finding names behavior without a UI scope: %#v", item)
		}
	}
	if withPlan.Verdicts.Execution != without.Verdicts.Execution || withPlan.Verdicts.Execution != "passed" {
		t.Fatalf("execution = %s and %s", withPlan.Verdicts.Execution, without.Verdicts.Execution)
	}
	if without.UI != nil || without.Verdicts.UI != "" {
		t.Fatalf("a scope without a UI plan has UI verdicts: %#v", without.Verdicts)
	}
}

// @verifies scn.uiverification.e848d1fec0eb.unit
func TestUIPlanKeepsLinkagePlanApprovalsValid(t *testing.T) {
	root := uiFixture(t)
	removeFixture(t, root, uiPlanPath)
	before := readTestFile(t, root, "openspec/changes/checkout/linkage-plan.json")
	if report := verifyUI(t, root, "proposal", nil); report.Verdicts.Linkage != "pass" {
		t.Fatalf("baseline proposal failed: %#v", report.Diagnostics)
	}
	scope := flowScope(root)
	scope.ID = ""
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	if code, stdout, stderr := runUI(t, root, "ids", "--change", "checkout"); code != 0 {
		t.Fatalf("ui ids = %d\n%s%s", code, stdout, stderr)
	}
	writeCurrentInventory(t, root, inventoryOf(readUIPlanFile(t, root).Scopes[0].ID, "file", flowMembers()))
	approveUIFixture(t, root)
	if after := readTestFile(t, root, "openspec/changes/checkout/linkage-plan.json"); after != before {
		t.Fatalf("the linkage plan changed:\n%s\n%s", before, after)
	}
	report := verifyUI(t, root, "proposal", nil)
	for _, requirement := range report.Requirements {
		for _, scenario := range requirement.Scenarios {
			for _, evidence := range scenario.Evidence {
				if evidence.Approval != "approved" {
					t.Fatalf("%s is %s", evidence.ID, evidence.Approval)
				}
			}
		}
	}
	if found := uiDiagnostics(report, "PLAN_"); len(found) != 0 {
		t.Fatalf("plan findings = %#v", found)
	}
}
