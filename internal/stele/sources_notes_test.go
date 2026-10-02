package stele

import (
	"reflect"
	"strings"
	"testing"
)

// notedSpec is a current specification whose requirement holds the
// references of the note scenarios, or none.
func notedSpec(version1, withReferences bool) string {
	meta := []string{}
	if withReferences {
		meta = []string{
			"<!-- source: notion ADM-CHG-01 — Create/edit/deactivate charge types without code. -->",
			"<!-- source: notion ADM-CHG-02 https://www.notion.so/acme/ADM-CHG-02 — VAT treatment — " +
				"confirm with the accountant -->",
			"<!-- source: legacy rent split legacy:app/models/rent.rb#L10-L42 — Rent is split by weight. -->",
			"<!-- source: refactor `charge_type` (`schema/billing/charge-config.ts`) -->",
		}
	}
	content := strings.Replace(sourceSpecV2(meta, nil), "## ADDED Requirements", "## Requirements", 1)
	if version1 {
		content = strings.Replace(visibleSpec(content), "rent.rb#L10-L42 — Rent", "rent.rb#L10-L42 -- Rent", 1)
	}
	return content
}

// @verifies scn.specsources.f95f601f1115.unit
func TestReadNotesInBothSpecificationFormats(t *testing.T) {
	plainRoot := fixtureRoot(t)
	writeFixture(t, plainRoot, "openspec/specs/rent/spec.md", notedSpec(false, false))
	plain := verifySourceScope(t, plainRoot, verificationScope{currentSpecs: true})
	want := []SourceRef{
		{Source: "notion", Reference: "ADM-CHG-01", Note: "Create/edit/deactivate charge types without code."},
		{
			Source: "notion", Reference: "ADM-CHG-02", Resolve: "https://www.notion.so/acme/ADM-CHG-02",
			Link: "https://www.notion.so/acme/ADM-CHG-02", Note: "VAT treatment — confirm with the accountant",
		},
		{
			Source: "legacy", Reference: "rent split", Resolve: "legacy:app/models/rent.rb#L10-L42",
			Locator: "app/models/rent.rb#L10-L42", Note: "Rent is split by weight.",
		},
		{Source: "refactor", Reference: "`charge_type` (`schema/billing/charge-config.ts`)"},
	}
	var findings []string
	for _, version1 := range []bool{false, true} {
		root := fixtureRoot(t)
		content := notedSpec(version1, true)
		if version1 != strings.Contains(content, " -- Rent") {
			t.Fatalf("version 1 must use the ASCII separator:\n%s", content)
		}
		writeFixture(t, root, "openspec/specs/rent/spec.md", content)
		result := verifySourceScope(t, root, verificationScope{currentSpecs: true})
		requirement := result.parsed.Requirements[0]
		sources := append([]SourceRef{}, requirement.Sources...)
		for index := range sources {
			sources[index].At = Source{}
		}
		if !reflect.DeepEqual(sources, want) {
			t.Fatalf("version 1 = %v: sources = %#v", version1, sources)
		}
		if got := codes(result.Diagnostics, "SOURCE_REF_MALFORMED"); len(got) != 0 {
			t.Fatalf("malformed findings = %v", got)
		}
		current := strings.Join(codes(result.Diagnostics, ""), " ")
		if findings != nil && current != findings[0] {
			t.Fatalf("findings differ between formats: %q and %q", findings[0], current)
		}
		findings = []string{current}
		plainRequirement := plain.parsed.Requirements[0]
		entry := EvidenceEntry{ID: "scn.rent.444444444444.unit", Level: "unit", Rationale: "pure"}
		if requirement.Text != plainRequirement.Text ||
			evidenceDigest(requirement.Scenarios[0], entry) != evidenceDigest(plainRequirement.Scenarios[0], entry) {
			t.Fatal("a note changed the text or an approval digest")
		}
		shown, _ := projectItem(t, mustProject(t, root, ProjectRequest{}), "req.rent.333333333333")
		for index, reference := range shown.Sources {
			if reference.Note != want[index].Note || reference.Reference != want[index].Reference {
				t.Fatalf("snapshot reference %d = %#v", index, reference)
			}
		}
	}
}

