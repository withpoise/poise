package stele

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func runIndex(t *testing.T, arguments ...string) Index {
	t.Helper()
	code, stdout, stderr := runCommand(t, append([]string{"index"}, arguments...)...)
	if code != 0 {
		t.Fatalf("index %v = %d, %q", arguments, code, stderr)
	}
	var index Index
	if err := json.Unmarshal([]byte(stdout), &index); err != nil {
		t.Fatalf("index output is not JSON: %v, %q", err, stdout)
	}
	return index
}

func indexedScenario(t *testing.T, index Index, scope, id string) IndexScenario {
	t.Helper()
	for _, scenario := range index.Scenarios {
		if scenario.Scope == scope && scenario.ID == id {
			return scenario
		}
	}
	t.Fatalf("scenario %s of scope %s not indexed: %#v", id, scope, index.Scenarios)
	return IndexScenario{}
}

func indexedAnchors(index Index, id string) []IndexAnchor {
	found := make([]IndexAnchor, 0)
	for _, anchor := range index.Anchors {
		if anchor.ID == id {
			found = append(found, anchor)
		}
	}
	return found
}

// linkedChangeFixture returns change "example" with an approved v2 plan, an
// implementation anchor, and unit and e2e tests for scenario bbbb.
func linkedChangeFixture(t *testing.T) string {
	t.Helper()
	root := evidenceFixture(t)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {
			approved(t, root, entry(evidenceScenarioID, "unit", "Pure logic.")),
			approved(t, root, entry(evidenceScenarioID, "e2e", "The user journey.")),
		},
		otherScenarioID: {entry(otherScenarioID, "unit", "Pure logic.")},
	})
	writeEvidenceTest(t, root, "tests/value.test.mts", evidenceScenarioID+".unit", "returns the value")
	writeEvidenceTest(t, root, "tests/e2e/value.test.mts", evidenceScenarioID+".e2e", "shows the value")
	return root
}

// @verifies scn.linkindex.30ab15bc8293.unit
func TestIndexListsLinksForAChange(t *testing.T) {
	root := linkedChangeFixture(t)
	index := runIndex(t, "--root", root, "--change", "example", "--json")
	if index.SchemaVersion != 1 || !slices.Equal(index.Scopes, []IndexScope{{ID: "example", Kind: "change"}}) {
		t.Fatalf("scopes = %#v", index.Scopes)
	}
	requirement := index.Requirements[0]
	if requirement.ID != "req.demo.aaaaaaaaaaaa" || requirement.Scope != "example" ||
		requirement.Text != "The system SHALL return the stored value." ||
		!slices.Equal(requirement.Scenarios, []string{evidenceScenarioID, otherScenarioID}) ||
		len(requirement.Implementations) != 1 || requirement.Implementations[0].Path != "src/demo.mts" ||
		pointerValue(requirement.Implementations[0].Selector) != "value" {
		t.Fatalf("requirement = %#v", requirement)
	}
	scenario := indexedScenario(t, index, "example", evidenceScenarioID)
	if scenario.Requirement != requirement.ID ||
		scenario.Text != "- **WHEN** a value is stored\n- **THEN** it is returned" ||
		len(scenario.Steps) != 2 || scenario.Steps[1] != (ScenarioStep{Keyword: "THEN", Text: "it is returned"}) ||
		scenario.Source.Line != 9 {
		t.Fatalf("scenario = %#v", scenario)
	}
	if len(scenario.Evidence) != 2 {
		t.Fatalf("evidence = %#v", scenario.Evidence)
	}
	for _, want := range []struct{ level, path, selector string }{
		{"unit", "tests/value.test.mts", "returns the value"},
		{"e2e", "tests/e2e/value.test.mts", "shows the value"},
	} {
		index := slices.IndexFunc(scenario.Evidence, func(item IndexEvidence) bool { return item.Level == want.level })
		item := scenario.Evidence[index]
		if item.ID != evidenceScenarioID+"."+want.level || item.Approval != "approved" || len(item.Tests) != 1 ||
			item.Tests[0].Path != want.path || pointerValue(item.Tests[0].Selector) != want.selector ||
			item.Execution != (ExecutionState{State: "not-run", Outcome: "not-run"}) {
			t.Fatalf("%s evidence = %#v", want.level, item)
		}
	}
	if other := indexedScenario(t, index, "example", otherScenarioID); other.Evidence[0].Approval != "unapproved" {
		t.Fatalf("unapproved evidence = %#v", other.Evidence)
	}
	anchors := indexedAnchors(index, evidenceScenarioID)
	if len(anchors) != 2 || anchors[0].Path != "tests/e2e/value.test.mts" || anchors[0].Level != "e2e" ||
		anchors[0].EvidenceID != evidenceScenarioID+".e2e" || anchors[0].Status != "linked" ||
		anchors[1].Level != "unit" {
		t.Fatalf("test anchors = %#v", anchors)
	}
	if code := indexedAnchors(index, "req.demo.aaaaaaaaaaaa"); len(code) != 1 || code[0].Kind != "code" ||
		code[0].Annotation != "implements" || code[0].Scope != "example" {
		t.Fatalf("code anchors = %#v", code)
	}

	recordTests(t, "shows the value")
	runTargets(t, root, evidenceScenarioID)
	tested := indexedScenario(t, runIndex(t, "--root", root, "--change", "example"), "example", evidenceScenarioID)
	for _, item := range tested.Evidence {
		want := ExecutionState{State: "executed", Outcome: choose(item.Level == "unit", "passed", "failed")}
		if item.Execution != want {
			t.Fatalf("executed %s evidence = %#v", item.Level, item.Execution)
		}
	}
}

