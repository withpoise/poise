package stele

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// localReviewVia is the surface of a request made in the browser review that
// the local review host serves; a decision made there records `ui`.
const localReviewVia = "local-review"

// fullReviewRendererDir is where a build embeds the full review entry of
// the pinned renderer.
const fullReviewRendererDir = "reviewui/dist/full"

// workspaceReviewRendererDir is where a release build embeds the browser
// workspace entry of the pinned renderer.
const workspaceReviewRendererDir = "reviewui/dist/" + workspaceRendererEntry

// reviewHostAssets are the renderer files a host serves, by request path,
// with their file name in the renderer directory and their content type.
var reviewHostAssets = map[string][2]string{
	"full/index.js":   {"index.js", "text/javascript; charset=utf-8"},
	"full/stylex.css": {"stylex.css", "text/css; charset=utf-8"},
}

// reviewHostAssetDir is the request directory of the assets the full review
// entry's manifest.json lists, such as the fonts its stylesheet names.
const reviewHostAssetDir = "full/assets/"

// reviewHostPolicy is the content security policy of every host response:
// nothing leaves the host, and nothing can frame, submit, or rebase it.
var reviewHostPolicy = strings.Join([]string{
	"default-src 'none'", "script-src 'self'", "style-src 'self'", "img-src 'self' data:",
	"media-src 'self'", "connect-src 'self'", "font-src 'self'", "object-src 'none'",
	"base-uri 'none'", "form-action 'none'", "frame-ancestors 'none'",
}, "; ")

// reviewMediaDigestPattern is the hexadecimal digest of a media request.
var reviewMediaDigestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// listenReviewHost opens the host's listener: IPv4 loopback only, at the
// given port, or one the operating system chooses for port 0. Tests replace
// it.
var listenReviewHost = func(port int) (net.Listener, error) {
	return net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

// reviewHostData is what the disk backend adds for the host's read-only
// routes. A backend without it serves no UI review, media, or project
// snapshot.
type reviewHostData interface {
	UIReview(context.Context, mcpReviewInput) (UiReviewV1, error)
	ReviewMedia(context.Context, ReviewScope, string) (reviewMediaMatch, error)
	Project(context.Context, ProjectRequest) ([]byte, error)
}

// reviewHostConfig selects what one host serves: one scope and selection
// of the backend's project, from the full review files of a renderer, or,
// for a workspace host, the whole project at root, with the scope of each
// request taken from the request, from the workspace files of a renderer.
// rendererDir is the resolved directory of a renderer read from disk, empty
// for the embedded one. The initial digest, when set, is the snapshot the
// first load must still show. A zero idle timeout never stops the host for
// inactivity, and a zero port lets the operating system choose.
type reviewHostConfig struct {
	backend       mcpReviewBackend
	scope         ReviewScope
	selection     ReviewSelection
	renderer      fs.FS
	rendererDir   string
	initialDigest string
	idleTimeout   time.Duration
	workspace     bool
	root          string
	port          int
	remote        *reviewHostRemote
	// mediaStorage serves every medium from artifact storage first, and a
	// local file only when the bucket lacks the object.
	mediaStorage bool
	// readOnly refuses every decision; checkout is the opened checkout of a
	// plan session, nil for the served one, and originPath the URL path of
	// the session that opened it.
	readOnly   bool
	checkout   *planOpened
	originPath string
}

// reviewHost is a running host. done closes after it stopped, and reason
// then says why.
type reviewHost struct {
	origin string
	token  string
	done   chan struct{}
	reason string
}

// pageURL is the host's page for a review phase.
func (host *reviewHost) pageURL(phase string) string {
	return host.origin + "/" + host.token + "/?phase=" + url.QueryEscape(phase)
}

// workspaceURL is the page of a workspace host.
func (host *reviewHost) workspaceURL() string {
	return host.origin + "/" + host.token + "/"
}

// fullReviewRenderer returns the full review entry of the embedded renderer
// files, or nil for a build without a renderer.
func fullReviewRenderer(files fs.FS) fs.FS {
	if files == nil {
		return nil
	}
	renderer, _ := fs.Sub(files, fullReviewRendererDir) // A constant valid path never fails.
	return renderer
}

// startReviewHost checks the renderer files, listens on the loopback
// address with a fresh session token, and serves until ctx ends or the host
// is idle. Stopping cancels every request in progress, so a cancelled
// evidence run writes no evidence.
//
// @implements req.reviewhost.427521c61f79
// @implements req.reviewhost.a6a545131bdd
func startReviewHost(ctx context.Context, config reviewHostConfig) (*reviewHost, error) {
	if err := checkReviewRenderer(config); err != nil {
		return nil, err
	}
	listener, err := listenReviewHost(config.port)
	if err != nil {
		return nil, fmt.Errorf("listen on the loopback address: %w", err)
	}
	secret := make([]byte, 32)
	_, _ = rand.Read(secret) // crypto/rand never fails since Go 1.24.
	host := &reviewHost{
		origin: "http://" + listener.Addr().String(), token: hex.EncodeToString(secret), done: make(chan struct{}),
	}
	if config.remote != nil {
		host.origin = config.remote.origin
	}
	activity := &reviewHostActivity{last: time.Now()}
	requests, cancelRequests := context.WithCancel(context.WithoutCancel(ctx))
	if bound, binds := config.backend.(interface{ bindHost(context.Context) }); binds {
		bound.bindHost(requests)
	}
	handler := newReviewHostHandler(config, host.origin, host.token)
	if handler.sessions != nil {
		handler.sessions.context = requests
	}
	server := &http.Server{
		Handler:           activity.track(handler),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return requests },
	}
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	go func() {
		host.reason = activity.wait(ctx, served, config.idleTimeout)
		cancelRequests()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = server.Shutdown(shutdown)
		cancel()
		handler.stored.close()
		close(host.done)
	}()
	return host, nil
}

