package poise

import (
	"slices"
	"strings"
)

type mappedJourney struct {
	path     string
	data     object
	outcomes []object
	test     object
}

func (v *revision) mappings() map[string]mappedJourney {
	m := map[string]mappedJourney{}
	for path, data := range v.rows("journeys") {
		id := field(data, "id")
		require(identifier.MatchString(id) && m[id].data == nil, "invalid or duplicate journey %s", id)
		j := mappedJourney{path: path, data: data, test: obj(data["test"])}
		for _, step := range objects(data, "steps") {
			for _, o := range objects(step, "outcomes") {
				if !nativeSource(field(j.test, "path")) || o["fingerprint"] != nil {
					j.outcomes = append(j.outcomes, o)
				}
			}
		}
		m[id] = j
	}
	return m
}

func (j mappedJourney) mapped() bool {
	return (field(j.test, "runner") == "playwright" || nativeSource(field(j.test, "path"))) && len(j.outcomes) > 0
}

func (j mappedJourney) contract() string {
	contract := asObject(j.data)
	for _, step := range objects(contract, "steps") {
		for _, o := range objects(step, "outcomes") {
			delete(o, "fingerprint")
		}
	}
	return canonical(contract)
}

func (v *revision) assertions(m map[string]mappedJourney) map[string]object {
	sources := map[string]string{}
	results := map[string]object{}
	for id, j := range m {
		if !j.mapped() {
			continue
		}
		file := field(j.test, "path")
		source := v.read(file)
		if nativeSource(file) {
			rows := nativeAssertions(file, field(j.test, "name"), source)
			results[id] = asObject(object{
				"assertions": rows, "source": source, "line": 1,
				"fingerprint": hash([]byte(source)),
			})
		} else {
			sources[file] = source
		}
	}
	if len(sources) == 0 {
		return results
	}
	require(v.w.Discover != nil, "supply the Playwright discovery adapter")
	found := take(v.w.Discover(Scan{Schema: 1, Normalize: true, Sources: sources}))
	for id, j := range m {
		var matches []object
		for _, t := range found.Targets {
			if field(t, "runner") == "playwright" && t["path"] == j.test["path"] && t["name"] == j.test["name"] {
				matches = append(matches, t)
			}
		}
		if len(matches) == 1 {
			results[id] = matches[0]
		}
	}
	return results
}

type expressionPair struct {
	before, after []object
	same          bool
}

func matching(rows []object, fp string) []int {
	var hits []int
	for i, r := range rows {
		if field(r, "fingerprint") == fp {
			hits = append(hits, i)
		}
	}
	return hits
}

func (p expressionPair) group(row object, prior, next string, n int) string {
	a, b := matching(p.before, prior), matching(p.after, prior)
	if len(a) != n || slices.ContainsFunc(a, func(i int) bool { return p.before[i]["helper"] != nil }) {
		return "unresolved-base"
	}
	row["before"] = p.before[a[0]]
	if next != prior || len(b) != n || slices.ContainsFunc(b, func(i int) bool { return p.after[i]["helper"] != nil }) {
		return "group-changed"
	}
	row["status"], row["after"] = "stable", p.after[b[0]]
	return ""
}

func (p expressionPair) resolve(row object, prior, next string) string {
	a, b := matching(p.before, prior), matching(p.after, prior)
	if len(a) != 1 {
		return "unresolved-base"
	}
	i := a[0]
	row["before"] = p.before[i]
	if len(b) > 1 {
		candidates := []object{}
		for _, k := range b {
			candidates = append(candidates, p.after[k])
		}
		row["candidates"] = candidates
		return "ambiguous"
	}
	if len(b) == 1 && (!p.same || b[0] == i) && next == prior {
		row["status"], row["after"] = "stable", p.after[b[0]]
		return ""
	}
	if len(p.before) != len(p.after) {
		return changedReason(prior, next)
	}
	candidate := p.after[i]
	fp := field(candidate, "fingerprint")
	isNew := len(matching(p.before, fp)) == 0
	unambiguous := len(matching(p.after, fp)) == 1
	if !p.same {
		if isNew && unambiguous {
			row["suggestion"] = candidate
		}
		return changedReason(prior, next)
	}
	if !unambiguous {
		return "ambiguous"
	}
	if len(b) > 0 || !isNew {
		return "competing-expression"
	}
	if next != prior && next != fp {
		return "mapping-changed"
	}
	row["after"], row["status"] = candidate, "repairable"
	if next == fp {
		row["status"] = "updated"
	}
	return ""
}