// @verifies scn.linkindex.48b3c24773d9.unit
func TestIndexIncludesCurrentSpecifications(t *testing.T) {
	root := archivedFixture(t)
	writeFixture(t, root, "openspec/changes/rework/specs/demo/spec.md", `## MODIFIED Requirements
### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa

The system SHALL return the value twice.

#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb
`)
	index := runIndex(t, "--root", root, "--change", "rework")
	if !slices.Equal(index.Scopes, []IndexScope{{ID: "rework", Kind: "change"}, {ID: "specs", Kind: "specs"}}) {
		t.Fatalf("scopes = %#v", index.Scopes)
	}
	if len(index.Requirements) != 2 || index.Requirements[0].Scope != "rework" ||
		index.Requirements[0].Text != "The system SHALL return the value twice." ||
		index.Requirements[1].Scope != "specs" || index.Requirements[1].ID != index.Requirements[0].ID {
		t.Fatalf("requirements = %#v", index.Requirements)
	}
	current := indexedScenario(t, index, "specs", "scn.demo.bbbbbbbbbbbb")
	if current.Source.Path != "openspec/specs/demo/spec.md" || current.Evidence[0].Approval != "unplanned" {
		t.Fatalf("current scenario = %#v", current)
	}
	scopes := make([]string, 0)
	for _, anchor := range indexedAnchors(index, "scn.demo.bbbbbbbbbbbb") {
		scopes = append(scopes, anchor.Scope)
	}
	if !slices.Equal(scopes, []string{"rework", "specs"}) {
		t.Fatalf("anchor scopes = %v", scopes)
	}

	specsOnly := runIndex(t, "--root", root, "--specs")
	if !slices.Equal(specsOnly.Scopes, []IndexScope{{ID: "specs", Kind: "specs"}}) {
		t.Fatalf("--specs scopes = %#v", specsOnly.Scopes)
	}
	without := linkedChangeFixture(t)
	if scopes := runIndex(t, "--root", without, "--change", "example").Scopes; len(scopes) != 1 {
		t.Fatalf("a project without current specifications = %#v", scopes)
	}
}

// @verifies scn.linkindex.331076ad0227.unit
func TestIndexMarksStaleOutcomes(t *testing.T) {
	scenario := Scenario{ID: "scn.demo.bbbbbbbbbbbb", Title: "Works"}
	parsed := ParsedSpecs{Requirements: []Requirement{{ID: "req.demo.aaaaaaaaaaaa", Scenarios: []Scenario{scenario}}}}
	first, second := "first", "second"
	anchors := []Anchor{
		{
			ID: scenario.ID, Annotation: "verifies", Kind: "test", Path: "a.test.ts", Selector: &first,
			EvidenceID: scenario.ID + ".unit", Level: "unit",
		},
		{
			ID: scenario.ID, Annotation: "verifies", Kind: "test", Path: "b.test.ts", Selector: &second,
			EvidenceID: scenario.ID + ".e2e", Level: "e2e",
		},
	}
	plan := emptyLinkagePlan()
	plan.Scenarios[scenario.ID] = "a.test.ts#first"
	evidence := &Evidence{InputDigest: "old", Executions: []TestExecution{
		{Path: "a.test.ts", Selector: &first, Outcome: "passed"},
		{Path: "b.test.ts", Selector: &second, Outcome: "failed", InputDigest: "current"},
	}}
	scopes := []IndexScopeInput{{Scope: IndexScope{ID: "example", Kind: "change"}, Parsed: parsed, Plan: plan}}
	build := func(digest string) []IndexEvidence {
		index := BuildIndex(IndexInput{
			Scopes:      scopes,
			Anchors:     anchors,
			Declared:    map[string]bool{},
			Evidence:    evidence,
			InputDigest: digest,
		})
		return index.Scenarios[0].Evidence
	}
	items := build("current")
	if items[0].ID != scenario.ID+".e2e" || items[0].Approval != "v1" || items[0].Target != "a.test.ts#first" ||
		items[0].Execution != (ExecutionState{State: "executed", Outcome: "failed"}) {
		t.Fatalf("current e2e = %#v", items[0])
	}
	if items[1].ID != scenario.ID+".unit" || items[1].Execution != (ExecutionState{State: "stale", Outcome: "passed"}) {
		t.Fatalf("stale unit = %#v", items[1])
	}
	if items := build("newer"); items[0].Execution != (ExecutionState{State: "stale", Outcome: "failed"}) {
		t.Fatalf("every outcome is stale after a change: %#v", items)
	}

	// A v1 target without anchors still lists its evidence as not run.
	bare := BuildIndex(IndexInput{Scopes: []IndexScopeInput{{
		Scope: IndexScope{ID: "example", Kind: "change"}, Parsed: parsed, Plan: plan,
	}}})
	if items := bare.Scenarios[0].Evidence; len(items) != 1 || items[0].ID != scenario.ID ||
		items[0].Execution.State != "not-run" {
		t.Fatalf("planned evidence without anchors = %#v", items)
	}
	partial := &Evidence{Executions: []TestExecution{{Path: "a.test.ts", Selector: &first, Outcome: "passed"}}}
	unrun := BuildIndex(IndexInput{
		Scopes: scopes,
		Anchors: []Anchor{anchors[0], {
			ID: scenario.ID, Kind: "test", Path: "c.test.ts", Selector: &first, EvidenceID: scenario.ID + ".unit",
		}},
		Evidence: partial,
	})
	if state := unrun.Scenarios[0].Evidence[0].Execution; state.State != "not-run" {
		t.Fatalf("evidence with a test that never ran = %#v", state)
	}
}

