package stele

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// Modes of opening a plan.
const (
	planModeReview = "review"
	planModeWork   = "work"
)

// PlanOpenRequest opens one catalog item: its identity, the head the
// catalog showed, and whether to review it or work on it.
type PlanOpenRequest struct {
	Item         PlanItemIdentity `json:"item"`
	ExpectedHead string           `json:"expectedHead"`
	Mode         string           `json:"mode"`
}

// PlanItemIdentity names a catalog item by its source.
type PlanItemIdentity struct {
	Source      string `json:"source"`
	ChangeID    string `json:"changeId,omitempty"`
	Branch      string `json:"branch,omitempty"`
	Remote      string `json:"remote,omitempty"`
	Path        string `json:"path,omitempty"`
	PullRequest int    `json:"pullRequest,omitempty"`
}

// planOpened is the checkout an open request resolved to.
type planOpened struct {
	root     string
	kind     string
	branch   string
	head     string
	readOnly bool
}

// planConflict is why a plan cannot be opened as asked, with the current
// head when the item moved.
type planConflict struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Current string `json:"currentHead,omitempty"`
}

func (conflict *planConflict) Error() string {
	return conflict.Message
}

func conflictOf(code, message, current string) error {
	return &planConflict{Code: code, Message: message, Current: current}
}

// movedConflict refuses an item whose head is no longer the one listed.
func movedConflict(what, current string) error {
	return conflictOf("moved", fmt.Sprintf("%s moved to %s since it was listed; list the plans again", what, current),
		current)
}

// open resolves an open request: review materializes the listed revision in
// a detached, read-only worktree, fetching a missing head only into a
// Stele-owned ref; work opens the branch where it is checked out or in a new
// worktree. Both refuse an item whose head moved before anything is fetched
// or created, and neither switches, stashes, resets, merges or cleans any
// existing checkout.
//
// @implements req.repositoryplans.1aced97564b8
// @implements req.repositoryplans.79ef816197a0
// @implements req.repositoryplans.d9753c97a24a
func (service *planCatalogService) open(root string, request PlanOpenRequest) (planOpened, error) {
	if request.Mode != planModeReview && request.Mode != planModeWork {
		return planOpened{}, conflictOf("invalid", "the mode must be review or work", "")
	}
	repository, err := locatePlanRepository(root)
	if err != nil {
		return planOpened{}, err
	}
	local, err := readPlanLocalState(repository)
	if err != nil {
		return planOpened{}, err
	}
	item, expected := request.Item, request.ExpectedHead
	if item.Source == planSourceWorkingTree {
		return servedCheckout(repository, local), nil
	}
	if !hexRevision(expected) {
		return planOpened{}, conflictOf("invalid", "expectedHead must be a full revision", "")
	}
	switch item.Source {
	case planSourceCheckout, planSourceBranch, planSourceWorktree:
		return openLocal(repository, local, item, expected, request.Mode)
	case planSourceRemoteBranch:
		return service.openRemoteBranch(repository, local, item, expected, request.Mode)
	case planSourcePullRequest:
		return service.openPullRequest(repository, local, item, expected, request.Mode)
	default:
		return planOpened{}, conflictOf("invalid", "unknown item source "+strconv.Quote(item.Source), "")
	}
}

// servedCheckout is the checkout the host serves.
func servedCheckout(repository planRepository, local planLocalState) planOpened {
	opened := planOpened{root: repository.root, kind: planCheckoutServed}
	for _, worktree := range local.worktrees {
		if worktree.path == repository.top {
			opened.branch, opened.head = worktree.branch, worktree.head
		}
	}
	return opened
}

