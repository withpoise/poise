package stele

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// webmBytes is the start of a WebM file.
var webmBytes = []byte{0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x86, 0x81}

// hostAttachments are the attachments the stubbed journey test records.
var hostAttachments = []struct{ name, contentType, path, content string }{
	{"video", "video/webm", "test-results/journey/video.webm", string(webmBytes)},
	{"trace", "application/zip", "test-results/journey/trace.zip", "PK zip trace"},
	{"report", "text/html", "test-results/journey/report.html", "<script>alert(1)</script>"},
	{"lost", "image/png", "test-results/journey/lost.png", ""},
}

// storedMediaFixture is the stored UI fixture after discovery, a capture,
// and a test run whose journey test records a WebM video, a trace, an HTML
// report, and an attachment whose file is missing, all uploaded to the
// fake automatically.
func storedMediaFixture(t *testing.T, fake *fakeS3) string {
	t.Helper()
	root := storedUIFixture(t, fake, "", true)
	if code, stdout, stderr := runUI(t, root, "capture", "--change", "checkout"); code != 1 {
		t.Fatalf("capture = %d\n%s%s", code, stdout, stderr)
	}
	original := runTestGroups
	t.Cleanup(func() { runTestGroups = original })
	runTestGroups = func(root string, groups []testGroup, _ groupReporter) (map[testGroupKey]TestExecution,
		[]batchEvent,
	) {
		executions := make(map[testGroupKey]TestExecution, len(groups))
		for _, group := range groups {
			execution := groupExecution(group, exactResult{passed: true, executed: true})
			if group.Key.Selector == "journey" {
				for _, attachment := range hostAttachments {
					if attachment.content != "" {
						writeFixture(t, root, attachment.path, attachment.content)
					}
					execution.Attachments = append(execution.Attachments, TestAttachment{
						Name: attachment.name, ContentType: attachment.contentType, Path: attachment.path,
					})
				}
			}
			executions[group.Key] = execution
		}
		return executions, nil
	}
	if code, stdout, stderr := runCommand(t, "test", "--root", root, "--change", "checkout", "--color",
		"never"); code != 0 || strings.Contains(stderr, "not stored") {
		t.Fatalf("test = %d\n%s%s", code, stdout, stderr)
	}
	return root
}

// startStoppableHost starts a host for the checkout change and returns its
// page and a function that stops it and waits.
func startStoppableHost(t *testing.T, root string) (string, func()) {
	t.Helper()
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	host, err := startReviewHost(ctx, reviewHostConfig{
		backend: backend, scope: ReviewScope{Kind: "change", ID: "checkout"},
		renderer: fullReviewRenderer(fakeRendererFiles()),
	})
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			cancel()
			<-host.done
		}
	}
	t.Cleanup(stop)
	return host.pageURL(reviewPhaseImplementation), stop
}

// mediaStatusOf fetches the media status of a digest.
func mediaStatusOf(t *testing.T, page, digest string) reviewMediaStatus {
	t.Helper()
	status, body := hostGet(t, page, "api/media/"+strings.TrimPrefix(digest, "sha256:"))
	var answer reviewMediaStatus
	if status != http.StatusOK || json.Unmarshal(body, &answer) != nil {
		t.Fatalf("media status %d: %s", status, body)
	}
	return answer
}

// sessionFiles lists the files of every media session directory under the
// temporary directory.
func sessionFiles(t *testing.T, temporary string) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(temporary, "stele-review-media-*", "*"))
	sessions, _ := filepath.Glob(filepath.Join(temporary, "stele-review-media-*"))
	return append(sessions, files...)
}

// storedCaptureMedia returns the stored capture media of a role.
func storedCaptureMedia(t *testing.T, root, role string) *UiMediaRef {
	t.Helper()
	for _, capture := range readUIResultsFile(diskFiles{}, root, uiResultsPath) {
		for _, reference := range capture.mediaRoles() {
			if reference.role == role && reference.media != nil {
				return reference.media
			}
		}
	}
	t.Fatalf("no stored %s", role)
	return nil
}

