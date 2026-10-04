package stele

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// ReviewPolicy is the approval policy's assessment of a change's plan, carried
// by a plan review when the project sets a policy. It is not part of the
// snapshot digest, so setting or changing a policy invalidates no approval.
type ReviewPolicy struct {
	Version int             `json:"version"`
	Digest  string          `json:"digest"`
	Rating  EffectiveRating `json:"rating"`
	Facts   PolicyFacts     `json:"facts"`
	// Allowed lists the provenances that may approve the plan now.
	Allowed []string `json:"allowed"`
}

// ReviewPlanApprover says that some entries of the plan were approved by an
// agent or by the policy, and under which policy version, so an implementation
// reviewer knows that no person read the plan.
type ReviewPlanApprover struct {
	Via           string `json:"via"`
	PolicyVersion int    `json:"policyVersion"`
	Entries       int    `json:"entries"`
}

// attachPolicyReview adds, for a change of a project that sets an approval
// policy, the policy's assessment to its plan review and the plan's agent and
// policy approvers to its implementation review. Both stay out of the digest.
//
// @implements req.approvalpolicy.3b7dfa683de5
func attachPolicyReview(full *ReviewSnapshotV1, context reviewContext) {
	if context.scope.currentSpecs {
		return
	}
	config := projectPolicy(context.files, context.root)
	if config == nil {
		return
	}
	plan, _ := loadScopePlan(context.root, context.scope)
	if full.Plan != nil {
		state := loadPolicyState(context.root, context.scope, plan.Evidence, config)
		allowed := make([]string, 0, len(policyProvenances))
		for _, provenance := range policyProvenances {
			if state.evaluate(provenance).Allowed {
				allowed = append(allowed, provenance)
			}
		}
		full.Policy = &ReviewPolicy{
			Version: config.Version, Digest: config.Digest, Rating: state.rating, Facts: state.facts, Allowed: allowed,
		}
		return
	}
	full.PlanApprovedBy = planApprovers(context, plan, config)
}

// planApprovers counts the current approvals of the plan's entries that an
// agent or the policy recorded, by provenance and policy version.
func planApprovers(context reviewContext, plan LinkagePlan, config *policyConfig) []ReviewPlanApprover {
	log, _ := readApprovalLog(context.files, approvalLogPath(context.scope.spec().PlanPaths(context.root,
		context.scope)[0]))
	index := map[ReviewPlanApprover]int{}
	approvers := []ReviewPlanApprover{}
	for _, id := range slices.Sorted(maps.Keys(plan.Evidence)) {
		for _, entry := range plan.Evidence[id] {
			if entry.Approval == nil || !isPolicyVia(entry.Approval.Via) || entry.policyNotMet != "" {
				continue
			}
			version := config.Version
			if decision, found := findDecision(log, entry.Approval.Decision); found && decision.Policy != nil {
				version = decision.Policy.Version
			}
			key := ReviewPlanApprover{Via: entry.Approval.Via, PolicyVersion: version}
			position, seen := index[key]
			if !seen {
				position = len(approvers)
				index[key] = position
				approvers = append(approvers, key)
			}
			approvers[position].Entries++
		}
	}
	slices.SortFunc(approvers, func(left, right ReviewPlanApprover) int {
		return cmp.Or(strings.Compare(left.Via, right.Via), left.PolicyVersion-right.PolicyVersion)
	})
	return approvers
}
