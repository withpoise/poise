package stele

import (
	"path/filepath"
	"strings"
)

// planArtifactPath is one planning artifact of a change and its kind.
type planArtifactPath struct {
	Kind string
	Path string
}

// ReviewPlan is the plan-phase body: every planning artifact and every
// proposed verification entry of a change, bound to one digest.
type ReviewPlan struct {
	MarkdownVersion int                     `json:"markdownVersion"`
	Artifacts       []ReviewPlanArtifact    `json:"artifacts"`
	Requirements    []ReviewPlanRequirement `json:"requirements"`
	Scenarios       []ReviewPlanScenario    `json:"scenarios"`
	Entries         []ReviewPlanEntry       `json:"entries"`
	// DesignCoverage is the plan-phase design coverage of the UI scopes,
	// only when the scope has a UI plan.
	DesignCoverage []UiDesignCoverage `json:"designCoverage,omitempty"`
}

// ReviewPlanRequirement is the structured form of one delta-spec requirement.
type ReviewPlanRequirement struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Source Source `json:"source"`
	// SourceRange is where the requirement's block is written; it is left
	// out of the digest.
	SourceRange *ReviewSourceRange   `json:"sourceRange,omitempty"`
	Links       []ReviewArtifactLink `json:"links,omitempty"`
	Scenarios   []ReviewPlanScenario `json:"scenarios"`
	// ReliesOn, ReliedOnBy, and Impact are as for an implementation review.
	ReliesOn   []IndexSpecLink    `json:"reliesOn,omitempty"`
	ReliedOnBy []IndexSpecLinkEnd `json:"reliedOnBy,omitempty"`
	Impact     []IndexSpecLinkEnd `json:"impact,omitempty"`
	// ReliesOnCapabilities is as for an implementation review.
	ReliesOnCapabilities []IndexCapabilityLink `json:"reliesOnCapabilities,omitempty"`
	// Sources are the requirement's own source references, absent when
	// empty.
	Sources []ReviewSourceRef `json:"sources,omitempty"`
	// Statement is the requirement's joint decision state, absent when its
	// scenarios are not planned as evidence.
	Statement *ReviewStatement `json:"statement,omitempty"`
}

// ReviewPlanArtifact is one planning artifact. Markdown prose is carried as
// text for restricted rendering; an absent artifact has no text or digest.
type ReviewPlanArtifact struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Presence string `json:"presence"`
	Format   string `json:"format,omitempty"`
	Digest   string `json:"digest,omitempty"`
	Text     string `json:"text,omitempty"`
}

// ReviewPlanScenario is one scenario of the change's delta specifications and
// the proposed evidence entries planned for it.
type ReviewPlanScenario struct {
	ID     string         `json:"id"`
	Title  string         `json:"title"`
	Text   string         `json:"text"`
	Steps  []ScenarioStep `json:"steps"`
	Source Source         `json:"source"`
	// SourceRange is where the scenario's block is written; it is left out
	// of the digest.
	SourceRange   *ReviewSourceRange `json:"sourceRange,omitempty"`
	RequirementID string             `json:"requirementId"`
	Path          string             `json:"path"`
	EvidenceIDs   []string           `json:"evidenceIds"`
	// Sources are the scenario's own source references, absent when empty.
	Sources []ReviewSourceRef `json:"sources,omitempty"`
}

// ReviewPlanEntry is one proposed verification entry. It is a suggestion
// until the verification-plan approval service records an explicit approval.
type ReviewPlanEntry struct {
	EvidenceID     string            `json:"evidenceId"`
	ScenarioID     string            `json:"scenarioId"`
	RequirementID  string            `json:"requirementId"`
	Path           string            `json:"path"`
	Target         string            `json:"target,omitempty"`
	Level          string            `json:"level"`
	Rationale      string            `json:"rationale"`
	Placement      string            `json:"placement,omitempty"`
	Approval       string            `json:"approval"`
	Suggestion     bool              `json:"suggestion"`
	ApprovalRecord *EvidenceApproval `json:"approvalRecord,omitempty"`
	// ApprovedAs is what the reviewer approved, for a stale entry whose
	// approval names a recorded decision.
	ApprovedAs *ReviewApprovedContent `json:"approvedAs,omitempty"`
}

// ReviewApprovedContent is the content of a plan entry as a recorded decision
// approved it: the entry's level, target, and rationale, and the
// whitespace-normalized wording of its scenario.
type ReviewApprovedContent struct {
	Decision     string `json:"decision"`
	Level        string `json:"level"`
	Target       string `json:"target,omitempty"`
	Rationale    string `json:"rationale"`
	ScenarioText string `json:"scenarioText"`
}

