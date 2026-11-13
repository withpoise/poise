package stele

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// SpecLink is one `Relies on:` line of a requirement: the requirement it
// names, the title written after it, if any, and where the line is.
type SpecLink struct {
	ID     string
	Title  *string
	Source Source
	// target is the requirement the link resolves to in its scope's view, nil
	// while unresolved or when no requirement of the view declares the ID.
	target *specLinkEnd
}

// specLinkEnd is one end of a resolved link: a requirement with the scope that
// holds it and its capability path.
type specLinkEnd struct {
	ID         string
	Title      string
	Scope      string
	Capability string
	Source     Source
}

// specLinkEdge is one resolved link, from the relying requirement to the
// requirement it relies on.
type specLinkEdge struct {
	from, to specLinkEnd
}

// specLinkGraph is the resolved link graph of one scope's view: every
// resolved link of the view, and for a change, the current requirements that
// directly rely on each requirement the change modifies.
type specLinkGraph struct {
	edges  []specLinkEdge
	impact map[string][]specLinkEnd
}

// parseReliesOnLine records a `Relies on:` line in a requirement heading's
// metadata block and returns true. A line elsewhere is reported as misplaced
// and stays text.
//
// @implements req.speclinks.cf317d8dc9d6
func (parser *specFileParser) parseReliesOnLine(value string) bool {
	if !parser.metadata || parser.target != requirementIdentityTarget {
		parser.diagnostics = append(parser.diagnostics, diagnostic("SPEC_LINK_MISPLACED", "error",
			"A Relies on: line must be in the metadata block directly below a requirement heading; "+
				"links belong to requirements, not scenarios.", parser.path, parser.line, ""))
		return false
	}
	if isCapabilityValue(value) {
		parser.parseCapabilityLine(value)
		return true
	}
	link, problem := parseSpecLink(value)
	if problem != "" {
		parser.diagnostics = append(parser.diagnostics, diagnostic("SPEC_LINK_MALFORMED", "error",
			"The Relies on: line is malformed: "+problem+".", parser.path, parser.line, ""))
		return true
	}
	link.Source = Source{Path: parser.path, Line: parser.line}
	parser.currentRequirement.ReliesOn = append(parser.currentRequirement.ReliesOn, link)
	return true
}

// parseSpecLink reads the value of a `Relies on:` line: one requirement ID,
// optionally followed by its title in parentheses. It returns a problem
// description for a malformed value.
func parseSpecLink(value string) (SpecLink, string) {
	value = strings.TrimSpace(value)
	id, rest := value, ""
	if split := strings.IndexFunc(value, unicode.IsSpace); split >= 0 {
		id, rest = value[:split], strings.TrimSpace(value[split:])
	}
	switch {
	case id == "":
		return SpecLink{}, "it names no requirement"
	case strings.HasPrefix(id, "scn."):
		return SpecLink{}, fmt.Sprintf("%s is a scenario or evidence ID; a link names a requirement", id)
	case !strings.HasPrefix(id, "req.") || !identityPattern.MatchString(id):
		return SpecLink{}, fmt.Sprintf("%s is not a requirement ID", id)
	}
	link := SpecLink{ID: id}
	if rest == "" {
		return link, ""
	}
	if !strings.HasPrefix(rest, "(") || !strings.HasSuffix(rest, ")") {
		return SpecLink{}, "the title after the ID must be enclosed in parentheses, closed by a final )"
	}
	title := strings.TrimSpace(rest[1 : len(rest)-1])
	link.Title = &title
	return link, ""
}

// checkOwnLinks reports links that name their own requirement or repeat an
// ID of the same requirement, and drops them, so only well-formed links are
// resolved.
func checkOwnLinks(file string, requirements []Requirement) []Diagnostic {
	diagnostics := make([]Diagnostic, 0)
	for index := range requirements {
		requirement := &requirements[index]
		if requirement.ReliesOn == nil {
			continue
		}
		seen := make(map[string]bool)
		kept := make([]SpecLink, 0, len(requirement.ReliesOn))
		for _, link := range requirement.ReliesOn {
			problem := ""
			switch {
			case link.ID == requirement.ID:
				problem = "a requirement cannot rely on itself"
			case seen[link.ID]:
				problem = link.ID + " is already named by another Relies on: line of this requirement"
			}
			if problem != "" {
				diagnostics = append(diagnostics, diagnostic("SPEC_LINK_MALFORMED", "error",
					"The Relies on: line is malformed: "+problem+".", file, link.Source.Line, ""))
				continue
			}
			seen[link.ID] = true
			kept = append(kept, link)
		}
		requirement.ReliesOn = kept
	}
	return diagnostics
}

// linkView is the set of requirements the links of one scope resolve
// against, by ID.
type linkView map[string]specLinkEnd

