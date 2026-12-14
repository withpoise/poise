package stele

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// OpenSpecVersion is the pinned OpenSpec release.
const OpenSpecVersion = "1.13.0"

const helpBody = ` — deterministic OpenSpec implementation verification

Usage:
  stele init [--change ID] [--tools TOOLS] [--refresh-schema] [--strict-versions] [--root PATH]
  stele ids [--change ID | --migrate] [--root PATH] [--check] [--json]
  stele annotate [--change ID | --specs | --all] [--targets-from DIR] [--root PATH] [--check] [--json]
  stele check [--change ID | --specs | --all] [--target NAME]... [--root PATH] [--report-file PATH]
              [--evidence-file PATH] [--json] [--strict-versions] [SUMMARY] [OUTPUT]
  stele verify [--stage proposal|implementation] [--change ID | --specs | --all] [--target NAME]...
               [--root PATH] [--report-file PATH] [--json] [--strict-versions] [SUMMARY] [OUTPUT]
  stele test [selections...] [--change ID | --specs | --all] [--target NAME]... [--root PATH]
             [--evidence-file PATH] [--json] [OUTPUT]
  stele validate [--change ID | --specs [--path PATH]... | --all] [--target NAME]... [--root PATH] [--report-file PATH]
                 [--evidence-file PATH] [--json] [--strict-versions] [SUMMARY] [OUTPUT]
  stele index [--change ID | --specs | --all] [--target NAME]... [--root PATH] [--output-file PATH] [--json]
  stele approve [--change ID | --specs] [--evidence ID]... [--scenario ID]... [--requirement ID]... [--level LEVEL]...
                [--capability NAME]... [--target NAME]...
                [--show [--group KEY] | --group KEY | --all [--yes | --expect-digest DIGEST] [--skip ID]... |
                 --confirmed-in-chat --expect-digest DIGEST [--skip ID]...] [--start | --no-start] [--by NAME]
                [--root PATH]
  stele approve --change ID --policy [--expect-digest DIGEST] [--start | --no-start] [--root PATH]
  stele approve --change ID --requirement ID... --together [--show | --expect-digest DIGEST |
                --confirmed-in-chat --expect-digest DIGEST] [--start | --no-start] [--by NAME] [--root PATH]
  stele approvals [--change ID | --specs] [--root PATH] [--json]
  stele decide --change ID --statement FILE [--root PATH] [--json]
  stele archive --change ID [--dry-run | --yes --expect-digest DIGEST |
                --confirmed-in-chat --expect-digest DIGEST] [--by NAME] [--root PATH] [--json]
  stele review [--change ID | --specs] [--phase plan|implementation] [--path PATH]
               [--requirement ID | --scenario ID] [--root PATH] [--output-file PATH] [--json]
  stele open [--change ID | --specs] [--phase plan|implementation] [--path PATH]
             [--requirement ID | --scenario ID] [--no-browser] [--idle-timeout DURATION] [--port N]
             [--renderer DIR] [--root PATH]
  stele open --workspace [--port N] [--origin URL] [--renderer DIR] [--no-browser] [--idle-timeout DURATION]
             [--root PATH]
  stele project [--outline | --capability ID...] [--root PATH] [--output-file PATH] [--json]
  stele plans [--root PATH] [--json]
  stele plans remove PATH [--root PATH]
  stele advise --change ID [--phase plan|implementation] [--print-input] [--root PATH] [--json]
  stele advise --record FILE [--change ID] [--phase plan|implementation] [--root PATH] [--json]
  stele classify --change ID [--print-input] [--root PATH] [--json]
  stele classify --change ID --override high|routine --reason TEXT [--by NAME] [--root PATH] [--json]
  stele events [--since ID] [--change ID] [--kind KIND]... [--wait [--timeout DURATION]] [--root PATH] [--json]
  stele annotations [--change ID] [--root PATH] [--json]
  stele annotations clear [--change ID | --id ID...] [--root PATH] [--json]
  stele github publish --from DIR [--base REF] [--dry-run] [--output-file PATH] [--root PATH] [--json]
  stele mcp --root PATH
  stele artifacts push [DIGEST...] [--dry-run] [--evidence-file PATH] [--root PATH] [--json]
  stele artifacts url DIGEST [--expires DURATION] [--evidence-file PATH] [--root PATH] [--json]
  stele plan migrate [--change ID | --specs] [--root PATH]
  stele language conformance [--fixtures DIR] [--cases DIR] [--timeout DURATION] [--json]
                             -- <command> [arguments...]
  stele sources resolve|refresh [--source NAME] [--root PATH] [--json]
  stele sources accept|record SOURCE LOCATOR [--root PATH] [--json]
  stele sources conformance [--fixtures DIR] [--cases DIR] [--timeout DURATION] [--json]
                            -- <command> [arguments...]
  stele lsp

OUTPUT is [--details] [--quiet] [--color auto|always|never] [--annotations auto|github|never]: --details
lists every finding, --quiet prints only the verdict line, --color auto colors terminals unless NO_COLOR
is set, and --annotations auto writes GitHub Actions annotations when GITHUB_ACTIONS is true. Progress and
annotations go to standard error; --json output on standard output is unchanged.
SUMMARY is [--summary-file PATH] [--step-summary auto|never] [--summary-base REF]: --summary-file writes a
Markdown pull request summary of the run, led by each change's behavior delta, --step-summary auto appends
it to GITHUB_STEP_SUMMARY when GITHUB_ACTIONS is true, and --summary-base leads it with the changes the
branch changes since its merge base with REF, showing the other changes as one line each.
stele check runs stele ids --check, stele annotate --check, and stele validate, and exits with the worst code.
Test selections are requirement, scenario, or evidence IDs, or spec.md files under openspec/.
--target NAME covers one target of stele.config.json and is repeatable; specifications without targets
describe the whole project and stay in scope.
annotate --specs --targets-from DIR copies each capability's targets from an archived change directory.
stele ui plans, discovers, approves, captures, and shows UI verification scopes through the external adapter
in ui.adapter.command; only discover and capture run it. UI selections are scope, member, or capture IDs.
stele ui capture --preview captures the current inventory of scopes that need not be approved, into
artifacts/ui/preview/results.json, without changing a verdict or an approval.
stele artifacts push uploads the artifacts local records and plans reference to artifactStorage, once, by
content; test and UI runs upload what they record unless artifactStorage.upload is manual. Credentials come
only from AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY, and AWS_SESSION_TOKEN. stele artifacts url prints a
presigned link, 15 minutes by default, that is never written anywhere.
stele language conformance runs a language adapter against the canonical protocol cases shipped in the
package's fixtures/language-adapter/v1 and any --cases of its own.
stele sources resolve records what each source reference in specifications and proposals resolved to in
openspec/sources.lock.json; refresh records drift there, accept takes the observed content after a person
checked it, and record stores content an agent read through its own tools. Verification reads only the lock
and Git; it never runs a source adapter.
stele open serves the full review from the embedded renderer on 127.0.0.1 only, prints its URL, and opens
it in the system browser unless --no-browser is given. It runs until Ctrl-C, or until no request arrives for
--idle-timeout (default 30m; 0 never stops). Decisions made there record via ui and Git's user.name and user.email.
stele open --workspace serves the whole project to the browser workspace instead of one review. --port N
listens on 127.0.0.1:N, and --renderer DIR serves the renderer from a local @stele/review-ui build.
--origin https://machine.tailnet.ts.net:PORT accepts exactly that origin through Tailscale Serve, for the
tailnet logins review.remote.people in stele.config.json maps to people; decisions record via ui and the person's
name and email, never the tailnet login.
stele plans lists the plans of every local branch, linked worktree, remote branch and open pull request
without checking anything out, fetching, or running anything; pull requests come from the user's own gh.
stele plans remove deletes a worktree Stele created for a plan, only when it has no uncommitted work.
stele approve --show prints the pending and stale plan entries with the review digest and writes nothing;
--all asks once after that summary in a terminal, --expect-digest approves exactly what a summary showed, and
--skip leaves entries out; --confirmed-in-chat needs the --expect-digest of the summary the human confirmed.
--capability and --target narrow a decision like --requirement and --level. --group KEY (capability,
requirement, scenario, level, or target) asks once per group in a terminal, and with --show prints one line
per group. Each approval is one decision in approval-log.json beside the plan; stele approvals lists them with
who decided (name and email) and how: ui, cli, or agent-confirmed. Earlier local-review, remote-review, and
mcp-ui records read as ui.
stele approve --requirement ID... --together approves each requirement together with its wording, every scenario,
and every planned evidence entry, as one joint decision bound to the requirement's statement digest; --show prints
the statements, their state, and the review digest, and --expect-digest approves exactly what was shown. It
cannot be narrowed by --level, --target, --evidence, --scenario, --capability, or --skip. Disapproving a
requirement, which needs a written reason, is done in the browser review. A joint approval becomes stale when
the requirement's wording, a scenario, or the evidence set changes; a log holding a joint decision uses approval
log version 5, which earlier Stele releases refuse.
stele decide records one plan decision with via ui for a person a service names, from a statement file: the
change, the review digest the person saw, their name and optionally email, a request reference, the entries to
approve, reject, or skip, and the date. A repeated request reference records nothing. An ed25519 proof by a key
pinned in decisionKeys in stele.config.json is optional, refused when wrong, and required with
"approval": {"agents": false}. It needs no terminal and no network.
stele classify runs the classifier in approvalPolicy.classifier of stele.config.json with the plan's review on
standard input, as stele advise does, and stores the rating it prints in openspec/changes/ID/classification.json,
bound to the plan content it saw; only stele classify runs it. The approval policy decides from that rating and
its rules who may approve a plan: stele approve --policy records one decision with via policy, reviewer
"Stele policy", when it allows it, and verification reports PLAN_POLICY_NOT_MET for an agent or policy approval
the plan has outgrown. stele classify --override records a person's rating, at an interactive terminal only.
The implementation review and the archive stay a person's.
stele ui approve --show prints the pending UI mappings with the UI review digest; --all and --expect-digest
work as for stele approve, and every UI decision is recorded in the same log. With
"approval": {"agents": false} in stele.config.json, only a human in an interactive terminal or the browser
review approves.
stele archive --dry-run prints whether core lets a change be archived, with every blocker and the review
digest, and writes nothing. Without --dry-run it archives only at that digest: the bundled OpenSpec archive,
then the stele annotate --specs repair, and an archived-by.json record; it never commits or deletes history.
stele advise runs the command in advisory.command of stele.config.json with the change's review and diffs on
standard input and stores the model-authored advisory it prints in openspec/changes/ID/advisory/PHASE.json;
--print-input prints that input instead, and --record stores an advisory produced elsewhere for the current
review digest. An advisory is guidance for a reviewer and never changes a verdict.
stele events lists the agent events of the project in order: plan approvals and rejections, review decisions, UI
approvals, and archives, stored in openspec/changes/ID/events/. --since lists only events after an event ID, and
--wait waits for the next one, at most --timeout (default 10m, at most 1h). Events never change a verdict.
stele approve --start records in the plan.approved event that an agent may start implementing after the approval;
agents.onPlanApproved "start" in stele.config.json makes that the default. stele annotations lists the notes a
reviewer left for an agent in the browser workspace, held outside the project in the user's state directory, and
clears them; a note is context for an agent, never a decision, and changes no stage.
stele github publish runs in GitHub Actions with the job token in GITHUB_TOKEN: it posts one check run per report
and summary pair in DIR, maps the pull request's review comments on specification lines to Verification-IDs,
keeps the managed stele: labels in step with the approvals and events of the changes it touches, and, with
github.dispatch, sends each pushed event as a repository_dispatch. Without a token, outside Actions, or for a
forked pull request it sends nothing and exits 0; --dry-run plans everything offline. GitHub approvals,
labels, and comments never become Stele decisions.
stele lsp runs the language server for editors over standard input and output.
--report and --evidence are deprecated aliases of --report-file and --evidence-file until 0.2.0.

Exit codes:
  0  selected checks passed
  1  deterministic policy or test failure
  2  invalid invocation or tool failure
`

