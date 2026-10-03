package stele

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	visibleIDLine   = regexp.MustCompile(`(?m)^Verification-ID: (\S+)$`)
	visibleLinkLine = regexp.MustCompile(`(?m)^Relies on: (.+)$`)
)

// hideMetadata writes a version 1 specification in version 2 the way a person
// would, independently of the migration: every Verification-ID and link line
// becomes its comment on the same line, and the annotation declares v2.
func hideMetadata(content string) string {
	content = strings.Replace(content, "<!-- stele: spec v1", "<!-- stele: spec v2", 1)
	content = visibleIDLine.ReplaceAllString(content, "<!-- id: $1 -->")
	return visibleLinkLine.ReplaceAllString(content, "<!-- relies-on: $1 -->")
}

// formFixture writes the linked current specifications and the targeted
// change, in version 1 or, hidden, in version 2.
func formFixture(t *testing.T, hidden bool) string {
	t.Helper()
	root := linkedFixture(t)
	writeFixture(t, root, "stele.config.json", targetsConfig)
	writeFixture(t, root, "openspec/changes/example/specs/share/spec.md", shareSpec)
	writeFixture(t, root, "openspec/changes/example/specs/domain/holds/spec.md", deltaLinkSpec("ADDED",
		linkRequirement("Remind the customer", "req.domainholds.ffffffffffff", "remind the customer",
			"Relies on: "+reservationID+" ("+reservationTitle+")")))
	if !hidden {
		return root
	}
	err := filepath.WalkDir(filepath.Join(root, "openspec"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		if err == nil {
			err = os.WriteFile(path, []byte(hideMetadata(string(content))), 0o644)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// withoutVersions removes the format version values a JSON document names.
func withoutVersions(document string) string {
	return strings.NewReplacer(`"v1"`, `"v?"`, `"v2"`, `"v?"`).Replace(document)
}

// @verifies scn.specannotation.b5089df30606.unit
func TestHiddenMetadataReadsLikeVisibleMetadata(t *testing.T) {
	visible, hidden := formFixture(t, false), formFixture(t, true)
	if !strings.Contains(readTestFile(t, hidden, storefrontSpec), "<!-- relies-on: "+reservationID) ||
		!strings.Contains(readTestFile(t, hidden, "openspec/changes/example/specs/share/spec.md"), "Targets: ios") {
		t.Fatal("the version 2 fixture was not written as expected")
	}
	outputs := func(root string) []string {
		result := make([]string, 0)
		for _, arguments := range [][]string{
			{"index", "--all"},
			{"verify", "--change", "example", "--stage", "proposal", "--json"},
			{"verify", "--specs", "--json"},
		} {
			code, stdout, stderr := runCommand(t, append(arguments, "--root", root)...)
			if stderr != "" && code == 2 {
				t.Fatalf("%v = %d, %q", arguments, code, stderr)
			}
			result = append(result, withoutVersions(strings.ReplaceAll(stdout, root, "<root>")))
		}
		return result
	}
	before, after := outputs(visible), outputs(hidden)
	for index := range before {
		if before[index] != after[index] {
			t.Fatalf("output %d differs between the versions:\n%s\n---\n%s", index, before[index], after[index])
		}
	}
	if !strings.Contains(before[0], `"reliesOn"`) || !strings.Contains(before[0], `"declaredTargets"`) {
		t.Fatalf("the index lacks links or targets:\n%s", before[0])
	}
	for _, file := range []string{storefrontSpec, "openspec/changes/example/specs/share/spec.md"} {
		visibleSpecs, _ := parseSpecFiles(diskFiles{}, visible, []string{filepath.Join(visible, file)}, "")
		hiddenSpecs, _ := parseSpecFiles(diskFiles{}, hidden, []string{filepath.Join(hidden, file)}, "")
		for index, requirement := range visibleSpecs.Requirements {
			other := hiddenSpecs.Requirements[index]
			if requirement.Text != other.Text || requirement.Source != other.Source ||
				len(requirement.ReliesOn) != len(other.ReliesOn) {
				t.Fatalf("%s reads differently: %#v\n%#v", file, requirement, other)
			}
			for scenario := range requirement.Scenarios {
				if evidenceDigest(requirement.Scenarios[scenario], EvidenceEntry{ID: "x", Level: "unit"}) !=
					evidenceDigest(other.Scenarios[scenario], EvidenceEntry{ID: "x", Level: "unit"}) {
					t.Fatalf("the approval digest of %s differs", requirement.Scenarios[scenario].ID)
				}
			}
		}
	}
}

// @verifies scn.specannotation.79f9cdfa9110.unit
func TestMetadataOfTheOtherFormIsReported(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/new/spec.md", `<!-- stele: spec v2 -->
## ADDED Requirements

### Requirement: Keep
<!-- id: req.new.aaaaaaaaaaaa -->
The system SHALL keep.

#### Scenario: Kept
Verification-ID: scn.new.bbbbbbbbbbbb
- **WHEN** it runs
- **THEN** it keeps
`)
	writeFixture(t, root, "openspec/changes/example/specs/old/spec.md", `<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Hold
<!-- id: req.old.cccccccccccc -->
The system SHALL hold.

#### Scenario: Held
Verification-ID: scn.old.dddddddddddd
- **WHEN** it runs
- **THEN** it holds
`)
	parsed, err := ParseSpecs(root, "example")
	if err != nil {
		t.Fatal(err)
	}
	found := make([]string, 0)
	for _, item := range parsed.Diagnostics {
		switch {
		case item.Code == "SPEC_METADATA_FORM":
			if item.Severity != "error" || !strings.Contains(item.Message, "stele ids --migrate") {
				t.Fatalf("form diagnostic = %#v", item)
			}
			found = append(found, item.Source.Path+":"+itoa(item.Source.Line))
		case strings.HasPrefix(item.Code, "ID_"):
			t.Fatalf("a line of the other form lost its ID: %#v", item)
		}
	}
	want := []string{"openspec/changes/example/specs/new/spec.md:9", "openspec/changes/example/specs/old/spec.md:5"}
	slices.Sort(found)
	if !slices.Equal(found, want) {
		t.Fatalf("form diagnostics at %q, want %q", found, want)
	}
	for _, requirement := range parsed.Requirements {
		if requirement.ID == "" || requirement.Scenarios[0].ID == "" || strings.Contains(requirement.Text, "<!--") {
			t.Fatalf("requirement read wrongly: %#v", requirement)
		}
	}
	if _, _, verdict := diagnosticSummary(parsed.Diagnostics); verdict != "fail" {
		t.Fatal("a line of the other form did not fail verification")
	}
	// An unannotated file takes the form of its first metadata line.
	writeFixture(t, root, "openspec/changes/example/specs/old/spec.md", `## ADDED Requirements
### Requirement: Hold
<!-- id: req.old.cccccccccccc -->
The system SHALL hold.
#### Scenario: Held
Verification-ID: scn.old.dddddddddddd
- **THEN** it holds
`)
	parsed, _ = ParseSpecs(root, "example")
	if !slices.ContainsFunc(parsed.Diagnostics, func(item Diagnostic) bool {
		return item.Code == "SPEC_METADATA_FORM" && item.Source.Path == "openspec/changes/example/specs/old/spec.md" &&
			item.Source.Line == 6 && strings.Contains(item.Message, "a visible `Verification-ID:` line")
	}) {
		t.Fatalf("an unannotated file of mixed forms = %#v", parsed.Diagnostics)
	}
}

// @verifies scn.specannotation.891dc5981a64.unit
func TestMalformedMetadataCommentsAreReportedLikeLines(t *testing.T) {
	codes := func(root string) []string {
		parsed, err := ParseSpecs(root, "example")
		if err != nil {
			t.Fatal(err)
		}
		found := make([]string, 0)
		for _, item := range parsed.Diagnostics {
			if item.Source != nil && !strings.HasPrefix(item.Code, "SPEC_ANNOTATION") {
				found = append(found, item.Code+":"+itoa(item.Source.Line))
			}
		}
		for _, requirement := range parsed.Requirements {
			if requirement.Title == "Note" && !strings.Contains(requirement.Text, "<!-- note: keep this short -->") {
				t.Fatalf("the note comment is not requirement text: %q", requirement.Text)
			}
		}
		slices.Sort(found)
		return found
	}
	v1 := `<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Wrong kind
Verification-ID: scn.cart.3c4d5e6f7a8b
Relies on: scn.cart.3c4d5e6f7a8b
The cart SHALL be wrong.

#### Scenario: Linked scenario
Verification-ID: scn.cart.4d5e6f7a8b9c
Relies on: req.cart.2b3c4d5e6f7a
- **THEN** it is misplaced

### Requirement: Note
Verification-ID: req.cart.5e6f7a8b9c0d
<!-- note: keep this short -->
The cart SHALL keep notes.

#### Scenario: Noted
Verification-ID: scn.cart.6f7a8b9c0d1e
- **THEN** it is noted
`
	visible := fixtureRoot(t)
	writeFixture(t, visible, exampleSpecPath, v1)
	hidden := fixtureRoot(t)
	writeFixture(t, hidden, exampleSpecPath, hideMetadata(v1))
	want := []string{"ID_FORMAT:5", "SPEC_LINK_MALFORMED:6", "SPEC_LINK_MISPLACED:11"}
	if got := codes(visible); !slices.Equal(got, want) {
		t.Fatalf("version 1 codes = %q, want %q", got, want)
	}
	if got := codes(hidden); !slices.Equal(got, want) {
		t.Fatalf("version 2 codes = %q, want %q", got, want)
	}
}

func TestMetadataLineGrammar(t *testing.T) {
	for text, want := range map[string]metadataLine{
		"<!-- id: req.a.aaaaaaaaaaaa -->":               {metadataID, "req.a.aaaaaaaaaaaa", metadataHidden},
		" \t<!--id:req.a.aaaaaaaaaaaa-->\t":             {metadataID, "req.a.aaaaaaaaaaaa", metadataHidden},
		"<!-- relies-on: req.a.aaaaaaaaaaaa (T) -->":    {metadataLink, "req.a.aaaaaaaaaaaa (T)", metadataHidden},
		"Verification-ID: req.a.aaaaaaaaaaaa":           {metadataID, "req.a.aaaaaaaaaaaa", metadataVisible},
		"Relies on: req.a.aaaaaaaaaaaa":                 {metadataLink, " req.a.aaaaaaaaaaaa", metadataVisible},
		"<!-- relies-on: req.a.aaaaaaaaaaaa (a--b) -->": {},
		"<!-- id: -->":                         {},
		"<!-- id: two words -->":               {},
		"<!-- ID: req.a.aaaaaaaaaaaa -->":      {},
		"<!-- owner: me -->":                   {},
		"text <!-- id: req.a.aaaaaaaaaaaa -->": {},
	} {
		got, found := readMetadataLine(text)
		if found != (want.key != "") || got != want {
			t.Fatalf("readMetadataLine(%q) = %#v, %v", text, got, found)
		}
	}
	if _, convertible := metadataText(metadataLine{key: metadataLink, value: "req.a.aaaaaaaaaaaa (a--b)"},
		metadataHidden); convertible {
		t.Fatal("a value with -- was written as a comment")
	}
	if text, _ := metadataText(metadataLine{key: metadataLink, value: "req.a.aaaaaaaaaaaa"}, metadataVisible); text !=
		"Relies on: req.a.aaaaaaaaaaaa" {
		t.Fatalf("visible link = %q", text)
	}
	if versionForm("v3") != "" || formVersion(metadataVisible) != "v1" || formVersion(metadataHidden) != "v2" {
		t.Fatal("version and form do not correspond")
	}
	if firstMetadataForm("# nothing\n") != "" {
		t.Fatal("a file without metadata has a form")
	}
	// Converting back to the visible form keeps line endings.
	converted, changed, left := convertMetadataForm("### Requirement: A\r\n<!-- id: req.a.aaaaaaaaaaaa -->\r\n",
		metadataVisible)
	if converted != "### Requirement: A\r\nVerification-ID: req.a.aaaaaaaaaaaa\r\n" || !changed || len(left) != 0 {
		t.Fatalf("conversion = %q, %v, %v", converted, changed, left)
	}
}
