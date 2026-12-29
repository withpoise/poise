package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecutableAdapter(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(example)); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "runner")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(script, []byte("cat >/dev/null\n"+body+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"check", "--root", root, "--adapter", "/bin/sh", "--adapter-script", script}
	const success = `echo '{"schema":1,"runs":[{"key":"trips/extra_cent","passed":true},
{"key":"trips/reader","passed":true},
{"key":"trips/share","passed":true},
{"key":"trips/history","passed":true}]}'`
	write(success)
	invoke(t, 0, append(args, "--save")...)
	invoke(t, 0, "replay", "--root", root, "--last")
	if plan := invoke(t, 0, append(args, "--affected", "--dry-run")...); !strings.Contains(plan, `"run":[]`) {
		t.Fatal(plan)
	}
	write(strings.Replace(success, "true", "false", 1))
	invoke(t, 1, append(args, "--affected")...)
	for _, s := range []string{"exit 2", "echo invalid", "echo '{}'"} {
		write(s)
		invoke(t, 2, args...)
	}
	write("exec sleep 5")
	invoke(t, 2, append(args, "--timeout", "30ms")...)
	t.Setenv("POISE_ADAPTER", "")
	for _, options := range [][]string{
		{},
		{"--full", "--affected"},
		{"--timeout", "0s"},
		{"--adapter", "/bin/sh", "--adapter-script", root},
		{"--adapter", "/bin/sh", "--dry-run"},
		{"--bad"},
	} {
		invoke(t, 2, append([]string{"check", "--root", root}, options...)...)
	}
}
