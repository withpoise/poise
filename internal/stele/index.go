package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
)

// indexSchemaVersion is the version of the link index document.
const indexSchemaVersion = 1

// Index is the deterministic link index an editor reads: every requirement,
// scenario, anchor, planned evidence entry, and last execution outcome of the
// selected scopes.
type Index struct {
	SchemaVersion int                `json:"schemaVersion"`
	Scopes        []IndexScope       `json:"scopes"`
	SpecFiles     []IndexSpecFile    `json:"specFiles"`
	Requirements  []IndexRequirement `json:"requirements"`
	Scenarios     []IndexScenario    `json:"scenarios"`
	Anchors       []IndexAnchor      `json:"anchors"`
	// Targets lists the configured targets when a scope has targeted
	// specifications, and SelectedTargets the --target selection.
	Targets         []IndexTarget `json:"targets,omitempty"`
	SelectedTargets []string      `json:"selectedTargets,omitempty"`
	// UiScopes lists the UI verification scopes, only when a scope has a UI
	// plan.
	UiScopes []IndexUiScope `json:"uiScopes,omitempty"`
	// freshness is why the stored executions are stale, and reviewedDigest
	// the digest of the reviewed inputs, for the review composer.
	freshness      inputFreshness
	reviewedDigest string
	// changeSources are each change scope's change-level references, by
	// scope ID, for reviews.
	changeSources map[string][]SourceRef
	// changes is the dependency graph of the active changes when a change
	// scope is indexed, for reviews.
	changes *changeGraph
}

// IndexUiScope is one UI verification scope with its implementation surfaces
// and capture producers, each listed once.
type IndexUiScope struct {
	ID        string          `json:"id"`
	Scope     string          `json:"scope"`
	Kind      string          `json:"kind"`
	Title     string          `json:"title,omitempty"`
	Target    string          `json:"target,omitempty"`
	Links     UiLinks         `json:"links"`
	Approval  string          `json:"approval"`
	Members   int             `json:"members"`
	Presents  []IndexLocation `json:"presents"`
	Producers []IndexLocation `json:"producers"`
}

// IndexTarget is one configured target with its paths.
type IndexTarget struct {
	Name         string   `json:"name"`
	Paths        []string `json:"paths"`
	EvidenceOnly bool     `json:"evidenceOnly"`
}

// IndexScope names one scope of the index: a change or the current
// specifications. Matrix is its scenario by target matrix, only when it has
// targeted specifications.
type IndexScope struct {
	ID     string        `json:"id"`
	Kind   string        `json:"kind"`
	Matrix *TargetMatrix `json:"matrix,omitempty"`
}

// IndexSpecFile is one specification file of one scope with its annotation
// state and declared version, or null when it declares none.
type IndexSpecFile struct {
	Scope      string  `json:"scope"`
	Path       string  `json:"path"`
	Annotation string  `json:"annotation"`
	Version    *string `json:"version"`
	// Targets is the file's declared targets field, in the written order.
	Targets []string `json:"targets,omitempty"`
}

// IndexLocation is a code or test declaration linked to an identity, with
// the optional step and description of its anchor.
type IndexLocation struct {
	Path        string  `json:"path"`
	Line        int     `json:"line"`
	Selector    *string `json:"selector"`
	Step        *int    `json:"step,omitempty"`
	Description string  `json:"description,omitempty"`
}

// IndexImplementationFlow is the ordered review path through a requirement's
// implementation: its numbered steps in ascending order, then the described
// anchors without a step. It is derived from the implementation anchors and
// never replaces them.
type IndexImplementationFlow struct {
	Steps      []IndexFlowStep        `json:"steps"`
	Unnumbered []IndexFlowContributor `json:"unnumbered,omitempty"`
}

// IndexFlowStep is one step of an implementation flow and every declaration
// that contributes to it.
type IndexFlowStep struct {
	Step         int                    `json:"step"`
	Contributors []IndexFlowContributor `json:"contributors"`
}

