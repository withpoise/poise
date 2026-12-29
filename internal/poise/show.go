package poise

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const ShowUsage = "poise show [FILE.md] [--rule ID] [--expand] [--run FILE | --last] [--markdown | --json]"

type ShowOptions struct {
	File, Rule, Run string
	Last, Expand    bool
	Discover        Discovery
	Languages       LanguageLookup
}

type document struct {
	id    string
	Path  string `json:"path"`
	Rules int    `json:"rules"`
}

type reader struct {
	Graph
	*savedView
	prefix string
	review map[string][]string
	links  map[string]map[string][]string
	visits map[string][]object
}

func (r *reader) documents() []document {
	docs := []document{}
	counts := map[string]int{}
	for _, rule := range r.Rules {
		counts[rule.Source]++
	}
	for k, l := range r.Locations {
		if l.Path != "" && l.Name == "" {
			docs = append(docs, document{strings.TrimPrefix(k, r.prefix), l.Path, counts[l.Path]})
		}
	}
	slices.SortFunc(docs, func(a, b document) int { return strings.Compare(a.Path, b.Path) })
	return docs
}

func (r *reader) selectFile(opt ShowOptions, docs []document) (string, *Rule, error) {
	file := strings.TrimPrefix(opt.File, "./")
	var focus *Rule
	if opt.Rule != "" {
		for i, rule := range r.Rules {
			if rule.Key == opt.Rule || rule.Key == r.prefix+opt.Rule {
				focus = &r.Rules[i]
				break
			}
		}
		if focus == nil {
			return "", nil, errors.New("Unknown rule " + opt.Rule)
		}
		if file == "" {
			file = focus.Source
		}
	}
	if file == "" {
		if opt.Expand || opt.Last || opt.Run != "" {
			return "", nil, fmt.Errorf("%s", ShowUsage)
		}
		return "", nil, nil
	}
	return resolveFile(file, focus, docs)
}

func resolveFile(file string, focus *Rule, docs []document) (string, *Rule, error) {
	var matches []string
	for _, d := range docs {
		if d.Path == file {
			matches = []string{file}
			break
		}
		if !strings.Contains(file, "/") && (d.id == file || strings.TrimSuffix(path.Base(d.Path), ".md") == file) {
			matches = append(matches, d.Path)
		}
	}
	if len(matches) == 0 {
		return "", nil, errors.New("Unknown document " + file + ". Run poise show to list registered documents.")
	}
	if len(matches) > 1 {
		return "", nil, errors.New("ambiguous document. Use the full path")
	}
	if focus != nil && focus.Source != matches[0] {
		return "", nil, errors.New("Rule belongs to " + focus.Source)
	}
	return matches[0], focus, nil
}

func (r *reader) index() {
	r.links = map[string]map[string][]string{}
	for _, e := range r.Edges {
		a, rel, b := e[0], e[1], e[2]
		if rel == "references" || rel == "covers" {
			a, b = b, a
		}
		if r.links[b] == nil {
			r.links[b] = map[string][]string{}
		}
		r.links[b][rel] = append(r.links[b][rel], a)
	}
	r.visits = map[string][]object{}
	for _, s := range r.Screens {
		for _, v := range s.Visits {
			row := object{"key": s.Key, "name": s.Name, "platform": v.Platform, "design": s.Design}
			r.visits[v.Step] = append(r.visits[v.Step], row)
		}
	}
}

func (r *reader) locate(key string) object {
	l := r.Locations[key]
	row := object{"key": key}
	if l.Path != "" {
		row["path"] = l.Path
	}
	if l.Line > 0 {
		row["line"] = l.Line
	}
	if l.Name != "" {
		row["name"] = l.Name
	}
	return row
}

func (r *reader) related(id, rel string) []object {
	rows := []object{}
	for _, key := range r.links[id][rel] {
		row := r.locate(key)
		if rel == "verifies" {
			r.decorate(row, key, false)
		}
		rows = append(rows, row)
	}
	return rows
}

