package stele

import (
	"encoding/json"
	"strings"
	"testing"
)

// @verifies scn.uiverification.3c43da0d9b57.integration
func TestUIDiscoveryStoresTheDetailedInventory(t *testing.T) {
	root := uiFixture(t)
	surface := componentScope(root)
	surface.ID, surface.Kind, surface.Title = "ui.checkout.2c3d4e5f6a7b", "surface-set", "Receipt screens"
	surface.Links = UiLinks{Requirements: []string{uiReceiptReq}}
	component := componentScope(root)
	writeUIPlan(t, root, UiPlan{
		SchemaVersion: 1, ChangeID: "checkout",
		Scopes: []UiScope{flowScope(root), component, surface},
	})
	withSyntheticAdapter(t, root, "")
	render := map[string][]string{"light": {"render"}}
	writeFixture(t, root, "src/receipt.mts", "export const receipt = 1;\n")
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{
		uiFlowScope: flowMembers(),
		uiComponentScope: {{
			Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button"),
			Variants: render,
		}},
		surface.ID: {{
			Key: "receipt-empty", Kind: "state", Title: "Empty receipt", SourceDigest: digestOf("empty"),
			Variants: render, Implementation: &UiReference{
				Ref:    "src/receipt.mts",
				Digest: uiContentDigest([]byte("export const receipt = 1;\n")),
			},
		}},
	})
	spec := readTestFile(t, root, "openspec/changes/checkout/specs/checkout/spec.md")
	code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout")
	if code != 0 {
		t.Fatalf("ui discover = %d\n%s%s", code, stdout, stderr)
	}
	for _, id := range []string{uiFlowScope, uiComponentScope, surface.ID} {
		if !strings.Contains(stdout, "✓ current      "+id) {
			t.Fatalf("output does not report %s:\n%s", id, stdout)
		}
		var stored UiAdapterInventoryV1
		mustJSONUnmarshal(t, readTestFile(t, root, uiInventoryArtifacts+"/"+id+".json"), &stored)
		if stored.Digest != uiInventoryDigest(stored) || stored.Revision != "etag-1" {
			t.Fatalf("stored inventory of %s = %#v", id, stored)
		}
	}
	var request UiAdapterRequestV1
	mustJSONUnmarshal(t, readTestFile(t, root, strings.TrimPrefix(lineAfter(stdout, "Request: "), "")), &request)
	if request.Operation != "discover" || len(request.Scopes) != 3 || request.Captures != nil ||
		!strings.HasPrefix(request.Scopes[0].Inventory, "artifacts/ui/results/") {
		t.Fatalf("request = %#v", request)
	}
	var discovery UiDiscoveryFile
	mustJSONUnmarshal(t, readTestFile(t, root, uiDiscoveryPath), &discovery)
	if len(discovery.Scopes) != 3 || discovery.Scopes[0].Status != "current" {
		t.Fatalf("discovery record = %#v", discovery)
	}
	code, stdout, _ = runUI(t, root, "show", "--change", "checkout", "--phase", "plan", "--json")
	var review UiReviewV1
	mustJSONUnmarshal(t, stdout, &review)
	if code != 0 || len(review.UiScopes) != 3 || review.UiScopes[0].Inventory.Source != "discovered" ||
		len(review.UiScopes[0].Members) != 4 || review.UiScopes[2].Members[0].Key != "receipt-empty" {
		t.Fatalf("review = %d %#v", code, review.UiScopes)
	}
	if after := readTestFile(t, root, "openspec/changes/checkout/specs/checkout/spec.md"); after != spec {
		t.Fatal("discovery changed the specification")
	}
	if report := verifyUI(t, root, "proposal", nil); report.Summary.Scenarios != 3 {
		t.Fatalf("discovery created scenarios: %#v", report.Summary)
	}

	// An invalid inventory is recorded, and the previous one is kept.
	previous := readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json")
	members := flowMembers()
	members[1].Order = 7
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiFlowScope: members})
	code, stdout, _ = runUI(t, root, "discover", "--change", "checkout", uiFlowScope)
	if code != 1 || !strings.Contains(stdout, "invalid      "+uiFlowScope+" — the inventory is invalid") {
		t.Fatalf("invalid inventory = %d\n%s", code, stdout)
	}
	if readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json") != previous {
		t.Fatal("an invalid discovery replaced the inventory")
	}
	// A member reference whose bytes changed is invalid too.
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{surface.ID: {{
		Key: "receipt-empty", Kind: "state",
		Title: "Empty receipt", SourceDigest: digestOf("empty"), Variants: render,
		Design: &UiReference{Ref: "../outside.png", Digest: digestOf("x")},
	}}})
	code, stdout, _ = runUI(t, root, "discover", "--change", "checkout", surface.ID)
	if code != 1 || !strings.Contains(stdout, "member receipt-empty: design reference ../outside.png is unsafe") {
		t.Fatalf("unsafe member reference = %d\n%s", code, stdout)
	}
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{surface.ID: {{
		Key: "receipt-empty", Kind: "state",
		Title: "Empty receipt", SourceDigest: digestOf("empty"), Variants: render,
		Implementation: &UiReference{Ref: "src/receipt.mts", Digest: digestOf("x")},
	}}})
	if _, stdout, _ := runUI(t, root, "discover", "--change", "checkout", surface.ID); !strings.Contains(stdout,
		"reference src/receipt.mts does not match its digest") {
		t.Fatalf("changed member reference:\n%s", stdout)
	}
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{surface.ID: {{
		Key: "receipt-empty", Kind: "state",
		Title: "Empty receipt", SourceDigest: digestOf("empty"), Variants: render,
		Implementation: &UiReference{Ref: "src/absent.mts", Digest: digestOf("x")},
	}}})
	if _, stdout, _ := runUI(t, root, "discover", "--change", "checkout", surface.ID); !strings.Contains(stdout,
		"reference src/absent.mts cannot be read") {
		t.Fatalf("missing member reference:\n%s", stdout)
	}
}

