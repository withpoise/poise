package stele

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

// adviseSignalContext ends on Ctrl-C or SIGTERM, which stops the advisory
// command. Tests replace it.
var adviseSignalContext = openSignalContext

// adviseCommand runs `stele advise`: generate an advisory with the
// configured command, print the command's input, or record an advisory
// produced elsewhere.
//
// @implements req.advisoryreview.bbbd3f84f4c3 Generate from the command line
// @implements req.advisoryreview.e229d28ba99e Record from the command line
func adviseCommand(arguments []string, stdout, stderr io.Writer) int {
	root, err := currentWorkingDirectory()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	var change, record string
	phase := reviewPhaseImplementation
	var jsonOutput, printInput bool
	flags := flag.NewFlagSet("advise", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&root, "root", root, "project root")
	flags.StringVar(&change, "change", "", "change to advise on")
	flags.StringVar(&phase, "phase", phase, "plan or implementation")
	flags.StringVar(&record, "record", "", "advisory file produced elsewhere")
	flags.BoolVar(&jsonOutput, "json", false, "JSON output")
	flags.BoolVar(&printInput, "print-input", false, "print the advisory command's input and run nothing")
	if err := flags.Parse(arguments); err != nil {
		return writeCommandError(stderr, err)
	}
	if flags.NArg() > 0 {
		return writeCommandError(stderr, fmt.Errorf("unknown option: %s", strings.Join(flags.Args(), " ")))
	}
	if record != "" && printInput {
		return writeCommandError(stderr, errors.New("--record cannot be combined with --print-input"))
	}
	if record == "" && change == "" {
		return writeCommandError(stderr, errors.New("stele advise needs --change ID, or --record FILE"))
	}
	if printInput {
		input, err := ComposeAdvisoryInput(root, change, phase)
		if err != nil {
			return writeCommandError(stderr, err)
		}
		writeMachineJSON(stdout, input)
		return 0
	}
	ctx, stop := adviseSignalContext()
	defer stop()
	var advisory ReviewAdvisory
	requester := AdvisoryRequester{Via: "cli"}
	if record != "" {
		raw, readErr := os.ReadFile(resolveWithin(root, record))
		if readErr != nil {
			return writeCommandError(stderr, fmt.Errorf("reading the advisory: %w", readErr))
		}
		changeFlag, phaseFlag := change, ""
		if flagWasSet(flags, "phase") {
			phaseFlag = phase
		}
		advisory, err = RecordAdvisory(ctx, RecordAdvisoryRequest{
			Root: root, Raw: raw, Change: changeFlag, Phase: phaseFlag, RequestedBy: requester,
		})
	} else {
		advisory, err = GenerateAdvisory(ctx, AdvisoryRequest{
			Root: root, Change: change, Phase: phase, RequestedBy: requester,
		})
	}
	return renderAdvisoryResult(stdout, stderr, jsonOutput, advisory, err)
}

// flagWasSet reports whether an option was given on the command line.
func flagWasSet(flags *flag.FlagSet, name string) bool {
	set := false
	flags.Visit(func(option *flag.Flag) { set = set || option.Name == name })
	return set
}

// renderAdvisoryResult prints a stored advisory, or why none was stored:
// exit 1 for a failed command, invalid output, or a stale record, and 2 for
// usage errors and a missing command.
func renderAdvisoryResult(stdout, stderr io.Writer, jsonOutput bool, advisory ReviewAdvisory, err error) int {
	var invalid *AdvisoryInvalidError
	var failed *AdvisoryFailedError
	switch {
	case errors.As(err, &invalid):
		_, _ = fmt.Fprintln(stderr, "stele: the advisory is invalid; nothing was written:")
		for _, problem := range invalid.Problems {
			_, _ = fmt.Fprintf(stderr, "  %s\n", problem)
		}
		return 1
	case errors.As(err, &failed), errors.Is(err, errAdvisoryBusy), errors.Is(err, context.Canceled):
		_, _ = fmt.Fprintf(stderr, "stele: %s; nothing was written\n", err)
		return 1
	case err != nil:
		return writeCommandError(stderr, err)
	case jsonOutput:
		writeMachineJSON(stdout, advisory)
	default:
		_, _ = fmt.Fprintf(stdout, "✓ stored the %s advisory of %s (%s), by %s %s\n", advisory.Phase,
			advisory.Change, advisory.State, advisory.Generator.Name, advisory.Generator.Model)
		_, _ = fmt.Fprintf(stdout, "  %s\n", advisoryRelativePath(advisory.Change, advisory.Phase))
		if advisory.State == advisoryStateStale {
			_, _ = fmt.Fprintln(stdout, "  The change moved while the advisor ran, so the advisory is shown as stale.")
		}
		_, _ = fmt.Fprintln(stdout, "  The advisory is model-authored guidance; it is never a verdict.")
	}
	return 0
}
