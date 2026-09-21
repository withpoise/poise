package stele

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	uiRequestVersion  = 1
	uiRequestsDir     = "artifacts/ui/requests"
	uiAdapterResults  = "artifacts/ui/results"
	uiCaptureMedia    = "artifacts/ui/captures"
	uiUnavailableExit = 3
)

// UiRequestVariant is a variant with its resolved environment.
type UiRequestVariant struct {
	Key         string        `json:"key"`
	Environment UiEnvironment `json:"environment"`
}

// UiRequestScope is one selected scope of an adapter request. Inventory is
// where a discovery writes the scope's inventory.
type UiRequestScope struct {
	ID              string             `json:"id"`
	Kind            string             `json:"kind"`
	Links           UiLinks            `json:"links"`
	Behavior        []UiReviewBehavior `json:"behavior"`
	Design          UiDesign           `json:"design"`
	Entrypoint      UiEntrypoint       `json:"entrypoint"`
	Target          string             `json:"target,omitempty"`
	Variants        []UiRequestVariant `json:"variants"`
	InventoryDigest string             `json:"inventoryDigest,omitempty"`
	InputDigest     string             `json:"inputDigest"`
	Inventory       string             `json:"inventory,omitempty"`
}

// UiRequestCapture is one selected capture of a capture request.
type UiRequestCapture struct {
	ID              string        `json:"id"`
	Scope           string        `json:"scope"`
	Member          string        `json:"member"`
	Variant         string        `json:"variant"`
	Kind            string        `json:"kind"`
	State           string        `json:"state,omitempty"`
	Environment     UiEnvironment `json:"environment"`
	DesignDigest    string        `json:"designDigest"`
	InventoryDigest string        `json:"inventoryDigest"`
	InputDigest     string        `json:"inputDigest"`
}

// UiAdapterRequestV1 is the request Stele writes for an external adapter: a
// discovery of selected scopes or a capture of selected captures, with the
// safe output locations under artifacts/ui/.
type UiAdapterRequestV1 struct {
	SchemaVersion int                `json:"schemaVersion"`
	Operation     string             `json:"operation"`
	Change        string             `json:"change,omitempty"`
	CurrentSpecs  bool               `json:"currentSpecs,omitempty"`
	Revision      string             `json:"revision"`
	OutputDir     string             `json:"outputDir,omitempty"`
	Result        string             `json:"result,omitempty"`
	Scopes        []UiRequestScope   `json:"scopes"`
	Captures      []UiRequestCapture `json:"captures,omitempty"`
}

// uiProcess is one adapter invocation.
type uiProcess struct {
	root    string
	command []string
	request string
	output  io.Writer
}

// startUIAdapter runs the adapter and returns its exit code, or an error
// when it could not be started.
var startUIAdapter = runUIAdapterProcess

