package stele

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

// planCatalogSchemaVersion is the version of the repository plan catalog,
// versioned apart from the project snapshot.
const planCatalogSchemaVersion = 1

// Source kinds of a catalog item.
const (
	planSourceCheckout     = "checkout"
	planSourceWorkingTree  = "working-tree"
	planSourceBranch       = "branch"
	planSourceWorktree     = "worktree"
	planSourceRemoteBranch = "remote-branch"
	planSourcePullRequest  = "pull-request"
)

// planWorkingTreeHead is the head of an item that is uncommitted work.
const planWorkingTreeHead = "working-tree"

// Inspection states of a catalog item.
const (
	planInspected  = "inspected"
	planNotFetched = "not-fetched"
)

// Discovery states of a catalog source.
const (
	planSourceAvailable       = "available"
	planSourceOffline         = "offline"
	planSourceUnauthenticated = "unauthenticated"
	planSourceDenied          = "denied"
	planSourceUnavailable     = "unavailable"
)

// PlanCatalogV1 is every plan of a repository that Stele can find: in the
// served checkout and its uncommitted work, in local branches and linked
// worktrees, in branches the remote advertises and in open pull requests.
type PlanCatalogV1 struct {
	SchemaVersion int            `json:"schemaVersion"`
	Repository    PlanRepository `json:"repository"`
	Sources       PlanSources    `json:"sources"`
	Items         []PlanItem     `json:"items"`
	Worktrees     []PlanWorktree `json:"worktrees"`
}

// PlanRepository is the repository of a catalog: its common Git directory,
// which every linked worktree shares, and the checkout it was listed from.
type PlanRepository struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Root string `json:"root"`
}

// PlanSources reports what each optional source answered.
type PlanSources struct {
	Remote       PlanSourceState `json:"remote"`
	PullRequests PlanSourceState `json:"pullRequests"`
}

// PlanSourceState is a source's discovery state with its reason. A source
// that failed never looks like an empty list.
type PlanSourceState struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Remote string `json:"remote,omitempty"`
	// Cached is set when the remote branches listed are the local
	// remote-tracking refs, whose freshness is unknown.
	Cached bool `json:"cached,omitempty"`
}

// PlanItem is one plan at one head: a change on a revision, or a remote
// branch whose plans are not inspected yet.
type PlanItem struct {
	Repository string `json:"repository"`
	ChangeID   string `json:"changeId,omitempty"`
	Head       string `json:"head"`
	// Revision is the commit of the item; for uncommitted work, the commit
	// the work is on.
	Revision    string `json:"revision"`
	Source      string `json:"source"`
	Branch      string `json:"branch,omitempty"`
	Remote      string `json:"remote,omitempty"`
	Path        string `json:"path,omitempty"`
	Uncommitted *bool  `json:"uncommitted,omitempty"`
	Inspection  string `json:"inspection"`
	Note        string `json:"note,omitempty"`
	// Cached and Freshness mark a remote branch read from the local
	// remote-tracking refs.
	Cached       bool                 `json:"cached,omitempty"`
	Freshness    string               `json:"freshness,omitempty"`
	Stage        string               `json:"stage,omitempty"`
	BlockedBy    []string             `json:"blockedBy,omitempty"`
	Tasks        *ProjectTasks        `json:"tasks,omitempty"`
	PlanApproval *ProjectPlanApproval `json:"planApproval,omitempty"`
	Error        string               `json:"error,omitempty"`
	PullRequest  *PlanPullRequest     `json:"pullRequest,omitempty"`
	Worktree     *PlanWorktree        `json:"steleWorktree,omitempty"`
}

// planSummary is what the committed plan files of a change show: its stage
// on the plan ladder, its tasks, and its evidence approvals.
type planSummary struct {
	stage     string
	blockedBy []string
	tasks     ProjectTasks
	approval  ProjectPlanApproval
	err       string
}

// planStage places a change on the part of the lifecycle ladder that its
// plan files decide: planned until every evidence entry is approved, then
// approved until a task is checked, then implementing. Verification and
// human review need the project's evidence, which a listing never runs.
func planStage(approval ProjectPlanApproval, tasks ProjectTasks) (string, []string) {
	if blockers := planApprovalBlockers(approval); len(blockers) > 0 {
		return stagePlanned, blockers
	}
	if tasks.Done == 0 {
		return stageApproved, []string{"not-started"}
	}
	return stageImplementing, []string{}
}

