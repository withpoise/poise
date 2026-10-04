package stele

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fakeMCPBackend struct {
	snapshot ReviewSnapshotV1
	err      error
}

func (backend *fakeMCPBackend) ListReviews(context.Context) ([]mcpReviewSummary, error) {
	if backend.err != nil {
		return nil, backend.err
	}
	return []mcpReviewSummary{{Scope: backend.snapshot.Scope, Phases: []mcpPhaseSummary{{
		Phase: reviewPhaseImplementation, Digest: backend.snapshot.Digest, Status: backend.snapshot.Status,
	}}}}, nil
}

func (backend *fakeMCPBackend) GetReview(context.Context, mcpReviewInput) (ReviewSnapshotV1, error) {
	if backend.err != nil {
		return ReviewSnapshotV1{}, backend.err
	}
	return backend.snapshot, nil
}

func (backend *fakeMCPBackend) GetProject(context.Context, mcpProjectInput) (ProjectSnapshotV1, error) {
	if backend.err != nil {
		return ProjectSnapshotV1{}, backend.err
	}
	return ProjectSnapshotV1{SchemaVersion: 1, Digest: backend.snapshot.Digest}, nil
}

func (backend *fakeMCPBackend) GetAppMap(context.Context) (ProjectAppMapV1, error) {
	if backend.err != nil {
		return ProjectAppMapV1{}, backend.err
	}
	return ProjectAppMapV1{SchemaVersion: 1, Digest: backend.snapshot.Digest}, nil
}

func (backend *fakeMCPBackend) RunEvidence(_ context.Context, _ mcpRunEvidenceInput,
	progress func(string, float64, float64),
) (ReviewSnapshotV1, error) {
	if backend.err != nil {
		return ReviewSnapshotV1{}, backend.err
	}
	progress("started", 0, 1)
	progress("finished", 1, 1)
	return backend.snapshot, nil
}

func (backend *fakeMCPBackend) ApprovePlan(context.Context, mcpApprovePlanInput) (mcpApprovedPlan, error) {
	if backend.err != nil {
		return mcpApprovedPlan{}, backend.err
	}
	return mcpApprovedPlan{Snapshot: backend.snapshot}, nil
}

func (backend *fakeMCPBackend) RecordReview(context.Context, mcpRecordReviewInput) (ReviewSnapshotV1, error) {
	if backend.err != nil {
		return ReviewSnapshotV1{}, backend.err
	}
	return backend.snapshot, nil
}

func (backend *fakeMCPBackend) RecordAdvisory(context.Context, mcpRecordAdvisoryInput) (ReviewAdvisory, error) {
	if backend.err != nil {
		return ReviewAdvisory{}, backend.err
	}
	return ReviewAdvisory{State: advisoryStateCurrent}, nil
}

func fakeSnapshot() ReviewSnapshotV1 {
	return ReviewSnapshotV1{
		SchemaVersion: 1, Phase: reviewPhaseImplementation, Scope: ReviewScope{Kind: "change", ID: "checkout"},
		Digest:         "sha256:" + strings.Repeat("a", 64),
		Implementation: &ReviewImplementation{Specifications: []ReviewSpecification{}},
		Attention:      []ReviewAttentionItem{}, Actions: []ReviewAction{},
	}
}

