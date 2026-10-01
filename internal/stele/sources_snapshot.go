package stele

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// ReviewSourceDrift is the drift state of a reference's lock entry.
type ReviewSourceDrift struct {
	Status     string `json:"status"`
	ObservedAt string `json:"observedAt"`
}

// ReviewSourceResolution is what the lock recorded for a reference in use.
type ReviewSourceResolution struct {
	Title   string             `json:"title"`
	Version string             `json:"version,omitempty"`
	Digest  string             `json:"digest"`
	Drift   *ReviewSourceDrift `json:"drift,omitempty"`
}

// ReviewSourceRef is one source reference as snapshots show it: the source
// and the reference text, or none with its note, the resolve part as
// written, and for a reference in use what the lock recorded for it, or
// unresolved when the lock has no entry.
type ReviewSourceRef struct {
	Source      string                  `json:"source"`
	SourceTitle string                  `json:"sourceTitle,omitempty"`
	Reference   string                  `json:"reference,omitempty"`
	Note        string                  `json:"note,omitempty"`
	Resolve     string                  `json:"resolve,omitempty"`
	URL         string                  `json:"url,omitempty"`
	Resolved    *ReviewSourceResolution `json:"resolved,omitempty"`
	Unresolved  bool                    `json:"unresolved,omitempty"`
}

// lockKey is the source and locator of a resolved reference's lock entry:
// the text of its resolve part after `<source>:`.
func (reference ReviewSourceRef) lockKey() string {
	return reference.Source + "\x00" + strings.TrimPrefix(reference.Resolve, reference.Source+":")
}

// ReviewLineageStep is one archived change that shaped a current
// requirement or scenario.
type ReviewLineageStep struct {
	ChangeID    string            `json:"changeId"`
	ArchivedAs  string            `json:"archivedAs"`
	Date        string            `json:"date"`
	Kind        string            `json:"kind"`
	RenamedFrom string            `json:"renamedFrom,omitempty"`
	Sources     []ReviewSourceRef `json:"sources,omitempty"`
}

// ReviewPendingChange is an active change that is about to change a current
// requirement or scenario.
type ReviewPendingChange struct {
	ChangeID string            `json:"changeId"`
	Kind     string            `json:"kind"`
	Sources  []ReviewSourceRef `json:"sources,omitempty"`
}

// sourceView resolves references against the registry and the lock for
// snapshots.
type sourceView struct {
	registry *sourceRegistry
	lock     SourceLock
}

// loadSourceView reads the lock through the scope's files. A missing or
// invalid lock leaves every reference in use unresolved; verification
// reports why.
func loadSourceView(scope verificationScope, root string) sourceView {
	lock, err := readSourceLock(scope.files(), root)
	if err != nil {
		lock = SourceLock{}
	}
	return sourceView{registry: scope.sourceRegistry(), lock: lock}
}

// refs shows references with what the lock recorded for them, nil for none,
// so a project without references keeps its snapshot bytes.
//
// @implements req.specsources.f5acd1d12749
func (view sourceView) refs(references []SourceRef) []ReviewSourceRef {
	if len(references) == 0 {
		return nil
	}
	shown := make([]ReviewSourceRef, 0, len(references))
	for _, reference := range references {
		shown = append(shown, view.ref(reference))
	}
	return shown
}

// ref shows one reference: a link as its URL, and a reference in use with
// its lock entry, or as unresolved.
//
// @implements req.projectsnapshot.81dd0068cc8e
// @implements req.specsources.66dec2ed2552
func (view sourceView) ref(reference SourceRef) ReviewSourceRef {
	item := ReviewSourceRef{
		Source: reference.Source, SourceTitle: view.registry.sources[reference.Source].Title,
		Reference: reference.Reference, Note: reference.Note, Resolve: reference.Resolve, URL: reference.Link,
	}
	if !view.registry.inUse(reference) {
		return item
	}
	entry, found := view.lock.entry(reference.key())
	if !found {
		item.Unresolved = true
		return item
	}
	item.URL = entry.URL
	item.Resolved = &ReviewSourceResolution{Title: entry.Title, Version: entry.Version, Digest: entry.Digest}
	if entry.Drift != nil {
		item.Resolved.Drift = &ReviewSourceDrift{Status: entry.Drift.Status, ObservedAt: entry.Drift.ObservedAt}
	}
	return item
}

