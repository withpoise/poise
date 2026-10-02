package stele

import (
	"fmt"
	"strings"
)

// Attention classes, in the fixed order a review lists them.
const (
	attentionFailure   = "failure"
	attentionStaleness = "staleness"
	attentionMissing   = "missing"
	attentionDecision  = "pending-decision"
	attentionSuggested = "suggestion"
)

var attentionClassOrder = []string{
	attentionFailure, attentionStaleness, attentionMissing, attentionDecision, attentionSuggested,
}

// ReviewAttentionItem is one reason a reviewer should look at part of a
// review, derived only from the snapshot's own state.
type ReviewAttentionItem struct {
	Class  string       `json:"class"`
	Code   string       `json:"code"`
	Reason string       `json:"reason"`
	Target ReviewTarget `json:"target"`
}

// ReviewTarget is the part of a review an attention item points to, with the
// specification file, requirement, and scenario that contain it.
type ReviewTarget struct {
	Kind          string `json:"kind"`
	ID            string `json:"id,omitempty"`
	Path          string `json:"path,omitempty"`
	RequirementID string `json:"requirementId,omitempty"`
	ScenarioID    string `json:"scenarioId,omitempty"`
}

// attentionList collects items per class while a review is walked in
// canonical scope order.
type attentionList map[string][]ReviewAttentionItem

func (list attentionList) add(class, code string, target ReviewTarget, reason string, arguments ...any) {
	list[class] = append(list[class], ReviewAttentionItem{
		Class: class, Code: code, Target: target, Reason: fmt.Sprintf(reason, arguments...),
	})
}

func (list attentionList) ordered() []ReviewAttentionItem {
	items := make([]ReviewAttentionItem, 0)
	for _, class := range attentionClassOrder {
		items = append(items, list[class]...)
	}
	return items
}

// deriveReviewAttention lists what needs a reviewer's attention: failures,
// then staleness, then missing linkage or evidence, then pending decisions,
// then suggestions, each class in canonical scope order.
//
// @implements req.reviewservice.c8e03dfdc63b
func deriveReviewAttention(snapshot ReviewSnapshotV1) []ReviewAttentionItem {
	list := attentionList{}
	addHumanReviewAttention(list, ReviewTarget{Kind: snapshot.Scope.Kind, ID: snapshot.Scope.ID},
		snapshot.HumanReview, true)
	addSourceAttention(list, snapshot)
	if snapshot.Plan != nil {
		addPlanAttention(list, *snapshot.Plan)
		addDesignAttention(list, snapshot, snapshot.Plan.DesignCoverage)
		return list.ordered()
	}
	for _, specification := range snapshot.Implementation.Specifications {
		target := ReviewTarget{Kind: "specification", Path: specification.Path}
		addHumanReviewAttention(list, target, specification.HumanReview, false)
		for _, requirement := range specification.Requirements {
			addRequirementAttention(list, specification.Path, requirement)
		}
	}
	addDesignAttention(list, snapshot, snapshot.Implementation.DesignCoverage)
	return list.ordered()
}

// addDesignAttention adds a design-missing item for every missing-required
// cell, pointing at the cell and the scope's first linked requirement and
// scenario. Optional gaps add nothing.
//
// @implements req.designcoverage.c9cfcfe19184
func addDesignAttention(list attentionList, snapshot ReviewSnapshotV1, coverage []UiDesignCoverage) {
	for _, scope := range coverage {
		target := ReviewTarget{Kind: "ui-design"}
		for _, id := range scope.Behavior {
			switch {
			case strings.HasPrefix(id, "req.") && target.RequirementID == "":
				target.RequirementID = id
			case strings.HasPrefix(id, "scn.") && target.ScenarioID == "":
				target.ScenarioID = id
			}
		}
		if target.RequirementID == "" {
			target.RequirementID = scenarioOwner(snapshot, target.ScenarioID)
		}
		target.Path = requirementPath(snapshot, target.RequirementID)
		for _, gap := range scope.requiredGaps() {
			target.ID = strings.Join([]string{scope.Scope, gap.member, gap.variant}, ".")
			list.add(attentionMissing, "design-missing", target,
				"%s has no %s design for %s, which the %s policy requires", scope.Scope, gap.variant, gap.member,
				gap.source)
		}
	}
}

