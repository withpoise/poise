package stele

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// failPlanGit makes every repository plan Git command whose arguments
// contain all the given parts fail.
func failPlanGit(t *testing.T, parts ...string) {
	t.Helper()
	original := planGitCommand
	t.Cleanup(func() { planGitCommand = original })
	planGitCommand = func(ctx context.Context, directory string, arguments ...string) ([]byte, error) {
		if slices.ContainsFunc(parts, func(part string) bool { return !slices.Contains(arguments, part) }) {
			return original(ctx, directory, arguments...)
		}
		return nil, errors.New("injected failure of git " + strings.Join(parts, " "))
	}
}

func TestPlanStagesFollowThePlanFiles(t *testing.T) {
	approved := ProjectPlanApproval{Status: "approved", Approved: 1, Total: 1}
	if stage, blockers := planStage(approved, ProjectTasks{Total: 2}); stage != stageApproved ||
		!slices.Equal(blockers, []string{"not-started"}) {
		t.Fatalf("approved = %s %v", stage, blockers)
	}
	if stage, blockers := planStage(approved, ProjectTasks{Done: 1, Total: 2}); stage != stageImplementing ||
		len(blockers) != 0 {
		t.Fatalf("implementing = %s %v", stage, blockers)
	}
}

// failingSpecFiles fails to read delta specifications.
type failingSpecFiles struct{ repoFiles }

func (files failingSpecFiles) readFile(path string) ([]byte, error) {
	if strings.HasSuffix(path, "spec.md") {
		return nil, errors.New("unreadable specification")
	}
	return files.repoFiles.readFile(path)
}

func TestUnreadablePlansAreListedWithTheirReason(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "openspec/changes/alpha/tasks.md", "- [x] 1.1 Done\n")
	writeFixture(t, root, "openspec/changes/alpha/specs/greeting/spec.md", planSpecification)
	writeFixture(t, root, "openspec/changes/archive/2026-01-01-old/tasks.md", "")
	summaries := summarizePlans(failingSpecFiles{diskFiles{}}, root)
	if len(summaries) != 1 || !strings.Contains(summaries["alpha"].err, "unreadable specification") ||
		summaries["alpha"].tasks.Done != 1 {
		t.Fatalf("summaries = %#v", summaries)
	}
	writeFixture(t, root, "stele.config.json", "{")
	if summary := summarizePlans(diskFiles{}, root)["alpha"]; summary.err == "" || summary.stage != stagePlanned {
		t.Fatalf("invalid configuration = %#v", summary)
	}
	line := planItemLine(withSummary(PlanItem{Source: planSourceBranch, Branch: "b", Head: "abc"}, "alpha",
		summaries["alpha"]))
	if !strings.Contains(line, "unreadable: ") {
		t.Fatalf("line = %q", line)
	}
}

func TestRepositoryLookupFailuresAreReported(t *testing.T) {
	fixture := newPlanFixture(t)
	if _, err := newPlanCatalogService().list(filepath.Join(fixture.base, "missing")); err == nil {
		t.Fatal("a missing root was listed")
	}
	plain := filepath.Join(fixture.base, "plain")
	writeFixture(t, plain, "README.md", "no repository\n")
	t.Setenv("GIT_CEILING_DIRECTORIES", fixture.base)
	if _, err := newPlanCatalogService().list(plain); err == nil {
		t.Fatal("a folder outside Git was listed")
	}
	for _, part := range []string{"worktree", "for-each-ref"} {
		t.Run(part, func(t *testing.T) {
			failPlanGit(t, part)
			if _, err := newPlanCatalogService().list(fixture.root); err == nil {
				t.Fatalf("listing ignored a failed %s", part)
			}
		})
	}
	if canonicalPath(filepath.Join(fixture.base, "missing", "x")) != filepath.Join(fixture.base, "missing", "x") {
		t.Fatal("canonicalPath changed a missing path")
	}
	if _, dirty := worktreeChanges(filepath.Join(fixture.base, "missing")); !dirty {
		t.Fatal("an unreadable checkout counts as clean")
	}
	if _, isDisk := rootedPlanFiles(filepath.Join(fixture.base, "missing")).(diskFiles); !isDisk {
		t.Fatal("a missing root does not fall back to the disk")
	}
	if inertRoot("") {
		t.Fatal("an empty directory is inert")
	}
}

