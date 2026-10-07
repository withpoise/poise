package stele

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// readOnlyRefusedRoutes are the routes a read-only session never grants:
// every decision, approval, record, run and note-writing route, and work on
// worktrees.
var readOnlyRefusedRoutes = []string{
	"api/advise", "api/annotations/clear", "api/approve", "api/archive", "api/plans/remove", "api/record", "api/run",
	"api/ui-approve",
}

// planRoutes are the repository plan routes of a workspace host.
var planRoutes = []string{"api/plans", "api/plans/open", "api/plans/remove"}

// planSessions is a workspace host's session registry: every session token
// with the handler that serves its checkout, one per root and access.
type planSessions struct {
	mutex   sync.Mutex
	byToken map[string]*reviewHostHandler
	byRoot  map[string]string
	// served is the session of the served checkout.
	served *reviewHostHandler
	// context is the host's request context, which a new session's backend
	// binds to.
	context context.Context
	// list, open and remove reach the repository, and newBackend composes
	// the backend of a new session. Tests replace them.
	list       func(root string) (PlanCatalogV1, error)
	open       func(root string, request PlanOpenRequest) (planOpened, error)
	remove     func(root, path string) error
	newBackend func(root string) (mcpReviewBackend, error)
}

func newPlanSessions() *planSessions {
	catalog := newPlanCatalogService()
	return &planSessions{
		byToken: map[string]*reviewHostHandler{}, byRoot: map[string]string{},
		list: catalog.list, open: catalog.open, remove: removeOwnedWorktree,
		newBackend: func(root string) (mcpReviewBackend, error) { return newDiskMCPReviewBackend(root) },
	}
}

// sessionKey is the registry key of a root with its access.
func sessionKey(root string, readOnly bool) string {
	return choose(readOnly, "read\x00", "write\x00") + root
}

// register adds a handler under its token.
func (sessions *planSessions) register(handler *reviewHostHandler) {
	sessions.mutex.Lock()
	defer sessions.mutex.Unlock()
	sessions.byToken[handler.token] = handler
	sessions.byRoot[sessionKey(handler.config.root, handler.config.readOnly)] = handler.token
}

// handler is the session of a token, or nil.
func (sessions *planSessions) handler(token string) *reviewHostHandler {
	sessions.mutex.Lock()
	defer sessions.mutex.Unlock()
	return sessions.byToken[token]
}

// session returns the session that serves an opened checkout, creating it
// with its own token and backend when there is none.
//
// @implements req.repositoryplans.47dcceda24e4
func (sessions *planSessions) session(opener *reviewHostHandler, opened planOpened) (*reviewHostHandler, error) {
	sessions.mutex.Lock()
	token, known := sessions.byRoot[sessionKey(opened.root, opened.readOnly)]
	existing := sessions.byToken[token]
	sessions.mutex.Unlock()
	if known && existing != nil {
		return existing, nil
	}
	backend, err := sessions.newBackend(opened.root)
	if err != nil {
		return nil, err
	}
	if bound, binds := backend.(interface{ bindHost(context.Context) }); binds && sessions.context != nil {
		bound.bindHost(sessions.context)
	}
	config := opener.config
	config.backend, config.root, config.readOnly, config.initialDigest = backend, opened.root, opened.readOnly, ""
	config.checkout = &opened
	config.originPath = "/" + opener.token + "/"
	secret := make([]byte, 32)
	_, _ = rand.Read(secret) // crypto/rand never fails since Go 1.24.
	handler := newReviewHostHandler(config, opener.origin, hex.EncodeToString(secret))
	handler.sessions = sessions
	sessions.register(handler)
	return handler, nil
}

// forget drops the sessions of a removed worktree.
func (sessions *planSessions) forget(root string) {
	sessions.mutex.Lock()
	defer sessions.mutex.Unlock()
	for token, handler := range sessions.byToken {
		if pathWithin(root, handler.config.root) && handler.config.checkout != nil {
			delete(sessions.byToken, token)
			delete(sessions.byRoot, sessionKey(handler.config.root, handler.config.readOnly))
		}
	}
}

// routeSession answers a request for another session of the host, and
// reports whether it did.
func (host *reviewHostHandler) routeSession(response http.ResponseWriter, request *http.Request) bool {
	if host.sessions == nil {
		return false
	}
	token, _, _ := strings.Cut(strings.TrimPrefix(request.URL.Path, "/"), "/")
	if token == host.token {
		return false
	}
	other := host.sessions.handler(token)
	if other == nil {
		return false
	}
	other.ServeHTTP(response, request)
	return true
}

// refuseReadOnly refuses, before any file is read, a request a read-only
// session never grants, and reports whether it did.
//
// @implements req.repositoryplans.1aced97564b8
func (host *reviewHostHandler) refuseReadOnly(response http.ResponseWriter, request *http.Request,
	route string,
) bool {
	if !host.config.readOnly {
		return false
	}
	reading := request.Method == http.MethodGet || request.Method == http.MethodHead
	if slices.Contains(readOnlyRefusedRoutes, route) || (!reading && route != "api/plans/open") {
		writeWorkspaceError(response, http.StatusForbidden, "read_only",
			"This session is read-only: it reviews another revision and accepts no decision.")
		return true
	}
	if route == "api/snapshot" && request.URL.Query().Get("phase") == reviewPhaseImplementation {
		if reason := repositoryCommandReason(host.config.root); reason != "" {
			writeWorkspaceError(response, http.StatusUnprocessableEntity, "unsupported", reason)
			return true
		}
	}
	return false
}

