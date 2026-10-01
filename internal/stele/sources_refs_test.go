package stele

import (
	"os"
	"path/filepath"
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
// and three references, and whose scenario holds none.
func referencedChange(t *testing.T, root, change string, version1 bool, withReferences bool) {
	t.Helper()
	requirementMeta := []string{"<!-- relies-on: req.rent.111111111111 (Charge rent) -->", "Targets: web"}
	scenarioMeta := []string{}
	if withReferences {
		requirementMeta = append(requirementMeta, "<!-- source: notion ADM-CHG-01 -->",
			"<!-- source: refactor charge_type (schema/billing/charge-config.ts) -->",
			"<!-- source: legacy rent split legacy:app/models/rent.rb#L10-L42 -->")
		scenarioMeta = append(scenarioMeta, "<!-- source: none -->")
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
	path := "openspec/changes/hidden/specs/rent/spec.md"
	want := []SourceRef{
		{Source: "notion", Reference: "ADM-CHG-01", At: Source{Path: path, Line: 8}},
		{
			Source: "refactor", Reference: "charge_type (schema/billing/charge-config.ts)",
			At: Source{Path: path, Line: 9},
		},
		{
			Source: "legacy", Reference: "rent split", Resolve: "legacy:app/models/rent.rb#L10-L42",
			Locator: "app/models/rent.rb#L10-L42", At: Source{Path: path, Line: 10},
		},
	}
	if !reflect.DeepEqual(requirement.Sources, want) {
		t.Fatalf("requirement sources = %#v", requirement.Sources)
	}
	scenario := requirement.Scenarios[0]
	if len(scenario.Sources) != 1 || !scenario.Sources[0].none() || scenario.Sources[0].Note != "" {
		t.Fatalf("scenario sources = %#v", scenario.Sources)
	}
	for _, other := range []ParsedSpecs{visible, plain} {
		if other.Requirements[0].Text != requirement.Text || other.Requirements[0].Scenarios[0].Text != scenario.Text ||
			!slices.Equal(other.Requirements[0].DeclaredTargets, []string{"web"}) {
			t.Fatalf("texts differ: %#v", other.Requirements[0])
		}
	}
	visibleSources := visible.Requirements[0].Sources
	if len(visibleSources) != 3 || visibleSources[1].Reference != want[1].Reference ||
		visibleSources[2].Locator != want[2].Locator {
		t.Fatalf("version 1 sources = %#v", visibleSources)
	}
	entry := EvidenceEntry{ID: "scn.rent.444444444444.unit", Level: "unit", Rationale: "pure"}
	if evidenceDigest(scenario, entry) != evidenceDigest(plain.Requirements[0].Scenarios[0], entry) {
		t.Fatal("a reference changed the approval digest")
	}
	if !slices.Equal(codes(hidden.Diagnostics, ""), codes(visible.Diagnostics, "")) {
		t.Fatalf("findings differ: %v and %v", codes(hidden.Diagnostics, ""), codes(visible.Diagnostics, ""))
	}
	if strings.Contains(requirement.Text, "source") || strings.Contains(scenario.Body, "none") {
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
		[]string{"<!-- source: legacy rent split legacy:app/models/rent.rb#L10-L42 -->"},
		[]string{
			"<!-- source: refactor charge_type (schema/billing/charge-config.ts) -->",
			`<!-- source: notion glossary "Charge type" -->`, "<!-- source: none -->",
		}))
	openSpec(t, root, "validate", "split", "--strict")
	openSpec(t, root, "archive", "split", "--yes")
	archived := readTestFile(t, root, "openspec/specs/rent/spec.md")
	for _, kept := range []string{
		"### Requirement: Split rent\n<!-- id: req.rent.333333333333 -->\n" +
			"<!-- source: legacy rent split legacy:app/models/rent.rb#L10-L42 -->\n",
		"<!-- id: scn.rent.444444444444 -->\n" +
			"<!-- source: refactor charge_type (schema/billing/charge-config.ts) -->\n" +
			"<!-- source: notion glossary \"Charge type\" -->\n<!-- source: none -->\n",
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

// sourceFindings lists the source findings of a parsed scope by line.
func sourceFindings(diagnostics []Diagnostic) map[int]string {
	lines := map[int]string{}
	for _, item := range diagnostics {
		if strings.HasPrefix(item.Code, "SOURCE_") {
			lines[item.Source.Line] = item.Code + " " + item.Severity
		}
	}
	return lines
}

// @verifies scn.specsources.54e161fd996e.unit
func TestMalformedReferencesAreReported(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil, []string{
		"<!-- source: notion -->", "<!-- source: ADM-CHG-01, ADM-CHG-02 -->",
		"<!-- source: notion ADM-CHG-01 https:// -->", "<!-- source: legacy rent split legacy: -->",
		"<!-- source: notion ADM-CHG-01 -->", "<!-- source: notion ADM-CHG-01 -->",
	}))
	result := verifySourceScope(t, root, changeScope("split"))
	malformed := "SOURCE_REF_MALFORMED error"
	want := map[int]string{10: malformed, 11: malformed, 12: malformed, 13: malformed, 15: malformed}
	if got := sourceFindings(result.Diagnostics); !reflect.DeepEqual(got, want) {
		t.Fatalf("reference findings by line = %v", got)
	}
	if result.Passed {
		t.Fatal("verification must fail on malformed references")
	}
	scenario := result.parsed.Requirements[0].Scenarios[0]
	if len(scenario.Sources) != 1 || scenario.Sources[0].Reference != "ADM-CHG-01" {
		t.Fatalf("well-formed references = %#v", scenario.Sources)
	}
}

// @verifies scn.specsources.319acd1ab6a6.unit
func TestRecognizeTheResolvePart(t *testing.T) {
	for value, want := range map[string]SourceRef{
		"notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01-3f2a9c": {
			Source: "notion", Reference: "ADM-CHG-01", Resolve: "https://www.notion.so/acme/ADM-CHG-01-3f2a9c",
			Link: "https://www.notion.so/acme/ADM-CHG-01-3f2a9c",
		},
		"notion ADM-CHG-02 notion:3f2a9c": {
			Source: "notion", Reference: "ADM-CHG-02", Resolve: "notion:3f2a9c", Locator: "3f2a9c",
		},
		"notion https://www.notion.so/acme/ADM-CHG-03": {
			Source: "notion", Reference: "https://www.notion.so/acme/ADM-CHG-03",
		},
		"notion meeting note:pricing":   {Source: "notion", Reference: "meeting note:pricing"},
		"linear ENG-412 notion:3f2a9c":  {Source: "linear", Reference: "ENG-412 notion:3f2a9c"},
		`notion glossary "Charge type"`: {Source: "notion", Reference: `glossary "Charge type"`},
		"refactor charge_type (schema/billing/charge-config.ts)": {
			Source: "refactor", Reference: "charge_type (schema/billing/charge-config.ts)",
		},
		"notion  two\tspaces   apart": {Source: "notion", Reference: "two spaces apart"},
	} {
		parsed := parseSourceValue(value)
		if parsed.problem != "" || parsed.deprecated != "" || !reflect.DeepEqual(parsed.reference, want) {
			t.Errorf("parseSourceValue(%q) = %#v", value, parsed)
		}
	}
	for value, problem := range map[string]string{
		"":                           "it names no source",
		"Notion ADM-CHG-01":          "is not a source name",
		"notion":                     "has no reference",
		"notion ADM-CHG-01 https://": "is not an absolute URL with a host",
		"notion ADM-CHG-01 http://[": "is not an absolute URL with a host",
		"legacy rent split legacy:":  "the locator after legacy: is empty",
	} {
		if parsed := parseSourceValue(value); !strings.Contains(parsed.problem, problem) || problem == "" {
			t.Errorf("parseSourceValue(%q) problem = %q, want %q", value, parsed.problem, problem)
		}
	}
}

// @verifies scn.specsources.7c17d02a1baf.unit
func TestSourceLinesInProseAreWarnings(t *testing.T) {
	root := fixtureRoot(t)
	content := strings.Replace(visibleSpec(sourceSpecV2(nil, nil)), "The system SHALL split rent between tenants.",
		"The system SHALL split rent between tenants.\nSource: ADM-CHG-01, ADM-CHG-02, glossary \"Charge type\"\n"+
			"Source: notion ADM-CHG-03", 1)
	content = strings.Replace(content, "- **THEN** each pays half", "- **THEN** each pays half\n"+
		"<!-- source: none inferred -->", 1)
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", content)
	result := verifySourceScope(t, root, changeScope("split"))
	misplaced := "SOURCE_REF_MISPLACED warning"
	want := map[int]string{7: misplaced, 8: misplaced, 14: misplaced}
	if got := sourceFindings(result.Diagnostics); !reflect.DeepEqual(got, want) || !result.Passed {
		t.Fatalf("findings = %v, passed = %v", got, result.Passed)
	}
	messages := map[int]string{}
	for _, item := range result.Diagnostics {
		messages[item.Source.Line] = item.Message
	}
	for line, rewritten := range map[int]string{
		7:  "`Source: <source> ADM-CHG-01, ADM-CHG-02, glossary \"Charge type\"`",
		8:  "`Source: notion ADM-CHG-03`",
		14: "`<!-- source: none inferred -->`",
	} {
		if !strings.Contains(messages[line], rewritten) {
			t.Errorf("line %d message = %q, want %s", line, messages[line], rewritten)
		}
	}
	requirement := result.parsed.Requirements[0]
	if !strings.Contains(requirement.Text, "Source: notion ADM-CHG-03") || len(requirement.Sources) != 0 {
		t.Fatalf("misplaced lines must stay text: %q, %#v", requirement.Text, requirement.Sources)
	}
}

// @verifies scn.specsources.6583cb157502.unit
func TestDeprecatedRelationsAreWarnings(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", visibleSpec(sourceSpecV2(nil, []string{
		"<!-- source: legacy app/models/rent.rb#L10-L42 contradicts -->",
		"<!-- source: notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01 dropped -->",
		"<!-- source: none assumption -->", "<!-- source: notion contradicts -->",
	})))
	result := verifySourceScope(t, root, changeScope("split"))
	deprecated := "SOURCE_REF_DEPRECATED warning"
	if got := sourceFindings(result.Diagnostics); !reflect.DeepEqual(got,
		map[int]string{10: deprecated, 11: deprecated, 12: deprecated}) || !result.Passed {
		t.Fatalf("findings = %v, passed = %v", got, result.Passed)
	}
	want := []SourceRef{
		{Source: "legacy", Reference: "app/models/rent.rb#L10-L42"},
		{
			Source: "notion", Reference: "ADM-CHG-01", Resolve: "https://www.notion.so/acme/ADM-CHG-01",
			Link: "https://www.notion.so/acme/ADM-CHG-01",
		},
		{Source: "none"},
		{Source: "notion", Reference: "contradicts"},
	}
	sources := result.parsed.Requirements[0].Scenarios[0].Sources
	for index := range sources {
		sources[index].At = Source{}
	}
	if !reflect.DeepEqual(sources, want) {
		t.Fatalf("sources = %#v", sources)
	}
	messages := strings.Join(diagnosticMessages(result.Diagnostics), "\n")
	for _, rewritten := range []string{
		"`Source: legacy app/models/rent.rb#L10-L42`",
		"`Source: notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01`",
		"`Source: none`",
	} {
		if !strings.Contains(messages, rewritten) {
			t.Errorf("messages lack %s:\n%s", rewritten, messages)
		}
	}
}