// @verifies scn.mcpreview.0f542a974775.integration
func TestMCPRendererRegistrationAndResourceFailures(t *testing.T) {
	previous := makeFullReviewOpener
	makeFullReviewOpener = func(_ context.Context, _ fs.FS) fullReviewOpener {
		return func(ctx context.Context, backend mcpReviewBackend, input mcpOpenFullInput) (mcpOpenFullOutput, error) {
			snapshot, err := currentFullReview(ctx, backend, input)
			if err != nil {
				return mcpOpenFullOutput{}, err
			}
			return mcpOpenFullOutput{
				URL: "http://127.0.0.1:1/", Phase: snapshot.Phase,
				Scope: snapshot.Scope, Selection: snapshot.Selection, Revision: snapshot.Revision,
				Digest: snapshot.Digest,
			}, nil
		}
	}
	t.Cleanup(func() { makeFullReviewOpener = previous })
	snapshot := fakeSnapshot()
	backend := &fakeMCPBackend{snapshot: snapshot}
	for _, test := range []struct {
		name     string
		renderer fs.FS
		readOK   bool
	}{
		{name: "available", renderer: fstest.MapFS{
			"reviewui/dist/mcp/index.html": &fstest.MapFile{Data: []byte("Stele UI")},
		}, readOK: true},
		{name: "missing resource", renderer: fstest.MapFS{}, readOK: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			clientReader, serverWriter := io.Pipe()
			serverReader, clientWriter := io.Pipe()
			ctx, cancel := context.WithCancel(context.Background())
			server := newMCPReviewServerWithRenderer(ctx, backend, io.Discard, test.renderer)
			done := make(chan error, 1)
			go func() {
				done <- server.Run(ctx, &mcp.IOTransport{
					Reader: readerCloser{serverReader}, Writer: writerCloser{serverWriter},
				})
			}()
			client := mcp.NewClient(&mcp.Implementation{Name: "stele-test", Version: "1"}, nil)
			session, err := client.Connect(ctx, &mcp.IOTransport{
				Reader: readerCloser{clientReader}, Writer: writerCloser{clientWriter},
			}, nil)
			if err != nil {
				cancel()
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = session.Close()
				cancel()
				_ = clientWriter.Close()
				select {
				case <-done:
				case <-time.After(2 * time.Second):
					t.Error("MCP server did not stop")
				}
			})
			resources, err := session.ListResources(ctx, nil)
			if err != nil || len(resources.Resources) != 1 {
				t.Fatalf("resources = %#v, %v", resources, err)
			}
			resource, readErr := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: reviewUIResourceURI})
			if test.readOK && (readErr != nil || resource.Contents[0].Text != "Stele UI") {
				t.Fatalf("resource = %#v, %v", resource, readErr)
			}
			if !test.readOK && readErr == nil {
				t.Fatal("missing renderer resource unexpectedly read")
			}
			tools := listMCPTools(t, session)
			if tools["stele_open_review"].Meta == nil || tools["stele_open_full_review"] == nil {
				t.Fatalf("renderer tool metadata missing: %#v", tools)
			}
			opened := callMCPTool(t, session, "stele_open_full_review", map[string]any{
				"phase": snapshot.Phase, "scope": snapshot.Scope, "digest": snapshot.Digest,
			})
			if opened.IsError {
				t.Fatalf("open full review = %#v", opened)
			}
			invalid := callMCPTool(t, session, "stele_open_full_review", map[string]any{"digest": 7})
			if !invalid.IsError {
				t.Fatalf("invalid input unexpectedly opened: %#v", invalid)
			}
		})
	}
	_ = newMCPReviewServer(backend, io.Discard)
}

func connectMCPOverPipes(t *testing.T, backend mcpReviewBackend, stderr io.Writer) *mcp.ClientSession {
	return connectMCPOverPipesWithOptions(t, backend, stderr, nil)
}

// recordedStream records everything the server writes to a stream.
type recordedStream struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (stream *recordedStream) Write(content []byte) (int, error) {
	stream.mu.Lock()
	defer stream.mu.Unlock()
	return stream.buffer.Write(content)
}

func (stream *recordedStream) String() string {
	stream.mu.Lock()
	defer stream.mu.Unlock()
	return stream.buffer.String()
}

func connectMCPOverPipesWithOptions(t *testing.T, backend mcpReviewBackend,
	stderr io.Writer, options *mcp.ClientOptions,
) *mcp.ClientSession {
	session, _ := connectRecordedMCP(t, backend, stderr, options)
	return session
}

// connectRecordedMCP connects a client to an in-process server and also
// returns a copy of every byte the server wrote to standard output.
func connectRecordedMCP(t *testing.T, backend mcpReviewBackend,
	stderr io.Writer, options *mcp.ClientOptions,
) (*mcp.ClientSession, *recordedStream) {
	t.Helper()
	clientReader, serverWriter := io.Pipe()
	serverReader, clientWriter := io.Pipe()
	recorded := &recordedStream{}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		done <- runMCPReviewServer(ctx, backend, serverReader, io.MultiWriter(serverWriter, recorded), stderr)
	}()
	client := mcp.NewClient(&mcp.Implementation{Name: "stele-test", Version: "1"}, options)
	session, err := client.Connect(ctx, &mcp.IOTransport{Reader: clientReader, Writer: clientWriter}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		_ = clientWriter.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("MCP server did not stop")
		}
	})
	return session, recorded
}

func callMCPTool(t *testing.T, session *mcp.ClientSession, name string, arguments any) *mcp.CallToolResult {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func mcpResultSnapshot(result *mcp.CallToolResult) (ReviewSnapshotV1, error) {
	content, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return ReviewSnapshotV1{}, err
	}
	var output mcpReviewOutput
	if err := json.Unmarshal(content, &output); err != nil {
		return ReviewSnapshotV1{}, err
	}
	return output.Snapshot, nil
}

