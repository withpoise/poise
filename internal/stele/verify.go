package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

var marshalJSON = json.MarshalIndent

// reportSchemaVersion 2.1 adds separate linkage, execution, and overall verdicts.
const reportSchemaVersion = "2.1"

func readJSON(path string, target any) bool {
	return readJSONFrom(diskFiles{}, path, target)
}

// readJSONFrom reads a JSON file through the repository files.
func readJSONFrom(repo repoFiles, path string, target any) bool {
	content, err := repo.readFile(path)
	if err != nil {
		return false
	}
	return json.Unmarshal(content, target) == nil
}

func plannedTarget(value string) (string, string) {
	path, selector, found := strings.Cut(value, "#")
	if !found {
		return value, ""
	}
	return path, selector
}

func matchesPlanned(anchor Anchor, value string) bool {
	path, selector := plannedTarget(value)
	return anchor.Path == path && anchor.Selector != nil && *anchor.Selector == selector
}

// gitState is the current revision and whether the repository has
// uncommitted changes. Event and request files, which no digest or verdict
// reads, never count as changes. A project inside a larger repository is
// judged by Git's own list of paths, made relative to the project, so the
// same working tree always gives the same answer.
//
// @implements req.agentevents.0a0f3e2936ba
func gitState(root string) (string, bool) {
	return gitStateFrom(diskFiles{}, root)
}

// gitStateFrom is gitState over the files of a composition, which ask Git
// once.
func gitStateFrom(files repoFiles, root string) (string, bool) {
	return gitStateWithUntracked(files, root, "all")
}

// gitStateWithUntracked lets execution provenance ignore unrelated untracked files.
func gitStateWithUntracked(files repoFiles, root, untracked string) (string, bool) {
	revisionBytes, ok := repoGit(files, root, "rev-parse", "HEAD", "--show-prefix")
	if !ok {
		return "uncommitted", true
	}
	revision, prefix, _ := strings.Cut(string(revisionBytes), "\n")
	statusBytes, statusOK := repoGit(
		files, root, "status", "--porcelain=v1", "-z", "--untracked-files="+untracked, "--no-renames",
	)
	return strings.TrimSpace(revision), !statusOK || hasUncommittedPaths(statusBytes, strings.TrimSpace(prefix))
}

// hasUncommittedPaths reports whether Git's null-separated status lists a
// path that is not an event or request file of a change. The project's
// prefix inside its repository is removed first, so a nested project's
// files are judged like a root project's.
func hasUncommittedPaths(status []byte, prefix string) bool {
	for entry := range bytes.SplitSeq(status, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		path := ""
		if len(entry) > 3 {
			path = strings.TrimPrefix(filepath.ToSlash(string(entry[3:])), prefix)
		}
		if path == "" || !isEventPath(path) {
			return true
		}
	}
	return false
}

type linkageValidationInput struct {
	DiscoveryHints map[string]string
	Mode           string
	Parsed         ParsedSpecs
	Anchors        []Anchor
	// FlowInvalid holds the anchors with a malformed step, which Anchors
	// leaves out.
	FlowInvalid []Anchor
	Plan        LinkagePlan
	Declared    map[string]bool
	// Removed holds the identities the change removes, and Retired, for the
	// current specifications, the identities only archived changes declare.
	Removed map[string]removedIdentity
	Retired map[string]bool
	// Targets is the project's target registry, and Selection the --target
	// selection.
	Targets   *projectTargets
	Selection targetSelection
	// NestedPaths are the configured paths that lie inside nested Stele
	// projects.
	NestedPaths []Diagnostic
}

type reportBuildInput struct {
	Root        string
	ChangeID    string
	Mode        string
	InputDigest string
	// Freshness is why stored executions are stale.
	Freshness   inputFreshness
	Parsed      ParsedSpecs
	Anchors     []Anchor
	Plan        LinkagePlan
	Diagnostics []Diagnostic
	Evidence    *Evidence
	// Revision and Dirty describe the repository state the report covers.
	Revision string
	Dirty    bool
	// Targets and Selection are as for linkage validation.
	Targets   *projectTargets
	Selection targetSelection
	// UI is the scope's UI verification, nil without a UI plan.
	UI *uiModel
}

