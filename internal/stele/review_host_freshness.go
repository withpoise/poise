package stele

import (
	"net/http"
	"regexp"
)

// init registers the freshness route on the workspace host.
func init() {
	workspaceHostRoutes["api/freshness"] = serveFreshness
}

// freshnessDigestPattern is the form of both identities of a project response.
var freshnessDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

const (
	freshnessUnchanged = "unchanged"
	freshnessRefresh   = "refresh"
)

// workspaceFreshness is the hint of the freshness route.
type workspaceFreshness struct {
	SchemaVersion int    `json:"schemaVersion"`
	State         string `json:"state"`
}

// projectFreshness is implemented by a backend that retains a complete
// project snapshot it can compare with a caller's identities.
type projectFreshness interface {
	ProjectFresh(digest, inputDigest string) bool
}

// ProjectFresh reports whether the retained complete project snapshot has
// both identities and every input it was composed from is unchanged. It
// answers false without composing anything when it cannot prove that.
//
// @implements req.workspacefreshness.d18bc711b898 Check a displayed project identity
// @implements req.workspacefreshness.52e3b5b23f36 Keep freshness checks read-only and bounded
func (backend *diskMCPReviewBackend) ProjectFresh(digest, inputDigest string) bool {
	if backend.cache == nil {
		return false
	}
	return backend.cache.observe("project", func(value any) bool {
		snapshot, complete := value.(ProjectSnapshotV1)
		return complete && snapshot.Digest == digest && snapshot.Repository.InputDigest == inputDigest
	})
}

// serveFreshness answers whether the project a caller displays may still be
// current. The guards of the host have accepted the request; the identities
// are validated before any project input is touched.
//
// @implements req.workspacefreshness.d18bc711b898 Check a displayed project identity
// @implements req.workspacefreshness.92c3656987f6 Preserve workspace authentication and compatibility
func serveFreshness(ctx hostRouteContext, response http.ResponseWriter, request *http.Request) {
	if !allowHostGet(response, request) {
		return
	}
	query := request.URL.Query()
	digests := [2]string{}
	for position, name := range []string{"digest", "inputDigest"} {
		values := query[name]
		if len(values) != 1 || !freshnessDigestPattern.MatchString(values[0]) {
			writeWorkspaceError(response, http.StatusBadRequest, "bad_request",
				name+" must be given once as a sha256: digest of 64 lowercase hexadecimal characters.")
			return
		}
		digests[position] = values[0]
	}
	state := freshnessRefresh
	if backend, offered := ctx.Backend.(projectFreshness); offered && backend.ProjectFresh(digests[0], digests[1]) {
		state = freshnessUnchanged
	}
	writeHostJSON(response, workspaceFreshness{SchemaVersion: 1, State: state})
}
