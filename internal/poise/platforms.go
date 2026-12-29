package poise

import (
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
)

// PlatformLink groups navigation targets and existing evidence for one rule.
// A discovered test is not a request to execute it and cannot satisfy the rule.
type PlatformLink struct {
	Rule     string   `json:"rule"`
	Platform string   `json:"platform"`
	Code     []string `json:"code,omitempty"`
	Tests    []string `json:"tests,omitempty"`
	Symbols  []string `json:"symbols,omitempty"`
	Checks   []string `json:"checks,omitempty"`
	Journeys []string `json:"journeys,omitempty"`
}

type LanguageLookup func(extension string, sources map[string]string) ([]Candidate, error)

var ErrLanguageUnavailable = errors.New("no language adapter configured")

func sourceRef(value string) (string, string) {
	p, name, ok := strings.Cut(value, "#")
	require(ok && name != "" && take(projectPath(p)) == p && !unsafePrompt.MatchString(name),
		"expected FILE#NAME, got %q", value)
	return p, name
}
func (l PlatformLink) key() string { return l.Rule + "/" + l.Platform }

func bindPlatforms(g *Graph, groups []links, repo string) error {
	_, err := attempt(func() bool {
		seen := map[string]bool{}
		for _, group := range groups {
			for _, l := range group.Platforms {
				require(!seen[l.key()], "duplicate platform link %s", l.key())
				seen[l.key()] = true
				l.validate(*g, repo)
				g.Platforms = append(g.Platforms, l)
			}
		}
		slices.SortFunc(g.Platforms, func(a, b PlatformLink) int { return strings.Compare(a.key(), b.key()) })
		return true
	})
	return err
}

func (l PlatformLink) validate(g Graph, repo string) {
	rule := repo + "/" + l.Rule
	require(identifier.MatchString(l.Platform) && identifier.MatchString(l.Rule) && slices.ContainsFunc(g.Rules,
		func(r Rule) bool { return r.Key == rule }), "invalid rule or platform %s", l.key())
	require(len(l.Code)+len(l.Tests)+len(l.Symbols)+len(l.Checks)+len(l.Journeys) > 0, "empty platform link")
	for _, values := range [][]string{l.Code, l.Tests, l.Symbols, l.Checks, l.Journeys} {
		require(len(values) == len(unique(slices.Clone(values))), "duplicate platform target")
	}
	for _, v := range slices.Concat(l.Code, l.Tests) {
		sourceRef(v)
	}
	verify := func(ids []string, rel string) {
		for _, id := range ids {
			require(slices.Contains(g.Edges, [3]string{repo + "/" + id, rel, rule}), "%s does not %s %s", id, rel, rule)
		}
	}
	verify(l.Symbols, "implements")
	verify(l.Checks, "verifies")
	for _, id := range l.Journeys {
		require(slices.ContainsFunc(g.Journeys, func(j Journey) bool {
			return j.Key == repo+"/"+id && slices.ContainsFunc(j.Steps, func(step string) bool {
				return slices.Contains(g.Edges, [3]string{step, "relatesTo", rule})
			})
		}), "journey %s is unrelated to %s", id, rule)
	}
}

func (c *checkout) scanFile(file string, opt ShowOptions) ([]Candidate, error) {
	body, err := c.read(file)
	if err != nil {
		return nil, err
	}
	ext := path.Ext(file)
	switch ext {
	case ".go":
		return goCandidates(file, string(body))
	case ".ts", ".tsx", ".js", ".mjs", ".mts", ".cjs", ".cts":
		if opt.Discover != nil {
			hits, err := opt.Discover(Scan{Schema: 1, Sources: map[string]string{file: string(body)}})
			return hits.Candidates, err
		}
	}
	if opt.Languages == nil {
		return nil, ErrLanguageUnavailable
	}
	return opt.Languages(ext, map[string]string{file: string(body)})
}

func (w *workspace) discoverFiles(files []string) object {
	require(len(files) > 0, "usage: poise discover FILE ...")
	rows := []Candidate{}
	for _, file := range unique(files) {
		name := take(projectPath(file))
		hits, err := w.scanFile(name, ShowOptions{Discover: w.Discover, Languages: w.Languages})
		if err != nil {
			checked(fmt.Errorf("%s: %w", name, err))
		}
		rows = append(rows, hits...)
	}
	return object{"schema": 1, "candidates": rows}
}

type sourceIndex struct {
	c      *checkout
	opt    ShowOptions
	files  map[string][]Candidate
	status map[string]string
}

