package poise

import (
	"context"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func verifierInput(graph object, runs []Execution) object {
	g := maps.Clone(graph)
	result := object{"graph": g, "runs": runs, "snapshots": g["snapshots"]}
	journeys := entries(g["journeys"])
	if len(journeys) == 0 {
		return result
	}
	checks := slices.Clone(entries(g["checks"]))
	loc := maps.Clone(obj(g["locations"]))
	edges := verificationEdges(g)
	observations, evidence := observedRuns(journeys, runs)
	for _, j := range journeys {
		key, test := field(j, "key"), obj(j["test"])
		for _, o := range entries(j["outcomes"]) {
			prefix := key + "/" + field(o, "id")
			hit := observations[prefix]
			passed := hit.Status == "passed" && hit.Observed == number(o["occurrences"])
			for _, rule := range stringList(o["rules"]) {
				k := prefix + "/" + rule
				checks = append(checks, object{"key": k, "rule": rule})
				line := number(o["line"])
				if line == 0 {
					line = max(1, number(obj(loc[key])["line"]))
				}
				loc[k] = object{"path": test["path"], "line": line, "name": field(test, "name") + " / " + field(o,
					"id")}
				edges = append(edges, []string{k, "verifies", rule})
				if !truth(o["review"]) && (passed || hit.Status == "failed") {
					evidence = append(evidence, object{"key": k, "passed": passed})
				}
			}
		}
	}
	for _, rule := range entries(g["rules"]) {
		require(slices.ContainsFunc(checks, func(c object) bool { return c["rule"] == rule["key"] }),
			"No evidence linked to %s. Link a standalone check or a "+
				"named journey outcome. A step reference alone does not count.", rule["key"])
	}
	g["edges"], g["checks"], g["journeys"], g["locations"] = edges, checks, []object{}, loc
	result["runs"] = evidence
	return result
}

func (w *workspace) verified(r Report, m object, f flags) bool {
	if len(w.graph.Rules) == 0 && !f.has("stele") {
		m["verifier"] = object{"skipped": "Journey only. No rules declared."}
		return true
	}
	if w.Verify == nil {
		require(!f.has("stele"), "supply the independent verifier for --stele")
		return true
	}
	v := take(w.Verify(verifierInput(obj(m["graph"]), r.Runs)))
	passed := v["verdict"] == "pass"
	delete(v, "verdict")
	m["verifier"] = v
	if f.has("stele") {
		m["stele"] = v
	}
	return passed
}

func (w *workspace) gate(result object, ids []string) {
	s := w.changes()
	s.policy = w.policyForRepo()
	require(s.policy != nil, "Use --require-review with POISE_REVIEW_POLICY and a full check.")
	r := w.reader(flags{})
	take(r.loadSaved([]byte(canonical(result)), w.graph, w.facts.EvidenceKey))
	c := w.coverage(r)
	accepted := truth(result["executionPassed"])
	heads := object{}
	approved := map[string]bool{}
	decisions := []object{}
	for _, id := range ids {
		v := s.detail(id, c)
		a := obj(v["approval"])
		ok := a["status"] == "approved" && !truth(v["reviewRequired"])
		if ok {
			heads[id] = a["head"]
			for _, row := range entries(v["rules"]) {
				approved[field(row, "key")] = true
			}
		}
		accepted = accepted && ok
		decisions = append(decisions, object{
			"change": id, "revision": v["revision"], "approval": a,
			"satisfies": ok, "evidence": v["evidence"],
		})
	}
	remaining := slices.DeleteFunc(stringList(result["review"]), func(key string) bool { return approved[key] })
	delete(result, "review")
	if len(remaining) > 0 {
		result["review"] = remaining
	}
	result["passed"], result["decisions"], result["reviewHeads"] = accepted && len(remaining) == 0, decisions, heads
}

func (w *workspace) retain(clips map[string]string, id string) {
	for k, name := range clips {
		if strings.HasPrefix(name, w.dir+"/.poise/.local/runs/") {
			continue
		}
		path := ".poise/.local/runs"
		if err := w.root.Mkdir(path, 0o700); !os.IsExist(err) {
			checked(err)
		}
		checked(w.regular(path, true))
		path += "/" + id
		if err := w.root.Mkdir(path, 0o700); !os.IsExist(err) {
			checked(err)
		}
		checked(w.regular(path, true))
		dest := path + "/" + uniqueID("clip") + filepath.Ext(name)
		source := take(w.root.Open(take(filepath.Rel(w.dir, name))))
		file := take(w.root.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600))
		_, err := io.Copy(file, source)
		_ = source.Close()
		checked(file.Close())
		checked(err)
		clips[k] = filepath.Join(w.dir, dest)
	}
}

