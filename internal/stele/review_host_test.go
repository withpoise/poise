package stele

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// fakeRendererFiles are embedded renderer files with a full review entry.
func fakeRendererFiles() fstest.MapFS {
	return fstest.MapFS{
		"reviewui/dist/full/index.js":   &fstest.MapFile{Data: []byte("export function mount() {}\n")},
		"reviewui/dist/full/stylex.css": &fstest.MapFile{Data: []byte("body { margin: 0 }\n")},
	}
}

// syncBuffer is a writer that a running command and a test share.
type syncBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (buffer *syncBuffer) Write(content []byte) (int, error) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.buffer.Write(content)
}

func (buffer *syncBuffer) String() string {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.buffer.String()
}

// openRun is one `stele open` running in process.
type openRun struct {
	stdout, stderr *syncBuffer
	interrupt      context.CancelFunc
	code           chan int
}

// stubOpen replaces the renderer, the signal context, and the browser of
// `stele open` and returns the URLs the browser was asked to open.
func stubOpen(t *testing.T, renderer fs.FS, launch func(string) error) (*[]string, *sync.Mutex) {
	t.Helper()
	previousRenderer, previousSignal, previousLaunch := openRendererFiles, openSignalContext, launchBrowser
	t.Cleanup(func() {
		openRendererFiles, openSignalContext, launchBrowser = previousRenderer, previousSignal, previousLaunch
	})
	openRendererFiles = renderer
	launched, mu := &[]string{}, &sync.Mutex{}
	launchBrowser = func(address string) error {
		mu.Lock()
		*launched = append(*launched, address)
		mu.Unlock()
		if launch != nil {
			return launch(address)
		}
		return nil
	}
	return launched, mu
}

// startOpen runs `stele open` with an interrupt the test controls.
func startOpen(t *testing.T, arguments ...string) *openRun {
	t.Helper()
	ctx, interrupt := context.WithCancel(context.Background())
	openSignalContext = func() (context.Context, context.CancelFunc) { return ctx, func() {} }
	run := &openRun{stdout: &syncBuffer{}, stderr: &syncBuffer{}, interrupt: interrupt, code: make(chan int, 1)}
	go func() { run.code <- Run(append([]string{"open"}, arguments...), run.stdout, run.stderr) }()
	t.Cleanup(interrupt)
	return run
}

// url waits for the printed URL.
func (run *openRun) url(t *testing.T) string {
	t.Helper()
	for range 1000 {
		if line, _, found := strings.Cut(run.stdout.String(), "\n"); found {
			return line
		}
		select {
		case code := <-run.code:
			t.Fatalf("stele open exited %d before serving: %s", code, run.stderr.String())
		case <-time.After(10 * time.Millisecond):
		}
	}
	t.Fatalf("stele open printed no URL: %s", run.stderr.String())
	return ""
}

// stop interrupts the command and returns its exit code.
func (run *openRun) stop(t *testing.T) int {
	t.Helper()
	run.interrupt()
	return run.wait(t)
}

func (run *openRun) wait(t *testing.T) int {
	t.Helper()
	select {
	case code := <-run.code:
		return code
	case <-time.After(20 * time.Second):
		t.Fatal("stele open did not stop")
		return -1
	}
}

// hostEndpoint resolves a host path against a page URL.
func hostEndpoint(t *testing.T, page, path string) string {
	t.Helper()
	address, err := url.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	relative, err := url.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	return address.ResolveReference(relative).String()
}

func hostOrigin(t *testing.T, page string) string {
	t.Helper()
	address, err := url.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	return address.Scheme + "://" + address.Host
}

var hostClient = &http.Client{Timeout: 60 * time.Second}

