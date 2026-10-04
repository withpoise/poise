package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// errHumanApprovalRequired refuses an approval path that the human-only policy
// closes. It addresses the human and names no command for an agent.
var errHumanApprovalRequired = errors.New(
	"this project requires a human to approve (\"approval\": {\"agents\": false} in stele.config.json): " +
		"a human approves in an interactive terminal with `stele approve` or `stele ui approve`, " +
		"or in the browser review with `stele open`",
)

// approvalPolicy is the approval object of stele.config.json.
type approvalPolicy struct {
	Agents *bool `json:"agents"`
}

// humanOnly reports whether the project refuses approvals that agents record.
func (policy approvalPolicy) humanOnly() bool {
	return policy.Agents != nil && !*policy.Agents
}

// parseApprovalPolicy reads the approval object: only a boolean agents field.
//
// @implements req.planapproval.acc9b136f091
func parseApprovalPolicy(raw json.RawMessage) (approvalPolicy, error) {
	var policy approvalPolicy
	if len(raw) == 0 {
		return policy, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&policy); err != nil {
		return approvalPolicy{}, fmt.Errorf("invalid approval in stele.config.json: %w", err)
	}
	if policy.Agents == nil {
		return approvalPolicy{}, errors.New("invalid approval in stele.config.json: agents must be true or false")
	}
	return policy, nil
}

// projectApprovalPolicy reads the policy through the repository files. A
// missing or unreadable configuration is the default policy; commands reject
// an invalid one when they read the configuration.
func projectApprovalPolicy(files repoFiles, root string) approvalPolicy {
	config, err := readConfigFrom(files, root)
	if err != nil {
		return approvalPolicy{}
	}
	policy, _ := parseApprovalPolicy(config.Approval)
	return policy
}

// humanOnlyRefusal says why only a human in an interactive terminal may
// decide in a command, or returns nil: the project's human-only policy.
//
// @implements req.planapproval.acc9b136f091
func humanOnlyRefusal(parsed options) error {
	if parsed.approvalPolicy.humanOnly() {
		return errHumanApprovalRequired
	}
	return nil
}

// refuseAgentApprovals marks the approvals of a change's plan that the
// human-only policy does not accept: those recorded with `via:
// agent-confirmed` or `via: policy`.
//
// @implements req.planapproval.acc9b136f091
func refuseAgentApprovals(evidence map[string][]EvidenceEntry) {
	for _, entries := range evidence {
		for index := range entries {
			if entries[index].Approval != nil && isPolicyVia(entries[index].Approval.Via) {
				entries[index].approvalRefused = true
			}
		}
	}
}

// PolicyCondition is one condition the policy checked, with its limit and the
// actual value.
type PolicyCondition struct {
	Condition string `json:"condition"`
	Limit     string `json:"limit"`
	Actual    string `json:"actual"`
	Met       bool   `json:"met"`
}

// PolicyRuleReport is the conditions of one explicit rule.
type PolicyRuleReport struct {
	Rule       string            `json:"rule"`
	Met        bool              `json:"met"`
	Conditions []PolicyCondition `json:"conditions"`
}

// PolicyEvaluation answers whether a provenance may approve a plan, and why,
// without any side effect.
type PolicyEvaluation struct {
	Provenance string `json:"provenance"`
	Allowed    bool   `json:"allowed"`
	// Rule is the first rule met in file order, empty without rules.
	Rule       string             `json:"rule,omitempty"`
	Conditions []PolicyCondition  `json:"conditions"`
	Rules      []PolicyRuleReport `json:"rules"`
}

// refusal says why the evaluation did not allow the provenance: the first
// condition that failed, with its limit and actual value.
func (evaluation PolicyEvaluation) refusal() string {
	for _, condition := range evaluation.Conditions {
		if !condition.Met {
			return condition.text()
		}
	}
	for _, report := range evaluation.Rules {
		for _, condition := range report.Conditions {
			if !condition.Met {
				return "rule " + report.Rule + ": " + condition.text()
			}
		}
	}
	return ""
}

