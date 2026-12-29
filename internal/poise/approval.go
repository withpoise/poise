package poise

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type reviewPolicy struct {
	data      object
	reviewers map[string]string
	remote    *ledger
}

func externalFile(dir, file string) string {
	require(filepath.IsAbs(file), "use an absolute file outside the project")
	rel := take(filepath.Rel(dir, take(filepath.EvalSymlinks(file))))
	require(strings.HasPrefix(rel, "../") && take(os.Lstat(file)).Mode().IsRegular(),
		"use an ordinary file outside the project")
	return file
}
func externalKey(dir, file string) []byte { return take(os.ReadFile(externalFile(dir, file))) }
func publicKey(data []byte) ed25519.PublicKey {
	key, ok := take(x509.ParsePKIXPublicKey(data)).(ed25519.PublicKey)
	require(ok, "expected an Ed25519 public key")
	return key
}

func keyID(key any) string {
	return base64.StdEncoding.EncodeToString(take(x509.MarshalPKIXPublicKey(key)))
}

func (w *workspace) policyForRepo() *reviewPolicy {
	file := os.Getenv("POISE_REVIEW_POLICY")
	if file == "" {
		return nil
	}
	d := decode[object](externalKey(w.dir, file))
	require(d["version"] == float64(1) && d["repo"] == w.config.Repo && (d["mode"] == "self" || d["mode"] == "peer"),
		"Invalid review policy or project.")
	p := &reviewPolicy{data: d, reviewers: map[string]string{}}
	for name, raw := range obj(d["reviewers"]) {
		block, _ := pem.Decode([]byte(str(raw)))
		require(identifier.MatchString(name) && block != nil && block.Type == "PUBLIC KEY", "invalid reviewer key")
		id := keyID(publicKey(block.Bytes))
		require(p.reviewers[id] == "", "expected unique Ed25519 reviewer keys")
		p.reviewers[id] = name
	}
	require(len(p.reviewers) > 0, "no reviewers configured")
	if value, present := d["ledger"]; present {
		l := obj(value)
		require(field(l, "remote") != "" && field(l, "genesis") != "", "invalid review ledger policy")
	}
	return p
}

func (p *reviewPolicy) eligible(id, name string) bool {
	if p == nil || name == "" {
		return false
	}
	author := field(obj(p.data["authors"]), id)
	return p.data["mode"] == "self" || identifier.MatchString(author) && author != name
}

type chain struct {
	hashes  []string
	records []object
	latest  object
	head    any
}

func verifyChain(id string, records []object, policy *reviewPolicy) chain {
	c := chain{records: records}
	for _, record := range records {
		d := obj(record["decision"])
		prev, exists := d["previous"]
		require(d["version"] == float64(1) && d["change"] == id && exists && prev == c.head &&
			(d["action"] == "approved" || d["action"] == "changes requested"), "Invalid decision chain for %s", id)
		if policy != nil {
			require(d["repo"] == policy.data["repo"] && d["ledger"] == obj(policy.data["ledger"])["genesis"],
				"Review belongs to another ledger.")
		}
		key := publicKey(take(base64.StdEncoding.DecodeString(field(d, "publicKey"))))
		sig := take(base64.StdEncoding.DecodeString(field(record, "signature")))
		require(keyID(key) == d["publicKey"] && ed25519.Verify(key, []byte(canonical(d)), sig),
			"Invalid review signature for %s", id)
		h := fingerprint(record)
		c.hashes = append(c.hashes, h)
		c.latest, c.head = d, h
	}
	return c
}

func decisionDir(id string) string {
	require(identifier.MatchString(id), "Invalid change ID")
	return ".poise/decisions/" + id
}

func decisionName(id string, n int) string { return fmt.Sprintf("%s/%08d.json", decisionDir(id), n+1) }

func (w *workspace) history(id string) chain {
	var records []object
	for i, name := range w.jsonFiles(decisionDir(id)) {
		require(name == decisionName(id, i), "Non-contiguous decision history for %s", id)
		records = append(records, decode[object]([]byte(w.readFile(name))))
	}
	return verifyChain(id, records, nil)
}

func (w *workspace) verifyReceipt(p proposal, a *receipt) {
	c := w.history(p.ID)
	i := slices.Index(c.hashes, a.Decision)
	require(i >= 0, "Missing archive decision for %s", p.ID)
	d := obj(c.records[i]["decision"])
	require(d["action"] == "approved" && d["revision"] == a.Revision && d["run"] == a.Run &&
		obj(d["parts"])["proposal"] == fingerprint(asObject(p)), "Mismatched archive decision for %s", p.ID)
}

func (p *reviewPolicy) identity(id string) any {
	if p == nil {
		return nil
	}
	data := object{
		"repo": p.data["repo"], "mode": p.data["mode"], "reviewers": p.data["reviewers"],
		"author": obj(p.data["authors"])[id],
	}
	if ledger := obj(p.data["ledger"]); ledger != nil {
		data["ledger"] = ledger["genesis"]
	}
	return fingerprint(data)
}

