package stele

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mp4Bytes is the start of an MP4 file.
var mp4Bytes = []byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 0, 0, 0, 0}

// capturedMediaFixture stores matched captures of the UI fixture, with the
// recordings as MP4, and returns the root.
func capturedMediaFixture(t *testing.T) string {
	t.Helper()
	root := discoveredFixture(t)
	storeMatchedResults(t, root, func(result *UiStoredCapture) {
		if result.Recording != nil {
			result.Recording = writeMedia(t, root, strings.TrimSuffix(result.Recording.Ref, ".webm")+".mp4",
				"video/mp4", mp4Bytes)
			result.Recording.DurationMs = 4200
		}
	})
	return root
}

// hostMediaRequest fetches a media path with an optional byte range.
func hostMediaRequest(t *testing.T, page, path, byteRange string) (*http.Response, []byte) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, hostEndpoint(t, page, path), nil)
	if err != nil {
		t.Fatal(err)
	}
	if byteRange != "" {
		request.Header.Set("Range", byteRange)
	}
	response, err := hostClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, body
}

// @verifies scn.reviewhost.82e084e925ff.integration
func TestReviewHostServesCaptureMediaByDigest(t *testing.T) {
	root := capturedMediaFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	_, page := startTestHost(t, backend, reviewHostConfig{scope: ReviewScope{Kind: "change", ID: "checkout"}})
	status, body := hostGet(t, page, "api/ui?phase=implementation")
	if status != http.StatusOK {
		t.Fatalf("UI review status %d: %s", status, body)
	}
	var review UiReviewV1
	if err := json.Unmarshal(body, &review); err != nil {
		t.Fatal(err)
	}
	var screenshot, recording *UiMediaRef
	for _, media := range reviewMediaRefs(review) {
		switch media.MediaType {
		case "image/png":
			screenshot = &media
		case "video/mp4":
			recording = &media
		}
	}
	if screenshot == nil || recording == nil {
		t.Fatalf("UI review media = %#v", reviewMediaRefs(review))
	}
	response, content := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(screenshot.Digest, "sha256:"), "")
	want, err := os.ReadFile(filepath.Join(root, screenshot.Ref))
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/png" ||
		string(content) != string(want) || response.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("screenshot = %d %q", response.StatusCode, response.Header)
	}
	response, content = hostMediaRequest(t, page, "media/"+strings.TrimPrefix(recording.Digest, "sha256:"),
		"bytes=4-7")
	if response.StatusCode != http.StatusPartialContent || response.Header.Get("Content-Type") != "video/mp4" ||
		string(content) != "ftyp" || response.Header.Get("Content-Range") != "bytes 4-7/16" {
		t.Fatalf("recording range = %d %q %q", response.StatusCode, response.Header, content)
	}
	if status, _ := hostGet(t, page, "api/ui?phase=plan"); status != http.StatusOK {
		t.Fatalf("plan UI review status %d", status)
	}
}

