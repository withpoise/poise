package poise

import (
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
)

type progress struct {
	steps                   map[string]bool
	gaps, files, checks     []string
	outcomes                int
	review, drift, proposed bool
}

func (d *progress) rule(c *coverageIndex, e edit) object {
	r := c.rows[e.Key]
	state := "diverged"
	switch {
	case r == nil:
		state = "missing"
		d.drift = true
	case r["text"] == e.After:
		state = "applied"
	case r["text"] == e.Before:
		state = "proposed"
		d.proposed = true
	default:
		d.drift = true
	}
	for _, k := range c.links[e.Key]["relatesTo"] {
		d.steps[k] = true
	}
	d.gaps = append(d.gaps, stringList(r["gaps"])...)
	d.review = d.review || truth(r["review"]) || slices.Contains(stringList(r["gaps"]), "review")
	for _, m := range entries(r["declared"]) {
		d.files = append(d.files, field(m, "path"))
	}
	for _, m := range entries(r["checks"]) {
		d.checks = append(d.checks, field(m, "key"))
	}
	d.outcomes += len(entries(r["outcomes"]))
	return object{"key": e.Key, "before": e.Before, "after": e.After, "state": state, "current": r}
}

func (d *progress) related(c *coverageIndex) []object {
	journeys := []object{}
	for i, row := range c.journeys {
		if !slices.ContainsFunc(c.Journeys[i].Steps, func(k string) bool { return d.steps[k] }) {
			continue
		}
		j := maps.Clone(row)
		d.gaps = append(d.gaps, field(j, "status"))
		failures := []object{}
		for _, r := range c.Rules {
			for _, o := range entries(c.rows[r.Key]["outcomes"]) {
				if o["journey"] == j["key"] && o["status"] == "failed" {
					failures = append(failures, failureDetail(r.Key, o))
				}
			}
		}
		j["failures"], j["recording"] = failures, nil
		if j["status"] == "passed" || j["status"] == "failed" {
			j["recording"] = c.clip(field(j, "key"))
		}
		journeys = append(journeys, j)
	}
	return journeys
}

func failureDetail(rule string, o object) object {
	row := object{"rule": rule, "id": o["id"], "name": o["name"]}
	if o["comparison"] != nil {
		row["status"], row["comparison"] = "failed", o["comparison"]
	}
	return row
}

func (d *progress) evidence() string {
	if d.drift || d.proposed {
		return "proposal untested"
	}
	if slices.Contains(d.gaps, "failed") {
		return "failed"
	}
	for _, g := range d.gaps {
		if g != "passed" && g != "review" {
			return "incomplete"
		}
	}
	return "passed"
}

func (d *progress) state(status string, conflict, passed bool) string {
	switch {
	case status != "open":
		return status
	case d.drift:
		return "baseline changed"
	case conflict:
		return "overlap"
	case d.proposed:
		return "proposed"
	case d.evidence() != "passed":
		return "evidence " + d.evidence()
	case d.review:
		return "review required"
	case !passed:
		return "project check required"
	default:
		return "verified"
	}
}

func (s *changeSet) detail(id string, c *coverageIndex) object {
	p, exists := s.items[id]
	require(exists, "Unknown change %s", id)
	d := progress{steps: map[string]bool{}, checks: []string{}, files: []string{}}
	rules := []object{}
	for _, e := range p.Rules {
		rules = append(rules, d.rule(c, e))
	}
	journeys := d.related(c)
	screens := []Screen{}
	for _, sc := range c.Screens {
		if slices.ContainsFunc(sc.Visits, func(v Visit) bool { return d.steps[v.Step] }) {
			screens = append(screens, sc)
		}
	}
	status := "open"
	if p.Closed != "" {
		status = "closed"
	} else if s.superseded[id] != "" {
		status = "superseded"
	}
	conflicts := s.overlap(id)
	var overall any
	if c.overall != nil {
		overall = *c.overall
	}
	state := d.state(status, divergent(conflicts), overall == true)
	v := object{
		"schema": 1, "id": id, "title": p.Title, "status": status, "state": state, "overlaps": conflicts,
		"rules": rules, "journeys": journeys, "screens": screens, "implementation": unique(d.files),
		"checks":   unique(d.checks),
		"outcomes": d.outcomes, "evidence": d.evidence(), "reviewRequired": d.review, "projectPassed": overall,
	}
	optional(v, "intent", p.Intent)
	optional(v, "base", p.Base)
	optional(v, "closed", p.Closed)
	optional(v, "supersededBy", s.superseded[id])
	if len(p.Resolves) > 0 {
		ids := []string{}
		for _, r := range p.Resolves {
			ids = append(ids, r.ID)
		}
		v["resolves"] = ids
	}
	clean := status == "open" && !divergent(conflicts) && d.evidence() == "passed"
	s.evaluate(p, v, c.savedView, clean)
	v["blocked"] = v["state"] != "verified" && (v["status"] != "archived" || truth(v["reviewRequired"]) ||
		v["projectPassed"] != true)
	return v
}

