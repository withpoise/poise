package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

const projectSnapshotSchemaVersion = 1

// ProjectIdentity names the project without its absolute location, which
// differs per machine.
type ProjectIdentity struct {
	Name string `json:"name"`
}

// ProjectSelection is the page a project snapshot presents: the complete
// snapshot when empty, the outline, or a set of capabilities.
type ProjectSelection struct {
	Outline      bool     `json:"outline,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

// ProjectScenario is a review scenario with its declared and applicable
// targets.
type ProjectScenario struct {
	ReviewScenario
	DeclaredTargets   json.RawMessage `json:"declaredTargets,omitempty"`
	ApplicableTargets []string        `json:"applicableTargets,omitempty"`
}

// ProjectRequirement is a review requirement with its declared and
// applicable targets and its scenarios.
type ProjectRequirement struct {
	ReviewRequirement
	DeclaredTargets   json.RawMessage   `json:"declaredTargets,omitempty"`
	ApplicableTargets []string          `json:"applicableTargets,omitempty"`
	Scenarios         []ProjectScenario `json:"scenarios"`
}

// ProjectExecutionCounts counts scenarios by their aggregate execution.
type ProjectExecutionCounts struct {
	Passed int `json:"passed"`
	Failed int `json:"failed"`
	Stale  int `json:"stale"`
	NotRun int `json:"notRun"`
}

// ProjectCapabilityCounts counts a capability's requirements and scenarios.
type ProjectCapabilityCounts struct {
	Requirements int                    `json:"requirements"`
	Scenarios    int                    `json:"scenarios"`
	Execution    ProjectExecutionCounts `json:"execution"`
}

// ProjectCapability is one current specification: a chapter of the book.
// Requirements is absent when the capability is shown as outline.
type ProjectCapability struct {
	ID           string                  `json:"id"`
	Path         string                  `json:"path"`
	Purpose      string                  `json:"purpose"`
	Changes      []string                `json:"changes"`
	Counts       ProjectCapabilityCounts `json:"counts"`
	HumanReview  HumanReviewState        `json:"humanReview"`
	Requirements *[]ProjectRequirement   `json:"requirements,omitempty"`
	// ReliedOnBy lists the requirements whose capability links resolve to
	// this capability, on every page; absent when empty.
	ReliedOnBy []IndexSpecLinkEnd `json:"reliedOnBy,omitempty"`
}

// ProjectUiScope summarizes one UI verification scope of a project scope.
type ProjectUiScope struct {
	Scope    ReviewScope `json:"scope"`
	ID       string      `json:"id"`
	Kind     string      `json:"kind"`
	Title    string      `json:"title,omitempty"`
	Target   string      `json:"target,omitempty"`
	Links    UiLinks     `json:"links"`
	Approval string      `json:"approval"`
	Members  int         `json:"members"`
	Verdict  string      `json:"verdict,omitempty"`
	// DesignCoverage is the count of the scope's design coverage cells by
	// state, when its inventory has been discovered.
	DesignCoverage *UiCoverageCounts `json:"designCoverage,omitempty"`
}

// ProjectUi is the visual lens of a project: its UI verification scopes.
type ProjectUi struct {
	Scopes []ProjectUiScope `json:"scopes"`
}

// ProjectAttentionItem is one reason to look at part of a project, labelled
// with the project scope it belongs to.
type ProjectAttentionItem struct {
	Scope  ReviewScope  `json:"scope"`
	Class  string       `json:"class"`
	Code   string       `json:"code"`
	Reason string       `json:"reason"`
	Target ReviewTarget `json:"target"`
}

// ProjectSnapshotV1 is the canonical, transport-neutral view of a whole
// project: its current specifications as a book and its active changes with
// their lifecycle stages.
//
// @implements req.projectsnapshot.3c595956a7a6
type ProjectSnapshotV1 struct {
	SchemaVersion int `json:"schemaVersion"`
	// MarkdownVersion is the restricted Markdown version of the snapshot's
	// Markdown fields, present only as 2; every page carries the complete
	// snapshot's version.
	MarkdownVersion int                    `json:"markdownVersion,omitempty"`
	Project         ProjectIdentity        `json:"project"`
	Revision        string                 `json:"revision,omitempty"`
	Repository      ReviewRepository       `json:"repository"`
	Digest          string                 `json:"digest"`
	Selection       ProjectSelection       `json:"selection"`
	Capabilities    []ProjectCapability    `json:"capabilities"`
	Folders         []ProjectFolder        `json:"folders,omitempty"`
	Changes         []ProjectChange        `json:"changes"`
	Attention       []ProjectAttentionItem `json:"attention"`
	AttentionTotal  int                    `json:"attentionTotal"`
	UI              *ProjectUi             `json:"ui,omitempty"`
	// SourceCoverage lists, per configured source, the locators the project
	// references; only in the complete snapshot of a project with references.
	SourceCoverage []ProjectSourceCoverage `json:"sourceCoverage,omitempty"`
}

// ProjectRequest selects the page of a project snapshot.
type ProjectRequest struct {
	Outline      bool
	Capabilities []string
	files        repoFiles
}

// projectComposition is the saved state every scope of a project snapshot
// is composed from.
type projectComposition struct {
	root   string
	files  repoFiles
	base   verificationScope
	record ReviewRecord
	shared *sharedVerifyInput
	// relying collects the requirements of every composed scope whose
	// capability links resolve to a current capability or planned folder.
	relying map[string][]IndexSpecLinkEnd
	// dependencies lists the links from the requirements of every composed
	// scope to the capabilities they rely on, for the app map's shared domain.
	dependencies []appMapDependency
	// specsReport is the report of the current specifications, kept when the
	// app map loads its scopes.
	specsReport *Report
}

// loadProjectVerifyInput loads what every scope's verification shares.
var loadProjectVerifyInput = loadSharedVerifyInput

// ComposeProjectSnapshot composes the project snapshot of saved repository
// state and then presents the requested page of it.
func ComposeProjectSnapshot(root string, request ProjectRequest) (ProjectSnapshotV1, error) {
	selection, err := normalizeProjectSelection(request)
	if err != nil {
		return ProjectSnapshotV1{}, err
	}
	snapshot, err := composeCompleteProject(root, request.files)
	if err != nil {
		return ProjectSnapshotV1{}, err
	}
	return pageProjectSnapshot(snapshot, selection)
}

// composeCompleteProject composes the complete project snapshot, before any
// page of it is presented, from the files it reads.
func composeCompleteProject(root string, source repoFiles) (ProjectSnapshotV1, error) {
	composition, err := newProjectComposition(root, source)
	if err != nil {
		return ProjectSnapshotV1{}, err
	}
	snapshot, err := composition.compose()
	if err != nil {
		return ProjectSnapshotV1{}, err
	}
	revision, dirty := gitStateFrom(composition.files, composition.root)
	if revision != "uncommitted" {
		snapshot.Revision = revision
	}
	snapshot.Repository.Dirty = dirty
	return snapshot, nil
}

// newProjectComposition prepares the saved state a project's composers read:
// the absolute root, its files (the disk without any), the current
// specifications' verification scope, and the review record.
func newProjectComposition(root string, files repoFiles) (*projectComposition, error) {
	absolute, err := absolutePath(root)
	if err != nil {
		return nil, err
	}
	files = compositionFiles(files)
	base, err := reviewVerificationScope(absolute, files, ReviewScope{Kind: "specs", ID: "specs"})
	if err != nil {
		return nil, err
	}
	record, err := newLocalReviewRecordStore(files, absolute).Read()
	if err != nil {
		return nil, err
	}
	return &projectComposition{root: absolute, files: files, base: base, record: record}, nil
}

func normalizeProjectSelection(request ProjectRequest) (ProjectSelection, error) {
	if request.Outline && len(request.Capabilities) > 0 {
		return ProjectSelection{}, errors.New("--outline cannot be combined with --capability")
	}
	capabilities := slices.Clone(request.Capabilities)
	slices.Sort(capabilities)
	return ProjectSelection{Outline: request.Outline, Capabilities: slices.Compact(capabilities)}, nil
}

// compose builds the complete snapshot and its digest.
func (composition *projectComposition) compose() (ProjectSnapshotV1, error) {
	inputDigest, err := computeInputDigest(composition.files, composition.root)
	if err != nil {
		return ProjectSnapshotV1{}, err
	}
	snapshot := ProjectSnapshotV1{
		SchemaVersion: projectSnapshotSchemaVersion, Project: ProjectIdentity{Name: filepath.Base(composition.root)},
		Repository: ReviewRepository{InputDigest: inputDigest}, Capabilities: []ProjectCapability{},
		Changes: []ProjectChange{}, Attention: []ProjectAttentionItem{},
	}
	changeIDs := composition.base.spec().Changes(composition.root)
	slices.Sort(changeIDs)
	modifying := map[string][]string{}
	for _, id := range changeIDs {
		for _, capability := range composition.changeCapabilities(id) {
			modifying[capability] = append(modifying[capability], id)
		}
	}
	var attention []ProjectAttentionItem
	var uiScopes []ProjectUiScope
	if len(composition.base.spec().SpecFiles(composition.root, composition.base)) > 0 {
		capabilities, items, specsUI, err := composition.capabilities(modifying)
		if err != nil {
			return ProjectSnapshotV1{}, err
		}
		snapshot.Capabilities, attention, uiScopes = capabilities, items, specsUI
	}
	for _, id := range changeIDs {
		change, items, changeUI, err := composition.change(id)
		if err != nil {
			return ProjectSnapshotV1{}, err
		}
		snapshot.Changes = append(snapshot.Changes, change)
		attention = append(attention, items...)
		uiScopes = append(uiScopes, changeUI...)
	}
	attachProjectDependencies(&snapshot, loadChangeGraph(composition.root, composition.base))
	snapshot.Folders = projectFolders(composition.files, composition.root)
	attachCapabilityLinks(&snapshot, composition.relying)
	attachFolderChanges(&snapshot)
	snapshot.SourceCoverage = projectSourceCoverage(composition.root, composition.base)
	snapshot.Attention, snapshot.AttentionTotal = orderProjectAttention(attention)
	if len(uiScopes) > 0 {
		snapshot.UI = &ProjectUi{Scopes: uiScopes}
	}
	snapshot.MarkdownVersion = declaredMarkdownVersion(projectMarkdown(snapshot)...)
	snapshot.Digest = projectSnapshotDigest(snapshot)
	return snapshot, nil
}

// changeCapabilities lists the capabilities a change's delta specifications
// modify, in order.
func (composition *projectComposition) changeCapabilities(id string) []string {
	scope := composition.base
	scope.currentSpecs, scope.changeID = false, id
	capabilities := make([]string, 0)
	for _, file := range scope.spec().SpecFiles(composition.root, scope) {
		capabilities = append(capabilities, capabilityOf(repositoryPath(composition.root, file)))
	}
	slices.Sort(capabilities)
	return slices.Compact(capabilities)
}

// scopeReview composes the whole-scope implementation review exactly as
// ComposeReviewSnapshot does, so its digest and human review state are the
// ones a reviewer sees, and keeps the loaded context.
func (composition *projectComposition) scopeReview(scope ReviewScope) (ReviewSnapshotV1, reviewContext, error) {
	context, err := loadReviewContext(composition.root, ReviewRequest{Scope: scope, files: composition.files})
	if err != nil {
		return ReviewSnapshotV1{}, reviewContext{}, err
	}
	full, err := composeImplementationReview(context)
	if err != nil {
		return ReviewSnapshotV1{}, reviewContext{}, err
	}
	if composition.relying == nil {
		composition.relying = make(map[string][]IndexSpecLinkEnd)
	}
	projectCapabilityLinks(context.index, composition.relying)
	composition.dependencies = append(composition.dependencies, projectDependencies(context.index)...)
	full.SpecChanges = reviewSpecChanges(context)
	attachReviewSources(&full, context)
	return finalizeReview(full, ReviewSelection{}, composition.record, nil), context, nil
}

// report verifies one scope at the implementation stage from stored
// evidence. The input every scope shares is loaded once; a failure to load
// it affects every scope and is returned as fatal.
func (composition *projectComposition) report(scope verificationScope) (Report, bool, error) {
	input, fatal, err := composition.verifyInput(scope)
	if err != nil {
		return Report{}, fatal, err
	}
	return verifyLoaded(input), false, nil
}

// verifyInput loads one scope's implementation-stage verification input from
// stored evidence, with the input every scope shares loaded once.
func (composition *projectComposition) verifyInput(scope verificationScope) (verifyInput, bool, error) {
	if composition.shared == nil {
		shared, err := loadProjectVerifyInput(composition.root, scope, scope.files())
		if err != nil {
			return verifyInput{}, true, err
		}
		composition.shared = &shared
	}
	input, err := scopeVerifyInput(composition.root, scope, "implementation", *composition.shared)
	return input, false, err
}

// capabilities composes the book of the current specifications, their
// attention, and their UI scopes.
func (composition *projectComposition) capabilities(
	modifying map[string][]string,
) ([]ProjectCapability, []ProjectAttentionItem, []ProjectUiScope, error) {
	specs := ReviewScope{Kind: "specs", ID: "specs"}
	review, context, err := composition.scopeReview(specs)
	if err != nil {
		return nil, nil, nil, err
	}
	var uiScopes []ProjectUiScope
	if len(context.index.UiScopes) > 0 {
		report, _, err := composition.report(context.scope)
		if err != nil {
			return nil, nil, nil, err
		}
		uiScopes = projectUiScopes(specs, context.index.UiScopes, report)
	}
	reviewed := make(map[string]ReviewSpecification, len(review.Implementation.Specifications))
	for _, specification := range review.Implementation.Specifications {
		reviewed[specification.Path] = specification
	}
	capabilities := make([]ProjectCapability, 0, len(context.index.SpecFiles))
	for _, file := range context.index.SpecFiles {
		id := capabilityOf(file.Path)
		capability := ProjectCapability{
			ID: id, Path: file.Path, Purpose: specificationPurpose(composition.files, composition.root, file.Path),
			Changes:     append([]string{}, modifying[id]...),
			HumanReview: HumanReviewState{Status: "not-reviewed"},
		}
		requirements := make([]ProjectRequirement, 0)
		if specification, found := reviewed[file.Path]; found {
			capability.HumanReview = currentHumanReview(specification.HumanReview)
			requirements = projectRequirements(specification.Requirements, context.index)
		}
		capability.Counts = capabilityCounts(requirements)
		capability.Requirements = &requirements
		capabilities = append(capabilities, capability)
	}
	items := make([]ProjectAttentionItem, 0, len(review.Attention))
	for _, item := range review.Attention {
		if item.Code == "human-review-pending" && item.Target.Kind == "specs" {
			continue
		}
		items = append(items, ProjectAttentionItem{
			Scope: specs, Class: item.Class, Code: item.Code, Reason: item.Reason, Target: item.Target,
		})
	}
	return capabilities, items, uiScopes, nil
}

// specificationPurpose is the text of a specification's Purpose section.
func specificationPurpose(files repoFiles, root, path string) string {
	// The index has just parsed the file, so an unreadable file only leaves
	// the purpose empty.
	content, _ := files.readFile(filepath.Join(root, filepath.FromSlash(path)))
	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	purpose := make([]string, 0)
	inside := false
	for _, line := range lines {
		heading := strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ")
		switch {
		case heading && strings.TrimSpace(strings.TrimPrefix(line, "## ")) == "Purpose":
			inside = true
		case heading:
			inside = false
		case inside:
			purpose = append(purpose, line)
		}
	}
	return strings.TrimSpace(strings.Join(purpose, "\n"))
}

// currentHumanReview keeps only the current decision of a human review.
func currentHumanReview(state HumanReviewState) HumanReviewState {
	state.History = nil
	return state
}

// projectRequirements strips a review's requirements to their bounded form:
// no excerpts, no decision history, no actions, and no source ranges, which
// belong to the scope's review snapshot, and adds each item's targets.
func projectRequirements(requirements []ReviewRequirement, index Index) []ProjectRequirement {
	targets := targetsByItem(index)
	projected := make([]ProjectRequirement, 0, len(requirements))
	for _, requirement := range requirements {
		item := ProjectRequirement{Scenarios: make([]ProjectScenario, 0, len(requirement.Scenarios))}
		for _, scenario := range requirement.Scenarios {
			stripped := ProjectScenario{ReviewScenario: scenario}
			stripped.HumanReview = currentHumanReview(scenario.HumanReview)
			stripped.Actions, stripped.SourceRange = []ReviewAction{}, nil
			stripped.Evidence = make([]ReviewEvidence, 0, len(scenario.Evidence))
			for _, evidence := range scenario.Evidence {
				evidence.Tests = boundedSources(evidence.Tests)
				evidence.Actions = []ReviewAction{}
				stripped.Evidence = append(stripped.Evidence, evidence)
			}
			found := targets[scenario.ID+"\x00"+scenario.Source.Path]
			stripped.DeclaredTargets, stripped.ApplicableTargets = found.declared, found.applicable
			item.Scenarios = append(item.Scenarios, stripped)
		}
		requirement.Scenarios = nil
		requirement.Implementations = boundedSources(requirement.Implementations)
		requirement.HumanReview = currentHumanReview(requirement.HumanReview)
		requirement.SourceRange = nil
		item.ReviewRequirement = requirement
		found := targets[requirement.ID+"\x00"+requirement.Source.Path]
		item.DeclaredTargets, item.ApplicableTargets = found.declared, found.applicable
		projected = append(projected, item)
	}
	return projected
}

func boundedSources(sources []ReviewSource) []ReviewSource {
	bounded := make([]ReviewSource, 0, len(sources))
	for _, source := range sources {
		source.Excerpt = nil
		bounded = append(bounded, source)
	}
	return bounded
}

// itemTargets is the declared and applicable targets of one indexed item.
type itemTargets struct {
	declared   json.RawMessage
	applicable []string
}

// targetsByItem maps each indexed requirement and scenario, by ID and
// source path, to its targets.
func targetsByItem(index Index) map[string]itemTargets {
	targets := make(map[string]itemTargets, len(index.Requirements)+len(index.Scenarios))
	for _, item := range index.Requirements {
		targets[item.ID+"\x00"+item.Source.Path] = itemTargets{item.DeclaredTargets, item.ApplicableTargets}
	}
	for _, item := range index.Scenarios {
		targets[item.ID+"\x00"+item.Source.Path] = itemTargets{item.DeclaredTargets, item.ApplicableTargets}
	}
	return targets
}

func capabilityCounts(requirements []ProjectRequirement) ProjectCapabilityCounts {
	counts := ProjectCapabilityCounts{Requirements: len(requirements)}
	for _, requirement := range requirements {
		for _, scenario := range requirement.Scenarios {
			counts.Scenarios++
			switch scenario.Execution {
			case "passed":
				counts.Execution.Passed++
			case "failed":
				counts.Execution.Failed++
			case "stale":
				counts.Execution.Stale++
			default:
				counts.Execution.NotRun++
			}
		}
	}
	return counts
}

// projectUiScopes summarizes the UI scopes of one project scope with the
// capture verdict its report gives each.
//
// @implements req.projectsnapshot.cee6d4c9301c
func projectUiScopes(scope ReviewScope, indexed []IndexUiScope, report Report) []ProjectUiScope {
	verdicts := map[string]string{}
	coverage := map[string]*UiCoverageCounts{}
	if report.UI != nil {
		for _, item := range report.UI.Scopes {
			verdicts[item.ID] = item.Verdict
			if item.DesignCoverage != nil {
				coverage[item.ID] = item.DesignCoverage.Counts
			}
		}
	}
	summaries := make([]ProjectUiScope, 0, len(indexed))
	for _, item := range indexed {
		summaries = append(summaries, ProjectUiScope{
			Scope: scope, ID: item.ID, Kind: item.Kind, Title: item.Title, Target: item.Target, Links: item.Links,
			Approval: item.Approval, Members: item.Members, Verdict: verdicts[item.ID],
			DesignCoverage: coverage[item.ID],
		})
	}
	return summaries
}

// projectSnapshotDigest hashes the complete snapshot without the digest,
// the revision, the worktree state, and the page selection, so every page
// of one repository state carries the same digest.
func projectSnapshotDigest(snapshot ProjectSnapshotV1) string {
	snapshot.Digest, snapshot.Revision, snapshot.Repository.Dirty = "", "", false
	snapshot.Selection = ProjectSelection{}
	// The snapshot holds only strings, numbers, booleans, and raw JSON that
	// was itself marshaled, so marshaling cannot fail.
	content, _ := json.Marshal(snapshot)
	return contentDigest(content)
}

// pageProjectSnapshot presents the selected page of a complete snapshot: the
// outline leaves out every capability's requirements, and a capability
// selection leaves out those of the others. Both leave out the README text
// of folders.
//
// @implements req.projectsnapshot.8d8ca1f3b27f
func pageProjectSnapshot(snapshot ProjectSnapshotV1, selection ProjectSelection) (ProjectSnapshotV1, error) {
	known := make([]string, 0, len(snapshot.Capabilities))
	for _, capability := range snapshot.Capabilities {
		known = append(known, capability.ID)
	}
	for _, id := range selection.Capabilities {
		if !contains(known, id) {
			return ProjectSnapshotV1{}, fmt.Errorf("capability %q is not a current capability in openspec/specs", id)
		}
	}
	snapshot.Selection = selection
	if !selection.Outline && len(selection.Capabilities) == 0 {
		return snapshot, nil
	}
	capabilities := make([]ProjectCapability, 0, len(snapshot.Capabilities))
	for _, capability := range snapshot.Capabilities {
		if !contains(selection.Capabilities, capability.ID) {
			capability.Requirements = nil
		}
		capabilities = append(capabilities, capability)
	}
	snapshot.Capabilities = capabilities
	snapshot.Folders = withoutReadmeText(snapshot.Folders)
	snapshot.SourceCoverage = nil
	return snapshot, nil
}

// CanonicalProjectJSON returns the exact stable bytes every adapter uses.
func CanonicalProjectJSON(snapshot ProjectSnapshotV1) ([]byte, error) {
	return MarshalDeterministic(snapshot)
}
