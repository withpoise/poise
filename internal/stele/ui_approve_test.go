package stele

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const uiSnapshotPath = "openspec/changes/checkout/ui-inventories/" + uiFlowScope + ".json"

// @verifies scn.uiverification.b7f3bace7aa3.unit
func TestUIApprovalGoesStaleWhenTheInventoryChanges(t *testing.T) {
	for _, test := range []struct {
		name, want string
		edit       func([]UiInventoryMember) []UiInventoryMember
	}{
		{"added", "added review", func(members []UiInventoryMember) []UiInventoryMember {
			return append(members, UiInventoryMember{
				Key: "review", Kind: "checkpoint", Order: 5, Title: "Review",
				SourceDigest: digestOf("review"), Variants: map[string][]string{"light-wide": {"render"}},
			})
		}},
		{"removed", "removed confirmation", func(members []UiInventoryMember) []UiInventoryMember {
			return members[:3]
		}},
		{"reordered", "moved address, payment", func(members []UiInventoryMember) []UiInventoryMember {
			members[1].Order, members[2].Order = 3, 2
			return []UiInventoryMember{members[0], members[2], members[1], members[3]}
		}},
		{"changed", "changed cart", func(members []UiInventoryMember) []UiInventoryMember {
			members[0].SourceDigest = digestOf("cart v2")
			return members
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := discoveredFixture(t)
			storeMatchedResults(t, root, nil)
			_, before := uiContext(t, root)
			writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", test.edit(flowMembers())))
			report, model := uiContext(t, root)
			state := model.scopes[uiFlowScope]
			if state.current.Digest == before.scopes[uiFlowScope].current.Digest {
				t.Fatal("the inventory digest did not change")
			}
			stale := diagnosticsWithCode(report.Diagnostics, "UI_MAPPING_APPROVAL_STALE")
			if len(stale) != 1 || !strings.Contains(stale[0].Message, test.want) {
				t.Fatalf("UI_MAPPING_APPROVAL_STALE = %#v, want %q", stale, test.want)
			}
			for _, capture := range state.captures {
				if capture.result != nil && capture.state != "stale" {
					t.Fatalf("earlier capture %s is %s", capture.capture.ID, capture.state)
				}
			}
			review := composeUIReview(report, model, changeScope("checkout"), "plan", uiReviewSelection{})
			if summary := review.UiScopes[0].Inventory.Delta.summary(); !strings.Contains(summary, test.want) {
				t.Fatalf("review delta = %q", summary)
			}
		})
	}
}

// @verifies scn.uiverification.9df9288386b7.unit
func TestUIApprovalReportsAnUnapprovedMapping(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	report := verifyUI(t, root, "proposal", nil)
	unapproved := diagnosticsWithCode(report.Diagnostics, "UI_MAPPING_UNAPPROVED")
	if len(unapproved) != 1 || identityOf(unapproved[0]) != uiFlowScope || report.Verdicts.Linkage != "fail" {
		t.Fatalf("UI_MAPPING_UNAPPROVED = %#v", unapproved)
	}
	for _, want := range []string{uiFlowScope, uiJourneyReq, uiJourneyScn, "file " + uiDesignPath} {
		if !strings.Contains(unapproved[0].Message, want) {
			t.Fatalf("the finding does not name %q: %s", want, unapproved[0].Message)
		}
	}
	// Without any inventory the mapping has nothing to approve yet.
	removeFixture(t, root, uiInventoryArtifacts)
	report = verifyUI(t, root, "proposal", nil)
	if missing := diagnosticsWithCode(report.Diagnostics, "UI_INVENTORY_MISSING"); len(missing) != 1 {
		t.Fatalf("UI_INVENTORY_MISSING = %#v", missing)
	}
}

