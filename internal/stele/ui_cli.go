package stele

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// uiSubcommands are the subcommands of `stele ui`.
var uiSubcommands = []string{"ids", "discover", "capture", "approve", "show", "map", "catalog"}

var errUnknownUICommand = errors.New(
	"unknown ui command; use stele ui ids, discover, capture, approve, show, map, or catalog")

// uiCommand routes a `stele ui` subcommand.
func uiCommand(command string, parsed options, stdout, stderr io.Writer) int {
	switch command {
	case "ui ids":
		return uiIdentitiesCommand(parsed, stdout, stderr)
	case "ui approve":
		return uiApproveCommand(parsed, stdout, stderr)
	case "ui show":
		return uiShowCommand(parsed, stdout, stderr)
	case "ui map":
		return uiMapCommand(parsed, stdout, stderr)
	case "ui map check":
		return uiMapCheckCommand(parsed, stdout, stderr)
	case "ui map replay":
		return uiMapReplayCommand(parsed, stdout, stderr)
	case "ui map routes":
		return uiMapRoutesCommand(parsed, stdout, stderr)
	case "ui map normalize":
		return uiMapNormalizeCommand(parsed, stdout, stderr)
	case "ui map approve":
		return uiMapApproveCommand(parsed, stdout, stderr)
	case "ui catalog":
		return uiCatalogCommand(parsed, stdout, stderr)
	default:
		return uiServiceCommand(strings.TrimPrefix(command, "ui "), parsed, stdout, stderr)
	}
}

// uiServiceCommand runs `stele ui discover` or `stele ui capture` through the
// core adapter service: exit 0 when every selected scope or capture is
// current or passed, 1 otherwise, and 2 for an invalid selection.
//
// @implements req.uiverification.60bc8df8a692
// @implements req.uiverification.77b70cddbee6
func uiServiceCommand(operation string, parsed options, stdout, stderr io.Writer) int {
	scope := resolveScope(parsed)
	result, err := runUIService(uiServiceRequest{
		root: parsed.root, scope: scope, operation: operation, preview: parsed.preview, selections: parsed.selections,
		expectDigest: parsed.expectDigest, phase: parsed.phase, output: stderr,
	})
	if errors.Is(err, errNoUIPlan) {
		return reportNoUIPlan(parsed, scope, stdout)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.json {
		writeMachineJSON(stdout, result)
		return result.storage.exitCode(resultExitCode(result.Passed))
	}
	_, _, label := scopeName(scope)
	_, _ = fmt.Fprintf(stdout, "stele %s · ui %s%s · %s\n", Version, operation,
		choose(result.Preview, " --preview", ""), label)
	if result.Preview {
		_, _ = fmt.Fprintf(stdout, "Preview of current inventories, stored in %s; it never counts toward the UI "+
			"verdict or approves a mapping.\n", uiPreviewResultsPath)
	}
	switch {
	case len(result.Outcomes) > 0:
	case result.Preview:
		_, _ = fmt.Fprintln(stdout, "No UI scope with a current inventory to preview; run stele ui discover first.")
	default:
		_, _ = fmt.Fprintf(stdout, "No approved UI scope to %s; run stele ui approve first.\n", operation)
	}
	for _, outcome := range result.Outcomes {
		mark := uiStateMarks[outcome.State]
		if outcome.State == "current" {
			mark = markPass
		}
		_, _ = fmt.Fprintf(stdout, "  %s %s  %s%s%s\n", choose(mark != "", mark, markFail), pad(outcome.State, 11),
			choose(result.Preview, "preview ", ""), outcome.ID, choose(outcome.Reason != "", " — "+outcome.Reason, ""))
	}
	for _, skipped := range result.Skipped {
		_, _ = fmt.Fprintf(stdout, "  %s %s  %s — %s\n", uiStateMarks["not-run"], pad(skipped.State, 11), skipped.ID,
			skipped.Reason)
	}
	for _, scope := range result.Review.UiScopes {
		if summary := scope.Inventory.Delta.summary(); operation == "discover" && summary != "" {
			_, _ = fmt.Fprintf(stdout, "  %s changed against its approved inventory: %s\n", scope.ID, summary)
		}
	}
	_, _ = fmt.Fprintf(stdout, "Request: %s\n", result.Request)
	return result.storage.exitCode(resultExitCode(result.Passed && len(result.Outcomes) > 0))
}

// uiShowCommand prints the UI review of a scope: UiReviewV1 with --json, or
// plain text. It never runs an adapter.
//
// @implements req.uiverification.f90c05a7d12f
func uiShowCommand(parsed options, stdout, stderr io.Writer) int {
	scope := resolveScope(parsed)
	report, model, err := loadUIContext(parsed.root, scope)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if model == nil {
		return reportNoUIPlan(parsed, scope, stdout)
	}
	selection, err := resolveReviewSelection(model, parsed.selections)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	review := composeUIReview(report, model, scope, parsed.phase, selection)
	if parsed.json {
		writeMachineJSON(stdout, review)
		return 0
	}
	renderUIReview(stdout, review, parsed.style(stdout))
	return 0
}
