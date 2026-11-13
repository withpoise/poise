package stele

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// runnerBatchMode distinguishes omission from an explicitly empty or null mode.
type runnerBatchMode string

func (mode *runnerBatchMode) UnmarshalJSON(content []byte) error {
	var value string
	if json.Unmarshal(content, &value) != nil || value != "cwd" {
		return fmt.Errorf(`batch must be "cwd"`)
	}
	*mode = runnerBatchMode(value)
	return nil
}

// batchFile keeps the public path separate from command and report spellings.
type batchFile struct {
	path     string
	target   string
	absolute string
}

// cwdTestBatch gives a configured file a stable entry/directory identity.
//
// @implements req.testrunners.8316ca8c0bfd
func cwdTestBatch(batch testBatch, entry int) testBatch {
	batch.files = []batchFile{{path: batch.path, target: batch.target, absolute: batch.file}}
	batch.entry = entry
	batch.key = fmt.Sprintf("cwd\x00%s\x00%d\x00%s", batch.runner, entry, filepath.Clean(batch.directory))
	relative, _ := relativePath(batch.root, batch.directory)
	batch.path = filepath.ToSlash(relative)
	return batch
}

func (batch testBatch) cwdLabel() string {
	return fmt.Sprintf("%s runners[%d] cwd=%s", batch.runner, batch.entry, batch.path)
}

func (batch *testBatch) sortFiles() {
	slices.SortFunc(batch.files, func(left, right batchFile) int { return strings.Compare(left.path, right.path) })
	batch.files = slices.Compact(batch.files)
}

// resultName qualifies report results without changing streaming readers' names.
func (batch testBatch) resultName(key testGroupKey) string {
	if batch.files != nil {
		return key.Path + "\x00" + key.Selector
	}
	return key.Selector
}

func (batch testBatch) fileNames(path string) []string {
	names := make([]string, 0)
	for _, group := range batch.groups {
		if group.Key.Path == path {
			names = append(names, group.Key.Selector)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (batch testBatch) fileArguments() []string {
	if batch.files == nil {
		return []string{batch.target}
	}
	arguments := make([]string, 0, len(batch.files))
	for _, file := range batch.files {
		arguments = append(arguments, file.target)
	}
	return arguments
}

// cwdEnvironment describes every selection, even for a one-file cwd batch.
//
// @implements req.testrunners.0531332303eb
func (batch testBatch) cwdEnvironment(environment []string) []string {
	environment = slices.DeleteFunc(environment, func(value string) bool {
		return strings.HasPrefix(value, "STELE_TEST_FILE=") || strings.HasPrefix(value, "STELE_TEST_NAMES=") ||
			strings.HasPrefix(value, "STELE_TEST_FILES=") || strings.HasPrefix(value, "STELE_TEST_SELECTIONS=")
	})
	paths := make([]string, 0, len(batch.files))
	selections := make([]struct {
		Path      string   `json:"path"`
		Selectors []string `json:"selectors"`
	}, len(batch.files))
	for index, file := range batch.files {
		paths = append(paths, file.path)
		selections[index].Path, selections[index].Selectors = file.path, batch.fileNames(file.path)
	}
	files, _ := json.Marshal(paths)
	selected, _ := json.Marshal(selections)
	names, _ := json.Marshal(batch.names())
	return append(environment, "STELE_TEST_FILES="+string(files), "STELE_TEST_SELECTIONS="+string(selected),
		"STELE_TEST_NAMES="+string(names))
}