// reviewHostActivity counts requests in progress and remembers when the
// last one finished.
type reviewHostActivity struct {
	mu       sync.Mutex
	inFlight int
	last     time.Time
}

func (activity *reviewHostActivity) track(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		activity.mu.Lock()
		activity.inFlight++
		activity.mu.Unlock()
		defer func() {
			activity.mu.Lock()
			activity.inFlight--
			activity.last = time.Now()
			activity.mu.Unlock()
		}()
		next.ServeHTTP(response, request)
	})
}

// idleFor reports whether no request is in progress and none finished
// within timeout.
func (activity *reviewHostActivity) idleFor(timeout time.Duration) bool {
	activity.mu.Lock()
	defer activity.mu.Unlock()
	return activity.inFlight == 0 && time.Since(activity.last) >= timeout
}

// wait blocks until ctx ends, the server fails, or the host is idle, and
// returns why it stopped.
func (activity *reviewHostActivity) wait(ctx context.Context, served <-chan error, timeout time.Duration) string {
	var tick <-chan time.Time
	if timeout > 0 {
		ticker := time.NewTicker(min(max(timeout/10, 10*time.Millisecond), time.Second))
		defer ticker.Stop()
		tick = ticker.C
	}
	for {
		select {
		case <-ctx.Done():
			return "interrupted"
		case err := <-served:
			return "the server failed: " + err.Error()
		case <-tick:
			if activity.idleFor(timeout) {
				return fmt.Sprintf("no request for %s", timeout)
			}
		}
	}
}

// reviewHostHandler answers the renderer's requests for one scope and
// selection, after the guards in authorize.
type reviewHostHandler struct {
	config        reviewHostConfig
	origin        string
	address       string
	token         string
	initialDigest string
	initialMu     sync.Mutex
	// stored holds what the session fetched from artifact storage.
	stored *reviewStoredMedia
	// sessions is a workspace host's session registry, nil otherwise.
	sessions *planSessions
}

func newReviewHostHandler(config reviewHostConfig, origin, token string) *reviewHostHandler {
	handler := &reviewHostHandler{
		config: config, origin: origin, address: origin[strings.Index(origin, "://")+3:], token: token,
		initialDigest: config.initialDigest, stored: newReviewStoredMedia(),
	}
	if config.workspace && config.checkout == nil {
		handler.sessions = newPlanSessions()
		handler.sessions.served = handler
		handler.sessions.register(handler)
	}
	return handler
}

