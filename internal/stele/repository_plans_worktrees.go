package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ownedWorktreeFile records, in the common Git directory and never in the
// repository tree, the worktrees Stele created.
const ownedWorktreeFile = "stele-worktrees.json"

// Kinds of a Stele-created worktree, and of a session's checkout.
const (
	planWorktreeReview = "review"
	planWorktreeWork   = "work"
	planCheckoutServed = "served"
)

// ownedWorktreeMutex serializes changes to the ownership record within the
// process.
var ownedWorktreeMutex sync.Mutex

// planClock is the time a worktree is created at. Tests replace it.
var planClock = time.Now

// ownedWorktree is one worktree Stele created.
type ownedWorktree struct {
	Path     string `json:"path"`
	Kind     string `json:"kind"`
	Revision string `json:"revision"`
	Branch   string `json:"branch,omitempty"`
	Created  string `json:"created"`
}

// ownedWorktreeRecord is the ownership record.
type ownedWorktreeRecord struct {
	SchemaVersion int             `json:"schemaVersion"`
	Worktrees     []ownedWorktree `json:"worktrees"`
}

// PlanWorktree is a Stele-created worktree as the catalog shows it.
type PlanWorktree struct {
	Kind        string `json:"kind"`
	Path        string `json:"path"`
	Revision    string `json:"revision"`
	Branch      string `json:"branch,omitempty"`
	Created     string `json:"created"`
	Uncommitted bool   `json:"uncommitted"`
}

// repositoryPlansConfig is the repositoryPlans object of stele.config.json.
type repositoryPlansConfig struct {
	WorktreeRoot string `json:"worktreeRoot"`
}

// readOwnedWorktrees reads the ownership record; a missing or unreadable
// record owns nothing.
func readOwnedWorktrees(repository planRepository) []ownedWorktree {
	var record ownedWorktreeRecord
	content, err := os.ReadFile(filepath.Join(repository.common, ownedWorktreeFile))
	if err != nil || json.Unmarshal(content, &record) != nil {
		return []ownedWorktree{}
	}
	return record.Worktrees
}

// writeOwnedWorktrees replaces the ownership record.
func writeOwnedWorktrees(repository planRepository, worktrees []ownedWorktree) error {
	content, _ := json.MarshalIndent(ownedWorktreeRecord{SchemaVersion: 1, Worktrees: worktrees}, "", "  ")
	return writeFileAtomic(filepath.Join(repository.common, ownedWorktreeFile), append(content, '\n'))
}

// recordOwnedWorktree adds a created worktree to the ownership record.
func recordOwnedWorktree(repository planRepository, worktree ownedWorktree) error {
	ownedWorktreeMutex.Lock()
	defer ownedWorktreeMutex.Unlock()
	return writeOwnedWorktrees(repository, append(readOwnedWorktrees(repository), worktree))
}

// ownedWorktreeAt is the catalog description of a Stele-created worktree at
// a path, or nil for any other.
func ownedWorktreeAt(owned []ownedWorktree, path string) *PlanWorktree {
	for _, worktree := range owned {
		if worktree.Path == path {
			return &PlanWorktree{
				Kind: worktree.Kind, Path: worktree.Path, Revision: worktree.Revision, Branch: worktree.Branch,
				Created: worktree.Created,
			}
		}
	}
	return nil
}

// ownedWorktreeStates lists the Stele-created worktrees that still exist,
// with their current revision and uncommitted-work status.
//
// @implements req.repositoryplans.ebf72b437247
func ownedWorktreeStates(owned []ownedWorktree, local planLocalState) []PlanWorktree {
	states := make([]PlanWorktree, 0)
	for _, worktree := range local.worktrees {
		described := ownedWorktreeAt(owned, worktree.path)
		if described == nil {
			continue
		}
		_, described.Uncommitted = worktreeChanges(worktree.path)
		described.Revision, described.Branch = worktree.head, worktree.branch
		states = append(states, *described)
	}
	return states
}

// planWorktreeRoot is the folder Stele creates worktrees in: the configured
// repositoryPlans.worktreeRoot, relative to the project, or a visible
// sibling folder of the repository.
func planWorktreeRoot(repository planRepository) string {
	if config, err := readConfig(repository.root); err == nil && config.RepositoryPlans != nil {
		var plans repositoryPlansConfig
		if json.Unmarshal(config.RepositoryPlans, &plans) == nil && plans.WorktreeRoot != "" {
			return resolveWithin(repository.root, plans.WorktreeRoot)
		}
	}
	main := filepath.Dir(repository.common)
	if filepath.Base(repository.common) != ".git" {
		main = repository.common
	}
	return filepath.Join(filepath.Dir(main), filepath.Base(main)+".stele-worktrees")
}

// planGitWrite runs a Git command that creates or changes state, with Git's
// hooks turned off: Stele never runs a repository's hooks.
func planGitWrite(directory string, arguments ...string) ([]byte, error) {
	return planGit(directory, append([]string{"-c", "core.hooksPath=" + os.DevNull}, arguments...)...)
}

