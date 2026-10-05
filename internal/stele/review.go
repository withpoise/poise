package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	reviewSnapshotSchemaVersion = 1
	reviewExcerptLines          = 24

	reviewPhasePlan           = "plan"
	reviewPhaseImplementation = "implementation"
)

// ReviewScope identifies the saved OpenSpec content represented by a review.
type ReviewScope struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// ReviewSelection narrows a review without changing its owning scope.
type ReviewSelection struct {
	Path          string `json:"path,omitempty"`
	RequirementID string `json:"requirementId,omitempty"`
	ScenarioID    string `json:"scenarioId,omitempty"`
}

// ReviewRequest selects one canonical saved review snapshot. An empty phase
// is the implementation phase.
type ReviewRequest struct {
	Phase     string
	Scope     ReviewScope
	Selection ReviewSelection
	files     repoFiles
}

// ReviewExcerpt is a bounded, display-only view of linked repository text.
type ReviewExcerpt struct {
	Availability  string `json:"availability"`
	Reason        string `json:"reason,omitempty"`
	Language      string `json:"language,omitempty"`
	StartLine     int    `json:"startLine,omitempty"`
	EndLine       int    `json:"endLine,omitempty"`
	FocusLine     int    `json:"focusLine,omitempty"`
	Text          string `json:"text,omitempty"`
	Truncated     bool   `json:"truncated,omitempty"`
	DocumentState string `json:"documentState"`
}

// ReviewSource is one linked implementation or test declaration with a short
// deterministic summary and the digest of its whole saved file, so any change
// to a reviewed source changes the snapshot digest. Test sources also carry
// their stored run.
type ReviewSource struct {
	Path        string           `json:"path"`
	Line        int              `json:"line"`
	Selector    *string          `json:"selector"`
	Summary     string           `json:"summary"`
	Digest      string           `json:"digest,omitempty"`
	Step        *int             `json:"step,omitempty"`
	Description string           `json:"description,omitempty"`
	Run         *ReviewSourceRun `json:"run,omitempty"`
	Excerpt     *ReviewExcerpt   `json:"excerpt,omitempty"`
}

// ReviewSourceRun is the stored execution of one test source and whether the
// source changed since that run, kept as two separate facts.
type ReviewSourceRun struct {
	Outcome    string `json:"outcome"`
	Revision   string `json:"revision,omitempty"`
	Comparison string `json:"comparison"`
	// Attachments are the files the stored execution recorded, such as
	// Playwright videos and traces, in the evidence's order.
	Attachments []ReviewAttachment `json:"attachments,omitempty"`
}

// ReviewAttachment is one attachment of a stored execution: never its
// content, a link, or where storage keeps it. Without a digest it cannot be
// requested by digest.
type ReviewAttachment struct {
	Name        string `json:"name"`
	ContentType string `json:"contentType,omitempty"`
	Path        string `json:"path"`
	Digest      string `json:"digest,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"`
}

// ReviewRunTarget is an exact test target owned by the snapshot.
type ReviewRunTarget struct {
	Path     string  `json:"path"`
	Selector *string `json:"selector"`
}

// ReviewAction is a server-owned operation that is valid for the snapshot.
type ReviewAction struct {
	Kind        string            `json:"kind"`
	Scope       ReviewScope       `json:"scope"`
	Selection   ReviewSelection   `json:"selection,omitzero"`
	EvidenceIDs []string          `json:"evidenceIds,omitempty"`
	Targets     []ReviewRunTarget `json:"targets,omitempty"`
	Decisions   []string          `json:"decisions,omitempty"`
}

// ReviewExecution is the exact stored run state of an evidence entry.
// Freshness says whether the run used the current repository inputs.
type ReviewExecution struct {
	Status      string `json:"status"`
	Freshness   string `json:"freshness"`
	RunRevision string `json:"runRevision,omitempty"`
	// StaleReason says why a stale run is stale.
	StaleReason *StaleReason `json:"staleReason,omitempty"`
}

// ReviewSourceComparison says whether an entry's test sources changed since
// they last ran, independently from the run outcome.
type ReviewSourceComparison struct {
	Status  string   `json:"status"`
	Changed []string `json:"changed,omitempty"`
}

