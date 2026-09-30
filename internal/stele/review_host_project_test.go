package stele

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// @verifies scn.reviewhost.02995c29bae9.integration
func TestReviewHostServesTheProjectSnapshot(t *testing.T) {
	root := bookFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	_, page := startTestHost(t, backend, reviewHostConfig{scope: ReviewScope{Kind: "specs", ID: "specs"}})
	for _, test := range []struct{ path, want string }{
		{"api/project?capability=alpha", "--capability alpha"},
		{"api/project?outline=1", "--outline"},
		{"api/project", ""},
	} {
		code, want, stderr := runProject(append([]string{"--root", root, "--json"}, strings.Fields(test.want)...)...)
		if code != 0 {
			t.Fatalf("stele project %s = %d %s", test.want, code, stderr)
		}
		status, body := hostGet(t, page, test.path)
		if status != http.StatusOK || string(body) != want {
			t.Fatalf("%s: status %d, bytes differ from stele project %s:\n%s", test.path, status, test.want, body)
		}
	}
	for _, path := range []string{"api/project?capability=missing", "api/project?outline=1&capability=alpha"} {
		status, body := hostGet(t, page, path)
		if status != http.StatusBadRequest || strings.Contains(string(body), "schemaVersion") ||
			!strings.Contains(string(body), "error") {
			t.Fatalf("%s: status %d %s", path, status, body)
		}
	}
	if status, _ := hostPost(t, page, "api/project", map[string]any{}); status != http.StatusMethodNotAllowed {
		t.Fatalf("POST api/project status %d", status)
	}
	_, fake := startTestHost(t, &fakeMCPBackend{snapshot: fakeSnapshot()}, reviewHostConfig{})
	if status, _ := hostGet(t, fake, "api/project"); status != http.StatusNotFound {
		t.Fatalf("project without host data: status %d", status)
	}
}

func TestReviewHostProjectReportsCancellationAndEncodingFailures(t *testing.T) {
	root := bookFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := backend.Project(cancelled, ProjectRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled project = %v", err)
	}
	original := canonicalProjectJSON
	t.Cleanup(func() { canonicalProjectJSON = original })
	canonicalProjectJSON = func(ProjectSnapshotV1) ([]byte, error) { return nil, errors.New("encoding failed") }
	if _, err := backend.Project(context.Background(), ProjectRequest{}); err == nil ||
		!strings.Contains(err.Error(), "encoding failed") {
		t.Fatalf("encoding failure = %v", err)
	}
}
