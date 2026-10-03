package stele

import (
	"fmt"
	"path/filepath"
	"strings"
)

// sharedInputContext is newInputContext, once per composition: every scope of
// a composition computes its input sets over the same files, so one context
// answers for all of them.
func sharedInputContext(repo repoFiles, root string) (*inputContext, error) {
	type created struct {
		inputs *inputContext
		err    error
	}
	result := memoized(repo, "inputContext\x00"+root, func() created {
		inputs, err := newInputContext(repo, root)
		return created{inputs: inputs, err: err}
	})
	return result.inputs, result.err
}

// sharedEvidence reads the stored evidence file once per composition, nil
// when there is none.
func sharedEvidence(repo repoFiles, root string) *Evidence {
	return memoized(repo, "evidence\x00"+root, func() *Evidence {
		var evidence Evidence
		if readJSONFrom(repo, filepath.Join(root, defaultEvidencePath), &evidence) {
			return &evidence
		}
		return nil
	})
}

// sharedJudgment judges the stored evidence against the repository inputs,
// once per composition and evidence.
func sharedJudgment(repo repoFiles, root string, inputs *inputContext, evidence *Evidence) (inputFreshness, error) {
	type judged struct {
		freshness inputFreshness
		err       error
	}
	result := memoized(repo, fmt.Sprintf("judgment\x00%s\x00%p", root, evidence), func() judged {
		freshness, err := inputs.judge(evidence)
		return judged{freshness: freshness, err: err}
	})
	return result.freshness, result.err
}

// parseCurrentSpecs parses the current specifications for the code that only
// reads their requirements, once per composition.
func parseCurrentSpecs(repo repoFiles, root string, files []string) (ParsedSpecs, error) {
	type parsedFiles struct {
		parsed ParsedSpecs
		err    error
	}
	result := memoized(repo, "currentSpecs\x00"+root+"\x00"+strings.Join(files, "\x00"), func() parsedFiles {
		parsed, err := parseSpecFiles(repo, root, files, "")
		return parsedFiles{parsed: parsed, err: err}
	})
	return result.parsed, result.err
}
