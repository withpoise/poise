package stele

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Lifecycle stages of an active change, in ladder order.
const (
	stagePlanned      = "planned"
	stageApproved     = "approved"
	stageImplementing = "implementing"
	stageVerified     = "verified"
	stageReviewed     = "reviewed"
)

var projectStages = []string{stagePlanned, stageApproved, stageImplementing, stageVerified, stageReviewed}

// verdictNone is the verdict of a change without delta specifications, which
// has nothing to verify.
const verdictNone = "none"

// ProjectPlanApproval counts a change's planned evidence entries by approval.
type ProjectPlanApproval struct {
	Status   string `json:"status"`
	Approved int    `json:"approved"`
	Stale    int    `json:"stale"`
	Total    int    `json:"total"`
}

// ProjectTasks counts the checked and all tasks of a change.
type ProjectTasks struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// ProjectStageBasis is every fact a change's lifecycle stage rests on.
type ProjectStageBasis struct {
	PlanApproval ProjectPlanApproval `json:"planApproval"`
	Tasks        ProjectTasks        `json:"tasks"`
	Anchored     bool                `json:"anchored"`
	Verdicts     ReportVerdicts      `json:"verdicts"`
	HumanReview  string              `json:"humanReview"`
}

// ProjectChangeCounts counts a change's requirements and scenarios.
type ProjectChangeCounts struct {
	Requirements int `json:"requirements"`
	Scenarios    int `json:"scenarios"`
}

// ProjectChangeError is why a change could not be composed.
type ProjectChangeError struct {
	Reason string `json:"reason"`
}

// ProjectChange is one active change with its lifecycle stage, the facts the
// stage rests on, and what holds it below the top of the ladder.
type ProjectChange struct {
	ID             string              `json:"id"`
	Stage          string              `json:"stage"`
	Basis          *ProjectStageBasis  `json:"basis,omitempty"`
	BlockedBy      []string            `json:"blockedBy"`
	Counts         ProjectChangeCounts `json:"counts"`
	AttentionTotal int                 `json:"attentionTotal"`
	Capabilities   []string            `json:"capabilities"`
	Error          *ProjectChangeError `json:"error,omitempty"`
	// DependsOn and DependedOnBy are the active changes this change depends
	// on and that depend on it; absent when empty.
	DependsOn    []ChangeDependency `json:"dependsOn,omitempty"`
	DependedOnBy []ChangeDependency `json:"dependedOnBy,omitempty"`
}

// change composes one active change. A change Stele cannot compose stays
// listed with its reason; only a failure that affects every scope fails the
// snapshot.
func (composition *projectComposition) change(id string) (ProjectChange, []ProjectAttentionItem, []ProjectUiScope,
	error,
) {
	scope := ReviewScope{Kind: "change", ID: id}
	change := ProjectChange{ID: id, BlockedBy: []string{}, Capabilities: composition.changeCapabilities(id)}
	basis := &ProjectStageBasis{
		Tasks:        composition.changeTasks(id),
		PlanApproval: ProjectPlanApproval{Status: "approved"},
		Verdicts:     ReportVerdicts{Linkage: verdictNone, Execution: verdictNone, Overall: verdictNone},
		HumanReview:  "not-reviewed",
	}
	var uiScopes []ProjectUiScope
	var driftAttention []ProjectAttentionItem
	if len(change.Capabilities) > 0 {
		if problem := composition.planProblem(id); problem != "" {
			return unreadableChange(change, problem), unreadableAttention(scope, problem), nil, nil
		}
		review, context, err := composition.scopeReview(scope)
		if err != nil {
			return unreadableChange(change, err.Error()), unreadableAttention(scope, err.Error()), nil, nil
		}
		report, fatal, err := composition.report(context.scope)
		if fatal {
			return ProjectChange{}, nil, nil, err
		}
		if err != nil {
			return unreadableChange(change, err.Error()), unreadableAttention(scope, err.Error()), nil, nil
		}
		change.Counts, change.AttentionTotal = reviewCounts(review), review.AttentionTotal
		driftAttention = sourceDriftAttention(scope, review.Attention)
		basis.PlanApproval, basis.Anchored = planApprovalOf(review), anchoredReview(review)
		basis.Verdicts = ReportVerdicts{
			Linkage: report.Verdicts.Linkage, Execution: report.Verdicts.Execution, Overall: report.Verdicts.Overall,
		}
		basis.HumanReview = review.HumanReview.Status
		uiScopes = projectUiScopes(scope, context.index.UiScopes, report)
	}
	change.Basis = basis
	change.Stage, change.BlockedBy = deriveProjectStage(*basis)
	return change, append(changeAttention(scope, *basis), driftAttention...), uiScopes, nil
}

// planProblem is why a change's linkage plan cannot be read, or "" when it
// can be read or does not exist.
func (composition *projectComposition) planProblem(id string) string {
	scope := composition.base
	scope.currentSpecs, scope.changeID = false, id
	for _, path := range scope.spec().PlanPaths(composition.root, scope) {
		if !composition.files.isFile(path) {
			continue
		}
		if _, err := readLinkagePlanFrom(composition.files, path); err != nil {
			return fmt.Sprintf("linkage plan %s cannot be read: %v", repositoryPath(composition.root, path), err)
		}
	}
	return ""
}

