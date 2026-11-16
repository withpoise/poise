package stele

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// reviewRuns is the stored execution evidence an implementation review reads:
// each exact test's last run, the revision and inputs of the latest run, the
// repository inputs current now, and each test source as it was at the latest
// run's revision.
type reviewRuns struct {
	executions map[testGroupKey]TestExecution
	inputSets  map[string]InputSet
	// revision and latestInput are the revision and digest of the evidence
	// file's latest run, for executions recorded before they carried their
	// own revision.
	revision    string
	latestInput string
	freshness   inputFreshness
	files       repoFiles
	root        string
	// atRevision holds test sources as they were at the revision a test ran
	// at, by revision and path.
	atRevision map[string][]byte
	// plan holds the scope's planned evidence entries by scenario, the only
	// source of their rationale and approval record.
	plan map[string][]EvidenceEntry
}

// composeImplementationReview composes the whole-scope implementation review:
// implementation owned by requirements, evidence owned by scenarios.
func composeImplementationReview(context reviewContext) (ReviewSnapshotV1, error) {
	inputDigest := context.index.reviewedDigest
	runs := reviewRuns{
		executions: map[testGroupKey]TestExecution{}, files: context.files, root: context.root,
		freshness: context.index.freshness,
	}
	var evidence Evidence
	if readJSONFrom(context.files, filepath.Join(context.root, defaultEvidencePath), &evidence) {
		runs.latestInput = evidence.InputDigest
		runs.inputSets = setsByDigest(evidence.InputSets)
		if evidence.TestedRevision != "uncommitted" {
			runs.revision = evidence.TestedRevision
		}
		for _, execution := range evidence.Executions {
			if execution.InputDigest == "" {
				execution.InputDigest = evidence.InputDigest
			}
			runs.executions[executionKey(execution)] = execution
		}
	}
	runs.atRevision = testSourcesAtRevision(runs, context.index.Scenarios)
	linkagePlan, _ := loadScopePlan(context.root, context.scope)
	runs.plan = linkagePlan.Evidence
	scenarios := make(map[string]IndexScenario, len(context.index.Scenarios))
	for _, scenario := range context.index.Scenarios {
		scenarios[scenario.ID] = scenario
	}
	links := reviewRequirementLinks(context)
	specifications := make([]ReviewSpecification, 0, len(context.index.SpecFiles))
	for _, file := range context.index.SpecFiles {
		specification := ReviewSpecification{Path: file.Path, Requirements: []ReviewRequirement{}}
		for _, requirement := range context.index.Requirements {
			if requirement.Source.Path == file.Path {
				linksForRequirement := links[requirement.ID]
				specification.Requirements = append(specification.Requirements,
					composeReviewRequirement(runs, context.request.Scope, requirement, scenarios, linksForRequirement))
			}
		}
		if len(specification.Requirements) > 0 {
			specifications = append(specifications, specification)
		}
	}
	coverage, err := reviewDesignCoverage(context, reviewPhaseImplementation)
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	return ReviewSnapshotV1{
		SchemaVersion: reviewSnapshotSchemaVersion, Phase: reviewPhaseImplementation,
		MarkdownVersion: declaredMarkdownVersion(implementationMarkdown(specifications)...),
		Scope:           context.request.Scope, Repository: ReviewRepository{InputDigest: inputDigest},
		Implementation: &ReviewImplementation{
			Specifications: specifications,
			ChangedFiles:   reviewChangedFiles(context.files, context.root, context.request.Scope),
			DesignCoverage: coverage,
		},
	}, nil
}

// reviewedBehavior lists every requirement and scenario of specifications.
func reviewedBehavior(specifications []ReviewSpecification) map[string]bool {
	behavior := make(map[string]bool)
	for _, specification := range specifications {
		for _, requirement := range specification.Requirements {
			behavior[requirement.ID] = true
			for _, scenario := range requirement.Scenarios {
				behavior[scenario.ID] = true
			}
		}
	}
	return behavior
}