func mcpStructured(t *testing.T, result *mcp.CallToolResult, output any) {
	t.Helper()
	content, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(content, output); err != nil {
		t.Fatal(err)
	}
}

func listMCPTools(t *testing.T, session *mcp.ClientSession) map[string]*mcp.Tool {
	t.Helper()
	tools := make(map[string]*mcp.Tool)
	for tool, err := range session.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		tools[tool.Name] = tool
	}
	return tools
}

func TestMCPRunForwardsSDKProgressNotifications(t *testing.T) {
	progress := make(chan *mcp.ProgressNotificationParams, 2)
	clientOptions := &mcp.ClientOptions{ProgressNotificationHandler: func(_ context.Context,
		request *mcp.ProgressNotificationClientRequest,
	) {
		progress <- request.Params
	}}
	snapshot := fakeSnapshot()
	session := connectMCPOverPipesWithOptions(t, &fakeMCPBackend{snapshot: snapshot}, io.Discard, clientOptions)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Meta: mcp.Meta{"progressToken": "run-1"}, Name: "stele_run_evidence",
		Arguments: map[string]any{
			"scope": snapshot.Scope, "evidenceIds": []string{"ev"},
			"targets":        []map[string]any{{"path": "tests/ev.test.mts", "selector": "ev"}},
			"expectedDigest": snapshot.Digest,
		},
	})
	if err != nil || result.IsError {
		t.Fatalf("run = %#v, %v", result, err)
	}
	for index, want := range []float64{0, 1} {
		select {
		case notification := <-progress:
			if notification.ProgressToken != "run-1" || notification.Progress != want {
				t.Fatalf("progress %d = %#v", index, notification)
			}
		case <-time.After(time.Second):
			t.Fatalf("missing progress notification %d", index)
		}
	}
}

// @verifies scn.mcpreview.b0a2b22b2bf3.integration
func TestMCPClientDiscoversStableToolsAndReadsAScenarioReview(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	session := connectMCPOverPipes(t, backend, io.Discard)
	if initialized := session.InitializeResult(); initialized == nil || initialized.ServerInfo.Name != "stele" {
		t.Fatalf("initialize result = %#v", initialized)
	}
	tools := listMCPTools(t, session)
	names := make([]string, 0, len(tools))
	for name := range tools {
		names = append(names, name)
	}
	slices.Sort(names)
	want := slices.Clone(mcpReviewToolNames)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %q", names)
	}
	again := listMCPTools(t, session)
	for name, tool := range tools {
		first, _ := json.Marshal(tool.InputSchema)
		second, _ := json.Marshal(again[name].InputSchema)
		if !bytes.Equal(first, second) || !strings.Contains(string(first), `"additionalProperties":false`) {
			t.Fatalf("%s schema is not stable and closed: %s", name, first)
		}
	}
	scope := ReviewScope{Kind: "change", ID: "example"}
	selection := ReviewSelection{ScenarioID: evidenceScenarioID}
	result := callMCPTool(t, session, "stele_get_review", reviewToolArguments(scope, selection))
	snapshot := toolSnapshot(t, result)
	direct, err := changeReview(root, selection)
	if err != nil {
		t.Fatal(err)
	}
	directJSON, _ := CanonicalReviewJSON(direct)
	toolJSON, _ := CanonicalReviewJSON(snapshot)
	if !bytes.Equal(directJSON, toolJSON) || snapshot.Selection != selection {
		t.Fatalf("tool snapshot differs from the canonical composer:\n%s\n%s", toolJSON, directJSON)
	}
	if result.Meta != nil {
		t.Fatalf("data tool carried UI metadata: %#v", result.Meta)
	}
}