// ServeHTTP sets the security headers of every response, rejects a request
// the guards refuse before anything else, and routes the rest.
//
// @implements req.reviewhost.427521c61f79
// @implements req.reviewhost.3bc31d45c45d
func (host *reviewHostHandler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	header := response.Header()
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Security-Policy", reviewHostPolicy)
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
	if host.routeSession(response, request) {
		return
	}
	path, authorized := host.authorize(request)
	switch {
	case !authorized && host.config.workspace:
		writeWorkspaceError(response, http.StatusForbidden, "forbidden", "Forbidden.")
		return
	case !authorized:
		http.Error(response, "Forbidden", http.StatusForbidden)
		return
	case host.config.workspace:
		host.routeWorkspace(response, request, path)
		return
	}
	switch {
	case path == "":
		host.serveText(response, request, "text/html; charset=utf-8", localReviewHTML)
	case path == "app.js":
		host.serveText(response, request, "text/javascript; charset=utf-8", localReviewJS)
	case reviewHostAssets[path][0] != "":
		host.serveAsset(response, request, reviewHostAssets[path])
	case strings.HasPrefix(path, reviewHostAssetDir):
		host.serveListedAsset(response, request, strings.TrimPrefix(path, "full/"))
	case path == "api/snapshot":
		host.snapshot(response, request)
	case path == "api/record", path == "api/approve", path == "api/run":
		host.action(response, request, path)
	case path == "api/ui":
		host.uiReview(response, request)
	case path == "api/approvals":
		host.approvals(response, request)
	case path == "api/project":
		host.project(response, request)
	case strings.HasPrefix(path, "api/media/"):
		host.mediaStatus(response, request, strings.TrimPrefix(path, "api/media/"))
	case strings.HasPrefix(path, "media/"):
		host.media(response, request, strings.TrimPrefix(path, "media/"))
	case archiveHostRoutes[path] != nil:
		host.archiveRoute(response, request, path)
	default:
		http.NotFound(response, request)
	}
}

// authorize accepts a request only from a loopback peer, for the exact
// listening address, under the session token, and not from another site.
// A state change must also be a same-origin JSON POST, or a same-origin
// DELETE. It returns the path below the token.
func (host *reviewHostHandler) authorize(request *http.Request) (string, bool) {
	remote, _, err := net.SplitHostPort(request.RemoteAddr)
	peer := net.ParseIP(remote)
	if err != nil || peer == nil || !peer.IsLoopback() || request.Host != host.address {
		return "", false
	}
	token, path, found := strings.Cut(strings.TrimPrefix(request.URL.Path, "/"), "/")
	if !found || subtle.ConstantTimeCompare([]byte(token), []byte(host.token)) != 1 {
		return "", false
	}
	if site := request.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return "", false
	}
	origin := request.Header.Get("Origin")
	if origin != "" && origin != host.origin {
		return "", false
	}
	if request.Method == http.MethodDelete && origin != host.origin {
		return "", false
	}
	if request.Method == http.MethodPost {
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if origin != host.origin || err != nil || contentType != "application/json" {
			return "", false
		}
	}
	if host.config.remote != nil && host.actor(request).Via == "" {
		return "", false
	}
	return path, true
}

// allowGet accepts only GET and HEAD requests.
func (host *reviewHostHandler) allowGet(response http.ResponseWriter, request *http.Request) bool {
	if request.Method == http.MethodGet || request.Method == http.MethodHead {
		return true
	}
	host.methodNotAllowed(response)
	return false
}