// ReviewEvidence presents one planned evidence entry independently from its tests.
type ReviewEvidence struct {
	ID               string                 `json:"id"`
	Target           string                 `json:"target,omitempty"`
	Level            string                 `json:"level,omitempty"`
	Rationale        string                 `json:"rationale,omitempty"`
	Approval         string                 `json:"approval"`
	ApprovalRecord   *EvidenceApproval      `json:"approvalRecord,omitempty"`
	Suggestion       bool                   `json:"suggestion"`
	Placement        string                 `json:"placement,omitempty"`
	Linkage          string                 `json:"linkage"`
	Execution        ReviewExecution        `json:"execution"`
	SourceComparison ReviewSourceComparison `json:"sourceComparison"`
	Tests            []ReviewSource         `json:"tests"`
	Actions          []ReviewAction         `json:"actions"`
}

// ReviewScenario is readable scenario content and the evidence it owns.
type ReviewScenario struct {
	ID     string         `json:"id"`
	Title  string         `json:"title"`
	Text   string         `json:"text"`
	Steps  []ScenarioStep `json:"steps"`
	Source Source         `json:"source"`
	// SourceRange is where the scenario's block is written; it is left out
	// of the digest.
	SourceRange *ReviewSourceRange `json:"sourceRange,omitempty"`
	Linkage     string             `json:"linkage"`
	Execution   string             `json:"execution"`
	Evidence    []ReviewEvidence   `json:"evidence"`
	HumanReview HumanReviewState   `json:"humanReview"`
	Actions     []ReviewAction     `json:"actions"`
	// Sources, Lineage, and Pending are the scenario's provenance; each is
	// absent when empty.
	Sources []ReviewSourceRef     `json:"sources,omitempty"`
	Lineage []ReviewLineageStep   `json:"lineage,omitempty"`
	Pending []ReviewPendingChange `json:"pending,omitempty"`
}

// ReviewRequirement is readable requirement content, the implementation it
// owns, its ordered implementation flow, and its scenarios.
type ReviewRequirement struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Source Source `json:"source"`
	// SourceRange is where the requirement's block is written; it is left
	// out of the digest.
	SourceRange        *ReviewSourceRange       `json:"sourceRange,omitempty"`
	Links              []ReviewArtifactLink     `json:"links,omitempty"`
	Linkage            string                   `json:"linkage"`
	Implementations    []ReviewSource           `json:"implementations"`
	ImplementationFlow *IndexImplementationFlow `json:"implementationFlow,omitempty"`
	Scenarios          []ReviewScenario         `json:"scenarios"`
	HumanReview        HumanReviewState         `json:"humanReview"`
	// ReliesOn, ReliedOnBy, and Impact are the requirement's specification
	// links, as the link index gives them, and the relying requirements a
	// change's modification affects; each is absent when empty.
	ReliesOn   []IndexSpecLink    `json:"reliesOn,omitempty"`
	ReliedOnBy []IndexSpecLinkEnd `json:"reliedOnBy,omitempty"`
	Impact     []IndexSpecLinkEnd `json:"impact,omitempty"`
	// ReliesOnCapabilities is the requirement's capability links, as the
	// link index gives them; absent when empty.
	ReliesOnCapabilities []IndexCapabilityLink `json:"reliesOnCapabilities,omitempty"`
	// Sources, Lineage, and Pending are the requirement's provenance; each
	// is absent when empty.
	Sources []ReviewSourceRef     `json:"sources,omitempty"`
	Lineage []ReviewLineageStep   `json:"lineage,omitempty"`
	Pending []ReviewPendingChange `json:"pending,omitempty"`
}

// ReviewSpecification groups canonical requirements by their source Markdown file.
type ReviewSpecification struct {
	Path         string              `json:"path"`
	Requirements []ReviewRequirement `json:"requirements"`
	HumanReview  HumanReviewState    `json:"humanReview"`
}

