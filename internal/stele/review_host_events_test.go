package stele

import (
	"encoding/json"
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
	if request := hostRecorderRequest(handler, http.MethodDelete, "api/events",
		""); request.Code != http.StatusMethodNotAllowed &&
		request.Code != http.StatusForbidden {
		t.Errorf("DELETE api/events = %d", request.Code)
	}
	if got := hostRecorderRequest(handler, http.MethodPost, "api/events",
		"{}"); got.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST api/events = %d", got.Code)
	}
	for _, removed := range []string{"api/requests", "api/requests/withdraw"} {
		if got := hostRecorderRequest(handler, http.MethodGet, removed, ""); got.Code != http.StatusNotFound {
			t.Errorf("%s = %d", removed, got.Code)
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

// @verifies scn.agentevents.a1d9cc3b3a1e.unit
func TestAnApprovalResponseSaysWhetherItAskedAnAgentToStart(t *testing.T) {
	root := threeEntryPlan(t)
	handler := advisoryWorkspaceHandler(t, root)
	type answer struct {
		Digest              string         `json:"digest"`
		StartImplementation *bool          `json:"startImplementation"`
		ImplementRequest    map[string]any `json:"implementRequest"`
	}
	approve := func(body string) (int, answer, string) {
		response := hostRecorderRequest(handler, http.MethodPost, "api/approve", body)
		var decoded answer
		decodeJSONString(response.Body.String(), &decoded)
		return response.Code, decoded, response.Body.String()
	}
	check := func(name string, code int, got answer, raw string, want bool) {
		t.Helper()
		if code != http.StatusOK || got.Digest == "" || got.StartImplementation == nil ||
			*got.StartImplementation != want ||
			got.ImplementRequest != nil {
			t.Fatalf("%s: %d %s", name, code, raw)
		}
	}
	code, first, raw := approve(approvalBodyFor(t, root, []string{evidenceScenarioID + ".unit"},
		`,"startImplementation":true`))
	check("with the intent", code, first, raw, true)
	code, second, raw := approve(approvalBodyFor(t, root, []string{otherScenarioID + ".unit"}, ""))
	check("without the intent", code, second, raw, false)
	rejected := approvalBodyFor(t, root, nil, `,"reject":["`+evidenceScenarioID+`.e2e"],"startImplementation":true`)
	code, third, raw := approve(rejected)
	check("a rejection only", code, third, raw, false)
	stale := hostRecorderRequest(handler, http.MethodPost, "api/approve",
		strings.Replace(approvalBodyFor(t, root, []string{evidenceScenarioID + ".e2e"}, ""), planDigest(t, root),
			"sha256:"+strings.Repeat("0", 64), 1))
	if stale.Code != http.StatusConflict || strings.Contains(stale.Body.String(), "startImplementation") {
		t.Fatalf("refused approval: %d %s", stale.Code, stale.Body.String())
	}
}
