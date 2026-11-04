package stele

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
)

// hostArchiveRoute is a host route of the archive and UI approval services.
type hostArchiveRoute func(archiveRouteContext, http.ResponseWriter, *http.Request)

// archiveHostRoutes are the archive and UI approval routes, by the path
// below the session token.
var archiveHostRoutes = map[string]hostArchiveRoute{
	"api/archive":    serveArchive,
	"api/ui-approve": serveUIApprove,
}

// archiveRouteContext is what an archive or UI approval route needs from its
// host: the project root, which changes the host serves, and who acts. A
// remote request carries the approver the host mapped its login to.
type archiveRouteContext struct {
	root   string
	serves func(change string) bool
	actor  hostActor
}

// init registers the archive and UI approval routes on the workspace host,
// which serves every active change.
func init() {
	for path, route := range archiveHostRoutes {
		workspaceHostRoutes[path] = func(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
			route(archiveRouteContext{
				root: ctx.Root, serves: func(string) bool { return true }, actor: ctx.Actor,
			}, response, request)
		}
	}
}

// loadHostUIContext reloads the UI review after an approval; tests replace it.
var loadHostUIContext = loadUIContext

// rootedReviewBackend is a review backend that reads one project on disk.
type rootedReviewBackend interface{ projectRoot() string }

func (backend *diskMCPReviewBackend) projectRoot() string { return backend.root }

// archiveRoute serves an archive or UI approval route of a scoped host: its
// own change only, with the local review provenance.
func (host *reviewHostHandler) archiveRoute(response http.ResponseWriter, request *http.Request, path string) {
	backend, rooted := host.config.backend.(rootedReviewBackend)
	if !rooted {
		writeArchiveError(response, http.StatusNotFound, "unavailable", "This host serves no project.", nil)
		return
	}
	scope := host.config.scope
	archiveHostRoutes[path](archiveRouteContext{
		root:   backend.projectRoot(),
		serves: func(change string) bool { return scope.Kind == "change" && change == scope.ID },
		actor:  host.actor(request),
	}, response, request)
}

// writeArchiveError writes the host's error body, with the extra fields of a
// conflict or a refusal.
func writeArchiveError(response http.ResponseWriter, status int, code, message string, extra map[string]any) {
	body := map[string]any{"error": map[string]string{"code": code, "message": message}}
	maps.Copy(body, extra)
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(body)
}

// writeUnserved refuses a change the host does not serve.
func writeUnserved(response http.ResponseWriter) {
	writeArchiveError(response, http.StatusNotFound, "unavailable", "This host does not serve that change.", nil)
}

// writeMachineResponse writes a result as the command line's canonical JSON.
func writeMachineResponse(response http.ResponseWriter, value any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	writeMachineJSON(response, value)
}

// decodeArchiveBody reads a strict JSON body of at most 64 KiB.
func decodeArchiveBody(response http.ResponseWriter, request *http.Request, value any) bool {
	if !decodeHostJSON(response, request, value) {
		writeWorkspaceError(response, http.StatusBadRequest, "bad_request", "Invalid request body.")
		return false
	}
	return true
}

// actorFor is who acts: a remote request's mapped approver, otherwise the
// reviewer the browser names, otherwise the project's Git user. A remote
// request that names someone else is refused.
func (context archiveRouteContext) actorFor(response http.ResponseWriter, requested string) (ArchiveActor, bool) {
	reviewer, email, err := context.actor.personFor(context.root, requested)
	if err != nil {
		writeWorkspaceError(response, http.StatusForbidden, "forbidden", err.Error())
		return ArchiveActor{}, false
	}
	return ArchiveActor{Reviewer: reviewer, Email: email, Via: context.actor.Via, Login: context.actor.Login}, true
}

// archiveInput is the body of an archive request.
type archiveInput struct {
	Change   string `json:"change"`
	Digest   string `json:"digest"`
	Reviewer string `json:"reviewer"`
}

