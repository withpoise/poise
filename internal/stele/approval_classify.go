package stele

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	classificationFile        = "classification.json"
	classificationVersion     = 1
	classificationReasonLimit = 500
	// Sources of an effective rating.
	ratingSourceClassifier = "classifier"
	ratingSourceOverride   = "override"
	ratingSourceNone       = "none"
)

var (
	errNoApprovalPolicy  = errors.New("this project sets no approval policy: add approvalPolicy to stele.config.json")
	errNoClassifier      = errors.New("no classifier is configured: set approvalPolicy.classifier in stele.config.json")
	errClassifyBusy      = errors.New("another advisory or classification command is running in this project")
	errUncommittedPolicy = errors.New("the approvalPolicy in stele.config.json differs from the one at HEAD, " +
		"or the project is not a Git repository with it committed: a human reviews the policy and commits it " +
		"before it can approve a plan or rate a change")
)

// runClassifierCommand and classifyNow are the seams of a classification run
// that tests replace.
var (
	runClassifierCommand = runAdvisoryCommand
	classifyNow          = time.Now
)

// ClassificationGenerator names what produced a classification.
type ClassificationGenerator struct {
	Name    string `json:"name"`
	Model   string `json:"model"`
	Version string `json:"version,omitempty"`
}

// ClassificationRequester is who ran `stele classify`.
type ClassificationRequester struct {
	Via      string `json:"via"`
	Reviewer string `json:"reviewer,omitempty"`
}

// ClassifiedRequirement is the rating of one requirement of the change.
type ClassifiedRequirement struct {
	ID     string `json:"id"`
	Rating string `json:"rating"`
	Reason string `json:"reason"`
}

// ClassificationV1 is the recorded rating of a change's plan: what the
// configured classifier said, and the facts Stele stamped around it. It is
// stored in openspec/changes/<change>/classification.json, is bound to the
// plan content digest it saw, and is excluded from every digest.
type ClassificationV1 struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Change        string                  `json:"change"`
	PlanDigest    string                  `json:"planDigest"`
	Rating        string                  `json:"rating"`
	Reason        string                  `json:"reason"`
	Generator     ClassificationGenerator `json:"generator"`
	Requirements  []ClassifiedRequirement `json:"requirements,omitempty"`
	GeneratedAt   string                  `json:"generatedAt"`
	RequestedBy   ClassificationRequester `json:"requestedBy"`
	CommandDigest string                  `json:"commandDigest"`
	// Digest is the digest of the rest of the document, so an edit is seen.
	Digest string `json:"digest"`
}

// effectiveRating is the rating of the change: high when the document says
// high or any requirement is rated high, and routine otherwise.
func (classification ClassificationV1) effectiveRating() string {
	if classification.Rating == ratingHigh || slices.ContainsFunc(classification.Requirements,
		func(requirement ClassifiedRequirement) bool { return requirement.Rating == ratingHigh }) {
		return ratingHigh
	}
	return ratingRoutine
}

// classificationDigest is the digest of a classification without its digest.
func classificationDigest(classification ClassificationV1) string {
	classification.Digest = ""
	content, _ := json.Marshal(classification) // A document of strings and slices always marshals.
	return contentDigest(content)
}

// classificationPath is the file of a change's classification.
func classificationPath(root, change string) string {
	return filepath.Join(root, "openspec", "changes", change, classificationFile)
}

// readClassification reads the stored classification of a change, nil
// without one. A document that cannot be read or that does not match its own
// digest is reported as a problem, never as a crash.
func readClassification(files repoFiles, root, change string) (*ClassificationV1, string) {
	content, err := files.readFile(classificationPath(root, change))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ""
	}
	if err != nil {
		return nil, "classification.json cannot be read: " + err.Error()
	}
	var classification ClassificationV1
	if err := decodeStrict(content, &classification); err != nil {
		return nil, "classification.json is not a valid classification: " + jsonProblem(err)
	}
	if problem := validateClassification(classification); problem != "" {
		return nil, "classification.json is not a valid classification: " + problem
	}
	if classification.Change != change || classification.Digest != classificationDigest(classification) {
		return nil, "classification.json was edited: it does not match its digest or its change"
	}
	return &classification, ""
}

