package stele

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// annotationsFixture holds two annotations on "example", one whose text
// changed, and one without a change.
func annotationsFixture(t *testing.T) (root string, ids []string) {
	t.Helper()
	root = resolveFixture(t)
	first := mustAnnotate(t, stepAnnotation(root))
	second := stepAnnotation(root)
	second.Anchor.Quote, second.Anchor.Prefix = "x is stored", "- **WHEN** "
	second.Anchor.Line, second.Note = 12, "Second note\nover two lines"
	secondListed := mustAnnotate(t, second)
	other := textAnnotation(root, NoteAnchor{Line: 12, Quote: "x is stored"})
	other.Note = "Not about a change"
	third := mustAnnotate(t, other)
	return root, []string{first.ID, secondListed.ID, third.ID}
}

// @verifies scn.reviewerannotations.968691f8f34e.unit
func TestTheAnnotationsCommandListsAChangesNotes(t *testing.T) {
	root, ids := annotationsFixture(t)
	code, stdout, stderr := runCommand(t, "annotations", "--root", root, "--change", "example")
	if code != 0 || stderr != "" || !strings.Contains(stdout, ids[0]) || !strings.Contains(stdout, ids[1]) ||
		strings.Contains(stdout, ids[2]) || !strings.Contains(stdout, "(text changed, showing the scenario)") ||
		!strings.Contains(stdout, "  over two lines") || !strings.Contains(stdout, annotationSpecPath+":9") {
		t.Fatalf("human output: %d %q %q", code, stdout, stderr)
	}
	code, stdout, stderr = runCommand(t, "annotations", "--root", root, "--change", "example", "--json")
	var list NoteList
	if err := json.Unmarshal([]byte(stdout), &list); err != nil || code != 0 || stderr != "" ||
		list.Notice != noteNotice || len(list.Annotations) != 2 ||
		list.Annotations[0].Current.Status != anchorChanged ||
		list.Annotations[1].Current.Status != anchorMatches {
		t.Fatalf("JSON output: %d %s %v", code, stdout, err)
	}
	code, stdout, _ = runCommand(t, "annotations", "--root", root)
	if code != 0 || !strings.Contains(stdout, ids[2]) {
		t.Fatalf("all: %d %s", code, stdout)
	}
	empty := evidenceFixture(t)
	if code, stdout, _ := runCommand(t, "annotations", "--root", empty); code != 0 || stdout != "No annotations.\n" {
		t.Fatalf("none: %d %q", code, stdout)
	}
}

func TestTheAnnotationsCommandLabelsMovedAndMissingText(t *testing.T) {
	root, _ := annotationsFixture(t)
	writeFixture(t, root, annotationSpecPath, "Added above.\n\n"+movingSpec)
	_, stdout, _ := runCommand(t, "annotations", "--root", root)
	if !strings.Contains(stdout, "(text moved)") {
		t.Fatalf("moved: %s", stdout)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(annotationSpecPath))); err != nil {
		t.Fatal(err)
	}
	_, stdout, _ = runCommand(t, "annotations", "--root", root)
	if !strings.Contains(stdout, "(missing)") || !strings.Contains(stdout, annotationSpecPath) {
		t.Fatalf("missing: %s", stdout)
	}
}