func (s *changeSet) scope(p proposal, view, previous object) object {
	var texts []any
	bindings := stringList(view["checks"])
	for _, r := range entries(view["rules"]) {
		cur := obj(r["current"])
		texts = append(texts, cur["text"])
		for _, o := range entries(cur["outcomes"]) {
			bindings = append(bindings, canonical([]any{o["journey"], o["id"], r["key"]}))
		}
	}
	inputs := object{}
	for _, j := range entries(view["journeys"]) {
		k := field(j, "key")
		bindings = append(bindings, k)
		inv := s.inputs.Watched
		if inv == nil || inv.Targets[k] == nil {
			continue
		}
		paths := keys(obj(obj(previous["observed"])[k]))
		if j["status"] == "passed" && j["files"] != nil {
			paths = stringList(j["files"])
		}
		hashes := object{}
		for _, path := range paths {
			hashes[path] = nullable(inv.Files[path])
		}
		inputs[k] = hashes
	}
	pairs := [][2]string{}
	for _, key := range sorted(bindings) {
		pairs = append(pairs, [2]string{key, s.inputs.Targets[key]})
	}
	parts := object{
		"proposal": fingerprint(asObject(p)), "policy": s.policy.identity(p.ID),
		"bindings": fingerprint([]any{pairs, texts}), "runtime": fingerprint(inputs),
	}
	return object{"revision": fingerprint([]any{"poise-review-v1", parts}), "parts": parts, "observed": inputs}
}

func (s *changeSet) approval(id string, c chain, scope object) object {
	p := s.policy
	d := c.latest
	var ledgerInfo object
	if p != nil && p.data["ledger"] != nil {
		var err error
		ledgerInfo, err = attempt(func() object { return s.compareLedger(id, c) })
		if err != nil {
			ledgerInfo = object{"status": "unavailable", "localCount": len(c.hashes)}
		}
	}
	changed := []string{}
	for _, part := range []string{"proposal", "policy", "bindings", "runtime"} {
		if d != nil && obj(d["parts"])[part] != obj(scope["parts"])[part] {
			changed = append(changed, part)
		}
	}
	name := field(d, "reviewer")
	trusted := p.eligible(id, name) && p.reviewers[field(d, "publicKey")] == name
	result := object{
		"status": d["action"], "mode": nil, "changed": changed, "head": c.head, "count": len(c.records),
		"ledger": ledgerInfo, "reviewer": nil, "at": nil, "reason": nil, "reviewedRun": nil,
	}
	if p != nil {
		result["mode"] = p.data["mode"]
	}
	if trusted {
		result["reviewer"], result["at"], result["reason"], result["reviewedRun"] = name, d["at"], d["reason"], d["run"]
	}
	switch {
	case ledgerInfo != nil && ledgerInfo["status"] != "current":
		result["status"] = "history " + field(ledgerInfo, "status")
	case p == nil:
		result["status"] = "unconfigured"
	case d == nil:
		result["status"] = "pending"
	case !trusted:
		result["status"] = "ineligible"
	case d["revision"] != scope["revision"]:
		result["status"] = "reopened"
	}
	return result
}

func (s *changeSet) evaluate(p proposal, view object, saved *savedView, clean bool) {
	c := s.history(p.ID)
	scope := s.scope(p, view, c.latest)
	a := s.approval(p.ID, c, scope)
	history := obj(a["ledger"])
	issue := history != nil && history["status"] != "current"
	run := saved.metadata
	if history != nil && view["projectPassed"] == true && (issue || obj(run["reviewHeads"])[p.ID] != c.head) {
		view["projectPassed"] = nil
	}
	gate := clean && a["status"] == "approved"
	if s.policy != nil {
		view["scope"], view["reviewRequired"] = scope, !gate
		if clean {
			view["state"] = approvalState(a, view)
		}
	}
	if issue {
		view["state"] = a["status"]
	}
	view["canApprove"] = s.policy != nil && clean && truth(run["executionPassed"]) && field(run, "id") != "" &&
		run["selection"] == nil && (saved.match == "exact" || saved.match == "equivalent") && saved.impact == nil &&
		!issue && !gate
	view["approval"], view["revision"], view["runId"] = a, scope["revision"], run["id"]
	view["summary"] = nil
	if saved.match != "scoped" && saved.impact == nil {
		view["summary"] = run["summary"]
	}
	if archive := s.archives[p.ID]; archive != nil {
		valid := a["head"] == archive.Decision && view["revision"] == archive.Revision && !truth(view["reviewRequired"])
		view["status"], view["state"], view["archive"] = "archived", "archived", archive
		view["canApprove"], view["reviewRequired"] = false, !valid
	}
}

func approvalState(a, v object) string {
	switch a["status"] {
	case "approved":
		if v["projectPassed"] == true {
			return "verified"
		}
		return "project check required"
	case "changes requested":
		return "changes requested"
	default:
		return "review required"
	}
}

