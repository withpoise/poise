package poise

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

const changesDir = ".poise/changes"

var reserved = []string{"open", "resolve", "apply", "close", "archive"}

func changeFile(id string) string { return changesDir + "/" + id + ".json" }

type proposal struct {
	Format   int         `json:"format"`
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Intent   string      `json:"intent,omitempty"`
	Base     string      `json:"base,omitempty"`
	Rules    []edit      `json:"rules"`
	Resolves []parentRef `json:"resolves,omitempty"`
	Closed   string      `json:"closed,omitempty"`
	Archive  *receipt    `json:"archive,omitempty"`
}
type edit struct {
	Key    string `json:"key"`
	Before string `json:"before"`
	After  string `json:"after"`
}
type parentRef struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}
type receipt struct {
	Version  int    `json:"version"`
	Revision string `json:"revision"`
	Decision string `json:"decision"`
	Run      string `json:"reviewedRun"`
}

func (p proposal) validate(repo string) {
	require(p.Format == 1 && identifier.MatchString(p.ID) && !slices.Contains(reserved, p.ID) &&
		strings.TrimSpace(p.Title) != "" && len(p.Rules) > 0, "Invalid change declaration %s", p.ID)
	seen := map[string]bool{}
	for _, e := range p.Rules {
		require(strings.HasPrefix(e.Key, repo+"/") && identifier.MatchString(strings.TrimPrefix(e.Key, repo+"/")) &&
			!seen[e.Key] && strings.TrimSpace(e.Before) != "", "Foreign or repeated rule %s", e.Key)
		seen[e.Key] = true
		require(e.Before != e.After && !strings.Contains(e.After, "<!--p:") && !strings.Contains(e.After, "\r"),
			"Supply changed prose without a rule marker for %s", e.Key)
		blocks := paragraphs("", e.After)
		require(len(blocks) == 1 && blocks[0].text == e.After, "Expected one Markdown paragraph for %s", e.Key)
	}
	require(len(p.Resolves) != 1, "invalid resolution")
	if a := p.Archive; a != nil {
		require(a.Version == 1 && digest.MatchString(a.Revision) && digest.MatchString(a.Decision) &&
			runID.MatchString(a.Run) &&
			p.Closed == "", "invalid archive receipt")
	}
}

type changeSet struct {
	*workspace
	items      map[string]proposal
	superseded map[string]string
	overlaps   []object
	archives   map[string]*receipt
	policy     *reviewPolicy
}

func (w *workspace) changes() *changeSet {
	s := &changeSet{
		workspace: w, items: map[string]proposal{}, superseded: map[string]string{},
		archives: map[string]*receipt{}, overlaps: []object{},
	}
	for _, file := range w.jsonFiles(changesDir) {
		text := w.readFile(file)
		var p proposal
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.DisallowUnknownFields()
		checked(decoder.Decode(&p))
		require(canonical(asObject(p)) == canonical(decode[object]([]byte(text))), "Invalid change declaration %s",
			file)
		p.validate(w.config.Repo)
		require(changeFile(p.ID) == file, "Change ID must match %s", file)
		if p.Archive != nil {
			s.archives[p.ID] = p.Archive
			p.Archive = nil
			w.verifyReceipt(p, s.archives[p.ID])
		}
		s.items[p.ID] = p
	}
	for _, id := range keys(s.items) {
		s.checkParents(s.items[id])
	}
	s.conflicts()
	return s
}

func (s *changeSet) checkParents(p proposal) {
	for _, ref := range p.Resolves {
		prior, ok := s.items[ref.ID]
		require(ok && prior.ID != p.ID && prior.Closed == "" && s.archives[ref.ID] == nil &&
			hash([]byte(canonical(prior))) == ref.Digest,
			"Missing or changed proposal %s in resolution %s", ref.ID, p.ID)
		require(s.superseded[ref.ID] == "", "Competing resolutions of %s", ref.ID)
		for _, e := range prior.Rules {
			require(slices.ContainsFunc(p.Rules, func(r edit) bool { return e.Key == r.Key }),
				"Resolution drops rules from %s", ref.ID)
		}
		s.superseded[ref.ID] = p.ID
	}
}

func (s *changeSet) active(id string) bool {
	p, ok := s.items[id]
	return ok && p.Closed == "" && s.superseded[id] == "" && s.archives[id] == nil
}

func (s *changeSet) open(id string) proposal {
	require(s.active(id), "Change is no longer open or missing · %s", id)
	return s.items[id]
}

func (s *changeSet) choose(id string) string {
	if id != "" {
		return id
	}
	ids := []string{}
	for _, k := range keys(s.items) {
		if s.active(k) {
			ids = append(ids, k)
		}
	}
	require(len(ids) > 0, "No open changes. Run poise changes --all for history.")
	require(len(ids) == 1, "Choose a change ID: %s", strings.Join(ids, ", "))
	return ids[0]
}