// hostGet fetches a host path and returns its status and body.
func hostGet(t *testing.T, page, path string) (int, []byte) {
	t.Helper()
	response, err := hostClient.Get(hostEndpoint(t, page, path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, body
}

// hostSnapshot fetches a phase's snapshot from the host.
func hostSnapshot(t *testing.T, page, phase string) ReviewSnapshotV1 {
	t.Helper()
	status, body := hostGet(t, page, "api/snapshot?phase="+phase)
	if status != http.StatusOK {
		t.Fatalf("snapshot status %d: %s", status, body)
	}
	var snapshot ReviewSnapshotV1
	if err := json.Unmarshal(body, &snapshot); err != nil {
		t.Fatal(err)
	}
	return snapshot
}

// hostPost sends a same-origin JSON action, as the renderer does.
func hostPost(t *testing.T, page, path string, payload any) (int, []byte) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, hostEndpoint(t, page, path), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", hostOrigin(t, page))
	request.Header.Set("Content-Type", "application/json")
	response, err := hostClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, content
}

func hostAction(snapshot ReviewSnapshotV1, fields map[string]any) map[string]any {
	action := map[string]any{
		"phase": snapshot.Phase, "scope": snapshot.Scope, "selection": snapshot.Selection,
		"expectedDigest": snapshot.Digest,
	}
	maps.Copy(action, fields)
	return action
}

// @verifies scn.reviewhost.ed442b41c924.integration
func TestOpenServesTheSelectedReviewAndOpensTheBrowser(t *testing.T) {
	root := reviewFixture(t)
	launched, mu := stubOpen(t, fakeRendererFiles(), nil)
	run := startOpen(t, "--root", root, "--change", "example", "--phase", "plan")
	page := run.url(t)
	address, err := url.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	token, _, _ := strings.Cut(strings.TrimPrefix(address.Path, "/"), "/")
	if address.Hostname() != "127.0.0.1" || address.Port() == "" || len(token) != 64 ||
		address.Query().Get("phase") != "plan" {
		t.Fatalf("URL = %s", page)
	}
	mu.Lock()
	opened := slices.Clone(*launched)
	mu.Unlock()
	if !slices.Equal(opened, []string{page}) {
		t.Fatalf("browser opened %#v, want %s", opened, page)
	}
	if status, body := hostGet(t, page, ""); status != http.StatusOK || !strings.Contains(string(body), "Stele") {
		t.Fatalf("page = %d %s", status, body)
	}
	if status, body := hostGet(t, page, "full/index.js"); status != http.StatusOK ||
		!strings.Contains(string(body), "mount") {
		t.Fatalf("renderer = %d %s", status, body)
	}
	want, err := ComposeReviewSnapshot(root, ReviewRequest{
		Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "example"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := hostSnapshot(t, page, "plan"); got.Digest != want.Digest || got.Phase != reviewPhasePlan {
		t.Fatalf("served %s %s, want %s", got.Phase, got.Digest, want.Digest)
	}
	if code := run.stop(t); code != 0 || !strings.Contains(run.stderr.String(), "interrupted") {
		t.Fatalf("exit %d: %s", code, run.stderr.String())
	}
	if _, err := hostClient.Get(page); err == nil {
		t.Fatal("the host still serves after it stopped")
	}
}

// @verifies scn.reviewhost.dba838f7fcc9.integration
func TestOpenPrintsTheURLWithoutABrowser(t *testing.T) {
	root := reviewFixture(t)
	launched, mu := stubOpen(t, fakeRendererFiles(), nil)
	run := startOpen(t, "--root", root, "--change", "example", "--scenario", evidenceScenarioID, "--no-browser")
	page := run.url(t)
	if snapshot := hostSnapshot(t, page, "implementation"); snapshot.Selection.ScenarioID != evidenceScenarioID {
		t.Fatalf("selection = %#v", snapshot.Selection)
	}
	if code := run.stop(t); code != 0 {
		t.Fatalf("exit %d: %s", code, run.stderr.String())
	}
	mu.Lock()
	if len(*launched) != 0 {
		t.Fatalf("browser opened with --no-browser: %#v", *launched)
	}
	mu.Unlock()

	stubOpen(t, fakeRendererFiles(), func(string) error { return errors.New("no display") })
	run = startOpen(t, "--root", root, "--change", "example")
	page = run.url(t)
	for !strings.Contains(run.stderr.String(), "could not open a browser (no display)") {
		time.Sleep(10 * time.Millisecond)
	}
	if snapshot := hostSnapshot(t, page, "implementation"); snapshot.Scope.ID != "example" {
		t.Fatalf("host stopped serving after the browser failed: %#v", snapshot.Scope)
	}
	if code := run.stop(t); code != 0 {
		t.Fatalf("exit %d: %s", code, run.stderr.String())
	}
}

// countListens counts listener requests and fails them.
func countListens(t *testing.T) *int {
	t.Helper()
	previous := listenReviewHost
	t.Cleanup(func() { listenReviewHost = previous })
	count := 0
	listenReviewHost = func(int) (net.Listener, error) {
		count++
		return nil, errors.New("listen refused")
	}
	return &count
}

// @verifies scn.reviewhost.9f3617fb3c75.unit
func TestOpenRejectsAnInvalidSelectionBeforeServing(t *testing.T) {
	root := reviewFixture(t)
	launched, _ := stubOpen(t, fakeRendererFiles(), nil)
	listens := countListens(t)
	for _, arguments := range [][]string{
		{"--change", "example", "--scenario", "scn.demo.ffffffffffff"},
		{"--change", "example", "--path", "../outside/spec.md"},
		{"--specs", "--phase", "plan"},
		{"--change", "example", "--phase", "draft"},
		{"--change", "example", "--idle-timeout", "-1s"},
		{"--change", "example", "extra"},
		{},
	} {
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"open", "--root", root}, arguments...), &stdout, &stderr)
		if code != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "stele: ") {
			t.Fatalf("%v: exit %d stdout %q stderr %q", arguments, code, stdout.String(), stderr.String())
		}
	}
	if *listens != 0 || len(*launched) != 0 {
		t.Fatalf("listened %d times and opened %#v", *listens, *launched)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"open", "--root", root, "--change", "example"}, &stdout, &stderr); code != 2 ||
		!strings.Contains(stderr.String(), "listen refused") || *listens != 1 {
		t.Fatalf("listen failure: exit %d %q", code, stderr.String())
	}
	if code := Run([]string{"open", "--root", filepath.Join(root, "missing"), "--change", "example"},
		&stdout, &stderr); code != 2 {
		t.Fatalf("missing root exit %d", code)
	}
}

// @verifies scn.reviewhost.e6cecd48bd23.unit
func TestOpenRefusesWithoutARenderer(t *testing.T) {
	root := reviewFixture(t)
	launched, _ := stubOpen(t, nil, nil)
	listens := countListens(t)
	var stdout, stderr bytes.Buffer
	code := Run([]string{"open", "--root", root, "--change", "example"}, &stdout, &stderr)
	message := stderr.String()
	if code != 2 || stdout.Len() != 0 || !strings.Contains(message, "no review renderer") ||
		!strings.Contains(message, "stele review --json") || !strings.Contains(message, "stele mcp") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout.String(), message)
	}
	if *listens != 0 || len(*launched) != 0 {
		t.Fatalf("listened %d times and opened %#v", *listens, *launched)
	}
}

// spyBackend counts every backend call.
type spyBackend struct {
	mcpReviewBackend
	mu    sync.Mutex
	calls int
}

