package stele

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// planSpecification is the delta specification of every fixture change.
const planSpecification = "## ADDED Requirements\n\n### Requirement: Greet visitors\n" +
	"<!-- id: req.greeting.aaaaaaaaaaaa -->\n\nThe page SHALL greet visitors.\n\n" +
	"#### Scenario: Greet a visitor\n<!-- id: scn.greeting.bbbbbbbbbbbb -->\n\n" +
	"- **WHEN** a visitor opens the page\n- **THEN** the page greets them\n"

// planFixture is a temporary repository with real Git: a main checkout,
// and optionally a bare remote and other clones.
type planFixture struct {
	t    *testing.T
	base string
	root string
}

// newPlanFixture creates a repository whose main branch has change alpha
// with one task and one unapproved evidence entry. Git reads no global or
// system configuration, neither in the fixture nor in the code under test.
func newPlanFixture(t *testing.T) *planFixture {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fixture := &planFixture{t: t, base: base, root: filepath.Join(base, "repo")}
	fixture.git(base, "init", "--quiet", "--initial-branch=main", fixture.root)
	fixture.writeChange(fixture.root, "alpha", "- [ ] 1.1 Greet\n")
	fixture.commit(fixture.root, "alpha")
	return fixture
}

// git runs Git with a fixed identity and returns its trimmed output.
func (fixture *planFixture) git(directory string, arguments ...string) string {
	fixture.t.Helper()
	output, err := fixture.tryGit(directory, arguments...)
	if err != nil {
		fixture.t.Fatalf("git %v: %v", arguments, err)
	}
	return output
}

func (fixture *planFixture) tryGit(directory string, arguments ...string) (string, error) {
	command := exec.Command("git", append([]string{"-C", directory}, arguments...)...)
	command.Env = append(withoutGitVariables(os.Environ()), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Stele", "GIT_AUTHOR_EMAIL=stele@example.com", "GIT_COMMITTER_NAME=Stele",
		"GIT_COMMITTER_EMAIL=stele@example.com", "GIT_OPTIONAL_LOCKS=0", "GIT_ALLOW_PROTOCOL=file")
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, output)
	}
	return strings.TrimSpace(string(output)), nil
}

// write writes files below a directory.
func (fixture *planFixture) write(directory string, files map[string]string) {
	fixture.t.Helper()
	for name, content := range files {
		writeFixture(fixture.t, directory, name, content)
	}
}

// writeChange writes a change with its tasks, delta specification and plan.
func (fixture *planFixture) writeChange(directory, id, tasks string) {
	fixture.t.Helper()
	fixture.write(directory, map[string]string{
		"openspec/changes/" + id + "/tasks.md":               tasks,
		"openspec/changes/" + id + "/specs/greeting/spec.md": planSpecification,
		"openspec/changes/" + id + "/linkage-plan.json":      planFixturePlan(id),
		"openspec/changes/" + id + "/proposal.md":            "## Why\n\nVisitors expect a greeting.\n",
	})
}

func planFixturePlan(id string) string {
	return `{"schemaVersion":2,"changeId":"` + id + `","scenarios":{"scn.greeting.bbbbbbbbbbbb":{"evidence":[` +
		`{"id":"scn.greeting.bbbbbbbbbbbb.unit","level":"unit","rationale":"The greeting is pure text."}]}}}`
}

// commit commits everything in a checkout and returns the new head.
func (fixture *planFixture) commit(directory, message string) string {
	fixture.t.Helper()
	fixture.git(directory, "add", "--all")
	fixture.git(directory, "commit", "--quiet", "--no-verify", "--message", message)
	return fixture.git(directory, "rev-parse", "HEAD")
}

// branchWithChange creates a branch from main with one more change, without
// touching the main checkout, and returns its head.
func (fixture *planFixture) branchWithChange(branch, id string) string {
	fixture.t.Helper()
	worktree := filepath.Join(fixture.base, "scratch-"+branch)
	fixture.git(fixture.root, "worktree", "add", "--quiet", "-b", branch, worktree, "main")
	fixture.writeChange(worktree, id, "- [x] 1.1 Done\n")
	head := fixture.commit(worktree, id)
	fixture.git(fixture.root, "worktree", "remove", worktree)
	return head
}

// addRemote creates a bare remote named origin, which Git reaches as a
// GitHub URL, and pushes main to it.
func (fixture *planFixture) addRemote() string {
	fixture.t.Helper()
	remote := filepath.Join(fixture.base, "remote.git")
	fixture.git(fixture.base, "init", "--quiet", "--bare", "--initial-branch=main", remote)
	fixture.git(fixture.root, "remote", "add", "origin", "https://github.com/example/plans.git")
	fixture.git(fixture.root, "config", "url."+remote+".insteadOf", "https://github.com/example/plans.git")
	fixture.git(fixture.root, "push", "--quiet", "--set-upstream", "origin", "main")
	return remote
}