// @verifies scn.specsources.ca5acc1672b0.unit
func TestAnAssumptionCarriesItsReason(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec"}`+"\n")
	writeFixture(t, root, "openspec/specs/rent/spec.md", strings.Replace(sourceSpecV2(
		[]string{"<!-- source: none inferred from the legacy admin UI -->"},
		[]string{"<!-- source: none see https://example.com/admin none:x -->"}),
		"## ADDED Requirements", "## Requirements", 1)+"\n#### Scenario: Split between three\n"+
		"<!-- id: scn.rent.555555555555 -->\n<!-- source: none -->\n- **WHEN** three tenants share a home\n"+
		"- **THEN** each pays a third\n")
	result := verifySourceScope(t, root, verificationScope{currentSpecs: true})
	if got := sourceFindings(result.Diagnostics); len(got) != 0 || !result.Passed {
		t.Fatalf("findings = %v, passed = %v", got, result.Passed)
	}
	requirement := result.parsed.Requirements[0]
	notes := []string{
		requirement.Sources[0].Note, requirement.Scenarios[0].Sources[0].Note,
		requirement.Scenarios[1].Sources[0].Note,
	}
	wantNotes := []string{"inferred from the legacy admin UI", "see https://example.com/admin none:x", ""}
	if !slices.Equal(notes, wantNotes) ||
		requirement.Scenarios[0].Sources[0].Resolve != "" {
		t.Fatalf("notes = %q, sources = %#v", notes, requirement.Scenarios[0].Sources)
	}
	snapshot := mustProject(t, root, ProjectRequest{})
	shown, _ := projectItem(t, snapshot, "req.rent.333333333333")
	if shown.Sources[0].Note != "inferred from the legacy admin UI" ||
		shown.Scenarios[0].Sources[0].Note != "see https://example.com/admin none:x" ||
		shown.Scenarios[1].Sources[0].Note != "" || shown.Scenarios[1].Sources[0].Source != sourceNone {
		t.Fatalf("snapshot sources = %#v", shown)
	}
	if _, err := os.Stat(filepath.Join(root, sourceLockFile)); err == nil {
		t.Fatal("no lock may be written")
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