// summarizePlans reads every active change of a project through its files:
// tasks, linkage plan and delta specifications only. It never reaches a
// language adapter, OpenSpec, a runner, or an advisor.
//
// @implements req.repositoryplans.06bfbae6fe8d
func summarizePlans(files repoFiles, root string) map[string]planSummary {
	_, folders := files.children(filepath.Join(root, "openspec", "changes"))
	summaries := make(map[string]planSummary, len(folders))
	base, scopeErr := reviewVerificationScope(root, files, ReviewScope{Kind: "specs", ID: "specs"})
	for _, id := range folders {
		if id == "archive" {
			continue
		}
		if scopeErr != nil {
			summaries[id] = planSummary{err: scopeErr.Error(), blockedBy: []string{"unreadable"}, stage: stagePlanned}
			continue
		}
		summaries[id] = summarizePlan(files, root, base, id)
	}
	return summaries
}

func summarizePlan(files repoFiles, root string, base verificationScope, id string) planSummary {
	scope := base
	scope.currentSpecs, scope.changeID = false, id
	summary := planSummary{tasks: countChangeTasks(files, root, id)}
	parsed, err := scope.spec().ParseSpecs(root, scope)
	if err != nil {
		return planSummary{
			err: err.Error(), blockedBy: []string{"unreadable"}, stage: stagePlanned, tasks: summary.tasks,
		}
	}
	plan, _ := loadChangePlan(root, scope)
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			for _, entry := range plan.Evidence[scenario.ID] {
				countApproval(&summary.approval, approvalState(scenario, entry))
			}
		}
	}
	settleApprovalStatus(&summary.approval)
	summary.stage, summary.blockedBy = planStage(summary.approval, summary.tasks)
	return summary
}

// planSummaryCache keeps the summaries of each revision of each project
// folder; a revision is immutable, so they never go stale.
//
// @implements req.repositoryplans.06bfbae6fe8d
type planSummaryCache struct {
	mutex     sync.Mutex
	revisions map[string]map[string]planSummary
}

func newPlanSummaryCache() *planSummaryCache {
	return &planSummaryCache{revisions: map[string]map[string]planSummary{}}
}

// revision returns the summaries of a revision, reading its files once.
func (cache *planSummaryCache) revision(repository planRepository, revision string) (map[string]planSummary, error) {
	key := repository.prefix + "\x00" + revision
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	if summaries, kept := cache.revisions[key]; kept {
		return summaries, nil
	}
	files, err := openCommitFiles(repository.top, repository.root, repository.prefix, revision)
	if err != nil {
		return nil, err
	}
	summaries := summarizePlans(files, repository.root)
	cache.revisions[key] = summaries
	return summaries, nil
}

// planRepository is where a served project is in its repository.
type planRepository struct {
	// root is the served project root, top the top of its checkout, and
	// prefix the project's folder in the repository.
	root, top, prefix string
	// common is the common Git directory, the repository's identity.
	common string
}

// planWorktree is one checkout of the repository as `git worktree list`
// reports it.
type planWorktreeEntry struct {
	path, head, branch string
	bare               bool
}

// planLocalState is the local refs and checkouts of a repository.
type planLocalState struct {
	worktrees []planWorktreeEntry
	// heads are the local branches and remotes the remote-tracking refs,
	// by name, with their revisions.
	heads   map[string]string
	remotes map[string]string
}

// locatePlanRepository finds the repository of a served project.
func locatePlanRepository(root string) (planRepository, error) {
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return planRepository{}, err
	}
	output, err := planGit(canonical, "rev-parse", "--path-format=absolute", "--git-common-dir", "--show-toplevel",
		"--show-prefix")
	if err != nil {
		return planRepository{}, err
	}
	// A successful rev-parse prints one line per question.
	lines := strings.Split(string(output), "\n")
	return planRepository{
		root: canonical, top: canonicalPath(lines[1]), prefix: lines[2], common: canonicalPath(lines[0]),
	}, nil
}

// canonicalPath resolves links in a path Git reported, and keeps it as
// given when it cannot.
func canonicalPath(value string) string {
	if resolved, err := filepath.EvalSymlinks(value); err == nil {
		return resolved
	}
	return filepath.Clean(value)
}

