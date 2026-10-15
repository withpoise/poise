package stele

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
)

// policyReviewer is the reviewer of an approval the policy records: no person,
// no email.
const policyReviewer = "Stele policy"

// classifySignalContext ends on Ctrl-C or SIGTERM, which stops the classifier
// command. Tests replace it.
var classifySignalContext = openSignalContext

// PolicyRefusedError refuses an approval the approval policy does not allow.
// It addresses the human: it prints the rating and what the policy checked,
// and names the human ways to approve, never a command that widens the policy.
type PolicyRefusedError struct {
	Evaluation PolicyEvaluation
	Rating     EffectiveRating
	Facts      PolicyFacts
}

func (refused *PolicyRefusedError) Error() string {
	var message strings.Builder
	_, _ = fmt.Fprintf(&message, "the approval policy does not allow %s to approve this plan\n",
		refused.Evaluation.Provenance)
	writePolicyEvaluation(&message, refused.Rating, refused.Facts, refused.Evaluation)
	message.WriteString("a person approves this plan with `stele approve` in an interactive terminal or in the " +
		"browser review, or overrides the rating")
	return message.String()
}

// writePolicyEvaluation prints the effective rating with its source, the
// conditions the policy checked for a provenance with their limit and actual
// value, and the rules.
func writePolicyEvaluation(output io.Writer, rating EffectiveRating, facts PolicyFacts, evaluation PolicyEvaluation) {
	_, _ = fmt.Fprintf(output, "Rating: %s\n", rating.describe())
	if evaluation.Allowed && len(evaluation.Conditions) == 0 {
		_, _ = fmt.Fprintf(output, "%s: always allowed, a person decides\n", evaluation.Provenance)
		return
	}
	_, _ = fmt.Fprintf(output, "%s: %s\n", evaluation.Provenance,
		choose(evaluation.Allowed, "allowed"+choose(evaluation.Rule != "", " by rule "+evaluation.Rule, ""),
			"not allowed"))
	for _, condition := range evaluation.Conditions {
		_, _ = fmt.Fprintf(output, "  %s %s\n", choose(condition.Met, "✓", "✗"), condition.text())
	}
	for _, report := range evaluation.Rules {
		_, _ = fmt.Fprintf(output, "  rule %s: %s\n", report.Rule, choose(report.Met, "met", "not met"))
		for _, condition := range report.Conditions {
			_, _ = fmt.Fprintf(output, "    %s %s\n", choose(condition.Met, "✓", "✗"), condition.text())
		}
	}
}

// policyGate applies the approval policy to the provenance a request records
// before anything is written. A decision a person makes is never gated. An
// allowed decision of an agent or of the policy is returned with the record of
// what allowed it.
//
// @implements req.approvalpolicy.7d8a552b111a
// @implements req.approvalpolicy.79f08861333d
func policyGate(request PlanApprovalRequest, scope verificationScope, loaded approvalDocuments) (*DecisionPolicy,
	error,
) {
	provenance := request.Via
	switch {
	case request.Via == viaPolicy:
	case request.Via == viaAgentConfirmed || request.Unattended:
		provenance = viaAgentConfirmed
	default:
		return nil, nil
	}
	config := projectPolicy(scope.files(), request.Root)
	if config == nil {
		if request.Via == viaPolicy {
			return nil, errNoApprovalPolicy
		}
		return nil, nil
	}
	if request.Via == viaPolicy {
		if err := requireCommittedPolicy(request.Root, config); err != nil {
			return nil, err
		}
	}
	evidence := map[string][]EvidenceEntry{}
	for _, document := range loaded.documents {
		for id, planned := range document.file.Scenarios {
			evidence[id] = planned.Evidence
		}
	}
	state := loadPolicyState(request.Root, scope, evidence, config)
	evaluation := state.evaluate(provenance)
	if !evaluation.Allowed {
		return nil, &PolicyRefusedError{Evaluation: evaluation, Rating: state.rating, Facts: state.facts}
	}
	return state.decisionPolicy(evaluation), nil
}

