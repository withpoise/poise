package stele

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ChangeDependency is one active change that another depends on, or that
// depends on it: its ID, its lifecycle stage, the links that make the
// dependency, and whether a `## Depends on` section declares it.
type ChangeDependency struct {
	ChangeID string                 `json:"changeId"`
	Stage    string                 `json:"stage"`
	Links    []ChangeDependencyLink `json:"links,omitempty"`
	Edits    []ChangeDependencyEdit `json:"edits,omitempty"`
	Declared bool                   `json:"declared,omitempty"`
}

// ChangeDependencyEdit is one requirement that the relying change modifies,
// removes, or renames, and that only the change it relies on adds: OpenSpec
// archives the edit only once that requirement is current.
type ChangeDependencyEdit struct {
	Capability  string `json:"capability"`
	Requirement string `json:"requirement"`
	Operation   string `json:"operation"`
}

// ChangeDependencyLink is one link from a requirement of the relying change
// to a requirement of the change it relies on.
type ChangeDependencyLink struct {
	Requirement string `json:"requirement"`
	ReliesOn    string `json:"reliesOn"`
}

// changeGraph is the dependency graph of a project's active changes,
// computed from their delta specs and proposals on every run.
type changeGraph struct {
	changes []string
	nodes   map[string]*changeNode
	// declares lists, per requirement ID, the requirements of active changes
	// that declare it, in change ID order.
	declares map[string][]specLinkEnd
	// adds lists, per capability and requirement name, the active changes
	// that add a requirement of that name to the capability.
	adds map[string][]string
	// edges holds the dependency of one change on another.
	edges map[string]map[string]*ChangeDependency
	// cycles maps every member of a dependency cycle to the cycle's members.
	cycles map[string][]string
}

// changeNode is what the graph reads of one active change.
type changeNode struct {
	declared map[string]bool
	removed  map[string]bool
	relying  []changeLinkRef
	// dependsOn lists the entries of the proposal's `## Depends on` section,
	// and unknown those that name the change itself or no active or archived
	// change.
	dependsOn []declaredDependency
	unknown   []declaredDependency
	// edits lists the requirements the change modifies, removes, or renames
	// that the current specifications do not have.
	edits []ChangeDependencyEdit
}

// changeLinkRef is one link of an active change's requirement.
type changeLinkRef struct {
	from specLinkEnd
	id   string
}

// declaredDependency is one entry of a `## Depends on` section.
type declaredDependency struct {
	name string
	at   Source
}

// loadChangeGraph reads every active change once and derives their
// dependencies: a link that only one other active change resolves, and a
// `## Depends on` entry that names an active change.
//
// @implements req.speclinks.4365d8a8947d
func loadChangeGraph(root string, scope verificationScope) *changeGraph {
	// Every scope of a composition sees the same changes; the graph does not
	// depend on the scope beyond the files it reads.
	return memoized(scope.files(), "changeGraph\x00"+root, func() *changeGraph { return readChangeGraph(root, scope) })
}

func readChangeGraph(root string, scope verificationScope) *changeGraph {
	backend := scope.spec()
	files := scope.files()
	specs := scope
	specs.currentSpecs, specs.changeID = true, ""
	current, _ := parseCurrentSpecs(files, root, backend.SpecFiles(root, specs))
	currentIDs := make(map[string]bool, len(current.Requirements))
	for _, requirement := range current.Requirements {
		currentIDs[requirement.ID] = requirement.ID != ""
	}
	changes := slices.Sorted(slices.Values(backend.Changes(root)))
	graph := &changeGraph{
		changes: changes, nodes: map[string]*changeNode{}, declares: map[string][]specLinkEnd{},
		adds: map[string][]string{}, edges: map[string]map[string]*ChangeDependency{}, cycles: map[string][]string{},
	}
	for _, id := range changes {
		graph.nodes[id] = graph.readChange(root, scope, id, current.Requirements)
	}
	archived := archivedChangeNames(files, root)
	for _, id := range changes {
		node := graph.nodes[id]
		for _, link := range node.relying {
			if node.declared[link.id] || currentIDs[link.id] && !node.removed[link.id] {
				continue
			}
			if declaring := graph.declaring(link.id, id); len(declaring) == 1 {
				graph.edge(id, declaring[0].Scope).Links = append(graph.edge(id, declaring[0].Scope).Links,
					ChangeDependencyLink{Requirement: link.from.ID, ReliesOn: link.id})
			}
		}
		graph.addEditEdges(id, node)
		for _, entry := range node.dependsOn {
			_, active := graph.nodes[entry.name]
			switch {
			case entry.name == id || !active && !archived[entry.name]:
				node.unknown = append(node.unknown, entry)
			case active:
				graph.edge(id, entry.name).Declared = true
			}
		}
	}
	graph.findCycles()
	return graph
}

