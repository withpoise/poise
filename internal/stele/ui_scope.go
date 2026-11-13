package stele

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

const (
	uiInventoryArtifacts = "artifacts/ui/inventories"
	uiDiscoveryPath      = "artifacts/ui/discovery.json"
)

// UiRefreshRecord is the outcome of the last discovery of a scope: current,
// unavailable, or invalid, with the reason and the discovered digest.
type UiRefreshRecord struct {
	Scope           string `json:"scope"`
	Status          string `json:"status"`
	Reason          string `json:"reason,omitempty"`
	InventoryDigest string `json:"inventoryDigest,omitempty"`
}

// UiDiscoveryFile is artifacts/ui/discovery.json.
type UiDiscoveryFile struct {
	SchemaVersion int               `json:"schemaVersion"`
	Scopes        []UiRefreshRecord `json:"scopes"`
}

// uiLoadedPlan is one UI plan file of a scope.
type uiLoadedPlan struct {
	plan   UiPlan
	path   string
	source string
}

// uiCaptureState is one required capture with its Stele state.
type uiCaptureState struct {
	capture  uiCapture
	state    string
	findings []UiFinding
	result   *UiStoredCapture
}

// uiScopeState is everything Stele knows about one valid UI scope.
type uiScopeState struct {
	scope    UiScope
	plan     *uiLoadedPlan
	source   string
	selected bool
	// approved is the durable snapshot, current the latest discovered
	// inventory or else the snapshot, and discovered whether it was found in
	// the generated inventories.
	approved   *UiAdapterInventoryV1
	current    *UiAdapterInventoryV1
	discovered bool
	refresh    *UiRefreshRecord
	delta      UiInventoryDelta
	mapping    string
	approval   string
	input      string
	anchors    []Anchor
	captures   []uiCaptureState
	// previews are the stored preview captures of the current inventory,
	// judged like captures and never counted.
	previews []uiCaptureState
	// locator is the design locator as shown, redacted when unsafe.
	locator string
	unsafe  bool
}

// anchorsOf lists a scope's anchors of one family.
func (state *uiScopeState) anchorsOf(annotation string) []Anchor {
	found := make([]Anchor, 0)
	for _, anchor := range state.anchors {
		if anchor.Annotation == annotation {
			found = append(found, anchor)
		}
	}
	return found
}

// uiModel is the loaded UI verification of one verification scope.
type uiModel struct {
	root   string
	plans  []*uiLoadedPlan
	scopes map[string]*uiScopeState
	// diagnostics apply in both stages, implementation only in the
	// implementation stage.
	diagnostics    []Diagnostic
	implementation []Diagnostic
	config         *UiConfig
	// anchors is the input of the anchor checks, which depend on the stage.
	anchors uiAnchorInput
}

// scanUIAnchorFiles scans the UI anchors of a verification. The behavioral
// scan reads the same files first, so only a file that changed in between
// makes it fail.
var scanUIAnchorFiles = scanUIAnchors

// uiLoadInput is what loading a scope's UI verification reads besides files.
type uiLoadInput struct {
	root     string
	scope    verificationScope
	parsed   ParsedSpecs
	plan     LinkagePlan
	removed  map[string]removedIdentity
	declared map[string]bool
}

// uiPlanPaths lists the UI plans of a scope: the change's plan, or for the
// current specifications every archived plan in archive order.
func uiPlanPaths(root string, scope verificationScope) []string {
	if !scope.currentSpecs {
		return []string{filepath.Join(filepath.Dir(scope.spec().PlanPaths(root, scope)[0]), uiPlanFile)}
	}
	paths := scope.files().walk(filepath.Join(root, "openspec", "changes", "archive"), func(file string) bool {
		return filepath.Base(file) == uiPlanFile
	})
	sort.Slice(paths, func(i, j int) bool { return filepath.Dir(paths[i]) < filepath.Dir(paths[j]) })
	return paths
}

