package stele

import (
	"errors"
	"net/http"
)

// init registers the annotation routes on the workspace host.
func init() {
	workspaceHostRoutes["api/annotations"] = serveAnnotations
	workspaceHostRoutes["api/annotations/clear"] = serveClearAnnotations
}

// hostAnnotationInput is the body of a note a person creates in the browser.
type hostAnnotationInput struct {
	Change   string     `json:"change"`
	Anchor   NoteAnchor `json:"anchor"`
	Note     string     `json:"note"`
	Reviewer string     `json:"reviewer"`
}

// hostClearInput is the body of a clearing: a change's annotations, or the
// named ones.
type hostClearInput struct {
	Change string   `json:"change"`
	IDs    []string `json:"ids"`
}

// serveAnnotations lists annotations, creates one for the host's actor, or
// deletes one by ID.
//
// @implements req.reviewerannotations.8463e7479c27
func serveAnnotations(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet, http.MethodHead:
		list, err := ListNotes(ctx.Root, request.URL.Query().Get("change"))
		if err != nil {
			writeAnnotationFailure(response, err)
			return
		}
		writeMachineResponse(response, list)
	case http.MethodPost:
		var input hostAnnotationInput
		if !decodeArchiveBody(response, request, &input) {
			return
		}
		author, allowed := hostRequester(ctx, response, input.Reviewer)
		if !allowed {
			return
		}
		created, err := CreateNote(NoteCreation{
			Root: ctx.Root, Change: input.Change, Anchor: input.Anchor, Note: input.Note, Author: author.Name,
		})
		if err != nil {
			writeAnnotationFailure(response, err)
			return
		}
		writeMachineResponse(response, created)
	case http.MethodDelete:
		if _, allowed := hostRequester(ctx, response, ""); allowed {
			clearAnnotations(ctx, response, NoteSelection{IDs: request.URL.Query()["id"]})
		}
	default:
		writeWorkspaceError(response, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

// serveClearAnnotations removes a change's annotations or the named ones.
//
// @implements req.reviewerannotations.8463e7479c27
func serveClearAnnotations(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeWorkspaceError(response, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		return
	}
	var input hostClearInput
	if !decodeArchiveBody(response, request, &input) {
		return
	}
	if _, allowed := hostRequester(ctx, response, ""); allowed {
		clearAnnotations(ctx, response, NoteSelection(input))
	}
}

// clearAnnotations removes annotations and answers the IDs it removed.
func clearAnnotations(ctx hostRouteContext, response http.ResponseWriter, selection NoteSelection) {
	cleared, err := ClearNotes(ctx.Root, selection)
	if err != nil {
		writeAnnotationFailure(response, err)
		return
	}
	writeMachineResponse(response, NotesCleared{SchemaVersion: 1, Cleared: cleared})
}

// writeAnnotationFailure answers a refusal with 400, an unknown annotation
// with 404, and a store that cannot be used with 500.
func writeAnnotationFailure(response http.ResponseWriter, err error) {
	var refused *NoteRefusedError
	var missing *NoteNotFoundError
	switch {
	case errors.As(err, &refused):
		writeWorkspaceError(response, http.StatusBadRequest, "bad_request", err.Error())
	case errors.As(err, &missing):
		writeWorkspaceError(response, http.StatusNotFound, "unavailable", err.Error())
	default:
		writeWorkspaceError(response, http.StatusInternalServerError, "failed", err.Error())
	}
}