// @verifies scn.uiverification.e6f8a50f31f4.unit
func TestUIApprovalGoesStaleWhenTheDesignOrMappingChanges(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*UiScope)
	}{
		{"design digest", func(scope *UiScope) { scope.Design.Digest = digestOf("new design") }},
		{"selector", func(scope *UiScope) { scope.Design.Selector = "checkout-v2" }},
		{"entrypoint", func(scope *UiScope) { scope.Entrypoint.Ref = "checkout/express" }},
		{"variant list", func(scope *UiScope) { scope.Variants = scope.Variants[:1] }},
		{"variant environment", func(scope *UiScope) { scope.Variants[1].Theme = "sepia" }},
		{"linked behavior", func(scope *UiScope) { scope.Links.Requirements = nil }},
		{"behavioral evidence", func(scope *UiScope) { scope.Links.BehaviorEvidence = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := twoScopeFixture(t)
			plan := readUIPlanFile(t, root)
			for index := range plan.Scopes {
				if plan.Scopes[index].ID == uiFlowScope {
					test.edit(&plan.Scopes[index])
				}
			}
			writeUIPlan(t, root, plan)
			// The design-system scenario only gains whitespace.
			writeFixture(t, root, "openspec/changes/checkout/specs/checkout/spec.md", strings.Replace(uiSpec,
				"- **WHEN** a component is used", "-   **WHEN**  a component\n  is used", 1))
			report := verifyUI(t, root, "proposal", nil)
			stale := diagnosticsWithCode(report.Diagnostics, "UI_MAPPING_APPROVAL_STALE")
			if len(stale) != 1 || identityOf(stale[0]) != uiFlowScope ||
				!strings.Contains(stale[0].Message, "its mapping changed") {
				t.Fatalf("UI_MAPPING_APPROVAL_STALE = %#v", stale)
			}
		})
	}
	// A title or preview edit is presentation and keeps the approval.
	root := twoScopeFixture(t)
	plan := readUIPlanFile(t, root)
	plan.Scopes[0].Title, plan.Scopes[0].Design.Preview = "Renamed", uiDesignPath
	writeUIPlan(t, root, plan)
	if report := verifyUI(t, root, "proposal", nil); report.Verdicts.Linkage != "pass" {
		t.Fatalf("a presentation edit made an approval stale: %#v", report.Diagnostics)
	}
	// A deleted snapshot cannot back its approval.
	removeFixture(t, root, uiSnapshotPath)
	if report := verifyUI(t, root, "proposal", nil); len(diagnosticsWithCode(report.Diagnostics,
		"UI_MAPPING_APPROVAL_STALE")) != 1 {
		t.Fatalf("an approval without its snapshot is not stale: %#v", report.Diagnostics)
	}
}

// twoScopeFixture has an approved flow scope and an approved design-system
// scope linked to the components scenario.
func twoScopeFixture(t *testing.T) string {
	t.Helper()
	root := uiFixture(t)
	component := componentScope(root)
	component.Links = UiLinks{Scenarios: []string{uiSystemScn}}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flowScope(root), component}})
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{{
		Key:  "button",
		Kind: "component", Title: "Button", SourceDigest: digestOf("button"),
		Variants: map[string][]string{"light": {"render"}},
	}}))
	writeFixture(t, root, "src/components.mts", "// @presents "+uiComponentScope+"\nexport function catalog() {}\n"+
		"// @captures "+uiComponentScope+"\nexport function captureCatalog() {}\n")
	approveUIFixture(t, root)
	if report := verifyUI(t, root, "proposal", nil); report.Verdicts.Linkage != "pass" {
		t.Fatalf("the two-scope fixture does not pass: %#v", report.Diagnostics)
	}
	return root
}

