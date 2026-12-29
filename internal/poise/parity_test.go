//go:build parity

package poise

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// Only this opt-in migration suite needs the preview CLI and its runtimes.
func reference(t *testing.T, want int, dest any, args ...string) {
	t.Helper()
	cmd := exec.Command("node", append([]string{"../../poise/cli.mjs", "--json"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want {
		t.Fatalf("%v: %v %s", args, err, stderr.String())
	}
	if err = json.Unmarshal(out, dest); err != nil {
		t.Fatal(err)
	}
}

func TestGraphParity(t *testing.T) {
	for _, name := range []string{"hotel", "anchors", "journeys", "chat"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join("../../poise/example", name)
			var keys Inputs
			got, err := inspect(dir, &keys)
			if err != nil {
				t.Fatal(err)
			}
			var indexed struct{ EvidenceKeys Inputs }
			reference(t, 0, &indexed, "inspect", dir)
			if !reflect.DeepEqual(keys, indexed.EvidenceKeys) {
				t.Fatalf("evidence keys differ for %s", name)
			}
			// Compare the complete syntax-enriched graph to the pre-migration JS reader.
			var want Graph
			cmd := exec.Command("node", "../../poise/inspect.mjs", dir)
			raw, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			var original, current object
			reference(t, 0, &current, "inspect", dir)
			if err := json.Unmarshal(raw, &original); err != nil || !reflect.DeepEqual(original, current) {
				t.Fatalf("full graph differs from JavaScript reader for %s: %v", name, err)
			}
			if err := json.Unmarshal(raw, &want); err != nil {
				t.Fatal(err)
			}
			want.Schema = 1
			// Bare Inspect omits optional language discovery metadata.
			for _, j := range want.Journeys {
				for i := range j.Outcomes {
					o := &j.Outcomes[i]
					o.Line, o.Column = 0, 0
					o.Site, o.TestBinding, o.Review, o.Locations = "", "", "", nil
				}
			}
			for key, loc := range want.Locations {
				if got.Locations[key].Line == 0 {
					loc.Line = 0
					want.Locations[key] = loc
				}
			}
			a, b := reflect.ValueOf(got), reflect.ValueOf(want)
			for i := range a.NumField() {
				if !reflect.DeepEqual(a.Field(i).Interface(), b.Field(i).Interface()) {
					t.Errorf("%s differs from the reference CLI", a.Type().Field(i).Name)
				}
			}
		})
	}
}

func TestReplayParity(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../poise/example/journeys")); err != nil {
		t.Fatal(err)
	}
	for _, exit := range []int{0, 1} {
		if exit == 1 {
			const file = "tests/trips.test.mjs"
			old, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil {
				t.Fatal(err)
			}
			before, after := []byte("previous,'Maya'),333"), []byte("previous,'Maya'),334")
			put(t, dir, file, string(bytes.Replace(old, before, after, 1)))
		}
		var want Result
		reference(t, exit, &want, "check", "--save", dir)
		e, err := LastEvidence(dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Replay(inspectOK(t, dir), e)
		if err != nil || got.Passed != want.Passed || !reflect.DeepEqual(got.Summary, want.Summary) {
			t.Fatal(got, want, err)
		}
		if exit == 1 && (len(got.Diagnostics) != 1 || got.Diagnostics[0].Key != "trips/history") {
			t.Fatal(got)
		}
	}
}
