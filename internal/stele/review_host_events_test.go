package stele

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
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

// feedIDs are the IDs of a feed's events, in order.
func feedIDs(feed EventFeed) []string {
	ids := make([]string, 0, len(feed.Events))
	for _, event := range feed.Events {
		ids = append(ids, event.ID)
	}
	return ids
}

// @verifies scn.agentevents.8c6d3c9431ab.unit
func TestTheWorkspaceListsOnlyTheNewestEventsOfAChange(t *testing.T) {
	root := threeEntryPlan(t)
	writeFixture(t, root, "openspec/changes/other/proposal.md", "## Why\n\nOther.\n")
	ids := make([]string, 0, 5)
	for index := range 5 {
		at := "2026-10-03T10:00:0" + string(rune('0'+index)) + ".000Z"
		ids = append(ids, writeEventFixture(t, root, "example", EventV1{Kind: eventUIApproved, Digest: "sha256:x"},
			at).ID)
	}
	writeEventFixture(t, root, "other", EventV1{Kind: eventUIApproved, Digest: "sha256:x"}, "2026-10-03T10:00:09.000Z")
	handler := advisoryWorkspaceHandler(t, root)
	for query, want := range map[string][]string{
		"change=example&limit=2":  ids[3:],
		"change=example&limit=50": ids,
		"change=example":          ids,
	} {
		var feed EventFeed
		response := hostRecorderRequest(handler, http.MethodGet, "api/events?"+query, "")
		if response.Code != http.StatusOK || !decodeJSONString(response.Body.String(), &feed) ||
			!slices.Equal(feedIDs(feed), want) || feed.Cursor != want[len(want)-1] {
			t.Errorf("%s: %d %s", query, response.Code, response.Body.String())
		}
	}
}

// @verifies scn.agentevents.b0cb389b34d6.unit
func TestTheWorkspaceRefusesALimitThatIsNotAPositiveNumber(t *testing.T) {
	handler := advisoryWorkspaceHandler(t, threeEntryPlan(t))
	for _, limit := range []string{"0", "-1", "many", "", "99999999999999999999"} {
		if response := hostRecorderRequest(handler, http.MethodGet, "api/events?limit="+limit,
			""); response.Code != http.StatusBadRequest {
			t.Errorf("limit %q = %d %s", limit, response.Code, response.Body.String())
		}
	}
}

// approvalBodyFor approves the named evidence entries of example at the
// plan's current digest.
func approvalBodyFor(t *testing.T, root string, ids []string, extra string) string {
	t.Helper()
	encoded, _ := json.Marshal(ids)
	return `{"phase":"plan","scope":{"kind":"change","id":"example"},"selection":{},"reviewer":"Ada",` +
		`"evidenceIds":` + string(encoded) + `,"expectedDigest":"` + planDigest(t, root) + `"` + extra + `}`
}

// @verifies scn.agentrequests.161e21754a25.unit
func TestAnApprovalResponseNamesTheImplementRequestItOpened(t *testing.T) {
	root := threeEntryPlan(t)
	handler := advisoryWorkspaceHandler(t, root)
	type answer struct {
		Digest           string         `json:"digest"`
		ImplementRequest map[string]any `json:"implementRequest"`
	}
	approve := func(body string) (int, answer) {
		response := hostRecorderRequest(handler, http.MethodPost, "api/approve", body)
		var decoded answer
		decodeJSONString(response.Body.String(), &decoded)
		return response.Code, decoded
	}
	code, first := approve(approvalBodyFor(t, root, []string{evidenceScenarioID + ".unit"},
		`,"startImplementation":true`))
	opened := ListRequests(root, "example", []string{requestOpen}).Requests
	if code != http.StatusOK || len(opened) != 1 || first.Digest == "" ||
		!reflect.DeepEqual(first.ImplementRequest, map[string]any{"opened": true, "id": opened[0].ID}) {
		t.Fatalf("with the intent: %d %#v, requests %#v", code, first, opened)
	}
	code, second := approve(approvalBodyFor(t, root, []string{otherScenarioID + ".unit"}, ""))
	if code != http.StatusOK || !reflect.DeepEqual(second.ImplementRequest, map[string]any{"opened": false}) {
		t.Fatalf("without the intent: %d %#v", code, second)
	}
	stale := hostRecorderRequest(handler, http.MethodPost, "api/approve",
		strings.Replace(approvalBodyFor(t, root, []string{evidenceScenarioID + ".e2e"}, ""), planDigest(t, root),
			"sha256:"+strings.Repeat("0", 64), 1))
	if stale.Code != http.StatusConflict || strings.Contains(stale.Body.String(), "implementRequest") {
		t.Fatalf("refused approval: %d %s", stale.Code, stale.Body.String())
	}
}

