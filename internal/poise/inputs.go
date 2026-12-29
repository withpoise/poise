package poise

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// Preserve omitted properties and the exact declaration shape when computing
// format 1 keys. Typed decoding and graph validation happen before indexing.
type object = map[string]any

func canonical(value any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(value) // values come from JSON declarations and typed reports
	return strings.TrimSuffix(buf.String(), "\n")
}

func fingerprint(value any) string { return hash([]byte(canonical(value))) }

func field(row object, name string) string {
	value, _ := row[name].(string)
	return value
}

func objects(row object, name string) []object {
	raw, _ := row[name].([]any)
	var out []object
	for _, item := range raw {
		if o, ok := item.(object); ok {
			out = append(out, o)
		}
	}
	return out
}

type declarationsIndex struct {
	rows    map[string]object
	refs    []string
	impl    map[string][]string
	screens map[string][]string
}

func (b *builder) declarationsIndex() declarationsIndex {
	x := declarationsIndex{
		rows: map[string]object{}, refs: []string{},
		impl: map[string][]string{}, screens: map[string][]string{},
	}
	for path, group := range b.raw {
		switch {
		case strings.HasPrefix(path, ".poise/links/"):
			for _, kind := range []string{"symbols", "rules", "checks"} {
				for _, row := range objects(group, kind) {
					row = maps.Clone(row)
					row["kind"] = kind
					x.rows[field(row, "id")] = row
				}
			}
			for _, ref := range objects(group, "references") {
				x.refs = append(x.refs, canonical(ref))
			}
		case strings.HasPrefix(path, ".poise/screens/"):
			group = maps.Clone(group)
			group["kind"] = "screens"
			for _, v := range objects(group, "visits") {
				step := field(v, "step")
				x.screens[step] = append(x.screens[step], fingerprint(group))
			}
		case strings.HasPrefix(path, ".poise/journeys/"):
			x.rows[field(group, "id")] = group
		}
	}
	for _, e := range b.g.Edges {
		if e[1] == "implements" {
			symbol := x.rows[strings.TrimPrefix(e[0], b.key(""))]
			x.impl[e[2]] = append(x.impl[e[2]], fingerprint([]any{symbol, b.files[field(symbol, "path")]}))
		}
	}
	slices.Sort(x.refs)
	return x
}

func sorted(items []string) []string {
	if items == nil {
		return []string{}
	}
	slices.Sort(items)
	return items
}

func (b *builder) ruleKeys(x declarationsIndex) (map[string]string, []string) {
	bound := map[string]map[int]string{}
	for id, blocks := range b.paragraphs {
		path := b.g.Locations[b.key(id)].Path
		bound[path] = map[int]string{}
		for _, block := range blocks {
			bound[path][block.line] = hash([]byte(block.text))
		}
	}
	rules := map[string]string{}
	for _, r := range b.g.Rules {
		id := strings.TrimPrefix(r.Key, b.key(""))
		binding := maps.Clone(x.rows[id])
		delete(binding, "document")
		if r.Inline {
			binding["anchor"] = object{"inline": true, "paragraph": hash([]byte(r.Text))}
		}
		loc := b.g.Locations[r.Key]
		block := bound[loc.Path][loc.Line]
		rules[id] = fingerprint([]any{binding, block, sorted(x.impl[r.Key])})
	}
	for _, r := range b.g.Rules {
		loc := b.g.Locations[r.Key]
		delete(bound[loc.Path], loc.Line)
	}
	prose := []string{}
	for _, lines := range bound {
		prose = append(prose, slices.Collect(maps.Values(lines))...)
	}
	return rules, sorted(prose)
}

func (b *builder) adapterKeys(project object) map[string]any {
	keys := map[string]any{}
	adapters, _ := project["adapters"].(object)
	for name, a := range b.config.Adapters {
		var module any
		if a.Module != "" {
			module = b.files[a.Module]
		}
		inputs := []string{}
		for _, path := range a.Inputs {
			inputs = append(inputs, b.files[path])
		}
		keys[name] = fingerprint([]any{adapters[name], module, inputs})
	}
	return keys
}

// Scope dependencies to the tests they can affect. Moving a document, changing
// a heading or promoting accepted wording changes the snapshot, not these keys.
func (b *builder) indexInputs() {
	x := b.declarationsIndex()
	b.evidenceID = b.evidenceDigest()
	rules, prose := b.ruleKeys(x)
	project := maps.Clone(b.raw[".poise/config.json"])
	adapters := b.adapterKeys(project)
	delete(project, "adapters")
	b.inputs.Version = 1
	b.inputs.Declared = fingerprint([]any{project, prose, x.refs})
	b.inputs.Targets = map[string]string{}
	execution := func(row object, t Target) []any { return []any{row["test"], b.files[t.Path], adapters[t.Runner]} }
	for _, c := range b.g.Checks {
		row := x.rows[strings.TrimPrefix(c.Key, b.key(""))]
		b.inputs.Targets[c.Key] = fingerprint([]any{row, execution(row, c.Test), rules[field(row, "rule")]})
	}
	for _, j := range b.g.Journeys {
		row := x.rows[strings.TrimPrefix(j.Key, b.key(""))]
		b.journeyKeys(x, rules, j, row, execution(row, j.Test))
	}
}

func (b *builder) journeyKeys(x declarationsIndex, rules map[string]string, j Journey, row object, execution []any) {
	steps := []any{}
	deps := []string{}
	for _, step := range objects(row, "steps") {
		shape := maps.Clone(step)
		delete(shape, "rules")
		delete(shape, "outcomes")
		steps = append(steps, []any{shape, sorted(x.screens[field(step, "id")])})
		if check := field(step, "check"); check != "" {
			deps = append(deps, b.inputs.Targets[b.key(check)])
		}
		ids, _ := step["rules"].([]any)
		for _, value := range ids {
			id, _ := value.(string)
			deps = append(deps, rules[id])
		}
	}
	run := fingerprint([]any{j.Key, j.Name, execution, steps})
	b.inputs.Targets[j.Key] = fingerprint([]any{run, row, deps})
	for _, step := range objects(row, "steps") {
		for _, o := range objects(step, "outcomes") {
			ids, _ := o["rules"].([]any)
			for _, value := range ids {
				id, _ := value.(string)
				key := canonical([]string{j.Key, field(o, "id"), b.key(id)})
				b.inputs.Targets[key] = fingerprint([]any{run, field(step, "id"), o, rules[id]})
			}
		}
	}
}