type options struct {
	paths    []string
	root     string
	changeID string
	// mapFlow is the recorded flow `ui map replay --flow` names, and mapChange
	// the change `ui map normalize --change` names.
	mapFlow       string
	mapChange     string
	stage         string
	reportPath    string
	evidencePath  string
	json          bool
	specs         bool
	check         bool
	tools         string
	refreshSchema bool
	// approve options
	evidenceIDs     []string
	scenarioIDs     []string
	all             bool
	yes             bool
	confirmedInChat bool
	approver        string
	show            bool
	skipIDs         []string
	requirementIDs  []string
	levels          []string
	// capabilities and approveTargets are the --capability and --target
	// selections of stele approve, and group its --group key.
	capabilities   []string
	approveTargets []string
	group          string
	// approvalPolicy is the approval object of stele.config.json.
	approvalPolicy approvalPolicy
	// start and noStart are the start-implementation intent of an approval,
	// and policy selects an approval by the approval policy.
	start, noStart, policy bool
	// together decides the --requirement statements of stele approve as
	// joint decisions, each with all of its evidence.
	together bool
	// backend is the specification backend selected by the adapter setting.
	backend        specificationBackend
	strictVersions bool
	// selections are the positional test selections; allScopes selects every
	// scope.
	selections []string
	allScopes  bool
	// projectTargets is the target registry of stele.config.json, and
	// selectedTargets the --target selection, sorted.
	projectTargets  *projectTargets
	selectedTargets []string
	// uiConfig is the ui object of stele.config.json, nil without one.
	uiConfig *UiConfig
	// artifactStorage is the artifactStorage object, nil without one, and
	// dryRun and expires the options of stele artifacts.
	artifactStorage *ArtifactStorageConfig
	// sourceRegistry is the sources object and requireSources policy.
	sourceRegistry *sourceRegistry
	dryRun         bool
	expires        string
	// withoutScope marks a command that selects no single scope: one that
	// reads no specifications, or the migration, which covers every scope.
	withoutScope bool
	// migrate selects the format version 2 migration of stele ids.
	migrate bool
	// targetsFrom is the archived change directory of annotate --targets-from.
	targetsFrom      string
	outputPath       string
	reviewPhase      string
	reviewPath       string
	requirementID    string
	reviewScenarioID string
	// noBrowser, idleTimeout, workspace, port, and rendererDir are the stele
	// open options.
	noBrowser   bool
	idleTimeout time.Duration
	workspace   bool
	port        int
	rendererDir string
	origin      string
	// media is the media source of stele open, local or storage, and
	// mediaSetting the option or setting that chose it.
	media        string
	mediaSetting string
	// remotePeople maps each allowed tailnet login to its person, from
	// review.remote.people of stele.config.json.
	remotePeople map[string]reviewPerson
	// deprecated lists the deprecated flags that were used.
	deprecated []deprecatedFlag
	// every is set while one scope of an --all run executes.
	every *everyScopeRun
	// unannotated is the unannotatedSpecs policy from stele.config.json.
	unannotated string
	// details, quiet, and color control the human report and progress.
	details bool
	quiet   bool
	color   string
	// annotationMode is --annotations, and annotations collects the GitHub
	// Actions annotations of the run when they are on.
	annotationMode string
	annotations    *annotationSink
	// summaryPath is --summary-file, stepSummaryMode --step-summary, and
	// summary collects the pull request summary of the run when it is on.
	summaryPath     string
	stepSummaryMode string
	summary         *summarySink
	// summaryBase is --summary-base, the Git revision a pull request
	// summary compares the branch with; empty compares nothing.
	summaryBase string
	// phase is the review phase of ui show, and expectDigest the review
	// digest a ui action must still match.
	phase        string
	expectDigest string
	// preview is ui capture --preview.
	preview bool
	// force runs every selected test, even one whose result is current, and
	// jobsValue is --jobs as given; jobs is the worker count it, or
	// execution.jobs of stele.config.json, sets.
	force     bool
	jobsValue string
	jobs      int
}

