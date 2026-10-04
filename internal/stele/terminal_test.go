package stele

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// useStandardInput makes file the process's standard input for one test.
func useStandardInput(t *testing.T, file *os.File) {
	t.Helper()
	original := os.Stdin
	t.Cleanup(func() { os.Stdin = original })
	os.Stdin = file
}

func openNullDevice(t *testing.T) *os.File {
	t.Helper()
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = null.Close() })
	return null
}

func openPipe(t *testing.T) *os.File {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reader.Close(); _ = writer.Close() })
	return reader
}

// @verifies scn.planapproval.a3c1b7555041.unit
func TestOnlyARealTerminalIsAnInteractiveTerminal(t *testing.T) {
	regular, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = regular.Close() })
	closed := openNullDevice(t)
	_ = closed.Close()
	for name, test := range map[string]struct {
		file *os.File
		want bool
	}{
		"/dev/null":    {openNullDevice(t), false},
		"a pipe":       {openPipe(t), false},
		"a file":       {regular, false},
		"a closed one": {closed, false},
		"a terminal":   {openPseudoTerminal(t), true},
	} {
		if got := fileIsTerminal(test.file); got != test.want {
			t.Errorf("fileIsTerminal(%s) = %v, want %v", name, got, test.want)
		}
		useStandardInput(t, test.file)
		if got := stdinIsTerminal(); got != test.want {
			t.Errorf("stdinIsTerminal() with %s = %v, want %v", name, got, test.want)
		}
	}
}

// @verifies scn.planapproval.a3c1b7555041.unit
func TestHumanOnlyPolicyRefusesStandardInputThatIsNotATerminal(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "stele.config.json", humanOnlyConfig)
	before := readTestFile(t, root, changePlanPath)
	// The real check, not the stub: only the input differs between the runs.
	for name, input := range map[string]*os.File{"/dev/null": openNullDevice(t), "a pipe": openPipe(t)} {
		useStandardInput(t, input)
		for _, command := range [][]string{
			{"approve", "--change", "example", "--all", "--yes"},
			{"approve", "--change", "example", "--all", "--expect-digest", planDigest(t, root)},
			{"approve", "--change", "example"},
			{"ui", "approve", "--change", "example", "--all", "--yes"},
			{"archive", "--change", "example"},
		} {
			var stdout, stderr bytes.Buffer
			code := Run(append(command, "--root", root), &stdout, &stderr)
			if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "requires a human to approve") {
				t.Fatalf("%v with %s = %d, %q, %q", command, name, code, stdout.String(), stderr.String())
			}
		}
	}
	if readTestFile(t, root, changePlanPath) != before || fileExists(root+"/"+changeLogPath) {
		t.Fatal("a refused approval wrote files")
	}
	// A real terminal is accepted: the same project reaches the decision.
	useStandardInput(t, openPseudoTerminal(t))
	var stdout, stderr bytes.Buffer
	code := Run([]string{"approve", "--change", "example", "--all", "--yes", "--root", root}, &stdout, &stderr)
	if strings.Contains(stderr.String(), "requires a human to approve") {
		t.Fatalf("a terminal was refused: %d, %q", code, stderr.String())
	}
}
