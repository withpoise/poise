package stele

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
)

// requestOptions are the options of `stele requests` and its subcommands.
type requestOptions struct {
	root, change, phase, kind, target, note, digest, by, summary string
	states, commits, evidence                                    []string
	json                                                         bool
}

// requestsCommand runs `stele requests`: list requests, or create, claim,
// answer, or withdraw one.
//
// @implements req.agentrequests.b1786bc6dbfe
func requestsCommand(arguments []string, stdout, stderr io.Writer) int {
	root, err := currentWorkingDirectory()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	subcommand, id := "list", ""
	if len(arguments) > 0 && slices.Contains([]string{"create", "claim", "answer", "withdraw"}, arguments[0]) {
		subcommand, arguments = arguments[0], arguments[1:]
		if subcommand != "create" && len(arguments) > 0 && !strings.HasPrefix(arguments[0], "-") {
			id, arguments = arguments[0], arguments[1:]
		}
	}
	options := requestOptions{root: root}
	flags := flag.NewFlagSet("requests", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.root, "root", root, "project root")
	flags.StringVar(&options.change, "change", "", "change")
	flags.StringVar(&options.phase, "phase", reviewPhaseImplementation, "plan or implementation")
	flags.StringVar(&options.kind, "kind", "", "request kind")
	flags.StringVar(&options.target, "target", "", "request target")
	flags.StringVar(&options.note, "note", "", "what to do")
	flags.StringVar(&options.digest, "expect-digest", "", "the review digest the request was made at")
	flags.StringVar(&options.by, "by", "", "who acts")
	flags.StringVar(&options.summary, "summary", "", "answer summary")
	flags.Var(listFlag{values: &options.states}, "state", "requests in this state, or the answer state")
	flags.Var(listFlag{values: &options.commits}, "commit", "commit of an answer")
	flags.Var(listFlag{values: &options.evidence}, "evidence", "evidence ID of an answer")
	flags.BoolVar(&options.json, "json", false, "JSON output")
	if err := flags.Parse(arguments); err != nil {
		return writeCommandError(stderr, err)
	}
	if flags.NArg() > 0 {
		return writeCommandError(stderr, fmt.Errorf("unknown option: %s", strings.Join(flags.Args(), " ")))
	}
	if subcommand == "list" {
		return listRequestsCommand(options, stdout, stderr)
	}
	if subcommand != "create" && id == "" {
		return writeCommandError(stderr, fmt.Errorf("stele requests %s needs a request ID", subcommand))
	}
	if options.by == "" {
		options.by = gitUserName(options.root)
	}
	return runRequestOperation(subcommand, id, options, stdout, stderr)
}

// listRequestsCommand prints the requests of the project or of a change.
func listRequestsCommand(options requestOptions, stdout, stderr io.Writer) int {
	states := options.states
	for _, state := range states {
		if !slices.Contains(requestStates, state) {
			return writeCommandError(stderr, fmt.Errorf("--state must be one of %s", strings.Join(requestStates, ", ")))
		}
	}
	list := ListRequests(options.root, options.change, states)
	if options.json {
		writeMachineJSON(stdout, list)
		return 0
	}
	for _, problem := range list.Problems {
		_, _ = fmt.Fprintf(stderr, "stele: warning: %s: %s\n", problem.Path, problem.Message)
	}
	if len(list.Requests) == 0 {
		_, _ = fmt.Fprintln(stdout, "No requests.")
	}
	for _, request := range list.Requests {
		renderRequest(stdout, request)
	}
	return 0
}

// renderRequest prints one request on two lines.
func renderRequest(stdout io.Writer, request ListedRequest) {
	state := request.State
	if request.Claimant != nil {
		state += " by " + request.Claimant.Name
	}
	_, _ = fmt.Fprintf(stdout, "%s  %s  %s  %s  %s (asked by %s)\n", request.ID, request.Change, request.Kind,
		requestTargetLabel(request.Target), state, request.Requester.Name)
	_, _ = fmt.Fprintf(stdout, "  %s\n", strings.ReplaceAll(request.Note, "\n", "\n  "))
	if request.Answer != nil {
		_, _ = fmt.Fprintf(stdout, "  answer: %s\n", strings.ReplaceAll(request.Answer.Summary, "\n", "\n  "))
	}
}

// requestTargetLabel names a request's target in one word.
func requestTargetLabel(target RequestTarget) string {
	switch target.Kind {
	case "attention":
		return target.Code
	case "review":
		return "review " + target.Event
	case "change":
		return "the change"
	default:
		return target.ID
	}
}

// parseRequestTarget reads --target: a JSON object, `change`, or
// `requirement:ID`, `scenario:ID`, or `review:EVENT`.
func parseRequestTarget(value string) (RequestTarget, error) {
	var target RequestTarget
	kind, id, _ := strings.Cut(value, ":")
	switch {
	case strings.HasPrefix(value, "{"):
		if err := decodeStrict([]byte(value), &target); err != nil {
			return target, fmt.Errorf("invalid --target: %w", err)
		}
		return target, nil
	case value == "change":
		return RequestTarget{Kind: "change"}, nil
	case (kind == "requirement" || kind == "scenario") && id != "":
		return RequestTarget{Kind: kind, ID: id}, nil
	case kind == "review" && id != "":
		return RequestTarget{Kind: kind, Event: id}, nil
	}
	return target, errors.New("--target must be change, requirement:ID, scenario:ID, review:EVENT, or a JSON object")
}

// runRequestOperation creates, claims, answers, or withdraws a request:
// exit 1 for a refusal, 2 for an invalid invocation.
func runRequestOperation(subcommand, id string, options requestOptions, stdout, stderr io.Writer) int {
	actor := EventActor{Via: "cli", Name: options.by}
	action := RequestAction{
		Root: options.root, Request: id, Actor: actor, State: strings.Join(options.states,
			","), Summary: options.summary,
		Commits: options.commits, Evidence: options.evidence,
	}
	var request ListedRequest
	var err error
	switch subcommand {
	case "create":
		target, targetErr := parseRequestTarget(options.target)
		if targetErr != nil {
			return writeCommandError(stderr, targetErr)
		}
		request, err = CreateRequest(RequestCreation{
			Root: options.root, Change: options.change, Phase: options.phase, Kind: options.kind, Target: target,
			Note: options.note, Digest: options.digest, Requester: actor,
		})
	case "claim":
		request, err = ClaimRequest(action)
	case "answer":
		request, err = AnswerRequest(action)
	default:
		request, err = WithdrawRequest(action)
	}
	var refused *RequestRefusedError
	var unresolved *RequestTargetError
	var conflict *ReviewConflict
	switch {
	case errors.As(err, &refused), errors.As(err, &unresolved):
		_, _ = fmt.Fprintf(stderr, "stele: %s; nothing was written\n", err)
		return 1
	case errors.As(err, &conflict):
		_, _ = fmt.Fprintf(stderr, "stele: the review changed; its digest is now %s; nothing was written\n",
			conflict.CurrentDigest)
		return 1
	case err != nil:
		return writeCommandError(stderr, err)
	case options.json:
		writeMachineJSON(stdout, request)
	default:
		renderRequest(stdout, request)
	}
	return 0
}