func composeReviewRequirement(
	runs reviewRuns,
	scope ReviewScope,
	requirement IndexRequirement,
	scenarios map[string]IndexScenario,
	links []ReviewArtifactLink,
) ReviewRequirement {
	item := ReviewRequirement{
		ID: requirement.ID, Title: requirement.Title, Text: requirement.Text, Source: requirement.Source, Links: links,
		SourceRange:        sourceRangeOf(requirement.Source, requirement.endLine),
		Implementations:    make([]ReviewSource, 0, len(requirement.Implementations)),
		ImplementationFlow: requirement.ImplementationFlow,
		Scenarios:          []ReviewScenario{},
		ReliesOn:           requirement.ReliesOn, ReliedOnBy: requirement.ReliedOnBy, Impact: requirement.impact,
		ReliesOnCapabilities: requirement.ReliesOnCapabilities,
	}
	for _, location := range requirement.Implementations {
		source := reviewSourceAt(runs, location)
		source.Summary = implementationSummary(location)
		item.Implementations = append(item.Implementations, source)
	}
	item.Linkage = choose(reviewSourcesResolved(item.Implementations), "linked", "missing")
	for _, id := range requirement.Scenarios {
		if scenario, found := scenarios[id]; found {
			item.Scenarios = append(item.Scenarios, composeReviewScenario(runs, scope, scenario))
		}
	}
	return item
}

func composeReviewScenario(runs reviewRuns, scope ReviewScope, scenario IndexScenario) ReviewScenario {
	item := ReviewScenario{
		ID: scenario.ID, Title: scenario.Title, Text: scenario.Text,
		Steps:  append([]ScenarioStep{}, scenario.Steps...),
		Source: scenario.Source, Evidence: []ReviewEvidence{}, Actions: []ReviewAction{},
		SourceRange: sourceRangeOf(scenario.Source, scenario.endLine),
	}
	executions := make([]string, 0, len(scenario.Evidence))
	linked := len(scenario.Evidence) > 0
	for _, planned := range scenario.Evidence {
		evidence := composeReviewEvidence(runs, scope, scenario.ID, planned)
		linked = linked && evidence.Linkage == "linked"
		executions = append(executions, evidenceExecutionOutcome(evidence.Execution))
		item.Evidence = append(item.Evidence, evidence)
	}
	item.Linkage = choose(linked, "linked", "missing")
	item.Execution = aggregateExecution(executions)
	if action, runnable := runAction(scope, ReviewSelection{}, item.Evidence); runnable {
		item.Actions = append(item.Actions, action)
	}
	return item
}

// composeReviewEvidence composes one evidence entry of a scenario with its
// plan details (target, rationale, and approval record) read from the linkage
// plan, and its linkage, execution, and source comparison.
//
// @implements req.reviewservice.405e5406809a
func composeReviewEvidence(
	runs reviewRuns, scope ReviewScope, scenarioID string, planned IndexEvidence,
) ReviewEvidence {
	entry, _ := planEntryByID(runs.plan[scenarioID], planned.ID)
	evidence := ReviewEvidence{
		ID: planned.ID, Target: planned.Target, Level: planned.Level, Rationale: entry.Rationale,
		Approval: planned.Approval, ApprovalRecord: presentedApproval(entry.Approval),
		Suggestion: planned.Approval == "unapproved", Placement: planned.Placement,
		Tests: []ReviewSource{}, Actions: []ReviewAction{},
	}
	for _, test := range planned.Tests {
		source := reviewSourceAt(runs, test)
		source.Summary = reviewTestSummary(planned.Level, test)
		source.Run = runs.sourceRun(test)
		evidence.Tests = append(evidence.Tests, source)
	}
	evidence.Linkage = choose(reviewSourcesResolved(evidence.Tests), "linked", "missing")
	evidence.Execution = reviewEvidenceExecution(runs, planned.Tests)
	evidence.SourceComparison = reviewSourceComparison(evidence.Tests)
	if action, runnable := runAction(scope, ReviewSelection{}, []ReviewEvidence{evidence}); runnable {
		evidence.Actions = append(evidence.Actions, action)
	}
	return evidence
}

func reviewSourceAt(runs reviewRuns, location IndexLocation) ReviewSource {
	content, excerpt := readReviewSource(runs.files, runs.root, location)
	source := ReviewSource{
		Path: location.Path, Line: location.Line, Selector: location.Selector,
		Step: location.Step, Description: location.Description, Excerpt: excerpt,
	}
	if content != nil {
		source.Digest = contentDigest(content)
	}
	return source
}