// @verifies scn.uiverification.abb9fde76845.unit
func TestUIApprovalRecordsAConfirmationGivenInChat(t *testing.T) {
	root := uiFixture(t)
	component := componentScope(root)
	component.Links = UiLinks{Scenarios: []string{uiSystemScn}}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flowScope(root), component}})
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{{
		Key:  "button",
		Kind: "component", Title: "Button", SourceDigest: digestOf("button"),
		Variants: map[string][]string{"light": {"render"}},
	}}))
	linkage := readTestFile(t, root, "openspec/changes/checkout/linkage-plan.json")
	stubUIApproval(t)
	code, stdout, stderr := runUI(t, root, "approve", "--change", "checkout", "--confirmed-in-chat",
		"--expect-digest", planUIDigest(t, root))
	if code != 0 {
		t.Fatalf("ui approve = %d\n%s%s", code, stdout, stderr)
	}
	for _, id := range []string{uiFlowScope, uiComponentScope} {
		if !strings.Contains(stdout, "✓ approved UI mapping "+id+" by Jens (via agent-confirmed)") {
			t.Fatalf("output does not name %s:\n%s", id, stdout)
		}
	}
	_, model := uiContext(t, root)
	for _, scope := range readUIPlanFile(t, root).Scopes {
		approval := scope.Approval
		state := model.scopes[scope.ID]
		if approval == nil || approval.Approver != "Jens" || approval.Date != "2026-09-17" ||
			approval.Via != "agent-confirmed" || approval.Digest != state.mapping ||
			approval.InventoryDigest != state.current.Digest || state.approval != "approved" {
			t.Fatalf("approval of %s = %#v (state %s)", scope.ID, approval, state.approval)
		}
		snapshot := readTestFile(t, root, "openspec/changes/checkout/ui-inventories/"+scope.ID+".json")
		stored := readTestFile(t, root, uiInventoryArtifacts+"/"+scope.ID+".json")
		if snapshot != stored {
			t.Fatalf("the snapshot of %s differs from the reviewed inventory", scope.ID)
		}
	}
	if after := readTestFile(t, root, "openspec/changes/checkout/linkage-plan.json"); after != linkage {
		t.Fatal("UI approval changed linkage-plan.json")
	}
	// A second run has nothing left to decide.
	if _, stdout, _ := runUI(t, root, "approve", "--change", "checkout", "--confirmed-in-chat",
		"--expect-digest", planUIDigest(t, root)); !strings.Contains(
		stdout, "No pending or stale UI mappings were decided.") {
		t.Fatalf("second run = %s", stdout)
	}
}