// readChange reads one active change's declared and removed IDs, its links,
// and its `## Depends on` entries.
func (graph *changeGraph) readChange(root string, scope verificationScope, id string,
	current []Requirement,
) *changeNode {
	other := scope
	other.currentSpecs, other.changeID = false, id
	backend := scope.spec()
	parsed, _ := parseSpecFiles(scope.files(), root, backend.SpecFiles(root, other), "")
	node := &changeNode{declared: map[string]bool{}, removed: map[string]bool{}}
	for _, requirement := range parsed.Requirements {
		if requirement.ID == "" {
			continue
		}
		if !node.declared[requirement.ID] {
			graph.declares[requirement.ID] = append(graph.declares[requirement.ID], linkEnd(other, id, requirement))
		}
		node.declared[requirement.ID] = true
		for _, link := range requirement.ReliesOn {
			node.relying = append(node.relying, changeLinkRef{from: linkEnd(other, id, requirement), id: link.ID})
		}
	}
	for _, item := range parsed.Removed {
		file := repositoryPath(root, backend.CurrentSpecFile(root, backend.Capability(other, item.Source.Path)))
		for _, requirement := range current {
			if requirement.Source.Path == file && requirement.Title == item.Name && requirement.ID != "" {
				node.removed[requirement.ID] = true
			}
		}
	}
	graph.readEdits(root, other, node, current)
	node.dependsOn = proposalDependencies(scope.files(), root, id)
	return node
}

// addEditEdges makes a change depend on each other active change that adds a
// requirement it modifies, removes, or renames.
func (graph *changeGraph) addEditEdges(id string, node *changeNode) {
	for _, edit := range node.edits {
		for _, adding := range graph.adds[edit.Capability+"\x00"+edit.Requirement] {
			if adding != id {
				graph.edge(id, adding).Edits = append(graph.edge(id, adding).Edits, edit)
			}
		}
	}
}

// readEdits records, from a change's delta specs, the requirements it adds
// and those it modifies, removes, or renames that the current specification
// of their capability does not have.
//
// @implements req.speclinks.a2f6ba34444e
func (graph *changeGraph) readEdits(root string, scope verificationScope, node *changeNode, current []Requirement) {
	backend := scope.spec()
	for _, file := range backend.SpecFiles(root, scope) {
		capability := backend.Capability(scope, repositoryPath(root, file))
		currentFile := repositoryPath(root, backend.CurrentSpecFile(root, capability))
		for _, item := range deltaItems(readSpecText(scope.files(), file)) {
			name := choose(item.kind == specChangeRenamed, item.from, item.title)
			if item.kind == specChangeAdded {
				key := capability + "\x00" + name
				graph.adds[key] = append(graph.adds[key], scope.changeID)
				continue
			}
			if !slices.ContainsFunc(current, func(requirement Requirement) bool {
				return requirement.Source.Path == currentFile && requirement.Title == name
			}) {
				node.edits = append(node.edits, ChangeDependencyEdit{
					Capability: capability, Requirement: name, Operation: item.kind,
				})
			}
		}
	}
}

// edge returns the dependency of one change on another, adding it when new.
func (graph *changeGraph) edge(from, to string) *ChangeDependency {
	if graph.edges[from] == nil {
		graph.edges[from] = map[string]*ChangeDependency{}
	}
	if graph.edges[from][to] == nil {
		graph.edges[from][to] = &ChangeDependency{ChangeID: to}
	}
	return graph.edges[from][to]
}

// declaring returns the requirements of active changes other than except
// that declare an ID, in change ID order.
func (graph *changeGraph) declaring(id, except string) []specLinkEnd {
	found := make([]specLinkEnd, 0)
	for _, end := range graph.declares[id] {
		if end.Scope != except {
			found = append(found, end)
		}
	}
	return found
}