func (s *changeSet) conflicts() {
	groups := map[string][]object{}
	for _, id := range keys(s.items) {
		if !s.active(id) {
			continue
		}
		for _, r := range s.items[id].Rules {
			groups[r.Key] = append(groups[r.Key], object{"id": id, "before": r.Before, "after": r.After})
		}
	}
	for _, key := range keys(groups) {
		rows := groups[key]
		if len(rows) < 2 {
			continue
		}
		ids := []string{}
		different := false
		for _, r := range rows {
			ids = append(ids, field(r, "id"))
			different = different || rows[0]["before"] != r["before"] || rows[0]["after"] != r["after"]
		}
		s.overlaps = append(s.overlaps, object{"rule": key, "changes": ids, "divergent": different, "proposals": rows})
	}
}

func (s *changeSet) overlap(id string) []object {
	rows := []object{}
	for _, o := range s.overlaps {
		if slices.Contains(stringList(o["changes"]), id) {
			rows = append(rows, o)
		}
	}
	return rows
}

func divergent(rows []object) bool {
	return slices.ContainsFunc(rows, func(o object) bool { return truth(o["divergent"]) })
}

func (s *changeSet) resolve(p *proposal, ids []string, edits map[string]string) {
	require(len(ids) == 2 && ids[0] != ids[1], "expected two distinct changes")
	merged := map[string]edit{}
	shared := false
	for _, id := range ids {
		prior := s.open(id)
		p.Resolves = append(p.Resolves, parentRef{id, hash([]byte(canonical(prior)))})
		for _, r := range prior.Rules {
			if a, ok := merged[r.Key]; ok {
				shared = true
				require(a.Before == r.Before, "Different baselines for %s", r.Key)
				if a.After != r.After {
					require(edits[r.Key] != "", "Supply --rule ID --text TEXT for %s", r.Key)
					r.After = edits[r.Key]
					delete(edits, r.Key)
				}
			}
			merged[r.Key] = r
		}
	}
	require(shared && len(edits) == 0, "No shared divergent rule to resolve")
	for _, key := range keys(merged) {
		p.Rules = append(p.Rules, merged[key])
	}
}

func (s *changeSet) start(p *proposal, ref string, edits map[string]string) {
	base := s.revision(ref)
	idx := base.index()
	require(idx.repoID == s.config.Repo, "Different project at base")
	if ref != "" {
		p.Base = base.commit
	}
	if ref != "" && len(edits) == 0 {
		for _, rule := range s.graph.Rules {
			old := idx.marked[strings.TrimPrefix(rule.Key, s.config.Repo+"/")]
			if old.line != 0 && old.text != rule.Text {
				edits[rule.Key] = rule.Text
			}
		}
	}
	require(len(edits) > 0, "Specify --rule ID --text TEXT or use --base REF with changed wording.")
	for _, key := range keys(edits) {
		id := strings.TrimPrefix(key, s.config.Repo+"/")
		prior := idx.marked[id]
		require(prior.line != 0, "Expected existing inline rule %s", key)
		require(hash([]byte(prior.text)) == idx.rules[id].Anchor.Paragraph,
			"Unreviewed baseline for %s. Select an accepted --base REF.", key)
		p.Rules = append(p.Rules, edit{key, prior.text, edits[key]})
	}
}

func (s *changeSet) createChange(resolve bool, f flags) object {
	p := proposal{Format: 1, ID: f.one(""), Title: strings.TrimSpace(f.one("title")), Intent: f.one("intent")}
	if resolve {
		p.ID = f.one("as")
	}
	require(identifier.MatchString(p.ID) && s.items[p.ID].ID == "", "Invalid ID or change already exists · %s", p.ID)
	edits := map[string]string{}
	require(len(f["rule"]) == len(f["text"]), "use --rule ID --text TEXT")
	for i, key := range f["rule"] {
		if !strings.Contains(key, "/") {
			key = s.config.Repo + "/" + key
		}
		require(edits[key] == "", "Repeated rule %s", key)
		edits[key] = strings.TrimSpace(f["text"][i])
		require(edits[key] != "", "missing wording")
	}
	if resolve {
		s.resolve(&p, f[""], edits)
	} else {
		s.start(&p, f.one("base"), edits)
	}
	p.validate(s.config.Repo)
	file := changeFile(p.ID)
	s.commit(map[string]string{file: pretty(p)})
	result := asObject(p)
	result["schema"], result["created"] = 1, file
	return result
}