// runUIAdapterProcess runs the configured argument list without a shell,
// from the project root, with the request path as an argument and in
// STELE_UI_REQUEST. The adapter's output goes to standard error. Stele ships
// no concrete adapter: the project or a separate package supplies the
// command, and every provider value stays opaque here.
//
// @implements req.uiverification.60bc8df8a692
// @implements req.uiverification.8f771451a415
func runUIAdapterProcess(process uiProcess) (int, error) {
	arguments := append(append([]string{}, process.command[1:]...), "--request", process.request)
	command := exec.Command(process.command[0], arguments...)
	command.Dir = process.root
	command.Env = append(os.Environ(), "STELE_UI_REQUEST="+process.request)
	command.Stdout, command.Stderr = process.output, process.output
	err := command.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// uiServiceRequest selects what the core service discovers or captures.
// expectDigest, when set, must match the review of phase before anything
// runs.
type uiServiceRequest struct {
	root         string
	scope        verificationScope
	operation    string
	selections   []string
	expectDigest string
	phase        string
	output       io.Writer
}

// uiOutcome is the result of one discovered scope or one capture.
type uiOutcome struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// uiServiceResult is what a discovery or capture did, and the refreshed
// review.
type uiServiceResult struct {
	Operation string      `json:"operation"`
	Request   string      `json:"request,omitempty"`
	Outcomes  []uiOutcome `json:"outcomes"`
	Passed    bool        `json:"passed"`
	Review    UiReviewV1  `json:"review"`
}

var (
	errUISnapshotStale = errors.New("the UI review changed since it was shown; refresh it and try again")
	errUINotApproved   = errors.New("UI scope is not approved")
)

// loadUIContext verifies a scope in the implementation stage and returns the
// report with its UI model, nil without a UI plan.
func loadUIContext(root string, scope verificationScope) (Report, *uiModel, error) {
	input, err := loadVerifyInput(verifyRequest{root: root, scope: scope, mode: "implementation"})
	if err != nil {
		return Report{}, nil, err
	}
	return verifyLoaded(input), input.ui, nil
}

// runUIService is the one core adapter service behind `stele ui discover`,
// `stele ui capture`, and trusted review hosts. It checks the expected
// review digest, resolves the selection, writes a canonical request, runs
// the configured adapter, validates and stores what it wrote, and returns
// the refreshed review.
//
// @implements req.uiverification.60bc8df8a692
func runUIService(request uiServiceRequest) (uiServiceResult, error) {
	result := uiServiceResult{Operation: request.operation, Outcomes: []uiOutcome{}}
	report, model, err := loadUIContext(request.root, request.scope)
	if err != nil {
		return result, err
	}
	if model == nil {
		return result, errNoUIPlan
	}
	if request.expectDigest != "" && request.expectDigest !=
		composeUIReview(report, model, request.scope, request.phase, uiReviewSelection{}).Digest {
		return result, errUISnapshotStale
	}
	adapterRequest, err := buildAdapterRequest(request, report, model)
	if err != nil {
		return result, err
	}
	path, err := writeAdapterRequest(request.root, &adapterRequest)
	if err != nil {
		return result, err
	}
	result.Request = path
	run := runAdapter(request, model, path)
	if request.operation == "discover" {
		result.Outcomes, err = storeDiscovery(request.root, model, adapterRequest, run)
	} else {
		result.Outcomes, err = storeCaptures(request.root, model, adapterRequest, run)
	}
	if err != nil {
		return result, err
	}
	report, model, err = loadUIContext(request.root, request.scope)
	if err != nil {
		return result, err
	}
	if request.operation == "capture" {
		result.Outcomes = judgedOutcomes(model, adapterRequest, result.Outcomes)
	}
	result.Passed = true
	for _, outcome := range result.Outcomes {
		result.Passed = result.Passed && (outcome.State == "current" || outcome.State == "passed")
	}
	result.Review = composeUIReview(report, model, request.scope, request.phase, uiReviewSelection{})
	return result, nil
}

// buildAdapterRequest resolves the selection into the scopes and captures of
// a request. An unknown selection, an unapproved scope for a capture, or a
// scope with an unsafe design locator fails before anything runs.
func buildAdapterRequest(request uiServiceRequest, report Report, model *uiModel) (UiAdapterRequestV1, error) {
	revision, _ := gitState(request.root)
	adapterRequest := UiAdapterRequestV1{
		SchemaVersion: uiRequestVersion, Operation: request.operation, Change: request.scope.changeID,
		CurrentSpecs: request.scope.currentSpecs, Revision: revision, Scopes: []UiRequestScope{},
	}
	scopes, captures, err := resolveServiceSelection(model, request.operation, request.selections)
	if err != nil {
		return adapterRequest, err
	}
	behavior := reportBehavior(report)
	for _, state := range scopes {
		if state.unsafe {
			return adapterRequest, fmt.Errorf("UI scope %s has an unsafe design locator; fix it first", state.scope.ID)
		}
		adapterRequest.Scopes = append(adapterRequest.Scopes, requestScope(state, behavior))
	}
	for _, capture := range captures {
		state := model.scopes[capture.Scope]
		member, _ := state.approved.member(capture.Member)
		variant, _ := state.scope.variant(capture.Variant)
		adapterRequest.Captures = append(adapterRequest.Captures, UiRequestCapture{
			ID: capture.ID, Scope: capture.Scope, Member: capture.Member, Variant: capture.Variant, Kind: capture.Kind,
			State: member.State, Environment: state.scope.environment(variant), DesignDigest: state.scope.Design.Digest,
			InventoryDigest: state.approved.Digest, InputDigest: state.input,
		})
	}
	return adapterRequest, nil
}

// requestScope is a scope's part of a request.
func requestScope(state *uiScopeState, behavior map[string]reviewBehavior) UiRequestScope {
	scope := state.scope
	linked := make([]UiReviewBehavior, 0)
	for _, id := range scope.linkedBehavior() {
		linked = append(linked, UiReviewBehavior{ID: id, Kind: behavior[id].kind, Title: behavior[id].title})
	}
	design := scope.Design
	design.Preview = ""
	return UiRequestScope{
		ID: scope.ID, Kind: scope.Kind, Links: scope.Links, Behavior: linked, Design: design,
		Entrypoint: scope.Entrypoint, Target: scope.Target, Variants: requestVariants(scope),
		InventoryDigest: inventoryDigestOf(state.approved), InputDigest: state.input,
	}
}

// resolveServiceSelection returns the selected scopes and, for a capture,
// the selected captures. Selections are scope, member, or capture
// identities; without any, discovery selects every scope and capture every
// approved scope.
func resolveServiceSelection(model *uiModel, operation string, selections []string) ([]*uiScopeState,
	[]uiCapture, error,
) {
	scopes := make([]*uiScopeState, 0)
	captures := make([]uiCapture, 0)
	chosen := make(map[string]bool)
	add := func(state *uiScopeState, keep func(uiCapture) bool) {
		if !chosen[state.scope.ID] {
			chosen[state.scope.ID] = true
			scopes = append(scopes, state)
		}
		for _, capture := range requiredCaptures(state.scope, state.approved) {
			if operation == "capture" && keep(capture) && !contains(captureIDs(captures), capture.ID) {
				captures = append(captures, capture)
			}
		}
	}
	for _, value := range selections {
		state, keep := selectionScope(model, value)
		switch {
		case state == nil:
			return nil, nil, fmt.Errorf("%w: %s names no UI scope, member, or capture", errUISelection, value)
		case operation == "capture" && state.approval != "approved":
			return nil, nil, fmt.Errorf("%w: %s; review and approve it before capturing", errUINotApproved,
				state.scope.ID)
		}
		add(state, keep)
	}
	if len(selections) == 0 {
		for _, state := range model.selectedScopes() {
			if operation == "discover" || state.approval == "approved" {
				add(state, func(uiCapture) bool { return true })
			}
		}
	}
	sort.Slice(scopes, func(i, j int) bool { return scopes[i].scope.ID < scopes[j].scope.ID })
	sort.Slice(captures, func(i, j int) bool { return captures[i].ID < captures[j].ID })
	return scopes, captures, nil
}

// selectionScope resolves one selection to its scope and the captures it
// keeps.
func selectionScope(model *uiModel, value string) (*uiScopeState, func(uiCapture) bool) {
	for _, state := range model.selectedScopes() {
		id := state.scope.ID
		switch {
		case value == id:
			return state, func(uiCapture) bool { return true }
		case strings.HasPrefix(value, id+"."):
			for _, capture := range requiredCaptures(state.scope, state.current) {
				if value == capture.ID || value == id+"."+capture.Member {
					return state, func(candidate uiCapture) bool {
						return candidate.ID == value || id+"."+candidate.Member == value
					}
				}
			}
		}
	}
	return nil, nil
}

func captureIDs(captures []uiCapture) []string {
	ids := make([]string, 0, len(captures))
	for _, capture := range captures {
		ids = append(ids, capture.ID)
	}
	return ids
}

// writeAdapterRequest names the request by the digest of its canonical form,
// sets the output locations, and writes it under artifacts/ui/requests/.
func writeAdapterRequest(root string, request *UiAdapterRequestV1) (string, error) {
	content, _ := MarshalDeterministic(request)
	name := strings.TrimPrefix(uiContentDigest(content), "sha256:")[:16]
	if request.Operation == "capture" {
		request.OutputDir = uiCaptureMedia + "/" + name
		request.Result = uiAdapterResults + "/" + name + ".json"
	}
	for index := range request.Scopes {
		if request.Operation == "discover" {
			request.Scopes[index].Inventory = uiAdapterResults + "/" + name + "/" + request.Scopes[index].ID + ".json"
		}
	}
	for _, output := range requestOutputs(*request) {
		_ = os.Remove(filepath.Join(root, filepath.FromSlash(output)))
	}
	path := uiRequestsDir + "/" + name + ".json"
	return path, writeJSON(filepath.Join(root, filepath.FromSlash(path)), request)
}

// requestOutputs lists the files an adapter writes for a request.
func requestOutputs(request UiAdapterRequestV1) []string {
	if request.Result != "" {
		return []string{request.Result}
	}
	outputs := make([]string, 0, len(request.Scopes))
	for _, scope := range request.Scopes {
		outputs = append(outputs, scope.Inventory)
	}
	return outputs
}

// adapterRun is how an adapter run ended: unavailable when no command is
// configured, it could not start, or it exited with the reserved code 3,
// and otherwise the exit status for a missing output's reason.
type adapterRun struct {
	unavailable bool
	reason      string
}

// missing explains why an expected output is missing.
func (run adapterRun) missing(output string) string {
	switch {
	case run.unavailable:
		return run.reason
	case run.reason == "":
		return "the adapter wrote no " + output
	}
	return run.reason + " and wrote no " + output
}

// runAdapter runs the configured adapter for a request.
func runAdapter(request uiServiceRequest, model *uiModel, path string) adapterRun {
	command := model.config.command()
	if len(command) == 0 {
		return adapterRun{true, "no ui.adapter.command is configured in stele.config.json"}
	}
	code, err := startUIAdapter(uiProcess{root: request.root, command: command, request: path, output: request.output})
	switch {
	case err != nil:
		return adapterRun{true, fmt.Sprintf("the adapter command %s could not be started: %s", command[0], err)}
	case code == uiUnavailableExit:
		return adapterRun{true, "the adapter reported its provider unavailable (exit code 3)"}
	case code != 0:
		return adapterRun{false, fmt.Sprintf("the adapter exited with code %d", code)}
	}
	return adapterRun{}
}

// storeDiscovery validates each discovered inventory, stores the valid ones
// as current, and records the refresh of every selected scope. A failed
// refresh keeps the previous inventories.
func storeDiscovery(root string, model *uiModel, request UiAdapterRequestV1, run adapterRun) ([]uiOutcome,
	error,
) {
	outcomes := make([]uiOutcome, 0, len(request.Scopes))
	records := make([]UiRefreshRecord, 0, len(request.Scopes))
	for _, requested := range request.Scopes {
		record := UiRefreshRecord{Scope: requested.ID, Status: "current"}
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(requested.Inventory)))
		var inventory UiAdapterInventoryV1
		problem := ""
		switch {
		case run.unavailable || err != nil:
			record.Status, record.Reason = "unavailable", run.missing("inventory")
		default:
			inventory, problem = parseUIInventory(content, model.scopes[requested.ID].scope)
			if problem == "" {
				problem = inventoryReferenceProblem(root, inventory)
			}
		}
		if problem != "" {
			record.Status, record.Reason = "invalid", "the inventory is invalid: "+problem
		}
		if record.Status == "current" {
			record.InventoryDigest = inventory.Digest
			path := filepath.Join(root, filepath.FromSlash(uiInventoryArtifacts), requested.ID+".json")
			if err := writeJSON(path, inventory); err != nil {
				return nil, err
			}
		}
		records = append(records, record)
		outcomes = append(outcomes, uiOutcome{ID: requested.ID, State: record.Status, Reason: record.Reason})
	}
	return outcomes, writeRefreshRecords(root, records)
}

