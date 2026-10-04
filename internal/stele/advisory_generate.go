package stele

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	advisoryDefaultTimeout = 300
	advisoryMaxTimeout     = 3600
	advisoryDiffFileLimit  = 64 * 1024
	advisoryDiffTotalLimit = 1 << 20
	advisoryOutputLimit    = 1 << 20
	advisoryStderrTail     = 4096
)

var (
	errAdvisoryUnavailable = errors.New(
		"no advisory command is configured: set advisory.command in stele.config.json")
	errAdvisoryBusy  = errors.New("another advisory command is running in this project")
	errAdvisoryPhase = errors.New("the advisory phase must be plan or implementation")
)

// Seams of advisory generation that tests replace.
var (
	runAdvisoryCommand = execAdvisoryCommand
	advisoryDiff       = changedFileDiff
	advisoryNow        = time.Now
)

// advisoryConfig is the advisory object of stele.config.json.
type advisoryConfig struct {
	Command        []string `json:"command"`
	TimeoutSeconds *int     `json:"timeoutSeconds"`
}

// timeout is the configured limit of one advisory command.
func (config advisoryConfig) timeout() time.Duration {
	seconds := advisoryDefaultTimeout
	if config.TimeoutSeconds != nil {
		seconds = *config.TimeoutSeconds
	}
	return time.Duration(seconds) * time.Second
}

// parseAdvisoryConfig strictly decodes the advisory object: a command
// argument vector and an optional timeout in seconds.
//
// @implements req.advisoryreview.bbbd3f84f4c3 Configure the advisory command
func parseAdvisoryConfig(raw json.RawMessage) (advisoryConfig, error) {
	if len(raw) == 0 {
		return advisoryConfig{}, nil
	}
	config, err := parseCommandConfig(raw)
	if err != nil {
		return advisoryConfig{}, fmt.Errorf("invalid advisory in stele.config.json: %w", err)
	}
	return config, nil
}

// parseCommandConfig strictly decodes a configured command: an argument
// vector and an optional timeout in seconds. The advisory and the approval
// classifier share it.
func parseCommandConfig(raw json.RawMessage) (advisoryConfig, error) {
	var config advisoryConfig
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return advisoryConfig{}, err
	}
	if len(config.Command) == 0 || slicesContainsEmpty(config.Command) {
		return advisoryConfig{}, errors.New("command must be a non-empty list of non-empty arguments")
	}
	if config.TimeoutSeconds != nil && (*config.TimeoutSeconds < 1 || *config.TimeoutSeconds > advisoryMaxTimeout) {
		return advisoryConfig{}, fmt.Errorf("timeoutSeconds must be between 1 and %d", advisoryMaxTimeout)
	}
	return config, nil
}

func slicesContainsEmpty(values []string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}

// projectAdvisoryConfig reads the advisory command of a project.
func projectAdvisoryConfig(root string) (advisoryConfig, error) {
	config, err := readConfig(root)
	if err != nil {
		return advisoryConfig{}, err
	}
	advisory, _ := parseAdvisoryConfig(config.Advisory) // readConfig validated it.
	return advisory, nil
}

// AdvisoryInput is what an advisory command reads on standard input.
type AdvisoryInput struct {
	SchemaVersion int              `json:"schemaVersion"`
	Change        string           `json:"change"`
	Phase         string           `json:"phase"`
	Snapshot      ReviewSnapshotV1 `json:"snapshot"`
	Diffs         []AdvisoryDiff   `json:"diffs"`
}

// AdvisoryDiff is the unified diff of one changed file, bounded.
type AdvisoryDiff struct {
	Path      string `json:"path"`
	Status    string `json:"status"`
	Diff      string `json:"diff"`
	Truncated bool   `json:"truncated"`
}

// checkAdvisoryTarget accepts an active change and a review phase.
func checkAdvisoryTarget(root, change, phase string) error {
	if phase != reviewPhasePlan && phase != reviewPhaseImplementation {
		return errAdvisoryPhase
	}
	_, err := activeChangeDirectory(root, change)
	return err
}