func (spy *spyBackend) count() {
	spy.mu.Lock()
	spy.calls++
	spy.mu.Unlock()
}

func (spy *spyBackend) GetReview(ctx context.Context, input mcpReviewInput) (ReviewSnapshotV1, error) {
	spy.count()
	return spy.mcpReviewBackend.GetReview(ctx, input)
}

func (spy *spyBackend) RecordReview(ctx context.Context, input mcpRecordReviewInput) (ReviewSnapshotV1, error) {
	spy.count()
	return spy.mcpReviewBackend.RecordReview(ctx, input)
}

func (spy *spyBackend) ApprovePlan(ctx context.Context, input mcpApprovePlanInput) (mcpApprovedPlan, error) {
	spy.count()
	return spy.mcpReviewBackend.ApprovePlan(ctx, input)
}

func (spy *spyBackend) RunEvidence(ctx context.Context, input mcpRunEvidenceInput,
	progress func(string, float64, float64),
) (ReviewSnapshotV1, error) {
	spy.count()
	return spy.mcpReviewBackend.RunEvidence(ctx, input, progress)
}

// startTestHost starts a host for the fixture's change with a fake renderer.
func startTestHost(t *testing.T, backend mcpReviewBackend, config reviewHostConfig) (*reviewHost, string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	config.backend = backend
	if config.scope == (ReviewScope{}) {
		config.scope = ReviewScope{Kind: "change", ID: "example"}
	}
	config.renderer = fullReviewRenderer(fakeRendererFiles())
	host, err := startReviewHost(ctx, config)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		<-host.done
	})
	return host, host.pageURL(reviewPhasePlan)
}

// @verifies scn.reviewhost.bcb03baf16e8.integration
func TestReviewHostRejectsRebindingAndCrossSiteRequests(t *testing.T) {
	root := reviewFixture(t)
	disk, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	spy := &spyBackend{mcpReviewBackend: disk}
	host, page := startTestHost(t, spy, reviewHostConfig{})
	before := readTestFile(t, root, "openspec/changes/example/linkage-plan.json")
	origin := hostOrigin(t, page)
	address := strings.TrimPrefix(origin, "http://")
	record := `{"phase":"plan","scope":{"kind":"change","id":"example"},"reviewer":"Mallory",` +
		`"decision":"approved","expectedDigest":"x"}`
	for _, test := range []struct {
		name, method, path, hostname, origin, site, contentType string
	}{
		{name: "missing token", method: http.MethodGet, path: "/api/snapshot?phase=plan"},
		{name: "wrong token", method: http.MethodGet, path: "/" + strings.Repeat("0", 64) + "/api/snapshot"},
		{name: "token without path", method: http.MethodGet, path: "/" + host.token},
		{
			name: "rebinding host", method: http.MethodGet, path: "/" + host.token + "/api/snapshot?phase=plan",
			hostname: "attacker.example:" + strings.Split(address, ":")[1],
		},
		{name: "localhost host", method: http.MethodGet, path: "/" + host.token + "/", hostname: "localhost"},
		{
			name: "foreign origin", method: http.MethodGet, path: "/" + host.token + "/api/snapshot?phase=plan",
			origin: "https://attacker.example",
		},
		{
			name: "cross-site fetch", method: http.MethodGet, path: "/" + host.token + "/api/snapshot?phase=plan",
			site: "cross-site",
		},
		{
			name: "post without origin", method: http.MethodPost, path: "/" + host.token + "/api/record",
			contentType: "application/json",
		},
		{
			name: "post as form", method: http.MethodPost, path: "/" + host.token + "/api/record",
			origin: origin, contentType: "application/x-www-form-urlencoded",
		},
		{
			name: "post as text", method: http.MethodPost, path: "/" + host.token + "/api/record",
			origin: origin, contentType: "text/plain",
		},
		{
			name: "post foreign origin", method: http.MethodPost, path: "/" + host.token + "/api/record",
			origin: "https://attacker.example", contentType: "application/json",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			request, err := http.NewRequest(test.method, origin+test.path, strings.NewReader(record))
			if err != nil {
				t.Fatal(err)
			}
			if test.hostname != "" {
				request.Host = test.hostname
			}
			for header, value := range map[string]string{
				"Origin": test.origin, "Sec-Fetch-Site": test.site, "Content-Type": test.contentType,
			} {
				if value != "" {
					request.Header.Set(header, value)
				}
			}
			response, err := hostClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if response.StatusCode != http.StatusForbidden || strings.Contains(string(body), "schemaVersion") {
				t.Fatalf("status %d body %s", response.StatusCode, body)
			}
		})
	}
	handler := newReviewHostHandler(reviewHostConfig{backend: spy}, origin, host.token)
	for _, remote := range []string{"10.0.0.1:53000", "not an address"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/"+host.token+"/", nil)
		request.Host, request.RemoteAddr = address, remote
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("peer %s status %d", remote, recorder.Code)
		}
	}
	spy.mu.Lock()
	calls := spy.calls
	spy.mu.Unlock()
	if calls != 0 {
		t.Fatalf("rejected requests reached the backend %d times", calls)
	}
	if fileExists(filepath.Join(root, defaultReviewRecordPath)) ||
		readTestFile(t, root, "openspec/changes/example/linkage-plan.json") != before {
		t.Fatal("a rejected request wrote project state")
	}
}

