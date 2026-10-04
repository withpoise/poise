package stele

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	pointsID       = "req.storefrontpoints.aaaaaaaaaaa1"
	pointsSpec     = "openspec/specs/storefront/points/spec.md"
	reportsSpec    = "openspec/specs/storefront/reports/spec.md"
	unknownLinkID  = "req.nowhere.000000000000"
	statementID    = "req.storefrontreports.bbbbbbbbbbb1"
	statementTwoID = "req.storefrontreports.bbbbbbbbbbb2"
)

// lspHiddenFixture writes the linked current specifications in version 2:
// points rely on reservations and on an unknown ID, a reservations statement relies on
// points, and two reports rely on the storefront reservations requirement, whose
// specification also has a scenario without an ID.
func lspHiddenFixture(t *testing.T) string {
	t.Helper()
	root := linkedFixture(t)
	writeFixture(t, root, pointsSpec, currentLinkSpec("storefront/points",
		linkRequirement("Grant the points of a customer", pointsID, "grant the points of a customer",
			"Relies on: "+reservationID+" ("+reservationTitle+")", "Relies on: "+unknownLinkID+" (Somewhere)")))
	writeFixture(t, root, reportsSpec, currentLinkSpec("storefront/reports",
		linkRequirement("Report the holds", statementID, "report the holds", "Relies on: "+storefrontHoldsID),
		linkRequirement("Report the arrears", statementTwoID, "report the arrears", "Relies on: "+storefrontHoldsID)))
	writeFixture(t, root, "openspec/specs/admin/balances/spec.md", currentLinkSpec("admin/balances",
		linkRequirement("Show the points statement", "req.adminbalances.cccccccccccc", "show the points statement",
			"Relies on: "+pointsID)))
	writeFixture(t, root, storefrontSpec, readTestFile(t, root, storefrontSpec)+
		"\n#### Scenario: Without an ID\n- **THEN** nothing is known\n")
	for _, path := range []string{
		reservationSpecPath, storefrontSpec, adminSpec, pointsSpec, reportsSpec,
		"openspec/specs/domain/stock/spec.md", "openspec/specs/admin/balances/spec.md",
	} {
		writeFixture(t, root, path, hideMetadata(readTestFile(t, root, path)))
	}
	writeFixture(t, root, "package.json", "{\"type\":\"module\"}\n")
	return root
}

// lineOf returns the zero-based line of a file that equals text.
func lineOf(t *testing.T, root, path, text string) int {
	t.Helper()
	index := indexOfLine(strings.Split(readTestFile(t, root, path), "\n"), text)
	if index < 0 {
		t.Fatalf("%s has no line %q", path, text)
	}
	return index
}

// inlayHints requests the hints of a range of lines.
func inlayHints(client *lspTestClient, root, path string, first, last int) []lspInlayHint {
	var hints []lspInlayHint
	client.result(client.request("textDocument/inlayHint", map[string]any{
		"textDocument": map[string]string{"uri": fileURI(filepath.Join(root, path))},
		"range": map[string]any{
			"start": map[string]int{"line": first, "character": 0}, "end": map[string]int{"line": last, "character": 0},
		},
	}), &hints)
	return hints
}

// @verifies scn.languageserver.a38c78f74cd4.unit
func TestLSPHoverShowsIdentityAndLinksOfAVersion2Heading(t *testing.T) {
	root := lspHiddenFixture(t)
	client := openLSP(t, root, lspCapabilities())
	heading := lineOf(t, root, pointsSpec, "### Requirement: Grant the points of a customer")
	_, text := hoverAt(t, client, root, pointsSpec, heading, 5)
	requireLines(t, text,
		"**Verification-ID:** `"+pointsID+"`",
		"**Relies on**",
		"- `"+reservationID+"` "+reservationTitle+" · domain/holds · `specs`",
		"- `"+unknownLinkID+"` (Somewhere) · unknown",
		"**Relied on by**",
		"- `req.adminbalances.cccccccccccc` Show the points statement · admin/balances · `specs`",
		"**Implementations**",
	)
	if !strings.HasPrefix(text, "**Verification-ID:**") ||
		strings.Index(text, "**Relied on by**") > strings.Index(text, "**Implementations**") {
		t.Fatalf("the identity and links do not come first:\n%s", text)
	}
	// The ID comment below the heading answers as the heading does.
	if _, fromComment := hoverAt(t, client, root, pointsSpec, heading+1, 8); fromComment != text {
		t.Fatalf("hover on the ID comment =\n%s\nwant\n%s", fromComment, text)
	}
	// A heading without links shows no link section, and plain text works.
	_, plain := hoverAt(t, startedPlain(t, root), root, reservationSpecPath,
		lineOf(t, root, reservationSpecPath, "#### Scenario: "+reservationTitle), 5)
	requireLines(t, plain, "Verification-ID: "+reservationScenario)
	reports := lineOf(t, root, reportsSpec, "### Requirement: Report the holds")
	_, reservation := hoverAt(t, client, root, reportsSpec, reports, 5)
	if strings.Contains(reservation, "**Relied on by**") || !strings.Contains(reservation, "**Relies on**") {
		t.Fatalf("a requirement that only relies on another =\n%s", reservation)
	}
}

