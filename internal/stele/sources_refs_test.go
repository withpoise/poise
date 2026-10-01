package stele

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// visibleSpec rewrites a version 2 specification into version 1.
func visibleSpec(content string) string {
	replacer := strings.NewReplacer("stele: spec v2", "stele: spec v1")
	lines := strings.Split(replacer.Replace(content), "\n")
	for index, line := range lines {
		if meta, found := readMetadataLine(line); found && meta.form == metadataHidden {
			lines[index], _ = metadataText(meta, metadataVisible)
		}
	}
	return strings.Join(lines, "\n")
}

// referencedChange writes a change whose requirement holds a link, targets,
// and two references, and whose scenario holds none assumption.
func referencedChange(t *testing.T, root, change string, version1 bool, withReferences bool) {
	t.Helper()
	requirementMeta := []string{"<!-- relies-on: req.rent.111111111111 (Charge rent) -->", "Targets: web"}
	scenarioMeta := []string{}
	if withReferences {
		requirementMeta = append(requirementMeta, "<!-- source: legacy app/models/rent.rb#L10-L42 -->",
			"<!-- source: notion 3f2a9c contradicts -->")
		scenarioMeta = append(scenarioMeta, "<!-- source: none assumption -->")
	}
	content := strings.Replace(sourceSpecV2(requirementMeta, scenarioMeta), "<!-- stele: spec v2 -->",
		"<!-- stele: spec v2; targets: web -->", 1)
	if version1 {
		content = visibleSpec(content)
	}
	writeFixture(t, root, "openspec/changes/"+change+"/specs/rent/spec.md", content)
}

// @verifies scn.specsources.e4e5b278cff1.unit
func TestReadReferencesInBothSpecificationFormats(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/rent/spec.md", "<!-- stele: spec v2; targets: web -->\n"+
		"### Requirement: Charge rent\n<!-- id: req.rent.111111111111 -->\nThe system SHALL charge rent.\n\n"+
		"#### Scenario: Charge monthly\n<!-- id: scn.rent.222222222222 -->\n- **WHEN** a month starts\n"+
		"- **THEN** rent is charged\n")
	referencedChange(t, root, "hidden", false, true)
	referencedChange(t, root, "visible", true, true)
	referencedChange(t, root, "plain", false, false)
	targets := map[string]string{"web": "web/**"}
	hidden := parseTargetedScope(t, root, changeScope("hidden"), targets)
	visible := parseTargetedScope(t, root, changeScope("visible"), targets)
	plain := parseTargetedScope(t, root, changeScope("plain"), targets)
	requirement := hidden.Requirements[0]
	want := []SourceRef{
		{
			Source: "legacy", Locator: "app/models/rent.rb#L10-L42", Relation: relationDerivedFrom,
			At: Source{Path: "openspec/changes/hidden/specs/rent/spec.md", Line: 8},
		},
		{
			Source: "notion", Locator: "3f2a9c", Relation: relationContradicts,
			At: Source{Path: "openspec/changes/hidden/specs/rent/spec.md", Line: 9},
		},
	}
	if !reflect.DeepEqual(requirement.Sources, want) {
		t.Fatalf("requirement sources = %#v", requirement.Sources)
	}
	scenario := requirement.Scenarios[0]
	if len(scenario.Sources) != 1 || !scenario.Sources[0].none() || scenario.Sources[0].Relation != relationAssumption {
		t.Fatalf("scenario sources = %#v", scenario.Sources)
	}
	for _, other := range []ParsedSpecs{visible, plain} {
		if other.Requirements[0].Text != requirement.Text || other.Requirements[0].Scenarios[0].Text != scenario.Text ||
			!slices.Equal(other.Requirements[0].DeclaredTargets, []string{"web"}) {
			t.Fatalf("texts differ: %#v", other.Requirements[0])
		}
	}
	if len(visible.Requirements[0].Sources) != 2 || visible.Requirements[0].Sources[1].Relation != relationContradicts {
		t.Fatalf("version 1 sources = %#v", visible.Requirements[0].Sources)
	}
	entry := EvidenceEntry{ID: "scn.rent.444444444444.unit", Level: "unit", Rationale: "pure"}
	if evidenceDigest(scenario, entry) != evidenceDigest(plain.Requirements[0].Scenarios[0], entry) {
		t.Fatal("a reference changed the approval digest")
	}
	if !slices.Equal(codes(hidden.Diagnostics, ""), codes(visible.Diagnostics, "")) {
		t.Fatalf("findings differ: %v and %v", codes(hidden.Diagnostics, ""), codes(visible.Diagnostics, ""))
	}
	if strings.Contains(requirement.Text, "source") || strings.Contains(scenario.Body, "assumption") {
		t.Fatalf("a reference entered the text: %q %q", requirement.Text, scenario.Body)
	}
}

