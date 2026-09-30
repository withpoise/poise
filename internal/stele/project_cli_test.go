package stele

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runProject(arguments ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"project"}, arguments...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestProjectCommandPrintsAndWritesTheSnapshot(t *testing.T) {
	root := bookFixture(t)
	code, stdout, stderr := runProject("--root", root, "--json")
	if code != 0 || stderr != "" || !strings.Contains(stdout, `"schemaVersion": 1`) {
		t.Fatalf("project = %d %q %q", code, stdout, stderr)
	}
	if code, _, stderr := runProject("--root", root, "--output-file", "out/project.json"); code != 0 {
		t.Fatalf("output file = %d %q", code, stderr)
	}
	written, err := os.ReadFile(filepath.Join(root, "out", "project.json"))
	if err != nil || string(written) != stdout {
		t.Fatalf("written bytes differ: %v", err)
	}
	code, outline, _ := runProject("--root", root, "--outline")
	if code != 0 || strings.Contains(outline, `"requirements": [`) {
		t.Fatalf("outline = %d %s", code, outline)
	}
}

func TestProjectCommandRejectsInvalidSelections(t *testing.T) {
	root := bookFixture(t)
	for _, arguments := range [][]string{
		{"--capability", "missing"},
		{"--outline", "--capability", "alpha"},
		{"--change", "grow"},
		{"--specs"},
		{"--all"},
		{"--unknown"},
		{"positional"},
	} {
		code, stdout, stderr := runProject(append([]string{"--root", root}, arguments...)...)
		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "stele: ") {
			t.Errorf("%q = %d %q %q", arguments, code, stdout, stderr)
		}
	}
	blocked := filepath.Join(root, "blocked")
	writeFixture(t, root, "blocked", "a file")
	code, _, stderr := runProject("--root", root, "--output-file", filepath.Join(blocked, "project.json"))
	if code != 2 || !strings.Contains(stderr, "writing the project snapshot") {
		t.Fatalf("blocked output = %d %q", code, stderr)
	}
}

func TestProjectCommandReportsEncodingAndDirectoryFailures(t *testing.T) {
	root := bookFixture(t)
	originalJSON, originalDirectory := canonicalProjectJSON, currentWorkingDirectory
	t.Cleanup(func() { canonicalProjectJSON, currentWorkingDirectory = originalJSON, originalDirectory })
	canonicalProjectJSON = func(ProjectSnapshotV1) ([]byte, error) { return nil, errors.New("encoding failed") }
	if code, _, stderr := runProject("--root", root); code != 2 || !strings.Contains(stderr, "encoding failed") {
		t.Fatalf("encoding failure = %d %q", code, stderr)
	}
	currentWorkingDirectory = func() (string, error) { return "", errors.New("cwd failed") }
	if code, _, stderr := runProject(); code != 2 || !strings.Contains(stderr, "cwd failed") {
		t.Fatalf("directory failure = %d %q", code, stderr)
	}
	if err := writeProjectFile(filepath.Join(root, "package.json", "x", "project.json"), nil); err == nil {
		t.Fatal("a directory below a file was created")
	}
}
