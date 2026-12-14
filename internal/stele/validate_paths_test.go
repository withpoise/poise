package stele

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func pathFixture(t *testing.T) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "package.json", `{"type":"module"}`)
	for i, capability := range []string{"domain/deals", "domain/deals/nested", "domain/deals-archive", "catalog"} {
		req := fmt.Sprintf("req.cap%d.%012d", i, i+1)
		scn := fmt.Sprintf("scn.cap%d.%012d", i, i+1)
		spec := fmt.Sprintf(`<!-- stele: spec v1 -->
# Capability Specification

## Purpose
Return the stored value for callers of this capability.

## Requirements
### Requirement: Return a value
Verification-ID: %s
The system SHALL return a value.

#### Scenario: Return the value
Verification-ID: %s
- **WHEN** a caller asks for the value
- **THEN** the value is returned
`, req, scn)
		writeFixture(t, root, "openspec/specs/"+capability+"/spec.md", spec)
		writeFixture(t, root, fmt.Sprintf("src/cap%d.mts", i),
			"// @implements "+req+"\nexport function value() { return 1; }\n")
		body := ""
		if i > 1 {
			body = "throw new Error('unselected test ran');"
		}
		writeFixture(t, root, fmt.Sprintf("tests/cap%d.test.mts", i),
			"import test from 'node:test';\n// @verifies "+scn+
				"\ntest('value', () => {"+body+"});\n")
		plan := fmt.Sprintf(`{"requirements":{%q:%q},"scenarios":{%q:%q}}`,
			req, fmt.Sprintf("src/cap%d.mts#value", i), scn, fmt.Sprintf("tests/cap%d.test.mts#value", i))
		writeFixture(t, root, fmt.Sprintf("openspec/changes/archive/2026-01-01-cap%d/linkage-plan.json", i), plan)
	}
	return root
}

func pathScope(t *testing.T, root string, paths ...string) verificationScope {
	t.Helper()
	scope, err := resolveSpecPaths(root, verificationScope{currentSpecs: true}, paths)
	if err != nil {
		t.Fatal(err)
	}
	return scope
}

func linkPathOpenSpec(t *testing.T, root string) {
	t.Helper()
	cli, err := filepath.Abs("../../node_modules/@fission-ai/openspec")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "node_modules/@fission-ai"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cli, filepath.Join(root, "node_modules/@fission-ai/openspec")); err != nil {
		t.Fatal(err)
	}
}

// @verifies scn.validate.47ad81710237.unit
// @verifies scn.validate.e010bae03bd4.unit
// @verifies scn.validate.599034c2c47f.unit
// @verifies scn.validate.ee6962bb8bdf.unit
// @verifies scn.validate.9b695e1e3d9c.unit
func TestValidatePathSelection(t *testing.T) {
	root := pathFixture(t)
	for _, tc := range []struct {
		paths []string
		count int
	}{
		{[]string{"domain/deals"}, 2},
		{[]string{"domain/deals/nested"}, 1},
		{[]string{"domain/deals/", "domain/deals/nested", "domain/deals"}, 2},
		{[]string{"catalog", "domain/deals/nested"}, 2},
		{[]string{"openspec/specs/domain/deals/nested/spec.md"}, 1},
		{[]string{filepath.Join(root, "openspec/specs/domain/deals/nested/spec.md")}, 1},
	} {
		scope := pathScope(t, root, tc.paths...)
		parsed, err := parseScopeSpecs(root, scope)
		if err != nil || len(parsed.Requirements) != tc.count {
			t.Fatalf("%v: %v, %#v", tc.paths, err, parsed)
		}
		if !slices.IsSorted(scope.paths) {
			t.Fatal(scope.paths)
		}
	}
	scope := pathScope(t, root, "domain/deals", "domain/deals")
	if len(scope.paths) != 1 {
		t.Fatal(scope.paths)
	}
	run, err := runScopeTests(testRequest{root: root, scope: scope})
	if err != nil || run.evidence.Outcome != "passed" || len(run.evidence.Executions) != 2 {
		t.Fatalf("run: %v, %#v", err, run.evidence)
	}
}