// writeRefreshRecords merges refresh records into artifacts/ui/discovery.json.
func writeRefreshRecords(root string, records []UiRefreshRecord) error {
	merged := make(map[string]UiRefreshRecord)
	for id, record := range readRefreshRecords(diskFiles{}, root) {
		merged[id] = *record
	}
	for _, record := range records {
		merged[record.Scope] = record
	}
	file := UiDiscoveryFile{SchemaVersion: 1, Scopes: make([]UiRefreshRecord, 0, len(merged))}
	for _, record := range merged {
		file.Scopes = append(file.Scopes, record)
	}
	sort.Slice(file.Scopes, func(i, j int) bool { return file.Scopes[i].Scope < file.Scopes[j].Scope })
	return writeJSON(filepath.Join(root, filepath.FromSlash(uiDiscoveryPath)), file)
}

// storeCaptures validates a result manifest and merges its entries into the
// stored results. Without a manifest every selected capture is recorded as
// unavailable with the reason; an invalid manifest records them as errors.
// Entries for captures outside the request are reported and not stored.
func storeCaptures(root string, model *uiModel, request UiAdapterRequestV1, run adapterRun) ([]uiOutcome, error) {
	outcomes := make([]uiOutcome, 0)
	stored := make(map[string]UiStoredCapture)
	record := func(capture UiRequestCapture, status, reason string) {
		stored[capture.ID] = UiStoredCapture{
			UiResultEntry: UiResultEntry{
				Capture: capture.ID, Scope: capture.Scope, Member: capture.Member, Status: status, Reason: reason,
				InputDigest: capture.InputDigest, Environment: capture.Environment,
			},
			MappingDigest: model.scopes[capture.Scope].mapping,
		}
	}
	manifest, found, problem := readManifest(root, request.Result, model.config.limits())
	if run.unavailable {
		manifest, found = UiAdapterResultV1{}, false
	}
	for _, capture := range request.Captures {
		switch {
		case !found:
			record(capture, uiStatusMissing, run.missing("manifest"))
		case problem != "":
			record(capture, uiStatusError, "the result manifest is invalid: "+problem)
		default:
			record(capture, uiStatusError, "the result manifest has no entry for this capture")
		}
	}
	requested := make(map[string]UiRequestCapture)
	for _, capture := range request.Captures {
		requested[capture.ID] = capture
	}
	for _, entry := range manifest.Captures {
		capture, planned := requested[entry.Capture]
		if !planned || capture.Scope != entry.Scope || capture.Member != entry.Member {
			outcomes = append(outcomes, uiOutcome{
				ID: entry.Capture, State: "failed",
				Reason: "UI_PLAN_UNKNOWN_ID: the manifest reports a capture the request did not list",
			})
			continue
		}
		if entry.InputDigest == "" && (entry.Status == uiStatusError || entry.Status == uiStatusMissing) {
			// A provider that could not capture may not know the input it
			// was asked for; the request does.
			entry.InputDigest = capture.InputDigest
		}
		stored[entry.Capture] = UiStoredCapture{
			UiResultEntry: entry, Provider: manifest.Provider, ProviderVersion: manifest.ProviderVersion,
			MappingDigest: model.scopes[entry.Scope].mapping,
		}
	}
	captures := make([]UiStoredCapture, 0, len(stored))
	for _, capture := range stored {
		captures = append(captures, capture)
	}
	return outcomes, writeUIResults(root, captures)
}

