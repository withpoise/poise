package stele

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

const (
	defaultEventWait = 10 * time.Minute
	maximumEventWait = time.Hour
)

// eventsSignalContext ends a wait on Ctrl-C or SIGTERM; tests replace it.
var eventsSignalContext = openSignalContext

// eventsCommand runs `stele events`: list the feed, or wait for its next
// event.
//
// @implements req.agentevents.77d8dc370191
// @implements req.agentevents.c34fef6575b7
func eventsCommand(arguments []string, stdout, stderr io.Writer) int {
	root, err := currentWorkingDirectory()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	var query EventQuery
	var kinds []string
	var jsonOutput, wait bool
	timeout := defaultEventWait
	flags := flag.NewFlagSet("events", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&root, "root", root, "project root")
	flags.StringVar(&query.Since, "since", "", "list events after this event ID")
	flags.StringVar(&query.Change, "change", "", "list one change's events")
	flags.Var(listFlag{values: &kinds}, "kind", "list events of this kind")
	flags.BoolVar(&jsonOutput, "json", false, "JSON output")
	flags.BoolVar(&wait, "wait", false, "wait for the next event")
	flags.DurationVar(&timeout, "timeout", timeout, "how long to wait")
	if err := flags.Parse(arguments); err != nil {
		return writeCommandError(stderr, err)
	}
	switch {
	case flags.NArg() > 0:
		return writeCommandError(stderr, fmt.Errorf("unknown option: %s", strings.Join(flags.Args(), " ")))
	case slices.ContainsFunc(kinds, func(kind string) bool { return !slices.Contains(eventKinds, kind) }):
		return writeCommandError(stderr, fmt.Errorf("--kind must be one of %s", strings.Join(eventKinds, ", ")))
	case timeout <= 0 || timeout > maximumEventWait:
		return writeCommandError(stderr, errors.New("--timeout must be more than 0 and at most 1h"))
	}
	query.Kinds = kinds
	var feed EventFeed
	if wait {
		ctx, stop := eventsSignalContext()
		defer stop()
		feed, err = WaitForEvents(ctx, root, query, timeout)
	} else {
		feed, err = ListEvents(root, query)
	}
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if jsonOutput {
		writeMachineJSON(stdout, feed)
		return 0
	}
	renderEventFeed(stdout, stderr, feed)
	return 0
}

// renderEventFeed prints one line per event, and the left-out files as
// warnings.
func renderEventFeed(stdout, stderr io.Writer, feed EventFeed) {
	for _, problem := range feed.Problems {
		_, _ = fmt.Fprintf(stderr, "stele: warning: %s: %s\n", problem.Path, problem.Message)
	}
	if len(feed.Events) == 0 {
		_, _ = fmt.Fprintln(stdout, choose(feed.TimedOut, "No new event before the timeout.", "No events."))
		return
	}
	for _, event := range feed.Events {
		line := fmt.Sprintf("%s  %-17s  %s  %s via %s", event.ID, event.Kind, event.Change, event.Actor.Name,
			event.Actor.Via)
		if event.Data.StartImplementation != nil && *event.Data.StartImplementation {
			line += "  start implementation"
		}
		if event.ApprovalCurrent != nil {
			line += choose(*event.ApprovalCurrent, "  (current)", "  (no longer current)")
		}
		_, _ = fmt.Fprintln(stdout, line)
	}
}