// @verifies scn.mcpreview.b20631628495.integration
func TestLocalReviewHostRejectsUnauthorizedRequestsBeforeReadingProject(t *testing.T) {
	spy := &spyBackend{mcpReviewBackend: &fakeMCPBackend{snapshot: fakeSnapshot()}}
	handler := newReviewHostHandler(reviewHostConfig{backend: spy}, "http://127.0.0.1:43210", "secret")
	for _, test := range []struct{ name, path, origin, remote, hostname string }{
		{name: "missing token", path: "/api/snapshot?phase=plan"},
		{name: "wrong token", path: "/wrong/api/snapshot?phase=plan"},
		{name: "foreign origin", path: "/secret/api/snapshot?phase=plan", origin: "https://example.com"},
		{name: "foreign host", path: "/secret/api/snapshot?phase=plan", hostname: "example.com"},
		{name: "non-loopback peer", path: "/secret/api/snapshot?phase=plan", remote: "10.0.0.1:53000"},
	} {
		request := httptest.NewRequest(http.MethodGet, test.path, nil)
		request.Host, request.RemoteAddr = "127.0.0.1:43210", "127.0.0.1:53000"
		if test.hostname != "" {
			request.Host = test.hostname
		}
		if test.remote != "" {
			request.RemoteAddr = test.remote
		}
		if test.origin != "" {
			request.Header.Set("Origin", test.origin)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s: status %d", test.name, response.Code)
		}
	}
	if spy.calls != 0 {
		t.Fatalf("unauthorized requests reached the backend %d times", spy.calls)
	}
}

// hostRecorderRequest is an authorized in-process request to a handler.
func hostRecorderRequest(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "/secret/"+path, strings.NewReader(body))
	request.Host, request.RemoteAddr = "127.0.0.1:43210", "127.0.0.1:53000"
	if method == http.MethodPost || method == http.MethodDelete {
		request.Header.Set("Origin", "http://127.0.0.1:43210")
	}
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// @verifies scn.reviewhost.5d8295fb9acf.unit
func TestReviewHostServesEveryResponseUnderANoNetworkPolicy(t *testing.T) {
	snapshot := fakeSnapshot()
	handler := newReviewHostHandler(reviewHostConfig{
		backend: &fakeMCPBackend{snapshot: snapshot}, scope: snapshot.Scope,
		renderer: fullReviewRenderer(fakeRendererFiles()),
	}, "http://127.0.0.1:43210", "secret")
	for _, test := range []struct {
		method, path string
		status       int
		contentType  string
	}{
		{http.MethodGet, "", http.StatusOK, "text/html; charset=utf-8"},
		{http.MethodGet, "app.js", http.StatusOK, "text/javascript; charset=utf-8"},
		{http.MethodGet, "full/index.js", http.StatusOK, "text/javascript; charset=utf-8"},
		{http.MethodGet, "full/stylex.css", http.StatusOK, "text/css; charset=utf-8"},
		{http.MethodGet, "api/snapshot?phase=implementation", http.StatusOK, "application/json; charset=utf-8"},
		{http.MethodGet, "api/snapshot?phase=draft", http.StatusBadRequest, "application/json; charset=utf-8"},
		{http.MethodPost, "", http.StatusMethodNotAllowed, "text/plain; charset=utf-8"},
		{http.MethodPost, "full/index.js", http.StatusMethodNotAllowed, "text/plain; charset=utf-8"},
		{http.MethodPost, "api/snapshot", http.StatusMethodNotAllowed, "text/plain; charset=utf-8"},
		{http.MethodGet, "api/record", http.StatusMethodNotAllowed, "text/plain; charset=utf-8"},
		{http.MethodGet, "unknown", http.StatusNotFound, "text/plain; charset=utf-8"},
	} {
		response := hostRecorderRequest(handler, test.method, test.path, "{}")
		header := response.Header()
		if response.Code != test.status || header.Get("Content-Type") != test.contentType {
			t.Fatalf("%s %s: status %d type %q", test.method, test.path, response.Code, header.Get("Content-Type"))
		}
		policy := header.Get("Content-Security-Policy")
		for _, directive := range []string{
			"default-src 'none'", "script-src 'self'", "style-src 'self'", "img-src 'self' data:",
			"media-src 'self'", "connect-src 'self'", "object-src 'none'", "base-uri 'none'",
			"form-action 'none'", "frame-ancestors 'none'",
		} {
			if !strings.Contains(policy, directive) {
				t.Fatalf("%s: policy %q lacks %q", test.path, policy, directive)
			}
		}
		if header.Get("Cache-Control") != "no-store" || header.Get("X-Content-Type-Options") != "nosniff" ||
			header.Get("Referrer-Policy") != "no-referrer" || header.Get("X-Frame-Options") != "DENY" ||
			header.Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("%s: headers %#v", test.path, header)
		}
	}
	pinned := newReviewHostHandler(reviewHostConfig{
		backend: &fakeMCPBackend{snapshot: snapshot}, scope: snapshot.Scope, initialDigest: "sha256:shown",
	}, "http://127.0.0.1:43210", "secret")
	response := hostRecorderRequest(pinned, http.MethodGet, "api/snapshot?phase=implementation", "")
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), snapshot.Digest) {
		t.Fatalf("changed first load = %d %s", response.Code, response.Body.String())
	}
	broken := newReviewHostHandler(reviewHostConfig{
		backend: &fakeMCPBackend{snapshot: snapshot}, renderer: fstest.MapFS{},
	}, "http://127.0.0.1:43210", "secret")
	if response := hostRecorderRequest(broken, http.MethodGet, "full/stylex.css", ""); response.Code !=
		http.StatusServiceUnavailable {
		t.Fatalf("missing renderer file status %d", response.Code)
	}
}