func (w *workspace) options(f flags, save *saveRun, prior Report, events *[]object) Options {
	o := Options{
		Adapter: w.Execute, Identity: w.Identity, Previous: &prior, Affected: f.has("affected"),
		DryRun: f.has("dry-run"),
	}
	for key, ids := range w.facts.Review {
		if len(ids) > 0 {
			o.Refresh = append(o.Refresh, key)
		}
	}
	if w.Execute != nil {
		o.Adapter = func(ctx context.Context, req Request) (Response, error) {
			enrichRequest(&req, w.graph)
			if save != nil && len(req.Journeys) > 0 {
				ids := []string{}
				for _, j := range req.Journeys {
					ids = append(ids, j.Key)
				}
				*events = append(*events, object{"event": "journey.started", "keys": ids})
				checked(save.finish(object{"events": *events, "incomplete": true, "id": save.id, "pid": os.Getpid()}))
			}
			return w.Execute(ctx, req)
		}
	}
	return o
}

func (w *workspace) report(r Report, f flags) object {
	result := asObject(r)
	delete(result, "scope")
	delete(result, "schema")
	result["engine"], result["graph"], result["evidenceKey"] = "go", w.graphObject(), w.facts.EvidenceKey
	pass := w.verified(r, result, f)
	if f.has("base") {
		comparison := w.compare(w.revision(f.one("base")))
		result["comparison"] = comparison
		pass = pass && number(comparison["review"]) == 0
	}
	ids := f["require-review"]
	if ref := f.one("archive-base"); ref != "" {
		delta := w.archiveDelta(w.revision(ref))
		result["archives"] = delta
		for _, id := range stringList(delta["changes"]) {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	result["passed"] = pass && r.Passed
	if f.has("save") || len(ids) > 0 {
		result["executionPassed"] = pass && !slices.ContainsFunc(r.Diagnostics,
			func(d Diagnostic) bool { return d.Kind != "rule" })
	}
	if len(ids) > 0 {
		w.gate(result, ids)
	}
	return result
}

func (w *workspace) checkProject(f flags) object {
	affected, dry := f.has("affected"), f.has("dry-run")
	require(!affected || !f.has("full"), "Choose --full or --affected.")
	require(!dry || affected && !f.has("save") && !f.has("stele") && !f.has("base"),
		"Usage: poise check [ROOT] --affected --dry-run")
	require(!f.has("archive-base") || !affected, "Use --archive-base REF with one full check.")
	ids := f["require-review"]
	require(len(ids) == len(unique(ids)), "Expected a unique change ID.")
	require(len(ids) == 0 || !affected && os.Getenv("POISE_REVIEW_POLICY") != "",
		"Use --require-review with POISE_REVIEW_POLICY and a full check.")
	if !dry && !f.has("") && w.exists(changesDir) {
		f["save"] = []string{"true"}
	}
	var prior Report
	if affected {
		prior = previous(w.dir)
	}
	var save *saveRun
	if f.has("save") {
		save = take(beginSave(w.dir, &Report{}))
		defer save.close()
	}
	w.loadGraph(nil)
	events := []object{}
	r := take(RunCheck(context.Background(), w.dir, w.options(f, save, prior, &events)))
	require(maps.Equal(w.graph.Snapshots, r.Snapshots), "Inputs changed during verification")
	if dry {
		return object{"engine": "go", "dryRun": true, "selection": r.Selection}
	}
	if save != nil {
		w.retain(r.Clips, save.id)
	}
	result := w.report(r, f)
	if save != nil {
		record := maps.Clone(result)
		record["id"], record["events"] = save.id, events
		for _, k := range []string{"graph", "verifier", "stele", "decisions", "comparison", "archives"} {
			delete(record, k)
		}
		checked(save.finish(record))
	}
	for _, k := range []string{"nativeAdapter", "nativeDigest", "reviewHeads"} {
		delete(result, k)
	}
	return result
}

func observedRuns(journeys []object, runs []Execution) (map[string]Observation, []object) {
	observations := map[string]Observation{}
	evidence := []object{}
	for _, run := range runs {
		if !slices.ContainsFunc(journeys, func(j object) bool { return j["key"] == run.Key }) {
			evidence = append(evidence, asObject(run))
		}
		for _, o := range run.Outcomes {
			observations[run.Key+"/"+o.ID] = o
		}
	}
	return observations, evidence
}

func verificationEdges(g object) []any {
	edges := []any{}
	items, _ := g["edges"].([]any)
	for _, v := range items {
		edge := stringList(v)
		if !slices.Contains([]string{"hasStep", "covers", "relatesTo"}, edge[1]) {
			edges = append(edges, v)
		}
	}
	return edges
}