// IndexFlowContributor is one declaration of an implementation flow.
type IndexFlowContributor struct {
	Path        string  `json:"path"`
	Line        int     `json:"line"`
	Selector    *string `json:"selector"`
	Description string  `json:"description,omitempty"`
}

// IndexRequirement is one requirement of one scope.
type IndexRequirement struct {
	ID              string          `json:"id"`
	Scope           string          `json:"scope"`
	Title           string          `json:"title"`
	Text            string          `json:"text"`
	Source          Source          `json:"source"`
	SpecVersion     *string         `json:"specVersion"`
	Scenarios       []string        `json:"scenarios"`
	Implementations []IndexLocation `json:"implementations"`
	// ImplementationFlow is present when an implementation anchor has a step
	// or a description.
	ImplementationFlow *IndexImplementationFlow `json:"implementationFlow,omitempty"`
	// DeclaredTargets is the Targets: line of a targeted item, null without
	// one, and ApplicableTargets the targets it applies to; untargeted items
	// have neither.
	DeclaredTargets   json.RawMessage `json:"declaredTargets,omitempty"`
	ApplicableTargets []string        `json:"applicableTargets,omitempty"`
	// ReliesOn lists the requirement's `Relies on:` links in line order, and
	// ReliedOnBy the indexed links that resolve to it; both are absent when
	// empty.
	ReliesOn   []IndexSpecLink    `json:"reliesOn,omitempty"`
	ReliedOnBy []IndexSpecLinkEnd `json:"reliedOnBy,omitempty"`
	// ReliesOnCapabilities lists the requirement's capability links in line
	// order; absent when empty.
	ReliesOnCapabilities []IndexCapabilityLink `json:"reliesOnCapabilities,omitempty"`
	// impact lists, for a requirement a change modifies, the current
	// requirements that directly rely on it and that the change keeps.
	impact []IndexSpecLinkEnd
	// sources are the requirement's source references, for reviews.
	sources []SourceRef
	// endLine is the last line of the requirement's block.
	endLine int
	// statement is the requirement's current statement digest when its
	// scenarios are planned as evidence, for plan reviews.
	statement string
}

// indexReliance is a requirement's `Relies on:` links to requirements and to
// capabilities.
func indexReliance(requirement Requirement) ([]IndexSpecLink, []IndexCapabilityLink) {
	return indexReliesOn(requirement), indexReliesOnCapabilities(requirement)
}

// indexStatement is a requirement's statement digest when its scenarios are
// planned as evidence, and empty otherwise.
func indexStatement(plan LinkagePlan, requirement Requirement) string {
	if !plan.requirementUsesEvidence(requirement) {
		return ""
	}
	return statementDigest(requirement, plan.Evidence)
}

// IndexSpecLink is one `Relies on:` link: the named ID, the title written on
// the line or null, and its status, linked or unknown. A linked entry also
// names the relied-on requirement's scope, capability path, title, and
// location.
type IndexSpecLink struct {
	ID               string  `json:"id"`
	Title            *string `json:"title"`
	Status           string  `json:"status"`
	Scope            string  `json:"scope,omitempty"`
	Capability       string  `json:"capability,omitempty"`
	RequirementTitle string  `json:"requirementTitle,omitempty"`
	Source           *Source `json:"source,omitempty"`
}

// IndexSpecLinkEnd names a requirement at the other end of a link, with its
// scope, capability path, title, and location.
type IndexSpecLinkEnd struct {
	ID         string `json:"id"`
	Scope      string `json:"scope"`
	Capability string `json:"capability"`
	Title      string `json:"title"`
	Source     Source `json:"source"`
}

// IndexScenario is one scenario of one scope with its evidence.
type IndexScenario struct {
	ID          string          `json:"id"`
	Scope       string          `json:"scope"`
	Requirement string          `json:"requirement"`
	Title       string          `json:"title"`
	Text        string          `json:"text"`
	Steps       []ScenarioStep  `json:"steps"`
	Source      Source          `json:"source"`
	SpecVersion *string         `json:"specVersion"`
	Evidence    []IndexEvidence `json:"evidence"`
	// DeclaredTargets and ApplicableTargets are as for a requirement.
	DeclaredTargets   json.RawMessage `json:"declaredTargets,omitempty"`
	ApplicableTargets []string        `json:"applicableTargets,omitempty"`
	// sources are the scenario's source references, for reviews.
	sources []SourceRef
	// endLine is the last line of the scenario's block.
	endLine int
}