// @verifies scn.validate.45083ae2883d.unit
// @verifies scn.validate.5e4f7ab0db0e.unit
// @verifies scn.validate.f96303658ddc.unit
func TestValidatePathsRejectBeforeWrites(t *testing.T) {
	root := pathFixture(t)
	original := validateProjectOpenSpec
	t.Cleanup(func() { validateProjectOpenSpec = original })
	validateProjectOpenSpec = func(string, verificationScope) (bool, error) {
		t.Fatal("strict validation invoked")
		return false, nil
	}
	for _, args := range [][]string{
		{"--specs", "--path", "unknown"},
		{"--specs", "--path", "domain/deals", "--path", "unknown"},
		{"--specs", "--path", "domain/deals", "--path", ""},
		{"--specs", "--path", "../outside"},
		{"--specs", "--path", filepath.Join(filepath.Dir(root), "outside")},
		{"--path", "domain/deals"},
		{"--change", "example", "--path", "domain/deals"},
		{"--all", "--path", "domain/deals"},
		{"--specs", "--all", "--path", "domain/deals"},
	} {
		code, out, errOut := runCommand(t,
			append([]string{"validate", "--root", root, "--summary-file", "summary.md"}, args...)...)
		if code != 2 || out != "" || !strings.Contains(errOut, "path") {
			t.Fatalf("%v: %d %s %s", args, code, out, errOut)
		}
		for _, file := range []string{defaultEvidencePath, "artifacts/verification-report.json", "summary.md"} {
			if fileExists(filepath.Join(root, file)) {
				t.Fatalf("wrote %s", file)
			}
		}
	}
}

// @verifies scn.validate.43eba3a7e6a9.integration
func TestValidatePathsBundledOpenSpec(t *testing.T) {
	root := pathFixture(t)
	linkPathOpenSpec(t, root)
	writeFixture(t, root, "openspec/specs/catalog/spec.md", "malformed")
	scope := pathScope(t, root, "domain/deals")
	if passed, err := runOpenSpec(root, scope); err != nil || !passed {
		t.Fatal(passed, err)
	}
	for _, cap := range []string{"domain/deals", "domain/deals/nested"} {
		writeFixture(t, root, "openspec/specs/"+cap+"/spec.md", "malformed")
	}
	if passed, err := runOpenSpec(root, scope); passed || err == nil ||
		!strings.Contains(err.Error(), "for domain/deals:") ||
		!strings.Contains(err.Error(), "for domain/deals/nested:") {
		t.Fatal(passed, err)
	}
}

// @verifies scn.validate.47ad81710237.unit
// @verifies scn.verificationscope.c282bdd1100c.unit
// @verifies scn.terminalreport.3a79dfa215cc.unit
// @verifies scn.prsummary.a3cc3880bf88.unit
func TestValidatePathsGate(t *testing.T) {
	root := pathFixture(t)
	original := validateProjectOpenSpec
	t.Cleanup(func() { validateProjectOpenSpec = original })
	validateProjectOpenSpec = func(_ string, scope verificationScope) (bool, error) {
		if len(scope.specFiles) != 2 {
			t.Fatal(scope)
		}
		return true, nil
	}
	code, out, stderr := runCommand(t, "validate", "--root", root, "--specs",
		"--path", "domain/deals", "--summary-file", "summary.md")
	if code != 0 || !strings.Contains(out, "current specifications · paths domain/deals") ||
		strings.Contains(out, "deals-archive") || strings.Contains(out, "catalog") {
		t.Fatalf("%d %s %s", code, out, stderr)
	}
	var report Report
	if !readJSON(filepath.Join(root, "artifacts/verification-report.json"), &report) || len(report.Requirements) != 2 {
		t.Fatal(report)
	}
	content, err := os.ReadFile(filepath.Join(root, "summary.md"))
	if err != nil || !strings.Contains(string(content), "paths domain/deals") {
		t.Fatal(string(content), err)
	}
}