// @verifies scn.linkindex.560aeb5e3970.unit
func TestIndexFlagsUndeclaredAnchors(t *testing.T) {
	root := linkedChangeFixture(t)
	writeFixture(t, root, "openspec/changes/other/specs/other/spec.md", `### Requirement: Other
Verification-ID: req.other.111111111111
#### Scenario: Other
Verification-ID: scn.other.222222222222
`)
	writeFixture(t, root, "src/typo.mts", "// @implements "+"req.demo.999999999999\nexport function typo() {}\n"+
		"// @implements "+"req.other.111111111111\nexport function other() {}\n")
	writeFixture(t, root, "tests/loose.test.mts", "// @verifies "+otherScenarioID+"\nconst loose = 1;\n")
	index := runIndex(t, "--root", root, "--change", "example")
	for id, status := range map[string]string{
		"req.demo.999999999999":  "undeclared",
		"req.other.111111111111": "other-scope",
		otherScenarioID:          "unresolved",
	} {
		anchors := indexedAnchors(index, id)
		if len(anchors) != 1 || anchors[0].Status != status {
			t.Fatalf("%s anchors = %#v, want %s", id, anchors, status)
		}
	}
	last := index.Anchors[len(index.Anchors)-2:]
	if last[0].Scope != "" || last[0].ID != "req.demo.999999999999" || last[1].Scope != "" {
		t.Fatalf("anchors outside the scopes are not listed last: %#v", index.Anchors)
	}
}

