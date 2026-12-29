package poise

import (
	"context"
	"maps"
	"strings"
)

type (
	foreign  struct{ key, kind, rule string }
	projects map[string]*workspace
)

func (w *workspace) catalog() map[string]foreign {
	repo := w.config.Repo
	out := map[string]foreign{}
	add := func(kind string, m object) {
		id := field(m, "id")
		require(identifier.MatchString(id) && out[id].key == "", "invalid or duplicate ID %s", id)
		out[id] = foreign{repo + "/" + id, kind, field(m, "rule")}
	}
	v := w.revision("")
	for _, group := range v.rows("links") {
		for _, kind := range []string{"symbol", "rule", "document", "feature", "check"} {
			for _, m := range objects(group, kind+"s") {
				add(kind, m)
			}
		}
	}
	for _, j := range v.rows("journeys") {
		add("journey", j)
		for _, step := range objects(j, "steps") {
			add("step", step)
		}
	}
	for _, screen := range v.rows("screens") {
		add("screen", screen)
	}
	return out
}

func (set projects) load() {
	catalogs := map[string]map[string]foreign{}
	for repo, w := range set {
		catalogs[repo] = w.catalog()
	}
	for _, repo := range keys(set) {
		w := set[repo]
		w.library = true
		w.imported = map[string]foreign{}
		for alias, data := range w.config.Imports {
			def := decode[object](data)
			owner := field(def, "repo")
			require(identifier.MatchString(alias) && set[owner] != nil, "missing import %s", alias)
			for id, ref := range catalogs[owner] {
				if ref.rule != "" {
					rule := catalogs[owner][ref.rule]
					require(rule.kind == "rule", "unresolved imported check %s", id)
					ref.rule = rule.key
					w.imported[ref.rule] = rule
				}
				w.imported[alias+"/"+id] = ref
			}
		}
		w.loadGraph(nil)
		require(w.inputs.Watched == nil, "Runtime coverage requires a single project without imports.")
	}
	for _, w := range set {
		for alias, data := range w.config.Imports {
			def := decode[object](data)
			owner := field(def, "repo")
			require(set[owner] != nil && set[owner].graph.Snapshots[owner] == def["snapshot"],
				"snapshot mismatch %s", alias)
		}
		for _, file := range keys(w.originals) {
			w.readFile(file)
		}
	}
}

func (set projects) combine() *workspace {
	first := set[keys(set)[0]]
	w := &workspace{checkout: first.checkout, Client: first.Client, dir: first.dir}
	g := Graph{
		Schema: 1, Snapshots: map[string]string{}, Locations: map[string]Location{}, Rules: []Rule{},
		Checks: []Check{}, Journeys: []Journey{}, Screens: []Screen{}, Edges: [][3]string{},
	}
	ids := []string{}
	for _, repo := range keys(set) {
		project := set[repo]
		graph := project.graph
		maps.Copy(g.Snapshots, graph.Snapshots)
		maps.Copy(g.Locations, graph.Locations)
		for _, link := range graph.Platforms {
			link.Rule = repo + "/" + link.Rule
			g.Platforms = append(g.Platforms, link)
		}
		g.Rules = append(g.Rules, graph.Rules...)
		g.Checks = append(g.Checks, graph.Checks...)
		g.Journeys = append(g.Journeys, graph.Journeys...)
		g.Screens = append(g.Screens, graph.Screens...)
		g.Edges = append(g.Edges, graph.Edges...)
		ids = append(ids, project.evidenceID)
	}
	g.sort()
	for i, e := range g.Edges {
		require(i == 0 || g.Edges[i-1] != e, "duplicate edge")
	}
	w.graph = g
	w.inputs = &Inputs{}
	w.facts.EvidenceKey = "v1:" + fingerprint(sorted(ids))
	w.facts.Graph = publicGraph(g, w.facts.EvidenceKey, nil, nil)
	// Also reject parent cycles spanning repositories.
	g.screenIndex(flags{}).rows()
	return w
}

func (set projects) check(w *workspace, f flags) object {
	r := Report{Snapshots: w.graph.Snapshots, Clips: map[string]string{}}
	for _, repo := range keys(set) {
		p := set[repo]
		if len(p.graph.Checks)+len(p.graph.Journeys) == 0 {
			continue
		}
		require(p.Execute != nil, "supply a trusted executable adapter")
		req := Request{1, p.graph.Snapshots, p.graph.Checks, p.graph.Journeys}
		resp := take(p.Execute(context.Background(), req))
		checked(r.accept(p.dir, req, resp))
	}
	for _, p := range set {
		next := openWorkspace(p.dir, p.Client)
		defer next.close()
		next.library, next.imported = true, p.imported
		after := take(next.load())
		require(maps.Equal(p.graph.Snapshots, after.Snapshots), "Inputs changed during verification")
	}
	require(len(r.Runs) > 0, "No linked checks available.")
	r.Result = take(replay(w.graph, Evidence{Snapshots: r.Snapshots, Runs: r.Runs},
		Result{Schema: 1, Scope: "execution-and-wording", Diagnostics: []Diagnostic{}}))
	for _, d := range r.Diagnostics {
		if d.Kind == "rule" {
			r.Review = append(r.Review, d.Key)
		}
	}
	result := asObject(r)
	for _, key := range []string{"schema", "scope", "nativeDigest", "nativeAdapter", "evidenceKeys"} {
		delete(result, key)
	}
	result["graph"], result["engine"], result["evidenceKey"] = w.facts.Graph, "go", w.facts.EvidenceKey
	if f.has("stele") {
		result["passed"] = w.verified(r, result, f) && r.Passed
	} else {
		result["verifier"] = object{"skipped": "Multiple repositories. Use --stele for independent verification."}
	}
	return result
}

// MultiProject verifies every pinned import and runs each adapter in its own checkout.
func MultiProject(roots []string, clients []Client, cmd string, args []string) (object, error) {
	return attempt(func() object {
		require(len(roots) > 1 && len(roots) == len(clients), "expected one client per checkout")
		set := projects{}
		for i, dir := range roots {
			w := openWorkspace(dir, clients[i])
			defer w.close()
			w.config = decode[config]([]byte(w.readFile(configPath)))
			id := w.config.Repo
			require(identifier.MatchString(id) && set[id] == nil, "invalid or duplicate repository ID")
			set[id] = w
		}
		set.load()
		w := set.combine()
		switch cmd {
		case "screens":
			m := w.screens(parse(args, "screen platform journey rule feature run"))
			delete(m, "evidenceKeys")
			return m
		case "check":
			require(!strings.Contains(strings.Join(args, " "), "--base"), "Compare against a single repository.")
			return set.check(w, parse(args, "stele? full?"))
		default:
			return w.facts.Graph
		}
	})
}