type validationResult struct {
	SchemaVersion int            `json:"schemaVersion"`
	Verdict       string         `json:"verdict"`
	OpenSpec      string         `json:"openspec"`
	Execution     string         `json:"execution"`
	Verification  string         `json:"verification"`
	Verdicts      ReportVerdicts `json:"verdicts"`
}

var (
	currentWorkingDirectory = os.Getwd
	absolutePath            = filepath.Abs
	verifyProject           = verifyScope
	validateProjectOpenSpec = validateScopeSpecs
	checkScopeSpecs         = requireScopeSpecs
	runProjectScenarios     = func(request testRequest) (testRun, error) {
		if request.cancel != nil {
			return runScopeTests(request)
		}
		// Forward terminal interrupts to the batches' process groups.
		cancel, stop := openSignalContext()
		defer stop()
		request.cancel = cancel
		return runScopeTests(request)
	}
)

// validateScopeSpecs runs the backend's strict validation for a scope.
func validateScopeSpecs(root string, scope verificationScope) (bool, error) {
	return scope.spec().Validate(root, scope)
}

// reportVersionDrift prints backend version drift. Without strict versions the
// findings are warnings; with them they are errors and the result is false.
func reportVersionDrift(parsed options, lookPath bool, stderr io.Writer) bool {
	findings := resolveScope(parsed).spec().VersionDrift(parsed.root, lookPath)
	for _, finding := range findings {
		_, _ = fmt.Fprintf(stderr, "stele: %s: %s\n", choose(parsed.strictVersions, "error", "warning"), finding)
	}
	return !parsed.strictVersions || len(findings) == 0
}

// withVersionCheck turns a passing exit code into a policy failure when strict
// versions are requested and the backend drifted.
func withVersionCheck(code int, parsed options, stderr io.Writer) int {
	if !reportVersionDrift(parsed, false, stderr) && code == 0 {
		return 1
	}
	return code
}

// standaloneCommands parse their own options.
var standaloneCommands = map[string]func(arguments []string, stdout, stderr io.Writer) int{
	"lsp": languageServerCommand, "project": projectCommand, "language": languageCommand, "advise": adviseCommand,
	"sources": sourcesCommand, "events": eventsCommand, "annotations": annotationsCommand,
	"github": githubCommand, "decide": decideCommand, "classify": classifyCommand, "plans": plansCommand,
}

// @implements req.verify.999a5d082295
func Run(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) == 0 {
		writeHelp(stdout)
		return 0
	}

	command, rest := arguments[0], arguments[1:]
	if standalone := standaloneCommands[command]; standalone != nil {
		return standalone(rest, stdout, stderr)
	}
	switch command {
	case "help", "--help", "-h":
		writeHelp(stdout)
		return 0
	case "version", "--version", "-v":
		_, _ = fmt.Fprintln(stdout, Version)
		return 0
	case "ui", "artifacts":
		var err error
		if command, rest, err = subcommandOf(command, rest); err != nil {
			return writeCommandError(stderr, err)
		}
	case "mcp":
		return mcpCommand(rest, standardInput, stdout, stderr)
	case "plan":
		if len(rest) == 0 || rest[0] != "migrate" {
			return writeCommandError(stderr, errUnknownPlanCommand)
		}
		command, rest = "plan migrate", rest[1:]
	case "init", "ids", "annotate", "verify", "test", "validate", "check", "approve", "approvals", "index",
		"review", "open", "archive":
	default:
		_, _ = fmt.Fprintf(stderr, "stele: unknown command: %s\n", command)
		return 2
	}

	parsed, err := parseOptions(command, rest)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	for _, used := range parsed.deprecated {
		_, _ = fmt.Fprintf(stderr, "stele: warning: --%s is deprecated and will be removed in %s; use --%s\n",
			used.name, v1RemovalRelease, used.replacement)
	}
	if command == "init" {
		return initCommand(parsed, stdout, stderr)
	}

	parsed.withoutScope = parsed.withoutScope || strings.HasPrefix(command, "artifacts ")
	parsed, err = withConfig(parsed)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	parsed.annotations = newAnnotationSink(parsed.annotationMode, parsed.root)
	parsed.summary = newSummarySink(command, parsed)
	code := routeCommand(command, parsed, stdout, stderr)
	parsed.annotations.flush(stderr)
	if err := parsed.summary.flush(stderr); err != nil {
		return writeCommandError(stderr, err)
	}
	return code
}

// writeHelp prints the help text, headed by the package version that the
// build sets in Version; --version, reports, and the human report use it too.
//
// @implements req.terminalreport.e78c864148cd
func writeHelp(stdout io.Writer) {
	_, _ = fmt.Fprintf(stdout, "stele %s%s", Version, helpBody)
}

func writeCommandError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "stele: %s\n", err)
	return 2
}

func routeCommand(command string, parsed options, stdout, stderr io.Writer) int {
	if parsed.allScopes && command != "index" && command != "annotate" && command != "check" {
		return runEveryScope(command, parsed, stdout, stderr)
	}
	if strings.HasPrefix(command, "ui ") {
		return uiCommand(command, parsed, stdout, stderr)
	}
	if strings.HasPrefix(command, "artifacts ") {
		return artifactsCommand(command, parsed, stdout, stderr)
	}
	switch command {
	case "index":
		return indexCommand(parsed, stdout, stderr)
	case "review":
		return reviewCommand(parsed, stdout, stderr)
	case "open":
		return openCommand(parsed, stdout, stderr)
	case "annotate":
		return annotateCommand(parsed, stdout, stderr)
	case "check":
		return checkCommand(parsed, stdout, stderr)
	case "verify":
		return verifyCommand(parsed, stdout, stderr)
	case "ids":
		return identitiesCommand(parsed, stdout, stderr)
	case "approve":
		return approveCommand(parsed, stdout, stderr)
	case "approvals":
		return approvalsCommand(parsed, stdout, stderr)
	case "archive":
		return archiveCommand(parsed, stdout, stderr)
	case "plan migrate":
		return migrateCommand(parsed, stdout, stderr)
	case "test":
		return testCommand(parsed, stdout, stderr)
	default:
		return validateCommand(parsed, stdout, stderr)
	}
}