// @verifies scn.specsources.a2a22fbee1d3.unit
func TestOtherDashesAndCodeSpansStayInTheReference(t *testing.T) {
	for value, want := range map[string]SourceRef{
		"notion ADM-CHG-03 – an en dash": {Source: "notion", Reference: "ADM-CHG-03 – an en dash"},
		"notion ADM-CHG-04 —joined":      {Source: "notion", Reference: "ADM-CHG-04 —joined"},
		"notion ADM-CHG-05 - a hyphen":   {Source: "notion", Reference: "ADM-CHG-05 - a hyphen"},
		"refactor `a -- b` helper":       {Source: "refactor", Reference: "`a -- b` helper"},
		"refactor `x — y` — the helper's rule": {
			Source: "refactor", Reference: "`x — y`", Note: "the helper's rule",
		},
	} {
		parsed := parseSourceValue(value)
		if parsed.problem != "" || !reflect.DeepEqual(parsed.reference, want) {
			t.Errorf("parseSourceValue(%q) = %#v", value, parsed)
		}
	}
	root := fixtureRoot(t)
	content := visibleSpec(sourceSpecV2(nil, []string{
		"<!-- source: notion ADM-CHG-03 – an en dash -->", "<!-- source: notion ADM-CHG-04 —joined -->",
		"<!-- source: notion ADM-CHG-05 - a hyphen -->", "<!-- source: refactor CODE helper -->",
		"<!-- source: refactor `x — y` — the helper's rule -->",
	}))
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md",
		strings.Replace(content, "refactor CODE helper", "refactor `a -- b` helper", 1))
	result := verifySourceScope(t, root, changeScope("split"))
	if got := sourceFindings(result.Diagnostics); len(got) != 0 {
		t.Fatalf("findings = %v", got)
	}
	sources := result.parsed.Requirements[0].Scenarios[0].Sources
	if len(sources) != 5 || sources[3].Reference != "`a -- b` helper" || sources[4].Note != "the helper's rule" {
		t.Fatalf("sources = %#v", sources)
	}
}

// @verifies scn.specsources.81c0f752724b.unit
func TestAnAssumptionTakesItsReasonAfterASeparator(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec"}`+"\n")
	writeFixture(t, root, "openspec/specs/rent/spec.md", strings.Replace(sourceSpecV2(
		[]string{"<!-- source: none — inferred from the legacy admin UI -->"},
		[]string{"<!-- source: none inferred — from the admin UI -->"}),
		"## ADDED Requirements", "## Requirements", 1)+"\n#### Scenario: Split between three\n"+
		"<!-- id: scn.rent.555555555555 -->\nSource: none -- see https://example.com/admin none:x\n"+
		"- **WHEN** three tenants share a home\n- **THEN** each pays a third\n")
	content := readTestFile(t, root, "openspec/specs/rent/spec.md")
	writeFixture(t, root, "openspec/specs/rent/spec.md", visibleSpec(content))
	result := verifySourceScope(t, root, verificationScope{currentSpecs: true})
	if got := sourceFindings(result.Diagnostics); len(got) != 0 || !result.Passed {
		t.Fatalf("findings = %v, passed = %v", got, result.Passed)
	}
	requirement := result.parsed.Requirements[0]
	got := []SourceRef{requirement.Sources[0], requirement.Scenarios[0].Sources[0], requirement.Scenarios[1].Sources[0]}
	wantNotes := []string{
		"inferred from the legacy admin UI", "inferred — from the admin UI",
		"see https://example.com/admin none:x",
	}
	for index, reference := range got {
		if !reference.none() || reference.Note != wantNotes[index] || reference.Resolve != "" {
			t.Fatalf("reference %d = %#v", index, reference)
		}
	}
	shown, _ := projectItem(t, mustProject(t, root, ProjectRequest{}), "req.rent.333333333333")
	if shown.Sources[0].Note != wantNotes[0] || shown.Scenarios[0].Sources[0].Note != wantNotes[1] ||
		shown.Scenarios[1].Sources[0].Note != wantNotes[2] {
		t.Fatalf("snapshot sources = %#v", shown)
	}
}

// @verifies scn.specsources.8b0c1c93ce65.unit
func TestEmptyNotesAndRepeatedReferencesAreMalformed(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil, []string{
		"<!-- source: notion ADM-CHG-01 — -->", "<!-- source: notion — Create charge types -->",
		"<!-- source: none — -->", "<!-- source: notion ADM-CHG-02 — first note -->",
		"<!-- source: notion ADM-CHG-02 — second note -->",
	}))
	result := verifySourceScope(t, root, changeScope("split"))
	malformed := "SOURCE_REF_MALFORMED error"
	want := map[int]string{10: malformed, 11: malformed, 12: malformed, 14: malformed}
	if got := sourceFindings(result.Diagnostics); !reflect.DeepEqual(got, want) || result.Passed {
		t.Fatalf("findings = %v, passed = %v", got, result.Passed)
	}
	for value, problem := range map[string]string{
		"notion ADM-CHG-01 --":         "the note after -- is empty",
		"none --":                      "the note after -- is empty",
		"notion — Create charge types": "has no reference after the source name notion",
	} {
		if parsed := parseSourceValue(value); !strings.Contains(parsed.problem, problem) {
			t.Errorf("parseSourceValue(%q) problem = %q, want %q", value, parsed.problem, problem)
		}
	}
	parsed := parseSourceValue("legacy app/models/rent.rb#L10-L42 contradicts -- Rent by weight.")
	if parsed.deprecated != "legacy app/models/rent.rb#L10-L42 -- Rent by weight." ||
		parsed.reference.Note != "Rent by weight." {
		t.Fatalf("deprecated relation before a note = %#v", parsed)
	}
}

