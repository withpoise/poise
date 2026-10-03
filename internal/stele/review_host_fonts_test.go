package stele

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// fontBytes is the start of a WOFF2 file, enough to tell it from a page.
const fontBytes = "wOF2\x00\x01\x00\x00fake font"

// fontRendererDir is a local renderer build whose full and workspace entries
// list the Inter fonts and one more asset that no manifest lists.
func fontRendererDir(t *testing.T, fullManifest string) string {
	t.Helper()
	files := map[string]string{
		"full/assets/InterVariable.woff2": fontBytes, "full/assets/InterVariable-Italic.woff2": fontBytes,
		"full/assets/unlisted.woff2": fontBytes, "full/assets/LICENSE-Inter.txt": "SIL OFL 1.1\n",
		"workspace/assets/InterVariable.woff2": fontBytes,
	}
	if fullManifest != "" {
		files["full/manifest.json"] = fullManifest
	}
	return workspaceRendererDir(t, `{"assets":["assets/InterVariable.woff2"]}`, files)
}

// startFullHost starts a single-review host over a local renderer build.
func startFullHost(t *testing.T, dir string) (string, error) {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(filepath.Join(dir, "full"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	host, err := startReviewHost(ctx, reviewHostConfig{
		backend: &fakeMCPBackend{snapshot: fakeSnapshot()}, scope: ReviewScope{Kind: "change", ID: "example"},
		renderer: os.DirFS(resolved), rendererDir: resolved,
	})
	if err != nil {
		cancel()
		return "", err
	}
	t.Cleanup(func() {
		cancel()
		<-host.done
	})
	return host.pageURL(reviewPhasePlan), nil
}

// The single-review host serves the fonts its renderer's manifest lists, as
// fonts, under the same tight policy as every other response, and nothing
// else under full/assets/.
//
// @verifies scn.reviewuiembedding.3b740ce6a8a2.unit
func TestReviewHostServesTheFontsItsRendererLists(t *testing.T) {
	dir := fontRendererDir(t, `{"assets":["assets/InterVariable.woff2","assets/InterVariable-Italic.woff2"]}`)
	page, err := startFullHost(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"full/assets/InterVariable.woff2", "full/assets/InterVariable-Italic.woff2"} {
		response, body := hostMediaRequest(t, page, name, "")
		if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "font/woff2" ||
			string(body) != fontBytes || response.Header.Get("Content-Security-Policy") != reviewHostPolicy ||
			response.Header.Get("X-Content-Type-Options") != "nosniff" ||
			response.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %q %q", name, response.StatusCode, response.Header, body)
		}
	}
	if !strings.Contains(reviewHostPolicy, "font-src 'self'") ||
		strings.Contains(reviewHostPolicy, "font-src 'self' ") {
		t.Fatalf("policy %q must allow fonts from the host only", reviewHostPolicy)
	}
	for _, name := range []string{
		"full/assets/unlisted.woff2", "full/assets/LICENSE-Inter.txt", "full/assets/missing.woff2", "full/assets/",
		"full/assets/%2e%2e/index.js", "full/assets/sub/InterVariable.woff2", "full/manifest.json", "full/assets",
		"workspace/assets/InterVariable.woff2", "assets/InterVariable.woff2",
	} {
		if status, body := hostGet(t, page, name); status != http.StatusNotFound {
			t.Fatalf("%s: status %d %s", name, status, body)
		}
	}
	if status, _ := hostPost(t, page, "full/assets/InterVariable.woff2", map[string]any{}); status !=
		http.StatusMethodNotAllowed {
		t.Fatalf("POST font: status %d", status)
	}
	// The stylesheet names the font relative to itself, which is where it is served.
	if status, _ := hostGet(t, page, "full/stylex.css"); status != http.StatusOK {
		t.Fatalf("stylesheet status %d", status)
	}
}

// A renderer whose full entry has no manifest.json serves no asset, as before.
func TestReviewHostServesNoAssetWithoutAManifest(t *testing.T) {
	page, err := startFullHost(t, fontRendererDir(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if status, _ := hostGet(t, page, "full/assets/InterVariable.woff2"); status != http.StatusNotFound {
		t.Fatalf("unlisted font status %d", status)
	}
	if status, _ := hostGet(t, page, "full/index.js"); status != http.StatusOK {
		t.Fatalf("entry file status %d", status)
	}
}

// The workspace host serves the fonts its manifest lists with a font type.
func TestWorkspaceHostServesItsFontsAsFonts(t *testing.T) {
	page := startWorkspaceHost(t, &fakeMCPBackend{snapshot: fakeSnapshot()}, t.TempDir(), fontRendererDir(t, ""))
	response, body := hostMediaRequest(t, page, "workspace/assets/InterVariable.woff2", "")
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "font/woff2" ||
		string(body) != fontBytes || response.Header.Get("Content-Security-Policy") != reviewHostPolicy {
		t.Fatalf("workspace font: %d %q", response.StatusCode, response.Header)
	}
}

// A single-review host refuses, before listening, a manifest that lists an
// asset it must not serve or one the renderer lacks.
//
// @verifies scn.reviewuiembedding.c40d46e9cf94.unit
func TestReviewHostRefusesAnUnusableAssetManifest(t *testing.T) {
	outside := t.TempDir()
	writeFixture(t, outside, "secret.woff2", "secret")
	linked := fontRendererDir(t, `{"assets":["assets/link.woff2"]}`)
	link := filepath.Join(linked, "full", "assets", "link.woff2")
	if err := os.Symlink(filepath.Join(outside, "secret.woff2"), link); err != nil {
		t.Fatal(err)
	}
	for manifest, want := range map[string]string{
		`{"assets":["../secret.woff2"]}`:          "not an allowed asset",
		`{"assets":["assets/page.html"]}`:         "not an allowed asset",
		`{"assets":["assets/sub/deep.woff2"]}`:    "not an allowed asset",
		`{"assets":["assets/missing.woff2"]}`:     "no regular assets/missing.woff2",
		`{"assets":"assets/InterVariable.woff2"}`: "unreadable manifest.json",
		`{`: "unreadable manifest.json",
	} {
		_, err := startFullHost(t, fontRendererDir(t, manifest))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v, want %q", manifest, err, want)
		}
	}
	if _, err := startFullHost(t, linked); err == nil ||
		!strings.Contains(err.Error(), "leaves the renderer directory") {
		t.Fatalf("linked font: %v", err)
	}
	// An embedded renderer is checked the same way.
	embedded := fstest.MapFS{
		"index.js": &fstest.MapFile{}, "stylex.css": &fstest.MapFile{},
		"manifest.json": &fstest.MapFile{Data: []byte(`{"assets":["assets/InterVariable.woff2"]}`)},
	}
	if err := checkReviewRenderer(reviewHostConfig{renderer: embedded}); err == nil ||
		!strings.Contains(err.Error(), "no regular assets/InterVariable.woff2") {
		t.Fatalf("embedded renderer without its font: %v", err)
	}
	embedded["assets/InterVariable.woff2"] = &fstest.MapFile{Data: []byte(fontBytes)}
	if err := checkReviewRenderer(reviewHostConfig{renderer: embedded}); err != nil {
		t.Fatalf("embedded renderer with its font: %v", err)
	}
}

// fontlessRenderer lists its fonts but cannot read them.
type fontlessRenderer struct{ fstest.MapFS }

func (renderer fontlessRenderer) ReadFile(name string) ([]byte, error) {
	if strings.HasSuffix(name, ".woff2") {
		return nil, errors.New("unreadable")
	}
	return renderer.MapFS.ReadFile(name)
}

// A listed font that cannot be read is an unavailable renderer, not a missing file.
func TestReviewHostAnswersUnavailableForAnUnreadableFont(t *testing.T) {
	handler := newReviewHostHandler(reviewHostConfig{
		backend: &fakeMCPBackend{snapshot: fakeSnapshot()}, scope: ReviewScope{Kind: "change", ID: "example"},
		renderer: fontlessRenderer{fstest.MapFS{
			"manifest.json":              &fstest.MapFile{Data: []byte(`{"assets":["assets/InterVariable.woff2"]}`)},
			"assets/InterVariable.woff2": &fstest.MapFile{Data: []byte(fontBytes)},
		}},
	}, "http://127.0.0.1:43210", "secret")
	if response := hostRecorderRequest(handler, http.MethodGet, "full/assets/InterVariable.woff2", ""); response.Code !=
		http.StatusServiceUnavailable {
		t.Fatalf("unreadable font status %d", response.Code)
	}
}
