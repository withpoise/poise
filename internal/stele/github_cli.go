package stele

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// GitHubConfig is the github object of stele.config.json: which parts of a
// publish run. Check runs, comments, and labels are on by default; dispatch
// is off.
type GitHubConfig struct {
	CheckRuns bool
	Comments  bool
	Labels    bool
	Dispatch  bool
}

// parseGitHubConfig reads the github object strictly.
//
// @implements req.githubintegration.58786b5ac00b
func parseGitHubConfig(raw json.RawMessage) (GitHubConfig, error) {
	var stored struct {
		CheckRuns *bool `json:"checkRuns"`
		Comments  *bool `json:"comments"`
		Labels    *bool `json:"labels"`
		Dispatch  *bool `json:"dispatch"`
	}
	if len(raw) > 0 {
		if err := decodeStrict(raw, &stored); err != nil {
			return GitHubConfig{}, fmt.Errorf("invalid github in stele.config.json: %w", err)
		}
	}
	value := func(setting *bool, fallback bool) bool {
		if setting == nil {
			return fallback
		}
		return *setting
	}
	return GitHubConfig{
		CheckRuns: value(stored.CheckRuns, true), Comments: value(stored.Comments, true),
		Labels: value(stored.Labels, true), Dispatch: value(stored.Dispatch, false),
	}, nil
}

// githubEnvironment is what GitHub Actions tells a step.
type githubEnvironment struct {
	actions    bool
	token      string
	repository string
	eventPath  string
	apiURL     string
	baseRef    string
	sha        string
}

// readGitHubEnvironment reads the Actions variables; tests replace it.
var readGitHubEnvironment = originalGitHubEnvironment

// originalGitHubEnvironment reads the Actions variables of the process.
func originalGitHubEnvironment() githubEnvironment {
	return githubEnvironment{
		actions: os.Getenv("GITHUB_ACTIONS") == "true", token: os.Getenv("GITHUB_TOKEN"),
		repository: os.Getenv("GITHUB_REPOSITORY"), eventPath: os.Getenv("GITHUB_EVENT_PATH"),
		apiURL: os.Getenv("GITHUB_API_URL"), baseRef: os.Getenv("GITHUB_BASE_REF"), sha: os.Getenv("GITHUB_SHA"),
	}
}

// githubEventPayload is the part of the workflow's event payload publishing
// reads.
type githubEventPayload struct {
	Before      string `json:"before"`
	After       string `json:"after"`
	PullRequest *struct {
		Number int  `json:"number"`
		Draft  bool `json:"draft"`
		Head   struct {
			SHA  string `json:"sha"`
			Repo struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
	} `json:"pull_request"`
}

// GitHubPullRequestLink names one pull request. A change may later have
// several, such as a plan pull request in a specification store and one
// implementation pull request per repository; a link stays one record.
type GitHubPullRequestLink struct {
	Repository string `json:"repository"`
	Number     int    `json:"number"`
	Draft      bool   `json:"draft"`
}

// GitHubChangeState is what publishing derived for one change the pull
// request touches.
type GitHubChangeState struct {
	Change              string `json:"change"`
	Archived            bool   `json:"archived"`
	PlanApproved        bool   `json:"planApproved"`
	StartImplementation bool   `json:"startImplementation"`
	ChangesRequested    bool   `json:"changesRequested"`
}

// GitHubFailure is one GitHub request that failed.
type GitHubFailure struct {
	Operation string `json:"operation"`
	Message   string `json:"message"`
}

// GitHubPublication is what one publish did or, with --dry-run, would do.
type GitHubPublication struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Repository    string                 `json:"repository"`
	PullRequest   *GitHubPullRequestLink `json:"pullRequest,omitempty"`
	HeadSHA       string                 `json:"headSha"`
	Skipped       string                 `json:"skipped,omitempty"`
	Changes       []GitHubChangeState    `json:"changes"`
	CheckRuns     []GitHubCheckRun       `json:"checkRuns"`
	Comments      GitHubCommentMapping   `json:"comments"`
	Labels        GitHubLabels           `json:"labels"`
	Dispatched    []GitHubDispatch       `json:"dispatched"`
	Failures      []GitHubFailure        `json:"failures"`
}

