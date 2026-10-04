package stele

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lateSpec declares the second scenario of movingSpec in another file.
const lateSpec = `<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Late
Verification-ID: req.demo.dddddddddddd

The system SHALL be late.

#### Scenario: Value is returned late
Verification-ID: scn.demo.cccccccccccc

- **WHEN** y is stored
- **THEN** it is returned late
`

// baseSpec is a current specification.
const baseSpec = `<!-- stele: spec v1 -->
## Purpose

Base.

## Requirements

### Requirement: Base rule
Verification-ID: req.base.eeeeeeeeeeee

The system SHALL hold.

#### Scenario: Base holds
Verification-ID: scn.base.ffffffffffff

- **WHEN** held
- **THEN** it holds
`

// lateScenarioText is the block of the second scenario of movingSpec.
const lateScenarioText = "#### Scenario: Value is returned late\nVerification-ID: scn.demo.cccccccccccc\n\n" +
	"- **WHEN** x is stored\n- **THEN** it is returned late"

const movingSpec = `<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Return value
Verification-ID: req.demo.aaaaaaaaaaaa

The system SHALL return the stored value.

#### Scenario: Value is returned
Verification-ID: scn.demo.bbbbbbbbbbbb

- **WHEN** x is stored
- **THEN** it is returned

#### Scenario: Value is returned late
Verification-ID: scn.demo.cccccccccccc

- **WHEN** x is stored
- **THEN** it is returned late
`

// resolveFixture is the change "example" with a specification that says
// "x is stored" twice.
func resolveFixture(t *testing.T) (root string) {
	t.Helper()
	root, _ = annotationFixture(t)
	writeFixture(t, root, annotationSpecPath, movingSpec)
	return root
}

func textAnnotation(root string, anchor NoteAnchor) NoteCreation {
	anchor.Kind, anchor.Path = anchorText, annotationSpecPath
	return NoteCreation{Root: root, Author: "Ada", Note: "Check this", Anchor: anchor}
}

func onlyCurrent(t *testing.T, root string) NoteCurrent {
	t.Helper()
	listed := mustListAnnotations(t, root, "")
	if len(listed) != 1 {
		t.Fatalf("listed %v", annotationIDs(listed))
	}
	return listed[0].Current
}

// @verifies scn.reviewerannotations.490fa97d793c.unit
func TestTextThatMovedIsFollowedByItsContext(t *testing.T) {
	root := resolveFixture(t)
	created := mustAnnotate(t, textAnnotation(root, NoteAnchor{
		Line: 18, Quote: "x is stored", Prefix: "- **WHEN** ", Suffix: "\n- **THEN** it is returned late",
	}))
	if created.Current.Status != anchorMatches || created.Current.Line != 18 {
		t.Fatalf("before = %#v", created.Current)
	}
	path, _ := notePath(root)
	stored, _ := os.ReadFile(path)
	writeFixture(t, root, annotationSpecPath, strings.Replace(movingSpec, "## ADDED",
		"Two lines\nadded above.\n\n## ADDED", 1))
	current := onlyCurrent(t, root)
	if current.Status != anchorMoved || current.Line != 21 || current.Text != "- **WHEN** x is stored" ||
		current.Path != annotationSpecPath {
		t.Fatalf("after = %#v", current)
	}
	if again, _ := os.ReadFile(path); string(again) != string(stored) {
		t.Fatal("listing rewrote the stored annotation")
	}
}

func TestTheNearestOccurrenceWinsWithoutContext(t *testing.T) {
	root := resolveFixture(t)
	mustAnnotate(t, textAnnotation(root, NoteAnchor{Line: 17, Quote: "x is stored"}))
	if current := onlyCurrent(t, root); current.Status != anchorMoved || current.Line != 18 {
		t.Fatalf("nearest = %#v", current)
	}
	clearAll(t, root)
	mustAnnotate(t, textAnnotation(root, NoteAnchor{Line: 12, Quote: "x is stored"}))
	if current := onlyCurrent(t, root); current.Status != anchorMatches || current.Line != 12 {
		t.Fatalf("stored line = %#v", current)
	}
	clearAll(t, root)
	mustAnnotate(t, textAnnotation(root, NoteAnchor{Quote: "x is stored\n- **THEN** it is returned"}))
	if current := onlyCurrent(t, root); current.Status != anchorMatches || current.Line != 12 ||
		current.Text != "- **WHEN** x is stored\n- **THEN** it is returned" {
		t.Fatalf("no stored line, quote over two lines = %#v", current)
	}
}

