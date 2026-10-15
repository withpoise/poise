package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// workspaceRendererDir writes a local renderer build with a full and a
// workspace entry, the workspace manifest, and the given workspace files,
// and returns its directory.
func workspaceRendererDir(t *testing.T, manifest string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{
		"full/index.js": "export function mount() {}\n", "full/stylex.css": "body { margin: 0 }\n",
		"workspace/index.js":   "export function mount(element, options) {}\n",
		"workspace/stylex.css": ".workspace { margin: 0 }\n",
	}
	if manifest != "" {
		all["workspace/manifest.json"] = manifest
	}
	maps.Copy(all, files)
	for name, content := range all {
		writeFixture(t, dir, name, content)
	}
	return dir
}

// startWorkspaceHost starts a workspace host over a project root with a
// local renderer build and returns its page.
func startWorkspaceHost(t *testing.T, backend mcpReviewBackend, root, rendererDir string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(filepath.Join(rendererDir, "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	host, err := startReviewHost(ctx, reviewHostConfig{
		backend: backend, workspace: true, root: root, renderer: os.DirFS(resolved), rendererDir: resolved,
	})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		<-host.done
	})
	return host.workspaceURL()
}

// diskWorkspaceHost starts a workspace host over a fixture project.
func diskWorkspaceHost(t *testing.T, root string) (*diskMCPReviewBackend, string) {
	t.Helper()
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	return backend, startWorkspaceHost(t, backend, backend.root, workspaceRendererDir(t, "", nil))
}

// workspaceErrorCode decodes a workspace error document's code.
func workspaceErrorCode(t *testing.T, body []byte) string {
	t.Helper()
	var document workspaceError
	if err := json.Unmarshal(body, &document); err != nil {
		t.Fatalf("not a workspace error: %s", body)
	}
	return document.Error.Code
}

// freeLoopbackPort is a loopback port nothing listens on right now.
func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port //nolint:forcetypeassert // A TCP listener has a TCP address.
	_ = listener.Close()
	return port
}

// @verifies scn.workspacehost.acc24fce3f2f.integration
func TestOpenServesTheWorkspaceOnAChosenPort(t *testing.T) {
	root := reviewFixture(t)
	dir := workspaceRendererDir(t, "", nil)
	launched, mu := stubOpen(t, nil, nil)
	port := freeLoopbackPort(t)
	run := startOpen(t, "--root", root, "--workspace", "--port", strconv.Itoa(port), "--no-browser",
		"--renderer", dir)
	page := run.url(t)
	prefix := fmt.Sprintf("http://127.0.0.1:%d/", port)
	if !strings.HasPrefix(page, prefix) || len(strings.TrimSuffix(strings.TrimPrefix(page, prefix), "/")) != 64 ||
		!strings.HasSuffix(page, "/") {
		t.Fatalf("URL = %q", page)
	}
	for path, want := range map[string]string{
		"":                     `src="./workspace-boot.js"`,
		"workspace-boot.js":    "mount(document.getElementById('workspace'), { baseUrl:",
		"workspace/index.js":   "export function mount(element, options) {}",
		"workspace/stylex.css": ".workspace",
	} {
		if status, body := hostGet(t, page, path); status != http.StatusOK || !strings.Contains(string(body), want) {
			t.Fatalf("%q: status %d %s", path, status, body)
		}
	}
	if _, body := hostGet(t, page, ""); !strings.Contains(string(body), `href="./workspace/stylex.css"`) {
		t.Fatalf("page = %s", body)
	}
	status, body := hostGet(t, page, "api/session")
	var session workspaceSession
	if status != http.StatusOK || json.Unmarshal(body, &session) != nil || session.Mode != "workspace" ||
		session.Remote || session.Viewer != nil || !slices.Contains(session.Routes, "api/changes") {
		t.Fatalf("session = %d %s", status, body)
	}
	mu.Lock()
	opened := len(*launched)
	mu.Unlock()
	if opened != 0 || !strings.Contains(run.stderr.String(), "serving the project workspace on 127.0.0.1 only") {
		t.Fatalf("opened %d browsers; stderr %q", opened, run.stderr.String())
	}
	if code := run.stop(t); code != 0 {
		t.Fatalf("exit %d", code)
	}
}