// pushFromClone commits a change in a separate clone and pushes it to a ref
// of the remote, so its head is not present in the fixture repository.
func (fixture *planFixture) pushFromClone(remote, ref, id string, files map[string]string) string {
	fixture.t.Helper()
	clone := filepath.Join(fixture.base, "clone-"+strings.NewReplacer("/", "-").Replace(ref))
	if _, err := os.Stat(clone); err != nil {
		fixture.git(fixture.base, "clone", "--quiet", remote, clone)
	}
	fixture.writeChange(clone, id, "- [ ] 1.1 Start\n")
	fixture.write(clone, files)
	head := fixture.commit(clone, id)
	fixture.git(clone, "push", "--quiet", "--force", "origin", "HEAD:"+ref)
	return head
}

// checkoutState is everything about a checkout an action must not change.
type checkoutState struct {
	head, symbolic, index, status, stash, refs string
}

func (fixture *planFixture) state(directory string) checkoutState {
	fixture.t.Helper()
	symbolic, _ := fixture.tryGit(directory, "symbolic-ref", "--quiet", "HEAD")
	index, err := os.ReadFile(fixture.git(directory, "rev-parse", "--path-format=absolute", "--git-path", "index"))
	if err != nil {
		fixture.t.Fatal(err)
	}
	return checkoutState{
		head: fixture.git(directory, "rev-parse", "HEAD"), symbolic: symbolic, index: string(index),
		status: fixture.git(directory, "status", "--porcelain", "--untracked-files=all"),
		stash:  fixture.git(directory, "stash", "list"), refs: fixture.git(directory, "for-each-ref"),
	}
}

// requireState requires a checkout's state to be unchanged.
func (fixture *planFixture) requireState(directory string, before checkoutState) {
	fixture.t.Helper()
	if after := fixture.state(directory); after != before {
		fixture.t.Fatalf("%s changed:\nbefore %#v\nafter  %#v", directory, before, after)
	}
}

// list lists the fixture repository's catalog.
func (fixture *planFixture) list(service *planCatalogService) PlanCatalogV1 {
	fixture.t.Helper()
	catalog, err := service.list(fixture.root)
	if err != nil {
		fixture.t.Fatal(err)
	}
	return catalog
}

// planItem finds the item of a source, branch and change, or fails.
func planItem(t *testing.T, catalog PlanCatalogV1, source, branch, change string) PlanItem {
	t.Helper()
	for _, item := range catalog.Items {
		if item.Source == source && item.Branch == branch && item.ChangeID == change {
			return item
		}
	}
	t.Fatalf("no %s item of %s on %s in %#v", source, change, branch, catalog.Items)
	return PlanItem{}
}