// text is a condition as a message: what it is, its limit, and the actual.
func (condition PolicyCondition) text() string {
	return fmt.Sprintf("%s (limit %s, actual %s)", condition.Condition, condition.Limit, condition.Actual)
}

// evaluatePolicy answers, for a rating, the facts, and a provenance, whether
// that provenance may approve the plan. A person's `ui` and `cli` are always
// allowed. `agent-confirmed` and `policy` need, all at once: `approval.agents`
// not false, no capability of `never`, the provenance in the ratings list of
// the effective rating, and, when rules exist, one rule met. The first rule
// met in file order is the one recorded.
//
// @implements req.approvalpolicy.755815349869
// @implements req.approvalpolicy.e1a9ef39aa0f
func evaluatePolicy(
	config *policyConfig,
	humanOnly bool,
	rating EffectiveRating,
	facts PolicyFacts,
	provenance string,
) PolicyEvaluation {
	evaluation := PolicyEvaluation{
		Provenance: provenance, Conditions: []PolicyCondition{}, Rules: []PolicyRuleReport{},
	}
	if provenance == viaUI || provenance == viaCLI {
		evaluation.Allowed = true
		return evaluation
	}
	listed := config.ratingProvenances(rating.Rating)
	touched := touchedCapabilities(facts.Capabilities, config.Never)
	evaluation.Conditions = []PolicyCondition{
		{
			Condition: "approval.agents", Limit: "not false", Actual: choose(humanOnly, "false", "true"),
			Met: !humanOnly,
		},
		{
			Condition: "never capabilities", Limit: choose(len(config.Never) == 0, "none",
				strings.Join(config.Never, ", ")),
			Actual: choose(len(touched) == 0, "none touched", strings.Join(touched, ", ")), Met: len(touched) == 0,
		},
		{
			Condition: "rating " + rating.Rating, Limit: provenance + " listed in ratings." + rating.Rating,
			Actual: "ratings." + rating.Rating + " lists " + strings.Join(listed, ", "),
			Met:    slices.Contains(listed, provenance),
		},
	}
	allowed := true
	for _, condition := range evaluation.Conditions {
		allowed = allowed && condition.Met
	}
	for _, rule := range config.Rules {
		report := evaluateRule(rule, facts)
		evaluation.Rules = append(evaluation.Rules, report)
		if report.Met && evaluation.Rule == "" {
			evaluation.Rule = rule.ID
		}
	}
	evaluation.Allowed = allowed && (len(config.Rules) == 0 || evaluation.Rule != "")
	return evaluation
}

// touchedCapabilities lists the capabilities of a change that a never entry
// names or contains.
func touchedCapabilities(capabilities, never []string) []string {
	touched := []string{}
	for _, capability := range capabilities {
		if slices.ContainsFunc(never, func(name string) bool { return capabilityAtOrBelow(capability, name) }) {
			touched = append(touched, capability)
		}
	}
	return touched
}