// declaredUIIdentities returns every UI scope identity any plan under
// openspec/ declares.
func declaredUIIdentities(repo repoFiles, root string) map[string]bool {
	declared := make(map[string]bool)
	for _, file := range repo.walk(filepath.Join(root, "openspec"), func(path string) bool {
		return filepath.Base(path) == uiPlanFile
	}) {
		var plan struct {
			Scopes []struct {
				ID string `json:"id"`
			} `json:"scopes"`
		}
		if readJSONFrom(repo, file, &plan) {
			for _, scope := range plan.Scopes {
				declared[scope.ID] = true
			}
		}
	}
	return declared
}

// loadUIModel reads the UI verification of a scope, or returns nil when the
// scope has no UI plan. It reads files but never runs an adapter or reaches
// the network.
//
// @implements req.uiverification.e6c41d679531
// @implements req.uiverification.d83dfb69168a
func loadUIModel(input uiLoadInput) (*uiModel, error) {
	repo := input.scope.files()
	model := &uiModel{
		root: input.root, scopes: map[string]*uiScopeState{},
		diagnostics: []Diagnostic{}, implementation: []Diagnostic{}, config: input.scope.ui,
	}
	for _, path := range uiPlanPaths(input.root, input.scope) {
		content, err := repo.readFile(path)
		if err != nil {
			continue
		}
		loaded := &uiLoadedPlan{path: path, source: repositoryPath(input.root, path)}
		var findings []Diagnostic
		loaded.plan, findings = parseUIPlan(content, loaded.source)
		findings = selectUIPlan(input, loaded, findings)
		if len(input.scope.paths) > 0 && len(loaded.plan.Scopes) == 0 && len(findings) == 0 {
			continue
		}
		model.diagnostics = append(model.diagnostics, findings...)
		model.plans = append(model.plans, loaded)
		model.addScopes(input, loaded)
	}
	if len(model.plans) == 0 {
		return nil, nil
	}
	anchors, err := scanUIAnchorFiles(repo, input.root)
	if err != nil {
		return nil, err
	}
	results := readUIResultsFile(repo, input.root, uiResultsPath)
	previews := readUIResultsFile(repo, input.root, uiPreviewResultsPath)
	refresh := readRefreshRecords(repo, input.root)
	for _, id := range sortedScopeIDs(model.scopes) {
		state := model.scopes[id]
		state.refresh = refresh[id]
		for _, anchor := range anchors {
			if anchor.ID == id && (anchor.Annotation == "presents" || anchor.Annotation == "captures") {
				state.anchors = append(state.anchors, anchor)
			}
		}
		model.loadScope(input, state, results)
		state.previews = model.judgePreviews(state, previews)
	}
	model.anchors = uiAnchorInput{
		anchors: anchors, scopes: model.scopes, declared: declaredUIIdentities(repo, input.root),
		known: knownIdentities(input.parsed), behavior: input.declared, targets: input.scope.targets,
	}
	model.implementation = append(model.implementation, trackedMediaDiagnostics(repo, input.root, model)...)
	return model, nil
}

// selectUIPlan keeps shared UI scopes when any of their behavior is selected.
func selectUIPlan(input uiLoadInput, loaded *uiLoadedPlan, findings []Diagnostic) []Diagnostic {
	if len(input.scope.paths) > 0 {
		selected := knownIdentities(input.parsed)
		excluded := map[string]bool{}
		loaded.plan.Scopes = slices.DeleteFunc(loaded.plan.Scopes, func(scope UiScope) bool {
			links := scope.linkedBehavior()
			unrelated := len(links) > 0
			for _, id := range links {
				if selected[id] || !input.declared[id] {
					unrelated = false
				}
			}
			if unrelated {
				excluded[scope.ID] = true
			}
			return unrelated
		})
		findings = slices.DeleteFunc(findings, func(d Diagnostic) bool {
			return d.IdentityID != nil && excluded[*d.IdentityID]
		})
	}
	return findings
}