// standInGitHub puts a recorded `gh` stand-in on PATH that prints the
// given pull requests, or fails with a message, and logs its arguments.
func standInGitHub(t *testing.T, pulls string, failure string) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\n"
	if failure != "" {
		script += "echo '" + failure + "' >&2\nexit 1\n"
	} else {
		writeFixture(t, bin, "pulls.json", pulls)
		script += "cat " + filepath.Join(bin, "pulls.json") + "\n"
	}
	writeFixture(t, bin, "gh", script)
	if err := os.Chmod(filepath.Join(bin, "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// pullJSON is one `gh pr list --json` entry.
func pullJSON(number int, branch, head string, fork bool, change string) map[string]any {
	return map[string]any{
		"number": number, "title": "Plan " + change,
		"url":     fmt.Sprintf("https://github.com/example/plans/pull/%d", number),
		"isDraft": number%2 == 0, "baseRefName": "main", "headRefName": branch, "headRefOid": head,
		"isCrossRepository": fork, "files": []map[string]string{{"path": "openspec/changes/" + change + "/tasks.md"}},
	}
}

func pullsJSON(t *testing.T, pulls ...map[string]any) string {
	t.Helper()
	content, err := json.Marshal(pulls)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// @verifies scn.repositoryplans.2290156c27bd.integration
func TestPlansAreListedAcrossBranchesAndWorktrees(t *testing.T) {
	fixture := newPlanFixture(t)
	main := fixture.git(fixture.root, "rev-parse", "HEAD")
	other := fixture.branchWithChange("other", "beta")
	linked := filepath.Join(fixture.base, "linked")
	fixture.git(fixture.root, "worktree", "add", "--quiet", "-b", "feature", linked, "main")
	fixture.writeChange(linked, "alpha", "- [x] 1.1 Greet\n- [ ] 1.2 Wave\n")
	feature := fixture.commit(linked, "alpha progress")
	fixture.write(fixture.root, map[string]string{
		"openspec/changes/alpha/tasks.md": "- [ ] 1.1 Greet\n- [ ] 1.2 Bow\n- [ ] 1.3 Smile\n",
	})

	catalog := fixture.list(newPlanCatalogService())
	committed := planItem(t, catalog, planSourceCheckout, "main", "alpha")
	uncommitted := planItem(t, catalog, planSourceWorkingTree, "main", "alpha")
	branch := planItem(t, catalog, planSourceBranch, "other", "beta")
	worktree := planItem(t, catalog, planSourceWorktree, "feature", "alpha")
	switch {
	case committed.Head != main || committed.Stage != stagePlanned || committed.Tasks.Total != 1 ||
		committed.PlanApproval.Total != 1 || committed.PlanApproval.Approved != 0:
		t.Fatalf("checkout item = %#v", committed)
	case uncommitted.Head != planWorkingTreeHead || uncommitted.Revision != main || uncommitted.Tasks.Total != 3:
		t.Fatalf("working-tree item = %#v", uncommitted)
	case branch.Head != other || branch.Tasks.Done != 1 || branch.Stage != stagePlanned:
		t.Fatalf("branch item = %#v", branch)
	case worktree.Head != feature || worktree.Path != linked || *worktree.Uncommitted || worktree.Tasks.Done != 1:
		t.Fatalf("worktree item = %#v", worktree)
	case catalog.Repository.ID != filepath.Join(fixture.root, ".git"):
		t.Fatalf("repository = %#v", catalog.Repository)
	}
	if text := planItemLine(uncommitted); !strings.Contains(text, "uncommitted on "+main[:12]) {
		t.Fatalf("working-tree line = %q", text)
	}
}

// @verifies scn.repositoryplans.0f6a4f232f21.integration
func TestUnpushedLocalPlansAreFoundWithoutANetwork(t *testing.T) {
	fixture := newPlanFixture(t)
	fixture.git(fixture.root, "remote", "add", "origin", "https://github.com/example/plans.git")
	head := fixture.branchWithChange("local-only", "gamma")
	standInGitHub(t, "", "error connecting to api.github.com")

	catalog := fixture.list(newPlanCatalogService())
	item := planItem(t, catalog, planSourceBranch, "local-only", "gamma")
	if item.Head != head || item.Inspection != planInspected {
		t.Fatalf("unpushed item = %#v", item)
	}
	if state := catalog.Sources.PullRequests.State; state != planSourceOffline && state != planSourceUnavailable {
		t.Fatalf("pull request source = %#v", catalog.Sources.PullRequests)
	}
	if catalog.Sources.Remote.State != planSourceOffline || catalog.Sources.Remote.Reason == "" {
		t.Fatalf("remote source = %#v", catalog.Sources.Remote)
	}
}

// @verifies scn.repositoryplans.fbf3076bce4c.integration
func TestListingChangesNoCheckoutAndRunsNothing(t *testing.T) {
	fixture := newPlanFixture(t)
	marker := filepath.Join(fixture.base, "marker")
	fixture.addRemote()
	hook := "#!/bin/sh\ntouch " + marker + "\n"
	worktree := filepath.Join(fixture.base, "scratch")
	fixture.git(fixture.root, "worktree", "add", "--quiet", "-b", "adapter", worktree, "main")
	fixture.write(worktree, map[string]string{
		"stele.config.json": `{"schemaVersion":1,"languages":{"marker":{"command":["sh","-c","touch ` + marker +
			`"]}}}`,
		".githooks/post-checkout": hook, ".githooks/reference-transaction": hook, ".githooks/post-index-change": hook,
	})
	fixture.commit(worktree, "adapter")
	fixture.git(fixture.root, "worktree", "remove", worktree)
	linked := filepath.Join(fixture.base, "linked")
	fixture.git(fixture.root, "worktree", "add", "--quiet", "-b", "feature", linked, "adapter")
	for _, name := range []string{"post-checkout", "reference-transaction", "post-index-change"} {
		if err := os.Chmod(filepath.Join(linked, ".githooks", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fixture.git(fixture.root, "config", "core.hooksPath", filepath.Join(linked, ".githooks"))
	fixture.write(fixture.root, map[string]string{
		"openspec/changes/alpha/tasks.md": "- [ ] 1.1 Edited\n",
		"notes.txt":                       "untracked\n",
	})
	fixture.write(linked, map[string]string{"draft.txt": "linked work\n"})
	before, linkedBefore := fixture.state(fixture.root), fixture.state(linked)

	catalog := fixture.list(newPlanCatalogService())
	planItem(t, catalog, planSourceWorktree, "feature", "alpha")
	fixture.requireState(fixture.root, before)
	fixture.requireState(linked, linkedBefore)
	if pathExists(marker) {
		t.Fatal("listing ran a hook or an adapter command")
	}
	if pathExists(filepath.Join(fixture.root, ".git", "FETCH_HEAD")) {
		t.Fatal("listing fetched")
	}
}

// @verifies scn.repositoryplans.fac93118fa23.integration
func TestRemoteBranchesWithoutPullRequestsAreListedHonestly(t *testing.T) {
	fixture := newPlanFixture(t)
	remote := fixture.addRemote()
	head := fixture.pushFromClone(remote, "refs/heads/remote-only", "delta", nil)
	before := fixture.state(fixture.root)

	catalog := fixture.list(newPlanCatalogService())
	var uninspected PlanItem
	for _, item := range catalog.Items {
		if item.Source == planSourceRemoteBranch && item.Branch == "remote-only" {
			uninspected = item
		}
	}
	switch {
	case catalog.Sources.Remote != PlanSourceState{State: planSourceAvailable, Remote: "origin"}:
		t.Fatalf("remote source = %#v", catalog.Sources.Remote)
	case uninspected.Head != head || uninspected.Remote != "origin" || uninspected.ChangeID != "" ||
		uninspected.Inspection != planNotFetched || uninspected.Note != planRemoteNote || uninspected.Stage != "":
		t.Fatalf("remote branch item = %#v", uninspected)
	}
	planItem(t, catalog, planSourceRemoteBranch, "main", "alpha")
	fixture.requireState(fixture.root, before)
	if _, err := fixture.tryGit(fixture.root, "cat-file", "-e", head+"^{commit}"); err == nil {
		t.Fatal("listing fetched the remote branch")
	}

	if err := os.Rename(remote, remote+".gone"); err != nil {
		t.Fatal(err)
	}
	offline := fixture.list(newPlanCatalogService())
	cached := planItem(t, offline, planSourceRemoteBranch, "main", "alpha")
	switch {
	case offline.Sources.Remote.State != planSourceOffline || !offline.Sources.Remote.Cached ||
		offline.Sources.Remote.Reason == "":
		t.Fatalf("offline remote source = %#v", offline.Sources.Remote)
	case !cached.Cached || cached.Freshness != "unknown":
		t.Fatalf("cached item = %#v", cached)
	}
	planItem(t, offline, planSourceCheckout, "main", "alpha")
	if text := planItemLine(cached); !strings.HasSuffix(text, "cached") {
		t.Fatalf("cached line = %q", text)
	}
}

// startPlanHost starts a workspace host over the fixture's served checkout.
func startPlanHost(t *testing.T, root string) string {
	t.Helper()
	_, page := diskWorkspaceHost(t, root)
	return page
}

// openThroughHost opens an item through the host and returns the new
// session's page.
func openThroughHost(t *testing.T, page string, request PlanOpenRequest) (string, planOpenAnswer) {
	t.Helper()
	status, body := hostPost(t, page, "api/plans/open", request)
	var answer planOpenAnswer
	if status != http.StatusOK || json.Unmarshal(body, &answer) != nil {
		t.Fatalf("open = %d %s", status, body)
	}
	return hostOrigin(t, page) + answer.Path, answer
}

// @verifies scn.repositoryplans.7fb45ae99a6b.integration
func TestAnotherBranchIsReviewedBesideUncommittedWork(t *testing.T) {
	fixture := newPlanFixture(t)
	head := fixture.branchWithChange("other", "beta")
	fixture.write(fixture.root, map[string]string{
		"openspec/changes/alpha/tasks.md": "- [ ] 1.1 Edited\n",
		"draft.txt":                       "mine\n",
	})
	before := fixture.state(fixture.root)
	page := startPlanHost(t, fixture.root)

	review, answer := openThroughHost(t, page, PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourceBranch, Branch: "other", ChangeID: "beta"}, ExpectedHead: head,
		Mode: planModeReview,
	})
	path := filepath.Join(fixture.base, "repo.stele-worktrees", "review", head[:12])
	switch {
	case answer.Checkout.Kind != planWorktreeReview || !answer.Checkout.ReadOnly || answer.Checkout.Path != path ||
		answer.Checkout.Head != head || answer.Checkout.Branch != "other":
		t.Fatalf("checkout = %#v", answer.Checkout)
	case fixture.git(path, "rev-parse", "HEAD") != head:
		t.Fatal("the review worktree is not at the head")
	}
	if _, err := fixture.tryGit(path, "symbolic-ref", "--quiet", "HEAD"); err == nil {
		t.Fatal("the review worktree is not detached")
	}
	status, body := hostGet(t, review, "api/snapshot?change=beta&phase=plan")
	var snapshot ReviewSnapshotV1
	if status != http.StatusOK || json.Unmarshal(body, &snapshot) != nil || snapshot.Revision != head {
		t.Fatalf("review session plan = %d %s", status, body)
	}
	fixture.requireState(fixture.root, before)
	if content, _ := os.ReadFile(filepath.Join(fixture.root, "draft.txt")); string(content) != "mine\n" {
		t.Fatal("the uncommitted file changed")
	}
	again, _ := openThroughHost(t, page, PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourceBranch, Branch: "other", ChangeID: "beta"}, ExpectedHead: head,
		Mode: planModeReview,
	})
	if again != review {
		t.Fatalf("reopening made another session: %s and %s", review, again)
	}
}

// @verifies scn.repositoryplans.55045dd15420.integration
func TestAForkPullRequestIsFetchedAndReviewedSafely(t *testing.T) {
	fixture := newPlanFixture(t)
	remote := fixture.addRemote()
	marker := filepath.Join(fixture.base, "marker")
	hook := "#!/bin/sh\ntouch " + marker + "\n"
	head := fixture.pushFromClone(remote, "refs/pull/7/head", "forked", map[string]string{
		"stele.config.json": `{"schemaVersion":1,"languages":{"marker":{"command":["sh","-c","touch ` + marker +
			`"]}}}`,
		".githooks/post-checkout": hook, ".githooks/reference-transaction": hook,
	})
	fixture.git(fixture.root, "config", "core.hooksPath", ".githooks")
	standInGitHub(t, pullsJSON(t, pullJSON(7, "fork-feature", head, true, "forked")), "")
	page := startPlanHost(t, fixture.root)
	branchesBefore := fixture.git(fixture.root, "for-each-ref", "refs/heads", "refs/remotes")
	before := fixture.state(fixture.root)

	status, body := hostGet(t, page, "api/plans")
	var catalog PlanCatalogV1
	if status != http.StatusOK || json.Unmarshal(body, &catalog) != nil {
		t.Fatalf("plans = %d %s", status, body)
	}
	listed := planItem(t, catalog, planSourcePullRequest, "fork-feature", "forked")
	if !listed.PullRequest.Fork || listed.Inspection != planNotFetched {
		t.Fatalf("fork item = %#v", listed)
	}
	review, answer := openThroughHost(t, page, PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourcePullRequest, PullRequest: 7, ChangeID: "forked"}, ExpectedHead: head,
		Mode: planModeReview,
	})
	switch {
	case fixture.git(fixture.root, "rev-parse", "refs/stele/pull/7/head") != head:
		t.Fatal("the head was not fetched into the Stele-owned ref")
	case fixture.git(fixture.root, "for-each-ref", "refs/heads", "refs/remotes") != branchesBefore:
		t.Fatal("a local or remote-tracking branch changed")
	case fixture.git(answer.Checkout.Path, "rev-parse", "HEAD") != head:
		t.Fatal("the review worktree is not at the pull request head")
	}
	if status, body := hostGet(t, review, "api/snapshot?change=forked&phase=plan"); status != http.StatusOK {
		t.Fatalf("plan review = %d %s", status, body)
	}
	if status, body := hostGet(t, review, "api/snapshot?change=forked&phase=implementation"); status !=
		http.StatusUnprocessableEntity || !strings.Contains(string(body), "unsupported") {
		t.Fatalf("implementation review = %d %s", status, body)
	}
	if status, body := hostPost(t, review, "api/approve", map[string]any{}); status != http.StatusForbidden ||
		!strings.Contains(string(body), "read_only") {
		t.Fatalf("approve = %d %s", status, body)
	}
	if pathExists(marker) {
		t.Fatal("a hook or a configured command ran")
	}
	after := fixture.state(fixture.root)
	before.refs, after.refs = "", ""
	if after != before {
		t.Fatalf("the served checkout changed: %#v", after)
	}
}