var unsafePrompt = regexp.MustCompile(`[\x00-\x1f\x7f-\x{9f}\x{202a}-\x{202e}\x{2066}-\x{2069}]`)

func (w *workspace) signingKey(file string) ed25519.PrivateKey {
	key, _ := pem.Decode(externalKey(w.dir, file))
	require(key != nil && key.Type == "PRIVATE KEY", "expected a PKCS8 private key")
	private, ok := take(x509.ParsePKCS8PrivateKey(key.Bytes)).(ed25519.PrivateKey)
	require(ok, "expected an Ed25519 key")
	return private
}

func (w *workspace) record(id string, record object, index int) string {
	checked(w.setupDirectory(".poise/decisions", true))
	checked(w.setupDirectory(decisionDir(id), true))
	name := decisionName(id, index)
	tmp := name + "." + uniqueID("tmp")
	checked(w.writeNew(tmp, pretty(record), 0o600))
	defer func() { _ = w.root.Remove(tmp) }()
	checked(os.Link(filepath.Join(w.dir, tmp), filepath.Join(w.dir, name)))
	return name
}

func (w *workspace) confirmDecision(command string, v object, reviewer, reason, genesis string) {
	lines := []string{field(v, "title")}
	for _, r := range entries(v["rules"]) {
		lines = append(lines, "- "+field(r, "before"), "+ "+field(r, "after"))
	}
	for _, j := range entries(v["journeys"]) {
		lines = append(lines, field(j, "name")+" · "+field(j, "status"))
	}
	lines = append(lines, "Evidence · "+field(v, "evidence"), "Reviewer · "+reviewer, "Revision · "+field(v,
		"revision"))
	if reason != "" {
		lines = append(lines, reason)
	}
	if genesis != "" {
		lines = append(lines, "Publish signed decision to poise-reviews · "+genesis)
	}
	if hook := os.Getenv("POISE_INTEGRATION"); hook != "" && command == "approve" {
		lines = append(lines, "Integration executable · "+hook)
	}
	for i, l := range lines {
		lines[i] = unsafePrompt.ReplaceAllString(l, " ")
	}
	phrase := command + " " + field(v, "id")
	answer := take(w.Confirm(strings.Join(lines, "\n")+"\n", `Confirm by typing "`+phrase+`": `))
	require(answer == phrase, "Decision cancelled.")
}

func requireDecision(v object, revision string, approve bool) {
	require(v["revision"] == revision, "Stale review revision. Refresh before deciding.")
	require(v["status"] == "open" && v["scope"] != nil, "An open change and POISE_REVIEW_POLICY are required.")
	a := obj(v["approval"])
	ledger := obj(a["ledger"])
	require(ledger == nil || ledger["status"] == "current", "Review history is not current. Refresh and sync first.")
	require(!approve || a["status"] != "approved", "Already approved.")
	require(!approve || truth(v["canApprove"]), "Resolve overlaps and run a fresh passing poise check --save first.")
}

func (w *workspace) decide(command, id, rev, file, reason string) object {
	approve := command == "approve"
	require(rev != "" && file != "" && (approve || strings.TrimSpace(reason) != ""),
		"supply --revision, --key and a reason for changes")
	v := w.refreshView(id, true)
	requireDecision(v, rev, approve)
	require(w.Confirm != nil, "A reviewer must confirm in an interactive terminal.")
	policy := w.policyForRepo()
	require(policy != nil && policy.identity(id) == obj(obj(v["scope"])["parts"])["policy"], "review policy changed")
	secret := w.signingKey(file)
	key := keyID(secret.Public())
	name := policy.reviewers[key]
	require(policy.eligible(id, name), "Reviewer is not eligible under this policy.")
	config := obj(policy.data["ledger"])
	genesis := field(config, "genesis")
	w.confirmDecision(command, v, name, reason, genesis)
	current := w.refreshView(id, true)
	requireDecision(current, rev, approve)
	a := obj(current["approval"])
	require(canonical(a) == canonical(v["approval"]) && current["runId"] == v["runId"],
		"Review changed while waiting. Refresh.")
	action := "approved"
	if !approve {
		action = "changes requested"
	}
	d := object{
		"version": 1, "change": id, "repo": w.config.Repo, "action": action, "reviewer": name, "publicKey": key,
		"previous": a["head"], "at": time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		"reason": nullable(reason), "run": v["runId"],
	}
	optional(d, "ledger", genesis)
	maps.Copy(d, obj(current["scope"]))
	record := object{"decision": d, "signature": base64.StdEncoding.EncodeToString(ed25519.Sign(secret,
		[]byte(canonical(d))))}
	result := object{"schema": 1, "change": id, "revision": rev, "action": action, "reviewer": name}
	if config != nil {
		result["tip"] = w.publish(config, field(obj(a["ledger"]), "tip"), record)
	}
	result["path"] = w.record(id, record, number(a["count"]))
	return result
}