// IndexEvidence is one planned or anchored piece of evidence of a scenario.
// Approval is approved, unapproved, or stale for a version 2 plan entry, v1
// for a scenario with a version 1 target, and unplanned otherwise. Target is
// the planned path of a version 1 target, or the target of a targeted
// version 2 entry.
type IndexEvidence struct {
	ID        string          `json:"id"`
	Level     string          `json:"level,omitempty"`
	Approval  string          `json:"approval"`
	Placement string          `json:"placement,omitempty"`
	Target    string          `json:"target,omitempty"`
	Tests     []IndexLocation `json:"tests"`
	Execution ExecutionState  `json:"execution"`
}

// IndexAnchor is one anchor, listed once per scope that declares its
// identity. Status is linked, unresolved (no selector), other-scope (declared
// only outside the indexed scopes), or undeclared.
type IndexAnchor struct {
	ID         string  `json:"id"`
	Scope      string  `json:"scope,omitempty"`
	Annotation string  `json:"annotation"`
	Kind       string  `json:"kind"`
	Path       string  `json:"path"`
	Line       int     `json:"line"`
	Selector   *string `json:"selector"`
	EvidenceID string  `json:"evidenceId,omitempty"`
	Level      string  `json:"level,omitempty"`
	Target     string  `json:"target,omitempty"`
	Status     string  `json:"status"`
	// Step and Description are the anchor's optional flow metadata.
	Step        *int   `json:"step,omitempty"`
	Description string `json:"description,omitempty"`
}

// IndexScopeInput is the parsed specifications and plan of one scope.
type IndexScopeInput struct {
	Scope  IndexScope
	Parsed ParsedSpecs
	Plan   LinkagePlan
}

// IndexInput is everything the index is built from. Building does no I/O, so
// a language server can call BuildIndex in process with data it keeps loaded.
type IndexInput struct {
	Scopes   []IndexScopeInput
	Anchors  []Anchor
	Declared map[string]bool
	Evidence *Evidence
	// freshness is why the stored executions are stale.
	freshness inputFreshness
	// Targets is the project's target registry, and Selection the --target
	// selection.
	Targets   *projectTargets
	Selection targetSelection
}