// renderPolicyAssessment prints, for a project that sets an approval policy,
// the effective rating of the change with its source and whether it is
// current, the facts, each provenance's verdict with the reason, and the
// command that records an allowed approval. It writes nothing.
//
// @implements req.approvalpolicy.3b7dfa683de5
func renderPolicyAssessment(output io.Writer, parsed options, view decisionView) {
	if view.scope.currentSpecs {
		return
	}
	config := projectPolicy(view.scope.files(), parsed.root)
	if config == nil {
		return
	}
	evidence := map[string][]EvidenceEntry{}
	for _, document := range view.loaded.documents {
		for id, planned := range document.file.Scenarios {
			evidence[id] = planned.Evidence
		}
	}
	state := loadPolicyState(parsed.root, view.scope, evidence, config)
	_, _ = fmt.Fprintf(output, "\nApproval policy (version %d)\n", config.Version)
	_, _ = fmt.Fprintf(output, "Rating: %s\n", state.rating.describe())
	_, _ = fmt.Fprintf(output, "Rating source: %s, %s\n", state.rating.Source,
		choose(state.rating.Current, "current for this plan", "not current"))
	facts, _ := MarshalDeterministic(state.facts)
	_, _ = fmt.Fprintf(output, "Facts: %s\n", strings.TrimSpace(string(facts)))
	for _, provenance := range policyProvenances {
		evaluation := state.evaluate(provenance)
		_, _ = fmt.Fprintf(output, "\n")
		writePolicyEvaluation(output, state.rating, state.facts, evaluation)
		if !evaluation.Allowed || provenance == viaUI || provenance == viaCLI {
			continue
		}
		_, _ = fmt.Fprintf(output, "  Records: stele approve %s %s --expect-digest %s\n", scopeFlagOf(parsed),
			choose(provenance == viaPolicy, "--policy", "--all --confirmed-in-chat"), view.snapshot.Digest)
	}
}

// refusePolicyCombination refuses `--policy` together with an option that
// narrows the decision or asks for another way of deciding.
func refusePolicyCombination(parsed options) error {
	combined := []struct {
		name string
		set  bool
	}{
		{"--all", parsed.all},
		{"--yes", parsed.yes},
		{"--confirmed-in-chat", parsed.confirmedInChat},
		{"--show", parsed.show},
		{"--group", parsed.group != ""},
		{"--skip", len(parsed.skipIDs) > 0},
		{"--level", len(parsed.levels) > 0},
		{"--requirement", len(parsed.requirementIDs) > 0},
		{"--scenario", len(parsed.scenarioIDs) > 0},
		{"--evidence", len(parsed.evidenceIDs) > 0},
		{"--capability", len(parsed.capabilities) > 0},
		{"--target", len(parsed.approveTargets) > 0},
		{"--by", parsed.approver != ""},
		{"--together", parsed.together},
	}
	for _, option := range combined {
		if option.set {
			return fmt.Errorf("--policy approves every pending entry of the plan and cannot be combined with %s",
				option.name)
		}
	}
	if parsed.specs || parsed.changeID == "" {
		return errors.New("--policy needs --change ID")
	}
	return nil
}

// policyPlanDiagnostics are the diagnostics a policy approval may leave: an
// entry that is unapproved, stale, or no longer allowed by the policy is what
// it decides, and a UI mapping stays a person's to approve.
var policyPlanDiagnostics = []string{
	"PLAN_UNAPPROVED", "PLAN_APPROVAL_STALE", "PLAN_POLICY_NOT_MET", "UI_MAPPING_UNAPPROVED",
	"UI_MAPPING_APPROVAL_STALE",
}

// verifyPolicyPlan reads the plan's diagnostics for a policy approval; tests
// replace it.
var verifyPolicyPlan = RunVerification