const initWorkflow = `
Next steps:
  Use the stele-propose, stele-apply, and stele-archive skills to plan,
  implement, and archive changes.

Using OpenSpec skills directly? The stele schema adds the planning step to
new changes. Run these Stele commands around the OpenSpec steps:
  after writing specs: stele ids, then stele verify --stage proposal
  after applying:      stele validate --change <change>
  after archiving:     stele annotate --specs --targets-from <archive-dir>,
                       then stele validate --specs
Enable OpenSpec's verify-change skill with: npx openspec config profile
`

func initCommand(parsed options, stdout, stderr io.Writer) int {
	backend, err := configuredBackend(parsed.root)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	parsed.backend = backend
	notes, err := backend.Install(parsed.root, openSpecSetup{tools: parsed.tools, refreshSchema: parsed.refreshSchema})
	if err != nil {
		return writeCommandError(stderr, err)
	}
	created, warnings, err := initializeBackend(parsed.root, parsed.changeID, backend)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	for _, warning := range warnings {
		_, _ = fmt.Fprintf(stderr, "stele: warning: %s\n", warning)
	}
	if len(created) == 0 {
		_, _ = fmt.Fprintln(stdout, "Stele is already initialized.")
	} else {
		_, _ = fmt.Fprintf(stdout, "Initialized Stele: %s\n", strings.Join(created, ", "))
	}
	for _, note := range notes {
		_, _ = fmt.Fprintln(stdout, note)
	}
	_, _ = fmt.Fprint(stdout, initWorkflow)
	return resultExitCode(reportVersionDrift(parsed, true, stderr))
}

func identitiesCommand(parsed options, stdout, stderr io.Writer) int {
	if parsed.migrate {
		return identityMigrationCommand(parsed, stdout, stderr)
	}
	result, err := assignScopeIdentities(parsed.root, resolveScope(parsed), parsed.check)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if parsed.json {
		writeMachineJSON(stdout, result)
	} else {
		renderIdentities(stdout, result)
	}
	return resultExitCode(result.Verdict == "pass")
}

func renderIdentities(stdout io.Writer, result IdentityResult) {
	renderIdentityInsertions(stdout, result)
	renderAnnotationFiles(stdout, result.Annotations)
}

func renderIdentityInsertions(stdout io.Writer, result IdentityResult) {
	if len(result.Insertions) == 0 {
		_, _ = fmt.Fprintln(stdout, "✓ every requirement and scenario has a Verification-ID")
		return
	}
	if result.Mode == "check" {
		_, _ = fmt.Fprintf(stdout, "✗ %d headings lack a Verification-ID\n", len(result.Insertions))
	} else {
		_, _ = fmt.Fprintf(stdout, "✓ inserted %d Verification-IDs\n", len(result.Insertions))
	}
	for _, insertion := range result.Insertions {
		_, _ = fmt.Fprintf(
			stdout,
			"  %s:%d %s %s %q\n",
			insertion.Path,
			insertion.Line,
			insertion.ID,
			insertion.Kind,
			insertion.Title,
		)
	}
}

func parseOptions(command string, arguments []string) (options, error) {
	root, err := currentWorkingDirectory()
	if err != nil {
		return options{}, err
	}

	parsed := options{root: root, stage: "implementation"}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&parsed.root, "root", parsed.root, "project root")
	flags.StringVar(&parsed.changeID, "change", "", "OpenSpec change")
	flags.StringVar(&parsed.stage, "stage", parsed.stage, "verification stage")
	flags.BoolVar(&parsed.json, "json", false, "JSON output")
	registerCommandFlags(flags, command, &parsed)
	if command == "validate" {
		flags.Func("path", "capability folder or specification file (repeatable)", func(value string) error {
			parsed.paths = append(parsed.paths, value)
			return nil
		})
	}
	registerOutputFlags(flags, command, &parsed)
	if err := parseArguments(flags, command, arguments, &parsed); err != nil {
		return options{}, err
	}
	if err := checkOpenOptions(flags, &parsed); err != nil {
		return options{}, err
	}
	if err := checkAppMapOptions(command, flags, &parsed); err != nil {
		return options{}, err
	}

	absolute, err := absolutePath(parsed.root)
	if err != nil {
		return options{}, err
	}
	parsed.root = absolute
	if err := selectMigrationScope(&parsed); err != nil {
		return options{}, err
	}
	if len(parsed.paths) > 0 && (!parsed.specs || parsed.changeID != "" || parsed.allScopes) {
		return options{}, errors.New("--path requires --specs and cannot be combined with --change or --all")
	}
	if parsed.specs && parsed.changeID != "" {
		return options{}, errConflictingScope
	}
	if parsed.allScopes && (parsed.specs || parsed.changeID != "" || len(parsed.selections) > 0) {
		return options{}, errConflictingAll
	}
	if parsed.stage != "proposal" && parsed.stage != "implementation" {
		return options{}, fmt.Errorf("unknown stage: %s", parsed.stage)
	}
	return parsed, checkValueOptions(&parsed)
}

// checkValueOptions refuses option values outside their accepted sets, and
// reads the --jobs worker count.
func checkValueOptions(parsed *options) error {
	if parsed.color != "" && !colorModes[parsed.color] {
		return fmt.Errorf("unknown --color value %q; accepted values: auto, always, never", parsed.color)
	}
	if parsed.phase != "" && parsed.phase != "plan" && parsed.phase != "implementation" {
		return fmt.Errorf("unknown --phase value %q; accepted values: plan, implementation", parsed.phase)
	}
	if parsed.annotationMode != "" && !annotationModes[parsed.annotationMode] {
		return fmt.Errorf("unknown --annotations value %q; accepted values: auto, github, never",
			parsed.annotationMode)
	}
	if parsed.stepSummaryMode != "" && !stepSummaryModes[parsed.stepSummaryMode] {
		return fmt.Errorf("unknown --step-summary value %q; accepted values: auto, never",
			parsed.stepSummaryMode)
	}
	if parsed.jobsValue != "" {
		jobs, err := parseJobs(parsed.jobsValue)
		if err != nil {
			return fmt.Errorf("invalid --jobs value: %w", err)
		}
		parsed.jobs = jobs
	}
	return nil
}

var errMigrateChange = errors.New("--migrate cannot be combined with --change: a migration covers " +
	"the current specifications and every active change together, so their format versions stay the same")

// selectMigrationScope makes `stele ids --migrate` cover every scope, and
// refuses it for one change.
func selectMigrationScope(parsed *options) error {
	if !parsed.migrate {
		return nil
	}
	if parsed.changeID != "" {
		return errMigrateChange
	}
	parsed.withoutScope = true
	return nil
}

var errConflictingAll = errors.New("--all cannot be combined with --change, --specs, or test selections")

// parseArguments parses flags anywhere on the command line. Only `stele test`
// accepts positional arguments, its selections.
func parseArguments(flags *flag.FlagSet, command string, arguments []string, parsed *options) error {
	for {
		if err := flags.Parse(arguments); err != nil {
			return err
		}
		if flags.NArg() == 0 {
			return nil
		}
		if command != "test" && !strings.HasPrefix(command, "ui ") && !strings.HasPrefix(command, "artifacts ") ||
			command == "ui ids" {
			return fmt.Errorf("unknown option: %s", flags.Arg(0))
		}
		parsed.selections = append(parsed.selections, flags.Arg(0))
		arguments = flags.Args()[1:]
	}
}

