package poise

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

type memory struct {
	*revision
	repoID   string
	docs     map[string][]passage
	rules    map[string]ruleFile
	marked   map[string]passage
	symbols  map[string]object
	duties   map[string][]string
	adapters map[string]object
}

func (v *revision) index() *memory {
	x := &memory{
		revision: v, repoID: v.repo(), docs: map[string][]passage{}, rules: map[string]ruleFile{},
		marked: map[string]passage{}, symbols: map[string]object{}, duties: map[string][]string{},
	}
	cfg := decode[object]([]byte(v.read(configPath)))
	x.adapters = decode[map[string]object]([]byte(canonical(cfg["adapters"])))
	for _, file := range v.list(".poise/links") {
		g := decode[links]([]byte(v.read(file)))
		for _, doc := range g.Documents {
			x.addDocument(doc)
		}
		for _, r := range g.Rules {
			require(x.rules[r.ID].ID == "" && identifier.MatchString(r.ID), "invalid rule %s", r.ID)
			x.rules[r.ID] = r
		}
		for _, s := range g.Symbols {
			x.symbols[s.ID] = object{"kind": "symbol", "name": s.Export, "path": s.Path}
		}
		for _, i := range g.Implements {
			x.duties[i.Symbol] = append(x.duties[i.Symbol], i.Rule)
		}
		for _, c := range g.Checks {
			x.symbols[c.ID] = testLocation(c.Test)
			x.duties[c.ID] = []string{canonical([]any{c.Rule, c.Required, cfg["imports"]})}
		}
	}
	for id, j := range v.mappings() {
		x.symbols[id] = testLocation(decode[Target]([]byte(canonical(j.test))))
		x.duties[id] = []string{canonical([]any{j.data["steps"], cfg["imports"]})}
	}
	for id, r := range x.rules {
		require(!r.Anchor.Inline || x.marked[id].line > 0, "Missing rule ID %s", id)
	}
	for id := range x.marked {
		require(x.rules[id].Anchor.Inline, "Unknown rule ID %s", id)
	}
	return x
}

func testLocation(target Target) object {
	data := asObject(target)
	data["kind"] = "test"
	if target.Suite == nil {
		data["suite"] = []string{}
	}
	return data
}

func (x *memory) addDocument(doc docLink) {
	for _, p := range paragraphs(doc.Path, x.read(doc.Path)) {
		x.docs[doc.ID] = append(x.docs[doc.ID], p)
		if !strings.Contains(p.text, "<!--p:") {
			continue
		}
		m := marker.FindStringSubmatch(p.text)
		require(m != nil && !strings.Contains(m[1], "<!--p:"), "invalid marker %s", doc.Path)
		require(x.marked[m[2]].line == 0, "Duplicate rule ID %s", m[2])
		p.text = m[1]
		x.marked[m[2]] = p
	}
}

func (p passage) location() object {
	return object{"path": p.doc, "line": p.line, "paragraph": p.text, "headings": p.section.titles}
}

func (p passage) selected(r ruleFile) string {
	span := r.Anchor.Range
	if span == nil {
		return p.text
	}
	chars := []rune(p.text)
	require(len(span) == 2 && span[0] >= 0 && span[0] < span[1] && span[1] <= len(chars), "invalid selection range")
	return string(chars[span[0]:span[1]])
}

func markReview(row object, reason string) object {
	row["reason"], row["status"] = reason, "review"
	return row
}

func (x *memory) blocks(r ruleFile) []passage {
	var list []passage
	for _, p := range x.docs[r.Document] {
		if p.section.hashes[p.slot] == r.Anchor.Paragraph {
			list = append(list, p)
		}
	}
	return list
}

func (x *memory) replacement(old, now passage, base *memory) []object {
	slots := []object{}
	var original string
	for id, ps := range base.docs {
		if len(ps) > 0 && ps[0].doc == old.doc {
			original = id
			break
		}
	}
	for _, p := range x.docs[original] {
		if p.doc == now.doc && old.section.key == now.section.key && old.line == now.line && old.slot == now.slot {
			continue
		}
		if p.section.key == old.section.key && p.slot == old.slot && !slices.Contains(old.section.hashes,
			p.section.hashes[p.slot]) &&
			!strings.Contains(p.text, "<!--p:") {
			slots = append(slots, p.location())
		}
	}
	return slots
}

func (x *memory) inline(base *memory, id string, row object) object {
	a, b := base.marked[id], x.marked[id]
	slots, proposed := []object{}, []object{}
	if a.line != 0 {
		row["before"] = a.location()
	}
	if b.line != 0 {
		row["after"] = b.location()
		proposed = append(proposed, b.location())
	}
	if a.line != 0 && b.line != 0 {
		slots = x.replacement(a, b, base)
	}
	var reason string
	switch {
	case base.rules[id].ID == "":
		reason = "rule-added"
	case x.rules[id].ID == "":
		reason = "rule-removed"
	case a.line == 0 || b.line == 0:
		reason = "anchor-changed"
	case a.text != b.text:
		reason = "wording-changed"
	case len(slots) > 0:
		reason = "possible-unmarked-rewrite"
	case base.rules[id].Anchor.Paragraph != x.rules[id].Anchor.Paragraph:
		reason = "baseline-changed"
	default:
		return row
	}
	row["slots"], row["proposed"] = slots, proposed
	return markReview(row, reason)
}