// openLocal opens the head of the served checkout, a local branch or a
// linked worktree.
func openLocal(repository planRepository, local planLocalState, item PlanItemIdentity, expected, mode string) (
	planOpened, error,
) {
	branch, current := item.Branch, ""
	switch item.Source {
	case planSourceCheckout:
		served := servedCheckout(repository, local)
		branch, current = served.branch, served.head
	case planSourceBranch:
		current = local.heads[branch]
	default:
		for _, worktree := range local.worktrees {
			if filepath.Join(worktree.path, filepath.FromSlash(repository.prefix)) == filepath.Clean(item.Path) {
				branch, current = worktree.branch, worktree.head
			}
		}
	}
	switch {
	case current == "":
		return planOpened{}, conflictOf("missing", "the item no longer exists; list the plans again", "")
	case current != expected:
		return planOpened{}, movedConflict(choose(branch != "", "branch "+branch, "the worktree"), current)
	case mode == planModeReview:
		return reviewAt(repository, branch, expected)
	case item.Source == planSourceWorktree && branch == "":
		return workAt(repository, item.Path, "", expected), nil
	}
	return workOnBranch(repository, local, branch, expected)
}

// reviewAt opens a revision for read-only review.
func reviewAt(repository planRepository, branch, revision string) (planOpened, error) {
	path, err := materializeReview(repository, revision)
	if err != nil {
		return planOpened{}, err
	}
	markInertRoot(path)
	return planOpened{
		root: filepath.Join(path, filepath.FromSlash(repository.prefix)), kind: planWorktreeReview, branch: branch,
		head: revision, readOnly: true,
	}, nil
}

// workAt is a writable session on an existing checkout's project.
func workAt(repository planRepository, root, branch, head string) planOpened {
	kind := choose(filepath.Clean(root) == repository.root, planCheckoutServed, planWorktreeWork)
	return planOpened{root: filepath.Clean(root), kind: kind, branch: branch, head: head}
}

// workOnBranch opens a local branch for work: in the worktree that has it
// checked out, including the served checkout, or in a new worktree.
func workOnBranch(repository planRepository, local planLocalState, branch, head string) (planOpened, error) {
	if branch == "" {
		return planOpened{}, conflictOf("detached", "a detached checkout has no branch to work on", "")
	}
	if worktree, checkedOut := worktreeOf(local, branch); checkedOut {
		return workAt(repository, filepath.Join(worktree.path, filepath.FromSlash(repository.prefix)), branch, head),
			nil
	}
	path, err := materializeWork(repository, branch, head)
	if err != nil {
		return planOpened{}, err
	}
	return workAt(repository, filepath.Join(path, filepath.FromSlash(repository.prefix)), branch, head), nil
}

// openRemoteBranch opens a branch the remote advertises after checking that
// the remote still advertises the listed head.
func (service *planCatalogService) openRemoteBranch(repository planRepository, local planLocalState,
	item PlanItemIdentity, expected, mode string,
) (planOpened, error) {
	remote := configuredRemote(repository)
	if item.Remote != remote || item.Branch == "" {
		return planOpened{}, conflictOf("invalid", "the item does not name a branch of the configured remote", "")
	}
	stele := "refs/stele/branches/" + remote + "/" + item.Branch
	if err := confirmRemoteHead(repository, remote, "refs/heads/"+item.Branch, "branch "+item.Branch, expected,
		stele); err != nil {
		return planOpened{}, err
	}
	if mode == planModeReview {
		return reviewAt(repository, item.Branch, expected)
	}
	return workOnRemoteBranch(repository, local, remote, item.Branch, expected)
}

// openPullRequest opens an open pull request after checking that its head
// is still the listed one. A fork's pull request is for review only.
func (service *planCatalogService) openPullRequest(repository planRepository, local planLocalState,
	item PlanItemIdentity, expected, mode string,
) (planOpened, error) {
	discovery := service.github.discover(repository, configuredRemote(repository))
	var request *PlanPullRequest
	for index := range discovery.requests {
		if discovery.requests[index].Number == item.PullRequest {
			request = &discovery.requests[index]
		}
	}
	if request == nil {
		reason := choose(discovery.state.State == planSourceAvailable, "it is not open",
			"pull requests are "+discovery.state.State+": "+discovery.state.Reason)
		return planOpened{}, conflictOf("missing", fmt.Sprintf("pull request #%d cannot be opened: %s",
			item.PullRequest, reason), "")
	}
	if mode == planModeWork && request.Fork {
		return planOpened{}, conflictOf("review-only",
			fmt.Sprintf("pull request #%d comes from a fork, so it can be opened for review only", request.Number), "")
	}
	remote := configuredRemote(repository)
	number := strconv.Itoa(request.Number)
	if err := confirmRemoteHead(repository, remote, "refs/pull/"+number+"/head", "pull request #"+number, expected,
		"refs/stele/pull/"+number+"/head"); err != nil {
		return planOpened{}, err
	}
	if mode == planModeReview {
		return reviewAt(repository, request.HeadBranch, expected)
	}
	return workOnRemoteBranch(repository, local, remote, request.HeadBranch, expected)
}

