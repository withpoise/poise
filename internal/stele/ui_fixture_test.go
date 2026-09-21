package stele

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixture change "checkout" has a checkout journey, a design-system
// requirement, and a receipt requirement without any UI scope.
const (
	uiFlowScope      = "ui.checkout.0a1b2c3d4e5f"
	uiComponentScope = "ui.checkout.1b2c3d4e5f6a"
	uiJourneyReq     = "req.checkout.aaaaaaaaaaaa"
	uiJourneyScn     = "scn.checkout.bbbbbbbbbbbb"
	uiSystemReq      = "req.checkout.cccccccccccc"
	uiSystemScn      = "scn.checkout.dddddddddddd"
	uiReceiptReq     = "req.checkout.eeeeeeeeeeee"
	uiReceiptScn     = "scn.checkout.ffffffffffff"
	uiPlanPath       = "openspec/changes/checkout/" + uiPlanFile
	uiDesignPath     = "design/checkout.png"
)

const uiSpec = `<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Checkout journey
Verification-ID: req.checkout.aaaaaaaaaaaa

The shop SHALL take a customer from the cart to a confirmation.

#### Scenario: Complete a purchase
Verification-ID: scn.checkout.bbbbbbbbbbbb

- **WHEN** a customer pays for the cart
- **THEN** the confirmation is shown

### Requirement: Design system
Verification-ID: req.checkout.cccccccccccc

The shop SHALL use the design-system components.

#### Scenario: Components render
Verification-ID: scn.checkout.dddddddddddd

- **WHEN** a component is used
- **THEN** it renders as designed

### Requirement: Receipt
Verification-ID: req.checkout.eeeeeeeeeeee

The shop SHALL email a receipt.

#### Scenario: Receipt is sent
Verification-ID: scn.checkout.ffffffffffff

- **WHEN** a purchase completes
- **THEN** a receipt is sent
`

// uiScenarios lists the fixture's scenarios.
var uiScenarios = []string{uiJourneyScn, uiSystemScn, uiReceiptScn}

// uiFixture returns a project with the checkout change, an approved linkage
// plan with passing-ready tests and implementation anchors, a file design,
// a UI flow scope without approval, and the surface and producer anchors.
func uiFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/checkout/specs/checkout/spec.md", uiSpec)
	writeFixture(t, root, "package.json", "{\"type\":\"module\"}\n")
	writeFixture(t, root, "src/checkout.mts", "// @implements "+uiJourneyReq+"\n"+
		"// @implements "+uiSystemReq+"\n// @implements "+uiReceiptReq+"\n"+
		"// @presents "+uiFlowScope+"\nexport function checkoutFlow() { return 1; }\n")
	writeFixture(t, root, "tests/checkout.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+uiJourneyScn+".unit\nvoid test(\"journey\", () => {});\n"+
		"// @verifies "+uiSystemScn+".unit\nvoid test(\"system\", () => {});\n"+
		"// @verifies "+uiReceiptScn+".unit\nvoid test(\"receipt\", () => {});\n"+
		"// @captures "+uiFlowScope+"\nvoid test(\"checkout captures\", () => {});\n")
	writeUIEvidencePlan(t, root)
	writeFixture(t, root, uiDesignPath, "design bytes")
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flowScope(root)}})
	return root
}

// writeUIEvidencePlan writes an approved unit entry for every scenario.
func writeUIEvidencePlan(t *testing.T, root string) {
	t.Helper()
	parsed, err := ParseSpecs(root, "checkout")
	if err != nil {
		t.Fatal(err)
	}
	file := evidencePlanFile{SchemaVersion: 2, ChangeID: "checkout", Scenarios: map[string]ScenarioEvidence{}}
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			value := EvidenceEntry{ID: scenario.ID + ".unit", Level: "unit", Rationale: "Pure logic."}
			value.Approval = &EvidenceApproval{
				Approver: "Reviewer", Date: "2026-01-01", Via: "cli",
				Digest: evidenceDigest(scenario, value),
			}
			file.Scenarios[scenario.ID] = ScenarioEvidence{Evidence: []EvidenceEntry{value}}
		}
	}
	content, err := MarshalDeterministic(file)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "openspec/changes/checkout/linkage-plan.json", string(content))
}

// flowScope is the checkout journey flow scope over the file design.
func flowScope(root string) UiScope {
	content, _ := os.ReadFile(filepath.Join(root, uiDesignPath))
	return UiScope{
		ID: uiFlowScope, Kind: "flow", Title: "Checkout journey",
		Links: UiLinks{
			Requirements: []string{uiJourneyReq}, Scenarios: []string{uiJourneyScn},
			BehaviorEvidence: []string{uiJourneyScn + ".unit"},
		},
		Design:     UiDesign{Provider: "file", Locator: uiDesignPath, Digest: uiContentDigest(content)},
		Entrypoint: UiEntrypoint{Kind: "web-flow", Ref: "checkout/happy-path"},
		Defaults:   &UiDefaults{Theme: "light", Locale: "en-US"},
		Variants: []UiVariant{
			{Key: "light-wide", Viewport: &UiViewport{Width: 1440, Height: 900, Scale: 1}},
			{Key: "dark-compact", Theme: "dark", Device: "iphone-15"},
		},
	}
}