// BuildIndex builds the link index from parsed inputs. Scopes keep their
// order; requirements and scenarios follow spec order within a scope, and
// anchors are sorted by scope, path, and line.
//
// @implements req.linkindex.78a6abc9c59d
func BuildIndex(input IndexInput) Index {
	index := Index{
		SchemaVersion: indexSchemaVersion,
		Scopes:        []IndexScope{},
		SpecFiles:     []IndexSpecFile{},
		Requirements:  []IndexRequirement{},
		Scenarios:     []IndexScenario{},
		Anchors:       []IndexAnchor{},
		changeSources: map[string][]SourceRef{},
	}
	input.Anchors = resolvableAnchors(input.Anchors)
	executions := indexExecutions(input.Evidence)
	reliedOnBy := indexReliedOnBy(input.Scopes)
	for _, scope := range input.Scopes {
		indexed := scope.Scope
		indexed.Matrix = buildTargetMatrix(matrixInput{
			parsed: scope.Parsed, plan: scope.Plan, anchors: input.Anchors, executions: executions,
			freshness: input.freshness, targets: input.Targets, selection: input.Selection,
		})
		index.Scopes = append(index.Scopes, indexed)
		index.changeSources[scope.Scope.ID] = scope.Parsed.ChangeSources
		if scope.Parsed.changes != nil {
			index.changes = scope.Parsed.changes
		}
		versions := indexSpecFiles(&index, scope)
		for _, requirement := range scope.Parsed.Requirements {
			if !input.Selection.appliesTo(requirement.Targeted, requirement.Targets) {
				continue
			}
			implementations := anchorsFor(input.Anchors, requirement.ID, "code")
			entry := IndexRequirement{
				ID:                 requirement.ID,
				Scope:              scope.Scope.ID,
				Title:              requirement.Title,
				Text:               requirement.Text,
				Source:             requirement.Source,
				SpecVersion:        versions[requirement.Source.Path],
				Scenarios:          []string{},
				Implementations:    indexLocations(implementations),
				ImplementationFlow: implementationFlow(implementations),
			}
			entry.DeclaredTargets, entry.ApplicableTargets = indexItemTargets(requirement.Targeted,
				requirement.targetsDeclared, requirement.DeclaredTargets, requirement.Targets)
			entry.ReliesOn, entry.ReliesOnCapabilities = indexReliance(requirement)
			entry.statement = indexStatement(scope.Plan, requirement)
			entry.ReliedOnBy = withDependents(reliedOnBy[specLinkKey(scope.Scope.ID, requirement.ID)],
				scope.Parsed.changes, scope.Scope.ID, requirement.ID)
			entry.impact = indexLinkEnds(scope.Parsed.links.impact[requirement.ID])
			entry.sources, entry.endLine = requirement.Sources, requirement.endLine
			for _, scenario := range requirement.Scenarios {
				if !input.Selection.appliesTo(scenario.Targeted, scenario.Targets) {
					continue
				}
				declared, applicable := indexItemTargets(scenario.Targeted, scenario.targetsDeclared,
					scenario.DeclaredTargets, scenario.Targets)
				entry.Scenarios = append(entry.Scenarios, scenario.ID)
				index.Scenarios = append(index.Scenarios, IndexScenario{
					DeclaredTargets:   declared,
					ApplicableTargets: applicable,
					ID:                scenario.ID,
					Scope:             scope.Scope.ID,
					Requirement:       requirement.ID,
					Title:             scenario.Title,
					Text:              scenario.Body,
					Steps:             append([]ScenarioStep{}, scenario.Steps...),
					Source:            scenario.Source,
					SpecVersion:       versions[scenario.Source.Path],
					Evidence: indexEvidence(scope.Plan, scenario, input.Anchors, executions, input.freshness,
						input.Selection),
					sources: scenario.Sources, endLine: scenario.endLine,
				})
			}
			index.Requirements = append(index.Requirements, entry)
		}
	}
	index.Anchors = indexAnchors(input)
	index.Targets = indexTargets(input)
	if input.Selection.active() {
		index.SelectedTargets = append([]string{}, input.Selection...)
	}
	return index
}

// indexItemTargets returns the index fields of an item's targets: nothing
// for an untargeted item, and otherwise its Targets: line or null, and the
// targets it applies to.
//
// @implements req.verificationtargets.d74fcbc51f5c
func indexItemTargets(targeted, hasLine bool, declared, applicable []string) (json.RawMessage, []string) {
	if !targeted {
		return nil, nil
	}
	line := json.RawMessage("null")
	if hasLine {
		line, _ = json.Marshal(declared)
	}
	return line, append([]string{}, applicable...)
}

// indexTargets lists the configured targets when any scope of the index has
// a matrix, and nothing otherwise.
func indexTargets(input IndexInput) []IndexTarget {
	targeted := false
	for _, scope := range input.Scopes {
		for _, annotation := range scope.Parsed.Annotations {
			targeted = targeted || annotation.TargetsDeclared
		}
	}
	if !targeted || input.Targets == nil {
		return nil
	}
	targets := make([]IndexTarget, 0, len(input.Targets.names))
	for _, name := range input.Targets.names {
		if !input.Selection.includes(name) {
			continue
		}
		definition := input.Targets.definitions[name]
		targets = append(targets, IndexTarget{
			Name: name, Paths: append([]string{}, definition.Paths...), EvidenceOnly: definition.EvidenceOnly,
		})
	}
	return targets
}