// @verifies scn.linkindex.bda4420352ef.unit
func TestIndexCoversEveryScope(t *testing.T) {
	root := archivedFixture(t)
	for _, change := range []string{"alpha", "beta"} {
		writeFixture(t, root, "openspec/changes/"+change+"/specs/"+change+"/spec.md",
			"### Requirement: "+change+"\nVerification-ID: req."+change+".111111111111\n"+
				"#### Scenario: "+change+"\nVerification-ID: scn."+change+".222222222222\n")
	}
	if err := os.MkdirAll(filepath.Join(root, "openspec", "changes", "archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	index := runIndex(t, "--root", root, "--all")
	want := []IndexScope{{ID: "specs", Kind: "specs"}, {ID: "alpha", Kind: "change"}, {ID: "beta", Kind: "change"}}
	if !slices.Equal(index.Scopes, want) {
		t.Fatalf("scopes = %#v", index.Scopes)
	}
	scopes := make([]string, 0)
	for _, requirement := range index.Requirements {
		scopes = append(scopes, requirement.Scope+":"+requirement.ID)
	}
	if !slices.Equal(scopes, []string{
		"specs:req.demo.aaaaaaaaaaaa", "alpha:req.alpha.111111111111",
		"beta:req.beta.111111111111",
	}) {
		t.Fatalf("requirements = %v", scopes)
	}

	output := filepath.Join(root, "out", "index.json")
	if code, stdout, stderr := runCommand(t, "index", "--root", root, "--all", "--output-file", output); code != 0 ||
		stdout != "" {
		t.Fatalf("index --output-file = %d, %q, %q", code, stdout, stderr)
	}
	_, printed, _ := runCommand(t, "index", "--root", root, "--all")
	if content, err := os.ReadFile(output); err != nil || string(content) != printed {
		t.Fatalf("the written index differs from the printed one: %v", err)
	}
}

func TestIndexReportsFailures(t *testing.T) {
	empty := fixtureRoot(t)
	if code, _, stderr := runCommand(t, "index", "--root", empty, "--all"); code != 2 ||
		!strings.Contains(stderr, "no current specifications and no active changes") {
		t.Fatalf("index --all without scopes = %d, %q", code, stderr)
	}
	if code, _, _ := runCommand(t, "index", "--root", empty, "--change", "missing"); code != 2 {
		t.Fatalf("index of a missing change = %d", code)
	}
	root := linkedChangeFixture(t)
	writeFixture(t, root, "blocked", "file")
	if code, _, stderr := runCommand(t, "index", "--root", root, "--change", "example",
		"--output-file", "blocked/index.json"); code != 2 || !strings.Contains(stderr, "writing the index") {
		t.Fatalf("index write failure = %d, %q", code, stderr)
	}
	writeFixture(t, root, "openspec/changes/example/specs/broken/spec.md", string(make([]byte, 70_000)))
	if code, _, _ := runCommand(t, "index", "--root", root, "--change", "example"); code != 2 {
		t.Fatalf("index of an unreadable spec = %d", code)
	}
	if code, _, _ := runCommand(t, "index", "--root", root, "--change", "example", "extra"); code != 2 {
		t.Fatalf("index accepted a positional argument: %d", code)
	}

	for name, breakInput := range map[string]func(){
		"spec": func() {
			writeFixture(t, root, "openspec/changes/example/specs/broken/spec.md", string(make([]byte, 70_000)))
		},
		"anchor": func() {
			link := filepath.Join(root, "src", "broken.ts")
			if err := os.Symlink(filepath.Join(root, "missing.ts"), link); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root = linkedChangeFixture(t)
			breakInput()
			if _, err := loadIndex(root, []verificationScope{changeScope("example")}); err == nil {
				t.Fatal("expected an index error")
			}
		})
	}

	root = linkedChangeFixture(t)
	calls := make([]string, 0)
	failing := failingDeclarations{memoryBackend{calls: &calls}}
	if _, err := loadIndex(root, []verificationScope{{changeID: "example", backend: failing}}); err == nil {
		t.Fatal("expected a declaration error")
	}
	original := relativePath
	t.Cleanup(func() { relativePath = original })
	relativePath = func(base, target string) (string, error) {
		if strings.HasSuffix(target, "package.json") {
			return "", errors.New("relative failed")
		}
		return original(base, target)
	}
	if _, err := loadIndex(root, []verificationScope{changeScope("example")}); err == nil {
		t.Fatal("expected a digest error")
	}
}

// failingDeclarations is a backend whose declared identities cannot be read.
type failingDeclarations struct {
	memoryBackend
}

func (failingDeclarations) DeclaredIdentities(string) (map[string]bool, map[string]bool, error) {
	return nil, nil, errors.New("declarations failed")
}

// @verifies scn.specannotation.4432e2c478c1.unit
func TestIndexRecordsAnnotations(t *testing.T) {
	root := evidenceFixture(t)
	writeFixture(t, root, "openspec/changes/example/specs/other/spec.md", `## ADDED Requirements
### Requirement: Other
Verification-ID: req.other.111111111111
#### Scenario: Other works
Verification-ID: scn.other.222222222222
`)
	writeFixture(t, root, "openspec/specs/demo/spec.md", annotationCanonical+`
### Requirement: Current
Verification-ID: req.demo.333333333333
#### Scenario: Current works
Verification-ID: scn.demo.444444444444
`)
	index := runIndex(t, "--root", root, "--change", "example")
	v1 := "v1"
	want := []IndexSpecFile{
		{Scope: "example", Path: "openspec/changes/example/specs/demo/spec.md", Annotation: "annotated", Version: &v1},
		{Scope: "example", Path: "openspec/changes/example/specs/other/spec.md", Annotation: "missing"},
		{Scope: "specs", Path: "openspec/specs/demo/spec.md", Annotation: "annotated", Version: &v1},
	}
	if len(index.SpecFiles) != len(want) {
		t.Fatalf("spec files = %#v", index.SpecFiles)
	}
	for position, file := range index.SpecFiles {
		if file.Scope != want[position].Scope || file.Path != want[position].Path ||
			file.Annotation != want[position].Annotation ||
			pointerValue(file.Version) != pointerValue(want[position].Version) {
			t.Fatalf("spec file %d = %#v", position, file)
		}
	}
	versions := map[string]string{
		"req.demo.aaaaaaaaaaaa": "v1", "scn.demo.bbbbbbbbbbbb": "v1", "scn.demo.cccccccccccc": "v1",
		"req.other.111111111111": "", "scn.other.222222222222": "",
		"req.demo.333333333333": "v1", "scn.demo.444444444444": "v1",
	}
	for _, requirement := range index.Requirements {
		if pointerValue(requirement.SpecVersion) != versions[requirement.ID] {
			t.Fatalf("requirement %s has specVersion %v", requirement.ID, requirement.SpecVersion)
		}
	}
	for _, scenario := range index.Scenarios {
		if pointerValue(scenario.SpecVersion) != versions[scenario.ID] {
			t.Fatalf("scenario %s has specVersion %v", scenario.ID, scenario.SpecVersion)
		}
	}
	_, stdout, _ := runCommand(t, "index", "--root", root, "--change", "example")
	if !strings.Contains(stdout, `"specVersion": null`) || !strings.Contains(stdout, `"version": null`) {
		t.Fatalf("missing versions are not null: %s", stdout)
	}

	// A backend that reports no annotations lists its files as missing.
	built := BuildIndex(IndexInput{Scopes: []IndexScopeInput{{
		Scope:  IndexScope{ID: "memory", Kind: "change"},
		Parsed: ParsedSpecs{Files: []string{"memory/demo"}},
	}}})
	if len(built.SpecFiles) != 1 || built.SpecFiles[0].Annotation != annotationMissing ||
		built.SpecFiles[0].Version != nil {
		t.Fatalf("spec files without annotations = %#v", built.SpecFiles)
	}
}

// @verifies scn.linkindex.34d29862cf10.unit
func TestIndexListsTargetsAndTheMatrix(t *testing.T) {
	root := targetedFixture(t)
	writeTargetedPlan(t, root, true,
		targetedEntry(shareTextID, "ios", "unit"), targetedEntry(shareSheetID, "ios", "unit"))
	writeTargetedTest(t, root, "ios/share.test.mts", shareTextID+".ios.unit", "ios share text")
	digest, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := MarshalDeterministic(Evidence{
		SchemaVersion: evidenceSchemaVersion, InputDigest: digest,
		Executions: []TestExecution{
			execution("ios/share.test.mts", "ios share text", shareTextID+".ios.unit", "passed", digest),
		},
	})
	writeFixture(t, root, defaultEvidencePath, string(stored))
	index := runIndex(t, "--change", "example", "--root", root)
	if len(index.Targets) != 3 || index.Targets[0].Name != "android" ||
		!slices.Equal(index.Targets[1].Paths, []string{"ios/**", "shared/**"}) {
		t.Fatalf("index targets = %#v", index.Targets)
	}
	text, sheet := indexedScenario(t, index, "example", shareTextID), indexedScenario(t, index, "example", shareSheetID)
	var declared []string
	if err := json.Unmarshal(sheet.DeclaredTargets, &declared); err != nil {
		t.Fatal(err)
	}
	if string(text.DeclaredTargets) != "null" || !slices.Equal(text.ApplicableTargets, []string{"android", "ios"}) ||
		!slices.Equal(declared, []string{"ios"}) || !slices.Equal(sheet.ApplicableTargets, []string{"ios"}) {
		t.Fatalf("scenario targets = %s %v, %s %v", text.DeclaredTargets, text.ApplicableTargets,
			sheet.DeclaredTargets, sheet.ApplicableTargets)
	}
	if len(text.Evidence) != 1 || text.Evidence[0].Target != "ios" || text.Evidence[0].Execution.Outcome != "passed" {
		t.Fatalf("evidence = %#v", text.Evidence)
	}
	if anchors := indexedAnchors(index, shareTextID); len(anchors) != 1 || anchors[0].Target != "ios" {
		t.Fatalf("anchors = %#v", anchors)
	}
	matrix := index.Scopes[0].Matrix
	if cell := cellOf(t, matrixRow(t, matrix, shareSheetID), "android"); cell.State != matrixNotApplicable {
		t.Fatalf("narrowed android cell = %#v", cell)
	}
	textRow := matrixRow(t, matrix, shareTextID)
	if cellOf(t, textRow, "android").State != "missing" || cellOf(t, textRow, "ios").State != "passed" {
		t.Fatalf("text row = %#v", textRow)
	}
	selected := runIndex(t, "--change", "example", "--root", root, "--target", "android")
	if !slices.Equal(selected.Scopes[0].Matrix.Targets, []string{"android"}) ||
		!slices.Equal(selected.SelectedTargets, []string{"android"}) ||
		len(indexedAnchors(selected, shareTextID)) != 0 ||
		len(indexedScenario(t, selected, "example", shareTextID).Evidence) != 0 {
		t.Fatalf("--target android index = %#v", selected)
	}
	for _, scenario := range selected.Scenarios {
		if scenario.ID == shareSheetID {
			t.Fatal("a scenario narrowed to ios was indexed for android")
		}
	}
}

// @verifies scn.specannotation.f69cc0129044.unit
func TestIndexListsTheDeclaredTargetsOfFiles(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", mobileTargetsConfig)
	writeFixture(t, root, "openspec/specs/share/spec.md", strings.Replace(shareSpec, "## ADDED Requirements\n", "", 1))
	writeFixture(t, root, "openspec/specs/plain/spec.md", `<!-- stele: spec v1 -->
### Requirement: Plain
Verification-ID: req.plain.111111111111
#### Scenario: Plain works
Verification-ID: scn.plain.222222222222
- **WHEN** it runs
- **THEN** it passes
`)
	index := runIndex(t, "--specs", "--root", root)
	files := make(map[string]IndexSpecFile)
	for _, file := range index.SpecFiles {
		files[file.Path] = file
	}
	if share := files["openspec/specs/share/spec.md"]; !slices.Equal(share.Targets, []string{"ios", "android"}) {
		t.Fatalf("share file = %#v", share)
	}
	content, _ := json.Marshal(files["openspec/specs/plain/spec.md"])
	if strings.Contains(string(content), "targets") {
		t.Fatalf("an untargeted file lists targets: %s", content)
	}
	plain := indexedScenario(t, index, "specs", "scn.plain.222222222222")
	if plain.DeclaredTargets != nil || plain.ApplicableTargets != nil {
		t.Fatalf("an untargeted scenario has targets: %#v", plain)
	}
}

const (
	checkoutRequirement = "req.checkout.123456789abc"
	paymentRequirement  = "req.payment.abcdef012345"
)

// flowCodeAnchor is an @implements anchor on a declaration, with an optional
// step (zero for none) and description.
func flowCodeAnchor(id, path string, line int, selector string, step int, description string) Anchor {
	declaration := line + 1
	anchor := Anchor{
		ID: id, Annotation: "implements", Kind: "code", Path: path, Line: line, Selector: &selector,
		DeclarationLine: &declaration, Description: description,
	}
	if step != 0 {
		anchor.Step = &step
	}
	return anchor
}

// flowIndex builds the index of one change with the checkout and payment
// requirements from the given anchors, in the given order.
func flowIndex(anchors ...Anchor) Index {
	parsed := ParsedSpecs{Requirements: []Requirement{
		{ID: checkoutRequirement, Title: "Checkout", Source: Source{Path: "spec.md", Line: 1}},
		{ID: paymentRequirement, Title: "Payment", Source: Source{Path: "spec.md", Line: 9}},
	}}
	return BuildIndex(IndexInput{
		Scopes:  []IndexScopeInput{{Scope: IndexScope{ID: "example", Kind: "change"}, Parsed: parsed}},
		Anchors: anchors,
	})
}

// flowJSON is the implementation flow of an indexed requirement as JSON.
func flowJSON(t *testing.T, index Index, id string) string {
	t.Helper()
	for _, requirement := range index.Requirements {
		if requirement.ID == id {
			content, err := json.Marshal(requirement.ImplementationFlow)
			if err != nil {
				t.Fatal(err)
			}
			return string(content)
		}
	}
	t.Fatalf("requirement %s not indexed", id)
	return ""
}

// @verifies scn.linkindex.7b14de8698a5.unit
func TestIndexOrdersAnImplementationFlow(t *testing.T) {
	anchors := []Anchor{
		flowCodeAnchor(checkoutRequirement, "src/payment.ts", 4, "authorize", 10, "Authorize payment"),
		flowCodeAnchor(checkoutRequirement, "src/stock/service.ts", 12, "reserve", 2, "Reserve inventory"),
		flowCodeAnchor(checkoutRequirement, "src/cart.ts", 18, "validateBasket", 1, "Validate basket"),
		flowCodeAnchor(checkoutRequirement, "src/stock/repository.ts", 3, "lock", 2, "Lock the rows"),
		flowCodeAnchor(checkoutRequirement, "src/checkout.ts", 40, "checkout", 0, "Coordinates checkout"),
	}
	want := `{"steps":[` +
		`{"step":1,"contributors":[{"path":"src/cart.ts","line":18,"selector":"validateBasket",` +
		`"description":"Validate basket"}]},` +
		`{"step":2,"contributors":[{"path":"src/stock/repository.ts","line":3,"selector":"lock",` +
		`"description":"Lock the rows"},{"path":"src/stock/service.ts","line":12,"selector":"reserve",` +
		`"description":"Reserve inventory"}]},` +
		`{"step":10,"contributors":[{"path":"src/payment.ts","line":4,"selector":"authorize",` +
		`"description":"Authorize payment"}]}],` +
		`"unnumbered":[{"path":"src/checkout.ts","line":40,"selector":"checkout",` +
		`"description":"Coordinates checkout"}]}`
	for shift := range anchors {
		shuffled := append(append([]Anchor{}, anchors[shift:]...), anchors[:shift]...)
		if got := flowJSON(t, flowIndex(shuffled...), checkoutRequirement); got != want {
			t.Fatalf("flow of rotation %d =\n%s\nwant\n%s", shift, got, want)
		}
	}
	index := flowIndex(anchors...)
	implementations := index.Requirements[0].Implementations
	if len(implementations) != 5 || implementations[0].Path != "src/cart.ts" ||
		stepNumber(implementations[0].Step) != 1 || implementations[0].Description != "Validate basket" {
		t.Fatalf("implementations = %#v", implementations)
	}
	for _, anchor := range index.Anchors {
		if anchor.Path == "src/payment.ts" &&
			(stepNumber(anchor.Step) != 10 || anchor.Description != "Authorize payment") {
			t.Fatalf("indexed anchor = %#v", anchor)
		}
	}
}

// @verifies scn.implementationflow.00ecab045bb3.unit
func TestImplementationFlowCombinesDeclarationsInOneStep(t *testing.T) {
	anchors := []Anchor{
		flowCodeAnchor(checkoutRequirement, "src/stock/service.ts", 30, "StockService.reserve", 2, "Reserve stock"),
		flowCodeAnchor(checkoutRequirement, "src/stock/repository.ts", 8, "StockRepository.lock", 2, "Lock rows"),
		flowCodeAnchor(checkoutRequirement, "src/stock/service.ts", 5, "StockService.check", 2, "Check stock"),
	}
	want := `{"steps":[{"step":2,"contributors":[` +
		`{"path":"src/stock/repository.ts","line":8,"selector":"StockRepository.lock","description":"Lock rows"},` +
		`{"path":"src/stock/service.ts","line":5,"selector":"StockService.check","description":"Check stock"},` +
		`{"path":"src/stock/service.ts","line":30,"selector":"StockService.reserve","description":"Reserve stock"}` +
		`]}]}`
	for _, order := range [][]int{{0, 1, 2}, {2, 1, 0}, {1, 0, 2}} {
		shuffled := []Anchor{anchors[order[0]], anchors[order[1]], anchors[order[2]]}
		if got := implementationFlow(shuffled); mustJSON(t, got) != want {
			t.Fatalf("flow of %v =\n%s\nwant\n%s", order, mustJSON(t, got), want)
		}
	}
	if flow := implementationFlow([]Anchor{flowCodeAnchor(checkoutRequirement, "a.ts", 1, "a", 0, "")}); flow != nil {
		t.Fatalf("a flow without steps or descriptions = %#v", flow)
	}
}

// @verifies scn.implementationflow.eeffffa1db0a.unit
func TestImplementationFlowLinksOneDeclarationToSeveralRequirements(t *testing.T) {
	// Three stacked comments above the declaration on line 5; the checkout
	// comment is repeated, and the flow shows it once.
	anchors := []Anchor{
		flowCodeAnchor(checkoutRequirement, "src/checkout.ts", 3, "checkout", 2, "Reserve inventory"),
		flowCodeAnchor(paymentRequirement, "src/checkout.ts", 4, "checkout", 1, "Authorize the card"),
		flowCodeAnchor(checkoutRequirement, "src/checkout.ts", 2, "checkout", 2, "Reserve inventory"),
	}
	declaration := 5
	for index := range anchors {
		anchors[index].DeclarationLine = &declaration
	}
	index := flowIndex(anchors...)
	checkout := `{"steps":[{"step":2,"contributors":[{"path":"src/checkout.ts","line":2,"selector":"checkout",` +
		`"description":"Reserve inventory"}]}]}`
	payment := `{"steps":[{"step":1,"contributors":[{"path":"src/checkout.ts","line":4,"selector":"checkout",` +
		`"description":"Authorize the card"}]}]}`
	if got := flowJSON(t, index, checkoutRequirement); got != checkout {
		t.Fatalf("checkout flow = %s", got)
	}
	if got := flowJSON(t, index, paymentRequirement); got != payment {
		t.Fatalf("payment flow = %s", got)
	}
	// Every physical anchor stays in the legacy arrays.
	if len(index.Requirements[0].Implementations) != 2 || len(index.Requirements[1].Implementations) != 1 ||
		len(index.Anchors) != 3 {
		t.Fatalf("physical anchors = %#v, %#v", index.Requirements, index.Anchors)
	}
	for _, anchor := range index.Anchors {
		if anchor.Status != "linked" || anchor.Scope != "example" {
			t.Fatalf("anchor = %#v", anchor)
		}
	}
}

// @verifies scn.implementationflow.6a2ec64cc38c.unit
func TestImplementationFlowShowsGapsAndRepeatedSteps(t *testing.T) {
	index := flowIndex(
		flowCodeAnchor(checkoutRequirement, "src/cart.ts", 1, "validate", 1, "Validate"),
		flowCodeAnchor(checkoutRequirement, "src/pay.ts", 1, "pay", 3, "Pay"),
		flowCodeAnchor(checkoutRequirement, "src/notify.ts", 1, "notify", 3, "Notify"),
	)
	want := `{"steps":[{"step":1,"contributors":[{"path":"src/cart.ts","line":1,"selector":"validate",` +
		`"description":"Validate"}]},{"step":3,"contributors":[{"path":"src/notify.ts","line":1,"selector":"notify",` +
		`"description":"Notify"},{"path":"src/pay.ts","line":1,"selector":"pay","description":"Pay"}]}]}`
	if got := flowJSON(t, index, checkoutRequirement); got != want {
		t.Fatalf("flow =\n%s\nwant\n%s", got, want)
	}
}

func TestImplementationFlowOrdersStepsAboveTenDigits(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("steps above ten digits need a 64-bit int")
	}
	large, larger := int64(9_999_999_999), int64(10_000_000_000)
	index := flowIndex(
		flowCodeAnchor(checkoutRequirement, "src/last.ts", 1, "last", math.MaxInt, "Last"),
		flowCodeAnchor(checkoutRequirement, "src/larger.ts", 1, "larger", int(larger), "Larger"),
		flowCodeAnchor(checkoutRequirement, "src/large.ts", 1, "large", int(large), "Large"),
	)
	want := `{"steps":[{"step":9999999999,"contributors":[{"path":"src/large.ts","line":1,"selector":"large",` +
		`"description":"Large"}]},{"step":10000000000,"contributors":[{"path":"src/larger.ts","line":1,` +
		`"selector":"larger","description":"Larger"}]},{"step":9223372036854775807,"contributors":[` +
		`{"path":"src/last.ts","line":1,"selector":"last","description":"Last"}]}]}`
	if got := flowJSON(t, index, checkoutRequirement); got != want {
		t.Fatalf("flow =\n%s\nwant\n%s", got, want)
	}
}

