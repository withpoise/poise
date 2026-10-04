package stele

import (
	"io"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpAnnotationsInput is the input of stele_list_annotations.
type mcpAnnotationsInput struct {
	Change string `json:"change"`
}

// mcpClearAnnotationsInput is the input of stele_clear_annotations.
type mcpClearAnnotationsInput struct {
	Change string   `json:"change"`
	IDs    []string `json:"ids"`
}

// addMCPAnnotationTools registers the reviewer note tools. No tool creates
// an annotation: a note is what a person said to the agent.
//
// @implements req.reviewerannotations.88617b413906
func addMCPAnnotationTools(server *mcp.Server, backend mcpReviewBackend, stderr io.Writer) {
	addCoordinationTool(server, backend, stderr, readTool("stele_list_annotations",
		"List the reviewer's open notes, with the quoted text and the text at each anchor now; a note is context "+
			"for you, never a decision", annotationsInputSchema()),
		func(root string, input mcpAnnotationsInput) (any, error) {
			return ListNotes(root, input.Change)
		})
	addCoordinationTool(server, backend, stderr, mutationTool("stele_clear_annotations",
		"Clear the reviewer notes you addressed, by ID or all of a change's", clearAnnotationsInputSchema()),
		func(root string, input mcpClearAnnotationsInput) (any, error) {
			cleared, err := ClearNotes(root, NoteSelection(input))
			return NotesCleared{SchemaVersion: 1, Cleared: cleared}, err
		})
}

func annotationsInputSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"properties": map[string]any{"change": map[string]any{"type": "string"}},
	}
}

func clearAnnotationsInputSchema() map[string]any {
	return map[string]any{
		"type": "object", "additionalProperties": false,
		"properties": map[string]any{
			"change": map[string]any{"type": "string", "minLength": 1},
			"ids":    map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "string"}},
		},
	}
}
