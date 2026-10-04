package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// A test that forgets annotationStore must fail instead of writing into the
// real user state directory.
func init() {
	noteDirectory = func() (string, error) { return "", errors.New("a test must call annotationStore") }
}

const annotationSpecPath = "openspec/changes/example/specs/demo/spec.md"

// annotationStore points the annotation store at a temporary directory and
// fixes the clock and the IDs.
func annotationStore(t *testing.T) string {
	t.Helper()
	directory := t.TempDir()
	oldDirectory, oldClock, oldID := noteDirectory, noteClock, newNoteID
	t.Cleanup(func() { noteDirectory, noteClock, newNoteID = oldDirectory, oldClock, oldID })
	noteDirectory = func() (string, error) { return directory, nil }
	count := 0
	newNoteID = func() string {
		count++
		return fmt.Sprintf("ann-%016x", count)
	}
	now := time.Date(2026, 10, 4, 9, 0, 0, 0, time.UTC)
	noteClock = func() time.Time {
		now = now.Add(time.Second)
		return now
	}
	return directory
}

// annotationFixture is the change "example" with its scenarios.
func annotationFixture(t *testing.T) (root, store string) {
	t.Helper()
	store = annotationStore(t)
	return evidenceFixture(t), store
}

// stepAnnotation is a note on the first step of the fixture's first scenario.
func stepAnnotation(root string) NoteCreation {
	return NoteCreation{
		Root: root, Change: "example", Author: "Ada", Note: "Say which input is rejected",
		Anchor: NoteAnchor{
			Kind: anchorStep, ID: evidenceScenarioID, Path: annotationSpecPath, Line: 12,
			Quote: "a value is stored", Prefix: "- **WHEN** ",
		},
	}
}

func mustAnnotate(t *testing.T, creation NoteCreation) ListedNote {
	t.Helper()
	created, err := CreateNote(creation)
	if err != nil {
		t.Fatal(err)
	}
	return created
}

func mustListAnnotations(t *testing.T, root, change string) []ListedNote {
	t.Helper()
	list, err := ListNotes(root, change)
	if err != nil {
		t.Fatal(err)
	}
	return list.Annotations
}

func annotationIDs(annotations []ListedNote) []string {
	ids := make([]string, 0, len(annotations))
	for _, annotation := range annotations {
		ids = append(ids, annotation.ID)
	}
	return ids
}

func TestTheAnnotationDirectoryFollowsThePlatform(t *testing.T) {
	for _, test := range []struct{ goos, home, config, state, want string }{
		{
			"darwin", "/Users/a", "/Users/a/Library/Application Support", "",
			"/Users/a/Library/Application Support/Stele/annotations",
		},
		{"linux", "/home/a", "/home/a/.config", "", "/home/a/.local/state/stele/annotations"},
		{"linux", "/home/a", "/home/a/.config", "/var/state", "/var/state/stele/annotations"},
		{"linux", "/home/a", "/home/a/.config", "relative", "/home/a/.local/state/stele/annotations"},
		{"windows", "C:/Users/a", "C:/Users/a/AppData/Roaming", "", "C:/Users/a/AppData/Roaming/Stele/annotations"},
	} {
		if got := filepath.ToSlash(noteDirectoryIn(test.goos, test.home, test.config, test.state)); got != test.want {
			t.Errorf("%s: %s, want %s", test.goos, got, test.want)
		}
	}
}