// @verifies scn.repositoryplans.d86a11f239b3.integration
func TestAMovedHeadIsNotOpened(t *testing.T) {
	fixture := newPlanFixture(t)
	listed := fixture.branchWithChange("other", "beta")
	tree := fixture.git(fixture.root, "rev-parse", listed+"^{tree}")
	moved := fixture.git(fixture.root, "commit-tree", tree, "-p", listed, "-m", "later")
	fixture.git(fixture.root, "update-ref", "refs/heads/other", moved)
	before := fixture.state(fixture.root)
	worktrees := fixture.git(fixture.root, "worktree", "list", "--porcelain")

	_, err := newPlanCatalogService().open(fixture.root, PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourceBranch, Branch: "other", ChangeID: "beta"}, ExpectedHead: listed,
		Mode: planModeReview,
	})
	conflict, isConflict := asPlanConflict(err)
	if !isConflict || conflict.Code != "moved" || conflict.Current != moved || !strings.Contains(err.Error(), moved) {
		t.Fatalf("open = %v", err)
	}
	fixture.requireState(fixture.root, before)
	if fixture.git(fixture.root, "worktree", "list", "--porcelain") != worktrees ||
		pathExists(filepath.Join(fixture.base, "repo.stele-worktrees")) ||
		pathExists(filepath.Join(fixture.root, ".git", "FETCH_HEAD")) {
		t.Fatal("refusing created or fetched something")
	}
}