func TestBareAndUnreadableRevisionsAreHandled(t *testing.T) {
	listed := parseWorktreeList([]byte("worktree /bare\x00bare\x00\x00worktree /work\x00HEAD abc\x00detached\x00\x00"))
	if len(listed) != 2 || !listed[0].bare || listed[1].head != "abc" || listed[1].branch != "" {
		t.Fatalf("worktrees = %#v", listed)
	}
	fixture := newPlanFixture(t)
	original := openCommitFiles
	t.Cleanup(func() { openCommitFiles = original })
	openCommitFiles = func(string, string, string, string) (repoFiles, error) {
		return nil, errors.New("objects unavailable")
	}
	catalog := fixture.list(newPlanCatalogService())
	if len(catalog.Items) != 1 || catalog.Items[0].Error != "objects unavailable" || catalog.Items[0].ChangeID != "" {
		t.Fatalf("items = %#v", catalog.Items)
	}
	service := newPlanCatalogService()
	items := service.localItems(planRepository{}, planLocalState{worktrees: []planWorktreeEntry{{
		path: "/bare",
		bare: true,
	}}}, nil)
	if len(items) != 0 {
		t.Fatalf("a bare repository listed %#v", items)
	}
}

func TestADeletedPlanHasNoUncommittedItem(t *testing.T) {
	fixture := newPlanFixture(t)
	if err := os.RemoveAll(filepath.Join(fixture.root, "openspec", "changes", "alpha")); err != nil {
		t.Fatal(err)
	}
	for _, item := range fixture.list(newPlanCatalogService()).Items {
		if item.Source == planSourceWorkingTree {
			t.Fatalf("a deleted plan is listed as %#v", item)
		}
	}
}

