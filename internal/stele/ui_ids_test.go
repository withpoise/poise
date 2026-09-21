package stele

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// idsFixture has one scope with an identity and one without.
func idsFixture(t *testing.T) string {
	t.Helper()
	root := uiFixture(t)
	unnamed := componentScope(root)
	unnamed.ID = ""
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flowScope(root), unnamed}})
	return root
}

// @verifies scn.uiverification.734bf2667c87.unit
func TestUIIdentitiesAreAssignedOnce(t *testing.T) {
	root := idsFixture(t)
	code, stdout, stderr := runUI(t, root, "ids", "--change", "checkout")
	if code != 0 || !strings.Contains(stdout, "✓ assigned identities to 1 UI scope") {
		t.Fatalf("ui ids = %d\n%s%s", code, stdout, stderr)
	}
	plan := readUIPlanFile(t, root)
	if len(plan.Scopes) != 2 || plan.Scopes[0].ID != uiFlowScope {
		t.Fatalf("scopes = %#v", plan.Scopes)
	}
	assigned := plan.Scopes[1].ID
	if !uiIdentityPattern.MatchString(assigned) || !strings.HasPrefix(assigned, "ui.checkout.") ||
		!strings.Contains(stdout, assigned+" component-set \"Design system\"") {
		t.Fatalf("assigned %q\n%s", assigned, stdout)
	}
	first := readTestFile(t, root, uiPlanPath)
	code, stdout, _ = runUI(t, root, "ids", "--change", "checkout")
	if code != 0 || !strings.Contains(stdout, "✓ every UI scope has an identity") {
		t.Fatalf("second run = %d\n%s", code, stdout)
	}
	if second := readTestFile(t, root, uiPlanPath); second != first {
		t.Fatalf("a second run changed the plan:\n%s\n%s", first, second)
	}
	// A plan written by hand in another layout is rewritten canonically once.
	writeFixture(t, root, uiPlanPath, strings.ReplaceAll(first, "  ", "    "))
	if code, _, _ := runUI(t, root, "ids", "--change", "checkout"); code != 0 {
		t.Fatalf("canonical rewrite = %d", code)
	}
	if again := readTestFile(t, root, uiPlanPath); again != first {
		t.Fatal("the plan was not written in canonical form")
	}
}

// @verifies scn.uiverification.a36895d8d930.unit
func TestUIIdentitiesSurviveDesignChanges(t *testing.T) {
	root := idsFixture(t)
	if code, _, _ := runUI(t, root, "ids", "--change", "checkout"); code != 0 {
		t.Fatal("ui ids failed")
	}
	plan := readUIPlanFile(t, root)
	identities := []string{plan.Scopes[0].ID, plan.Scopes[1].ID}
	for index := range plan.Scopes {
		plan.Scopes[index].Design.Selector = "node-2-4"
		plan.Scopes[index].Design.Digest = digestOf("replaced design")
		plan.Scopes[index].Variants = append(plan.Scopes[index].Variants, UiVariant{Key: "print"})
	}
	writeUIPlan(t, root, plan)
	if code, _, _ := runUI(t, root, "ids", "--change", "checkout"); code != 0 {
		t.Fatal("ui ids failed after the design change")
	}
	after := readUIPlanFile(t, root)
	if after.Scopes[0].ID != identities[0] || after.Scopes[1].ID != identities[1] {
		t.Fatalf("identities changed from %v to %s, %s", identities, after.Scopes[0].ID, after.Scopes[1].ID)
	}
}

// @verifies scn.uiverification.65d3f4dd64f6.unit
func TestUIIdentitiesCheckWithoutWriting(t *testing.T) {
	root := idsFixture(t)
	before := readTestFile(t, root, uiPlanPath)
	code, stdout, _ := runUI(t, root, "ids", "--change", "checkout", "--check")
	if code != 1 || !strings.Contains(stdout, "✗ 1 UI scope without an identity") ||
		!strings.Contains(stdout, uiPlanPath+":") || !strings.Contains(stdout, "(no identity) component-set") {
		t.Fatalf("ui ids --check = %d\n%s", code, stdout)
	}
	if after := readTestFile(t, root, uiPlanPath); after != before {
		t.Fatal("--check wrote the plan")
	}
	code, stdout, _ = runUI(t, root, "ids", "--change", "checkout", "--check", "--json")
	var result UiIdentityResult
	mustJSONUnmarshal(t, stdout, &result)
	if code != 1 || result.Verdict != "fail" || result.Mode != "check" || len(result.Assignments) != 1 ||
		result.Assignments[0].ID != "" {
		t.Fatalf("--json = %d %#v", code, result)
	}
}

func TestUIIdentitiesEdgeCases(t *testing.T) {
	root := idsFixture(t)
	// A new identity avoids identities anchors and other plans already use.
	taken := derivedIdentity("ui", "checkout", []string{
		identityDerivationVersion, "checkout", "ui", "checkout",
		"component-set", "Design system", "1",
	}, map[string]bool{})
	writeFixture(t, root, "src/taken.mts", "// @presents "+taken+"\nexport function taken() {}\n")
	code, stdout, _ := runUI(t, root, "ids", "--change", "checkout", "--json")
	var result UiIdentityResult
	mustJSONUnmarshal(t, stdout, &result)
	if code != 0 || len(result.Assignments) != 1 || result.Assignments[0].ID == taken ||
		result.Assignments[0].ID == "" {
		t.Fatalf("assignment = %d %#v, taken %s", code, result, taken)
	}

	writeFixture(t, root, uiPlanPath, `{"schemaVersion": 1, "scopes": [{"kind": "journey"}]}`)
	before := readTestFile(t, root, uiPlanPath)
	code, stdout, _ = runUI(t, root, "ids", "--change", "checkout")
	if code != 1 || !strings.Contains(stdout, "✗ UI_PLAN_INVALID") || !strings.Contains(stdout, "nothing was written") {
		t.Fatalf("invalid plan = %d\n%s", code, stdout)
	}
	if readTestFile(t, root, uiPlanPath) != before {
		t.Fatal("an invalid plan was rewritten")
	}

	removeFixture(t, root, uiPlanPath)
	if code, stdout, _ := runUI(t, root, "ids", "--change", "checkout"); code != 0 ||
		stdout != "The change checkout has no UI plan ("+uiPlanFile+"); there is nothing to do.\n" {
		t.Fatalf("no plan = %d %q", code, stdout)
	}
	if code, stdout, _ := runUI(t, root, "ids", "--change", "checkout", "--json"); code != 0 ||
		!strings.Contains(stdout, `"uiPlan": false`) {
		t.Fatalf("no plan JSON = %d %q", code, stdout)
	}
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(uiPlanPath)), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runUI(t, root, "ids", "--change", "checkout"); code != 2 || stderr == "" {
		t.Fatalf("unreadable plan = %d %s", code, stderr)
	}
	removeFixture(t, root, uiPlanPath)
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{flowScope(root)}})
	writeFixture(t, root, "src/broken.go", "package broken\nfunc {")
	if code, _, stderr := runUI(t, root, "ids", "--change", "checkout"); code != 2 || !strings.Contains(stderr,
		"broken.go") {
		t.Fatalf("unparsable source = %d %s", code, stderr)
	}
	if code, _, stderr := runUI(t, root, "ids", "--change", "checkout", "stray"); code != 2 ||
		!strings.Contains(stderr, "unknown option: stray") {
		t.Fatalf("positional argument = %d %s", code, stderr)
	}
}
