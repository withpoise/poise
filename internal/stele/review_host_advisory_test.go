package stele

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// advisoryWorkspaceHandler is a workspace host of a project.
func advisoryWorkspaceHandler(t *testing.T, root string) http.Handler {
	t.Helper()
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	return newReviewHostHandler(reviewHostConfig{
		backend: backend, workspace: true, root: backend.root, renderer: fullReviewRenderer(fakeRendererFiles()),
	}, "http://127.0.0.1:43210", "secret")
}

func adviseBody(digest string) string {
	return `{"change":"example","phase":"implementation","digest":"` + digest + `"}`
}

// sessionRoutes are the routes a workspace host's session lists.
func sessionRoutes(t *testing.T, handler http.Handler) []string {
	t.Helper()
	var session workspaceSession
	response := hostRecorderRequest(handler, http.MethodGet, "api/session", "")
	if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	return session.Routes
}

// @verifies scn.advisoryreview.8696137208a6.unit
func TestWorkspaceHostReadsAndGeneratesAnAdvisory(t *testing.T) {
	fixedAdvisoryTime(t)
	root := advisoryFixture(t)
	advisorFixture(t, root, advisorOutput(t, t.TempDir(), generatorDocument()), 30)
	handler := advisoryWorkspaceHandler(t, root)
	if routes := sessionRoutes(t, handler); !slices.Contains(routes, "api/advise") ||
		!slices.Contains(routes, "api/advisory") {
		t.Fatalf("session routes = %v", routes)
	}
	digest := wholeReview(t, root, reviewPhaseImplementation).Digest
	posted := hostRecorderRequest(handler, http.MethodPost, "api/advise", adviseBody(digest))
	var advisory ReviewAdvisory
	if posted.Code != http.StatusOK || json.Unmarshal(posted.Body.Bytes(), &advisory) != nil ||
		advisory.State != advisoryStateCurrent || advisory.InputDigest != digest ||
		advisory.Generator.RequestedBy != (AdvisoryRequester{Via: "local-review"}) {
		t.Fatalf("advise: %d %s", posted.Code, posted.Body.String())
	}
	read := hostRecorderRequest(handler, http.MethodGet, "api/advisory?change=example&phase=implementation", "")
	if read.Code != http.StatusOK || read.Body.String() != posted.Body.String() {
		t.Fatalf("advisory: %d %s", read.Code, read.Body.String())
	}
	remote := hostRouteContext{Root: root, Actor: hostActor{
		Reviewer: "jensvansteen", Login: "jens@github",
		Via: "remote-review",
	}}
	request := httptest.NewRequest(http.MethodPost, "/secret/api/advise", strings.NewReader(adviseBody(digest)))
	response := httptest.NewRecorder()
	serveAdvise(remote, response, request)
	if err := json.Unmarshal(response.Body.Bytes(), &advisory); err != nil || advisory.Generator.RequestedBy !=
		(AdvisoryRequester{Via: "remote-review", Reviewer: "jensvansteen", Login: "jens@github"}) {
		t.Fatalf("remote advise: %d %s", response.Code, response.Body.String())
	}
}