func (x *sourceIndex) lookup(ref, kind string) object {
	file, name := sourceRef(ref)
	if _, ok := x.files[file]; !ok {
		hits, err := x.c.scanFile(file, x.opt)
		x.files[file] = hits
		switch {
		case errors.Is(err, ErrLanguageUnavailable):
			x.status[file] = "adapter unavailable"
		case os.IsNotExist(err):
			x.status[file] = "missing"
		case err != nil:
			checked(err)
		}
	}
	row := object{"path": file, "name": name, "status": "missing"}
	if x.status[file] != "" {
		row["status"] = x.status[file]
		return row
	}
	for _, candidate := range x.files[file] {
		if candidate.Kind != kind || candidate.Path != file || candidate.Name != name {
			continue
		}
		if row["line"] != nil {
			delete(row, "line")
			row["status"] = "ambiguous"
			return row
		}
		row["status"], row["line"] = "discovered", candidate.Line
	}
	return row
}

func (l PlatformLink) sources(x *sourceIndex) object {
	code, tests := []object{}, []object{}
	for _, ref := range l.Code {
		code = append(code, x.lookup(ref, "symbol"))
	}
	for _, ref := range l.Tests {
		tests = append(tests, x.lookup(ref, "test"))
	}
	return object{"platform": l.Platform, "code": code, "tests": tests}
}

func platformSubset(items []object, fieldName string, ids []string, repo string) []object {
	out := []object{}
	for _, row := range items {
		if slices.Contains(ids, strings.TrimPrefix(field(row, fieldName), repo+"/")) {
			out = append(out, row)
		}
	}
	return out
}

func (c *checkout) platformView(g Graph, view object, opt ShowOptions) {
	if len(g.Platforms) == 0 {
		return
	}
	x := &sourceIndex{c, opt, map[string][]Candidate{}, map[string]string{}}
	for _, row := range entries(view["rules"]) {
		list := []object{}
		for _, l := range g.Platforms {
			if l.Rule != row["id"] {
				continue
			}
			group := l.sources(x)
			group["code"] = append(entries(group["code"]), platformSubset(entries(row["code"]), "key", l.Symbols,
				c.config.Repo)...)
			group["checks"] = platformSubset(entries(row["checks"]), "key", l.Checks, c.config.Repo)
			group["steps"] = platformSubset(entries(row["steps"]), "journey", l.Journeys, c.config.Repo)
			list = append(list, group)
		}
		if len(list) > 0 {
			row["platforms"] = list
		}
	}
}

const platformFile = ".poise/links/platforms.json"

func (w *workspace) linkPlatform(f flags) object {
	require(!f.has("") && f.has("rule") && f.has("platform"), "use link --rule ID --platform NAME")
	l := PlatformLink{
		Rule: strings.TrimPrefix(f.one("rule"), w.config.Repo+"/"), Platform: f.one("platform"),
		Code: sorted(f["code"]), Tests: sorted(f["test"]), Symbols: sorted(f["symbol"]), Checks: sorted(f["check"]),
		Journeys: sorted(f["journey"]),
	}
	l.validate(w.graph, w.config.Repo)
	x := &sourceIndex{
		w.checkout,
		ShowOptions{Discover: w.Discover, Languages: w.Languages},
		map[string][]Candidate{},
		map[string]string{},
	}
	locations := l.sources(x)
	for _, key := range []string{"code", "tests"} {
		for _, v := range entries(locations[key]) {
			require(v["status"] == "discovered", "%s: %s#%s", v["status"], v["path"], v["name"])
		}
	}
	result := object{"schema": 1, "link": l, "file": platformFile, "dryRun": f.has("dry-run")}
	for _, existing := range w.graph.Platforms {
		if existing.key() != l.key() {
			continue
		}
		require(canonical(existing) == canonical(l), "different links already exist for %s", l.key())
		result["unchanged"] = true
		return result
	}
	doc := object{}
	if w.exists(platformFile) {
		doc = decode[object]([]byte(w.readFile(platformFile)))
		require(doc != nil, "invalid platform links")
	}
	all := append(entries(doc["platforms"]), asObject(l))
	slices.SortFunc(all, func(a, b object) int {
		return strings.Compare(field(a, "rule")+"/"+field(a, "platform"), field(b, "rule")+"/"+field(b, "platform"))
	})
	doc["platforms"] = all
	writes := map[string]string{platformFile: pretty(doc)}
	w.plan(writes)
	if !f.has("dry-run") {
		w.commit(writes)
	}
	return result
}
