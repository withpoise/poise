package poise

import (
	"slices"
	"strings"
)

type coverageIndex struct {
	*reader
	rows           map[string]object
	declared, hits map[string][]string
	journeys       []object
	summary        object
}

func (v *savedView) status(key string) string {
	if v.stale(key, key) {
		return "stale"
	}
	row, ok := v.results[key]
	if !ok {
		return "not run"
	}
	if *row.Passed {
		return "passed"
	}
	return "failed"
}

func (w *workspace) coverage(r *reader) *coverageIndex {
	c := &coverageIndex{
		reader: r, rows: map[string]object{}, declared: map[string][]string{}, hits: map[string][]string{},
		journeys: []object{}, summary: object{"rules": len(r.Rules), "runtime": nil},
	}
	for _, rule := range r.Rules {
		k := rule.Key
		row := r.locate(k)
		row["text"], row["review"] = rule.Text, rule.Review
		code := r.related(k, "implements")
		for _, loc := range code {
			path := field(loc, "path")
			c.declared[path] = append(c.declared[path], k)
		}
		row["declared"], row["checks"], row["outcomes"], row["relatedJourneys"] = code, []object{}, []object{},
			[]string{}
		c.rows[k] = row
	}
	for _, check := range r.Checks {
		row := c.rows[check.Rule]
		test := r.locate(check.Key)
		test["required"], test["status"] = check.Required, r.status(check.Key)
		row["checks"] = append(entries(row["checks"]), test)
	}
	lines := map[string]any{}
	for _, j := range objects(w.facts.Graph, "journeys") {
		for _, o := range objects(j, "outcomes") {
			lines[field(j, "key")+"/"+field(o, "id")] = o["line"]
		}
	}
	for _, j := range r.Journeys {
		c.addJourney(j, lines)
	}
	c.summarize()
	return c
}

func (c *coverageIndex) addJourney(j Journey, lines map[string]any) {
	mapped := map[string]bool{}
	for _, o := range j.Outcomes {
		for _, rule := range o.Rules {
			mapped[rule] = true
			row := c.rows[rule]
			item := c.outcome(j.Key, rule, o, slices.Contains(c.review[j.Key], o.ID))
			item["journey"], item["step"] = j.Key, o.Step
			if line := lines[j.Key+"/"+o.ID]; line != nil {
				item["line"] = line
			}
			if item["status"] == nil {
				item["status"] = "not run"
				if truth(item["stale"]) {
					item["status"] = "stale"
				}
			}
			row["outcomes"] = append(entries(row["outcomes"]), item)
		}
	}
	c.addRelated(j, mapped)
	verdict := c.status(j.Key)
	row := object{
		"key": j.Key, "name": j.Name, "status": verdict, "test": c.Locations[j.Key],
		"mappedRules": keys(mapped), "files": nil,
	}
	inventory := c.current.Watched
	cov := c.results[j.Key].Coverage
	if inventory != nil && inventory.Targets[j.Key] != nil && verdict != "stale" && cov != nil {
		files := sorted(slices.Clone(cov.Files))
		row["files"] = files
		for _, path := range files {
			c.hits[path] = append(c.hits[path], j.Key)
		}
	}
	c.journeys = append(c.journeys, row)
}

func (c *coverageIndex) summarize() {
	counts := map[string]int{"passingCheck": 0, "passingOutcome": 0, "anyPassing": 0, "withGaps": 0}
	for _, r := range c.rows {
		gaps := passingCounts(r, counts)
		r["hasPassingEvidence"] = truth(r["passingCheck"]) || truth(r["passingOutcome"])
		if truth(r["hasPassingEvidence"]) {
			counts["anyPassing"]++
		}
		gaps = unique(gaps)
		if truth(r["review"]) && !slices.Contains(gaps, "review") {
			gaps = append(gaps, "review")
		}
		if len(entries(r["checks"]))+len(entries(r["outcomes"])) == 0 {
			gaps = append(gaps, "unlinked")
		}
		if len(gaps) > 0 {
			counts["withGaps"]++
		}
		r["gaps"] = gaps
	}
	for k, n := range counts {
		c.summary[k] = n
	}
	if inv := c.current.Watched; inv != nil {
		c.summary["runtime"] = c.runtime(inv)
	}
}