// readPlanLocalState lists the checkouts and refs of a repository with
// plumbing only.
func readPlanLocalState(repository planRepository) (planLocalState, error) {
	listing, err := planGit(repository.top, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return planLocalState{}, err
	}
	refs, err := planGit(repository.top, "for-each-ref", "--format=%(refname)%00%(objectname)", "refs/heads",
		"refs/remotes")
	if err != nil {
		return planLocalState{}, err
	}
	state := planLocalState{
		worktrees: parseWorktreeList(listing), heads: map[string]string{}, remotes: map[string]string{},
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(refs)), "\n") {
		name, revision, _ := strings.Cut(line, "\x00")
		if branch, local := strings.CutPrefix(name, "refs/heads/"); local {
			state.heads[branch] = revision
		} else if remote, tracking := strings.CutPrefix(name, "refs/remotes/"); tracking && !strings.HasSuffix(remote,
			"/HEAD") {
			state.remotes[remote] = revision
		}
	}
	return state, nil
}

// parseWorktreeList reads `git worktree list --porcelain -z`.
func parseWorktreeList(output []byte) []planWorktreeEntry {
	worktrees := make([]planWorktreeEntry, 0)
	var current *planWorktreeEntry
	for field := range bytes.SplitSeq(output, []byte{0}) {
		key, value, _ := strings.Cut(string(field), " ")
		switch key {
		case "worktree":
			worktrees = append(worktrees, planWorktreeEntry{path: canonicalPath(value)})
			current = &worktrees[len(worktrees)-1]
		case "HEAD":
			current.head = value
		case "branch":
			current.branch = strings.TrimPrefix(value, "refs/heads/")
		case "bare":
			current.bare = true
		}
	}
	return worktrees
}

// worktreeChanges lists the uncommitted paths of a checkout, relative to its
// top, and whether there are any.
func worktreeChanges(directory string) ([]string, bool) {
	output, err := planGit(directory, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return nil, true
	}
	paths := make([]string, 0)
	for entry := range bytes.SplitSeq(output, []byte{0}) {
		if len(entry) > 3 {
			paths = append(paths, filepath.ToSlash(string(entry[3:])))
		}
	}
	return paths, len(paths) > 0
}

// changedPlans names the active changes whose files a checkout's uncommitted
// paths touch, apart from their event files.
func changedPlans(paths []string, prefix string) map[string]bool {
	changed := map[string]bool{}
	for _, file := range paths {
		relative, inside := strings.CutPrefix(file, prefix)
		parts := strings.Split(relative, "/")
		if inside && len(parts) > 3 && parts[0] == "openspec" && parts[1] == "changes" && parts[2] != "archive" &&
			!isEventPath(relative) {
			changed[parts[2]] = true
		}
	}
	return changed
}

// planCatalogService lists and opens the plans of the repository a host or
// command serves. It keeps the summaries of every revision it read and the
// last pull request discovery.
type planCatalogService struct {
	summaries *planSummaryCache
	github    *githubPlanDiscovery
}

func newPlanCatalogService() *planCatalogService {
	return &planCatalogService{summaries: newPlanSummaryCache(), github: newGitHubPlanDiscovery()}
}

// list composes the catalog of the repository of a served project. Listing
// changes no checkout, index or ref, and fetches nothing.
//
// @implements req.repositoryplans.6e25e1198851
// @implements req.repositoryplans.06bfbae6fe8d
func (service *planCatalogService) list(root string) (PlanCatalogV1, error) {
	repository, err := locatePlanRepository(root)
	if err != nil {
		return PlanCatalogV1{}, err
	}
	local, err := readPlanLocalState(repository)
	if err != nil {
		return PlanCatalogV1{}, err
	}
	owned := readOwnedWorktrees(repository)
	catalog := PlanCatalogV1{
		SchemaVersion: planCatalogSchemaVersion,
		Repository: PlanRepository{
			ID: repository.common, Name: filepath.Base(repository.top), Root: repository.root,
		},
		Items: make([]PlanItem, 0), Worktrees: ownedWorktreeStates(owned, local),
	}
	catalog.Items = append(catalog.Items, service.localItems(repository, local, owned)...)
	remote := discoverRemoteBranches(repository, local)
	catalog.Sources.Remote = remote.state
	catalog.Items = append(catalog.Items, service.remoteItems(repository, remote)...)
	pulls := service.github.discover(repository, remote.state.Remote)
	catalog.Sources.PullRequests = pulls.state
	catalog.Items = append(catalog.Items, service.pullRequestItems(repository, pulls.requests)...)
	return catalog, nil
}

