package poise

import (
	"slices"
	"strings"
)

func (w *workspace) outcomes(id string) object {
	j := w.revision("").mappings()[id]
	if file := field(j.test, "path"); nativeSource(file) {
		name := field(j.test, "name")
		rows := nativeAssertions(file, name, w.readFile(file))
		for _, row := range rows {
			row["unique"] = len(matching(rows, field(row, "fingerprint"))) == 1
		}
		return object{"path": file, "name": name, "candidates": rows}
	}
	require(j.test["runner"] == "playwright" && w.Discover != nil,
		"Choose a Playwright journey ID or a Swift or Kotlin journey ID.")
	path := field(j.test, "path")
	facts := take(w.Discover(Scan{
		Schema: 1, Sources: map[string]string{path: w.readFile(path)}, Bindings: true,
		Assertions: true,
	}))
	for _, t := range facts.Targets {
		if t["name"] != j.test["name"] || t["runner"] != "playwright" {
			continue
		}
		rows := entries(t["assertions"])
		for _, o := range rows {
			o["unique"] = len(matching(rows, field(o, "fingerprint"))) == 1
		}
		return object{"path": path, "name": t["name"], "candidates": rows}
	}
	require(false, "Unknown Playwright test")
	return nil
}

func (w *workspace) reconcile(f flags) object {
	outcomes := f.has("outcomes") || f.has("apply") || len(f) == 0
	require(len(f[""]) <= 1 && (!f.has("base-dir") || !f.has("base")) && (outcomes || f.has("base-dir") ||
		f.has("base")),
		"Use reconcile [ROOT] --outcomes [--base REF | --base-dir PATH]")
	var base *revision
	if f.has("base-dir") {
		prior := openWorkspace(f.one("base-dir"), w.Client)
		defer prior.close()
		base = prior.revision("")
	} else {
		ref := f.one("base")
		if ref == "" {
			ref = "HEAD"
		}
		base = w.revision(ref)
	}
	if outcomes {
		return w.reconcileOutcomes(base, w.revision(""), f.has("apply"))
	}
	return w.compare(base)
}

func (s *changeSet) readChange(command string, f flags) object {
	require(len(f[""]) <= 1, "Expected a single change ID")
	id := s.choose(f.one(""))
	if f.has("watch") {
		require(len(f) == 2, "Usage: poise review ID --watch --json")
		return s.watch(id)
	}
	if command == "review" && !f.has("run") && s.exists(lastFile) {
		f["last"] = []string{"true"}
	}
	s.policy = s.policyForRepo()
	v := s.detail(id, s.coverage(s.reader(f)))
	if command != "review" {
		v["blocked"] = false
	}
	if ref := f.one("merged-in"); ref != "" {
		require(v["archive"] != nil, "A prepared change is required.")
		v["integration"] = s.integration(id, ref)
	}
	return v
}

func (w *workspace) change(args []string, jsonMode bool) object {
	require(len(args) > 0, "Usage: poise change TITLE --rule ID --text TEXT")
	op := args[0]
	if !slices.Contains(reserved, op) {
		if op == "--title" || strings.ContainsAny(op, " \t") || slices.Contains(args, "--rule") ||
			slices.Contains(args, "--base") {
			return w.propose(args, jsonMode)
		}
		return w.changes().readChange("change", parse(args, "last? run"))
	}
	s := w.changes()
	spec := map[string]string{
		"open": "base title intent rule+ text+", "resolve": "as title intent rule+ text+",
		"apply": "dry-run? from", "archive": "dry-run?", "close": "reason",
	}
	f := parse(args[1:], spec[op])
	id := f.one("")
	if op == "resolve" {
		require(len(f[""]) == 2 && id != f[""][1] && f.has("as"), "Resolve two distinct changes with --as ID")
		return s.createChange(true, f)
	}
	require(len(f[""]) == 1, "Expected a change ID.")
	switch op {
	case "open":
		return s.createChange(false, f)
	case "archive":
		return s.archive(id, f.has("dry-run"), nil)
	case "apply":
		return s.applyChange(id, f.one("from"), f.has("dry-run"))
	default:
		require(f.has("reason"), "Supply --reason")
		p := s.open(id)
		p.Closed = f.one("reason")
		s.commit(map[string]string{changeFile(id): pretty(p)})
		return object{"schema": 1, "id": id, "closed": p.Closed}
	}
}