// composePlanReview composes the plan-phase review of a change: its proposal,
// delta specifications, design, tasks, and proposed verification entries. It
// reads no implementation, excerpt, or execution state.
//
// @implements req.reviewservice.09a8452b8e99
func composePlanReview(context reviewContext) (ReviewSnapshotV1, error) {
	var err error
	plan := &ReviewPlan{
		Artifacts: []ReviewPlanArtifact{}, Requirements: []ReviewPlanRequirement{},
		Scenarios: []ReviewPlanScenario{}, Entries: []ReviewPlanEntry{},
	}
	for _, artifact := range context.scope.spec().PlanArtifacts(context.root, context.scope) {
		item, artifactErr := reviewPlanArtifact(context, artifact)
		if err = artifactErr; err != nil {
			return ReviewSnapshotV1{}, err
		}
		plan.Artifacts = append(plan.Artifacts, item)
	}
	linkagePlan, _ := loadScopePlan(context.root, context.scope)
	links := reviewRequirementLinks(context)
	byRequirement := make(map[string][]ReviewPlanScenario, len(context.index.Requirements))
	for _, scenario := range context.index.Scenarios {
		planned := ReviewPlanScenario{
			ID: scenario.ID, Title: scenario.Title, RequirementID: scenario.Requirement,
			Text: scenario.Text, Steps: append([]ScenarioStep{}, scenario.Steps...), Source: scenario.Source,
			Path: scenario.Source.Path, EvidenceIDs: []string{},
			SourceRange: sourceRangeOf(scenario.Source, scenario.endLine),
		}
		for _, evidence := range scenario.Evidence {
			entry, found := planEntryByID(linkagePlan.Evidence[scenario.ID], evidence.ID)
			if !found {
				continue
			}
			planned.EvidenceIDs = append(planned.EvidenceIDs, evidence.ID)
			item := ReviewPlanEntry{
				EvidenceID: evidence.ID, ScenarioID: scenario.ID, RequirementID: scenario.Requirement,
				Path: scenario.Source.Path, Target: entry.Target, Level: entry.Level, Rationale: entry.Rationale,
				Placement: entry.Placement, Approval: evidence.Approval,
				Suggestion: evidence.Approval != "approved", ApprovalRecord: presentedApproval(entry.Approval),
			}
			if evidence.Approval == "stale" {
				// An unreadable log leaves the entry without its earlier content;
				// approving through the log reports it.
				item.ApprovedAs, _ = approvedContentOf(context.files,
					filepath.Join(context.root, filepath.FromSlash(linkagePlan.Source)), entry)
			}
			plan.Entries = append(plan.Entries, item)
		}
		plan.Scenarios = append(plan.Scenarios, planned)
		byRequirement[scenario.Requirement] = append(byRequirement[scenario.Requirement], planned)
	}
	records := planStatementRecords(context, linkagePlan)
	for _, requirement := range context.index.Requirements {
		item := ReviewPlanRequirement{
			ID: requirement.ID, Title: requirement.Title, Text: requirement.Text, Source: requirement.Source,
			SourceRange: sourceRangeOf(requirement.Source, requirement.endLine),
			Links:       links[requirement.ID], Scenarios: byRequirement[requirement.ID],
			ReliesOn: requirement.ReliesOn, ReliedOnBy: requirement.ReliedOnBy, Impact: requirement.impact,
			ReliesOnCapabilities: requirement.ReliesOnCapabilities,
		}
		if requirement.statement != "" {
			item.Statement = reviewStatement(requirement.statement, requirementEntries(plan.Entries, requirement.ID),
				records[requirement.ID])
		}
		plan.Requirements = append(plan.Requirements, item)
	}
	if plan.DesignCoverage, err = reviewDesignCoverage(context, reviewPhasePlan); err != nil {
		return ReviewSnapshotV1{}, err
	}
	plan.MarkdownVersion = markdownVersionOf(planMarkdown(plan)...)
	return ReviewSnapshotV1{
		SchemaVersion: reviewSnapshotSchemaVersion, Phase: reviewPhasePlan,
		Scope: context.request.Scope, Plan: plan,
	}, nil
}

// reviewDesignCoverage composes the design coverage of the selected UI scopes
// of a review's scope for a phase, in plan scope order, or nil without a UI
// plan. It reads stored files only.
//
// @implements req.designcoverage.c9cfcfe19184
func reviewDesignCoverage(context reviewContext, phase string) ([]UiDesignCoverage, error) {
	parsed, err := parseScopeSpecs(context.root, context.scope)
	linkage, _ := loadScopePlan(context.root, context.scope)
	var model *uiModel
	if err == nil {
		model, err = loadUIModel(uiLoadInput{root: context.root, scope: context.scope, parsed: parsed, plan: linkage})
	}
	if err != nil || model == nil {
		return nil, err
	}
	coverage := make([]UiDesignCoverage, 0)
	for _, state := range model.selectedScopes() {
		coverage = append(coverage, designCoverage(state, model.config, phase, nil))
	}
	return coverage, nil
}