// ReviewImplementation is the implementation-phase body of a snapshot.
type ReviewImplementation struct {
	Specifications []ReviewSpecification `json:"specifications"`
	ChangedFiles   []ReviewChangedFile   `json:"changedFiles,omitempty"`
	// DesignCoverage is the implementation-phase design coverage of the UI
	// scopes, only when the scope has a UI plan.
	DesignCoverage []UiDesignCoverage `json:"designCoverage,omitempty"`
}

// ReviewChangedFile is one repository path changed from the local default
// branch merge base through the saved worktree.
type ReviewChangedFile struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

// ReviewArtifactLink is one exact occurrence of a requirement Verification ID
// in a saved planning artifact.
type ReviewArtifactLink struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
	Line int    `json:"line"`
}

// ReviewAggregate keeps review dimensions separate at the selected scope.
type ReviewAggregate struct {
	PlanApproval string `json:"planApproval"`
	Linkage      string `json:"linkage"`
	Execution    string `json:"execution"`
	HumanReview  string `json:"humanReview"`
}

// ReviewRepository is the repository state Stele reads locally. It never
// carries pull-request, hosted-review, or branch-hosting context.
type ReviewRepository struct {
	Dirty       bool   `json:"dirty"`
	InputDigest string `json:"inputDigest,omitempty"`
}

// ReviewSnapshotV1 is the canonical transport-neutral, phase-aware review
// contract. Exactly one of Plan and Implementation is set, by Phase.
//
// @implements req.reviewservice.1f30a3764a54
type ReviewSnapshotV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	Phase         string `json:"phase"`
	// MarkdownVersion is the restricted Markdown version of an
	// implementation-phase snapshot, present only as 2; a plan-phase
	// snapshot declares it in plan.markdownVersion.
	MarkdownVersion int                   `json:"markdownVersion,omitempty"`
	Scope           ReviewScope           `json:"scope"`
	Selection       ReviewSelection       `json:"selection"`
	Revision        string                `json:"revision,omitempty"`
	Digest          string                `json:"digest"`
	Repository      ReviewRepository      `json:"repository"`
	Status          ReviewAggregate       `json:"status"`
	Plan            *ReviewPlan           `json:"plan,omitempty"`
	Implementation  *ReviewImplementation `json:"implementation,omitempty"`
	// SpecChanges is what a change does to the current specifications, in
	// both phases; absent for the current specifications.
	SpecChanges []ReviewSpecChange `json:"specChanges,omitempty"`
	// DependsOn and DependedOnBy are the active changes a change depends on
	// and that depend on it, with their stages; absent when empty, and not
	// part of the digest.
	DependsOn    []ChangeDependency `json:"dependsOn,omitempty"`
	DependedOnBy []ChangeDependency `json:"dependedOnBy,omitempty"`
	// ChangeSources are a change's change-level references, and
	// SourceEntries the lock entries of every reference the snapshot shows;
	// both are absent when empty.
	ChangeSources  []ReviewSourceRef     `json:"changeSources,omitempty"`
	SourceEntries  []SourceLockEntry     `json:"sourceEntries,omitempty"`
	Attention      []ReviewAttentionItem `json:"attention"`
	AttentionTotal int                   `json:"attentionTotal"`
	HumanReview    HumanReviewState      `json:"humanReview"`
	Actions        []ReviewAction        `json:"actions"`
	// Advisory is the stored model-authored assessment of a change's phase,
	// judged against the whole-change digest and excluded from the digest.
	Advisory *ReviewAdvisory `json:"advisory,omitempty"`
	// Policy is the approval policy's assessment of a plan review, and
	// PlanApprovedBy the agent and policy approvers of the plan in an
	// implementation review; both are present only in a project that sets an
	// approval policy and are not part of the digest.
	Policy         *ReviewPolicy        `json:"policy,omitempty"`
	PlanApprovedBy []ReviewPlanApprover `json:"planApprovedBy,omitempty"`
}

// reviewContext is the validated saved state a snapshot is composed from.
type reviewContext struct {
	root    string
	files   repoFiles
	request ReviewRequest
	scope   verificationScope
	index   Index
}