// deprecatedFlag names a deprecated flag and the flag that replaces it.
type deprecatedFlag struct {
	name        string
	replacement string
}

// deprecatedPathFlag sets the path of its replacement flag and records its use.
type deprecatedPathFlag struct {
	target *string
	flag   deprecatedFlag
	used   *[]deprecatedFlag
}

func (value deprecatedPathFlag) String() string {
	if value.target == nil {
		return ""
	}
	return *value.target
}

func (value deprecatedPathFlag) Set(path string) error {
	*value.target = path
	*value.used = append(*value.used, value.flag)
	return nil
}

// registerOutputFlags adds the output file flags: --evidence-file for test and
// validate, --report-file for verify and validate, and --output-file for
// index. --evidence and --report remain deprecated aliases until 0.2.0.
//
// @implements req.verify.3624e3449f6a
func registerOutputFlags(flags *flag.FlagSet, command string, parsed *options) {
	register := func(name, deprecated string, target *string) {
		flags.StringVar(target, name, "", name+" path")
		flags.Var(deprecatedPathFlag{
			target: target,
			flag:   deprecatedFlag{name: deprecated, replacement: name},
			used:   &parsed.deprecated,
		}, deprecated, "deprecated alias of --"+name)
	}
	switch command {
	case "verify":
		register("report-file", "report", &parsed.reportPath)
	case "test":
		register("evidence-file", "evidence", &parsed.evidencePath)
	case "validate", "check":
		register("report-file", "report", &parsed.reportPath)
		register("evidence-file", "evidence", &parsed.evidencePath)
	case "index", "review":
		flags.StringVar(&parsed.outputPath, "output-file", "", command+" path")
	}
}

// registerSummaryFlags adds the pull request summary options of check,
// validate, and verify.
func registerSummaryFlags(flags *flag.FlagSet, parsed *options) {
	flags.StringVar(&parsed.summaryPath, "summary-file", "", "pull request summary path")
	flags.StringVar(&parsed.stepSummaryMode, "step-summary", "auto", "GitHub Actions step summary: auto or never")
	flags.StringVar(&parsed.summaryBase, "summary-base", "", "Git revision the pull request summary compares with")
}

// registerCommandFlags adds the options that only some commands accept.
func registerCommandFlags(flags *flag.FlagSet, command string, parsed *options) {
	switch command {
	case "init":
		flags.StringVar(&parsed.tools, "tools", defaultOpenSpecTools, "OpenSpec tools to initialize")
		flags.BoolVar(&parsed.refreshSchema, "refresh-schema", false, "re-fork the stele workflow schema")
		flags.BoolVar(&parsed.strictVersions, "strict-versions", false, "fail on backend version drift")
		return
	case "ids":
		flags.BoolVar(&parsed.check, "check", false, "report missing identities without writing")
		flags.BoolVar(&parsed.migrate, "migrate", false,
			"convert the current specifications and every active change to format version 2")
		return
	case "annotate":
		flags.BoolVar(&parsed.check, "check", false, "report missing annotations without writing")
		flags.StringVar(&parsed.targetsFrom, "targets-from", "", "archived change directory to copy targets from")
		flags.BoolVar(&parsed.allScopes, "all", false, "annotate the current specifications and every active change")
	case "approve":
		registerApproveFlags(flags, parsed)
		flags.BoolVar(&parsed.together, "together", false,
			"approve each --requirement together with all of its planned evidence")
	case "approvals":
	case "archive":
		flags.BoolVar(&parsed.dryRun, "dry-run", false, "print the eligibility without archiving")
		flags.BoolVar(&parsed.yes, "yes", false, "archive without a prompt")
		flags.BoolVar(&parsed.confirmedInChat, "confirmed-in-chat", false, "record a confirmation given in chat")
		flags.StringVar(&parsed.approver, "by", "", "archiver name")
		flags.StringVar(&parsed.expectDigest, "expect-digest", "", "the review digest that was shown")
		return
	case "plan migrate":
	case "artifacts push", "artifacts url":
		registerArtifactFlags(flags, parsed)
		return
	case "ui ids", "ui approve", "ui discover", "ui capture", "ui show", "ui map", "ui catalog", "ui map check",
		"ui map replay", "ui map routes", "ui map normalize", "ui map approve":
		if registerUIFlags(flags, command, parsed) {
			return
		}
	case "index":
		flags.Var(listFlag{&parsed.selectedTargets}, "target", "targets to cover")
		flags.BoolVar(&parsed.allScopes, "all", false, "check the current specifications and every active change")
	case "review", "open":
		registerReviewFlags(flags, command, parsed)
	case "verify", "validate", "check":
		flags.BoolVar(&parsed.strictVersions, "strict-versions", false, "fail on backend version drift")
		registerSummaryFlags(flags, parsed)
		fallthrough
	case "test":
		registerRunFlags(flags, command, parsed)
		fallthrough
	default:
		flags.BoolVar(&parsed.allScopes, "all", false, "check the current specifications and every active change")
	}
	flags.BoolVar(&parsed.specs, "specs", false, "use the current specifications")
}

// registerRunFlags adds the options of the commands that run or report tests:
// --target and the output options, and for test, validate, and check also
// --force and --jobs.
func registerRunFlags(flags *flag.FlagSet, command string, parsed *options) {
	if command != "verify" {
		flags.BoolVar(&parsed.force, "force", false, "run every selected test, even one whose result is current")
		flags.StringVar(&parsed.jobsValue, "jobs", "", "how many batches may run at once")
	}
	flags.Var(listFlag{&parsed.selectedTargets}, "target", "targets to cover")
	flags.BoolVar(&parsed.details, "details", false, "list every finding without truncation")
	flags.BoolVar(&parsed.quiet, "quiet", false, "print only the verdict line and no progress")
	flags.StringVar(&parsed.color, "color", "auto", "color: auto, always, or never")
	flags.StringVar(&parsed.annotationMode, "annotations", "auto",
		"GitHub Actions annotations: auto, github, or never")
}

// registerReviewFlags adds the review selection options of stele review and
// stele open, and the host options of stele open.
func registerReviewFlags(flags *flag.FlagSet, command string, parsed *options) {
	flags.StringVar(&parsed.reviewPhase, "phase", reviewPhaseImplementation, "review phase")
	flags.StringVar(&parsed.reviewPath, "path", "", "specification path")
	flags.StringVar(&parsed.requirementID, "requirement", "", "requirement ID")
	flags.StringVar(&parsed.reviewScenarioID, "scenario", "", "scenario ID")
	if command == "open" {
		flags.BoolVar(&parsed.noBrowser, "no-browser", false, "print the URL without opening a browser")
		flags.DurationVar(&parsed.idleTimeout, "idle-timeout", defaultReviewHostIdleTimeout,
			"stop after this long without a request; 0 never stops")
		flags.BoolVar(&parsed.workspace, "workspace", false, "serve the whole project to the browser workspace")
		flags.IntVar(&parsed.port, "port", 0, "loopback port to listen on")
		flags.StringVar(&parsed.rendererDir, "renderer", "", "serve the renderer from this local build directory")
		flags.StringVar(&parsed.origin, "origin", "", "accept exactly this https origin through Tailscale Serve")
		flags.StringVar(&parsed.media, "media", "", "serve media from local files first (local) or from "+
			"artifact storage first (storage)")
	}
}