// @verifies scn.validate.321fd074c488.unit
// @verifies scn.verificationscope.312ebd0e221a.unit
func TestValidatePathsRetainEvidence(t *testing.T) {
	root := pathFixture(t)
	run, err := runScopeTests(testRequest{
		root: root, scope: pathScope(t, root, "catalog"), evidencePath: defaultEvidencePath,
	})
	if err != nil || run.evidence.Outcome != "failed" {
		t.Fatal(run, err)
	}
	request := testRequest{
		root: root, scope: pathScope(t, root, "domain/deals"), evidencePath: defaultEvidencePath, keep: true,
	}
	run, err = runScopeTests(request)
	if err != nil || run.evidence.Outcome != "passed" || len(run.evidence.Executions) != 2 {
		t.Fatal(run, err)
	}
	var stored Evidence
	if !readJSON(filepath.Join(root, defaultEvidencePath), &stored) ||
		len(stored.Executions) != 3 || len(stored.InputSets) == 0 {
		t.Fatal(stored)
	}
	run, err = runScopeTests(request)
	if err != nil || run.kept != 2 {
		t.Fatal(run, err)
	}
	request.keep = false
	run, err = runScopeTests(request)
	if err != nil || run.kept != 0 {
		t.Fatal(run, err)
	}
}

// @verifies scn.verificationscope.f6b2bbf5958b.unit
func TestValidatePathsHistoricalFindings(t *testing.T) {
	root := pathFixture(t)
	writeFixture(t, root, "openspec/changes/archive/2026-01-01-retired/specs/domain/deals/spec.md",
		"## REMOVED Requirements\n### Requirement: Removed\nVerification-ID: req.old.aaaaaaaaaaaa\n")
	writeFixture(t, root, "openspec/changes/archive/2026-01-01-retired/specs/catalog/spec.md",
		"### Requirement: Removed\nVerification-ID: req.other.aaaaaaaaaaaa\n")
	selected, err := pathScope(t, root, "openspec/specs/domain/deals/spec.md").pathIdentities(root)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{
		"req.old.aaaaaaaaaaaa": true, "req.other.aaaaaaaaaaaa": true, "scn.other.aaaaaaaaaaaa": true,
	}
	ds := []Diagnostic{
		diagnostic("kept", "error", "", "", 0, "req.old.aaaaaaaaaaaa"),
		diagnostic("excluded", "error", "", "", 0, "req.other.aaaaaaaaaaaa"),
		diagnostic("excluded", "error", "", "", 0, "scn.other.aaaaaaaaaaaa.unit"),
		diagnostic("unknown", "error", "", "", 0, "req.unknown.aaaaaaaaaaaa"),
		diagnostic("shared", "error", "", "", 0, ""),
	}
	ds = pathDiagnostics(ds, declared, selected)
	if len(ds) != 3 || ds[0].Code != "kept" || ds[1].Code != "unknown" || ds[2].Code != "shared" {
		t.Fatal(ds)
	}
	if !(verificationScope{}).coversPath("anything") {
		t.Fatal("empty scope should cover all")
	}
}

