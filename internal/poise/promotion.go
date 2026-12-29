package poise

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"strings"
	"time"
)

type baseline struct {
	file             string
	anchor, document object
}

func (v *revision) anchors(repo string) map[string]baseline {
	anchors := map[string]baseline{}
	for file, doc := range v.rows("links") {
		for _, row := range objects(doc, "rules") {
			a := obj(row["anchor"])
			if !truth(a["inline"]) {
				continue
			}
			k := repo + "/" + field(row, "id")
			require(anchors[k].file == "", "Duplicate baseline %s", k)
			anchors[k] = baseline{file, a, doc}
		}
	}
	return anchors
}

func (w *workspace) archiveDelta(base *revision) object {
	repo := base.repo()
	require(repo == w.config.Repo, "Project differs from archive base.")
	local := w.revision("")
	prior, current := base.anchors(repo), local.anchors(repo)
	old, now := base.rows("changes"), local.rows("changes")
	claimed := map[string]bool{}
	ids, rules := []string{}, []string{}
	for name, m := range old {
		if m["archive"] != nil {
			require(now[name] != nil, "Previously archived change was removed.")
			require(canonical(m) == canonical(now[name]), "Archived change was edited · %s", name)
		}
	}
	s := w.changes()
	for _, id := range keys(s.archives) {
		if old[changeFile(id)]["archive"] != nil {
			continue
		}
		ids = append(ids, id)
		for _, r := range s.items[id].Rules {
			require(!claimed[r.Key] && prior[r.Key].anchor["paragraph"] == hash([]byte(r.Before)) &&
				current[r.Key].anchor["paragraph"] == hash([]byte(r.After)),
				"Archive does not advance the trusted baseline · %s", r.Key)
			claimed[r.Key] = true
			rules = append(rules, r.Key)
		}
	}
	for k, row := range prior {
		require(claimed[k] || current[k].anchor["paragraph"] == row.anchor["paragraph"],
			"Unapproved baseline change or removal · %s", k)
	}
	return object{"base": base.commit, "changes": ids, "rules": rules}
}

func promotionIssues(v object, c *coverageIndex) []string {
	a := obj(v["approval"])
	reasons := []string{}
	if a["status"] != "approved" {
		reasons = append(reasons, "Decision · "+field(a, "status"))
	}
	if len(entries(v["overlaps"])) != 0 {
		reasons = append(reasons, "Resolve or withdraw other proposals on the same rules first.")
	}
	if slicesNotApplied(v) {
		reasons = append(reasons, "Apply the exact proposal first.")
	}
	if v["evidence"] != "passed" {
		reasons = append(reasons, "Evidence · "+field(v, "evidence"))
	}
	id := field(v, "id")
	if v["state"] != "verified" || truth(v["reviewRequired"]) || obj(c.metadata["reviewHeads"])[id] != a["head"] ||
		!truth(c.metadata["executionPassed"]) || c.metadata["selection"] != nil || c.match != "exact" &&
		c.match != "equivalent" || c.impact != nil {
		reasons = append(reasons, "Run a passing poise check --require-review "+id+" --save against this decision.")
	}
	return reasons
}

func slicesNotApplied(v object) bool {
	for _, r := range entries(v["rules"]) {
		if r["state"] != "applied" {
			return true
		}
	}
	return false
}

func (s *changeSet) promote(p proposal) map[string]string {
	anchors := s.revision("").anchors(s.config.Repo)
	writes := map[string]string{}
	for _, r := range p.Rules {
		row := anchors[r.Key]
		require(row.anchor["paragraph"] == hash([]byte(r.Before)), "Accepted baseline changed for %s", r.Key)
		row.anchor["paragraph"] = hash([]byte(r.After))
		writes[row.file] = pretty(row.document)
	}
	writes[changeFile(p.ID)] = pretty(p)
	next := s.plan(writes)
	require(next.facts.EvidenceKey == s.facts.EvidenceKey && canonical(next.inputs) == canonical(s.inputs),
		"Promotion would change executable inputs. Check declared adapter inputs.")
	verifyWording(next.graph, p, true)
	return writes
}

