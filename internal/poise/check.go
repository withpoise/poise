package poise

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Adapter executes the requested targets in a trusted working directory.
// Verdicts are computed in Replay, never taken from the adapter.
type Adapter func(context.Context, Request) (Response, error)

type Request struct {
	Schema    int               `json:"schema"`
	Snapshots map[string]string `json:"snapshots"`
	Checks    []Check           `json:"checks"`
	Journeys  []Journey         `json:"journeys"`
}

type Response struct {
	Schema int               `json:"schema"`
	Runs   []Execution       `json:"runs"`
	Clips  map[string]string `json:"clips,omitempty"`
}

type Coverage struct {
	Files []string `json:"files"`
}

type Inputs struct {
	Version  int               `json:"version"`
	Targets  map[string]string `json:"entries"`
	Declared string            `json:"context"`
	Watched  *inventory        `json:"coverage,omitempty"`
}

type Selection struct {
	Run      []string `json:"run"`
	Reuse    []string `json:"reuse"`
	Reason   string   `json:"reason,omitempty"`
	Coverage *Impact  `json:"coverage,omitempty"`
}

type Report struct {
	Result
	Incomplete bool              `json:"incomplete,omitempty"`
	ID         string            `json:"id,omitempty"`
	Snapshots  map[string]string `json:"snapshots"`
	Runs       []Execution       `json:"runs"`
	Clips      map[string]string `json:"clips,omitempty"`
	Review     []string          `json:"review,omitempty"`
	Selection  *Selection        `json:"selection,omitempty"`
	Inputs     Inputs            `json:"evidenceKeys"`
	Identity   string            `json:"nativeAdapter"`
	Digest     string            `json:"nativeDigest"`
}

type Options struct {
	Adapter  Adapter
	Identity string
	Affected bool
	DryRun   bool
	Previous *Report
	Refresh  []string
	Save     bool
}

// RunCheck executes a complete matrix. Reuse is opt-in. The source inventory
// is rebuilt after execution so edits during a run cannot grant a pass.
func RunCheck(ctx context.Context, dir string, opt Options) (Report, error) {
	var r Report
	g, err := inspect(dir, &r.Inputs)
	if err != nil {
		return Report{}, err
	}
	if err = (Evidence{}).validateScope(g); err != nil {
		return Report{}, err
	}
	r.Identity = opt.Identity
	r.Snapshots = g.Snapshots
	req := Request{1, g.Snapshots, g.Checks, g.Journeys}
	if opt.Affected {
		r.selectRuns(dir, &req, opt)
	}
	if opt.DryRun {
		if !opt.Affected || opt.Save {
			return Report{}, fmt.Errorf("preview requires --affected without --save")
		}
		return r, nil
	}
	if opt.Adapter == nil || opt.Identity == "" {
		return Report{}, fmt.Errorf("supply a trusted executable adapter")
	}
	if opt.Save {
		save, e := beginSave(dir, &r)
		if e != nil {
			return Report{}, e
		}
		defer save.close()
		if err = r.execute(ctx, dir, g, req, opt.Adapter); err != nil {
			return Report{}, err
		}
		if err = save.finish(r); err != nil {
			return Report{}, err
		}
	} else if err = r.execute(ctx, dir, g, req, opt.Adapter); err != nil {
		return Report{}, err
	}
	return r, nil
}

func (r *Report) execute(ctx context.Context, dir string, g Graph, req Request, adapter Adapter) error {
	if len(req.Checks)+len(req.Journeys) > 0 {
		resp, err := adapter(ctx, req)
		if err != nil {
			return err
		}
		if err = r.accept(dir, req, resp); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	after, err := Inspect(dir)
	if err != nil {
		return err
	}
	if !maps.Equal(g.Snapshots, after.Snapshots) {
		return fmt.Errorf("inputs changed during verification")
	}
	slices.SortFunc(r.Runs, func(a, b Execution) int { return strings.Compare(a.Key, b.Key) })
	if err = r.validateCoverage(); err != nil {
		return err
	}
	r.Result, err = Replay(g, Evidence{Snapshots: r.Snapshots, Runs: r.Runs})
	if err != nil {
		return err
	}
	for _, d := range r.Diagnostics {
		if d.Kind == "rule" {
			r.Review = append(r.Review, d.Key)
		}
	}
	if inv := r.Inputs.Watched; inv != nil {
		inv.Digest = inv.checksum(r.Runs)
	}
	r.Digest = r.checksum()
	return nil
}

func (r *Report) accept(dir string, req Request, resp Response) error {
	if resp.Schema != 1 {
		return fmt.Errorf("expected adapter response schema 1")
	}
	names := map[string]string{}
	for _, c := range req.Checks {
		names[c.Key] = c.Test.Name
	}
	for _, j := range req.Journeys {
		names[j.Key] = j.Test.Name
	}
	for _, row := range resp.Runs {
		name, ok := names[row.Key]
		if !ok || row.Passed == nil || row.ReusedFrom != "" || (row.Name != "" && name != row.Name) {
			return fmt.Errorf("invalid, duplicate or unrequested execution %q", row.Key)
		}
		delete(names, row.Key)
		row.Name = name
		r.Runs = append(r.Runs, row)
	}
	if len(names) != 0 {
		return fmt.Errorf("missing executions: %v", slices.Sorted(maps.Keys(names)))
	}
	for _, key := range slices.Sorted(maps.Keys(resp.Clips)) {
		if !slices.ContainsFunc(req.Journeys, func(j Journey) bool { return j.Key == key }) {
			return fmt.Errorf("unexpected recording for %s", key)
		}
		file, err := localVideo(dir, resp.Clips[key])
		if err != nil {
			return err
		}
		if r.Clips == nil {
			r.Clips = map[string]string{}
		}
		r.Clips[key] = file
	}
	return nil
}

func localVideo(dir, name string) (string, error) {
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(root, name)
	}
	file, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, file)
	if err != nil || !filepath.IsLocal(rel) || !slices.Contains([]string{".webm", ".mov", ".mp4"}, filepath.Ext(file)) {
		return "", fmt.Errorf("expected a recording within the project")
	}
	stat, err := os.Stat(file)
	if err != nil || !stat.Mode().IsRegular() {
		return "", fmt.Errorf("invalid recording %s", rel)
	}
	return file, nil
}

func (r Report) checksum() string {
	// The hosting CLI can relocate clips, add a local ID and apply stricter
	// approval gates. Only the execution inputs and observations grant reuse.
	return fingerprint([]any{r.Identity, r.Inputs, r.Snapshots, r.Runs})
}

func (r *Report) validateCoverage() error {
	inv := r.Inputs.Watched
	for _, row := range r.Runs {
		var roots []string
		if inv != nil {
			roots = inv.Targets[row.Key]
		}
		if row.Coverage == nil && (len(roots) == 0 || row.Passed != nil && !*row.Passed) {
			continue
		}
		if row.Coverage == nil || len(row.Coverage.Files) == 0 {
			return fmt.Errorf("missing coverage for %s", row.Key)
		}
		seen := map[string]bool{}
		for _, file := range row.Coverage.Files {
			inside := slices.ContainsFunc(roots, func(root string) bool { return strings.HasPrefix(file, root+"/") })
			if !inside || inv.Files[file] == "" || seen[file] {
				return fmt.Errorf("invalid coverage for %s", row.Key)
			}
			seen[file] = true
		}
		slices.Sort(row.Coverage.Files)
	}
	return nil
}