// policyApproveCommand runs `stele approve --policy`: it records one decision
// with `via: policy` that approves every pending or stale entry of the plan,
// when the approval policy allows it.
//
// @implements req.approvalpolicy.79f08861333d
func policyApproveCommand(parsed options, stdout, stderr io.Writer) int {
	if err := refusePolicyCombination(parsed); err != nil {
		return writeCommandError(stderr, err)
	}
	if err := humanOnlyRefusal(parsed); err != nil {
		return writeCommandError(stderr, err)
	}
	view, err := loadDecisionView(parsed)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.expectDigest != "" && parsed.expectDigest != view.snapshot.Digest {
		return writeCommandError(stderr, staleApprovalView(parsed, view.snapshot.Digest))
	}
	report, err := verifyPolicyPlan(parsed.root, parsed.changeID, "proposal", "")
	if err != nil {
		return writeCommandError(stderr, err)
	}
	for _, found := range report.Diagnostics {
		if found.Severity == "error" && !slices.Contains(policyPlanDiagnostics, found.Code) {
			return writeCommandError(stderr, fmt.Errorf(
				"the plan has a problem that a policy approval does not decide: %s %s", found.Code, found.Message))
		}
	}
	request := PlanApprovalRequest{
		Root: parsed.root, Review: view.review, AllShown: true, Approver: policyReviewer, Date: approvalDate(),
		Via: viaPolicy, ExpectedDigest: view.snapshot.Digest, StartImplementation: startFlag(parsed),
	}
	result, err := ApprovePlanEntries(request)
	var conflict *ReviewConflict
	if errors.As(err, &conflict) {
		err = staleApprovalView(parsed, conflict.CurrentDigest)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	renderApprovals(stdout, result, viaPolicy, policyReviewer)
	if len(result.Decisions) > 0 {
		if now, err := ComposeReviewSnapshot(parsed.root, view.review); err == nil {
			_, _ = fmt.Fprintf(stdout, "Review digest now: %s\n", now.Digest)
		}
	}
	return 0
}

// classifyCommand runs `stele classify`: it runs the configured classifier
// and stores its rating, prints the classifier's input, or records a person's
// override of the rating.
//
// @implements req.approvalpolicy.9ce6dad42ce8
// @implements req.approvalpolicy.0e278e600201
func classifyCommand(arguments []string, stdout, stderr io.Writer) int {
	root, err := currentWorkingDirectory()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	var change, override, reason, by string
	var jsonOutput, printInput, confirmedInChat bool
	flags := flag.NewFlagSet("classify", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&root, "root", root, "project root")
	flags.StringVar(&change, "change", "", "change to rate")
	flags.StringVar(&override, "override", "", "record a person's rating: high or routine")
	flags.StringVar(&reason, "reason", "", "one line saying why, with --override")
	flags.StringVar(&by, "by", "", "name of the person, with --override")
	flags.BoolVar(&confirmedInChat, "confirmed-in-chat", false, "not accepted: a rating is overridden by a person")
	flags.BoolVar(&jsonOutput, "json", false, "JSON output")
	flags.BoolVar(&printInput, "print-input", false, "print the classifier's input and run nothing")
	if err := flags.Parse(arguments); err != nil {
		return writeCommandError(stderr, err)
	}
	switch {
	case flags.NArg() > 0:
		return writeCommandError(stderr, fmt.Errorf("unknown option: %s", strings.Join(flags.Args(), " ")))
	case change == "":
		return writeCommandError(stderr, errors.New("stele classify needs --change ID"))
	case override == "" && (reason != "" || by != "" || confirmedInChat):
		return writeCommandError(stderr, errors.New("--reason, --by, and --confirmed-in-chat belong to --override"))
	case override != "" && printInput:
		return writeCommandError(stderr, errors.New("--override cannot be combined with --print-input"))
	}
	if override != "" {
		return overrideRating(root, change, override, reason, by, confirmedInChat, jsonOutput, stdout, stderr)
	}
	return runClassifier(root, change, printInput, jsonOutput, stdout, stderr)
}

// runClassifier prints the classifier's input or runs the classifier and
// reports the stored classification, or why none was stored: exit 1 for a
// failed command, invalid output, or a busy project, and 2 for a usage error,
// a project without a policy or classifier, and a policy that is not
// committed.
func runClassifier(root, change string, printInput, jsonOutput bool, stdout, stderr io.Writer) int {
	if printInput {
		config, err := readConfig(root)
		if err != nil {
			return writeCommandError(stderr, err)
		}
		if policy, _ := parsePolicyConfig(config.ApprovalPolicy); policy == nil {
			return writeCommandError(stderr, errNoApprovalPolicy)
		}
		input, err := ComposeAdvisoryInput(root, change, reviewPhasePlan)
		if err != nil {
			return writeCommandError(stderr, err)
		}
		writeMachineJSON(stdout, input)
		return 0
	}
	ctx, stop := classifySignalContext()
	defer stop()
	classification, err := ClassifyChange(ctx, ClassifyRequest{
		Root: root, Change: change, RequestedBy: ClassificationRequester{Via: viaCLI},
	})
	var invalid *ClassifierInvalidError
	var failed *ClassifierFailedError
	switch {
	case errors.As(err, &invalid), errors.As(err, &failed), errors.Is(err, errClassifyBusy),
		errors.Is(err, context.Canceled):
		_, _ = fmt.Fprintf(stderr, "stele: %s; nothing was written\n", err)
		return 1
	case err != nil:
		return writeCommandError(stderr, err)
	case jsonOutput:
		writeMachineJSON(stdout, classification)
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "✓ stored the classification of %s: %s, %s (by %s %s)\n", classification.Change,
		classification.effectiveRating(), classification.Reason, classification.Generator.Name,
		classification.Generator.Model)
	_, _ = fmt.Fprintf(stdout, "  openspec/changes/%s/%s\n", classification.Change, classificationFile)
	_, _ = fmt.Fprintln(stdout, "  The rating is bound to the plan as it is now; a person can override it.")
	return 0
}

// overrideRating records a person's override of a change's rating. Only a
// person at an interactive terminal makes it from the command line: an agent's
// confirmation from chat, or a command line without a terminal, is refused.
func overrideRating(
	root, change, rating, reason, by string,
	confirmedInChat, jsonOutput bool,
	stdout, stderr io.Writer,
) int {
	if confirmedInChat || !inputIsTerminal() {
		return writeCommandError(stderr, errors.New("a rating is overridden by a person: run `stele classify "+
			"--override` in an interactive terminal, or override it in a review UI"))
	}
	name, email := gitIdentity(root, by)
	if name == "" {
		return writeCommandError(stderr, errors.New("no approver: set git config user.name or pass --by NAME"))
	}
	decision, err := RecordRatingOverride(RatingOverrideRequest{
		Root: root, Change: change, Rating: rating, Reason: reason, Reviewer: name, Email: email, Via: viaCLI,
		Date: approvalDate(),
	})
	switch {
	case err != nil:
		return writeCommandError(stderr, err)
	case jsonOutput:
		writeMachineJSON(stdout, decision)
	default:
		_, _ = fmt.Fprintf(stdout, "✓ %s overrode the rating of %s to %s: %s\n", name, change, decision.Rating,
			decision.Reason)
		_, _ = fmt.Fprintf(stdout, "Recorded decision %s in %s\n", decision.ID, approvalLogFile)
	}
	return 0
}

// RatingOverrideRequest is a person's override of a change's rating.
type RatingOverrideRequest struct {
	Root     string
	Change   string
	Rating   string
	Reason   string
	Reviewer string
	Email    string
	// Via is ui or cli: only a person overrides a rating.
	Via  string
	Date string
}

// RecordRatingOverride records a person's override of a change's rating as a
// decision in the approval log beside the plan, through the same locked,
// atomic write as every decision. It is refused for an agent's confirmation
// and for the policy, in a project without an approval policy, and for a
// reason that is not one line. The override applies to the plan content as it
// is now and expires when it changes.
//
// @implements req.approvalpolicy.0e278e600201
func RecordRatingOverride(request RatingOverrideRequest) (PlanDecision, error) {
	switch {
	case request.Via != viaUI && request.Via != viaCLI:
		return PlanDecision{}, errors.New("a rating is overridden by a person, in a terminal or in a review UI")
	case request.Rating != ratingHigh && request.Rating != ratingRoutine:
		return PlanDecision{}, errors.New("an override is high or routine")
	case !oneLine(request.Reason, classificationReasonLimit):
		return PlanDecision{}, errors.New("an override needs a reason of one plain line of at most 500 characters")
	}
	if err := validateReviewer(request.Reviewer); err != nil {
		return PlanDecision{}, err
	}
	config, err := readConfig(request.Root)
	if err != nil {
		return PlanDecision{}, err
	}
	if policy, _ := parsePolicyConfig(config.ApprovalPolicy); policy == nil {
		return PlanDecision{}, errNoApprovalPolicy
	}
	if _, err := activeChangeDirectory(request.Root, request.Change); err != nil {
		return PlanDecision{}, err
	}
	release, err := lockProjectMutations(request.Root)
	if err != nil {
		return PlanDecision{}, err
	}
	defer release()
	scope := changeScope(request.Change)
	plan, _ := loadScopePlan(request.Root, scope)
	path := approvalLogPath(scope.spec().PlanPaths(request.Root, scope)[0])
	log, err := readApprovalLog(scope.files(), path)
	if err != nil {
		return PlanDecision{}, err
	}
	revision, _ := gitState(request.Root)
	decision := PlanDecision{
		Kind: decisionKindRating, Reviewer: strings.TrimSpace(request.Reviewer),
		Email: strings.TrimSpace(request.Email),
		Date:  request.Date, Via: request.Via, Revision: revision, Scope: ReviewScope{
			Kind: "change",
			ID:   request.Change,
		},
		Entries: []DecidedEntry{}, Rating: request.Rating, Reason: request.Reason,
		PlanDigest: planContentDigest(request.Root, scope, plan.Evidence),
	}
	decision.ID = decisionID(decision)
	log.Decisions = append(log.Decisions, decision)
	stampLogVersion(&log)
	return decision, writeApprovalLogFile(path, log)
}
