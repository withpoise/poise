package stele

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpDecode decodes a tool's structured content.
func mcpDecode(t *testing.T, result *mcp.CallToolResult, value any) {
	t.Helper()
	if result.IsError {
		t.Fatalf("tool failed: %s", mcpResultText(t, result))
	}
	content, _ := json.Marshal(result.StructuredContent)
	if err := json.Unmarshal(content, value); err != nil {
		t.Fatal(err)
	}
}

// @verifies scn.agentevents.4d76f53a87ca.unit
func TestMCPListsTheEventsAfterACursor(t *testing.T) {
	root := reviewFixture(t)
	_, session := mcpRealBackend(t, root)
	var first EventFeed
	mcpDecode(t, callMCPTool(t, session, "stele_list_events", map[string]any{}), &first)
	recordDecision(t, root, ReviewSelection{}, "approved")
	var next EventFeed
	mcpDecode(t, callMCPTool(t, session, "stele_list_events", map[string]any{
		"since":  first.Cursor,
		"change": "example", "kinds": []string{eventReviewRecorded},
	}), &next)
	if len(first.Events) != 0 || len(next.Events) != 1 || next.Events[0].Kind != eventReviewRecorded ||
		next.Cursor != next.Events[0].ID {
		t.Fatalf("first = %#v, next = %#v", first, next)
	}
	if result := callMCPTool(t, session, "stele_list_events", map[string]any{"since": "yesterday"}); !result.IsError {
		t.Fatal("a malformed cursor was accepted")
	}
}

// @verifies scn.agentrequests.3f62b3a5f967.unit
func TestMCPClaimsAndAnswersARequest(t *testing.T) {
	root := threeEntryPlan(t)
	request := createScenarioRequest(t, root)
	_, session := mcpRealBackend(t, root)
	var list RequestList
	mcpDecode(t, callMCPTool(t, session, "stele_list_requests", map[string]any{"states": []string{"open"}}), &list)
	if len(list.Requests) != 1 || list.Requests[0].ID != request.ID {
		t.Fatalf("open requests = %#v", list)
	}
	var claimed, answered ListedRequest
	mcpDecode(t, callMCPTool(t, session, "stele_claim_request", map[string]any{
		"request": request.ID, "claimant": "claude-code",
	}), &claimed)
	mcpDecode(t, callMCPTool(t, session, "stele_answer_request", map[string]any{
		"request": request.ID, "claimant": "claude-code", "state": "declined", "summary": "Out of scope",
	}), &answered)
	feed := mustEvents(t, root, EventQuery{Kinds: []string{eventRequestClaimed, eventRequestAnswered}})
	if claimed.State != requestClaimed || answered.State != requestDeclined || len(feed.Events) != 2 ||
		feed.Events[0].Actor.Via != "mcp" || feed.Events[1].Actor.Via != "mcp" {
		t.Fatalf("claimed = %#v, answered = %#v, events = %#v", claimed, answered, feed.Events)
	}
	for _, tool := range listMCPTools(t, session) {
		if strings.Contains(tool.Name, "request") && !slices.Contains([]string{
			"stele_list_requests", "stele_claim_request", "stele_answer_request",
		}, tool.Name) {
			t.Fatalf("unexpected request tool %s", tool.Name)
		}
	}
}
