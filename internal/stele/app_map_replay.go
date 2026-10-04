package stele

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const appMapReplayVersion = 1

// The outcomes of a replay.
const (
	replayMatched     = "matched"
	replayDrift       = "drift"
	replayUnavailable = "unavailable"
	replayStale       = "stale"
)

var (
	errNoReplayCommand = errors.New("no ui.replay.command is configured in stele.config.json")
	errNoReplayFlow    = errors.New("the current record has no flow with that id and a replay file")
)

// AppMapReplayRecord is the stored result of the latest replay of a recorded
// flow that a runner answered: its outcome, the repository revision, the steps
// the runner observed, and the captures it took.
type AppMapReplayRecord struct {
	SchemaVersion int          `json:"schemaVersion"`
	Flow          string       `json:"flow"`
	Outcome       string       `json:"outcome"`
	Revision      string       `json:"revision,omitempty"`
	Step          int          `json:"step,omitempty"`
	Reason        string       `json:"reason,omitempty"`
	Observed      []RecordStep `json:"observed"`
	Captures      []UiMediaRef `json:"captures"`
}

// uiReplayStep is one step a runner observed: the screen, optionally its
// state, and optionally a capture image.
type uiReplayStep struct {
	Screen string      `json:"screen"`
	State  string      `json:"state,omitempty"`
	Image  *UiMediaRef `json:"image,omitempty"`
}

// uiReplayResult is what a flow runner writes: the steps it observed.
type uiReplayResult struct {
	SchemaVersion int            `json:"schemaVersion"`
	Steps         []uiReplayStep `json:"steps"`
}

// replayPath is where the result of a flow's latest replay is stored.
func replayPath(flow string) string {
	return uiMapReplayDir + "/" + flow + ".json"
}

// readStoredReplays reads the stored replay result of every flow.
func readStoredReplays(repo repoFiles, root string) map[string]AppMapReplay {
	replays := make(map[string]AppMapReplay)
	files, _ := repo.children(filepath.Join(root, filepath.FromSlash(uiMapReplayDir)))
	for _, name := range files {
		var record AppMapReplayRecord
		if strings.HasSuffix(name, ".json") && readJSONFrom(repo,
			filepath.Join(root, filepath.FromSlash(uiMapReplayDir), name), &record) &&
			record.SchemaVersion == appMapReplayVersion && record.Flow == strings.TrimSuffix(name, ".json") {
			replays[record.Flow] = AppMapReplay{
				Outcome: record.Outcome, Revision: record.Revision, Step: record.Step, Reason: record.Reason,
			}
		}
	}
	return replays
}

// replayOutcome compares the steps a runner observed with the recorded steps:
// matched when they are equal in order, else drift naming the first step that
// differs.
func replayOutcome(recorded, observed []RecordStep) (string, int) {
	for index := 0; index < max(len(recorded), len(observed)); index++ {
		if index >= len(recorded) || index >= len(observed) || recorded[index] != observed[index] {
			return replayDrift, index + 1
		}
	}
	return replayMatched, 0
}