// @verifies scn.languageserver.4ff8b9cb33d7.unit
func TestLSPShowsIDsAsInlayHints(t *testing.T) {
	root := lspHiddenFixture(t)
	client := openLSP(t, root, lspCapabilities())
	lines := strings.Split(readTestFile(t, root, storefrontSpec), "\n")
	requirement := indexOfLine(lines, "### Requirement: Show the holds of a reader")
	scenario := indexOfLine(lines, "#### Scenario: Show the holds of a reader")
	hints := inlayHints(client, root, storefrontSpec, 0, len(lines))
	if len(hints) != 2 {
		t.Fatalf("hints = %#v", hints)
	}
	want := []struct {
		line  int
		label string
	}{
		{requirement, storefrontHoldsID + " · relies on 1 · relied on by 2"},
		{scenario, "scn.storefrontholds.cccccccccccf"},
	}
	for index, hint := range hints {
		if hint.Position.Line != want[index].line || hint.Label != want[index].label || !hint.PaddingLeft ||
			hint.Position.Character != len(lines[want[index].line]) || hint.Tooltip.Kind != "markdown" {
			t.Fatalf("hint %d = %#v, want %#v", index, hint, want[index])
		}
	}
	if !strings.Contains(hints[0].Tooltip.Value, "**Relied on by**") ||
		!strings.Contains(hints[0].Tooltip.Value, statementTwoID) {
		t.Fatalf("tooltip = %q", hints[0].Tooltip.Value)
	}
	if only := inlayHints(client, root, storefrontSpec, scenario, scenario); len(only) != 1 ||
		only[0].Position.Line != scenario {
		t.Fatalf("hints of the scenario line = %#v", only)
	}
	outside := filepath.Join(t.TempDir(), "spec.md")
	var none []lspInlayHint
	client.result(client.request("textDocument/inlayHint", map[string]any{
		"textDocument": map[string]string{"uri": fileURI(outside)},
		"range":        map[string]any{"start": map[string]int{"line": 0}, "end": map[string]int{"line": 1}},
	}), &none)
	if len(none) != 0 {
		t.Fatalf("hints outside a project file = %#v", none)
	}
	response := client.request("textDocument/inlayHint", "not an object")
	if response.Error == nil {
		t.Fatal("malformed parameters were accepted")
	}
	// A version 1 specification has the same hints.
	visible := linkedFixture(t)
	for _, path := range []string{pointsSpec, reportsSpec, "openspec/specs/admin/balances/spec.md"} {
		content, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, visible, path, visibleForm(string(content)))
	}
	writeFixture(t, visible, storefrontSpec, visibleForm(readTestFile(t, root, storefrontSpec)))
	plain := inlayHints(openLSP(t, visible, lspCapabilities()), visible, storefrontSpec, 0, len(lines))
	if len(plain) != 2 || plain[0].Label != hints[0].Label || plain[1].Label != hints[1].Label {
		t.Fatalf("version 1 hints = %#v", plain)
	}
}

// visibleForm writes a version 2 specification back in version 1.
func visibleForm(content string) string {
	converted, _, _ := convertMetadataForm(strings.Replace(content, "spec v2", "spec v1", 1), metadataVisible)
	return converted
}

// @verifies scn.languageserver.132776ebe7c1.unit
func TestLSPNavigatesFromAnchorsAndHiddenIDs(t *testing.T) {
	root := lspHiddenFixture(t)
	scenario := "scn.storefrontholds.cccccccccccf"
	writeFixture(t, root, "tests/holds.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+scenario+".unit\nvoid test(\"shows the holds\", () => {});\n")
	client := openLSP(t, root, lspCapabilities())
	heading := lineOf(t, root, storefrontSpec, "#### Scenario: Show the holds of a reader")
	requireLocations(t, locationsAt(t, client, root, "textDocument/definition",
		position(root, "tests/holds.test.mts", 1, 16)),
		storefrontSpec+":"+itoa(heading+1)+":0-"+itoa(len("#### Scenario: Show the holds of a reader")))
	if !strings.HasPrefix(strings.Split(readTestFile(t, root, storefrontSpec), "\n")[heading+1], "<!-- id: "+scenario) {
		t.Fatal("the fixture does not keep the ID in a comment below the heading")
	}
	requireLocations(t, locationsAt(t, client, root, "textDocument/definition",
		position(root, storefrontSpec, heading+1, 3)), "tests/holds.test.mts:2:13-"+itoa(13+len(scenario+".unit")))
}