// itemSources maps each indexed requirement and scenario, by ID and source
// path, to its references.
func itemSources(index Index) map[string][]SourceRef {
	sources := make(map[string][]SourceRef)
	for _, requirement := range index.Requirements {
		sources[requirement.ID+"\x00"+requirement.Source.Path] = requirement.sources
	}
	for _, scenario := range index.Scenarios {
		sources[scenario.ID+"\x00"+scenario.Source.Path] = scenario.sources
	}
	return sources
}

// attachReviewSources gives a review its provenance: the change's
// change-level references, each requirement's and scenario's references,
// the lineage of the current specifications, and the lock entries of every
// reference it shows.
//
// @implements req.reviewservice.6239c18314cc
func attachReviewSources(snapshot *ReviewSnapshotV1, context reviewContext) {
	view := loadSourceView(context.scope, context.root)
	own := itemSources(context.index)
	if !context.scope.currentSpecs {
		snapshot.ChangeSources = view.refs(context.index.changeSources[context.request.Scope.ID])
	}
	var history provenance
	if context.scope.currentSpecs && usesSources(context.root, context.scope) {
		history = loadProvenance(context.root, context.scope, view)
	}
	if snapshot.Plan != nil {
		attachPlanSources(snapshot.Plan, own, view)
	}
	if snapshot.Implementation != nil {
		for specificationIndex := range snapshot.Implementation.Specifications {
			specification := &snapshot.Implementation.Specifications[specificationIndex]
			for requirementIndex := range specification.Requirements {
				requirement := &specification.Requirements[requirementIndex]
				requirement.Sources = view.refs(own[requirement.ID+"\x00"+requirement.Source.Path])
				requirement.Lineage, requirement.Pending = history.lineage[requirement.ID],
					history.pending[requirement.ID]
				for scenarioIndex := range requirement.Scenarios {
					scenario := &requirement.Scenarios[scenarioIndex]
					scenario.Sources = view.refs(own[scenario.ID+"\x00"+scenario.Source.Path])
					scenario.Lineage, scenario.Pending = history.lineage[scenario.ID], history.pending[scenario.ID]
				}
			}
		}
	}
	snapshot.SourceEntries = view.entries(shownSourceKeys(*snapshot))
}

// attachPlanSources gives a plan's requirements and scenarios their
// references, in both its nested and its flat scenario lists.
func attachPlanSources(plan *ReviewPlan, own map[string][]SourceRef, view sourceView) {
	for index := range plan.Scenarios {
		scenario := &plan.Scenarios[index]
		scenario.Sources = view.refs(own[scenario.ID+"\x00"+scenario.Source.Path])
	}
	for requirementIndex := range plan.Requirements {
		requirement := &plan.Requirements[requirementIndex]
		requirement.Sources = view.refs(own[requirement.ID+"\x00"+requirement.Source.Path])
		for index := range requirement.Scenarios {
			scenario := &requirement.Scenarios[index]
			scenario.Sources = view.refs(own[scenario.ID+"\x00"+scenario.Source.Path])
		}
	}
}

// shownSourceKeys lists the source and locator of every reference a
// snapshot shows.
func shownSourceKeys(snapshot ReviewSnapshotV1) map[string]bool {
	keys := map[string]bool{}
	addSourceKeys(keys, snapshot.ChangeSources)
	if snapshot.Plan != nil {
		for _, requirement := range snapshot.Plan.Requirements {
			addSourceKeys(keys, requirement.Sources)
		}
		for _, scenario := range snapshot.Plan.Scenarios {
			addSourceKeys(keys, scenario.Sources)
		}
	}
	if snapshot.Implementation != nil {
		for _, specification := range snapshot.Implementation.Specifications {
			for _, requirement := range specification.Requirements {
				addHistoryKeys(keys, requirement.Sources, requirement.Lineage, requirement.Pending)
				for _, scenario := range requirement.Scenarios {
					addHistoryKeys(keys, scenario.Sources, scenario.Lineage, scenario.Pending)
				}
			}
		}
	}
	return keys
}