// implementationSummary describes an implementation source from its location
// and resolved symbol, never from generated prose.
func implementationSummary(location IndexLocation) string {
	if location.Selector == nil {
		return fmt.Sprintf("Unresolved implementation anchor at %s:%d", location.Path, location.Line)
	}
	return fmt.Sprintf("%s at %s:%d", *location.Selector, location.Path, location.Line)
}

// reviewTestSummary describes a test source from its evidence level, location, and
// resolved test name.
func reviewTestSummary(level string, location IndexLocation) string {
	kind := "test"
	if level != "" {
		kind = level + " test"
	}
	if location.Selector == nil {
		return fmt.Sprintf("Unresolved %s anchor at %s:%d", kind, location.Path, location.Line)
	}
	return fmt.Sprintf("%s %q at %s:%d", kind, *location.Selector, location.Path, location.Line)
}

// sourceRun is a test's last stored run and, as a separate fact, whether its
// source changed since. The run's revision is known when the execution
// records it, or, for evidence that does not, when it belongs to the
// evidence file's latest run. Recorded input hashes describe the actual
// source that ran; revision blobs are a fallback for older evidence.
// @implements req.execution.f2b867fa79b8
func (runs reviewRuns) sourceRun(location IndexLocation) *ReviewSourceRun {
	execution, found := runs.executions[testGroupKey{Path: location.Path, Selector: pointerValue(location.Selector)}]
	if !found {
		return &ReviewSourceRun{Outcome: "not-run", Comparison: "not-run"}
	}
	run := &ReviewSourceRun{
		Outcome: execution.Outcome, Comparison: "unknown", Attachments: reviewAttachments(execution.Attachments),
	}
	revision := runs.revisionOf(execution)
	run.Revision = revision
	// The recorded input set describes the actual working tree that ran, even
	// when it had uncommitted changes absent from the recorded Git revision.
	if set, found := runs.inputSets[execution.InputDigest]; found {
		if expected, found := set.Files[location.Path]; found {
			current, err := runs.files.readFile(filepath.Join(runs.root, filepath.FromSlash(location.Path)))
			matches := err == nil && strings.TrimPrefix(contentDigest(current), "sha256:") == expected
			run.Comparison = choose(matches, "unchanged", "changed")
			return run
		}
	}
	if revision == "" {
		return run
	}
	if earlier, known := runs.atRevision[revision+"\x00"+location.Path]; known {
		current, err := runs.files.readFile(filepath.Join(runs.root, filepath.FromSlash(location.Path)))
		run.Comparison = choose(err == nil && bytes.Equal(current, earlier), "unchanged", "changed")
	}
	return run
}

// reviewAttachments presents a stored execution's attachments without
// their remote references.
//
// @implements req.reviewservice.b76a884310f0
func reviewAttachments(attachments []TestAttachment) []ReviewAttachment {
	if len(attachments) == 0 {
		return nil
	}
	presented := make([]ReviewAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		presented = append(presented, ReviewAttachment{
			Name: attachment.Name, ContentType: attachment.ContentType, Path: attachment.Path,
			Digest: attachment.Digest, Bytes: attachment.Bytes,
		})
	}
	return presented
}

// revisionOf is the committed revision an execution ran at, or "" when it is
// unknown or the worktree was not committed.
func (runs reviewRuns) revisionOf(execution TestExecution) string {
	switch {
	case execution.TestedRevision != "":
		return choose(execution.TestedRevision == "uncommitted", "", execution.TestedRevision)
	case execution.InputDigest == runs.latestInput:
		return runs.revision
	default:
		return ""
	}
}

// testSourcesAtRevision reads, in one git call per revision, every test
// source as it was at the revision its test ran at. A source that was not
// committed at that revision is left out and compares as unknown.
func testSourcesAtRevision(runs reviewRuns, scenarios []IndexScenario) map[string][]byte {
	byRevision := map[string][]string{}
	for _, scenario := range scenarios {
		for _, evidence := range scenario.Evidence {
			for _, test := range evidence.Tests {
				key := testGroupKey{Path: test.Path, Selector: pointerValue(test.Selector)}
				if execution, ran := runs.executions[key]; ran && runs.revisionOf(execution) != "" {
					revision := runs.revisionOf(execution)
					byRevision[revision] = append(byRevision[revision], test.Path)
				}
			}
		}
	}
	sources := map[string][]byte{}
	for _, revision := range slices.Sorted(maps.Keys(byRevision)) {
		paths := byRevision[revision]
		slices.Sort(paths)
		for path, content := range repoRevisionFiles(runs.files, runs.root, revision, slices.Compact(paths)) {
			sources[revision+"\x00"+path] = content
		}
	}
	return sources
}

