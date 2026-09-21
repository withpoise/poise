package stele

import (
	"reflect"
	"strings"
	"testing"
)

// @verifies scn.uiverification.fa1fa58d0759.unit
func TestUIInventoryExpandsOneFlowIntoCheckpoints(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, nil)
	report := verifyUI(t, root, "implementation", passingEvidence(t, root))
	if report.Summary.Scenarios != 3 || report.Summary.Requirements != 3 {
		t.Fatalf("summary = %#v; the checkpoints added behavior", report.Summary)
	}
	if len(report.UI.Scopes) != 1 {
		t.Fatalf("UI scopes = %#v", report.UI.Scopes)
	}
	members := make([]string, 0)
	for _, capture := range report.UI.Scopes[0].Captures {
		if !contains(members, capture.Member) {
			members = append(members, capture.Member)
		}
		if capture.State != "passed" {
			t.Fatalf("capture %s is %s", capture.ID, capture.State)
		}
	}
	if want := []string{"cart", "address", "payment", "confirmation"}; !reflect.DeepEqual(members, want) {
		t.Fatalf("members = %v, want %v", members, want)
	}
	if report.Verdicts.UI != "passed" || report.Verdicts.Overall != "pass" {
		t.Fatalf("verdicts = %#v", report.Verdicts)
	}
}

// @verifies scn.uiverification.3588b496a49b.unit
func TestUIInventoryExpandsOneComponentSetIntoComponents(t *testing.T) {
	root := uiFixture(t)
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{componentScope(root)}})
	dropFlowAnchors(t, root)
	writeFixture(t, root, "src/components.mts", "// @presents "+uiComponentScope+"\nexport function catalog() {}\n")
	writeFixture(t, root, "tests/components.test.mts", "import test from \"node:test\";\n"+
		"// @captures "+uiComponentScope+"\nvoid test(\"component captures\", () => {});\n")
	render := map[string][]string{"light": {"render"}}
	members := []UiInventoryMember{
		{Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button"), Variants: render},
		{
			Key: "button-disabled", Kind: "state", Title: "Button, disabled", State: "disabled",
			SourceDigest: digestOf("button-disabled"), Variants: render,
		},
		{
			Key: "field", Kind: "component", Title: "Field", SourceDigest: digestOf("field"),
			Variants: map[string][]string{"light": {"accessibility", "render"}},
		},
		{
			Key: "dialog", Kind: "story", Title: "Dialog", SourceDigest: digestOf("dialog"),
			Variants: map[string][]string{"light": {"interaction"}},
		},
	}
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", members))
	approveUIFixture(t, root)
	_, model := uiContext(t, root)
	got := captureIDs(requiredCaptures(model.scopes[uiComponentScope].scope, model.scopes[uiComponentScope].approved))
	want := []string{
		uiComponentScope + ".button.light.render", uiComponentScope + ".button-disabled.light.render",
		uiComponentScope + ".dialog.light.interaction", uiComponentScope + ".field.light.render",
		uiComponentScope + ".field.light.accessibility",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("captures = %v, want %v", got, want)
	}
	report := verifyUI(t, root, "implementation", passingEvidence(t, root))
	if report.Summary.Scenarios != 3 || len(report.UI.Scopes) != 1 || len(report.UI.Scopes[0].Captures) != 5 {
		t.Fatalf("report = %#v %#v", report.Summary, report.UI)
	}
	if found := uiDiagnostics(report, "UI_", "ANCHOR_UI"); len(found) != 0 {
		t.Fatalf("UI findings = %#v", found)
	}
}

// @verifies scn.uiverification.b0a189e5a7e7.unit
func TestUIInventoryDetectsComponentUpdatesOnRediscovery(t *testing.T) {
	approved := canonicalInventory(inventoryOf(uiFlowScope, "file", flowMembers()))
	for _, test := range []struct {
		name string
		edit func([]UiInventoryMember) []UiInventoryMember
		want UiInventoryDelta
	}{
		{"changed and added", func(members []UiInventoryMember) []UiInventoryMember {
			members[2].SourceDigest = digestOf("payment v2")
			return append(members, UiInventoryMember{
				Key: "review", Kind: "checkpoint", Order: 5, Title: "Review",
				SourceDigest: digestOf("review"), Variants: map[string][]string{"light-wide": {"render"}},
			})
		}, UiInventoryDelta{
			Added: []string{"review"}, Removed: []string{}, Moved: []string{},
			Changed: []string{"payment"},
		}},
		{"removed", func(members []UiInventoryMember) []UiInventoryMember {
			return members[:3]
		}, UiInventoryDelta{
			Added: []string{}, Removed: []string{"confirmation"}, Moved: []string{},
			Changed: []string{},
		}},
		{"moved", func(members []UiInventoryMember) []UiInventoryMember {
			members[1].Order, members[2].Order = 3, 2
			members[1], members[2] = members[2], members[1]
			return members
		}, UiInventoryDelta{
			Added: []string{}, Removed: []string{}, Moved: []string{"address", "payment"},
			Changed: []string{},
		}},
		{"title", func(members []UiInventoryMember) []UiInventoryMember {
			members[0].Title = "Basket"
			return members
		}, UiInventoryDelta{Added: []string{}, Removed: []string{}, Moved: []string{}, Changed: []string{"cart"}}},
		{
			"unchanged", func(members []UiInventoryMember) []UiInventoryMember { return members },
			UiInventoryDelta{Added: []string{}, Removed: []string{}, Moved: []string{}, Changed: []string{}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			current := canonicalInventory(inventoryOf(uiFlowScope, "file", test.edit(flowMembers())))
			delta := compareInventories(&approved, &current)
			if !reflect.DeepEqual(delta, test.want) {
				t.Fatalf("delta = %#v, want %#v", delta, test.want)
			}
			if (current.Digest == approved.Digest) != delta.empty() {
				t.Fatalf("digest change %v disagrees with the delta %#v", current.Digest != approved.Digest, delta)
			}
		})
	}
	if delta := compareInventories(nil, &approved); !delta.empty() || delta.summary() != "" {
		t.Fatalf("delta without an approved inventory = %#v", delta)
	}

	// Rediscovery after approval stores the refreshed inventory and shows the
	// changed and added members without touching the specifications.
	root := discoveredFixture(t)
	spec := readTestFile(t, root, "openspec/changes/checkout/specs/checkout/spec.md")
	members := flowMembers()
	members[2].SourceDigest = digestOf("payment v2")
	members = append(members, UiInventoryMember{
		Key: "review", Kind: "checkpoint", Order: 5, Title: "Review",
		SourceDigest: digestOf("review"), Variants: map[string][]string{"light-wide": {"render"}},
	})
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", members))
	_, model := uiContext(t, root)
	state := model.scopes[uiFlowScope]
	if summary := state.delta.summary(); summary != "added review; changed payment" {
		t.Fatalf("delta = %q", summary)
	}
	if state.approval != "stale" {
		t.Fatalf("approval = %s", state.approval)
	}
	if after := readTestFile(t, root, "openspec/changes/checkout/specs/checkout/spec.md"); after != spec {
		t.Fatal("rediscovery changed the specification")
	}
	if !strings.Contains(state.approved.Digest, "sha256:") || state.approved.Digest == state.current.Digest {
		t.Fatalf("digests = %s and %s", state.approved.Digest, state.current.Digest)
	}
}