type reportContribution struct {
	LinkedRequirement bool
	LinkedScenarios   int
	PassedScenarios   int
	ExecutionOutcomes []string
}

// verifyRequest selects the scope, stage, and output of a verification.
type verifyRequest struct {
	root       string
	scope      verificationScope
	mode       string
	reportPath string
	// evidence, when set, replaces the stored evidence file.
	evidence *Evidence
}

// defaultEvidencePath is where test runs store evidence and verification reads it.
const defaultEvidencePath = "artifacts/test-results.json"

// @implements req.verify.1d6031f2d3dd
func RunVerification(root, changeID, mode, reportPath string) (Report, error) {
	return verifyScope(verifyRequest{root: root, scope: changeScope(changeID), mode: mode, reportPath: reportPath})
}

func verifyScope(request verifyRequest) (Report, error) {
	input, err := loadVerifyInput(request)
	if err != nil {
		return Report{}, err
	}
	report := verifyLoaded(input)
	if err := projectReportReview(request.root, request.scope, &report); err != nil {
		return Report{}, err
	}
	if request.reportPath != "" {
		absolute := resolveWithin(request.root, request.reportPath)
		if err := writeJSON(absolute, report); err != nil {
			return Report{}, err
		}
	}
	return report, nil
}

// verifyInput is everything one scope's verification reads, loaded from the
// repository files, so the check itself does no I/O.
type verifyInput struct {
	pathSelected map[string]bool
	pathDeclared map[string]bool
	linkage      linkageValidationInput
	root         string
	changeID     string
	inputDigest  string
	evidence     *Evidence
	freshness    inputFreshness
	revision     string
	dirty        bool
	// ui is the scope's UI verification, nil without a UI plan.
	ui *uiModel
}

// sharedVerifyInput is the part of a verification input that every scope of
// a repository shares.
type sharedVerifyInput struct {
	anchors     []Anchor
	flowInvalid []Anchor
	declared    map[string]bool
	retired     map[string]bool
	inputDigest string
	evidence    *Evidence
	// inputs computes input sets over the saved files, and freshness is why
	// the stored executions are stale.
	inputs    *inputContext
	freshness inputFreshness
	// languageErrors are the files the language server could not analyze.
	languageErrors []Diagnostic
	// nestedPaths are the configured paths inside nested Stele projects.
	nestedPaths []Diagnostic
}

// loadVerifyInput reads what verifyLoaded checks for one scope: the scope's
// specifications and plan, the anchors, the declared identities, the input
// digest, the stored evidence unless the request carries evidence, and the
// repository revision.
func loadVerifyInput(request verifyRequest) (verifyInput, error) {
	if err := requireScopeSpecs(request.root, request.scope); err != nil {
		return verifyInput{}, err
	}
	shared, err := loadSharedVerifyInput(request.root, request.scope, request.scope.files())
	if err != nil {
		return verifyInput{}, err
	}
	if request.evidence != nil {
		shared.evidence = request.evidence
		if shared.freshness, err = shared.inputs.judge(request.evidence); err != nil {
			return verifyInput{}, err
		}
	}
	input, err := scopeVerifyInput(request.root, request.scope, request.mode, shared)
	if err != nil {
		return verifyInput{}, err
	}
	input.revision, input.dirty = gitState(request.root)
	return input, nil
}

// loadSharedVerifyInput reads the anchors, declared identities, and stored
// evidence through the scope's repository files, and the input digest through
// saved, the files tests run against.
func loadSharedVerifyInput(root string, scope verificationScope, saved repoFiles) (sharedVerifyInput, error) {
	files := scope.files()
	scan, err := analyzeLanguages(files, root)
	if err != nil {
		return sharedVerifyInput{}, err
	}
	anchors := scan.behavioral
	declared, retired, err := scope.spec().DeclaredIdentities(root)
	if err != nil {
		return sharedVerifyInput{}, err
	}
	inputs, err := sharedInputContext(saved, root)
	if err != nil {
		return sharedVerifyInput{}, err
	}
	shared := sharedVerifyInput{
		anchors: resolvableAnchors(anchors), flowInvalid: flowInvalidAnchors(anchors), declared: declared,
		retired: retired, inputDigest: inputs.repositorySet().Digest, languageErrors: scan.fileErrors,
		inputs: inputs, nestedPaths: nestedPathDiagnostics(files, root),
	}
	shared.evidence = sharedEvidence(files, root)
	shared.freshness, err = sharedJudgment(saved, root, inputs, shared.evidence)
	return shared, err
}