// requirementPath is the specification file of a requirement of a review.
func requirementPath(snapshot ReviewSnapshotV1, requirementID string) string {
	if snapshot.Plan != nil {
		for _, requirement := range snapshot.Plan.Requirements {
			if requirement.ID == requirementID {
				return requirement.Source.Path
			}
		}
		return ""
	}
	for _, specification := range snapshot.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			if requirement.ID == requirementID {
				return specification.Path
			}
		}
	}
	return ""
}

// addHumanReviewAttention surfaces a stale or change-requesting decision, and
// for the reviewed scope itself a pending review.
func addHumanReviewAttention(list attentionList, target ReviewTarget, state HumanReviewState, reviewed bool) {
	switch {
	case state.Status == "stale":
		list.add(attentionStaleness, "human-review-stale", target,
			"%s's %s decision was made on inputs that have changed since", state.Decision.Reviewer,
			state.Decision.Decision)
	case state.Status == "changes-requested":
		list.add(attentionDecision, "changes-requested", target,
			"%s requested changes that have not been reviewed again", state.Decision.Reviewer)
	case reviewed && state.Status == "not-reviewed":
		list.add(attentionDecision, "human-review-pending", target, "No reviewer has signed off on this review yet")
	}
}

func addRequirementAttention(list attentionList, path string, requirement ReviewRequirement) {
	target := ReviewTarget{Kind: "requirement", ID: requirement.ID, Path: path, RequirementID: requirement.ID}
	if requirement.Linkage != "linked" {
		list.add(attentionMissing, "implementation-missing", target,
			"%s has no resolved implementation anchor", requirement.ID)
	}
	addHumanReviewAttention(list, target, requirement.HumanReview, false)
	addImpactAttention(list, target, requirement.Impact)
	for _, scenario := range requirement.Scenarios {
		scenarioTarget := ReviewTarget{
			Kind: "scenario", ID: scenario.ID, Path: path, RequirementID: requirement.ID, ScenarioID: scenario.ID,
		}
		if len(scenario.Evidence) == 0 {
			list.add(attentionMissing, "evidence-missing", scenarioTarget, "%s has no planned evidence", scenario.ID)
		}
		addHumanReviewAttention(list, scenarioTarget, scenario.HumanReview, false)
		for _, evidence := range scenario.Evidence {
			evidenceTarget := scenarioTarget
			evidenceTarget.Kind, evidenceTarget.ID = "evidence", evidence.ID
			addEvidenceAttention(list, evidenceTarget, evidence)
		}
	}
}

// addImpactAttention asks the reviewer to decide, for each requirement that
// directly relies on a modified requirement, whether it still holds.
//
// @implements req.reviewservice.173dddbaa6c2
func addImpactAttention(list attentionList, target ReviewTarget, impact []IndexSpecLinkEnd) {
	for _, relying := range impact {
		list.add(attentionDecision, "upstream-changed", target,
			"This change modifies %s, and %s %q in %s relies on it; decide whether it still holds",
			target.RequirementID, relying.ID, relying.Title, relying.Capability)
	}
}

func addEvidenceAttention(list attentionList, target ReviewTarget, evidence ReviewEvidence) {
	switch evidence.Approval {
	case "stale":
		list.add(attentionStaleness, "plan-approval-stale", target,
			"The approval of %s no longer matches the entry or its scenario", evidence.ID)
	case "unapproved":
		list.add(attentionSuggested, "evidence-suggested", target,
			"Proposed %s evidence %s awaits explicit plan approval", evidence.Level, evidence.ID)
	}
	switch {
	case evidence.Linkage != "linked":
		list.add(attentionMissing, "test-missing", target, "%s has no resolved test anchor", evidence.ID)
	case evidence.Execution.Status == "failed":
		list.add(attentionFailure, "execution-failed", target, "The last run of %s failed", evidence.ID)
	case evidence.Execution.Status == "not-run":
		list.add(attentionMissing, "execution-not-run", target, "%s has not run", evidence.ID)
	case evidence.Execution.Status != "passed":
		list.add(attentionMissing, "execution-incomplete", target,
			"The last run of %s was %s", evidence.ID, evidence.Execution.Status)
	}
	switch {
	case evidence.SourceComparison.Status == "changed":
		list.add(attentionStaleness, "source-changed-since-run", target,
			"A test source of %s changed since its last run", evidence.ID)
	case evidence.Execution.Freshness == "stale":
		list.add(attentionStaleness, "execution-stale", target, "The last run of %s is %s", evidence.ID,
			staleSummary(evidence.Execution.StaleReason))
	}
}