// @verifies scn.specsources.e4e5b278cff1.integration
func TestOpenSpecKeepsReferencesThroughValidationAndArchive(t *testing.T) {
	root := openSpecOnlyProject(t)
	writeFixture(t, root, "openspec/specs/rent/spec.md", "<!-- stele: spec v2 -->\n# rent Specification\n\n"+
		"## Purpose\n\nCharge and split the rent of shared homes.\n\n## Requirements\n\n"+
		"### Requirement: Charge rent\n<!-- id: req.rent.111111111111 -->\nThe system SHALL charge rent.\n\n"+
		"#### Scenario: Charge monthly\n<!-- id: scn.rent.222222222222 -->\n- **WHEN** a month starts\n"+
		"- **THEN** rent is charged\n")
	directory := "openspec/changes/split/"
	writeFixture(t, root, directory+"proposal.md", sourceProposal("- Source: linear ENG-412"))
	writeFixture(t, root, directory+"tasks.md", "## 1. Work\n\n- [ ] 1.1 Split rent\n")
	writeFixture(t, root, directory+"specs/rent/spec.md", sourceSpecV2(
		[]string{"<!-- source: legacy app/models/rent.rb#L10-L42 -->"},
		[]string{"<!-- source: notion 3f2a9c contradicts -->", "<!-- source: none assumption -->"}))
	openSpec(t, root, "validate", "split", "--strict")
	openSpec(t, root, "archive", "split", "--yes")
	archived := readTestFile(t, root, "openspec/specs/rent/spec.md")
	for _, kept := range []string{
		"### Requirement: Split rent\n<!-- id: req.rent.333333333333 -->\n" +
			"<!-- source: legacy app/models/rent.rb#L10-L42 -->\n",
		"<!-- id: scn.rent.444444444444 -->\n<!-- source: notion 3f2a9c contradicts -->\n" +
			"<!-- source: none assumption -->\n",
	} {
		if !strings.Contains(archived, kept) {
			t.Fatalf("the archived specification lost a reference:\n%s", archived)
		}
	}
	parsed, err := parseScopeSpecs(root, verificationScope{currentSpecs: true})
	if err != nil {
		t.Fatal(err)
	}
	if found := codes(parsed.Diagnostics, "SOURCE_REF"); len(found) != 0 {
		t.Fatalf("reference diagnostics = %v", found)
	}
}

// @verifies scn.specsources.54e161fd996e.unit
func TestMalformedAndMisplacedReferencesAreReported(t *testing.T) {
	root := fixtureRoot(t)
	content := sourceSpecV2(nil, []string{
		"<!-- source: legacy -->", "<!-- source: legacy app.rb copied -->", "<!-- source: none -->",
		"<!-- source: none derived-from -->", "<!-- source: legacy app.rb derived-from extra -->",
		"<!-- source: legacy app.rb -->", "<!-- source: legacy app.rb contradicts -->",
		"<!-- source: Legacy app.rb -->", "<!-- source:  -->",
	})
	content = strings.Replace(content, "The system SHALL split rent between tenants.",
		"The system SHALL split rent between tenants.\n<!-- source: legacy body.rb -->", 1)
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", content)
	parsed, err := parseScopeSpecs(root, changeScope("split"))
	if err != nil {
		t.Fatal(err)
	}
	lines := map[int]string{}
	for _, item := range parsed.Diagnostics {
		if strings.HasPrefix(item.Code, "SOURCE_REF") {
			lines[item.Source.Line] = item.Code
		}
	}
	want := map[int]string{
		7: "SOURCE_REF_MISPLACED", 11: "SOURCE_REF_MALFORMED", 12: "SOURCE_REF_MALFORMED",
		13: "SOURCE_REF_MALFORMED", 14: "SOURCE_REF_MALFORMED", 15: "SOURCE_REF_MALFORMED",
		17: "SOURCE_REF_MALFORMED", 18: "SOURCE_REF_MALFORMED", 19: "SOURCE_REF_MALFORMED",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("reference findings by line = %v\n%s", lines, content)
	}
	scenario := parsed.Requirements[0].Scenarios[0]
	if len(scenario.Sources) != 1 || scenario.Sources[0].Locator != "app.rb" {
		t.Fatalf("well-formed references = %#v", scenario.Sources)
	}
	if !strings.Contains(parsed.Requirements[0].Text, "<!-- source: legacy body.rb -->") {
		t.Fatalf("a misplaced line must stay text: %q", parsed.Requirements[0].Text)
	}
}

func TestParseSourceValueExplainsEachProblem(t *testing.T) {
	for value, problem := range map[string]string{
		"":                         "it names no source",
		"none":                     "none must be followed",
		"Legacy a":                 "is not a source name",
		"legacy":                   "has no locator",
		"legacy a contradicts b":   "more than a source",
		"legacy a copied":          "copied is not a relation",
		"legacy a\tdropped":        "",
		"none assumption":          "",
		"notion 3f2a9c assumption": "",
	} {
		_, got := parseSourceValue(value)
		if (problem == "") != (got == "") || !strings.Contains(got, problem) {
			t.Errorf("parseSourceValue(%q) = %q, want %q", value, got, problem)
		}
	}
	if reference, _ := parseSourceValue("legacy a dropped"); reference.appliesToItems() {
		t.Fatal("a dropped reference must not apply to items")
	}
}

func TestSourceLinesInTheOtherFormAreReported(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md",
		sourceSpecV2([]string{"Source: legacy app.rb"}, nil))
	parsed, err := parseScopeSpecs(root, changeScope("split"))
	if err != nil {
		t.Fatal(err)
	}
	if !hasDiagnostic(parsed.Diagnostics, "SPEC_METADATA_FORM") || len(parsed.Requirements[0].Sources) != 1 {
		t.Fatalf("diagnostics = %#v, sources = %#v", parsed.Diagnostics, parsed.Requirements[0].Sources)
	}
	for _, item := range parsed.Diagnostics {
		if item.Code == "SPEC_METADATA_FORM" && !strings.Contains(item.Message, "`Source:`") {
			t.Fatalf("message = %q", item.Message)
		}
	}
}
