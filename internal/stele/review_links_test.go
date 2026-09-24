package stele

import (
	"errors"
	"slices"
	"testing"
)

// @verifies scn.reviewservice.e983c5d83728.unit
func TestReviewLinksRequirementsToExactDesignAndTaskOccurrences(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, "openspec/changes/example/design.md", "# Design\n\n"+
		"Implement req.demo.aaaaaaaaaaaa here.\n"+
		"Do not match req.demo.aaaaaaaaaaaa-extra.\n"+
		"Repeat req.demo.aaaaaaaaaaaa here.\n")
	writeFixture(t, root, "openspec/changes/example/tasks.md", "- [ ] Cover `req.demo.aaaaaaaaaaaa`\n")

	implementation := mustChangeReview(t, root, ReviewSelection{})
	got := implementation.Implementation.Specifications[0].Requirements[0].Links
	want := []ReviewArtifactLink{
		{Kind: "design", Path: "openspec/changes/example/design.md", Line: 3},
		{Kind: "design", Path: "openspec/changes/example/design.md", Line: 5},
		{Kind: "tasks", Path: "openspec/changes/example/tasks.md", Line: 1},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("implementation links = %#v", got)
	}
	plan := planReview(t, root, ReviewSelection{})
	if !slices.Equal(plan.Plan.Requirements[0].Links, want) {
		t.Fatalf("plan links = %#v", plan.Plan.Requirements[0].Links)
	}
}

func TestReviewRequirementLinksIgnoreUnavailableArtifacts(t *testing.T) {
	root := planReviewFixture(t)
	context, err := loadReviewContext(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
	})
	if err != nil {
		t.Fatal(err)
	}
	context.files = failingFiles{repoFiles: diskFiles{}, suffix: "design.md", after: 0, reads: new(int)}
	if links := reviewRequirementLinks(context); len(links) != 0 {
		t.Fatalf("links from unreadable artifact = %#v", links)
	}
	original := relativePath
	t.Cleanup(func() { relativePath = original })
	relativePath = func(string, string) (string, error) { return "", errors.New("relative failed") }
	context.files = diskFiles{}
	if links := reviewRequirementLinks(context); len(links) != 0 {
		t.Fatalf("links from unrelatable artifact = %#v", links)
	}
}