// linkEnd describes a requirement as the end of a link.
func linkEnd(scope verificationScope, scopeID string, requirement Requirement) specLinkEnd {
	return specLinkEnd{
		ID: requirement.ID, Title: requirement.Title, Scope: scopeID,
		Capability: linkCapability(scope, requirement.Source.Path), Source: requirement.Source,
	}
}

// linkCapability returns the capability path of a current or delta
// specification file, such as domain/holds.
func linkCapability(scope verificationScope, file string) string {
	if strings.HasPrefix(file, "openspec/specs/") {
		return capabilityOf(file)
	}
	return scope.spec().Capability(scope, file)
}

// resolveSpecLinks resolves every link of a scope against its view: the
// current specifications, or a change's requirements together with the
// current requirements it does not remove. For a change it also guards
// relied-on requirements against removal and reports the direct impact of
// modifying them.
//
// @implements req.speclinks.aca53916780c
func resolveSpecLinks(root string, scope verificationScope, parsed *ParsedSpecs) {
	scopeID, _, _ := scopeName(scope)
	resolver := linkResolver{root: root, scope: scope, parsed: parsed, view: linkView{}, declared: map[string]bool{}}
	for _, requirement := range parsed.Requirements {
		if requirement.ID != "" {
			resolver.declared[requirement.ID] = true
			resolver.view[requirement.ID] = linkEnd(scope, scopeID, requirement)
		}
	}
	if scope.currentSpecs && len(scope.paths) > 0 {
		resolver.loadCurrent()
	}
	if !scope.currentSpecs {
		resolver.loadCurrent()
		resolver.changes = loadChangeGraph(root, scope)
		parsed.changes = resolver.changes
		parsed.Diagnostics = append(parsed.Diagnostics, resolver.changes.dependencyDiagnostics(scope.changeID)...)
	}
	for index := range parsed.Requirements {
		requirement := &parsed.Requirements[index]
		for linkIndex := range requirement.ReliesOn {
			resolver.resolveOwn(requirement, &requirement.ReliesOn[linkIndex])
		}
	}
	resolver.resolveCapabilityLinks()
	if !scope.currentSpecs {
		resolver.resolveUntouched()
		resolver.reportImpact()
		resolver.reportRemovedElsewhere()
	}
	parsed.links = resolver.graph
}

// linkResolver holds the state of resolving one scope's links.
type linkResolver struct {
	root   string
	scope  verificationScope
	parsed *ParsedSpecs
	view   linkView
	// declared holds the IDs the scope itself declares.
	declared map[string]bool
	// current holds the current requirements, untouched those the change
	// neither declares nor removes, and removed the removed names by the ID
	// they resolve to.
	current   []Requirement
	untouched []Requirement
	removed   map[string]RemovedRequirement
	// elsewhere maps the requirement IDs of other active changes to their
	// change, loaded on first use.
	elsewhere map[string]string
	graph     specLinkGraph
	// changes is the dependency graph of the active changes, for a change.
	changes *changeGraph
}

// loadCurrent adds the current requirements the change neither declares nor
// removes to the view.
func (resolver *linkResolver) loadCurrent() {
	specs := resolver.scope
	specs.currentSpecs, specs.changeID = true, ""
	specs.paths, specs.specFiles = nil, nil
	backend := resolver.scope.spec()
	current, _ := parseCurrentSpecs(resolver.scope.files(), resolver.root, backend.SpecFiles(resolver.root, specs))
	resolver.current = current.Requirements
	resolver.removed = make(map[string]RemovedRequirement)
	for _, item := range resolver.parsed.Removed {
		file := repositoryPath(resolver.root,
			backend.CurrentSpecFile(resolver.root, backend.Capability(resolver.scope, item.Source.Path)))
		for _, requirement := range resolver.current {
			if requirement.Source.Path == file && requirement.Title == item.Name && requirement.ID != "" {
				resolver.removed[requirement.ID] = item
			}
		}
	}
	for _, requirement := range resolver.current {
		if requirement.ID == "" || resolver.declared[requirement.ID] {
			continue
		}
		if _, removed := resolver.removed[requirement.ID]; removed {
			continue
		}
		resolver.untouched = append(resolver.untouched, requirement)
		resolver.view[requirement.ID] = linkEnd(resolver.scope, "specs", requirement)
	}
}