var words = regexp.MustCompile(`[\p{L}\p{N}]+`)

func phrases(s string) map[string]bool {
	tokens := words.FindAllString(strings.ToLower(s), -1)
	result := map[string]bool{}
	for i := 2; i < len(tokens); i++ {
		result[strings.Join(tokens[i-2:i+1], " ")] = true
	}
	return result
}

func alternatives(a, b []passage, old passage) []object {
	counts := map[string]int{}
	for _, p := range a {
		counts[p.text]--
	}
	for _, p := range b {
		counts[p.text]++
	}
	keys := phrases(old.text)
	var result []object
	for _, p := range b {
		if counts[p.text] <= 0 {
			continue
		}
		score := 0
		for k := range phrases(p.text) {
			if keys[k] {
				score++
			}
		}
		if score >= 2 && score*2 >= len(keys) {
			result = append(result, p.location())
		}
	}
	return result
}

func sectionCount(blocks []passage, old passage) int {
	count := 0
	for _, p := range blocks {
		if p.slot == 0 && p.section.key == old.section.key {
			count++
		}
	}
	return count
}

func (x *memory) compareText(base *memory, id string) object {
	row := object{"key": x.repoID + "/" + id, "status": "stable"}
	a, b := base.rules[id], x.rules[id]
	if a.Anchor.Inline || b.Anchor.Inline {
		return x.inline(base, id, row)
	}
	prior, next := base.blocks(a), x.blocks(b)
	require(a.ID == "" || len(prior) == 1, "unresolved base passage for %s", id)
	if a.ID == "" || b.ID == "" {
		matches := []object{}
		for _, p := range append(prior, next...) {
			matches = append(matches, p.location())
		}
		row["matches"] = matches
		if b.ID == "" {
			return markReview(row, "rule-removed")
		}
		return markReview(row, "rule-added")
	}
	old := prior[0]
	before := old.location()
	before["selected"] = old.selected(a)
	row["before"] = before
	matches, slots := []object{}, []object{}
	for _, p := range x.docs[b.Document] {
		if p.text == old.text {
			matches = append(matches, p.location())
		} else if p.section.key == old.section.key && p.slot == old.slot {
			slots = append(slots, p.location())
		}
	}
	row["matches"], row["slots"] = matches, slots
	if canonical(a.Anchor) != canonical(b.Anchor) {
		proposed := []object{}
		for _, p := range next {
			loc := p.location()
			loc["selected"] = p.selected(b)
			proposed = append(proposed, loc)
		}
		row["proposed"] = proposed
		return markReview(row, "anchor-changed")
	}
	if len(next) == 0 {
		return markReview(row, "changed-or-missing")
	}
	if len(next) > 1 {
		return markReview(row, "multiple-matches")
	}
	return checkSection(row, old, next[0], base.docs[a.Document], x.docs[b.Document], a.Document == b.Document)
}

func checkSection(row object, a, b passage, prior, next []passage, sameDoc bool) object {
	switch {
	case !sameDoc || a.doc != b.doc:
		return markReview(row, "document-changed")
	case a.section.key != b.section.key:
		return markReview(row, "different-section")
	case sectionCount(prior, a) > 1 || sectionCount(next, b) > 1:
		return markReview(row, "repeated-heading")
	case !slices.Equal(a.section.hashes, b.section.hashes):
		return markReview(row, "section-edited")
	}
	if other := alternatives(prior, next, a); len(other) > 0 {
		row["alternatives"] = other
		return markReview(row, "competing-wording")
	}
	delete(row, "matches")
	delete(row, "slots")
	row["after"] = b.location()
	return row
}

func goFacts(file, text string) []object {
	set := token.NewFileSet()
	f := take(parser.ParseFile(set, file, text, parser.SkipObjectResolution))
	var out []object
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		name := fn.Name.Name
		loc := object{"kind": "symbol", "name": name, "line": set.PositionFor(fn.Pos(), false).Line, "path": file}
		if strings.HasSuffix(file, "_test.go") && goTestName.MatchString(name) {
			loc["kind"], loc["runner"], loc["suite"] = "test", "go", []string{}
		}
		fn.Name.Name = "_"
		var buf strings.Builder
		checked(format.Node(&buf, set, fn))
		loc["fingerprint"] = hash([]byte(buf.String()))
		out = append(out, loc)
	}
	return out
}