// @verifies scn.agentrequests.be06f78bf578.unit
func TestEachViewerIsToldWhichRequestsTheyMayWithdraw(t *testing.T) {
	root := threeEntryPlan(t)
	own, done := createScenarioRequest(t, root), createScenarioRequest(t, root)
	other, err := CreateRequest(RequestCreation{
		Root: root, Change: "example", Phase: reviewPhasePlan, Kind: requestImplement,
		Target: RequestTarget{Kind: "change"}, Note: "Implement it", Digest: planDigest(t, root),
		Requester: EventActor{Via: "local-review", Name: "Ben"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := claimAs(root, done.ID, "claude-code"); err != nil {
		t.Fatal(err)
	}
	if _, err := AnswerRequest(RequestAction{
		Root: root, Request: done.ID, Actor: EventActor{Name: "claude-code"}, State: requestDone, Summary: "Done",
	}); err != nil {
		t.Fatal(err)
	}
	handler := advisoryWorkspaceHandler(t, root)
	adas := withdrawFlags(t, hostRecorderRequest(handler, http.MethodGet, "api/requests?reviewer=%20Ada", ""))
	if !reflect.DeepEqual(adas, map[string]bool{own.ID: true, other.ID: false, done.ID: false}) {
		t.Fatalf("Ada's flags = %v", adas)
	}
	original := gitUserName
	t.Cleanup(func() { gitUserName = original })
	gitUserName = func(string) string { return "Ben" }
	bens := withdrawFlags(t, hostRecorderRequest(handler, http.MethodGet, "api/requests", ""))
	if !reflect.DeepEqual(bens, map[string]bool{own.ID: false, other.ID: true, done.ID: false}) {
		t.Fatalf("the Git user's flags = %v", bens)
	}
	created := hostRecorderRequest(handler, http.MethodPost, "api/requests", `{"change":"example","phase":"plan",`+
		`"kind":"implement","target":{"kind":"change"},"note":"Again","digest":"`+planDigest(t, root)+
		`","reviewer":"Ada"}`)
	var request ListedRequest
	if !decodeJSONString(created.Body.String(), &request) || request.CanWithdraw == nil || !*request.CanWithdraw {
		t.Fatalf("created request: %d %s", created.Code, created.Body.String())
	}
	withdrawn := hostRecorderRequest(handler, http.MethodPost, "api/requests/withdraw",
		`{"request":"`+request.ID+`","reviewer":"Ada"}`)
	if !decodeJSONString(withdrawn.Body.String(), &request) || request.CanWithdraw == nil || *request.CanWithdraw {
		t.Fatalf("withdrawn request: %d %s", withdrawn.Code, withdrawn.Body.String())
	}
	if listed := ListRequests(root, "", nil).Requests; listed[0].CanWithdraw != nil {
		t.Fatalf("a listing without a viewer carries canWithdraw: %#v", listed[0])
	}
}

// withdrawFlags are the canWithdraw values of a requests response by ID.
func withdrawFlags(t *testing.T, response *httptest.ResponseRecorder) map[string]bool {
	t.Helper()
	var list RequestList
	if response.Code != http.StatusOK || !decodeJSONString(response.Body.String(), &list) {
		t.Fatalf("requests: %d %s", response.Code, response.Body.String())
	}
	flags := make(map[string]bool, len(list.Requests))
	for _, request := range list.Requests {
		if request.CanWithdraw == nil {
			t.Fatalf("request %s has no canWithdraw", request.ID)
		}
		flags[request.ID] = *request.CanWithdraw
	}
	return flags
}

// @verifies scn.agentrequests.be06f78bf578.unit
func TestARemoteViewerMayWithdrawOnlyTheRequestsOfItsOwnLogin(t *testing.T) {
	root := threeEntryPlan(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	handler := newReviewHostHandler(reviewHostConfig{
		backend: backend, workspace: true, root: backend.root, remote: &reviewHostRemote{
			origin: testRemoteOrigin,
			people: map[string]reviewPerson{
				"sam@example.com": {Name: "Sam Lee"}, "sam@work.example": {Name: "Sam Lee"},
			},
		},
	}, testRemoteOrigin, "secret")
	asLogin := func(login string) func(*http.Request) {
		return func(request *http.Request) { request.Header.Set(tailscaleLoginHeader, login) }
	}
	body := map[string]any{
		"change": "example", "phase": "plan", "kind": "implement", "target": map[string]string{"kind": "change"},
		"note": "Implement it", "digest": planDigest(t, root),
	}
	var mine, theirs ListedRequest
	for login, into := range map[string]*ListedRequest{"sam@example.com": &mine, "sam@work.example": &theirs} {
		response := remoteRequest(handler, http.MethodPost, "api/requests", body, asLogin(login))
		if !decodeJSONString(response.Body.String(), into) || into.CanWithdraw == nil || !*into.CanWithdraw {
			t.Fatalf("create as %s: %d %s", login, response.Code, response.Body.String())
		}
	}
	// A name the remote host would refuse for someone else is ignored when reading.
	listing := remoteRequest(handler, http.MethodGet, "api/requests?reviewer=Grace", nil, asLogin("sam@example.com"))
	if got := withdrawFlags(t, listing); !reflect.DeepEqual(got, map[string]bool{mine.ID: true, theirs.ID: false}) {
		t.Fatalf("remote flags = %v", got)
	}
}