// scopeVerifyInput reads one scope's specifications, removed behavior, and
// plan, and combines them with the shared input.
// @implements req.verificationscope.2739c432dc09
func scopeVerifyInput(root string, scope verificationScope, mode string, shared sharedVerifyInput) (verifyInput,
	error,
) {
	parsed, err := parseScopeSpecs(root, scope)
	if err != nil {
		return verifyInput{}, err
	}
	retired := shared.retired
	if !scope.currentSpecs {
		retired = nil
	}
	removed, removedDiagnostics := removedBehavior(root, scope, parsed)
	parsed.Diagnostics = append(parsed.Diagnostics, removedDiagnostics...)
	plan, planDiagnostics := loadScopePlan(root, scope)
	parsed.Diagnostics = append(parsed.Diagnostics, planDiagnostics...)
	ui, err := loadUIModel(uiLoadInput{
		root: root, scope: scope, parsed: parsed, plan: plan, removed: removed, declared: shared.declared,
	})
	if err != nil {
		return verifyInput{}, err
	}
	var selected map[string]bool
	if len(scope.paths) > 0 {
		selected, err = scope.pathIdentities(root)
		if err != nil {
			return verifyInput{}, err
		}
	}
	return verifyInput{
		pathSelected: selected, pathDeclared: shared.declared,
		ui: ui,
		linkage: linkageValidationInput{
			Mode:           mode,
			Parsed:         parsed,
			Anchors:        shared.anchors,
			FlowInvalid:    shared.flowInvalid,
			Plan:           plan,
			Declared:       shared.declared,
			Removed:        removed,
			Retired:        retired,
			Targets:        scope.targets,
			Selection:      scope.selected,
			NestedPaths:    shared.nestedPaths,
			DiscoveryHints: evidenceDiscoveryHints(scope.files(), root, mode, plan, shared.anchors),
		},
		root:        root,
		changeID:    scope.changeID,
		inputDigest: shared.inputDigest,
		evidence:    shared.evidence,
		freshness:   shared.freshness,
	}, nil
}

// verifyLoaded checks a loaded scope and builds its report. It does no I/O.
func verifyLoaded(input verifyInput) Report {
	diagnostics := validateLinkage(input.linkage)
	if input.ui != nil {
		diagnostics = append(diagnostics, input.ui.linkageDiagnostics(input.linkage.Mode)...)
		sort.Slice(diagnostics, func(i, j int) bool {
			return diagnosticKey(diagnostics[i]) < diagnosticKey(diagnostics[j])
		})
	}
	if input.pathSelected != nil {
		diagnostics = pathDiagnostics(diagnostics, input.pathDeclared, input.pathSelected)
	}
	return buildReport(reportBuildInput{
		UI:          input.ui,
		Root:        input.root,
		ChangeID:    input.changeID,
		Mode:        input.linkage.Mode,
		InputDigest: input.inputDigest,
		Freshness:   input.freshness,
		Parsed:      input.linkage.Parsed,
		Anchors:     input.linkage.Anchors,
		Plan:        input.linkage.Plan,
		Diagnostics: diagnostics,
		Evidence:    input.evidence,
		Revision:    input.revision,
		Dirty:       input.dirty,
		Targets:     input.linkage.Targets,
		Selection:   input.linkage.Selection,
	})
}

