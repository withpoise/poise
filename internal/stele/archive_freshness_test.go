package stele

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// @verifies scn.execution.b0799a623b03.unit
func TestSourceRunInputHashesAndLegacyFallback(t *testing.T) {
	root := t.TempDir()
	path, selector := "tests/source.mts", "test"
	writeFixture(t, root, path, "tested source")
	location := IndexLocation{Path: path, Selector: &selector}
	for _, revision := range []string{"", "uncommitted", "head"} {
		for _, hash := range []string{"recorded", "absent"} {
			t.Run(revision+"/"+hash, func(t *testing.T) {
				execution := TestExecution{Outcome: "passed", InputDigest: "inputs", TestedRevision: revision}
				runs := reviewRuns{
					root: root, files: diskFiles{},
					executions: map[testGroupKey]TestExecution{{Path: path, Selector: selector}: execution},
					inputSets:  map[string]InputSet{"inputs": {Files: map[string]string{}}},
					atRevision: map[string][]byte{"head\x00" + path: []byte("tested source")},
				}
				if hash == "recorded" {
					digest := strings.TrimPrefix(contentDigest([]byte("tested source")), "sha256:")
					runs.inputSets["inputs"].Files[path] = digest
				}
				run := runs.sourceRun(location)
				want := "unknown"
				if hash == "recorded" || revision == "head" {
					want = "unchanged"
				}
				if run.Comparison != want || (revision != "head" && run.Revision != "") {
					t.Fatalf("run = %#v, want %s", run, want)
				}
				if hash == "recorded" {
					writeFixture(t, root, path, "changed source")
					if got := runs.sourceRun(location).Comparison; got != "changed" {
						t.Fatalf("changed = %s", got)
					}
					if err := os.Remove(filepath.Join(root, path)); err != nil {
						t.Fatal(err)
					}
					if got := runs.sourceRun(location).Comparison; got != "changed" {
						t.Fatalf("missing = %s", got)
					}
					writeFixture(t, root, path, "tested source")
				}
			})
		}
	}
}