// readManifest reads and strictly decodes a result manifest. It returns the
// manifest, whether the adapter wrote one, and the problem that makes it
// unusable, if any.
func readManifest(root, path string, limits UiLimits) (UiAdapterResultV1, bool, string) {
	var manifest UiAdapterResultV1
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return manifest, false, ""
	}
	if err := decodeStrict(content, &manifest); err != nil {
		return UiAdapterResultV1{}, true, jsonProblem(err)
	}
	problem := ""
	switch {
	case manifest.SchemaVersion != uiResultVersion:
		problem = fmt.Sprintf("schemaVersion %d is not supported", manifest.SchemaVersion)
	case !uiTokenPattern.MatchString(manifest.Provider) || manifest.ProviderVersion == "":
		problem = "the manifest must name its provider and provider version"
	case int64(len(manifest.Captures)) > limits.Captures:
		problem = fmt.Sprintf("%d captures exceed the limit of %d", len(manifest.Captures), limits.Captures)
	}
	for _, entry := range manifest.Captures {
		if problem == "" && !contains(uiResultStatuses, entry.Status) {
			problem = fmt.Sprintf("capture %s has status %q", entry.Capture, entry.Status)
		}
	}
	if problem != "" {
		return UiAdapterResultV1{}, true, problem
	}
	return manifest, true, ""
}

// judgedOutcomes turns the stored captures of a request into Stele states
// after the results were stored, keeping the manifest's own findings.
func judgedOutcomes(model *uiModel, request UiAdapterRequestV1, findings []uiOutcome) []uiOutcome {
	outcomes := make([]uiOutcome, 0, len(request.Captures)+len(findings))
	for _, requested := range request.Captures {
		outcome := uiOutcome{ID: requested.ID, State: "not-run"}
		for _, capture := range model.scopes[requested.Scope].captures {
			if capture.capture.ID != requested.ID {
				continue
			}
			outcome.State, outcome.Reason = capture.state, captureReason(capture)
			if len(capture.findings) > 0 {
				outcome.Reason = capture.findings[0].Code + ": " + capture.findings[0].Message
			}
		}
		outcomes = append(outcomes, outcome)
	}
	return append(outcomes, findings...)
}