// replayFlowOutcome is one flow's replay: its outcome, the first differing
// step, the reason it could not run, and whether a result was stored.
type replayFlowOutcome struct {
	Flow    string `json:"flow"`
	Outcome string `json:"outcome"`
	Step    int    `json:"step,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// uiMapReplayRequest is one `stele ui map replay` run.
type uiMapReplayRequest struct {
	root   string
	config *UiConfig
	flow   string
	output io.Writer
}

// replayableFlows lists the flows of the current record that have a replay
// file, in record order, or only the one named.
func replayableFlows(record *appMapRecord, only string) []recordFlow {
	flows := make([]recordFlow, 0)
	for _, flow := range record.flows {
		if flow.Replay != nil && (only == "" || flow.ID == only) {
			flows = append(flows, flow)
		}
	}
	return flows
}

// runUIMapReplay replays the recorded flows that have a replay file through
// the configured runner, once per flow, and stores each answered result with
// the repository revision. A flow whose file changed since it was recorded is
// refused as stale, a runner that is unavailable keeps the earlier result, and
// the record is never changed.
//
// @implements req.appmap.c74728cca228
func runUIMapReplay(request uiMapReplayRequest) ([]replayFlowOutcome, error) {
	command := request.config.replayCommand()
	if len(command) == 0 {
		return nil, errNoReplayCommand
	}
	load := loadAppMapRecord(diskFiles{}, request.root, appMapRecordFile)
	record := load.usable()
	if record == nil {
		return nil, fmt.Errorf("the current record cannot be replayed: it is %s", load.state)
	}
	flows := replayableFlows(record, request.flow)
	if request.flow != "" && len(flows) == 0 {
		return nil, errNoReplayFlow
	}
	revision, _ := gitState(request.root)
	outcomes := make([]replayFlowOutcome, 0, len(flows))
	for _, flow := range flows {
		outcomes = append(outcomes, replayFlow(request, command, revision, flow))
	}
	return outcomes, nil
}

// replayFlow replays one flow.
func replayFlow(request uiMapReplayRequest, command []string, revision string, flow recordFlow) replayFlowOutcome {
	outcome := replayFlowOutcome{Flow: flow.ID}
	if problem := replayFileProblem(request.root, flow); problem != "" {
		outcome.Outcome, outcome.Reason = replayStale, "APP_MAP_FLOW_FILE_STALE: "+problem
		return outcome
	}
	adapterRequest := UiAdapterRequestV1{
		SchemaVersion: uiRequestVersion, Operation: "replay", Revision: revision, Scopes: []UiRequestScope{},
		Flow: &UiRequestFlow{
			ID: flow.ID, Title: flow.Title, File: flow.Replay.File, Digest: flow.Replay.Digest, Steps: flow.Steps,
		},
	}
	path, err := writeAdapterRequest(request.root, &adapterRequest)
	if err != nil {
		outcome.Outcome, outcome.Reason = replayUnavailable, err.Error()
		return outcome
	}
	run := runReplayProcess(request.root, command, path, request.output)
	result, problem := readReplayResult(request.root, request.config, adapterRequest.Result)
	if run.unavailable || problem != "" {
		outcome.Outcome = replayUnavailable
		outcome.Reason = choose(run.unavailable, run.reason, problem)
		return outcome
	}
	observed := make([]RecordStep, 0, len(result.Steps))
	captures := make([]UiMediaRef, 0)
	for _, step := range result.Steps {
		observed = append(observed, RecordStep{Screen: step.Screen, State: step.State})
		if step.Image != nil {
			captures = append(captures, *step.Image)
		}
	}
	outcome.Outcome, outcome.Step = replayOutcome(flow.Steps, observed)
	stored := AppMapReplayRecord{
		SchemaVersion: appMapReplayVersion, Flow: flow.ID, Outcome: outcome.Outcome, Revision: choose(revision ==
			"uncommitted", "", revision), Step: outcome.Step, Observed: observed, Captures: captures,
	}
	if err := writeJSON(filepath.Join(request.root, filepath.FromSlash(replayPath(flow.ID))), stored); err != nil {
		outcome.Outcome, outcome.Reason = replayUnavailable, err.Error()
	}
	return outcome
}

// runReplayProcess runs the configured flow runner for a replay request.
func runReplayProcess(root string, command []string, path string, output io.Writer) adapterRun {
	code, err := startUIAdapter(uiProcess{root: root, command: command, request: path, output: output})
	switch {
	case err != nil:
		return adapterRun{true, fmt.Sprintf("the flow runner %s could not be started: %s", command[0], err)}
	case code == uiUnavailableExit:
		return adapterRun{true, "the flow runner reported itself unavailable (exit code 3)"}
	}
	return adapterRun{}
}

// replayFileProblem says why a flow's replay file is not the recorded one, or
// returns "".
func replayFileProblem(root string, flow recordFlow) string {
	content, problem, err := readContained(root, flow.Replay.File, 8<<20)
	switch {
	case problem != "":
		return fmt.Sprintf("flow %s replay file %s is unsafe: %s", flow.ID, flow.Replay.File, problem)
	case errors.Is(err, os.ErrNotExist):
		return fmt.Sprintf("flow %s replay file %s is missing", flow.ID, flow.Replay.File)
	case err != nil:
		return fmt.Sprintf("flow %s replay file %s cannot be read", flow.ID, flow.Replay.File)
	case contentDigest(content) != flow.Replay.Digest:
		return fmt.Sprintf("flow %s replay file %s has changed since it was recorded", flow.ID, flow.Replay.File)
	}
	return ""
}

// readReplayResult reads and validates what a runner wrote: at least one step,
// each with a screen id, and capture images under artifacts/ui/ that exist
// with their digests.
func readReplayResult(root string, config *UiConfig, result string) (uiReplayResult, string) {
	var replay uiReplayResult
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(result)))
	if err != nil {
		return replay, "the flow runner wrote no result"
	}
	if err := decodeStrict(content, &replay); err != nil {
		return replay, "the result is invalid: " + jsonProblem(err)
	}
	if replay.SchemaVersion != appMapReplayVersion || len(replay.Steps) == 0 {
		return replay, "the result is invalid: it needs schemaVersion 1 and at least one step"
	}
	for number, step := range replay.Steps {
		if !uiKeyPattern.MatchString(step.Screen) || step.State != "" && !uiKeyPattern.MatchString(step.State) {
			return replay, fmt.Sprintf("the result is invalid: step %d names no valid screen or state", number+1)
		}
		if step.Image == nil {
			continue
		}
		if problem := replayImageProblem(root, config, *step.Image); problem != "" {
			return replay, fmt.Sprintf("the result is invalid: step %d capture: %s", number+1, problem)
		}
	}
	return replay, ""
}

// replayImageProblem checks a capture image of a replay: under artifacts/ui/,
// allowed metadata, and the file's digest and size.
func replayImageProblem(root string, config *UiConfig, image UiMediaRef) string {
	if !strings.HasPrefix(image.Ref, "artifacts/ui/") {
		return "the image is not under artifacts/ui/"
	}
	if problem := mediaMetadataProblem("actual", image, config.limits()); problem != "" {
		return problem
	}
	if _, message := mediaContentFinding(root, "actual", image); message != "" {
		return message
	}
	return ""
}

// uiMapReplayCommand runs `stele ui map replay`: exit 0 when every selected
// flow matched, 1 when one drifted, was stale, or could not run, and 2 for
// invalid options or a missing ui.replay.command.
//
// @implements req.appmap.c74728cca228
func uiMapReplayCommand(parsed options, stdout, stderr io.Writer) int {
	outcomes, err := runUIMapReplay(uiMapReplayRequest{
		root: parsed.root, config: parsed.uiConfig, flow: parsed.mapFlow, output: stderr,
	})
	if err != nil {
		return writeCommandError(stderr, err)
	}
	passed := !slices.ContainsFunc(outcomes, func(outcome replayFlowOutcome) bool {
		return outcome.Outcome != replayMatched
	})
	if parsed.json {
		writeMachineJSON(stdout, map[string]any{"schemaVersion": 1, "flows": outcomes})
		return resultExitCode(passed)
	}
	_, _ = fmt.Fprintf(stdout, "stele %s · ui map replay\n", Version)
	if len(outcomes) == 0 {
		_, _ = fmt.Fprintln(stdout, "No recorded flow has a replay file.")
	}
	for _, outcome := range outcomes {
		text := outcome.Outcome
		if outcome.Step > 0 {
			text += fmt.Sprintf(" at step %d", outcome.Step)
		}
		if outcome.Reason != "" {
			text += " — " + outcome.Reason
		}
		_, _ = fmt.Fprintf(stdout, "  %s %s  %s\n", choose(outcome.Outcome == replayMatched, markPass, markFail),
			pad(outcome.Flow, 24), text)
	}
	return resultExitCode(passed)
}
