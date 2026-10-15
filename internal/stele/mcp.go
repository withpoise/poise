package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpReviewToolNames is the exact structured tool set, in registration order.
var mcpReviewToolNames = []string{
	"stele_list_reviews", "stele_get_review", "stele_open_review", "stele_get_project", "stele_get_app_map",
	"stele_run_evidence", "stele_approve_plan", "stele_record_review", "stele_record_advisory",
	"stele_list_events", "stele_list_annotations", "stele_clear_annotations",
}

const (
	reviewUIResourceURI = "ui://stele/review/v1"
	reviewUIMIMEType    = "text/html;profile=mcp-app"
)

// mcpReviewSummary is the compact list entry returned before a client asks for
// one complete snapshot: each reviewable phase's status and attention total.
type mcpReviewSummary struct {
	Scope  ReviewScope       `json:"scope"`
	Phases []mcpPhaseSummary `json:"phases"`
}

type mcpPhaseSummary struct {
	Phase          string          `json:"phase"`
	Digest         string          `json:"digest"`
	Status         ReviewAggregate `json:"status"`
	AttentionTotal int             `json:"attentionTotal"`
}

type mcpListReviewsOutput struct {
	Reviews []mcpReviewSummary `json:"reviews"`
}

type mcpReviewInput struct {
	Phase     string          `json:"phase,omitempty"`
	Scope     ReviewScope     `json:"scope"`
	Selection ReviewSelection `json:"selection"`
}

type mcpReviewOutput struct {
	Snapshot ReviewSnapshotV1 `json:"snapshot"`
}