// ComposeReviewSnapshot composes one saved repository review for a phase and
// scope. A focused selection is a lens over the whole scope's review.
func ComposeReviewSnapshot(root string, request ReviewRequest) (ReviewSnapshotV1, error) {
	request.files = compositionFiles(request.files)
	context, err := loadReviewContext(root, request)
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	var full ReviewSnapshotV1
	if context.request.Phase == reviewPhasePlan {
		full, err = composePlanReview(context)
	} else {
		full, err = composeImplementationReview(context)
	}
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	full.SpecChanges = reviewSpecChanges(context)
	attachReviewSources(&full, context)
	attachPolicyReview(&full, context)
	revision, dirty := gitStateFrom(context.files, context.root)
	if revision != "uncommitted" {
		full.Revision = revision
	}
	full.Repository.Dirty = dirty
	record, err := newLocalReviewRecordStore(context.files, context.root).Read()
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	if err := attachChangeDependencies(&full, context, record); err != nil {
		return ReviewSnapshotV1{}, err
	}
	return finalizeReview(full, context.request.Selection, record, func(whole ReviewSnapshotV1) *ReviewAdvisory {
		return projectReviewAdvisory(context.files, context.root, whole)
	}), nil
}

func loadReviewContext(root string, request ReviewRequest) (reviewContext, error) {
	absolute, err := absolutePath(root)
	if err != nil {
		return reviewContext{}, err
	}
	files := request.files
	if files == nil {
		files = diskFiles{}
	}
	if request, err = normalizeReviewRequest(request); err != nil {
		return reviewContext{}, err
	}
	scope, err := reviewVerificationScope(absolute, files, request.Scope)
	if err != nil {
		return reviewContext{}, err
	}
	if err := requireScopeSpecs(absolute, scope); err != nil {
		return reviewContext{}, err
	}
	index, err := loadIndex(absolute, []verificationScope{scope})
	if err != nil {
		return reviewContext{}, err
	}
	if err := validateReviewSelection(absolute, index, request.Selection); err != nil {
		return reviewContext{}, err
	}
	if request.Selection.Path != "" {
		path := request.Selection.Path
		if filepath.IsAbs(path) {
			path, _ = filepath.Rel(absolute, path)
		}
		request.Selection.Path = filepath.ToSlash(filepath.Clean(path))
	}
	return reviewContext{root: absolute, files: files, request: request, scope: scope, index: index}, nil
}

// normalizeReviewRequest defaults the phase and rejects a phase or scope that
// cannot be reviewed.
func normalizeReviewRequest(request ReviewRequest) (ReviewRequest, error) {
	switch request.Phase {
	case "":
		request.Phase = reviewPhaseImplementation
	case reviewPhasePlan, reviewPhaseImplementation:
	default:
		return request, fmt.Errorf("unknown review phase %q; use plan or implementation", request.Phase)
	}
	switch request.Scope.Kind {
	case "change":
		if request.Scope.ID == "" {
			return request, errors.New("review change ID is required")
		}
	case "specs":
		request.Scope.ID = "specs"
		if request.Phase == reviewPhasePlan {
			return request, errors.New("a plan review needs a change; use --change ID")
		}
	default:
		return request, fmt.Errorf("unknown review scope kind %q", request.Scope.Kind)
	}
	return request, nil
}

// reviewVerificationScope resolves a review scope to the verification scope
// whose saved files it reads.
func reviewVerificationScope(root string, files repoFiles, selected ReviewScope) (verificationScope, error) {
	config, err := readConfigFrom(files, root)
	if err != nil {
		return verificationScope{}, err
	}
	adapter, err := resolveBackend(config.Adapter)
	if err != nil {
		return verificationScope{}, err
	}
	targets, err := parseProjectTargets(config.Targets)
	if err != nil {
		return verificationScope{}, err
	}
	ui, err := parseUIConfig(config.UI, targets)
	if err != nil {
		return verificationScope{}, err
	}
	storage, err := parseArtifactStorage(config.ArtifactStorage)
	if err != nil {
		return verificationScope{}, err
	}
	// readConfigFrom has validated the registry.
	registry, _ := parseSourceRegistry(config.Sources, config.RequireSources)
	scope := verificationScope{
		backend: backendWithFiles(adapter, files), unannotated: config.UnannotatedSpecs, targets: targets, ui: ui,
		storage: storage, sources: registry,
	}
	if selected.Kind == "specs" {
		scope.currentSpecs = true
	} else {
		scope.changeID = selected.ID
	}
	return scope, nil
}