// relyingOn returns the requirements of active changes other than except
// whose links name an ID their own change does not declare, ordered by
// change, then path, then line.
func (graph *changeGraph) relyingOn(id, except string) []specLinkEnd {
	found := make([]specLinkEnd, 0)
	for _, change := range graph.changes {
		node := graph.nodes[change]
		if change == except || node.declared[id] {
			continue
		}
		for _, link := range node.relying {
			if link.id == id {
				found = append(found, link.from)
			}
		}
	}
	return found
}

// dependencies lists the changes a change depends on, or with reverse the
// changes that depend on it, in ID order, each with its links sorted and
// without duplicates. stages gives each change its stage.
func (graph *changeGraph) dependencies(id string, reverse bool, stages map[string]string) []ChangeDependency {
	found := make([]ChangeDependency, 0)
	for _, other := range graph.changes {
		edge := graph.edges[id][other]
		if reverse {
			edge = graph.edges[other][id]
		}
		if edge == nil {
			continue
		}
		dependency := ChangeDependency{ChangeID: other, Stage: stages[other], Declared: edge.Declared}
		dependency.Links = slices.Clone(edge.Links)
		slices.SortFunc(dependency.Links, func(left, right ChangeDependencyLink) int {
			return strings.Compare(left.Requirement+"\x00"+left.ReliesOn, right.Requirement+"\x00"+right.ReliesOn)
		})
		dependency.Links = slices.Compact(dependency.Links)
		dependency.Edits = slices.Clone(edge.Edits)
		slices.SortFunc(dependency.Edits, func(left, right ChangeDependencyEdit) int {
			return strings.Compare(left.Capability+"\x00"+left.Requirement+"\x00"+left.Operation,
				right.Capability+"\x00"+right.Requirement+"\x00"+right.Operation)
		})
		dependency.Edits = slices.Compact(dependency.Edits)
		found = append(found, dependency)
	}
	if len(found) == 0 {
		return nil
	}
	return found
}

// findCycles records the members of every strongly connected component of
// more than one change, visiting changes in ID order (Tarjan's algorithm).
func (graph *changeGraph) findCycles() {
	search := cycleSearch{graph: graph, index: map[string]int{}, lowest: map[string]int{}, onStack: map[string]bool{}}
	for _, change := range graph.changes {
		if _, seen := search.index[change]; !seen {
			search.visit(change)
		}
	}
}

// cycleSearch is the state of one strongly connected component search.
type cycleSearch struct {
	graph         *changeGraph
	index, lowest map[string]int
	onStack       map[string]bool
	stack         []string
}

// visit numbers a change, follows its dependencies, and records the
// component it roots.
func (search *cycleSearch) visit(change string) {
	search.index[change], search.lowest[change] = len(search.index), len(search.index)
	search.stack = append(search.stack, change)
	search.onStack[change] = true
	for _, next := range search.graph.changes {
		if search.graph.edges[change][next] == nil {
			continue
		}
		if _, seen := search.index[next]; !seen {
			search.visit(next)
			search.lowest[change] = min(search.lowest[change], search.lowest[next])
		} else if search.onStack[next] {
			search.lowest[change] = min(search.lowest[change], search.index[next])
		}
	}
	if search.lowest[change] == search.index[change] {
		search.record(search.pop(change))
	}
}

// pop removes a component from the stack, down to its root.
func (search *cycleSearch) pop(root string) []string {
	members := make([]string, 0)
	for {
		top := search.stack[len(search.stack)-1]
		search.stack, search.onStack[top] = search.stack[:len(search.stack)-1], false
		members = append(members, top)
		if top == root {
			return members
		}
	}
}

// record keeps a component of more than one change as a cycle.
func (search *cycleSearch) record(members []string) {
	if len(members) < 2 {
		return
	}
	slices.Sort(members)
	for _, member := range members {
		search.graph.cycles[member] = members
	}
}

// archivedChangeNames lists the names of the archived changes.
func archivedChangeNames(files repoFiles, root string) map[string]bool {
	_, directories := files.children(filepath.Join(root, "openspec", "changes", "archive"))
	names := make(map[string]bool, len(directories))
	for _, directory := range directories {
		if match := archivedChangePattern.FindStringSubmatch(directory); match != nil {
			names[match[2]] = true
		}
	}
	return names
}

