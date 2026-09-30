package stele

import (
	"cmp"
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
)

// recordedNow re-records hand-written evidence the way a run of the current
// inputs records it. Evidence whose file digest is the current repository
// digest, or the reviewed digest of a review snapshot, becomes schema
// version 5, and each of its executions that carries
// that digest, or none, gets its own current input set; an execution with
// another digest stays stale. Other evidence is returned unchanged.
func recordedNow(t *testing.T, root string, evidence Evidence) Evidence {
	t.Helper()
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	repository := inputs.repositorySet().Digest
	if reviewed := inputs.reviewedDigest(); evidence.InputDigest == reviewed {
		evidence.InputDigest = repository
		for index := range evidence.Executions {
			if evidence.Executions[index].InputDigest == reviewed {
				evidence.Executions[index].InputDigest = repository
			}
		}
	}
	if evidence.InputDigest != repository {
		return evidence
	}
	current := slices.DeleteFunc(slices.Clone(evidence.Executions), func(execution TestExecution) bool {
		return cmp.Or(execution.InputDigest, evidence.InputDigest) != repository
	})
	stale := slices.DeleteFunc(slices.Clone(evidence.Executions), func(execution TestExecution) bool {
		return cmp.Or(execution.InputDigest, evidence.InputDigest) == repository
	})
	evidence.Executions = current
	if err := RecordCurrentInputs(root, &evidence); err != nil {
		t.Fatal(err)
	}
	evidence.Executions = append(evidence.Executions, stale...)
	return evidence
}

// writeRecordedNow writes evidence given as JSON, re-recorded as a run of the
// current inputs would record it.
func writeRecordedNow(t *testing.T, root, content string) {
	t.Helper()
	var evidence Evidence
	if err := json.Unmarshal([]byte(content), &evidence); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(root, defaultEvidencePath), recordedNow(t, root, evidence)); err != nil {
		t.Fatal(err)
	}
}

// currentDigest is the current repository digest of a project.
func currentDigest(t *testing.T, root string) string {
	t.Helper()
	digest, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}