// evaluateRule checks every condition a rule states over the facts.
func evaluateRule(rule policyRule, facts PolicyFacts) PolicyRuleReport {
	report := PolicyRuleReport{Rule: rule.ID, Conditions: []PolicyCondition{}}
	add := func(condition, limit, actual string, met bool) {
		report.Conditions = append(report.Conditions, PolicyCondition{
			Condition: condition, Limit: limit, Actual: actual, Met: met,
		})
	}
	add("scenarios", fmt.Sprintf("at most %d", rule.MaxScenarios), strconv.Itoa(facts.Scenarios),
		facts.Scenarios <= rule.MaxScenarios)
	if rule.MaxRequirements != nil {
		add("requirements", fmt.Sprintf("at most %d", *rule.MaxRequirements), strconv.Itoa(facts.requirementsTouched()),
			facts.requirementsTouched() <= *rule.MaxRequirements)
	}
	kinds, accepted := []string{}, true
	for _, kind := range specChangeKinds {
		if count := facts.requirementChangeCounts()[kind]; count > 0 {
			kinds = append(kinds, fmt.Sprintf("%s %d", kind, count))
			accepted = accepted && slices.Contains(rule.RequirementChanges, kind)
		}
	}
	add("requirement changes", "only "+strings.Join(rule.RequirementChanges, ", "),
		choose(len(kinds) == 0, "none", strings.Join(kinds, ", ")), accepted)
	if rule.Levels != nil {
		add("levels", "only "+strings.Join(rule.Levels, ", "), strings.Join(facts.Levels, ", "),
			subsetOf(facts.Levels, rule.Levels))
	}
	if rule.Targets != nil {
		add("targets", "only "+strings.Join(rule.Targets, ", "), strings.Join(facts.Targets, ", "),
			subsetOf(facts.Targets, rule.Targets))
	}
	add("UI scopes", rule.UI, strconv.Itoa(facts.UIScopes), rule.UI == uiAllow || facts.UIScopes == 0)
	if len(rule.Allow) > 0 {
		outside := slices.DeleteFunc(slices.Clone(facts.Capabilities), func(capability string) bool {
			return slices.ContainsFunc(rule.Allow,
				func(name string) bool { return capabilityAtOrBelow(capability, name) })
		})
		add("capabilities allowed", strings.Join(rule.Allow, ", "), strings.Join(facts.Capabilities, ", "),
			len(outside) == 0)
	}
	if len(rule.Deny) > 0 {
		denied := touchedCapabilities(facts.Capabilities, rule.Deny)
		add("capabilities denied", strings.Join(rule.Deny, ", "), strings.Join(facts.Capabilities, ", "),
			len(denied) == 0)
	}
	report.Met = !slices.ContainsFunc(report.Conditions, func(condition PolicyCondition) bool { return !condition.Met })
	return report
}

// subsetOf reports whether every value is in the allowed list.
func subsetOf(values, allowed []string) bool {
	return !slices.ContainsFunc(values, func(value string) bool { return !slices.Contains(allowed, value) })
}

// RatingSource is where a rating a policy decided from came from: the
// classifier with its identity and command digest, a person's override, or
// nothing.
type RatingSource struct {
	Kind          string                   `json:"kind"`
	Generator     *ClassificationGenerator `json:"generator,omitempty"`
	CommandDigest string                   `json:"commandDigest,omitempty"`
	Reviewer      string                   `json:"reviewer,omitempty"`
	Email         string                   `json:"email,omitempty"`
	Via           string                   `json:"via,omitempty"`
}

// DecisionPolicy is what allowed an approval recorded by an agent or by the
// policy: the policy's version and digest, the effective rating with its
// source, the plan content digest, the rule that was met, and the facts. The
// decision's ID covers it.
type DecisionPolicy struct {
	Version    int          `json:"version"`
	Digest     string       `json:"digest"`
	Rating     string       `json:"rating"`
	Source     RatingSource `json:"source"`
	PlanDigest string       `json:"planDigest"`
	Rule       string       `json:"rule,omitempty"`
	Facts      PolicyFacts  `json:"facts"`
}

// policyState is what a policy decides from for one change as it is now: the
// facts, the plan content digest, and the effective rating.
type policyState struct {
	config     *policyConfig
	humanOnly  bool
	facts      PolicyFacts
	planDigest string
	rating     EffectiveRating
}

// loadPolicyState reads the facts, the plan content digest, and the effective
// rating of a change through the repository files of its scope.
func loadPolicyState(
	root string,
	scope verificationScope,
	evidence map[string][]EvidenceEntry,
	config *policyConfig,
) policyState {
	files := scope.files()
	digest := planContentDigest(root, scope, evidence)
	planPath := scope.spec().PlanPaths(root, scope)[0]
	return policyState{
		config: config, humanOnly: projectApprovalPolicy(files, root).humanOnly(),
		facts: composePolicyFacts(root, scope, evidence), planDigest: digest,
		rating: effectiveRatingOf(files, root, scope.changeID, planPath, config, digest),
	}
}