// @verifies scn.uiverification.cccc8149ecec.unit
func TestUIApprovalIsNeverInferred(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	stubUIApproval(t)
	starts := 0
	original := startUIAdapter
	t.Cleanup(func() { startUIAdapter = original })
	startUIAdapter = func(process uiProcess) (int, error) {
		starts++
		return 0, nil
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "change": "checkout", `+
		`"ui": {"adapter": {"command": ["adapter"]}}}`)
	plan := readTestFile(t, root, uiPlanPath)
	if code, stdout, stderr := runApprove(t, root, "--change", "checkout", "--confirmed-in-chat",
		"--expect-digest", changePlanDigest(t, root, "checkout")); code != 0 {
		t.Fatalf("approve = %d\n%s%s", code, stdout, stderr)
	}
	if code, _, _ := runUI(t, root, "show", "--change", "checkout"); code != 0 {
		t.Fatalf("ui show = %d", code)
	}
	if code, _, _ := runUI(t, root, "discover", "--change", "checkout"); code != 1 {
		t.Fatalf("ui discover = %d", code)
	}
	if code, _, stderr := runUI(t, root, "capture", "--change", "checkout", uiFlowScope); code != 2 ||
		!strings.Contains(stderr, "is not approved") {
		t.Fatalf("ui capture = %d\n%s", code, stderr)
	}
	// Matching results for every capture of the pending scope change nothing.
	_, model := uiContext(t, root)
	state := model.scopes[uiFlowScope]
	stored := make([]UiStoredCapture, 0)
	for _, capture := range state.captures {
		result := matchedResult(t, root, state, capture.capture)
		result.InventoryDigest = state.current.Digest
		stored = append(stored, result)
	}
	if err := writeUIResultsFile(root, uiResultsPath, stored); err != nil {
		t.Fatal(err)
	}
	if after := readTestFile(t, root, uiPlanPath); after != plan {
		t.Fatal("a command other than ui approve wrote the UI plan")
	}
	report := verifyUI(t, root, "proposal", nil)
	if unapproved := diagnosticsWithCode(report.Diagnostics, "UI_MAPPING_UNAPPROVED"); len(unapproved) != 1 {
		t.Fatalf("UI_MAPPING_UNAPPROVED = %#v", unapproved)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(uiSnapshotPath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a snapshot was written: %v", err)
	}
	if starts != 1 {
		t.Fatalf("the adapter ran %d times; only discovery runs it", starts)
	}
}

// @verifies scn.uiverification.1f0f00472cd6.unit
func TestUIApprovalRefusesSilentApproval(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	plan := readTestFile(t, root, uiPlanPath)
	stubApprovalEnvironment(t, false, "")
	code, stdout, stderr := runUI(t, root, "approve", "--change", "checkout")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "--confirmed-in-chat") ||
		!strings.Contains(stderr, "interactive terminal") || !strings.Contains(stderr, "--all --yes") {
		t.Fatalf("ui approve = %d\n%s%s", code, stdout, stderr)
	}
	if after := readTestFile(t, root, uiPlanPath); after != plan {
		t.Fatal("silent approval wrote the plan")
	}
	for _, arguments := range [][]string{{"--yes"}, {"--all", "--confirmed-in-chat"}} {
		arguments = append([]string{"approve", "--change", "checkout"}, arguments...)
		if code, _, _ := runUI(t, root, arguments...); code != 2 {
			t.Fatalf("%v = %d", arguments, code)
		}
	}
}

func TestUIApprovalInteractiveReview(t *testing.T) {
	root := twoScopeFixture(t)
	plan := readUIPlanFile(t, root)
	for index := range plan.Scopes {
		plan.Scopes[index].Approval = nil
		plan.Scopes[index].Design.Selector = "catalog"
		plan.Scopes[index].Target = ""
	}
	writeUIPlan(t, root, plan)
	members := flowMembers()
	members[0].Title = "Basket"
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", members))
	stubApprovalEnvironment(t, true, "maybe\nr\n")
	code, stdout, _ := runUI(t, root, "approve", "--change", "checkout")
	for _, want := range []string{
		uiComponentScope + " component-set Design system (pending)",
		"behavior:   " + uiSystemScn + " Components render",
		"design:     file design/checkout.png selector catalog",
		"variant:    light (theme light, locale en-US, viewport 800x600@1)",
		"inventory:  1 member", uiFlowScope + " flow Checkout journey (pending)", "changes:    changed cart",
		"Rejected, revise these UI mappings and ask again: " + uiFlowScope,
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("interactive output lacks %q:\n%s", want, stdout)
		}
	}
	if code != 0 || strings.Contains(stdout, "✓ approved") {
		t.Fatalf("interactive run = %d\n%s", code, stdout)
	}
	stubApprovalEnvironment(t, true, "a\n\n")
	if _, stdout, _ := runUI(t, root, "approve", "--change", "checkout", "--by", "Ada"); !strings.Contains(stdout,
		"✓ approved UI mapping "+uiFlowScope+" by Ada (via cli)") || strings.Contains(stdout, uiComponentScope+" by") {
		t.Fatalf("second interactive run:\n%s", stdout)
	}
	stubApprovalEnvironment(t, true, "")
	if _, stdout, _ := runUI(t, root, "approve", "--change", "checkout", uiComponentScope); !strings.HasSuffix(stdout,
		"[a/r/s] \nNo pending or stale UI mappings were decided.\n") {
		t.Fatalf("end of input:\n%s", stdout)
	}
}

func TestUIApprovalFailures(t *testing.T) {
	root := uiFixture(t)
	stubUIApproval(t)
	for _, test := range []struct {
		name  string
		setup func()
		args  []string
		want  string
	}{
		{"no inventory", func() {}, nil, "has no inventory to approve"},
		{"unknown selection", func() {}, []string{"ui.checkout.999999999999"}, "names no UI scope"},
		{"invalid plan", func() {
			writeFixture(t, root, uiPlanPath, `{"schemaVersion": 1, "scopes": [{"kind": "journey"}]}`)
		}, nil, "fix the UI plan before approving"},
		{"stale review", func() {
			writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flowScope(root)}})
			writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
		}, []string{"--expect-digest", digestOf("old view")}, "changed since it was shown"},
		{"missing specs", func() {
			writeFixture(t, root, "openspec/changes/checkout/specs/checkout/spec.md", "")
			removeFixture(t, root, "openspec/changes/checkout/specs")
		}, nil, "has no delta specs"},
		{"no approver", func() { gitUserName = func(string) string { return "" } }, nil, "no approver"},
	} {
		test.setup()
		code, _, stderr := runUI(t, root, append([]string{"approve", "--change", "checkout", "--all", "--yes"},
			test.args...)...)
		if code != 2 || !strings.Contains(stderr, test.want) {
			t.Fatalf("%s: code %d, stderr %s", test.name, code, stderr)
		}
	}
	stubUIApproval(t)
	empty := evidenceFixture(t)
	if code, stdout, stderr := runUI(t, empty, "approve", "--change", "example", "--all", "--yes"); code != 0 ||
		!strings.Contains(stdout, "has no UI plan") {
		t.Fatalf("no plan = %d %s%s", code, stdout, stderr)
	}
}

func TestUIApprovalExpectedDigest(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	report, model := uiContext(t, root)
	digest := composeUIReview(report, model, changeScope("checkout"), "plan", uiReviewSelection{}).Digest
	stubUIApproval(t)
	if code, stdout, stderr := runUI(t, root, "approve", "--change", "checkout", "--all", "--yes",
		"--expect-digest", digest); code != 0 || !strings.Contains(stdout, "✓ approved") {
		t.Fatalf("ui approve = %d\n%s%s", code, stdout, stderr)
	}
}

func TestUIApprovalWritesPlanAndSnapshotsTogether(t *testing.T) {
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	plan := readTestFile(t, root, uiPlanPath)
	stubUIApproval(t)
	original := renameFile
	t.Cleanup(func() { renameFile = original })
	renames := 0
	renameFile = func(from, to string) error {
		renames++
		if renames == 2 {
			return errors.New("disk full")
		}
		return original(from, to)
	}
	if code, _, stderr := runUI(t, root, "approve", "--change", "checkout", "--all", "--yes"); code != 2 ||
		!strings.Contains(stderr, "disk full") {
		t.Fatalf("failed write = %d %s", code, stderr)
	}
	if after := readTestFile(t, root, uiPlanPath); after != plan {
		t.Fatal("the plan changed although its snapshot was not written")
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(uiSnapshotPath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a snapshot remains after the failed write: %v", err)
	}
	leftovers, _ := filepath.Glob(filepath.Join(root, "openspec/changes/checkout/.*.tmp"))
	if len(leftovers) != 0 {
		t.Fatalf("temporary files remain: %v", leftovers)
	}

	// A replaced file gets its previous content back.
	path := filepath.Join(root, "restore.json")
	writeFixture(t, root, "restore.json", "before")
	renames = 0
	if err := writeFilesTogether(map[string][]byte{path: []byte("after"), path + ".z": []byte("new")}); err == nil {
		t.Fatal("the second rename did not fail")
	}
	if readTestFile(t, root, "restore.json") != "before" {
		t.Fatal("the replaced file was not restored")
	}

	// A temporary file that cannot be written leaves nothing behind.
	renameFile = original
	originalCreate := createTemporaryFile
	t.Cleanup(func() { createTemporaryFile = originalCreate })
	created := 0
	createTemporaryFile = func(directory, pattern string) (*os.File, error) {
		created++
		if created == 2 {
			return nil, errors.New("no space")
		}
		return originalCreate(directory, pattern)
	}
	if err := writeFilesTogether(map[string][]byte{path: []byte("x"), path + ".y": []byte("y")}); err == nil {
		t.Fatal("the failed temporary file was not reported")
	}
	if readTestFile(t, root, "restore.json") != "before" {
		t.Fatal("a failed temporary file changed the target")
	}
	blocked := filepath.Join(root, "restore.json", "child.json")
	if err := writeFilesTogether(map[string][]byte{blocked: []byte("x")}); err == nil {
		t.Fatal("a directory below a file was created")
	}
	createTemporaryFile = func(directory, pattern string) (*os.File, error) {
		file, err := originalCreate(directory, pattern)
		_ = file.Close()
		return file, err
	}
	if _, err := writeTemporary(path, []byte("x")); err == nil {
		t.Fatal("writing a closed temporary file succeeded")
	}
}

// @verifies scn.designcoverage.2783f32b4f10.unit
func TestUIApprovalGoesStaleWhenADesignIsAdded(t *testing.T) {
	root := discoveredFixture(t)
	before := readUIPlanFile(t, root).Scopes[0].Approval.InventoryDigest
	members := flowMembers()
	members[0].Designs = map[string]UiDesignCell{"dark-compact": {
		Locator: "design/cart-dark.png", Digest: digestOf("cart dark"),
	}}
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", members))
	_, model := uiContext(t, root)
	if state := model.scopes[uiFlowScope]; state.current.Digest == before || state.approval != "stale" {
		t.Fatalf("inventory %s approval %s", state.current.Digest, state.approval)
	}
	found := uiDiagnostics(verifyUI(t, root, "proposal", nil), "UI_MAPPING_APPROVAL_STALE")
	if len(found) != 1 || !strings.Contains(found[0].Message, "changed cart") {
		t.Fatalf("findings = %#v", found)
	}
	stubApprovalEnvironment(t, true, "s\n")
	code, stdout, _ := runUI(t, root, "approve", "--change", "checkout")
	for _, want := range []string{
		"  coverage    1 present · 0 missing-required · 5 missing-optional · 2 not-applicable " +
			"(light-wide optional, dark-compact optional)\n",
		"    1. cart (changed)  light-wide ○ missing-optional · dark-compact ✓ present\n",
		"    recording  light-wide – not-applicable · dark-compact ✓ present (payment) · design " + uiDesignPath + "\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("approval review lacks %q:\n%s", want, stdout)
		}
	}
	if code != 0 || readUIPlanFile(t, root).Scopes[0].Approval.InventoryDigest != before {
		t.Fatalf("skipping changed the approval: %d\n%s", code, stdout)
	}
}

// @verifies scn.designcoverage.f4e84b08fe64.unit
func TestUIApprovalBindsADeclaredScopePolicy(t *testing.T) {
	root := twoScopeFixture(t)
	plan := readUIPlanFile(t, root)
	flowBefore, componentBefore := plan.Scopes[0].Approval.Digest, plan.Scopes[1].Approval.Digest
	plan.Scopes[0].DesignCoverage = &UiDesignCoveragePolicy{Variants: map[string]string{"light-wide": "optional"}}
	writeUIPlan(t, root, plan)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"ui": {"designCoverage": {"missing": "required"}}}`)
	_, model := uiContext(t, root)
	flow, component := model.scopes[uiFlowScope], model.scopes[uiComponentScope]
	if flow.approval != "stale" || flow.mapping == flowBefore {
		t.Fatalf("flow %s %s", flow.approval, flow.mapping)
	}
	if component.approval != "approved" || component.mapping != componentBefore {
		t.Fatalf("component %s %s", component.approval, component.mapping)
	}
	report := verifyUI(t, root, "proposal", nil)
	stale := uiDiagnostics(report, "UI_MAPPING_APPROVAL_STALE")
	if len(stale) != 1 || pointerValue(stale[0].IdentityID) != uiFlowScope {
		t.Fatalf("stale findings = %#v", stale)
	}
	if cells := cellStates(designCoverage(component, model.config, reviewPhasePlan, nil)); cells[0] !=
		"button: light=missing-required" {
		t.Fatalf("component cells = %v", cells)
	}
	missing := uiDiagnostics(report, "UI_DESIGN_MISSING")
	if len(missing) != 3 || !strings.Contains(missing[len(missing)-1].Message, "member button in variant light") {
		t.Fatalf("design findings = %#v", missing)
	}
}

