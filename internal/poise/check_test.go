package poise

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func adapter(_ context.Context, req Request) (Response, error) {
	pass := true
	result := Response{Schema: 1}
	for _, check := range req.Checks {
		result.Runs = append(result.Runs, Execution{Key: check.Key, Passed: &pass})
	}
	for _, j := range req.Journeys {
		row := Execution{Key: j.Key, Passed: &pass, Coverage: &Coverage{[]string{"src/watched.js"}}}
		row.Outcomes = []Observation{{ID: "first", Status: "passed", Observed: 2}}
		result.Runs = append(result.Runs, row)
	}
	return result, nil
}

func TestRunAndSelect(t *testing.T) {
	dir := project(t)
	put(t, dir, "src/watched.js", "before")
	put(t, dir, "src/unknown.js", "unchanged")
	opt := Options{Identity: "one", Adapter: adapter, Save: true}
	check := func() Report {
		t.Helper()
		r, e := RunCheck(t.Context(), dir, opt)
		if e != nil || !r.Passed {
			t.Fatal(e, r.Diagnostics)
		}
		return r
	}
	base := check()
	opt.Affected = true
	opt.Adapter = func(context.Context, Request) (Response, error) {
		t.Fatal("unexpected execution")
		return Response{}, nil
	}
	if r := check(); len(r.Selection.Reuse) != 2 || r.Runs[0].ReusedFrom != base.ID {
		t.Fatal(r.Selection)
	}
	put(t, dir, "src/watched.js", "after")
	opt.Save = false
	opt.DryRun = true
	r, e := RunCheck(t.Context(), dir, opt)
	if e != nil || !slices.Equal(r.Selection.Run, []string{"demo/browse"}) {
		t.Fatal(e, r.Selection)
	}
	opt.DryRun = false
	opt.Save = true
	opt.Adapter = adapter
	if r = check(); len(r.Selection.Run) != 1 || len(r.Selection.Reuse) != 1 {
		t.Fatal(r.Selection)
	}
	put(t, dir, "src/unknown.js", "unseen edit")
	if r = check(); len(r.Selection.Run) != 2 || r.Selection.Reason == "" {
		t.Fatal(r.Selection)
	}
	opt.Identity = "two"
	if r = check(); len(r.Selection.Run) != 2 {
		t.Fatal(r.Selection)
	}
	put(t, dir, lastFile, "{")
	if r = check(); len(r.Selection.Run) != 2 {
		t.Fatal(r.Selection)
	}
	put(t, dir, "rules.md", "Descending. <!--p:order-->")
	r, e = RunCheck(t.Context(), dir, opt)
	if e != nil || r.Passed || len(r.Selection.Run) != 2 || len(r.Review) != 1 {
		t.Fatal(e, r)
	}
}

func TestMissingImplementationDoesNotHidePassingJourneys(t *testing.T) {
	dir := project(t)
	put(t, dir, "src/watched.js", "input")
	g := inspectOK(t, dir)
	g.Edges = slices.DeleteFunc(g.Edges, func(edge [3]string) bool { return edge[1] == "implements" })
	r, err := Replay(g, sample(g))
	if err != nil || r.Passed || r.Summary.Journeys.Passed != 1 || r.Diagnostics[0].Kind != "linkage" {
		t.Fatal(r, err)
	}
}

func TestRejectBadAdapters(t *testing.T) {
	dir := project(t)
	put(t, dir, "src/watched.js", "input")
	for name, edit := range map[string]func(*Response){
		"version":   func(r *Response) { r.Schema = 2 },
		"missing":   func(r *Response) { r.Runs = r.Runs[:1] },
		"duplicate": func(r *Response) { r.Runs = append(r.Runs, r.Runs[0]) },
		"target":    func(r *Response) { r.Runs[0].Key = "missing" },
		"verdict":   func(r *Response) { r.Runs[0].Passed = nil },
		"coverage":  func(r *Response) { r.Runs[1].Coverage = nil },
		"outside":   func(r *Response) { r.Runs[1].Coverage.Files = []string{"../other"} },
		"recording": func(r *Response) { r.Clips = map[string]string{"demo/browse": "../other.webm"} },
		"reuse":     func(r *Response) { r.Runs[0].ReusedFrom = "earlier" },
	} {
		t.Run(name, func(t *testing.T) {
			opt := Options{Identity: "one", Save: true}
			opt.Adapter = func(ctx context.Context, req Request) (Response, error) {
				r, err := adapter(ctx, req)
				edit(&r)
				return r, err
			}
			if _, err := RunCheck(t.Context(), dir, opt); err == nil {
				t.Fatal("invalid result accepted")
			}
			if e, err := LastEvidence(dir); err != nil || !e.Incomplete {
				t.Fatal(e, err)
			}
		})
	}
}

func TestFailedAndInterruptedChecks(t *testing.T) {
	dir := project(t)
	put(t, dir, "src/watched.js", "input")
	opt := Options{Save: true, Identity: "one"}
	opt.Adapter = func(ctx context.Context, req Request) (Response, error) {
		r, err := adapter(ctx, req)
		r.Runs[1].Outcomes[0].Status = "failed"
		return r, err
	}
	r, err := RunCheck(t.Context(), dir, opt)
	if err != nil || r.Passed || r.Diagnostics[0].Reason != "failed" {
		t.Fatal(r, err)
	}
	opt.Adapter = func(ctx context.Context, req Request) (Response, error) {
		put(t, dir, "src/watched.js", "edited")
		return adapter(ctx, req)
	}
	if _, err = RunCheck(t.Context(), dir, opt); err == nil {
		t.Fatal("accepted edit during execution")
	}
	opt.Adapter = func(context.Context, Request) (Response, error) { return Response{}, errors.New("crash") }
	if _, err = RunCheck(t.Context(), dir, opt); err == nil {
		t.Fatal("accepted adapter crash")
	}
	if e, readErr := LastEvidence(dir); readErr != nil || !e.Incomplete {
		t.Fatal(e, readErr)
	}
	other := project(t)
	if err = os.Symlink(t.TempDir(), filepath.Join(other, ".poise/.local")); err != nil {
		t.Fatal(err)
	}
	opt.Adapter = adapter
	if _, err = RunCheck(t.Context(), other, opt); err == nil {
		t.Fatal("followed local cache symlink")
	}
}
