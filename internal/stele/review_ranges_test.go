package stele

import (
	"strings"
	"testing"
)

// @verifies scn.githubintegration.21f5f02fb113.unit
func TestReviewSnapshotsLocateRequirementsAndScenarios(t *testing.T) {
	root := threeEntryPlan(t)
	spec := "openspec/changes/example/specs/demo/spec.md"
	lines := strings.Split(readTestFile(t, root, spec), "\n")
	plan := wholeReview(t, root, reviewPhasePlan)
	requirement := plan.Plan.Requirements[0]
	last := requirement.Scenarios[len(requirement.Scenarios)-1]
	if requirement.SourceRange == nil || requirement.SourceRange.Path != spec ||
		!strings.HasPrefix(lines[requirement.SourceRange.StartLine-1], "### Requirement:") ||
		requirement.SourceRange.EndLine != last.SourceRange.EndLine {
		t.Fatalf("requirement range = %#v", requirement.SourceRange)
	}
	for _, scenario := range requirement.Scenarios {
		block := lines[scenario.SourceRange.StartLine-1 : scenario.SourceRange.EndLine]
		if !strings.HasPrefix(block[0], "#### Scenario:") || !strings.Contains(strings.Join(block, "\n"), "**THEN**") ||
			strings.TrimSpace(block[len(block)-1]) == "" {
			t.Fatalf("scenario %s block = %q", scenario.ID, block)
		}
	}
	stripped := plan
	stripped.Plan, _ = withoutSourceRanges(plan.Plan, nil)
	if reviewSnapshotDigest(stripped) != plan.Digest || reviewSnapshotDigest(plan) != plan.Digest {
		t.Fatal("source ranges change the digest")
	}
	implementation := wholeReview(t, root, reviewPhaseImplementation)
	scenario := implementation.Implementation.Specifications[0].Requirements[0].Scenarios[0]
	if scenario.SourceRange == nil || scenario.SourceRange.StartLine != scenario.Source.Line {
		t.Fatalf("implementation scenario range = %#v", scenario.SourceRange)
	}
}