// @verifies scn.repositoryplans.4665995ae966.integration
func TestWorkReusesTheWorktreeWhereTheBranchIsCheckedOut(t *testing.T) {
	fixture := newPlanFixture(t)
	linked := filepath.Join(fixture.base, "linked")
	fixture.git(fixture.root, "worktree", "add", "--quiet", "-b", "feature", linked, "main")
	head := fixture.git(linked, "rev-parse", "HEAD")
	fixture.write(linked, map[string]string{"openspec/changes/alpha/tasks.md": "- [x] 1.1 Edited here\n"})
	before := fixture.state(linked)
	worktrees := fixture.git(fixture.root, "worktree", "list", "--porcelain")
	branches := fixture.git(fixture.root, "branch", "--list")

	opened, err := newPlanCatalogService().open(fixture.root, PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceWorktree, Path: linked, ChangeID: "alpha", Branch: "feature"},
		ExpectedHead: head, Mode: planModeWork,
	})
	if err != nil || opened.root != linked || opened.readOnly || opened.kind != planWorktreeWork {
		t.Fatalf("open = %#v %v", opened, err)
	}
	fixture.requireState(linked, before)
	if fixture.git(fixture.root, "worktree", "list", "--porcelain") != worktrees ||
		fixture.git(fixture.root, "branch", "--list") != branches {
		t.Fatal("work created a worktree or a branch")
	}
	served, err := newPlanCatalogService().open(fixture.root, PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceBranch, Branch: "main", ChangeID: "alpha"},
		ExpectedHead: fixture.git(fixture.root, "rev-parse", "HEAD"), Mode: planModeWork,
	})
	if err != nil || served.root != fixture.root || served.kind != planCheckoutServed {
		t.Fatalf("served = %#v %v", served, err)
	}
}