// wholeChangeReview composes the whole-change snapshot of a phase.
func wholeChangeReview(root, change, phase string) (ReviewSnapshotV1, error) {
	if err := checkAdvisoryTarget(root, change, phase); err != nil {
		return ReviewSnapshotV1{}, err
	}
	return ComposeReviewSnapshot(root, ReviewRequest{Phase: phase, Scope: ReviewScope{Kind: "change", ID: change}})
}

// ComposeAdvisoryInput composes the input of an advisory command: the
// whole-change snapshot of the phase without its advisory and, for the
// implementation phase, each changed file's diff, at most 64 KiB per file
// and 1 MiB in total.
//
// @implements req.advisoryreview.bbbd3f84f4c3 Compose the bounded input
func ComposeAdvisoryInput(root, change, phase string) (AdvisoryInput, error) {
	snapshot, err := wholeChangeReview(root, change, phase)
	if err != nil {
		return AdvisoryInput{}, err
	}
	snapshot.Advisory = nil
	input := AdvisoryInput{
		SchemaVersion: advisorySchemaVersion, Change: change, Phase: phase, Snapshot: snapshot, Diffs: []AdvisoryDiff{},
	}
	if snapshot.Implementation == nil || len(snapshot.Implementation.ChangedFiles) == 0 {
		return input, nil
	}
	changes := reviewChangeSet(root, snapshot.Scope)
	remaining := advisoryDiffTotalLimit
	for _, file := range snapshot.Implementation.ChangedFiles {
		diff := AdvisoryDiff{Path: file.Path, Status: file.Status, Truncated: true}
		if text, problem := advisoryDiff(root, changes, file.Path); problem == nil {
			diff.Diff, diff.Truncated = boundAdvisoryText(text, min(advisoryDiffFileLimit, remaining))
		}
		remaining -= len(diff.Diff)
		input.Diffs = append(input.Diffs, diff)
	}
	return input, nil
}

// boundAdvisoryText cuts text to at most limit bytes on a character
// boundary and reports whether it cut.
func boundAdvisoryText(text string, limit int) (string, bool) {
	if len(text) <= limit {
		return text, false
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut], true
}

// AdvisoryFailedError reports an advisory command that failed, timed out,
// or printed too much, with the end of its standard error.
type AdvisoryFailedError struct {
	Reason string
	Stderr string
}

func (err *AdvisoryFailedError) Error() string {
	if err.Stderr == "" {
		return "the advisory command failed: " + err.Reason
	}
	return "the advisory command failed: " + err.Reason + "\n" + err.Stderr
}

// boundedBuffer keeps at most limit bytes and records whether more came.
// It has no ReadFrom, so every byte passes through Write.
type boundedBuffer struct {
	content  []byte
	limit    int
	exceeded bool
}

func (buffer *boundedBuffer) Write(content []byte) (int, error) {
	written, room := len(content), buffer.limit-len(buffer.content)
	if written > room {
		buffer.exceeded = true
		content = content[:max(room, 0)]
	}
	buffer.content = append(buffer.content, content...)
	return written, nil
}

// tailBuffer keeps the last limit bytes written.
type tailBuffer struct {
	content []byte
	limit   int
}

func (buffer *tailBuffer) Write(content []byte) (int, error) {
	buffer.content = append(buffer.content, content...)
	if extra := len(buffer.content) - buffer.limit; extra > 0 {
		buffer.content = buffer.content[extra:]
	}
	return len(content), nil
}

