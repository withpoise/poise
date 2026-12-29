// Package poise plans checks, invokes adapters and evaluates execution evidence.
// Replay requires trusted runner input and does not grant approval.
package poise

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type Graph struct {
	Platforms []PlatformLink      `json:"platforms,omitempty"`
	Schema    int                 `json:"schema"`
	Snapshots map[string]string   `json:"snapshots"`
	Rules     []Rule              `json:"rules"`
	Checks    []Check             `json:"checks"`
	Journeys  []Journey           `json:"journeys"`
	Edges     [][3]string         `json:"edges"`
	Screens   []Screen            `json:"screens"`
	Locations map[string]Location `json:"locations"`
}

type Location struct {
	Path string `json:"path,omitempty"`
	Name string `json:"name,omitempty"`
	Line int    `json:"line,omitempty"`
}

type Rule struct {
	Key    string `json:"key"`
	Source string `json:"source"`
	Text   string `json:"text"`
	Inline bool   `json:"inline,omitempty"`
	Review bool   `json:"review"`
}

type Target struct {
	Runner string   `json:"runner"`
	Path   string   `json:"path"`
	Name   string   `json:"name"`
	Suite  []string `json:"suite,omitempty"`
}

type Check struct {
	Key      string `json:"key"`
	Rule     string `json:"rule"`
	Required bool   `json:"required"`
	Test     Target `json:"test"`
}

type Journey struct {
	Key      string    `json:"key"`
	Name     string    `json:"name"`
	Steps    []string  `json:"steps"`
	Outcomes []Outcome `json:"outcomes,omitempty"`
	Test     Target    `json:"test"`
}

type Outcome struct {
	EndLine     int              `json:"endLine,omitempty"`
	Line        int              `json:"line,omitempty"`
	Column      int              `json:"column,omitempty"`
	Site        string           `json:"site,omitempty"`
	TestBinding string           `json:"testBinding,omitempty"`
	Review      string           `json:"review,omitempty"`
	Locations   []map[string]int `json:"locations,omitempty"`
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Step        string           `json:"step,omitempty"`
	Rules       []string         `json:"rules"`
	Occurrences int              `json:"occurrences"`
	Fingerprint string           `json:"fingerprint,omitempty"`
	Observation string           `json:"observation,omitempty"`
	SourceCount int              `json:"sourceCount,omitempty"`
}

type Screen struct {
	Key    string  `json:"key"`
	Name   string  `json:"name"`
	Parent *string `json:"parent"`
	Design *string `json:"design"`
	Visits []Visit `json:"visits"`
}

type Visit struct {
	Step     string `json:"step"`
	Platform string `json:"platform"`
	Cue      string `json:"cue,omitempty"`
}

// Evidence deliberately excludes the producer's aggregate verdict and totals.
type Evidence struct {
	Snapshots  map[string]string `json:"snapshots"`
	Incomplete bool              `json:"incomplete"`
	Runs       []Execution       `json:"runs"`
	Comparison json.RawMessage   `json:"comparison,omitempty"`
	Decisions  json.RawMessage   `json:"decisions,omitempty"`
	Archives   json.RawMessage   `json:"archives,omitempty"`
}

type Execution struct {
	Name       string        `json:"name,omitempty"`
	Detail     string        `json:"detail,omitempty"`
	Coverage   *Coverage     `json:"coverage,omitempty"`
	ReusedFrom string        `json:"reusedFrom,omitempty"`
	Key        string        `json:"key"`
	Passed     *bool         `json:"passed"`
	Outcomes   []Observation `json:"outcomes"`
}

type Observation struct {
	ID         string               `json:"id"`
	Status     string               `json:"status"`
	Observed   int                  `json:"observed"`
	Comparison *AssertionComparison `json:"comparison,omitempty"`
}

// AssertionComparison is optional diagnostic evidence, never a second verdict.
// Pointers distinguish a missing operand from a measured zero.
type AssertionComparison struct {
	Expected  *float64 `json:"expected"`
	Actual    *float64 `json:"actual"`
	Operator  string   `json:"operator,omitempty"`
	Tolerance *float64 `json:"tolerance,omitempty"`
	Line      int      `json:"line,omitempty"`
}

func (o Observation) validComparison() bool {
	c := o.Comparison
	if c == nil {
		return true
	}
	if o.Status != "failed" || o.Observed < 1 || c.Expected == nil || c.Actual == nil || c.Line < 0 {
		return false
	}
	switch c.Operator {
	case "within":
		return c.Tolerance != nil && *c.Tolerance >= 0
	case "", "eq", "lt", "lte", "gt", "gte":
		return c.Tolerance == nil
	default:
		return false
	}
}

type Count struct {
	Passed int `json:"passed"`
	Total  int `json:"total"`
}

type Summary struct {
	Checks   Count  `json:"ruleChecks"`
	Journeys Count  `json:"journeys"`
	Outcomes *Count `json:"outcomes,omitempty"`
}

type Diagnostic struct {
	Kind   string   `json:"kind"`
	Key    string   `json:"key"`
	Reason string   `json:"reason"`
	Rules  []string `json:"rules,omitempty"`
}