// revisionFiles reads repository files as they were at one revision, relative
// to root, through `git cat-file --batch`.
var revisionFiles = func(root, revision string, paths []string) map[string][]byte {
	if len(paths) == 0 {
		return map[string][]byte{}
	}
	var input strings.Builder
	for _, path := range paths {
		input.WriteString(revision + ":./" + path + "\n")
	}
	command := exec.Command("git", "cat-file", "--batch")
	command.Dir, command.Stdin = root, strings.NewReader(input.String())
	output, err := command.Output()
	if err != nil {
		return map[string][]byte{}
	}
	return parseCatFileBatch(output, paths)
}

// parseCatFileBatch reads `git cat-file --batch` output, one object per
// requested path in order. A missing object is left out; malformed output
// ends the read.
func parseCatFileBatch(output []byte, paths []string) map[string][]byte {
	files := make(map[string][]byte, len(paths))
	reader := bufio.NewReader(bytes.NewReader(output))
	for _, path := range paths {
		header, err := reader.ReadString('\n')
		fields := strings.Fields(header)
		if err == nil && len(fields) >= 2 && fields[len(fields)-1] == "missing" {
			continue
		}
		if err != nil || len(fields) != 3 {
			return files
		}
		size, sizeErr := strconv.Atoi(fields[2])
		content := make([]byte, max(size, 0))
		if _, readErr := io.ReadFull(reader, content); sizeErr != nil || readErr != nil || fields[1] != "blob" {
			return files
		}
		_, _ = reader.ReadByte()
		files[path] = content
	}
	return files
}

// reviewEvidenceExecution is the exact stored run state of an entry's tests:
// not run while any test lacks a run, otherwise the worst stored outcome, with
// the shared run revision when every test ran at the same one.
func reviewEvidenceExecution(runs reviewRuns, tests []IndexLocation) ReviewExecution {
	notRun := ReviewExecution{Status: "not-run", Freshness: "not-run"}
	if len(tests) == 0 {
		return notRun
	}
	state := ReviewExecution{Status: "passed", Freshness: "current"}
	revisions := make([]string, 0, len(tests))
	reasons := make([]*StaleReason, 0, len(tests))
	for _, test := range tests {
		execution, found := runs.executions[testGroupKey{Path: test.Path, Selector: pointerValue(test.Selector)}]
		if !found {
			return notRun
		}
		if state.Status != "failed" && execution.Outcome != "passed" {
			state.Status = execution.Outcome
		}
		reasons = append(reasons, runs.freshness.reason(execution))
		revisions = append(revisions, runs.sourceRun(test).Revision)
	}
	if state.StaleReason = mergeStaleReasons(reasons); state.StaleReason != nil {
		state.Freshness = "stale"
	}
	slices.Sort(revisions)
	if revisions = slices.Compact(revisions); len(revisions) == 1 {
		state.RunRevision = revisions[0]
	}
	return state
}

// reviewSourceComparison summarizes whether an entry's test sources changed
// since their stored runs.
func reviewSourceComparison(tests []ReviewSource) ReviewSourceComparison {
	comparison := ReviewSourceComparison{Status: "not-run"}
	if len(tests) == 0 {
		return comparison
	}
	statuses := make([]string, 0, len(tests))
	for _, test := range tests {
		statuses = append(statuses, test.Run.Comparison)
		if test.Run.Comparison == "changed" {
			comparison.Changed = append(comparison.Changed, test.Path)
		}
	}
	switch {
	case contains(statuses, "changed"):
		comparison.Status = "changed"
	case contains(statuses, "not-run"):
		comparison.Status = "not-run"
	case contains(statuses, "unknown"):
		comparison.Status = "unknown"
	default:
		comparison.Status = "unchanged"
	}
	return comparison
}

