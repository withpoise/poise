package stele

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ExecutionConfig is the execution object of stele.config.json: how many
// batches may run at once.
type ExecutionConfig struct {
	Jobs json.RawMessage `json:"jobs,omitempty"`
}

// defaultJobs is the worker count without --jobs or execution.jobs: one,
// which runs the batches one at a time.
const defaultJobs = 1

// parseExecutionConfig strictly decodes the execution object and returns its
// worker count, or zero when it sets none.
//
// @implements req.execution.a55cbd74a923 Read the worker count from stele.config.json strictly
func parseExecutionConfig(raw json.RawMessage) (int, error) {
	if len(raw) == 0 {
		return 0, nil
	}
	var config ExecutionConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return 0, executionConfigError(strings.TrimPrefix(err.Error(), "json: "))
	}
	if config.Jobs == nil {
		return 0, nil
	}
	jobs, err := parseJobs(string(config.Jobs))
	if err != nil {
		return 0, executionConfigError("execution.jobs: " + err.Error())
	}
	return jobs, nil
}

func executionConfigError(problem string) error {
	return fmt.Errorf("invalid execution in stele.config.json: %s", problem)
}

// parseJobs reads a worker count: a positive integer.
func parseJobs(value string) (int, error) {
	jobs, err := strconv.Atoi(value)
	if err != nil || jobs < 1 {
		return 0, fmt.Errorf("%q is not a positive number of workers", value)
	}
	return jobs, nil
}