// addSourceKeys adds the source and locator of resolved references to keys.
func addSourceKeys(keys map[string]bool, references []ReviewSourceRef) {
	for _, reference := range references {
		if reference.Resolved != nil {
			keys[reference.lockKey()] = true
		}
	}
}

// addHistoryKeys adds an item's own references and those of its lineage and
// pending changes to keys.
func addHistoryKeys(keys map[string]bool, own []ReviewSourceRef, lineage []ReviewLineageStep,
	pending []ReviewPendingChange,
) {
	addSourceKeys(keys, own)
	for _, step := range lineage {
		addSourceKeys(keys, step.Sources)
	}
	for _, change := range pending {
		addSourceKeys(keys, change.Sources)
	}
}

// entries lists the lock entries of the shown keys in lock order, nil when
// there are none.
func (view sourceView) entries(keys map[string]bool) []SourceLockEntry {
	var shown []SourceLockEntry
	for _, entry := range view.lock.Entries {
		if keys[entry.key()] {
			shown = append(shown, entry)
		}
	}
	return shown
}

// focusSourceEntries keeps the entries of the references a focused review
// still shows.
func focusSourceEntries(focused ReviewSnapshotV1) []SourceLockEntry {
	keys := shownSourceKeys(focused)
	var kept []SourceLockEntry
	for _, entry := range focused.SourceEntries {
		if keys[entry.key()] {
			kept = append(kept, entry)
		}
	}
	return kept
}

// usesSources reports whether a project uses sources: it configures one, has
// a lock, or holds a reference. Lineage is shown only then, so a project
// without sources keeps its snapshot bytes.
//
// @implements req.specsources.f5acd1d12749
func usesSources(root string, scope verificationScope) bool {
	if len(scope.sourceRegistry().sources) > 0 || scope.files().isFile(filepath.Join(root,
		filepath.FromSlash(sourceLockFile))) {
		return true
	}
	return len(sourceUses(root, scope)) > 0
}

// provenance is the lineage and pending changes of the current
// specifications' requirements and scenarios, by ID.
type provenance struct {
	lineage map[string][]ReviewLineageStep
	pending map[string][]ReviewPendingChange
}

// lineageWalk is the state of a walk through the archive in order: the
// current title of each requirement ID per capability, and the latest
// declared text of each scenario.
type lineageWalk struct {
	titles    map[string]map[string]string
	scenarios map[string]string
	result    provenance
}

// loadProvenance derives the lineage of the current specifications from the
// archived delta specs only, and their pending changes from the active
// changes' delta specs.
//
// @implements req.projectsnapshot.cba5f5edb9e9
func loadProvenance(root string, scope verificationScope, view sourceView) provenance {
	walk := lineageWalk{
		titles: map[string]map[string]string{}, scenarios: map[string]string{},
		result: provenance{lineage: map[string][]ReviewLineageStep{}, pending: map[string][]ReviewPendingChange{}},
	}
	files := scope.files()
	for _, folder := range archiveFolders(files, root) {
		directory := filepath.Join(root, "openspec", "changes", "archive", folder.name)
		content, _ := files.readFile(filepath.Join(directory, "proposal.md"))
		references, _ := proposalSources(string(content), "")
		sources := view.refs(references)
		for _, path := range specFilesBelow(files, filepath.Join(directory, "specs")) {
			walk.archive(files, root, folder, path, sources)
		}
	}
	walk.activeChanges(root, scope, view)
	return walk.result
}

