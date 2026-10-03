//go:build reviewui

package stele

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connectEmbeddedMCP(t *testing.T, backend mcpReviewBackend) *mcp.ClientSession {
	t.Helper()
	clientReader, serverWriter := io.Pipe()
	serverReader, clientWriter := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	server := newMCPReviewServerWithRenderer(ctx, backend, io.Discard, reviewUIFiles)
	done := make(chan error, 1)
	go func() {
		done <- server.Run(ctx, &mcp.IOTransport{
			Reader: readerCloser{serverReader}, Writer: writerCloser{serverWriter},
		})
	}()
	client := mcp.NewClient(&mcp.Implementation{Name: "stele-review-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.IOTransport{
		Reader: readerCloser{clientReader}, Writer: writerCloser{clientWriter},
	}, nil)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = session.Close()
		cancel()
		_ = clientWriter.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("embedded MCP server did not stop")
		}
	})
	return session
}

// @verifies scn.mcpreview.0f542a974775.integration
func TestEmbeddedReviewResourceAndFullHandoff(t *testing.T) {
	snapshot := fakeSnapshot()
	backend := &fakeMCPBackend{snapshot: snapshot}
	session := connectEmbeddedMCP(t, backend)
	listed, err := session.ListResources(context.Background(), nil)
	if err != nil || len(listed.Resources) != 1 || listed.Resources[0].URI != reviewUIResourceURI {
		t.Fatalf("resources = %#v, %v", listed, err)
	}
	resource, err := session.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: reviewUIResourceURI})
	if err != nil || len(resource.Contents) != 1 || resource.Contents[0].MIMEType != reviewUIMIMEType ||
		!strings.Contains(resource.Contents[0].Text, "data-stele-ready") {
		t.Fatalf("review resource = %#v, %v", resource, err)
	}
	// The document carries Inter and adds it from bytes: it names no font file,
	// so a host policy that allows no font source still shows Inter.
	if document := resource.Contents[0].Text; !strings.Contains(document, `new FontFace("Inter"`) ||
		strings.Contains(document, "assets/InterVariable") {
		t.Fatal("the MCP Apps document must carry Inter and request no font file")
	}
	tools := listMCPTools(t, session)
	if tools["stele_open_full_review"] == nil || tools["stele_open_review"].Meta == nil {
		t.Fatalf("renderer tools = %#v", tools)
	}
	opened := callMCPTool(t, session, "stele_open_review", map[string]any{
		"phase": snapshot.Phase, "scope": snapshot.Scope,
	})
	if opened.IsError || opened.Meta == nil || toolSnapshot(t, opened).Digest != snapshot.Digest {
		t.Fatalf("open review = %#v", opened)
	}
	full := callMCPTool(t, session, "stele_open_full_review", map[string]any{
		"phase": snapshot.Phase, "scope": snapshot.Scope, "selection": snapshot.Selection,
		"digest": snapshot.Digest,
	})
	if full.IsError {
		t.Fatalf("full review = %#v", full)
	}
	var target mcpOpenFullOutput
	mcpStructured(t, full, &target)
	if target.Phase != snapshot.Phase || target.Scope != snapshot.Scope ||
		target.Selection != snapshot.Selection || target.Digest != snapshot.Digest ||
		!strings.HasPrefix(target.URL, "http://127.0.0.1:") {
		t.Fatalf("full target = %#v", target)
	}
	address, err := url.Parse(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get(target.URL)
	if err != nil {
		t.Fatal(err)
	}
	page, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if readErr != nil || response.StatusCode != http.StatusOK || !strings.Contains(string(page), "Stele") {
		t.Fatalf("full page = %d %s, %v", response.StatusCode, page, readErr)
	}
	snapshotURL := address.ResolveReference(&url.URL{Path: "api/snapshot", RawQuery: "phase=implementation"})
	response, err = client.Get(snapshotURL.String())
	if err != nil {
		t.Fatal(err)
	}
	var displayed ReviewSnapshotV1
	decodeErr := json.NewDecoder(response.Body).Decode(&displayed)
	_ = response.Body.Close()
	if decodeErr != nil || response.StatusCode != http.StatusOK || displayed.Digest != snapshot.Digest {
		t.Fatalf("displayed snapshot = %#v, status %d, %v", displayed, response.StatusCode, decodeErr)
	}
	stale := callMCPTool(t, session, "stele_open_full_review", map[string]any{
		"phase": snapshot.Phase, "scope": snapshot.Scope, "digest": "sha256:" + strings.Repeat("0", 64),
	})
	if !stale.IsError {
		t.Fatalf("stale full review unexpectedly opened: %#v", stale)
	}
}

// @verifies scn.reviewuiembedding.3d736acc1cc0.integration
func TestEmbeddedFullReviewServesItsFonts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	host, err := startReviewHost(ctx, reviewHostConfig{
		backend: &fakeMCPBackend{snapshot: fakeSnapshot()}, scope: ReviewScope{Kind: "change", ID: "example"},
		renderer: fullReviewRenderer(reviewUIFiles),
	})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		<-host.done
	})
	page := host.pageURL(reviewPhasePlan)
	for _, name := range []string{"full/assets/InterVariable.woff2", "full/assets/InterVariable-Italic.woff2"} {
		response, font := hostMediaRequest(t, page, name, "")
		if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "font/woff2" ||
			!strings.HasPrefix(string(font), "wOF2") || response.Header.Get("Content-Security-Policy") != reviewHostPolicy {
			t.Fatalf("%s = %d %q", name, response.StatusCode, response.Header)
		}
	}
	if status, _ := hostGet(t, page, "full/assets/LICENSE-Inter.txt"); status != http.StatusNotFound {
		t.Fatalf("the unlisted license status %d", status)
	}
}