// dependsOnItem is a list item of a `## Depends on` section: one change
// name, optionally in backticks.
var dependsOnItem = regexp.MustCompile("^[-*][ \t]+(`?)([^\\s`]+)(`?)[ \t]*$")

// proposalDependencies reads the `## Depends on` section of a change's
// proposal: one change per list item, other lines prose.
//
// @implements req.speclinks.4365d8a8947d
func proposalDependencies(files repoFiles, root, change string) []declaredDependency {
	path := proposalPath(root, change)
	content, err := files.readFile(path)
	if err != nil {
		return nil
	}
	entries := make([]declaredDependency, 0)
	inside := false
	for index, line := range strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") {
			inside = strings.TrimSpace(line) == "## Depends on"
			continue
		}
		match := dependsOnItem.FindStringSubmatch(strings.TrimSpace(line))
		if !inside || match == nil || match[1] != match[3] {
			continue
		}
		entries = append(entries, declaredDependency{
			name: match[2], at: Source{Path: repositoryPath(root, path), Line: index + 1},
		})
	}
	return entries
}

// dependencyDiagnostics reports a change's `## Depends on` entries that name
// itself or no active or archived change, and the cycle the change is part
// of.
//
// @implements req.speclinks.4365d8a8947d
func (graph *changeGraph) dependencyDiagnostics(change string) []Diagnostic {
	diagnostics := make([]Diagnostic, 0)
	node := graph.nodes[change]
	if node == nil {
		return diagnostics
	}
	for _, entry := range node.unknown {
		reason := choose(entry.name == change, "names this change itself",
			"names no active change and no change archived under openspec/changes/archive")
		diagnostics = append(diagnostics, diagnostic("CHANGE_DEPENDENCY_UNKNOWN", "warning",
			fmt.Sprintf("The Depends on entry %s %s; it adds no dependency.", entry.name, reason),
			entry.at.Path, entry.at.Line, ""))
	}
	if members := graph.cycles[change]; len(members) > 0 {
		diagnostics = append(diagnostics, diagnostic("CHANGE_DEPENDENCY_CYCLE", "warning",
			fmt.Sprintf("The changes %s depend on each other, so none of them can be archived; move the "+
				"requirements into one change or drop a link.", strings.Join(members, ", ")),
			"", 0, ""))
	}
	return diagnostics
}

// resolveElsewhere resolves a link of a change through the third layer: the
// requirement that exactly one other active change declares. A requirement
// the change removes is never looked up elsewhere.
//
// @implements req.speclinks.aca53916780c
func (resolver *linkResolver) resolveElsewhere(link *SpecLink) (specLinkEnd, bool) {
	if _, removed := resolver.removed[link.ID]; removed {
		return specLinkEnd{}, false
	}
	declaring := resolver.changes.declaring(link.ID, resolver.scope.changeID)
	if len(declaring) != 1 {
		return specLinkEnd{}, false
	}
	return declaring[0], true
}

// ambiguous reports a link that several other active changes declare, and
// returns true when it did.
//
// @implements req.speclinks.aca53916780c
func (resolver *linkResolver) ambiguous(link *SpecLink) bool {
	if _, removed := resolver.removed[link.ID]; removed {
		return false
	}
	declaring := resolver.changes.declaring(link.ID, resolver.scope.changeID)
	if len(declaring) < 2 {
		return false
	}
	changes := make([]string, 0, len(declaring))
	for _, end := range declaring {
		changes = append(changes, end.Scope)
	}
	resolver.parsed.Diagnostics = append(resolver.parsed.Diagnostics, diagnostic("SPEC_LINK_AMBIGUOUS", "error",
		fmt.Sprintf("%s is declared by the active changes %s, and neither this change nor the current "+
			"specifications declare it; link a requirement only one change declares, or archive one of them first.",
			link.ID, strings.Join(changes, ", ")), link.Source.Path, link.Source.Line, ""))
	return true
}