// indexSpecFiles lists a scope's specification files in the index, sorted by
// path, and returns the format version of each annotated file. A file without
// a known annotation is listed as missing.
//
// @implements req.specannotation.a6d30cbac541
func indexSpecFiles(index *Index, scope IndexScopeInput) map[string]*string {
	annotations := make(map[string]SpecAnnotation, len(scope.Parsed.Annotations))
	for _, annotation := range scope.Parsed.Annotations {
		annotations[annotation.Path] = annotation
	}
	paths := append([]string{}, scope.Parsed.Files...)
	sort.Strings(paths)
	versions := make(map[string]*string)
	for _, path := range paths {
		annotation, known := annotations[path]
		if !known {
			annotation = SpecAnnotation{Path: path, State: annotationMissing}
		}
		entry := annotationEntry(scope.Scope.ID, annotation)
		index.SpecFiles = append(index.SpecFiles, IndexSpecFile{
			Scope:      scope.Scope.ID,
			Path:       path,
			Annotation: annotation.State,
			Version:    entry.Version,
			Targets:    targetsIf(annotation.TargetsDeclared, append([]string{}, annotation.Targets...)),
		})
		if annotation.State == annotationAnnotated {
			versions[path] = entry.Version
		}
	}
	return versions
}

// indexLocations lists the locations of anchors by path and line, each
// physical anchor once with its own step and description.
//
// @implements req.linkindex.81fb56580f2b
func indexLocations(anchors []Anchor) []IndexLocation {
	locations := make([]IndexLocation, 0, len(anchors))
	for _, anchor := range anchors {
		locations = append(locations, IndexLocation{
			Path: anchor.Path, Line: anchor.Line, Selector: anchor.Selector, Step: anchor.Step,
			Description: anchor.Description,
		})
	}
	sort.SliceStable(locations, func(i, j int) bool {
		return fmt.Sprintf("%s:%09d", locations[i].Path, locations[i].Line) <
			fmt.Sprintf("%s:%09d", locations[j].Path, locations[j].Line)
	})
	return locations
}

// implementationFlow composes the implementation flow of one requirement's
// code anchors, or nothing when no anchor has a step or a description.
// Numbered anchors group under their step in ascending order; described
// anchors without a step follow. Contributors are ordered by path, line,
// selector, and description, and a contributor that repeats another on the
// same declaration is kept once. Gaps and repeated steps are allowed.
//
// @implements req.implementationflow.ac370b30e307
// @implements req.linkindex.81fb56580f2b
func implementationFlow(anchors []Anchor) *IndexImplementationFlow {
	described := make([]Anchor, 0, len(anchors))
	for _, anchor := range anchors {
		if anchor.Step != nil || anchor.Description != "" {
			described = append(described, anchor)
		}
	}
	if len(described) == 0 {
		return nil
	}
	sort.Slice(described, func(i, j int) bool {
		return contributorKey(described[i], described[i].Line) < contributorKey(described[j], described[j].Line)
	})
	flow := &IndexImplementationFlow{Steps: []IndexFlowStep{}}
	seen := make(map[string]bool)
	for _, anchor := range described {
		declaration := anchor.Line
		if anchor.DeclarationLine != nil {
			declaration = *anchor.DeclarationLine
		}
		if key := contributorKey(anchor, declaration); !seen[key] {
			seen[key] = true
			flow.add(anchor)
		}
	}
	return flow
}

// contributorKey orders flow anchors: numbered ones by step, then the rest,
// each by path, line, selector, and description. Steps are padded to 20
// digits, wide enough for every positive int on 32-bit and 64-bit targets.
func contributorKey(anchor Anchor, line int) string {
	numbered, step := 1, 0
	if anchor.Step != nil {
		numbered, step = 0, *anchor.Step
	}
	return fmt.Sprintf("%d%020d\x00%s\x00%09d\x00%s\x00%s", numbered, step, anchor.Path, line,
		pointerValue(anchor.Selector), anchor.Description)
}

