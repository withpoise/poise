package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stele-build/stele/internal/poise"
)

func projectFile(t *testing.T, dir, path, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func contents(t *testing.T, dir, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

const terms = "# Trip costs\n\nThe organiser pays\r\nthe last cent.  \r\n\nOther notes.\n"

func nativeFixture(t *testing.T) (string, []string) {
	t.Helper()
	root := t.TempDir()
	invoke(t, 0, "init", root)
	projectFile(t, root, "terms.md", terms)
	projectFile(t, root, "split.go", "package example\nfunc Extra() int { return 1 }")
	projectFile(t, root, "split_test.go", `package example
import "testing"
func TestExtra(t *testing.T){if Extra()!=1 { t.Fail() }}
func TestOther(t *testing.T){t.Fail()}`)
	return root, []string{
		"link", "terms.md:4", "--root", root, "--code", "split.go",
		"--test", "split_test.go#TestExtra", "--id", "cent",
	}
}

func TestNativeLinkAndShow(t *testing.T) {
	t.Setenv("PATH", "")
	root, args := nativeFixture(t)
	const sidecar = ".poise/links/cent.json"
	invoke(t, 0, append(args, "--dry-run")...)
	if _, err := os.Stat(filepath.Join(root, sidecar)); !os.IsNotExist(err) || contents(t, root, "terms.md") != terms {
		t.Fatal("preview modified the project")
	}
	var result poise.LinkResult
	if err := json.Unmarshal([]byte(invoke(t, 0, args...)), &result); err != nil {
		t.Fatal(err)
	}
	marked := strings.Replace(terms, "cent.", "cent. <!--p:cent-->", 1)
	if result.Line != 3 || result.Code != "split.go#Extra" || result.Sidecar != sidecar ||
		contents(t, root, "terms.md") != marked {
		t.Fatal(result)
	}
	stored := contents(t, root, sidecar)
	var graph poise.Graph
	if err := json.Unmarshal([]byte(invoke(t, 0, "inspect", "--root", root)), &graph); err != nil {
		t.Fatal(err)
	}
	if len(graph.Checks) != 1 || graph.Checks[0].Test.Runner != "go" {
		t.Fatal(graph)
	}
	snapshots, err := json.Marshal(graph.Snapshots)
	if err != nil {
		t.Fatal(err)
	}
	report := `{"passed":true,"runs":[{"key":"` + graph.Checks[0].Key +
		`","passed":true}],"snapshots":` + string(snapshots) + "}"
	projectFile(t, root, "saved.json", report)
	show := func() string {
		return invoke(t, 0, "show", "terms", "--rule", "cent", "--root", root, "--run", "saved.json", "--json")
	}
	view := show()
	for _, want := range []string{
		`"result":"passed"`, `"endLine":4`, `"name":"Trip costs"`,
		`"line":2`, `"name":"TestExtra"`,
	} {
		if !strings.Contains(view, want) {
			t.Fatal(view)
		}
	}
	projectFile(t, root, "terms.md", strings.Replace(marked, "organiser", "payer", 1))
	if !strings.Contains(invoke(t, 0, args...), `"unchanged":true`) || contents(t, root, sidecar) != stored {
		t.Fatal("lost original anchor")
	}
	if view = show(); !strings.Contains(view, `"review":true`) || !strings.Contains(view, `"evidence":"stale"`) ||
		strings.Contains(view, `"result":"passed"`) {
		t.Fatal(view)
	}
	invoke(t, 2, append(args, "--test", "split_test.go#TestOther")...)
	if contents(t, root, sidecar) != stored {
		t.Fatal("conflict overwrote links")
	}
}

func TestNativeLinkRejectsUnsafeOrAmbiguousInputs(t *testing.T) {
	t.Setenv("PATH", "")
	root, args := nativeFixture(t)
	if err := os.Symlink("terms.md", filepath.Join(root, "alias.md")); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"alias.md:4", "../terms.md:4", "terms.md:1", "terms.md:0"} {
		changed := append([]string{"link", value}, args[2:]...)
		invoke(t, 2, changed...)
	}
	invoke(t, 2, append(args, "--code", "split.go#Extra")...)
	invoke(t, 2, append(args, "--id", "duplicate")...)
	invoke(t, 2, "link", "terms.md:3", "--root", root, "--test", "split_test.go", "--code", "split.go")
	invoke(t, 2, "show", "--root", root, "--rule", "cent")
	invoke(t, 2, "show", "--root", root, "--last", "--run", "saved.json")
	if err := os.Link(filepath.Join(root, "terms.md"), filepath.Join(root, "extra.md")); err != nil {
		t.Fatal(err)
	}
	invoke(t, 2, args...)
	if contents(t, root, "terms.md") != terms {
		t.Fatal("changed original")
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".poise/links")); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestNativeLinkValidatesBeforeWriting(t *testing.T) {
	root, args := nativeFixture(t)
	projectFile(t, root, ".poise/links/unresolved.json", `{"implements":[{"rule":"cent","symbol":"missing"}]}`)
	invoke(t, 2, args...)
	if contents(t, root, "terms.md") != terms {
		t.Fatal("modified original on invalid graph")
	}
	if _, err := os.Stat(filepath.Join(root, ".poise/links/cent.json")); !os.IsNotExist(err) {
		t.Fatal("unexpected sidecar")
	}
}