// notedProposal is a proposal whose Sources section holds two references
// with notes, in both forms.
func notedProposal() string {
	return sourceProposal("- Source: linear ENG-412 — Asked for charge types per organisation.",
		"<!-- source: notion ADM-CHG-01 https://www.notion.so/acme/ADM-CHG-01 — Create charge types without code. -->")
}

// @verifies scn.specsources.e1a99bf7daa8.unit
func TestAChangesSourcesCarryTheirNotes(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/split/proposal.md", notedProposal())
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil, nil))
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "split"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []ReviewSourceRef{
		{Source: "linear", Reference: "ENG-412", Note: "Asked for charge types per organisation."},
		{
			Source: "notion", Reference: "ADM-CHG-01", Note: "Create charge types without code.",
			Resolve: "https://www.notion.so/acme/ADM-CHG-01", URL: "https://www.notion.so/acme/ADM-CHG-01",
		},
	}
	if !reflect.DeepEqual(snapshot.ChangeSources, want) {
		t.Fatalf("change sources = %#v", snapshot.ChangeSources)
	}
	parsed, err := parseScopeSpecs(root, changeScope("split"))
	if err != nil {
		t.Fatal(err)
	}
	if found := codes(parsed.Diagnostics, "SOURCE_"); len(found) != 0 {
		t.Fatalf("source findings = %v", found)
	}
}

// @verifies scn.specsources.e1a99bf7daa8.integration
func TestOpenSpecValidatesAProposalWithNotes(t *testing.T) {
	root := openSpecOnlyProject(t)
	directory := "openspec/changes/split/"
	writeFixture(t, root, directory+"proposal.md", notedProposal())
	writeFixture(t, root, directory+"tasks.md", "## 1. Work\n\n- [ ] 1.1 Split rent\n")
	writeFixture(t, root, directory+"specs/rent/spec.md", "## Purpose\n\nSplit the rent of shared homes fairly "+
		"between the tenants.\n\n"+strings.TrimPrefix(sourceSpecV2(nil, nil), "<!-- stele: spec v2 -->\n"))
	openSpec(t, root, "validate", "split", "--strict")
}

// @verifies scn.specsources.d4fb484b0556.unit
func TestMigrateWritesTheNoteSeparatorAsAnEmDash(t *testing.T) {
	root := fixtureRoot(t)
	path := "openspec/changes/split/specs/rent/spec.md"
	original := strings.ReplaceAll(visibleSpec(sourceSpecV2(
		[]string{"<!-- source: legacy rent split PLACEHOLDER -->"}, nil)), "PLACEHOLDER", "-- Rent is split by weight.")
	original = strings.ReplaceAll(original, "\n", "\r\n")
	writeFixture(t, root, path, original)
	if code, stdout, stderr := runIdentities(t, "--root", root, "--migrate"); code != 0 {
		t.Fatalf("migrate = %d, %q, %q", code, stdout, stderr)
	}
	want := strings.NewReplacer(
		"<!-- stele: spec v1 -->", "<!-- stele: spec v2 -->",
		"Verification-ID: req.rent.333333333333", "<!-- id: req.rent.333333333333 -->",
		"Verification-ID: scn.rent.444444444444", "<!-- id: scn.rent.444444444444 -->",
		"Source: legacy rent split -- Rent is split by weight.",
		"<!-- source: legacy rent split — Rent is split by weight. -->",
	).Replace(original)
	if migrated := readTestFile(t, root, path); migrated != want {
		t.Fatalf("migrated:\n%q\nwant:\n%q", migrated, want)
	}
	parsed, err := parseScopeSpecs(root, changeScope("split"))
	if err != nil {
		t.Fatal(err)
	}
	if sources := parsed.Requirements[0].Sources; len(sources) != 1 || sources[0].Reference != "rent split" ||
		sources[0].Note != "Rent is split by weight." {
		t.Fatalf("sources after migration = %#v", sources)
	}
	for value, want := range map[string]string{
		"refactor `a -- b` helper": "refactor `a -- b` helper",
		"none -- inferred":         "none — inferred",
		"none inferred -- later":   "none inferred -- later",
		"notion  X\t--  note":      "notion  X\t—  note",
		"notion X — note":          "notion X — note",
	} {
		if got := commentNoteSeparator(value); got != want {
			t.Errorf("commentNoteSeparator(%q) = %q, want %q", value, got, want)
		}
	}
}