// @verifies scn.verificationscope.8456ce4cfc55.unit
func TestValidatePathsFatalSharedInput(t *testing.T) {
	root := pathFixture(t)
	scope := pathScope(t, root, "domain/deals")
	if err := os.Symlink(filepath.Join(root, "missing"),
		filepath.Join(root, "openspec/specs/catalog/broken.md")); err != nil {
		t.Fatal(err)
	}
	// A broken spec.md outside the selection prevents the global declaration inventory from loading.
	if err := os.Remove(filepath.Join(root, "openspec/specs/catalog/spec.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"),
		filepath.Join(root, "openspec/specs/catalog/spec.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyScope(verifyRequest{root: root, scope: scope, mode: "implementation"}); err == nil {
		t.Fatal("shared input failure disappeared")
	}
}

// @verifies scn.validate.1647c2b31e0b.unit
func TestValidatePathsNoSelectionUnchanged(t *testing.T) {
	scope := verificationScope{currentSpecs: true}
	got, err := resolveSpecPaths(t.TempDir(), scope, nil)
	if err != nil || !reflect.DeepEqual(got, scope) {
		t.Fatal(got, err)
	}
	input := validateInput(reportFixture())
	before := renderedReport(input, reportStyle{})
	input.scope = got
	if after := renderedReport(input, reportStyle{}); before != after {
		t.Fatal(after)
	}
	_, _, label := scopeName(pathScope(t, pathFixture(t), "catalog", "domain/deals", "catalog"))
	if label != "current specifications · paths catalog, domain/deals" {
		t.Fatal(label)
	}
	if b, err := json.Marshal(newValidationResult(Evidence{}, Report{}, true, true)); err != nil ||
		strings.Contains(string(b), "paths") {
		t.Fatal(string(b), err)
	}
}

// @verifies scn.verificationscope.4f6060d706b7.unit
func TestValidatePathsSharedUI(t *testing.T) {
	root := pathFixture(t)
	writeFixture(t, root, uiDesignPath, "design bytes")
	archive := "openspec/changes/archive/2026-01-01-ui/" + uiPlanFile
	scope := pathScope(t, root, "domain/deals")
	parsed, err := parseScopeSpecs(root, scope)
	if err != nil {
		t.Fatal(err)
	}
	declared, _, err := scope.spec().DeclaredIdentities(root)
	if err != nil {
		t.Fatal(err)
	}
	input := uiLoadInput{root: root, scope: scope, parsed: parsed, declared: declared, plan: emptyLinkagePlan()}
	unrelated := flowScope(root)
	unrelated.Links = UiLinks{Requirements: []string{"req.cap3.000000000004"}}
	writeFixture(t, root, archive, string(canonicalUIPlan(UiPlan{SchemaVersion: 1, Scopes: []UiScope{unrelated}})))
	model, err := loadUIModel(input)
	if err != nil || model != nil {
		t.Fatalf("unrelated UI: %#v, %v", model, err)
	}
	shared := unrelated
	shared.Links = UiLinks{
		Requirements:     []string{"req.cap0.000000000001", "req.cap3.000000000004"},
		BehaviorEvidence: []string{"scn.cap3.000000000004.unit"},
	}
	writeFixture(t, root, archive, string(canonicalUIPlan(UiPlan{SchemaVersion: 1, Scopes: []UiScope{shared}})))
	model, err = loadUIModel(input)
	if err != nil || model == nil || len(model.scopes) != 1 {
		t.Fatalf("shared UI: %#v %v", model, err)
	}
	if hasDiagnostic(model.diagnostics, "UI_PLAN_UNKNOWN_ID") {
		t.Fatal(model.diagnostics)
	}
	all := verificationScope{currentSpecs: true}
	full, err := parseScopeSpecs(root, all)
	if err != nil {
		t.Fatal(err)
	}
	fullModel, err := loadUIModel(uiLoadInput{
		root: root, scope: all, parsed: full, declared: declared, plan: emptyLinkagePlan(),
	})
	if err != nil || model.scopes[shared.ID].mapping != fullModel.scopes[shared.ID].mapping {
		t.Fatal("shared UI mapping changed", err)
	}
	// A malformed shared plan remains visible even with no attributable scope.
	writeFixture(t, root, archive, `{"schemaVersion":0,"scopes":[]}`)
	model, err = loadUIModel(input)
	if err != nil || model == nil || len(model.diagnostics) == 0 {
		t.Fatal(model, err)
	}
	// A valid unrelated scope's diagnostics may be excluded by its explicit UI identity.
	loaded := &uiLoadedPlan{plan: UiPlan{Scopes: []UiScope{unrelated}}}
	findings := selectUIPlan(input, loaded,
		[]Diagnostic{diagnostic("UI_PLAN_INVALID", "error", "", "", 0, unrelated.ID)})
	if len(findings) != 0 {
		t.Fatal(findings)
	}
}

// @verifies scn.validate.0dee33ed5365.unit
func TestValidatePathsWithTargets(t *testing.T) {
	root := completeTargetedFixture(t)
	writeFixture(t, root, "openspec/specs/share/spec.md",
		strings.ReplaceAll(shareSpec, "## ADDED Requirements", "## Requirements"))
	scope := pathScope(t, root, "share")
	scope.targets = testTargets(t, map[string]string{"ios": "ios/**", "android": "android/**"})
	scope.selected = targetSelection{"ios"}
	run, err := runScopeTests(testRequest{root: root, scope: scope})
	if err != nil || len(run.evidence.Executions) != 2 || run.evidence.Outcome != "passed" {
		t.Fatal(run, err)
	}
	for _, exec := range run.evidence.Executions {
		if strings.HasPrefix(exec.Path, "android/") {
			t.Fatal(exec)
		}
	}
	input := validateInput(reportFixture())
	input.scope = scope
	out := renderedReport(input, reportStyle{})
	if !strings.Contains(out, "paths share · target ios") {
		t.Fatal(out)
	}
}

func TestValidatePathsResolveExternalLinks(t *testing.T) {
	root := pathFixture(t)
	file := "openspec/specs/domain/deals/spec.md"
	text := readTestFile(t, root, file)
	text = strings.Replace(text, "Verification-ID: req.cap0.000000000001",
		"Verification-ID: req.cap0.000000000001\nRelies on: req.cap3.000000000004", 1)
	writeFixture(t, root, file, text)
	parsed, err := parseScopeSpecs(root, pathScope(t, root, "domain/deals"))
	if err != nil || len(linkDiagnostics(parsed.Diagnostics)) != 0 || len(parsed.Requirements) != 2 {
		t.Fatal(parsed, err)
	}
}

func TestValidatePathsSharedTestRunsOnce(t *testing.T) {
	root := pathFixture(t)
	text := readTestFile(t, root, "tests/cap0.test.mts")
	text = strings.Replace(text, "// @verifies scn.cap0.000000000001",
		"// @verifies scn.cap0.000000000001\n// @verifies scn.cap1.000000000002", 1)
	writeFixture(t, root, "tests/cap0.test.mts", text)
	if err := os.Remove(filepath.Join(root, "tests/cap1.test.mts")); err != nil {
		t.Fatal(err)
	}
	run, err := runScopeTests(testRequest{root: root, scope: pathScope(t, root, "domain/deals", "domain/deals/nested")})
	if err != nil || len(run.evidence.Executions) != 1 || len(run.evidence.Scenarios) != 2 ||
		run.evidence.Outcome != "passed" {
		t.Fatal(run, err)
	}
}

func TestValidatePathsMixedArchivedPlan(t *testing.T) {
	root := pathFixture(t)
	file := "openspec/changes/archive/2026-01-01-cap0/linkage-plan.json"
	plan := readTestFile(t, root, file)
	plan = strings.Replace(plan, `"scenarios":{`, `"scenarios":{"scn.cap3.000000000004":"wrong#wrong",`, 1)
	writeFixture(t, root, file, plan)
	report, err := verifyScope(verifyRequest{
		root: root, scope: pathScope(t, root, "domain/deals"), mode: "implementation",
	})
	if err != nil || report.Verdicts.Linkage != "pass" {
		t.Fatal(report.Diagnostics, err)
	}
}

// @verifies scn.terminalreport.8aef26ab4208.unit
func TestValidatePathsRerunCommand(t *testing.T) {
	scope := verificationScope{paths: []string{"domain/deals", "a'b"}, selected: targetSelection{"ios"}}
	command := scopedValidationCommand(scope)
	if command != `stele validate --specs --path 'domain/deals' --path 'a'"'"'b' --target 'ios'` {
		t.Fatal(command)
	}
	summary := summaryScope{
		kind: "specs", label: "current specifications · paths domain/deals", validationCommand: command,
	}
	if !strings.Contains(fullReportCommand(summary), "stele validate --specs --path") ||
		!strings.Contains(scopeHeading(summary), "paths domain/deals") {
		t.Fatal(summary)
	}
}

func TestValidatePathsHistoryReadFailure(t *testing.T) {
	root := pathFixture(t)
	scope := pathScope(t, root, "domain/deals")
	shared, err := loadSharedVerifyInput(root, scope, scope.files())
	if err != nil {
		t.Fatal(err)
	}
	file := "openspec/changes/archive/2026-01-01-retired/specs/domain/deals/spec.md"
	writeFixture(t, root, file, "")
	if err := os.Remove(filepath.Join(root, file)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, file)); err != nil {
		t.Fatal(err)
	}
	if _, err := scopeVerifyInput(root, scope, "implementation", shared); err == nil {
		t.Fatal("history read failure disappeared")
	}
}