// registerApproveFlags adds the options of stele approve.
func registerApproveFlags(flags *flag.FlagSet, parsed *options) {
	flags.Var(listFlag{&parsed.evidenceIDs}, "evidence", "evidence IDs to approve")
	flags.Var(listFlag{&parsed.scenarioIDs}, "scenario", "scenario IDs to approve")
	flags.BoolVar(&parsed.all, "all", false, "select every pending entry")
	flags.BoolVar(&parsed.yes, "yes", false, "approve without prompts")
	flags.BoolVar(&parsed.confirmedInChat, "confirmed-in-chat", false, "record a confirmation given in chat")
	flags.StringVar(&parsed.approver, "by", "", "approver name")
	flags.BoolVar(&parsed.show, "show", false, "print the pending entries and the review digest")
	flags.StringVar(&parsed.expectDigest, "expect-digest", "", "the review digest that was shown")
	flags.Var(listFlag{&parsed.skipIDs}, "skip", "evidence IDs to leave out")
	flags.Var(listFlag{&parsed.requirementIDs}, "requirement", "requirement IDs to decide")
	flags.Var(listFlag{&parsed.levels}, "level", "levels to decide")
	flags.Var(listFlag{&parsed.capabilities}, "capability", "capabilities to decide, with the ones below them")
	flags.Var(listFlag{&parsed.approveTargets}, "target", "targets to decide")
	flags.StringVar(&parsed.group, "group", "", "decide by capability, requirement, scenario, level, or target")
	flags.BoolVar(&parsed.start, "start", false, "ask an agent to start implementing after the approval")
	flags.BoolVar(&parsed.noStart, "no-start", false, "do not ask an agent to start implementing")
	flags.BoolVar(&parsed.policy, "policy", false, "approve the plan by the approval policy, when it allows it")
}

// registerUIFlags adds the options of the ui subcommands, and reports
// whether the subcommand has no --specs option.
func registerUIFlags(flags *flag.FlagSet, command string, parsed *options) bool {
	switch command {
	case "ui ids":
		flags.BoolVar(&parsed.check, "check", false, "report scopes without an identity without writing")
		return true
	case "ui map":
		flags.StringVar(&parsed.outputPath, "output-file", "", "app map path")
		return true
	case "ui catalog":
		return true
	case "ui map check", "ui map routes", "ui map normalize":
		flags.Var(listFlag{&parsed.selectedTargets}, "target", "targets to cover")
		return true
	case "ui map replay":
		flags.StringVar(&parsed.mapFlow, "flow", "", "the recorded flow to replay")
		flags.Var(listFlag{&parsed.selectedTargets}, "target", "targets to cover")
		return true
	case "ui map approve":
		registerApproveFlags(flags, parsed)
		return true
	case "ui approve":
		flags.BoolVar(&parsed.all, "all", false, "select every pending UI mapping")
		flags.BoolVar(&parsed.yes, "yes", false, "approve without prompts")
		flags.BoolVar(&parsed.confirmedInChat, "confirmed-in-chat", false, "record a confirmation given in chat")
		flags.StringVar(&parsed.approver, "by", "", "approver name")
		flags.StringVar(&parsed.expectDigest, "expect-digest", "", "the plan review digest that was shown")
		flags.BoolVar(&parsed.show, "show", false, "print the pending UI mappings and the review digest")
	case "ui show":
		flags.StringVar(&parsed.phase, "phase", "implementation", "review phase: plan or implementation")
		flags.StringVar(&parsed.color, "color", "auto", "color: auto, always, or never")
	default:
		flags.StringVar(&parsed.expectDigest, "expect-digest", "", "the review digest that was shown")
		parsed.phase = "implementation"
		if command == "ui capture" {
			flags.BoolVar(&parsed.preview, "preview", false, "capture current inventories without counting them")
		}
	}
	return false
}

// listFlag collects repeated or comma-separated values.
type listFlag struct {
	values *[]string
}

func (list listFlag) String() string {
	if list.values == nil {
		return ""
	}
	return strings.Join(*list.values, ",")
}

func (list listFlag) Set(value string) error {
	for part := range strings.SplitSeq(value, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			*list.values = append(*list.values, trimmed)
		}
	}
	return nil
}

// withConfig applies stele.config.json: the default change, the backend, and
// the target registry that every --target selection is checked against. It
// rejects an invalid ui object or runners array before any command runs.
//
// @implements req.verificationtargets.366797f24e77
// @implements req.testrunners.2aaaee13ec07 Stop every command on an invalid runners array
func withConfig(parsed options) (options, error) {
	config, err := readConfig(parsed.root)
	if err != nil {
		return options{}, err
	}
	if parsed.changeID == "" {
		parsed.changeID = config.Change
	}
	parsed.unannotated = config.UnannotatedSpecs
	parsed.approvalPolicy, _ = parseApprovalPolicy(config.Approval)
	parsed.backend, err = resolveBackend(config.Adapter)
	if err != nil {
		return options{}, err
	}
	if parsed.projectTargets, err = parseProjectTargets(config.Targets); err != nil {
		return options{}, err
	}
	parsed.selectedTargets, err = validateTargetSelection(parsed.projectTargets, parsed.selectedTargets)
	if err != nil {
		return options{}, err
	}
	if parsed.uiConfig, err = parseUIConfig(config.UI, parsed.projectTargets); err != nil {
		return options{}, err
	}
	if _, err = parseTestRunners(config.Runners); err != nil {
		return options{}, err
	}
	if _, err = parseLanguagesConfig(config.Languages); err != nil {
		return options{}, err
	}
	if _, err = parseInputsConfig(config.Inputs); err != nil {
		return options{}, err
	}
	jobs, err := parseExecutionConfig(config.Execution)
	if err != nil {
		return options{}, err
	}
	parsed.jobs = cmp.Or(parsed.jobs, jobs, defaultJobs)
	if parsed.artifactStorage, err = parseArtifactStorage(config.ArtifactStorage); err != nil {
		return options{}, err
	}
	// readConfig has validated the registry.
	parsed.sourceRegistry, _ = parseSourceRegistry(config.Sources, config.RequireSources)
	var media string
	if parsed.remotePeople, media, err = parseReviewConfig(config.Review); err != nil {
		return options{}, err
	}
	if parsed.media == "" && media != "" {
		parsed.media, parsed.mediaSetting = media, "review.media"
	}
	if parsed.specs || parsed.allScopes || parsed.withoutScope {
		return parsed, nil
	}
	if parsed.changeID == "" {
		return options{}, errors.New("no OpenSpec change selected; pass --change or run stele init")
	}
	return parsed, nil
}