// archive walks one archived delta spec.
func (walk *lineageWalk) archive(files repoFiles, root string, folder archiveFolder, path string,
	sources []ReviewSourceRef,
) {
	content, err := files.readFile(path)
	if err != nil {
		return
	}
	capability := capabilityOf(repositoryPath(root, path))
	titles := walk.titles[capability]
	if titles == nil {
		titles = map[string]string{}
		walk.titles[capability] = titles
	}
	step := func(kind, renamedFrom string) ReviewLineageStep {
		return ReviewLineageStep{
			ChangeID: folder.change, ArchivedAs: folder.name, Date: folder.date, Kind: kind,
			RenamedFrom: renamedFrom, Sources: sources,
		}
	}
	walk.requirements(titles, deltaItems(strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")),
		step)
	parsed, _, _, _, err := parseSpecFile(files, path, repositoryPath(root, path), "")
	if err != nil {
		return
	}
	for _, requirement := range parsed {
		for _, scenario := range requirement.Scenarios {
			previous, seen := walk.scenarios[scenario.ID]
			if seen && previous == scenario.Text {
				continue
			}
			walk.scenarios[scenario.ID] = scenario.Text
			walk.add(scenario.ID, step(choose(seen, specChangeModified, specChangeAdded), ""))
		}
	}
}

// requirements records the lineage steps of the requirements one archived
// delta spec declares, and follows renames in the capability's titles.
func (walk *lineageWalk) requirements(titles map[string]string, items []deltaItem,
	step func(kind, renamedFrom string) ReviewLineageStep,
) {
	renamedFrom := map[string]string{}
	for _, item := range items {
		if item.kind == specChangeRenamed && item.title != "" {
			renamedFrom[item.title] = item.from
		}
	}
	declared := map[string]bool{}
	for _, item := range items {
		switch {
		case (item.kind == specChangeAdded || item.kind == specChangeModified) && item.block.id != "":
			if from, renamed := renamedFrom[item.title]; renamed {
				delete(titles, from)
			}
			titles[item.title] = item.block.id
			declared[item.block.id] = true
			walk.add(item.block.id, step(item.kind, renamedFrom[item.title]))
		case item.kind == specChangeRenamed && item.title != "":
			id, known := titles[item.from]
			if !known || declared[id] || hasBlock(items, item.title) {
				continue
			}
			delete(titles, item.from)
			titles[item.title] = id
			walk.add(id, step(specChangeRenamed, item.from))
		}
	}
}

// hasBlock reports whether a delta declares a requirement block with a
// title.
func hasBlock(items []deltaItem, title string) bool {
	return slices.ContainsFunc(items, func(item deltaItem) bool {
		return item.block != nil && item.block.id != "" && item.title == title
	})
}

// add appends a lineage step for an ID.
func (walk *lineageWalk) add(id string, step ReviewLineageStep) {
	walk.result.lineage[id] = append(walk.result.lineage[id], step)
}

// activeChanges lists, for each current requirement and scenario, the active
// changes that modify or rename it or remove its requirement.
func (walk *lineageWalk) activeChanges(root string, scope verificationScope, view sourceView) {
	current := scope
	current.currentSpecs, current.changeID = true, ""
	parsed, err := current.spec().ParseSpecs(root, current)
	if err != nil {
		return
	}
	byID := map[string]Requirement{}
	titles := map[string]map[string]string{}
	for _, requirement := range parsed.Requirements {
		byID[requirement.ID] = requirement
		capability := capabilityOf(requirement.Source.Path)
		if titles[capability] == nil {
			titles[capability] = map[string]string{}
		}
		titles[capability][requirement.Title] = requirement.ID
	}
	changes := scope.spec().Changes(root)
	slices.Sort(changes)
	for _, id := range changes {
		change := scope
		change.currentSpecs, change.changeID = false, id
		references, _ := readChangeSources(root, change)
		sources := view.refs(references)
		for _, path := range change.spec().SpecFiles(root, change) {
			capability := capabilityOf(repositoryPath(root, path))
			walk.pendingOf(scope.files(), path, pendingContext{
				change: id, sources: sources, titles: titles[capability], current: byID,
			})
		}
	}
}

// pendingContext is what one active change's delta spec is compared with.
type pendingContext struct {
	change  string
	sources []ReviewSourceRef
	titles  map[string]string
	current map[string]Requirement
}

// pendingOf records the pending changes of one active delta spec.
func (walk *lineageWalk) pendingOf(files repoFiles, path string, context pendingContext) {
	content, err := files.readFile(path)
	if err != nil {
		return
	}
	items := deltaItems(strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n"))
	blocks := map[string]Requirement{}
	if parsed, _, _, _, err := parseSpecFile(files, path, path, ""); err == nil {
		for _, requirement := range parsed {
			blocks[requirement.ID] = requirement
		}
	}
	pending := func(id, kind string) {
		walk.result.pending[id] = append(walk.result.pending[id], ReviewPendingChange{
			ChangeID: context.change, Kind: kind, Sources: context.sources,
		})
	}
	for _, item := range items {
		id := ""
		switch {
		case item.block != nil:
			id = item.block.id
		case item.kind == specChangeRenamed:
			id = context.titles[item.from]
		default:
			id = context.titles[item.title]
		}
		current, exists := context.current[id]
		if !exists || item.kind == specChangeAdded {
			continue
		}
		pending(id, item.kind)
		for _, scenario := range current.Scenarios {
			switch item.kind {
			case specChangeRemoved:
				pending(scenario.ID, specChangeRemoved)
			case specChangeModified:
				if changed, kind := scenarioChange(blocks[id], scenario); changed {
					pending(scenario.ID, kind)
				}
			}
		}
	}
}

// scenarioChange compares a current scenario with the version of a
// modifying block: modified when its text differs, removed when the block
// drops it.
func scenarioChange(block Requirement, scenario Scenario) (bool, string) {
	for _, candidate := range block.Scenarios {
		if candidate.ID == scenario.ID {
			return candidate.Text != scenario.Text, specChangeModified
		}
	}
	return true, specChangeRemoved
}

// addSourceAttention adds an item for every reference without a lock entry
// and every reference whose entry has drift: on the change for a change-level
// reference, on the requirement or scenario that holds it, and, for the
// current specifications, once per drifted archived change's reference on the
// first requirement whose lineage names that change.
//
// @implements req.reviewservice.6239c18314cc
// @implements req.projectsnapshot.81dd0068cc8e
func addSourceAttention(list attentionList, snapshot ReviewSnapshotV1) {
	addReferenceAttention(list, ReviewTarget{Kind: "change", ID: snapshot.Scope.ID}, snapshot.ChangeSources)
	if snapshot.Plan != nil {
		for _, requirement := range snapshot.Plan.Requirements {
			target := ReviewTarget{
				Kind: "requirement", ID: requirement.ID, Path: requirement.Source.Path, RequirementID: requirement.ID,
			}
			addReferenceAttention(list, target, requirement.Sources)
			for _, scenario := range requirement.Scenarios {
				addReferenceAttention(list, scenarioTarget(target, scenario.ID), scenario.Sources)
			}
		}
		return
	}
	lineageReported := map[string]bool{}
	for _, specification := range snapshot.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			target := ReviewTarget{
				Kind: "requirement", ID: requirement.ID, Path: specification.Path, RequirementID: requirement.ID,
			}
			addReferenceAttention(list, target, requirement.Sources)
			addLineageAttention(list, target, requirement.Lineage, lineageReported)
			for _, scenario := range requirement.Scenarios {
				addReferenceAttention(list, scenarioTarget(target, scenario.ID), scenario.Sources)
			}
		}
	}
}

