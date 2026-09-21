package stele

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
)

// UiIdentityAssignment is one UI scope that gained, or when checking lacks,
// an identity.
type UiIdentityAssignment struct {
	ID    string `json:"id,omitempty"`
	Kind  string `json:"kind"`
	Title string `json:"title,omitempty"`
	Path  string `json:"path"`
	Line  int    `json:"line"`
}

// UiIdentityResult reports the identities `stele ui ids` assigned.
type UiIdentityResult struct {
	SchemaVersion int                    `json:"schemaVersion"`
	ChangeID      string                 `json:"changeId"`
	Mode          string                 `json:"mode"`
	Verdict       string                 `json:"verdict"`
	Assignments   []UiIdentityAssignment `json:"assignments"`
	Diagnostics   []Diagnostic           `json:"diagnostics"`
}

// errNoUIPlan reports a scope without a UI plan; the ui commands then have
// nothing to do and succeed.
var errNoUIPlan = errors.New("no UI plan")

// assignUIIdentities gives every UI scope without an identity a new one,
// derived like a Verification-ID from the change, the capability of its
// first linked behavior, and its place in the plan. Existing identities
// never change. It writes the plan in canonical form unless checking, so a
// second run changes nothing, and writes nothing while the plan is invalid.
//
// @implements req.uiverification.5e2515722166
func assignUIIdentities(root string, scope verificationScope, check bool) (UiIdentityResult, error) {
	result := UiIdentityResult{
		SchemaVersion: 1, ChangeID: scope.changeID, Mode: choose(check, "check", "write"), Verdict: "pass",
		Assignments: []UiIdentityAssignment{}, Diagnostics: []Diagnostic{},
	}
	path := uiPlanPaths(root, scope)[0]
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return result, errNoUIPlan
	}
	if err != nil {
		return result, err
	}
	source := repositoryPath(root, path)
	plan, diagnostics := parseUIPlan(content, source)
	if len(diagnostics) > 0 {
		result.Verdict, result.Diagnostics = "fail", diagnostics
		return result, nil
	}
	taken := declaredUIIdentities(diskFiles{}, root)
	anchors, err := scanUIAnchors(diskFiles{}, root)
	if err != nil {
		return result, err
	}
	for _, anchor := range anchors {
		taken[anchor.ID] = true
	}
	for index := range plan.Scopes {
		scope := &plan.Scopes[index]
		if scope.ID != "" {
			continue
		}
		namespace := behaviorIdentityPattern.FindStringSubmatch(scope.linkedBehavior()[0])[2]
		assignment := UiIdentityAssignment{Kind: scope.Kind, Title: scope.Title, Path: source, Line: scope.extra.line}
		if !check {
			scope.ID = derivedIdentity("ui", namespace, []string{
				identityDerivationVersion, plan.ChangeID, "ui", namespace, scope.Kind, scope.Title, strconv.Itoa(index),
			}, taken)
			taken[scope.ID] = true
			assignment.ID = scope.ID
		}
		result.Assignments = append(result.Assignments, assignment)
	}
	if check {
		result.Verdict = choose(len(result.Assignments) == 0, "pass", "fail")
		return result, nil
	}
	if canonical := canonicalUIPlan(plan); !bytes.Equal(canonical, content) {
		return result, writeFileAtomic(path, canonical)
	}
	return result, nil
}

// uiIdentitiesCommand runs `stele ui ids`.
func uiIdentitiesCommand(parsed options, stdout, stderr io.Writer) int {
	scope := resolveScope(parsed)
	result, err := assignUIIdentities(parsed.root, scope, parsed.check)
	if errors.Is(err, errNoUIPlan) {
		return reportNoUIPlan(parsed, scope, stdout)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.json {
		writeMachineJSON(stdout, result)
		return resultExitCode(result.Verdict == "pass")
	}
	for _, item := range result.Diagnostics {
		_, _ = fmt.Fprintf(stdout, "✗ %s %s:%d %s\n", item.Code, item.Source.Path, item.Source.Line, item.Message)
	}
	switch {
	case len(result.Diagnostics) > 0:
		_, _ = fmt.Fprintln(stdout, "Fix the UI plan before assigning identities; nothing was written.")
	case len(result.Assignments) == 0:
		_, _ = fmt.Fprintln(stdout, "✓ every UI scope has an identity")
	case parsed.check:
		_, _ = fmt.Fprintf(stdout, "✗ %s without an identity; run stele ui ids\n",
			plural(len(result.Assignments), "UI scope"))
	default:
		_, _ = fmt.Fprintf(stdout, "✓ assigned identities to %s\n", plural(len(result.Assignments), "UI scope"))
	}
	for _, assignment := range result.Assignments {
		_, _ = fmt.Fprintf(stdout, "  %s:%d %s %s %q\n", assignment.Path, assignment.Line,
			choose(assignment.ID != "", assignment.ID, "(no identity)"), assignment.Kind, assignment.Title)
	}
	return resultExitCode(result.Verdict == "pass")
}

// reportNoUIPlan tells that a scope has no UI plan; there is nothing to do.
func reportNoUIPlan(parsed options, scope verificationScope, stdout io.Writer) int {
	_, _, label := scopeName(scope)
	if parsed.json {
		writeMachineJSON(stdout, map[string]any{"schemaVersion": 1, "uiPlan": false})
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "The %s %s no UI plan (%s); there is nothing to do.\n", label,
		choose(scope.currentSpecs, "have", "has"), uiPlanFile)
	return 0
}
