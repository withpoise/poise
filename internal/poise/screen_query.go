package poise

import (
	"maps"
	"os"
	"slices"
	"strings"
)

func (w *workspace) linkScreen(args []string) object {
	f := parse(args, "name parent design step platform cue dry-run?")
	id, step, platform := f.one(""), f.one("step"), f.one("platform")
	require(len(f[""]) == 1 && identifier.MatchString(id), "Usage: poise screen ID --name NAME")
	require((step == "") == (platform == "") && (!f.has("cue") || step != ""),
		"A visit requires --step and --platform together.")
	file := ".poise/screens/" + id + ".json"
	row := object{"id": id}
	before := ""
	if w.exists(file) {
		row = decode[object]([]byte(w.readFile(file)))
		before = canonical(row)
	} else {
		require(f.has("name"), "Choose --name for a new screen.")
	}
	for _, key := range []string{"name", "parent", "design"} {
		if f.has(key) {
			require(row[key] == nil || row[key] == f.one(key), "Conflicting %s. Edit %s explicitly.", key, file)
			row[key] = f.one(key)
		}
	}
	if step != "" {
		addVisit(row, step, platform, f.one("cue"))
	}
	unchanged := before == canonical(row)
	writes := map[string]string{file: pretty(row)}
	w.plan(writes)
	if !unchanged && !f.has("dry-run") {
		w.commit(writes)
	}
	return object{"file": file, "unchanged": unchanged, "dryRun": f.has("dry-run"), "screen": row}
}

func addVisit(row object, step, platform, cue string) {
	visits := entries(row["visits"])
	for _, v := range visits {
		if v["step"] == step && v["platform"] == platform {
			require(cue == "" || v["cue"] == nil || v["cue"] == cue, "Conflicting cue. Edit the screen explicitly.")
			optional(v, "cue", cue)
			row["visits"] = visits
			return
		}
	}
	v := object{"step": step, "platform": platform}
	optional(v, "cue", cue)
	row["visits"] = append(visits, v)
}

func resolveKey(value, kind string, ids []string) string {
	if value == "" {
		return ""
	}
	key := ""
	for _, id := range ids {
		if id == value || strings.HasSuffix(id, "/"+value) {
			require(key == "", "Ambiguous %s %s. Use repo/id.", kind, value)
			key = id
		}
	}
	require(key != "", "Unknown %s %s. Use repo/id.", kind, value)
	return key
}

type screenIndex struct {
	screens                                  map[string]Screen
	steps                                    map[string]object
	groups                                   map[string]string
	journeys, rules                          []string
	platform, screen, journey, rule, feature string
	run, times                               object
}

func (g Graph) screenIndex(f flags) *screenIndex {
	x := &screenIndex{
		screens: map[string]Screen{}, groups: map[string]string{}, steps: map[string]object{},
		platform: f.one("platform"),
	}
	rules := map[string]Rule{}
	for _, s := range g.Screens {
		x.screens[s.Key] = s
	}
	for _, r := range g.Rules {
		x.rules = append(x.rules, r.Key)
		rules[r.Key] = r
	}
	links, features, checks := map[string][]string{}, map[string][]string{}, map[string]string{}
	for _, edge := range g.Edges {
		a, b := edge[0], edge[2]
		switch edge[1] {
		case "covers":
			checks[a] = b
		case "relatesTo":
			links[a] = append(links[a], b)
		case "groups":
			features[b] = append(features[b], a)
			x.groups[a] = g.Locations[a].Name
		}
	}
	for _, j := range g.Journeys {
		x.journeys = append(x.journeys, j.Key)
		for i, key := range j.Steps {
			ids := append([]string{}, links[key]...)
			row := object{
				"position": i + 1, "journey": j.Key, "journeyName": j.Name,
				"action": g.Locations[key].Name, "rules": ids,
			}
			optional(row, "check", checks[key])
			if len(ids) == 1 {
				row["rule"], row["text"], row["source"] = ids[0], rules[ids[0]].Text, g.Locations[ids[0]]
			}
			groups := []string{}
			for _, id := range ids {
				groups = append(groups, features[id]...)
			}
			row["features"] = unique(groups)
			row["review"] = slices.ContainsFunc(ids, func(id string) bool { return rules[id].Review })
			x.steps[key] = row
		}
	}
	x.screen = resolveKey(f.one("screen"), "screen", keys(x.screens))
	x.rule = resolveKey(f.one("rule"), "rule", x.rules)
	x.feature = resolveKey(f.one("feature"), "feature", keys(x.groups))
	x.journey = resolveKey(f.one("journey"), "journey", x.journeys)
	return x
}

