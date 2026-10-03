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
	requirementMeta := []string{"<!-- relies-on: req.holds.111111111111 (Hold books) -->", "Targets: web"}
	scenarioMeta := []string{}
	if withReferences {
		requirementMeta = append(requirementMeta, "<!-- source: notion BOOK-001 -->",
			"<!-- source: refactor hold_days (schema/shop/hold-config.ts) -->",
			"<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L42 -->")
		scenarioMeta = append(scenarioMeta, "<!-- source: none -->")
	}
	content := strings.Replace(sourceSpecV2(requirementMeta, scenarioMeta), "<!-- stele: spec v2 -->",
		"<!-- stele: spec v2; targets: web -->", 1)
	if version1 {
		content = visibleSpec(content)
	}
	writeFixture(t, root, "openspec/changes/"+change+"/specs/holds/spec.md", content)
}

// @verifies scn.specsources.e4e5b278cff1.unit
func TestReadReferencesInBothSpecificationFormats(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/specs/holds/spec.md", "<!-- stele: spec v2; targets: web -->\n"+
		"### Requirement: Hold books\n<!-- id: req.holds.111111111111 -->\nThe system SHALL hold books.\n\n"+
		"#### Scenario: Hold weekly\n<!-- id: scn.holds.222222222222 -->\n- **WHEN** a book is reserved\n"+
		"- **THEN** the book is held\n")
	referencedChange(t, root, "hidden", false, true)
	referencedChange(t, root, "visible", true, true)
	referencedChange(t, root, "plain", false, false)
	targets := map[string]string{"web": "web/**"}
	hidden := parseTargetedScope(t, root, changeScope("hidden"), targets)
	visible := parseTargetedScope(t, root, changeScope("visible"), targets)
	plain := parseTargetedScope(t, root, changeScope("plain"), targets)
	requirement := hidden.Requirements[0]
	path := "openspec/changes/hidden/specs/holds/spec.md"
	want := []SourceRef{
		{Source: "notion", Reference: "BOOK-001", At: Source{Path: path, Line: 8}},
		{
			Source: "refactor", Reference: "hold_days (schema/shop/hold-config.ts)",
			At: Source{Path: path, Line: 9},
		},
		{
			Source: "legacy", Reference: "reserve rule", Resolve: "legacy:app/models/hold.rb#L10-L42",
			Locator: "app/models/hold.rb#L10-L42", At: Source{Path: path, Line: 10},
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
	entry := EvidenceEntry{ID: "scn.holds.444444444444.unit", Level: "unit", Rationale: "pure"}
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
	writeFixture(t, root, "openspec/specs/holds/spec.md", "<!-- stele: spec v2 -->\n# holds Specification\n\n"+
		"## Purpose\n\nHold books for the customers who reserved them.\n\n## Requirements\n\n"+
		"### Requirement: Hold books\n<!-- id: req.holds.111111111111 -->\nThe system SHALL hold books.\n\n"+
		"#### Scenario: Hold weekly\n<!-- id: scn.holds.222222222222 -->\n- **WHEN** a book is reserved\n"+
		"- **THEN** the book is held\n")
	directory := "openspec/changes/hold/"
	writeFixture(t, root, directory+"proposal.md", sourceProposal("- Source: linear ENG-412"))
	writeFixture(t, root, directory+"tasks.md", "## 1. Work\n\n- [ ] 1.1 Reserve books\n")
	writeFixture(t, root, directory+"specs/holds/spec.md", sourceSpecV2(
		[]string{"<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L42 -->"},
		[]string{
			"<!-- source: refactor hold_days (schema/shop/hold-config.ts) -->",
			`<!-- source: notion glossary "Reward type" -->`, "<!-- source: none -->",
		}))
	openSpec(t, root, "validate", "hold", "--strict")
	openSpec(t, root, "archive", "hold", "--yes")
	archived := readTestFile(t, root, "openspec/specs/holds/spec.md")
	for _, kept := range []string{
		"### Requirement: Reserve books\n<!-- id: req.holds.333333333333 -->\n" +
			"<!-- source: legacy reserve rule legacy:app/models/hold.rb#L10-L42 -->\n",
		"<!-- id: scn.holds.444444444444 -->\n" +
			"<!-- source: refactor hold_days (schema/shop/hold-config.ts) -->\n" +
			"<!-- source: notion glossary \"Reward type\" -->\n<!-- source: none -->\n",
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
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", sourceSpecV2(nil, []string{
		"<!-- source: notion -->", "<!-- source: BOOK-001, BOOK-002 -->",
		"<!-- source: notion BOOK-001 https:// -->", "<!-- source: legacy reserve rule legacy: -->",
		"<!-- source: notion BOOK-001 -->", "<!-- source: notion BOOK-001 -->",
	}))
	result := verifySourceScope(t, root, changeScope("hold"))
	malformed := "SOURCE_REF_MALFORMED error"
	want := map[int]string{10: malformed, 11: malformed, 12: malformed, 13: malformed, 15: malformed}
	if got := sourceFindings(result.Diagnostics); !reflect.DeepEqual(got, want) {
		t.Fatalf("reference findings by line = %v", got)
	}
	if result.Passed {
		t.Fatal("verification must fail on malformed references")
	}
	scenario := result.parsed.Requirements[0].Scenarios[0]
	if len(scenario.Sources) != 1 || scenario.Sources[0].Reference != "BOOK-001" {
		t.Fatalf("well-formed references = %#v", scenario.Sources)
	}
}