// @verifies scn.workspacehost.1ff3381b60bd.unit
func TestOpenRefusesInvalidWorkspaceOptionsBeforeServing(t *testing.T) {
	root := reviewFixture(t)
	dir := workspaceRendererDir(t, "", nil)
	launched, _ := stubOpen(t, fakeRendererFiles(), nil)
	held, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	heldPort := strconv.Itoa(held.Addr().(*net.TCPAddr).Port) //nolint:forcetypeassert // A TCP listener.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"open", "--root", root, "--workspace", "--renderer", dir, "--port", heldPort},
		&stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "listen on the loopback address") {
		t.Fatalf("held port: exit %d stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	listens := countListens(t)
	for _, arguments := range [][]string{
		{"--workspace", "--change", "example"},
		{"--workspace", "--specs"},
		{"--workspace", "--phase", "plan"},
		{"--workspace", "--scenario", evidenceScenarioID},
		{"--workspace", "--port", "0"},
		{"--workspace", "--port", "70000"},
		{"--change", "example", "--port", "-1"},
	} {
		stdout.Reset()
		stderr.Reset()
		code := Run(append([]string{"open", "--root", root, "--renderer", dir}, arguments...), &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "stele: ") {
			t.Fatalf("%v: exit %d stdout %q stderr %q", arguments, code, stdout.String(), stderr.String())
		}
	}
	if *listens != 0 || len(*launched) != 0 {
		t.Fatalf("listened %d times and opened %#v", *listens, *launched)
	}
}

// @verifies scn.workspacehost.78c70eec691d.unit
func TestWorkspaceHostServesALocalRendererAndItsListedAssets(t *testing.T) {
	dir := workspaceRendererDir(t, `{"version":"dev","assets":["assets/chunk.js","assets/icons.svg"]}`,
		map[string]string{
			"workspace/assets/chunk.js": "export const chunk = 1;\n", "workspace/assets/icons.svg": "<svg/>",
			"workspace/assets/other.js": "export const other = 1;\n",
		})
	page := startWorkspaceHost(t, &fakeMCPBackend{snapshot: fakeSnapshot()}, t.TempDir(), dir)
	for path, want := range map[string]string{
		"workspace/index.js": "text/javascript; charset=utf-8", "workspace/stylex.css": "text/css; charset=utf-8",
		"workspace/assets/chunk.js": "text/javascript; charset=utf-8", "workspace/assets/icons.svg": "image/svg+xml",
	} {
		response, body := hostMediaRequest(t, page, path, "")
		if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != want || len(body) == 0 ||
			response.Header.Get("Content-Security-Policy") != reviewHostPolicy {
			t.Fatalf("%s: %d %q", path, response.StatusCode, response.Header)
		}
	}
	for _, path := range []string{
		"workspace/assets/other.js", "workspace/manifest.json", "workspace/missing.js", "full/index.js",
		"workspace/assets/%2e%2e/index.js",
	} {
		if status, body := hostGet(t, page, path); status != http.StatusNotFound ||
			workspaceErrorCode(t, body) != "unavailable" {
			t.Fatalf("%s: status %d %s", path, status, body)
		}
	}
	if status, body := hostPost(t, page, "workspace/index.js", map[string]any{}); status !=
		http.StatusMethodNotAllowed || workspaceErrorCode(t, body) != "method_not_allowed" {
		t.Fatalf("POST renderer file: %d %s", status, body)
	}
	previous := openRendererFiles
	t.Cleanup(func() { openRendererFiles = previous })
	openRendererFiles = fstest.MapFS{"reviewui/dist/workspace/index.js": &fstest.MapFile{Data: []byte("x")}}
	embedded, embeddedDir, err := openRenderer(options{workspace: true})
	if err != nil || embeddedDir != "" {
		t.Fatalf("embedded workspace renderer: %v %q", err, embeddedDir)
	}
	if content, err := fs.ReadFile(embedded, "index.js"); err != nil || string(content) != "x" {
		t.Fatalf("embedded index.js = %q %v", content, err)
	}
}

// unreadableRenderer states files but cannot read them.
type unreadableRenderer struct{ fstest.MapFS }

func (unreadableRenderer) ReadFile(string) ([]byte, error) { return nil, errors.New("unreadable") }

// @verifies scn.workspacehost.5d264dc91f82.unit
func TestOpenRefusesAnUnusableWorkspaceRenderer(t *testing.T) {
	root := reviewFixture(t)
	outside := filepath.Join(t.TempDir(), "secret.js")
	writeFixture(t, filepath.Dir(outside), "secret.js", "secret")
	linked := workspaceRendererDir(t, `{"assets":["assets/link.js"]}`, nil)
	if err := os.MkdirAll(filepath.Join(linked, "workspace", "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(linked, "workspace", "assets", "link.js")); err != nil {
		t.Fatal(err)
	}
	noIndex := workspaceRendererDir(t, "", nil)
	if err := os.Remove(filepath.Join(noIndex, "workspace", "index.js")); err != nil {
		t.Fatal(err)
	}
	noWorkspace := t.TempDir()
	cases := map[string]string{
		noWorkspace: "has no workspace entry",
		noIndex:     "no regular index.js",
		workspaceRendererDir(t, `{"assets":["../secret.js"]}`, nil):       "not an allowed asset",
		workspaceRendererDir(t, `{"assets":["assets/page.html"]}`, nil):   "not an allowed asset",
		workspaceRendererDir(t, `{"assets":["assets/missing.js"]}`, nil):  "no regular assets/missing.js",
		workspaceRendererDir(t, `{`, nil):                                 "unreadable manifest.json",
		linked:                                                            "leaves the renderer directory",
		workspaceRendererDir(t, `{"assets":"assets/chunk.js"}`, nil):      "unreadable manifest.json",
		workspaceRendererDir(t, `{"assets":["assets/.hidden.js"]}`, nil):  "not an allowed asset",
		workspaceRendererDir(t, `{"assets":["assets/sub/deep.js"]}`, nil): "not an allowed asset",
	}
	launched, _ := stubOpen(t, fakeRendererFiles(), nil)
	listens := countListens(t)
	for dir, want := range cases {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"open", "--root", root, "--workspace", "--renderer", dir}, &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), want) {
			t.Fatalf("%s: exit %d stderr %q, want %q", dir, code, stderr.String(), want)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"open", "--root", root, "--workspace"}, &stdout, &stderr); code != 2 ||
		!strings.Contains(stderr.String(), "--renderer DIR") {
		t.Fatalf("embedded renderer without a workspace entry: exit %d %q", code, stderr.String())
	}
	if *listens != 0 || len(*launched) != 0 {
		t.Fatalf("listened %d times and opened %#v", *listens, *launched)
	}
	previous := absolutePath
	t.Cleanup(func() { absolutePath = previous })
	absolutePath = func(string) (string, error) { return "", errors.New("absolute failed") }
	if _, _, err := openRenderer(options{workspace: true, rendererDir: noIndex}); err == nil {
		t.Fatal("an unresolvable renderer directory was accepted")
	}
	handler := newReviewHostHandler(reviewHostConfig{
		workspace: true, backend: &fakeMCPBackend{snapshot: fakeSnapshot()},
		renderer: unreadableRenderer{fstest.MapFS{"index.js": &fstest.MapFile{Data: []byte("x")}}},
	}, "http://127.0.0.1:43210", "secret")
	if response := hostRecorderRequest(handler, http.MethodGet, "workspace/index.js", ""); response.Code !=
		http.StatusServiceUnavailable {
		t.Fatalf("unreadable renderer file status %d", response.Code)
	}
	if err := checkReviewRenderer(reviewHostConfig{workspace: true, renderer: unreadableRenderer{fstest.MapFS{
		"index.js": &fstest.MapFile{}, "stylex.css": &fstest.MapFile{}, "manifest.json": &fstest.MapFile{},
	}}}); err == nil || !strings.Contains(err.Error(), "unreadable manifest.json") {
		t.Fatalf("unreadable manifest: %v", err)
	}
}

