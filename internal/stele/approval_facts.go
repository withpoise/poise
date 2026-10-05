package stele

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// PolicyFacts are the facts the explicit rules of an approval policy are
// evaluated over. They come from the change's own files and nothing else, and
// every list is sorted, so identical files give identical bytes.
type PolicyFacts struct {
	RequirementsAdded    int `json:"requirementsAdded"`
	RequirementsModified int `json:"requirementsModified"`
	RequirementsRemoved  int `json:"requirementsRemoved"`
	RequirementsRenamed  int `json:"requirementsRenamed"`
	// Scenarios counts the scenarios under the added and modified
	// requirements.
	Scenarios    int      `json:"scenarios"`
	Capabilities []string `json:"capabilities"`
	Levels       []string `json:"levels"`
	Targets      []string `json:"targets"`
	// UIScopes counts the scopes of the change's UI verification plan.
	UIScopes int `json:"uiScopes"`
}

// requirementsTouched is the number of requirements the change adds, modifies,
// removes, and renames.
func (facts PolicyFacts) requirementsTouched() int {
	return facts.RequirementsAdded + facts.RequirementsModified + facts.RequirementsRemoved +
		facts.RequirementsRenamed
}

// requirementChangeCounts lists the requirement changes the facts hold, by
// kind in the order of specChangeKinds.
func (facts PolicyFacts) requirementChangeCounts() map[string]int {
	return map[string]int{
		specChangeAdded: facts.RequirementsAdded, specChangeModified: facts.RequirementsModified,
		specChangeRemoved: facts.RequirementsRemoved, specChangeRenamed: facts.RequirementsRenamed,
	}
}

// composePolicyFacts derives the facts of a change from its delta
// specifications, its plan, and its UI verification plan, reading them
// through the repository files of the scope. It runs no model and reads no
// advisory, classification, clock, network, or environment value.
//
// @implements req.approvalpolicy.a491207f59da
func composePolicyFacts(root string, scope verificationScope, evidence map[string][]EvidenceEntry) PolicyFacts {
	files := scope.files()
	facts := PolicyFacts{Capabilities: []string{}, Levels: []string{}, Targets: []string{}}
	for _, file := range scope.spec().SpecFiles(root, scope) {
		if capability := scope.spec().Capability(scope, repositoryPath(root, file)); !slices.Contains(
			facts.Capabilities, capability) {
			facts.Capabilities = append(facts.Capabilities, capability)
		}
		for _, item := range deltaItems(readSpecText(files, file)) {
			countDeltaItem(&facts, item)
		}
	}
	for _, entries := range evidence {
		for _, entry := range entries {
			facts.Levels = appendUnique(facts.Levels, entry.Level)
			if entry.Target != "" {
				facts.Targets = appendUnique(facts.Targets, entry.Target)
			}
		}
	}
	sort.Strings(facts.Capabilities)
	sort.Strings(facts.Levels)
	sort.Strings(facts.Targets)
	facts.UIScopes = uiScopeCount(files, root, scope)
	return facts
}

// countDeltaItem counts one requirement a delta file names, and the
// scenarios of an added or modified one.
func countDeltaItem(facts *PolicyFacts, item deltaItem) {
	switch item.kind {
	case specChangeAdded:
		facts.RequirementsAdded++
	case specChangeModified:
		facts.RequirementsModified++
	case specChangeRemoved:
		facts.RequirementsRemoved++
	case specChangeRenamed:
		facts.RequirementsRenamed++
	}
	if item.block == nil {
		return
	}
	for line := range strings.SplitSeq(item.block.text, "\n") {
		if scenarioPattern.MatchString(line) {
			facts.Scenarios++
		}
	}
}

// appendUnique adds a value to a list unless it holds it.
func appendUnique(list []string, value string) []string {
	if slices.Contains(list, value) {
		return list
	}
	return append(list, value)
}

// uiScopeCount is the number of scopes of the change's UI verification plan,
// zero without one.
func uiScopeCount(files repoFiles, root string, scope verificationScope) int {
	var plan struct {
		Scopes []json.RawMessage `json:"scopes"`
	}
	readJSONFrom(files, uiPlanPaths(root, scope)[0], &plan)
	return len(plan.Scopes)
}

// policyContent is what the plan content digest covers.
type policyContent struct {
	Artifacts map[string]string `json:"artifacts"`
	Entries   []policyEntry     `json:"entries"`
}

// policyEntry is one planned evidence entry as a rating sees it.
type policyEntry struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

// planContentDigest is the digest of the content a rating is about: the
// proposal, the design, the delta specifications, and the plan's evidence
// entries by identity, target, level, rationale, and whitespace-normalized
// scenario wording. It leaves out approval states, placements, the task list,
// and the advisory, event, and classification files, which change as the plan
// is approved and the work is done.
//
// @implements req.approvalpolicy.5f64e194c814
func planContentDigest(root string, scope verificationScope, evidence map[string][]EvidenceEntry) string {
	files := scope.files()
	content := policyContent{Artifacts: map[string]string{}, Entries: []policyEntry{}}
	for _, artifact := range scope.spec().PlanArtifacts(root, scope) {
		if artifact.Kind != "proposal" && artifact.Kind != "specification" && artifact.Kind != "design" {
			continue
		}
		if data, err := files.readFile(artifact.Path); err == nil {
			content.Artifacts[filepath.ToSlash(repositoryPath(root, artifact.Path))] = contentDigest(data)
		}
	}
	scenarios := map[string]Scenario{}
	if parsed, err := scope.spec().ParseSpecs(root, scope); err == nil {
		for _, requirement := range parsed.Requirements {
			for _, scenario := range requirement.Scenarios {
				scenarios[scenario.ID] = scenario
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(evidence)) {
		scenario, declared := scenarios[id]
		if !declared {
			scenario = Scenario{ID: id}
		}
		for _, entry := range evidence[id] {
			content.Entries = append(content.Entries, policyEntry{ID: entry.ID, Digest: evidenceDigest(scenario,
				entry)})
		}
	}
	encoded, _ := json.Marshal(content) // Strings and slices of them always marshal.
	return contentDigest(encoded)
}
