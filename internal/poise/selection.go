package poise

import (
	"maps"
	"os"
	"regexp"
	"slices"
)

type Impact struct {
	Fallback string              `json:"fallback,omitempty"`
	Files    []string            `json:"files,omitempty"`
	Affected map[string][]string `json:"affected,omitempty"`
}

func (inv inventory) checksum(rows []Execution) string {
	reports := []any{}
	for _, row := range rows {
		if len(inv.Targets[row.Key]) == 0 {
			continue
		}
		var files any
		if row.Coverage != nil {
			files = row.Coverage.Files
		}
		reports = append(reports, []any{row.Key, files})
	}
	return fingerprint([]any{inv.Targets, inv.Files, reports})
}

func coverageChanges(inv *inventory, old Report) *Impact {
	prior := old.Inputs.Watched
	if inv == nil && prior == nil {
		return nil
	}
	if inv == nil || prior == nil || !maps.EqualFunc(inv.Targets, prior.Targets, slices.Equal[[]string]) ||
		prior.Digest != prior.checksum(old.Runs) {
		return &Impact{Fallback: "missing or incompatible coverage baseline"}
	}
	changed := map[string]bool{}
	for name, v := range inv.Files {
		if prior.Files[name] != v {
			changed[name] = true
		}
	}
	for name := range prior.Files {
		if inv.Files[name] == "" {
			changed[name] = true
		}
	}
	if len(changed) == 0 {
		return nil
	}
	return runtimeHits(changed, old, prior)
}

func runtimeHits(changed map[string]bool, old Report, prior *inventory) *Impact {
	unknown := maps.Clone(changed)
	hits := map[string][]string{}
	for _, row := range old.Runs {
		if len(prior.Targets[row.Key]) == 0 {
			continue
		}
		if row.Coverage == nil {
			return &Impact{Fallback: "incomplete coverage baseline"}
		}
		for _, file := range row.Coverage.Files {
			if changed[file] {
				hits[row.Key] = append(hits[row.Key], file)
				delete(unknown, file)
			}
		}
	}
	if len(unknown) > 0 {
		return &Impact{Fallback: "unobserved source change", Files: slices.Sorted(maps.Keys(unknown))}
	}
	return &Impact{Affected: hits}
}

func previous(dir string) Report {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Report{}
	}
	defer func() { _ = root.Close() }()
	c := checkout{root: root, files: map[string]string{}}
	var old Report
	if err = c.decode(lastFile, &old); err != nil {
		return Report{}
	}
	return old
}

var runID = regexp.MustCompile("^run_[a-f0-9]+$")

func (r Report) baseline(dir string, opt Options) (Report, string) {
	var old Report
	if opt.Previous != nil {
		old = *opt.Previous
	} else {
		old = previous(dir)
	}
	if old.Incomplete || !runID.MatchString(old.ID) || old.Inputs.Version != 1 || old.Digest != old.checksum() {
		return Report{}, "no valid native run"
	}
	if r.Identity == "" || old.Identity != r.Identity || old.Inputs.Declared != r.Inputs.Declared {
		return Report{}, "declared inputs or adapter changed"
	}
	if old.validateCoverage() != nil {
		return Report{}, "invalid coverage"
	}
	return old, ""
}

func reusable(row Execution, target Target, outcomes []Outcome, current func(string) bool) bool {
	if row.Passed == nil || !*row.Passed || row.Name != target.Name || !current(row.Key) ||
		len(row.Outcomes) != len(outcomes) {
		return false
	}
	got := map[string]Observation{}
	for _, o := range row.Outcomes {
		got[o.ID] = o
	}
	for _, o := range outcomes {
		hit := got[o.ID]
		if hit.Status != "passed" || hit.Observed != o.Occurrences {
			return false
		}
		for _, rule := range o.Rules {
			if !current(canonical([]string{row.Key, o.ID, rule})) {
				return false
			}
		}
	}
	return true
}

func (r *Report) selectRuns(dir string, req *Request, opt Options) {
	old, reason := r.baseline(dir, opt)
	impact := coverageChanges(r.Inputs.Watched, old)
	sel := &Selection{Run: []string{}, Reuse: []string{}, Coverage: impact, Reason: reason}
	r.Selection = sel
	if impact != nil && impact.Fallback != "" {
		sel.Reason = impact.Fallback
	}
	rows := map[string]Execution{}
	for _, row := range old.Runs {
		rows[row.Key] = row
	}
	current := func(key string) bool {
		return r.Inputs.Targets[key] != "" && r.Inputs.Targets[key] == old.Inputs.Targets[key]
	}
	// If a selector is shared, all its consumers must see the same attempt.
	rerun := map[string]bool{}
	mark := func(key string, t Target, outcomes []Outcome) {
		if sel.Reason != "" || slices.Contains(opt.Refresh, key) || impact != nil && len(impact.Affected[key]) > 0 ||
			!reusable(rows[key], t, outcomes, current) {
			rerun[fingerprint(t)] = true
		}
	}
	for _, c := range req.Checks {
		mark(c.Key, c.Test, nil)
	}
	for _, j := range req.Journeys {
		mark(j.Key, j.Test, j.Outcomes)
	}
	reuse := func(key string, t Target) bool {
		if rerun[fingerprint(t)] {
			sel.Run = append(sel.Run, key)
			return false
		}
		sel.Reuse = append(sel.Reuse, key)
		r.reuse(dir, old, rows[key])
		return true
	}
	req.Checks = slices.DeleteFunc(slices.Clone(req.Checks), func(c Check) bool { return reuse(c.Key, c.Test) })
	req.Journeys = slices.DeleteFunc(slices.Clone(req.Journeys), func(j Journey) bool { return reuse(j.Key, j.Test) })
}

func (r *Report) reuse(dir string, old Report, row Execution) {
	if row.ReusedFrom == "" {
		row.ReusedFrom = old.ID
	}
	r.Runs = append(r.Runs, row)
	if old.Clips[row.Key] == "" {
		return
	}
	if file, err := localVideo(dir, old.Clips[row.Key]); err == nil {
		if r.Clips == nil {
			r.Clips = map[string]string{}
		}
		r.Clips[row.Key] = file
	}
}
