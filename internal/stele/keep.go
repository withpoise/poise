package stele

import "slices"

// keptResults splits the selected groups into those that must run and the
// stored executions kept instead. An execution is kept when it passed and its
// recorded input set is the one its test would run with now: the same test
// file, implementing files, and reachable files with the same content. Every
// anchor added to or removed from a test edits its file, so such a test always
// runs again. A kept execution names the group's scenarios and evidence
// entries, as a new execution would, and keeps everything else it recorded.
//
// @implements req.execution.c8346f147f9f Keep a stored execution that passed with the inputs its test has now
func keptResults(groups []testGroup, stored Evidence, recorded recordedInputs) ([]testGroup, []TestExecution) {
	if stored.SchemaVersion < evidenceSchemaVersion {
		return groups, nil
	}
	previous := make(map[testGroupKey]TestExecution, len(stored.Executions))
	for _, execution := range stored.Executions {
		previous[executionKey(execution)] = execution
	}
	run := make([]testGroup, 0, len(groups))
	kept := make([]TestExecution, 0)
	for _, group := range groups {
		execution, found := previous[group.Key]
		if !found || !keepable(group, execution, recorded) {
			run = append(run, group)
			continue
		}
		execution.ScenarioIDs = slices.Clone(group.IDs)
		execution.EvidenceIDs = slices.Clone(group.EvidenceIDs)
		kept = append(kept, execution)
	}
	return run, kept
}

// keepable reports whether a stored execution can stand for its group.
func keepable(group testGroup, execution TestExecution, recorded recordedInputs) bool {
	current, computed := recorded.computed[group.Key]
	return computed && execution.Outcome == "passed" && execution.InputDigest == current.set.Digest
}

// mergeKept places kept and new executions in group order.
func mergeKept(groups []testGroup, ran, kept []TestExecution) []TestExecution {
	byKey := make(map[testGroupKey]TestExecution, len(ran)+len(kept))
	for _, execution := range append(slices.Clone(ran), kept...) {
		byKey[executionKey(execution)] = execution
	}
	executions := make([]TestExecution, 0, len(byKey))
	for _, group := range groups {
		if execution, found := byKey[group.Key]; found {
			executions = append(executions, execution)
		}
	}
	return executions
}
