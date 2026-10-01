package stele

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// startMediaSourceHost starts a host with media from storage first for the
// checkout change, as a scoped host or a workspace host, and returns the
// suffix its media requests need, its page, and a function that stops it
// and waits.
func startMediaSourceHost(t *testing.T, root string, workspace bool) (string, string, func()) {
	t.Helper()
	backend, err := newDiskMCPReviewBackend(root)
	if err != nil {
		t.Fatal(err)
	}
	config := reviewHostConfig{
		backend: backend, scope: ReviewScope{Kind: "change", ID: "checkout"},
		renderer: fullReviewRenderer(fakeRendererFiles()), mediaStorage: true,
	}
	suffix := ""
	if workspace {
		resolved, err := filepath.EvalSymlinks(filepath.Join(workspaceRendererDir(t, "", nil), "workspace"))
		if err != nil {
			t.Fatal(err)
		}
		config = reviewHostConfig{
			backend: backend, workspace: true, root: backend.root, renderer: os.DirFS(resolved),
			rendererDir: resolved, mediaStorage: true,
		}
		suffix = "?change=checkout"
	}
	ctx, cancel := context.WithCancel(context.Background())
	host, err := startReviewHost(ctx, config)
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
	return suffix, choose(workspace, host.workspaceURL(), host.pageURL(reviewPhaseImplementation)), stop
}

// mediaPath is the media route of a digest, with a request suffix.
func mediaPath(route, digest, suffix string) string {
	return route + strings.TrimPrefix(digest, "sha256:") + suffix
}

// storedGets counts the storage GETs of one digest in the fake's log.
func storedGets(fake *fakeS3, digest string) int {
	count := 0
	for _, request := range fake.requests() {
		if request == "GET ci/stele/sha256/"+strings.TrimPrefix(digest, "sha256:") {
			count++
		}
	}
	return count
}

// statusWith fetches the media status of a digest with a request suffix.
func statusWith(t *testing.T, page, digest, suffix string) reviewMediaStatus {
	t.Helper()
	return mediaStatusOf(t, page, digest+suffix)
}

// storedField reads a status's stored field: "true", "false", or "unknown".
func storedField(status reviewMediaStatus) string {
	switch {
	case status.Stored == nil:
		return "unknown"
	case *status.Stored:
		return "true"
	default:
		return "false"
	}
}

// @verifies scn.reviewhost.8f63e9443b2b.unit
func TestReviewHostServesTheStoredCopyAlthoughALocalCopyExists(t *testing.T) {
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	screenshot := storedCaptureMedia(t, root, "actual")
	recording := storedCaptureMedia(t, root, "recording")
	if _, err := os.Stat(filepath.Join(root, screenshot.Ref)); err != nil {
		t.Fatalf("the screenshot is not local: %v", err)
	}
	for _, workspace := range []bool{false, true} {
		fake.with(func() { fake.log = nil })
		suffix, page, _ := startMediaSourceHost(t, root, workspace)
		if status := statusWith(t, page, screenshot.Digest, suffix); status.Source != reviewMediaStorage ||
			storedField(status) != "unknown" || len(fake.requests()) != 0 {
			t.Fatalf("workspace %v: status before a view = %#v, requests %v", workspace, status, fake.requests())
		}
		response, body := hostMediaRequest(t, page, mediaPath("media/", screenshot.Digest, suffix), "")
		if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/png" ||
			uiContentDigest(body) != screenshot.Digest {
			t.Fatalf("workspace %v: screenshot = %d %q", workspace, response.StatusCode, response.Header)
		}
		response, body = hostMediaRequest(t, page, mediaPath("media/", recording.Digest, suffix), "bytes=0-3")
		if response.StatusCode != http.StatusPartialContent || response.Header.Get("Content-Type") != "video/mp4" ||
			len(body) != 4 {
			t.Fatalf("workspace %v: recording = %d %q", workspace, response.StatusCode, response.Header)
		}
		for _, digest := range []string{screenshot.Digest, recording.Digest} {
			if gets := storedGets(fake, digest); gets != 1 {
				t.Fatalf("workspace %v: %d GETs of %s: %v", workspace, gets, digest, fake.requests())
			}
			if status := statusWith(t, page, digest, suffix); status.Source != reviewMediaStorage ||
				storedField(status) != "true" || status.Reason != "" {
				t.Fatalf("workspace %v: status of %s = %#v", workspace, digest, status)
			}
		}
	}
}