// validateClassification names what is wrong with a classification's
// fields, or returns "".
func validateClassification(classification ClassificationV1) string {
	switch {
	case classification.SchemaVersion != classificationVersion:
		return "schemaVersion must be 1"
	case classification.PlanDigest == "" || classification.CommandDigest == "" || classification.GeneratedAt == "":
		return "planDigest, commandDigest, and generatedAt are required"
	}
	return validateClassifierFields(classification.Rating, classification.Reason, classification.Generator,
		classification.Requirements)
}

// validateClassifierFields checks what a classifier writes: a rating, a
// one-line reason, a generator identity, and per-requirement ratings.
func validateClassifierFields(
	rating, reason string,
	generator ClassificationGenerator,
	requirements []ClassifiedRequirement,
) string {
	switch {
	case rating != ratingHigh && rating != ratingRoutine:
		return "rating must be high or routine"
	case !oneLine(reason, classificationReasonLimit):
		return "reason must be one plain line of at most 500 characters"
	case generator.Name == "" || generator.Model == "":
		return "generator needs a name and a model"
	}
	seen := map[string]bool{}
	for _, requirement := range requirements {
		switch {
		case requirement.Rating != ratingHigh && requirement.Rating != ratingRoutine:
			return "requirement " + requirement.ID + " needs the rating high or routine"
		case !oneLine(requirement.Reason, classificationReasonLimit):
			return "requirement " + requirement.ID + " needs a one-line reason of at most 500 characters"
		case seen[requirement.ID]:
			return "requirement " + requirement.ID + " is rated twice"
		}
		seen[requirement.ID] = true
	}
	return ""
}