// resolveOwn resolves one link of a requirement the scope declares.
func (resolver *linkResolver) resolveOwn(requirement *Requirement, link *SpecLink) {
	target, found := resolver.view[link.ID]
	if !found && resolver.changes != nil {
		target, found = resolver.resolveElsewhere(link)
		if !found && resolver.ambiguous(link) {
			return
		}
	}
	if !found {
		resolver.parsed.Diagnostics = append(resolver.parsed.Diagnostics, diagnostic("SPEC_LINK_UNKNOWN", "error",
			resolver.unknownMessage(*requirement, link.ID), link.Source.Path, link.Source.Line, ""))
		return
	}
	link.target = &target
	scopeID, _, _ := scopeName(resolver.scope)
	resolver.graph.edges = append(resolver.graph.edges, specLinkEdge{
		from: linkEnd(resolver.scope, scopeID, *requirement), to: target,
	})
	if link.Title != nil && *link.Title != target.Title {
		resolver.parsed.Diagnostics = append(resolver.parsed.Diagnostics, diagnostic("SPEC_LINK_TITLE_STALE",
			"warning", fmt.Sprintf("The link to %s names it %q, but it is titled %q.", link.ID, *link.Title,
				target.Title), link.Source.Path, link.Source.Line, ""))
	}
}

// unknownMessage explains why a link resolves to nothing: the change removes
// the requirement, only another active change declares it, or nothing does.
func (resolver *linkResolver) unknownMessage(requirement Requirement, id string) string {
	message := fmt.Sprintf("%s relies on %s, which ", displayID(requirement), id)
	if _, removed := resolver.removed[id]; removed {
		return message + "this change removes; drop or retarget the link."
	}
	if change := resolver.declaringChange(id); change != "" {
		return message + fmt.Sprintf("only the active change %s declares; archive %s first, "+
			"or plan both requirements in one change.", change, change)
	}
	return message + "no requirement of the " + scopeDescription(resolver.scope) + " declares."
}

// displayID names a requirement by its ID, or by its title before it has one.
func displayID(requirement Requirement) string {
	if requirement.ID != "" {
		return requirement.ID
	}
	return fmt.Sprintf("%q", requirement.Title)
}

// scopeDescription names the view a scope's links resolve against.
func scopeDescription(scope verificationScope) string {
	if scope.currentSpecs {
		return "current specifications"
	}
	return "change or of the current specifications it keeps"
}

// declaringChange returns the other active change that declares a
// requirement ID, or "" when none does.
func (resolver *linkResolver) declaringChange(id string) string {
	if resolver.elsewhere == nil {
		resolver.elsewhere = make(map[string]string)
		backend := resolver.scope.spec()
		for _, change := range backend.Changes(resolver.root) {
			if !resolver.scope.currentSpecs && change == resolver.scope.changeID {
				continue
			}
			other := resolver.scope
			other.currentSpecs, other.changeID = false, change
			parsed, _ := parseSpecFiles(resolver.scope.files(), resolver.root,
				backend.SpecFiles(resolver.root, other), "")
			for _, requirement := range parsed.Requirements {
				if _, known := resolver.elsewhere[requirement.ID]; !known && requirement.ID != "" {
					resolver.elsewhere[requirement.ID] = change
				}
			}
		}
	}
	return resolver.elsewhere[id]
}

// resolveUntouched resolves the links of the current requirements a change
// keeps, for their reverse links, and reports each one that relies on a
// requirement the change removes.
//
// @implements req.speclinks.e792fc9b355a
func (resolver *linkResolver) resolveUntouched() {
	for _, requirement := range resolver.untouched {
		from := linkEnd(resolver.scope, "specs", requirement)
		for _, link := range requirement.ReliesOn {
			if target, found := resolver.view[link.ID]; found {
				resolver.graph.edges = append(resolver.graph.edges, specLinkEdge{from: from, to: target})
				continue
			}
			item, removed := resolver.removed[link.ID]
			if !removed {
				continue
			}
			resolver.parsed.Diagnostics = append(resolver.parsed.Diagnostics, diagnostic("SPEC_LINK_REMOVED", "error",
				fmt.Sprintf("This change removes %q (%s), which %s %q in %s relies on; modify that requirement "+
					"to drop or retarget the link, or remove it, in this change.", item.Name, link.ID,
					requirement.ID, requirement.Title, from.Capability), item.Source.Path, item.Source.Line, ""))
		}
	}
}