func changedReason(a, b string) string {
	if a != b {
		return "mapping-changed"
	}
	return "changed-or-missing"
}

func firstDiff(a, b object) object {
	one, two := strings.Split(field(a, "source"), "\n"), strings.Split(field(b, "source"), "\n")
	n := 0
	for n < len(one) && n < len(two) && one[n] == two[n] {
		n++
	}
	d := object{"line": number(b["line"]) + n}
	if n < len(one) {
		d["before"] = strings.TrimSpace(one[n])
	}
	if n < len(two) {
		d["after"] = strings.TrimSpace(two[n])
	}
	return d
}

func compareJourney(key string, old, next mappedJourney, a, b object) object {
	result := object{"key": key, "rows": []object{}}
	if old.data == nil || next.data == nil || old.contract() != next.contract() {
		result["review"] = "journey-changed"
		return result
	}
	result["path"] = next.test["path"]
	p := expressionPair{before: objects(a, "assertions"), after: objects(b, "assertions")}
	p.same = a != nil && b != nil && a["fingerprint"] == b["fingerprint"] && len(p.before) == len(p.after)
	if !p.same && !nativeSource(field(next.test, "path")) {
		result["review"] = "test-changed"
		if a != nil && b != nil {
			result["firstDifference"] = firstDiff(a, b)
		}
	}
	used := map[string]bool{}
	rows := []object{}
	for i, o := range next.outcomes {
		prev := old.outcomes[i]
		fp, value := field(prev, "fingerprint"), field(o, "fingerprint")
		require(digest.MatchString(fp) && digest.MatchString(value) && !used[fp],
			"invalid or repeated base mapping in %s", key)
		used[fp] = true
		row := object{"id": o["id"], "name": o["name"], "status": "review"}
		var reason string
		if n := number(prev["sourceCount"]); n > 0 {
			reason = p.group(row, fp, value, n)
		} else {
			reason = p.resolve(row, fp, value)
		}
		if reason != "" {
			row["reason"] = reason
			if result["review"] == nil {
				result["review"] = "unresolved-link"
			}
		}
		rows = append(rows, row)
	}
	result["rows"] = rows
	return result
}

func repairMappings(text string, rows []object) string {
	for _, row := range rows {
		if row["status"] != "repairable" {
			continue
		}
		old := canonical(obj(row["before"])["fingerprint"])
		replacement := field(obj(row["after"]), "fingerprint")
		require(digest.MatchString(replacement) && strings.Count(text, old) == 1,
			"cannot safely replace fingerprint for %s", row["id"])
		text = strings.Replace(text, old, canonical(replacement), 1)
		row["status"] = "repaired"
	}
	return text
}

func (w *workspace) reconcileOutcomes(base, current *revision, apply bool) object {
	repo := current.repo()
	require(base.repo() == repo, "repository identity mismatch")
	old, next := base.mappings(), current.mappings()
	a, b := base.assertions(old), current.assertions(next)
	writes := map[string]string{}
	results, files := []object{}, []string{}
	counts := map[string]int{"stable": 0, "updated": 0, "repairable": 0, "repaired": 0, "review": 0}
	review := 0
	for _, id := range unique(append(keys(old), keys(next)...)) {
		j := next[id]
		if !old[id].mapped() && !j.mapped() {
			continue
		}
		result := compareJourney(repo+"/"+id, old[id], j, a[id], b[id])
		rows, _ := result["rows"].([]object)
		if result["review"] != nil {
			review++
		} else if apply {
			text := w.readFile(j.path)
			if updated := repairMappings(text, rows); updated != text {
				writes[j.path] = updated
				files = append(files, j.path)
			}
		}
		for _, row := range rows {
			counts[field(row, "status")]++
		}
		results = append(results, result)
	}
	if len(writes) > 0 {
		w.commit(writes)
	}
	return object{"base": base.commit, "journeys": results, "counts": counts, "review": review, "files": files}
}