// @verifies scn.workspacehost.3f51e841fcee.unit
func TestWorkspaceHostReviewsAndActsOnANamedChange(t *testing.T) {
	root := pendingPlanFixture(t)
	backend, page := diskWorkspaceHost(t, root)
	status, body := hostGet(t, page, "api/snapshot?change=example&phase=plan")
	var shown ReviewSnapshotV1
	if status != http.StatusOK || json.Unmarshal(body, &shown) != nil {
		t.Fatalf("plan snapshot %d %s", status, body)
	}
	want, err := ComposeReviewSnapshot(backend.root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
	})
	if err != nil || shown.Digest != want.Digest {
		t.Fatalf("host digest %s, stele review digest %s (%v)", shown.Digest, want.Digest, err)
	}
	selected := evidenceScenarioID + ".unit"
	status, body = hostPost(t, page, "api/approve", hostAction(shown, map[string]any{
		"evidenceIds": []string{selected}, "reviewer": "Jens",
	}))
	if status != http.StatusOK {
		t.Fatalf("approve %d %s", status, body)
	}
	for _, value := range planEntries(t, root, evidenceScenarioID) {
		approved := value.Approval != nil && value.Approval.Via == viaUI && value.Approval.Approver == "Jens"
		if approved != (value.ID == selected) {
			t.Fatalf("entry %s approval = %#v", value.ID, value.Approval)
		}
	}
	status, body = hostGet(t, page, "api/snapshot?change=example&phase=implementation&scenario="+evidenceScenarioID)
	var implementation ReviewSnapshotV1
	if status != http.StatusOK || json.Unmarshal(body, &implementation) != nil ||
		implementation.Selection.ScenarioID != evidenceScenarioID || implementation.Phase != reviewPhaseImplementation {
		t.Fatalf("implementation snapshot %d %s", status, body)
	}
	writeFixture(t, root, "openspec/specs/demo/spec.md", evidenceSpec)
	status, body = hostGet(t, page, "api/snapshot?specs=1&phase=implementation")
	var specs ReviewSnapshotV1
	if status != http.StatusOK || json.Unmarshal(body, &specs) != nil || specs.Scope.Kind != "specs" {
		t.Fatalf("specifications snapshot %d %s", status, body)
	}

	uiRoot := capturedMediaFixture(t)
	uiBackend, uiPage := diskWorkspaceHost(t, uiRoot)
	status, body = hostGet(t, uiPage, "api/ui?change=checkout&phase=implementation")
	var review UiReviewV1
	if status != http.StatusOK || json.Unmarshal(body, &review) != nil {
		t.Fatalf("UI review %d %s", status, body)
	}
	direct, err := uiBackend.UIReview(context.Background(), mcpReviewInput{
		Phase: reviewPhaseImplementation, Scope: ReviewScope{Kind: "change", ID: "checkout"},
	})
	if err != nil || review.Digest != direct.Digest {
		t.Fatalf("UI review digest %s, want %s (%v)", review.Digest, direct.Digest, err)
	}
	media := reviewMediaRefs(review)[0]
	digest := strings.TrimPrefix(media.Digest, "sha256:")
	if response, content := hostMediaRequest(t, uiPage, "media/"+digest+"?change=checkout", ""); response.StatusCode !=
		http.StatusOK || len(content) == 0 {
		t.Fatalf("media of the named change: %d", response.StatusCode)
	}
	if response, _ := hostMediaRequest(t, uiPage, "media/"+digest+"?change=missing", ""); response.StatusCode !=
		http.StatusNotFound {
		t.Fatalf("media of a missing change: %d", response.StatusCode)
	}
}