func TestTheDefaultAnnotationDirectoryNeedsAHome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	if directory, err := defaultNoteDirectory(); err == nil || !strings.Contains(err.Error(), "HOME") {
		t.Fatalf("without a home = %q, %v", directory, err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	directory, err := defaultNoteDirectory()
	if err != nil || !strings.HasPrefix(directory, home) ||
		!strings.HasSuffix(filepath.ToSlash(directory), "nnotations") {
		t.Fatalf("with a home = %q, %v (%s)", directory, err, runtime.GOOS)
	}
}

// @verifies scn.reviewerannotations.1d30e412a708.unit
func TestAnAnnotationIsStoredOutsideTheProject(t *testing.T) {
	root, store := annotationFixture(t)
	before := projectFiles(t, root)
	created := mustAnnotate(t, stepAnnotation(root))
	canonical, _ := filepath.EvalSymlinks(root)
	digest := sha256.Sum256([]byte(canonical))
	document := filepath.Join(store, hex.EncodeToString(digest[:])+".json")
	content, err := os.ReadFile(document)
	if err != nil || !strings.Contains(string(content), created.ID) ||
		!strings.Contains(string(content), `"schemaVersion": 1`) {
		t.Fatalf("document %s = %s, %v", document, content, err)
	}
	entries, _ := os.ReadDir(store)
	if len(entries) != 1 || !slices.Equal(annotationIDs(mustListAnnotations(t, root, "")), []string{created.ID}) {
		t.Fatalf("store entries = %v", entries)
	}
	if after := projectFiles(t, root); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("the project changed:\n%v\n%v", before, after)
	}
}

// @verifies scn.reviewerannotations.1af282d01644.unit
func TestTheAnnotationsOfTwoProjectsStayApart(t *testing.T) {
	first, store := annotationFixture(t)
	second := evidenceFixture(t)
	mustAnnotate(t, stepAnnotation(first))
	if got := mustListAnnotations(t, second, ""); len(got) != 0 {
		t.Fatalf("the other project lists %v", got)
	}
	other := stepAnnotation(second)
	mustAnnotate(t, other)
	entries, _ := os.ReadDir(store)
	if len(entries) != 2 || len(mustListAnnotations(t, first, "")) != 1 ||
		len(mustListAnnotations(t, second, "")) != 1 {
		t.Fatalf("store entries = %v", entries)
	}
}

