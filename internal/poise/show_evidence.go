package poise

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type savedView struct {
	metadata       object
	dir, base      string
	match, state   string
	overall        *bool
	current        Inputs
	report         Report
	results        map[string]Execution
	impact         *Impact
	fresh, expired bool
}

func (c *checkout) savedFile(opt ShowOptions) ([]byte, string, error) {
	if opt.Last {
		local := checkout{root: c.root, files: map[string]string{}}
		raw, err := local.read(lastFile)
		if errors.Is(err, fs.ErrNotExist) {
			err = errors.New("no local results. Run poise check --save first")
		}
		return raw, filepath.Join(c.root.Name(), lastFile), err
	}
	file := opt.Run
	if !filepath.IsAbs(file) {
		file = filepath.Join(c.root.Name(), file)
	}
	raw, err := os.ReadFile(file)
	return raw, file, err
}

func (c *checkout) savedView(opt ShowOptions, g Graph, key string) (*savedView, error) {
	v := &savedView{state: "not supplied", dir: c.root.Name(), current: *c.inputs, results: map[string]Execution{}}
	if !opt.Last && opt.Run == "" {
		return v, nil
	}
	raw, file, err := c.savedFile(opt)
	if err != nil {
		return nil, err
	}
	v.base = filepath.Dir(file)
	return v.loadSaved(raw, g, key)
}

func (v *savedView) loadSaved(raw []byte, g Graph, key string) (*savedView, error) {
	var saved struct {
		Report
		Overall *bool  `json:"passed"`
		Key     string `json:"evidenceKey"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, err
	}
	if saved.Incomplete {
		return nil, errors.New("the saved check did not finish. Rerun poise check --save")
	}
	if saved.Snapshots == nil || saved.Runs == nil {
		return nil, errors.New("expected a saved poise check --json report")
	}
	v.report = saved.Report
	v.match = v.compare(g, key, saved.Key)
	if v.match == "" {
		v.state = "stale"
		return v, nil
	}
	for _, r := range saved.Runs {
		if r.Key == "" || r.Passed == nil || v.results[r.Key].Passed != nil {
			return nil, errors.New("invalid or duplicate check result")
		}
		v.results[r.Key] = r
	}
	v.state = "matching"
	if err := json.Unmarshal(raw, &v.metadata); err != nil {
		return nil, err
	}
	v.impact = coverageChanges(v.current.Watched, v.report)
	if v.match != "scoped" && v.impact == nil {
		v.overall = saved.Overall
	}
	return v, nil
}

func (v *savedView) compare(g Graph, current, prior string) string {
	old := v.report
	if len(g.Snapshots) != len(old.Snapshots) {
		return ""
	}
	for repo := range g.Snapshots {
		if _, ok := old.Snapshots[repo]; !ok {
			return ""
		}
	}
	if maps.Equal(g.Snapshots, old.Snapshots) {
		return "exact"
	}
	if current != "" && current == prior {
		return "equivalent"
	}
	if old.Inputs.Version == 1 && old.Inputs.Declared == v.current.Declared && old.Inputs.Targets != nil {
		return "scoped"
	}
	return ""
}

func (v *savedView) stale(target, key string) bool {
	if v.state == "stale" {
		return true
	}
	if v.impact != nil && (v.impact.Fallback != "" || len(v.impact.Affected[target]) != 0) {
		return true
	}
	if v.match != "scoped" {
		return false
	}
	return v.current.Targets[key] == "" || v.current.Targets[key] != v.report.Inputs.Targets[key]
}

func (v *savedView) track(expired bool) {
	v.expired = v.expired || expired
	v.fresh = v.fresh || !expired
}

func (v *savedView) stateLabel() string {
	if v.match == "scoped" && v.expired {
		if v.fresh {
			return "partial"
		}
		return "stale"
	}
	return v.state
}

func (v *savedView) clip(key string) any {
	file := v.report.Clips[key]
	if !slices.Contains([]string{".mov", ".webm", ".mp4"}, strings.ToLower(filepath.Ext(file))) {
		return nil
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(v.base, file)
	}
	dest, err := filepath.EvalSymlinks(file)
	if err != nil {
		return nil
	}
	name, err := filepath.Rel(v.dir, dest)
	if err != nil || !filepath.IsLocal(name) {
		return nil
	}
	if stat, e := os.Stat(dest); e != nil || !stat.Mode().IsRegular() {
		return nil
	}
	return filepath.ToSlash(name)
}

func (v *savedView) decorate(row object, key string, journey bool) {
	status, failure, stale := "result", "failure", "stale"
	if journey {
		status, failure, stale = "journeyResult", "journeyFailure", "journeyStale"
		row["recording"] = nil
	}
	expired := v.stale(key, key)
	v.track(expired)
	row[status], row[failure], row[stale] = nil, nil, expired
	r, ok := v.results[key]
	if !ok || expired {
		return
	}
	if *r.Passed {
		row[status] = "passed"
	} else {
		row[status] = "failed"
		if r.Detail != "" {
			row[failure] = r.Detail
		}
	}
	if r.ReusedFrom != "" {
		row["reusedFrom"] = r.ReusedFrom
	}
	if journey {
		row["recording"] = v.clip(key)
	}
}

func (o Outcome) showLocation(row object, review bool) {
	if o.Line > 0 && !review {
		row["line"] = o.Line
		if o.EndLine > 0 {
			row["endLine"] = o.EndLine
		}
		if len(o.Locations) > 0 {
			row["locations"] = o.Locations
		}
	}
}

func (v *savedView) outcome(journey, rule string, o Outcome, review bool) object {
	expired := v.stale(journey, canonical([]string{journey, o.ID, rule}))
	v.track(expired)
	row := object{"id": o.ID, "name": o.Name, "status": nil, "stale": expired, "expected": o.Occurrences}
	o.showLocation(row, review)
	result, ok := v.results[journey]
	if ok && !expired {
		row["status"] = "incomplete"
		var hits []Observation
		for _, hit := range result.Outcomes {
			if hit.ID == o.ID {
				hits = append(hits, hit)
			}
		}
		if len(hits) == 1 {
			hits[0].showResult(row, o, review)
		}
	}
	if review {
		row["status"] = "review"
	}
	return row
}

func (h Observation) showResult(row object, o Outcome, review bool) {
	row["observed"] = h.Observed
	if !review && h.Comparison != nil && h.validComparison() {
		row["comparison"] = asObject(h.Comparison)
	}
	if h.Status == "failed" || h.Status == "passed" && h.Observed == o.Occurrences {
		row["status"] = h.Status
	}
}
