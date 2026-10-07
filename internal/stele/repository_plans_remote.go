package stele

import (
	"context"
	"slices"
	"strings"
	"time"
)

// planRemoteTimeout bounds a request to the remote.
var planRemoteTimeout = 15 * time.Second

// planRemoteNote is what an uninspected remote branch says instead of plans.
const planRemoteNote = "not fetched — plans not inspected"

// remoteBranches is what the remote advertised, or, when it could not be
// asked, the cached remote-tracking refs.
type remoteBranches struct {
	state    PlanSourceState
	branches map[string]string
}

// configuredRemote is the remote a repository's plans are discovered from:
// origin, or else the first remote by name, or "" without one.
func configuredRemote(repository planRepository) string {
	output, err := planGit(repository.top, "remote")
	if err != nil {
		return ""
	}
	remotes := strings.Fields(string(output))
	if slices.Contains(remotes, "origin") {
		return "origin"
	}
	if len(remotes) == 0 {
		return ""
	}
	slices.Sort(remotes)
	return remotes[0]
}

// askRemote runs one bounded, read-only request to a remote.
func askRemote(repository planRepository, arguments ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), planRemoteTimeout)
	defer cancel()
	return planGitCommand(ctx, repository.top, arguments...)
}

// advertisedHeads asks the remote for its branches, or, with a branch, for
// that branch alone, without fetching or updating any ref.
func advertisedHeads(repository planRepository, remote string, refs ...string) (map[string]string, error) {
	output, err := askRemote(repository, append([]string{"ls-remote", "--heads", remote}, refs...)...)
	if err != nil {
		return nil, err
	}
	heads := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(output)), "\n") {
		revision, ref, found := strings.Cut(line, "\t")
		if branch, isHead := strings.CutPrefix(ref, "refs/heads/"); found && isHead {
			heads[branch] = revision
		}
	}
	return heads, nil
}

// discoverRemoteBranches lists the branches the configured remote
// advertises, with or without a pull request. When the remote cannot be
// asked, it reports why and keeps the cached remote-tracking refs, marked as
// cached with unknown freshness.
//
// @implements req.repositoryplans.d9753c97a24a
func discoverRemoteBranches(repository planRepository, local planLocalState) remoteBranches {
	remote := configuredRemote(repository)
	if remote == "" {
		return remoteBranches{state: PlanSourceState{State: planSourceUnavailable, Reason: "no remote is configured"}}
	}
	heads, err := advertisedHeads(repository, remote)
	if err == nil {
		return remoteBranches{state: PlanSourceState{State: planSourceAvailable, Remote: remote}, branches: heads}
	}
	cached := map[string]string{}
	for name, revision := range local.remotes {
		if branch, ofRemote := strings.CutPrefix(name, remote+"/"); ofRemote {
			cached[branch] = revision
		}
	}
	return remoteBranches{
		state:    PlanSourceState{State: planSourceOffline, Reason: err.Error(), Remote: remote, Cached: true},
		branches: cached,
	}
}

// commitPresent reports whether a revision's commit is in the local object
// store.
func commitPresent(repository planRepository, revision string) bool {
	_, err := planGit(repository.top, "cat-file", "-e", revision+"^{commit}")
	return err == nil
}

// remoteItems lists the plans of each remote branch whose head is present
// locally, and an uninspected item for every other branch: never guessed
// plans, and never an empty list for a branch nobody read.
//
// @implements req.repositoryplans.d9753c97a24a
func (service *planCatalogService) remoteItems(repository planRepository, remote remoteBranches) []PlanItem {
	items := make([]PlanItem, 0)
	for _, branch := range sortedKeys(remote.branches) {
		revision := remote.branches[branch]
		base := PlanItem{
			Repository: repository.common, Head: revision, Revision: revision, Source: planSourceRemoteBranch,
			Branch: branch, Remote: remote.state.Remote, Cached: remote.state.Cached,
		}
		if base.Cached {
			base.Freshness = "unknown"
		}
		if !commitPresent(repository, revision) {
			base.Inspection, base.Note = planNotFetched, planRemoteNote
			items = append(items, base)
			continue
		}
		items = append(items, service.revisionItems(repository, base)...)
	}
	return items
}