// reportImpactElsewhere warns, for a current requirement the change
// modifies, about each requirement of another active change that relies on
// it, and lists it in the requirement's impact.
//
// @implements req.speclinks.741a872d9f47
func (resolver *linkResolver) reportImpactElsewhere(requirement Requirement) {
	for _, end := range resolver.changes.relyingOn(requirement.ID, resolver.scope.changeID) {
		if resolver.graph.impact == nil {
			resolver.graph.impact = make(map[string][]specLinkEnd)
		}
		resolver.graph.impact[requirement.ID] = append(resolver.graph.impact[requirement.ID], end)
		item := diagnostic("SPEC_LINK_UPSTREAM_CHANGED", "warning",
			fmt.Sprintf("%s %q in %s of the active change %s relies on %s, which this change modifies; check "+
				"that it still holds.", end.ID, end.Title, end.Capability, end.Scope, requirement.ID),
			requirement.Source.Path, requirement.Source.Line, requirement.ID)
		item.detail = fmt.Sprintf("relied on by %s %q (%s, change %s)", end.ID, end.Title, end.Capability, end.Scope)
		resolver.parsed.Diagnostics = append(resolver.parsed.Diagnostics, item)
	}
}

// reportRemovedElsewhere warns, for each current requirement the change
// removes, about each requirement of another active change that relies on
// it.
//
// @implements req.speclinks.741a872d9f47
func (resolver *linkResolver) reportRemovedElsewhere() {
	for _, id := range slices.Sorted(maps.Keys(resolver.removed)) {
		item := resolver.removed[id]
		for _, end := range resolver.changes.relyingOn(id, resolver.scope.changeID) {
			warning := diagnostic("SPEC_LINK_REMOVED_ELSEWHERE", "warning",
				fmt.Sprintf("This change removes %q (%s), which %s %q in %s of the active change %s relies on; "+
					"that change fails with SPEC_LINK_UNKNOWN once this one is archived.", item.Name, id, end.ID,
					end.Title, end.Capability, end.Scope), item.Source.Path, item.Source.Line, id)
			warning.detail = fmt.Sprintf("relied on by %s %q (%s, change %s)", end.ID, end.Title, end.Capability,
				end.Scope)
			resolver.parsed.Diagnostics = append(resolver.parsed.Diagnostics, warning)
		}
	}
}

// withDependents adds, after a requirement's reverse links, the requirements
// of other active changes whose links name it, each once.
//
// @implements req.linkindex.bea15a34a2f5
func withDependents(ends []IndexSpecLinkEnd, graph *changeGraph, scope, id string) []IndexSpecLinkEnd {
	if graph == nil {
		return ends
	}
	for _, end := range graph.relyingOn(id, scope) {
		known := slices.ContainsFunc(ends, func(existing IndexSpecLinkEnd) bool {
			return existing.Scope == end.Scope && existing.ID == end.ID
		})
		if !known {
			ends = append(ends, IndexSpecLinkEnd{
				ID: end.ID, Scope: end.Scope, Capability: end.Capability, Title: end.Title, Source: end.Source,
			})
		}
	}
	return ends
}

// withoutOtherChanges returns a review's plan and implementation without the
// reverse links and impact that requirements of other active changes add,
// so another change starting or stopping to rely on this one never makes its
// review digest, or the human review recorded against it, stale.
func withoutOtherChanges(snapshot ReviewSnapshotV1) (*ReviewPlan, *ReviewImplementation) {
	own := func(ends []IndexSpecLinkEnd) []IndexSpecLinkEnd {
		kept := slices.DeleteFunc(slices.Clone(ends), func(end IndexSpecLinkEnd) bool {
			return end.Scope != "specs" && end.Scope != snapshot.Scope.ID
		})
		return choose2(len(kept) == 0, nil, kept)
	}
	plan := snapshot.Plan
	if plan != nil {
		copied := *plan
		copied.Requirements = slices.Clone(plan.Requirements)
		for index := range copied.Requirements {
			copied.Requirements[index].ReliedOnBy = own(copied.Requirements[index].ReliedOnBy)
			copied.Requirements[index].Impact = own(copied.Requirements[index].Impact)
		}
		plan = &copied
	}
	implementation := snapshot.Implementation
	if implementation != nil {
		copied := *implementation
		copied.Specifications = slices.Clone(implementation.Specifications)
		for specification := range copied.Specifications {
			requirements := slices.Clone(copied.Specifications[specification].Requirements)
			for index := range requirements {
				requirements[index].ReliedOnBy = own(requirements[index].ReliedOnBy)
				requirements[index].Impact = own(requirements[index].Impact)
			}
			copied.Specifications[specification].Requirements = requirements
		}
		implementation = &copied
	}
	return plan, implementation
}

