// Command poise-go-test is a minimal, Node-free executable adapter for
// individual top-level Go tests. No framework-specific code lives in Replay.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/stele-build/stele/internal/poise"
)

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

func run(in io.Reader, out io.Writer) error {
	var req poise.Request
	if err := json.NewDecoder(in).Decode(&req); err != nil {
		return err
	}
	if req.Schema != 1 {
		return fmt.Errorf("unsupported adapter schema")
	}
	resp := poise.Response{Schema: 1}
	for _, check := range req.Checks {
		r, err := execute(check.Key, check.Test)
		if err != nil {
			return err
		}
		resp.Runs = append(resp.Runs, r)
	}
	for _, j := range req.Journeys {
		if len(j.Outcomes) > 0 {
			return fmt.Errorf("this adapter only supports whole-test journeys")
		}
		r, err := execute(j.Key, j.Test)
		if err != nil {
			return err
		}
		resp.Runs = append(resp.Runs, r)
	}
	return json.NewEncoder(out).Encode(resp)
}

var testName = regexp.MustCompile("^Test[A-Za-z0-9_]*$")

func execute(key string, t poise.Target) (poise.Execution, error) {
	row := poise.Execution{Key: key, Name: t.Name}
	if t.Runner != "go" || !testName.MatchString(t.Name) || len(t.Suite) > 0 ||
		!filepath.IsLocal(t.Path) || !strings.HasSuffix(t.Path, "_test.go") {
		return row, fmt.Errorf("expected a top-level Go test for %s", key)
	}
	if err := declared(t); err != nil {
		return row, err
	}
	cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^"+t.Name+"$", ".")
	cmd.Dir = filepath.Dir(t.Path)
	raw, err := cmd.Output()
	if err != nil && cmd.ProcessState == nil {
		return row, err
	}
	hits := 0
	for line := range bytes.Lines(raw) {
		var event struct{ Test, Action string }
		if e := json.Unmarshal(line, &event); e != nil {
			return row, e
		}
		if event.Test == t.Name && event.Action == "pass" {
			hits++
		}
	}
	passed := err == nil && hits == 1
	row.Passed = &passed
	if !passed {
		row.Detail = "Go test failed, skipped or missing. Check the named test with go test."
	}
	return row, nil
}

func declared(t poise.Target) error {
	f, err := parser.ParseFile(token.NewFileSet(), t.Path, nil, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == t.Name {
			return nil
		}
	}
	return fmt.Errorf("missing test %s in %s", t.Name, t.Path)
}