// evidenceExecutionOutcome folds an entry's run state into the aggregate
// execution vocabulary shared with the verification report.
func evidenceExecutionOutcome(execution ReviewExecution) string {
	switch {
	case execution.Status == "failed":
		return "failed"
	case execution.Status == "passed" && execution.Freshness == "stale":
		return "stale"
	case execution.Status == "passed":
		return "passed"
	default:
		return "not-run"
	}
}

func reviewSourcesResolved(sources []ReviewSource) bool {
	if len(sources) == 0 {
		return false
	}
	for _, source := range sources {
		if source.Selector == nil {
			return false
		}
	}
	return true
}

// runAction is the exact run of the linked evidence of some entries, or none
// when no entry has a resolved test.
func runAction(scope ReviewScope, selection ReviewSelection, evidence []ReviewEvidence) (ReviewAction, bool) {
	action := ReviewAction{Kind: "run", Scope: scope, Selection: selection}
	for _, entry := range evidence {
		targets := make([]ReviewRunTarget, 0, len(entry.Tests))
		for _, test := range entry.Tests {
			if test.Selector != nil {
				targets = append(targets, ReviewRunTarget{Path: test.Path, Selector: test.Selector})
			}
		}
		if len(targets) > 0 {
			action.EvidenceIDs = append(action.EvidenceIDs, entry.ID)
			action.Targets = append(action.Targets, targets...)
		}
	}
	return action, len(action.Targets) > 0
}

func implementationRunActions(snapshot ReviewSnapshotV1) []ReviewAction {
	if action, runnable := runAction(snapshot.Scope, snapshot.Selection, reviewEvidenceOf(snapshot)); runnable {
		return []ReviewAction{action}
	}
	return nil
}

func aggregateImplementationReview(specifications []ReviewSpecification) ReviewAggregate {
	approvals, links, executions := make([]string, 0), make([]string, 0), make([]string, 0)
	for _, specification := range specifications {
		for _, requirement := range specification.Requirements {
			links = append(links, requirement.Linkage)
			for _, scenario := range requirement.Scenarios {
				links, executions = append(links, scenario.Linkage), append(executions, scenario.Execution)
				for _, evidence := range scenario.Evidence {
					approvals = append(approvals, evidence.Approval)
				}
			}
		}
	}
	return ReviewAggregate{
		PlanApproval: aggregatePlanApproval(approvals),
		Linkage:      choose(len(links) > 0 && every(links, "linked"), "linked", "missing"),
		Execution:    aggregateExecution(executions),
		HumanReview:  "not-reviewed",
	}
}

// aggregatePlanApproval is approved only when every entry is approved, stale
// when any approval is stale, and unapproved otherwise.
func aggregatePlanApproval(approvals []string) string {
	switch {
	case len(approvals) > 0 && every(approvals, "approved"):
		return "approved"
	case contains(approvals, "stale"):
		return "stale"
	default:
		return "unapproved"
	}
}

func filterReviewSpecifications(
	specifications []ReviewSpecification,
	selection ReviewSelection,
) []ReviewSpecification {
	filtered := make([]ReviewSpecification, 0, len(specifications))
	for _, specification := range specifications {
		if !reviewPathCovers(selection.Path, specification.Path) {
			continue
		}
		specification.Requirements = filterReviewRequirements(specification.Requirements, selection)
		if len(specification.Requirements) > 0 {
			filtered = append(filtered, specification)
		}
	}
	return filtered
}

func filterReviewRequirements(
	requirements []ReviewRequirement,
	selection ReviewSelection,
) []ReviewRequirement {
	filtered := make([]ReviewRequirement, 0, len(requirements))
	for _, requirement := range requirements {
		if selection.RequirementID != "" && requirement.ID != selection.RequirementID {
			continue
		}
		requirement.Scenarios = filterReviewScenarios(requirement.Scenarios, selection.ScenarioID)
		if selection.ScenarioID == "" || len(requirement.Scenarios) > 0 {
			filtered = append(filtered, requirement)
		}
	}
	return filtered
}

func filterReviewScenarios(scenarios []ReviewScenario, selectedID string) []ReviewScenario {
	if selectedID == "" {
		return scenarios
	}
	filtered := make([]ReviewScenario, 0, 1)
	for _, scenario := range scenarios {
		if scenario.ID == selectedID {
			filtered = append(filtered, scenario)
		}
	}
	return filtered
}