// addScopes validates a plan's scopes against the scope and adds the valid
// ones. Duplicate identities across archived plans keep the first.
func (model *uiModel) addScopes(input uiLoadInput, loaded *uiLoadedPlan) {
	plan := loaded.plan
	report := func(identity, message string, line int) {
		model.diagnostics = append(model.diagnostics,
			diagnostic("UI_PLAN_INVALID", "error", message, loaded.source, line, identity))
	}
	if !input.scope.currentSpecs && plan.ChangeID != "" && plan.ChangeID != input.scope.changeID {
		report("", fmt.Sprintf("UI plan %s belongs to change %s, not %s.", loaded.source, plan.ChangeID,
			input.scope.changeID), 1)
		return
	}
	if plan.BaselineDir != "" {
		if _, problem := containedPath(input.root, plan.BaselineDir); problem != "" {
			model.diagnostics = append(model.diagnostics, uiReferenceDiagnostic(Source{loaded.source, 1}, loaded.source,
				"baselineDir", plan.BaselineDir, problem))
		}
	}
	for _, scope := range plan.Scopes {
		switch {
		case scope.extra.invalid:
			continue
		case scope.ID == "":
			report("", fmt.Sprintf("A UI scope of %s has no identity; run stele ui ids.", loaded.source),
				scope.extra.line)
			continue
		case model.scopes[scope.ID] != nil:
			report(scope.ID, fmt.Sprintf("UI scope %s is planned again in %s.", scope.ID, loaded.source),
				scope.extra.line)
			continue
		}
		model.scopes[scope.ID] = &uiScopeState{
			scope: scope, plan: loaded, source: loaded.source,
			selected: scope.Target == "" || input.scope.selected.includes(scope.Target),
		}
	}
}

// loadScope checks a scope's links and references, reads its inventories,
// derives its approval and input digest, and judges its captures.
func (model *uiModel) loadScope(input uiLoadInput, state *uiScopeState, results map[string]UiStoredCapture) {
	if state.selected {
		model.diagnostics = append(model.diagnostics, uiLinkDiagnostics(input, state)...)
	}
	design, findings := uiDesignFindings(input.root, model.config, state)
	if state.selected {
		model.diagnostics = append(model.diagnostics, findings...)
	}
	model.loadInventories(input, state)
	texts := behaviorTexts(input.parsed)
	if len(input.scope.paths) > 0 {
		all := input.scope
		all.paths, all.specFiles = nil, nil
		texts = identityTexts(input.scope.files(), input.root, all.spec().SpecFiles(input.root, all))
	}
	state.mapping = uiMappingDigest(state.scope, texts, inventoryDigestOf(state.current))
	state.approval = uiApprovalState(state)
	if state.selected {
		model.diagnostics = append(model.diagnostics, uiApprovalDiagnostics(state)...)
		model.diagnostics = append(model.diagnostics, designMissingDiagnostics(state, model.config)...)
	}
	state.input = uiInputDigest(input.scope.files(), input.root, state.anchors, state.mapping,
		inventoryDigestOf(state.approved), design)
	state.captures = model.judgeScope(state, results)
}

// inventoryDigestOf returns an inventory's digest, or "" without one.
func inventoryDigestOf(inventory *UiAdapterInventoryV1) string {
	if inventory == nil {
		return ""
	}
	return inventory.Digest
}

// loadInventories reads the durable approved snapshot beside the plan and
// the latest discovered inventory, and compares them.
func (model *uiModel) loadInventories(input uiLoadInput, state *uiScopeState) {
	repo := input.scope.files()
	id := state.scope.ID
	snapshot := filepath.Join(filepath.Dir(state.plan.path), uiInventoriesDir, id+".json")
	state.approved = model.readInventory(repo, input.root, snapshot, state)
	discovered := filepath.Join(input.root, filepath.FromSlash(uiInventoryArtifacts), id+".json")
	state.current = model.readInventory(repo, input.root, discovered, state)
	state.discovered = state.current != nil
	if !state.discovered {
		state.current = state.approved
	}
	state.delta = compareInventories(state.approved, state.current)
}

// readInventory reads a stored inventory, reporting a malformed one.
func (model *uiModel) readInventory(repo repoFiles, root, path string, state *uiScopeState) *UiAdapterInventoryV1 {
	content, err := repo.readFile(path)
	if err != nil {
		return nil
	}
	inventory, problem := parseUIInventory(content, state.scope)
	if problem != "" {
		source := repositoryPath(root, path)
		model.diagnostics = append(model.diagnostics, diagnostic("UI_PLAN_INVALID", "error",
			fmt.Sprintf("Inventory %s of %s is invalid: %s.", source, state.scope.ID, problem), source, 1,
			state.scope.ID))
		return nil
	}
	return &inventory
}