// @verifies scn.reviewerannotations.9183b796842e.unit
func TestAStoreThatCannotBeReadIsRefusedAndKept(t *testing.T) {
	root, _ := annotationFixture(t)
	path, err := notePath(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{
		"not json", `{"schemaVersion":2,"annotations":[]}`,
		`{"schemaVersion":1,"extra":true}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ListNotes(root, ""); err == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("%s: list = %v", content, err)
		}
		if _, err := CreateNote(stepAnnotation(root)); err == nil || !strings.Contains(err.Error(), path) {
			t.Fatalf("%s: create = %v", content, err)
		}
		if _, err := ClearNotes(root, NoteSelection{Change: "example"}); err == nil {
			t.Fatalf("%s: clear succeeded", content)
		}
		if kept, _ := os.ReadFile(path); string(kept) != content {
			t.Fatalf("the document was rewritten: %s", kept)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := ListNotes(root, ""); err == nil {
		t.Fatal("a directory was read as a document")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Dir(path), filepath.Base(path), `{"schemaVersion":1,"annotations":null}`)
	if got := mustListAnnotations(t, root, ""); len(got) != 0 {
		t.Fatalf("a null list = %v", got)
	}
}

// @verifies scn.reviewerannotations.60ac5e4984fc.unit
func TestAStepAnnotationIsStoredWithItsIdentityAndListed(t *testing.T) {
	root, _ := annotationFixture(t)
	creation := stepAnnotation(root)
	creation.Anchor.Path = "openspec/changes/example/../example/specs/demo/spec.md"
	creation.Author, creation.Note = "  Ada ", "  Say which input is rejected \n"
	created := mustAnnotate(t, creation)
	if created.ID != "ann-0000000000000001" || created.CreatedAt != "2026-10-04T09:00:01.000Z" ||
		created.Author != "Ada" || created.Note != "Say which input is rejected" || created.Change != "example" ||
		created.Anchor.Path != annotationSpecPath || created.Anchor.Kind != anchorStep ||
		created.Current.Status != anchorMatches || created.Current.Line != 12 ||
		created.Current.Text != "- **WHEN** a value is stored" {
		t.Fatalf("created = %#v", created)
	}
	second := stepAnnotation(root)
	second.Change = ""
	second.Anchor.Kind, second.Anchor.ID = anchorText, ""
	mustAnnotate(t, second)
	listed := mustListAnnotations(t, root, "example")
	if len(listed) != 1 || listed[0].ID != created.ID || len(mustListAnnotations(t, root, "")) != 2 {
		t.Fatalf("listed = %#v", listed)
	}
}

// @verifies scn.reviewerannotations.8921350d881b.unit
func TestAnAnnotationThatNamesNothingRealIsRefused(t *testing.T) {
	root, store := annotationFixture(t)
	refusals := map[string]func(*NoteCreation){
		"scn.demo.zzzzzzzzzzzz":             func(c *NoteCreation) { c.Anchor.ID = "scn.demo.zzzzzzzzzzzz" },
		"Verification-ID of a scenario":     func(c *NoteCreation) { c.Anchor.ID = "req.demo.aaaaaaaaaaaa" },
		"Verification-ID of a requirement":  func(c *NoteCreation) { c.Anchor.Kind = anchorRequirement },
		"needs the annotation's change":     func(c *NoteCreation) { c.Anchor.Kind, c.Change = anchorChange, "" },
		"\"other\" is not an active change": func(c *NoteCreation) { c.Change = "other" },
		"unknown anchor kind":               func(c *NoteCreation) { c.Anchor.Kind = "page" },
		"a text ID that does not exist": func(c *NoteCreation) {
			c.Anchor.Kind, c.Anchor.ID = anchorText, "scn.demo.zzzzzzzzzzzz"
		},
	}
	for want, change := range refusals {
		creation := stepAnnotation(root)
		change(&creation)
		_, err := CreateNote(creation)
		var refused *NoteRefusedError
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), strings.Fields(want)[0]) &&
			!strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	if entries, _ := os.ReadDir(store); len(entries) != 0 {
		t.Fatalf("a refused annotation wrote %v", entries)
	}
	requirement := stepAnnotation(root)
	requirement.Anchor.Kind, requirement.Anchor.ID = anchorRequirement, "req.demo.aaaaaaaaaaaa"
	changeAnchor := stepAnnotation(root)
	changeAnchor.Anchor.Kind, changeAnchor.Anchor.ID = anchorChange, ""
	changeAnchor.Anchor.Path = "openspec/changes/example/proposal.md"
	for _, creation := range []NoteCreation{requirement, changeAnchor} {
		mustAnnotate(t, creation)
	}
}

// @verifies scn.reviewerannotations.f89977291f6a.unit
func TestAnAnnotationOutsideTheProjectIsRefused(t *testing.T) {
	root, store := annotationFixture(t)
	outside := t.TempDir()
	writeFixture(t, outside, "secret.md", "secret\n")
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, "link.md")); err != nil {
		t.Skip("symbolic links are not available")
	}
	if err := os.Symlink(outside, filepath.Join(root, "folder")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "src"), filepath.Join(root, "inside")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"../notes.md", filepath.Join(outside, "secret.md"), "link.md", "folder/new.md", "folder/secret.md", "", "..",
	} {
		creation := stepAnnotation(root)
		creation.Anchor.Kind, creation.Anchor.ID, creation.Anchor.Path = anchorText, "", path
		if _, err := CreateNote(creation); err == nil || !strings.Contains(err.Error(), "path") {
			t.Errorf("%q: %v", path, err)
		}
	}
	if entries, _ := os.ReadDir(store); len(entries) != 0 {
		t.Fatalf("a refused annotation wrote %v", entries)
	}
	for _, path := range []string{"inside/demo.mts", "src/not-yet-written.mts", ".", "src"} {
		creation := stepAnnotation(root)
		creation.Anchor.Kind, creation.Anchor.ID, creation.Anchor.Path = anchorText, "", path
		mustAnnotate(t, creation)
	}
}

// @verifies scn.reviewerannotations.de9b889d7a21.unit
func TestAnAnnotationThatDoesNotFitIsRefused(t *testing.T) {
	root, store := annotationFixture(t)
	for name, change := range map[string]func(*NoteCreation){
		"empty note":      func(c *NoteCreation) { c.Note = " \n " },
		"long note":       func(c *NoteCreation) { c.Note = strings.Repeat("a", 4001) },
		"control note":    func(c *NoteCreation) { c.Note = "bell\a" },
		"long quote":      func(c *NoteCreation) { c.Anchor.Quote = strings.Repeat("é", 2001) },
		"long prefix":     func(c *NoteCreation) { c.Anchor.Prefix = strings.Repeat("a", 501) },
		"long suffix":     func(c *NoteCreation) { c.Anchor.Suffix = strings.Repeat("a", 501) },
		"negative line":   func(c *NoteCreation) { c.Anchor.Line = -1 },
		"nameless author": func(c *NoteCreation) { c.Author = " " },
	} {
		creation := stepAnnotation(root)
		change(&creation)
		var refused *NoteRefusedError
		if _, err := CreateNote(creation); !errors.As(err, &refused) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if entries, _ := os.ReadDir(store); len(entries) != 0 {
		t.Fatalf("a refused annotation wrote %v", entries)
	}
	edge := stepAnnotation(root)
	edge.Note, edge.Anchor.Quote = strings.Repeat("a", 4000)+" \t", strings.Repeat("é", 2000)
	mustAnnotate(t, edge)
}

func TestClearingAnnotationsNamesExactlyOneSelector(t *testing.T) {
	root, _ := annotationFixture(t)
	first := mustAnnotate(t, stepAnnotation(root))
	second := mustAnnotate(t, stepAnnotation(root))
	otherChange := stepAnnotation(root)
	otherChange.Change = ""
	third := mustAnnotate(t, otherChange)
	var refused *NoteRefusedError
	for _, selection := range []NoteSelection{{}, {Change: "example", IDs: []string{first.ID}}} {
		if _, err := ClearNotes(root, selection); !errors.As(err, &refused) {
			t.Fatalf("%#v: %v", selection, err)
		}
	}
	var missing *NoteNotFoundError
	if _, err := ClearNotes(root, NoteSelection{IDs: []string{first.ID, "ann-nothing"}}); !errors.As(err, &missing) ||
		missing.ID != "ann-nothing" || len(mustListAnnotations(t, root, "")) != 3 {
		t.Fatalf("an unknown ID removed something: %v", err)
	}
	cleared, err := ClearNotes(root, NoteSelection{IDs: []string{first.ID}})
	if err != nil || !slices.Equal(cleared, []string{first.ID}) {
		t.Fatalf("by ID = %v, %v", cleared, err)
	}
	cleared, err = ClearNotes(root, NoteSelection{Change: "example"})
	if err != nil || !slices.Equal(cleared, []string{second.ID}) ||
		!slices.Equal(annotationIDs(mustListAnnotations(t, root, "")), []string{third.ID}) {
		t.Fatalf("by change = %v, %v", cleared, err)
	}
	if cleared, err = ClearNotes(root, NoteSelection{Change: "example"}); err != nil || len(cleared) != 0 {
		t.Fatalf("nothing to clear = %v, %v", cleared, err)
	}
}

// @verifies scn.reviewerannotations.2edbd2c01957.unit
func TestAnnotationsChangeNoDigestVerdictOrDecisionFile(t *testing.T) {
	root, _ := annotationFixture(t)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {entry(evidenceScenarioID, "unit", "Pure logic.")},
		otherScenarioID:    {entry(otherScenarioID, "unit", "Pure logic.")},
	})
	observe := func() string {
		report, err := RunVerification(root, "example", "proposal", "")
		if err != nil {
			t.Fatal(err)
		}
		diagnostics, _ := json.Marshal(report.Diagnostics)
		return fmt.Sprint(planDigest(t, root), wholeReview(t, root, reviewPhaseImplementation).Digest,
			string(diagnostics), report.Summary)
	}
	before, files := observe(), projectFiles(t, root)
	created := mustAnnotate(t, stepAnnotation(root))
	during := observe()
	mustListAnnotations(t, root, "example")
	if _, err := ClearNotes(root, NoteSelection{IDs: []string{created.ID}}); err != nil {
		t.Fatal(err)
	}
	events, _ := readEventFeed(root)
	if during != before || observe() != before || fmt.Sprint(projectFiles(t, root)) != fmt.Sprint(files) ||
		len(events) != 0 {
		t.Fatalf("an annotation changed what was reviewed:\n%s\n%s", before, during)
	}
}

func TestAnnotationFailuresAreReported(t *testing.T) {
	root, store := annotationFixture(t)
	failing := errors.New("no state directory")
	noteDirectory = func() (string, error) { return "", failing }
	if _, err := ListNotes(root, ""); !errors.Is(err, failing) {
		t.Fatalf("list = %v", err)
	}
	if _, err := CreateNote(stepAnnotation(root)); !errors.Is(err, failing) {
		t.Fatalf("create = %v", err)
	}
	if _, err := ClearNotes(root, NoteSelection{Change: "example"}); !errors.Is(err, failing) {
		t.Fatalf("clear = %v", err)
	}
	noteDirectory = func() (string, error) { return store, nil }
	blocked := filepath.Join(t.TempDir(), "file")
	writeFixture(t, filepath.Dir(blocked), "file", "")
	noteDirectory = func() (string, error) { return filepath.Join(blocked, "annotations"), nil }
	if _, err := CreateNote(stepAnnotation(root)); err == nil {
		t.Fatal("a store below a file was created")
	}
	noteDirectory = func() (string, error) { return store, nil }
	createNoteDirectory = func(string, os.FileMode) error { return failing }
	t.Cleanup(func() { createNoteDirectory = os.MkdirAll })
	if _, err := CreateNote(stepAnnotation(root)); !errors.Is(err, failing) {
		t.Fatalf("directory failure = %v", err)
	}
	createNoteDirectory = os.MkdirAll
	release := blockProjectLocks(t)
	if _, err := CreateNote(stepAnnotation(root)); err == nil || !strings.Contains(err.Error(), "project lock") {
		t.Fatalf("lock failure = %v", err)
	}
	release()
	createTemporaryFile = func(string, string) (*os.File, error) { return nil, failing }
	t.Cleanup(func() { createTemporaryFile = os.CreateTemp })
	if _, err := CreateNote(stepAnnotation(root)); !errors.Is(err, failing) {
		t.Fatalf("write failure = %v", err)
	}
	createTemporaryFile = os.CreateTemp
	writeFixture(t, root, "stele.config.json", "{")
	if _, err := ListNotes(root, ""); err == nil {
		t.Fatal("annotations were listed for a project whose configuration cannot be read")
	}
	if _, err := CreateNote(stepAnnotation(root)); err == nil {
		t.Fatal("an annotation was created for a project whose configuration cannot be read")
	}
	writeFixture(t, root, "stele.config.json", "{\"schemaVersion\":1}\n")
	original := absolutePath
	t.Cleanup(func() { absolutePath = original })
	absolutePath = func(string) (string, error) { return "", failing }
	if _, err := ListNotes(root, ""); !errors.Is(err, failing) {
		t.Fatalf("list without an absolute root = %v", err)
	}
	if _, err := CreateNote(stepAnnotation(root)); !errors.Is(err, failing) {
		t.Fatalf("create without an absolute root = %v", err)
	}
}

func TestTheDefaultNoteIDsAreUniqueAndOpaque(t *testing.T) {
	first, second := newNoteID(), newNoteID()
	if first == second || !strings.HasPrefix(first, "ann-") || len(first) != len("ann-")+16 {
		t.Fatalf("IDs = %q, %q", first, second)
	}
}

func TestATextViewClampsLinesOutsideTheText(t *testing.T) {
	view := newTextView("one\ntwo")
	if view.lineStart(0) != 7 || view.lineStart(9) != 7 || view.lineStart(2) != 4 ||
		view.lineEnd(0) != 7 || view.lineEnd(2) != 7 || view.lineEnd(1) != 3 || view.lines(0, 1) != "" ||
		view.lines(3, 3) != "" {
		t.Fatalf("clamping = %d %d %d", view.lineStart(0), view.lineStart(9), view.lineEnd(2))
	}
}