type Result struct {
	Schema      int          `json:"schema"`
	Scope       string       `json:"scope"`
	Passed      bool         `json:"passed"`
	Summary     Summary      `json:"summary"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

func (r *Result) block(kind, key, reason string, rules ...string) {
	r.Diagnostics = append(r.Diagnostics, Diagnostic{kind, key, reason, rules})
}

func (r *Result) execution(runs map[string]Execution, key, kind string, c *Count) []Observation {
	c.Total++
	run, ok := runs[key]
	delete(runs, key)
	switch {
	case !ok || run.Passed == nil:
		r.block(kind, key, "missing")
	case !*run.Passed:
		r.block(kind, key, "failed")
	default:
		c.Passed++
	}
	return run.Outcomes
}

func (r *Result) outcomes(j Journey, rows []Observation) error {
	byID := map[string]Observation{}
	for _, o := range rows {
		if !o.validComparison() {
			return fmt.Errorf("invalid assertion comparison for %s/%s", j.Key, o.ID)
		}
		if _, ok := byID[o.ID]; ok || o.ID == "" || o.Observed < 0 {
			return fmt.Errorf("invalid or duplicate observation %q in %s", o.ID, j.Key)
		}
		byID[o.ID] = o
	}
	for _, o := range j.Outcomes {
		if r.Summary.Outcomes == nil {
			r.Summary.Outcomes = &Count{}
		}
		r.Summary.Outcomes.Total++
		got, ok := byID[o.ID]
		delete(byID, o.ID)
		reason := "incomplete"
		switch {
		case !ok:
			reason = "missing"
		case got.Status == "passed" && got.Observed == o.Occurrences:
			r.Summary.Outcomes.Passed++
			continue
		case got.Status == "failed" || got.Status == "review":
			reason = got.Status
		case got.Status != "incomplete" && got.Status != "passed":
			return fmt.Errorf("invalid status for %s/%s", j.Key, o.ID)
		}
		r.block("outcome", j.Key+"/"+o.ID, reason, o.Rules...)
	}
	if len(byID) > 0 {
		return fmt.Errorf("unexpected observations for %s", j.Key)
	}
	return nil
}

func (e Evidence) validateScope(g Graph) error {
	if e.Comparison != nil || e.Decisions != nil || e.Archives != nil {
		return fmt.Errorf("comparison and approval gates require the full CLI")
	}
	if len(g.Snapshots) != 1 || len(g.Checks)+len(g.Journeys) == 0 {
		return fmt.Errorf("expected a single project with executable evidence")
	}
	return nil
}

// Replay recomputes the execution and wording decision for a graph returned
// by Inspect. A stale snapshot invalidates this entire read-only replay.
func Replay(g Graph, e Evidence) (Result, error) {
	r := Result{Schema: 1, Scope: "execution-and-wording", Diagnostics: []Diagnostic{}}
	if err := e.validateScope(g); err != nil {
		return Result{}, err
	}
	return replay(g, e, r)
}

func replay(g Graph, e Evidence, r Result) (Result, error) {
	for repo, snapshot := range g.Snapshots {
		if e.Incomplete || snapshot == "" || len(e.Snapshots) != len(g.Snapshots) || e.Snapshots[repo] != snapshot {
			r.block("snapshot", repo, "stale or incomplete")
			return r, nil
		}
	}
	runs := map[string]Execution{}
	for _, row := range e.Runs {
		if _, ok := runs[row.Key]; ok {
			return Result{}, fmt.Errorf("duplicate execution %q", row.Key)
		}
		runs[row.Key] = row
	}
	r.checkRules(g)
	for _, c := range g.Checks {
		if len(r.execution(runs, c.Key, "check", &r.Summary.Checks)) != 0 {
			return Result{}, fmt.Errorf("unexpected observations for check %s", c.Key)
		}
	}
	for _, j := range g.Journeys {
		rows := r.execution(runs, j.Key, "journey", &r.Summary.Journeys)
		if err := r.outcomes(j, rows); err != nil {
			return Result{}, err
		}
	}
	if len(runs) > 0 {
		return Result{}, fmt.Errorf("unexpected execution in report")
	}
	r.Passed = len(r.Diagnostics) == 0
	return r, nil
}

func (r *Result) checkRules(g Graph) {
	implemented := map[string]bool{}
	for _, edge := range g.Edges {
		if edge[1] == "implements" {
			implemented[edge[2]] = true
		}
	}
	for _, rule := range g.Rules {
		if !implemented[rule.Key] {
			r.block("linkage", rule.Key, "missing implementation")
		}
		if rule.Review {
			r.block("rule", rule.Key, "wording changed")
		}
	}
}

func (g *Graph) sort() {
	slices.SortFunc(g.Rules, func(a, b Rule) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(g.Checks, func(a, b Check) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(g.Journeys, func(a, b Journey) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(g.Screens, func(a, b Screen) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(g.Edges, func(a, b [3]string) int { return slices.Compare(a[:], b[:]) })
}
