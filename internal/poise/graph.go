package poise

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var identifier = regexp.MustCompile("^[a-z][a-z0-9_-]*$")

type links struct {
	Platforms []PlatformLink `json:"platforms,omitempty"`
	Documents []docLink      `json:"documents,omitempty"`
	Rules     []ruleFile     `json:"rules,omitempty"`
	Features  []struct {
		ID    string   `json:"id"`
		Name  string   `json:"name"`
		Rules []string `json:"rules"`
	} `json:"features,omitempty"`
	Symbols    []symbolLink     `json:"symbols,omitempty"`
	Implements []implementation `json:"implements,omitempty"`
	Checks     []testLink       `json:"checks,omitempty"`
	References []struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"references,omitempty"`
}

type docLink struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

type symbolLink struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Export string `json:"export"`
}

type implementation struct {
	Rule   string `json:"rule"`
	Symbol string `json:"symbol"`
}

type testLink struct {
	ID       string `json:"id"`
	Rule     string `json:"rule"`
	Required bool   `json:"required"`
	Test     Target `json:"test"`
}

type ruleFile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Document string `json:"document,omitempty"`
	Anchor   struct {
		Inline    bool   `json:"inline,omitempty"`
		Paragraph string `json:"paragraph"`
		Range     []int  `json:"range,omitempty"`
	} `json:"anchor"`
}

type journeyFile struct {
	ID, Name string
	Steps    []struct {
		ID, Action, Check string
		Rules             []string
		Outcomes          []Outcome
	}
	Test Target
}

type screenFile struct {
	ID, Name, Parent, Design string
	Visits                   []Visit
}

type builder struct {
	*checkout
	g          Graph
	kinds      map[string]string
	checks     map[string]string
	evidence   map[string]bool
	paragraphs map[string][]passage
	markers    map[string]passage
	claims     map[selection]bool
}

func (b *builder) key(id string) string {
	if ref, ok := b.imported[id]; ok {
		return ref.key
	}
	return b.config.Repo + "/" + id
}

func (b *builder) add(id, kind string, loc Location) error {
	if !identifier.MatchString(id) || b.kinds[id] != "" {
		return fmt.Errorf("invalid or duplicate ID %q", id)
	}
	b.kinds[id] = kind
	if loc != (Location{}) {
		b.g.Locations[b.key(id)] = loc
	}
	return nil
}

func (b *builder) edge(from, rel, to string) {
	b.g.Edges = append(b.g.Edges, [3]string{b.key(from), rel, b.key(to)})
}

func (b *builder) target(id, kind string, t Target) error {
	if t.Name == "" || t.Runner == "" {
		return fmt.Errorf("invalid target %s", id)
	}
	if t.Runner != "node" && t.Runner != "vitest" && t.Runner != "playwright" && t.Runner != "go" &&
		(kind != "journey" || b.config.Adapters[t.Runner].Version != 1) {
		return fmt.Errorf("unknown runner %s for %s", t.Runner, id)
	}
	if _, err := b.read(t.Path); err != nil {
		return err
	}
	return b.add(id, kind, Location{Path: t.Path, Name: t.Name})
}

func (b *builder) group(group links) error {
	for _, d := range group.Documents {
		if err := b.document(d.ID, d.Path); err != nil {
			return err
		}
	}
	for _, s := range group.Symbols {
		if _, err := b.read(s.Path); err != nil {
			return err
		}
		if s.Export == "" {
			return fmt.Errorf("empty export %s", s.ID)
		}
		if err := b.add(s.ID, "symbol", Location{Path: s.Path, Name: s.Export}); err != nil {
			return err
		}
	}
	for _, r := range group.Rules {
		if err := b.add(r.ID, "rule", Location{}); err != nil {
			return err
		}
	}
	return b.addLinks(group)
}

func (b *builder) addLinks(group links) error {
	for _, c := range group.Checks {
		if err := b.target(c.ID, "check", c.Test); err != nil {
			return err
		}
		b.checks[c.ID] = c.Rule
		b.evidence[c.Rule] = true
		b.g.Checks = append(b.g.Checks, Check{b.key(c.ID), b.key(c.Rule), c.Required, c.Test})
		b.edge(c.ID, "verifies", c.Rule)
	}
	for _, f := range group.Features {
		if err := b.add(f.ID, "feature", Location{Name: f.Name}); err != nil {
			return err
		}
		for _, id := range f.Rules {
			b.edge(f.ID, "groups", id)
		}
	}
	for _, link := range group.Implements {
		b.edge(link.Symbol, "implements", link.Rule)
	}
	return nil
}

func (b *builder) bind(group links) error {
	for _, link := range group.Implements {
		if b.kinds[link.Symbol] != "symbol" {
			return fmt.Errorf("unknown symbol %s", link.Symbol)
		}
	}
	for _, r := range group.Rules {
		if err := b.rule(r); err != nil {
			return err
		}
	}
	for _, ref := range group.References {
		if b.kinds[ref.From] == "" {
			return fmt.Errorf("unknown reference source %s", ref.From)
		}
		switch {
		case strings.HasPrefix(ref.To, "https://"):
			b.g.Edges = append(b.g.Edges, [3]string{b.key(ref.From), "references", ref.To})
		case b.kinds[ref.To] != "":
			b.edge(ref.From, "references", ref.To)
		default:
			return fmt.Errorf("unknown reference target %s", ref.To)
		}
	}
	return nil
}

func (b *builder) journey(file journeyFile) error {
	if err := b.target(file.ID, "journey", file.Test); err != nil {
		return err
	}
	if len(file.Steps) == 0 {
		return fmt.Errorf("no steps for %s", file.ID)
	}
	j := Journey{Key: b.key(file.ID), Name: file.Name, Test: file.Test}
	used := map[string]bool{}
	for _, s := range file.Steps {
		if err := b.add(s.ID, "step", Location{Name: s.Action}); err != nil {
			return err
		}
		b.edge(file.ID, "hasStep", s.ID)
		j.Steps = append(j.Steps, b.key(s.ID))
		if (s.Check != "") == (s.Rules != nil) {
			return fmt.Errorf("expected either check or rules for %s", s.ID)
		}
		if s.Check != "" {
			if b.checks[s.Check] == "" {
				return fmt.Errorf("unknown check %s", s.Check)
			}
			b.edge(s.ID, "covers", s.Check)
			s.Rules = []string{b.checks[s.Check]}
		}
		for _, id := range s.Rules {
			b.edge(s.ID, "relatesTo", id)
		}
		for _, o := range s.Outcomes {
			if err := b.mapOutcome(&j, s.ID, s.Rules, o, used); err != nil {
				return err
			}
		}
	}
	if err := b.bindNative(j); err != nil {
		return err
	}
	b.g.Journeys = append(b.g.Journeys, j)
	return nil
}

func (b *builder) mapOutcome(j *Journey, step string, rules []string, o Outcome, used map[string]bool) error {
	if !b.validSelector(j.Test, o) {
		return fmt.Errorf("invalid outcome selector for %s", o.ID)
	}
	selector := o.Fingerprint
	if o.Observation != "" {
		selector = o.Observation
	}
	if !identifier.MatchString(o.ID) || o.Occurrences < 1 || len(o.Rules) == 0 ||
		selector == "" || used[selector] || used["/"+o.ID] {
		return fmt.Errorf("invalid or duplicate outcome %s in %s", o.ID, j.Key)
	}
	used[selector], used["/"+o.ID] = true, true
	o.Step = b.key(step)
	linked := map[string]bool{}
	for i, id := range o.Rules {
		if !slices.Contains(rules, id) || linked[id] {
			return fmt.Errorf("invalid rule %s on outcome %s", id, o.ID)
		}
		b.evidence[id], linked[id] = true, true
		o.Rules[i] = b.key(id)
	}
	j.Outcomes = append(j.Outcomes, o)
	return nil
}

func (b *builder) validSelector(t Target, o Outcome) bool {
	runner := t.Runner
	native := nativeSource(t.Path) && b.config.Adapters[runner].Version == 1 && o.Fingerprint != ""
	if runner == "playwright" || native {
		group := o.SourceCount == 0 || (o.SourceCount >= 2 && o.SourceCount == o.Occurrences)
		return group && o.Observation == "" && digest.MatchString(o.Fingerprint)
	}
	return (runner == "go" || b.config.Adapters[runner].Version == 1) && strings.TrimSpace(o.Observation) != "" &&
		o.Fingerprint == "" && o.SourceCount == 0
}

func (b *builder) screens(files []screenFile) error {
	parents := map[string]string{}
	for _, f := range files {
		if err := b.add(f.ID, "screen", Location{}); err != nil {
			return err
		}
		parents[f.ID] = f.Parent
	}
	for _, f := range files {
		seen := map[string]bool{}
		for id := f.ID; id != ""; id = parents[id] {
			if b.kinds[id] != "screen" || seen[id] {
				return fmt.Errorf("unknown screen or parent cycle at %s", id)
			}
			seen[id] = true
		}
		if err := b.screen(f); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) screen(f screenFile) error {
	s := Screen{Key: b.key(f.ID), Name: f.Name, Visits: []Visit{}}
	if f.Parent != "" {
		p := b.key(f.Parent)
		s.Parent = &p
		b.edge(f.Parent, "contains", f.ID)
	}
	if f.Design != "" {
		u, err := url.Parse(f.Design)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" ||
			u.User != nil || strings.ContainsAny(f.Design, " \\") {
			return fmt.Errorf("invalid design for %s", f.ID)
		}
		s.Design = &f.Design
	}
	seen := map[string]bool{}
	for _, v := range f.Visits {
		pair := v.Step + "@" + v.Platform
		if b.kinds[v.Step] != "step" || !identifier.MatchString(v.Platform) || seen[pair] {
			return fmt.Errorf("invalid or duplicate screen visit %s", pair)
		}
		if !seen[v.Step] {
			b.edge(v.Step, "visits", f.ID)
		}
		seen[v.Step], seen[pair] = true, true
		v.Step = b.key(v.Step)
		s.Visits = append(s.Visits, v)
	}
	b.g.Screens = append(b.g.Screens, s)
	return nil
}

func (b *builder) validate() error {
	for i, e := range b.g.Edges {
		if i > 0 && e == b.g.Edges[i-1] {
			return fmt.Errorf("duplicate edge %v", e)
		}
		switch e[1] {
		case "verifies", "implements", "relatesTo", "groups":
			if b.kinds[strings.TrimPrefix(e[2], b.key(""))] != "rule" {
				return fmt.Errorf("unknown rule %s", e[2])
			}
		}
	}
	if len(b.markers) > 0 {
		return fmt.Errorf("unclaimed inline rule marker")
	}
	return nil
}

func (c *checkout) graph() (Graph, error) {
	groups, err := declarations[links](c, "links")
	if err != nil {
		return Graph{}, err
	}
	if c.draft != nil {
		groups = append(groups, c.draft.group)
	}
	journeys, err := declarations[journeyFile](c, "journeys")
	if err != nil {
		return Graph{}, err
	}
	screens, err := declarations[screenFile](c, "screens")
	if err != nil {
		return Graph{}, err
	}
	b := builder{
		claims:   map[selection]bool{},
		checkout: c, kinds: map[string]string{}, checks: map[string]string{}, evidence: map[string]bool{},
		paragraphs: map[string][]passage{}, markers: map[string]passage{},
		g: Graph{
			Schema: 1, Locations: map[string]Location{}, Rules: []Rule{}, Checks: []Check{},
			Edges: [][3]string{}, Journeys: []Journey{}, Screens: []Screen{},
		},
	}
	b.addImports()
	for _, group := range groups {
		if err = b.group(group); err != nil {
			return Graph{}, err
		}
	}
	for _, j := range journeys {
		if err = b.journey(j); err != nil {
			return Graph{}, err
		}
	}
	if err = b.screens(screens); err != nil {
		return Graph{}, err
	}
	for _, group := range groups {
		if err = b.bind(group); err != nil {
			return Graph{}, err
		}
	}
	if err = bindPlatforms(&b.g, groups, c.config.Repo); err != nil {
		return Graph{}, err
	}
	b.g.sort()
	if err = b.validate(); err != nil {
		return Graph{}, err
	}
	snapshot, err := c.snapshot(b.g.Journeys)
	if err != nil {
		return Graph{}, err
	}
	b.g.Snapshots = map[string]string{c.config.Repo: snapshot}
	if c.library {
		c.evidenceID = b.evidenceDigest()
	} else if c.inputs != nil {
		b.indexInputs()
	}
	return b.g, nil
}

func (b *builder) addImports() {
	for alias, ref := range b.imported {
		b.kinds[alias] = ref.kind
		b.kinds[ref.key] = ref.kind
		if ref.rule != "" {
			b.checks[alias] = ref.rule
		}
	}
}