func (s *changeSet) listChanges(f flags, c *coverageIndex) object {
	changes := []object{}
	blocked := divergent(s.overlaps)
	for _, id := range keys(s.items) {
		if !f.has("all") && !s.active(id) {
			continue
		}
		v := s.detail(id, c)
		m := object{"id": id}
		for _, key := range []string{"title", "status", "state", "supersededBy", "checks", "outcomes"} {
			if x, ok := v[key]; ok {
				m[key] = x
			}
		}
		for _, key := range []string{"rules", "journeys"} {
			ids := []string{}
			for _, item := range entries(v[key]) {
				ids = append(ids, field(item, "key"))
			}
			m[key] = ids
		}
		changes = append(changes, m)
		blocked = blocked || v["status"] == "open" && v["state"] == "baseline changed"
	}
	return object{"schema": 1, "changes": changes, "overlaps": s.overlaps, "blocked": f.has("check") && blocked}
}

func (w *workspace) fresh() *workspace {
	next := openWorkspace(w.dir, w.Client)
	defer func() {
		if v := recover(); v != nil {
			next.close()
			panic(v)
		}
	}()
	next.loadGraph(nil)
	return next
}

func (w *workspace) refreshView(id string, last bool) object {
	next := w.fresh()
	defer next.close()
	f := flags{}
	if last {
		f["last"] = []string{"true"}
	}
	s := next.changes()
	s.policy = next.policyForRepo()
	return s.detail(id, next.coverage(next.reader(f)))
}

func (w *workspace) frame(id string) object {
	w.originals = map[string]string{}
	read := func() string {
		if _, err := w.root.Lstat(lastFile); os.IsNotExist(err) {
			return ""
		}
		checked(w.regular(lastFile, false))
		return string(take(fs.ReadFile(w.root.FS(), lastFile)))
	}
	raw := read()
	run := object{}
	if raw != "" {
		run = decode[object]([]byte(raw))
	}
	running := truth(run["incomplete"])
	if running {
		pid := number(run["pid"])
		require(pid > 0 && syscall.Kill(pid, 0) == nil, "Interrupted check. Rerun poise check --save.")
	}
	v := w.refreshView(id, raw != "" && !running)
	if raw != read() {
		return nil
	}
	if running {
		v["state"], v["blocked"], v["canApprove"] = "checking", true, false
	}
	return object{"review": v, "run": object{"id": run["id"], "running": running}, "events": run["events"]}
}

type stream struct {
	seq, seen int
	last      object
	emit      func(object) error
}

func (l *stream) update(frame object) {
	v, r := obj(frame["review"]), obj(frame["run"])
	old := obj(l.last["run"])
	events := entries(frame["events"])
	send := func(event string, extra object) {
		l.seq++
		m := maps.Clone(frame)
		delete(m, "events")
		maps.Copy(m, extra)
		m["schema"], m["event"], m["seq"] = 1, event, l.seq
		checked(l.emit(m))
	}
	switch {
	case v == nil:
		send("review.unavailable", nil)
	case l.last["review"] == nil:
		send("review.snapshot", nil)
	default:
		started := r["id"] != nil && r["id"] != old["id"]
		if started {
			l.seen = 0
			send("check.started", nil)
		}
		js := entries(v["journeys"])
		startedJourneys(events[min(l.seen, len(events)):], js, send)
		if r["id"] != nil && !truth(r["running"]) && (started || truth(old["running"])) {
			completed(js, send)
		} else if !started {
			send("review.changed", nil)
		}
	}
	l.last, l.seen = frame, len(events)
}

func startedJourneys(events, js []object, send func(string, object)) {
	for _, e := range events {
		ids := []string{}
		for _, j := range js {
			if k := field(j, "key"); slices.Contains(stringList(e["keys"]), k) {
				ids = append(ids, k)
			}
		}
		if len(ids) > 0 {
			send("journey.started", object{"keys": ids})
		}
	}
}

func completed(js []object, send func(string, object)) {
	for _, j := range js {
		if j["status"] == "passed" || j["status"] == "failed" {
			send("journey."+field(j, "status"), object{"key": j["key"]})
		}
		if j["recording"] != nil {
			send("recording.available", object{"key": j["key"], "recording": j["recording"]})
		}
	}
	send("check.finished", nil)
}

func (w *workspace) watch(id string) object {
	require(w.Notify != nil && strings.TrimSpace(id) != "", "Use review ID --watch --json")
	l := stream{emit: w.Notify}
	for {
		frame, err := attempt(func() object { return w.frame(id) })
		if err != nil {
			frame = object{"error": err.Error(), "review": nil, "run": nil}
		}
		if frame != nil && canonical(frame) != canonical(l.last) {
			l.update(frame)
		}
		time.Sleep(600 * time.Millisecond)
	}
}
