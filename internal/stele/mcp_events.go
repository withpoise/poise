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

// mcpRequestsInput is the input of stele_list_requests.
type mcpRequestsInput struct {
	Change string   `json:"change"`
	States []string `json:"states"`
}

// mcpRequestActionInput is the input of stele_claim_request and
// stele_answer_request.
type mcpRequestActionInput struct {
	Request  string   `json:"request"`
	Claimant string   `json:"claimant"`
	State    string   `json:"state"`
	Summary  string   `json:"summary"`
	Commits  []string `json:"commits"`
	Evidence []string `json:"evidence"`
}

var errMCPNoProject = errors.New("this MCP server serves no project")

// addMCPCoordinationTools registers the event and request tools. No tool
// creates a request: requests say what a person wants.
//
// @implements req.agentevents.ac646c983e2a
// @implements req.agentrequests.8a78801ff686
func addMCPCoordinationTools(server *mcp.Server, backend mcpReviewBackend, stderr io.Writer) {
	addCoordinationTool(server, backend, stderr, readTool("stele_list_events",
		"List the project's agent events after a cursor, without waiting", eventsInputSchema()),
		func(root string, input mcpEventsInput) (any, error) {
			return ListEvents(root, EventQuery{Since: input.Since, Change: input.Change, Kinds: input.Kinds})
		})
	addCoordinationTool(server, backend, stderr, readTool("stele_list_requests",
		"List the requests people made of agents, with their states", requestsInputSchema()),
		func(root string, input mcpRequestsInput) (any, error) {
			return ListRequests(root, input.Change, input.States), nil
		})
	addCoordinationTool(server, backend, stderr, mutationTool("stele_claim_request",
		"Claim an open request before working on it; one agent claims it", requestActionInputSchema(false)),
		func(root string, input mcpRequestActionInput) (any, error) {
			return ClaimRequest(mcpRequestAction(root, input))
		})
	addCoordinationTool(server, backend, stderr, mutationTool("stele_answer_request",
		"Answer a request you claimed: done, declined, or blocked; an answer never approves anything",
		requestActionInputSchema(true)),
		func(root string, input mcpRequestActionInput) (any, error) {
			return AnswerRequest(mcpRequestAction(root, input))
		})
}

// addCoordinationTool registers one event or request tool: it decodes the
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

// mcpRequestAction is a request operation an MCP client asked for.
func mcpRequestAction(root string, input mcpRequestActionInput) RequestAction {
	return RequestAction{
		Root: root, Request: input.Request, Actor: EventActor{Via: "mcp", Name: input.Claimant},
		State: input.State, Summary: input.Summary, Commits: input.Commits, Evidence: input.Evidence,
	}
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

func requestsInputSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"properties": map[string]any{
			"change": map[string]any{"type": "string"},
			"states": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": requestStates}},
		},
	}
}

func requestActionInputSchema(answer bool) map[string]any {
	properties := map[string]any{
		"request":  map[string]any{"type": "string", "minLength": 1},
		"claimant": map[string]any{"type": "string", "minLength": 1},
	}
	required := []string{"request", "claimant"}
	if answer {
		properties["state"] = map[string]any{"type": "string", "enum": requestAnswerStates}
		properties["summary"] = map[string]any{"type": "string", "minLength": 1, "maxLength": requestNoteLimit}
		properties["commits"] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
		properties["evidence"] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
		required = append(required, "state", "summary")
	}
	return map[string]any{
		"type": "object", "additionalProperties": false, "required": required,
		"properties": properties,
	}
}
