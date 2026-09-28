//go:build localreview || reviewui

package stele

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func localReviewRequest(method, path, origin string, body []byte) *http.Request {
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	request.Host = "127.0.0.1:43210"
	request.RemoteAddr = "127.0.0.1:53000"
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	return request
}

// @verifies scn.mcpreview.b20631628495.integration
func TestLocalReviewHostRejectsUnauthorizedRequestsBeforeReadingProject(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	host := newLocalReviewHandler(backend, "example", t.TempDir(), "http://127.0.0.1:43210", "secret")
	for _, test := range []struct {
		name, method, path, origin, remote, hostname string
	}{
		{name: "missing token", method: http.MethodGet, path: "/api/snapshot?phase=plan"},
		{name: "wrong token", method: http.MethodGet, path: "/wrong/api/snapshot?phase=plan"},
		{
			name: "foreign origin", method: http.MethodGet, path: "/secret/api/snapshot?phase=plan",
			origin: "https://example.com",
		},
		{
			name: "foreign host", method: http.MethodGet, path: "/secret/api/snapshot?phase=plan",
			hostname: "example.com",
		},
		{
			name: "non-loopback peer", method: http.MethodGet, path: "/secret/api/snapshot?phase=plan",
			remote: "10.0.0.1:53000",
		},
		{name: "post without origin", method: http.MethodPost, path: "/secret/api/record"},
		{
			name: "post foreign origin", method: http.MethodPost, path: "/secret/api/record",
			origin: "https://example.com",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := localReviewRequest(test.method, test.path, test.origin, nil)
			if test.remote != "" {
				request.RemoteAddr = test.remote
			}
			if test.hostname != "" {
				request.Host = test.hostname
			}
			response := httptest.NewRecorder()
			host.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "schemaVersion") {
				t.Fatalf("status %d body %q", response.Code, response.Body.String())
			}
		})
	}
	if _, err := os.Stat(filepath.Join(root, defaultReviewRecordPath)); !os.IsNotExist(err) {
		t.Fatalf("unauthorized request wrote review record: %v", err)
	}
}

func TestLocalReviewHostRecordsPlanFeedbackAndRejectsStaleAction(t *testing.T) {
	root := reviewFixture(t)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	host := newLocalReviewHandler(backend, "example", t.TempDir(), "http://127.0.0.1:43210", "secret")
	fetch := func() ReviewSnapshotV1 {
		t.Helper()
		response := httptest.NewRecorder()
		host.ServeHTTP(response, localReviewRequest(http.MethodGet, "/secret/api/snapshot?phase=plan", "", nil))
		if response.Code != http.StatusOK {
			t.Fatalf("snapshot status %d: %s", response.Code, response.Body.String())
		}
		var snapshot ReviewSnapshotV1
		if err := json.Unmarshal(response.Body.Bytes(), &snapshot); err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	before := fetch()
	if before.Phase != reviewPhasePlan || before.Digest == "" {
		t.Fatalf("invalid plan snapshot: %#v", before)
	}
	payload, err := json.Marshal(map[string]any{
		"phase": "plan", "scope": before.Scope, "selection": before.Selection,
		"reviewer": "Local reviewer", "decision": "changes-requested",
		"note": "Clarify the scenario", "expectedDigest": before.Digest,
	})
	if err != nil {
		t.Fatal(err)
	}
	post := func() *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		request := localReviewRequest(http.MethodPost, "/secret/api/record", "http://127.0.0.1:43210", payload)
		host.ServeHTTP(response, request)
		return response
	}
	first := post()
	if first.Code != http.StatusOK {
		t.Fatalf("record status %d: %s", first.Code, first.Body.String())
	}
	after := fetch()
	if after.HumanReview.Status != "changes-requested" || after.HumanReview.Decision == nil ||
		after.HumanReview.Decision.Note != "Clarify the scenario" {
		t.Fatalf("feedback was not persisted and refreshed: %#v", after.HumanReview)
	}
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
		readTestFile(t, root, "openspec/changes/example/specs/demo/spec.md")+"\n<!-- newer -->\n")
	stale := post()
	if stale.Code != http.StatusConflict || !strings.Contains(stale.Body.String(), "currentDigest") {
		t.Fatalf("stale status %d: %s", stale.Code, stale.Body.String())
	}
	var record ReviewRecord
	if !readJSON(filepath.Join(root, defaultReviewRecordPath), &record) || len(record.Decisions) != 1 {
		t.Fatalf("stale action wrote another decision: %#v", record)
	}
}