// readRefreshRecords reads the last discovery outcome of each scope.
func readRefreshRecords(repo repoFiles, root string) map[string]*UiRefreshRecord {
	records := make(map[string]*UiRefreshRecord)
	var file UiDiscoveryFile
	if readJSONFrom(repo, filepath.Join(root, filepath.FromSlash(uiDiscoveryPath)), &file) {
		for index := range file.Scopes {
			records[file.Scopes[index].Scope] = &file.Scopes[index]
		}
	}
	return records
}

// behaviorLookup maps each requirement and scenario of a scope to whether
// it is targeted and its applicable targets.
func behaviorLookup(parsed ParsedSpecs) map[string][]string {
	lookup := make(map[string][]string)
	add := func(id string, targeted bool, targets []string) {
		if targeted {
			lookup[id] = append([]string{}, targets...)
		} else {
			lookup[id] = nil
		}
	}
	for _, requirement := range parsed.Requirements {
		add(requirement.ID, requirement.Targeted, requirement.Targets)
		for _, scenario := range requirement.Scenarios {
			add(scenario.ID, scenario.Targeted, scenario.Targets)
		}
	}
	return lookup
}

// uiLinkDiagnostics cross-checks a scope's links with the scope's
// specifications, linkage plan, and targets.
//
// @implements req.uiverification.e6c41d679531
func uiLinkDiagnostics(input uiLoadInput, state *uiScopeState) []Diagnostic {
	scope := state.scope
	// The report lists these findings under the scope's ID, so each one's
	// own part is its detail: without it, a scope with several unknown links
	// shows the same line once per link.
	report := func(code, message string) Diagnostic {
		found := diagnostic(code, "error", message, state.source, scope.extra.line, scope.ID)
		found.detail = strings.TrimPrefix(strings.TrimPrefix(message, "UI scope "+scope.ID+" "), "is invalid: ")
		return found
	}
	diagnostics := make([]Diagnostic, 0)
	lookup := behaviorLookup(input.parsed)
	targeted := false
	for _, id := range scope.linkedBehavior() {
		targets, known := lookup[id]
		if len(input.scope.paths) > 0 && !known && input.declared[id] {
			continue
		}
		removed, isRemoved := input.removed[id]
		switch {
		case isRemoved:
			diagnostics = append(diagnostics, report("PLAN_REMOVED_BEHAVIOR_PLANNED",
				fmt.Sprintf("UI scope %s links to %s of removed requirement %q; remove the link.", scope.ID, id,
					removed.requirement)))
		case !known:
			diagnostics = append(diagnostics, report("UI_PLAN_UNKNOWN_ID",
				fmt.Sprintf("UI scope %s links to %s, which this scope does not declare.", scope.ID, id)))
		case targets != nil:
			targeted = true
			if scope.Target != "" && !contains(targets, scope.Target) {
				diagnostics = append(diagnostics, report("UI_PLAN_UNKNOWN_ID",
					fmt.Sprintf("UI scope %s is for target %s, which %s does not apply to (%s).", scope.ID,
						scope.Target, id, targetListText(targets))))
			}
		}
	}
	for _, id := range scope.Links.BehaviorEvidence {
		if len(input.scope.paths) > 0 && !knownIdentities(input.parsed)[pathBehaviorID(id)] &&
			input.declared[pathBehaviorID(id)] {
			continue
		}
		if !plannedEvidenceID(input.plan, id) {
			diagnostics = append(diagnostics, report("UI_PLAN_UNKNOWN_ID",
				fmt.Sprintf("UI scope %s links to behavioral evidence %s, which the linkage plan does not list.",
					scope.ID, id)))
		}
	}
	switch {
	case scope.Target != "" && !input.scope.targets.configured(scope.Target):
		diagnostics = append(diagnostics, report("UI_PLAN_UNKNOWN_ID",
			fmt.Sprintf("UI scope %s names target %s, which stele.config.json does not configure.", scope.ID,
				scope.Target)))
	case scope.Target == "" && targeted:
		diagnostics = append(diagnostics, report("UI_PLAN_INVALID",
			fmt.Sprintf("UI scope %s is invalid: field target is missing, and its linked behavior declares targets.",
				scope.ID)))
	}
	return diagnostics
}

