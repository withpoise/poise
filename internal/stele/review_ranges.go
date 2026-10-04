package stele

import "slices"

// ReviewSourceRange is where a requirement or scenario block is written: its
// specification file, its heading line, and its last non-blank line before
// the next heading.
type ReviewSourceRange struct {
	Path      string `json:"path"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
}

// sourceRangeOf is the range of a block that starts at a source.
//
// @implements req.githubintegration.05472d1266f7
func sourceRangeOf(source Source, endLine int) *ReviewSourceRange {
	return &ReviewSourceRange{Path: source.Path, StartLine: source.Line, EndLine: max(endLine, source.Line)}
}

// withoutSourceRanges returns copies of a review's plan and implementation
// without source ranges, which only locate text the digest already covers,
// so adding them leaves every digest unchanged.
//
// @implements req.githubintegration.05472d1266f7
func withoutSourceRanges(plan *ReviewPlan, implementation *ReviewImplementation) (*ReviewPlan, *ReviewImplementation) {
	if plan != nil {
		copied := *plan
		copied.Scenarios = withoutPlanScenarioRanges(plan.Scenarios)
		copied.Requirements = slices.Clone(plan.Requirements)
		for index := range copied.Requirements {
			copied.Requirements[index].SourceRange = nil
			copied.Requirements[index].Scenarios = withoutPlanScenarioRanges(copied.Requirements[index].Scenarios)
		}
		plan = &copied
	}
	if implementation != nil {
		copied := *implementation
		copied.Specifications = slices.Clone(implementation.Specifications)
		for specification := range copied.Specifications {
			requirements := slices.Clone(copied.Specifications[specification].Requirements)
			for index := range requirements {
				requirements[index].SourceRange = nil
				requirements[index].Scenarios = slices.Clone(requirements[index].Scenarios)
				for scenario := range requirements[index].Scenarios {
					requirements[index].Scenarios[scenario].SourceRange = nil
				}
			}
			copied.Specifications[specification].Requirements = requirements
		}
		implementation = &copied
	}
	return plan, implementation
}

func withoutPlanScenarioRanges(scenarios []ReviewPlanScenario) []ReviewPlanScenario {
	copied := slices.Clone(scenarios)
	for index := range copied {
		copied[index].SourceRange = nil
	}
	return copied
}
