package stele

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// recordedInputs are the input sets of the tests a run executes, by test.
type recordedInputs struct {
	definitions map[testGroupKey]executionInputs
	computed    map[testGroupKey]computedInputs
	sets        map[string]InputSet
}

// recordInputs computes the input set of every group before its test runs:
// seeded by the test file and the files of the `@implements` anchors of the
// requirements whose scenarios it proves.
//
// @implements req.execution.78443a75f55a Seed each execution with its test and the proven requirements' code
func recordInputs(inputs *inputContext, parsed ParsedSpecs, anchors []Anchor, groups []testGroup) (
	recordedInputs, error,
) {
	recorded := recordedInputs{
		definitions: map[testGroupKey]executionInputs{}, computed: map[testGroupKey]computedInputs{},
		sets: map[string]InputSet{},
	}
	requirementOf := map[string]string{}
	for _, requirement := range parsed.Requirements {
		for _, scenario := range requirement.Scenarios {
			requirementOf[scenario.ID] = requirement.ID
		}
	}
	codeFiles := map[string][]string{}
	for _, anchor := range anchors {
		if anchor.Kind == "code" {
			codeFiles[anchor.ID] = append(codeFiles[anchor.ID], anchor.Path)
		}
	}
	definitions := make([]executionInputs, 0, len(groups))
	for _, group := range groups {
		seeds := make([]string, 0)
		for _, id := range group.IDs {
			seeds = append(seeds, codeFiles[requirementOf[id]]...)
		}
		slices.Sort(seeds)
		seeds = slices.DeleteFunc(slices.Compact(seeds), func(seed string) bool { return seed == group.Key.Path })
		definition := executionInputs{test: group.Key.Path, seeds: seeds, endToEnd: endToEndEvidence(group.EvidenceIDs)}
		recorded.definitions[group.Key] = definition
		definitions = append(definitions, definition)
	}
	if err := inputs.prepare(definitions); err != nil {
		return recordedInputs{}, err
	}
	for key, definition := range recorded.definitions {
		computed := inputs.inputsFor(definition)
		recorded.computed[key] = computed
		recorded.sets[computed.set.Digest] = computed.set
	}
	return recorded, nil
}

// endToEndEvidence reports whether a test proves end-to-end evidence, or
// evidence without a level, which says nothing about what the test reaches.
func endToEndEvidence(evidenceIDs []string) bool {
	if len(evidenceIDs) == 0 {
		return true
	}
	return slices.ContainsFunc(evidenceIDs, func(id string) bool { return levelOf(id) == "e2e" })
}

// stamp records an execution's input set and the revision it ran at.
func (recorded recordedInputs) stamp(execution *TestExecution, revision string) {
	key := executionKey(*execution)
	definition, computed := recorded.definitions[key], recorded.computed[key]
	execution.InputDigest = computed.set.Digest
	execution.Seeds = definition.seeds
	execution.EndToEnd = definition.endToEnd
	execution.Widened = computed.widened
	execution.TestedRevision = revision
}

// referencedInputSets lists, by digest, the input sets the executions use:
// those computed now first, then those recorded before.
func referencedInputSets(executions []TestExecution, computed map[string]InputSet, stored []InputSet) []InputSet {
	known := setsByDigest(stored)
	maps.Copy(known, computed)
	sets := make([]InputSet, 0)
	for _, execution := range executions {
		if set, found := known[execution.InputDigest]; found {
			sets = append(sets, set)
			delete(known, execution.InputDigest)
		}
	}
	slices.SortFunc(sets, func(a, b InputSet) int { return strings.Compare(a.Digest, b.Digest) })
	return sets
}

// setsByDigest indexes input sets by their digest.
func setsByDigest(sets []InputSet) map[string]InputSet {
	result := make(map[string]InputSet, len(sets))
	for _, set := range sets {
		result[set.Digest] = set
	}
	return result
}

// RecordCurrentInputs records stored evidence as a run of the current
// repository would record it: evidence schema version 5, the repository
// digest, and every execution bound to its own current input set, seeded by
// its recorded seeds. Review fixtures use it to script runs.
func RecordCurrentInputs(root string, evidence *Evidence) error {
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		return err
	}
	definitions := make([]executionInputs, 0, len(evidence.Executions))
	for _, execution := range evidence.Executions {
		definitions = append(definitions, inputsOf(execution))
	}
	if err := inputs.prepare(definitions); err != nil {
		return err
	}
	sets := map[string]InputSet{}
	for index := range evidence.Executions {
		execution := &evidence.Executions[index]
		computed := inputs.inputsFor(inputsOf(*execution))
		execution.InputDigest, execution.Widened = computed.set.Digest, computed.widened
		execution.TestedRevision = cmp.Or(execution.TestedRevision, evidence.TestedRevision)
		sets[computed.set.Digest] = computed.set
	}
	evidence.SchemaVersion = evidenceSchemaVersion
	evidence.InputDigest = inputs.repositorySet().Digest
	evidence.InputSets = referencedInputSets(evidence.Executions, sets, nil)
	return nil
}