// @verifies scn.mcpreview.8ffc69d75a41.integration
func TestMCPClientWithoutAppsSupportUsesEveryActionThroughTools(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	session := connectMCPOverPipesWithOptions(t, backend, io.Discard, nil)
	scope := ReviewScope{Kind: "change", ID: "example"}
	arguments := reviewToolArguments(scope, ReviewSelection{})
	opened := toolSnapshot(t, callMCPTool(t, session, "stele_open_review", arguments))
	fetched := toolSnapshot(t, callMCPTool(t, session, "stele_get_review", arguments))
	if !reflect.DeepEqual(opened, fetched) {
		t.Fatal("the open and get tools returned different snapshots")
	}
	kinds := make([]string, 0, len(fetched.Actions))
	for _, action := range fetched.Actions {
		kinds = append(kinds, action.Kind)
	}
	if !slices.Equal(kinds, []string{"run", "approve-plan", "record-review"}) {
		t.Fatalf("offered actions = %q", kinds)
	}
	run := fetched.Actions[0]
	afterRun := toolSnapshot(t, callMCPTool(t, session, "stele_run_evidence", map[string]any{
		"scope": scope, "evidenceIds": run.EvidenceIDs, "targets": run.Targets, "expectedDigest": fetched.Digest,
	}))
	approved := toolSnapshot(t, callMCPTool(t, session, "stele_approve_plan", map[string]any{
		"scope": scope, "evidenceIds": fetched.Actions[1].EvidenceIDs, "reviewer": "Jens",
		"expectedDigest": afterRun.Digest,
	}))
	recorded := toolSnapshot(t, callMCPTool(t, session, "stele_record_review", map[string]any{
		"scope": scope, "reviewer": "Jens", "decision": "approved", "expectedDigest": approved.Digest,
	}))
	if approved.Status.PlanApproval != "approved" || recorded.HumanReview.Status != "approved" ||
		approved.Digest == "" {
		t.Fatalf("plan=%q review=%q", approved.Status.PlanApproval, recorded.HumanReview.Status)
	}
}

// @verifies scn.mcpreview.263fea079ca4.integration
func TestMCPProgressAndDiagnosticsKeepStandardOutputFramed(t *testing.T) {
	var stderr recordedStream
	progress := make(chan struct{}, 4)
	options := &mcp.ClientOptions{ProgressNotificationHandler: func(context.Context,
		*mcp.ProgressNotificationClientRequest,
	) {
		progress <- struct{}{}
	}}
	snapshot := fakeSnapshot()
	session, stdout := connectRecordedMCP(t, &fakeMCPBackend{snapshot: snapshot}, &stderr, options)
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Meta: mcp.Meta{"progressToken": "framed"}, Name: "stele_run_evidence",
		Arguments: map[string]any{
			"scope": snapshot.Scope, "evidenceIds": []string{"ev"},
			"targets":        []map[string]any{{"path": "tests/ev.test.mts", "selector": "ev"}},
			"expectedDigest": snapshot.Digest,
		},
	})
	if err != nil || result.IsError {
		t.Fatalf("run = %#v, %v", result, err)
	}
	for range 2 {
		<-progress
	}
	bad := callMCPTool(t, session, "stele_get_review", map[string]any{
		"scope": map[string]any{"kind": "change", "id": "checkout"}, "root": "/outside",
	})
	if !bad.IsError || !strings.Contains(stderr.String(), `stele mcp: stele_get_review: invalid tool input`) {
		t.Fatalf("bad=%#v stderr=%q", bad, stderr.String())
	}
	if len(listMCPTools(t, session)) != len(mcpReviewToolNames) {
		t.Fatal("the protocol stream broke after a diagnostic")
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	notifications := 0
	for _, line := range lines {
		var message struct {
			JSONRPC string `json:"jsonrpc"`
			Method  string `json:"method"`
		}
		if err := json.Unmarshal([]byte(line), &message); err != nil || message.JSONRPC != "2.0" {
			t.Fatalf("standard output line is not an MCP message: %q", line)
		}
		if message.Method == "notifications/progress" {
			notifications++
		}
	}
	if notifications != 2 || strings.Contains(stdout.String(), "stele mcp:") {
		t.Fatalf("progress notifications = %d; stdout:\n%s", notifications, stdout.String())
	}
	scanner := bufio.NewScanner(strings.NewReader(stderr.String()))
	for scanner.Scan() {
		if json.Valid(scanner.Bytes()) {
			t.Fatalf("protocol traffic reached standard error: %q", scanner.Text())
		}
	}
}