func (x *memory) targets() []object {
	var out []object
	batch := map[string]string{}
	flush := func() {
		if len(batch) == 0 {
			return
		}
		targets := take(x.w.Discover(Scan{Schema: 1, Sources: batch, Bindings: true})).Targets
		out = append(out, targets...)
		batch = map[string]string{}
	}
	for _, path := range x.codeFiles() {
		if strings.HasSuffix(path, ".go") {
			out = append(out, goFacts(path, x.read(path))...)
			continue
		}
		if x.w.Discover == nil {
			continue
		}
		batch[path] = x.read(path)
		if len(batch) == 256 {
			flush()
		}
	}
	flush()
	return out
}

func selector(t object) string {
	return canonical([]any{t["kind"], t["runner"], t["path"], t["name"], t["suite"]})
}

func found(rows []object, t object) []object {
	result := []object{}
	key := selector(t)
	for _, r := range rows {
		if selector(r) == key {
			result = append(result, r)
		}
	}
	return result
}

func location(t object) object {
	result := object{}
	for _, key := range []string{"kind", "path", "line", "name", "runner", "suite"} {
		if v, ok := t[key]; ok {
			result[key] = v
		}
	}
	return result
}

func locations(rows []object) []object {
	result := []object{}
	for _, row := range rows {
		result = append(result, location(row))
	}
	return result
}

func (x *memory) external(t object) string {
	a := x.adapters[field(t, "runner")]
	if a == nil || a["version"] != float64(1) {
		return ""
	}
	files := []string{field(t, "path"), field(a, "module")}
	files = append(files, stringList(a["inputs"])...)
	inputs := []string{canonical(a)}
	for _, p := range files {
		inputs = append(inputs, hash([]byte(x.read(p))))
	}
	return fingerprint(inputs)
}

func movedTargets(prior, next []object, old object) []object {
	result := []object{}
	for _, t := range next {
		if t["kind"] != old["kind"] || t["runner"] != old["runner"] || t["fingerprint"] != old["fingerprint"] ||
			selector(t) == selector(old) {
			continue
		}
		if !slices.ContainsFunc(found(prior, t),
			func(p object) bool { return p["fingerprint"] == old["fingerprint"] }) {
			result = append(result, location(t))
		}
	}
	return result
}

func (x *memory) compareBinding(base *memory, id string, prior, next []object) object {
	a, b := base.symbols[id], x.symbols[id]
	row := object{"key": x.repoID + "/" + id, "status": "stable", "kind": a["kind"]}
	if a == nil {
		row["kind"], row["matches"] = b["kind"], locations(found(next, b))
		return markReview(row, "binding-added")
	}
	changed := !slices.Equal(sorted(base.duties[id]), sorted(x.duties[id])) || a["kind"] != b["kind"]
	old, newer := base.external(a), x.external(b)
	if old != "" || newer != "" {
		row["before"], row["matches"] = a, []object{}
		if b == nil {
			return markReview(row, "binding-removed")
		}
		row["matches"] = []object{b}
		if selector(a) != selector(b) {
			return markReview(row, "locator-changed")
		}
		if changed {
			return markReview(row, "obligation-changed")
		}
		if old != newer {
			return markReview(row, "body-changed")
		}
		return row
	}
	matches := found(prior, a)
	require(len(matches) == 1, "unresolved base target %s", row["key"])
	t := matches[0]
	row["before"] = location(t)
	if b == nil {
		return markReview(row, "binding-removed")
	}
	same, moved := found(next, a), movedTargets(prior, next, t)
	row["matches"], row["suggestions"] = locations(same), moved
	if selector(a) != selector(b) {
		row["proposed"] = locations(found(next, b))
		markReview(row, "locator-changed")
	}
	if changed {
		return markReview(row, "obligation-changed")
	}
	if row["reason"] != nil {
		return row
	}
	return checkTarget(row, t, same, moved)
}

func checkTarget(row, t object, same, moved []object) object {
	switch {
	case len(same) > 1:
		return markReview(row, "multiple-targets")
	case len(same) == 0 && len(moved) == 1:
		return markReview(row, "possible-move")
	case len(same) == 0 && len(moved) > 1:
		return markReview(row, "ambiguous-move")
	case len(same) == 0:
		return markReview(row, "target-missing")
	case len(moved) > 0:
		return markReview(row, "competing-copy")
	case same[0]["fingerprint"] != t["fingerprint"]:
		return markReview(row, "body-changed")
	default:
		return row
	}
}

func (w *workspace) compare(base *revision) object {
	prior, current := base.index(), w.revision("").index()
	require(prior.repoID == current.repoID, "repository identity mismatch")
	rows := []object{}
	for _, id := range unique(append(keys(prior.rules), keys(current.rules)...)) {
		rows = append(rows, current.compareText(prior, id))
	}
	ids := unique(append(keys(prior.symbols), keys(current.symbols)...))
	if len(ids) > 0 {
		a, b := prior.targets(), current.targets()
		for _, id := range ids {
			rows = append(rows, current.compareBinding(prior, id, a, b))
		}
	}
	count := 0
	for _, r := range rows {
		if r["status"] == "review" {
			count++
		}
	}
	return object{"base": base.commit, "review": count, "rows": rows}
}