// add appends an anchor, in flow order, to its step or to the unnumbered
// contributors.
func (flow *IndexImplementationFlow) add(anchor Anchor) {
	contributor := IndexFlowContributor{
		Path: anchor.Path, Line: anchor.Line, Selector: anchor.Selector, Description: anchor.Description,
	}
	switch last := len(flow.Steps) - 1; {
	case anchor.Step == nil:
		flow.Unnumbered = append(flow.Unnumbered, contributor)
	case last >= 0 && flow.Steps[last].Step == *anchor.Step:
		flow.Steps[last].Contributors = append(flow.Steps[last].Contributors, contributor)
	default:
		flow.Steps = append(flow.Steps, IndexFlowStep{
			Step: *anchor.Step, Contributors: []IndexFlowContributor{contributor},
		})
	}
}

// indexEvidence lists a scenario's evidence: the entries of a version 2 plan,
// or otherwise its test anchors grouped by evidence ID.
func indexEvidence(
	plan LinkagePlan,
	scenario Scenario,
	anchors []Anchor,
	executions map[testGroupKey]TestExecution,
	freshness inputFreshness,
	selection targetSelection,
) []IndexEvidence {
	tests := anchorsFor(anchors, scenario.ID, "test")
	result := make([]IndexEvidence, 0)
	if plan.usesEvidence(scenario.ID) {
		return indexPlannedEvidence(plan, scenario, tests, executions, freshness, selection)
	}

	target := plan.Scenarios[scenario.ID]
	approval := choose(target != "", "v1", "unplanned")
	groups := make(map[string][]Anchor)
	identities := make([]string, 0)
	for _, anchor := range tests {
		identity := anchor.EvidenceID
		if identity == "" {
			identity = scenario.ID
		}
		if _, seen := groups[identity]; !seen {
			identities = append(identities, identity)
		}
		groups[identity] = append(groups[identity], anchor)
	}
	sort.Strings(identities)
	for _, identity := range identities {
		group := groups[identity]
		result = append(result, IndexEvidence{
			ID:        identity,
			Level:     group[0].Level,
			Approval:  approval,
			Target:    target,
			Tests:     indexLocations(group),
			Execution: evidenceExecution(group, executions, freshness),
		})
	}
	if len(result) == 0 && target != "" {
		result = append(result, IndexEvidence{
			ID:        scenario.ID,
			Approval:  approval,
			Target:    target,
			Tests:     []IndexLocation{},
			Execution: ExecutionState{State: "not-run", Outcome: "not-run"},
		})
	}
	return result
}

// indexPlannedEvidence lists the version 2 plan entries of a scenario for
// the selected targets, with their tests and last execution.
func indexPlannedEvidence(
	plan LinkagePlan,
	scenario Scenario,
	tests []Anchor,
	executions map[testGroupKey]TestExecution,
	freshness inputFreshness,
	selection targetSelection,
) []IndexEvidence {
	result := make([]IndexEvidence, 0)
	for _, entry := range plan.Evidence[scenario.ID] {
		if !selection.includes(entry.Target) {
			continue
		}
		entryTests := make([]Anchor, 0)
		for _, anchor := range tests {
			if anchor.EvidenceID == entry.ID {
				entryTests = append(entryTests, anchor)
			}
		}
		result = append(result, IndexEvidence{
			ID:        entry.ID,
			Level:     entry.Level,
			Approval:  approvalState(scenario, entry),
			Placement: entry.Placement,
			Target:    entry.Target,
			Tests:     indexLocations(entryTests),
			Execution: evidenceExecution(entryTests, executions, freshness),
		})
	}
	return result
}

// indexExecutions maps each stored execution to its test, filling in the
// file's digest for executions recorded before evidence schema 3.
func indexExecutions(evidence *Evidence) map[testGroupKey]TestExecution {
	executions := make(map[testGroupKey]TestExecution)
	if evidence == nil {
		return executions
	}
	for _, execution := range evidence.Executions {
		if execution.InputDigest == "" {
			execution.InputDigest = evidence.InputDigest
		}
		executions[executionKey(execution)] = execution
	}
	return executions
}