// changeTasks counts the checked and unchecked task checkboxes of a change's
// tasks, the lines OpenSpec's apply phase tracks.
func (composition *projectComposition) changeTasks(id string) ProjectTasks {
	path := filepath.Join(composition.root, "openspec", "changes", id, "tasks.md")
	content, _ := composition.files.readFile(path)
	var tasks ProjectTasks
	for line := range strings.SplitSeq(string(content), "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "- [x]"), strings.HasPrefix(trimmed, "- [X]"):
			tasks.Done++
			tasks.Total++
		case strings.HasPrefix(trimmed, "- [ ]"):
			tasks.Total++
		}
	}
	return tasks
}

func unreadableChange(change ProjectChange, reason string) ProjectChange {
	change.Stage, change.BlockedBy = stagePlanned, []string{"unreadable"}
	change.Error = &ProjectChangeError{Reason: reason}
	return change
}

func reviewCounts(review ReviewSnapshotV1) ProjectChangeCounts {
	var counts ProjectChangeCounts
	for _, specification := range review.Implementation.Specifications {
		counts.Requirements += len(specification.Requirements)
		for _, requirement := range specification.Requirements {
			counts.Scenarios += len(requirement.Scenarios)
		}
	}
	return counts
}

// planApprovalOf counts the planned evidence entries of a change review by
// their approval; evidence without a version 2 plan entry is not counted.
func planApprovalOf(review ReviewSnapshotV1) ProjectPlanApproval {
	var approval ProjectPlanApproval
	for _, evidence := range reviewEvidenceOf(review) {
		switch evidence.Approval {
		case "approved":
			approval.Approved++
		case "stale":
			approval.Stale++
		case "unapproved":
		default:
			continue
		}
		approval.Total++
	}
	switch {
	case approval.Approved == approval.Total:
		approval.Status = "approved"
	case approval.Stale > 0:
		approval.Status = "stale"
	default:
		approval.Status = "unapproved"
	}
	return approval
}

// anchoredReview reports whether any requirement or evidence of a change
// review has a resolved anchor.
func anchoredReview(review ReviewSnapshotV1) bool {
	for _, specification := range review.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			if resolvedSource(requirement.Implementations) {
				return true
			}
			for _, scenario := range requirement.Scenarios {
				for _, evidence := range scenario.Evidence {
					if resolvedSource(evidence.Tests) {
						return true
					}
				}
			}
		}
	}
	return false
}

func resolvedSource(sources []ReviewSource) bool {
	for _, source := range sources {
		if source.Selector != nil {
			return true
		}
	}
	return false
}

// deriveProjectStage places a change on the lifecycle ladder: the highest
// stage whose conditions and those of every lower stage hold. It also names
// every unmet condition of the stages above, in ladder order.
//
// @implements req.projectsnapshot.fce252b417ee
func deriveProjectStage(basis ProjectStageBasis) (string, []string) {
	unmet := [][]string{
		{},
		planApprovalBlockers(basis.PlanApproval),
		{},
		verificationBlockers(basis),
		humanReviewBlockers(basis.HumanReview),
	}
	if basis.Tasks.Done == 0 && !basis.Anchored {
		unmet[2] = []string{"not-started"}
	}
	stage := 0
	for stage+1 < len(projectStages) && len(unmet[stage+1]) == 0 {
		stage++
	}
	blockers := make([]string, 0)
	for _, codes := range unmet[stage+1:] {
		blockers = append(blockers, codes...)
	}
	return projectStages[stage], blockers
}

func planApprovalBlockers(approval ProjectPlanApproval) []string {
	blockers := make([]string, 0, 2)
	if approval.Total-approval.Approved-approval.Stale > 0 {
		blockers = append(blockers, "plan-unapproved")
	}
	if approval.Stale > 0 {
		blockers = append(blockers, "plan-approval-stale")
	}
	return blockers
}

func verificationBlockers(basis ProjectStageBasis) []string {
	blockers := make([]string, 0, 3)
	switch {
	case basis.Tasks.Total == 0:
		blockers = append(blockers, "tasks-missing")
	case basis.Tasks.Done < basis.Tasks.Total:
		blockers = append(blockers, "tasks-incomplete")
	}
	verdicts := basis.Verdicts
	if verdicts.Overall == "pass" || verdicts.Overall == verdictNone {
		return blockers
	}
	if verdicts.Linkage == "fail" {
		blockers = append(blockers, "linkage-failing")
	}
	switch verdicts.Execution {
	case "failed":
		blockers = append(blockers, "evidence-failing")
	case "stale":
		blockers = append(blockers, "evidence-stale")
	case "not-run":
		blockers = append(blockers, "evidence-not-run")
	}
	return blockers
}

func humanReviewBlockers(status string) []string {
	switch status {
	case "approved":
		return []string{}
	case "stale":
		return []string{"human-review-stale"}
	case "changes-requested":
		return []string{"changes-requested"}
	default:
		return []string{"human-review-pending"}
	}
}
