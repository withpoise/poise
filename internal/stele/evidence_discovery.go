package stele

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Placement is prose, not a binding location. Recognize only explicit file
// tokens; never use them to satisfy linkage or route files to an adapter.
var evidencePlacementPath = regexp.MustCompile(`[A-Za-z0-9_./@+-]+\.[A-Za-z0-9]+`)

// evidenceDiscoveryHints explains missing evidence using the same discovery
// policy as analysis. Raw annotation text identifies candidates only.
//
// @implements req.discoverydiagnostic.a17539da9ec1
func evidenceDiscoveryHints(repo repoFiles, root, mode string, plan LinkagePlan, anchors []Anchor) map[string]string {
	hints := map[string]string{}
	if mode == "proposal" {
		return hints
	}
	candidates := missingEvidenceCandidates(plan, anchors)
	if len(candidates) == 0 {
		return hints
	}
	set, err := resolveLanguageAdapters(repo, root)
	if err != nil {
		return hints
	} // Analysis reports adapter configuration errors.
	discovered := map[string]bool{}
	for _, file := range discoverAnchorFiles(repo, root, set) {
		discovered[file.path] = true
	}
	addEvidenceAnnotationCandidates(repo, root, set, candidates)
	for id, paths := range candidates {
		messages := []string{}
		slices.Sort(paths)
		for _, candidate := range slices.Compact(paths) {
			file := filepath.Join(root, filepath.FromSlash(candidate))
			if filepath.IsAbs(candidate) || !pathWithin(root, file) {
				continue
			}
			messages = append(messages, evidenceFileDiscovery(repo, file, candidate, id, set, discovered))
		}
		if len(messages) == 0 {
			messages = append(messages, "No candidate file identified; add @verifies "+id+
				" to a named test and ensure its folder is included by a runner or target paths scan roots "+
				"and an enabled language adapter.")
		}
		hints[id] = " " + strings.Join(messages, " ")
	}
	return hints
}

func evidenceFileDiscovery(repo repoFiles, file, path, id string, set languageSet, discovered map[string]bool) string {
	switch {
	case !repo.isFile(file):
		return fmt.Sprintf("Candidate %s does not exist; correct the advisory placement or create the test file.", path)
	case !set.handles(file):
		return fmt.Sprintf("Candidate %s was not discovered: no enabled language adapter claims it; "+
			"enable an adapter for %s.", path, filepath.Ext(file))
	case !discovered[file]:
		return fmt.Sprintf("Candidate %s was not discovered in the scan roots or runner folders; "+
			"add its folder to runners[].match or targets.<name>.paths in stele.config.json.", path)
	default:
		return fmt.Sprintf("Candidate %s was discovered but has no resolvable matching test anchor; "+
			"attach @verifies %s to a named compatible test and configure its runner.", path, id)
	}
}

func missingEvidenceCandidates(plan LinkagePlan, anchors []Anchor) map[string][]string {
	candidates := map[string][]string{}
	for _, entries := range plan.Evidence {
		for _, entry := range entries {
			if entry.Approval != nil && !hasEvidenceAnchor(anchors, entry.ID) {
				candidates[entry.ID] = evidencePlacementPath.FindAllString(entry.Placement, -1)
			}
		}
	}
	return candidates
}

func addEvidenceAnnotationCandidates(repo repoFiles, root string, set languageSet, candidates map[string][]string) {
	for _, file := range projectWalk(repo, root, root, set.handles) {
		content, readErr := repo.readFile(file)
		if readErr != nil {
			continue
		}
		for _, match := range parseBehavioralAnchors(string(content)) {
			id := match.anchor.EvidenceID
			if _, missing := candidates[id]; missing && match.anchor.Annotation == "verifies" {
				relative, _ := relativePath(root, file)
				candidates[id] = append(candidates[id], filepath.ToSlash(relative))
			}
		}
	}
}