// pendingPlanFixture is a change with three pending plan entries.
func pendingPlanFixture(t *testing.T) string {
	t.Helper()
	root := evidenceFixture(t)
	writeEvidencePlan(t, root, map[string][]EvidenceEntry{
		evidenceScenarioID: {
			entry(evidenceScenarioID, "unit", "Pure logic."),
			entry(evidenceScenarioID, "e2e", "Shipped binary."),
		},
		"scn.demo.cccccccccccc": {entry("scn.demo.cccccccccccc", "unit", "Pure logic.")},
	})
	return root
}

// @verifies scn.reviewhost.d429b65141dd.integration
func TestReviewHostApprovesPlanEntriesThatVerify(t *testing.T) {
	root := pendingPlanFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	_, page := startTestHost(t, backend, reviewHostConfig{})
	shown := hostSnapshot(t, page, "plan")
	selected := []string{evidenceScenarioID + ".unit", evidenceScenarioID + ".e2e"}
	status, body := hostPost(t, page, "api/approve", hostAction(shown, map[string]any{
		"evidenceIds": selected, "reviewer": "Jens",
	}))
	if status != http.StatusOK {
		t.Fatalf("approve status %d: %s", status, body)
	}
	var refreshed ReviewSnapshotV1
	if err := json.Unmarshal(body, &refreshed); err != nil || refreshed.Digest == shown.Digest {
		t.Fatalf("approval returned %s, %v", body, err)
	}
	for _, value := range planEntries(t, root, evidenceScenarioID) {
		if value.Approval == nil || value.Approval.Via != viaUI || value.Approval.Approver != "Jens" ||
			value.Approval.Date == "" || value.Approval.Digest == "" {
			t.Fatalf("entry %s approval = %#v", value.ID, value.Approval)
		}
	}
	if other := planEntries(t, root, "scn.demo.cccccccccccc"); other[0].Approval != nil {
		t.Fatalf("an unselected entry was approved: %#v", other[0].Approval)
	}
	report := verifyFixture(t, root, "proposal")
	if invalid := diagnosticsWithCode(report.Diagnostics, "PLAN_EVIDENCE_INVALID"); len(invalid) != 0 {
		t.Fatalf("PLAN_EVIDENCE_INVALID = %#v", invalid)
	}
	for _, unapproved := range diagnosticsWithCode(report.Diagnostics, "PLAN_UNAPPROVED") {
		if slices.Contains(selected, identityOf(unapproved)) {
			t.Fatalf("approved entry still unapproved: %#v", unapproved)
		}
	}
}

// @verifies scn.reviewhost.e13e893e1747.integration
func TestReviewHostRunsEvidenceAndRecordsADecision(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	selection := ReviewSelection{ScenarioID: evidenceScenarioID}
	_, page := startTestHost(t, backend, reviewHostConfig{selection: selection})
	shown := hostSnapshot(t, page, "implementation")
	var unit ReviewEvidence
	for _, evidence := range shown.Implementation.Specifications[0].Requirements[0].Scenarios[0].Evidence {
		if evidence.Level == "unit" {
			unit = evidence
		}
	}
	if len(unit.Actions) != 1 {
		t.Fatalf("unit evidence = %#v", unit)
	}
	status, body := hostPost(t, page, "api/run", hostAction(shown, map[string]any{
		"evidenceIds": unit.Actions[0].EvidenceIDs, "targets": unit.Actions[0].Targets,
	}))
	if status != http.StatusOK {
		t.Fatalf("run status %d: %s", status, body)
	}
	if outcome := executionOutcome(storedEvidence(t, root), "returns the value"); outcome != "passed" {
		t.Fatalf("stored outcome = %q", outcome)
	}
	var ran ReviewSnapshotV1
	if err := json.Unmarshal(body, &ran); err != nil {
		t.Fatal(err)
	}
	status, body = hostPost(t, page, "api/record", hostAction(ran, map[string]any{
		"reviewer": "Jens", "decision": "approved", "note": "Looks right.",
	}))
	if status != http.StatusOK {
		t.Fatalf("record status %d: %s", status, body)
	}
	var record ReviewRecord
	if !readJSON(filepath.Join(root, defaultReviewRecordPath), &record) || len(record.Decisions) != 1 {
		t.Fatalf("review record = %#v", record)
	}
	decision := record.Decisions[0]
	if decision.Reviewer != "Jens" || decision.Decision != "approved" || decision.Digest != ran.Digest ||
		decision.Selection != selection || decision.Phase != reviewPhaseImplementation {
		t.Fatalf("decision = %#v", decision)
	}
	var recorded ReviewSnapshotV1
	if err := json.Unmarshal(body, &recorded); err != nil || recorded.HumanReview.Status != "approved" {
		t.Fatalf("recorded snapshot = %s, %v", body, err)
	}
}