func (w *workspace) decision(cmd string, args []string) object {
	f := parse(args, "key revision reason")
	require(len(f[""]) <= 1, "Expected a change ID.")
	if cmd == "approve" && !f.has("revision") {
		require(!f.has("reason"), "Usage: poise approve [ID] [--key PATH]")
		return w.accept(w.changes().choose(f.one("")), f.one("key"))
	}
	require(identifier.MatchString(f.one("")), "Expected a change ID.")
	return w.decide(cmd, f.one(""), f.one("revision"), f.one("key"), f.one("reason"))
}

func (w *workspace) run(command string, args []string, jsonMode bool) object {
	switch command {
	case "discover":
		return w.discoverFiles(args)
	case "adapter":
		return w.adapter(args)
	case "journey":
		return w.addJourney(args)
	case "screen":
		return w.linkScreen(args)
	case "reconcile":
		return w.reconcile(parse(args, "base base-dir outcomes? apply?"))
	case "check":
		return w.checkProject(parse(args, "stele? full? save? affected? dry-run? archive-base require-review+ base"))
	}
	require(w.exists(configPath),
		"No Poise project here. Run poise init first, or poise init --example anchors in a new directory.")
	w.loadGraph(nil)
	switch command {
	case "link":
		return w.linkPlatform(parse(args, "rule platform code+ test+ symbol+ check+ journey+ dry-run?"))
	case "inspect":
		return w.graphObject()
	case "screens":
		return w.screens(parse(args, "screen platform journey rule feature run"))
	case "coverage":
		f := parse(args, "rule file run last?")
		require(!f.has(""), "Usage: poise coverage [--file FILE | --rule ID] [--last | --run REPORT]")
		return w.coverage(w.reader(f)).filter(f)
	case "outcomes":
		require(len(args) == 1 && jsonMode, "Usage: poise outcomes JOURNEY --json")
		return w.outcomes(args[0])
	case "reviews":
		return w.reviews(args)
	case "review":
		return w.changes().readChange(command, parse(args, "run last? merged-in watch?"))
	case "changes":
		f := parse(args, "run last? all? check?")
		require(!f.has(""), "Usage: poise changes [--all] [--check]")
		s := w.changes()
		s.policy = w.policyForRepo()
		return s.listChanges(f, w.coverage(w.reader(f)))
	case "change":
		return w.change(args, jsonMode)
	case "approve", "request-changes":
		return w.decision(command, args)
	default:
		require(false, "Unknown command %s", command)
		return nil
	}
}

// Command executes a complete operation with explicit discovery, execution and review capabilities.
func (c Client) Command(root, cmd string, args []string, jsonMode bool) (object, error) {
	return attempt(func() object {
		if cmd == "init" {
			return c.example(args)
		}
		w := openWorkspace(root, c)
		defer w.close()
		return w.run(cmd, args, jsonMode)
	})
}

// Roots separates project paths from option values without consuming any workflow arguments.
func Roots(cmd string, args []string) ([]string, error) {
	return attempt(func() []string {
		spec, ok := map[string]string{
			"inspect": "", "screens": "screen platform journey rule feature run",
			"reconcile": "base base-dir outcomes? apply?",
			"check":     "stele? full? save? affected? dry-run? archive-base require-review+ base",
		}[cmd]
		if !ok {
			return nil
		}
		f := parse(args, spec)
		roots := f[""]
		if len(roots) > 1 {
			require(!f.has("save") && !f.has("affected") && !f.has("archive-base") && !f.has("require-review") &&
				cmd != "reconcile",
				"Use one project root for saved, selective or reviewed checks.")
		}
		return roots
	})
}

func ExitCode(command string, m object) int {
	if truth(m["blocked"]) || m["passed"] == false {
		return 1
	}
	if command == "reconcile" && (number(m["review"]) > 0 || number(asObject(m["counts"])["repairable"]) > 0) {
		return 1
	}
	return 0
}
