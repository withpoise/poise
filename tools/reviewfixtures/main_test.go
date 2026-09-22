package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCommittedFixturesAreCurrent regenerates every canonical snapshot twice
// with the real composer and requires the committed bytes both times.
func TestCommittedFixturesAreCurrent(t *testing.T) {
	repository := filepath.Join("..", "..")
	first, err := generate(filepath.Join(repository, filepath.FromSlash(fixtureDirectory)))
	if err != nil {
		t.Fatal(err)
	}
	second, err := generate(filepath.Join(repository, filepath.FromSlash(fixtureDirectory)))
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 4 {
		t.Fatalf("snapshots = %d", len(first))
	}
	for name, content := range first {
		if !bytes.Equal(content, second[name]) {
			t.Fatalf("%s is not byte-stable", name)
		}
	}
	var stderr bytes.Buffer
	if code := run([]string{"--check"}, repository, io.Discard, &stderr); code != 0 {
		t.Fatalf("check = %d: %s", code, stderr.String())
	}
}

func TestCheckReportsAndWriteReplacesAStaleFixture(t *testing.T) {
	repository := t.TempDir()
	target := filepath.Join(repository, filepath.FromSlash(fixtureDirectory))
	if err := copyTree(filepath.Join("..", "..", filepath.FromSlash(fixtureDirectory)), target); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(target, "plan-change.json")
	if err := os.WriteFile(stale, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := run([]string{"--check"}, repository, io.Discard, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "plan-change.json is not current") {
		t.Fatalf("check = %d: %s", code, stderr.String())
	}
	var stdout bytes.Buffer
	if code := run(nil, repository, &stdout, io.Discard); code != 0 ||
		!strings.Contains(stdout.String(), "wrote fixtures/review-snapshot/v1/plan-change.json") {
		t.Fatalf("write = %d: %s", code, stdout.String())
	}
	if code := run([]string{"--check"}, repository, io.Discard, io.Discard); code != 0 {
		t.Fatalf("check after write = %d", code)
	}
	if code := run([]string{"--unknown"}, repository, io.Discard, io.Discard); code != 2 {
		t.Fatalf("unknown flag = %d", code)
	}
	if code := run(nil, t.TempDir(), io.Discard, io.Discard); code != 2 {
		t.Fatalf("missing fixture = %d", code)
	}
	prepared := filepath.Join(t.TempDir(), "project")
	stdout.Reset()
	if code := run([]string{"--materialize", prepared}, repository, &stdout, io.Discard); code != 0 ||
		!strings.Contains(stdout.String(), "prepared") {
		t.Fatalf("materialize = %d %q", code, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(prepared, "artifacts", "test-results.json")); err != nil {
		t.Fatalf("the prepared project has no stored runs: %v", err)
	}
	if code := run([]string{"--materialize", prepared}, t.TempDir(), io.Discard, io.Discard); code != 2 {
		t.Fatalf("materialize without a fixture = %d", code)
	}
}