// reportImpact lists, for every requirement the change modifies, the current
// requirements that directly rely on it and that the change does not
// declare, and warns about each.
//
// @implements req.speclinks.fd9c08be768c
func (resolver *linkResolver) reportImpact() {
	current := make(map[string]Requirement, len(resolver.current))
	for _, requirement := range resolver.current {
		current[requirement.ID] = requirement
	}
	for _, requirement := range resolver.parsed.Requirements {
		before, existed := current[requirement.ID]
		if requirement.ID == "" || !existed || requirementContent(before) == requirementContent(requirement) {
			continue
		}
		for _, relying := range resolver.untouched {
			if !reliesOn(relying, requirement.ID) {
				continue
			}
			end := linkEnd(resolver.scope, "specs", relying)
			if resolver.graph.impact == nil {
				resolver.graph.impact = make(map[string][]specLinkEnd)
			}
			resolver.graph.impact[requirement.ID] = append(resolver.graph.impact[requirement.ID], end)
			item := diagnostic("SPEC_LINK_UPSTREAM_CHANGED", "warning",
				fmt.Sprintf("%s %q in %s relies on %s, which this change modifies; check that it still holds.",
					relying.ID, relying.Title, end.Capability, requirement.ID),
				requirement.Source.Path, requirement.Source.Line, requirement.ID)
			item.detail = fmt.Sprintf("relied on by %s %q (%s)", relying.ID, relying.Title, end.Capability)
			resolver.parsed.Diagnostics = append(resolver.parsed.Diagnostics, item)
		}
		resolver.reportImpactElsewhere(requirement)
	}
}

// reliesOn reports whether a requirement has a link to an ID.
func reliesOn(requirement Requirement, id string) bool {
	for _, link := range requirement.ReliesOn {
		if link.ID == id {
			return true
		}
	}
	return false
}

// requirementContent is what a change must alter for a requirement to count
// as modified: its whitespace-normalized text, its links, and its scenarios'
// titles and text.
func requirementContent(requirement Requirement) string {
	parts := []string{strings.Join(strings.Fields(requirement.Text), " ")}
	for _, link := range requirement.ReliesOn {
		parts = append(parts, "link "+link.ID)
	}
	for _, link := range requirement.ReliesOnCapabilities {
		parts = append(parts, "capability "+link.Path)
	}
	for _, scenario := range requirement.Scenarios {
		parts = append(parts, "scenario "+strings.Join(strings.Fields(scenario.Text), " "))
	}
	return strings.Join(parts, "\x00")
}

// specLinkKey keys a requirement by its scope and ID.
func specLinkKey(scope, id string) string {
	return scope + "\x00" + id
}

// indexReliesOn lists a requirement's links for the index, in line order,
// or nil without links.
//
// @implements req.linkindex.ce69c97ad037
func indexReliesOn(requirement Requirement) []IndexSpecLink {
	if len(requirement.ReliesOn) == 0 {
		return nil
	}
	links := make([]IndexSpecLink, 0, len(requirement.ReliesOn))
	for _, link := range requirement.ReliesOn {
		entry := IndexSpecLink{ID: link.ID, Title: link.Title, Status: "unknown"}
		if target := link.target; target != nil {
			source := target.Source
			entry.Status, entry.Scope, entry.Capability = "linked", target.Scope, target.Capability
			entry.RequirementTitle, entry.Source = target.Title, &source
		}
		links = append(links, entry)
	}
	return links
}

// indexLinkEnds converts link ends for the index, or returns nil for none,
// so a project without links keeps its index and review bytes.
//
// @implements req.speclinks.04949e02b4a8
func indexLinkEnds(ends []specLinkEnd) []IndexSpecLinkEnd {
	if len(ends) == 0 {
		return nil
	}
	converted := make([]IndexSpecLinkEnd, 0, len(ends))
	for _, end := range ends {
		converted = append(converted, IndexSpecLinkEnd{
			ID: end.ID, Scope: end.Scope, Capability: end.Capability, Title: end.Title, Source: end.Source,
		})
	}
	return converted
}

// indexReliedOnBy collects the reverse links of every indexed scope's view,
// keyed by the relied-on requirement's scope and ID. Each relying requirement
// is listed once, ordered by the index's scope order, then path, then line.
func indexReliedOnBy(scopes []IndexScopeInput) map[string][]IndexSpecLinkEnd {
	position := make(map[string]int, len(scopes))
	for index, scope := range scopes {
		position[scope.Scope.ID] = index
	}
	order := func(end specLinkEnd) string {
		at, indexed := position[end.Scope]
		if !indexed {
			at = len(scopes)
		}
		return fmt.Sprintf("%09d:%s:%09d:%s", at, end.Source.Path, end.Source.Line, end.ID)
	}
	collected := make(map[string][]specLinkEnd)
	seen := make(map[string]bool)
	for _, scope := range scopes {
		for _, edge := range scope.Parsed.links.edges {
			target := specLinkKey(edge.to.Scope, edge.to.ID)
			pair := target + "\x00" + specLinkKey(edge.from.Scope, edge.from.ID)
			if seen[pair] {
				continue
			}
			seen[pair] = true
			collected[target] = append(collected[target], edge.from)
		}
	}
	reverse := make(map[string][]IndexSpecLinkEnd, len(collected))
	for target, ends := range collected {
		slices.SortFunc(ends, func(left, right specLinkEnd) int { return strings.Compare(order(left), order(right)) })
		reverse[target] = indexLinkEnds(ends)
	}
	return reverse
}