// @verifies scn.reviewhost.2be8f46fc1c7.unit
func TestReviewHostRefusesUnknownOrUnsafeMedia(t *testing.T) {
	root := capturedMediaFixture(t)
	outside := t.TempDir()
	secret := pngBytes(390, 844, 9)
	for _, path := range []string{filepath.Join(root, "secret.png"), filepath.Join(outside, "secret.png")} {
		if err := os.WriteFile(path, secret, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	captures := filepath.Join(root, "artifacts/ui/captures")
	if err := os.Symlink(filepath.Join(root, "secret.png"), filepath.Join(captures, "inside.png")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(captures, "outside.png")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "artifacts/ui/captures/safe.png", string(secret))
	digest := uiContentDigest(secret)
	safe := UiMediaRef{
		Ref: "artifacts/ui/captures/safe.png", Digest: digest, MediaType: "image/png",
		Bytes: int64(len(secret)),
	}
	if content, ok := readReviewMedia(root, safe); !ok || string(content) != string(secret) {
		t.Fatal("a safe reference was refused")
	}
	for name, edit := range map[string]func(*UiMediaRef){
		"absolute":           func(media *UiMediaRef) { media.Ref = filepath.Join(root, "secret.png") },
		"outside artifacts":  func(media *UiMediaRef) { media.Ref = "secret.png" },
		"climbing":           func(media *UiMediaRef) { media.Ref = "artifacts/ui/../../secret.png" },
		"link inside root":   func(media *UiMediaRef) { media.Ref = "artifacts/ui/captures/inside.png" },
		"link outside root":  func(media *UiMediaRef) { media.Ref = "artifacts/ui/captures/outside.png" },
		"backslash":          func(media *UiMediaRef) { media.Ref = `artifacts/ui\captures\safe.png` },
		"missing":            func(media *UiMediaRef) { media.Ref = "artifacts/ui/captures/missing.png" },
		"disallowed type":    func(media *UiMediaRef) { media.MediaType = "text/html" },
		"larger than stated": func(media *UiMediaRef) { media.Bytes = 3 },
		"altered bytes":      func(media *UiMediaRef) { media.Digest = uiContentDigest([]byte("other")) },
	} {
		media := safe
		edit(&media)
		if content, ok := readReviewMedia(root, media); ok || content != nil {
			t.Fatalf("%s: served %d bytes", name, len(content))
		}
	}

	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	scope := ReviewScope{Kind: "change", ID: "checkout"}
	review, err := backend.UIReview(context.Background(), mcpReviewInput{
		Phase: reviewPhaseImplementation, Scope: scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	stored := reviewMediaRefs(review)[0]
	for _, media := range reviewMediaRefs(review) {
		if media.Digest == stored.Digest {
			writeFixture(t, root, media.Ref, "changed after capture")
		}
	}
	// An altered file is still referenced, but has no local copy to serve;
	// without storage the host answers not found.
	if match, err := backend.ReviewMedia(context.Background(), scope, stored.Digest); err != nil ||
		match.local != nil || len(match.refs) == 0 {
		t.Fatalf("altered stored media = %#v %v", match, err)
	}
	if _, err := backend.ReviewMedia(context.Background(), scope, digest); !errors.Is(err, errReviewMediaNotFound) {
		t.Fatalf("unreferenced media = %v", err)
	}
	if _, err := backend.ReviewMedia(context.Background(), ReviewScope{Kind: "change", ID: "../x"},
		digest); err == nil {
		t.Fatal("an invalid scope served media")
	}
	_, page := startTestHost(t, backend, reviewHostConfig{scope: scope})
	for _, path := range []string{
		"media/" + strings.TrimPrefix(stored.Digest, "sha256:"),
		"media/" + strings.TrimPrefix(digest, "sha256:"),
		"media/sha256:" + strings.TrimPrefix(digest, "sha256:"),
		"media/" + strings.ToUpper(strings.TrimPrefix(digest, "sha256:")),
		"media/../../secret.png",
	} {
		response, content := hostMediaRequest(t, page, path, "")
		refused := response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusForbidden
		if !refused || strings.Contains(string(content), "PNG") {
			t.Fatalf("%s: status %d", path, response.StatusCode)
		}
	}
}

func TestReviewHostUIRoutesWithoutAPlanOrData(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	_, page := startTestHost(t, backend, reviewHostConfig{})
	for path, want := range map[string]int{
		"api/ui?phase=implementation":      http.StatusNotFound,
		"api/ui?phase=draft":               http.StatusNotFound,
		"media/" + strings.Repeat("a", 64): http.StatusNotFound,
	} {
		if status, body := hostGet(t, page, path); status != want {
			t.Fatalf("%s: status %d %s", path, status, body)
		}
	}
	if status, _ := hostPost(t, page, "api/ui", map[string]any{}); status != http.StatusMethodNotAllowed {
		t.Fatalf("POST api/ui status %d", status)
	}
	if status, _ := hostPost(t, page, "media/"+strings.Repeat("a", 64), map[string]any{}); status !=
		http.StatusMethodNotAllowed {
		t.Fatalf("POST media status %d", status)
	}
	_, invalid := startTestHost(t, backend, reviewHostConfig{scope: ReviewScope{Kind: "change", ID: "missing"}})
	if status, body := hostGet(t, invalid, "api/ui?phase=implementation"); status != http.StatusBadRequest {
		t.Fatalf("invalid scope status %d %s", status, body)
	}
	if _, err := backend.UIReview(context.Background(), mcpReviewInput{
		Phase: reviewPhaseImplementation, Scope: ReviewScope{Kind: "unknown"},
	}); err == nil {
		t.Fatal("an unknown scope kind composed a UI review")
	}
	writeFixture(t, root, "stele.config.json", "{")
	if _, err := backend.UIReview(context.Background(), mcpReviewInput{
		Phase: reviewPhaseImplementation, Scope: ReviewScope{Kind: "change", ID: "example"},
	}); err == nil {
		t.Fatal("an unreadable configuration composed a UI review")
	}
	_, fake := startTestHost(t, &fakeMCPBackend{snapshot: fakeSnapshot()}, reviewHostConfig{})
	for _, path := range []string{"api/ui?phase=implementation", "media/" + strings.Repeat("a", 64)} {
		if status, _ := hostGet(t, fake, path); status != http.StatusNotFound {
			t.Fatalf("%s without host data: status %d", path, status)
		}
	}
}

// @verifies scn.designcoverage.ea83cb60ee6a.unit
func TestUIReviewNamesInvalidPlanFields(t *testing.T) {
	for _, version := range []int{1, 99} {
		root := uiFixture(t)
		scope := componentScope(root)
		scope.Design.Digest = "sha256:placeholder"
		writeUIPlan(t, root, UiPlan{SchemaVersion: version, ChangeID: "checkout", Scopes: []UiScope{scope}})
		backend, err := newDiskMCPReviewBackend(root)
		if err != nil {
			t.Fatal(err)
		}
		_, err = backend.UIReview(context.Background(), mcpReviewInput{
			Phase: reviewPhasePlan, Scope: ReviewScope{Kind: "change", ID: "checkout"},
		})
		if err == nil || !strings.Contains(err.Error(), "fix the UI plan") {
			t.Fatalf("error = %v", err)
		}
		if version == 1 && !strings.Contains(err.Error(), "design.digest") {
			t.Fatal(err)
		}
	}
}

// @verifies scn.designcoverage.ea83cb60ee6a.unit
func TestReviewHostInvalidPlanNamesTheField(t *testing.T) {
	root := uiFixture(t)
	scope := componentScope(root)
	scope.Design.Digest = "sha256:placeholder"
	writeUIPlan(t, root, UiPlan{SchemaVersion: 1, ChangeID: "checkout", Scopes: []UiScope{scope}})
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	_, page := startTestHost(t, backend, reviewHostConfig{scope: ReviewScope{Kind: "change", ID: "checkout"}})
	status, body := hostGet(t, page, "api/ui?phase=plan")
	if status != http.StatusBadRequest || !strings.Contains(string(body), "design.digest") {
		t.Fatalf("invalid plan: status %d, body %s", status, body)
	}
	workspace := startWorkspaceHost(t, backend, root, workspaceRendererDir(t, "", nil))
	status, body = hostGet(t, workspace, "api/ui?change=checkout&phase=plan")
	if status != http.StatusBadRequest || workspaceErrorCode(t, body) != "bad_request" ||
		!strings.Contains(string(body), "design.digest") {
		t.Fatalf("invalid workspace plan: status %d, body %s", status, body)
	}
}
