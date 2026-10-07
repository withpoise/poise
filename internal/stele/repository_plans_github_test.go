package stele

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// @verifies scn.repositoryplans.e04e0679b049.unit
func TestOpenPullRequestsAreListedWithTheirRevisions(t *testing.T) {
	fixture := newPlanFixture(t)
	fixture.addRemote()
	same, fork := strings.Repeat("a", 40), strings.Repeat("b", 40)
	calls := standInGitHub(t, pullsJSON(t, pullJSON(12, "fork-feature", fork, true, "theta"),
		pullJSON(11, "same-feature", same, false, "eta")), "")

	catalog := fixture.list(newPlanCatalogService())
	if catalog.Sources.PullRequests != (PlanSourceState{State: planSourceAvailable, Remote: "example/plans"}) {
		t.Fatalf("pull request source = %#v", catalog.Sources.PullRequests)
	}
	for _, expected := range []PlanPullRequest{
		{
			Number: 11, Title: "Plan eta", URL: "https://github.com/example/plans/pull/11", BaseBranch: "main",
			HeadBranch: "same-feature", HeadRevision: same, ChangeIDs: []string{"eta"},
		},
		{
			Number: 12, Title: "Plan theta", URL: "https://github.com/example/plans/pull/12", Draft: true,
			BaseBranch: "main", HeadBranch: "fork-feature", HeadRevision: fork, Fork: true,
			ChangeIDs: []string{"theta"},
		},
	} {
		item := planItem(t, catalog, planSourcePullRequest, expected.HeadBranch, expected.ChangeIDs[0])
		pull := item.PullRequest
		if pull == nil || pull.Number != expected.Number || pull.Title != expected.Title || pull.URL != expected.URL ||
			pull.Draft != expected.Draft || pull.BaseBranch != "main" || pull.HeadBranch != expected.HeadBranch ||
			pull.HeadRevision != expected.HeadRevision || pull.Fork != expected.Fork ||
			strings.Join(pull.ChangeIDs, ",") != expected.ChangeIDs[0] || item.Head != expected.HeadRevision ||
			item.Inspection != planNotFetched || item.Note != "not fetched" || item.Stage != "" {
			t.Fatalf("pull request item = %#v %#v", item, pull)
		}
		if line := planItemLine(item); !strings.Contains(line, "not fetched") {
			t.Fatalf("line = %q", line)
		}
	}
	logged, err := os.ReadFile(calls)
	if err != nil || strings.TrimSpace(string(logged)) != "pr list --repo example/plans --state open --limit 100 "+
		"--json "+githubPullRequestFields {
		t.Fatalf("gh calls = %q %v", logged, err)
	}
}

// @verifies scn.repositoryplans.56b808b0e140.unit
func TestEveryPullRequestSourceFailureIsReportedHonestly(t *testing.T) {
	cases := []struct {
		name, failure, state string
		prepare              func(*testing.T, *planFixture)
	}{
		{name: "gh is not installed", state: planSourceUnavailable, prepare: func(t *testing.T, _ *planFixture) {
			original := lookGitHubCLI
			t.Cleanup(func() { lookGitHubCLI = original })
			lookGitHubCLI = func(string) (string, error) { return "", exec.ErrNotFound }
		}},
		{
			name: "the remote is not GitHub", state: planSourceUnavailable,
			prepare: func(_ *testing.T, fixture *planFixture) {
				fixture.git(fixture.root, "remote", "set-url", "origin", fixture.base+"/remote.git")
			},
		},
		{
			name: "gh is not authenticated", state: planSourceUnauthenticated,
			failure: "To get started with GitHub CLI, please run:  gh auth login",
		},
		{name: "the request is denied", state: planSourceDenied, failure: "HTTP 403: Resource not accessible"},
		{
			name: "the network is unreachable", state: planSourceOffline,
			failure: "error connecting to api.github.com",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			fixture := newPlanFixture(t)
			fixture.addRemote()
			standInGitHub(t, "[]", test.failure)
			if test.prepare != nil {
				test.prepare(t, fixture)
			}
			catalog := fixture.list(newPlanCatalogService())
			pulls := catalog.Sources.PullRequests
			if pulls.State != test.state || pulls.Reason == "" {
				t.Fatalf("pull request source = %#v", pulls)
			}
			planItem(t, catalog, planSourceCheckout, "main", "alpha")
			for _, item := range catalog.Items {
				if item.Source == planSourcePullRequest {
					t.Fatalf("a failed source listed %#v", item)
				}
			}
		})
	}
}