// scenarioTarget points an item at a scenario of a requirement.
func scenarioTarget(requirement ReviewTarget, id string) ReviewTarget {
	return ReviewTarget{
		Kind: "scenario", ID: id, Path: requirement.Path, RequirementID: requirement.RequirementID, ScenarioID: id,
	}
}

// addReferenceAttention adds the items of the references one holder shows.
func addReferenceAttention(list attentionList, target ReviewTarget, references []ReviewSourceRef) {
	for _, reference := range references {
		switch {
		case reference.Unresolved:
			list.add(attentionMissing, "source-unresolved", target,
				"The source reference %s %s has no lock entry; run stele sources resolve", reference.Source,
				reference.Resolve)
		case reference.Resolved != nil && reference.Resolved.Drift != nil:
			list.add(attentionStaleness, "source-drift", target,
				"The source %s %s has %s since it was recorded; check the behavior and accept or change it",
				reference.Source, reference.Resolve, driftPhrase(reference.Resolved.Drift.Status))
		}
	}
}

// addLineageAttention adds one item for each drifted reference of an
// archived change, on the first requirement whose lineage names the change.
func addLineageAttention(list attentionList, target ReviewTarget, lineage []ReviewLineageStep,
	reported map[string]bool,
) {
	for _, step := range lineage {
		for _, reference := range step.Sources {
			key := step.ArchivedAs + "\x00" + reference.Source + "\x00" + reference.Resolve
			if reference.Resolved == nil || reference.Resolved.Drift == nil || reported[key] {
				continue
			}
			reported[key] = true
			list.add(attentionStaleness, "source-drift", target,
				"The source %s %s of archived change %s has %s since it was recorded; check the behavior and "+
					"accept or change it", reference.Source, reference.Resolve, step.ChangeID,
				driftPhrase(reference.Resolved.Drift.Status))
		}
	}
}