func validateLinkage(input linkageValidationInput) []Diagnostic {
	diagnostics := append([]Diagnostic{}, input.Parsed.Diagnostics...)
	known := knownIdentities(input.Parsed)
	diagnostics = append(diagnostics, anchorDiagnostics(input.Mode, input.Anchors, known, input.Declared)...)
	diagnostics = append(diagnostics, flowInvalidDiagnostics(input.FlowInvalid)...)
	diagnostics = append(diagnostics, input.NestedPaths...)
	diagnostics = append(diagnostics, anchorTargetDiagnostics(input, known)...)
	if input.Mode == "implementation" {
		diagnostics = append(diagnostics, removedAnchorDiagnostics(input.Anchors, input.Removed)...)
	}
	diagnostics = append(diagnostics, retiredAnchorDiagnostics(input.Anchors, input.Retired)...)
	diagnostics = append(diagnostics, removedPlanDiagnostics(input.Plan, input.Removed)...)
	diagnostics = append(diagnostics, unknownPlanDiagnostics(input.Plan, scenarioIdentities(input.Parsed),
		input.Removed, input.Plan.Source)...)
	for _, requirement := range input.Parsed.Requirements {
		if !input.Selection.appliesTo(requirement.Targeted, requirement.Targets) {
			continue
		}
		diagnostics = append(diagnostics, requirementLinkDiagnostics(input, requirement)...)
		diagnostics = append(diagnostics, targetImplementationDiagnostics(input, requirement)...)
		for _, scenario := range requirement.Scenarios {
			if !input.Selection.appliesTo(scenario.Targeted, scenario.Targets) {
				continue
			}
			if input.Plan.usesEvidence(scenario.ID) {
				diagnostics = append(diagnostics, evidenceDiagnostics(input, scenario)...)
				continue
			}
			diagnostics = append(diagnostics, scenarioLinkDiagnostics(input, scenario)...)
		}
	}
	sort.Slice(diagnostics, func(i, j int) bool {
		return diagnosticKey(diagnostics[i]) < diagnosticKey(diagnostics[j])
	})
	return diagnostics
}

func knownIdentities(parsed ParsedSpecs) map[string]bool {
	known := make(map[string]bool)
	for _, requirement := range parsed.Requirements {
		if requirement.ID != "" {
			known[requirement.ID] = true
		}
		for _, scenario := range requirement.Scenarios {
			if scenario.ID != "" {
				known[scenario.ID] = true
			}
		}
	}
	return known
}

func scenarioIdentities(parsed ParsedSpecs) map[string]bool {
	scenarios := make(map[string]bool)
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			scenarios[scenario.ID] = true
		}
	}
	return scenarios
}

func anchorDiagnostics(mode string, anchors []Anchor, known, declared map[string]bool) []Diagnostic {
	diagnostics := make([]Diagnostic, 0)
	for _, anchor := range anchors {
		if !known[anchor.ID] && declared[anchor.ID] {
			// The identity belongs to another change or to the current specifications.
			continue
		}
		if !known[anchor.ID] {
			diagnostics = append(diagnostics, diagnostic(
				"ANCHOR_DANGLING",
				"error",
				fmt.Sprintf("%s names undeclared identity %s.", anchor.Annotation, anchor.ID),
				anchor.Path,
				anchor.Line,
				anchor.ID,
			))
		}
		if (anchor.Annotation == "implements") != strings.HasPrefix(anchor.ID, "req.") {
			diagnostics = append(diagnostics, diagnostic(
				"ANCHOR_KIND",
				"error",
				fmt.Sprintf("%s cannot target %s.", anchor.Annotation, anchor.ID),
				anchor.Path,
				anchor.Line,
				anchor.ID,
			))
		}
		if mode == "implementation" && known[anchor.ID] && anchor.Selector == nil {
			diagnostics = append(diagnostics, diagnostic(
				"ANCHOR_TARGET_MISSING",
				"error",
				fmt.Sprintf("%s %s is not attached to a nearby compatible declaration.", anchor.Annotation, anchor.ID),
				anchor.Path,
				anchor.Line,
				anchor.ID,
			))
		}
	}
	return diagnostics
}

// flowInvalidAnchors returns the anchors with a malformed implementation step.
func flowInvalidAnchors(anchors []Anchor) []Anchor {
	result := make([]Anchor, 0)
	for _, anchor := range anchors {
		if !anchor.resolvable() {
			result = append(result, anchor)
		}
	}
	return result
}

// flowInvalidDiagnostics reports every anchor with a malformed implementation
// step at its own location. The anchor links nothing, so it never satisfies a
// requirement.
//
// @implements req.implementationflow.5d7322a38baf.2 Report a malformed step instead of linking it
func flowInvalidDiagnostics(anchors []Anchor) []Diagnostic {
	diagnostics := make([]Diagnostic, 0, len(anchors))
	for _, anchor := range anchors {
		diagnostics = append(diagnostics, diagnostic(
			"ANCHOR_FLOW_INVALID",
			"error",
			fmt.Sprintf("@implements %s has a malformed step suffix; a step is a positive number without a "+
				"leading zero, such as %s.2.", anchor.flowInvalid, anchor.ID),
			anchor.Path,
			anchor.Line,
			anchor.ID,
		))
	}
	return diagnostics
}

