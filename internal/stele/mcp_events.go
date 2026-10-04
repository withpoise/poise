package stele

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpEventsInput is the input of stele_list_events.
type mcpEventsInput struct {
	Since  string   `json:"since"`
	Change string   `json:"change"`
	Kinds  []string `json:"kinds"`
}

var errMCPNoProject = errors.New("this MCP server serves no project")

// addMCPCoordinationTools registers the event tool.
//
// @implements req.agentevents.ac646c983e2a
func addMCPCoordinationTools(server *mcp.Server, backend mcpReviewBackend, stderr io.Writer) {
	addCoordinationTool(server, backend, stderr, readTool("stele_list_events",
		"List the project's agent events after a cursor, without waiting", eventsInputSchema()),
		func(root string, input mcpEventsInput) (any, error) {
			return ListEvents(root, EventQuery{Since: input.Since, Change: input.Change, Kinds: input.Kinds})
		})
}

// addCoordinationTool registers one event or annotation tool: it decodes the
// input, then acts in the backend's project.
func addCoordinationTool[Input any](
	server *mcp.Server, backend mcpReviewBackend, stderr io.Writer, definition *mcp.Tool,
	handle func(root string, input Input) (any, error),
) {
	definition.OutputSchema = map[string]any{"type": "object"}
	server.AddTool(definition, mcpToolHandler(stderr, nil,
		func(_ context.Context, _ *mcp.CallToolRequest, raw json.RawMessage) (any, error) {
			var input Input
			if err := decodeMCPInput(raw, &input); err != nil {
				return nil, err
			}
			rooted, ok := backend.(rootedReviewBackend)
			if !ok {
				return nil, errMCPNoProject
			}
			return handle(rooted.projectRoot(), input)
		}))
}

func eventsInputSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"properties": map[string]any{
			"since":  map[string]any{"type": "string"},
			"change": map[string]any{"type": "string"},
			"kinds":  map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": eventKinds}},
		},
	}
}
