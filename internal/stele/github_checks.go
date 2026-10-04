package stele

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	githubAnnotationBatch = 50
	githubAnnotationLimit = 500
)

// githubAnnotation is one check run annotation.
type githubAnnotation struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Level     string `json:"annotation_level"`
	Message   string `json:"message"`
	Title     string `json:"title"`
}

// GitHubCheckRun is one check run publishing creates or updates. Its name
// and title are placeholders until the GitHub presentation is designed.
type GitHubCheckRun struct {
	Name               string `json:"name"`
	Scope              string `json:"scope"`
	Conclusion         string `json:"conclusion"`
	Title              string `json:"title"`
	Annotations        int    `json:"annotations"`
	AnnotationsLeftOut int    `json:"annotationsLeftOut"`
	ID                 int64  `json:"id,omitempty"`
	annotations        []githubAnnotation
	summary            string
}

// planCheckRuns reads every report a gate wrote in a directory, with the
// summary of the same name, as one check run per scope.
//
// @implements req.githubintegration.173d599ceade
func planCheckRuns(directory string) ([]GitHubCheckRun, error) {
	reports, _ := filepath.Glob(filepath.Join(directory, "*.json")) // The pattern is well formed.
	sort.Strings(reports)
	runs := make([]GitHubCheckRun, 0, len(reports))
	for _, path := range reports {
		var report Report
		content, err := os.ReadFile(path)
		if err == nil {
			err = json.Unmarshal(content, &report)
		}
		if err != nil {
			return nil, fmt.Errorf("read the report %s: %w", filepath.Base(path), err)
		}
		scope := strings.TrimSuffix(filepath.Base(path), ".json")
		summary, _ := os.ReadFile(filepath.Join(directory, scope+".md")) // A report may have no summary.
		run := GitHubCheckRun{
			Name: "Stele / " + scope, Scope: scope, Conclusion: choose(report.Verdict == "pass", "success", "failure"),
			Title: checkRunTitle(string(summary), report.Verdict), summary: string(summary),
		}
		for _, diagnostic := range report.Diagnostics {
			if diagnostic.Source == nil || diagnostic.Source.Line < 1 {
				continue
			}
			if len(run.annotations) == githubAnnotationLimit {
				run.AnnotationsLeftOut++
				continue
			}
			run.annotations = append(run.annotations, githubAnnotation{
				Path: diagnostic.Source.Path, StartLine: diagnostic.Source.Line, EndLine: diagnostic.Source.Line,
				Level: annotationLevel(diagnostic.Severity), Message: diagnostic.Message, Title: diagnostic.Code,
			})
		}
		run.Annotations = len(run.annotations)
		runs = append(runs, run)
	}
	return runs, nil
}

// annotationLevel is the check run annotation level of a finding.
func annotationLevel(severity string) string {
	switch severity {
	case "error":
		return "failure"
	case "warning":
		return "warning"
	}
	return "notice"
}

// checkRunTitle is the first line of a summary without its heading marks, or
// the verdict.
func checkRunTitle(summary, verdict string) string {
	for line := range strings.SplitSeq(summary, "\n") {
		if title := strings.TrimSpace(strings.TrimLeft(line, "#")); title != "" {
			return title
		}
	}
	return "Stele " + verdict
}

// publishCheckRun creates the check run, or updates the one of the same
// name on the head commit, sending its annotations in batches of 50.
//
// @implements req.githubintegration.173d599ceade
func (client *githubClient) publishCheckRun(run *GitHubCheckRun, head string) error {
	var existing struct {
		CheckRuns []struct {
			ID int64 `json:"id"`
		} `json:"check_runs"`
	}
	if _, err := client.call("GET", fmt.Sprintf("/repos/%s/commits/%s/check-runs?check_name=%s",
		client.repository, head, url.QueryEscape(run.Name)), nil, &existing); err != nil {
		return err
	}
	batch := func(start int) map[string]any {
		output := map[string]any{"title": run.Title, "summary": run.summary}
		// GitHub refuses a null annotations list, so a run without any omits it.
		end := min(start+githubAnnotationBatch, len(run.annotations))
		if annotations := run.annotations[start:end]; len(annotations) > 0 {
			output["annotations"] = annotations
		}
		return output
	}
	body := map[string]any{
		"name": run.Name, "head_sha": head, "status": "completed", "conclusion": run.Conclusion, "output": batch(0),
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if len(existing.CheckRuns) > 0 {
		run.ID = existing.CheckRuns[0].ID
		if _, err := client.call("PATCH", fmt.Sprintf("/repos/%s/check-runs/%d", client.repository, run.ID), body,
			nil); err != nil {
			return err
		}
	} else {
		if _, err := client.call("POST", "/repos/"+client.repository+"/check-runs", body, &created); err != nil {
			return err
		}
		run.ID = created.ID
	}
	for start := githubAnnotationBatch; start < len(run.annotations); start += githubAnnotationBatch {
		if _, err := client.call("PATCH", fmt.Sprintf("/repos/%s/check-runs/%d", client.repository, run.ID),
			map[string]any{"output": batch(start)}, nil); err != nil {
			return err
		}
	}
	return nil
}
