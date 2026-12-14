package stele

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// CapabilityLink is one `Relies on:` line of a requirement that names a
// capability path instead of a requirement ID.
type CapabilityLink struct {
	Path   string
	Source Source
	// target is the capability or planned folder the link resolves to, nil
	// while unresolved or when nothing of the scope declares the path.
	target *capabilityTarget
}

// capabilityTarget is a capability or planned folder a capability link
// resolves to: its path, the scope that declares it, whether it is a planned
// folder, and its purpose.
type capabilityTarget struct {
	Path    string
	Scope   string
	Planned bool
	Purpose string
}

// capabilityPathPattern is a capability path: segments of lowercase letters,
// digits, hyphens, and underscores, each starting with a letter or digit,
// separated by slashes.
var capabilityPathPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*(/[a-z0-9][a-z0-9_-]*)*$`)

// isCapabilityValue reports whether a `Relies on:` value names a capability
// path: its first token holds no dot, as every ID does.
//
// @implements req.speclinks.6e78eed12ab1
func isCapabilityValue(value string) bool {
	tokens := strings.Fields(value)
	return len(tokens) > 0 && !strings.Contains(tokens[0], ".")
}

// parseCapabilityLink reads a capability path, or returns why it is
// malformed.
//
// @implements req.speclinks.6e78eed12ab1
func parseCapabilityLink(value string) (string, string) {
	tokens := strings.Fields(value)
	path := tokens[0]
	switch {
	case len(tokens) > 1:
		return "", fmt.Sprintf("a capability link names only the path %s, without a title or other text", path)
	case strings.HasPrefix(path, "openspec/specs/"):
		return "", fmt.Sprintf("write the capability path relative to openspec/specs/: %s",
			strings.TrimPrefix(path, "openspec/specs/"))
	case !capabilityPathPattern.MatchString(path):
		return "", fmt.Sprintf("%s is not a capability path: segments of lowercase letters, digits, hyphens, or "+
			"underscores, separated by /", path)
	}
	return path, ""
}

// parseCapabilityLine records a capability link of a requirement, or reports
// it as malformed.
//
// @implements req.speclinks.6e78eed12ab1
func (parser *specFileParser) parseCapabilityLine(value string) {
	path, problem := parseCapabilityLink(value)
	if problem == "" {
		for _, existing := range parser.currentRequirement.ReliesOnCapabilities {
			if existing.Path == path {
				problem = path + " is already named by another Relies on: line of this requirement"
			}
		}
	}
	if problem != "" {
		parser.diagnostics = append(parser.diagnostics, diagnostic("SPEC_LINK_MALFORMED", "error",
			"The Relies on: line is malformed: "+problem+".", parser.path, parser.line, ""))
		return
	}
	parser.currentRequirement.ReliesOnCapabilities = append(parser.currentRequirement.ReliesOnCapabilities,
		CapabilityLink{Path: path, Source: Source{Path: parser.path, Line: parser.line}})
}

// resolveCapabilityLinks resolves the capability links of the scope's own
// requirements against its capabilities and the planned folders, after
// dropping each link to the requirement's own capability.
//
// @implements req.speclinks.6e78eed12ab1
func (resolver *linkResolver) resolveCapabilityLinks() {
	var view map[string]capabilityTarget
	for index := range resolver.parsed.Requirements {
		requirement := &resolver.parsed.Requirements[index]
		if len(requirement.ReliesOnCapabilities) == 0 {
			continue
		}
		if view == nil {
			view = resolver.capabilityView()
		}
		own := linkCapability(resolver.scope, requirement.Source.Path)
		kept := make([]CapabilityLink, 0, len(requirement.ReliesOnCapabilities))
		for _, link := range requirement.ReliesOnCapabilities {
			if link.Path == own {
				resolver.parsed.Diagnostics = append(resolver.parsed.Diagnostics, diagnostic("SPEC_LINK_MALFORMED",
					"error", "The Relies on: line is malformed: a requirement cannot rely on its own capability "+
						own+".", link.Source.Path, link.Source.Line, ""))
				continue
			}
			if target, found := view[link.Path]; found {
				link.target = &target
			} else {
				resolver.parsed.Diagnostics = append(resolver.parsed.Diagnostics, diagnostic("SPEC_LINK_UNKNOWN",
					"error", resolver.unknownCapabilityMessage(*requirement, link.Path), link.Source.Path,
					link.Source.Line, ""))
			}
			kept = append(kept, link)
		}
		requirement.ReliesOnCapabilities = kept
	}
}

// capabilityView lists what capability links of the scope resolve to: the
// current capabilities, a change's own capabilities, and every folder under
// openspec/specs with a README and no specification, as planned.
func (resolver *linkResolver) capabilityView() map[string]capabilityTarget {
	view := make(map[string]capabilityTarget)
	files := resolver.scope.files()
	backend := resolver.scope.spec()
	specs := resolver.scope
	specs.currentSpecs, specs.changeID = true, ""
	specs.paths, specs.specFiles = nil, nil
	for _, file := range backend.SpecFiles(resolver.root, specs) {
		path := repositoryPath(resolver.root, file)
		capability := capabilityOf(path)
		view[capability] = capabilityTarget{
			Path: capability, Scope: "specs", Purpose: specificationPurpose(files, resolver.root, path),
		}
	}
	if !resolver.scope.currentSpecs {
		for _, file := range backend.SpecFiles(resolver.root, resolver.scope) {
			path := repositoryPath(resolver.root, file)
			capability := backend.Capability(resolver.scope, path)
			if _, current := view[capability]; !current {
				view[capability] = capabilityTarget{
					Path: capability, Scope: resolver.scope.changeID,
					Purpose: specificationPurpose(files, resolver.root, path),
				}
			}
		}
	}
	for _, folder := range projectFolders(files, resolver.root) {
		if _, specified := view[folder.Path]; !specified && folder.Path != "." {
			view[folder.Path] = capabilityTarget{
				Path: folder.Path, Scope: "specs", Planned: true, Purpose: folder.Purpose,
			}
		}
	}
	return view
}

// unknownCapabilityMessage explains why a capability link resolves to
// nothing: only another active change declares the capability, or nothing
// does.
func (resolver *linkResolver) unknownCapabilityMessage(requirement Requirement, path string) string {
	message := fmt.Sprintf("%s relies on the capability %s, which ", displayID(requirement), path)
	backend := resolver.scope.spec()
	for _, change := range backend.Changes(resolver.root) {
		if !resolver.scope.currentSpecs && change == resolver.scope.changeID {
			continue
		}
		other := resolver.scope
		other.currentSpecs, other.changeID = false, change
		for _, file := range backend.SpecFiles(resolver.root, other) {
			if backend.Capability(other, repositoryPath(resolver.root, file)) == path {
				return message + fmt.Sprintf("only the active change %s declares; archive %s first, "+
					"or add a README.md to openspec/specs/%s to plan it.", change, change, path)
			}
		}
	}
	return message + "is neither a capability of the " + scopeDescription(resolver.scope) +
		" nor a planned folder with a README.md under openspec/specs."
}

// IndexCapabilityLink is one capability link of a requirement: the named
// path and its status, linked or unknown. A linked entry also names the
// scope that declares the capability, whether it is a planned folder, and
// its purpose.
type IndexCapabilityLink struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Scope   string `json:"scope,omitempty"`
	Planned bool   `json:"planned,omitempty"`
	Purpose string `json:"purpose,omitempty"`
}

// indexReliesOnCapabilities lists a requirement's capability links for the
// index, in line order, or nil without any.
//
// @implements req.linkindex.4887e612c684
func indexReliesOnCapabilities(requirement Requirement) []IndexCapabilityLink {
	if len(requirement.ReliesOnCapabilities) == 0 {
		return nil
	}
	links := make([]IndexCapabilityLink, 0, len(requirement.ReliesOnCapabilities))
	for _, link := range requirement.ReliesOnCapabilities {
		entry := IndexCapabilityLink{Path: link.Path, Status: "unknown"}
		if target := link.target; target != nil {
			entry.Status, entry.Scope, entry.Planned, entry.Purpose = "linked", target.Scope, target.Planned,
				target.Purpose
		}
		links = append(links, entry)
	}
	return links
}

// dependsOnPattern is a prose dependency line: `Depends-On:` or `Depends
// on:` in any letter case.
var dependsOnPattern = regexp.MustCompile(`(?i)^\s*depends[- ]on:(.*)$`)

