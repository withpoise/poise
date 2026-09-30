package stele

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// InputsConfig is one entry of the inputs list of stele.config.json: the
// repository files, selected by the files globs, that are inputs of every
// test file the tests globs select.
type InputsConfig struct {
	Tests []string `json:"tests"`
	Files []string `json:"files"`
}

// declaredInputs is the validated inputs list with its compiled globs.
type declaredInputs struct {
	entries []declaredInputsEntry
}

type declaredInputsEntry struct {
	tests []*regexp.Regexp
	files []*regexp.Regexp
}

// parseInputsConfig strictly decodes the inputs list of stele.config.json.
// Any problem names the entry, so every command stops before it runs.
//
// @implements req.execution.02b27ce8df3a
func parseInputsConfig(raw json.RawMessage) (declaredInputs, error) {
	if len(raw) == 0 {
		return declaredInputs{}, nil
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return declaredInputs{}, inputsConfigError("inputs must be a list of entries with tests and files")
	}
	declared := declaredInputs{}
	for index, raw := range entries {
		entry, problem := decodeInputsEntry(raw)
		if problem != "" {
			return declaredInputs{}, inputsConfigError(fmt.Sprintf("inputs[%d]: %s", index, problem))
		}
		declared.entries = append(declared.entries, entry)
	}
	return declared, nil
}

func inputsConfigError(problem string) error {
	return fmt.Errorf("invalid inputs in stele.config.json: %s", problem)
}

// decodeInputsEntry reads one entry, rejecting unknown keys, empty lists, and
// globs that are absolute or leave the root.
func decodeInputsEntry(raw json.RawMessage) (declaredInputsEntry, string) {
	var config InputsConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return declaredInputsEntry{}, strings.TrimPrefix(err.Error(), "json: ")
	}
	entry := declaredInputsEntry{}
	for _, list := range []struct {
		name     string
		globs    []string
		compiled *[]*regexp.Regexp
	}{{"tests", config.Tests, &entry.tests}, {"files", config.Files, &entry.files}} {
		if len(list.globs) == 0 {
			return declaredInputsEntry{}, list.name + " must list at least one glob pattern"
		}
		for _, glob := range list.globs {
			compiled, problem := compileRunnerGlob(glob)
			if problem != "" {
				return declaredInputsEntry{}, strings.Replace(problem, "match pattern", list.name+" pattern", 1)
			}
			*list.compiled = append(*list.compiled, compiled...)
		}
	}
	return entry, ""
}

// matching returns the entries whose tests globs match a test file.
func (declared declaredInputs) matching(test string) []declaredInputsEntry {
	matched := make([]declaredInputsEntry, 0)
	for _, entry := range declared.entries {
		if matchesAny(entry.tests, test) {
			matched = append(matched, entry)
		}
	}
	return matched
}

func matchesAny(patterns []*regexp.Regexp, path string) bool {
	for _, pattern := range patterns {
		if pattern.MatchString(path) {
			return true
		}
	}
	return false
}