func validateReviewSelection(root string, index Index, selection ReviewSelection) error {
	if selection.RequirementID != "" && selection.ScenarioID != "" {
		return errors.New("review accepts one of --requirement or --scenario")
	}
	path, err := validatedReviewPath(root, index.SpecFiles, selection.Path)
	if err != nil {
		return err
	}
	if selection.RequirementID != "" {
		matches := countReviewRequirements(index.Requirements, selection.RequirementID, path)
		if matches != 1 {
			return fmt.Errorf(
				"review requirement %q has %d matches in the selected scope",
				selection.RequirementID,
				matches,
			)
		}
	}
	if selection.ScenarioID != "" {
		matches := countReviewScenarios(index.Scenarios, selection.ScenarioID, path)
		if matches != 1 {
			return fmt.Errorf("review scenario %q has %d matches in the selected scope", selection.ScenarioID, matches)
		}
	}
	return nil
}

func validatedReviewPath(root string, specFiles []IndexSpecFile, selected string) (string, error) {
	if selected == "" {
		return "", nil
	}
	path := filepath.ToSlash(filepath.Clean(selected))
	if filepath.IsAbs(selected) {
		relative, err := relativePath(root, selected)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("review path %q is outside the project", selected)
		}
		path = filepath.ToSlash(relative)
	}
	if path == ".." || strings.HasPrefix(path, "../") {
		return "", fmt.Errorf("review path %q is outside the project", selected)
	}
	for _, file := range specFiles {
		if reviewPathCovers(path, file.Path) {
			return path, nil
		}
	}
	return "", fmt.Errorf("review path %q is outside the selected scope", selected)
}

// isReviewFolder reports whether a selected review path names a capability
// folder relative to openspec/specs rather than a specification file.
func isReviewFolder(path string) bool {
	return path != "" && path != "." && !strings.HasPrefix(path, "openspec/") && !strings.HasSuffix(path, ".md")
}

// reviewPathCovers reports whether a selected path covers a specification
// file: the file itself, or, for a capability folder, every specification
// whose capability path is the folder or lies below it.
//
// @implements req.reviewservice.7c44baa8edac
func reviewPathCovers(selected, file string) bool {
	if selected == "" || selected == file {
		return true
	}
	if !isReviewFolder(selected) {
		return false
	}
	capability := capabilityOf(file)
	return capability == selected || strings.HasPrefix(capability, selected+"/")
}

func countReviewRequirements(requirements []IndexRequirement, id, path string) int {
	count := 0
	for _, requirement := range requirements {
		if requirement.ID == id && reviewPathCovers(path, requirement.Source.Path) {
			count++
		}
	}
	return count
}

func countReviewScenarios(scenarios []IndexScenario, id, path string) int {
	count := 0
	for _, scenario := range scenarios {
		if scenario.ID == id && reviewPathCovers(path, scenario.Source.Path) {
			count++
		}
	}
	return count
}

// finalizeReview binds the whole-scope review to its digest, projects human
// review, derives attention, and then applies the focused selection as a lens.
// Digests are computed before any human review is projected, so a recorded
// decision never changes the digest it was recorded against.
func finalizeReview(
	full ReviewSnapshotV1, selection ReviewSelection, record ReviewRecord,
	advisory func(ReviewSnapshotV1) *ReviewAdvisory,
) ReviewSnapshotV1 {
	full.Actions = reviewSnapshotActions(full)
	full.Status = aggregateReview(full)
	full.Digest = reviewSnapshotDigest(full)
	if advisory != nil {
		full.Advisory = advisory(full)
	}
	focusedDigest := full.Digest
	if selection != (ReviewSelection{}) {
		focusedDigest = reviewSnapshotDigest(focusReview(full, selection))
	}
	nested := collectNestedHumanReview(full, record)
	full.HumanReview = humanReviewFor(record, full.Phase, full.Scope, ReviewSelection{}, full.Digest)
	applyNestedHumanReview(&full, nested)
	items := deriveReviewAttention(full)
	focused := full
	if selection != (ReviewSelection{}) {
		focused = focusReview(full, selection)
		focused.Digest = focusedDigest
		focused.HumanReview = humanReviewFor(record, full.Phase, full.Scope, selection, focusedDigest)
		items = focusReviewAttention(items, full, selection)
	}
	focused.Status.HumanReview = focused.HumanReview.Status
	focused.Attention = items
	focused.AttentionTotal = len(items)
	return focused
}

