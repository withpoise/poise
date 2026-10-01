package stele

import (
	"context"
	"errors"
	"net/http"
)

// init registers the advisory routes on the workspace host. Only the
// workspace host serves them; api/advise is offered only when a project
// configures an advisory command.
func init() {
	workspaceHostRoutes["api/advisory"] = serveAdvisory
	workspaceHostRoutes["api/advise"] = serveAdvise
	workspaceRouteAvailable["api/advise"] = advisoryCommandConfigured
}

// advisoryCommandConfigured reports whether a project configures an
// advisory command.
func advisoryCommandConfigured(root string) bool {
	config, err := projectAdvisoryConfig(root)
	return err == nil && len(config.Command) > 0
}

// serveAdvisory answers the advisory of a change's phase as the
// whole-change snapshot carries it.
//
// @implements req.advisoryreview.9d98cccc0464
func serveAdvisory(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writeArchiveError(response, http.StatusMethodNotAllowed, "bad_request", "Method not allowed.", nil)
		return
	}
	query := request.URL.Query()
	advisory, err := currentAdvisory(ctx.Root, query.Get("change"), query.Get("phase"))
	if err != nil {
		writeAdvisoryFailure(response, err)
		return
	}
	writeMachineResponse(response, advisory)
}

// adviseInput is the body of an advisory request.
type adviseInput struct {
	Change string `json:"change"`
	Phase  string `json:"phase"`
	Digest string `json:"digest"`
}

// serveAdvise runs the configured advisory command at the digest the
// browser showed and answers the stored advisory. Aborting the request
// stops the command.
//
// @implements req.advisoryreview.9d98cccc0464
func serveAdvise(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeArchiveError(response, http.StatusMethodNotAllowed, "bad_request", "Method not allowed.", nil)
		return
	}
	var input adviseInput
	if !decodeArchiveBody(response, request, &input) {
		return
	}
	if input.Digest == "" {
		writeArchiveError(response, http.StatusBadRequest, "bad_request",
			"The request needs the displayed digest.", nil)
		return
	}
	advisory, err := GenerateAdvisory(request.Context(), AdvisoryRequest{
		Root: ctx.Root, Change: input.Change, Phase: input.Phase, ExpectedDigest: input.Digest,
		RequestedBy: AdvisoryRequester{Via: ctx.Actor.Via, Reviewer: ctx.Actor.Reviewer, Login: ctx.Actor.Login},
	})
	if err != nil {
		writeAdvisoryFailure(response, err)
		return
	}
	writeMachineResponse(response, advisory)
}

// writeAdvisoryFailure maps an advisory error to its status and code.
func writeAdvisoryFailure(response http.ResponseWriter, err error) {
	var conflict *ReviewConflict
	var failed *AdvisoryFailedError
	var invalid *AdvisoryInvalidError
	switch {
	case errors.As(err, &conflict):
		writeWorkspaceConflict(response, conflict.CurrentDigest)
	case errors.Is(err, errAdvisoryBusy):
		writeArchiveError(response, http.StatusConflict, "busy", err.Error(), nil)
	case errors.Is(err, errAdvisoryUnavailable), errors.Is(err, errArchiveUnknownChange),
		errors.Is(err, errAdvisoryMissing):
		writeArchiveError(response, http.StatusNotFound, "unavailable", err.Error(), nil)
	case errors.As(err, &failed):
		writeArchiveError(response, http.StatusUnprocessableEntity, "failed", err.Error(), nil)
	case errors.As(err, &invalid):
		writeArchiveError(response, http.StatusUnprocessableEntity, "invalid", err.Error(),
			map[string]any{"problems": invalid.Problems})
	case errors.Is(err, context.Canceled):
		writeArchiveError(response, http.StatusServiceUnavailable, "cancelled", "The request was cancelled.", nil)
	default:
		writeArchiveError(response, http.StatusBadRequest, "bad_request", err.Error(), nil)
	}
}
