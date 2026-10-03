package stele

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// @verifies scn.agentevents.4195fa51e8e1.unit
func TestTheWorkspaceListsAChangesEvents(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "openspec/changes/other/proposal.md", "## Why\n\nOther.\n")
	writeEventFixture(t, root, "example", EventV1{Kind: eventUIApproved, Digest: "sha256:x"},
		"2026-10-03T10:00:00.000Z")
	writeEventFixture(t, root, "other", EventV1{Kind: eventUIApproved, Digest: "sha256:x"}, "2026-10-03T10:00:01.000Z")
	writeEventFixture(t, root, "example", EventV1{Kind: eventReviewRecorded, Digest: "sha256:x"},
		"2026-10-03T10:00:02.000Z")
	handler := advisoryWorkspaceHandler(t, root)
	response := hostRecorderRequest(handler, http.MethodGet, "api/events?change=example", "")
	var feed EventFeed
	if response.Code != http.StatusOK || !decodeJSONString(response.Body.String(), &feed) ||
		!slices.Equal(eventKindsOf(feed), []string{eventUIApproved + " example", eventReviewRecorded + " example"}) {
		t.Fatalf("events: %d %s", response.Code, response.Body.String())
	}
	if routes := sessionRoutes(t, handler); !slices.Contains(routes, "api/events") {
		t.Fatalf("session routes = %v", routes)
	}
	kinds := hostRecorderRequest(handler, http.MethodGet, "api/events?kind=review.recorded", "")
	if !decodeJSONString(kinds.Body.String(), &feed) || len(feed.Events) != 1 {
		t.Fatalf("by kind: %s", kinds.Body.String())
	}
	for path, status := range map[string]int{
		"api/events?since=yesterday": http.StatusBadRequest,
	} {
		if got := hostRecorderRequest(handler, http.MethodGet, path, ""); got.Code != status {
			t.Errorf("%s = %d %s", path, got.Code, got.Body.String())
		}
	}
	for _, path := range []string{"api/events", "api/requests/withdraw"} {
		request := hostRecorderRequest(handler, http.MethodDelete, path, "")
		if request.Code != http.StatusMethodNotAllowed && request.Code != http.StatusForbidden {
			t.Errorf("DELETE %s = %d", path, request.Code)
		}
	}
	if got := hostRecorderRequest(handler, http.MethodPut, "api/requests",
		"{}"); got.Code != http.StatusMethodNotAllowed &&
		got.Code != http.StatusForbidden {
		t.Errorf("PUT api/requests = %d", got.Code)
	}
}

// @verifies scn.agentrequests.2cc07808391c.unit
func TestARemoteReviewerCreatesAndWithdrawsARequest(t *testing.T) {
	root := threeEntryPlan(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	handler := remoteWorkspaceHandler(backend, backend.root)
	body := map[string]any{
		"change": "example", "phase": "plan", "kind": "implement", "target": map[string]string{"kind": "change"},
		"note": "Implement the loan rules", "digest": planDigest(t, root),
	}
	response := remoteRequest(handler, http.MethodPost, "api/requests", body, nil)
	var created ListedRequest
	if response.Code != http.StatusOK || !decodeJSONString(response.Body.String(), &created) ||
		created.Requester != (EventActor{Via: "remote-review", Name: "jensvansteen", Login: "jens@example.com"}) {
		t.Fatalf("remote create: %d %s", response.Code, response.Body.String())
	}
	unlisted := remoteRequest(handler, http.MethodPost, "api/requests", body, func(request *http.Request) {
		request.Header.Set(tailscaleLoginHeader, "someone@example.com")
	})
	if unlisted.Code != http.StatusForbidden || len(ListRequests(root, "", nil).Requests) != 1 {
		t.Fatalf("unlisted login: %d %s", unlisted.Code, unlisted.Body.String())
	}
	other := remoteRequest(handler, http.MethodPost, "api/requests", map[string]any{
		"change": "example", "phase": "plan", "kind": "implement", "target": map[string]string{"kind": "change"},
		"note": "x", "digest": planDigest(t, root), "reviewer": "Grace",
	}, nil)
	if other.Code != http.StatusForbidden {
		t.Fatalf("naming someone else: %d %s", other.Code, other.Body.String())
	}
	for name, test := range map[string]struct {
		body   map[string]any
		status int
	}{
		"stale": {
			map[string]any{
				"change": "example", "phase": "plan", "kind": "implement",
				"target": map[string]string{"kind": "change"}, "note": "x", "digest": "sha256:" + strings.Repeat("0",
					64),
			},
			http.StatusConflict,
		},
		"unresolved": {map[string]any{
			"change": "example", "phase": "plan", "kind": "implement",
			"target": map[string]string{"kind": "scenario", "id": "scn.demo.000000000000"}, "note": "x",
			"digest": planDigest(t, root),
		}, http.StatusBadRequest},
		"malformed": {map[string]any{"unknown": true}, http.StatusBadRequest},
	} {
		if got := remoteRequest(handler, http.MethodPost, "api/requests", test.body, nil); got.Code != test.status {
			t.Errorf("%s: %d %s", name, got.Code, got.Body.String())
		}
	}
	withdrawn := remoteRequest(handler, http.MethodPost, "api/requests/withdraw", map[string]any{"request": created.ID},
		nil)
	if withdrawn.Code != http.StatusOK || !decodeJSONString(withdrawn.Body.String(), &created) ||
		created.State != requestWithdrawn {
		t.Fatalf("withdraw: %d %s", withdrawn.Code, withdrawn.Body.String())
	}
	again := remoteRequest(handler, http.MethodPost, "api/requests/withdraw", map[string]any{"request": created.ID},
		nil)
	if again.Code != http.StatusConflict {
		t.Fatalf("second withdrawal: %d %s", again.Code, again.Body.String())
	}
	for _, payload := range []map[string]any{{"unknown": true}, {"request": created.ID, "reviewer": "Grace"}} {
		if got := remoteRequest(handler, http.MethodPost, "api/requests/withdraw", payload, nil); got.Code < 400 {
			t.Errorf("withdraw %v = %d", payload, got.Code)
		}
	}
}