// @verifies scn.advisoryreview.31a82360948e.unit
func TestWorkspaceHostRefusesStaleBusyUnavailableAndFailedGenerations(t *testing.T) {
	root := advisoryFixture(t)
	handler := advisoryWorkspaceHandler(t, root)
	expect := func(response *httptest.ResponseRecorder, status int, code string) map[string]json.RawMessage {
		t.Helper()
		got, extra := hostErrorOf(t, response.Body.Bytes())
		if response.Code != status || got != code {
			t.Fatalf("want %d %s, got %d %s", status, code, response.Code, response.Body.String())
		}
		return extra
	}
	before := projectFiles(t, root)
	expect(hostRecorderRequest(handler, http.MethodGet, "api/advisory?change=example&phase=implementation", ""),
		http.StatusNotFound, "unavailable")
	digest := wholeReview(t, root, reviewPhaseImplementation).Digest
	expect(hostRecorderRequest(handler, http.MethodPost, "api/advise", adviseBody(digest)),
		http.StatusNotFound, "unavailable")
	if routes := sessionRoutes(t, handler); slices.Contains(routes, "api/advise") ||
		!slices.Contains(routes, "api/advisory") {
		t.Fatalf("session routes without a command = %v", routes)
	}
	unchanged := func(before map[string]string) {
		t.Helper()
		if after := projectFiles(t, root); !reflect.DeepEqual(before, after) {
			t.Fatal("a refused request changed files")
		}
	}
	unchanged(before)
	directory := t.TempDir()
	advisorFixture(t, root, "echo 'quota exceeded' >&2; exit 2", 5)
	digest = wholeReview(t, root, reviewPhaseImplementation).Digest
	before = projectFiles(t, root)
	extra := expect(hostRecorderRequest(handler, http.MethodPost, "api/advise", adviseBody("sha256:old")),
		http.StatusConflict, "stale")
	if string(extra["currentDigest"]) != strconv.Quote(digest) {
		t.Fatalf("current digest = %s", extra["currentDigest"])
	}
	unlock, err := lockProject(root, "advisory", syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		t.Fatal(err)
	}
	expect(hostRecorderRequest(handler, http.MethodPost, "api/advise", adviseBody(digest)), http.StatusConflict, "busy")
	unlock()
	response := hostRecorderRequest(handler, http.MethodPost, "api/advise", adviseBody(digest))
	expect(response, http.StatusUnprocessableEntity, "failed")
	if !strings.Contains(response.Body.String(), "quota exceeded") {
		t.Fatalf("failure reason = %s", response.Body.String())
	}
	unchanged(before)
	unknown := generatorDocument()
	firstRequirement(t, unknown)["id"] = "req.demo.ffffffffffff"
	advisorFixture(t, root, advisorOutput(t, directory, unknown), 5)
	digest = wholeReview(t, root, reviewPhaseImplementation).Digest
	before = projectFiles(t, root)
	extra = expect(hostRecorderRequest(handler, http.MethodPost, "api/advise", adviseBody(digest)),
		http.StatusUnprocessableEntity, "invalid")
	var problems []AdvisoryProblem
	if json.Unmarshal(extra["problems"], &problems) != nil || len(problems) != 1 ||
		problems[0] != (AdvisoryProblem{
			Code: advisoryUnknownRequirement, Path: "requirements[0].id",
			Message: "req.demo.ffffffffffff is not a requirement of this review",
		}) {
		t.Fatalf("problems = %s", extra["problems"])
	}
	unchanged(before)
	expect(hostRecorderRequest(handler, http.MethodPost, "api/advisory", ""),
		http.StatusMethodNotAllowed, "bad_request")
	expect(hostRecorderRequest(handler, http.MethodGet, "api/advise", ""), http.StatusMethodNotAllowed, "bad_request")
	expect(hostRecorderRequest(handler, http.MethodPost, "api/advise", "{"), http.StatusBadRequest, "bad_request")
	expect(hostRecorderRequest(handler, http.MethodPost, "api/advise", `{"change":"example","phase":"plan"}`),
		http.StatusBadRequest, "bad_request")
	expect(hostRecorderRequest(handler, http.MethodPost, "api/advise",
		`{"change":"example","phase":"review","digest":"d"}`), http.StatusBadRequest, "bad_request")
	expect(hostRecorderRequest(handler, http.MethodGet, "api/advisory?change=missing&phase=plan", ""),
		http.StatusNotFound, "unavailable")
	cancelled := httptest.NewRecorder()
	writeAdvisoryFailure(cancelled, context.Canceled)
	expect(cancelled, http.StatusServiceUnavailable, "cancelled")
}

// @verifies scn.advisoryreview.fff914192620.unit
func TestAbortingTheRequestStopsTheAdvisor(t *testing.T) {
	root := advisoryFixture(t)
	directory := t.TempDir()
	pidFile := filepath.Join(directory, "sleep.pid")
	advisorFixture(t, root, "sleep 30 & echo $! > '"+pidFile+"'; wait", 60)
	digest := wholeReview(t, root, reviewPhaseImplementation).Digest
	ctx, cancel := context.WithCancel(context.Background())
	request := httptest.NewRequest(http.MethodPost, "/secret/api/advise",
		strings.NewReader(adviseBody(digest))).WithContext(ctx)
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		serveAdvise(hostRouteContext{Root: root, Actor: hostActor{Via: localReviewVia}}, response, request)
		close(done)
	}()
	var pid int
	for range 200 {
		if content, err := os.ReadFile(pidFile); err == nil && strings.HasSuffix(string(content), "\n") {
			pid, _ = strconv.Atoi(strings.TrimSpace(string(content)))
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if pid == 0 {
		cancel()
		t.Fatal("the advisor did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the request did not end after it was aborted")
	}
	if !processGone(pid) {
		t.Fatalf("the advisor's child %d still runs", pid)
	}
	if code, _ := hostErrorOf(t, response.Body.Bytes()); code != "cancelled" ||
		fileExists(advisoryFile(root, "example", "implementation")) {
		t.Fatalf("aborted: %d %s", response.Code, response.Body.String())
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("the context was not cancelled")
	}
}
