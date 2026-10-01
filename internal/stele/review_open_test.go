package stele

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

type failingOpenBackend struct{ mcpReviewBackend }

func (failingOpenBackend) GetReview(context.Context, mcpReviewInput) (ReviewSnapshotV1, error) {
	return ReviewSnapshotV1{}, errors.New("snapshot unavailable")
}

// @verifies scn.mcpreview.86bfd0f14cdb.unit
func TestCurrentFullReviewRequiresDisplayedDigest(t *testing.T) {
	snapshot := fakeSnapshot()
	backend := &fakeMCPBackend{snapshot: snapshot}
	input := mcpOpenFullInput{Phase: snapshot.Phase, Scope: snapshot.Scope, Digest: snapshot.Digest}
	current, err := currentFullReview(context.Background(), backend, input)
	if err != nil || current.Digest != snapshot.Digest {
		t.Fatalf("current review = %#v, %v", current, err)
	}
	input.Digest = "sha256:stale"
	_, err = currentFullReview(context.Background(), backend, input)
	var conflict *ReviewConflict
	if !errors.As(err, &conflict) || conflict.CurrentDigest != snapshot.Digest {
		t.Fatalf("stale request = %v", err)
	}
	input.Digest = ""
	if _, err := currentFullReview(context.Background(), backend, input); err == nil {
		t.Fatal("empty digest was accepted")
	}
	input.Digest = snapshot.Digest
	if _, err := currentFullReview(context.Background(), failingOpenBackend{}, input); err == nil {
		t.Fatal("backend failure was hidden")
	}
}

// @verifies scn.reviewuiembedding.11272fd6979e.unit
func TestOpenWorkspacePrefersALocalRendererOverTheEmbeddedOne(t *testing.T) {
	root := reviewFixture(t)
	embedded := fakeRendererFiles()
	embedded["reviewui/dist/workspace/index.js"] = &fstest.MapFile{Data: []byte("export const embedded = 1;\n")}
	embedded["reviewui/dist/workspace/stylex.css"] = &fstest.MapFile{Data: []byte(".embedded {}\n")}
	embedded["reviewui/dist/workspace/manifest.json"] = &fstest.MapFile{Data: []byte(`{"assets":[]}`)}
	stubOpen(t, embedded, nil)
	run := startOpen(t, "--root", root, "--workspace", "--no-browser")
	page := run.url(t)
	if status, body := hostGet(t, page, "workspace/index.js"); status != http.StatusOK ||
		string(body) != "export const embedded = 1;\n" {
		t.Fatalf("embedded workspace index.js = %d %q", status, body)
	}
	if code := run.stop(t); code != 0 {
		t.Fatalf("embedded run exit %d", code)
	}
	local := workspaceRendererDir(t, "", nil)
	run = startOpen(t, "--root", root, "--workspace", "--no-browser", "--renderer", local)
	page = run.url(t)
	for path, want := range map[string]string{
		"workspace/index.js":   "export function mount(element, options) {}\n",
		"workspace/stylex.css": ".workspace { margin: 0 }\n",
	} {
		if status, body := hostGet(t, page, path); status != http.StatusOK || string(body) != want {
			t.Fatalf("local %s = %d %q", path, status, body)
		}
	}
	if code := run.stop(t); code != 0 {
		t.Fatalf("local run exit %d", code)
	}
}

// @verifies scn.reviewuiembedding.044c138db60c.unit
func TestOpenWorkspaceWithoutARendererNamesTheRendererOption(t *testing.T) {
	root := reviewFixture(t)
	launched, _ := stubOpen(t, nil, nil)
	listens := countListens(t)
	var stdout, stderr bytes.Buffer
	code := Run([]string{"open", "--root", root, "--workspace"}, &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "cannot open the workspace") ||
		!strings.Contains(stderr.String(), "--renderer DIR") {
		t.Fatalf("exit %d stdout %q stderr %q", code, stdout.String(), stderr.String())
	}
	if *listens != 0 || len(*launched) != 0 {
		t.Fatalf("listened %d times and opened %#v", *listens, *launched)
	}
	stderr.Reset()
	if code := Run([]string{"open", "--root", root, "--change", "example"}, &stdout, &stderr); code != 2 ||
		!strings.Contains(stderr.String(), "cannot open the full review") {
		t.Fatalf("scoped open without a renderer: exit %d %q", code, stderr.String())
	}
}