// repositoryCommandReason says why a revision's implementation review would
// need a repository-configured command, or "" when it would not: its
// configuration names a command.
func repositoryCommandReason(root string) string {
	config, err := readConfig(root)
	if err != nil {
		return "the revision's stele.config.json cannot be read: " + err.Error()
	}
	raw, _ := json.Marshal(config)
	var decoded any
	_ = json.Unmarshal(raw, &decoded)
	if namesCommand(decoded) {
		return "the implementation review of this revision needs commands its stele.config.json configures, " +
			"which Stele does not run in a review worktree; start working on it to review its implementation"
	}
	return ""
}

// namesCommand reports whether a JSON value has a "command" member anywhere.
func namesCommand(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, member := range typed {
			if key == "command" || namesCommand(member) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(typed, namesCommand)
	}
	return false
}

// workspaceCheckout is the checkout a session serves.
type workspaceCheckout struct {
	Kind       string `json:"kind"`
	Path       string `json:"path"`
	Branch     string `json:"branch,omitempty"`
	Head       string `json:"head,omitempty"`
	ReadOnly   bool   `json:"readOnly"`
	OriginPath string `json:"originPath,omitempty"`
}

// sessionCheckout describes the checkout a session serves: an opened one as
// it was opened, and the served one as Git reports it now.
func (host *reviewHostHandler) sessionCheckout() *workspaceCheckout {
	if opened := host.config.checkout; opened != nil {
		return &workspaceCheckout{
			Kind: opened.kind, Path: opened.root, Branch: opened.branch, Head: opened.head, ReadOnly: opened.readOnly,
			OriginPath: host.config.originPath,
		}
	}
	checkout := &workspaceCheckout{Kind: planCheckoutServed, Path: host.config.root}
	if head, err := planGit(host.config.root, "rev-parse", "HEAD"); err == nil {
		checkout.Head = strings.TrimSpace(string(head))
	}
	if branch, err := planGit(host.config.root, "symbolic-ref", "--quiet", "--short", "HEAD"); err == nil {
		checkout.Branch = strings.TrimSpace(string(branch))
	}
	return checkout
}

// grantedRoutes narrows a session's routes: a read-only session lists none
// it refuses, and a host without a session registry no plan route.
func (host *reviewHostHandler) grantedRoutes(routes []string) []string {
	return slices.DeleteFunc(routes, func(route string) bool {
		return (host.config.readOnly && slices.Contains(readOnlyRefusedRoutes, route)) ||
			(host.sessions == nil && slices.Contains(planRoutes, route))
	})
}

// plans answers GET api/plans with the repository's plan catalog.
//
// @implements req.repositoryplans.47dcceda24e4
// @implements req.repositoryplans.6e25e1198851
func (host *reviewHostHandler) plans(response http.ResponseWriter, request *http.Request) {
	if !host.allowGet(response, request) {
		return
	}
	catalog, err := host.sessions.list(host.config.root)
	if err != nil {
		writeWorkspaceError(response, http.StatusUnprocessableEntity, "unavailable", err.Error())
		return
	}
	writeHostJSON(response, catalog)
}

// planOpenAnswer is the session an open request opened.
type planOpenAnswer struct {
	Path     string             `json:"path"`
	Checkout *workspaceCheckout `json:"checkout"`
}

// openPlan answers POST api/plans/open. A remote reviewer may open plans for
// review, but never for work, which creates writable state on this machine.
//
// @implements req.repositoryplans.47dcceda24e4
func (host *reviewHostHandler) openPlan(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		host.methodNotAllowed(response)
		return
	}
	var input PlanOpenRequest
	if !decodeHostJSON(response, request, &input) {
		writeWorkspaceError(response, http.StatusBadRequest, "bad_request", "Invalid open request.")
		return
	}
	if input.Mode == planModeWork && host.actor(request).remote() {
		writeWorkspaceError(response, http.StatusForbidden, "local_only",
			"Start working only on the machine that serves the workspace.")
		return
	}
	opened, err := host.sessions.open(host.config.root, input)
	if conflict, isConflict := asPlanConflict(err); isConflict {
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(response).Encode(struct {
			Error       workspaceErrorBody `json:"error"`
			CurrentHead string             `json:"currentHead,omitempty"`
		}{workspaceErrorBody{Code: conflict.Code, Message: conflict.Message}, conflict.Current})
		return
	}
	if err != nil {
		writeWorkspaceError(response, http.StatusUnprocessableEntity, "failed", err.Error())
		return
	}
	target := host.sessions.served
	if opened.kind != planCheckoutServed || filepath.Clean(opened.root) != target.config.root {
		if target, err = host.sessions.session(host, opened); err != nil {
			writeWorkspaceError(response, http.StatusUnprocessableEntity, "failed", err.Error())
			return
		}
	}
	writeHostJSON(response, planOpenAnswer{Path: "/" + target.token + "/", Checkout: target.sessionCheckout()})
}

// removePlanWorktree answers POST api/plans/remove, for a local request only.
//
// @implements req.repositoryplans.ebf72b437247
// @implements req.repositoryplans.47dcceda24e4
func (host *reviewHostHandler) removePlanWorktree(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		host.methodNotAllowed(response)
		return
	}
	var input struct {
		Path string `json:"path"`
	}
	if !decodeHostJSON(response, request, &input) || input.Path == "" {
		writeWorkspaceError(response, http.StatusBadRequest, "bad_request", "Invalid remove request.")
		return
	}
	if host.actor(request).remote() {
		writeWorkspaceError(response, http.StatusForbidden, "local_only",
			"Remove worktrees only on the machine that serves the workspace.")
		return
	}
	path := canonicalPath(input.Path)
	if err := host.sessions.remove(host.config.root, path); err != nil {
		writeWorkspaceError(response, http.StatusConflict, "refused", err.Error())
		return
	}
	host.sessions.forget(path)
	writeHostJSON(response, map[string]string{"removed": path})
}