// githubOptions are the options of `stele github publish`.
type githubOptions struct {
	root, from, base, outputFile string
	dryRun, json                 bool
}

// githubCommand runs `stele github publish`.
//
// @implements req.githubintegration.9a55fd4b3661
func githubCommand(arguments []string, stdout, stderr io.Writer) int {
	root, err := currentWorkingDirectory()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if len(arguments) == 0 || arguments[0] != "publish" {
		return writeCommandError(stderr, errors.New("stele github needs the subcommand publish"))
	}
	options := githubOptions{root: root}
	flags := flag.NewFlagSet("github publish", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.root, "root", root, "project root")
	flags.StringVar(&options.from, "from", "", "directory of report and summary files")
	flags.StringVar(&options.base, "base", "", "base reference of the pull request")
	flags.StringVar(&options.outputFile, "output-file", "", "write the publication document")
	flags.BoolVar(&options.dryRun, "dry-run", false, "plan the publications and send nothing")
	flags.BoolVar(&options.json, "json", false, "print the publication document")
	if err := flags.Parse(arguments[1:]); err != nil {
		return writeCommandError(stderr, err)
	}
	if flags.NArg() > 0 || options.from == "" {
		return writeCommandError(stderr, errors.New("stele github publish needs --from DIR and no other arguments"))
	}
	config, err := readConfig(options.root)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	github, _ := parseGitHubConfig(config.GitHub) // readConfig validated it.
	environment := readGitHubEnvironment()
	publication, err := publishToGitHub(options, github, environment)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	client := githubClient{token: environment.token}
	return finishGitHubPublication(options, publication, client, stdout, stderr)
}

// finishGitHubPublication writes the document and the failures, with the
// token redacted, and chooses the exit code.
func finishGitHubPublication(
	options githubOptions, publication GitHubPublication, client githubClient, stdout, stderr io.Writer,
) int {
	if publication.Skipped != "" {
		_, _ = fmt.Fprintf(stderr, "stele: GitHub publishing skipped: %s\n", publication.Skipped)
	}
	content, _ := MarshalDeterministic(publication) // The document is plain data.
	if options.outputFile != "" {
		path := resolveWithin(options.root, options.outputFile)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return writeCommandError(stderr, err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return writeCommandError(stderr, err)
		}
	}
	if options.json || options.dryRun {
		_, _ = stdout.Write(content)
	} else {
		_, _ = fmt.Fprintf(stdout,
			"Published %d check runs, %d mapped review comments, labels +%d -%d, %d dispatches.\n",
			len(publication.CheckRuns), len(publication.Comments.Items), len(publication.Labels.Add),
			len(publication.Labels.Remove), len(publication.Dispatched))
	}
	for _, failure := range publication.Failures {
		_, _ = fmt.Fprintln(stderr, client.redact("stele: GitHub "+failure.Operation+" failed: "+failure.Message))
	}
	if len(publication.Failures) > 0 {
		return 2
	}
	return 0
}

// skipReason says why publishing sends nothing, or returns "".
func skipReason(environment githubEnvironment, payload githubEventPayload) string {
	switch {
	case !environment.actions:
		return "not running in GitHub Actions"
	case environment.token == "":
		return "GITHUB_TOKEN is not set"
	case environment.repository == "" || environment.eventPath == "":
		return "GITHUB_REPOSITORY or GITHUB_EVENT_PATH is not set"
	case payload.PullRequest != nil && payload.PullRequest.Head.Repo.FullName != environment.repository:
		return "the pull request comes from another repository, whose job token cannot write"
	}
	return ""
}

