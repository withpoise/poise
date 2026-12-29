package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

type console struct {
	lines []string
	md    bool
}

func (p *console) line(format string, args ...any) {
	p.lines = append(p.lines, fmt.Sprintf(format, args...))
}

func text(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func dict(v any) object { m, _ := v.(object); return m }
func rows(v any) []object {
	items, _ := v.([]any)
	m := make([]object, 0, len(items))
	for _, item := range items {
		m = append(m, dict(item))
	}
	return m
}

func list(v any) []string {
	items, _ := v.([]any)
	m := make([]string, 0, len(items))
	for _, item := range items {
		m = append(m, text(item))
	}
	return m
}
func dump(v any) string { data, _ := json.MarshalIndent(v, "", "  "); return string(data) }
func provider(raw string) string {
	u, err := url.Parse(raw)
	if err == nil {
		switch u.Hostname() {
		case "figma.com", "www.figma.com":
			return "Figma"
		case "app.paper.design", "paper.design":
			return "Paper"
		}
	}
	return "Design"
}

var control = regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f-\x{9f}\x{202a}-\x{202e}\x{2066}-\x{2069}]`)

func render(cmd string, args []string, result object) string {
	data, _ := json.Marshal(result)
	var m object
	if json.Unmarshal(data, &m) != nil {
		return dump(result)
	}
	p := console{md: slices.Contains(args, "--markdown")}
	p.display(cmd, args, m)
	return strings.TrimSpace(control.ReplaceAllString(strings.Join(p.lines, "\n"), ""))
}

func (p *console) display(cmd string, args []string, m object) {
	if m["message"] != nil {
		p.line("%s", m["message"])
		if m["ledger"] != nil {
			p.line("%s", dump(object{"ledger": m["ledger"]}))
		}
		return
	}
	switch cmd {
	case "--version":
		p.line("%s", m["version"])
	case "doctor":
		p.line("Poise %s · %s", m["version"], m["platform"])
		if m["bundled"] == true {
			p.line("✓ Matching bundled verifier %s", m["verifier"])
		}
	case "init":
		p.ready(m, args)
	case "discover":
		for _, row := range rows(m["candidates"]) {
			p.line("%s · %s", row["kind"], p.location(row["name"], row["path"], row["line"]))
		}
	case "screen", "link":
		p.linkResult(m)
	case "show":
		p.show(m, slices.Contains(args, "--expand"))
	case "screens":
		p.screens(m)
	case "check", "inspect":
		p.report(m)
	case "changes", "change", "review":
		p.review(m)
	case "coverage":
		p.coverage(m)
	case "approve", "request-changes":
		p.line("%s · %s by %s · %s", m["change"], m["action"], m["reviewer"], m["path"])
	case "reconcile":
		p.reconcile(m)
	default:
		p.line("%s", dump(m))
	}
}

func (p *console) linkResult(m object) {
	state := "Linked"
	if m["dryRun"] == true {
		state = "Would link"
	}
	if m["unchanged"] == true {
		state = "Already linked"
	}
	if m["link"] != nil {
		l := dict(m["link"])
		p.line("%s %s · %s · %s", state, l["rule"], l["platform"], m["file"])
		return
	}
	if m["screen"] != nil {
		p.line("%s %s", state, m["file"])
		return
	}
	p.line("%s %s · %s:%v", state, m["id"], m["path"], m["line"])
	for _, code := range list(m["codes"]) {
		p.line("  Code · %s", code)
	}
	for _, test := range list(m["tests"]) {
		p.line("  Test · %s", test)
	}
	if m["sidecar"] != nil {
		p.line("  Links · %s", m["sidecar"])
	}
	if m["markerAdded"] == true {
		p.line("  Markdown · <!--p:%s-->", m["id"])
	}
	if m["dryRun"] == true {
		p.line("Dry run. No files changed.")
	} else {
		p.line("Run poise check to execute the linked test.")
	}
}

func (p *console) screens(m object) {
	if dict(m["recording"])["current"] == false {
		p.line("Recording is from a different snapshot. Seek times omitted.")
	}
	for _, s := range rows(m["screens"]) {
		names := []string{}
		for _, n := range rows(s["path"]) {
			names = append(names, text(n["name"]))
		}
		p.line("%s  [%s]", strings.Join(names, " › "), s["key"])
		if d := text(s["design"]); d != "" {
			p.line("  %s · %s", provider(d), d)
		}
		for _, v := range rows(s["visits"]) {
			seek := ""
			if v["seconds"] != nil {
				seek = " · " + text(v["seconds"]) + "s"
			}
			p.line("  %s · %s · %v. %s%s", v["platform"], v["journeyName"], v["position"], v["action"], seek)
		}
	}
	if len(rows(m["screens"])) == 0 {
		p.line("No matching screens.")
	}
}

func (p *console) location(name, path, line any) string {
	title, file := text(name), text(path)
	if file == "" {
		return title
	}
	if p.md {
		if line != nil {
			file += "#L" + text(line)
		}
		title = strings.NewReplacer("[", "\\[", "]", "\\]").Replace(title)
		file = strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29").Replace(file)
		return "[" + title + "](" + file + ")"
	}
	if line != nil {
		file += ":" + text(line)
	}
	if title == file || title == "" {
		return file
	}
	return title + " · " + file
}

func (p *console) show(m object, expand bool) {
	if m["documents"] != nil {
		for _, d := range rows(m["documents"]) {
			p.line("%s · %v linked rule(s)", p.location(d["path"], d["path"], nil), d["rules"])
		}
		if len(p.lines) == 0 {
			p.line("No registered documents. Use poise link to connect a paragraph.")
		}
		if c := dict(m["counts"]); c != nil {
			p.line("%v checks · %v journeys · %v screens", c["checks"], c["journeys"], c["screens"])
		}
		return
	}
	if m["evidence"] == "stale" {
		p.line("Saved run differs from this checkout. Results and recordings hidden.")
	}
	if m["evidenceMatch"] == "scoped" {
		p.line("Showing saved evidence for unchanged inputs. Rerun the project check for a current verdict.")
	}
	if m["evidenceMatch"] == "equivalent" {
		p.line("Using saved evidence · file layout changed, evidence inputs match. Tests were not rerun.")
	}
	if ok, known := m["overall"].(bool); known {
		p.line("Saved project check · %s\n", map[bool]string{true: "passed", false: "blocked"}[ok])
	}
	rules := rows(m["rules"])
	byLine := map[string][]object{}
	for _, r := range rules {
		if m["focus"] != nil {
			p.line("%s\n%s\n\n%s", r["name"], p.location(m["path"], m["path"], r["line"]), r["text"])
			p.rule(r, true)
			return
		}
		k := text(r["endLine"])
		byLine[k] = append(byLine[k], r)
	}
	for i, line := range strings.Split(text(m["text"]), "\n") {
		p.line("%s", line)
		for _, r := range byLine[text(i+1)] {
			p.rule(r, expand || p.md)
		}
	}
	if !expand && !p.md && len(rules) > 0 {
		p.line("Expand with poise show --rule %s or add --expand to the document command.", rules[0]["id"])
	}
}

func (p *console) rule(r object, expand bool) {
	lines := []string{text(r["id"])}
	if r["review"] == true {
		lines = append(lines, "Review required")
	}
	trips := map[string]bool{}
	n := 0
	for _, s := range rows(r["steps"]) {
		trips[text(s["journey"])] = true
		n += len(rows(s["outcomes"]))
	}
	count := func(n int, label string) {
		if n != 1 {
			label += "s"
		}
		lines = append(lines, fmt.Sprint(n, " ", label))
	}
	if n := len(rows(r["platforms"])); n > 0 {
		count(n, "platform")
	} else {
		count(len(rows(r["code"])), "implementation")
	}
	if len(rows(r["platforms"])) > 0 {
		count(len(rows(r["checks"])), "check")
	} else {
		count(len(rows(r["checks"])), "test")
	}
	count(len(trips), "journey")
	if n > 0 {
		count(n, "outcome")
	}
	prefix := "  "
	if p.md {
		prefix = "\n> "
	}
	p.line("%s%s %s", prefix, map[bool]string{true: "▾", false: "▸"}[expand], strings.Join(lines, " · "))
	if !expand {
		return
	}
	p.grouped(r)
}

func (p *console) grouped(r object) {
	seen := map[string]bool{}
	for _, platform := range rows(r["platforms"]) {
		p.platform(platform)
		for kind, key := range map[string]string{"code": "key", "checks": "key", "steps": "step"} {
			for _, v := range rows(platform[kind]) {
				seen[text(v[key])] = true
			}
		}
	}
	other := object{"references": r["references"]}
	for _, kind := range []string{"code", "checks"} {
		var rest []any
		for _, v := range rows(r[kind]) {
			if !seen[text(v["key"])] {
				rest = append(rest, v)
			}
		}
		other[kind] = rest
	}
	p.references(other)
	for _, s := range rows(r["steps"]) {
		if !seen[text(s["step"])] {
			p.step(s)
		}
	}
}

func (p *console) step(s object) {
	t := dict(s["test"])
	label := "Journey"
	if s["journeyStale"] == true {
		label += " · rerun needed"
	} else if s["journeyResult"] != nil {
		label += " · " + text(s["journeyResult"])
	}
	if s["reusedFrom"] != nil {
		label += " (reused)"
	}
	p.line("  - %s · %s · Step %v · %s", label, p.location(s["name"], t["path"], t["line"]), s["position"], s["action"])
	if len(rows(s["outcomes"])) == 0 && s["check"] == nil {
		p.line("  - Related rule · No outcome is linked to this rule here.")
	}
	for _, o := range rows(s["outcomes"]) {
		status := text(o["status"])
		if status == "" {
			status = "not run"
		}
		if o["stale"] == true {
			status = "stale"
		}
		if status == "incomplete" {
			status += fmt.Sprintf(" (%v of %v observed)", o["observed"], o["expected"])
		}
		p.line("  - Outcome · %s · %s", status, p.outcomeLocation(o, t))
		p.comparison(o)
	}
	if s["journeyFailure"] != nil {
		p.line("  - Journey failure · %s", s["journeyFailure"])
	}
	for _, screen := range rows(s["screens"]) {
		source := ""
		if d := text(screen["design"]); d != "" {
			source = " · " + provider(d)
		}
		p.line("  - Screen · %s%s · %s", screen["platform"], source, p.location(screen["name"], screen["design"], nil))
	}
	if s["recording"] != nil {
		p.line("  - Recording · %s", p.location("Watch journey", s["recording"], nil))
	}
}

func (p *console) reconcile(m object) {
	p.line("Compared with %s", m["base"])
	for _, r := range rows(m["rows"]) {
		p.line("%s", dump(r))
	}
	for _, j := range rows(m["journeys"]) {
		p.line("%s", j["key"])
		for _, o := range rows(j["rows"]) {
			p.line("  %s · %s %s", o["status"], o["id"], text(o["reason"]))
		}
	}
	if m["counts"] != nil {
		p.line("%s", dump(m["counts"]))
	}
	p.line("%v need review", m["review"])
}

func (p *console) coverage(m object) {
	s := dict(m["summary"])
	p.line("%v/%v rules with passing evidence · %v with gaps", s["anyPassing"], s["rules"], s["withGaps"])
	for _, r := range rows(m["rules"]) {
		p.line("%s · %s", r["key"], r["text"])
		for _, v := range append(rows(r["checks"]), rows(r["outcomes"])...) {
			p.line("  %s · %s", v["status"], v["name"])
			p.comparison(v)
		}
		if gaps := list(r["gaps"]); len(gaps) > 0 {
			p.line("  Gaps · %s", strings.Join(gaps, ", "))
		}
	}
	for _, j := range rows(m["journeys"]) {
		p.line("%s · %s", j["name"], j["status"])
	}
	for _, f := range rows(m["files"]) {
		p.line("%s · %s · %s", f["path"], f["state"], strings.Join(list(f["observedBy"]), ", "))
	}
}

func (p *console) review(m object) {
	if m["changes"] != nil {
		for _, c := range rows(m["changes"]) {
			p.line("%s · %s · %s", c["id"], c["title"], c["state"])
		}
		if len(rows(m["changes"])) == 0 {
			p.line("No open changes.")
		}
	} else {
		p.detail(m)
	}
	for _, o := range rows(m["overlaps"]) {
		p.line("Overlap · %s · %s", o["rule"], strings.Join(list(o["changes"]), ", "))
	}
}

func hint(g, m object) string {
	for _, run := range rows(m["runs"]) {
		if run["passed"] == true {
			continue
		}
		for _, c := range rows(g["checks"]) {
			if c["key"] == run["key"] {
				return text(c["rule"])
			}
		}
		if key := failedJourney(g, run); key != "" {
			return key
		}
	}
	if ids := list(m["review"]); len(ids) > 0 {
		return ids[0]
	}
	return ""
}

func first(ids []string) string {
	if len(ids) > 0 {
		return ids[0]
	}
	return ""
}

func edgesOf(g object) [][]string {
	edges, _ := g["edges"].([]any)
	var out [][]string
	for _, e := range edges {
		out = append(out, list(e))
	}
	return out
}

func (p *console) outcomeLocation(o, test object) string {
	name, line := text(o["name"]), o["line"]
	if site := dict(o["comparison"])["line"]; site != nil {
		line = site
	}
	if line == nil {
		return name
	}
	return p.location(name, test["path"], line)
}

func (p *console) printFailures(m object) {
	for _, r := range rows(m["runs"]) {
		if r["passed"] == false {
			p.line("Failed · %s · %s", r["key"], text(r["detail"]))
			for _, o := range rows(r["outcomes"]) {
				p.comparison(o)
			}
		}
	}
}

func (p *console) report(m object) {
	if s := dict(m["selection"]); s != nil {
		p.line("Run · %s\nReuse · %s", strings.Join(list(s["run"]), ", "), strings.Join(list(s["reuse"]), ", "))
		if s["reason"] != nil {
			p.line("%s", s["reason"])
			if s["reason"] == "no valid native run" {
				p.line("Reuse requires a compatible saved Go run. Run poise check --full --save to refresh it.")
			}
		}
		if s["coverage"] != nil {
			p.line("%s", dump(s["coverage"]))
		}
	}
	if m["dryRun"] == true {
		return
	}
	g := dict(m["graph"])
	if g == nil {
		g = m
	}
	for _, r := range rows(g["rules"]) {
		p.line("%s · %s", r["key"], r["text"])
	}
	for _, j := range rows(g["journeys"]) {
		p.line("%s · %s", j["key"], j["name"])
	}
	p.printFailures(m)
	p.summary(m)
	if m["executionPassed"] != nil {
		if key := hint(g, m); key != "" {
			p.line("From the project root run poise show --rule %s --last", key[strings.LastIndex(key, "/")+1:])
		}
	}
	if v := dict(m["comparison"]); v != nil {
		p.reconcile(v)
	}
	if m["passed"] == false {
		if len(list(m["review"])) > 0 {
			p.line("Review required · %s", strings.Join(list(m["review"]), ", "))
		} else {
			p.line("Check failed.")
		}
	}
}

func (p *console) comparison(o object) {
	c := dict(o["comparison"])
	if o["status"] != "failed" || c == nil {
		return
	}
	sign := map[string]string{"lt": "< ", "lte": "≤ ", "gt": "> ", "gte": "≥ "}[text(c["operator"])]
	expected := sign + text(c["expected"])
	if c["tolerance"] != nil {
		expected += " ± " + text(c["tolerance"])
	}
	p.line("    %s · Expected %s · Actual %s", o["id"], expected, text(c["actual"]))
}

func (p *console) ready(m object, args []string) {
	p.line("Poise ready in %s", m["root"])
	if slices.Contains(args, "--example") {
		if slices.Contains(args, "chat") {
			p.line("Install @playwright/test and Chromium.")
		}
		p.line("Run poise check in that directory.")
		return
	}
	{
		if files := list(m["created"]); len(files) > 0 {
			p.line("Created %s", strings.Join(files, ", "))
		} else {
			p.line("Existing configuration preserved.")
		}
		if m["ci"] == true {
			p.line("CI needs a committed npm lockfile and access to the same Poise package.")
		}
		p.line("%s", linkUsage)
	}
}

func (p *console) detail(m object) {
	p.line("%s · %s · %s", m["id"], text(m["title"]), text(m["state"]))
	for _, r := range rows(m["rules"]) {
		p.line("%s\n- %s\n+ %s", r["key"], r["before"], r["after"])
	}
	for _, j := range rows(m["journeys"]) {
		p.line("%s · %s", j["name"], j["status"])
		for _, o := range rows(j["failures"]) {
			p.line("  Failed · %s", o["name"])
			p.comparison(o)
		}
		if j["recording"] != nil {
			p.line("  Recording · %s", j["recording"])
		}
	}
	if a := dict(m["approval"]); a != nil {
		p.line("Evidence · %s\nApproval · %s %s\nRevision · %s", text(m["evidence"]), a["status"],
			text(a["reason"]), m["revision"])
	}
	if i := dict(m["integration"]); i != nil {
		p.line("%s · %s", i["state"], i["commit"])
	}
	for _, k := range []string{"closed", "created", "documents", "reasons"} {
		if m[k] != nil {
			p.line("%v", m[k])
		}
	}
}

func (p *console) references(r object) {
	for _, k := range []string{"code", "checks", "references"} {
		for _, v := range rows(r[k]) {
			label := map[string]string{"code": "Code", "checks": "Test", "references": "Context"}[k]
			if v["stale"] == true {
				label += " · stale"
			} else if v["result"] != nil {
				label += " · " + text(v["result"])
			}
			if v["reusedFrom"] != nil {
				label += " (reused)"
			}
			p.line("  - %s · %s", label, p.location(v["name"], v["path"], v["line"]))
			if v["failure"] != nil {
				p.line("  - Test failure · %s", v["failure"])
			}
		}
	}
}

func failedOutcome(j, run object) string {
	for _, o := range rows(j["outcomes"]) {
		for _, v := range rows(run["outcomes"]) {
			if v["id"] == o["id"] && v["status"] != "passed" {
				return first(list(o["rules"]))
			}
		}
	}
	return ""
}

func failedJourney(g, run object) string {
	for _, j := range rows(g["journeys"]) {
		if j["key"] != run["key"] {
			continue
		}
		if key := failedOutcome(j, run); key != "" {
			return key
		}
		for _, e := range edgesOf(g) {
			if e[1] == "relatesTo" && slices.Contains(list(j["steps"]), e[0]) {
				return e[2]
			}
		}
	}
	return ""
}

func (p *console) summary(m object) {
	for _, d := range rows(m["decisions"]) {
		p.line("%s · %s", d["change"], dict(d["approval"])["status"])
	}
	if v := dict(m["verifier"]); v != nil {
		if status := dict(v["verdicts"]); status != nil {
			p.line("Rule linkage · %s · execution · %s", status["linkage"], status["execution"])
		} else {
			p.line("%s", v["skipped"])
		}
	}
	summary := dict(m["summary"])
	label := "rule checks passed"
	if text(dict(summary["journeys"])["total"]) == "0" {
		label = "checks passed"
	}
	for i, k := range []string{"ruleChecks", "journeys", "outcomes"} {
		if s := dict(summary[k]); s != nil {
			p.line("%v/%v %s", s["passed"], s["total"], []string{
				label, "journeys passed",
				"journey outcomes verified",
			}[i])
		}
	}
}

func (p *console) platform(group object) {
	p.line("\n  %s", group["platform"])
	for _, kind := range []string{"code", "tests"} {
		for _, row := range rows(group[kind]) {
			label := map[string]string{"code": "Implementation", "tests": "Test source"}[kind]
			if status := text(row["status"]); status != "" {
				label += " · " + status
			}
			p.line("    - %s · %s", label, p.location(row["name"], row["path"], row["line"]))
		}
	}
	if len(rows(group["checks"]))+len(rows(group["steps"])) == 0 {
		p.line("    - No execution evidence linked")
	}
	p.references(object{"checks": group["checks"]})
	for _, step := range rows(group["steps"]) {
		p.step(step)
	}
}
