package stele

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
)

// init registers the event route on the workspace host.
func init() {
	workspaceHostRoutes["api/events"] = serveEvents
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

// hostRequester is who acts through the host: a remote request's mapped
// reviewer and login, otherwise the reviewer the browser names, otherwise
// the project's Git user.
func hostRequester(ctx hostRouteContext, response http.ResponseWriter, named string) (EventActor, bool) {
	actor, allowed := archiveRouteContext{root: ctx.Root, actor: ctx.Actor}.actorFor(response, named)
	return EventActor{Via: actor.Via, Name: actor.Reviewer, Login: actor.Login}, allowed
}
