package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stele-build/stele/internal/poise"
	"github.com/stele-build/stele/poise/ci"
)

func TestNativeInit(t *testing.T) {
	t.Setenv("PATH", "")
	root := filepath.Join(t.TempDir(), "project")
	var initial, second poise.Setup
	if err := json.Unmarshal([]byte(invoke(t, 0, "init", "--ci", root, "--json")), &initial); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(initial.Repo, "repo_") || len(initial.Created) != 2 || !initial.CI {
		t.Fatal(initial)
	}
	t.Chdir(root)
	if err := json.Unmarshal([]byte(invoke(t, 0, "init", "--ci")), &second); err != nil {
		t.Fatal(err)
	}
	if second.Repo != initial.Repo || len(second.Created) != 0 {
		t.Fatal(second)
	}
	invoke(t, 0, "inspect")
	invoke(t, 2, "init", root, "other")
	invoke(t, 2, "init", "--ci", "--ci")
	invoke(t, 2, "init", "--invalid")
	const wf = ".github/workflows/poise.yml"
	if data, err := os.ReadFile(wf); err != nil || string(data) != ci.Workflow {
		t.Fatal(err, string(data))
	}
	if err := os.WriteFile(wf, []byte("custom"), 0o600); err != nil {
		t.Fatal(err)
	}
	invoke(t, 2, "init", "--ci")
	if data, err := os.ReadFile(wf); err != nil || string(data) != "custom" {
		t.Fatal(err, string(data))
	}
}

func TestInitRejectsUnsafeDirectories(t *testing.T) {
	for _, name := range []string{".github", ".poise", ".poise/links", ".github/workflows"} {
		dir := t.TempDir()
		link := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), link); err != nil {
			t.Fatal(err)
		}
		invoke(t, 2, "init", dir, "--ci")
		if _, err := os.Stat(filepath.Join(dir, ".poise/config.json")); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
	for _, file := range []string{"config.json", "orphan"} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, ".poise"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".poise", file), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		invoke(t, 2, "init", dir, "--ci")
		if _, err := os.Stat(filepath.Join(dir, ".github")); !os.IsNotExist(err) {
			t.Fatal(file, err)
		}
	}
}