func requirementLinkDiagnostics(input linkageValidationInput, requirement Requirement) []Diagnostic {
	links := anchorsFor(input.Anchors, requirement.ID, "code")
	planned := input.Plan.Requirements[requirement.ID]
	evidencePlan := input.Plan.requirementUsesEvidence(requirement)
	if input.Mode == "proposal" {
		if planned == "" && !evidencePlan {
			return []Diagnostic{diagnostic(
				"PLAN_CODE_MISSING",
				"error",
				fmt.Sprintf("No planned code target for %s.", requirement.ID),
				requirement.Source.Path,
				requirement.Source.Line,
				requirement.ID,
			)}
		}
		return nil
	}
	if len(links) == 0 {
		return []Diagnostic{diagnostic(
			"LINK_CODE_MISSING",
			"error",
			fmt.Sprintf("No code anchor resolves for %s.", requirement.ID),
			requirement.Source.Path,
			requirement.Source.Line,
			requirement.ID,
		)}
	}
	if planned != "" && !anyPlannedMatch(links, planned) {
		return []Diagnostic{diagnostic(
			"LINK_TARGET_MISMATCH",
			"error",
			fmt.Sprintf("%s does not resolve to planned target %s.", requirement.ID, planned),
			requirement.Source.Path,
			requirement.Source.Line,
			requirement.ID,
		)}
	}
	return nil
}

func scenarioLinkDiagnostics(input linkageValidationInput, scenario Scenario) []Diagnostic {
	links := anchorsFor(input.Anchors, scenario.ID, "test")
	planned := input.Plan.Scenarios[scenario.ID]
	if input.Mode == "proposal" {
		if planned == "" {
			return []Diagnostic{diagnostic(
				"PLAN_TEST_MISSING",
				"error",
				fmt.Sprintf("No planned test target for %s.", scenario.ID),
				scenario.Source.Path,
				scenario.Source.Line,
				scenario.ID,
			)}
		}
		return nil
	}
	if len(links) == 0 {
		return []Diagnostic{diagnostic(
			"LINK_TEST_MISSING",
			"error",
			fmt.Sprintf("No test anchor resolves for %s.", scenario.ID),
			scenario.Source.Path,
			scenario.Source.Line,
			scenario.ID,
		)}
	}
	if planned != "" && !anyPlannedMatch(links, planned) {
		return []Diagnostic{diagnostic(
			"LINK_TARGET_MISMATCH",
			"error",
			fmt.Sprintf("%s does not resolve to planned target %s.", scenario.ID, planned),
			scenario.Source.Path,
			scenario.Source.Line,
			scenario.ID,
		)}
	}
	return nil
}

func anchorsFor(anchors []Anchor, identity, kind string) []Anchor {
	result := make([]Anchor, 0)
	for _, anchor := range anchors {
		if anchor.ID == identity && anchor.Kind == kind {
			result = append(result, anchor)
		}
	}
	return result
}

func anyPlannedMatch(anchors []Anchor, planned string) bool {
	for _, anchor := range anchors {
		if matchesPlanned(anchor, planned) {
			return true
		}
	}
	return false
}

func BuildReport(
	root string,
	changeID string,
	mode string,
	inputDigest string,
	parsed ParsedSpecs,
	anchors []Anchor,
	plan LinkagePlan,
	diagnostics []Diagnostic,
	evidence *Evidence,
) Report {
	revision, dirty := gitState(root)
	return buildReport(reportBuildInput{
		Root:        root,
		ChangeID:    changeID,
		Mode:        mode,
		InputDigest: inputDigest,
		Freshness:   digestFreshness(evidence, inputDigest),
		Parsed:      parsed,
		Anchors:     anchors,
		Plan:        plan,
		Diagnostics: diagnostics,
		Evidence:    evidence,
		Revision:    revision,
		Dirty:       dirty,
	})
}

