package poise

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// evidenceDigest is the format 1 project identity. Reordering link files,
// moving a paragraph and approving its current wording leave it unchanged.
func (b *builder) evidenceDigest() string {
	rows := []string{}
	prose := b.digestProse()
	hashes := map[string]string{}
	for _, r := range b.g.Rules {
		if r.Inline {
			hashes[r.Key] = hash([]byte(r.Text))
		}
	}
	inputs := map[string]string{}
	for _, a := range b.config.Adapters {
		if a.Module != "" {
			inputs[a.Module] = b.files[a.Module]
		}
		for _, name := range a.Inputs {
			inputs[name] = b.files[name]
		}
	}
	for file, group := range b.raw {
		switch {
		case strings.HasPrefix(file, ".poise/links/"):
			for _, kind := range []string{"symbols", "rules", "checks", "implements", "references"} {
				for _, row := range objects(group, kind) {
					rows = append(rows, b.digestRow(row, kind, hashes, inputs))
				}
			}
		case strings.HasPrefix(file, ".poise/screens/"):
			rows = append(rows, b.digestRow(group, "screens", hashes, inputs))
		case strings.HasPrefix(file, ".poise/journeys/"):
			rows = append(rows, b.digestRow(group, "journeys", hashes, inputs))
		}
	}
	files := [][2]string{}
	for _, file := range keys(inputs) {
		files = append(files, [2]string{file, inputs[file]})
	}
	data := []any{b.raw[configPath], sorted(rows), sorted(prose), files}
	if b.inputs.Watched != nil {
		data = append(data, asObject(b.inputs.Watched))
	}
	return fingerprint(data)
}

func (b *builder) digestRow(raw object, kind string, hashes, inputs map[string]string) string {
	if kind == "implements" || kind == "references" {
		return canonical([]any{kind, raw})
	}
	row := maps.Clone(raw)
	row["kind"] = kind
	delete(row, "document")
	if value := hashes[b.key(field(row, "id"))]; value != "" {
		anchor := maps.Clone(obj(row["anchor"]))
		anchor["paragraph"] = value
		row["anchor"] = anchor
	}
	path := field(obj(row["test"]), "path")
	if kind == "symbols" {
		path = field(row, "path")
	}
	if path != "" {
		inputs[path] = b.files[path]
	}
	return canonical(row)
}

func (c *checkout) selectors() map[string]object {
	selectors := map[string]object{}
	add := func(id string, t Target) {
		if slices.Contains(builtins, t.Runner) {
			selectors[c.config.Repo+"/"+id] = testLocation(t)
		}
	}
	for path, group := range c.raw {
		if strings.HasPrefix(path, ".poise/journeys/") {
			add(field(group, "id"), decode[Target]([]byte(canonical(group["test"]))))
		}
		for _, row := range objects(group, "checks") {
			add(field(row, "id"), decode[Target]([]byte(canonical(row["test"]))))
		}
		for _, row := range objects(group, "symbols") {
			path := field(row, "path")
			if strings.HasSuffix(path, ".go") {
				continue
			}
			selectors[c.config.Repo+"/"+field(row, "id")] = object{
				"kind": "symbol", "name": row["export"],
				"path": path,
			}
		}
	}
	return selectors
}

// The language adapter returns syntax only. Select exactly one declaration
// per target and map each assertion to its declared outcome here in Go.
func (c *checkout) resolveSyntax(g Graph, d Discovery) (Findings, error) {
	return attempt(func() Findings {
		f := Findings{EvidenceKey: "v1:" + fingerprint([]string{c.evidenceID}), Review: map[string][]string{}}
		checked(c.locateGo(g))
		if d != nil {
			selectors := c.selectors()
			sources := map[string]string{}
			for _, t := range selectors {
				name := field(t, "path")
				if _, ok := sources[name]; !ok {
					sources[name] = string(take(c.read(name)))
				}
			}
			facts := take(d(Scan{
				Schema: 1, Inputs: sources, Overlay: c.overlay, Bindings: true, Assertions: true,
				Declarations: c.raw,
			}))
			matches := map[string][]object{}
			for _, key := range keys(selectors) {
				t := selectors[key]
				hits := found(facts.Targets, t)
				require(len(hits) == 1, "%s unresolved %s in %s · %s", t["kind"], key, t["path"], t["name"])
				loc := g.Locations[key]
				loc.Line = number(hits[0]["line"])
				g.Locations[key] = loc
				matches[key] = entries(hits[0]["assertions"])
			}
			f.resolveOutcomes(g, matches)
		} else {
			f.resolveOutcomes(g, nil)
		}
		f.Graph = publicGraph(g, f.EvidenceKey, c.inputs, c.raw)
		return f
	})
}