// verifyCommand exits according to the linkage verdict, so proposal gates and
// verify-only CI steps keep their meaning; the report also names execution
// and the overall verdict.
func verifyCommand(parsed options, stdout, stderr io.Writer) int {
	progress := parsed.progress(stderr)
	progress.stage("Verification")
	scope := resolveScope(parsed)
	report, err := verifyProject(verifyRequest{
		root:       parsed.root,
		scope:      scope,
		mode:       parsed.stage,
		reportPath: parsed.every.reportPath(parsed.reportPath),
	})
	progress.done()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	parsed.every.collect(report)
	passed := report.Verdicts.Linkage == "pass"
	input := humanReportInput{command: "verify", scope: scope, report: &report, passed: passed}
	if report.Mode == "implementation" {
		input.testsRelevant = true
		input.executions = storedExecutions(parsed.root, report)
		input.freshness = report.freshness
		if report.Verdicts.Overall != "pass" {
			input.notes = append(input.notes, "overall "+report.Verdicts.Overall+
				" (test execution "+strings.ReplaceAll(report.Verdicts.Execution, "-", " ")+
				choose(report.Verdicts.UI != "", ", ui "+strings.ReplaceAll(report.Verdicts.UI, "-", " "), "")+")")
		}
	}
	if parsed.json {
		writeMachineJSON(stdout, report)
	} else {
		parsed.writeReport(stdout, input)
	}
	parsed.annotate(input)
	parsed.summarize(input)
	return parsed.every.versionCheck(resultExitCode(passed), parsed, stderr)
}

// storedExecutions returns the stored test executions of a report's scenarios.
func storedExecutions(root string, report Report) []TestExecution {
	var evidence Evidence
	if !readJSON(filepath.Join(root, defaultEvidencePath), &evidence) {
		return nil
	}
	scenarios := make(map[string]bool)
	for _, requirement := range report.Requirements {
		for _, scenario := range requirement.Scenarios {
			scenarios[scenario.ID] = true
		}
	}
	executions := make([]TestExecution, 0)
	for _, execution := range evidence.Executions {
		if execution.InputDigest == "" {
			execution.InputDigest = evidence.InputDigest
		}
		for _, id := range execution.ScenarioIDs {
			if scenarios[id] {
				executions = append(executions, execution)
				break
			}
		}
	}
	return executions
}

// testCommand runs the scope's tests, or with selections or --target only the
// selected ones,
// merging their outcomes into the stored evidence. A targeted run exits
// according to the tests it ran.
//
// @implements req.execution.8bd0be77daf5
func testCommand(parsed options, stdout, stderr io.Writer) int {
	// Without --evidence-file the run merges into the stored evidence, so a
	// later verify sees it and the outcomes of other scopes stay.
	merge := parsed.every.mergesEvidence()
	if parsed.evidencePath == "" {
		parsed.evidencePath, merge = defaultEvidencePath, true
	}
	progress := parsed.progress(stderr)
	started := now()
	scope := resolveScope(parsed)
	run, err := runProjectScenarios(testRequest{
		root:         parsed.root,
		scope:        scope,
		evidencePath: parsed.evidencePath,
		selections:   parsed.selections,
		merge:        merge,
		observer:     progress,
		warnings:     stderr,
		keep:         !parsed.force && len(parsed.selections) == 0,
		jobs:         parsed.jobs,
	})
	duration := now().Sub(started)
	progress.done()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	passed := run.evidence.Outcome == "passed"
	executions := run.evidence.Executions
	if run.targeted {
		passed = selectedPassed(run.selected)
		executions = append(append([]TestExecution{}, run.selected...), staleExecutions(run)...)
	}
	input := humanReportInput{
		command: "test", scope: scope, specs: run.parsed.Requirements,
		executions: executions, freshness: run.freshness, testsRelevant: true,
		duration: &duration, passed: passed, incomplete: run.incomplete,
	}
	if run.targeted {
		input.notes = []string{fmt.Sprintf("scope evidence: %d/%d scenarios passed",
			countPassed(run.evidence), len(run.evidence.Scenarios))}
	}
	input.kept = run.kept
	if parsed.json {
		writeMachineJSON(stdout, run.evidence)
	} else {
		parsed.writeReport(stdout, input)
	}
	parsed.annotate(input)
	return run.storage.exitCode(resultExitCode(passed))
}

// staleExecutions returns the stored executions of a targeted run's scope
// whose inputs changed.
func staleExecutions(run testRun) []TestExecution {
	stale := make([]TestExecution, 0)
	for _, execution := range run.evidence.Executions {
		if run.freshness.stale(execution) {
			stale = append(stale, execution)
		}
	}
	return stale
}

func selectedPassed(executions []TestExecution) bool {
	for _, execution := range executions {
		if execution.Outcome != "passed" {
			return false
		}
	}
	return len(executions) > 0
}

// validateCommand runs the fast stages first, OpenSpec strict validation and
// a check of the plan and linkage, then the tests, then the verification that
// uses their evidence.
//
// @implements req.validate.56cc774dc871
// @implements req.validate.221d878d8cf6
func validateCommand(parsed options, stdout, stderr io.Writer) int {
	setDefaultOutputPaths(&parsed)
	scope, pathErr := resolveSpecPaths(parsed.root, resolveScope(parsed), parsed.paths)
	if pathErr != nil {
		return writeCommandError(stderr, pathErr)
	}
	if err := checkScopeSpecs(parsed.root, scope); err != nil {
		return writeCommandError(stderr, err)
	}
	progress := parsed.progress(stderr)
	progress.stage("OpenSpec strict validation")
	openSpecPassed, openSpecErr := validateProjectOpenSpec(parsed.root, scope)
	if openSpecErr != nil {
		_, _ = fmt.Fprintf(stderr, "stele: %s\n", openSpecErr)
	}
	progress.stageDone(choose(openSpecPassed, markPass, markFail),
		"OpenSpec strict validation: "+choose(openSpecPassed, "passed", "failed"))
	if _, silent := progress.(silentProgress); !silent {
		precheck(parsed, scope, progress)
	}
	started := now()
	run, err := runProjectScenarios(testRequest{
		root:         parsed.root,
		scope:        scope,
		evidencePath: parsed.evidencePath,
		merge:        parsed.every.mergesEvidence(),
		observer:     progress,
		warnings:     stderr,
		keep:         !parsed.force,
		jobs:         parsed.jobs,
	})
	duration := now().Sub(started)
	if err != nil {
		progress.done()
		return writeCommandError(stderr, err)
	}
	evidence := run.evidence
	report, err := verifyProject(verifyRequest{
		root:       parsed.root,
		scope:      scope,
		mode:       "implementation",
		reportPath: parsed.every.reportPath(parsed.reportPath),
		evidence:   &evidence,
	})
	progress.done()
	if err != nil {
		return writeCommandError(stderr, err)
	}
	parsed.every.collect(report)
	passed := evidence.Outcome == "passed" && openSpecPassed && report.Verdicts.Linkage == "pass" &&
		(report.UI == nil || report.Verdicts.UI == "passed")
	input := humanReportInput{
		command: "validate", scope: scope, report: &report,
		executions: evidence.Executions, freshness: run.freshness, testsRelevant: true,
		openSpec: &openSpecPassed, duration: &duration, passed: passed, incomplete: run.incomplete,
		kept: run.kept,
	}
	if parsed.json {
		writeMachineJSON(stdout, newValidationResult(evidence, report, openSpecPassed, passed))
	} else {
		parsed.writeReport(stdout, input)
	}
	parsed.annotate(input)
	parsed.summarize(input)
	return parsed.every.versionCheck(run.storage.exitCode(resultExitCode(passed)), parsed, stderr)
}

