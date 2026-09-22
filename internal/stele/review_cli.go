package stele

import (
	"fmt"
	"io"
	"path/filepath"
)

var (
	canonicalReviewJSON = CanonicalReviewJSON
	writeReviewJSON     = writeJSON
)

// reviewCommand prints one canonical review snapshot for a phase and scope,
// or names the invalid selection and prints nothing.
//
// @implements req.reviewservice.b53b819ebbfa
func reviewCommand(parsed options, stdout, stderr io.Writer) int {
	scope := ReviewScope{Kind: "change", ID: parsed.changeID}
	if parsed.specs {
		scope = ReviewScope{Kind: "specs", ID: "specs"}
	}
	path := parsed.reviewPath
	if path != "" && !filepath.IsAbs(path) {
		path = filepath.ToSlash(filepath.Clean(path))
	}
	snapshot, err := ComposeReviewSnapshot(parsed.root, ReviewRequest{
		Phase: parsed.reviewPhase,
		Scope: scope,
		Selection: ReviewSelection{
			Path: path, RequirementID: parsed.requirementID,
			ScenarioID: parsed.reviewScenarioID,
		},
	})
	if err != nil {
		return writeCommandError(stderr, err)
	}
	content, err := canonicalReviewJSON(snapshot)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.outputPath == "" {
		_, _ = stdout.Write(content)
		return 0
	}
	if err := writeReviewJSON(resolveWithin(parsed.root, parsed.outputPath), snapshot); err != nil {
		return writeCommandError(stderr, fmt.Errorf("writing the review: %w", err))
	}
	return 0
}