// removeStoredCopies removes every stored capture file of a digest, since
// identical captures share their bytes.
func removeStoredCopies(t *testing.T, root string, digests ...string) {
	t.Helper()
	for _, capture := range readUIResultsFile(diskFiles{}, root, uiResultsPath) {
		for _, reference := range capture.mediaRoles() {
			if reference.media != nil && contains(digests, reference.media.Digest) {
				removeFixture(t, root, reference.media.Ref)
			}
		}
	}
}

// @verifies scn.reviewhost.83b8f5164aa1.unit
func TestReviewHostServesThumbnailsBaselinesAndDesignImages(t *testing.T) {
	fake := newFakeS3(t)
	root := storedUIFixture(t, fake, artifactUploadManual, true)
	if code, _, _ := runUI(t, root, "capture", "--change", "checkout"); code != 1 {
		t.Fatal("capture failed to run")
	}
	page, _ := startStoppableHost(t, root)
	thumbnail := pngBytes(390, 844, 7)
	baseline := storedCaptureMedia(t, root, "expected")
	design := readTestFile(t, root, uiDesignPath)
	if !strings.HasPrefix(baseline.Ref, "design/baselines/") {
		t.Fatalf("expected = %#v", baseline)
	}
	for name, content := range map[string]string{
		"thumbnail": string(thumbnail), "baseline": readTestFile(t, root, baseline.Ref), "design": design,
	} {
		response, body := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(uiContentDigest([]byte(content)),
			"sha256:"), "")
		if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/png" ||
			string(body) != content || mediaStatusOf(t, page, uiContentDigest([]byte(content))).Source != "local" {
			t.Fatalf("%s = %d %q", name, response.StatusCode, response.Header)
		}
	}
	if len(fake.requests()) != 0 {
		t.Fatalf("local media reached storage: %v", fake.requests())
	}
	// A design file that is not an image is not served, from the workspace
	// or from storage.
	text := uiFixture(t)
	writeFixture(t, text, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"artifactStorage": `+storageSection(t, fake.config(), artifactUploadManual)+`}`)
	content := readTestFile(t, text, uiDesignPath)
	fake.with(func() { fake.objects[autoKey(content)] = []byte(content) })
	textPage, _ := startStoppableHost(t, text)
	digest := uiContentDigest([]byte(content))
	if response, _ := hostMediaRequest(t, textPage, "media/"+strings.TrimPrefix(digest, "sha256:"), ""); response.
		StatusCode != http.StatusNotFound || mediaStatusOf(t, textPage, digest).Reason != reviewMediaStorageFailed {
		t.Fatalf("a text design was served: %d", response.StatusCode)
	}
}

// @verifies scn.reviewhost.7f72355bd0fc.unit
func TestReviewHostServesPlaywrightAttachmentsWithoutRenderingThem(t *testing.T) {
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	page, _ := startStoppableHost(t, root)
	digest := func(content string) string { return strings.TrimPrefix(uiContentDigest([]byte(content)), "sha256:") }
	response, body := hostMediaRequest(t, page, "media/"+digest(string(webmBytes)), "bytes=0-3")
	if response.StatusCode != http.StatusPartialContent || response.Header.Get("Content-Type") != "video/webm" ||
		string(body) != string(webmBytes[:4]) || response.Header.Get("Content-Disposition") != "" {
		t.Fatalf("video = %d %q", response.StatusCode, response.Header)
	}
	for _, content := range []string{hostAttachments[1].content, hostAttachments[2].content} {
		response, body := hostMediaRequest(t, page, "media/"+digest(content), "")
		if response.StatusCode != http.StatusOK || string(body) != content ||
			response.Header.Get("Content-Type") != "application/octet-stream" ||
			response.Header.Get("Content-Disposition") != "attachment" ||
			response.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("download %q = %d %q", content, response.StatusCode, response.Header)
		}
	}
	snapshot := hostSnapshot(t, page, reviewPhaseImplementation)
	lost := false
	for _, ref := range reviewAttachmentRefs(snapshot) {
		lost = lost || ref.media.Ref == hostAttachments[3].path
	}
	presented := strings.Contains(string(mustMarshal(t, snapshot)), hostAttachments[3].path)
	if lost || !presented {
		t.Fatalf("the attachment without a digest: requestable %v, presented %v", lost, presented)
	}
}

// mustMarshal encodes a value or fails.
func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	content, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// @verifies scn.reviewhost.3e06008f2a5b.unit
func TestReviewHostServesMediaThatExistOnlyInStorage(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	screenshot := storedCaptureMedia(t, root, "actual")
	recording := storedCaptureMedia(t, root, "recording")
	video := uiContentDigest(webmBytes)
	removeStoredCopies(t, root, screenshot.Digest, recording.Digest)
	removeFixture(t, root, hostAttachments[0].path)
	fake.with(func() { fake.log = nil })
	page, stop := startStoppableHost(t, root)
	responses := make([]*http.Response, 0)
	response, body := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(screenshot.Digest, "sha256:"), "")
	responses = append(responses, response)
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/png" ||
		uiContentDigest(body) != screenshot.Digest {
		t.Fatalf("screenshot = %d %q", response.StatusCode, response.Header)
	}
	for _, byteRange := range []string{"bytes=4-7", "bytes=0-3"} {
		response, body := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(recording.Digest, "sha256:"),
			byteRange)
		responses = append(responses, response)
		if response.StatusCode != http.StatusPartialContent || response.Header.Get("Content-Type") != "video/mp4" ||
			len(body) != 4 {
			t.Fatalf("recording %s = %d %q", byteRange, response.StatusCode, response.Header)
		}
	}
	response, body = hostMediaRequest(t, page, "media/"+strings.TrimPrefix(video, "sha256:"), "")
	responses = append(responses, response)
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "video/webm" ||
		string(body) != string(webmBytes) {
		t.Fatalf("attachment = %d %q", response.StatusCode, response.Header)
	}
	gets := 0
	for _, request := range fake.requests() {
		if strings.HasPrefix(request, "GET ") {
			gets++
		}
	}
	if gets != 3 || len(fake.requests()) != 3 {
		t.Fatalf("storage requests = %v", fake.requests())
	}
	for _, response := range responses {
		policy := response.Header.Get("Content-Security-Policy")
		for name, values := range response.Header {
			if strings.Contains(strings.Join(values, " "), "X-Amz-") || strings.Contains(name, "Amz") {
				t.Fatalf("a response header carries a signature: %s", name)
			}
		}
		if policy != reviewHostPolicy {
			t.Fatalf("policy = %q", policy)
		}
	}
	for _, digest := range []string{screenshot.Digest, recording.Digest, video} {
		if status := mediaStatusOf(t, page, digest); status.Source != "storage" || status.Reason != "" {
			t.Fatalf("status of %s = %#v", digest, status)
		}
	}
	if len(sessionFiles(t, temporary)) != 4 {
		t.Fatalf("session files = %v", sessionFiles(t, temporary))
	}
	stop()
	if files := sessionFiles(t, temporary); len(files) != 0 {
		t.Fatalf("the session directory remains: %v", files)
	}
}

// @verifies scn.reviewhost.e51b5a39c0fb.unit
func TestReviewHostPrefersTheLocalFileAndStaysOffline(t *testing.T) {
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	screenshot := storedCaptureMedia(t, root, "actual")
	if screenshot.Remote == nil {
		t.Fatal("the fixture's screenshot is not stored")
	}
	artifactLookup = fakeEnvironment(map[string]string{})
	fake.with(func() { fake.log = nil })
	page, _ := startStoppableHost(t, root)
	response, body := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(screenshot.Digest, "sha256:"), "")
	if response.StatusCode != http.StatusOK || uiContentDigest(body) != screenshot.Digest ||
		mediaStatusOf(t, page, screenshot.Digest).Source != "local" || len(fake.requests()) != 0 {
		t.Fatalf("local = %d %v", response.StatusCode, fake.requests())
	}
}

// @verifies scn.reviewhost.f7c06ea0d96d.unit
func TestReviewHostExplainsMediaThatCannotBeShown(t *testing.T) {
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	screenshot := storedCaptureMedia(t, root, "actual")
	diff := storedCaptureMedia(t, root, "diff")
	recording := storedCaptureMedia(t, root, "recording")
	removeStoredCopies(t, root, screenshot.Digest, diff.Digest, recording.Digest)
	config := readTestFile(t, root, "stele.config.json")
	notFound := func(page, digest string) reviewMediaStatus {
		t.Helper()
		response, _ := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(digest, "sha256:"), "")
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("%s was served: %d", digest, response.StatusCode)
		}
		return mediaStatusOf(t, page, digest)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"ui": {"adapter": {"command": ["stub"]}}}`)
	page, stop := startStoppableHost(t, root)
	if status := notFound(page, screenshot.Digest); status.Reason != reviewMediaNotConfigured ||
		status.Source != "unavailable" || status.Message == "" {
		t.Fatalf("not configured = %#v", status)
	}
	stop()
	writeFixture(t, root, "stele.config.json", config)
	artifactLookup = fakeEnvironment(map[string]string{"AWS_ACCESS_KEY_ID": fakeAccessKey})
	page, stop = startStoppableHost(t, root)
	if status := notFound(page, screenshot.Digest); status.Reason != reviewMediaNoCredentials ||
		!strings.Contains(status.Message, "AWS_SECRET_ACCESS_KEY") {
		t.Fatalf("no credentials = %#v", status)
	}
	stop()
	artifactLookup = fakeEnvironment(map[string]string{
		"AWS_ACCESS_KEY_ID": fakeAccessKey, "AWS_SECRET_ACCESS_KEY": fakeSecretKey,
		"AWS_SESSION_TOKEN": fakeSessionToken,
	})
	diffKey := "ci/stele/sha256/" + strings.TrimPrefix(diff.Digest, "sha256:")
	recordingKey := "ci/stele/sha256/" + strings.TrimPrefix(recording.Digest, "sha256:")
	fake.with(func() {
		delete(fake.objects, diffKey)
		fake.failures["GET "+recordingKey] = []int{403}
		fake.codes[403] = "AccessDenied"
		fake.log = nil
	})
	// A reference whose remote names another endpoint is fetched from the
	// configured storage only.
	file := readTestFile(t, root, uiResultsPath)
	writeFixture(t, root, uiResultsPath, strings.ReplaceAll(file, fake.server.URL, "https://elsewhere.invalid"))
	page, _ = startStoppableHost(t, root)
	if status := mediaStatusOf(t, page, diff.Digest); status.Source != "storage" {
		t.Fatalf("before any fetch = %#v", status)
	}
	if status := notFound(page, diff.Digest); status.Reason != reviewMediaNotStored || status.Status != 404 {
		t.Fatalf("not stored = %#v", status)
	}
	if status := notFound(page, recording.Digest); status.Reason != reviewMediaStorageFailed ||
		status.Status != 403 || status.Code != "AccessDenied" || !strings.Contains(status.Message,
		"HTTP 403 AccessDenied") {
		t.Fatalf("denied = %#v", status)
	}
	response, _ := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(screenshot.Digest, "sha256:"), "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("a remote naming another endpoint was not fetched from the configured one: %d",
			response.StatusCode)
	}
	for _, request := range fake.requests() {
		if !strings.HasPrefix(request, "GET ci/stele/sha256/") {
			t.Fatalf("unexpected request %s", request)
		}
	}
	if status, _ := hostGet(t, page, "api/media/"+strings.Repeat("0", 64)); status != http.StatusNotFound {
		t.Fatalf("status of an unreferenced digest = %d", status)
	}
}