// @verifies scn.reviewhost.b782936f6d2c.unit
func TestReviewHostServesTheLocalFileOnlyWhenTheBucketLacksTheObject(t *testing.T) {
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	screenshot := storedCaptureMedia(t, root, "actual")
	diff := storedCaptureMedia(t, root, "diff")
	removeStoredCopies(t, root, diff.Digest)
	fake.with(func() {
		delete(fake.objects, "ci/stele/sha256/"+strings.TrimPrefix(screenshot.Digest, "sha256:"))
		delete(fake.objects, "ci/stele/sha256/"+strings.TrimPrefix(diff.Digest, "sha256:"))
		fake.log = nil
	})
	_, page, _ := startMediaSourceHost(t, root, false)
	response, body := hostMediaRequest(t, page, mediaPath("media/", screenshot.Digest, ""), "")
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "image/png" ||
		uiContentDigest(body) != screenshot.Digest || storedGets(fake, screenshot.Digest) != 1 {
		t.Fatalf("local fallback = %d %v", response.StatusCode, fake.requests())
	}
	if status := mediaStatusOf(t, page, screenshot.Digest); status.Source != reviewMediaLocal ||
		storedField(status) != "false" || status.Reason != "" {
		t.Fatalf("local status = %#v", status)
	}
	if response, _ := hostMediaRequest(t, page, mediaPath("media/", diff.Digest, ""), ""); response.StatusCode !=
		http.StatusNotFound {
		t.Fatalf("a medium missing everywhere was served: %d", response.StatusCode)
	}
	if status := mediaStatusOf(t, page, diff.Digest); status.Source != "unavailable" ||
		status.Reason != reviewMediaNotStored || storedField(status) != "false" || status.Message == "" {
		t.Fatalf("missing status = %#v", status)
	}
	// An absence is not remembered: an object stored later is served from
	// storage on the next request.
	content := readTestFile(t, root, screenshot.Ref)
	fake.with(func() {
		fake.objects["ci/stele/sha256/"+strings.TrimPrefix(screenshot.Digest, "sha256:")] = []byte(content)
	})
	if response, _ := hostMediaRequest(t, page, mediaPath("media/", screenshot.Digest, ""), ""); response.
		StatusCode != http.StatusOK || storedGets(fake, screenshot.Digest) != 2 ||
		storedField(mediaStatusOf(t, page, screenshot.Digest)) != "true" {
		t.Fatalf("a later upload was not fetched: %d %v", response.StatusCode, fake.requests())
	}
}

// @verifies scn.reviewhost.518398762fa3.unit
func TestReviewHostShowsAStorageFailureInsteadOfTheLocalFile(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	screenshot := storedCaptureMedia(t, root, "actual")
	recording := storedCaptureMedia(t, root, "recording")
	screenshotKey := "ci/stele/sha256/" + strings.TrimPrefix(screenshot.Digest, "sha256:")
	recordingKey := "ci/stele/sha256/" + strings.TrimPrefix(recording.Digest, "sha256:")
	fake.with(func() {
		fake.failures["GET "+screenshotKey] = []int{403}
		fake.codes[403] = "AccessDenied"
		fake.answerGet = func(writer http.ResponseWriter, key string) bool {
			if key != recordingKey {
				return false
			}
			_, _ = writer.Write(bytes.Repeat([]byte{0}, 8))
			return true
		}
	})
	_, page, _ := startMediaSourceHost(t, root, false)
	for _, media := range []*UiMediaRef{screenshot, recording} {
		if _, err := os.Stat(filepath.Join(root, media.Ref)); err != nil {
			t.Fatalf("%s is not local: %v", media.Ref, err)
		}
		response, body := hostMediaRequest(t, page, mediaPath("media/", media.Digest, ""), "")
		status := mediaStatusOf(t, page, media.Digest)
		if response.StatusCode != http.StatusNotFound || uiContentDigest(body) == media.Digest ||
			status.Source != "unavailable" || status.Reason != reviewMediaStorageFailed ||
			storedField(status) != "unknown" {
			t.Fatalf("%s = %d %#v", media.Ref, response.StatusCode, status)
		}
		for _, file := range sessionFiles(t, temporary) {
			if strings.HasSuffix(file, strings.TrimPrefix(media.Digest, "sha256:")) {
				t.Fatalf("kept %s", file)
			}
		}
	}
	if status := mediaStatusOf(t, page, screenshot.Digest); status.Status != 403 || status.Code != "AccessDenied" {
		t.Fatalf("denied = %#v", status)
	}
}