// attachChangeDependencies gives the review of a change the changes it
// depends on and that depend on it, each with the stage the project
// snapshot derives for it. Only a top-level review attaches them, so
// deriving another change's stage never composes this list again.
//
// @implements req.linkindex.bea15a34a2f5
func attachChangeDependencies(full *ReviewSnapshotV1, context reviewContext, record ReviewRecord) error {
	graph := context.index.changes
	if graph == nil {
		return nil
	}
	dependsOn := graph.dependencies(full.Scope.ID, false, nil)
	dependedOnBy := graph.dependencies(full.Scope.ID, true, nil)
	if dependsOn == nil && dependedOnBy == nil {
		return nil
	}
	stages, err := changeStages(context, record, slices.Concat(dependsOn, dependedOnBy))
	if err != nil {
		return err
	}
	full.DependsOn = graph.dependencies(full.Scope.ID, false, stages)
	full.DependedOnBy = graph.dependencies(full.Scope.ID, true, stages)
	return nil
}

// changeStages derives the lifecycle stage of each change a review depends
// on or that depends on it, as the project snapshot does.
func changeStages(context reviewContext, record ReviewRecord, dependencies []ChangeDependency) (
	map[string]string, error,
) {
	base := context.scope
	base.currentSpecs, base.changeID = true, ""
	composition := &projectComposition{root: context.root, files: context.files, base: base, record: record}
	stages := make(map[string]string, len(dependencies))
	for _, dependency := range dependencies {
		change, _, _, err := composition.change(dependency.ChangeID)
		if err != nil {
			return nil, err
		}
		stages[dependency.ChangeID] = change.Stage
	}
	return stages, nil
}

// attachProjectDependencies gives every change of a project snapshot the
// changes it depends on and that depend on it, with their stages in the
// same snapshot.
//
// @implements req.projectsnapshot.784ae86aa5a5
func attachProjectDependencies(snapshot *ProjectSnapshotV1, graph *changeGraph) {
	stages := make(map[string]string, len(snapshot.Changes))
	for _, change := range snapshot.Changes {
		stages[change.ID] = change.Stage
	}
	for index := range snapshot.Changes {
		change := &snapshot.Changes[index]
		change.DependsOn = graph.dependencies(change.ID, false, stages)
		change.DependedOnBy = graph.dependencies(change.ID, true, stages)
	}
}

// dependencyBlockers holds back a change while a change it depends on is
// active, and while it is part of a dependency cycle.
//
// @implements req.changearchive.db699e2916e6
// editVerbs words the operation of a dependency edit.
var editVerbs = map[string]string{
	specChangeModified: "modifies", specChangeRemoved: "removes", specChangeRenamed: "renames",
}

func dependencyBlockers(graph *changeGraph, change string) []ArchiveBlocker {
	blockers := make([]ArchiveBlocker, 0)
	for _, dependency := range graph.dependencies(change, false, nil) {
		reasons := make([]string, 0, len(dependency.Links)+1)
		for _, link := range dependency.Links {
			reasons = append(reasons, link.Requirement+" relies on "+link.ReliesOn)
		}
		for _, edit := range dependency.Edits {
			reasons = append(reasons, fmt.Sprintf("it %s %q of %s, which %s adds", editVerbs[edit.Operation],
				edit.Requirement, edit.Capability, dependency.ChangeID))
		}
		if dependency.Declared {
			reasons = append(reasons, "its proposal's Depends on section names it")
		}
		blockers = append(blockers, ArchiveBlocker{
			Code: blockerUpstreamUnarchived, Target: dependency.ChangeID,
			Message: fmt.Sprintf("This change depends on the active change %s (%s); archive %s first.",
				dependency.ChangeID, strings.Join(reasons, "; "), dependency.ChangeID),
		})
	}
	if members := graph.cycles[change]; len(members) > 0 {
		blockers = append(blockers, ArchiveBlocker{
			Code: blockerDependencyCycle, Target: change,
			Message: fmt.Sprintf("The changes %s depend on each other; move the requirements into one change or "+
				"drop a link.", strings.Join(members, ", ")),
		})
	}
	return blockers
}