// confirmRemoteHead checks that the remote still has a ref at the expected
// revision, and makes the revision present: when it is missing locally, it
// fetches that ref alone into a Stele-owned ref, with no tags, no
// submodules and no opportunistic remote-tracking update, and checks the
// fetched object. It refuses before fetching
// when the ref moved, and opens a present revision when the remote cannot
// be asked.
func confirmRemoteHead(repository planRepository, remote, ref, what, expected, steleRef string) error {
	output, err := askRemote(repository, "ls-remote", remote, ref)
	present := commitPresent(repository, expected)
	switch {
	case err != nil && present:
		return nil
	case err != nil:
		return conflictOf(planSourceOffline, what+" cannot be checked: "+err.Error(), "")
	}
	current, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\t")
	if current == "" {
		return conflictOf("missing", what+" is no longer on the remote", "")
	}
	if current != expected {
		return movedConflict(what, current)
	}
	if present {
		return nil
	}
	if _, err := planGitWrite(repository.top, "fetch", "--no-tags", "--no-recurse-submodules",
		"--no-write-fetch-head", "--refmap=", remote, "+"+ref+":"+steleRef); err != nil {
		return err
	}
	if fetched, _ := planGit(repository.top, "rev-parse", "--verify", "--quiet", steleRef); strings.TrimSpace(
		string(fetched)) != expected {
		return movedConflict(what, strings.TrimSpace(string(fetched)))
	}
	return nil
}

// workOnRemoteBranch opens a branch of this repository for work: the local
// branch of that name when it is at the selected head, or a new local branch
// at that head that tracks the remote branch. A local branch at another
// revision is never updated; Stele reports how it differs.
func workOnRemoteBranch(repository planRepository, local planLocalState, remote, branch, head string) (planOpened,
	error,
) {
	if existing, found := local.heads[branch]; found {
		if existing != head {
			return planOpened{}, conflictOf("diverged", fmt.Sprintf("the local branch %s is %s: it is at %s and the "+
				"selected head is %s; Stele does not update it", branch, branchRelation(repository, existing, head),
				existing, head), existing)
		}
		return workOnBranch(repository, local, branch, head)
	}
	if _, err := planGitWrite(repository.top, "branch", "--no-track", branch, head); err != nil {
		return planOpened{}, err
	}
	for key, value := range map[string]string{"remote": remote, "merge": "refs/heads/" + branch} {
		if _, err := planGitWrite(repository.top, "config", "branch."+branch+"."+key, value); err != nil {
			return planOpened{}, err
		}
	}
	return workOnBranch(repository, planLocalState{}, branch, head)
}

// branchRelation says whether a local branch is ahead of, behind or
// diverged from a selected head.
func branchRelation(repository planRepository, local, selected string) string {
	_, behindErr := planGit(repository.top, "merge-base", "--is-ancestor", local, selected)
	_, aheadErr := planGit(repository.top, "merge-base", "--is-ancestor", selected, local)
	switch {
	case aheadErr == nil:
		return "ahead"
	case behindErr == nil:
		return "behind"
	default:
		return "diverged"
	}
}

// asPlanConflict reports whether an error is a plan conflict.
func asPlanConflict(err error) (*planConflict, bool) {
	var conflict *planConflict
	return conflict, errors.As(err, &conflict)
}