// oneLine reports whether text is a non-empty single line of at most limit
// characters without control characters.
func oneLine(text string, limit int) bool {
	return strings.TrimSpace(text) != "" && len([]rune(text)) <= limit &&
		!strings.ContainsFunc(text, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// EffectiveRating is the rating a policy decides from: the latest current
// override of a person, else the current stored classification, else
// unrated, which needs a person.
type EffectiveRating struct {
	Rating string `json:"rating"`
	Source string `json:"source"`
	// Current is true while the rating comes from a source that is bound to
	// the plan content as it is now; a stale or missing one counts as unrated.
	Current       bool                     `json:"current"`
	Reason        string                   `json:"reason,omitempty"`
	Note          string                   `json:"note,omitempty"`
	Generator     *ClassificationGenerator `json:"generator,omitempty"`
	CommandDigest string                   `json:"commandDigest,omitempty"`
	Person        *RatingPerson            `json:"person,omitempty"`
	Decision      string                   `json:"decision,omitempty"`
	PlanDigest    string                   `json:"planDigest"`
}

// RatingPerson is the person who overrode a rating, and how.
type RatingPerson struct {
	Reviewer string `json:"reviewer"`
	Email    string `json:"email,omitempty"`
	Via      string `json:"via"`
}

// ratingSource is the source of an effective rating as a decision records it.
func (rating EffectiveRating) ratingSource() RatingSource {
	source := RatingSource{Kind: rating.Source, Generator: rating.Generator, CommandDigest: rating.CommandDigest}
	if rating.Person != nil {
		source.Reviewer, source.Email, source.Via = rating.Person.Reviewer, rating.Person.Email, rating.Person.Via
	}
	return source
}

// effectiveRatingOf decides the rating of a change from the stored
// classification and the rating decisions of its approval log, over the
// plan content digest and the classifier command as they are now.
//
// @implements req.approvalpolicy.0e278e600201
// @implements req.approvalpolicy.5f64e194c814
func effectiveRatingOf(
	files repoFiles,
	root, change, planPath string,
	config *policyConfig,
	planDigest string,
) EffectiveRating {
	unrated := EffectiveRating{Rating: ratingUnrated, Source: ratingSourceNone, PlanDigest: planDigest}
	if config.Classifier == nil && !config.ratingsWritten {
		unrated.Note = "the policy configures no classifier and no ratings"
		return unrated
	}
	if override, found := currentOverride(files, planPath, planDigest); found {
		return EffectiveRating{
			Rating: override.Rating, Source: ratingSourceOverride, Current: true, Reason: override.Reason,
			Person:   &RatingPerson{Reviewer: override.Reviewer, Email: override.Email, Via: override.Via},
			Decision: override.ID, PlanDigest: planDigest,
		}
	}
	classification, problem := readClassification(files, root, change)
	switch {
	case problem != "":
		unrated.Note = problem
	case classification == nil:
		unrated.Note = "no classification is recorded for this plan"
	case config.Classifier == nil:
		unrated.Note = "the policy configures no classifier, so the stored classification is not used"
	case classification.PlanDigest != planDigest:
		unrated.Note = "the classification was made for an earlier version of the plan"
	case classification.CommandDigest != classifierDigest(files, root, config):
		unrated.Note = "the classification was not made by the configured classifier command"
	default:
		generator := classification.Generator
		return EffectiveRating{
			Rating: classification.effectiveRating(), Source: ratingSourceClassifier, Current: true,
			Reason: classification.Reason, Generator: &generator, CommandDigest: classification.CommandDigest,
			PlanDigest: planDigest,
		}
	}
	return unrated
}

// classifierDigest identifies the configured classifier: its command and the
// content of every project file the command names.
func classifierDigest(files repoFiles, root string, config *policyConfig) string {
	return "sha256:" + languageArtifactDigest(files, root, config.Classifier.Command)
}

// currentOverride is the latest rating decision of the log beside the plan
// that is intact, was made by a person, and applies to the plan content as it
// is now.
func currentOverride(files repoFiles, planPath, planDigest string) (PlanDecision, bool) {
	log, err := readApprovalLog(files, approvalLogPath(planPath))
	if err != nil {
		return PlanDecision{}, false
	}
	for _, decision := range slices.Backward(log.Decisions) {
		if decision.Kind == decisionKindRating && decision.PlanDigest == planDigest && decisionIntact(decision) &&
			(decision.Via == viaUI || decision.Via == viaCLI) &&
			(decision.Rating == ratingHigh || decision.Rating == ratingRoutine) {
			return decision, true
		}
	}
	return PlanDecision{}, false
}

// classifierOutput is what a classifier command writes.
type classifierOutput struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Rating        string                  `json:"rating"`
	Reason        string                  `json:"reason"`
	Generator     ClassificationGenerator `json:"generator"`
	Requirements  []ClassifiedRequirement `json:"requirements"`
}

// stampedFields are the fields core owns: a classifier's value for any of
// them is replaced.
var stampedFields = []string{"change", "planDigest", "generatedAt", "requestedBy", "commandDigest", "digest"}

// ClassifierInvalidError reports output that is not a valid classification.
type ClassifierInvalidError struct{ Problem string }

func (err *ClassifierInvalidError) Error() string {
	return "the classifier printed an invalid classification: " + err.Problem
}

// ClassifierFailedError reports a classifier command that failed, timed out,
// or printed too much, with the end of its standard error.
type ClassifierFailedError struct{ Failure *AdvisoryFailedError }

func (err *ClassifierFailedError) Error() string {
	return strings.Replace(err.Failure.Error(), "the advisory command", "the classifier command", 1)
}

// ClassifyRequest asks the configured classifier to rate a change.
type ClassifyRequest struct {
	Root        string
	Change      string
	RequestedBy ClassificationRequester
}

// ClassifyChange runs the configured classifier on the plan-phase input of a
// change, stamps and validates its document, and stores it. Only `stele
// classify` runs the classifier. Any failure writes nothing and keeps the
// previous classification.
//
// @implements req.approvalpolicy.9ce6dad42ce8
// @implements req.approvalpolicy.ee2f185307e6
func ClassifyChange(ctx context.Context, request ClassifyRequest) (ClassificationV1, error) {
	config, err := readConfig(request.Root)
	if err != nil {
		return ClassificationV1{}, err
	}
	policy, _ := parsePolicyConfig(config.ApprovalPolicy) // readConfig validated it.
	switch {
	case policy == nil:
		return ClassificationV1{}, errNoApprovalPolicy
	case policy.Classifier == nil:
		return ClassificationV1{}, errNoClassifier
	}
	if err := checkAdvisoryTarget(request.Root, request.Change, reviewPhasePlan); err != nil {
		return ClassificationV1{}, err
	}
	if err := requireCommittedPolicy(request.Root, policy); err != nil {
		return ClassificationV1{}, err
	}
	unlock, err := lockProject(request.Root, "advisory", syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, errRunInProgress) {
		return ClassificationV1{}, errClassifyBusy
	}
	if err != nil {
		return ClassificationV1{}, err
	}
	defer unlock()
	input, err := ComposeAdvisoryInput(request.Root, request.Change, reviewPhasePlan)
	if err != nil {
		return ClassificationV1{}, err
	}
	scope := changeScope(request.Change)
	plan, _ := loadScopePlan(request.Root, scope)
	planDigest := planContentDigest(request.Root, scope, plan.Evidence)
	content, _ := json.Marshal(input) // A snapshot of strings, numbers, and lists always marshals.
	output, err := runClassifierCommand(ctx, request.Root, policy.Classifier.Command, content,
		policy.Classifier.timeout())
	var failed *AdvisoryFailedError
	if errors.As(err, &failed) {
		return ClassificationV1{}, &ClassifierFailedError{Failure: failed}
	}
	if err != nil {
		return ClassificationV1{}, err
	}
	classification, err := stampClassification(output, request, planDigest,
		classifierDigest(scope.files(), request.Root, policy), changeRequirementIDs(request.Root, scope))
	if err != nil {
		return ClassificationV1{}, err
	}
	return classification, storeClassification(ctx, request.Root, classification)
}

// changeRequirementIDs lists the Verification-IDs of the requirements a
// change's delta specifications add or modify.
func changeRequirementIDs(root string, scope verificationScope) map[string]bool {
	ids := map[string]bool{}
	parsed, _ := scope.spec().ParseSpecs(root, scope) // A change that cannot be parsed has no requirements.
	for _, requirement := range parsed.Requirements {
		ids[requirement.ID] = true
	}
	return ids
}

// stampClassification reads a classifier's output strictly, replaces the
// fields core owns, and validates the document.
func stampClassification(
	output []byte,
	request ClassifyRequest,
	planDigest, commandDigest string,
	requirementIDs map[string]bool,
) (ClassificationV1, error) {
	var document map[string]json.RawMessage
	if err := json.Unmarshal(output, &document); err != nil {
		return ClassificationV1{}, &ClassifierInvalidError{Problem: "it is not a JSON object"}
	}
	for _, field := range stampedFields {
		delete(document, field)
	}
	stripped, _ := json.Marshal(document) // A decoded object always marshals.
	var written classifierOutput
	if err := decodeStrict(stripped, &written); err != nil {
		return ClassificationV1{}, &ClassifierInvalidError{Problem: jsonProblem(err)}
	}
	if written.SchemaVersion != classificationVersion {
		return ClassificationV1{}, &ClassifierInvalidError{Problem: "schemaVersion must be 1"}
	}
	if problem := validateClassifierFields(written.Rating, written.Reason, written.Generator,
		written.Requirements); problem != "" {
		return ClassificationV1{}, &ClassifierInvalidError{Problem: problem}
	}
	for _, requirement := range written.Requirements {
		if !requirementIDs[requirement.ID] {
			return ClassificationV1{}, &ClassifierInvalidError{
				Problem: "requirement " + requirement.ID + " is not a requirement of the change",
			}
		}
	}
	classification := ClassificationV1{
		SchemaVersion: classificationVersion, Change: request.Change, PlanDigest: planDigest,
		Rating: written.Rating, Reason: written.Reason, Generator: written.Generator,
		Requirements: written.Requirements, GeneratedAt: classifyNow().UTC().Format(time.RFC3339),
		RequestedBy: request.RequestedBy, CommandDigest: commandDigest,
	}
	classification.Digest = classificationDigest(classification)
	return classification, nil
}

// storeClassification writes a classification under the project mutation lock
// by writing a new file and renaming it into place, unless ctx ended.
func storeClassification(ctx context.Context, root string, classification ClassificationV1) error {
	unlock, err := lockProjectMutations(root)
	if err != nil {
		return err
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeJSON(classificationPath(root, classification.Change), classification)
}

// requireCommittedPolicy refuses a policy that is not the one committed at
// HEAD: the agent that plans a change runs the commands and the policy file
// sits in its checkout, so the paths that need no person read only what a
// person committed.
//
// @implements req.approvalpolicy.9ce6dad42ce8
func requireCommittedPolicy(root string, working *policyConfig) error {
	content, ok := executeReviewGit(root, "show", "HEAD:./stele.config.json")
	if !ok {
		return errUncommittedPolicy
	}
	var committed Config
	if json.Unmarshal(content, &committed) != nil {
		return errUncommittedPolicy
	}
	policy, err := parsePolicyConfig(committed.ApprovalPolicy)
	if err != nil || policy == nil || policy.Digest != working.Digest {
		return errUncommittedPolicy
	}
	return nil
}