// componentScope is a design-system component set over the file design.
func componentScope(root string) UiScope {
	scope := flowScope(root)
	scope.ID, scope.Kind, scope.Title = uiComponentScope, "component-set", "Design system"
	scope.Links = UiLinks{Requirements: []string{uiSystemReq}}
	scope.Entrypoint = UiEntrypoint{Kind: "catalog", Ref: "components"}
	scope.Variants = []UiVariant{{Key: "light", Viewport: &UiViewport{Width: 800, Height: 600}}}
	return scope
}

func writeUIPlan(t *testing.T, root string, plan UiPlan) {
	t.Helper()
	writeFixture(t, root, uiPlanPath, string(canonicalUIPlan(plan)))
}

func readUIPlanFile(t *testing.T, root string) UiPlan {
	t.Helper()
	plan, diagnostics := parseUIPlan([]byte(readTestFile(t, root, uiPlanPath)), uiPlanPath)
	if len(diagnostics) > 0 {
		t.Fatalf("plan diagnostics: %#v", diagnostics)
	}
	return plan
}

// digestOf returns a fake source digest for a name.
func digestOf(name string) string {
	return uiContentDigest([]byte(name))
}

// flowMembers are the four checkpoints of the checkout journey.
func flowMembers() []UiInventoryMember {
	both := map[string][]string{"light-wide": {"render"}, "dark-compact": {"render"}}
	return []UiInventoryMember{
		{Key: "cart", Kind: "checkpoint", Order: 1, Title: "Cart", SourceDigest: digestOf("cart"), Variants: both},
		{
			Key: "address", Kind: "checkpoint", Order: 2, Title: "Address", SourceDigest: digestOf("address"),
			Variants: map[string][]string{"light-wide": {"render"}},
		},
		{
			Key: "payment", Kind: "checkpoint", Order: 3, Title: "Payment", SourceDigest: digestOf("payment"),
			Variants: map[string][]string{"light-wide": {"render"}, "dark-compact": {"recording", "render"}},
		},
		{
			Key: "confirmation", Kind: "checkpoint", Order: 4, Title: "Confirmation",
			SourceDigest: digestOf("confirmation"), Variants: map[string][]string{"light-wide": {"render"}},
		},
	}
}

// inventoryOf builds an adapter inventory for a scope.
func inventoryOf(scope, provider string, members []UiInventoryMember) UiAdapterInventoryV1 {
	return UiAdapterInventoryV1{
		SchemaVersion: 1, Scope: scope, Provider: provider, ProviderVersion: "1.0.0", Members: members,
	}
}

// writeCurrentInventory stores a discovered inventory for a scope.
func writeCurrentInventory(t *testing.T, root string, inventory UiAdapterInventoryV1) {
	t.Helper()
	content, err := MarshalDeterministic(canonicalInventory(inventory))
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, uiInventoryArtifacts+"/"+inventory.Scope+".json", string(content))
}

// stubUIApproval fixes the approver and date and makes approval
// non-interactive.
func stubUIApproval(t *testing.T) {
	t.Helper()
	stubApprovalEnvironment(t, false, "")
}

// approveUIFixture approves every pending UI mapping of the fixture.
func approveUIFixture(t *testing.T, root string) {
	t.Helper()
	stubUIApproval(t)
	code, stdout, stderr := runUI(t, root, "approve", "--change", "checkout", "--all", "--yes")
	if code != 0 {
		t.Fatalf("ui approve = %d\n%s%s", code, stdout, stderr)
	}
}

// discoveredFixture is the fixture with its flow inventory discovered and
// approved.
func discoveredFixture(t *testing.T) string {
	t.Helper()
	root := uiFixture(t)
	writeCurrentInventory(t, root, inventoryOf(uiFlowScope, "file", flowMembers()))
	approveUIFixture(t, root)
	return root
}