// mcpProjectInput selects the page of the project snapshot.
type mcpProjectInput struct {
	Outline      bool     `json:"outline,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

type mcpProjectOutput struct {
	Snapshot ProjectSnapshotV1 `json:"snapshot"`
}

type mcpRunEvidenceInput struct {
	Phase          string            `json:"phase,omitempty"`
	Scope          ReviewScope       `json:"scope"`
	Selection      ReviewSelection   `json:"selection"`
	EvidenceIDs    []string          `json:"evidenceIds"`
	Targets        []ReviewRunTarget `json:"targets"`
	ExpectedDigest string            `json:"expectedDigest"`
}

type mcpApprovePlanInput struct {
	Phase          string          `json:"phase,omitempty"`
	Scope          ReviewScope     `json:"scope"`
	Selection      ReviewSelection `json:"selection"`
	EvidenceIDs    []string        `json:"evidenceIds"`
	Reviewer       string          `json:"reviewer"`
	ExpectedDigest string          `json:"expectedDigest"`
	// Via is the approval provenance a trusted host sets, `ui`; MCP input
	// never carries it, and an empty value is an MCP tool call, which records
	// `ui` and is an agent's path. Email is the person's email a trusted host
	// names.
	Via   string `json:"-"`
	Email string `json:"-"`
	// Reject, Skip, and Note are what a review host's reviewer decided
	// besides the approvals; the MCP tool never carries them.
	Reject []string `json:"-"`
	Skip   []string `json:"-"`
	Note   string   `json:"-"`
	// Statements are a review host's joint decisions; the MCP tool stays
	// evidence-only and never carries them.
	Statements []StatementDecision `json:"-"`
	// StartImplementation is the approval's start-implementation intent.
	StartImplementation *bool `json:"startImplementation,omitempty"`
}

type mcpRecordReviewInput struct {
	Phase          string          `json:"phase,omitempty"`
	Scope          ReviewScope     `json:"scope"`
	Selection      ReviewSelection `json:"selection"`
	Reviewer       string          `json:"reviewer"`
	Decision       string          `json:"decision"`
	Note           string          `json:"note,omitempty"`
	ExpectedDigest string          `json:"expectedDigest"`
	// Via and Email are the provenance and the person's email a trusted host
	// sets; MCP input never carries them, and an empty Via is an MCP tool
	// call.
	Via   string `json:"-"`
	Email string `json:"-"`
}

// mcpReviewBackend is the transport-neutral review service that the MCP tools
// and the local full review both call. The disk implementation composes
// snapshots and routes mutations through the shared services.
type mcpReviewBackend interface {
	ListReviews(context.Context) ([]mcpReviewSummary, error)
	GetReview(context.Context, mcpReviewInput) (ReviewSnapshotV1, error)
	GetProject(context.Context, mcpProjectInput) (ProjectSnapshotV1, error)
	GetAppMap(context.Context) (ProjectAppMapV1, error)
	RunEvidence(context.Context, mcpRunEvidenceInput, func(string, float64, float64)) (ReviewSnapshotV1, error)
	ApprovePlan(context.Context, mcpApprovePlanInput) (mcpApprovedPlan, error)
	RecordReview(context.Context, mcpRecordReviewInput) (ReviewSnapshotV1, error)
	RecordAdvisory(context.Context, mcpRecordAdvisoryInput) (ReviewAdvisory, error)
}

type diskMCPReviewBackend struct {
	root    string
	files   repoFiles
	backend specificationBackend
	// runs serializes evidence runs within this process; the project run lock
	// excludes other processes.
	runs *sync.Mutex
	// cache keeps what the backend composed, with what each composition read;
	// without one every request composes.
	cache *validatedCache
}

// dropKept forgets what the backend kept after a write of its own. The next
// request would find it stale anyway; this only saves the comparison.
func (backend *diskMCPReviewBackend) dropKept() {
	if backend.cache != nil {
		backend.cache.drop()
	}
}

// bindHost makes the context of the host stop the compositions that nobody
// waits for any more.
func (backend *diskMCPReviewBackend) bindHost(host context.Context) {
	if backend.cache != nil {
		backend.cache.bind(host)
	}
}

func newDiskMCPReviewBackend(root string) (*diskMCPReviewBackend, error) {
	canonical, err := canonicalProjectRoot(root)
	if err != nil {
		return nil, err
	}
	files := rootedDiskFiles{root: canonical}
	config, err := readConfigFrom(files, canonical)
	if err != nil {
		return nil, err
	}
	backend, err := resolveBackend(config.Adapter)
	if err != nil {
		return nil, err
	}
	return &diskMCPReviewBackend{
		root: canonical, files: files, backend: backendWithFiles(backend, files), runs: &sync.Mutex{},
		cache: newValidatedCache(files, keptContentLimit),
	}, nil
}

func canonicalProjectRoot(root string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", errors.New("mcp needs an explicit --root PATH")
	}
	canonical, err := filepath.Abs(root)
	if err == nil {
		canonical, err = filepath.EvalSymlinks(canonical)
	}
	if err != nil {
		return "", fmt.Errorf("resolve MCP project root: %w", err)
	}
	if info, statErr := os.Stat(canonical); statErr != nil || !info.IsDir() {
		return "", fmt.Errorf("MCP project root is not a directory: %s", root)
	}
	return filepath.Clean(canonical), nil
}

// ListReviews lists the current specifications and every active change with
// a compact status per reviewable phase.
func (backend *diskMCPReviewBackend) ListReviews(ctx context.Context) ([]mcpReviewSummary, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	scopes := []ReviewScope{{Kind: "specs", ID: "specs"}}
	for _, change := range backend.backend.Changes(backend.root) {
		scope := verificationScope{backend: backend.backend, changeID: change}
		if len(backend.backend.SpecFiles(backend.root, scope)) > 0 {
			scopes = append(scopes, ReviewScope{Kind: "change", ID: change})
		}
	}
	sort.Slice(scopes, func(i, j int) bool {
		return scopes[i].Kind+"\x00"+scopes[i].ID < scopes[j].Kind+"\x00"+scopes[j].ID
	})
	result := make([]mcpReviewSummary, 0, len(scopes))
	for _, scope := range scopes {
		phases := []string{reviewPhaseImplementation}
		if scope.Kind == "change" {
			phases = []string{reviewPhasePlan, reviewPhaseImplementation}
		}
		summary := mcpReviewSummary{Scope: scope, Phases: []mcpPhaseSummary{}}
		for _, phase := range phases {
			request := ReviewRequest{Phase: phase, Scope: scope, files: backend.files}
			snapshot, err := ComposeReviewSnapshot(backend.root, request)
			if err != nil {
				// Current specifications are optional in a project that only
				// has an active change; an invalid change stays visible through
				// the verification diagnostics, not as a malformed entry.
				continue
			}
			summary.Phases = append(summary.Phases, mcpPhaseSummary{
				Phase: phase, Digest: snapshot.Digest, Status: snapshot.Status, AttentionTotal: snapshot.AttentionTotal,
			})
		}
		if len(summary.Phases) > 0 {
			result = append(result, summary)
		}
	}
	return result, nil
}

// GetReview composes one canonical snapshot after checking that the scope and
// selection stay inside the configured project.
func (backend *diskMCPReviewBackend) GetReview(ctx context.Context, input mcpReviewInput) (ReviewSnapshotV1, error) {
	if err := ctx.Err(); err != nil {
		return ReviewSnapshotV1{}, err
	}
	if err := validateMCPReviewInput(input); err != nil {
		return ReviewSnapshotV1{}, err
	}
	if err := backend.validateSelection(input.Selection); err != nil {
		return ReviewSnapshotV1{}, err
	}
	return backend.composeReview(ctx, backend.reviewRequest(input))
}

// composeReview composes a review from the kept composition when the project
// has not changed since.
func (backend *diskMCPReviewBackend) composeReview(ctx context.Context, request ReviewRequest) (ReviewSnapshotV1,
	error,
) {
	if backend.cache == nil {
		return ComposeReviewSnapshot(backend.root, request)
	}
	key := "review\x00" + request.Phase + "\x00" + request.Scope.Kind + "\x00" + request.Scope.ID + "\x00" +
		request.Selection.Path + "\x00" + request.Selection.RequirementID + "\x00" + request.Selection.ScenarioID
	value, err := backend.cache.get(ctx, key, func(files repoFiles) (any, error) {
		request.files = files
		return ComposeReviewSnapshot(backend.root, request)
	})
	snapshot, _ := value.(ReviewSnapshotV1)
	return snapshot, err
}

// GetProject composes the project snapshot of the configured root. It reads
// only and never writes or runs anything.
func (backend *diskMCPReviewBackend) GetProject(ctx context.Context, input mcpProjectInput) (ProjectSnapshotV1,
	error,
) {
	if err := ctx.Err(); err != nil {
		return ProjectSnapshotV1{}, err
	}
	return backend.composeProject(ctx, ProjectRequest{Outline: input.Outline, Capabilities: input.Capabilities})
}

// composeProject presents a page of the complete project snapshot, composed
// once for every page while the project does not change.
func (backend *diskMCPReviewBackend) composeProject(ctx context.Context, request ProjectRequest) (ProjectSnapshotV1,
	error,
) {
	if backend.cache == nil {
		request.files = backend.files
		return ComposeProjectSnapshot(backend.root, request)
	}
	selection, err := normalizeProjectSelection(request)
	if err != nil {
		return ProjectSnapshotV1{}, err
	}
	value, err := backend.cache.get(ctx, "project", func(files repoFiles) (any, error) {
		return composeCompleteProject(backend.root, files)
	})
	if err != nil {
		return ProjectSnapshotV1{}, err
	}
	complete, _ := value.(ProjectSnapshotV1)
	return pageProjectSnapshot(complete, selection)
}

// GetAppMap composes the app map of the configured root. It reads only and
// never writes, runs an adapter, or runs a test.
//
// @implements req.appmap.c966f58754f2
func (backend *diskMCPReviewBackend) GetAppMap(ctx context.Context) (ProjectAppMapV1, error) {
	if err := ctx.Err(); err != nil {
		return ProjectAppMapV1{}, err
	}
	return ComposeAppMap(backend.root, AppMapRequest{files: backend.files})
}

func (backend *diskMCPReviewBackend) reviewRequest(input mcpReviewInput) ReviewRequest {
	return ReviewRequest{Phase: input.Phase, Scope: input.Scope, Selection: input.Selection, files: backend.files}
}

func validateMCPReviewInput(input mcpReviewInput) error {
	switch input.Scope.Kind {
	case "change":
		id := strings.TrimSpace(input.Scope.ID)
		if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\`) {
			return fmt.Errorf("invalid change scope ID %q", input.Scope.ID)
		}
	case "specs":
		if input.Scope.ID != "specs" {
			return fmt.Errorf("invalid specifications scope ID %q", input.Scope.ID)
		}
	default:
		return fmt.Errorf("unknown review scope kind %q", input.Scope.Kind)
	}
	return nil
}

// validateSelection rejects a selected path outside the configured project,
// including through a symbolic link, before anything is read.
func (backend *diskMCPReviewBackend) validateSelection(selection ReviewSelection) error {
	if selection.Path == "" {
		return nil
	}
	if filepath.IsAbs(selection.Path) {
		return fmt.Errorf("review path %q is outside the configured project", selection.Path)
	}
	clean := filepath.Clean(filepath.FromSlash(selection.Path))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("review path %q is outside the configured project", selection.Path)
	}
	if isReviewFolder(filepath.ToSlash(clean)) {
		return nil // A capability folder names no file; the review checks it against the scope.
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(backend.root, clean))
	if err != nil {
		return fmt.Errorf("resolve review path %q: %w", selection.Path, err)
	}
	if !pathWithin(backend.root, resolved) {
		return fmt.Errorf("review path %q is outside the configured project", selection.Path)
	}
	return nil
}

// RunEvidence runs exactly one of the displayed snapshot's run actions through
// the shared exact runner, one run per project at a time, and returns the
// refreshed snapshot. A cancelled run writes no evidence.
func (backend *diskMCPReviewBackend) RunEvidence(ctx context.Context, input mcpRunEvidenceInput,
	progress func(string, float64, float64),
) (ReviewSnapshotV1, error) {
	if !backend.runs.TryLock() {
		return ReviewSnapshotV1{}, errRunInProgress
	}
	defer backend.runs.Unlock()
	defer backend.dropKept()
	release, err := lockProjectRun(backend.root)
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	defer release()
	scope, err := reviewVerificationScope(backend.root, backend.files, input.Scope)
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	review := mcpReviewInput{Phase: input.Phase, Scope: input.Scope, Selection: input.Selection}
	current, err := backend.GetReview(ctx, review)
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	if err := requireCurrentSnapshot(current, input.ExpectedDigest); err != nil {
		return ReviewSnapshotV1{}, err
	}
	if err := validateExactRun(current, input.EvidenceIDs, input.Targets); err != nil {
		return ReviewSnapshotV1{}, err
	}
	_, err = runScopeTests(testRequest{
		root: backend.root, scope: scope, evidencePath: defaultEvidencePath,
		selections: append([]string(nil), input.EvidenceIDs...), merge: true, cancel: ctx,
		observer: &mcpRunProgress{notify: progress},
	})
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	return backend.GetReview(context.WithoutCancel(ctx), review)
}

// validateExactRun accepts only evidence IDs and targets that equal one run
// action the snapshot offers.
func validateExactRun(snapshot ReviewSnapshotV1, evidenceIDs []string, targets []ReviewRunTarget) error {
	if len(evidenceIDs) == 0 || len(targets) == 0 {
		return errors.New("stele_run_evidence needs the evidence IDs and targets of a snapshot run action")
	}
	for _, action := range snapshotRunActions(snapshot) {
		if stringSetsEqual(action.EvidenceIDs, evidenceIDs) && reviewTargetsEqual(action.Targets, targets) {
			return nil
		}
	}
	return errors.New("the evidence IDs and targets do not match a run action of the current snapshot")
}

func snapshotRunActions(snapshot ReviewSnapshotV1) []ReviewAction {
	actions := make([]ReviewAction, 0)
	for _, action := range snapshot.Actions {
		if action.Kind == "run" {
			actions = append(actions, action)
		}
	}
	if snapshot.Implementation == nil {
		return actions
	}
	for _, specification := range snapshot.Implementation.Specifications {
		for _, requirement := range specification.Requirements {
			for _, scenario := range requirement.Scenarios {
				actions = append(actions, scenario.Actions...)
				for _, evidence := range scenario.Evidence {
					actions = append(actions, evidence.Actions...)
				}
			}
		}
	}
	return actions
}

func stringSetsEqual(left, right []string) bool {
	leftCopy, rightCopy := slices.Clone(left), slices.Clone(right)
	slices.Sort(leftCopy)
	slices.Sort(rightCopy)
	return slices.Equal(leftCopy, rightCopy)
}

func reviewTargetsEqual(left, right []ReviewRunTarget) bool {
	keys := func(values []ReviewRunTarget) []string {
		result := make([]string, 0, len(values))
		for _, value := range values {
			result = append(result, value.Path+"\x00"+pointerValue(value.Selector))
		}
		return result
	}
	return stringSetsEqual(keys(left), keys(right))
}

type mcpRunProgress struct {
	mu       sync.Mutex
	total    int
	complete int
	notify   func(string, float64, float64)
}

func (progress *mcpRunProgress) planned(total int, _ map[string]int) {
	progress.mu.Lock()
	defer progress.mu.Unlock()
	progress.total = total
	progress.notify("Evidence run planned", 0, float64(total))
}

func (progress *mcpRunProgress) started(event progressEvent) {
	progress.mu.Lock()
	defer progress.mu.Unlock()
	progress.notify("Running "+strings.TrimSpace(event.path+" "+event.selector), float64(progress.complete),
		float64(progress.total))
}

func (progress *mcpRunProgress) finished(event progressEvent) {
	progress.mu.Lock()
	defer progress.mu.Unlock()
	progress.complete++
	progress.notify("Finished "+strings.TrimSpace(event.path+" "+event.selector), float64(progress.complete),
		float64(progress.total))
}

func requireCurrentSnapshot(snapshot ReviewSnapshotV1, expected string) error {
	if strings.TrimSpace(expected) == "" {
		return errors.New("expectedDigest is required")
	}
	if expected != snapshot.Digest {
		return &ReviewConflict{CurrentDigest: snapshot.Digest}
	}
	return nil
}

// mcpApprovedPlan is what approving plan entries answers: the refreshed
// review, and whether the approval asks an agent to start implementing.
type mcpApprovedPlan struct {
	Snapshot            ReviewSnapshotV1
	StartImplementation bool
}

// ApprovePlan approves the explicitly named entries through the shared
// approval service with `via: ui`, or the provenance of the host that
// asked, and returns the refreshed snapshot and whether the approval asks an
// agent to start implementing.
func (backend *diskMCPReviewBackend) ApprovePlan(
	ctx context.Context,
	input mcpApprovePlanInput,
) (mcpApprovedPlan, error) {
	defer backend.dropKept()
	review := mcpReviewInput{Phase: input.Phase, Scope: input.Scope, Selection: input.Selection}
	if err := backend.validateReview(ctx, review); err != nil {
		return mcpApprovedPlan{}, err
	}
	result, err := ApprovePlanEntries(PlanApprovalRequest{
		Root: backend.root, Review: backend.reviewRequest(review), EvidenceIDs: input.EvidenceIDs,
		Approver: input.Reviewer, Email: input.Email, Via: choose(input.Via == "", viaUI, input.Via),
		Agent: input.Via == "", Unattended: input.Via == "",
		ExpectedDigest: input.ExpectedDigest, Reject: input.Reject, Skip: input.Skip, Note: input.Note,
		StartImplementation: input.StartImplementation, Statements: input.Statements,
	})
	if err != nil {
		return mcpApprovedPlan{}, err
	}
	snapshot, err := backend.GetReview(ctx, review)
	return mcpApprovedPlan{Snapshot: snapshot, StartImplementation: result.StartImplementation}, err
}

// RecordReview records an explicit human decision through the shared review
// service. Requesting changes needs a note and approves no plan entry.
func (backend *diskMCPReviewBackend) RecordReview(
	ctx context.Context,
	input mcpRecordReviewInput,
) (ReviewSnapshotV1, error) {
	defer backend.dropKept()
	review := mcpReviewInput{Phase: input.Phase, Scope: input.Scope, Selection: input.Selection}
	if err := backend.validateReview(ctx, review); err != nil {
		return ReviewSnapshotV1{}, err
	}
	if input.Decision == "changes-requested" && strings.TrimSpace(input.Note) == "" {
		return ReviewSnapshotV1{}, errors.New("requesting changes needs a review note")
	}
	return RecordReviewDecision(RecordReviewRequest{
		Root: backend.root, Review: backend.reviewRequest(review), Reviewer: input.Reviewer,
		Decision: input.Decision, Note: input.Note, ExpectedDigest: input.ExpectedDigest,
		Email: input.Email, Via: input.Via,
	})
}

func (backend *diskMCPReviewBackend) validateReview(ctx context.Context, input mcpReviewInput) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateMCPReviewInput(input); err != nil {
		return err
	}
	return backend.validateSelection(input.Selection)
}

// newMCPReviewServer registers the structured Stele review tools. Rendered
// MCP Apps resources and full-review handoff are added by embed-review-ui.
//
// @implements req.mcpreview.a0f2b658f3db
// @implements req.mcpreview.2169075054ac
// @implements req.mcpreview.b7f336f20b8c
func newMCPReviewServer(backend mcpReviewBackend, stderr io.Writer) *mcp.Server {
	return newMCPReviewServerWithRenderer(context.Background(), backend, stderr, reviewUIFiles)
}

// @implements req.mcpreview.f38699b957ad
func newMCPReviewServerWithRenderer(
	ctx context.Context, backend mcpReviewBackend, stderr io.Writer, renderer fs.FS,
) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "stele", Version: Version}, nil)
	addMCPReadTools(server, backend, stderr, renderer)
	addMCPMutationTools(server, backend, stderr)
	if renderer != nil {
		server.AddResource(&mcp.Resource{
			Name: "stele-review", Title: "Stele review", URI: reviewUIResourceURI,
			MIMEType: reviewUIMIMEType,
		}, func(_ context.Context, request *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			content, err := fs.ReadFile(renderer, "reviewui/dist/mcp/index.html")
			if err != nil {
				return nil, fmt.Errorf("read embedded Stele review: %w", err)
			}
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
				URI: request.Params.URI, MIMEType: reviewUIMIMEType, Text: string(content),
			}}}, nil
		})
		openFull := readTool("stele_open_full_review",
			"Open the server-owned loopback full review for the displayed snapshot", openFullReviewInputSchema())
		openFull.OutputSchema = openFullReviewOutputSchema()
		opener := makeFullReviewOpener(ctx, renderer)
		server.AddTool(openFull, mcpToolHandler(stderr, nil,
			func(callCtx context.Context, _ *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
				var input mcpOpenFullInput
				if err := decodeMCPInput(raw, &input); err != nil {
					return nil, err
				}
				return opener(callCtx, backend, input)
			}))
	}
	return server
}

func addMCPReadTools(server *mcp.Server, backend mcpReviewBackend, stderr io.Writer, renderer fs.FS) {
	list := readTool("stele_list_reviews",
		"List Stele changes and current specifications with a compact status per review phase", emptyObjectSchema())
	list.OutputSchema = listReviewsOutputSchema()
	server.AddTool(list, mcpToolHandler(stderr, nil,
		func(ctx context.Context, _ *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
			if err := decodeMCPInput(raw, &struct{}{}); err != nil {
				return nil, err
			}
			reviews, err := backend.ListReviews(ctx)
			return mcpListReviewsOutput{Reviews: reviews}, err
		}))
	getReview := func(ctx context.Context, _ *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
		var input mcpReviewInput
		if err := decodeMCPInput(raw, &input); err != nil {
			return nil, err
		}
		snapshot, err := backend.GetReview(ctx, input)
		return mcpReviewOutput{Snapshot: snapshot}, err
	}
	get := readTool("stele_get_review", "Get one canonical Stele review snapshot for a phase and scope",
		reviewInputSchema())
	get.OutputSchema = reviewOutputSchema()
	server.AddTool(get, mcpToolHandler(stderr, nil, getReview))
	open := readTool("stele_open_review",
		"Open one structured Stele review snapshot for a phase and scope", reviewInputSchema())
	open.OutputSchema = reviewOutputSchema()
	var meta mcp.Meta
	if renderer != nil {
		meta = mcp.Meta{"ui": map[string]any{"resourceUri": reviewUIResourceURI}}
		open.Meta = meta
	}
	server.AddTool(open, mcpToolHandler(stderr, meta, getReview))
	addMCPProjectTool(server, backend, stderr)
	addMCPAppMapTool(server, backend, stderr)
}

// addMCPAppMapTool registers the read-only app map tool, which takes no
// input.
//
// @implements req.appmap.c966f58754f2
func addMCPAppMapTool(server *mcp.Server, backend mcpReviewBackend, stderr io.Writer) {
	appMap := readTool("stele_get_app_map",
		"Get the canonical Stele app map: the screens, flows, components, and gaps of the whole app",
		emptyObjectSchema())
	appMap.OutputSchema = appMapOutputSchema()
	server.AddTool(appMap, mcpToolHandler(stderr, nil,
		func(ctx context.Context, _ *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
			if err := decodeMCPInput(raw, &struct{}{}); err != nil {
				return nil, err
			}
			return backend.GetAppMap(ctx)
		}))
}

// addMCPProjectTool registers the read-only project snapshot tool.
//
// @implements req.projectsnapshot.78eb05e262d2
func addMCPProjectTool(server *mcp.Server, backend mcpReviewBackend, stderr io.Writer) {
	project := readTool("stele_get_project",
		"Get the canonical Stele project snapshot: current specifications and active changes", projectInputSchema())
	project.OutputSchema = projectOutputSchema()
	server.AddTool(project, mcpToolHandler(stderr, nil,
		func(ctx context.Context, _ *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
			var input mcpProjectInput
			if err := decodeMCPInput(raw, &input); err != nil {
				return nil, err
			}
			snapshot, err := backend.GetProject(ctx, input)
			return mcpProjectOutput{Snapshot: snapshot}, err
		}))
}

func addMCPMutationTools(server *mcp.Server, backend mcpReviewBackend, stderr io.Writer) {
	run := mutationTool("stele_run_evidence", "Run exact evidence targets from the displayed snapshot",
		runEvidenceInputSchema())
	run.OutputSchema = reviewOutputSchema()
	server.AddTool(run, mcpToolHandler(stderr, nil,
		func(ctx context.Context, request *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
			var input mcpRunEvidenceInput
			if err := decodeMCPInput(raw, &input); err != nil {
				return nil, err
			}
			progress := func(message string, completed, total float64) {
				if token := request.Params.GetProgressToken(); token != nil {
					_ = request.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
						ProgressToken: token, Message: message, Progress: completed, Total: total,
					})
				}
			}
			snapshot, err := backend.RunEvidence(ctx, input, progress)
			return mcpReviewOutput{Snapshot: snapshot}, err
		}))
	approve := mutationTool("stele_approve_plan", "Approve explicitly named verification-plan entries",
		approvePlanInputSchema())
	approve.OutputSchema = reviewOutputSchema()
	server.AddTool(approve, mcpToolHandler(stderr, nil,
		func(ctx context.Context, _ *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
			var input mcpApprovePlanInput
			if err := decodeMCPInput(raw, &input); err != nil {
				return nil, err
			}
			approved, err := backend.ApprovePlan(ctx, input)
			return mcpReviewOutput{Snapshot: approved.Snapshot}, err
		}))
	record := mutationTool("stele_record_review",
		"Record an explicit human review decision for the displayed phase and scope", recordReviewInputSchema())
	record.OutputSchema = reviewOutputSchema()
	server.AddTool(record, mcpToolHandler(stderr, nil,
		func(ctx context.Context, _ *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
			var input mcpRecordReviewInput
			if err := decodeMCPInput(raw, &input); err != nil {
				return nil, err
			}
			snapshot, err := backend.RecordReview(ctx, input)
			return mcpReviewOutput{Snapshot: snapshot}, err
		}))
	addMCPAdvisoryTool(server, backend, stderr)
	addMCPCoordinationTools(server, backend, stderr)
	addMCPAnnotationTools(server, backend, stderr)
}

// mcpRecordAdvisoryInput is the input of stele_record_advisory.
type mcpRecordAdvisoryInput struct {
	Change   string          `json:"change"`
	Phase    string          `json:"phase"`
	Digest   string          `json:"digest"`
	Advisory json.RawMessage `json:"advisory"`
}

// addMCPAdvisoryTool registers stele_record_advisory, which records an
// agent's advisory for the displayed digest.
//
// @implements req.advisoryreview.e229d28ba99e Record through MCP
func addMCPAdvisoryTool(server *mcp.Server, backend mcpReviewBackend, stderr io.Writer) {
	tool := mutationTool("stele_record_advisory",
		"Record a model-authored advisory of a change's phase for the displayed review digest; it never "+
			"changes a verdict", recordAdvisoryInputSchema())
	tool.OutputSchema = advisoryOutputSchema()
	server.AddTool(tool, mcpToolHandler(stderr, nil,
		func(ctx context.Context, _ *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
			var input mcpRecordAdvisoryInput
			if err := decodeMCPInput(raw, &input); err != nil {
				return nil, err
			}
			return backend.RecordAdvisory(ctx, input)
		}))
}

// RecordAdvisory records an agent's advisory for the displayed digest.
//
// @implements req.advisoryreview.e229d28ba99e
func (backend *diskMCPReviewBackend) RecordAdvisory(
	ctx context.Context, input mcpRecordAdvisoryInput,
) (ReviewAdvisory, error) {
	defer backend.dropKept()
	if input.Digest == "" {
		return ReviewAdvisory{}, errors.New("stele_record_advisory needs the digest of the displayed review")
	}
	return RecordAdvisory(ctx, RecordAdvisoryRequest{
		Root: backend.root, Raw: input.Advisory, Change: input.Change, Phase: input.Phase,
		ExpectedDigest: input.Digest, RequestedBy: AdvisoryRequester{Via: "mcp"},
	})
}

type rawMCPHandler func(context.Context, *mcp.CallToolRequest, json.RawMessage) (any, error)

// mcpToolHandler returns structured content for every result. Diagnostics go
// to standard error only; standard output carries protocol messages.
func mcpToolHandler(stderr io.Writer, meta mcp.Meta, handler rawMCPHandler) mcp.ToolHandler {
	return func(ctx context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		payload, err := handler(ctx, request, request.Params.Arguments)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "stele mcp: %s: %v\n", request.Params.Name, err)
			return mcpErrorResult(err), nil
		}
		// Every payload is a plain struct of strings, numbers, and slices.
		content, _ := json.Marshal(payload)
		return &mcp.CallToolResult{
			Meta: meta, StructuredContent: payload,
			Content: []mcp.Content{&mcp.TextContent{Text: string(content)}},
		}, nil
	}
}

func mcpErrorResult(err error) *mcp.CallToolResult {
	payload := map[string]any{"error": err.Error()}
	var conflict *ReviewConflict
	switch {
	case errors.As(err, &conflict):
		payload["code"] = "stale-snapshot"
		payload["currentDigest"] = conflict.CurrentDigest
	case errors.Is(err, context.Canceled) || errors.Is(err, errRunCancelled):
		payload["code"] = "cancelled"
	case errors.Is(err, errRunInProgress):
		payload["code"] = "run-in-progress"
	}
	var invalid *AdvisoryInvalidError
	if errors.As(err, &invalid) {
		payload["code"] = "invalid-advisory"
		payload["problems"] = invalid.Problems
	}
	return &mcp.CallToolResult{
		IsError: true, StructuredContent: payload,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}

func decodeMCPInput(raw json.RawMessage, output any) error {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(output); err != nil {
		return fmt.Errorf("invalid tool input: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("invalid tool input: trailing data after the JSON object")
	}
	return nil
}

func readTool(name, description string, schema map[string]any) *mcp.Tool {
	return &mcp.Tool{
		Name: name, Title: strings.ReplaceAll(name, "_", " "), Description: description,
		InputSchema: schema, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPointer(false)},
	}
}

func mutationTool(name, description string, schema map[string]any) *mcp.Tool {
	return &mcp.Tool{
		Name: name, Title: strings.ReplaceAll(name, "_", " "), Description: description,
		InputSchema: schema, Annotations: &mcp.ToolAnnotations{OpenWorldHint: boolPointer(false)},
	}
}

func boolPointer(value bool) *bool { return &value }

type writerCloser struct{ io.Writer }

func (writerCloser) Close() error { return nil }

type readerCloser struct{ io.Reader }

func (readerCloser) Close() error { return nil }

// runMCPReviewServer serves structured MCP over the given streams until the
// client disconnects. Renderer hosting is added by embed-review-ui.
func runMCPReviewServer(
	ctx context.Context,
	backend mcpReviewBackend,
	stdin io.Reader,
	stdout, stderr io.Writer,
) error {
	hostCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	server := newMCPReviewServerWithRenderer(hostCtx, backend, stderr, reviewUIFiles)
	return server.Run(hostCtx, &mcp.IOTransport{Reader: readerCloser{stdin}, Writer: writerCloser{stdout}})
}

func mcpCommand(arguments []string, stdin io.Reader, stdout, stderr io.Writer) int {
	set := flag.NewFlagSet("mcp", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	root := set.String("root", "", "project root")
	if err := set.Parse(arguments); err != nil {
		return writeCommandError(stderr, err)
	}
	if len(set.Args()) > 0 {
		return writeCommandError(stderr, fmt.Errorf(
			"mcp does not accept positional arguments: %s",
			strings.Join(set.Args(), " "),
		))
	}
	backend, err := newDiskMCPReviewBackend(*root)
	if err != nil {
		return writeCommandError(stderr, err)
	}
	if err := runMCPReviewServer(context.Background(), backend, stdin, stdout, stderr); err != nil {
		return writeCommandError(stderr, err)
	}
	return 0
}
