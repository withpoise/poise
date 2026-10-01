package stele

import (
	"slices"
	"testing"
)

// drifted gives one entry of a lock changed drift and writes it.
func drifted(t *testing.T, root string, lock SourceLock, locator string) {
	t.Helper()
	for index := range lock.Entries {
		if lock.Entries[index].Locator == locator {
			excerpt := sourceExcerpt("PRD v2")
			lock.Entries[index].Drift = &SourceDrift{
				Status: driftChanged, ObservedAt: "2026-10-03T07:00:00Z",
				Title: "PRD v2", Digest: sourceDigest("PRD v2"), Excerpt: &excerpt,
			}
		}
	}
	if err := writeSourceLock(root, lock); err != nil {
		t.Fatal(err)
	}
}

// attentionCodes lists the class and code of each attention item.
func attentionCodes(items []ReviewAttentionItem) []string {
	codes := make([]string, 0, len(items))
	for _, item := range items {
		codes = append(codes, item.Class+":"+item.Code+":"+item.Target.Kind)
	}
	return codes
}

// @verifies scn.reviewservice.820c891748e3.unit
func TestReviewShowsAChangeWithItsSources(t *testing.T) {
	root := fixtureRoot(t)
	sourceConfigJSON(t, root, map[string]any{
		"notion": map[string]any{"adapter": "recorded"}, "legacy": map[string]any{"adapter": "recorded"},
	}, "")
	writeFixture(t, root, "openspec/changes/split/proposal.md", sourceProposal("- Source: notion prd"))
	writeFixture(t, root, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil,
		[]string{"<!-- source: legacy rent.rb#L1-L4 -->"}))
	drifted(t, root, writeLock(t, root, map[string]string{"notion prd": "PRD"}), "prd")
	snapshot, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan,
		Scope: ReviewScope{Kind: "change", ID: "split"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.ChangeSources) != 1 || snapshot.ChangeSources[0].Drift == nil ||
		snapshot.ChangeSources[0].Drift.Status != driftChanged || snapshot.ChangeSources[0].Title != "Title of prd" {
		t.Fatalf("change sources = %#v", snapshot.ChangeSources)
	}
	scenario := snapshot.Plan.Requirements[0].Scenarios[0]
	if len(scenario.Sources) != 1 || scenario.Sources[0].Locator != "rent.rb#L1-L4" ||
		*scenario.Sources[0].Resolved || len(snapshot.Plan.Scenarios[0].Sources) != 1 {
		t.Fatalf("scenario sources = %#v", scenario.Sources)
	}
	if len(snapshot.SourceEntries) != 1 || snapshot.SourceEntries[0].Excerpt.Text != "PRD" ||
		snapshot.SourceEntries[0].Drift.Excerpt.Text != "PRD v2" {
		t.Fatalf("entries = %#v", snapshot.SourceEntries)
	}
	codes := attentionCodes(snapshot.Attention)
	unresolved := slices.Index(codes, "missing:source-unresolved:scenario")
	drift := slices.Index(codes, "staleness:source-drift:change")
	if unresolved < 0 || drift < 0 || drift > unresolved {
		t.Fatalf("attention = %v", codes)
	}
	focused, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase:     reviewPhasePlan,
		Scope:     ReviewScope{Kind: "change", ID: "split"},
		Selection: ReviewSelection{ScenarioID: "scn.rent.444444444444"},
	})
	if err != nil {
		t.Fatal(err)
	}
	focusedCodes := attentionCodes(focused.Attention)
	if len(focused.ChangeSources) != 1 || len(focused.SourceEntries) != 1 ||
		!slices.Contains(focusedCodes, "missing:source-unresolved:scenario") ||
		!slices.Contains(focusedCodes, "staleness:source-drift:change") {
		t.Fatalf("focused = %#v, %v", focused.SourceEntries, focusedCodes)
	}
	implementation, err := ComposeReviewSnapshot(root, ReviewRequest{Scope: ReviewScope{Kind: "change", ID: "split"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := implementation.Implementation.Specifications[0].Requirements[0].Scenarios[0].Sources; len(got) != 1 {
		t.Fatalf("implementation scenario sources = %#v", got)
	}
	withoutSources := fixtureRoot(t)
	writeFixture(t, withoutSources, "openspec/changes/split/specs/rent/spec.md", sourceSpecV2(nil, nil))
	plain, err := ComposeReviewSnapshot(withoutSources, ReviewRequest{
		Phase: reviewPhasePlan,
		Scope: ReviewScope{Kind: "change", ID: "split"},
	})
	if err != nil || plain.ChangeSources != nil || plain.SourceEntries != nil {
		t.Fatalf("a review without references = %#v, %v", plain.SourceEntries, err)
	}
}

// @verifies scn.reviewservice.b0294f873ba8.unit
func TestReviewOfTheCurrentSpecificationsShowsLineage(t *testing.T) {
	root := lineageProject(t)
	drifted(t, root, readLock(t, root), "ENG-1")
	review, err := ComposeReviewSnapshot(root, ReviewRequest{Scope: ReviewScope{Kind: "specs"}})
	if err != nil {
		t.Fatal(err)
	}
	project := mustProject(t, root, ProjectRequest{})
	requirement, _ := projectItem(t, project, lineageRequirement)
	reviewed := review.Implementation.Specifications[0].Requirements[0]
	if lineageSummary(reviewed.Lineage) != lineageSummary(requirement.Lineage) ||
		reviewed.Lineage[0].Sources[0].Digest != requirement.Lineage[0].Sources[0].Digest {
		t.Fatalf("review lineage = %#v", reviewed.Lineage)
	}
	if len(review.SourceEntries) != 2 || review.SourceEntries[0].Locator != "ENG-1" ||
		review.SourceEntries[0].Excerpt.Text != "Split rent" {
		t.Fatalf("entries = %#v", review.SourceEntries)
	}
	if !slices.Contains(attentionCodes(review.Attention), "staleness:source-drift:requirement") {
		t.Fatalf("attention = %v", attentionCodes(review.Attention))
	}
}
