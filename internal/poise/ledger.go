package poise

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const reviewBranch = "refs/heads/poise-reviews"

type ledger struct {
	tip       string
	histories map[string]chain
}
type ledgerGit struct{ path, remote, tree, repo string }

func (g *ledgerGit) git(input string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	opts := []string{
		"-c", "core.hooksPath=/dev/null", "-c", "protocol.allow=never", "-c", "protocol.file.allow=always",
		"-c", "protocol.https.allow=always", "-c", "protocol.ssh.allow=always",
	}
	cmd := exec.CommandContext(ctx, "git", append(opts, args...)...)
	cmd.Env = []string{
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=Poise", "GIT_COMMITTER_NAME=Poise",
		"GIT_AUTHOR_EMAIL=reviews@poise.invalid", "GIT_COMMITTER_EMAIL=reviews@poise.invalid",
	}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Dir = g.path
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	if err != nil && args[0] == "push" {
		require(false, "Review publication not confirmed. Refresh and sync before retrying.")
	}
	require(err == nil && len(out) <= 64<<20,
		"Unable to verify poise-reviews (%s). Check the trusted remote and access.", args[0])
	return strings.TrimRight(string(out), "\n")
}

func (w *workspace) ledgerGit(remote string) *ledgerGit {
	require(!strings.ContainsAny(remote, "\n\r\t "), "invalid review remote")
	if filepath.IsAbs(remote) {
		rel := take(filepath.Rel(w.dir, take(filepath.EvalSymlinks(remote))))
		require(strings.HasPrefix(rel, "../"), "Use an accessible Git remote outside the checkout.")
	} else {
		u := take(url.Parse(remote))
		_, pass := u.User.Password()
		require(u.Host != "" && len(u.Path) > 1 && u.RawQuery == "" && u.Fragment == "" && !pass &&
			(u.Scheme == "ssh" || u.Scheme == "https" && u.User == nil), "Use HTTPS, SSH or an absolute Git remote.")
	}
	return &ledgerGit{path: take(os.MkdirTemp("", "poise-reviews-")), repo: w.config.Repo, remote: remote}
}
func (g *ledgerGit) close() { _ = os.RemoveAll(g.path) }
func (g *ledgerGit) init() {
	g.git("", "init", "--bare", "--object-format=sha1", "-q")
	g.tree = g.git("", "mktree")
}

func (g *ledgerGit) fetch() string {
	g.git("", "fetch", "--no-tags", "--no-recurse-submodules", g.remote, reviewBranch)
	return g.git("", "rev-parse", "FETCH_HEAD")
}

func (g *ledgerGit) append(parent, msg string) string {
	args := []string{"commit-tree", g.tree}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	oid := g.git(msg+"\n", args...)
	g.git("", "push", "--porcelain", g.remote, oid+":"+reviewBranch)
	return oid
}
func (g *ledgerGit) marker() string { return "Poise reviews v1 · " + g.repo + " · " }
func (w *workspace) publish(config object, tip string, record object) string {
	g := w.ledgerGit(field(config, "remote"))
	defer g.close()
	g.init()
	require(g.fetch() == tip, "Review ledger advanced. Refresh and sync before signing again.")
	d := obj(record["decision"])
	require(d["repo"] == g.repo && d["ledger"] == config["genesis"], "Wrong review ledger.")
	return g.append(tip, "Poise review · "+field(d, "change")+"\n\n"+canonical(record))
}

var ledgerOID = regexp.MustCompile("^[0-9a-f]{40}$")

func (g *ledgerGit) read(genesis string, p *reviewPolicy) *ledger {
	require(ledgerOID.MatchString(genesis), "Pin the review ledger genesis in the trusted policy.")
	g.init()
	l := &ledger{tip: g.fetch(), histories: map[string]chain{}}
	log := g.git("", "log", "--reverse", "--no-show-signature", "--format=%H %T %P%n%B%x00", l.tip)
	byID := map[string][]object{}
	prev := ""
	for entry := range strings.SplitSeq(strings.TrimSuffix(log, "\x00"), "\x00") {
		lines := strings.Split(strings.TrimSpace(entry), "\n")
		head := strings.Split(lines[0], " ")
		require(len(head) >= 2 && ledgerOID.MatchString(head[0]) && head[1] == g.tree && strings.Join(head[2:],
			" ") == prev,
			"Review history is not linear.")
		if prev == "" {
			require(head[0] == genesis && len(lines) == 2 && strings.HasPrefix(lines[1], g.marker()),
				"Wrong review ledger genesis or project.")
		} else {
			require(len(lines) == 4 && lines[2] == "", "Invalid review commit.")
			record := decode[object]([]byte(lines[3]))
			id := field(obj(record["decision"]), "change")
			require(identifier.MatchString(id) && lines[1] == "Poise review · "+id, "Invalid review change.")
			byID[id] = append(byID[id], record)
		}
		prev = head[0]
	}
	require(prev == l.tip, "Incomplete review history.")
	for id, rows := range byID {
		l.histories[id] = verifyChain(id, rows, p)
	}
	return l
}

func (s *changeSet) compareLedger(id string, c chain) object {
	p := s.policy
	if p.remote == nil {
		config := obj(p.data["ledger"])
		g := s.ledgerGit(field(config, "remote"))
		defer g.close()
		p.remote = g.read(field(config, "genesis"), p)
	}
	remote := p.remote.histories[id]
	a, b := len(c.hashes), len(remote.hashes)
	n := min(a, b)
	status := "current"
	switch {
	case !slices.Equal(c.hashes[:n], remote.hashes[:n]):
		status = "diverged"
	case a < b:
		status = "behind"
	case a > b:
		status = "unpublished"
	}
	return object{
		"status": status, "tip": p.remote.tip, "head": remote.head, "count": b,
		"latest": remote.latest["action"], "localCount": a,
	}
}

func (w *workspace) reviews(args []string) object {
	if len(args) == 3 && args[0] == "init" && args[1] == "--remote" {
		g := w.ledgerGit(args[2])
		defer g.close()
		g.init()
		l := object{"remote": g.remote, "genesis": g.append("", g.marker()+uniqueID(""))}
		return object{
			"schema": 1, "ledger": l,
			"message": "Pin this ledger in the external review policy. Protect the poise-reviews branch.",
		}
	}
	require(len(args) == 2 && args[0] == "sync" && identifier.MatchString(args[1]),
		"Usage: poise reviews sync ID or poise reviews init --remote URL")
	id := args[1]
	p := w.policyForRepo()
	require(p != nil && p.data["ledger"] != nil, "Configure a trusted review ledger first.")
	c := w.history(id)
	l := (&changeSet{workspace: w, policy: p}).compareLedger(id, c)
	require(l["status"] == "current" || l["status"] == "behind",
		"Local history %s. Refusing to overwrite decisions.", l["status"])
	rows := p.remote.histories[id].records
	for i := len(c.records); i < len(rows); i++ {
		w.record(id, rows[i], i)
	}
	n := len(rows) - len(c.records)
	return object{
		"schema": 1, "id": id, "restored": n, "tip": l["tip"],
		"message": fmt.Sprintf("Restored %d decision(s) for %s. Review again.", n, id),
	}
}