// @verifies scn.specsources.319acd1ab6a6.unit
func TestRecognizeTheResolvePart(t *testing.T) {
	for value, want := range map[string]SourceRef{
		"notion BOOK-001 https://www.notion.so/acme/BOOK-001-3f2a9c": {
			Source: "notion", Reference: "BOOK-001", Resolve: "https://www.notion.so/acme/BOOK-001-3f2a9c",
			Link: "https://www.notion.so/acme/BOOK-001-3f2a9c",
		},
		"notion BOOK-002 notion:3f2a9c": {
			Source: "notion", Reference: "BOOK-002", Resolve: "notion:3f2a9c", Locator: "3f2a9c",
		},
		"notion https://www.notion.so/acme/BOOK-003": {
			Source: "notion", Reference: "https://www.notion.so/acme/BOOK-003",
		},
		"notion meeting note:pricing":   {Source: "notion", Reference: "meeting note:pricing"},
		"linear ENG-412 notion:3f2a9c":  {Source: "linear", Reference: "ENG-412 notion:3f2a9c"},
		`notion glossary "Reward type"`: {Source: "notion", Reference: `glossary "Reward type"`},
		"refactor hold_days (schema/shop/hold-config.ts)": {
			Source: "refactor", Reference: "hold_days (schema/shop/hold-config.ts)",
		},
		"notion  two\tspaces   apart": {Source: "notion", Reference: "two spaces apart"},
	} {
		parsed := parseSourceValue(value)
		if parsed.problem != "" || parsed.deprecated != "" || !reflect.DeepEqual(parsed.reference, want) {
			t.Errorf("parseSourceValue(%q) = %#v", value, parsed)
		}
	}
	for value, problem := range map[string]string{
		"":                            "it names no source",
		"Notion BOOK-001":             "is not a source name",
		"notion":                      "has no reference",
		"notion BOOK-001 https://":    "is not an absolute URL with a host",
		"notion BOOK-001 http://[":    "is not an absolute URL with a host",
		"legacy reserve rule legacy:": "the locator after legacy: is empty",
	} {
		if parsed := parseSourceValue(value); !strings.Contains(parsed.problem, problem) || problem == "" {
			t.Errorf("parseSourceValue(%q) problem = %q, want %q", value, parsed.problem, problem)
		}
	}
}

// @verifies scn.specsources.7c17d02a1baf.unit
func TestSourceLinesInProseAreWarnings(t *testing.T) {
	root := fixtureRoot(t)
	content := strings.Replace(visibleSpec(sourceSpecV2(nil, nil)), "The system SHALL reserve books for customers.",
		"The system SHALL reserve books for customers.\nSource: BOOK-001, BOOK-002, glossary \"Reward type\"\n"+
			"Source: notion BOOK-003", 1)
	content = strings.Replace(content, "- **THEN** both are held", "- **THEN** both are held\n"+
		"<!-- source: none inferred -->", 1)
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", content)
	result := verifySourceScope(t, root, changeScope("hold"))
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
		7:  "`Source: <source> BOOK-001, BOOK-002, glossary \"Reward type\"`",
		8:  "`Source: notion BOOK-003`",
		14: "`<!-- source: none inferred -->`",
	} {
		if !strings.Contains(messages[line], rewritten) {
			t.Errorf("line %d message = %q, want %s", line, messages[line], rewritten)
		}
	}
	requirement := result.parsed.Requirements[0]
	if !strings.Contains(requirement.Text, "Source: notion BOOK-003") || len(requirement.Sources) != 0 {
		t.Fatalf("misplaced lines must stay text: %q, %#v", requirement.Text, requirement.Sources)
	}
}

// @verifies scn.specsources.6583cb157502.unit
func TestDeprecatedRelationsAreWarnings(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md", visibleSpec(sourceSpecV2(nil, []string{
		"<!-- source: legacy app/models/hold.rb#L10-L42 contradicts -->",
		"<!-- source: notion BOOK-001 https://www.notion.so/acme/BOOK-001 dropped -->",
		"<!-- source: none assumption -->", "<!-- source: notion contradicts -->",
	})))
	result := verifySourceScope(t, root, changeScope("hold"))
	deprecated := "SOURCE_REF_DEPRECATED warning"
	if got := sourceFindings(result.Diagnostics); !reflect.DeepEqual(got,
		map[int]string{10: deprecated, 11: deprecated, 12: deprecated}) || !result.Passed {
		t.Fatalf("findings = %v, passed = %v", got, result.Passed)
	}
	want := []SourceRef{
		{Source: "legacy", Reference: "app/models/hold.rb#L10-L42"},
		{
			Source: "notion", Reference: "BOOK-001", Resolve: "https://www.notion.so/acme/BOOK-001",
			Link: "https://www.notion.so/acme/BOOK-001",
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
		"`Source: legacy app/models/hold.rb#L10-L42`",
		"`Source: notion BOOK-001 https://www.notion.so/acme/BOOK-001`",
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
	writeFixture(t, root, "openspec/specs/holds/spec.md", strings.Replace(sourceSpecV2(
		[]string{"<!-- source: none inferred from the legacy admin UI -->"},
		[]string{"<!-- source: none see https://example.com/admin none:x -->"}),
		"## ADDED Requirements", "## Requirements", 1)+"\n#### Scenario: Reserve three books\n"+
		"<!-- id: scn.holds.555555555555 -->\n<!-- source: none -->\n- **WHEN** three books are reserved\n"+
		"- **THEN** all three are held\n")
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
	shown, _ := projectItem(t, snapshot, "req.holds.333333333333")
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
	writeFixture(t, root, "openspec/changes/hold/specs/holds/spec.md",
		sourceSpecV2([]string{"Source: legacy app.rb"}, nil))
	parsed, err := parseScopeSpecs(root, changeScope("hold"))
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