// @verifies scn.reviewhost.528281b4f451.integration
func TestReviewHostRefusesStaleAndUngrantedActions(t *testing.T) {
	root := pendingPlanFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	_, page := startTestHost(t, backend, reviewHostConfig{})
	shown := hostSnapshot(t, page, "plan")
	planBefore := readTestFile(t, root, "openspec/changes/example/linkage-plan.json")
	ungranted := []struct {
		path   string
		action map[string]any
		status int
	}{
		{"api/approve", hostAction(shown, map[string]any{
			"evidenceIds": []string{"scn.demo.ffffffffffff.unit"}, "reviewer": "Jens",
		}), http.StatusBadRequest},
		{"api/approve", hostAction(shown, map[string]any{
			"scope": ReviewScope{Kind: "change", ID: "other"}, "evidenceIds": []string{evidenceScenarioID + ".unit"},
			"reviewer": "Jens",
		}), http.StatusBadRequest},
		{"api/approve", hostAction(shown, map[string]any{"phase": "draft"}), http.StatusBadRequest},
		{"api/run", hostAction(shown, map[string]any{
			"evidenceIds": []string{evidenceScenarioID + ".unit"},
			"targets":     []ReviewRunTarget{{Path: "tests/elsewhere.test.mts"}},
		}), http.StatusBadRequest},
		{
			"api/record", hostAction(shown, map[string]any{"reviewer": " ", "decision": "approved"}),
			http.StatusBadRequest,
		},
		{"api/record", hostAction(shown, map[string]any{"command": "rm -rf ."}), http.StatusBadRequest},
		{"api/delete", hostAction(shown, nil), http.StatusNotFound},
	}
	for _, test := range ungranted {
		if status, body := hostPost(t, page, test.path, test.action); status != test.status {
			t.Fatalf("%s %v: status %d %s", test.path, test.action, status, body)
		}
	}
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
		readTestFile(t, root, "openspec/changes/example/specs/demo/spec.md")+"\n<!-- newer -->\n")
	for _, stale := range []struct {
		path   string
		fields map[string]any
	}{
		{"api/approve", map[string]any{"evidenceIds": []string{evidenceScenarioID + ".unit"}, "reviewer": "Jens"}},
		{"api/record", map[string]any{"reviewer": "Jens", "decision": "approved"}},
		{"api/run", map[string]any{
			"evidenceIds": []string{evidenceScenarioID + ".unit"},
			"targets":     []ReviewRunTarget{{Path: "tests/value.test.mts"}},
		}},
	} {
		status, body := hostPost(t, page, stale.path, hostAction(shown, stale.fields))
		if status != http.StatusConflict || !strings.Contains(string(body), "currentDigest") {
			t.Fatalf("stale %s: status %d %s", stale.path, status, body)
		}
	}
	if readTestFile(t, root, "openspec/changes/example/linkage-plan.json") != planBefore ||
		fileExists(filepath.Join(root, defaultReviewRecordPath)) ||
		fileExists(filepath.Join(root, defaultEvidencePath)) {
		t.Fatal("a refused action wrote project state")
	}
	oversized := hostAction(shown, map[string]any{"note": strings.Repeat("x", 70*1024)})
	if status, _ := hostPost(t, page, "api/record", oversized); status != http.StatusBadRequest {
		t.Fatalf("oversized action status %d", status)
	}
}

// @verifies scn.reviewhost.b57e5a087589.integration
func TestOpenStopsOnInterruptWithoutWritingEvidence(t *testing.T) {
	root := reviewFixture(t)
	pidFile := filepath.Join(root, "child.pid")
	writeBlockingTest(t, root, "tests/value.test.mts", evidenceScenarioID+".unit", "returns the value", pidFile)
	stubOpen(t, fakeRendererFiles(), nil)
	run := startOpen(t, "--root", root, "--change", "example", "--scenario", evidenceScenarioID, "--no-browser")
	page := run.url(t)
	shown := hostSnapshot(t, page, "implementation")
	var action ReviewAction
	for _, evidence := range shown.Implementation.Specifications[0].Requirements[0].Scenarios[0].Evidence {
		if evidence.Level == "unit" {
			action = evidence.Actions[0]
		}
	}
	body, err := json.Marshal(hostAction(shown, map[string]any{
		"evidenceIds": action.EvidenceIDs, "targets": action.Targets,
	}))
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, hostEndpoint(t, page, "api/run"), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", hostOrigin(t, page))
	request.Header.Set("Content-Type", "application/json")
	go func() {
		if response, err := hostClient.Do(request); err == nil {
			_ = response.Body.Close()
		}
	}()
	var content []byte
	for range 1500 {
		if content, _ = os.ReadFile(pidFile); len(content) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	child, err := strconv.Atoi(string(content))
	if err != nil {
		t.Fatalf("the blocking test did not start: %q", content)
	}
	code := run.stop(t)
	if code != 0 || !strings.Contains(run.stderr.String(), "stopped the review host: interrupted") {
		t.Fatalf("exit %d: %s", code, run.stderr.String())
	}
	if !processGone(child) {
		t.Fatalf("test process %d survived the interrupt", child)
	}
	if fileExists(filepath.Join(root, defaultEvidencePath)) {
		t.Fatal("the cancelled run wrote evidence")
	}
	if _, err := hostClient.Get(page); err == nil {
		t.Fatal("the host still accepts connections")
	}
}

// slowBackend answers a snapshot after a delay.
type slowBackend struct {
	fakeMCPBackend
	delay time.Duration
}

func (backend *slowBackend) GetReview(ctx context.Context, input mcpReviewInput) (ReviewSnapshotV1, error) {
	time.Sleep(backend.delay)
	return backend.fakeMCPBackend.GetReview(ctx, input)
}

// @verifies scn.reviewhost.f0f6d13a8927.integration
func TestReviewHostStopsAfterTheIdleTimeout(t *testing.T) {
	root := reviewFixture(t)
	stubOpen(t, fakeRendererFiles(), nil)
	run := startOpen(t, "--root", root, "--change", "example", "--no-browser", "--idle-timeout", "300ms")
	run.url(t)
	if code := run.wait(t); code != 0 || !strings.Contains(run.stderr.String(), "no request for 300ms") {
		t.Fatalf("exit %d: %s", code, run.stderr.String())
	}

	backend := &slowBackend{fakeMCPBackend: fakeMCPBackend{snapshot: fakeSnapshot()}, delay: 900 * time.Millisecond}
	host, page := startTestHost(t, backend, reviewHostConfig{
		scope: fakeSnapshot().Scope, idleTimeout: 300 * time.Millisecond,
	})
	started := time.Now()
	hostSnapshot(t, page, "implementation")
	finished := time.Now()
	if finished.Sub(started) < 900*time.Millisecond {
		t.Fatal("the slow request returned early")
	}
	select {
	case <-host.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the host never became idle")
	}
	if stopped := time.Since(finished); stopped < 200*time.Millisecond || host.reason != "no request for 300ms" {
		t.Fatalf("stopped %s after the request: %s", stopped, host.reason)
	}
}

// failingListener accepts nothing.
type failingListener struct{}

func (failingListener) Accept() (net.Conn, error) { return nil, errors.New("accept failed") }
func (failingListener) Close() error              { return nil }
func (failingListener) Addr() net.Addr            { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 1} }