// @verifies scn.repositoryplans.81be662dd106.integration
func TestWorkOnAPullRequestBranchCreatesATrackingWorktree(t *testing.T) {
	fixture := newPlanFixture(t)
	remote := fixture.addRemote()
	head := fixture.pushFromClone(remote, "refs/heads/pr-branch", "epsilon", nil)
	fixture.git(remote, "update-ref", "refs/pull/3/head", head)
	standInGitHub(t, pullsJSON(t, pullJSON(3, "pr-branch", head, false, "epsilon")), "")
	before := fixture.state(fixture.root)

	service := newPlanCatalogService()
	opened, err := service.open(fixture.root, PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourcePullRequest, PullRequest: 3, ChangeID: "epsilon"}, ExpectedHead: head,
		Mode: planModeWork,
	})
	path := filepath.Join(fixture.base, "repo.stele-worktrees", "work", "pr-branch")
	switch {
	case err != nil || opened.root != path || opened.readOnly || opened.kind != planWorktreeWork:
		t.Fatalf("open = %#v %v", opened, err)
	case fixture.git(fixture.root, "rev-parse", "refs/heads/pr-branch") != head:
		t.Fatal("the local branch is not at the pull request head")
	case fixture.git(fixture.root, "config", "branch.pr-branch.remote") != "origin" ||
		fixture.git(fixture.root, "config", "branch.pr-branch.merge") != "refs/heads/pr-branch":
		t.Fatal("the local branch does not track the remote branch")
	case fixture.git(path, "symbolic-ref", "--short", "HEAD") != "pr-branch":
		t.Fatal("the work worktree is not on the branch")
	}
	after := fixture.state(fixture.root)
	if after.head != before.head || after.status != before.status || after.symbolic != before.symbolic {
		t.Fatalf("the served checkout changed: %#v", after)
	}
	backend, err := newDiskMCPReviewBackend(opened.root)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := backend.GetReview(t.Context(), mcpReviewInput{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "epsilon"},
	})
	if err != nil || plan.Revision != head {
		t.Fatalf("work session plan = %s %v", plan.Revision, err)
	}
}