// lineAfter returns the rest of the first output line with a prefix.
func lineAfter(output, prefix string) string {
	for line := range strings.SplitSeq(output, "\n") {
		if rest, found := strings.CutPrefix(line, prefix); found {
			return rest
		}
	}
	return ""
}

// @verifies scn.uiverification.a4eae5dcc395.integration
func TestUIDiscoveryRefreshesARemoteInventoryWithoutProviderCode(t *testing.T) {
	root := uiFixture(t)
	withSyntheticAdapter(t, root,
		`, "providers": {"figma": {"allowedPrefixes": ["https://www.figma.com/design/AbCdEf/"]}}`)
	scope := componentScope(root)
	scope.Links = UiLinks{Requirements: []string{uiSystemReq}}
	scope.Design = UiDesign{
		Provider: "figma", Locator: "https://www.figma.com/design/AbCdEf/Shop?node-id=4-2",
		Selector: "components", Digest: digestOf("figma collection v1"),
	}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	render := map[string][]string{"light": {"render"}}
	button := UiInventoryMember{
		Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button v1"),
		Variants: render,
	}
	field := UiInventoryMember{
		Key: "field", Kind: "component", Title: "Field", SourceDigest: digestOf("field v1"),
		Variants: render,
	}
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiComponentScope: {button, field}})
	if code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout"); code != 0 {
		t.Fatalf("first discovery = %d\n%s%s", code, stdout, stderr)
	}
	approveUIFixture(t, root)

	// The provider's collection changes one component and adds another.
	button.SourceDigest = digestOf("button v2")
	dialog := UiInventoryMember{
		Key: "dialog", Kind: "component", Title: "Dialog", SourceDigest: digestOf("dialog v1"),
		Variants: render,
	}
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiComponentScope: {button, dialog, field}})
	writeFixture(t, root, "adapter-revision.txt", "2")
	code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout", "--json")
	if code != 0 {
		t.Fatalf("refresh = %d\n%s%s", code, stdout, stderr)
	}
	var result uiServiceResult
	mustJSONUnmarshal(t, stdout, &result)
	delta := result.Review.UiScopes[0].Inventory.Delta
	if strings.Join(delta.Added, ",") != "dialog" || strings.Join(delta.Changed, ",") != "button" ||
		len(delta.Removed)+len(delta.Moved) != 0 || result.Review.UiScopes[0].Approval.State != "stale" {
		t.Fatalf("refresh review = %#v", result.Review.UiScopes[0])
	}
	var request UiAdapterRequestV1
	mustJSONUnmarshal(t, readTestFile(t, root, result.Request), &request)
	if request.Scopes[0].Design.Locator != scope.Design.Locator || request.Scopes[0].Design.Provider != "figma" {
		t.Fatalf("the request lacks the opaque locator: %#v", request.Scopes[0].Design)
	}
	_, stdout, _ = runUI(t, root, "discover", "--change", "checkout")
	if !strings.Contains(stdout,
		uiComponentScope+" changed against its approved inventory: added dialog; changed button") {
		t.Fatalf("human refresh output:\n%s", stdout)
	}
	// Stele's own code names no provider: it only runs the configured command.
	for _, source := range []string{"ui_adapter.go", "ui_scope.go", "ui_reference.go"} {
		if content := readTestFile(t, ".", source); strings.Contains(strings.ToLower(content), "figma") {
			t.Fatalf("%s mentions a concrete provider", source)
		}
	}
	var stored UiAdapterInventoryV1
	_ = json.Unmarshal([]byte(readTestFile(t, root, uiInventoryArtifacts+"/"+uiComponentScope+".json")), &stored)
	if stored.Revision != "etag-2" || len(stored.Members) != 3 {
		t.Fatalf("stored refresh = %#v", stored)
	}
}