func TestRemotesAreChosenAndAskedSafely(t *testing.T) {
	fixture := newPlanFixture(t)
	fixture.git(fixture.root, "remote", "add", "upstream", filepath.Join(fixture.base, "upstream.git"))
	fixture.git(fixture.root, "remote", "add", "backup", filepath.Join(fixture.base, "backup.git"))
	repository, err := locatePlanRepository(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	if remote := configuredRemote(repository); remote != "backup" {
		t.Fatalf("remote = %q", remote)
	}
	failPlanGit(t, "remote")
	if remote := configuredRemote(repository); remote != "" {
		t.Fatalf("a failed remote listing chose %q", remote)
	}
}

func TestGitHubDiscoveryEdges(t *testing.T) {
	fixture := newPlanFixture(t)
	fixture.addRemote()
	repository, err := locatePlanRepository(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	discovery := newGitHubPlanDiscovery()
	if result := discovery.discover(repository, "missing"); result.state.State != planSourceUnavailable {
		t.Fatalf("missing remote = %#v", result.state)
	}
	standInGitHub(t, "not json", "")
	if result := discovery.discover(repository, "origin"); result.state.State != planSourceUnavailable ||
		!strings.Contains(result.state.Reason, "unreadable JSON") {
		t.Fatalf("unreadable = %#v", result.state)
	}
	if again := discovery.discover(repository, "origin"); again.state.Reason == "" {
		t.Fatal("a reused discovery lost its reason")
	}
	for _, check := range []struct {
		stderr  string
		timeout error
		state   string
		reason  string
	}{
		{"", nil, planSourceUnavailable, "exit status 1"},
		{"slow\n", context.DeadlineExceeded, planSourceOffline, "gh did not answer in time"},
		{"something else\nmore", nil, planSourceUnavailable, "something else"},
	} {
		state, reason := classifyGitHubFailure(check.stderr, errors.New("exit status 1"), check.timeout)
		if state != check.state || reason != check.reason {
			t.Fatalf("%q = %s %s", check.stderr, state, reason)
		}
	}
	for _, url := range []string{
		"git@github.com:example/plans.git", "ssh://git@github.com/example/plans",
		"https://github.com/example/plans/",
	} {
		if slug, isGitHub := githubRepositorySlug(url); !isGitHub || slug != "example/plans" {
			t.Fatalf("%s = %s", url, slug)
		}
	}
	head := fixture.git(fixture.root, "rev-parse", "HEAD")
	service := newPlanCatalogService()
	items := service.pullRequestItems(repository, []PlanPullRequest{{
		Number: 1, HeadBranch: "x", HeadRevision: head,
		ChangeIDs: []string{"ghost"},
	}})
	if len(items) != 1 || items[0].Inspection != planInspected || items[0].Note != "no active plan at this head" {
		t.Fatalf("items = %#v", items)
	}
	if line := planItemLine(items[0]); !strings.Contains(line, "#1 x") || !strings.Contains(line,
		"no active plan at this head") {
		t.Fatalf("line = %q", line)
	}
}

// openWith opens an item of the fixture with a new service.
func (fixture *planFixture) open(request PlanOpenRequest) (planOpened, error) {
	return newPlanCatalogService().open(fixture.root, request)
}

// requireConflict requires an open to be refused with a code.
func requireConflict(t *testing.T, err error, code string) {
	t.Helper()
	if conflict, isConflict := asPlanConflict(err); !isConflict || conflict.Code != code {
		t.Fatalf("conflict = %v, want %s", err, code)
	}
}

func TestOpenRequestsAreValidated(t *testing.T) {
	fixture := newPlanFixture(t)
	head := fixture.git(fixture.root, "rev-parse", "HEAD")
	_, err := fixture.open(PlanOpenRequest{Item: PlanItemIdentity{Source: planSourceBranch}, Mode: "edit"})
	requireConflict(t, err, "invalid")
	_, err = fixture.open(PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourceBranch}, ExpectedHead: "main",
		Mode: planModeReview,
	})
	requireConflict(t, err, "invalid")
	_, err = fixture.open(PlanOpenRequest{
		Item: PlanItemIdentity{Source: "tag"}, ExpectedHead: head,
		Mode: planModeReview,
	})
	requireConflict(t, err, "invalid")
	_, err = fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceBranch, Branch: "gone"},
		ExpectedHead: head, Mode: planModeReview,
	})
	requireConflict(t, err, "missing")
	if _, err := newPlanCatalogService().open(filepath.Join(fixture.base, "missing"), PlanOpenRequest{
		Mode: planModeReview,
	}); err == nil {
		t.Fatal("a missing root was opened")
	}
	failPlanGit(t, "worktree", "list")
	if _, err := fixture.open(PlanOpenRequest{Mode: planModeReview}); err == nil {
		t.Fatal("an unreadable repository was opened")
	}
}

func TestTheServedCheckoutOpensInPlace(t *testing.T) {
	fixture := newPlanFixture(t)
	head := fixture.git(fixture.root, "rev-parse", "HEAD")
	served, err := fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceWorkingTree},
		ExpectedHead: planWorkingTreeHead, Mode: planModeReview,
	})
	if err != nil || served.root != fixture.root || served.kind != planCheckoutServed || served.head != head ||
		served.branch != "main" {
		t.Fatalf("working tree = %#v %v", served, err)
	}
	review, err := fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceCheckout},
		ExpectedHead: head, Mode: planModeReview,
	})
	if err != nil || !review.readOnly || review.branch != "main" {
		t.Fatalf("checkout review = %#v %v", review, err)
	}
	fixture.git(fixture.root, "checkout", "--quiet", "--detach")
	_, err = fixture.open(PlanOpenRequest{
		Item: PlanItemIdentity{Source: planSourceCheckout}, ExpectedHead: head,
		Mode: planModeWork,
	})
	requireConflict(t, err, "detached")
}