// @verifies scn.reviewhost.c51a4d4b967d.unit
func TestReviewHostRefusesStoredBytesThatDoNotMatch(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	screenshot := storedCaptureMedia(t, root, "actual")
	removeStoredCopies(t, root, screenshot.Digest)
	answers := map[string]func(http.ResponseWriter){
		"altered": func(writer http.ResponseWriter) {
			altered := pngBytes(390, 844, 99)
			_, _ = writer.Write(altered)
		},
		"oversized": func(writer http.ResponseWriter) {
			_, _ = writer.Write(append(pngBytes(390, 844, 2), 0, 0, 0, 0))
		},
		"redirect": func(writer http.ResponseWriter) {
			writer.Header().Set("Location", fake.server.URL+"/elsewhere")
			writer.WriteHeader(http.StatusTemporaryRedirect)
		},
		"interrupted": func(writer http.ResponseWriter) {
			writer.Header().Set("Content-Length", "1000")
			_, _ = writer.Write([]byte("short"))
		},
		"failing": func(writer http.ResponseWriter) {
			writer.WriteHeader(http.StatusInternalServerError)
			_, _ = writer.Write([]byte("<Error><Code>InternalError</Code></Error>"))
		},
		"dropped": func(writer http.ResponseWriter) {
			fake.fail(writer, 0)
		},
	}
	for name, answer := range answers {
		fake.with(func() {
			fake.log = nil
			fake.answerGet = func(writer http.ResponseWriter, _ string) bool {
				answer(writer)
				return true
			}
		})
		page, stop := startStoppableHost(t, root)
		response, body := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(screenshot.Digest, "sha256:"), "")
		status := mediaStatusOf(t, page, screenshot.Digest)
		if response.StatusCode != http.StatusNotFound || len(body) > 20 || status.Reason != reviewMediaStorageFailed {
			t.Fatalf("%s = %d %#v", name, response.StatusCode, status)
		}
		for _, request := range fake.requests() {
			if strings.Contains(request, "elsewhere") {
				t.Fatalf("%s followed a redirect: %v", name, fake.requests())
			}
		}
		for _, file := range sessionFiles(t, temporary) {
			if strings.HasSuffix(file, strings.TrimPrefix(screenshot.Digest, "sha256:")) ||
				strings.Contains(filepath.Base(file), "fetch-") {
				t.Fatalf("%s kept %s", name, file)
			}
		}
		stop()
	}
	// A fetched file that can no longer be opened, and a session directory
	// that cannot take a new file, are not served.
	recording := storedCaptureMedia(t, root, "recording")
	removeStoredCopies(t, root, recording.Digest)
	fake.with(func() { fake.answerGet = nil })
	page, stop := startStoppableHost(t, root)
	if response, _ := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(screenshot.Digest, "sha256:"),
		""); response.StatusCode != http.StatusOK {
		t.Fatalf("a matching object was refused: %d", response.StatusCode)
	}
	sessions, _ := filepath.Glob(filepath.Join(temporary, "stele-review-media-*"))
	fetched := filepath.Join(sessions[0], strings.TrimPrefix(screenshot.Digest, "sha256:"))
	for _, change := range []struct {
		path string
		mode os.FileMode
	}{{fetched, 0}, {sessions[0], 0o500}} {
		if err := os.Chmod(change.path, change.mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, digest := range []string{screenshot.Digest, recording.Digest} {
		if response, _ := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(digest, "sha256:"),
			""); response.StatusCode != http.StatusNotFound {
			t.Fatalf("%s was served from an unusable session: %d", digest, response.StatusCode)
		}
	}
	if err := os.Chmod(sessions[0], 0o700); err != nil {
		t.Fatal(err)
	}
	stop()
	// A session directory that cannot be created fails the fetch.
	t.Setenv("TMPDIR", filepath.Join(temporary, "missing", "directory"))
	page, _ = startStoppableHost(t, root)
	if response, _ := hostMediaRequest(t, page, "media/"+strings.TrimPrefix(screenshot.Digest, "sha256:"),
		""); response.StatusCode != http.StatusNotFound {
		t.Fatalf("no session directory = %d", response.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(temporary, "missing")); err == nil {
		t.Fatal("a session directory was created")
	}
}

func TestReviewMediaNeedsAValidStorageConfiguration(t *testing.T) {
	root := uiFixture(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"artifactStorage": {"type": "gcs"}}`)
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	scope := ReviewScope{Kind: "change", ID: "checkout"}
	if _, err := backend.GetReview(t.Context(), mcpReviewInput{Phase: reviewPhaseImplementation, Scope: scope}); err ==
		nil || !strings.Contains(err.Error(), "artifactStorage.type must be s3") {
		t.Fatalf("invalid storage = %v", err)
	}
	if _, err := backend.ReviewMedia(t.Context(), scope, uiContentDigest([]byte("x"))); err == nil {
		t.Fatal("media were served with an invalid storage configuration")
	}
}
