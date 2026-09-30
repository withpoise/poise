package stele

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// @verifies scn.artifactstorage.2a6f83301ab9.unit
func TestArtifactURLPresignsABoundedLinkOffline(t *testing.T) {
	fake := newFakeS3(t)
	root, digests := pushArtifactsFixture(t)
	if code, stdout, stderr := runArtifacts(t, root, fake.config(), "push"); code != 0 {
		t.Fatalf("push = %d\n%s%s", code, stdout, stderr)
	}
	pushed := len(fake.requests())
	video := digests["test-results/checkout/video.webm"]
	code, stdout, stderr := runArtifacts(t, root, fake.config(), "url", video, "--expires", "10m")
	link := strings.TrimSpace(stdout)
	if code != 0 || stderr != "" || !strings.Contains(link, "response-content-type=video%2Fwebm") ||
		!strings.Contains(link, "X-Amz-Expires=600") || len(fake.requests()) != pushed {
		t.Fatalf("url = %d %q %q", code, stdout, stderr)
	}
	get := func() (int, string, string) {
		response, err := http.Get(link)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		body, _ := io.ReadAll(response.Body)
		return response.StatusCode, response.Header.Get("Content-Type"), string(body)
	}
	fake.with(func() { fake.clock = fake.clock.Add(9 * time.Minute) })
	if status, contentType, body := get(); status != 200 || contentType != "video/webm" || body != "video bytes" {
		t.Fatalf("within expiry = %d %s %q", status, contentType, body)
	}
	fake.with(func() { fake.clock = fake.clock.Add(2 * time.Minute) })
	if status, _, _ := get(); status != 403 {
		t.Fatalf("after expiry = %d", status)
	}
	// A tampered link is refused.
	fake.with(func() { fake.clock = fake.clock.Add(-10 * time.Minute) })
	link = strings.Replace(link, "X-Amz-Expires=600", "X-Amz-Expires=6000", 1)
	if status, _, _ := get(); status != 403 {
		t.Fatalf("tampered = %d", status)
	}
	for _, expires := range []string{"2h", "0s", "soon"} {
		code, _, stderr := runArtifacts(t, root, fake.config(), "url", video, "--expires", expires)
		if code != 2 || !strings.Contains(stderr, "--expires must be a duration from 1s to 1h0m0s "+
			"(artifactStorage.maxUrlExpirySeconds 3600)") {
			t.Fatalf("--expires %s = %d %s", expires, code, stderr)
		}
	}
	// Seconds, JSON, and the default expiry.
	code, stdout, _ = runArtifacts(t, root, fake.config(), "url", video, "--expires", "90", "--json")
	var shown ArtifactLink
	mustJSONUnmarshal(t, stdout, &shown)
	if code != 0 || shown.Digest != video || !strings.HasSuffix(shown.Key, strings.TrimPrefix(video, "sha256:")) ||
		shown.Expires != "2026-09-22T12:02:30Z" || !strings.Contains(shown.URL, "X-Amz-Expires=90") {
		t.Fatalf("json = %d %s", code, stdout)
	}
	if _, stdout, _ := runArtifacts(t, root, fake.config(), "url", video); !strings.Contains(stdout,
		"X-Amz-Expires=900") {
		t.Fatalf("default expiry: %s", stdout)
	}
	short := fake.config()
	short.MaxURLExpirySeconds = 60
	if _, stdout, _ := runArtifacts(t, root, short, "url", video); !strings.Contains(stdout, "X-Amz-Expires=60&") {
		t.Fatalf("capped default expiry: %s", stdout)
	}
	// A digest no record marks stored gets a note; a malformed one fails.
	unknown := "sha256:" + strings.Repeat("b", 64)
	code, stdout, stderr = runArtifacts(t, root, fake.config(), "url", unknown)
	if code != 0 || !strings.Contains(stderr, "no local record marks "+unknown+" as stored") ||
		strings.Contains(stdout, "response-content-type") {
		t.Fatalf("unknown = %d %s %s", code, stdout, stderr)
	}
	for _, arguments := range [][]string{{"url", "sha256:nope"}, {"url"}, {"url", video, video}} {
		if code, _, _ := runArtifacts(t, root, fake.config(), arguments...); code != 2 {
			t.Fatalf("%v = %d", arguments, code)
		}
	}
	artifactLookup = fakeEnvironment(nil)
	if code, _, stderr := runArtifacts(t, root, fake.config(), "url", video); code != 2 ||
		!strings.Contains(stderr, "AWS_ACCESS_KEY_ID") {
		t.Fatalf("without credentials = %d %s", code, stderr)
	}
}

func TestArtifactURLIsMaskedInGitHubActions(t *testing.T) {
	fake := newFakeS3(t)
	root, digests := pushArtifactsFixture(t)
	artifactLookup = fakeEnvironment(map[string]string{
		"AWS_ACCESS_KEY_ID": fakeAccessKey, "AWS_SECRET_ACCESS_KEY": fakeSecretKey, "GITHUB_ACTIONS": "true",
	})
	_, stdout, _ := runArtifacts(t, root, fake.config(), "url", digests["test-results/checkout/video.webm"])
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 2 || lines[0] != "::add-mask::"+lines[1] || strings.Contains(stdout, "X-Amz-Security-Token") {
		t.Fatalf("output = %q", stdout)
	}
	_, stdout, _ = runArtifacts(t, root, fake.config(), "url", digests["test-results/checkout/video.webm"], "--json")
	var link ArtifactLink
	first, rest, _ := strings.Cut(stdout, "\n")
	if err := json.Unmarshal([]byte(rest), &link); err != nil || first != "::add-mask::"+link.URL {
		t.Fatalf("json output = %q", stdout)
	}
}
