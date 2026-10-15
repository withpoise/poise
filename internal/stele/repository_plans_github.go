package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// githubPlanTimeout bounds one `gh` request, and githubPlanReuse is how long
// a discovery answers again before `gh` is asked anew.
var (
	githubPlanTimeout = 20 * time.Second
	githubPlanReuse   = 30 * time.Second
)

// githubPullRequestFields are the fields requested from `gh pr list`.
const githubPullRequestFields = "number,title,url,isDraft,baseRefName,headRefName,headRefOid,isCrossRepository,files"

// githubRemotePattern reads the owner and repository of a GitHub remote URL.
var githubRemotePattern = regexp.MustCompile(`^(?:https://github\.com/|ssh://git@github\.com/|git@github\.com:)` +
	`([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

// lookGitHubCLI finds the user's `gh`, and runGitHubCLI runs it. Tests
// replace neither: they put a recorded stand-in on PATH.
var (
	lookGitHubCLI = exec.LookPath
	runGitHubCLI  = func(ctx context.Context, executable, directory string, arguments ...string) ([]byte, string,
		error,
	) {
		command := exec.CommandContext(ctx, executable, arguments...)
		command.Dir = directory
		command.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1")
		var stderr bytes.Buffer
		command.Stderr = &stderr
		output, err := command.Output()
		return output, stderr.String(), err
	}
)

// PlanPullRequest is an open pull request as the user's `gh` lists it, with
// the changes its files touch.
type PlanPullRequest struct {
	Number       int      `json:"number"`
	Title        string   `json:"title"`
	URL          string   `json:"url"`
	Draft        bool     `json:"draft"`
	BaseBranch   string   `json:"baseBranch"`
	HeadBranch   string   `json:"headBranch"`
	HeadRevision string   `json:"headRevision"`
	Fork         bool     `json:"fork"`
	ChangeIDs    []string `json:"changeIds"`
}

// githubPullRequest is one entry of `gh pr list --json`.
type githubPullRequest struct {
	Number            int    `json:"number"`
	Title             string `json:"title"`
	URL               string `json:"url"`
	IsDraft           bool   `json:"isDraft"`
	BaseRefName       string `json:"baseRefName"`
	HeadRefName       string `json:"headRefName"`
	HeadRefOid        string `json:"headRefOid"`
	IsCrossRepository bool   `json:"isCrossRepository"`
	Files             []struct {
		Path string `json:"path"`
	} `json:"files"`
}

// pullRequestDiscovery is what one discovery found, or why it found nothing.
type pullRequestDiscovery struct {
	state    PlanSourceState
	requests []PlanPullRequest
}

// githubPlanDiscovery discovers open pull requests through the user's
// installed, authenticated `gh`, read-only, and answers again from its last
// discovery for a short while. It never stores or prints a credential.
type githubPlanDiscovery struct {
	mutex  sync.Mutex
	key    string
	at     time.Time
	result pullRequestDiscovery
	now    func() time.Time
}

func newGitHubPlanDiscovery() *githubPlanDiscovery {
	return &githubPlanDiscovery{now: time.Now}
}

// githubRepositorySlug is the owner/name of a GitHub remote URL.
func githubRepositorySlug(remoteURL string) (string, bool) {
	match := githubRemotePattern.FindStringSubmatch(strings.TrimSpace(remoteURL))
	if match == nil {
		return "", false
	}
	return match[1] + "/" + match[2], true
}

// discover lists the open pull requests of the remote's base repository.
//
// @implements req.repositoryplans.f5829d72b378
func (discovery *githubPlanDiscovery) discover(repository planRepository, remote string) pullRequestDiscovery {
	if remote == "" {
		return failedDiscovery(planSourceUnavailable, "no remote is configured")
	}
	remoteURL, err := planGit(repository.top, "config", "--get", "remote."+remote+".url")
	if err != nil {
		return failedDiscovery(planSourceUnavailable, err.Error())
	}
	slug, isGitHub := githubRepositorySlug(string(remoteURL))
	if !isGitHub {
		return failedDiscovery(planSourceUnavailable, "the remote "+remote+" is not a GitHub repository")
	}
	discovery.mutex.Lock()
	defer discovery.mutex.Unlock()
	if discovery.key == slug && discovery.now().Sub(discovery.at) < githubPlanReuse {
		return discovery.result
	}
	discovery.key, discovery.at = slug, discovery.now()
	discovery.result = listPullRequests(repository, slug)
	return discovery.result
}

func failedDiscovery(state, reason string) pullRequestDiscovery {
	return pullRequestDiscovery{state: PlanSourceState{State: state, Reason: reason}}
}

// listPullRequests asks `gh` for the open pull requests of a repository.
func listPullRequests(repository planRepository, slug string) pullRequestDiscovery {
	executable, err := lookGitHubCLI("gh")
	if err != nil {
		return failedDiscovery(planSourceUnavailable, "gh is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), githubPlanTimeout)
	defer cancel()
	output, stderr, err := runGitHubCLI(ctx, executable, repository.top, "pr", "list", "--repo", slug, "--state",
		"open", "--limit", "100", "--json", githubPullRequestFields)
	if err != nil {
		state, reason := classifyGitHubFailure(stderr, err, ctx.Err())
		return failedDiscovery(state, reason)
	}
	var listed []githubPullRequest
	if err := json.Unmarshal(output, &listed); err != nil {
		return failedDiscovery(planSourceUnavailable, "gh answered with unreadable JSON: "+err.Error())
	}
	discovery := pullRequestDiscovery{
		state: PlanSourceState{State: planSourceAvailable, Remote: slug}, requests: make([]PlanPullRequest, 0),
	}
	for _, request := range listed {
		discovery.requests = append(discovery.requests, PlanPullRequest{
			Number: request.Number, Title: request.Title, URL: request.URL, Draft: request.IsDraft,
			BaseBranch: request.BaseRefName, HeadBranch: request.HeadRefName, HeadRevision: request.HeadRefOid,
			Fork: request.IsCrossRepository, ChangeIDs: pullRequestChanges(request, repository.prefix),
		})
	}
	slices.SortFunc(discovery.requests, func(a, b PlanPullRequest) int { return a.Number - b.Number })
	return discovery
}

// pullRequestChanges names the active changes whose files a pull request
// changes.
func pullRequestChanges(request githubPullRequest, prefix string) []string {
	paths := make([]string, 0, len(request.Files))
	for _, file := range request.Files {
		paths = append(paths, file.Path)
	}
	return sortedKeys(changedPlans(paths, prefix))
}

// classifyGitHubFailure maps a failed `gh` request to a source state with
// its reason, the first line gh wrote.
func classifyGitHubFailure(stderr string, err, timeout error) (string, string) {
	reason, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	if reason == "" {
		reason = err.Error()
	}
	lower := strings.ToLower(stderr)
	switch {
	case errors.Is(timeout, context.DeadlineExceeded):
		return planSourceOffline, "gh did not answer in time"
	case containsAny(lower, "auth login", "not logged", "http 401", "authentication required"):
		return planSourceUnauthenticated, reason
	case containsAny(lower, "http 403", "http 404", "resource not accessible", "could not resolve to a repository"):
		return planSourceDenied, reason
	case containsAny(lower, "error connecting", "dial tcp", "no such host", "network is unreachable",
		"connection refused", "timeout"):
		return planSourceOffline, reason
	default:
		return planSourceUnavailable, reason
	}
}

// containsAny reports whether text contains any of the parts.
func containsAny(text string, parts ...string) bool {
	return slices.ContainsFunc(parts, func(part string) bool { return strings.Contains(text, part) })
}

// pullRequestItems lists one item per change a pull request changes: with
// its plan summary when the head is already present locally, and as not
// fetched otherwise.
//
// @implements req.repositoryplans.f5829d72b378
func (service *planCatalogService) pullRequestItems(repository planRepository, requests []PlanPullRequest) []PlanItem {
	items := make([]PlanItem, 0)
	for _, request := range requests {
		present := commitPresent(repository, request.HeadRevision)
		var summaries map[string]planSummary
		if present {
			summaries, _ = service.summaries.revision(repository, request.HeadRevision)
		}
		for _, id := range request.ChangeIDs {
			pull := request
			item := PlanItem{
				Repository: repository.common, ChangeID: id, Head: request.HeadRevision,
				Revision: request.HeadRevision, Source: planSourcePullRequest, Branch: request.HeadBranch,
				PullRequest: &pull, Inspection: planNotFetched, Note: "not fetched",
			}
			if summary, active := summaries[id]; active {
				item = withSummary(item, id, summary)
				item.Note = ""
			} else if present {
				item.Inspection, item.Note = planInspected, "no active plan at this head"
			}
			items = append(items, item)
		}
	}
	return items
}