func (r *reader) steps(rule string) []object {
	steps := []object{}
	for _, j := range r.Journeys {
		for i, key := range j.Steps {
			if !slices.Contains(r.links[rule]["relatesTo"], key) {
				continue
			}
			outcomes := []object{}
			for _, o := range j.Outcomes {
				if o.Step == key && slices.Contains(o.Rules, rule) {
					outcomes = append(outcomes, r.outcome(j.Key, rule, o, slices.Contains(r.review[j.Key], o.ID)))
				}
			}
			screens := r.visits[key]
			if screens == nil {
				screens = []object{}
			}
			row := object{
				"journey": j.Key, "name": j.Name, "test": r.locate(j.Key), "step": key,
				"position": i + 1, "action": r.Locations[key].Name, "screens": screens, "outcomes": outcomes,
			}
			if check := r.links[key]["covers"]; len(check) > 0 {
				row["check"] = check[0]
			}
			r.decorate(row, j.Key, true)
			steps = append(steps, row)
		}
	}
	return steps
}

var tailMarker = regexp.MustCompile(`\s*<!--p:[a-z][a-z0-9_-]*-->\s*$`)

func (r *reader) render(file, text string, focus *Rule) object {
	r.index()
	lines := strings.Split(text, "\n")
	ends := map[int]int{}
	for _, p := range paragraphs("", text) {
		ends[p.line] = p.line + strings.Count(p.text, "\n")
	}
	rules := []object{}
	var selected *string
	ordered := slices.Clone(r.Rules)
	slices.SortStableFunc(ordered, func(a, b Rule) int {
		return cmp.Compare(r.Locations[a.Key].Line, r.Locations[b.Key].Line)
	})
	for _, rule := range ordered {
		k := rule.Key
		if rule.Source != file || focus != nil && k != focus.Key {
			continue
		}
		end := ends[r.Locations[k].Line]
		if rule.Inline {
			lines[end-1] = tailMarker.ReplaceAllString(lines[end-1], "")
		}
		row := r.locate(k)
		row["id"], row["text"] = strings.TrimPrefix(k, r.prefix), rule.Text
		row["endLine"], row["review"] = end, rule.Review
		row["features"], row["code"] = r.related(k, "groups"), r.related(k, "implements")
		row["checks"], row["references"] = r.related(k, "verifies"), r.related(k, "references")
		row["steps"] = r.steps(k)
		rules = append(rules, row)
	}
	text = strings.Join(lines, "\n")
	if focus != nil {
		selected, text = &focus.Key, focus.Text
	}
	var match *string
	if r.match != "" {
		match = &r.match
	}
	return object{
		"schema": 1, "path": file, "snapshots": r.Snapshots, "evidence": r.stateLabel(),
		"evidenceMatch": match, "overall": r.overall, "focus": selected, "text": text, "rules": rules,
	}
}

// Show reads a saved report only on request. Only registered documents can be displayed.
func Show(dir string, opt ShowOptions) (object, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	base, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	c := checkout{root: root, files: map[string]string{}, inputs: &Inputs{}}
	g, err := c.load()
	if err != nil {
		return nil, err
	}
	found, err := c.resolveSyntax(g, opt.Discover)
	if err != nil {
		return nil, err
	}
	r := reader{Graph: g, prefix: c.config.Repo + "/", review: found.Review}
	docs := r.documents()
	file, focus, err := r.selectFile(opt, docs)
	if err != nil {
		return nil, err
	}
	if file == "" {
		counts := object{
			"rules": len(g.Rules), "checks": len(g.Checks),
			"journeys": len(g.Journeys), "screens": len(g.Screens),
		}
		return object{"schema": 1, "documents": docs, "counts": counts}, nil
	}
	r.savedView, err = c.savedView(opt, g, found.EvidenceKey)
	if err != nil {
		return nil, err
	}
	data, err := c.read(file)
	if err != nil {
		return nil, err
	}
	view := r.render(file, string(data), focus)
	return attempt(func() object { c.platformView(g, view, opt); return view })
}