// plannedEvidenceID tells whether a linkage plan lists an evidence ID.
func plannedEvidenceID(plan LinkagePlan, id string) bool {
	for _, entries := range plan.Evidence {
		for _, entry := range entries {
			if entry.ID == id {
				return true
			}
		}
	}
	return false
}

// uiDesignFindings checks a scope's design locator and preview. A file
// design is hashed against its planned digest; a remote locator is only
// checked against the provider's allowlist and never fetched. It returns the
// file design bytes for the input digest.
//
// @implements req.uiverification.47104febc6fc
func uiDesignFindings(root string, config *UiConfig, state *uiScopeState) ([]byte, []Diagnostic) {
	scope := state.scope
	source := Source{state.source, scope.extra.line}
	findings := make([]Diagnostic, 0)
	state.locator = scope.Design.Locator
	var design []byte
	if scope.Design.Provider == uiFileProvider {
		content, problem, err := readContained(root, scope.Design.Locator, config.limits().ImageBytes)
		current := uiContentDigest(content)
		switch {
		case problem != "":
			state.unsafe = true
			findings = append(findings, uiReferenceDiagnostic(source, scope.ID, "design locator",
				scope.Design.Locator, problem))
		case err != nil:
			findings = append(findings, diagnostic("UI_DESIGN_DIGEST_MISMATCH", "error",
				fmt.Sprintf("Design %s of %s cannot be read, so it cannot match the planned digest %s.",
					scope.Design.Locator, scope.ID, scope.Design.Digest), source.Path, source.Line, scope.ID))
		case current != scope.Design.Digest:
			findings = append(findings, diagnostic("UI_DESIGN_DIGEST_MISMATCH", "error",
				fmt.Sprintf("Design %s of %s has digest %s, not the planned %s.", scope.Design.Locator, scope.ID,
					current, scope.Design.Digest), source.Path, source.Line, scope.ID))
		default:
			design = content
		}
	} else if problem, redacted := remoteLocatorProblem(config, scope.Design.Provider,
		scope.Design.Locator); problem != "" {
		state.locator, state.unsafe = redacted, true
		findings = append(findings, uiReferenceDiagnostic(source, scope.ID, "design locator", redacted, problem))
	}
	if scope.Design.Preview != "" {
		if _, problem := containedPath(root, scope.Design.Preview); problem != "" {
			findings = append(findings, uiReferenceDiagnostic(source, scope.ID, "design preview",
				scope.Design.Preview, problem))
		}
	}
	return design, findings
}

// behaviorTexts returns the whitespace-normalized text of every requirement
// and scenario of a scope.
func behaviorTexts(parsed ParsedSpecs) map[string]string {
	texts := make(map[string]string)
	for _, requirement := range parsed.Requirements {
		texts[requirement.ID] = strings.Join(strings.Fields(requirement.Title+" "+requirement.Text), " ")
		for _, scenario := range requirement.Scenarios {
			texts[scenario.ID] = normalizedScenarioText(scenario)
		}
	}
	return texts
}

