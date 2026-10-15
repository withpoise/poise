package stele

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// workspaceRendererEntry is the renderer directory a workspace host serves.
const workspaceRendererEntry = "workspace"

// workspaceEntryFiles are the entry files of a renderer's workspace entry,
// by name in that directory, with their content types.
var workspaceEntryFiles = map[string]string{
	"index.js":   "text/javascript; charset=utf-8",
	"stylex.css": "text/css; charset=utf-8",
}

// workspaceAssetPattern is an asset a workspace manifest may list.
var workspaceAssetPattern = regexp.MustCompile(`^assets/[A-Za-z0-9][A-Za-z0-9._-]*\.(js|css|woff2|svg|png)$`)

// workspaceAssetTypes are the content types of the allowed asset extensions.
var workspaceAssetTypes = map[string]string{
	".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".woff2": "font/woff2",
	".svg": "image/svg+xml", ".png": "image/png",
}

// workspaceChangePattern is an active change identity a request may name.
var workspaceChangePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// workspaceManifest is the part of a workspace entry's manifest.json the
// host reads: the asset files it may serve.
type workspaceManifest struct {
	Assets []string `json:"assets"`
}

// hostActor is who a host request acts for: the person a remote identity maps
// to, or nobody in particular for a local request, and the surface the request
// came through (local-review or remote-review), which names where a request
// or an advisory came from. Login is the tailnet login the mapping looked up:
// it identifies the browser, is compared but never recorded or presented, and
// is empty for a local request. A decision made through a host records `ui`.
type hostActor struct {
	Reviewer string
	Email    string
	Login    string
	Via      string
}

// remote reports whether the request came through the remote origin.
func (actor hostActor) remote() bool {
	return actor.Login != ""
}

// personFor is the person a decision records: the mapped person for a remote
// request, which refuses a different requested name, and for a local request
// the Git identity of the machine, or the name the browser gives, with Git's
// email only for Git's own name.
//
// @implements req.revieweridentity.a280f1d17867
func (actor hostActor) personFor(root, requested string) (string, string, error) {
	if actor.Reviewer == "" {
		name, email := gitIdentity(root, requested)
		return name, email, nil
	}
	if requested != "" && strings.TrimSpace(requested) != actor.Reviewer {
		return "", "", errors.New("a remote reviewer decides only as " + actor.Reviewer)
	}
	return actor.Reviewer, actor.Email, nil
}

// hostRouteContext is what a registered workspace route receives after the
// host's guards accepted the request.
type hostRouteContext struct {
	Root    string
	Backend mcpReviewBackend
	Actor   hostActor
}

// hostRoute answers one registered workspace route.
type hostRoute func(ctx hostRouteContext, response http.ResponseWriter, request *http.Request)

// workspaceHostRoutes are further workspace routes by their path below the
// session token, registered by other files of this package. A registered
// path never replaces a built-in route.
var workspaceHostRoutes = map[string]hostRoute{}

// workspaceRouteAvailable decides, per registered route that is not always
// offered, whether a project offers it; the session lists only offered
// routes.
var workspaceRouteAvailable = map[string]func(root string) bool{}

// workspaceBuiltinRoutes are the routes every workspace host grants.
var workspaceBuiltinRoutes = []string{
	"api/approvals", "api/approve", "api/changes", "api/diff", "api/history", "api/media", "api/plans",
	"api/plans/open", "api/plans/remove", "api/project", "api/record", "api/run", "api/session", "api/snapshot",
	"api/source", "api/ui", "media",
}

// checkReviewRenderer requires every entry file the host serves to be a
// regular file inside the renderer, and every asset its manifest lists.
// A single-review renderer may list assets such as the fonts of its
// stylesheet; one without a manifest.json lists none.
//
// @implements req.workspacehost.53b2c305f484
// @implements req.reviewuiembedding.78f7f969a9cc
func checkReviewRenderer(config reviewHostConfig) error {
	names := []string{"index.js", "stylex.css"}
	if !config.workspace {
		names = names[:0]
		for _, asset := range reviewHostAssets {
			names = append(names, asset[0])
		}
	}
	for _, name := range names {
		if err := checkRendererFile(config, name); err != nil {
			return err
		}
	}
	manifest, err := readWorkspaceManifest(config)
	if err != nil {
		return err
	}
	for _, asset := range manifest.Assets {
		if !workspaceAssetPattern.MatchString(asset) {
			return fmt.Errorf("the review renderer manifest lists %q, which is not an allowed asset", asset)
		}
		if err := checkRendererFile(config, asset); err != nil {
			return err
		}
	}
	return nil
}

// checkRendererFile requires a renderer file to be regular and, for a
// renderer on disk, to resolve inside its directory.
func checkRendererFile(config reviewHostConfig, name string) error {
	if info, err := fs.Stat(config.renderer, name); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("the review renderer has no regular %s", name)
	}
	if config.rendererDir == "" {
		return nil
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(config.rendererDir, filepath.FromSlash(name)))
	if err != nil || !pathWithin(config.rendererDir, resolved) {
		return fmt.Errorf("the review renderer's %s leaves the renderer directory", name)
	}
	return nil
}