// evidenceExecution returns the last known outcome of an evidence entry's
// tests. It has not run while any test lacks an execution, fails when any
// test failed, and is stale, with the reason, when any execution's inputs
// changed.
//
// @implements req.execution.1940e05730f9 Give the reason of a stale evidence entry
func evidenceExecution(
	tests []Anchor,
	executions map[testGroupKey]TestExecution,
	freshness inputFreshness,
) ExecutionState {
	if len(tests) == 0 {
		return ExecutionState{State: "not-run", Outcome: "not-run"}
	}
	state := ExecutionState{State: "executed", Outcome: "passed"}
	reasons := make([]*StaleReason, 0)
	for _, anchor := range tests {
		execution, found := executions[testGroupKey{Path: anchor.Path, Selector: pointerValue(anchor.Selector)}]
		if !found {
			return ExecutionState{State: "not-run", Outcome: "not-run"}
		}
		if execution.Outcome != "passed" {
			state.Outcome = "failed"
		}
		reasons = append(reasons, freshness.reason(execution))
	}
	if state.Reason = mergeStaleReasons(reasons); state.Reason != nil {
		state.State = "stale"
	}
	return state
}

// indexAnchors lists every anchor once per indexed scope that declares its
// identity, and once without a scope when no indexed scope declares it.
func indexAnchors(input IndexInput) []IndexAnchor {
	declaring := make(map[string][]string)
	order := make(map[string]int, len(input.Scopes))
	for position, scope := range input.Scopes {
		order[scope.Scope.ID] = position
		for identity := range knownIdentities(scope.Parsed) {
			declaring[identity] = append(declaring[identity], scope.Scope.ID)
		}
	}
	anchors := make([]IndexAnchor, 0, len(input.Anchors))
	for _, anchor := range input.Anchors {
		if !input.Selection.includes(anchor.Target) {
			continue
		}
		entry := IndexAnchor{
			ID:          anchor.ID,
			Annotation:  anchor.Annotation,
			Kind:        anchor.Kind,
			Path:        anchor.Path,
			Line:        anchor.Line,
			Selector:    anchor.Selector,
			EvidenceID:  anchor.EvidenceID,
			Level:       anchor.Level,
			Target:      anchor.Target,
			Step:        anchor.Step,
			Description: anchor.Description,
		}
		scopes := declaring[anchor.ID]
		if len(scopes) == 0 {
			entry.Status = choose(input.Declared[anchor.ID], "other-scope", "undeclared")
			anchors = append(anchors, entry)
			continue
		}
		entry.Status = choose(anchor.Selector == nil, "unresolved", "linked")
		for _, scope := range scopes {
			entry.Scope = scope
			anchors = append(anchors, entry)
		}
	}
	key := func(anchor IndexAnchor) string {
		position := len(input.Scopes)
		if anchor.Scope != "" {
			position = order[anchor.Scope]
		}
		return fmt.Sprintf("%09d:%s:%09d:%s:%s", position, anchor.Path, anchor.Line, anchor.ID, anchor.EvidenceID)
	}
	// The keys are built once, not on every comparison.
	type keyedAnchor struct {
		key    string
		anchor IndexAnchor
	}
	keyed := make([]keyedAnchor, 0, len(anchors))
	for _, anchor := range anchors {
		keyed = append(keyed, keyedAnchor{key: key(anchor), anchor: anchor})
	}
	slices.SortStableFunc(keyed, func(left, right keyedAnchor) int { return strings.Compare(left.key, right.key) })
	for position, item := range keyed {
		anchors[position] = item.anchor
	}
	return anchors
}