// reviewPlanArtifact reads one planning artifact, or marks it absent.
func reviewPlanArtifact(context reviewContext, artifact planArtifactPath) (ReviewPlanArtifact, error) {
	relative, err := relativePath(context.root, artifact.Path)
	if err != nil {
		return ReviewPlanArtifact{}, err
	}
	item := ReviewPlanArtifact{Kind: artifact.Kind, Path: filepath.ToSlash(relative), Presence: "absent"}
	if !context.files.isFile(artifact.Path) {
		return item, nil
	}
	content, err := context.files.readFile(artifact.Path)
	if err != nil {
		return ReviewPlanArtifact{}, err
	}
	item.Presence, item.Digest = "present", contentDigest(content)
	if strings.EqualFold(filepath.Ext(artifact.Path), ".md") {
		item.Format, item.Text = "markdown", strings.ReplaceAll(string(content), "\r\n", "\n")
	} else {
		item.Format = "json"
	}
	return item, nil
}

// planStatementRecords reads the joint decisions of the approval log beside a
// change's v2 plan. An unreadable log reads as no decisions; approving
// through the log reports it.
func planStatementRecords(context reviewContext, linkagePlan LinkagePlan) map[string][]statementRecord {
	if linkagePlan.Source == "" || linkagePlan.SchemaVersion != evidencePlanVersion {
		return map[string][]statementRecord{}
	}
	log, _ := readApprovalLog(context.files,
		approvalLogPath(filepath.Join(context.root, filepath.FromSlash(linkagePlan.Source))))
	return statementRecords(log)
}

// requirementEntries are the plan review entries of one requirement.
func requirementEntries(entries []ReviewPlanEntry, requirementID string) []ReviewPlanEntry {
	result := make([]ReviewPlanEntry, 0)
	for _, entry := range entries {
		if entry.RequirementID == requirementID {
			result = append(result, entry)
		}
	}
	return result
}

func planEntryByID(entries []EvidenceEntry, id string) (EvidenceEntry, bool) {
	for _, entry := range entries {
		if entry.ID == id {
			return entry, true
		}
	}
	return EvidenceEntry{}, false
}

func aggregatePlanReview(plan ReviewPlan) ReviewAggregate {
	approvals := make([]string, 0, len(plan.Entries))
	for _, entry := range plan.Entries {
		approvals = append(approvals, entry.Approval)
	}
	return ReviewAggregate{
		PlanApproval: aggregatePlanApproval(approvals),
		Linkage:      "not-applicable", Execution: "not-applicable", HumanReview: "not-reviewed",
	}
}

// focusReviewPlan keeps every artifact of the bundle and restricts scenarios
// and entries to the selection.
func focusReviewPlan(plan ReviewPlan, selection ReviewSelection) ReviewPlan {
	focused := ReviewPlan{
		MarkdownVersion: plan.MarkdownVersion, Artifacts: plan.Artifacts,
		Requirements: []ReviewPlanRequirement{}, Scenarios: []ReviewPlanScenario{}, Entries: []ReviewPlanEntry{},
	}
	for _, scenario := range plan.Scenarios {
		if selectionIncludes(selection, scenario.Path, scenario.RequirementID, scenario.ID) {
			focused.Scenarios = append(focused.Scenarios, scenario)
		}
	}
	for _, requirement := range plan.Requirements {
		if !selectionIncludes(selection, requirement.Source.Path, requirement.ID, "") &&
			selection.ScenarioID == "" {
			continue
		}
		item := requirement
		item.Scenarios = []ReviewPlanScenario{}
		for _, scenario := range requirement.Scenarios {
			if selectionIncludes(selection, scenario.Path, requirement.ID, scenario.ID) {
				item.Scenarios = append(item.Scenarios, scenario)
			}
		}
		if selection.ScenarioID == "" || len(item.Scenarios) > 0 {
			focused.Requirements = append(focused.Requirements, item)
		}
	}
	for _, entry := range plan.Entries {
		if selectionIncludes(selection, entry.Path, entry.RequirementID, entry.ScenarioID) {
			focused.Entries = append(focused.Entries, entry)
		}
	}
	selected := make(map[string]bool)
	for _, requirement := range focused.Requirements {
		selected[requirement.ID] = true
	}
	for _, scenario := range focused.Scenarios {
		selected[scenario.ID] = true
	}
	focused.DesignCoverage = focusDesignCoverage(plan.DesignCoverage, selected)
	return focused
}

// focusDesignCoverage keeps the coverage of the UI scopes that link selected
// behavior, or nil when the whole review has none.
//
// @implements req.designcoverage.c9cfcfe19184
func focusDesignCoverage(coverage []UiDesignCoverage, selected map[string]bool) []UiDesignCoverage {
	if coverage == nil {
		return nil
	}
	focused := make([]UiDesignCoverage, 0)
	for _, scope := range coverage {
		for _, id := range scope.Behavior {
			if selected[id] {
				focused = append(focused, scope)
				break
			}
		}
	}
	return focused
}

// selectionIncludes reports whether an item of a specification file,
// requirement, and scenario lies within a focused selection.
func selectionIncludes(selection ReviewSelection, path, requirementID, scenarioID string) bool {
	return reviewPathCovers(selection.Path, path) &&
		(selection.RequirementID == "" || selection.RequirementID == requirementID) &&
		(selection.ScenarioID == "" || selection.ScenarioID == scenarioID)
}