// @verifies scn.mcpreview.8ffc69d75a41.integration
// @verifies scn.mcpreview.f84c1dd59d4a.integration
func TestMCPStructuredBuildKeepsEveryTool(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	session := connectMCPOverPipesWithOptions(t, backend, io.Discard, nil)
	resources, err := session.ListResources(context.Background(), nil)
	if err != nil || len(resources.Resources) != 0 {
		t.Fatalf("renderer-free resources = %#v, %v", resources, err)
	}
	for _, tool := range listMCPTools(t, session) {
		if tool.Meta != nil {
			t.Fatalf("%s advertises UI metadata without a renderer: %#v", tool.Name, tool.Meta)
		}
	}
	scope := ReviewScope{Kind: "change", ID: "example"}
	opened := callMCPTool(t, session, "stele_open_review", reviewToolArguments(scope, ReviewSelection{}))
	snapshot := toolSnapshot(t, opened)
	if opened.Meta != nil {
		t.Fatalf("open review metadata = %#v", opened.Meta)
	}
	var list mcpListReviewsOutput
	mcpStructured(t, callMCPTool(t, session, "stele_list_reviews", map[string]any{}), &list)
	if len(list.Reviews) != 1 || len(list.Reviews[0].Phases) != 2 {
		t.Fatalf("list = %#v", list)
	}
	approved := toolSnapshot(t, callMCPTool(t, session, "stele_approve_plan", map[string]any{
		"scope": scope, "evidenceIds": []string{otherScenarioID + ".unit"}, "reviewer": "Jens",
		"expectedDigest": snapshot.Digest,
	}))
	recorded := toolSnapshot(t, callMCPTool(t, session, "stele_record_review", map[string]any{
		"scope": scope, "reviewer": "Jens", "decision": "changes-requested", "note": "Add the e2e test.",
		"expectedDigest": approved.Digest,
	}))
	if approved.Status.PlanApproval != "approved" || recorded.HumanReview.Status != "changes-requested" {
		t.Fatalf("mutations without a renderer: plan=%q review=%q", approved.Status.PlanApproval,
			recorded.HumanReview.Status)
	}
}

// @verifies scn.projectsnapshot.0cf15a00bb1b.integration
func TestMCPClientFetchesTheProjectSnapshot(t *testing.T) {
	root := bookFixture(t)
	before, err := ComputeInputDigest(root)
	if err != nil {
		t.Fatal(err)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	session := connectMCPOverPipes(t, backend, io.Discard)
	tool, listed := listMCPTools(t, session)["stele_get_project"]
	if !listed || tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
		t.Fatalf("project tool = %#v", tool)
	}
	var output mcpProjectOutput
	mcpStructured(t, callMCPTool(t, session, "stele_get_project", map[string]any{}), &output)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"project", "--root", root}, &stdout, &stderr); code != 0 {
		t.Fatalf("stele project = %d %q", code, stderr.String())
	}
	toolJSON, err := CanonicalProjectJSON(output.Snapshot)
	if err != nil || string(toolJSON) != stdout.String() {
		t.Fatalf("tool snapshot differs from stele project: %v\n%s\n%s", err, toolJSON, stdout.String())
	}
	unknown := callMCPTool(t, session, "stele_get_project", map[string]any{"capabilities": []string{"missing"}})
	if !unknown.IsError || !strings.Contains(mcpResultText(t, unknown), `"missing"`) {
		t.Fatalf("unknown capability result = %#v", unknown)
	}
	after, err := ComputeInputDigest(root)
	if err != nil || after != before {
		t.Fatalf("the project changed: %s -> %s (%v)", before, after, err)
	}
	if _, err := os.Stat(filepath.Join(root, defaultReviewRecordPath)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the read-only tool wrote a review record: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := backend.GetProject(cancelled, mcpProjectInput{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled project = %v", err)
	}
}

// @verifies scn.appmap.2e9bf39eaf9c.integration
func TestMCPClientFetchesTheAppMap(t *testing.T) {
	root := copyAppMapFixture(t)
	before := appMapTreeDigest(t, root)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	session := connectMCPOverPipes(t, backend, io.Discard)
	tool, listed := listMCPTools(t, session)["stele_get_app_map"]
	if !listed || tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
		t.Fatalf("app map tool = %#v", tool)
	}
	var output ProjectAppMapV1
	mcpStructured(t, callMCPTool(t, session, "stele_get_app_map", map[string]any{}), &output)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"ui", "map", "--json", "--root", root}, &stdout, &stderr); code != 0 {
		t.Fatalf("stele ui map = %d %q", code, stderr.String())
	}
	toolJSON, err := CanonicalAppMapJSON(output)
	if err != nil || string(toolJSON) != stdout.String() || output.Counts.Flows != 20 {
		t.Fatalf("tool map differs from stele ui map --json: %v\n%s\n%s", err, toolJSON, stdout.String())
	}
	rejected := callMCPTool(t, session, "stele_get_app_map", map[string]any{"change": "accessible-rides"})
	if !rejected.IsError || !strings.Contains(mcpResultText(t, rejected), `"change"`) {
		t.Fatalf("an input field was accepted: %#v", rejected)
	}
	if after := appMapTreeDigest(t, root); after != before {
		t.Fatal("the read-only tool changed a file of the project")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := backend.GetAppMap(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled app map = %v", err)
	}
	failing := connectMCPOverPipes(t, &fakeMCPBackend{err: errors.New("no map")}, io.Discard)
	if result := callMCPTool(t, failing, "stele_get_app_map", map[string]any{}); !result.IsError {
		t.Fatalf("a failing backend answered %#v", result)
	}
}
