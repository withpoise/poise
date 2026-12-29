package poise

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRetryFailedTargetsAndIncompleteObservations(t *testing.T) {
	for _, fail := range []string{"check", "journey", "count", "missing", "status"} {
		t.Run(fail, func(t *testing.T) {
			dir := project(t)
			put(t, dir, "src/watched.js", "observed")
			opt := Options{Identity: "adapter", Save: true}
			opt.Adapter = func(ctx context.Context, req Request) (Response, error) {
				resp, err := adapter(ctx, req)
				failed := false
				switch fail {
				case "check":
					resp.Runs[0].Passed = &failed
				case "journey":
					resp.Runs[1].Passed = &failed
				case "count":
					resp.Runs[1].Outcomes[0].Observed--
				case "missing":
					resp.Runs[1].Outcomes = nil
				case "status":
					resp.Runs[1].Outcomes[0].Status = "failed"
				}
				return resp, err
			}
			first, err := RunCheck(t.Context(), dir, opt)
			if err != nil || first.Passed {
				t.Fatal(first, err)
			}
			want := "demo/browse"
			if fail == "check" {
				want = "demo/unit"
			}
			opt.Affected = true
			opt.Adapter = adapter
			next, err := RunCheck(t.Context(), dir, opt)
			if err != nil || !next.Passed || !slices.Equal(next.Selection.Run, []string{want}) {
				t.Fatal(next, err)
			}
			for _, row := range next.Runs {
				if row.Key != want && row.ReusedFrom != first.ID {
					t.Fatal(row)
				}
			}
			opt.Save = false
			opt.DryRun = true
			plan, err := RunCheck(t.Context(), dir, opt)
			if err != nil || len(plan.Selection.Run) != 0 {
				t.Fatal(plan, err)
			}
		})
	}
}

func TestSelectionHonoursSemanticMovesAndCallerInvalidation(t *testing.T) {
	dir := project(t)
	put(t, dir, "src/watched.js", "observed")
	base, err := RunCheck(t.Context(), dir, Options{Identity: "adapter", Save: true, Adapter: adapter})
	if err != nil || !base.Passed {
		t.Fatal(base, err)
	}
	opt := Options{Identity: "adapter", Previous: &base, Affected: true, DryRun: true}
	plan := func(want ...string) {
		t.Helper()
		report, e := RunCheck(t.Context(), dir, opt)
		if e != nil || !slices.Equal(report.Selection.Run, want) {
			t.Fatal(report.Selection, e, want)
		}
	}
	path := filepath.Join(dir, ".poise/links")
	if err = os.Rename(filepath.Join(path, "rules.json"), filepath.Join(path, "other.json")); err != nil {
		t.Fatal(err)
	}
	put(t, dir, "rules.md", "# Different heading\n\n"+ruleText+" <!--p:order-->\n")
	plan()
	opt.Refresh = []string{"demo/browse"}
	plan("demo/browse")
	opt.Refresh = nil
	put(t, dir, "src/watched.js", "edit")
	plan("demo/browse")
	put(t, dir, "src/extra.js", "unknown")
	plan("demo/unit", "demo/browse")
	if err = os.Remove(filepath.Join(dir, "src/extra.js")); err != nil {
		t.Fatal(err)
	}
	base.Runs[0].Name = "tampered"
	plan("demo/unit", "demo/browse")
}