// focusReview restricts a whole-scope review to one specification file,
// requirement, or scenario without composing anything anew.
func focusReview(full ReviewSnapshotV1, selection ReviewSelection) ReviewSnapshotV1 {
	focused := full
	focused.Selection = selection
	if full.Plan != nil {
		plan := focusReviewPlan(*full.Plan, selection)
		focused.Plan = &plan
	}
	if full.Implementation != nil {
		specifications := filterReviewSpecifications(full.Implementation.Specifications, selection)
		focused.Implementation = &ReviewImplementation{
			Specifications: specifications,
			ChangedFiles:   full.Implementation.ChangedFiles,
			DesignCoverage: focusDesignCoverage(full.Implementation.DesignCoverage, reviewedBehavior(specifications)),
		}
	}
	focused.SourceEntries = focusSourceEntries(focused)
	focused.Actions = reviewSnapshotActions(focused)
	focused.Status = aggregateReview(focused)
	return focused
}

func aggregateReview(snapshot ReviewSnapshotV1) ReviewAggregate {
	if snapshot.Plan != nil {
		return aggregatePlanReview(*snapshot.Plan)
	}
	return aggregateImplementationReview(snapshot.Implementation.Specifications)
}

func reviewSnapshotActions(snapshot ReviewSnapshotV1) []ReviewAction {
	actions := make([]ReviewAction, 0, 3)
	if snapshot.Implementation != nil {
		actions = append(actions, implementationRunActions(snapshot)...)
	}
	if pending := approvableEvidence(snapshot); len(pending) > 0 {
		actions = append(actions, ReviewAction{
			Kind: "approve-plan", Scope: snapshot.Scope, Selection: snapshot.Selection, EvidenceIDs: pending,
		})
	}
	return append(actions,
		ReviewAction{
			Kind: "record-review", Scope: snapshot.Scope, Selection: snapshot.Selection,
			Decisions: []string{"approved", "changes-requested"},
		},
	)
}

// approvableEvidence lists the pending or stale verification-plan entries of
// a snapshot, which an explicit plan approval may name.
func approvableEvidence(snapshot ReviewSnapshotV1) []string {
	pending := make([]string, 0)
	if snapshot.Plan != nil {
		for _, entry := range snapshot.Plan.Entries {
			if entry.Approval == "unapproved" || entry.Approval == "stale" {
				pending = append(pending, entry.EvidenceID)
			}
		}
		return pending
	}
	for _, evidence := range reviewEvidenceOf(snapshot) {
		if evidence.Approval == "unapproved" || evidence.Approval == "stale" {
			pending = append(pending, evidence.ID)
		}
	}
	return pending
}

// reviewEvidenceOf lists every evidence entry of an implementation snapshot in
// canonical order. It must not be called for a plan snapshot.
func reviewEvidenceOf(snapshot ReviewSnapshotV1) []ReviewEvidence {
	evidence := make([]ReviewEvidence, 0)
	for _, specification := range snapshot.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			for _, scenario := range requirement.Scenarios {
				evidence = append(evidence, scenario.Evidence...)
			}
		}
	}
	return evidence
}