// publishToGitHub plans every publication and, unless it is a dry run or
// publishing is skipped, sends it.
func publishToGitHub(options githubOptions, config GitHubConfig, environment githubEnvironment) (GitHubPublication,
	error,
) {
	publication := GitHubPublication{
		SchemaVersion: 1, Repository: environment.repository, Changes: []GitHubChangeState{},
		CheckRuns: []GitHubCheckRun{}, Comments: GitHubCommentMapping{Items: []GitHubMappedComment{}},
		Labels:     GitHubLabels{Derived: []string{}, Add: []string{}, Remove: []string{}},
		Dispatched: []GitHubDispatch{}, Failures: []GitHubFailure{},
	}
	var payload githubEventPayload
	if environment.eventPath != "" {
		content, err := os.ReadFile(environment.eventPath)
		if err == nil {
			err = json.Unmarshal(content, &payload)
		}
		if err != nil {
			return publication, fmt.Errorf("read the GitHub event payload: %w", err)
		}
	}
	publication.HeadSHA = githubHead(options.root, environment, payload)
	if pull := payload.PullRequest; pull != nil {
		publication.PullRequest = &GitHubPullRequestLink{
			Repository: environment.repository, Number: pull.Number, Draft: pull.Draft,
		}
	}
	base, err := githubAPIBase(environment.apiURL)
	if err != nil {
		return publication, err
	}
	if !options.dryRun {
		if publication.Skipped = skipReason(environment, payload); publication.Skipped != "" {
			return publication, nil
		}
	}
	if config.CheckRuns {
		if publication.CheckRuns, err = planCheckRuns(resolveWithin(options.root, options.from)); err != nil {
			return publication, err
		}
	}
	if config.Labels && publication.PullRequest != nil {
		reference := choose(options.base != "", options.base, "origin/"+environment.baseRef)
		publication.Changes, publication.Labels.Derived, err = deriveGitHubLabels(options.root, reference)
		if err != nil {
			return publication, err
		}
	}
	if config.Dispatch {
		publication.Dispatched = planDispatches(options.root, payload, publication)
	}
	if options.dryRun {
		return publication, nil
	}
	client := &githubClient{base: base, token: environment.token, repository: environment.repository}
	sendGitHubPublication(client, options.root, config, &publication)
	return publication, nil
}

// githubHead is the commit publishing reports on: the pull request's head,
// the pushed commit, GITHUB_SHA, or HEAD.
func githubHead(root string, environment githubEnvironment, payload githubEventPayload) string {
	switch {
	case payload.PullRequest != nil:
		return payload.PullRequest.Head.SHA
	case payload.After != "":
		return payload.After
	case environment.sha != "":
		return environment.sha
	}
	head, _ := reviewGitOutput(root, "rev-parse", "HEAD")
	return head
}

// sendGitHubPublication sends what was planned, recording each failure and
// continuing with the rest.
func sendGitHubPublication(client *githubClient, root string, config GitHubConfig, publication *GitHubPublication) {
	fail := func(err error) {
		var failure *githubAPIError
		if errors.As(err, &failure) {
			publication.Failures = append(publication.Failures, GitHubFailure{
				Operation: failure.operation, Message: failure.message,
			})
		}
	}
	// Every error below comes from the client, as a githubAPIError.
	for index := range publication.CheckRuns {
		if err := client.publishCheckRun(&publication.CheckRuns[index], publication.HeadSHA); err != nil {
			fail(err)
		}
	}
	if pull := publication.PullRequest; pull != nil {
		if config.Comments {
			mapping, err := client.mapReviewComments(pull.Number, publication.HeadSHA, root)
			publication.Comments = mapping
			fail(err)
		}
		if config.Labels {
			fail(client.reconcileLabels(pull.Number, &publication.Labels))
		}
	}
	for _, dispatch := range publication.Dispatched {
		fail(client.dispatch(dispatch))
	}
}