func TestReviewWorktreesAreReusedOnlyWhenClean(t *testing.T) {
	fixture := newPlanFixture(t)
	other := fixture.branchWithChange("other", "beta")
	fixture.branchWithChange("busy", "gamma")
	request := PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceBranch, Branch: "other"},
		ExpectedHead: other, Mode: planModeReview,
	}
	if _, err := fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceBranch, Branch: "busy"},
		ExpectedHead: fixture.git(fixture.root, "rev-parse", "busy"), Mode: planModeWork,
	}); err != nil {
		t.Fatal(err)
	}
	first, err := fixture.open(request)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, first.root, "scribble.txt", "dirty\n")
	second, err := fixture.open(request)
	if err != nil || second.root != first.root+"-2" {
		t.Fatalf("second = %#v %v", second, err)
	}
	if !inertRoot(filepath.Join(second.root, "openspec")) || inertRoot(fixture.root) {
		t.Fatal("review worktrees are not inert")
	}
	detached := filepath.Join(fixture.base, "detached")
	fixture.git(fixture.root, "worktree", "add", "--quiet", "--detach", detached, "main")
	work, err := fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceWorktree, Path: detached},
		ExpectedHead: fixture.git(detached, "rev-parse", "HEAD"), Mode: planModeWork,
	})
	if err != nil || work.root != detached || work.branch != "" {
		t.Fatalf("detached work = %#v %v", work, err)
	}
	if review, err := fixture.open(PlanOpenRequest{Item: PlanItemIdentity{
		Source: planSourceWorktree,
		Path:   detached,
	}, ExpectedHead: work.head, Mode: planModeReview}); err != nil || !review.readOnly {
		t.Fatalf("detached review = %#v %v", review, err)
	}
}

func TestWorktreeCreationFailuresAreReported(t *testing.T) {
	fixture := newPlanFixture(t)
	other := fixture.branchWithChange("other", "beta")
	review := PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceBranch, Branch: "other"},
		ExpectedHead: other, Mode: planModeReview,
	}
	work := review
	work.Mode = planModeWork
	writeFixture(t, fixture.root, "blocker", "a file where a folder would go\n")
	writeFixture(t, fixture.root, "stele.config.json",
		`{"schemaVersion":1,"repositoryPlans":{"worktreeRoot":"blocker/x"}}`)
	if _, err := fixture.open(review); err == nil {
		t.Fatal("a review worktree was created below a file")
	}
	if _, err := fixture.open(work); err == nil {
		t.Fatal("a work worktree was created below a file")
	}
	writeFixture(t, fixture.root, "stele.config.json",
		`{"schemaVersion":1,"repositoryPlans":{"worktreeRoot":"../trees"}}`)
	for _, parts := range [][]string{{"worktree", "add"}, {"worktree", "lock"}} {
		t.Run(strings.Join(parts, " "), func(t *testing.T) {
			failPlanGit(t, parts...)
			if _, err := fixture.open(review); err == nil {
				t.Fatalf("a failed %v opened a review", parts)
			}
		})
	}
	t.Run("work worktree add", func(t *testing.T) {
		failPlanGit(t, "worktree", "add")
		if _, err := fixture.open(work); err == nil {
			t.Fatal("a failed worktree add opened work")
		}
	})
	t.Run("local state", func(t *testing.T) {
		repository, err := locatePlanRepository(fixture.root)
		if err != nil {
			t.Fatal(err)
		}
		failPlanGit(t, "worktree", "list")
		if _, err := materializeReview(repository, other); err == nil {
			t.Fatal("a review was materialized without the local state")
		}
	})
	opened, err := fixture.open(review)
	if err != nil || !strings.HasPrefix(opened.root, filepath.Join(fixture.base, "trees", "review")) {
		t.Fatalf("configured root = %#v %v", opened, err)
	}
	if root := planWorktreeRoot(planRepository{root: t.TempDir(), common: "/srv/plans.git"}); root !=
		"/srv/plans.git.stele-worktrees" {
		t.Fatalf("bare root = %s", root)
	}
}