// @verifies scn.reviewhost.27855da03bab.unit
func TestReviewHostReusesFetchedMediaForItsLifetime(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	screenshot := storedCaptureMedia(t, root, "actual")
	recording := storedCaptureMedia(t, root, "recording")
	whole := readTestFile(t, root, recording.Ref)
	fake.with(func() { fake.log = nil })
	_, page, stop := startMediaSourceHost(t, root, false)
	for range 3 {
		response, body := hostMediaRequest(t, page, mediaPath("media/", screenshot.Digest, ""), "")
		if response.StatusCode != http.StatusOK || uiContentDigest(body) != screenshot.Digest {
			t.Fatalf("screenshot = %d", response.StatusCode)
		}
	}
	for _, part := range []struct {
		header string
		from   int
	}{{"bytes=0-3", 0}, {"bytes=4-7", 4}, {"bytes=2-5", 2}} {
		response, body := hostMediaRequest(t, page, mediaPath("media/", recording.Digest, ""), part.header)
		if response.StatusCode != http.StatusPartialContent || string(body) != whole[part.from:part.from+4] {
			t.Fatalf("recording %s = %d %q", part.header, response.StatusCode, body)
		}
	}
	if storedGets(fake, screenshot.Digest) != 1 || storedGets(fake, recording.Digest) != 1 ||
		len(fake.requests()) != 2 {
		t.Fatalf("storage requests = %v", fake.requests())
	}
	if len(sessionFiles(t, temporary)) != 3 {
		t.Fatalf("session files = %v", sessionFiles(t, temporary))
	}
	stop()
	if files := sessionFiles(t, temporary); len(files) != 0 {
		t.Fatalf("the session directory remains: %v", files)
	}
}

// withMediaConfig writes the stored fixture's configuration with a review
// object.
func withMediaConfig(t *testing.T, root, original, review string) {
	t.Helper()
	writeFixture(t, root, "stele.config.json", strings.Replace(original, "{", `{"review": `+review+`, `, 1))
}

// @verifies scn.reviewhost.e1be748fc2ba.unit
func TestOpenLetsTheCommandLineOverrideTheConfiguredMediaSource(t *testing.T) {
	fake := newFakeS3(t)
	root := storedMediaFixture(t, fake)
	screenshot := storedCaptureMedia(t, root, "actual")
	original := readTestFile(t, root, "stele.config.json")
	stubOpen(t, fakeRendererFiles(), nil)
	for _, test := range []struct {
		media, option string
		gets          int
	}{{"storage", "local", 0}, {"local", "storage", 1}} {
		withMediaConfig(t, root, original, `{"media": "`+test.media+`"}`)
		fake.with(func() { fake.log = nil })
		run := startOpen(t, "--root", root, "--change", "checkout", "--no-browser", "--media", test.option)
		page := run.url(t)
		response, body := hostMediaRequest(t, page, mediaPath("media/", screenshot.Digest, ""), "")
		status := mediaStatusOf(t, page, screenshot.Digest)
		if response.StatusCode != http.StatusOK || uiContentDigest(body) != screenshot.Digest ||
			storedGets(fake, screenshot.Digest) != test.gets || len(fake.requests()) != test.gets ||
			status.Source != test.option {
			t.Fatalf("--media %s over %s = %d %#v %v", test.option, test.media, response.StatusCode, status,
				fake.requests())
		}
		if code := run.stop(t); code != 0 {
			t.Fatalf("exit %d: %s", code, run.stderr.String())
		}
	}
	// Without the option, the configuration chooses.
	withMediaConfig(t, root, original, `{"media": "storage"}`)
	fake.with(func() { fake.log = nil })
	run := startOpen(t, "--root", root, "--change", "checkout", "--no-browser")
	if response, _ := hostMediaRequest(t, run.url(t), mediaPath("media/", screenshot.Digest, ""), ""); response.
		StatusCode != http.StatusOK || storedGets(fake, screenshot.Digest) != 1 {
		t.Fatalf("configured storage = %d %v", response.StatusCode, fake.requests())
	}
	if code := run.stop(t); code != 0 {
		t.Fatalf("exit %d", code)
	}
}