// execAdvisoryCommand runs the command from the project root in its own
// process group with the input on standard input, and returns its standard
// output. Cancelling ctx or passing the timeout kills the whole group.
//
// @implements req.advisoryreview.bbbd3f84f4c3 Run the advisory command
func execAdvisoryCommand(ctx context.Context, root string, command []string, input []byte,
	timeout time.Duration,
) ([]byte, error) {
	run, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	process := exec.CommandContext(run, command[0], command[1:]...)
	process.Dir = root
	process.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	process.Cancel = func() error { return signalProcessGroup(process.Process.Pid, syscall.SIGKILL) }
	process.WaitDelay = time.Second
	stdout := &boundedBuffer{limit: advisoryOutputLimit}
	stderr := &tailBuffer{limit: advisoryStderrTail}
	process.Stdin, process.Stdout, process.Stderr = bytes.NewReader(input), stdout, stderr
	err := process.Run()
	tail := strings.TrimSpace(string(stderr.content))
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case run.Err() != nil:
		return nil, &AdvisoryFailedError{Reason: "it did not finish within " + timeout.String(), Stderr: tail}
	case errors.As(err, &exit):
		return nil, &AdvisoryFailedError{Reason: fmt.Sprintf("it exited with status %d", exit.ExitCode()), Stderr: tail}
	case err != nil:
		return nil, &AdvisoryFailedError{Reason: "it could not start: " + err.Error(), Stderr: tail}
	case stdout.exceeded:
		return nil, &AdvisoryFailedError{Reason: "it printed more than 1 MiB", Stderr: tail}
	}
	return stdout.content, nil
}

// AdvisoryRequest asks for an advisory of a change's phase.
type AdvisoryRequest struct {
	Root           string
	Change         string
	Phase          string
	ExpectedDigest string
	RequestedBy    AdvisoryRequester
}

// GenerateAdvisory runs the configured advisory command on the current
// whole-change snapshot, stamps, validates, and stores its advisory, and
// returns the advisory as the refreshed snapshot carries it. Only one
// command runs in a project at a time; any failure writes nothing.
//
// @implements req.advisoryreview.bbbd3f84f4c3
// @implements req.advisoryreview.007cb66c2a0b Run a model only on request
func GenerateAdvisory(ctx context.Context, request AdvisoryRequest) (ReviewAdvisory, error) {
	if err := checkAdvisoryTarget(request.Root, request.Change, request.Phase); err != nil {
		return ReviewAdvisory{}, err
	}
	config, err := projectAdvisoryConfig(request.Root)
	if err != nil {
		return ReviewAdvisory{}, err
	}
	if len(config.Command) == 0 {
		return ReviewAdvisory{}, errAdvisoryUnavailable
	}
	unlock, err := lockProject(request.Root, "advisory", syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, errRunInProgress) {
		return ReviewAdvisory{}, errAdvisoryBusy
	}
	if err != nil {
		return ReviewAdvisory{}, err
	}
	defer unlock()
	input, err := ComposeAdvisoryInput(request.Root, request.Change, request.Phase)
	if err != nil {
		return ReviewAdvisory{}, err
	}
	if request.ExpectedDigest != "" && request.ExpectedDigest != input.Snapshot.Digest {
		return ReviewAdvisory{}, &ReviewConflict{CurrentDigest: input.Snapshot.Digest}
	}
	content, _ := json.Marshal(input) // A snapshot of strings, numbers, and lists always marshals.
	output, err := runAdvisoryCommand(ctx, request.Root, config.Command, content, config.timeout())
	if err != nil {
		return ReviewAdvisory{}, err
	}
	stamped := stampAdvisory(output, input.Snapshot.Digest, request.RequestedBy)
	return storeAdvisory(ctx, request.Root, stamped, input.Snapshot)
}

// RecordAdvisoryRequest records an advisory produced outside Stele.
type RecordAdvisoryRequest struct {
	Root string
	Raw  []byte
	// Change and Phase, when set, are the change and phase the advisory
	// must name; otherwise they are read from the advisory.
	Change string
	Phase  string
	// ExpectedDigest, when set, is the digest the caller displayed.
	ExpectedDigest string
	RequestedBy    AdvisoryRequester
}