// indexScopes returns the scopes an index command covers: every scope with
// --all, the current specifications with --specs, and otherwise the selected
// change followed by the current specifications when there are any.
func indexScopes(parsed options) ([]verificationScope, error) {
	if parsed.allScopes {
		scopes := everyScope(parsed.root, parsed.baseScope())
		if len(scopes) == 0 {
			return nil, errors.New("no current specifications and no active changes to index")
		}
		return scopes, nil
	}
	selected := resolveScope(parsed)
	if err := requireScopeSpecs(parsed.root, selected); err != nil {
		return nil, err
	}
	scopes := []verificationScope{selected}
	specs := parsed.baseScope()
	specs.currentSpecs = true
	if !selected.currentSpecs && len(specs.spec().SpecFiles(parsed.root, specs)) > 0 {
		scopes = append(scopes, specs)
	}
	return scopes, nil
}

// loadIndex reads the specifications, plans, anchors, and stored evidence of
// the scopes through their repository files and builds their index.
func loadIndex(root string, scopes []verificationScope) (Index, error) {
	input := IndexInput{
		Scopes: make([]IndexScopeInput, 0, len(scopes)), Targets: scopes[0].targets, Selection: scopes[0].selected,
	}
	for _, scope := range scopes {
		parsed, err := parseScopeSpecs(root, scope)
		if err != nil {
			return Index{}, err
		}
		plan, _ := loadScopePlan(root, scope)
		name, kind, _ := scopeName(scope)
		input.Scopes = append(input.Scopes, IndexScopeInput{
			Scope:  IndexScope{ID: name, Kind: kind},
			Parsed: parsed,
			Plan:   plan,
		})
	}
	files := scopes[0].files()
	var err error
	if input.Anchors, err = scanAnchors(files, root); err != nil {
		return Index{}, err
	}
	if input.Declared, _, err = scopes[0].spec().DeclaredIdentities(root); err != nil {
		return Index{}, err
	}
	uiScopes, err := indexUIScopes(root, scopes, input)
	if err != nil {
		return Index{}, err
	}
	inputs, err := sharedInputContext(files, root)
	if err != nil {
		return Index{}, err
	}
	input.Evidence = sharedEvidence(files, root)
	if input.freshness, err = sharedJudgment(files, root, inputs, input.Evidence); err != nil {
		return Index{}, err
	}
	index := BuildIndex(input)
	index.UiScopes = uiScopes
	index.freshness, index.reviewedDigest = input.freshness, inputs.reviewedDigest()
	return index, nil
}

// indexUIScopes lists the UI scopes of every indexed scope with a UI plan,
// with their surfaces and producers. Nothing is listed without a UI plan.
//
// @implements req.uiverification.8336345897c2
func indexUIScopes(root string, scopes []verificationScope, input IndexInput) ([]IndexUiScope, error) {
	var listed []IndexUiScope
	for position, scope := range scopes {
		model, err := loadUIModel(uiLoadInput{
			root: root, scope: scope, parsed: input.Scopes[position].Parsed, plan: input.Scopes[position].Plan,
			declared: input.Declared,
		})
		if err != nil {
			return nil, err
		}
		if model == nil {
			continue
		}
		for _, state := range model.selectedScopes() {
			listed = append(listed, IndexUiScope{
				ID: state.scope.ID, Scope: input.Scopes[position].Scope.ID, Kind: state.scope.Kind,
				Title: state.scope.Title, Target: state.scope.Target, Links: state.scope.Links,
				Approval: state.approval, Members: len(inventoryMembers(state.current)),
				Presents:  indexLocations(uniqueAnchors(state.anchorsOf("presents"))),
				Producers: indexLocations(uniqueAnchors(state.anchorsOf("captures"))),
			})
		}
	}
	return listed, nil
}

// indexCommand prints the link index, or writes it with --output-file.
func indexCommand(parsed options, stdout, stderr io.Writer) int {
	scopes, err := indexScopes(parsed)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	index, err := loadIndex(parsed.root, scopes)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.outputPath == "" {
		writeMachineJSON(stdout, index)
		return 0
	}
	if err := writeJSON(resolveWithin(parsed.root, parsed.outputPath), index); err != nil {
		return writeCommandError(stderr, fmt.Errorf("writing the index: %w", err))
	}
	return 0
}

// targetsIf returns values when condition holds, and nil otherwise.
func targetsIf(condition bool, values []string) []string {
	if condition {
		return values
	}
	return nil
}
