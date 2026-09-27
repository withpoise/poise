//go:build localreview || reviewui

package stele

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ServeLocalReview runs the development review host against a local renderer
// build. Release builds will supply verified embedded assets instead.
func ServeLocalReview(ctx context.Context, root, change, renderer string, output io.Writer) error {
	if change == "" || strings.ContainsAny(change, `/\\`) || change == "." || change == ".." {
		return fmt.Errorf("invalid change ID %q", change)
	}
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		return err
	}
	assets, err := filepath.EvalSymlinks(renderer)
	if err != nil {
		return fmt.Errorf("resolve renderer: %w", err)
	}
	for _, name := range []string{"index.js", "stylex.css"} {
		info, statErr := os.Stat(filepath.Join(assets, name))
		if statErr != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("renderer needs regular %s", name)
		}
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer func() { _ = listener.Close() }()
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return err
	}
	token := hex.EncodeToString(secret)
	origin := "http://" + listener.Addr().String()
	server := &http.Server{
		Handler:           newLocalReviewHandler(backend, change, assets, origin, token),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	_, _ = fmt.Fprintf(output, "%s/%s/\n", origin, token)
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

type localReviewHandler struct {
	backend       mcpReviewBackend
	scope         ReviewScope
	selection     ReviewSelection
	assets        string
	origin        string
	token         string
	initialDigest string
	initialMu     sync.Mutex
}

func newLocalReviewHandler(backend mcpReviewBackend, change, assets, origin, token string) http.Handler {
	return newScopedLocalReviewHandler(backend, ReviewScope{Kind: "change", ID: change},
		ReviewSelection{}, assets, origin, token, "")
}

func newScopedLocalReviewHandler(
	backend mcpReviewBackend, scope ReviewScope, selection ReviewSelection,
	assets, origin, token, digest string,
) http.Handler {
	return &localReviewHandler{backend: backend, scope: scope, selection: selection,
		assets: assets, origin: origin, token: token, initialDigest: digest}
}

func (host *localReviewHandler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Content-Security-Policy", strings.Join([]string{
		"default-src 'none'", "script-src 'self'", "style-src 'self'", "connect-src 'self'",
		"img-src 'self' data:", "font-src 'self'", "base-uri 'none'", "form-action 'none'",
		"frame-ancestors 'none'",
	}, "; "))
	response.Header().Set("Referrer-Policy", "no-referrer")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	if !host.authorized(request) {
		http.Error(response, "Forbidden", http.StatusForbidden)
		return
	}
	path := strings.TrimPrefix(request.URL.Path, "/"+host.token+"/")
	switch path {
	case "":
		if request.Method != http.MethodGet {
			http.Error(response, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(response, localReviewHTML)
	case "app.js":
		host.serveText(response, request, "text/javascript; charset=utf-8", localReviewJS)
	case "full/index.js":
		host.serveAsset(response, request, "index.js", "text/javascript; charset=utf-8")
	case "full/stylex.css":
		host.serveAsset(response, request, "stylex.css", "text/css; charset=utf-8")
	case "api/snapshot":
		host.snapshot(response, request)
	case "api/record", "api/approve", "api/run":
		host.action(response, request, path)
	default:
		http.NotFound(response, request)
	}
}

func (host *localReviewHandler) authorized(request *http.Request) bool {
	remote, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil || net.ParseIP(remote) == nil || !net.ParseIP(remote).IsLoopback() {
		return false
	}
	if request.Host != strings.TrimPrefix(host.origin, "http://") ||
		!strings.HasPrefix(request.URL.Path, "/"+host.token+"/") {
		return false
	}
	origin := request.Header.Get("Origin")
	if origin != "" && origin != host.origin {
		return false
	}
	return request.Method != http.MethodPost || origin == host.origin
}

func (host *localReviewHandler) serveText(
	response http.ResponseWriter, request *http.Request, contentType, body string,
) {
	if request.Method != http.MethodGet {
		http.Error(response, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	response.Header().Set("Content-Type", contentType)
	_, _ = io.WriteString(response, body)
}

func (host *localReviewHandler) serveAsset(
	response http.ResponseWriter, request *http.Request, name, contentType string,
) {
	if request.Method != http.MethodGet {
		http.Error(response, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	content, err := os.ReadFile(filepath.Join(host.assets, name))
	if err != nil {
		http.Error(response, "Renderer unavailable", http.StatusServiceUnavailable)
		return
	}
	response.Header().Set("Content-Type", contentType)
	_, _ = response.Write(content)
}

func (host *localReviewHandler) snapshot(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(response, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	phase := request.URL.Query().Get("phase")
	if phase != reviewPhasePlan && phase != reviewPhaseImplementation {
		http.Error(response, "Unknown review phase", http.StatusBadRequest)
		return
	}
	snapshot, err := host.backend.GetReview(request.Context(), mcpReviewInput{
		Phase: phase, Scope: host.scope, Selection: host.selection,
	})
	if err == nil {
		host.initialMu.Lock()
		if host.initialDigest != "" {
			if snapshot.Digest != host.initialDigest {
				err = &ReviewConflict{CurrentDigest: snapshot.Digest}
			} else {
				host.initialDigest = ""
			}
		}
		host.initialMu.Unlock()
	}
	host.writeResult(response, snapshot, err)
}

func (host *localReviewHandler) action(response http.ResponseWriter, request *http.Request, path string) {
	if request.Method != http.MethodPost {
		http.Error(response, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	request.Body = http.MaxBytesReader(response, request.Body, 64*1024)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var input struct {
		Phase          string            `json:"phase"`
		Scope          ReviewScope       `json:"scope"`
		Selection      ReviewSelection   `json:"selection"`
		ExpectedDigest string            `json:"expectedDigest"`
		Reviewer       string            `json:"reviewer"`
		Decision       string            `json:"decision"`
		Note           string            `json:"note"`
		EvidenceIDs    []string          `json:"evidenceIds"`
		Targets        []ReviewRunTarget `json:"targets"`
	}
	if err := decoder.Decode(&input); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		http.Error(response, "Invalid action", http.StatusBadRequest)
		return
	}
	if input.Scope != host.scope || input.Selection != host.selection ||
		(input.Phase != reviewPhasePlan && input.Phase != reviewPhaseImplementation) {
		http.Error(response, "Invalid review scope", http.StatusBadRequest)
		return
	}
	var snapshot ReviewSnapshotV1
	var err error
	switch path {
	case "api/record":
		snapshot, err = host.backend.RecordReview(request.Context(), mcpRecordReviewInput{
			Phase: input.Phase, Scope: input.Scope, Selection: input.Selection,
			Reviewer: input.Reviewer, Decision: input.Decision, Note: input.Note,
			ExpectedDigest: input.ExpectedDigest,
		})
	case "api/approve":
		snapshot, err = host.backend.ApprovePlan(request.Context(), mcpApprovePlanInput{
			Phase: input.Phase, Scope: input.Scope, Selection: input.Selection,
			EvidenceIDs: input.EvidenceIDs, Reviewer: input.Reviewer, ExpectedDigest: input.ExpectedDigest,
		})
	case "api/run":
		snapshot, err = host.backend.RunEvidence(request.Context(), mcpRunEvidenceInput{
			Phase: input.Phase, Scope: input.Scope, Selection: input.Selection,
			EvidenceIDs: input.EvidenceIDs, Targets: input.Targets, ExpectedDigest: input.ExpectedDigest,
		}, func(string, float64, float64) {})
	}
	host.writeResult(response, snapshot, err)
}

func (host *localReviewHandler) writeResult(response http.ResponseWriter, snapshot ReviewSnapshotV1, err error) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		var conflict *ReviewConflict
		if errors.As(err, &conflict) {
			response.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(response).Encode(map[string]string{
				"error": "Review changed. Refresh before trying again.", "currentDigest": conflict.CurrentDigest,
			})
			return
		}
		response.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(response).Encode(map[string]string{"error": err.Error()})
		return
	}
	_ = json.NewEncoder(response).Encode(snapshot)
}

const localReviewHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Stele · Local review</title><link rel="stylesheet" href="./full/stylex.css"></head>
<body><div id="host-status" role="status"></div><div id="review">Loading review…</div>
<script type="module" src="./app.js"></script></body></html>`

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
  const value = await response.json();
  if (!response.ok) throw new Error(value.error || 'Review request failed.');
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
async function send(intent) {
  if (pending || !current || intent.digest !== current.digest) return;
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
    phaseRequest = intent.kind === 'requestPhase' ? { pending: false, error: error.message } : undefined;
    status.textContent = error.message;
    if (error.message.includes('changed')) { current = await load(current.phase); render(); }
  } finally { pending = false; }
}
try {
  const phase = new URL(location.href).searchParams.get('phase') === 'implementation' ? 'implementation' : 'plan';
  current = await load(phase);
  render();
  status.textContent = 'Local review · changes are recorded in this project.';
} catch (error) { status.textContent = error.message; }
`