// precheck verifies the plan and linkage before the tests run, so their
// problems show in the progress output a minute earlier. Nothing is written.
func precheck(parsed options, scope verificationScope, progress progressReporter) {
	progress.stage("Plan and linkage")
	report, err := verifyProject(verifyRequest{
		root: parsed.root, scope: scope, mode: "implementation",
		evidence: &Evidence{},
	})
	if err != nil {
		progress.stageDone(markWarn, "plan and linkage: checked after the tests")
		return
	}
	parts := make([]string, 0, 3)
	failed := false
	for _, stage := range []string{stageSpecifications, stagePlan, stageLinkage} {
		errors, _ := stageCounts(stage, report.Diagnostics)
		failed = failed || len(errors) > 0
		parts = append(parts, strings.ToLower(stage)+": "+choose(len(errors) == 0, "passed",
			strings.Join(errors, ", ")))
	}
	progress.stageDone(choose(failed, markFail, markPass), strings.Join(parts, "; "))
}

func setDefaultOutputPaths(parsed *options) {
	if parsed.evidencePath == "" {
		parsed.evidencePath = defaultEvidencePath
	}
	if parsed.reportPath == "" {
		parsed.reportPath = "artifacts/verification-report.json"
	}
}

func newValidationResult(
	evidence Evidence,
	report Report,
	openSpecPassed bool,
	passed bool,
) validationResult {
	return validationResult{
		SchemaVersion: 1,
		Verdict:       choose(passed, "pass", "fail"),
		OpenSpec:      choose(openSpecPassed, "pass", "fail"),
		Execution:     evidence.Outcome,
		Verification:  report.Verdict,
		Verdicts:      report.Verdicts,
	}
}

func resultExitCode(passed bool) int {
	if passed {
		return 0
	}
	return 1
}

func writeMachineJSON(writer io.Writer, value any) {
	content, err := MarshalDeterministic(value)
	if err == nil {
		_, _ = writer.Write(content)
	}
}

func choose(condition bool, yes, no string) string {
	if condition {
		return yes
	}
	return no
}

func countPassed(evidence Evidence) int {
	count := 0
	for _, scenario := range evidence.Scenarios {
		if scenario.Outcome == "passed" {
			count++
		}
	}
	return count
}

// everyScopeRun carries the state of an --all run into each scope's command:
// reports are collected into one file, evidence after the first scope merges
// into the same file, and version drift is checked once.
type everyScopeRun struct {
	first bool
	// position and scopes place the scope among all scopes of the run, from 1.
	position int
	scopes   int
	reports  *[]Report
	verdicts *[]humanReport
}

func (run *everyScopeRun) reportPath(path string) string {
	if run != nil {
		return ""
	}
	return path
}

func (run *everyScopeRun) collect(report Report) {
	if run != nil {
		*run.reports = append(*run.reports, report)
	}
}

func (run *everyScopeRun) mergesEvidence() bool {
	return run != nil && !run.first
}

func (run *everyScopeRun) versionCheck(code int, parsed options, stderr io.Writer) int {
	if run != nil {
		return code
	}
	return withVersionCheck(code, parsed, stderr)
}

// scopeResult is one scope's entry in the JSON output of an --all run.
type scopeResult struct {
	Scope    string          `json:"scope"`
	Kind     string          `json:"kind"`
	ExitCode int             `json:"exitCode"`
	Result   json.RawMessage `json:"result"`
}

// everyScope lists the current specifications, when there are any, and then
// every active change in directory order.
// Every scope shares base's backend and project settings.
func everyScope(root string, base verificationScope) []verificationScope {
	scopes := make([]verificationScope, 0)
	specs := base
	specs.currentSpecs, specs.changeID = true, ""
	if len(specs.spec().SpecFiles(root, specs)) > 0 {
		scopes = append(scopes, specs)
	}
	for _, change := range specs.spec().Changes(root) {
		scope := base
		scope.currentSpecs, scope.changeID = false, change
		scopes = append(scopes, scope)
	}
	return scopes
}

// scopeName returns a scope's name, kind, and human label.
// @implements req.terminalreport.a056460c36c7
// @implements req.prsummary.b6ff4e6f0c49
func scopeName(scope verificationScope) (string, string, string) {
	if scope.currentSpecs {
		label := "current specifications"
		if len(scope.paths) > 0 {
			label += " · paths " + strings.Join(scope.paths, ", ")
		}
		return "specs", "specs", label
	}
	return scope.changeID, "change", "change " + scope.changeID
}

// runOneScope runs a command for one scope of an --all run. It returns the
// scope's JSON entry and its human output under a heading, and records a
// verdict for a scope that could not be checked.
func runOneScope(
	command string,
	parsed options,
	scope verificationScope,
	run *everyScopeRun,
	stdout, stderr io.Writer,
) (scopeResult, []byte) {
	name, kind, label := scopeName(scope)
	scoped := parsed
	scoped.allScopes, scoped.specs, scoped.changeID = false, scope.currentSpecs, scope.changeID
	// Each scope renders into a buffer, so color follows the real output.
	scoped.color = choose(colorEnabled(parsed.color, stdout), "always", "never")
	scoped.every = run
	var output bytes.Buffer
	recorded, summarized := len(*run.verdicts), parsed.summary.recorded()
	code := routeCommand(command, scoped, &output, stderr)
	if len(*run.verdicts) == recorded {
		*run.verdicts = append(*run.verdicts, humanReport{verdict: "FAILED  " + label + " — could not be checked"})
	}
	if parsed.summary.recorded() == summarized {
		parsed.summary.addUnchecked(scope)
	}
	result := scopeResult{Scope: name, Kind: kind, ExitCode: code, Result: rawJSON(output.Bytes())}
	return result, []byte(fmt.Sprintf("== %s ==\n%s\n", label, output.String()))
}

// runEveryScope runs a command once per scope, reports each scope separately,
// and exits with the worst code: 2 when a scope could not be checked, else 1
// when a scope failed, else 0.
//
// @implements req.linkindex.0c06109d8d29
func runEveryScope(command string, parsed options, stdout, stderr io.Writer) int {
	scopes := everyScope(parsed.root, parsed.baseScope())
	if len(scopes) == 0 {
		return writeCommandError(stderr, errors.New("no current specifications and no active changes to check"))
	}
	if command == "validate" {
		setDefaultOutputPaths(&parsed)
	}
	reports := make([]Report, 0, len(scopes))
	verdicts := make([]humanReport, 0, len(scopes))
	results := make([]scopeResult, 0, len(scopes))
	failed := make([]string, 0)
	worst := 0
	for index, scope := range scopes {
		run := &everyScopeRun{
			first: index == 0, position: index + 1, scopes: len(scopes), reports: &reports, verdicts: &verdicts,
		}
		result, output := runOneScope(command, parsed, scope, run, stdout, stderr)
		worst = max(worst, result.ExitCode)
		if result.ExitCode != 0 {
			_, _, label := scopeName(scope)
			failed = append(failed, label)
		}
		results = append(results, result)
		if !parsed.json && !parsed.quiet {
			_, _ = stdout.Write(output)
		}
	}
	if parsed.reportPath != "" && command != "test" {
		if err := writeJSON(resolveWithin(parsed.root, parsed.reportPath), reports); err != nil {
			return writeCommandError(stderr, err)
		}
	}
	if parsed.json {
		writeMachineJSON(stdout, results)
	} else {
		renderScopeSummary(stdout, verdicts, failed, len(scopes), parsed)
	}
	if command == "test" {
		return worst
	}
	return withVersionCheck(worst, parsed, stderr)
}