func buildReport(input reportBuildInput) Report {
	outcomes := evidenceOutcomes(input.Evidence, input.Freshness)
	report := initialReport(input, input.Revision, input.Dirty)
	report.Summary.Errors, report.Summary.Warnings, report.Verdict = diagnosticSummary(input.Diagnostics)
	report.Stages.Proposal.Status, report.Stages.Linkage.Status = stageSummary(
		input.Parsed.Diagnostics,
		input.Mode,
		report.Summary.Errors,
	)

	matrix := input.matrixInput()
	if input.Selection.active() {
		report.SelectedTargets = append([]string{}, input.Selection...)
	}
	executionOutcomes := make([]string, 0)
	for _, requirement := range input.Parsed.Requirements {
		if !input.Selection.appliesTo(requirement.Targeted, requirement.Targets) {
			continue
		}
		requirementReport, contribution := buildRequirementReport(input, requirement, outcomes, matrix)
		report.Requirements = append(report.Requirements, requirementReport)
		if contribution.LinkedRequirement {
			report.Summary.LinkedRequirements++
		}
		report.Summary.LinkedScenarios += contribution.LinkedScenarios
		report.Summary.PassedScenarios += contribution.PassedScenarios
		executionOutcomes = append(executionOutcomes, contribution.ExecutionOutcomes...)
	}
	report.Summary.Requirements = len(report.Requirements)
	report.Summary.Scenarios = len(executionOutcomes)
	report.Stages.Execution.Status = aggregateExecution(executionOutcomes)
	report.Verdicts = reportVerdicts(input.Mode, report.Verdict, report.Stages.Execution.Status)
	report.Verdict = report.Verdicts.Overall
	if report.matrix = buildTargetMatrix(matrix); report.matrix != nil {
		report.Targets = targetVerdicts(matrix, report.matrix, input.Mode, input.Diagnostics)
	}
	if input.UI != nil {
		foldUIReport(&report, input.UI, input.Mode)
	}
	return report
}

// matrixInput is the matrix view of a report's input.
func (input reportBuildInput) matrixInput() matrixInput {
	return matrixInput{
		parsed: input.Parsed, plan: input.Plan, anchors: input.Anchors,
		executions: indexExecutions(input.Evidence), freshness: input.Freshness,
		targets: input.Targets, selection: input.Selection,
	}
}

// reportVerdicts keeps linkage and execution apart and derives the overall
// verdict: the proposal stage follows linkage; otherwise a linkage or
// execution failure fails, missing or stale evidence is incomplete, and only
// passing linkage with passing execution passes.
//
// @implements req.verify.27a52b8cfbd6
func reportVerdicts(mode, linkage, execution string) ReportVerdicts {
	verdicts := ReportVerdicts{Linkage: linkage, Execution: execution}
	switch {
	case mode == "proposal":
		verdicts.Overall = linkage
	case linkage == "fail" || execution == "failed":
		verdicts.Overall = "fail"
	case execution == "passed":
		verdicts.Overall = "pass"
	default:
		verdicts.Overall = "incomplete"
	}
	return verdicts
}

// evidenceOutcomes decides each stored scenario's outcome now: every
// scenario of a stale file is stale; otherwise the worst of its recorded
// outcome when not run and its executions' outcomes, an execution whose
// inputs changed counting as stale.
func evidenceOutcomes(evidence *Evidence, freshness inputFreshness) map[string]string {
	outcomes := make(map[string]string)
	if evidence == nil {
		return outcomes
	}
	executions := make(map[string][]TestExecution)
	for _, execution := range evidence.Executions {
		for _, id := range execution.ScenarioIDs {
			executions[id] = append(executions[id], execution)
		}
	}
	for _, scenario := range evidence.Scenarios {
		switch {
		case freshness.file != nil:
			outcomes[scenario.ID] = "stale"
		case len(executions[scenario.ID]) == 0:
			outcomes[scenario.ID] = scenario.Outcome
		default:
			outcome := choose(scenario.Outcome == "not-run", "not-run", "")
			for _, execution := range executions[scenario.ID] {
				current := choose(execution.Outcome == "passed", "passed", "failed")
				if freshness.stale(execution) {
					current = "stale"
				}
				if outcomeRank[current] > outcomeRank[outcome] {
					outcome = current
				}
			}
			outcomes[scenario.ID] = outcome
		}
	}
	return outcomes
}