func TestReviewHostLifecycleEdges(t *testing.T) {
	backend := &fakeMCPBackend{snapshot: fakeSnapshot()}
	if _, err := startReviewHost(context.Background(), reviewHostConfig{
		backend: backend, renderer: fstest.MapFS{},
	}); err == nil || !strings.Contains(err.Error(), "no regular") {
		t.Fatalf("missing renderer files = %v", err)
	}
	previous := listenReviewHost
	t.Cleanup(func() { listenReviewHost = previous })
	listenReviewHost = func(int) (net.Listener, error) { return failingListener{}, nil }
	host, err := startReviewHost(context.Background(), reviewHostConfig{
		backend: backend, renderer: fullReviewRenderer(fakeRendererFiles()),
	})
	if err != nil {
		t.Fatal(err)
	}
	<-host.done
	if !strings.Contains(host.reason, "the server failed: accept failed") {
		t.Fatalf("reason = %q", host.reason)
	}
	if fullReviewRenderer(nil) != nil {
		t.Fatal("a build without files has a renderer")
	}
	ctx, stop := openSignalContext()
	stop()
	<-ctx.Done()
}

func TestLaunchBrowserPassesTheURLAsOneArgument(t *testing.T) {
	directory := t.TempDir()
	record := filepath.Join(directory, "opened")
	script := "#!/bin/sh\nprintf '%s' \"$#:$1\" > '" + record + "'\n"
	for _, name := range []string{"open", "xdg-open"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", directory)
	address := "http://127.0.0.1:1/token/?phase=plan&x=$(touch pwned)"
	if err := launchBrowser(address); err != nil {
		t.Fatal(err)
	}
	var content []byte
	for range 500 {
		if content, _ = os.ReadFile(record); len(content) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if string(content) != "1:"+address {
		t.Fatalf("opener received %q", content)
	}
	t.Setenv("PATH", t.TempDir())
	if err := launchBrowser(address); err == nil {
		t.Fatal("a missing opener was not reported")
	}
}

// @verifies scn.mcpreview.0f542a974775.integration
func TestMCPFullReviewUsesTheSharedHostAndLocalReviewProvenance(t *testing.T) {
	root := pendingPlanFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	scope := ReviewScope{Kind: "change", ID: "example"}
	shown, err := backend.GetReview(context.Background(), mcpReviewInput{Phase: reviewPhasePlan, Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	open := makeFullReviewOpener(parent, fakeRendererFiles())
	input := mcpOpenFullInput{Phase: reviewPhasePlan, Scope: scope, Digest: shown.Digest}
	target, err := open(context.Background(), backend, input)
	if err != nil || target.Digest != shown.Digest || !strings.HasPrefix(target.URL, "http://127.0.0.1:") {
		t.Fatalf("target = %#v, %v", target, err)
	}
	status, body := hostPost(t, target.URL, "api/approve", hostAction(hostSnapshot(t, target.URL, "plan"),
		map[string]any{"evidenceIds": []string{evidenceScenarioID + ".unit"}, "reviewer": "Jens"}))
	if status != http.StatusOK {
		t.Fatalf("approve status %d: %s", status, body)
	}
	if approval := planEntries(t, root, evidenceScenarioID)[0].Approval; approval == nil ||
		approval.Via != viaUI {
		t.Fatalf("approval = %#v", approval)
	}
	if _, err := open(context.Background(), backend, input); err == nil {
		t.Fatal("a stale digest opened a full review")
	}
	current, err := backend.GetReview(context.Background(), mcpReviewInput{Phase: reviewPhasePlan, Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	input.Digest = current.Digest
	if _, err := makeFullReviewOpener(parent, fstest.MapFS{})(context.Background(), backend, input); err == nil {
		t.Fatal("a renderer without the full review opened")
	}
	cancel()
	if _, err := open(context.Background(), backend, input); !errors.Is(err, context.Canceled) {
		t.Fatalf("closed server opened a review: %v", err)
	}
}

// planApproveBody is an api/approve body for the example change's plan
// review with the given extra fields.
func planApproveBody(t *testing.T, digest string, fields map[string]any) string {
	t.Helper()
	body := map[string]any{
		"phase": reviewPhasePlan, "scope": ReviewScope{Kind: "change", ID: "example"},
		"selection": ReviewSelection{}, "expectedDigest": digest, "reviewer": "Ada",
	}
	maps.Copy(body, fields)
	content, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// @verifies scn.planapproval.8c8ce1993276.unit
func TestReviewHostDecidesAGroupExceptOneEntry(t *testing.T) {
	root := threeEntryPlan(t)
	approved := []string{evidenceScenarioID + ".unit", evidenceScenarioID + ".e2e"}
	skipped := otherScenarioID + ".unit"
	response := hostRecorderRequest(archiveHostHandler(t, root, "example"), http.MethodPost, "api/approve",
		planApproveBody(t, planDigest(t, root), map[string]any{
			"evidenceIds": approved, "skip": []string{skipped}, "note": "Search can wait.",
		}))
	var refreshed ReviewSnapshotV1
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &refreshed) != nil ||
		refreshed.Digest != planDigest(t, root) {
		t.Fatalf("approve = %d %s", response.Code, response.Body.String())
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 1 || log.Decisions[0].Via != viaUI || log.Decisions[0].Reviewer != "Ada" ||
		log.Decisions[0].Note != "Search can wait." || len(log.Decisions[0].Entries) != 3 {
		t.Fatalf("log = %#v", log)
	}
	outcomes := map[string]string{}
	for _, decided := range log.Decisions[0].Entries {
		outcomes[decided.ID] = decided.Outcome
	}
	if outcomes[approved[0]] != outcomeApproved || outcomes[approved[1]] != outcomeApproved ||
		outcomes[skipped] != outcomeSkipped {
		t.Fatalf("outcomes = %v", outcomes)
	}
	if planEntries(t, root, otherScenarioID)[0].Approval != nil {
		t.Fatal("the skipped entry was approved")
	}
}

// @verifies scn.planapproval.dbf8dc418cae.unit
func TestReviewHostRefusesAnAmbiguousDecision(t *testing.T) {
	root := threeEntryPlan(t)
	handler := archiveHostHandler(t, root, "example")
	selected := evidenceScenarioID + ".unit"
	response := hostRecorderRequest(handler, http.MethodPost, "api/approve", planApproveBody(t, planDigest(t, root),
		map[string]any{"evidenceIds": []string{selected}, "skip": []string{selected}}))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "repeated") ||
		fileExists(filepath.Join(root, changeLogPath)) {
		t.Fatalf("both lists = %d %s", response.Code, response.Body.String())
	}
	if response := hostRecorderRequest(handler, http.MethodPost, "api/approve", planApproveBody(t,
		planDigest(t, root), map[string]any{"evidenceIds": []string{selected}})); response.Code != http.StatusOK {
		t.Fatalf("approve = %d %s", response.Code, response.Body.String())
	}
	plan, log := readTestFile(t, root, changePlanPath), readTestFile(t, root, changeLogPath)
	response = hostRecorderRequest(handler, http.MethodPost, "api/approve", planApproveBody(t, planDigest(t, root),
		map[string]any{"evidenceIds": []string{selected}}))
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "not a pending entry") ||
		readTestFile(t, root, changePlanPath) != plan || readTestFile(t, root, changeLogPath) != log {
		t.Fatalf("approved entry = %d %s", response.Code, response.Body.String())
	}
}

// @verifies scn.statementapproval.b22cfc53c0bf.unit
func TestWorkspaceHostDecidesStatements(t *testing.T) {
	root := twoStatementPlan(t)
	_, page := diskWorkspaceHost(t, root)
	shownSnapshot := func() ReviewSnapshotV1 {
		t.Helper()
		status, body := hostGet(t, page, "api/snapshot?change=example&phase=plan")
		var shown ReviewSnapshotV1
		if status != http.StatusOK || json.Unmarshal(body, &shown) != nil {
			t.Fatalf("plan snapshot %d %s", status, body)
		}
		return shown
	}
	shown := shownSnapshot()
	digests := map[string]string{}
	for _, requirement := range shown.Plan.Requirements {
		digests[requirement.ID] = requirement.Statement.Digest
	}
	statements := []map[string]any{
		{"requirementId": firstRequirementID, "outcome": "approved", "statementDigest": digests[firstRequirementID]},
		{
			"requirementId": secondRequirementID, "outcome": "rejected",
			"statementDigest": digests[secondRequirementID], "reason": "Say what clearing an empty store does.",
		},
	}
	status, body := hostPost(t, page, "api/approve", hostAction(shown, map[string]any{
		"statements": statements, "reviewer": "Jens",
	}))
	var refreshed approvalResponse
	if status != http.StatusOK || json.Unmarshal(body, &refreshed) != nil {
		t.Fatalf("approve %d %s", status, body)
	}
	states := map[string]string{}
	for _, requirement := range refreshed.Plan.Requirements {
		states[requirement.ID] = requirement.Statement.State
	}
	if states[firstRequirementID] != statementApproved || states[secondRequirementID] != statementRejected ||
		refreshed.Digest == shown.Digest {
		t.Fatalf("refreshed states = %v", states)
	}
	log := readChangeLog(t, root)
	if len(log.Decisions) != 1 || log.Decisions[0].Via != viaUI || log.Decisions[0].Reviewer != "Jens" ||
		len(log.Decisions[0].Statements) != 2 ||
		log.Decisions[0].Statements[1].Reason != "Say what clearing an empty store does." {
		t.Fatalf("log = %#v", log)
	}
	for _, value := range firstRequirementEntries(t, root) {
		if value.Approval == nil || value.Approval.Via != viaUI || value.Approval.StatementDigest == "" {
			t.Fatalf("entry %s approval = %#v", value.ID, value.Approval)
		}
	}

	shown = shownSnapshot()
	before := planAndLog(t, root)
	status, body = hostPost(t, page, "api/approve", hostAction(shown, map[string]any{
		"statements": []map[string]any{{
			"requirementId": secondRequirementID, "outcome": "approved",
			"statementDigest": digests[secondRequirementID],
		}},
		"evidenceIds": []string{secondScenarioID + ".unit"}, "reviewer": "Jens",
	}))
	if status != http.StatusBadRequest || workspaceErrorCode(t, body) != "bad_request" {
		t.Fatalf("mixed request %d %s", status, body)
	}
	if planAndLog(t, root) != before {
		t.Fatal("a mixed request wrote files")
	}
}