// freeWorktreePath is the first path of a base name in a folder that does not
// exist yet.
func freeWorktreePath(folder, name string) string {
	candidate := filepath.Join(folder, name)
	for suffix := 2; pathExists(candidate); suffix++ {
		candidate = filepath.Join(folder, name+"-"+strconv.Itoa(suffix))
	}
	return candidate
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// inertRoots are the checkouts in which Stele starts no repository-configured
// command: the review worktrees of other revisions.
var inertRoots sync.Map

// markInertRoot makes a checkout inert for the life of the process.
func markInertRoot(root string) {
	inertRoots.Store(filepath.Clean(root), true)
}

// inertRoot reports whether a directory is in an inert checkout.
//
// @implements req.repositoryplans.1aced97564b8
func inertRoot(directory string) bool {
	if directory == "" {
		return false
	}
	inert := false
	inertRoots.Range(func(key, _ any) bool {
		root, _ := key.(string)
		inert = pathWithin(root, filepath.Clean(directory))
		return !inert
	})
	return inert
}

// errInertRoot refuses a repository-configured command in a review worktree.
var errInertRoot = errors.New("no repository-configured command runs in a Stele review worktree")

// materializeReview opens a revision in a detached review worktree: a clean
// one Stele created for it before, or a new one, created with hooks off and
// locked so `git worktree prune` keeps it. No existing checkout, branch or
// ref changes.
//
// @implements req.repositoryplans.1aced97564b8
func materializeReview(repository planRepository, revision string) (string, error) {
	local, err := readPlanLocalState(repository)
	if err != nil {
		return "", err
	}
	for _, worktree := range readOwnedWorktrees(repository) {
		if worktree.Kind != planWorktreeReview || worktree.Revision != revision || !checkedOutAt(local, worktree.Path,
			revision) {
			continue
		}
		if _, dirty := worktreeChanges(worktree.Path); !dirty {
			return worktree.Path, nil
		}
	}
	folder := filepath.Join(planWorktreeRoot(repository), planWorktreeReview)
	if err := ensureDirectory(folder); err != nil {
		return "", err
	}
	target := freeWorktreePath(folder, revision[:min(12, len(revision))])
	if _, err := planGitWrite(repository.top, "worktree", "add", "--detach", target, revision); err != nil {
		return "", err
	}
	target = canonicalPath(target)
	if _, err := planGitWrite(repository.top, "worktree", "lock", "--reason", "stele review", target); err != nil {
		return "", err
	}
	return target, recordOwnedWorktree(repository, ownedWorktree{
		Path: target, Kind: planWorktreeReview, Revision: revision, Created: planClock().UTC().Format(time.RFC3339),
	})
}

// checkedOutAt reports whether a path is a worktree at a revision.
func checkedOutAt(local planLocalState, path, revision string) bool {
	return slices.ContainsFunc(local.worktrees, func(worktree planWorktreeEntry) bool {
		return worktree.path == path && worktree.head == revision
	})
}

// materializeWork creates a writable worktree for an existing local branch
// that no worktree has checked out, with hooks off.
//
// @implements req.repositoryplans.79ef816197a0
func materializeWork(repository planRepository, branch, revision string) (string, error) {
	folder := filepath.Join(planWorktreeRoot(repository), planWorktreeWork)
	if err := ensureDirectory(folder); err != nil {
		return "", err
	}
	target := freeWorktreePath(folder, branchSlug(branch))
	if _, err := planGitWrite(repository.top, "worktree", "add", target, branch); err != nil {
		return "", err
	}
	target = canonicalPath(target)
	return target, recordOwnedWorktree(repository, ownedWorktree{
		Path: target, Kind: planWorktreeWork, Revision: revision, Branch: branch,
		Created: planClock().UTC().Format(time.RFC3339),
	})
}

// removeOwnedWorktree removes a worktree only when Stele created it and it
// has no uncommitted work, without forcing anything; its branch and commits
// stay.
//
// @implements req.repositoryplans.ebf72b437247
func removeOwnedWorktree(root, target string) error {
	repository, err := locatePlanRepository(root)
	if err != nil {
		return err
	}
	path := canonicalPath(target)
	owned := readOwnedWorktrees(repository)
	index := slices.IndexFunc(owned, func(worktree ownedWorktree) bool { return worktree.Path == path })
	if index < 0 {
		return fmt.Errorf("%s was not created by Stele; Stele removes only the worktrees it created", target)
	}
	if _, dirty := worktreeChanges(path); dirty {
		return fmt.Errorf("%s has uncommitted work; commit or remove it first", target)
	}
	if owned[index].Kind == planWorktreeReview {
		_, _ = planGitWrite(repository.top, "worktree", "unlock", path)
	}
	if _, err := planGitWrite(repository.top, "worktree", "remove", path); err != nil {
		return err
	}
	ownedWorktreeMutex.Lock()
	defer ownedWorktreeMutex.Unlock()
	remaining := slices.DeleteFunc(readOwnedWorktrees(repository), func(worktree ownedWorktree) bool {
		return worktree.Path == path
	})
	return writeOwnedWorktrees(repository, remaining)
}

// worktreeOf is the checkout of a branch, or false when none has it checked
// out.
func worktreeOf(local planLocalState, branch string) (planWorktreeEntry, bool) {
	for _, worktree := range local.worktrees {
		if worktree.branch == branch && branch != "" {
			return worktree, true
		}
	}
	return planWorktreeEntry{}, false
}

// hexRevision reports whether a value is a full object name.
func hexRevision(value string) bool {
	return (len(value) == 40 || len(value) == 64) && strings.Trim(value, "0123456789abcdef") == ""
}