// @verifies scn.reviewhost.ff5450f9ccea.unit
func TestOpenRefusesStorageMediaWithoutConfigurationOrCredentials(t *testing.T) {
	fake := newFakeS3(t)
	root := reviewFixture(t)
	launched, _ := stubOpen(t, nil, nil)
	listens := countListens(t)
	storage := `"artifactStorage": ` + storageSection(t, fake.config(), artifactUploadManual)
	for _, test := range []struct {
		config      string
		environment map[string]string
		arguments   []string
		want        []string
	}{
		{
			`{"schemaVersion": 1, "adapter": "openspec"}`, nil,
			[]string{"--change", "example", "--media", "storage"},
			[]string{"--media storage needs artifactStorage in stele.config.json", "--media local"},
		},
		{
			`{"schemaVersion": 1, "adapter": "openspec", ` + storage + `}`,
			map[string]string{"AWS_ACCESS_KEY_ID": fakeAccessKey},
			[]string{"--change", "example", "--media", "storage"},
			[]string{"--media storage needs AWS_SECRET_ACCESS_KEY in the environment", "environment file"},
		},
		{
			`{"schemaVersion": 1, "adapter": "openspec", "review": {"media": "storage"}, ` + storage + `}`,
			map[string]string{},
			[]string{"--workspace"},
			[]string{`review.media "storage" in stele.config.json needs AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY`},
		},
	} {
		writeFixture(t, root, "stele.config.json", test.config)
		if test.environment != nil {
			artifactLookup = fakeEnvironment(test.environment)
		}
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"open", "--root", root}, test.arguments...), &stdout, &stderr)
		for _, want := range test.want {
			if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), want) {
				t.Fatalf("%v: exit %d stdout %q stderr %q", test.arguments, code, stdout.String(), stderr.String())
			}
		}
	}
	if *listens != 0 || len(*launched) != 0 || len(fake.requests()) != 0 {
		t.Fatalf("listened %d times, opened %#v, requests %v", *listens, *launched, fake.requests())
	}
}

// @verifies scn.reviewhost.4ebb6167dc5c.unit
func TestOpenRejectsAnUnknownMediaSource(t *testing.T) {
	root := reviewFixture(t)
	launched, _ := stubOpen(t, fakeRendererFiles(), nil)
	listens := countListens(t)
	for _, test := range []struct {
		config    string
		arguments []string
		want      string
	}{
		{"", []string{"--media", "remote"}, `--media must be "local" or "storage"`},
		{
			`{"schemaVersion": 1, "adapter": "openspec", "review": {"media": "bucket"}}`, nil,
			`invalid review.media in stele.config.json: "bucket" must be "local" or "storage"`,
		},
	} {
		if test.config != "" {
			writeFixture(t, root, "stele.config.json", test.config)
		}
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"open", "--root", root, "--change", "example"}, test.arguments...), &stdout,
			&stderr)
		if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), test.want) {
			t.Fatalf("%v: exit %d stderr %q", test.arguments, code, stderr.String())
		}
	}
	if *listens != 0 || len(*launched) != 0 {
		t.Fatalf("listened %d times and opened %#v", *listens, *launched)
	}
}
