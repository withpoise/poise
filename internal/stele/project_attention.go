package stele

import (
	"fmt"
	"slices"
)

// projectAttentionLimit is the most attention items a project snapshot lists;
// its attention total always counts every item.
const projectAttentionLimit = 100

// changeAttention lists one item per condition of an active change that
// needs attention; the per-evidence detail stays in the change's review.
func changeAttention(scope ReviewScope, basis ProjectStageBasis) []ProjectAttentionItem {
	target := ReviewTarget{Kind: "change", ID: scope.ID}
	items := make([]ProjectAttentionItem, 0)
	add := func(class, code, reason string, arguments ...any) {
		items = append(items, ProjectAttentionItem{
			Scope: scope, Class: class, Code: code, Reason: fmt.Sprintf(reason, arguments...), Target: target,
		})
	}
	switch basis.Verdicts.Execution {
	case "failed":
		add(attentionFailure, "evidence-failed", "Evidence of change %s failed its last run", scope.ID)
	case "stale":
		add(attentionStaleness, "evidence-stale", "Evidence of change %s ran on inputs that have changed since",
			scope.ID)
	}
	approval := basis.PlanApproval
	if approval.Stale > 0 {
		add(attentionStaleness, "plan-approval-stale",
			"%d verification-plan approvals of change %s no longer match the plan", approval.Stale, scope.ID)
	}
	if unapproved := approval.Total - approval.Approved - approval.Stale; unapproved > 0 {
		add(attentionDecision, "plan-unapproved", "%d of %d verification-plan entries of change %s await approval",
			unapproved, approval.Total, scope.ID)
	}
	switch basis.HumanReview {
	case "stale":
		add(attentionStaleness, "human-review-stale",
			"The human review of change %s was made on inputs that have changed since", scope.ID)
	case "changes-requested":
		add(attentionDecision, "changes-requested", "A reviewer requested changes to change %s", scope.ID)
	}
	return items
}

// unreadableAttention is the single item of a change Stele cannot compose.
func unreadableAttention(scope ReviewScope, reason string) []ProjectAttentionItem {
	return []ProjectAttentionItem{{
		Scope: scope, Class: attentionFailure, Code: "change-unreadable",
		Reason: fmt.Sprintf("Change %s cannot be composed: %s", scope.ID, reason),
		Target: ReviewTarget{Kind: "change", ID: scope.ID},
	}}
}

// orderProjectAttention orders items collected in scope order, the current
// specifications first and then each change, by class, keeping scope and
// canonical order within a class, and keeps the first projectAttentionLimit.
//
// @implements req.projectsnapshot.ad5d43cbe4a1
func orderProjectAttention(items []ProjectAttentionItem) ([]ProjectAttentionItem, int) {
	ordered := slices.Clone(items)
	slices.SortStableFunc(ordered, func(left, right ProjectAttentionItem) int {
		return slices.Index(attentionClassOrder, left.Class) - slices.Index(attentionClassOrder, right.Class)
	})
	total := len(ordered)
	if total > projectAttentionLimit {
		ordered = ordered[:projectAttentionLimit]
	}
	if ordered == nil {
		ordered = []ProjectAttentionItem{}
	}
	return ordered, total
}