func addPlanAttention(list attentionList, plan ReviewPlan) {
	for _, artifact := range plan.Artifacts {
		if artifact.Presence == "absent" {
			list.add(attentionMissing, "artifact-missing", ReviewTarget{
				Kind: "artifact", ID: artifact.Kind,
				Path: artifact.Path,
			}, "The change has no %s at %s", artifact.Kind, artifact.Path)
		}
	}
	for _, requirement := range plan.Requirements {
		addImpactAttention(list, ReviewTarget{
			Kind: "requirement", ID: requirement.ID, Path: requirement.Source.Path, RequirementID: requirement.ID,
		}, requirement.Impact)
	}
	for _, scenario := range plan.Scenarios {
		if len(scenario.EvidenceIDs) == 0 {
			list.add(attentionMissing, "evidence-missing", ReviewTarget{
				Kind: "scenario", ID: scenario.ID, Path: scenario.Path,
				RequirementID: scenario.RequirementID, ScenarioID: scenario.ID,
			}, "%s has no proposed evidence", scenario.ID)
		}
	}
	for _, entry := range plan.Entries {
		target := ReviewTarget{
			Kind: "evidence", ID: entry.EvidenceID, Path: entry.Path,
			RequirementID: entry.RequirementID, ScenarioID: entry.ScenarioID,
		}
		switch entry.Approval {
		case "stale":
			list.add(attentionStaleness, "plan-approval-stale", target,
				"The approval of %s no longer matches the entry or its scenario", entry.EvidenceID)
		case "unapproved":
			list.add(attentionSuggested, "evidence-suggested", target,
				"Proposed %s evidence %s awaits explicit plan approval", entry.Level, entry.EvidenceID)
		}
	}
}

// focusReviewAttention keeps the items within a focused selection. A scenario
// focus also keeps the items of its owning requirement itself; items about
// the whole scope or the plan's artifacts stay with the whole review. Design
// items follow the coverage the focus keeps.
func focusReviewAttention(
	items []ReviewAttentionItem,
	full ReviewSnapshotV1,
	selection ReviewSelection,
) []ReviewAttentionItem {
	owner := scenarioOwner(full, selection.ScenarioID)
	designScopes := focusedDesignScopes(full, selection)
	focused := make([]ReviewAttentionItem, 0, len(items))
	for _, item := range items {
		target := item.Target
		var keep bool
		switch {
		case target.Kind == full.Scope.Kind && strings.HasPrefix(item.Code, "source-"):
			keep = true
		case target.Kind == "artifact" || target.Kind == full.Scope.Kind:
			keep = false
		case target.Kind == "ui-design":
			keep = designScopes[strings.Join(strings.SplitN(target.ID, ".", 4)[:3], ".")]
		case selection.ScenarioID != "":
			keep = target.ScenarioID == selection.ScenarioID ||
				target.Kind == "requirement" && target.RequirementID == owner
		case selection.RequirementID != "":
			keep = target.RequirementID == selection.RequirementID
		default:
			keep = target.Path != "" && reviewPathCovers(selection.Path, target.Path)
		}
		if keep {
			focused = append(focused, item)
		}
	}
	return focused
}

// scenarioOwner is the requirement that owns a scenario of a review.
func scenarioOwner(snapshot ReviewSnapshotV1, scenarioID string) string {
	if snapshot.Plan != nil {
		for _, scenario := range snapshot.Plan.Scenarios {
			if scenario.ID == scenarioID {
				return scenario.RequirementID
			}
		}
		return ""
	}
	for _, specification := range snapshot.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			for _, scenario := range requirement.Scenarios {
				if scenario.ID == scenarioID {
					return requirement.ID
				}
			}
		}
	}
	return ""
}

// focusedDesignScopes lists the UI scopes whose coverage a focused review
// keeps.
func focusedDesignScopes(full ReviewSnapshotV1, selection ReviewSelection) map[string]bool {
	focused := focusReview(full, selection)
	var coverage []UiDesignCoverage
	if focused.Plan != nil {
		coverage = focused.Plan.DesignCoverage
	} else {
		coverage = focused.Implementation.DesignCoverage
	}
	scopes := make(map[string]bool, len(coverage))
	for _, scope := range coverage {
		scopes[scope.Scope] = true
	}
	return scopes
}