// @verifies scn.designcoverage.6466d97ff123.integration
func TestUIDiscoveryRejectsMalformedDesignDeclarations(t *testing.T) {
	root := capturedFixture(t)
	writeFixture(t, root, "design/cart-light.png", "cart light")
	cartLight := UiDesignCell{Locator: "design/cart-light.png", Digest: uiContentDigest([]byte("cart light"))}
	thumbnail := writeMedia(t, root, "artifacts/ui/thumbnails/cart.png", "image/png", pngBytes(390, 844, 1))
	valid := flowMembers()
	valid[0].Designs = map[string]UiDesignCell{"light-wide": {
		Locator: cartLight.Locator, Digest: cartLight.Digest, Thumbnail: thumbnail,
	}}
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiFlowScope: valid})
	if code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout"); code != 0 {
		t.Fatalf("valid designs = %d\n%s%s", code, stdout, stderr)
	}
	current := readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json")
	approved := readTestFile(t, root, "openspec/changes/checkout/"+uiInventoriesDir+"/"+uiFlowScope+".json")
	if !strings.Contains(current, `"thumbnail"`) {
		t.Fatalf("the discovered inventory lost its thumbnail:\n%s", current)
	}
	for _, test := range []struct {
		name    string
		member  int
		designs map[string]UiDesignCell
		want    string
	}{
		{
			"unlisted variant", 1,
			map[string]UiDesignCell{"dark-compact": cartLight},
			`member address: designs.dark-compact declares a design for variant "dark-compact", ` +
				"which the member does not list",
		},
		{
			"design and reason", 0,
			map[string]UiDesignCell{"light-wide": {
				Locator: cartLight.Locator, Digest: cartLight.Digest, NotApplicable: "none",
			}},
			"member cart: designs.light-wide declares both a design and a notApplicable reason",
		},
		{
			"changed file", 0,
			map[string]UiDesignCell{"light-wide": {Locator: cartLight.Locator, Digest: digestOf("x")}},
			"member cart: designs.light-wide.locator design/cart-light.png does not match its digest",
		},
		{
			"missing file", 0,
			map[string]UiDesignCell{"light-wide": {Locator: "design/absent.png", Digest: digestOf("x")}},
			"member cart: designs.light-wide.locator design/absent.png cannot be read",
		},
		{
			"escaping file", 0,
			map[string]UiDesignCell{"light-wide": {Locator: "../cart.png", Digest: digestOf("x")}},
			"UI_REFERENCE_UNSAFE: member cart: designs.light-wide.locator ../cart.png is unsafe",
		},
		{
			"thumbnail under src", 0,
			map[string]UiDesignCell{"light-wide": {
				Locator: cartLight.Locator, Digest: cartLight.Digest,
				Thumbnail: &UiMediaRef{
					Ref: "src/cart.png", Digest: thumbnail.Digest, MediaType: "image/png", Bytes: 33,
					Width: 390, Height: 844,
				},
			}},
			"UI_REFERENCE_UNSAFE: member cart: designs.light-wide.thumbnail src/cart.png is unsafe: " +
				"a thumbnail must lie under artifacts/ui/",
		},
		{
			"thumbnail metadata", 0,
			map[string]UiDesignCell{"light-wide": {
				Locator: cartLight.Locator, Digest: cartLight.Digest,
				Thumbnail: &UiMediaRef{
					Ref: thumbnail.Ref, Digest: thumbnail.Digest, MediaType: "video/webm", Bytes: 33,
				},
			}},
			"member cart: designs.light-wide.thumbnail " + thumbnail.Ref + " is invalid: media type video/webm " +
				"cannot be a thumbnail reference",
		},
		{
			"thumbnail bytes", 0,
			map[string]UiDesignCell{"light-wide": {
				Locator: cartLight.Locator, Digest: cartLight.Digest,
				Thumbnail: &UiMediaRef{
					Ref: thumbnail.Ref, Digest: digestOf("x"), MediaType: "image/png", Bytes: 33,
					Width: 390, Height: 844,
				},
			}},
			"UI_MEDIA_DIGEST_MISMATCH: member cart: designs.light-wide.thumbnail reference " + thumbnail.Ref +
				" does not match its digest",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			members := flowMembers()
			members[test.member].Designs = test.designs
			writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiFlowScope: members})
			code, stdout, _ := runUI(t, root, "discover", "--change", "checkout")
			if code != 1 || !strings.Contains(stdout, "invalid      "+uiFlowScope+" — the inventory is invalid: "+
				test.want) {
				t.Fatalf("discover = %d\n%s", code, stdout)
			}
			snapshot := "openspec/changes/checkout/" + uiInventoriesDir + "/" + uiFlowScope + ".json"
			if readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json") != current ||
				readTestFile(t, root, snapshot) != approved {
				t.Fatal("a failed refresh replaced an inventory")
			}
			var discovery UiDiscoveryFile
			mustJSONUnmarshal(t, readTestFile(t, root, uiDiscoveryPath), &discovery)
			if discovery.Scopes[0].Status != "invalid" || !strings.Contains(discovery.Scopes[0].Reason, test.want) {
				t.Fatalf("refresh record = %#v", discovery.Scopes[0])
			}
		})
	}
}

