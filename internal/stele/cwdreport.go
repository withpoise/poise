package stele

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// finishCwd retains completion per file while decoding the shared report once.
//
// @implements req.testrunners.8316ca8c0bfd
func (reader *reportBatchReader) finishCwd(content []byte) []batchLine {
	fileTests := reader.batch.decodeCwdReport(content)
	if fileTests == nil {
		return nil
	}
	reader.done = true
	lines := make([]batchLine, 0)
	for _, file := range reader.batch.files {
		tests, completed := fileTests(file.absolute)
		reader.done = reader.done && completed
		for _, name := range reader.batch.fileNames(file.path) {
			line, found := selectorResult(name, tests)
			if !found && !completed {
				continue
			}
			if !found {
				line = batchLine{}
			}
			line.name = reader.batch.resultName(testGroupKey{Path: file.path, Selector: name})
			line.found = true
			lines = append(lines, line)
		}
	}
	return lines
}

func (batch testBatch) decodeCwdReport(content []byte) func(string) ([]reportedTest, bool) {
	switch batch.runner {
	case vitestRunner:
		var report vitestReport
		if json.Unmarshal(content, &report) != nil {
			return nil
		}
		return report.fileTests
	case jestRunner:
		var report jestReport
		if json.Unmarshal(content, &report) != nil {
			return nil
		}
		return report.fileTests
	default:
		var report playwrightReport
		if json.Unmarshal(content, &report) != nil {
			return nil
		}
		return func(file string) ([]reportedTest, bool) {
			selected := batch
			selected.file = file
			return report.fileTests(selected)
		}
	}
}

// matchesPlaywrightFile uses the report's root directory for cwd batches.
// Older wrapper reports without config are accepted only with a unique suffix.
func (batch testBatch) matchesPlaywrightFile(root, reported string) bool {
	if reported == "" {
		return false
	}
	if batch.files == nil {
		return strings.HasSuffix(filepath.ToSlash(batch.file), "/"+reported)
	}
	if filepath.IsAbs(reported) {
		return sameFile(reported, batch.file)
	}
	if root != "" {
		return sameFile(filepath.Join(root, filepath.FromSlash(reported)), batch.file)
	}
	matched := ""
	for _, file := range batch.files {
		if strings.HasSuffix(filepath.ToSlash(file.absolute), "/"+reported) {
			if matched != "" {
				return false
			}
			matched = file.absolute
		}
	}
	return matched == batch.file
}