// reviewDigestInput is exactly what a snapshot digest covers: the phase, the
// scope and selection, the repository input digest, and the reviewed body and
// states. The digest itself, the revision, the worktree state, attention,
// and human review are excluded, so recording a decision or committing it
// never invalidates the snapshot it was recorded against.
type reviewDigestInput struct {
	SchemaVersion  int                   `json:"schemaVersion"`
	Phase          string                `json:"phase"`
	Scope          ReviewScope           `json:"scope"`
	Selection      ReviewSelection       `json:"selection"`
	InputDigest    string                `json:"inputDigest"`
	Status         ReviewAggregate       `json:"status"`
	Plan           *ReviewPlan           `json:"plan"`
	Implementation *ReviewImplementation `json:"implementation"`
	SpecChanges    []ReviewSpecChange    `json:"specChanges,omitempty"`
	ChangeSources  []ReviewSourceRef     `json:"changeSources,omitempty"`
	SourceEntries  []SourceLockEntry     `json:"sourceEntries,omitempty"`
	Actions        []ReviewAction        `json:"actions"`
}

// reviewSnapshotDigest hashes the reviewed content of a snapshot. It must be
// called before human review is projected into the snapshot.
func reviewSnapshotDigest(snapshot ReviewSnapshotV1) string {
	status := snapshot.Status
	status.HumanReview = ""
	// Marshaling strings, integers, booleans, and slices of them cannot fail.
	plan, implementation := withoutSourceRanges(withoutOtherChanges(snapshot))
	content, _ := json.Marshal(reviewDigestInput{
		SchemaVersion: snapshot.SchemaVersion, Phase: snapshot.Phase, Scope: snapshot.Scope,
		Selection: snapshot.Selection, InputDigest: snapshot.Repository.InputDigest, Status: status,
		Plan: plan, Implementation: implementation, SpecChanges: snapshot.SpecChanges,
		ChangeSources: snapshot.ChangeSources, SourceEntries: snapshot.SourceEntries, Actions: snapshot.Actions,
	})
	return contentDigest(content)
}

// contentDigest is the sha256 digest of some bytes in Stele's prefixed form.
func contentDigest(content []byte) string {
	digest := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(digest[:])
}

func boundedReviewExcerpt(files repoFiles, root string, location IndexLocation) *ReviewExcerpt {
	_, excerpt := readReviewSource(files, root, location)
	return excerpt
}

// readReviewSource reads a linked source inside the project once, returning
// its bytes when they could be read and its bounded excerpt or the reason it
// is unavailable.
func readReviewSource(files repoFiles, root string, location IndexLocation) ([]byte, *ReviewExcerpt) {
	state := &ReviewExcerpt{DocumentState: "saved"}
	if location.Selector == nil {
		state.Availability, state.Reason = "unavailable", "unresolved declaration"
		return nil, state
	}
	absolute := filepath.Join(root, filepath.FromSlash(location.Path))
	relative, err := filepath.Rel(root, absolute)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		state.Availability, state.Reason = "unavailable", "outside project"
		return nil, state
	}
	content, err := files.readFile(absolute)
	if err != nil {
		state.Availability, state.Reason = "unavailable", "unreadable source"
		return nil, state
	}
	if !utf8.Valid(content) || strings.IndexByte(string(content), 0) >= 0 {
		state.Availability, state.Reason = "unavailable", "binary source"
		return content, state
	}
	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	start := location.Line
	start = max(start, 1)
	// Anchors point at the annotation. The immediately following declaration is
	// the readable focus and intentionally omits the annotation itself.
	if start <= len(lines) && strings.Contains(lines[start-1], "@") {
		start++
	}
	if start > len(lines) {
		state.Availability, state.Reason = "unavailable", "source line is unavailable"
		return content, state
	}
	end := min(len(lines), start+reviewExcerptLines-1)
	state.Availability = "available"
	state.Language = reviewLanguage(location.Path)
	state.StartLine, state.EndLine, state.FocusLine = start, end, start
	state.Text = strings.Join(lines[start-1:end], "\n")
	state.Truncated = end < len(lines)
	return content, state
}

func reviewLanguage(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".js", ".mjs", ".cjs":
		return "javascript"
	case ".ts", ".mts", ".cts":
		return "typescript"
	case ".tsx":
		return "tsx"
	case ".jsx":
		return "jsx"
	case ".py":
		return "python"
	case ".md":
		return "markdown"
	default:
		return strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	}
}

// CanonicalReviewJSON returns the exact stable bytes used by every adapter.
func CanonicalReviewJSON(snapshot ReviewSnapshotV1) ([]byte, error) {
	return MarshalDeterministic(snapshot)
}