// methodNotAllowed refuses a request's method.
func (host *reviewHostHandler) methodNotAllowed(response http.ResponseWriter) {
	if host.config.workspace {
		writeWorkspaceError(response, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
		return
	}
	http.Error(response, "Method not allowed", http.StatusMethodNotAllowed)
}

// fail writes an error: a scoped host's message, or a workspace host's code
// and message.
func (host *reviewHostHandler) fail(response http.ResponseWriter, status int, code, message string) {
	if host.config.workspace {
		writeWorkspaceError(response, status, code, message)
		return
	}
	writeHostError(response, status, message)
}

func (host *reviewHostHandler) serveText(
	response http.ResponseWriter, request *http.Request, contentType, body string,
) {
	if !host.allowGet(response, request) {
		return
	}
	response.Header().Set("Content-Type", contentType)
	_, _ = io.WriteString(response, body)
}

func (host *reviewHostHandler) serveAsset(response http.ResponseWriter, request *http.Request, asset [2]string) {
	if !host.allowGet(response, request) {
		return
	}
	content, err := fs.ReadFile(host.config.renderer, asset[0])
	if err != nil {
		http.Error(response, "Renderer unavailable", http.StatusServiceUnavailable)
		return
	}
	response.Header().Set("Content-Type", asset[1])
	_, _ = response.Write(content)
}

// serveListedAsset serves an asset the full review entry's manifest.json
// lists, by its name in the renderer directory, with the content type of its
// extension. Any other name is not found, so the host serves nothing the
// renderer did not declare.
//
// @implements req.reviewuiembedding.78f7f969a9cc
func (host *reviewHostHandler) serveListedAsset(response http.ResponseWriter, request *http.Request, name string) {
	if !host.allowGet(response, request) {
		return
	}
	contentType := listedAssetType(host.config, name)
	if contentType == "" || checkRendererFile(host.config, name) != nil {
		http.NotFound(response, request)
		return
	}
	content, err := fs.ReadFile(host.config.renderer, name)
	if err != nil {
		http.Error(response, "Renderer unavailable", http.StatusServiceUnavailable)
		return
	}
	response.Header().Set("Content-Type", contentType)
	_, _ = response.Write(content)
}

func validReviewPhase(phase string) bool {
	return phase == reviewPhasePlan || phase == reviewPhaseImplementation
}

func (host *reviewHostHandler) snapshot(response http.ResponseWriter, request *http.Request) {
	if !host.allowGet(response, request) {
		return
	}
	query := request.URL.Query()
	phase := query.Get("phase")
	if !validReviewPhase(phase) {
		host.fail(response, choose2(host.config.workspace, http.StatusNotFound, http.StatusBadRequest),
			"unavailable", "Unknown review phase.")
		return
	}
	scope, selection, known := host.requestScope(query)
	if !known {
		host.fail(response, http.StatusNotFound, "unavailable", "No such change in this project.")
		return
	}
	snapshot, err := host.config.backend.GetReview(request.Context(), mcpReviewInput{
		Phase: phase, Scope: scope, Selection: selection,
	})
	if err == nil {
		host.initialMu.Lock()
		if host.initialDigest != "" && snapshot.Digest != host.initialDigest {
			err = &ReviewConflict{CurrentDigest: snapshot.Digest}
		} else {
			host.initialDigest = ""
		}
		host.initialMu.Unlock()
	}
	host.writeResult(response, snapshot, err)
}

// hostActionInput is the body of a host action: the displayed phase, scope,
// selection, and digest, and what the reviewer chose.
type hostActionInput struct {
	Phase          string            `json:"phase"`
	Scope          ReviewScope       `json:"scope"`
	Selection      ReviewSelection   `json:"selection"`
	ExpectedDigest string            `json:"expectedDigest"`
	Reviewer       string            `json:"reviewer"`
	Decision       string            `json:"decision"`
	Note           string            `json:"note"`
	EvidenceIDs    []string          `json:"evidenceIds"`
	Reject         []string          `json:"reject"`
	Skip           []string          `json:"skip"`
	Targets        []ReviewRunTarget `json:"targets"`
	// StartImplementation asks an agent to start implementing after a plan
	// approval; absent leaves it to the project default.
	StartImplementation *bool `json:"startImplementation"`
	// Statements are joint decisions about whole requirements, never mixed
	// with evidence IDs, rejections, or skips.
	Statements []StatementDecision `json:"statements"`
}

// action routes a granted action for the host's own scope and selection to
// the shared service. Plan approvals record the local review provenance;
// joint decisions about statements take the same route.
//
// @implements req.statementapproval.33508610226e
// @implements req.reviewhost.753af302e451
func (host *reviewHostHandler) action(response http.ResponseWriter, request *http.Request, path string) {
	if request.Method != http.MethodPost {
		host.methodNotAllowed(response)
		return
	}
	var input hostActionInput
	if !decodeHostJSON(response, request, &input) {
		host.fail(response, http.StatusBadRequest, "bad_request", "Invalid action.")
		return
	}
	if !host.actionScope(input) || !validReviewPhase(input.Phase) {
		host.fail(response, http.StatusBadRequest, "bad_request", "Invalid review scope.")
		return
	}
	actor := host.actor(request)
	reviewer, email, err := actor.personFor(host.config.root, input.Reviewer)
	if err != nil {
		host.fail(response, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	backend := host.config.backend
	var snapshot ReviewSnapshotV1
	var payload any
	switch path {
	case "api/record":
		snapshot, err = backend.RecordReview(request.Context(), mcpRecordReviewInput{
			Phase: input.Phase, Scope: input.Scope, Selection: input.Selection,
			Reviewer: reviewer, Decision: input.Decision, Note: input.Note,
			ExpectedDigest: input.ExpectedDigest, Email: email, Via: viaUI,
		})
	case "api/approve":
		var approved mcpApprovedPlan
		approved, err = backend.ApprovePlan(request.Context(), mcpApprovePlanInput{
			Phase: input.Phase, Scope: input.Scope, Selection: input.Selection, EvidenceIDs: input.EvidenceIDs,
			Reviewer: reviewer, Email: email, ExpectedDigest: input.ExpectedDigest, Via: viaUI,
			Reject: input.Reject, Skip: input.Skip, Note: input.Note, StartImplementation: input.StartImplementation,
			Statements: input.Statements,
		})
		payload = approvalResponse{
			ReviewSnapshotV1: approved.Snapshot, StartImplementation: approved.StartImplementation,
		}
	default:
		snapshot, err = backend.RunEvidence(request.Context(), mcpRunEvidenceInput{
			Phase: input.Phase, Scope: input.Scope, Selection: input.Selection,
			EvidenceIDs: input.EvidenceIDs, Targets: input.Targets, ExpectedDigest: input.ExpectedDigest,
		}, func(string, float64, float64) {})
	}
	if payload == nil {
		payload = snapshot
	}
	host.writeResult(response, payload, err)
}

// approvalResponse is the answer of api/approve: the refreshed snapshot, and
// whether the approval's plan.approved event asks an agent to start
// implementing.
//
// @implements req.agentevents.cff08479c452
type approvalResponse struct {
	ReviewSnapshotV1
	StartImplementation bool `json:"startImplementation"`
}

func (host *reviewHostHandler) writeResult(response http.ResponseWriter, payload any, err error) {
	var conflict *ReviewConflict
	switch {
	case errors.As(err, &conflict) && host.config.workspace:
		writeWorkspaceConflict(response, conflict.CurrentDigest)
	case err != nil && host.config.workspace:
		writeWorkspaceError(response, http.StatusBadRequest, "bad_request", err.Error())
	case errors.As(err, &conflict):
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(response).Encode(map[string]string{
			"error": "Review changed. Refresh before trying again.", "currentDigest": conflict.CurrentDigest,
		})
	case err != nil:
		writeHostError(response, http.StatusBadRequest, err.Error())
	default:
		writeHostJSON(response, payload)
	}
}

func writeHostJSON(response http.ResponseWriter, value any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(response).Encode(value)
}

func writeHostError(response http.ResponseWriter, status int, message string) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(map[string]string{"error": message})
}

// approvals serves the approval audit of the host's scope, or on a
// workspace host of the change or current specifications the query names:
// the bytes `stele approvals --json` prints.
//
// @implements req.planapproval.d27d6f42b248
func (host *reviewHostHandler) approvals(response http.ResponseWriter, request *http.Request) {
	if !host.allowGet(response, request) {
		return
	}
	scope, _, known := host.requestScope(request.URL.Query())
	backend, rooted := host.config.backend.(rootedReviewBackend)
	if !known || !rooted {
		host.fail(response, http.StatusNotFound, "unavailable", "No approvals for that scope.")
		return
	}
	verification, err := reviewVerificationScope(backend.projectRoot(), diskFiles{}, scope)
	var audit ApprovalAuditV1
	if err == nil {
		audit, err = composeApprovalAudit(backend.projectRoot(), verification)
	}
	if err != nil {
		host.fail(response, http.StatusNotFound, "unavailable", err.Error())
		return
	}
	writeMachineResponse(response, audit)
}

// uiReview serves the scope's UI review for a phase.
//
// @implements req.reviewhost.1c321682351e
func (host *reviewHostHandler) uiReview(response http.ResponseWriter, request *http.Request) {
	data, served := host.config.backend.(reviewHostData)
	if !host.allowGet(response, request) {
		return
	}
	query := request.URL.Query()
	phase := query.Get("phase")
	scope, _, known := host.requestScope(query)
	if !served || !validReviewPhase(phase) || !known {
		host.fail(response, http.StatusNotFound, "unavailable", "No UI review.")
		return
	}
	review, err := data.UIReview(request.Context(), mcpReviewInput{Phase: phase, Scope: scope})
	switch {
	case errors.Is(err, errNoUIPlan):
		host.fail(response, http.StatusNotFound, "unavailable", "This scope has no UI verification plan.")
	case err != nil:
		host.fail(response, http.StatusBadRequest, "bad_request", err.Error())
	default:
		writeHostJSON(response, review)
	}
}

// media serves one media file by its digest, with its type and byte
// ranges, or answers not found: from the verified local file or, when none
// qualifies, from a verified copy of the stored object; or, with storage
// first, from the verified stored copy, and from the local file only when
// the storage service answers that the object does not exist.
//
// @implements req.reviewhost.1c321682351e
// @implements req.reviewhost.7b1fe565c978
// @implements req.reviewhost.e0b1564adcbe
func (host *reviewHostHandler) media(response http.ResponseWriter, request *http.Request, digest string) {
	match, found := host.mediaMatch(response, request, digest)
	if !found {
		return
	}
	var path string
	if host.config.mediaStorage || match.local == nil {
		var failure *reviewMediaFailure
		path, failure = host.stored.fetch(request.Context(), match, "sha256:"+digest)
		if failure != nil && host.config.mediaStorage && failure.reason == reviewMediaNotStored {
			match.readLocal()
		}
		if failure != nil && match.local == nil {
			http.NotFound(response, request)
			return
		}
	}
	content := io.ReadSeeker(bytes.NewReader(match.local))
	head := match.local
	if path != "" {
		file, err := os.Open(path)
		if err != nil {
			http.NotFound(response, request)
			return
		}
		defer func() { _ = file.Close() }()
		head = make([]byte, 12)
		read, _ := io.ReadFull(file, head)
		head = head[:read]
		_, _ = file.Seek(0, io.SeekStart)
		content = file
	}
	mediaType, download, _ := reviewMediaType(match.served, head)
	response.Header().Set("Content-Type", mediaType)
	if download {
		response.Header().Set("Content-Disposition", "attachment")
	}
	http.ServeContent(response, request, "", time.Time{}, content)
}

// mediaStatus answers where the host serves a digest from, or why it
// cannot, without a storage request.
//
// @implements req.reviewhost.7b1fe565c978
// @implements req.reviewhost.e0b1564adcbe
func (host *reviewHostHandler) mediaStatus(response http.ResponseWriter, request *http.Request, digest string) {
	match, found := host.mediaMatch(response, request, digest)
	if !found {
		return
	}
	if host.config.mediaStorage {
		writeHostJSON(response, host.stored.storageFirstStatus(&match, "sha256:"+digest))
		return
	}
	writeHostJSON(response, host.stored.status(match, "sha256:"+digest))
}

// mediaMatch answers a GET for a digest the scope references with what the
// host knows about it, or answers not found.
func (host *reviewHostHandler) mediaMatch(response http.ResponseWriter, request *http.Request, digest string) (
	reviewMediaMatch, bool,
) {
	data, served := host.config.backend.(reviewHostData)
	if !host.allowGet(response, request) {
		return reviewMediaMatch{}, false
	}
	scope, _, known := host.requestScope(request.URL.Query())
	if host.config.workspace && request.URL.Query().Has("map") {
		scope, known = appMapMediaScope, true
	}
	if !served || !known || !reviewMediaDigestPattern.MatchString(digest) {
		http.NotFound(response, request)
		return reviewMediaMatch{}, false
	}
	match, err := data.ReviewMedia(request.Context(), scope, "sha256:"+digest)
	if err != nil {
		http.NotFound(response, request)
		return reviewMediaMatch{}, false
	}
	// With storage first, the workspace file is read only once the bucket
	// lacks the object.
	if !host.config.mediaStorage {
		match.readLocal()
	}
	return match, true
}

// project serves a page of the project snapshot: complete, the outline, or
// the capabilities the query names.
//
// @implements req.reviewhost.91f8a20df2c9
func (host *reviewHostHandler) project(response http.ResponseWriter, request *http.Request) {
	data, served := host.config.backend.(reviewHostData)
	if !host.allowGet(response, request) {
		return
	}
	if !served {
		host.fail(response, http.StatusNotFound, "unavailable", "No project snapshot.")
		return
	}
	query := request.URL.Query()
	content, err := data.Project(request.Context(), ProjectRequest{
		Outline: query.Has("outline"), Capabilities: query["capability"],
	})
	if err != nil {
		host.fail(response, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = response.Write(content)
}

const localReviewHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Stele · Local review</title><link rel="stylesheet" href="./full/stylex.css"></head>
<body><div id="host-status" role="status"></div><div id="review">Loading review…</div>
<script type="module" src="./app.js"></script></body></html>`

// @implements req.reviewhost.2a63156879be
const localReviewJS = `import { mount } from './full/index.js';
const base = new URL('.', import.meta.url);
const root = document.getElementById('review');
const status = document.getElementById('host-status');
let current;
let mounted;
let pending = false;
let phaseRequest;
const capabilities = ['review.navigatePhase', 'review.record', 'review.approvePlan', 'review.run', 'host.refresh'];
async function request(path, options) {
  const response = await fetch(new URL(path, base), options);
  const text = await response.text();
  let value;
  try { value = JSON.parse(text); } catch {}
  if (!response.ok) {
    const plain = text.trim();
    const isPlain = value === undefined && plain && !['<', '{', '['].includes(plain[0]);
    const message = typeof value?.error === 'string' && value.error.trim() ? value.error :
      typeof value?.error?.message === 'string' && value.error.message.trim() ? value.error.message :
      isPlain ? plain.slice(0, 500) : 'Review request failed.';
    const error = new Error('HTTP ' + response.status + ': ' + message);
    error.status = response.status;
    throw error;
  }
  if (value === undefined) {
    throw new Error('HTTP ' + response.status + ': Invalid review response. Refresh before trying again.');
  }
  return value;
}
function render() {
  const bridge = { snapshot: current, capabilities, phaseRequest, send };
  if (mounted) mounted.update(bridge);
  else mounted = mount(root, bridge);
}
async function load(phase) {
  return request('api/snapshot?phase=' + encodeURIComponent(phase));
}
function showFailure(message) {
  status.textContent = message;
  requestAnimationFrame(() => status.scrollIntoView({ block: 'nearest' }));
}
async function send(intent) {
  if (pending || !current) return;
  if (intent.digest !== current.digest) {
    showFailure('Review changed. Refresh before trying again.');
    return;
  }
  pending = true;
  status.textContent = 'Updating review…';
  try {
    if (intent.kind === 'requestPhase') {
      phaseRequest = { pending: true };
      render();
      current = await load(intent.phase);
      const url = new URL(location.href);
      url.searchParams.set('phase', current.phase);
      history.replaceState(null, '', url);
      phaseRequest = undefined;
    } else if (intent.kind === 'refresh') {
      current = await load(current.phase);
    } else {
      const path = intent.kind === 'confirmedDecision' ? 'api/record' :
        intent.kind === 'confirmedApproval' ? 'api/approve' :
        intent.kind === 'runEvidence' ? 'api/run' : null;
      if (!path) return;
      const action = intent.action;
      current = await request(path, { method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ phase: intent.phase, scope: action.scope, selection: action.selection || {},
          expectedDigest: intent.digest, reviewer: intent.reviewer, decision: intent.decision,
          note: intent.note, evidenceIds: action.evidenceIds, targets: action.targets }) });
    }
    status.textContent = 'Review updated from Stele.';
    render();
  } catch (error) {
    let message = error.message;
    if (error.status === 409) {
      try { current = await load(current.phase); render(); }
      catch (refreshError) { message += ' Refresh failed: ' + refreshError.message; }
    }
    phaseRequest = intent.kind === 'requestPhase' ? { pending: false, error: message } : undefined;
    showFailure(message);
    if (intent.kind === 'requestPhase') render();
  } finally { pending = false; }
}
try {
  const phase = new URL(location.href).searchParams.get('phase') === 'implementation' ? 'implementation' : 'plan';
  current = await load(phase);
  render();
  status.textContent = 'Local review · changes are recorded in this project.';
} catch (error) { showFailure(error.message); }
`