func runUI(t *testing.T, root string, arguments ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append(append([]string{"ui"}, arguments...), "--root", root), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// uiContext loads the fixture's report and UI model.
func uiContext(t *testing.T, root string) (Report, *uiModel) {
	t.Helper()
	parsed, err := withConfig(options{root: root, changeID: "checkout"})
	if err != nil {
		t.Fatal(err)
	}
	report, model, err := loadUIContext(root, resolveScope(parsed))
	if err != nil {
		t.Fatal(err)
	}
	return report, model
}

// verifyUI verifies the fixture change with its configuration.
func verifyUI(t *testing.T, root, mode string, evidence *Evidence) Report {
	t.Helper()
	parsed, err := withConfig(options{root: root, changeID: "checkout"})
	if err != nil {
		t.Fatal(err)
	}
	report, err := verifyScope(verifyRequest{root: root, scope: resolveScope(parsed), mode: mode, evidence: evidence})
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// passingEvidence records every fixture scenario as passed at the current
// input digest, with one outcome overridden.
func passingEvidence(t *testing.T, root string, failing ...string) *Evidence {
	t.Helper()
	digest, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	evidence := &Evidence{SchemaVersion: 3, InputDigest: digest, Outcome: "passed"}
	for _, id := range uiScenarios {
		outcome := choose(contains(failing, id), "failed", "passed")
		evidence.Scenarios = append(evidence.Scenarios, ScenarioOutcome{ID: id, Outcome: outcome})
	}
	return evidence
}

// pngBytes returns a PNG header of the given size, varied by seed.
func pngBytes(width, height int, seed byte) []byte {
	content := append([]byte{}, pngSignature...)
	content = binary.BigEndian.AppendUint32(content, 13)
	content = append(content, "IHDR"...)
	content = binary.BigEndian.AppendUint32(content, uint32(width))
	content = binary.BigEndian.AppendUint32(content, uint32(height))
	return append(content, 8, 6, 0, 0, 0, seed, 0, 0, 0)
}

// writeMedia writes media under the project and returns its reference.
func writeMedia(t *testing.T, root, relative, mediaType string, content []byte) *UiMediaRef {
	t.Helper()
	writeFixture(t, root, relative, string(content))
	media := &UiMediaRef{
		Ref: relative, Digest: uiContentDigest(content), MediaType: mediaType,
		Bytes: int64(len(content)),
	}
	switch mediaType {
	case "image/png":
		media.Width, media.Height = 390, 844
	case "video/webm":
		media.DurationMs = 4200
	}
	return media
}

// matchedResult is a current matching result of a fixture capture, with its
// media written under artifacts/ui/.
func matchedResult(t *testing.T, root string, state *uiScopeState, capture uiCapture) UiStoredCapture {
	t.Helper()
	variant, _ := state.scope.variant(capture.Variant)
	environment := state.scope.environment(variant)
	environment.Platform = "synthetic"
	entry := UiResultEntry{
		Capture: capture.ID, Scope: capture.Scope, Member: capture.Member, Status: uiStatusMatched,
		InventoryDigest: inventoryDigestOf(state.approved), DesignDigest: state.scope.Design.Digest,
		InputDigest: state.input,
		Revision:    "abc123", Environment: environment,
	}
	base := "artifacts/ui/captures/" + capture.ID
	switch capture.Kind {
	case "render":
		entry.Expected = writeMedia(t, root, base+".expected.png", "image/png", pngBytes(390, 844, 1))
		entry.Actual = writeMedia(t, root, base+".actual.png", "image/png", pngBytes(390, 844, 1))
	case "recording":
		entry.Recording = writeMedia(t, root, base+".webm", "video/webm", []byte{0x1a, 0x45, 0xdf, 0xa3})
	}
	return UiStoredCapture{
		UiResultEntry: entry, Provider: "synthetic", ProviderVersion: "1.0.0",
		MappingDigest: state.mapping,
	}
}

// storeMatchedResults stores a current matching result for every required
// capture of the fixture's flow scope, then applies edits.
func storeMatchedResults(t *testing.T, root string, edit func(*UiStoredCapture)) {
	t.Helper()
	_, model := uiContext(t, root)
	state := model.scopes[uiFlowScope]
	stored := make([]UiStoredCapture, 0)
	for _, judged := range state.captures {
		result := matchedResult(t, root, state, judged.capture)
		if edit != nil {
			edit(&result)
		}
		stored = append(stored, result)
	}
	if err := writeUIResults(root, stored); err != nil {
		t.Fatal(err)
	}
}

// mustJSONUnmarshal decodes JSON output or fails.
func mustJSONUnmarshal(t *testing.T, content string, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(content), target); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, content)
	}
}

// uiDiagnostics returns the diagnostics of a report whose code starts with
// one of the prefixes.
func uiDiagnostics(report Report, prefixes ...string) []Diagnostic {
	found := make([]Diagnostic, 0)
	for _, item := range report.Diagnostics {
		for _, prefix := range prefixes {
			if strings.HasPrefix(item.Code, prefix) {
				found = append(found, item)
				break
			}
		}
	}
	return found
}