func initialReport(input reportBuildInput, revision string, dirty bool) Report {
	report := Report{
		SchemaVersion: reportSchemaVersion,
		Complete:      true,
		Requirements:  []RequirementReport{},
		Diagnostics:   input.Diagnostics,
	}
	report.Verifier.Name = "stele"
	report.Verifier.Version = Version
	report.OpenSpec.Version = OpenSpecVersion
	report.OpenSpec.ChangeID = input.ChangeID
	report.Mode = input.Mode
	report.Repository.Revision = revision
	report.Repository.Dirty = dirty
	report.Repository.InputDigest = input.InputDigest
	report.freshness = input.Freshness
	report.Stages.Review.Status = "not-reviewed"
	report.Stages.Review.ReviewedRevision = nil
	if input.Evidence != nil {
		value := input.Evidence.TestedRevision
		report.Stages.Execution.TestedRevision = &value
	}
	return report
}

func diagnosticSummary(diagnostics []Diagnostic) (int, int, string) {
	errors := 0
	warnings := 0
	for _, item := range diagnostics {
		switch item.Severity {
		case "error":
			errors++
		case "warning":
			warnings++
		}
	}
	if errors > 0 {
		return errors, warnings, "fail"
	}
	return errors, warnings, "pass"
}

func buildRequirementReport(
	input reportBuildInput,
	requirement Requirement,
	outcomes map[string]string,
	matrix matrixInput,
) (RequirementReport, reportContribution) {
	codeAnchors := anchorsFor(input.Anchors, requirement.ID, "code")
	codeLinks, linkage := linksForMode(input.Mode, "code", codeAnchors, input.Plan.Requirements[requirement.ID])
	if input.Mode == "proposal" && input.Plan.requirementUsesEvidence(requirement) {
		// A v2 plan does not list requirements; their anchors are checked later.
		linkage = "planned"
	}
	report := RequirementReport{
		ID:        requirement.ID,
		Title:     requirement.Title,
		Status:    "proposed",
		Source:    requirement.Source,
		CodeLinks: codeLinks,
		Linkage:   linkage,
		Scenarios: []ScenarioReport{},
	}
	contribution := reportContribution{LinkedRequirement: linkageComplete(linkage), ExecutionOutcomes: []string{}}
	for _, scenario := range requirement.Scenarios {
		if !input.Selection.appliesTo(scenario.Targeted, scenario.Targets) {
			continue
		}
		scenarioReport, outcome := buildScenarioReport(input, scenario, outcomes, matrix)
		report.Scenarios = append(report.Scenarios, scenarioReport)
		if linkageComplete(scenarioReport.Linkage) {
			contribution.LinkedScenarios++
		}
		if outcome == "passed" {
			contribution.PassedScenarios++
		}
		contribution.ExecutionOutcomes = append(contribution.ExecutionOutcomes, outcome)
	}
	return report, contribution
}

func buildScenarioReport(
	input reportBuildInput,
	scenario Scenario,
	outcomes map[string]string,
	matrix matrixInput,
) (ScenarioReport, string) {
	testAnchors := anchorsFor(input.Anchors, scenario.ID, "test")
	testLinks, linkage := linksForMode(input.Mode, "test", testAnchors, input.Plan.Scenarios[scenario.ID])
	var evidence []PlannedEvidence
	if input.Plan.usesEvidence(scenario.ID) {
		entries := input.Plan.Evidence[scenario.ID]
		testLinks, linkage = evidenceLinks(input.Mode, testAnchors, entries, input.Selection)
		evidence = plannedEvidence(scenario, entries, input.Selection)
	}
	outcome := outcomes[scenario.ID]
	if scenario.Targeted && input.Selection.active() && input.Evidence != nil {
		outcome = selectedScenarioOutcome(matrix, scenario)
	}
	if outcome == "" {
		outcome = "not-run"
	}
	return ScenarioReport{
		ID:        scenario.ID,
		Title:     scenario.Title,
		Source:    scenario.Source,
		TestLinks: testLinks,
		Linkage:   linkage,
		Execution: scenarioExecutionState(input, scenario.ID, outcome),
		Evidence:  evidence,
	}, outcome
}

