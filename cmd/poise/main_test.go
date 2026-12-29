package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const example = "../../poise/example/journeys"

func invoke(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	got := run(args, &out, &diag)
	if got != want {
		t.Fatalf("%v: exit %d, want %d: %s %s", args, got, want, out.String(), diag.String())
	}
	if got == 2 {
		if out.Len() != 0 || !json.Valid(diag.Bytes()) {
			t.Fatal("expected JSON on stderr only")
		}
	} else if diag.Len() != 0 || !json.Valid(out.Bytes()) {
		t.Fatal("expected JSON on stdout only")
	}
	return out.String()
}

func TestInspectAndReplay(t *testing.T) {
	graph := invoke(t, 0, "inspect", "--root", example, "--json")
	var g struct{ Snapshots json.RawMessage }
	if err := json.Unmarshal([]byte(graph), &g); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "check.json")
	report := `{"passed":false,"snapshots":` + string(g.Snapshots) + `,"runs":[
	{"key":"trips/extra_cent","passed":true},{"key":"trips/reader","passed":true},
	{"key":"trips/share","passed":true},{"key":"trips/history","passed":true}]}`
	for _, tc := range []struct {
		body string
		exit int
		want string
	}{
		{report, 0, `"journeys":{"passed":2,"total":2}`},
		{strings.NewReplacer("false", "true", "true", "false").Replace(report), 1, `"reason":"failed"`},
		{strings.Replace(report, "trips/share", "trips/reader", 1), 2, ""},
		{"{", 2, ""},
	} {
		if err := os.WriteFile(file, []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		result := invoke(t, tc.exit, "replay", "--root", example, "--run", file)
		if !strings.Contains(result, tc.want) {
			t.Fatal(result)
		}
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"run"},
		{"inspect", "--last"},
		{"inspect", "--unknown"},
		{"replay"},
		{"replay", "--last", "--run", "x"},
		{"inspect", "--root", t.TempDir()},
		{"replay", "--root", example, "--run", filepath.Join(t.TempDir(), "missing")},
	} {
		invoke(t, 2, args...)
	}
	var out bytes.Buffer
	if run([]string{"--help"}, &out, &out) != 0 || !strings.Contains(out.String(), "--root") {
		t.Fatal(out.String())
	}
}