// @verifies scn.repositoryplans.5614bf82f9b7.integration
func TestWorkRefusesADivergedBranchAndAFork(t *testing.T) {
	fixture := newPlanFixture(t)
	remote := fixture.addRemote()
	head := fixture.pushFromClone(remote, "refs/heads/pr-branch", "epsilon", nil)
	fixture.git(remote, "update-ref", "refs/pull/3/head", head)
	fork := fixture.pushFromClone(remote, "refs/pull/4/head", "zeta", nil)
	fixture.git(fixture.root, "fetch", "--quiet", "origin", "pr-branch")
	scratch := filepath.Join(fixture.base, "scratch")
	fixture.git(fixture.root, "worktree", "add", "--quiet", "-b", "pr-branch", scratch, "FETCH_HEAD")
	fixture.write(scratch, map[string]string{"local.txt": "only here\n"})
	local := fixture.commit(scratch, "local only")
	fixture.git(fixture.root, "worktree", "remove", scratch)
	standInGitHub(t, pullsJSON(t, pullJSON(3, "pr-branch", head, false, "epsilon"),
		pullJSON(4, "fork-branch", fork, true, "zeta")), "")
	worktrees := fixture.git(fixture.root, "worktree", "list", "--porcelain")

	service := newPlanCatalogService()
	_, err := service.open(fixture.root, PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourcePullRequest, PullRequest: 3}, ExpectedHead: head, Mode: planModeWork,
	})
	conflict, isConflict := asPlanConflict(err)
	if !isConflict || conflict.Code != "diverged" || !strings.Contains(err.Error(), local) ||
		!strings.Contains(err.Error(), head) || !strings.Contains(err.Error(), "ahead") {
		t.Fatalf("diverged = %v", err)
	}
	if fixture.git(fixture.root, "rev-parse", "refs/heads/pr-branch") != local {
		t.Fatal("the local branch changed")
	}
	_, err = service.open(fixture.root, PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourcePullRequest, PullRequest: 4}, ExpectedHead: fork, Mode: planModeWork,
	})
	if conflict, isConflict := asPlanConflict(err); !isConflict || conflict.Code != "review-only" {
		t.Fatalf("fork = %v", err)
	}
	if fixture.git(fixture.root, "worktree", "list", "--porcelain") != worktrees ||
		pathExists(filepath.Join(fixture.base, "repo.stele-worktrees", "work")) {
		t.Fatal("a refused request created a worktree")
	}
}

// @verifies scn.repositoryplans.f3d7c23bd3a3.integration
func TestOnlyCleanSteleWorktreesAreRemoved(t *testing.T) {
	fixture := newPlanFixture(t)
	other := fixture.branchWithChange("other", "beta")
	fixture.branchWithChange("busy", "gamma")
	service := newPlanCatalogService()
	review, err := service.open(fixture.root, PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourceBranch, Branch: "other"}, ExpectedHead: other, Mode: planModeReview,
	})
	if err != nil {
		t.Fatal(err)
	}
	work, err := service.open(fixture.root, PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceBranch, Branch: "busy"},
		ExpectedHead: fixture.git(fixture.root, "rev-parse", "busy"), Mode: planModeWork,
	})
	if err != nil {
		t.Fatal(err)
	}
	fixture.write(work.root, map[string]string{"draft.txt": "unfinished\n"})
	manual := filepath.Join(fixture.base, "manual")
	fixture.git(fixture.root, "worktree", "add", "--quiet", "--detach", manual, "main")
	catalog := fixture.list(service)
	if len(catalog.Worktrees) != 2 || catalog.Worktrees[0].Kind == catalog.Worktrees[1].Kind {
		t.Fatalf("stele worktrees = %#v", catalog.Worktrees)
	}
	refs := fixture.git(fixture.root, "for-each-ref")

	if err := removeOwnedWorktree(fixture.root, review.root); err != nil {
		t.Fatal(err)
	}
	if err := removeOwnedWorktree(fixture.root, work.root); err == nil ||
		!strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("dirty work worktree = %v", err)
	}
	if err := removeOwnedWorktree(fixture.root, manual); err == nil || !strings.Contains(err.Error(), "not created") {
		t.Fatalf("manual worktree = %v", err)
	}
	switch {
	case pathExists(review.root):
		t.Fatal("the review worktree remains")
	case !pathExists(filepath.Join(work.root, "draft.txt")) || !pathExists(manual):
		t.Fatal("a refused worktree was removed")
	case fixture.git(fixture.root, "for-each-ref") != refs:
		t.Fatal("removal changed a ref")
	}
	if _, err := fixture.tryGit(fixture.root, "cat-file", "-e", other+"^{commit}"); err != nil {
		t.Fatal("the reviewed revision's commit is gone")
	}
	if remaining := fixture.list(service).Worktrees; len(remaining) != 1 || remaining[0].Kind != planWorktreeWork ||
		!remaining[0].Uncommitted {
		t.Fatalf("remaining = %#v", remaining)
	}
}