// uiMappingDigest fingerprints what a reviewer approves for a scope: its
// kind, links and the normalized text of the linked behavior, the design
// source, the entrypoint and target, every variant's environment, and the
// inventory digest, and a declared design coverage policy. The title and
// preview are presentation only.
//
// @implements req.uiverification.54c3d4cf9e98
// @implements req.designcoverage.613b1f4c22b9
func uiMappingDigest(scope UiScope, texts map[string]string, inventoryDigest string) string {
	type linkedText struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	type variantEnvironment struct {
		Key         string        `json:"key"`
		Environment UiEnvironment `json:"environment"`
	}
	sorted := func(values []string) []string {
		copied := append([]string{}, values...)
		sort.Strings(copied)
		return copied
	}
	behavior := make([]linkedText, 0)
	for _, id := range sorted(scope.linkedBehavior()) {
		behavior = append(behavior, linkedText{id, texts[id]})
	}
	variants := make([]variantEnvironment, 0, len(scope.Variants))
	for _, variant := range scope.Variants {
		variants = append(variants, variantEnvironment{variant.Key, scope.environment(variant)})
	}
	design := scope.Design
	design.Preview = ""
	payload, _ := json.Marshal(struct {
		Kind             string               `json:"kind"`
		Behavior         []linkedText         `json:"behavior"`
		BehaviorEvidence []string             `json:"behaviorEvidence"`
		Design           UiDesign             `json:"design"`
		Entrypoint       UiEntrypoint         `json:"entrypoint"`
		Target           string               `json:"target"`
		Variants         []variantEnvironment `json:"variants"`
		InventoryDigest  string               `json:"inventoryDigest"`
		// DesignCoverage is only present when the scope declares a policy,
		// so every other scope keeps its digest.
		DesignCoverage *UiDesignCoveragePolicy `json:"designCoverage,omitempty"`
	}{
		scope.Kind, behavior, sorted(scope.Links.BehaviorEvidence), design, scope.Entrypoint, scope.Target, variants,
		inventoryDigest, scope.DesignCoverage,
	})
	return uiContentDigest(payload)
}

// uiApprovalState is approved when the approval matches the current mapping
// and inventory and the approved snapshot holds that inventory, pending
// without an approval, and stale otherwise.
func uiApprovalState(state *uiScopeState) string {
	approval := state.scope.Approval
	switch {
	case approval == nil:
		return "pending"
	case state.current == nil || state.approved == nil || approval.Digest != state.mapping ||
		approval.InventoryDigest != state.current.Digest || state.approved.Digest != approval.InventoryDigest:
		return "stale"
	}
	return "approved"
}

// uiApprovalDiagnostics reports a scope without a current inventory, without
// an approval, or with a stale approval. They apply in both stages.
//
// @implements req.uiverification.54c3d4cf9e98
func uiApprovalDiagnostics(state *uiScopeState) []Diagnostic {
	scope := state.scope
	// The report lists these findings under the scope's ID, so each one's
	// own part is its detail: without it, a scope with several unknown links
	// shows the same line once per link.
	report := func(code, message string) Diagnostic {
		found := diagnostic(code, "error", message, state.source, scope.extra.line, scope.ID)
		found.detail = strings.TrimPrefix(strings.TrimPrefix(message, "UI scope "+scope.ID+" "), "is invalid: ")
		return found
	}
	diagnostics := make([]Diagnostic, 0)
	if state.current == nil {
		diagnostics = append(diagnostics, report("UI_INVENTORY_MISSING",
			fmt.Sprintf("UI scope %s has no adapter inventory; run stele ui discover.", scope.ID)))
	}
	switch state.approval {
	case "pending":
		diagnostics = append(diagnostics, report("UI_MAPPING_UNAPPROVED",
			fmt.Sprintf("UI scope %s (%s, design %s %s) is not approved.", scope.ID,
				strings.Join(scope.linkedBehavior(), ", "), scope.Design.Provider, state.locator)))
	case "stale":
		reason := "its mapping changed"
		if summary := state.delta.summary(); summary != "" {
			reason = "its inventory changed: " + summary
		}
		diagnostics = append(diagnostics, report("UI_MAPPING_APPROVAL_STALE",
			fmt.Sprintf("UI scope %s changed since it was approved (%s); run stele ui approve again.", scope.ID,
				reason)))
	}
	return diagnostics
}

// uiInputDigest fingerprints a scope's UI inputs: the files that carry its
// @presents and @captures anchors, its mapping digest, its approved
// inventory digest, and the bytes of a file design. Unrelated edits leave it
// unchanged.
//
// @implements req.uiverification.5f8895fc9d58
func uiInputDigest(repo repoFiles, root string, anchors []Anchor, mapping, approved string, design []byte) string {
	paths := make([]string, 0, len(anchors))
	for _, anchor := range anchors {
		paths = append(paths, anchor.Path)
	}
	sort.Strings(paths)
	hash := sha256.New()
	previous := ""
	for _, path := range paths {
		if path == previous {
			continue
		}
		previous = path
		content, _ := repo.readFile(filepath.Join(root, filepath.FromSlash(path)))
		for _, part := range [][]byte{[]byte(path), content} {
			_, _ = hash.Write(part)
			_, _ = hash.Write([]byte{0})
		}
	}
	for _, part := range [][]byte{[]byte(mapping), []byte(approved), design} {
		_, _ = hash.Write(part)
		_, _ = hash.Write([]byte{0})
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil))
}