// serveArchive answers the archive eligibility of a change, or archives it
// at the digest the browser showed.
//
// @implements req.reviewhost.984df45e3617
// @implements req.reviewhost.753af302e451
func serveArchive(context archiveRouteContext, response http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet, http.MethodHead:
		change := request.URL.Query().Get("change")
		if !context.serves(change) {
			writeUnserved(response)
			return
		}
		eligibility, err := ComputeArchiveEligibility(context.root, change)
		if err != nil {
			writeArchiveFailure(response, err)
			return
		}
		writeMachineResponse(response, eligibility)
	case http.MethodPost:
		var input archiveInput
		if !decodeArchiveBody(response, request, &input) {
			return
		}
		if !context.serves(input.Change) {
			writeUnserved(response)
			return
		}
		actor, allowed := context.actorFor(response, input.Reviewer)
		if !allowed {
			return
		}
		actor.Via, actor.Login = viaUI, ""
		result, err := ArchiveChange(ArchiveRequest{
			Root: context.root, Change: input.Change, ExpectedDigest: input.Digest, Actor: actor,
		})
		if err != nil {
			writeArchiveFailure(response, err)
			return
		}
		writeMachineResponse(response, result)
	default:
		writeArchiveError(response, http.StatusMethodNotAllowed, "bad_request", "Method not allowed.", nil)
	}
}

// writeArchiveFailure maps a service error to its status and code.
func writeArchiveFailure(response http.ResponseWriter, err error) {
	var conflict *ReviewConflict
	var blocked *ArchiveBlockedError
	switch {
	case errors.As(err, &conflict):
		writeWorkspaceConflict(response, conflict.CurrentDigest)
	case errors.As(err, &blocked):
		writeArchiveError(response, http.StatusUnprocessableEntity, "blocked", blocked.Error(),
			map[string]any{"blockers": blocked.Eligibility.Blockers, "digest": blocked.Eligibility.Digest})
	case errors.Is(err, errArchiveUnknownChange), errors.Is(err, errNoUIPlan):
		writeArchiveError(response, http.StatusNotFound, "unavailable", err.Error(), nil)
	case errors.Is(err, errUISelection):
		writeWorkspaceError(response, http.StatusBadRequest, "invalid", err.Error())
	case errors.Is(err, errUISnapshotStale):
		writeArchiveError(response, http.StatusConflict, "stale", err.Error(), nil)
	default:
		writeArchiveError(response, http.StatusBadRequest, "bad_request", err.Error(), nil)
	}
}

// uiApproveInput is the body of a UI approval request.
type uiApproveInput struct {
	Change   string   `json:"change"`
	Phase    string   `json:"phase"`
	UIID     string   `json:"uiId"`
	Mappings []string `json:"mappings"`
	Digest   string   `json:"digest"`
	Reviewer string   `json:"reviewer"`
}

// serveUIApprove approves the UI scopes the browser names through the UI
// approval service, bound to the UI review digest the browser showed, and
// answers the refreshed UI review.
//
// @implements req.reviewhost.f71c0d876c1c
// @implements req.uiverification.54c3d4cf9e98
func serveUIApprove(context archiveRouteContext, response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeArchiveError(response, http.StatusMethodNotAllowed, "bad_request", "Method not allowed.", nil)
		return
	}
	var input uiApproveInput
	if !decodeArchiveBody(response, request, &input) {
		return
	}
	if !context.serves(input.Change) {
		writeUnserved(response)
		return
	}
	actor, allowed := context.actorFor(response, input.Reviewer)
	if !allowed {
		return
	}
	if input.UIID == "" || input.Digest == "" || !validReviewPhase(input.Phase) ||
		validateReviewer(actor.Reviewer) != nil {
		writeArchiveError(response, http.StatusBadRequest, "bad_request",
			"A UI approval needs a UI scope, a phase, the shown digest, and a reviewer.", nil)
		return
	}
	scope, err := reviewVerificationScope(context.root, diskFiles{}, ReviewScope{Kind: "change", ID: input.Change})
	if err != nil {
		writeArchiveFailure(response, err)
		return
	}
	revision, _ := gitState(context.root)
	_, err = approveUIMappings(uiApprovalRequest{
		root: context.root, scope: scope, selections: append([]string{input.UIID}, input.Mappings...),
		mode: approveAll, approver: actor.Reviewer, date: approvalDate(),
		revision: choose(revision == "uncommitted", "", revision), expectDigest: input.Digest,
		phase: input.Phase, via: viaUI, email: actor.Email, output: io.Discard,
	})
	if err != nil {
		writeArchiveFailure(response, err)
		return
	}
	report, model, err := loadHostUIContext(context.root, scope)
	if err != nil {
		writeArchiveFailure(response, err)
		return
	}
	writeHostJSON(response, composeUIReview(report, model, scope, input.Phase, uiReviewSelection{}))
}