// @verifies scn.linkindex.7f4908ce90b2.unit
func TestIndexDescribesASharedTestOncePerEvidenceAnchor(t *testing.T) {
	root := linkedChangeFixture(t)
	writeFixture(t, root, "tests/value.test.mts", "import test from \"node:test\";\n"+
		"// @verifies "+evidenceScenarioID+".unit Returns the stored value\n"+
		"// @verifies "+otherScenarioID+".unit Reports that nothing is stored\n"+
		"void test(\"returns the value\", () => {});\n")
	index := runIndex(t, "--root", root, "--change", "example")
	for _, want := range []struct{ scenario, description string }{
		{evidenceScenarioID, "Returns the stored value"},
		{otherScenarioID, "Reports that nothing is stored"},
	} {
		scenario := indexedScenario(t, index, "example", want.scenario)
		unit := scenario.Evidence[slices.IndexFunc(scenario.Evidence, func(item IndexEvidence) bool {
			return item.Level == "unit"
		})]
		if len(unit.Tests) != 1 || unit.Tests[0].Path != "tests/value.test.mts" ||
			pointerValue(unit.Tests[0].Selector) != "returns the value" ||
			unit.Tests[0].Description != want.description {
			t.Fatalf("%s unit tests = %#v", want.scenario, unit.Tests)
		}
	}
}