// judgeScope judges the captures an approved scope requires. A scope that is
// not approved has its current inventory's captures shown as not run, or
// stale when an earlier result exists, since nothing of it is current.
func (model *uiModel) judgeScope(state *uiScopeState, results map[string]UiStoredCapture) []uiCaptureState {
	approved := state.approval == "approved"
	inventory := state.current
	if approved {
		inventory = state.approved
	}
	captures := make([]uiCaptureState, 0)
	for _, capture := range requiredCaptures(state.scope, inventory) {
		judged := uiCaptureState{capture: capture, state: "not-run"}
		if stored, found := results[capture.ID]; found {
			judged.result = &stored
			judged.state = "stale"
		}
		if approved {
			judged.state, judged.findings = judgeCapture(uiJudgeContext{
				root: model.root, scope: state.scope, capture: capture, inventoryDigest: state.approved.Digest,
				mappingDigest: state.mapping, inputDigest: state.input, plan: state.plan.plan,
				limits: model.config.limits(),
			}, judged.result)
		}
		captures = append(captures, judged)
	}
	return captures
}

// judgePreviews judges the stored preview captures of a scope's current
// inventory like captures, but against the current inventory instead of the
// approved snapshot, whatever the mapping's approval. A capture without a
// stored preview is left out. Previews never count toward a verdict.
//
// @implements req.uiverification.77b70cddbee6
func (model *uiModel) judgePreviews(state *uiScopeState, previews map[string]UiStoredCapture) []uiCaptureState {
	judged := make([]uiCaptureState, 0)
	for _, capture := range requiredCaptures(state.scope, state.current) {
		stored, found := previews[capture.ID]
		if !found {
			continue
		}
		preview := uiCaptureState{capture: capture, result: &stored}
		preview.state, preview.findings = judgeCapture(uiJudgeContext{
			root: model.root, scope: state.scope, capture: capture, inventoryDigest: state.current.Digest,
			mappingDigest: state.mapping, inputDigest: state.input, plan: state.plan.plan,
			limits: model.config.limits(),
		}, &stored)
		judged = append(judged, preview)
	}
	return judged
}

// selectedScopes lists the scopes in the --target selection, in order.
func (model *uiModel) selectedScopes() []*uiScopeState {
	scopes := make([]*uiScopeState, 0, len(model.scopes))
	for _, id := range sortedScopeIDs(model.scopes) {
		if model.scopes[id].selected {
			scopes = append(scopes, model.scopes[id])
		}
	}
	return scopes
}

// verdict folds the verdicts of the selected scopes, of one target when
// target is set.
//
// @implements req.verify.27a52b8cfbd6
func (model *uiModel) verdict(target string) string {
	states := make([]string, 0)
	for _, state := range model.selectedScopes() {
		if target == "" || state.scope.Target == target {
			states = append(states, state.verdict())
		}
	}
	return foldUIStates(states)
}

// verdict folds a scope's capture states; a scope that is not approved also
// counts as not run.
func (state *uiScopeState) verdict() string {
	states := make([]string, 0, len(state.captures)+1)
	if state.approval != "approved" {
		states = append(states, "not-run")
	}
	for _, capture := range state.captures {
		states = append(states, capture.state)
	}
	return foldUIStates(states)
}

// linkageDiagnostics returns the UI findings of a stage.
func (model *uiModel) linkageDiagnostics(mode string) []Diagnostic {
	diagnostics := append([]Diagnostic{}, model.diagnostics...)
	anchors := model.anchors
	anchors.mode = mode
	diagnostics = append(diagnostics, uiAnchorDiagnostics(anchors)...)
	if mode == "implementation" {
		diagnostics = append(diagnostics, model.implementation...)
	}
	return diagnostics
}