// @verifies scn.reviewerannotations.8eac89fff78c.unit
func TestTheAnnotationsCommandClearsNotesAndExplainsRefusals(t *testing.T) {
	root, ids := annotationsFixture(t)
	code, stdout, stderr := runCommand(t, "annotations", "clear", "--root", root, "--id", ids[0], "--id", ids[2])
	if code != 0 || stdout != "Cleared 2 annotations.\n" || stderr != "" ||
		!slices.Equal(annotationIDs(mustListAnnotations(t, root, "")), []string{ids[1]}) {
		t.Fatalf("by IDs: %d %q %q", code, stdout, stderr)
	}
	code, stdout, stderr = runCommand(t, "annotations", "clear", "--root", root, "--id", "ann-nothing")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "ann-nothing") ||
		len(mustListAnnotations(t, root, "")) != 1 {
		t.Fatalf("unknown ID: %d %q %q", code, stdout, stderr)
	}
	code, stdout, _ = runCommand(t, "annotations", "clear", "--root", root, "--change", "example", "--json")
	var cleared NotesCleared
	if err := json.Unmarshal([]byte(stdout), &cleared); err != nil || code != 0 ||
		!slices.Equal(cleared.Cleared, []string{ids[1]}) {
		t.Fatalf("by change: %d %s", code, stdout)
	}
	if code, stdout, _ = runCommand(t, "annotations", "clear", "--root", root, "--change", "example"); code != 0 ||
		stdout != "Cleared 0 annotations.\n" {
		t.Fatalf("nothing left: %d %q", code, stdout)
	}
	mustAnnotate(t, stepAnnotation(root))
	one := mustListAnnotations(t, root, "")[0].ID
	if code, stdout, _ = runCommand(t, "annotations", "clear", "--root", root, "--id",
		one); stdout != "Cleared 1 annotation.\n" {
		t.Fatalf("singular: %d %q", code, stdout)
	}
	for _, arguments := range [][]string{
		{"annotations", "clear", "--root", root, "--change", "example", "--id", one},
		{"annotations", "clear", "--root", root},
		{"annotations", "clear", "--root", root, "extra"},
		{"annotations", "clear", "--root", root, "--nope"},
		{"annotations", "--root", root, "--id", one},
		{"annotations", "--root", root, "extra"},
	} {
		if code, _, stderr := runCommand(t, arguments...); code != 2 || stderr == "" {
			t.Errorf("%v: %d %q", arguments, code, stderr)
		}
	}
}

func TestTheAnnotationsCommandNamesTheFileOfANoteWithoutALine(t *testing.T) {
	root := resolveFixture(t)
	mustAnnotate(t, textAnnotation(root, NoteAnchor{}))
	if _, stdout, _ := runCommand(t, "annotations", "--root", root); !strings.Contains(stdout,
		"  "+annotationSpecPath+"  by Ada") {
		t.Fatalf("location = %q", stdout)
	}
}

func TestTheAnnotationsCommandNeedsAWorkingDirectory(t *testing.T) {
	original := currentWorkingDirectory
	t.Cleanup(func() { currentWorkingDirectory = original })
	currentWorkingDirectory = func() (string, error) { return "", errors.New("no working directory") }
	if code, _, stderr := runCommand(t, "annotations"); code != 2 || !strings.Contains(stderr, "no working directory") {
		t.Fatalf("no working directory: %d %q", code, stderr)
	}
}

func TestTheAnnotationsCommandReportsAStoreItCannotRead(t *testing.T) {
	root, _ := annotationsFixture(t)
	path, _ := notePath(root)
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCommand(t, "annotations", "--root", root); code != 2 || !strings.Contains(stderr, path) {
		t.Fatalf("list: %d %q", code, stderr)
	}
	if code, _, stderr := runCommand(t, "annotations", "clear", "--root", root, "--change", "example"); code != 2 ||
		!strings.Contains(stderr, path) {
		t.Fatalf("clear: %d %q", code, stderr)
	}
}

// @verifies scn.reviewerannotations.e01101b78bb3.unit
func TestEverySurfaceCarriesTheNoticeThatAnAnnotationDecidesNothing(t *testing.T) {
	root, _ := annotationsFixture(t)
	_, stdout, _ := runCommand(t, "annotations", "--root", root, "--json")
	handler := advisoryWorkspaceHandler(t, root)
	host := hostRecorderRequest(handler, http.MethodGet, "api/annotations", "")
	_, session := mcpRealBackend(t, root)
	var viaMCP NoteList
	mcpDecode(t, callMCPTool(t, session, "stele_list_annotations", map[string]any{}), &viaMCP)
	for name, notice := range map[string]bool{
		"command": strings.Contains(stdout, noteNotice), "host": strings.Contains(host.Body.String(), noteNotice),
		"MCP": viaMCP.Notice == noteNotice,
	} {
		if !notice {
			t.Errorf("%s lacks the notice", name)
		}
	}
}