// driftPhrase says what a drift status means.
func driftPhrase(status string) string {
	return choose(status == driftMissing, "disappeared", "changed")
}

// sourceDriftAttention keeps a change review's source drift items as
// project attention.
func sourceDriftAttention(scope ReviewScope, items []ReviewAttentionItem) []ProjectAttentionItem {
	var kept []ProjectAttentionItem
	for _, item := range items {
		if item.Code == "source-drift" {
			kept = append(kept, ProjectAttentionItem{
				Scope: scope, Class: item.Class, Code: item.Code, Reason: item.Reason, Target: item.Target,
			})
		}
	}
	return kept
}

// ProjectSourceHolder is what references a locator: a requirement or
// scenario by ID, or a change by ID, with its scope, and whether a change is
// archived.
type ProjectSourceHolder struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Scope    string `json:"scope"`
	Archived bool   `json:"archived,omitempty"`
}

// ProjectSourceReference is one distinct reference and resolve part of a
// source, as references show it, and what references it.
type ProjectSourceReference struct {
	Reference    string                  `json:"reference"`
	Resolve      string                  `json:"resolve,omitempty"`
	URL          string                  `json:"url,omitempty"`
	Resolved     *ReviewSourceResolution `json:"resolved,omitempty"`
	Unresolved   bool                    `json:"unresolved,omitempty"`
	ReferencedBy []ProjectSourceHolder   `json:"referencedBy"`
}

// ProjectSourceCoverage is one source the configuration declares or a
// reference uses, and the references the project makes to it.
type ProjectSourceCoverage struct {
	Source     string                   `json:"source"`
	Title      string                   `json:"title,omitempty"`
	Adapter    string                   `json:"adapter,omitempty"`
	Revision   string                   `json:"revision,omitempty"`
	References []ProjectSourceReference `json:"references"`
}

// projectSourceCoverage lists every source the configuration declares or a
// reference uses, with the references the project makes to it, or nil when
// the project has no references.
//
// @implements req.projectsnapshot.81dd0068cc8e
func projectSourceCoverage(root string, base verificationScope) []ProjectSourceCoverage {
	uses := sourceUses(root, base)
	if len(uses) == 0 {
		return nil
	}
	view := loadSourceView(base, root)
	names := map[string]bool{}
	for name := range view.registry.sources {
		names[name] = true
	}
	for _, use := range uses {
		if !use.reference.none() {
			names[use.reference.Source] = true
		}
	}
	coverage := make([]ProjectSourceCoverage, 0, len(names))
	for _, name := range slices.Sorted(maps.Keys(names)) {
		source := view.registry.sources[name]
		item := ProjectSourceCoverage{
			Source: name, Title: source.Title, Adapter: source.Adapter, Revision: source.Revision,
			References: []ProjectSourceReference{},
		}
		positions := map[string]int{}
		for _, use := range uses {
			if use.reference.Source != name {
				continue
			}
			key := use.reference.Reference + "\x00" + use.reference.Resolve
			position, found := positions[key]
			if !found {
				shown := view.ref(use.reference)
				position = len(item.References)
				positions[key] = position
				item.References = append(item.References, ProjectSourceReference{
					Reference: shown.Reference, Resolve: shown.Resolve, URL: shown.URL, Resolved: shown.Resolved,
					Unresolved: shown.Unresolved, ReferencedBy: []ProjectSourceHolder{},
				})
			}
			item.References[position].ReferencedBy = append(item.References[position].ReferencedBy,
				ProjectSourceHolder{Kind: use.kind, ID: use.id, Scope: use.scope, Archived: use.archived})
		}
		slices.SortFunc(item.References, func(left, right ProjectSourceReference) int {
			return strings.Compare(left.Reference+"\x00"+left.Resolve, right.Reference+"\x00"+right.Resolve)
		})
		coverage = append(coverage, item)
	}
	return coverage
}