func TestRemovalFailuresAreReported(t *testing.T) {
	fixture := newPlanFixture(t)
	other := fixture.branchWithChange("other", "beta")
	if err := removeOwnedWorktree(filepath.Join(fixture.base, "missing"), "x"); err == nil {
		t.Fatal("a missing root removed something")
	}
	opened, err := fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceBranch, Branch: "other"},
		ExpectedHead: other, Mode: planModeReview,
	})
	if err != nil {
		t.Fatal(err)
	}
	failPlanGit(t, "worktree", "remove")
	if err := removeOwnedWorktree(fixture.root, opened.root); err == nil || !pathExists(opened.root) {
		t.Fatalf("a failed removal = %v", err)
	}
}

func TestRemoteHeadsAreConfirmedBeforeAnythingIsOpened(t *testing.T) {
	fixture := newPlanFixture(t)
	remote := fixture.addRemote()
	head := fixture.pushFromClone(remote, "refs/heads/remote-only", "delta", nil)
	main := fixture.git(fixture.root, "rev-parse", "HEAD")
	item := PlanItemIdentity{Source: planSourceRemoteBranch, Remote: "origin", Branch: "remote-only"}
	_, err := fixture.open(PlanOpenRequest{Item: PlanItemIdentity{
		Source: planSourceRemoteBranch, Remote: "fork",
		Branch: "x",
	}, ExpectedHead: head, Mode: planModeReview})
	requireConflict(t, err, "invalid")
	_, err = fixture.open(PlanOpenRequest{Item: PlanItemIdentity{
		Source: planSourceRemoteBranch, Remote: "origin",
		Branch: "deleted",
	}, ExpectedHead: head, Mode: planModeReview})
	requireConflict(t, err, "missing")
	t.Run("fetch", func(t *testing.T) {
		failPlanGit(t, "fetch")
		if _, err := fixture.open(PlanOpenRequest{Item: item, ExpectedHead: head, Mode: planModeReview}); err == nil {
			t.Fatal("a failed fetch opened a review")
		}
	})
	t.Run("raced fetch", func(t *testing.T) {
		original := planGitCommand
		t.Cleanup(func() { planGitCommand = original })
		planGitCommand = func(ctx context.Context, directory string, arguments ...string) ([]byte, error) {
			if slices.Contains(arguments, "--verify") {
				return []byte(main + "\n"), nil
			}
			return original(ctx, directory, arguments...)
		}
		_, err := fixture.open(PlanOpenRequest{Item: item, ExpectedHead: head, Mode: planModeReview})
		requireConflict(t, err, "moved")
	})
	unfetched := fixture.pushFromClone(remote, "refs/heads/unfetched", "zeta", nil)
	if err := os.Rename(remote, remote+".gone"); err != nil {
		t.Fatal(err)
	}
	_, err = fixture.open(PlanOpenRequest{Item: PlanItemIdentity{
		Source: planSourceRemoteBranch, Remote: "origin",
		Branch: "unfetched",
	}, ExpectedHead: unfetched, Mode: planModeReview})
	requireConflict(t, err, planSourceOffline)
	present := PlanItemIdentity{Source: planSourceRemoteBranch, Remote: "origin", Branch: "main"}
	if opened, err := fixture.open(PlanOpenRequest{
		Item: present, ExpectedHead: main,
		Mode: planModeReview,
	}); err != nil || !opened.readOnly {
		t.Fatalf("an offline present revision = %#v %v", opened, err)
	}
	if opened, err := fixture.open(PlanOpenRequest{
		Item: present, ExpectedHead: main,
		Mode: planModeWork,
	}); err != nil || opened.root != fixture.root {
		t.Fatalf("work on the served branch = %#v %v", opened, err)
	}
}