func (s *changeSet) applyChange(id, from string, dry bool) object {
	p := s.open(id)
	require(!divergent(s.overlap(id)), "Resolve overlapping changes before applying %s", id)
	require(from == "" || s.superseded[from] == id, "--from must name a direct parent of %s", id)
	rules := map[string]Rule{}
	for _, r := range s.graph.Rules {
		rules[r.Key] = r
	}
	byFile := map[string][]edit{}
	changes := []edit{}
	for _, e := range p.Rules {
		r := rules[e.Key]
		if r.Text == e.After {
			continue
		}
		parent := slices.ContainsFunc(s.items[from].Rules, func(old edit) bool {
			return old.Key == e.Key &&
				old.After == r.Text
		})
		require(r.Inline && (r.Text == e.Before && !r.Review || parent),
			"Rule has drifted or lacks an inline ID · %s", e.Key)
		require(strings.HasSuffix(strings.ToLower(take(projectPath(r.Source))), ".md"), "expected registered Markdown")
		e.Before = r.Text
		byFile[r.Source] = append(byFile[r.Source], e)
		changes = append(changes, e)
	}
	writes := map[string]string{}
	for file, edits := range byFile {
		writes[file] = s.editDocument(file, edits)
	}
	projected := s.plan(writes)
	review := []string{}
	for _, r := range projected.graph.Rules {
		if r.Review {
			review = append(review, r.Key)
		}
	}
	verifyWording(projected.graph, p, false)
	if !dry {
		s.commit(writes)
	}
	return object{
		"schema": 1, "id": id, "dryRun": dry, "documents": keys(writes), "rules": changes,
		"reviewRequired": review,
	}
}

func verifyWording(g Graph, p proposal, accepted bool) {
	for _, r := range p.Rules {
		require(slices.ContainsFunc(g.Rules, func(v Rule) bool {
			return v.Key == r.Key && v.Text == r.After && (!accepted || !v.Review)
		}), "Could not verify proposed text for %s", r.Key)
	}
}

func (s *changeSet) editDocument(file string, edits []edit) string {
	raw := s.readFile(file)
	eol := "\n"
	if strings.Contains(raw, "\r\n") {
		eol = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	slices.SortFunc(edits, func(a, b edit) int { return s.graph.Locations[b.Key].Line - s.graph.Locations[a.Key].Line })
	for _, e := range edits {
		start := s.graph.Locations[e.Key].Line - 1
		end := start + strings.Count(e.Before, "\n") + 1
		tag := "<!--p:" + strings.TrimPrefix(e.Key, s.config.Repo+"/") + "-->"
		require(start >= 0 && end <= len(lines) && strings.HasSuffix(strings.TrimSpace(lines[end-1]), tag),
			"Rule moved during apply")
		lines = slices.Replace(lines, start, end, strings.Split(e.After+" "+tag, "\n")...)
	}
	return strings.Join(lines, eol)
}

var slug = regexp.MustCompile("[^a-z0-9]+")

func (w *workspace) propose(args []string, jsonMode bool) object {
	if args[0] == "--title" {
		args = args[1:]
	}
	require(len(args) > 0, "Supply a change title")
	title := strings.TrimSpace(args[0])
	id := strings.Trim(slug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	require(identifier.MatchString(id), "Use a title starting with a letter")
	f := parse(args[1:], "rule+ text+ intent base")
	require(!f.has(""), "unexpected change argument")
	f[""], f["title"] = []string{id}, []string{title}
	if !f.has("rule") && !f.has("base") {
		if !jsonMode && w.Confirm != nil {
			var lines bytes.Buffer
			for _, r := range w.graph.Rules {
				if r.Inline {
					fmt.Fprintln(&lines, r.Key, "·", r.Text)
				}
			}
			f["rule"] = []string{take(w.Confirm(lines.String(), "Rule ID: "))}
			f["text"] = []string{take(w.Confirm("", "New wording: "))}
		} else {
			f["base"] = []string{"HEAD"}
		}
	}
	created := w.changes().createChange(false, f)
	fresh := openWorkspace(w.dir, w.Client)
	defer fresh.close()
	fresh.loadGraph(nil)
	changes := fresh.changes()
	if overlaps := changes.overlap(id); len(overlaps) > 0 {
		return object{
			"schema": 1, "id": id, "proposal": created, "overlaps": overlaps, "blocked": true, "state": "overlap",
			"message": "Resolve overlapping changes before applying. Markdown unchanged.",
		}
	}
	applied := changes.applyChange(id, "", false)
	result := w.refreshView(id, false)
	result["blocked"] = false
	maps.Copy(result, object{"proposal": created, "documents": applied["documents"], "message": "Opened " + id +
		". Run poise check."})
	return result
}