// localItems lists the served checkout's head and uncommitted work, every
// linked worktree's head and every other local branch's head.
func (service *planCatalogService) localItems(repository planRepository, local planLocalState,
	owned []ownedWorktree,
) []PlanItem {
	items := make([]PlanItem, 0)
	checkedOut := map[string]bool{}
	for _, worktree := range local.worktrees {
		if worktree.bare || worktree.head == "" {
			continue
		}
		checkedOut[worktree.branch] = worktree.branch != ""
		paths, uncommitted := worktreeChanges(worktree.path)
		base := PlanItem{
			Repository: repository.common, Head: worktree.head, Revision: worktree.head, Branch: worktree.branch,
			Path: filepath.Join(worktree.path, filepath.FromSlash(repository.prefix)), Uncommitted: &uncommitted,
			Source: planSourceWorktree, Worktree: ownedWorktreeAt(owned, worktree.path),
		}
		if worktree.path == repository.top {
			base.Source = planSourceCheckout
		}
		items = append(items, service.revisionItems(repository, base)...)
		if base.Source == planSourceCheckout {
			items = append(items, workingTreeItems(repository, base, changedPlans(paths, repository.prefix))...)
		}
	}
	for _, branch := range sortedKeys(local.heads) {
		if !checkedOut[branch] {
			items = append(items, service.revisionItems(repository, PlanItem{
				Repository: repository.common, Head: local.heads[branch], Revision: local.heads[branch],
				Branch: branch, Source: planSourceBranch,
			})...)
		}
	}
	return items
}

// revisionItems lists one item per active change of a revision, or one
// unreadable item when the revision cannot be read.
func (service *planCatalogService) revisionItems(repository planRepository, base PlanItem) []PlanItem {
	summaries, err := service.summaries.revision(repository, base.Revision)
	if err != nil {
		base.Inspection, base.Error = planInspected, err.Error()
		return []PlanItem{base}
	}
	return summaryItems(base, summaries)
}

// summaryItems lists one item per summarized change, in change order.
func summaryItems(base PlanItem, summaries map[string]planSummary) []PlanItem {
	items := make([]PlanItem, 0, len(summaries))
	for _, id := range sortedKeys(summaries) {
		items = append(items, withSummary(base, id, summaries[id]))
	}
	return items
}

// withSummary is an item of one change with what its plan files show.
func withSummary(base PlanItem, id string, summary planSummary) PlanItem {
	item := base
	item.ChangeID, item.Inspection = id, planInspected
	tasks, approval := summary.tasks, summary.approval
	item.Stage, item.BlockedBy, item.Tasks, item.Error = summary.stage, summary.blockedBy, &tasks, summary.err
	if summary.err == "" {
		item.PlanApproval = &approval
	}
	return item
}

// workingTreeItems lists the uncommitted work of the served checkout on the
// changes it touches, read from the disk and labelled as uncommitted.
func workingTreeItems(repository planRepository, checkout PlanItem, changed map[string]bool) []PlanItem {
	if len(changed) == 0 {
		return nil
	}
	summaries := summarizePlans(rootedPlanFiles(repository.root), repository.root)
	items := make([]PlanItem, 0, len(changed))
	for _, id := range sortedKeys(changed) {
		summary, active := summaries[id]
		if !active {
			continue
		}
		base := checkout
		base.Source, base.Head, base.Worktree = planSourceWorkingTree, planWorkingTreeHead, nil
		items = append(items, withSummary(base, id, summary))
	}
	return items
}

// rootedPlanFiles reads a project root from the disk.
func rootedPlanFiles(root string) repoFiles {
	if files, err := newRootedDiskFiles(root); err == nil {
		return files
	}
	return diskFiles{}
}

// countChangeTasks counts the checked and all task checkboxes of a change.
func countChangeTasks(files repoFiles, root, id string) ProjectTasks {
	content, _ := files.readFile(filepath.Join(root, "openspec", "changes", id, "tasks.md"))
	var tasks ProjectTasks
	for line := range strings.SplitSeq(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "- [x]"), strings.HasPrefix(trimmed, "- [X]"):
			tasks.Done++
			tasks.Total++
		case strings.HasPrefix(trimmed, "- [ ]"):
			tasks.Total++
		}
	}
	return tasks
}

// branchSlug is a branch name as one folder name.
func branchSlug(branch string) string {
	return strings.NewReplacer("/", "-", "\\", "-", "..", "-").Replace(path.Clean("/" + branch)[1:])
}

// ensureDirectory creates a directory and its parents.
func ensureDirectory(directory string) error {
	return os.MkdirAll(directory, 0o755)
}