// RecordAdvisory validates and stores an advisory produced elsewhere, only
// for the current whole-change digest of its change and phase.
//
// @implements req.advisoryreview.e229d28ba99e
func RecordAdvisory(ctx context.Context, request RecordAdvisoryRequest) (ReviewAdvisory, error) {
	change, phase, inputDigest := advisoryHeader(request.Raw)
	change, phase = cmp.Or(request.Change, change), cmp.Or(request.Phase, phase)
	if change == "" || phase == "" {
		_, problems := validateAdvisoryDocument(request.Raw, change, phase)
		return ReviewAdvisory{}, &AdvisoryInvalidError{Problems: problems}
	}
	snapshot, err := wholeChangeReview(request.Root, change, phase)
	if err != nil {
		return ReviewAdvisory{}, err
	}
	if request.ExpectedDigest != "" && request.ExpectedDigest != snapshot.Digest {
		return ReviewAdvisory{}, &ReviewConflict{CurrentDigest: snapshot.Digest}
	}
	if inputDigest != snapshot.Digest {
		return ReviewAdvisory{}, &AdvisoryInvalidError{Problems: []AdvisoryProblem{{
			Code: advisoryStale, Path: "inputDigest",
			Message: "the advisory was produced for another review; the current digest is " + snapshot.Digest,
		}}}
	}
	stamped := stampAdvisory(request.Raw, snapshot.Digest, request.RequestedBy)
	return storeAdvisory(ctx, request.Root, stamped, snapshot)
}

// advisoryHeader reads the change, phase, and input digest an advisory
// names, empty where it names none.
func advisoryHeader(raw []byte) (string, string, string) {
	var header struct {
		Change      any `json:"change"`
		Phase       any `json:"phase"`
		InputDigest any `json:"inputDigest"`
	}
	_ = json.Unmarshal(raw, &header)
	text := func(value any) string {
		result, _ := value.(string)
		return result
	}
	return text(header.Change), text(header.Phase), text(header.InputDigest)
}

// stampAdvisory sets the fields core owns: the input digest, the generation
// time, and who requested it. A document that is not an object is returned
// unchanged for validation to report.
//
// @implements req.advisoryreview.bbbd3f84f4c3 Stamp what core owns
func stampAdvisory(raw []byte, digest string, requester AdvisoryRequester) []byte {
	value, err := decodeAdvisoryObject(raw)
	document, isObject := value.(map[string]any)
	if err != nil || !isObject {
		return raw
	}
	document["inputDigest"] = digest
	document["generatedAt"] = advisoryNow().UTC().Format(time.RFC3339)
	if generator, ok := document["generator"].(map[string]any); ok {
		generator["requestedBy"] = requester
	}
	content, _ := json.Marshal(document) // Decoded JSON always marshals.
	return content
}

// storeAdvisory validates a stamped advisory against the snapshot it was
// produced for, writes it under the project mutation lock unless ctx ended,
// and returns it as a refreshed snapshot carries it.
//
// @implements req.advisoryreview.bb12b2919867
func storeAdvisory(ctx context.Context, root string, raw []byte, snapshot ReviewSnapshotV1) (ReviewAdvisory, error) {
	advisory, problems := validateAdvisoryDocument(raw, snapshot.Scope.ID, snapshot.Phase)
	if len(problems) == 0 {
		problems = validateAdvisoryAgainst(advisory, snapshot)
	}
	if len(problems) > 0 {
		return ReviewAdvisory{}, &AdvisoryInvalidError{Problems: problems}
	}
	unlock, err := lockProjectMutations(root)
	if err != nil {
		return ReviewAdvisory{}, err
	}
	defer unlock()
	if err := ctx.Err(); err != nil {
		return ReviewAdvisory{}, err
	}
	if err := writeJSON(advisoryFile(root, advisory.Change, advisory.Phase), advisory); err != nil {
		return ReviewAdvisory{}, err
	}
	return currentAdvisory(root, advisory.Change, advisory.Phase)
}

// currentAdvisory is the advisory the current whole-change snapshot of a
// phase carries, or errAdvisoryMissing when none is stored.
func currentAdvisory(root, change, phase string) (ReviewAdvisory, error) {
	snapshot, err := wholeChangeReview(root, change, phase)
	if err != nil {
		return ReviewAdvisory{}, err
	}
	if snapshot.Advisory == nil {
		return ReviewAdvisory{}, errAdvisoryMissing
	}
	return *snapshot.Advisory, nil
}

var errAdvisoryMissing = errors.New("no advisory is stored for this change and phase")
