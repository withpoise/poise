package stele

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

// plansCommand prints the repository plan catalog, or removes a worktree
// Stele created.
//
// @implements req.repositoryplans.6e25e1198851
// @implements req.repositoryplans.ebf72b437247
func plansCommand(arguments []string, stdout, stderr io.Writer) int {
	root, err := currentWorkingDirectory()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	var jsonOutput bool
	flags := flag.NewFlagSet("plans", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&root, "root", root, "project root")
	flags.BoolVar(&jsonOutput, "json", false, "JSON output")
	positional, err := parseInterspersed(flags, arguments)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if len(positional) > 0 && positional[0] == "remove" {
		if len(positional) != 2 {
			return writeCommandError(stderr, errors.New("stele plans remove needs one worktree PATH"))
		}
		if err := removeOwnedWorktree(root, resolveWithin(root, positional[1])); err != nil {
			return writeCommandError(stderr, err)
		}
		_, _ = fmt.Fprintf(stdout, "removed %s\n", positional[1])
		return 0
	}
	if len(positional) > 0 {
		return writeCommandError(stderr, fmt.Errorf("unknown option: %s", strings.Join(positional, " ")))
	}
	catalog, err := newPlanCatalogService().list(root)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if jsonOutput {
		content, _ := json.MarshalIndent(catalog, "", "  ")
		_, _ = stdout.Write(append(content, '\n'))
		return 0
	}
	writePlanCatalog(stdout, catalog)
	return 0
}

// parseInterspersed parses flags that may come before or after the
// positional arguments.
func parseInterspersed(flags *flag.FlagSet, arguments []string) ([]string, error) {
	positional := make([]string, 0)
	for {
		if err := flags.Parse(arguments); err != nil {
			return nil, err
		}
		if flags.NArg() == 0 {
			return positional, nil
		}
		positional = append(positional, flags.Arg(0))
		arguments = flags.Args()[1:]
	}
}

// writePlanCatalog prints one line per item and the state of each source.
func writePlanCatalog(output io.Writer, catalog PlanCatalogV1) {
	for _, item := range catalog.Items {
		_, _ = fmt.Fprintln(output, planItemLine(item))
	}
	if len(catalog.Items) == 0 {
		_, _ = fmt.Fprintln(output, "No plans found.")
	}
	for _, source := range []struct {
		name  string
		state PlanSourceState
	}{{"remote branches", catalog.Sources.Remote}, {"pull requests", catalog.Sources.PullRequests}} {
		line := source.name + ": " + source.state.State
		if source.state.Cached {
			line += " (cached refs, freshness unknown)"
		}
		if source.state.Reason != "" {
			line += " — " + source.state.Reason
		}
		_, _ = fmt.Fprintln(output, line)
	}
	for _, worktree := range catalog.Worktrees {
		_, _ = fmt.Fprintf(output, "stele %s worktree %s at %s%s\n", worktree.Kind, worktree.Path,
			shortRevision(worktree.Revision), choose(worktree.Uncommitted, " (uncommitted work)", ""))
	}
}

// planItemLine is one catalog item as a line of text.
func planItemLine(item PlanItem) string {
	where := item.Branch
	switch {
	case item.PullRequest != nil:
		where = fmt.Sprintf("#%d %s", item.PullRequest.Number, item.Branch)
	case item.Remote != "":
		where = item.Remote + "/" + item.Branch
	case where == "":
		where = "(detached)"
	}
	parts := []string{
		item.Source, where, choose(item.ChangeID != "", item.ChangeID, "-"),
		choose(item.Head == planWorkingTreeHead, "uncommitted on "+shortRevision(item.Revision),
			shortRevision(item.Head)),
	}
	switch {
	case item.Error != "":
		parts = append(parts, "unreadable: "+item.Error)
	case item.Inspection == planNotFetched:
		parts = append(parts, item.Note)
	case item.PlanApproval != nil:
		parts = append(parts, item.Stage, fmt.Sprintf("%d/%d approved", item.PlanApproval.Approved,
			item.PlanApproval.Total))
	default:
		parts = append(parts, item.Note)
	}
	if item.Cached {
		parts = append(parts, "cached")
	}
	if item.Path != "" && item.Source != planSourceCheckout && item.Source != planSourceWorkingTree {
		parts = append(parts, item.Path)
	}
	return strings.Join(parts, "  ")
}