const uiLogPath = "openspec/changes/checkout/approval-log.json"

// pendingTwoScopeFixture has the flow and component scopes pending, each
// with a current inventory.
func pendingTwoScopeFixture(t *testing.T) string {
	t.Helper()
	root := uiFixture(t)
	component := componentScope(root)
	component.Links = UiLinks{Scenarios: []string{uiSystemScn}}
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flowScope(root), component}})
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	writeCurrentInventory(t, root, inventoryOf(uiComponentScope, "file", []UiInventoryMember{{
		Key: "button", Kind: "component", Title: "Button", SourceDigest: digestOf("button"),
		Variants: map[string][]string{"light": {"render"}},
	}}))
	return root
}

// readUILog reads the approval log beside the checkout UI plan.
func readUILog(t *testing.T, root string) ApprovalLog {
	t.Helper()
	log, err := readApprovalLog(diskFiles{}, filepath.Join(root, uiLogPath))
	if err != nil {
		t.Fatal(err)
	}
	return log
}

// @verifies scn.uiverification.b47ba4b7412e.unit
func TestUIApprovalRefusesAConfirmationWithoutTheShownDigest(t *testing.T) {
	root := pendingTwoScopeFixture(t)
	stubUIApproval(t)
	plan := readTestFile(t, root, uiPlanPath)
	code, stdout, stderr := runUI(t, root, "approve", "--change", "checkout", "--confirmed-in-chat")
	if code != 2 || stdout != "" || !strings.Contains(stderr, "--expect-digest") ||
		!strings.Contains(stderr, "`stele ui approve --show`") {
		t.Fatalf("ui approve = %d, %q, %q", code, stdout, stderr)
	}
	if readTestFile(t, root, uiPlanPath) != plan || fileExists(filepath.Join(root, uiLogPath)) ||
		fileExists(filepath.Join(root, "openspec/changes/checkout/ui-inventories")) {
		t.Fatal("a refused UI confirmation wrote files")
	}
}