// readWorkspaceManifest reads the optional manifest of a renderer entry.
func readWorkspaceManifest(config reviewHostConfig) (workspaceManifest, error) {
	var manifest workspaceManifest
	content, err := fs.ReadFile(config.renderer, "manifest.json")
	if errors.Is(err, fs.ErrNotExist) {
		return manifest, nil
	}
	if err != nil || json.Unmarshal(content, &manifest) != nil {
		return manifest, errors.New("the review renderer has an unreadable manifest.json")
	}
	return manifest, nil
}

// requestScope is the scope and selection a request reviews: the host's own
// for a scoped host, and the change or current specifications the query
// names for a workspace host, with whether that scope exists.
//
// @implements req.workspacehost.00b0a9059b07
func (host *reviewHostHandler) requestScope(query url.Values) (ReviewScope, ReviewSelection, bool) {
	if !host.config.workspace {
		return host.config.scope, host.config.selection, true
	}
	selection := ReviewSelection{
		Path: query.Get("path"), RequirementID: query.Get("requirement"), ScenarioID: query.Get("scenario"),
	}
	scope := ReviewScope{Kind: "change", ID: query.Get("change")}
	if query.Has("specs") && !query.Has("change") {
		scope = ReviewScope{Kind: "specs", ID: "specs"}
	}
	return scope, selection, host.knownScope(scope)
}

// actionScope reports whether an action names the host's own scope and
// selection, or, on a workspace host, a scope of the project.
func (host *reviewHostHandler) actionScope(input hostActionInput) bool {
	if host.config.workspace {
		return host.knownScope(input.Scope)
	}
	return input.Scope == host.config.scope && input.Selection == host.config.selection
}

// knownScope reports whether a scope is the current specifications or an
// active change of the workspace's project.
func (host *reviewHostHandler) knownScope(scope ReviewScope) bool {
	if scope.Kind == "specs" {
		return scope.ID == "specs"
	}
	if scope.Kind != "change" || !workspaceChangePattern.MatchString(scope.ID) || scope.ID == "archive" {
		return false
	}
	info, err := os.Lstat(filepath.Join(host.config.root, "openspec", "changes", scope.ID))
	return err == nil && info.IsDir()
}

// decodeHostJSON decodes a JSON request body of at most 64 KiB with no
// unknown field and nothing after the value.
func decodeHostJSON(response http.ResponseWriter, request *http.Request, value any) bool {
	request.Body = http.MaxBytesReader(response, request.Body, 64*1024)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(value) == nil && errors.Is(decoder.Decode(&struct{}{}), io.EOF)
}

// workspaceError is the error document of a workspace host.
type workspaceError struct {
	Error         workspaceErrorBody `json:"error"`
	CurrentDigest string             `json:"currentDigest,omitempty"`
}

type workspaceErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeWorkspaceError writes a workspace error with its code and message.
func writeWorkspaceError(response http.ResponseWriter, status int, code, message string) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(workspaceError{Error: workspaceErrorBody{Code: code, Message: message}})
}

// writeWorkspaceConflict writes the conflict of a stale action with the
// current digest.
func writeWorkspaceConflict(response http.ResponseWriter, currentDigest string) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(http.StatusConflict)
	_ = json.NewEncoder(response).Encode(workspaceError{
		Error:         workspaceErrorBody{Code: "stale", Message: "Review changed. Refresh before trying again."},
		CurrentDigest: currentDigest,
	})
}

// routeWorkspace routes a workspace host's request after the guards.
//
// @implements req.workspacehost.f0f1862cd007
func (host *reviewHostHandler) routeWorkspace(response http.ResponseWriter, request *http.Request, route string) {
	if host.refuseReadOnly(response, request, route) {
		return
	}
	switch {
	case route == "":
		host.serveText(response, request, "text/html; charset=utf-8", workspaceHTML)
	case route == "workspace-boot.js":
		host.serveText(response, request, "text/javascript; charset=utf-8", workspaceBootJS)
	case strings.HasPrefix(route, workspaceRendererEntry+"/"):
		host.serveWorkspaceFile(response, request, strings.TrimPrefix(route, workspaceRendererEntry+"/"))
	case route == "api/session":
		host.session(response, request)
	case route == "api/changes":
		host.changes(response, request)
	case route == "api/snapshot":
		host.snapshot(response, request)
	case route == "api/record", route == "api/approve", route == "api/run":
		host.action(response, request, route)
	case route == "api/ui":
		host.uiReview(response, request)
	case route == "api/approvals":
		host.approvals(response, request)
	case route == "api/project":
		host.project(response, request)
	case route == "api/source":
		host.source(response, request)
	case route == "api/diff":
		host.diff(response, request)
	case route == "api/history":
		host.history(response, request)
	case route == "api/plans" && host.sessions != nil:
		host.plans(response, request)
	case route == "api/plans/open" && host.sessions != nil:
		host.openPlan(response, request)
	case route == "api/plans/remove" && host.sessions != nil:
		host.removePlanWorktree(response, request)
	case strings.HasPrefix(route, "media/"):
		host.media(response, request, strings.TrimPrefix(route, "media/"))
	case strings.HasPrefix(route, "api/media/"):
		host.mediaStatus(response, request, strings.TrimPrefix(route, "api/media/"))
	case workspaceHostRoutes[route] != nil:
		workspaceHostRoutes[route](host.routeContext(request), response, request)
	default:
		writeWorkspaceError(response, http.StatusNotFound, "unavailable", "This host does not serve that route.")
	}
}