// checkProseDependency warns about a `Depends-On:` line of a requirement or
// scenario, which stays text, and shows the links to write instead.
//
// @implements req.speclinks.562028b93a20
func (parser *specFileParser) checkProseDependency(line string) {
	match := dependsOnPattern.FindStringSubmatch(line)
	if match == nil || (parser.requirementText == nil && parser.scenarioText == nil) {
		return
	}
	form := choose(parser.form == metadataHidden, metadataHidden, metadataVisible)
	links := make([]string, 0)
	for item := range strings.SplitSeq(match[1], ",") {
		if item = strings.TrimSpace(item); item != "" {
			text := choose(form == metadataHidden, "<!-- relies-on: "+item+" -->", "Relies on: "+item)
			links = append(links, "`"+text+"`")
		}
	}
	parser.diagnostics = append(parser.diagnostics, diagnostic("SPEC_LINK_PROSE", "warning",
		"A Depends-On: line is text, not a link; to record it as links, write "+strings.Join(links, " and ")+
			" in the metadata block directly below the requirement heading.", parser.path, parser.line, ""))
}

// projectCapabilityLinks collects, from one scope's index, the requirements
// whose capability links resolve to a current capability or planned folder,
// keyed by the target path.
func projectCapabilityLinks(index Index, into map[string][]IndexSpecLinkEnd) {
	for _, requirement := range index.Requirements {
		for _, link := range requirement.ReliesOnCapabilities {
			if link.Status != "linked" || link.Scope != "specs" {
				continue
			}
			into[link.Path] = append(into[link.Path], IndexSpecLinkEnd{
				ID: requirement.ID, Scope: requirement.Scope, Capability: capabilityOf(requirement.Source.Path),
				Title: requirement.Title, Source: requirement.Source,
			})
		}
	}
}

