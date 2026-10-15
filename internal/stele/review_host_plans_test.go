package stele

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// planCalls records what the repository plan routes asked of the repository.
type planCalls struct {
	listed  int
	opened  []PlanOpenRequest
	removed []string
}

// stubPlanSessions replaces what a host's plan routes reach with recording
// stand-ins: nothing is listed, materialized or removed for real.
func stubPlanSessions(t *testing.T, handler *reviewHostHandler, opened planOpened) *planCalls {
	t.Helper()
	calls := &planCalls{}
	sessions := handler.sessions
	sessions.list = func(string) (PlanCatalogV1, error) {
		calls.listed++
		return PlanCatalogV1{SchemaVersion: planCatalogSchemaVersion, Items: []PlanItem{}}, nil
	}
	sessions.open = func(_ string, request PlanOpenRequest) (planOpened, error) {
		calls.opened = append(calls.opened, request)
		return opened, nil
	}
	sessions.remove = func(_, path string) error {
		calls.removed = append(calls.removed, path)
		return nil
	}
	sessions.newBackend = func(string) (mcpReviewBackend, error) {
		return &fakeMCPBackend{snapshot: fakeSnapshot()}, nil
	}
	return calls
}

// @verifies scn.repositoryplans.76236f9276e4.unit
func TestARemoteReviewerCannotStartWorkOrRemoveWorktrees(t *testing.T) {
	root := pendingPlanFixture(t)
	handler, _ := remoteWorkspaceHandler(&fakeMCPBackend{snapshot: fakeSnapshot()}, root).(*reviewHostHandler)
	review := planOpened{
		root: t.TempDir(), kind: planWorktreeReview, branch: "other", head: strings.Repeat("c", 40),
		readOnly: true,
	}
	calls := stubPlanSessions(t, handler, review)
	item := PlanItemIdentity{Source: planSourceBranch, Branch: "other", ChangeID: "example"}

	work := remoteRequest(handler, http.MethodPost, "api/plans/open", PlanOpenRequest{
		Item: item, ExpectedHead: review.head, Mode: planModeWork,
	}, nil)
	removal := remoteRequest(handler, http.MethodPost, "api/plans/remove", map[string]string{"path": review.root}, nil)
	switch {
	case work.Code != http.StatusForbidden || !strings.Contains(work.Body.String(), "local_only"):
		t.Fatalf("work = %d %s", work.Code, work.Body.String())
	case removal.Code != http.StatusForbidden || !strings.Contains(removal.Body.String(), "local_only"):
		t.Fatalf("remove = %d %s", removal.Code, removal.Body.String())
	case len(calls.opened) != 0 || len(calls.removed) != 0:
		t.Fatalf("a refused request reached the repository: %#v", calls)
	}

	if listing := remoteRequest(handler, http.MethodGet, "api/plans", nil, nil); listing.Code != http.StatusOK ||
		calls.listed != 1 {
		t.Fatalf("list = %d %s", listing.Code, listing.Body.String())
	}
	opened := remoteRequest(handler, http.MethodPost, "api/plans/open", PlanOpenRequest{
		Item: item, ExpectedHead: review.head, Mode: planModeReview,
	}, nil)
	var answer planOpenAnswer
	if opened.Code != http.StatusOK || json.Unmarshal(opened.Body.Bytes(), &answer) != nil ||
		len(calls.opened) != 1 || !answer.Checkout.ReadOnly || answer.Checkout.OriginPath != "/secret/" {
		t.Fatalf("review = %d %s", opened.Code, opened.Body.String())
	}
	token := strings.Trim(answer.Path, "/")
	session := remoteRequest(handler, http.MethodGet, "api/session", nil, func(request *http.Request) {
		request.URL.Path = "/" + token + "/api/session"
	})
	var described workspaceSession
	if session.Code != http.StatusOK || json.Unmarshal(session.Body.Bytes(), &described) != nil ||
		described.Checkout.Kind != planWorktreeReview || !described.Checkout.ReadOnly ||
		slices.Contains(described.Routes, "api/approve") || !described.Remote {
		t.Fatalf("review session = %d %s", session.Code, session.Body.String())
	}
}