func TestWorkOnARemoteBranchReportsHowALocalBranchDiffers(t *testing.T) {
	fixture := newPlanFixture(t)
	remote := fixture.addRemote()
	head := fixture.pushFromClone(remote, "refs/heads/shared", "delta", nil)
	repository, err := locatePlanRepository(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	main := fixture.git(fixture.root, "rev-parse", "HEAD")
	fixture.git(fixture.root, "fetch", "--quiet", "origin", "shared")
	if relation := branchRelation(repository, main, head); relation != "behind" {
		t.Fatalf("behind = %s", relation)
	}
	fork := fixture.branchWithChange("sideways", "epsilon")
	if relation := branchRelation(repository, fork, head); relation != "diverged" {
		t.Fatalf("diverged = %s", relation)
	}
	for _, part := range []string{"branch", "config"} {
		t.Run(part, func(t *testing.T) {
			failPlanGit(t, part)
			if _, err := workOnRemoteBranch(repository, planLocalState{heads: map[string]string{}}, "origin", "shared",
				head); err == nil {
				t.Fatalf("a failed %s opened work", part)
			}
			fixture.tryGit(fixture.root, "branch", "--delete", "--force", "shared") //nolint:errcheck // Cleanup.
		})
	}
	fixture.git(fixture.root, "branch", "shared", head)
	local, err := readPlanLocalState(repository)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := workOnRemoteBranch(repository, local, "origin", "shared", head)
	if err != nil || opened.branch != "shared" || opened.kind != planWorktreeWork {
		t.Fatalf("existing branch = %#v %v", opened, err)
	}
}

func TestPullRequestsThatCannotBeFoundAreRefused(t *testing.T) {
	fixture := newPlanFixture(t)
	fixture.addRemote()
	original := lookGitHubCLI
	t.Cleanup(func() { lookGitHubCLI = original })
	lookGitHubCLI = func(string) (string, error) { return "", fs.ErrNotExist }
	_, err := fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourcePullRequest, PullRequest: 5},
		ExpectedHead: strings.Repeat("e", 40), Mode: planModeReview,
	})
	requireConflict(t, err, "missing")
	if !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("reason = %v", err)
	}
	lookGitHubCLI = original
	standInGitHub(t, pullsJSON(t, pullJSON(5, "gone", strings.Repeat("e", 40), false, "alpha")), "")
	_, err = fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourcePullRequest, PullRequest: 5},
		ExpectedHead: strings.Repeat("e", 40), Mode: planModeReview,
	})
	requireConflict(t, err, "missing")
	_, err = fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourcePullRequest, PullRequest: 6},
		ExpectedHead: strings.Repeat("e", 40), Mode: planModeReview,
	})
	if !strings.Contains(err.Error(), "it is not open") {
		t.Fatalf("closed = %v", err)
	}
}