func (c *coverageIndex) runtime(inv *inventory) object {
	var roots []string
	var measured, shared int
	for _, dirs := range inv.Targets {
		roots = append(roots, dirs...)
	}
	for _, j := range c.journeys {
		if j["files"] != nil {
			measured++
		}
	}
	for _, hit := range c.hits {
		if len(hit) > 1 {
			shared++
		}
	}
	result := object{
		"roots": unique(roots), "targeted": len(inv.Targets), "reported": measured, "watched": len(inv.Files),
		"shared": shared, "observed": nil, "fallback": nil,
	}
	if measured > 0 {
		result["observed"] = len(c.hits)
	}
	if c.impact != nil {
		result["fallback"] = nullable(c.impact.Fallback)
	}
	return result
}

func (c *coverageIndex) file(path string) object {
	state := "outside scope"
	if inv := c.current.Watched; inv != nil && inv.Files[path] != "" {
		state = "not observed"
		for _, j := range c.journeys {
			dirs := inv.Targets[field(j, "key")]
			if j["files"] == nil && slices.ContainsFunc(dirs, func(d string) bool {
				return strings.HasPrefix(path,
					d+"/")
			}) {
				state = "unknown"
			}
		}
		if len(c.hits[path]) > 0 {
			state = "observed"
		}
	}
	return object{
		"path": path, "state": state, "declaredRules": unique(c.declared[path]),
		"observedBy": sorted(c.hits[path]),
	}
}

func (c *coverageIndex) filter(f flags) object {
	rule, file := f.one("rule"), f.one("file")
	require(rule == "" || file == "", "choose --file or --rule")
	var focus any
	paths := keys(c.declared)
	selected := map[string]bool{}
	switch {
	case rule != "":
		if !strings.Contains(rule, "/") {
			rule = c.prefix + rule
		}
		require(c.rows[rule] != nil, "Unknown rule %s", rule)
		selected[rule] = true
		focus = object{"rule": rule}
		paths = nil
		for _, s := range entries(c.rows[rule]["declared"]) {
			paths = append(paths, field(s, "path"))
		}
	case file != "":
		file = take(projectPath(file))
		paths = []string{file}
		focus = object{"file": file}
		for _, id := range c.declared[file] {
			selected[id] = true
		}
	default:
		if c.current.Watched != nil {
			paths = append(paths, keys(c.current.Watched.Files)...)
		}
		for k := range c.rows {
			selected[k] = true
		}
	}
	journeys, paths := c.selectJourneys(rule, file, paths, selected)
	files, rules := []object{}, []object{}
	for _, p := range unique(paths) {
		files = append(files, c.file(p))
	}
	for _, k := range keys(selected) {
		rules = append(rules, c.rows[k])
	}
	state := c.match
	if state == "" {
		state = c.state
	}
	return object{
		"schema": 1, "scope": "project", "summary": c.summary, "overall": c.overall, "focus": focus,
		"evidence": state, "rules": rules, "journeys": journeys, "files": files,
	}
}

func (c *coverageIndex) addRelated(j Journey, mapped map[string]bool) {
	for k, row := range c.rows {
		related := slices.ContainsFunc(c.links[k]["relatesTo"],
			func(step string) bool { return slices.Contains(j.Steps, step) })
		if !mapped[k] && related {
			row["relatedJourneys"] = append(stringList(row["relatedJourneys"]), j.Key)
		}
	}
}

func passingCounts(r object, counts map[string]int) []string {
	gaps := []string{}
	for _, k := range []string{"checks", "outcomes"} {
		key := "passingCheck"
		if k == "outcomes" {
			key = "passingOutcome"
		}
		r[key] = false
		for _, item := range entries(r[k]) {
			status := field(item, "status")
			if status == "passed" {
				r[key] = true
			} else {
				gaps = append(gaps, status)
			}
		}
		if truth(r[key]) {
			counts[key]++
		}
	}
	return gaps
}

func (c *coverageIndex) selectJourneys(rule, file string, paths []string, selected map[string]bool) ([]object,
	[]string,
) {
	journeys := []object{}
	for _, j := range c.journeys {
		k := field(j, "key")
		mapped := stringList(j["mappedRules"])
		if file != "" {
			if !slices.Contains(c.hits[file], k) {
				continue
			}
			for _, id := range mapped {
				selected[id] = true
			}
		}
		if rule != "" {
			if slices.Contains(mapped, rule) {
				paths = append(paths, stringList(j["files"])...)
			} else if !slices.Contains(stringList(c.rows[rule]["relatedJourneys"]), k) {
				continue
			}
		}
		journeys = append(journeys, j)
	}
	return journeys, paths
}