// routeContext is what a registered route receives for a request.
func (host *reviewHostHandler) routeContext(request *http.Request) hostRouteContext {
	return hostRouteContext{Root: host.config.root, Backend: host.config.backend, Actor: host.actor(request)}
}

// listedAssetType is the content type of an asset the renderer's current
// manifest.json lists, or empty for any other name.
func listedAssetType(config reviewHostConfig, name string) string {
	if !workspaceAssetPattern.MatchString(name) {
		return ""
	}
	if manifest, err := readWorkspaceManifest(config); err == nil && slices.Contains(manifest.Assets, name) {
		return workspaceAssetTypes[path.Ext(name)]
	}
	return ""
}

// serveWorkspaceFile serves an entry file of the workspace renderer, or an
// asset its current manifest lists.
//
// @implements req.workspacehost.53b2c305f484
func (host *reviewHostHandler) serveWorkspaceFile(response http.ResponseWriter, request *http.Request, name string) {
	if !host.allowGet(response, request) {
		return
	}
	contentType := workspaceEntryFiles[name]
	if contentType == "" {
		contentType = listedAssetType(host.config, name)
	}
	if contentType == "" || checkRendererFile(host.config, name) != nil {
		writeWorkspaceError(response, http.StatusNotFound, "unavailable", "No such renderer file.")
		return
	}
	content, err := fs.ReadFile(host.config.renderer, name)
	if err != nil {
		writeWorkspaceError(response, http.StatusServiceUnavailable, "failed", "Renderer unavailable.")
		return
	}
	response.Header().Set("Content-Type", contentType)
	_, _ = response.Write(content)
}

// workspaceSession is what the workspace renderer learns about its host.
type workspaceSession struct {
	SchemaVersion int              `json:"schemaVersion"`
	Mode          string           `json:"mode"`
	Remote        bool             `json:"remote"`
	Viewer        *workspaceViewer `json:"viewer,omitempty"`
	Agents        *workspaceAgents `json:"agents,omitempty"`
	Routes        []string         `json:"routes"`
	// Checkout is the checkout the session serves.
	Checkout *workspaceCheckout `json:"checkout"`
}

// workspaceAgents is the project's agent settings a renderer may show.
type workspaceAgents struct {
	OnPlanApproved string `json:"onPlanApproved"`
}

// workspaceViewer is the person a remote request maps to: a name, and an email
// when the mapping has one. The tailnet identity is never presented.
type workspaceViewer struct {
	Reviewer string `json:"reviewer"`
	Email    string `json:"email,omitempty"`
}

// session reports the host's mode, the request's viewer, the project's
// agent defaults, and the granted routes.
//
// @implements req.workspacehost.f0f1862cd007
// @implements req.agentevents.cff08479c452
func (host *reviewHostHandler) session(response http.ResponseWriter, request *http.Request) {
	if !host.allowGet(response, request) {
		return
	}
	routes := slices.Clone(workspaceBuiltinRoutes)
	for route := range workspaceHostRoutes {
		if available := workspaceRouteAvailable[route]; available != nil && !available(host.config.root) {
			continue
		}
		if !slices.Contains(routes, route) {
			routes = append(routes, route)
		}
	}
	routes = host.grantedRoutes(routes)
	sort.Strings(routes)
	session := workspaceSession{
		SchemaVersion: 1, Mode: "workspace", Routes: routes, Checkout: host.sessionCheckout(),
	}
	if config, err := readConfig(host.config.root); err == nil {
		if agents, err := parseAgentsConfig(config.Agents); err == nil {
			session.Agents = &workspaceAgents{OnPlanApproved: agents.OnPlanApproved}
		}
	}
	if actor := host.actor(request); actor.remote() {
		session.Remote = true
		session.Viewer = &workspaceViewer{Reviewer: actor.Reviewer, Email: actor.Email}
	}
	writeHostJSON(response, session)
}

const workspaceHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Stele</title><link rel="stylesheet" href="./workspace/stylex.css"></head>
<body><div id="workspace"></div><script type="module" src="./workspace-boot.js"></script></body></html>`

const workspaceBootJS = `import { mount } from './workspace/index.js';
mount(document.getElementById('workspace'), { baseUrl: new URL('.', import.meta.url).href });
`