func TestPlansCommand(t *testing.T) {
	fixture := newPlanFixture(t)
	fixture.addRemote()
	head := fixture.branchWithChange("other", "beta")
	run := func(arguments ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"plans", "--root", fixture.root}, arguments...), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	original := lookGitHubCLI
	t.Cleanup(func() { lookGitHubCLI = original })
	lookGitHubCLI = func(string) (string, error) { return "", fs.ErrNotExist }
	if code, stdout, _ := run(); code != 0 || !strings.Contains(stdout, "branch  other  beta  "+head[:12]) ||
		!strings.Contains(stdout, "pull requests: unavailable — gh is not installed") {
		t.Fatalf("text = %d %s", code, stdout)
	}
	if code, stdout, _ := run("--json"); code != 0 || !strings.Contains(stdout, `"schemaVersion": 1`) {
		t.Fatalf("json = %d %s", code, stdout)
	}
	opened, err := fixture.open(PlanOpenRequest{
		Item:         PlanItemIdentity{Source: planSourceBranch, Branch: "other"},
		ExpectedHead: head, Mode: planModeReview,
	})
	if err != nil {
		t.Fatal(err)
	}
	if code, stdout, _ := run(); code != 0 || !strings.Contains(stdout, "stele review worktree "+opened.root) {
		t.Fatalf("worktrees = %d %s", code, stdout)
	}
	if code, stdout, _ := run("remove", opened.root); code != 0 || !strings.Contains(stdout, "removed") {
		t.Fatalf("remove = %d %s", code, stdout)
	}
	for _, check := range []struct {
		arguments []string
		message   string
	}{
		{[]string{"--unknown"}, "flag provided but not defined"},
		{[]string{"extra"}, "unknown option: extra"},
		{[]string{"remove"}, "needs one worktree PATH"},
		{[]string{"remove", opened.root}, "not created by Stele"},
		{[]string{"--root", filepath.Join(fixture.base, "missing")}, "no such file"},
	} {
		if code, _, stderr := run(check.arguments...); code != 2 || !strings.Contains(stderr, check.message) {
			t.Fatalf("%v = %d %s", check.arguments, code, stderr)
		}
	}
	previous := currentWorkingDirectory
	t.Cleanup(func() { currentWorkingDirectory = previous })
	currentWorkingDirectory = func() (string, error) { return "", errors.New("cwd failed") }
	if code, _, stderr := run(); code != 2 || !strings.Contains(stderr, "cwd failed") {
		t.Fatalf("cwd = %d %s", code, stderr)
	}
}

func TestPlanCatalogText(t *testing.T) {
	var output bytes.Buffer
	writePlanCatalog(&output, PlanCatalogV1{Sources: PlanSources{
		Remote:       PlanSourceState{State: planSourceOffline, Reason: "unreachable", Cached: true},
		PullRequests: PlanSourceState{State: planSourceAvailable},
	}, Worktrees: []PlanWorktree{{Kind: planWorktreeWork, Path: "/w", Revision: "abc", Uncommitted: true}}})
	for _, expected := range []string{
		"No plans found.",
		"remote branches: offline (cached refs, freshness unknown) — unreachable",
		"pull requests: available\n",
		"stele work worktree /w at abc (uncommitted work)",
	} {
		if !strings.Contains(output.String(), expected) {
			t.Fatalf("missing %q in %s", expected, output.String())
		}
	}
	for item, expected := range map[*PlanItem]string{
		{
			Source: planSourceRemoteBranch, Remote: "origin", Branch: "x", Head: "abc", Inspection: planNotFetched,
			Note: planRemoteNote,
		}: "remote-branch  origin/x  -  abc  " + planRemoteNote,
		{
			Source: planSourceWorktree, Head: "abc", Path: "/p", Inspection: planInspected,
			Note: "n",
		}: "worktree  (detached)  -  abc  n  /p",
	} {
		if line := planItemLine(*item); line != expected {
			t.Fatalf("line = %q, want %q", line, expected)
		}
	}
}

func TestInertRootsRunNoConfiguredAdapter(t *testing.T) {
	root := t.TempDir()
	markInertRoot(root)
	if _, err := exchangeSource(root, sourceConfig{}, map[string]string{}); !errors.Is(err, errInertRoot) {
		t.Fatalf("source = %v", err)
	}
	if _, err := runUIAdapterProcess(uiProcess{root: root, command: []string{"true"}}); !errors.Is(err, errInertRoot) {
		t.Fatalf("ui = %v", err)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"languages":{"marker":{"command":["false"]}}}`)
	set, err := resolveLanguageAdapters(diskFiles{}, root)
	if err != nil || slices.ContainsFunc(set.adapters, func(adapter *languageAdapter) bool {
		return adapter.identity.Name == "marker"
	}) {
		t.Fatalf("languages = %#v %v", set.adapters, err)
	}
}