func clearAll(t *testing.T, root string) {
	t.Helper()
	if _, err := ClearNotes(root, NoteSelection{IDs: annotationIDs(mustListAnnotations(t, root, ""))}); err != nil {
		t.Fatal(err)
	}
}

// @verifies scn.reviewerannotations.44cc651fc761.unit
func TestAScenarioIsTheFallbackWhenTheQuoteChanged(t *testing.T) {
	root := resolveFixture(t)
	step := NoteCreation{
		Root: root, Change: "example", Author: "Ada", Note: "Which value?",
		Anchor: NoteAnchor{
			Kind: anchorStep, ID: "scn.demo.cccccccccccc", Path: annotationSpecPath, Line: 18, Quote: "x is stored",
		},
	}
	mustAnnotate(t, step)
	requirement := step
	requirement.Anchor.Kind, requirement.Anchor.ID = anchorRequirement, "req.demo.aaaaaaaaaaaa"
	requirement.Anchor.Line = 4
	requirement.Anchor.Quote = "SHALL return the stored value"
	mustAnnotate(t, requirement)
	// The scenario moves to another file and its step is reworded; the
	// requirement's sentence is reworded too.
	writeFixture(t, root, annotationSpecPath, strings.Split(strings.ReplaceAll(movingSpec,
		"SHALL return the stored value", "SHALL answer with the value"), "#### Scenario: Value is returned late")[0])
	writeFixture(t, root, "openspec/changes/example/specs/other/spec.md",
		lateSpec)
	listed := mustListAnnotations(t, root, "example")
	if len(listed) != 2 {
		t.Fatalf("listed %v", listed)
	}
	scenario, wholeRequirement := listed[0].Current, listed[1].Current
	if scenario.Status != anchorChanged || scenario.Fallback != anchorScenario ||
		scenario.Path != "openspec/changes/example/specs/other/spec.md" || scenario.Line != 9 ||
		!strings.Contains(scenario.Text, "- **WHEN** y is stored") || strings.Contains(scenario.Text, "x is stored") {
		t.Fatalf("scenario fallback = %#v", scenario)
	}
	if wholeRequirement.Status != anchorChanged || wholeRequirement.Fallback != anchorRequirement ||
		wholeRequirement.Path != annotationSpecPath || wholeRequirement.Line != 4 ||
		!strings.Contains(wholeRequirement.Text, "SHALL answer with the value") {
		t.Fatalf("requirement fallback = %#v", wholeRequirement)
	}
}

// @verifies scn.reviewerannotations.f1a918fbffd9.unit
func TestAnAnchorWhoseFileAndIdAreGoneIsMissing(t *testing.T) {
	root := resolveFixture(t)
	writeFixture(t, root, "notes.md", "a note target\n")
	text := textAnnotation(root, NoteAnchor{Quote: "a note target"})
	text.Anchor.Path = "notes.md"
	mustAnnotate(t, text)
	scenario := textAnnotation(root, NoteAnchor{Quote: "x is stored"})
	scenario.Change, scenario.Anchor.Kind, scenario.Anchor.ID = "example", anchorScenario, "scn.demo.cccccccccccc"
	mustAnnotate(t, scenario)
	before := mustListAnnotations(t, root, "")
	if err := os.Remove(filepath.Join(root, "notes.md")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, annotationSpecPath, strings.Split(movingSpec, "#### Scenario: Value is returned late")[0])
	after := mustListAnnotations(t, root, "")
	if len(after) != 2 || after[0].Current.Status != anchorMissing || after[1].Current.Status != anchorMissing ||
		after[0].Anchor != before[0].Anchor || after[1].Anchor != before[1].Anchor {
		t.Fatalf("after = %#v", after)
	}
}