// evaluate answers whether a provenance may approve the plan now.
func (state policyState) evaluate(provenance string) PolicyEvaluation {
	return evaluatePolicy(state.config, state.humanOnly, state.rating, state.facts, provenance)
}

// decisionPolicy is the record an allowed decision carries of what allowed it.
func (state policyState) decisionPolicy(evaluation PolicyEvaluation) *DecisionPolicy {
	return &DecisionPolicy{
		Version: state.config.Version, Digest: state.config.Digest, Rating: state.rating.Rating,
		Source: state.rating.ratingSource(), PlanDigest: state.planDigest, Rule: evaluation.Rule, Facts: state.facts,
	}
}

// markPolicyNotMet re-checks the approvals of a change's plan that an agent or
// the policy recorded against the policy as it is now, and marks those it no
// longer allows, so they count as unapproved and verification reports
// PLAN_POLICY_NOT_MET. A `policy` approval also needs its decision in the log
// beside the plan, intact, holding a policy record. It reads only the
// configuration, the log, the classification, and the change's files: it runs
// no model and no network. A person's approvals are never re-checked.
//
// @implements req.approvalpolicy.b09760209079
func markPolicyNotMet(root string, scope verificationScope, evidence map[string][]EvidenceEntry) {
	if scope.currentSpecs {
		return
	}
	files := scope.files()
	config := projectPolicy(files, root)
	if config == nil || !slices.ContainsFunc(slices.Collect(maps.Values(evidence)), hasPolicyApproval) {
		return
	}
	state := loadPolicyState(root, scope, evidence, config)
	log, logErr := readApprovalLog(files, approvalLogPath(scope.spec().PlanPaths(root, scope)[0]))
	for _, entries := range evidence {
		for index := range entries {
			entry := &entries[index]
			if entry.Approval == nil || !isPolicyVia(entry.Approval.Via) {
				continue
			}
			entry.policyNotMet = state.recheck(*entry.Approval, log, logErr)
		}
	}
}

// isPolicyVia reports whether an approval is one the policy governs.
func isPolicyVia(via string) bool {
	return via == viaAgentConfirmed || via == viaPolicy
}

// hasPolicyApproval reports whether any entry carries an approval the policy
// governs.
func hasPolicyApproval(entries []EvidenceEntry) bool {
	return slices.ContainsFunc(entries, func(entry EvidenceEntry) bool {
		return entry.Approval != nil && isPolicyVia(entry.Approval.Via)
	})
}

// recheck says why an approval is no longer allowed, or returns "".
func (state policyState) recheck(approval EvidenceApproval, log ApprovalLog, logErr error) string {
	if evaluation := state.evaluate(approval.Via); !evaluation.Allowed {
		return fmt.Sprintf("the policy no longer allows %s approvals: %s; the rating is %s",
			approval.Via, evaluation.refusal(), state.rating.describe())
	}
	if approval.Via != viaPolicy {
		return ""
	}
	decision, found := findDecision(log, approval.Decision)
	switch {
	case logErr != nil:
		return "the approval log cannot be read: " + logErr.Error()
	case !found || !decisionIntact(decision) || decision.Via != viaPolicy || decision.Policy == nil:
		return "the decision of this policy approval is missing from the approval log, was edited, or holds no " +
			"policy record"
	}
	return ""
}

// describe is a rating as a message names it: the rating, where it came from,
// and why it does not count when it does not.
func (rating EffectiveRating) describe() string {
	switch rating.Source {
	case ratingSourceClassifier:
		return rating.Rating + " by the classifier: " + rating.Reason
	case ratingSourceOverride:
		return rating.Rating + " by " + rating.Person.Reviewer + ": " + rating.Reason
	}
	return ratingUnrated + " (" + rating.Note + ")"
}
