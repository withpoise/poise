package stele

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	feesID         = "req.communityfees.aaaaaaaaaaa1"
	feesSpec       = "openspec/specs/community/fees/spec.md"
	reportsSpec    = "openspec/specs/community/reports/spec.md"
	unknownLinkID  = "req.nowhere.000000000000"
	statementID    = "req.communityreports.bbbbbbbbbbb1"
	statementTwoID = "req.communityreports.bbbbbbbbbbb2"
)

// lspHiddenFixture writes the linked current specifications in version 2:
// fees rely on billing and on an unknown ID, a rents statement relies on
// fees, and two reports rely on the community rents requirement, whose
// specification also has a scenario without an ID.
func lspHiddenFixture(t *testing.T) string {
	t.Helper()
	root := linkedFixture(t)
	writeFixture(t, root, feesSpec, currentLinkSpec("community/fees",
		linkRequirement("Charge the fees of a tenant", feesID, "charge the fees of a tenant",
			"Relies on: "+billingID+" ("+billingTitle+")", "Relies on: "+unknownLinkID+" (Somewhere)")))
	writeFixture(t, root, reportsSpec, currentLinkSpec("community/reports",
		linkRequirement("Report the rents", statementID, "report the rents", "Relies on: "+communityRentsID),
		linkRequirement("Report the arrears", statementTwoID, "report the arrears", "Relies on: "+communityRentsID)))
	writeFixture(t, root, "openspec/specs/admin/fees/spec.md", currentLinkSpec("admin/fees",
		linkRequirement("Show the fee statement", "req.adminfees.cccccccccccc", "show the fee statement",
			"Relies on: "+feesID)))
	writeFixture(t, root, communitySpec, readTestFile(t, root, communitySpec)+
		"\n#### Scenario: Without an ID\n- **THEN** nothing is known\n")
	for _, path := range []string{
		billingSpecPath, communitySpec, adminSpec, feesSpec, reportsSpec,
		"openspec/specs/domain/cash/spec.md", "openspec/specs/admin/fees/spec.md",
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
	heading := lineOf(t, root, feesSpec, "### Requirement: Charge the fees of a tenant")
	_, text := hoverAt(t, client, root, feesSpec, heading, 5)
	requireLines(t, text,
		"**Verification-ID:** `"+feesID+"`",
		"**Relies on**",
		"- `"+billingID+"` "+billingTitle+" · domain/billing · `specs`",
		"- `"+unknownLinkID+"` (Somewhere) · unknown",
		"**Relied on by**",
		"- `req.adminfees.cccccccccccc` Show the fee statement · admin/fees · `specs`",
		"**Implementations**",
	)
	if !strings.HasPrefix(text, "**Verification-ID:**") ||
		strings.Index(text, "**Relied on by**") > strings.Index(text, "**Implementations**") {
		t.Fatalf("the identity and links do not come first:\n%s", text)
	}
	// The ID comment below the heading answers as the heading does.
	if _, fromComment := hoverAt(t, client, root, feesSpec, heading+1, 8); fromComment != text {
		t.Fatalf("hover on the ID comment =\n%s\nwant\n%s", fromComment, text)
	}
	// A heading without links shows no link section, and plain text works.
	_, plain := hoverAt(t, startedPlain(t, root), root, billingSpecPath,
		lineOf(t, root, billingSpecPath, "#### Scenario: "+billingTitle), 5)
	requireLines(t, plain, "Verification-ID: "+billingScenario)
	reports := lineOf(t, root, reportsSpec, "### Requirement: Report the rents")
	_, billing := hoverAt(t, client, root, reportsSpec, reports, 5)
	if strings.Contains(billing, "**Relied on by**") || !strings.Contains(billing, "**Relies on**") {
		t.Fatalf("a requirement that only relies on another =\n%s", billing)
	}
}

// @verifies scn.languageserver.4ff8b9cb33d7.unit
func TestLSPShowsIDsAsInlayHints(t *testing.T) {
	root := lspHiddenFixture(t)
	client := openLSP(t, root, lspCapabilities())
	lines := strings.Split(readTestFile(t, root, communitySpec), "\n")
	requirement := indexOfLine(lines, "### Requirement: Show the rents of a tenant")
	scenario := indexOfLine(lines, "#### Scenario: Show the rents of a tenant")
	hints := inlayHints(client, root, communitySpec, 0, len(lines))
	if len(hints) != 2 {
		t.Fatalf("hints = %#v", hints)
	}
	want := []struct {
		line  int
		label string
	}{
		{requirement, communityRentsID + " · relies on 1 · relied on by 2"},
		{scenario, "scn.communityrents.cccccccccccf"},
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
	if only := inlayHints(client, root, communitySpec, scenario, scenario); len(only) != 1 ||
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
	for _, path := range []string{feesSpec, reportsSpec, "openspec/specs/admin/fees/spec.md"} {
		content, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, visible, path, visibleForm(string(content)))
	}
	writeFixture(t, visible, communitySpec, visibleForm(readTestFile(t, root, communitySpec)))
	plain := inlayHints(openLSP(t, visible, lspCapabilities()), visible, communitySpec, 0, len(lines))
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
	scenario := "scn.communityrents.cccccccccccf"
	writeFixture(t, root, "tests/rents.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+scenario+".unit\nvoid test(\"shows the rents\", () => {});\n")
	client := openLSP(t, root, lspCapabilities())
	heading := lineOf(t, root, communitySpec, "#### Scenario: Show the rents of a tenant")
	requireLocations(t, locationsAt(t, client, root, "textDocument/definition",
		position(root, "tests/rents.test.mts", 1, 16)),
		communitySpec+":"+itoa(heading+1)+":0-"+itoa(len("#### Scenario: Show the rents of a tenant")))
	if !strings.HasPrefix(strings.Split(readTestFile(t, root, communitySpec), "\n")[heading+1], "<!-- id: "+scenario) {
		t.Fatal("the fixture does not keep the ID in a comment below the heading")
	}
	requireLocations(t, locationsAt(t, client, root, "textDocument/definition",
		position(root, communitySpec, heading+1, 3)), "tests/rents.test.mts:2:13-"+itoa(13+len(scenario+".unit")))
}
