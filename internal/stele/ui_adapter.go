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
	// A preview's request, manifest, and media stay under artifacts/ui/preview/.
	uiPreviewRequestsDir = "artifacts/ui/preview/requests"
	uiPreviewResults     = "artifacts/ui/preview/results"
	uiPreviewMedia       = "artifacts/ui/preview/captures"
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

// UiRequestFlow is the recorded flow a replay request asks a runner to walk:
// its id, title, flow file with its digest, and its steps.
type UiRequestFlow struct {
	ID     string       `json:"id"`
	Title  string       `json:"title"`
	File   string       `json:"file"`
	Digest string       `json:"digest"`
	Steps  []RecordStep `json:"steps"`
}

// UiAdapterRequestV1 is the request Stele writes for an external adapter: a
// discovery of selected scopes, a capture of selected captures, a catalog of
// the project's designed screens, the static routes of the code, or the
// replay of one recorded flow, with the safe output locations under
// artifacts/ui/. Preview is set only for a capture of current inventories
// whose mappings need not be approved.
type UiAdapterRequestV1 struct {
	SchemaVersion int                `json:"schemaVersion"`
	Operation     string             `json:"operation"`
	Preview       bool               `json:"preview,omitempty"`
	Change        string             `json:"change,omitempty"`
	CurrentSpecs  bool               `json:"currentSpecs,omitempty"`
	Revision      string             `json:"revision"`
	OutputDir     string             `json:"outputDir,omitempty"`
	Result        string             `json:"result,omitempty"`
	Scopes        []UiRequestScope   `json:"scopes"`
	Captures      []UiRequestCapture `json:"captures,omitempty"`
	// Sources are the distinct design sources of every UI scope, only in a
	// catalog request.
	Sources []UiCatalogSource `json:"sources,omitempty"`
	// Flow is the recorded flow to replay, only in a replay request.
	Flow *UiRequestFlow `json:"flow,omitempty"`
	// Target is the target a routes or replay request is for, when the
	// project's apps have targets.
	Target string `json:"target,omitempty"`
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
	if inertRoot(process.root) {
		return 0, errInertRoot
	}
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
// runs. preview captures current inventories without counting them.
type uiServiceRequest struct {
	root         string
	scope        verificationScope
	operation    string
	preview      bool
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
// review. Skipped lists the scopes a preview without selections left out.
type uiServiceResult struct {
	Operation string      `json:"operation"`
	Preview   bool        `json:"preview,omitempty"`
	Request   string      `json:"request,omitempty"`
	Outcomes  []uiOutcome `json:"outcomes"`
	Skipped   []uiOutcome `json:"skipped,omitempty"`
	Passed    bool        `json:"passed"`
	Review    UiReviewV1  `json:"review"`
	// storage is what the automatic artifact upload after the run did.
	storage *artifactAutoUpload
}

var (
	errUISnapshotStale = errors.New("the UI review changed since it was shown; refresh it and try again")
	errUINotApproved   = errors.New("UI scope is not approved")
	errUINoInventory   = errors.New("UI scope has no current inventory")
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
	result := uiServiceResult{Operation: request.operation, Preview: request.preview, Outcomes: []uiOutcome{}}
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
	adapterRequest, skipped, err := buildAdapterRequest(request, report, model)
	if err != nil {
		return result, err
	}
	result.Skipped = skipped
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
	if storage := request.scope.storage; storage != nil {
		digests := capturedDigests(request.root, adapterRequest)
		if request.operation == "discover" {
			digests = discoveredDigests(request.root, adapterRequest, result.Outcomes)
		}
		result.storage = uploadRecorded(request.root, "", storage, digests, request.output)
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
// a request. An unknown selection, an unapproved scope for a capture, a scope
// without a current inventory for a preview, or a scope with an unsafe design
// locator fails before anything runs. It also returns the scopes a preview
// without selections skipped.
func buildAdapterRequest(request uiServiceRequest, report Report, model *uiModel) (UiAdapterRequestV1,
	[]uiOutcome, error,
) {
	revision, _ := gitState(request.root)
	adapterRequest := UiAdapterRequestV1{
		SchemaVersion: uiRequestVersion, Operation: request.operation, Preview: request.preview,
		Change: request.scope.changeID, CurrentSpecs: request.scope.currentSpecs, Revision: revision,
		Scopes: []UiRequestScope{},
	}
	selection, err := resolveServiceSelection(model, request.operation, request.preview, request.selections)
	if err != nil {
		return adapterRequest, nil, err
	}
	behavior := reportBehavior(report)
	for _, state := range selection.scopes {
		if state.unsafe {
			return adapterRequest, nil, fmt.Errorf("UI scope %s has an unsafe design locator; fix it first",
				state.scope.ID)
		}
		adapterRequest.Scopes = append(adapterRequest.Scopes, requestScope(state, behavior, request.preview))
	}
	for _, capture := range selection.captures {
		state := model.scopes[capture.Scope]
		inventory := captureInventory(state, request.preview)
		member, _ := inventory.member(capture.Member)
		variant, _ := state.scope.variant(capture.Variant)
		adapterRequest.Captures = append(adapterRequest.Captures, UiRequestCapture{
			ID: capture.ID, Scope: capture.Scope, Member: capture.Member, Variant: capture.Variant, Kind: capture.Kind,
			State: member.State, Environment: state.scope.environment(variant), DesignDigest: state.scope.Design.Digest,
			InventoryDigest: inventory.Digest, InputDigest: state.input,
		})
	}
	return adapterRequest, selection.skipped, nil
}

// captureInventory is the inventory a capture request covers: the approved
// snapshot, or for a preview the current inventory.
func captureInventory(state *uiScopeState, preview bool) *UiAdapterInventoryV1 {
	if preview {
		return state.current
	}
	return state.approved
}

// requestScope is a scope's part of a request. A preview names the current
// inventory's digest instead of the approved one.
func requestScope(state *uiScopeState, behavior map[string]reviewBehavior, preview bool) UiRequestScope {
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
		InventoryDigest: inventoryDigestOf(captureInventory(state, preview)), InputDigest: state.input,
	}
}

// uiServiceSelection collects the scopes and captures of a service request,
// and the scopes a preview skipped.
type uiServiceSelection struct {
	operation string
	preview   bool
	scopes    []*uiScopeState
	captures  []uiCapture
	skipped   []uiOutcome
	chosen    map[string]bool
}

// add selects a scope once and, for a capture, the captures of its covered
// inventory that keep accepts.
func (selection *uiServiceSelection) add(state *uiScopeState, keep func(uiCapture) bool) {
	if !selection.chosen[state.scope.ID] {
		selection.chosen[state.scope.ID] = true
		selection.scopes = append(selection.scopes, state)
	}
	if selection.operation != "capture" {
		return
	}
	for _, capture := range requiredCaptures(state.scope, captureInventory(state, selection.preview)) {
		if keep(capture) && !contains(captureIDs(selection.captures), capture.ID) {
			selection.captures = append(selection.captures, capture)
		}
	}
}

// resolveServiceSelection returns the selected scopes and, for a capture,
// the selected captures. Selections are scope, member, or capture
// identities; without any, discovery selects every scope, capture every
// approved scope, and a preview every scope with a current inventory and a
// safe design locator, listing the others as skipped.
//
// @implements req.uiverification.77b70cddbee6
func resolveServiceSelection(model *uiModel, operation string, preview bool, selections []string) (
	uiServiceSelection, error,
) {
	selection := uiServiceSelection{
		operation: operation, preview: preview, scopes: make([]*uiScopeState, 0), captures: make([]uiCapture, 0),
		chosen: make(map[string]bool),
	}
	for _, value := range selections {
		state, keep := selectionScope(model, value)
		if state == nil {
			return selection, fmt.Errorf("%w: %s names no UI scope, member, or capture", errUISelection, value)
		}
		if err := selectionProblem(state, operation, preview); err != nil {
			return selection, err
		}
		selection.add(state, keep)
	}
	if len(selections) == 0 {
		for _, state := range model.selectedScopes() {
			switch reason := previewSkipReason(state); {
			case operation == "discover":
			case preview && reason != "":
				skipped := uiOutcome{ID: state.scope.ID, State: "skipped", Reason: reason}
				selection.skipped = append(selection.skipped, skipped)
				continue
			case !preview && state.approval != "approved":
				continue
			}
			selection.add(state, func(uiCapture) bool { return true })
		}
	}
	scopes, captures := selection.scopes, selection.captures
	sort.Slice(scopes, func(i, j int) bool { return scopes[i].scope.ID < scopes[j].scope.ID })
	sort.Slice(captures, func(i, j int) bool { return captures[i].ID < captures[j].ID })
	return selection, nil
}

// selectionProblem refuses a named scope that a capture cannot cover: one
// without a current inventory for a preview, and one that is not approved
// otherwise.
func selectionProblem(state *uiScopeState, operation string, preview bool) error {
	switch {
	case preview && state.current == nil:
		return fmt.Errorf("%w: %s; run stele ui discover before previewing it", errUINoInventory, state.scope.ID)
	case operation == "capture" && !preview && state.approval != "approved":
		return fmt.Errorf("%w: %s; review and approve it before capturing, or preview it with --preview",
			errUINotApproved, state.scope.ID)
	}
	return nil
}

// previewSkipReason explains why a preview without selections leaves a scope
// out, or returns "".
func previewSkipReason(state *uiScopeState) string {
	switch {
	case state.current == nil:
		return "no current inventory; run stele ui discover first"
	case state.unsafe:
		return "its design locator is unsafe; fix it first"
	}
	return ""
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
// sets the output locations, and writes it under artifacts/ui/requests/, or
// a preview's under artifacts/ui/preview/.
func writeAdapterRequest(root string, request *UiAdapterRequestV1) (string, error) {
	content, _ := MarshalDeterministic(request)
	name := strings.TrimPrefix(uiContentDigest(content), "sha256:")[:16]
	requests, media, results := uiRequestsDir, uiCaptureMedia, uiAdapterResults
	if request.Preview {
		requests, media, results = uiPreviewRequestsDir, uiPreviewMedia, uiPreviewResults
	}
	if request.Operation == "capture" {
		request.OutputDir = media + "/" + name
		request.Result = results + "/" + name + ".json"
	}
	if request.Operation == "catalog" {
		request.OutputDir = uiCatalogMediaDir + "/" + name
		request.Result = uiCatalogResults + "/" + name + ".json"
	}
	if request.Operation == "routes" || request.Operation == "replay" {
		request.OutputDir = uiMapMediaDir + "/" + name
		request.Result = uiMapResultsDir + "/" + request.Operation + "-" + name + ".json"
	}
	for index := range request.Scopes {
		if request.Operation == "discover" {
			request.Scopes[index].Inventory = uiAdapterResults + "/" + name + "/" + request.Scopes[index].ID + ".json"
		}
	}
	for _, output := range requestOutputs(*request) {
		_ = os.Remove(filepath.Join(root, filepath.FromSlash(output)))
	}
	path := requests + "/" + name + ".json"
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
			scope := model.scopes[requested.ID].scope
			inventory, problem = parseUIInventory(content, scope)
			if problem == "" {
				problem = inventoryReferenceProblem(root, model.config, scope, inventory)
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
// stored results, a preview's into the stored preview results. Without a
// manifest every selected capture is recorded as unavailable with the reason;
// an invalid manifest records them as errors. Entries for captures outside
// the request are reported and not stored.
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
	return outcomes, writeUIResultsFile(root, uiResultsPathOf(request.Preview), captures)
}

// readManifest reads and strictly decodes a result manifest. It returns the
// manifest, whether the adapter wrote one, and the problem that makes it
// unusable, if any. A media reference may not carry remote, which only
// Stele writes.
//
// @implements req.artifactstorage.99ed6626e40e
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
		for _, reference := range entry.mediaRoles() {
			if problem == "" && reference.media != nil && reference.media.Remote != nil {
				problem = fmt.Sprintf("capture %s: the %s reference carries remote, which only Stele writes",
					entry.Capture, reference.role)
			}
		}
	}
	if problem != "" {
		return UiAdapterResultV1{}, true, problem
	}
	return manifest, true, ""
}

// judgedOutcomes turns the stored captures of a request into Stele states
// after the results were stored, keeping the manifest's own findings. A
// preview's come from the judged previews.
func judgedOutcomes(model *uiModel, request UiAdapterRequestV1, findings []uiOutcome) []uiOutcome {
	outcomes := make([]uiOutcome, 0, len(request.Captures)+len(findings))
	for _, requested := range request.Captures {
		outcome := uiOutcome{ID: requested.ID, State: "not-run"}
		judged := model.scopes[requested.Scope].captures
		if request.Preview {
			judged = model.scopes[requested.Scope].previews
		}
		for _, capture := range judged {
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