// projectDependencies lists, from one scope's index, the links from each
// requirement's capability to the capability of the requirement or the
// capability it relies on.
func projectDependencies(index Index) []appMapDependency {
	dependencies := make([]appMapDependency, 0)
	for _, requirement := range index.Requirements {
		from := capabilityOf(requirement.Source.Path)
		for _, link := range requirement.ReliesOn {
			if link.Status == "linked" && link.Capability != "" {
				dependencies = append(dependencies, appMapDependency{from: from, to: link.Capability})
			}
		}
		for _, link := range requirement.ReliesOnCapabilities {
			if link.Status == "linked" {
				dependencies = append(dependencies, appMapDependency{from: from, to: link.Path})
			}
		}
	}
	return dependencies
}

// attachCapabilityLinks gives each capability and planned folder the
// requirements that rely on it, ordered by scope with the current
// specifications first and then changes by ID, then path, then line, each
// requirement of a scope once.
//
// @implements req.projectsnapshot.ca9bc28ba70d
func attachCapabilityLinks(snapshot *ProjectSnapshotV1, relying map[string][]IndexSpecLinkEnd) {
	ordered := func(path string) []IndexSpecLinkEnd {
		ends := relying[path]
		if len(ends) == 0 {
			return nil
		}
		slices.SortFunc(ends, func(left, right IndexSpecLinkEnd) int {
			return strings.Compare(capabilityEndKey(left), capabilityEndKey(right))
		})
		return slices.CompactFunc(ends, func(left, right IndexSpecLinkEnd) bool {
			return left.Scope == right.Scope && left.ID == right.ID && left.Source == right.Source
		})
	}
	capabilities := make(map[string]bool, len(snapshot.Capabilities))
	for index := range snapshot.Capabilities {
		capabilities[snapshot.Capabilities[index].ID] = true
		snapshot.Capabilities[index].ReliedOnBy = ordered(snapshot.Capabilities[index].ID)
	}
	for index := range snapshot.Folders {
		if path := snapshot.Folders[index].Path; path != "." && !capabilities[path] {
			snapshot.Folders[index].ReliedOnBy = ordered(snapshot.Folders[index].Path)
		}
	}
}

// capabilityEndKey orders relying requirements: the current specifications
// first, then changes by ID, then path, then line.
func capabilityEndKey(end IndexSpecLinkEnd) string {
	return fmt.Sprintf("%d:%s\x00%s\x00%09d\x00%s", choose2(end.Scope == "specs", 0, 1), end.Scope,
		end.Source.Path, end.Source.Line, end.ID)
}