// syntheticAdapter is a small provider-neutral adapter. It reads a request,
// discovers inventories from adapter-inventory.json, and writes PNG and WebM
// headers and a result manifest. adapter-mode.txt selects matched,
// mismatched, exit3, no-output, or unsafe behavior.
const syntheticAdapter = `import { appendFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { dirname } from "node:path";

const requestPath = process.argv[process.argv.indexOf("--request") + 1];
if (process.env.STELE_UI_REQUEST !== requestPath) process.exit(9);
const request = JSON.parse(readFileSync(requestPath, "utf8"));
const read = (file, fallback) => { try { return readFileSync(file, "utf8").trim(); } catch { return fallback; } };
const mode = read("adapter-mode.txt", "matched");
appendFileSync("adapter-calls.log", request.operation + " " + requestPath + "\n");
if (mode === "exit3") process.exit(3);
if (mode === "no-output") process.exit(0);
const write = (file, content) => { mkdirSync(dirname(file), { recursive: true }); writeFileSync(file, content); };
const digest = (content) => "sha256:" + createHash("sha256").update(content).digest("hex");
if (request.operation === "discover") {
  const inventories = JSON.parse(readFileSync("adapter-inventory.json", "utf8"));
  for (const scope of request.scopes) {
    write(scope.inventory, JSON.stringify({ schemaVersion: 1, scope: scope.id, provider: scope.design.provider,
      providerVersion: "1.0.0", revision: "etag-" + read("adapter-revision.txt", "1"),
      members: inventories[scope.id] }));
  }
  process.exit(0);
}
const png = (seed) => {
  const content = Buffer.alloc(33);
  Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]).copy(content);
  content.writeUInt32BE(13, 8);
  content.write("IHDR", 12);
  content.writeUInt32BE(390, 16);
  content.writeUInt32BE(844, 20);
  content[29] = seed;
  return content;
};
const media = (file, content, mediaType, extra) => {
  write(file, content);
  return { ref: file, digest: digest(content), mediaType, bytes: content.length, ...extra };
};
const captures = request.captures.map((capture) => {
  const base = request.outputDir + "/" + capture.id;
  const generated = mode === "unsafe" ? "src/generated/" + capture.id : base;
  const entry = { capture: capture.id, scope: capture.scope, member: capture.member,
    status: mode === "mismatched" ? "mismatched" : "matched", inventoryDigest: capture.inventoryDigest,
    designDigest: capture.designDigest, inputDigest: capture.inputDigest, revision: request.revision,
    environment: { ...capture.environment, platform: "synthetic" } };
  if (capture.kind === "render") {
    const size = { width: 390, height: 844 };
    entry.expected = media(base + ".expected.png", png(1), "image/png", size);
    entry.actual = media(generated + ".actual.png", png(mode === "mismatched" ? 2 : 1), "image/png", size);
    if (mode === "mismatched") {
      entry.diff = media(base + ".diff.png", png(3), "image/png", { ...size, metric: "pixel-ratio", value: "0.0100" });
    }
  } else if (capture.kind === "recording") {
    entry.recording = media(generated + ".webm", Buffer.from([0x1a, 0x45, 0xdf, 0xa3]), "video/webm",
      { durationMs: 4200 });
  } else {
    entry[capture.kind] = media(base + ".json", Buffer.from("{}"), "application/json", {});
  }
  return entry;
});
write(request.result, JSON.stringify({ schemaVersion: 1, provider: "synthetic", providerVersion: "1.0.0",
  generatedAt: new Date().toISOString(), captures }));
`

// withSyntheticAdapter installs the synthetic adapter and configures it.
func withSyntheticAdapter(t *testing.T, root, extraConfig string) {
	t.Helper()
	writeFixture(t, root, "scripts/ui-adapter.mjs", syntheticAdapter)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"ui": {"adapter": {"command": ["node", "scripts/ui-adapter.mjs"]}`+extraConfig+`}}`)
}

// writeAdapterInventory sets what the synthetic adapter discovers.
func writeAdapterInventory(t *testing.T, root string, inventories map[string][]UiInventoryMember) {
	t.Helper()
	content, err := json.Marshal(inventories)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "adapter-inventory.json", string(content))
}

func removeFixture(t *testing.T, root, relative string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(relative))); err != nil {
		t.Fatal(err)
	}
}

// dropFlowAnchors removes the flow scope's @presents and @captures anchors.
func dropFlowAnchors(t *testing.T, root string) {
	t.Helper()
	for _, relative := range []string{"src/checkout.mts", "tests/checkout.test.mts"} {
		content := readTestFile(t, root, relative)
		for _, family := range []string{"presents", "captures"} {
			content = strings.ReplaceAll(content, "// @"+family+" "+uiFlowScope+"\n", "")
		}
		writeFixture(t, root, relative, content)
	}
}
