package stele

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// init registers the event and request routes on the workspace host.
func init() {
	workspaceHostRoutes["api/events"] = serveEvents
	workspaceHostRoutes["api/requests"] = serveRequests
	workspaceHostRoutes["api/requests/withdraw"] = serveWithdrawRequest
}

// serveEvents answers the event feed as `stele events --json` prints it,
// without waiting.
//
// @implements req.agentevents.75661f4d564d
func serveEvents(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
	if !allowHostGet(response, request) {
		return
	}
	query := request.URL.Query()
	limit, err := eventLimit(query)
	if err != nil {
		writeWorkspaceError(response, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	feed, err := ListEvents(ctx.Root, EventQuery{
		Since: query.Get("since"), Change: query.Get("change"),
		Kinds: query["kind"], Limit: limit,
	})
	if err != nil {
		writeWorkspaceError(response, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeMachineResponse(response, feed)
}

// eventLimit reads the optional limit query parameter: a positive whole
// number, or 0 when absent.
func eventLimit(query url.Values) (int, error) {
	if !query.Has("limit") {
		return 0, nil
	}
	limit, err := strconv.Atoi(query.Get("limit"))
	if err != nil || limit < 1 {
		return 0, errors.New("limit must be a positive whole number")
	}
	return limit, nil
}

// allowHostGet accepts only GET and HEAD.
func allowHostGet(response http.ResponseWriter, request *http.Request) bool {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writeWorkspaceError(response, http.StatusMethodNotAllowed, "bad_request", "Method not allowed.")
		return false
	}
	return true
}

// hostRequestInput is the body of a request a person creates in the
// browser.
type hostRequestInput struct {
	Change   string        `json:"change"`
	Phase    string        `json:"phase"`
	Kind     string        `json:"kind"`
	Target   RequestTarget `json:"target"`
	Note     string        `json:"note"`
	Digest   string        `json:"digest"`
	Reviewer string        `json:"reviewer"`
}

// serveRequests lists requests, or creates one for the host's actor.
//
// @implements req.agentrequests.9d7e3ab6aaa8
func serveRequests(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		if allowHostGet(response, request) {
			query := request.URL.Query()
			list := ListRequests(ctx.Root, query.Get("change"), query["state"])
			viewer := hostViewer(ctx, query.Get("reviewer"))
			for index := range list.Requests {
				markWithdrawable(&list.Requests[index], viewer)
			}
			writeMachineResponse(response, list)
		}
		return
	}
	var input hostRequestInput
	if !decodeArchiveBody(response, request, &input) {
		return
	}
	requester, allowed := hostRequester(ctx, response, input.Reviewer)
	if !allowed {
		return
	}
	created, err := CreateRequest(RequestCreation{
		Root: ctx.Root, Change: input.Change, Phase: input.Phase, Kind: input.Kind, Target: input.Target,
		Note: input.Note, Digest: input.Digest, Requester: requester,
	})
	writeRequestResult(response, created, requester, err)
}

// hostWithdrawInput is the body of a withdrawal.
type hostWithdrawInput struct {
	Request  string `json:"request"`
	Reviewer string `json:"reviewer"`
}

// serveWithdrawRequest withdraws a request for the host's actor.
//
// @implements req.agentrequests.9d7e3ab6aaa8
func serveWithdrawRequest(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeWorkspaceError(response, http.StatusMethodNotAllowed, "bad_request", "Method not allowed.")
		return
	}
	var input hostWithdrawInput
	if !decodeArchiveBody(response, request, &input) {
		return
	}
	requester, allowed := hostRequester(ctx, response, input.Reviewer)
	if !allowed {
		return
	}
	withdrawn, err := WithdrawRequest(RequestAction{Root: ctx.Root, Request: input.Request, Actor: requester})
	writeRequestResult(response, withdrawn, requester, err)
}

// hostRequester is who asks through the host: a remote request's mapped
// reviewer and login, otherwise the reviewer the browser names, otherwise
// the project's Git user.
func hostRequester(ctx hostRouteContext, response http.ResponseWriter, named string) (EventActor, bool) {
	actor, allowed := archiveRouteContext{root: ctx.Root, actor: ctx.Actor}.actorFor(response, named)
	return EventActor{Via: actor.Via, Name: actor.Reviewer, Login: actor.Login}, allowed
}

// hostViewer is who reads through the host: the identity a remote login
// maps to, otherwise the reviewer the browser names, otherwise the
// project's Git user, as for the operations that write.
func hostViewer(ctx hostRouteContext, named string) EventActor {
	if ctx.Actor.Reviewer != "" {
		return EventActor{Via: ctx.Actor.Via, Name: ctx.Actor.Reviewer, Login: ctx.Actor.Login}
	}
	name := strings.TrimSpace(named)
	if name == "" {
		name = gitUserName(ctx.Root)
	}
	return EventActor{Via: ctx.Actor.Via, Name: name}
}

// writeRequestResult answers a request operation: the request as the
// viewer sees it, a conflict with the current digest, 409 for a refusal, or
// 400.
func writeRequestResult(response http.ResponseWriter, listed ListedRequest, viewer EventActor, err error) {
	var conflict *ReviewConflict
	var refused *RequestRefusedError
	switch {
	case errors.As(err, &conflict):
		writeWorkspaceConflict(response, conflict.CurrentDigest)
	case errors.As(err, &refused):
		writeWorkspaceError(response, http.StatusConflict, "refused", err.Error())
	case err != nil:
		writeWorkspaceError(response, http.StatusBadRequest, "bad_request", err.Error())
	default:
		markWithdrawable(&listed, viewer)
		writeMachineResponse(response, listed)
	}
}
