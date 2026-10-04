package stele

import (
	"encoding/json"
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
