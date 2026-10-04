package stele

import (
	"fmt"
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

// preDesignFlowDigest is the digest the release before design coverage
// computed for the fixture's flow inventory.
const preDesignFlowDigest = "sha256:6e5b78078806a8df92d46e8f9c240421e23db3cb9ffc1c552dd75e535cd54e04"

// @verifies scn.designcoverage.415140a7d4b9.unit
func TestUIInventoryWithoutDesignsKeepsItsDigest(t *testing.T) {
	inventory := canonicalInventory(inventoryOf(uiFlowScope, "file", flowMembers()))
	content, err := MarshalDeterministic(inventory)
	if err != nil {
		t.Fatal(err)
	}
	if inventory.Digest != preDesignFlowDigest || strings.Contains(string(content), "designs") {
		t.Fatalf("digest = %s\n%s", inventory.Digest, content)
	}
	parsed, problem := parseUIInventory(content, flowScope(uiFixture(t)))
	if problem != "" || parsed.Digest != preDesignFlowDigest || !reflect.DeepEqual(parsed, inventory) {
		t.Fatalf("parsed = %q %#v", problem, parsed)
	}
	// An approval of it stays current.
	root := discoveredFixture(t)
	_, model := uiContext(t, root)
	if state := model.scopes[uiFlowScope]; state.approval != "approved" ||
		state.scope.Approval.InventoryDigest != preDesignFlowDigest {
		t.Fatalf("approval = %s %#v", state.approval, state.scope.Approval)
	}
}

// @verifies scn.designcoverage.f6612f525f2a.unit
func TestUIInventoryKeepsThumbnailsOutOfItsDigest(t *testing.T) {
	root := discoveredFixture(t)
	withThumbnail := func(seed byte) UiAdapterInventoryV1 {
		members := flowMembers()
		members[0].Designs = map[string]UiDesignCell{"light-wide": {
			Locator: "design/cart.png", Digest: digestOf("cart design"),
			Thumbnail: writeMedia(t, root, "artifacts/ui/thumbnails/cart.png", "image/png", pngBytes(390, 844, seed)),
		}}
		return canonicalInventory(inventoryOf(uiFlowScope, "file", members))
	}
	first, second := withThumbnail(1), withThumbnail(2)
	firstThumbnail, secondThumbnail := first.Members[0].Designs["light-wide"].Thumbnail,
		second.Members[0].Designs["light-wide"].Thumbnail
	if firstThumbnail.Digest == secondThumbnail.Digest {
		t.Fatal("the thumbnails did not differ")
	}
	if first.Digest != second.Digest || !compareInventories(&first, &second).empty() {
		t.Fatalf("digests %s %s, delta %#v", first.Digest, second.Digest, compareInventories(&first, &second))
	}
	stripped := withoutThumbnails(second)
	if stripped.Members[0].Designs["light-wide"].Thumbnail != nil || uiInventoryDigest(stripped) != second.Digest ||
		second.Members[0].Designs["light-wide"].Thumbnail == nil {
		t.Fatalf("stripped = %#v", stripped.Members[0])
	}
	// The review shows the second discovery's thumbnail, and approving writes
	// the snapshot without it.
	writeCurrentInventory(t, root, second)
	coverage := coverageOf(t, root, uiFlowScope, reviewPhasePlan)
	if thumbnail := coverage.Rows[0].Cells[0].Design.Thumbnail; thumbnail == nil ||
		thumbnail.Digest != second.Members[0].Designs["light-wide"].Thumbnail.Digest {
		t.Fatalf("review thumbnail = %#v", thumbnail)
	}
	approveUIFixture(t, root)
	snapshot := readTestFile(t, root, "openspec/changes/checkout/"+uiInventoriesDir+"/"+uiFlowScope+".json")
	if !strings.Contains(snapshot, "design/cart.png") || strings.Contains(snapshot, "thumbnail") {
		t.Fatalf("approved snapshot:\n%s", snapshot)
	}
}

func TestUIInventoryRejectsMalformedDesignDeclarations(t *testing.T) {
	scope := flowScope(uiFixture(t))
	cell := UiDesignCell{Locator: "design/cart.png", Digest: digestOf("cart")}
	for _, test := range []struct {
		cell UiDesignCell
		want string
	}{
		{cell, ""},
		{UiDesignCell{NotApplicable: "no dark cart"}, ""},
		{
			UiDesignCell{Locator: "design/cart.png", Digest: digestOf("cart"), NotApplicable: "x"},
			"member cart: designs.light-wide declares both a design and a notApplicable reason",
		},
		{
			UiDesignCell{NotApplicable: "  "},
			"designs.light-wide needs a locator with a digest, or a notApplicable reason",
		},
		{UiDesignCell{Digest: digestOf("cart")}, "designs.light-wide.locator is empty"},
		{
			UiDesignCell{Locator: "design/cart.png", Digest: "md5:1"},
			"designs.light-wide.digest must be sha256:<64 lowercase hex>",
		},
	} {
		members := flowMembers()
		members[0].Designs = map[string]UiDesignCell{"light-wide": test.cell}
		content, _ := MarshalDeterministic(inventoryOf(uiFlowScope, "file", members))
		if _, problem := parseUIInventory(content, scope); !strings.Contains(problem, test.want) ||
			(test.want == "") != (problem == "") {
			t.Fatalf("%#v: problem = %q, want %q", test.cell, problem, test.want)
		}
	}
	// A stored inventory may carry the remote reference Stele wrote; only a
	// discovered one is refused for it.
	stored := UiDesignCell{Locator: "design/cart.png", Digest: digestOf("cart"), Thumbnail: &UiMediaRef{
		Ref: "artifacts/ui/cart.png", Remote: &ArtifactRemote{Endpoint: "https://s3", Bucket: "b", Key: "k"},
	}}
	members := flowMembers()
	members[0].Designs = map[string]UiDesignCell{"light-wide": stored}
	content, _ := MarshalDeterministic(inventoryOf(uiFlowScope, "file", members))
	if _, problem := parseUIInventory(content, scope); problem != "" {
		t.Fatalf("stored remote = %q", problem)
	}
	if problem := designCellReferenceProblem(t.TempDir(), nil, scope, "light-wide", stored); problem !=
		"{member}: designs.light-wide.thumbnail carries remote, which only Stele writes" {
		t.Fatalf("discovered remote = %q", problem)
	}
	members = flowMembers()
	members[1].Designs = map[string]UiDesignCell{"dark-compact": cell}
	content, _ = MarshalDeterministic(inventoryOf(uiFlowScope, "file", members))
	if _, problem := parseUIInventory(content, scope); problem != `member address: designs.dark-compact `+
		`declares a design for variant "dark-compact", which the member does not list` {
		t.Fatalf("unlisted variant = %q", problem)
	}
}

// designedFlowDigest is the digest the release before the app map computed
// for the fixture's flow with a design and thumbnail, a member-wide design,
// and a not-applicable variant.
const designedFlowDigest = "sha256:e0fc3732332c4075a5c299c6a93732114512f11f0b4b2bf1ff0c1f508bbed13a"

// designedFlowMembers are the fixture's checkpoints with every kind of design
// declaration, and neither a screen key nor element counts.
func designedFlowMembers() []UiInventoryMember {
	members := flowMembers()
	members[0].Designs = map[string]UiDesignCell{"light-wide": {
		Locator: "design/cart.png", Selector: "cart", Digest: digestOf("cart design"),
		Thumbnail: &UiMediaRef{
			Ref: "artifacts/ui/thumbnails/cart.png", Digest: digestOf("thumb"), MediaType: "image/png", Bytes: 33,
			Width: 390, Height: 844,
		},
	}}
	members[1].Design = &UiReference{Ref: "design/address.png", Digest: digestOf("address design")}
	members[2].Designs = map[string]UiDesignCell{"dark-compact": {NotApplicable: "no dark payment"}}
	return members
}

// @verifies scn.appmap.54415c252cd8.unit
func TestUIInventoryWithoutScreenKeysOrElementsKeepsItsDigest(t *testing.T) {
	for _, test := range []struct {
		name    string
		members []UiInventoryMember
		want    string
	}{
		{"plain", flowMembers(), preDesignFlowDigest},
		{"designed", designedFlowMembers(), designedFlowDigest},
	} {
		inventory := canonicalInventory(inventoryOf(uiFlowScope, "file", test.members))
		content, err := MarshalDeterministic(inventory)
		if err != nil {
			t.Fatal(err)
		}
		if inventory.Digest != test.want || strings.Contains(string(content), `"screen"`) ||
			strings.Contains(string(content), `"elements"`) {
			t.Fatalf("%s: digest = %s\n%s", test.name, inventory.Digest, content)
		}
		parsed, problem := parseUIInventory(content, flowScope(uiFixture(t)))
		if problem != "" || parsed.Digest != test.want {
			t.Fatalf("%s: parsed = %q %s", test.name, problem, parsed.Digest)
		}
	}
	// An approval of an inventory without them stays current.
	root := discoveredFixture(t)
	_, model := uiContext(t, root)
	if state := model.scopes[uiFlowScope]; state.approval != "approved" ||
		state.scope.Approval.InventoryDigest != preDesignFlowDigest {
		t.Fatalf("approval = %s %#v", state.approval, state.scope.Approval)
	}
}

// @verifies scn.appmap.58ce571861e5.unit
func TestUIInventoryRejectsMalformedScreenKeysAndElementCounts(t *testing.T) {
	root := uiFixture(t)
	flow, components := flowScope(root), componentScope(root)
	manyTypes := make(map[string]int)
	for index := range 51 {
		manyTypes[fmt.Sprintf("type-%d", index)] = 1
	}
	component := UiInventoryMember{
		Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button"),
		Variants: map[string][]string{"light": {"render"}},
	}
	for _, test := range []struct {
		name   string
		scope  UiScope
		member UiInventoryMember
		edit   func(*UiInventoryMember)
		want   string
	}{
		{
			"component with a screen key", components, component,
			func(member *UiInventoryMember) { member.Screen = "button" },
			"member button: field screen does not apply to a component",
		},
		{
			"malformed screen key", flow, flowMembers()[0],
			func(member *UiInventoryMember) { member.Screen = "Cart Page" },
			"member cart: field screen must use lowercase letters, digits, and hyphens",
		},
		{
			"negative count", flow, flowMembers()[0],
			func(member *UiInventoryMember) { member.Elements = map[string]int{"button": -1} },
			"member cart: field elements counts -1 button, which must lie between 0 and 100000",
		},
		{
			"count above the limit", flow, flowMembers()[0],
			func(member *UiInventoryMember) { member.Elements = map[string]int{"button": 100001} },
			"member cart: field elements counts 100001 button",
		},
		{
			"fifty-one types", flow, flowMembers()[0],
			func(member *UiInventoryMember) { member.Elements = manyTypes },
			"member cart: field elements names 51 element types, at most 50 are allowed",
		},
		{
			"malformed type", flow, flowMembers()[0],
			func(member *UiInventoryMember) { member.Elements = map[string]int{"Big Button": 2} },
			`member cart: field elements has the type "Big Button"`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			member := test.member
			test.edit(&member)
			content, _ := MarshalDeterministic(inventoryOf(test.scope.ID, "file", []UiInventoryMember{member}))
			if _, problem := parseUIInventory(content, test.scope); !strings.Contains(problem, test.want) {
				t.Fatalf("problem = %q, want %q", problem, test.want)
			}
		})
	}
	// The edge counts are valid, and a screen key fits a checkpoint, a screen, and a state.
	valid := flowMembers()[0]
	valid.Screen, valid.Elements = "cart", map[string]int{"button": 0, "text": 100000}
	content, _ := MarshalDeterministic(inventoryOf(uiFlowScope, "file", []UiInventoryMember{valid}))
	if _, problem := parseUIInventory(content, flow); problem != "" {
		t.Fatalf("valid fields = %q", problem)
	}
	for _, kind := range []string{"screen", "state"} {
		surface := UiScope{
			ID: "ui.checkout.2c3d4e5f6a7b", Kind: "surface-set", Design: flow.Design,
			Variants: flow.Variants,
		}
		member := UiInventoryMember{
			Key: "receipt", Kind: kind, Title: "Receipt", SourceDigest: digestOf("receipt"), Screen: "receipt",
			Variants: map[string][]string{"light-wide": {"render"}},
		}
		content, _ := MarshalDeterministic(inventoryOf(surface.ID, "file", []UiInventoryMember{member}))
		if _, problem := parseUIInventory(content, surface); problem != "" {
			t.Fatalf("%s with a screen key = %q", kind, problem)
		}
	}

	// Discovery names the member and field, keeps the previous inventories,
	// and records the failed refresh.
	flowRoot := discoveredFixture(t)
	withSyntheticAdapter(t, flowRoot, "")
	current := readTestFile(t, flowRoot, uiInventoryArtifacts+"/"+uiFlowScope+".json")
	approved := readTestFile(t, flowRoot, "openspec/changes/checkout/"+uiInventoriesDir+"/"+uiFlowScope+".json")
	members := flowMembers()
	members[1].Elements = map[string]int{"button": -1}
	writeAdapterInventory(t, flowRoot, map[string][]UiInventoryMember{uiFlowScope: members})
	code, stdout, _ := runUI(t, flowRoot, "discover", "--change", "checkout")
	want := "invalid      " + uiFlowScope + " — the inventory is invalid: member address: " +
		"field elements counts -1 button"
	if code != 1 || !strings.Contains(stdout, want) {
		t.Fatalf("discover = %d\n%s", code, stdout)
	}
	if readTestFile(t, flowRoot, uiInventoryArtifacts+"/"+uiFlowScope+".json") != current ||
		readTestFile(t, flowRoot, "openspec/changes/checkout/"+uiInventoriesDir+"/"+uiFlowScope+".json") != approved {
		t.Fatal("a failed refresh replaced an inventory")
	}
	var discovery UiDiscoveryFile
	mustJSONUnmarshal(t, readTestFile(t, flowRoot, uiDiscoveryPath), &discovery)
	if discovery.Scopes[0].Status != "invalid" || !strings.Contains(discovery.Scopes[0].Reason, "member address") {
		t.Fatalf("refresh record = %#v", discovery.Scopes[0])
	}
}