func TestUIDiscoveryChecksRemoteDesignLocators(t *testing.T) {
	root := uiFixture(t)
	withSyntheticAdapter(t, root,
		`, "providers": {"figma": {"allowedPrefixes": ["https://www.figma.com/design/AbCdEf/"]}}`)
	scope := componentScope(root)
	scope.Design = UiDesign{
		Provider: "figma", Locator: "https://www.figma.com/design/AbCdEf/Shop", Digest: digestOf("figma"),
	}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	button := func(locator string) UiInventoryMember {
		return UiInventoryMember{
			Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button"),
			Variants: map[string][]string{"light": {"render"}},
			Designs:  map[string]UiDesignCell{"light": {Locator: locator, Digest: digestOf("frame")}},
		}
	}
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiComponentScope: {
		button("https://www.figma.com/design/AbCdEf/Shop?node-id=1-2"),
	}})
	if code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout"); code != 0 {
		t.Fatalf("allowed locator = %d\n%s%s", code, stdout, stderr)
	}
	writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiComponentScope: {
		button("https://www.figma.com/design/AbCdEf/Shop?token=secret"),
	}})
	code, stdout, _ := runUI(t, root, "discover", "--change", "checkout")
	if code != 1 || !strings.Contains(stdout, "UI_REFERENCE_UNSAFE: member button: designs.light.locator "+
		"https://www.figma.com/design/AbCdEf/Shop?token=REDACTED is unsafe") || strings.Contains(stdout, "secret") {
		t.Fatalf("credential locator = %d\n%s", code, stdout)
	}
}

// @verifies scn.appmap.824576a5caac.unit
func TestUIDiscoveryBindsScreenKeysButNotElementCountsToTheApproval(t *testing.T) {
	root := uiFixture(t)
	withSyntheticAdapter(t, root, "")
	discover := func(members []UiInventoryMember) {
		t.Helper()
		writeAdapterInventory(t, root, map[string][]UiInventoryMember{uiFlowScope: members})
		if code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout"); code != 0 {
			t.Fatalf("ui discover = %d\n%s%s", code, stdout, stderr)
		}
	}
	state := func() *uiScopeState {
		_, model := uiContext(t, root)
		return model.scopes[uiFlowScope]
	}
	members := flowMembers()
	members[0].Elements = map[string]int{"button": 2}
	discover(members)
	approveUIFixture(t, root)
	before := state()
	if before.approval != "approved" {
		t.Fatalf("approval = %s", before.approval)
	}

	// Changed element counts keep the digest and the approval, and the map
	// shows them.
	members[0].Elements = map[string]int{"button": 5, "text": 3}
	discover(members)
	counted := state()
	if counted.current.Digest != before.current.Digest || counted.approval != "approved" ||
		!counted.delta.empty() || counted.current.Members[0].Elements["button"] != 5 {
		t.Fatalf("counts: digest %s -> %s, approval %s, delta %#v", before.current.Digest, counted.current.Digest,
			counted.approval, counted.delta)
	}
	appMap, err := ComposeAppMap(root, AppMapRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if appMap.Counts.Elements.Total != 8 || appMap.Counts.Elements.ByType["button"] != 5 {
		t.Fatalf("element counts = %#v", appMap.Counts.Elements)
	}
	snapshot := readTestFile(t, root, "openspec/changes/checkout/"+uiInventoriesDir+"/"+uiFlowScope+".json")
	if !strings.Contains(snapshot, `"button": 2`) {
		t.Fatalf("the approved snapshot lost the counts it was approved with:\n%s", snapshot)
	}

	// A new screen key changes the digest, marks the checkpoint changed, and
	// makes the approval stale.
	members[0].Screen = "cart-page"
	discover(members)
	keyed := state()
	if keyed.current.Digest == before.current.Digest || strings.Join(keyed.delta.Changed, ",") != "cart" ||
		keyed.approval != "stale" {
		t.Fatalf("screen key: digest %s, delta %#v, approval %s", keyed.current.Digest, keyed.delta, keyed.approval)
	}
}