// scenarioExecutionState is a scenario's execution state, and for a stale
// one the reasons of its stale executions, or of the stale evidence file.
//
// @implements req.execution.1940e05730f9 Give the reason of a stale scenario in the report
func scenarioExecutionState(input reportBuildInput, scenarioID, outcome string) ExecutionState {
	state := executionState(outcome)
	if state.State != "stale" || input.Evidence == nil {
		return state
	}
	reasons := make([]*StaleReason, 0)
	for _, execution := range input.Evidence.Executions {
		if slices.Contains(execution.ScenarioIDs, scenarioID) {
			reasons = append(reasons, input.Freshness.reason(execution))
		}
	}
	if state.Reason = mergeStaleReasons(reasons); state.Reason == nil {
		state.Reason = input.Freshness.file
	}
	return state
}

func linksForMode(mode, kind string, anchors []Anchor, planned string) ([]Link, string) {
	if mode == "proposal" {
		var target *string
		linkage := "missing"
		if planned != "" {
			value := planned
			target = &value
			linkage = "planned"
		}
		return []Link{{Kind: kind, State: "planned", Target: target}}, linkage
	}

	links := make([]Link, 0, len(anchors))
	for _, anchor := range anchors {
		links = append(links, resolvedLink(anchor))
	}
	if len(links) == 0 {
		return links, "missing"
	}
	return links, "linked"
}

func linkageComplete(linkage string) bool {
	return linkage == "linked" || linkage == "planned"
}

func executionState(outcome string) ExecutionState {
	state := "executed"
	switch outcome {
	case "not-run":
		state = "not-run"
	case "stale":
		state = "stale"
	}
	return ExecutionState{State: state, Outcome: outcome}
}

func stageSummary(proposalDiagnostics []Diagnostic, mode string, errors int) (string, string) {
	proposalStatus := "pass"
	if proposalErrors, _, _ := diagnosticSummary(proposalDiagnostics); proposalErrors > 0 {
		proposalStatus = "fail"
	}
	switch {
	case errors > 0:
		return proposalStatus, "fail"
	case mode == "proposal":
		return proposalStatus, "planned"
	default:
		return proposalStatus, "pass"
	}
}

func resolvedLink(anchor Anchor) Link {
	return Link{
		ID:              anchor.ID,
		Annotation:      anchor.Annotation,
		Kind:            anchor.Kind,
		Path:            anchor.Path,
		Line:            anchor.Line,
		Selector:        anchor.Selector,
		DeclarationLine: anchor.DeclarationLine,
		State:           "resolved",
		EvidenceID:      anchor.EvidenceID,
		Level:           anchor.Level,
		EvidenceTarget:  anchor.Target,
		Step:            anchor.Step,
		Description:     anchor.Description,
	}
}

func aggregateExecution(outcomes []string) string {
	if len(outcomes) > 0 && every(outcomes, "passed") {
		return "passed"
	}
	if contains(outcomes, "failed") {
		return "failed"
	}
	if contains(outcomes, "stale") {
		return "stale"
	}
	return "not-run"
}

func every(values []string, target string) bool {
	for _, value := range values {
		if value != target {
			return false
		}
	}
	return true
}

func resolveWithin(root, value string) string {
	if filepath.IsAbs(value) {
		return value
	}
	return filepath.Join(root, value)
}

// writeJSON writes a value's deterministic JSON atomically: to a temporary
// file in the same directory, then renamed over the target, so a reader such
// as the language server never sees a partly written file.
func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	content, err := MarshalDeterministic(value)
	if err != nil {
		return err
	}
	return writeFileAtomic(path, content)
}

var (
	createTemporaryFile = os.CreateTemp
	renameFile          = os.Rename
)

// writeFileAtomic replaces a file's content in one rename. On any failure the
// previous file stays intact and the temporary file is removed.
func writeFileAtomic(path string, content []byte) error {
	temporary, err := createTemporaryFile(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := temporary.Name()
	_, writeErr := temporary.Write(content)
	closeErr := temporary.Close()
	err = errors.Join(writeErr, closeErr, os.Chmod(name, 0o644))
	if err == nil {
		err = renameFile(name, path)
	}
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}

// @implements req.verify.aa9f017c4cb4
func MarshalDeterministic(value any) ([]byte, error) {
	content, err := marshalJSON(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(content, '\n'), nil
}