func TestUIApproveShowsAndApprovesExactlyWhatItShowed(t *testing.T) {
	root := pendingTwoScopeFixture(t)
	stubUIApproval(t)
	plan := readTestFile(t, root, uiPlanPath)
	digest := planUIDigest(t, root)
	gitUserName = func(string) string { return "" }
	code, stdout, stderr := runUI(t, root, "approve", "--change", "checkout", "--show")
	if code != 0 {
		t.Fatalf("show = %d, %q", code, stderr)
	}
	for _, shown := range []string{
		"UI mapping approval, change checkout\n2 UI mappings to decide\n",
		"\n" + uiFlowScope + " flow Checkout journey (pending)\n",
		"\n" + uiComponentScope + " component-set Design system (pending)\n",
		"\nUI review digest: " + digest + "\n",
		"Approve exactly these UI mappings: stele ui approve --change checkout --all --expect-digest " + digest + "\n",
	} {
		if !strings.Contains(stdout, shown) {
			t.Fatalf("summary lacks %q:\n%s", shown, stdout)
		}
	}
	if readTestFile(t, root, uiPlanPath) != plan || fileExists(filepath.Join(root, uiLogPath)) {
		t.Fatal("--show wrote files")
	}
	gitUserName = func(string) string { return "Jens" }
	for _, arguments := range [][]string{
		{"--show", "--all"}, {"--show", "--yes"}, {"--show", "--confirmed-in-chat"}, {"--show", "--expect-digest", "x"},
	} {
		arguments = append([]string{"approve", "--change", "checkout"}, arguments...)
		if code, _, _ := runUI(t, root, arguments...); code != 2 {
			t.Fatalf("%v = %d", arguments, code)
		}
	}
	if code, stdout, _ := runUI(t, root, "approve", "--change", "checkout", "--show", uiFlowScope); code != 0 ||
		!strings.Contains(stdout, "1 UI mapping to decide") ||
		!strings.Contains(stdout, "--change checkout "+uiFlowScope+" --all --expect-digest") {
		t.Fatalf("selected show = %d:\n%s", code, stdout)
	}
	if code, stdout, _ := runUI(t, evidenceFixture(t), "approve", "--change", "example", "--show"); code != 0 ||
		!strings.Contains(stdout, "has no UI plan") {
		t.Fatalf("no UI plan = %d:\n%s", code, stdout)
	}
	if code, _, stderr := runUI(t, root, "approve", "--change", "checkout", "--show",
		"ui.checkout.ffffffffffff"); code != 2 ||
		!strings.Contains(stderr, "names no UI scope") {
		t.Fatalf("unknown selection = %d, %q", code, stderr)
	}
	// In a terminal, --all asks once after the summary.
	stubApprovalEnvironment(t, true, "n\n")
	if code, stdout, _ := runUI(t, root, "approve", "--change", "checkout", "--all"); code != 0 ||
		!strings.Contains(stdout, "Approve all 2 UI mappings shown? [y/N] ") ||
		!strings.Contains(stdout, "Nothing was approved.") || readTestFile(t, root, uiPlanPath) != plan {
		t.Fatalf("declined = %d:\n%s", code, stdout)
	}
	stubApprovalEnvironment(t, true, "y\n")
	if code, stdout, _ := runUI(t, root, "approve", "--change", "checkout", "--all", uiFlowScope); code != 0 ||
		!strings.Contains(stdout, "✓ approved UI mapping "+uiFlowScope+" by Jens (via cli)") ||
		strings.Contains(stdout, "✓ approved UI mapping "+uiComponentScope) {
		t.Fatalf("confirmed = %d:\n%s", code, stdout)
	}
	log := readUILog(t, root)
	if log.SchemaVersion != approvalLogUIVersion || len(log.Decisions) != 1 {
		t.Fatalf("log = %#v", log)
	}
	decision := log.Decisions[0]
	_, model := uiContext(t, root)
	flow := model.scopes[uiFlowScope]
	if decision.Kind != decisionKindUI || decision.Phase != reviewPhasePlan || decision.Via != "cli" ||
		decision.ReviewDigest != digest || !decisionIntact(decision) || len(decision.Entries) != 1 ||
		decision.Entries[0] != (DecidedEntry{
			ID: uiFlowScope, Outcome: outcomeApproved, Digest: flow.mapping,
			InventoryDigest: flow.current.Digest,
		}) {
		t.Fatalf("decision = %#v", decision)
	}
	// Nothing pending among the selection.
	stubApprovalEnvironment(t, true, "")
	if code, stdout, _ := runUI(t, root, "approve", "--change", "checkout", "--all", uiFlowScope); code != 0 ||
		!strings.Contains(stdout, "No pending or stale UI mappings to decide in change checkout.") {
		t.Fatalf("nothing pending = %d:\n%s", code, stdout)
	}
	// --all --expect-digest approves the rest without a prompt.
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runUI(t, root, "approve", "--change", "checkout", "--all", "--expect-digest",
		digest); code != 2 || !strings.Contains(stderr, "changed since it was shown") {
		t.Fatalf("stale digest = %d, %q", code, stderr)
	}
	if code, stdout, stderr := runUI(t, root, "approve", "--change", "checkout", "--all", "--expect-digest",
		planUIDigest(t, root)); code != 0 || !strings.Contains(stdout, "✓ approved UI mapping "+uiComponentScope) {
		t.Fatalf("approve rest = %d, %q, %q", code, stdout, stderr)
	}
	if log := readUILog(t, root); len(log.Decisions) != 2 || log.Decisions[1].Entries[0].ID != uiComponentScope {
		t.Fatalf("log = %#v", log)
	}
}