func (x *screenIndex) playback(w *workspace, file string) {
	data := take(os.ReadFile(file))
	m := decode[object](data)
	x.times = obj(obj(m["playback"])["t"])
	k := field(m, "journey")
	require(number(m["schema"]) == 1 && slices.Contains(x.journeys, k) && m["snapshots"] != nil && x.times != nil,
		"Expected a Poise recording manifest for a journey in this project.")
	p := field(m, "platform")
	if p == "" {
		p = "web"
	}
	require(p == x.platform, "Choose a matching --platform for --run.")
	if val, ok := x.times["end"]; ok {
		end, valid := val.(float64)
		require(valid && end >= 0, "Invalid recording duration.")
	}
	v := w.reader(flags{})
	v.report = decode[Report](data)
	v.match = v.compare(w.graph, w.facts.EvidenceKey, field(m, "evidenceKey"))
	v.impact = coverageChanges(v.current.Watched, v.report)
	x.run = object{"journey": k, "platform": p, "current": v.match != "" && !v.stale(k, k)}
}

func (x *screenIndex) visit(v Visit) object {
	info := x.steps[v.Step]
	if x.platform != "" && x.platform != v.Platform || x.journey != "" && x.journey != info["journey"] ||
		x.rule != "" && !slices.Contains(stringList(info["rules"]), x.rule) ||
		x.feature != "" && !slices.Contains(stringList(info["features"]), x.feature) {
		return nil
	}
	m := asObject(v)
	maps.Copy(m, info)
	m["seconds"] = nil
	if val, ok := x.times[v.Cue]; ok && v.Cue != "" && truth(x.run["current"]) && x.run["journey"] == m["journey"] {
		t, valid := val.(float64)
		end, hasEnd := x.times["end"].(float64)
		require(valid && t >= 0 && (!hasEnd || t <= end), "Invalid recording time for %s", v.Cue)
		m["seconds"] = t
	}
	return m
}

func (x *screenIndex) rows() []object {
	byPath := map[string]object{}
	for _, s := range x.screens {
		path := []object{}
		ids := []string{}
		for n := s; ; n = x.screens[*n.Parent] {
			require(n.Key != "" && len(ids) < len(x.screens), "Invalid screen hierarchy")
			ids = append(ids, n.Key)
			path = append(path, object{"key": n.Key, "name": n.Name})
			if n.Parent == nil {
				break
			}
		}
		if x.screen != "" && !slices.Contains(ids, x.screen) {
			continue
		}
		visits := []object{}
		for _, v := range s.Visits {
			if row := x.visit(v); row != nil {
				visits = append(visits, row)
			}
		}
		if len(visits) == 0 && x.platform+x.journey+x.feature+x.rule != "" {
			continue
		}
		slices.Reverse(path)
		slices.Reverse(ids)
		m := asObject(s)
		m["visits"], m["path"] = visits, path
		byPath[strings.Join(ids, "\x00")] = m
	}
	rows := []object{}
	for _, k := range keys(byPath) {
		rows = append(rows, byPath[k])
	}
	return rows
}

func (w *workspace) screens(f flags) object {
	x := w.graph.screenIndex(f)
	if f.has("run") {
		x.playback(w, f.one("run"))
	}
	features := []object{}
	for _, k := range keys(x.groups) {
		features = append(features, object{"key": k, "name": x.groups[k]})
	}
	m := object{
		"schema": 1, "snapshots": w.graph.Snapshots, "features": features, "screens": x.rows(),
		"recording": x.run,
	}
	if w.facts.EvidenceKey != "" {
		m["evidenceKey"], m["evidenceKeys"] = w.facts.EvidenceKey, w.inputs
	}
	return m
}