func (s *changeSet) archive(id string, dry bool, expected object) object {
	p := s.open(id)
	s.policy = s.policyForRepo()
	c := s.coverage(s.reader(flags{"last": {"true"}}))
	v := s.detail(id, c)
	a := obj(v["approval"])
	if expected != nil {
		require(expected["revision"] == v["revision"] && obj(expected["approval"])["head"] == a["head"],
			"Approval changed during verification. Review again.")
	}
	reasons := promotionIssues(v, c)
	result := object{
		"schema": 1, "id": id, "operation": "archive", "dryRun": dry, "reasons": reasons, "rules": p.Rules,
		"revision": v["revision"], "runId": v["runId"], "approval": a, "summary": v["summary"],
		"blocked": len(reasons) > 0,
	}
	if len(reasons) > 0 {
		result["state"] = "archive blocked"
		return result
	}
	p.Archive = &receipt{1, field(v, "revision"), field(a, "head"), field(a, "reviewedRun")}
	writes := s.promote(p)
	result["archive"], result["files"], result["state"], result["evidencePreserved"] = p.Archive, keys(writes),
		"ready to archive", true
	if !dry {
		fresh := s.refreshView(id, true)
		require(!truth(fresh["blocked"]) && obj(fresh["approval"])["head"] == a["head"] &&
			fresh["runId"] == v["runId"] &&
			fresh["revision"] == v["revision"] && len(entries(fresh["overlaps"])) == 0,
			"Review changed during archive. Refresh.")
		s.commit(writes)
		result["state"] = "archived locally"
	}
	return result
}

func (w *workspace) integration(id, ref string) object {
	v := w.revision(ref)
	state := "present in target"
	for _, name := range append(w.jsonFiles(decisionDir(id)), changeFile(id)) {
		if v.files[name] == "" || v.read(name) != w.revision("").read(name) {
			state = "pending merge"
			break
		}
	}
	return object{"ref": ref, "commit": v.commit, "state": state}
}

func (w *workspace) handoff(data object) string {
	file := os.Getenv("POISE_INTEGRATION")
	if file == "" {
		return "pending merge"
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, externalFile(w.dir, file))
	cmd.Dir = w.dir
	cmd.Stdin = strings.NewReader(canonical(data))
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "POISE_REVIEW_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	require(cmd.Run() == nil, "Integration handoff failed. The verified change remains local.")
	return "submitted for integration"
}

func (w *workspace) accept(id, key string) object {
	require(len(w.changes().overlap(id)) == 0, "Resolve overlapping changes before approval.")
	v := w.refreshView(id, true)
	require(len(entries(v["overlaps"])) == 0, "Resolve overlapping changes before approval.")
	if obj(v["approval"])["status"] != "approved" {
		if key == "" {
			key = os.Getenv("POISE_REVIEW_KEY")
		}
		require(key != "", "Supply --key PATH or set POISE_REVIEW_KEY outside the repository.")
		w.decide("approve", id, field(v, "revision"), key, "")
	}
	signed := w.refreshView(id, true)
	require(obj(signed["approval"])["status"] == "approved" && v["revision"] == signed["revision"],
		"Approval changed. Review again.")
	check := openWorkspace(w.dir, w.Client)
	defer check.close()
	result, err := attempt(func() object {
		return check.checkProject(flags{"full": {"true"}, "require-review": {id}, "save": {"true"}})
	})
	data := object{"schema": 1, "id": id, "revision": signed["revision"]}
	if err != nil || !truth(result["passed"]) {
		maps.Copy(data, object{
			"blocked": true, "state": "integration blocked",
			"message": "Approval recorded. Full verification failed. Fix the " +
				"issue and review again. The baseline is unchanged.",
		})
		return data
	}
	next := w.fresh()
	defer next.close()
	prepared := next.changes().archive(id, false, signed)
	if truth(prepared["blocked"]) {
		prepared["message"] = strings.Join(stringList(prepared["reasons"]), "\n")
		return prepared
	}
	after := w.fresh()
	defer after.close()
	data["decision"], data["files"], data["snapshots"] = obj(signed["approval"])["head"], prepared["files"],
		after.graph.Snapshots
	state := w.handoff(data)
	nextStep := "Commit the reviewed changes, approval receipt and updated links together."
	if state == "submitted for integration" {
		nextStep = "The integration service acknowledged submission. Check the target branch for the merge."
	}
	data["state"], data["blocked"], data["message"] = state, false,
		"Approved "+id+" · "+state+". The baseline is prepared locally. "+nextStep+
			" Verify the combined checkout in protected CI before merging."
	return data
}