func TestAnAnchorWithoutAQuoteMatchesWhileItsTargetExists(t *testing.T) {
	root := resolveFixture(t)
	scenario := textAnnotation(root, NoteAnchor{})
	scenario.Change, scenario.Anchor.Kind, scenario.Anchor.ID = "example", anchorScenario, "scn.demo.cccccccccccc"
	mustAnnotate(t, scenario)
	line := textAnnotation(root, NoteAnchor{Line: 12})
	mustAnnotate(t, line)
	past := textAnnotation(root, NoteAnchor{Line: 400})
	mustAnnotate(t, past)
	bare := textAnnotation(root, NoteAnchor{})
	mustAnnotate(t, bare)
	listed := mustListAnnotations(t, root, "")
	if c := listed[0].Current; c.Status != anchorMatches || c.Line != 15 ||
		c.Text != lateScenarioText {
		t.Fatalf("scenario = %#v", c)
	}
	if c := listed[1].Current; c.Status != anchorMatches || c.Text != "- **WHEN** x is stored" || c.Line != 12 {
		t.Fatalf("line = %#v", c)
	}
	if c := listed[2].Current; c.Status != anchorMatches || c.Text != "" {
		t.Fatalf("past the end = %#v", c)
	}
	if c := listed[3].Current; c.Status != anchorMatches || c.Text != "" || c.Path != annotationSpecPath {
		t.Fatalf("bare = %#v", c)
	}
}

func TestAQuoteThatNoLongerOccursIsChangedWithoutABlock(t *testing.T) {
	root := resolveFixture(t)
	mustAnnotate(t, textAnnotation(root, NoteAnchor{Line: 12, Quote: "x is stored", Prefix: "ALWAYS "}))
	if c := onlyCurrent(t, root); c.Status != anchorChanged || c.Text != "" || c.Line != 12 || c.Fallback != "" ||
		c.Path != annotationSpecPath {
		t.Fatalf("context mismatch = %#v", c)
	}
	clearAll(t, root)
	mustAnnotate(t, textAnnotation(root, NoteAnchor{Quote: "x is stored", Suffix: " forever"}))
	if c := onlyCurrent(t, root); c.Status != anchorChanged {
		t.Fatalf("suffix mismatch = %#v", c)
	}
}

func TestAnAnchorThatLeavesTheProjectIsNeverRead(t *testing.T) {
	root := resolveFixture(t)
	outside := t.TempDir()
	writeFixture(t, outside, "secret.md", "secret\n")
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, "link.md")); err != nil {
		t.Skip("symbolic links are not available")
	}
	path, _ := notePath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Dir(path), filepath.Base(path),
		`{"schemaVersion":1,"annotations":[{"id":"ann-1","anchor":{"kind":"text","path":"link.md","quote":"secret"},`+
			`"note":"n","author":"Ada","createdAt":"2026-10-04T09:00:00.000Z"}]}`)
	if c := onlyCurrent(t, root); c.Status != anchorMissing || c.Text != "" {
		t.Fatalf("a link out of the project = %#v", c)
	}
}

func TestTheSpecificationParserFindsBlocksInTheCurrentSpecifications(t *testing.T) {
	root := resolveFixture(t)
	writeFixture(t, root, "openspec/specs/base/spec.md",
		baseSpec)
	creation := textAnnotation(root, NoteAnchor{})
	creation.Anchor.Kind, creation.Anchor.ID = anchorScenario, "scn.base.ffffffffffff"
	creation.Anchor.Path = "openspec/specs/base/spec.md"
	created := mustAnnotate(t, creation)
	if created.Current.Status != anchorMatches || created.Current.Line != 13 ||
		created.Current.Path != "openspec/specs/base/spec.md" {
		t.Fatalf("created = %#v", created.Current)
	}
	// A change that also declares the ID is preferred when the annotation names it.
	writeFixture(t, root, "openspec/changes/example/specs/base/spec.md", strings.ReplaceAll(movingSpec,
		"req.demo.aaaaaaaaaaaa", "req.base.eeeeeeeeeeee"))
	listed := mustListAnnotations(t, root, "")
	if len(listed) != 1 || listed[0].Current.Path != "openspec/specs/base/spec.md" {
		t.Fatalf("listed = %#v", listed)
	}
	creation.Change = "example"
	creation.Anchor.ID = "req.base.eeeeeeeeeeee"
	creation.Anchor.Kind = anchorRequirement
	if got := mustAnnotate(t, creation).Current.Path; got != "openspec/changes/example/specs/base/spec.md" {
		t.Fatalf("the change's own block = %s", got)
	}
}