func TestIndexOmitsEmptyFlowMetadata(t *testing.T) {
	root := linkedChangeFixture(t)
	code, stdout, _ := runCommand(t, "index", "--root", root, "--change", "example")
	for _, field := range []string{`"step"`, `"description"`, `"implementationFlow"`, `"unnumbered"`} {
		if code != 0 || strings.Contains(stdout, field) {
			t.Fatalf("legacy index contains %s: %s", field, stdout)
		}
	}
	link, err := json.Marshal(resolvedLink(Anchor{ID: "req.demo.aaaaaaaaaaaa", Kind: "code"}))
	if err != nil || strings.Contains(string(link), "step") || strings.Contains(string(link), "description") {
		t.Fatalf("legacy link = %s, %v", link, err)
	}
	described := resolvedLink(flowCodeAnchor(checkoutRequirement, "a.ts", 1, "a", 2, "Reserve"))
	if stepNumber(described.Step) != 2 || described.Description != "Reserve" {
		t.Fatalf("described link = %#v", described)
	}
	// An anchor with a malformed step never reaches the index.
	invalid := flowCodeAnchor(checkoutRequirement, "a.ts", 1, "a", 0, "")
	invalid.flowInvalid = checkoutRequirement + ".0"
	if index := flowIndex(invalid); len(index.Anchors) != 0 || len(index.Requirements[0].Implementations) != 0 {
		t.Fatalf("invalid anchor indexed: %#v", index)
	}
}