func TestUIDecisionsRecordRejectionsAndRefuseABrokenLog(t *testing.T) {
	root := pendingTwoScopeFixture(t)
	plan := readTestFile(t, root, uiPlanPath)
	writeFixture(t, root, uiLogPath, "{")
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runUI(t, root, "approve", "--change", "checkout", "--all", "--yes"); code != 2 ||
		!strings.Contains(stderr, "approval-log.json") || readTestFile(t, root, uiPlanPath) != plan ||
		readTestFile(t, root, uiLogPath) != "{" {
		t.Fatalf("broken log = %d, %q", code, stderr)
	}
	writeFixture(t, root, uiLogPath, `{"schemaVersion":1,"decisions":[]}`)
	// Skipping every mapping decides nothing and writes nothing.
	stubApprovalEnvironment(t, true, "s\ns\n")
	if code, stdout, _ := runUI(t, root, "approve", "--change", "checkout"); code != 0 ||
		!strings.Contains(stdout, "No pending or stale UI mappings were decided.") ||
		readTestFile(t, root, uiLogPath) != `{"schemaVersion":1,"decisions":[]}` {
		t.Fatalf("skip all = %d:\n%s", code, stdout)
	}
	stubApprovalEnvironment(t, true, "r\ns\n")
	if code, _, _ := runUI(t, root, "approve", "--change", "checkout"); code != 0 {
		t.Fatal("reject failed")
	}
	log := readUILog(t, root)
	if log.SchemaVersion != approvalLogUIVersion || len(log.Decisions) != 1 ||
		log.Decisions[0].Entries[0].Outcome != outcomeRejected ||
		log.Decisions[0].Entries[1].Outcome != outcomeSkipped {
		t.Fatalf("log = %#v", log)
	}
	if readTestFile(t, root, uiPlanPath) != plan {
		t.Fatal("a rejection approved a mapping")
	}
}