func publicGraph(g Graph, key string, inputs *Inputs, raw map[string]object) object {
	out := asObject(g)
	delete(out, "schema")
	out["evidenceKey"] = key
	if inputs != nil {
		out["evidenceKeys"] = inputs
	}
	for _, r := range objects(out, "rules") {
		if !truth(r["inline"]) {
			delete(r, "review")
		}
	}
	// Preserve the difference between absent and explicitly empty suites.
	tests := map[string]any{}
	for path, m := range raw {
		if strings.HasPrefix(path, ".poise/journeys/") {
			tests[field(m, "id")] = m["test"]
		}
		for _, row := range objects(m, "checks") {
			tests[field(row, "id")] = row["test"]
		}
	}
	for _, k := range []string{"checks", "journeys"} {
		for _, t := range objects(out, k) {
			_, id, _ := strings.Cut(field(t, "key"), "/")
			if row := tests[id]; row != nil {
				t["test"] = row
			}
		}
	}
	return out
}

func (f *Findings) resolveOutcomes(g Graph, matches map[string][]object) {
	for _, j := range g.Journeys {
		for i := range j.Outcomes {
			o := &j.Outcomes[i]
			if j.Test.Runner == "playwright" && matches != nil {
				o.bind(matches[j.Key])
			}
			if o.Review != "" {
				f.Review[j.Key] = append(f.Review[j.Key], o.ID)
			}
		}
	}
}

func (o *Outcome) bind(candidates []object) {
	// Locations are derived from this checkout, never from a saved declaration.
	o.Line, o.EndLine, o.Column, o.Locations = 0, 0, 0, nil
	o.Review, o.Site, o.TestBinding = "", "", ""
	hits := matching(candidates, o.Fingerprint)
	if len(hits) == 0 {
		o.Review = "changed or missing"
		return
	}
	first := candidates[hits[0]]
	o.EndLine = number(first["endLine"])
	if o.SourceCount > 0 && len(hits) == o.SourceCount &&
		!slices.ContainsFunc(hits, func(i int) bool { return candidates[i]["helper"] != nil }) {
		o.Line = number(first["line"])
		for _, i := range hits {
			t := candidates[i]
			loc := map[string]int{"line": number(t["line"]), "column": number(t["column"])}
			if end := number(t["endLine"]); end > 0 {
				loc["endLine"] = end
			}
			o.Locations = append(o.Locations, loc)
		}
		return
	}
	if o.SourceCount != 0 || len(hits) != 1 {
		o.Review = "ambiguous"
		return
	}
	o.Line, o.Column = number(first["line"]), number(first["column"])
	if h := obj(first["helper"]); truth(h["shared"]) {
		o.Site = fmt.Sprintf("%d:%d", number(h["line"]), number(h["column"]))
		o.TestBinding = field(h, "test")
	}
}

func enrichRequest(req *Request, g Graph) {
	byID := map[string]Journey{}
	for _, j := range g.Journeys {
		byID[j.Key] = j
	}
	for i, j := range req.Journeys {
		req.Journeys[i] = byID[j.Key]
	}
}

func (b *builder) digestProse() []string {
	prose := []string{}
	seen := map[string]bool{}
	for id, blocks := range b.paragraphs {
		file := b.g.Locations[b.key(id)].Path
		if seen[file] {
			continue
		}
		seen[file] = true
		for _, p := range blocks {
			prose = append(prose, hash([]byte(p.text)))
		}
	}
	return prose
}