// @verifies scn.workspacehost.f43b09a36de5.unit
func TestWorkspaceHostAnswersUnknownAndStaleRequestsHonestly(t *testing.T) {
	root := pendingPlanFixture(t)
	_, page := diskWorkspaceHost(t, root)
	writeFixture(t, root, "openspec/changes/archive/2026-09-01-old/proposal.md", "# Old\n")
	for path, want := range map[string]int{
		"api/snapshot?change=missing&phase=plan":     http.StatusNotFound,
		"api/snapshot?change=../example&phase=plan":  http.StatusNotFound,
		"api/snapshot?change=archive&phase=plan":     http.StatusNotFound,
		"api/snapshot?phase=plan":                    http.StatusNotFound,
		"api/snapshot?change=example&phase=draft":    http.StatusNotFound,
		"api/ui?change=example&phase=implementation": http.StatusNotFound,
		"api/ui?change=missing&phase=implementation": http.StatusNotFound,
		"api/nothing": http.StatusNotFound,
		"api/snapshot?change=example&phase=plan&path=x": http.StatusBadRequest,
		"api/project?capability=missing":                http.StatusBadRequest,
	} {
		status, body := hostGet(t, page, path)
		code := choose(want == http.StatusNotFound, "unavailable", "bad_request")
		if status != want || workspaceErrorCode(t, body) != code {
			t.Fatalf("%s: status %d %s", path, status, body)
		}
	}
	status, body := hostGet(t, page, "api/snapshot?change=example&phase=plan")
	var shown ReviewSnapshotV1
	if status != http.StatusOK || json.Unmarshal(body, &shown) != nil {
		t.Fatalf("plan snapshot %d %s", status, body)
	}
	before, err := os.ReadFile(filepath.Join(root, "openspec/changes/example/linkage-plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	stale := hostAction(shown, map[string]any{
		"evidenceIds": []string{evidenceScenarioID + ".unit"}, "reviewer": "Jens",
		"expectedDigest": "sha256:" + strings.Repeat("0", 64),
	})
	status, body = hostPost(t, page, "api/approve", stale)
	var conflict workspaceError
	if status != http.StatusConflict || json.Unmarshal(body, &conflict) != nil || conflict.Error.Code != "stale" ||
		conflict.CurrentDigest != shown.Digest {
		t.Fatalf("stale approval %d %s", status, body)
	}
	for _, payload := range []map[string]any{
		hostAction(shown, map[string]any{"scope": ReviewScope{Kind: "change", ID: "missing"}}),
		hostAction(shown, map[string]any{"scope": ReviewScope{Kind: "specs", ID: "other"}}),
		hostAction(shown, map[string]any{"unknown": true}),
		hostAction(shown, map[string]any{"evidenceIds": []string{"scn.demo.ffffffffffff.unit"}, "reviewer": "Jens"}),
	} {
		if status, body := hostPost(t, page, "api/approve", payload); status != http.StatusBadRequest ||
			workspaceErrorCode(t, body) != "bad_request" {
			t.Fatalf("%v: status %d %s", payload, status, body)
		}
	}
	after, err := os.ReadFile(filepath.Join(root, "openspec/changes/example/linkage-plan.json"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("a refused request changed the plan (%v)", err)
	}
	for path, method := range map[string]string{"api/approve": http.MethodGet, "api/session": http.MethodPost} {
		var status int
		var body []byte
		if method == http.MethodGet {
			status, body = hostGet(t, page, path)
		} else {
			status, body = hostPost(t, page, path, map[string]any{})
		}
		if status != http.StatusMethodNotAllowed || workspaceErrorCode(t, body) != "method_not_allowed" {
			t.Fatalf("%s %s: status %d %s", method, path, status, body)
		}
	}
	forbidden := strings.Replace(page, "/"+strings.Split(page, "/")[3]+"/", "/wrong/", 1)
	if status, body := hostGet(t, forbidden, "api/session"); status != http.StatusForbidden ||
		workspaceErrorCode(t, body) != "forbidden" {
		t.Fatalf("wrong token: status %d %s", status, body)
	}
}

// @verifies scn.workspacehost.eb0d86cc67a5.unit
func TestWorkspaceHostListsActiveAndArchivedChanges(t *testing.T) {
	root := reviewFixture(t)
	writeFixture(t, root, "openspec/changes/second/tasks.md",
		"## 1. Work\n\n- [x] 1.1 One\n- [x] 1.2 Two\n- [X] 1.3 Three\n- [ ] 1.4 Four\n- [ ] 1.5 Five\n")
	writeFixture(t, root, "openspec/changes/archive/2026-09-01-old/specs/demo/spec.md", "# Demo\n")
	writeFixture(t, root, "openspec/changes/archive/2026-09-20-newer/specs/demo/spec.md", "# Demo\n")
	writeFixture(t, root, "openspec/changes/archive/2026-09-20-newer/specs/other/spec.md", "# Other\n")
	writeFixture(t, root, "openspec/changes/archive/2026-09-20-newer/specs/empty/notes.md", "no spec\n")
	writeFixture(t, root, "openspec/changes/archive/2026-09-20-alpha/proposal.md", "# Alpha\n")
	writeFixture(t, root, "openspec/changes/archive/notes.md", "not a change\n")
	writeFixture(t, root, "openspec/changes/archive/misc/proposal.md", "not a change\n")
	writeFixture(t, root, "openspec/changes/archive/2026-09-21-file", "not a folder\n")
	if err := os.Symlink(filepath.Join(root, "openspec/changes/example"),
		filepath.Join(root, "openspec/changes/archive/2026-09-22-linked")); err != nil {
		t.Fatal(err)
	}
	backend, page := diskWorkspaceHost(t, root)
	status, body := hostGet(t, page, "api/changes")
	var listed workspaceChanges
	if status != http.StatusOK || json.Unmarshal(body, &listed) != nil {
		t.Fatalf("changes %d %s", status, body)
	}
	project, err := backend.GetProject(context.Background(), mcpProjectInput{Outline: true})
	if err != nil {
		t.Fatal(err)
	}
	stages := map[string]string{}
	for _, change := range project.Changes {
		stages[change.ID] = change.Stage
	}
	want := []workspaceActiveChange{
		{ID: "example", Stage: stages["example"], Tasks: ProjectTasks{}},
		{ID: "second", Stage: stages["second"], Tasks: ProjectTasks{Done: 3, Total: 5}},
	}
	if !slices.Equal(listed.Changes, want) || listed.Dirty != project.Repository.Dirty ||
		listed.Revision != project.Revision {
		t.Fatalf("active = %#v, want %#v", listed, want)
	}
	archived := []string{}
	for _, change := range listed.Archived {
		archived = append(archived, change.Date+" "+change.ID+" "+change.ArchivedAs+" "+
			strings.Join(change.Capabilities, ","))
	}
	if !slices.Equal(archived, []string{
		"2026-09-20 alpha 2026-09-20-alpha ", "2026-09-20 newer 2026-09-20-newer demo,other",
		"2026-09-01 old 2026-09-01-old demo",
	}) {
		t.Fatalf("archived = %#v", archived)
	}
	failing := startWorkspaceHost(t, &fakeMCPBackend{snapshot: fakeSnapshot(), err: errors.New("broken")},
		root, workspaceRendererDir(t, "", nil))
	if status, body := hostGet(t, failing, "api/changes"); status != http.StatusBadRequest ||
		workspaceErrorCode(t, body) != "failed" {
		t.Fatalf("failing project: %d %s", status, body)
	}
	if status, _ := hostPost(t, failing, "api/changes", map[string]any{}); status != http.StatusMethodNotAllowed {
		t.Fatalf("POST changes: %d", status)
	}
	if got := archivedChanges(t.TempDir()); len(got) != 0 {
		t.Fatalf("a project without an archive lists %#v", got)
	}
}

func TestWorkspaceRoutesRegisterBehindTheGuards(t *testing.T) {
	root := t.TempDir()
	var received []hostRouteContext
	previous := workspaceHostRoutes
	t.Cleanup(func() { workspaceHostRoutes = previous })
	workspaceHostRoutes = map[string]hostRoute{
		"api/extra": func(ctx hostRouteContext, response http.ResponseWriter, _ *http.Request) {
			received = append(received, ctx)
			writeHostJSON(response, map[string]string{"served": "extra"})
		},
		"api/session": func(hostRouteContext, http.ResponseWriter, *http.Request) {
			t.Error("a registered route replaced a built-in route")
		},
	}
	page := startWorkspaceHost(t, &fakeMCPBackend{snapshot: fakeSnapshot()}, root, workspaceRendererDir(t, "", nil))
	if status, body := hostGet(t, page, "api/extra"); status != http.StatusOK ||
		!strings.Contains(string(body), "extra") {
		t.Fatalf("registered route: %d %s", status, body)
	}
	if len(received) != 1 || received[0].Root != root || received[0].Actor != (hostActor{Via: localReviewVia}) ||
		received[0].Backend == nil {
		t.Fatalf("route context = %#v", received)
	}
	status, body := hostGet(t, page, "api/session")
	var session workspaceSession
	if status != http.StatusOK || json.Unmarshal(body, &session) != nil ||
		!slices.Equal(session.Routes, []string{
			"api/approvals", "api/approve", "api/changes", "api/diff", "api/extra", "api/history", "api/media",
			"api/plans", "api/plans/open", "api/plans/remove", "api/project", "api/record", "api/run", "api/session",
			"api/snapshot", "api/source", "api/ui", "media",
		}) {
		t.Fatalf("session = %d %s", status, body)
	}
	forbidden := strings.Replace(page, "/"+strings.Split(page, "/")[3]+"/", "/wrong/", 1)
	if status, _ := hostGet(t, forbidden, "api/extra"); status != http.StatusForbidden || len(received) != 1 {
		t.Fatalf("unauthorized registered route: %d, %d calls", status, len(received))
	}
	local := hostActor{Via: localReviewVia}
	if reviewer, _, err := local.personFor(root, "Jens"); err != nil || reviewer != "Jens" {
		t.Fatalf("local reviewer %q %v", reviewer, err)
	}
	remote := hostActor{
		Reviewer: "jensvansteen", Email: "jens@example.com", Login: "jens@example.com", Via: "remote-review",
	}
	for _, requested := range []string{"", " jensvansteen "} {
		if reviewer, email, err := remote.personFor(root, requested); err != nil || reviewer != "jensvansteen" ||
			email != "jens@example.com" {
			t.Fatalf("remote reviewer for %q: %q %q %v", requested, reviewer, email, err)
		}
	}
	if _, _, err := remote.personFor(root, "someone"); err == nil {
		t.Fatal("a remote request decided as another reviewer")
	}
}

func TestWorkspaceHostServesStoredInventoryMediaOfANamedChange(t *testing.T) {
	fake := newFakeS3(t)
	root := storedUIFixture(t, fake, artifactUploadManual, true)
	if code, _, _ := runUI(t, root, "capture", "--change", "checkout"); code != 1 {
		t.Fatal("capture failed to run")
	}
	_, page := diskWorkspaceHost(t, root)
	baseline := storedCaptureMedia(t, root, "expected")
	for name, content := range map[string]string{
		"thumbnail": string(pngBytes(390, 844, 7)), "baseline": readTestFile(t, root, baseline.Ref),
		"design": readTestFile(t, root, uiDesignPath),
	} {
		digest := uiContentDigest([]byte(content))
		hex := strings.TrimPrefix(digest, "sha256:")
		response, body := hostMediaRequest(t, page, "media/"+hex+"?change=checkout", "")
		if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/png" ||
			string(body) != content {
			t.Fatalf("%s = %d %q", name, response.StatusCode, response.Header)
		}
		status, answer := hostGet(t, page, "api/media/"+hex+"?change=checkout")
		var media reviewMediaStatus
		if status != http.StatusOK || json.Unmarshal(answer, &media) != nil || media.Source != "local" {
			t.Fatalf("%s status = %d %s", name, status, answer)
		}
		for _, other := range []string{"?change=missing", "?specs=1", ""} {
			if status, _ := hostGet(t, page, "api/media/"+hex+other); status != http.StatusNotFound {
				t.Fatalf("%s outside its change (%q): %d", name, other, status)
			}
		}
	}
	if len(fake.requests()) != 0 {
		t.Fatalf("local media reached storage: %v", fake.requests())
	}
}

// @verifies scn.planapproval.55bbaa2234cf.unit
func TestHostsServeTheApprovalAudit(t *testing.T) {
	root := threeEntryPlan(t)
	stubApprovalEnvironment(t, false, "")
	if code, _, stderr := runApprove(t, root, "--change", "example", "--all", "--expect-digest",
		planDigest(t, root), "--level", "unit"); code != 0 {
		t.Fatalf("approve = %d, %q", code, stderr)
	}
	_, want, _ := runApprovals(t, root, "--change", "example", "--json")
	_, page := diskWorkspaceHost(t, root)
	status, body := hostGet(t, page, "api/approvals?change=example")
	if status != http.StatusOK || string(body) != want {
		t.Fatalf("workspace audit = %d %s, want %s", status, body, want)
	}
	scoped := hostRecorderRequest(archiveHostHandler(t, root, "example"), http.MethodGet, "api/approvals", "")
	if scoped.Code != http.StatusOK || scoped.Body.String() != want {
		t.Fatalf("scoped audit = %d %s", scoped.Code, scoped.Body.String())
	}
	status, body = hostGet(t, page, "api/session")
	if status != http.StatusOK || !strings.Contains(string(body), `"api/approvals"`) {
		t.Fatalf("session = %d %s", status, body)
	}
	for path, code := range map[string]int{
		"api/approvals?change=absent": http.StatusNotFound,
		"api/approvals?specs=1":       http.StatusNotFound,
	} {
		if status, body := hostGet(t, page, path); status != code || workspaceErrorCode(t, body) != "unavailable" {
			t.Fatalf("%s = %d %s", path, status, body)
		}
	}
	if response := hostRecorderRequest(archiveHostHandler(t, root, "example"), http.MethodPost, "api/approvals",
		"{}"); response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("post = %d", response.Code)
	}
	unrooted := newReviewHostHandler(reviewHostConfig{
		backend: &spyBackend{mcpReviewBackend: &fakeMCPBackend{}}, scope: ReviewScope{Kind: "change", ID: "example"},
		renderer: fullReviewRenderer(fakeRendererFiles()),
	}, "http://127.0.0.1:43210", "secret")
	if response := hostRecorderRequest(unrooted, http.MethodGet, "api/approvals", ""); response.Code !=
		http.StatusNotFound {
		t.Fatalf("unrooted = %d", response.Code)
	}
}

// @verifies scn.agentevents.6d27ba9cdda4.unit
func TestTheSessionReportsTheStartDefault(t *testing.T) {
	for config, want := range map[string]*workspaceAgents{
		`{"schemaVersion":1,"adapter":"openspec","agents":{"onPlanApproved":"start"}}`:  {OnPlanApproved: "start"},
		`{"schemaVersion":1,"adapter":"openspec"}`:                                      {OnPlanApproved: "ask"},
		`{"schemaVersion":1,"adapter":"openspec","agents":{"onPlanApproved":"always"}}`: nil,
		`{ not json`: nil,
	} {
		root := threeEntryPlan(t)
		handler := advisoryWorkspaceHandler(t, root)
		// The host started with a valid configuration; the session reads it again.
		writeFixture(t, root, "stele.config.json", config)
		var session workspaceSession
		response := hostRecorderRequest(handler, http.MethodGet, "api/session", "")
		if response.Code != http.StatusOK || !decodeJSONString(response.Body.String(), &session) ||
			!reflect.DeepEqual(session.Agents, want) {
			t.Errorf("%s: %d %s", config, response.Code, response.Body.String())
		}
	}
}