// @verifies scn.linkindex.b2a2eb482b8f.unit
func TestIndexListsLinksInBothDirections(t *testing.T) {
	root := linkedFixture(t)
	paidID := "req.communitypaid.ffffffffffff"
	writeFixture(t, root, "openspec/changes/rents/specs/community/paid/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Show paid rents", paidID, "show paid rents",
			"Relies on: "+billingID+" ("+billingTitle+")", "Relies on: req.nothing.123456789abc")))
	index, err := loadIndex(root, []verificationScope{changeScope("rents"), specsScope()})
	if err != nil {
		t.Fatal(err)
	}
	requirements := make(map[string]IndexRequirement)
	for _, requirement := range index.Requirements {
		requirements[requirement.Scope+" "+requirement.ID] = requirement
	}
	paid := requirements["rents "+paidID]
	title := billingTitle
	if want := []IndexSpecLink{
		{
			ID: billingID, Title: &title, Status: "linked", Scope: "specs", Capability: "domain/billing",
			RequirementTitle: billingTitle, Source: &Source{Path: billingSpecPath, Line: 9},
		},
		{ID: "req.nothing.123456789abc", Status: "unknown"},
	}; mustJSON(t, paid.ReliesOn) != mustJSON(t, want) {
		t.Fatalf("reliesOn = %s", mustJSON(t, paid.ReliesOn))
	}
	billing := requirements["specs "+billingID]
	relying := make([]string, 0)
	for _, end := range billing.ReliedOnBy {
		relying = append(relying, end.Scope+" "+end.ID+" "+end.Capability)
	}
	if !slices.Equal(relying, []string{
		"rents " + paidID + " community/paid",
		"specs " + adminRentsID + " admin/rents",
		"specs " + communityRentsID + " community/rents",
	}) {
		t.Fatalf("reliedOnBy = %v", relying)
	}
	if billing.ReliesOn != nil || paid.ReliedOnBy != nil {
		t.Fatalf("unexpected links: %#v %#v", billing.ReliesOn, paid.ReliedOnBy)
	}
	document := mustJSON(t, index)
	if !strings.Contains(document, `"title": null`) && !strings.Contains(document, `"title":null`) {
		t.Fatalf("an untitled link has no null title:\n%s", document)
	}
}