// localPlanRequest sends a local request for a path below the host's token,
// or, starting with a slash, for another session's path.
func localPlanRequest(handler *reviewHostHandler, method, path string, payload any) (int, string) {
	if !strings.HasPrefix(path, "/") {
		path = "/" + handler.token + "/" + path
	}
	body, _ := json.Marshal(payload) // Test payloads always encode.
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	request.Host, request.RemoteAddr = handler.address, "127.0.0.1:53000"
	if method == http.MethodPost {
		request.Header.Set("Origin", handler.origin)
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response.Code, response.Body.String()
}

func TestPlanRoutesAnswerEveryOutcome(t *testing.T) {
	root := pendingPlanFixture(t)
	handler := newReviewHostHandler(reviewHostConfig{
		backend: &fakeMCPBackend{snapshot: fakeSnapshot()}, workspace: true, root: root,
	}, "http://127.0.0.1:7000", "secret")
	served := planOpened{root: root, kind: planCheckoutServed}
	calls := stubPlanSessions(t, handler, served)

	for _, check := range []struct {
		method, path string
		payload      any
		status       int
		contains     string
	}{
		{http.MethodPost, "api/plans", nil, http.StatusMethodNotAllowed, "method_not_allowed"},
		{http.MethodGet, "api/plans/open", nil, http.StatusMethodNotAllowed, "method_not_allowed"},
		{http.MethodGet, "api/plans/remove", nil, http.StatusMethodNotAllowed, "method_not_allowed"},
		{http.MethodPost, "api/plans/open", map[string]any{"unknown": true}, http.StatusBadRequest, "bad_request"},
		{http.MethodPost, "api/plans/remove", map[string]any{"path": ""}, http.StatusBadRequest, "bad_request"},
		{http.MethodPost, "api/plans/open", PlanOpenRequest{
			Item: PlanItemIdentity{Source: planSourceWorkingTree}, Mode: planModeReview,
		}, http.StatusOK, `"/secret/"`},
		{http.MethodPost, "api/plans/remove", map[string]string{"path": root}, http.StatusOK, "removed"},
	} {
		if status, body := localPlanRequest(handler, check.method, check.path, check.payload); status != check.status ||
			!strings.Contains(body, check.contains) {
			t.Fatalf("%s %s = %d %s", check.method, check.path, status, body)
		}
	}
	if len(calls.removed) != 1 {
		t.Fatalf("removed = %v", calls.removed)
	}

	handler.sessions.list = func(string) (PlanCatalogV1, error) { return PlanCatalogV1{}, errors.New("no checkout") }
	handler.sessions.open = func(string, PlanOpenRequest) (planOpened, error) {
		return planOpened{}, conflictOf("moved", "branch other moved", "abc")
	}
	handler.sessions.remove = func(string, string) error { return errors.New("not created by Stele") }
	if status, body := localPlanRequest(handler, http.MethodGet, "api/plans", nil); status !=
		http.StatusUnprocessableEntity || !strings.Contains(body, "no checkout") {
		t.Fatalf("failed list = %d %s", status, body)
	}
	open := PlanOpenRequest{Item: PlanItemIdentity{Source: planSourceBranch}, Mode: planModeReview}
	if status, body := localPlanRequest(handler, http.MethodPost, "api/plans/open", open); status !=
		http.StatusConflict || !strings.Contains(body, `"currentHead":"abc"`) {
		t.Fatalf("conflict = %d %s", status, body)
	}
	if status, body := localPlanRequest(handler, http.MethodPost, "api/plans/remove", map[string]string{
		"path": root,
	}); status != http.StatusConflict || !strings.Contains(body, "refused") {
		t.Fatalf("refused removal = %d %s", status, body)
	}
	handler.sessions.open = func(string, PlanOpenRequest) (planOpened, error) {
		return planOpened{}, errors.New("git failed")
	}
	if status, body := localPlanRequest(handler, http.MethodPost, "api/plans/open", open); status !=
		http.StatusUnprocessableEntity || !strings.Contains(body, "git failed") {
		t.Fatalf("failed open = %d %s", status, body)
	}
	work := planOpened{root: t.TempDir(), kind: planWorktreeWork, branch: "busy"}
	handler.sessions.open = func(string, PlanOpenRequest) (planOpened, error) { return work, nil }
	handler.sessions.newBackend = func(string) (mcpReviewBackend, error) { return nil, errors.New("no project") }
	if status, body := localPlanRequest(handler, http.MethodPost, "api/plans/open", open); status !=
		http.StatusUnprocessableEntity || !strings.Contains(body, "no project") {
		t.Fatalf("failed session = %d %s", status, body)
	}
}

func TestReadOnlySessionsRefuseEveryDecision(t *testing.T) {
	root := pendingPlanFixture(t)
	handler := newReviewHostHandler(reviewHostConfig{
		backend: &fakeMCPBackend{snapshot: fakeSnapshot()}, workspace: true, root: root,
	}, "http://127.0.0.1:7000", "secret")
	stubPlanSessions(t, handler, planOpened{})
	review, err := handler.sessions.session(handler, planOpened{
		root: root, kind: planWorktreeReview, head: strings.Repeat("d", 40), readOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range []string{"api/approve", "api/record", "api/run", "api/archive", "api/annotations"} {
		status, body := localPlanRequest(handler, http.MethodPost, "/"+review.token+"/"+route, map[string]any{})
		if status != http.StatusForbidden || !strings.Contains(body, "read_only") {
			t.Fatalf("%s = %d %s", route, status, body)
		}
	}
	if status, body := localPlanRequest(handler, http.MethodGet, "/"+review.token+"/api/ui-approve", nil); status !=
		http.StatusForbidden {
		t.Fatalf("ui-approve = %d %s", status, body)
	}
	plan := "/" + review.token + "/api/snapshot?change=example&phase=plan"
	if status, _ := localPlanRequest(handler, http.MethodGet, plan, nil); status !=
		http.StatusOK {
		t.Fatalf("plan = %d", status)
	}
	if status, _ := localPlanRequest(handler, http.MethodGet,
		"/"+review.token+"/api/snapshot?change=example&phase=implementation", nil); status != http.StatusOK {
		t.Fatalf("implementation without commands = %d", status)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"ui":{"adapter":{"command":["true"]}}}`)
	if reason := repositoryCommandReason(root); !strings.Contains(reason, "commands") {
		t.Fatalf("reason = %q", reason)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"targets":{"web":{"tags":["a"]}}}`)
	if reason := repositoryCommandReason(root); reason != "" {
		t.Fatalf("reason without commands = %q", reason)
	}
	writeFixture(t, root, "stele.config.json", `{`)
	if reason := repositoryCommandReason(root); !strings.Contains(reason, "cannot be read") {
		t.Fatalf("unreadable reason = %q", reason)
	}
	if same, err := handler.sessions.session(handler, planOpened{
		root: root, kind: planWorktreeReview,
		readOnly: true,
	}); err != nil || same != review {
		t.Fatalf("the session was not reused: %v", err)
	}
	handler.sessions.forget(root)
	if handler.sessions.handler(review.token) != nil || handler.sessions.handler("secret") == nil {
		t.Fatal("forget dropped the wrong sessions")
	}
	if status, _ := localPlanRequest(handler, http.MethodGet, "/"+review.token+"/api/session", nil); status !=
		http.StatusForbidden {
		t.Fatalf("forgotten session = %d", status)
	}
}

func TestOnlyAWorkspaceHostHasPlanSessions(t *testing.T) {
	handler := newReviewHostHandler(reviewHostConfig{backend: &fakeMCPBackend{snapshot: fakeSnapshot()}},
		"http://127.0.0.1:7000", "secret")
	if handler.sessions != nil || handler.routeSession(nil, nil) {
		t.Fatal("a scoped host has plan sessions")
	}
	if routes := handler.grantedRoutes([]string{"api/plans", "api/session"}); !slices.Equal(routes,
		[]string{"api/session"}) {
		t.Fatalf("routes = %v", routes)
	}
}