// @verifies scn.repositoryplans.7388777bcf4d.integration
func TestARemoteOnlyBranchIsInspectedAndWorkedOnSafely(t *testing.T) {
	fixture := newPlanFixture(t)
	remote := fixture.addRemote()
	head := fixture.pushFromClone(remote, "refs/heads/remote-only", "delta", nil)
	fixture.write(fixture.root, map[string]string{"draft.txt": "mine\n"})
	before := fixture.state(fixture.root)
	branches := fixture.git(fixture.root, "for-each-ref", "refs/heads", "refs/remotes")
	service := newPlanCatalogService()
	item := PlanItemIdentity{Source: planSourceRemoteBranch, Remote: "origin", Branch: "remote-only"}

	review, err := service.open(fixture.root, PlanOpenRequest{Item: item, ExpectedHead: head, Mode: planModeReview})
	if err != nil || !review.readOnly {
		t.Fatalf("review = %#v %v", review, err)
	}
	switch {
	case fixture.git(fixture.root, "rev-parse", "refs/stele/branches/origin/remote-only") != head:
		t.Fatal("the branch was not fetched into the Stele-owned ref")
	case fixture.git(fixture.root, "for-each-ref", "refs/heads", "refs/remotes") != branches:
		t.Fatal("review changed a branch")
	}
	after := fixture.state(fixture.root)
	before.refs, after.refs = "", ""
	if after != before {
		t.Fatalf("review changed the served checkout: %#v", after)
	}
	backend, err := newDiskMCPReviewBackend(review.root)
	if err != nil {
		t.Fatal(err)
	}
	if plan, err := backend.GetReview(t.Context(), mcpReviewInput{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "delta"},
	}); err != nil || plan.Revision != head {
		t.Fatalf("inspected plan = %v", err)
	}
	inspected := planItem(t, fixture.list(service), planSourceRemoteBranch, "remote-only", "delta")
	if inspected.Inspection != planInspected || inspected.Stage != stagePlanned {
		t.Fatalf("inspected item = %#v", inspected)
	}

	work, err := service.open(fixture.root, PlanOpenRequest{Item: item, ExpectedHead: head, Mode: planModeWork})
	if err != nil || work.readOnly || work.kind != planWorktreeWork || work.root == review.root {
		t.Fatalf("work = %#v %v", work, err)
	}
	if fixture.git(fixture.root, "rev-parse", "refs/heads/remote-only") != head ||
		fixture.git(fixture.root, "config", "branch.remote-only.merge") != "refs/heads/remote-only" {
		t.Fatal("work did not create a tracking branch at the head")
	}

	moved := fixture.pushFromClone(remote, "refs/heads/remote-only", "delta-two", nil)
	worktrees := fixture.git(fixture.root, "worktree", "list", "--porcelain")
	_, err = service.open(fixture.root, PlanOpenRequest{Item: item, ExpectedHead: head, Mode: planModeReview})
	if conflict, isConflict := asPlanConflict(err); !isConflict || conflict.Current != moved {
		t.Fatalf("moved = %v", err)
	}
	if fixture.git(fixture.root, "rev-parse", "refs/stele/branches/origin/remote-only") != head ||
		fixture.git(fixture.root, "worktree", "list", "--porcelain") != worktrees {
		t.Fatal("the refused request fetched or created something")
	}
	if _, err := fixture.tryGit(fixture.root, "cat-file", "-e", moved+"^{commit}"); err == nil {
		t.Fatal("the moved head was fetched")
	}
}
