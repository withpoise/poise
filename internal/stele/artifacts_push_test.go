package stele

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// pushArtifactsFixture is a project whose evidence has a video and a trace
// attachment and whose UI results have an actual and a diff image, all
// digested. It returns the root and the four digests in path order.
func pushArtifactsFixture(t *testing.T) (string, map[string]string) {
	t.Helper()
	root := fixtureRoot(t)
	files := map[string]string{
		"test-results/checkout/video.webm":     "video bytes",
		"test-results/checkout/trace.zip":      "trace bytes",
		"artifacts/ui/captures/pay.actual.png": "actual image",
		"artifacts/ui/captures/pay.diff.png":   "diff image",
	}
	digests := map[string]string{}
	for path, content := range files {
		writeFixture(t, root, path, content)
		digests[path] = uiContentDigest([]byte(content))
	}
	selector := "pays"
	evidence := Evidence{
		SchemaVersion: evidenceSchemaVersion, Outcome: "passed",
		Executions: []TestExecution{{
			Path: "tests/e2e/checkout.spec.ts", Selector: &selector, ScenarioIDs: []string{}, Outcome: "passed",
			Attachments: []TestAttachment{
				{
					Name: "video", ContentType: "video/webm", Path: "test-results/checkout/video.webm",
					Digest: digests["test-results/checkout/video.webm"], Bytes: 11,
				},
				{
					Name: "trace", ContentType: "application/zip", Path: "test-results/checkout/trace.zip",
					Digest: digests["test-results/checkout/trace.zip"], Bytes: 11,
				},
			},
		}},
	}
	if err := writeJSON(root+"/"+defaultEvidencePath, evidence); err != nil {
		t.Fatal(err)
	}
	media := func(path, mediaType string) *UiMediaRef {
		return &UiMediaRef{
			Ref: path, Digest: digests[path], MediaType: mediaType, Bytes: int64(len(files[path])),
			Width: 390, Height: 844,
		}
	}
	if err := writeUIResultsFile(root, uiResultsPath, []UiStoredCapture{{UiResultEntry: UiResultEntry{
		Capture: "ui.checkout.0a1b2c3d4e5f.payment.light.render", Scope: "ui.checkout.0a1b2c3d4e5f",
		Member: "payment", Status: uiStatusMismatch,
		Actual: media("artifacts/ui/captures/pay.actual.png", "image/png"),
		Diff:   media("artifacts/ui/captures/pay.diff.png", "image/png"),
	}}}); err != nil {
		t.Fatal(err)
	}
	return root, digests
}

// runArtifacts runs `stele artifacts` with the storage configuration.
func runArtifacts(t *testing.T, root string, config *ArtifactStorageConfig, arguments ...string) (int, string, string) {
	t.Helper()
	content, _ := json.Marshal(map[string]any{"schemaVersion": 1, "artifactStorage": config})
	writeFixture(t, root, "stele.config.json", string(content))
	var stdout, stderr bytes.Buffer
	code := Run(append(append([]string{"artifacts"}, arguments...), "--root", root), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// @verifies scn.artifactstorage.c61df96664e4.unit
func TestArtifactPushUploadsNewArtifactsOnce(t *testing.T) {
	fake := newFakeS3(t)
	root, digests := pushArtifactsFixture(t)
	code, stdout, stderr := runArtifacts(t, root, fake.config(), "push")
	if code != 0 || strings.Count(stdout, "✓ uploaded") != 4 || !strings.Contains(stdout, "Artifacts: 4 uploaded") {
		t.Fatalf("first push = %d\n%s%s", code, stdout, stderr)
	}
	requests := fake.requests()
	if len(requests) != 8 {
		t.Fatalf("requests = %v", requests)
	}
	for path, digest := range digests {
		key := "ci/stele/sha256/" + strings.TrimPrefix(digest, "sha256:")
		body, _ := fake.object(key)
		if !contains(requests, "HEAD "+key) || !contains(requests, "PUT "+key) || len(body) == 0 {
			t.Fatalf("%s was not uploaded to %s: %v", path, key, requests)
		}
	}
	video := "ci/stele/sha256/" + strings.TrimPrefix(digests["test-results/checkout/video.webm"], "sha256:")
	diff := "ci/stele/sha256/" + strings.TrimPrefix(digests["artifacts/ui/captures/pay.diff.png"], "sha256:")
	_, videoType := fake.object(video)
	_, diffType := fake.object(diff)
	if videoType != "video/webm" || diffType != "image/png" {
		t.Fatalf("content types = %s %s", videoType, diffType)
	}
	var evidence Evidence
	mustJSONUnmarshal(t, readTestFile(t, root, defaultEvidencePath), &evidence)
	remote := evidence.Executions[0].Attachments[0].Remote
	if remote == nil || *remote != (ArtifactRemote{Endpoint: fake.server.URL, Bucket: fakeBucket, Key: video}) {
		t.Fatalf("evidence remote = %#v", remote)
	}
	results := readUIResultsFile(diskFiles{}, root, uiResultsPath)
	for _, capture := range results {
		if capture.Diff.Remote == nil || capture.Diff.Remote.Key != diff || capture.Actual.Remote == nil {
			t.Fatalf("UI result remote = %#v", capture)
		}
	}
	evidenceBefore := readTestFile(t, root, defaultEvidencePath)
	resultsBefore := readTestFile(t, root, uiResultsPath)
	code, stdout, _ = runArtifacts(t, root, fake.config(), "push", "--json")
	var result ArtifactPushResult
	mustJSONUnmarshal(t, stdout, &result)
	if code != 0 || result.Totals[artifactPresent] != 4 || len(result.Artifacts) != 4 {
		t.Fatalf("second push = %d %s", code, stdout)
	}
	for _, request := range fake.requests()[8:] {
		if !strings.HasPrefix(request, "HEAD ") {
			t.Fatalf("the second push sent %s", request)
		}
	}
	if readTestFile(t, root, defaultEvidencePath) != evidenceBefore ||
		readTestFile(t, root, uiResultsPath) != resultsBefore {
		t.Fatal("the second push rewrote a record")
	}
	// A digest selection narrows the push; an unknown one refuses it.
	code, stdout, _ = runArtifacts(t, root, fake.config(), "push", digests["test-results/checkout/trace.zip"])
	if code != 0 || strings.Count(stdout, "✓ present") != 1 {
		t.Fatalf("selected push = %d\n%s", code, stdout)
	}
	unknown := "sha256:" + strings.Repeat("0", 64)
	if code, _, stderr := runArtifacts(t, root, fake.config(), "push", unknown); code != 2 ||
		!strings.Contains(stderr, unknown+": no local record references this artifact") {
		t.Fatalf("unknown digest = %d %s", code, stderr)
	}
}

// @verifies scn.artifactstorage.c842bdfd5d1f.unit
func TestArtifactPushNeverOverwritesAnObject(t *testing.T) {
	fake := newFakeS3(t)
	root, digests := pushArtifactsFixture(t)
	existing := "ci/stele/sha256/" + strings.TrimPrefix(digests["test-results/checkout/video.webm"], "sha256:")
	racing := "ci/stele/sha256/" + strings.TrimPrefix(digests["test-results/checkout/trace.zip"], "sha256:")
	fake.with(func() { fake.objects[existing] = []byte("video bytes") })
	fake.with(func() { fake.failures["PUT "+racing] = []int{412} })
	code, stdout, stderr := runArtifacts(t, root, fake.config(), "push")
	if code != 0 || !strings.Contains(stdout, "Artifacts: 2 present · 2 uploaded") {
		t.Fatalf("push = %d\n%s%s", code, stdout, stderr)
	}
	count := func(request string) int {
		found := 0
		for _, logged := range fake.requests() {
			if logged == request {
				found++
			}
		}
		return found
	}
	if count("PUT "+existing) != 0 || count("PUT "+racing) != 1 {
		t.Fatalf("requests = %v", fake.requests())
	}
	for _, request := range fake.requests() {
		if !strings.HasPrefix(request, "HEAD ") && !strings.HasPrefix(request, "PUT ") {
			t.Fatalf("push sent %s", request)
		}
	}
	var evidence Evidence
	mustJSONUnmarshal(t, readTestFile(t, root, defaultEvidencePath), &evidence)
	for _, attachment := range evidence.Executions[0].Attachments {
		if attachment.Remote == nil {
			t.Fatalf("attachment %s has no remote", attachment.Name)
		}
	}
}

// @verifies scn.artifactstorage.a098294b4808.unit
func TestArtifactPushRefusesLocalFilesThatNoLongerMatch(t *testing.T) {
	fake := newFakeS3(t)
	root, digests := pushArtifactsFixture(t)
	writeFixture(t, root, "test-results/checkout/video.webm", "changed!")
	removeFixture(t, root, "artifacts/ui/captures/pay.actual.png")
	config := fake.config()
	config.MaxObjectBytes = 10
	writeFixture(t, root, "artifacts/ui/captures/pay.diff.png", "diff image")
	code, stdout, _ := runArtifacts(t, root, config, "push", "--json")
	var result ArtifactPushResult
	mustJSONUnmarshal(t, stdout, &result)
	outcomes := map[string]string{}
	for _, artifact := range result.Artifacts {
		outcomes[artifact.Path] = artifact.Outcome
	}
	want := map[string]string{
		"test-results/checkout/video.webm":     artifactChanged,
		"artifacts/ui/captures/pay.actual.png": artifactMissing,
		"test-results/checkout/trace.zip":      artifactTooLarge,
		"artifacts/ui/captures/pay.diff.png":   artifactUploaded,
	}
	if code != 1 || !reflect.DeepEqual(outcomes, want) {
		t.Fatalf("push = %d %v", code, outcomes)
	}
	for _, path := range []string{
		"test-results/checkout/video.webm", "artifacts/ui/captures/pay.actual.png",
		"test-results/checkout/trace.zip",
	} {
		key := "ci/stele/sha256/" + strings.TrimPrefix(digests[path], "sha256:")
		for _, request := range fake.requests() {
			if strings.HasSuffix(request, key) {
				t.Fatalf("a request was sent for %s: %s", path, request)
			}
		}
	}
	var evidence Evidence
	mustJSONUnmarshal(t, readTestFile(t, root, defaultEvidencePath), &evidence)
	for _, attachment := range evidence.Executions[0].Attachments {
		if attachment.Remote != nil {
			t.Fatalf("attachment %s gained a remote", attachment.Name)
		}
	}
	// An attachment without a digest and a path outside the project are
	// reported without requests.
	evidence.Executions[0].Attachments = append(evidence.Executions[0].Attachments,
		TestAttachment{Name: "screenshot", Path: "test-results/checkout/shot.png"},
		TestAttachment{Name: "escape", Path: "../outside.png", Digest: digests["test-results/checkout/trace.zip"]})
	if err := writeJSON(root+"/"+defaultEvidencePath, evidence); err != nil {
		t.Fatal(err)
	}
	_, stdout, _ = runArtifacts(t, root, config, "push")
	if !strings.Contains(stdout, "✗ not-digested   (no digest)  test-results/checkout/shot.png") ||
		!strings.Contains(stdout, "✗ missing        "+digests["test-results/checkout/trace.zip"]+"  ../outside.png") {
		t.Fatalf("second push:\n%s", stdout)
	}
}

// @verifies scn.artifactstorage.e207579e2674.unit
func TestArtifactPushDryRunNeedsNoNetwork(t *testing.T) {
	fake := newFakeS3(t)
	artifactLookup = fakeEnvironment(nil)
	root, digests := pushArtifactsFixture(t)
	config := fake.config()
	config.Endpoint = "http://127.0.0.1:1"
	before := readTestFile(t, root, defaultEvidencePath)
	code, stdout, stderr := runArtifacts(t, root, config, "push", "--dry-run")
	key := "ci/stele/sha256/" + strings.TrimPrefix(digests["test-results/checkout/video.webm"], "sha256:")
	if code != 0 || strings.Count(stdout, "○ ready") != 4 || !strings.Contains(stdout, "→ "+key) ||
		!strings.Contains(stdout, "artifacts push --dry-run") {
		t.Fatalf("dry run = %d\n%s%s", code, stdout, stderr)
	}
	if len(fake.requests()) != 0 || readTestFile(t, root, defaultEvidencePath) != before {
		t.Fatal("the dry run sent a request or wrote a record")
	}
	removeFixture(t, root, "test-results/checkout/trace.zip")
	if code, _, _ := runArtifacts(t, root, config, "push", "--dry-run"); code != 1 {
		t.Fatalf("dry run with a missing file = %d", code)
	}
	// Without records there is nothing to push.
	empty := fixtureRoot(t)
	if code, stdout, _ := runArtifacts(t, empty, config, "push", "--dry-run"); code != 0 ||
		!strings.Contains(stdout, "No local record references an artifact.") {
		t.Fatalf("empty push = %d\n%s", code, stdout)
	}
}

// @verifies scn.artifactstorage.340c0de00543.unit
func TestArtifactPushRefusesToRunWithoutCredentials(t *testing.T) {
	fake := newFakeS3(t)
	root, _ := pushArtifactsFixture(t)
	artifactLookup = fakeEnvironment(map[string]string{"AWS_ACCESS_KEY_ID": fakeAccessKey})
	code, _, stderr := runArtifacts(t, root, fake.config(), "push")
	if code != 2 || !strings.Contains(stderr, "AWS_SECRET_ACCESS_KEY is not set") ||
		strings.Contains(stderr, fakeAccessKey) || len(fake.requests()) != 0 {
		t.Fatalf("push = %d %s %v", code, stderr, fake.requests())
	}
	artifactLookup = fakeEnvironment(nil)
	if _, _, stderr := runArtifacts(t, root, fake.config(), "push"); !strings.Contains(stderr,
		"AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are not set") {
		t.Fatalf("no credentials: %s", stderr)
	}
	// Without configuration the commands refuse to run.
	var stdout, errors bytes.Buffer
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1}`)
	for _, command := range [][]string{{"push"}, {"url", "sha256:" + strings.Repeat("a", 64)}} {
		errors.Reset()
		if code := Run(append(append([]string{"artifacts"}, command...), "--root", root), &stdout,
			&errors); code != 2 || !strings.Contains(errors.String(), "artifact storage is not configured") {
			t.Fatalf("%v without configuration = %d %s", command, code, errors.String())
		}
	}
	for _, arguments := range [][]string{{"artifacts"}, {"artifacts", "delete"}} {
		errors.Reset()
		if code := Run(arguments, &stdout, &errors); code != 2 || !strings.Contains(errors.String(),
			"unknown artifacts command") {
			t.Fatalf("%v = %d %s", arguments, code, errors.String())
		}
	}
}

func TestDigestAttachmentsSkipsUnreadableFiles(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "out/video.webm", "video")
	executions := []TestExecution{{Attachments: []TestAttachment{
		{Name: "video", Path: "out/video.webm"},
		{Name: "gone", Path: "out/gone.webm"},
		{Name: "escape", Path: "../escape.webm"},
	}}}
	digestAttachments(root, executions)
	attachments := executions[0].Attachments
	if attachments[0].Digest != uiContentDigest([]byte("video")) || attachments[0].Bytes != 5 ||
		attachments[1].Digest != "" || attachments[2].Digest != "" {
		t.Fatalf("attachments = %#v", attachments)
	}
}

func TestArtifactPushEdgeCases(t *testing.T) {
	fake := newFakeS3(t)
	root, digests := pushArtifactsFixture(t)
	var evidence Evidence
	mustJSONUnmarshal(t, readTestFile(t, root, defaultEvidencePath), &evidence)
	// An attachment without a content type is stored as generic bytes.
	evidence.Executions[0].Attachments[1].ContentType = ""
	writeFixture(t, root, "test-results/checkout/folder/inner.txt", "x")
	evidence.Executions[0].Attachments = append(evidence.Executions[0].Attachments, TestAttachment{
		Name: "folder", Path: "test-results/checkout/folder", Digest: uiContentDigest([]byte("folder")),
	})
	if err := writeJSON(root+"/"+defaultEvidencePath, evidence); err != nil {
		t.Fatal(err)
	}
	results := readUIResultsFile(diskFiles{}, root, uiResultsPath)
	for id, capture := range results {
		capture.Actual.Digest = "md5:not-a-digest"
		if err := writeUIResultsFile(root, uiResultsPath, []UiStoredCapture{capture}); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	code, stdout, _ := runArtifacts(t, root, fake.config(), "push")
	trace := "ci/stele/sha256/" + strings.TrimPrefix(digests["test-results/checkout/trace.zip"], "sha256:")
	_, traceType := fake.object(trace)
	if code != 1 || traceType != "application/octet-stream" ||
		!strings.Contains(stdout, "✗ not-digested   md5:not-a-digest  artifacts/ui/captures/pay.actual.png") ||
		!strings.Contains(stdout, "✗ missing        "+uiContentDigest([]byte("folder"))+
			"  test-results/checkout/folder") {
		t.Fatalf("push = %d\n%s", code, stdout)
	}
	// A record file that cannot be written fails the command.
	fake.with(func() { fake.objects = map[string][]byte{} })
	if err := os.Chmod(root+"/artifacts", 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root+"/artifacts", 0o755) })
	moved := fake.config()
	moved.Prefix = "moved"
	if code, _, stderr := runArtifacts(t, root, moved, "push"); code != 2 || stderr == "" {
		t.Fatalf("unwritable records = %d %s", code, stderr)
	}
}

// fixtureDigests returns the fixture's digests in ascending order, with the
// key of each.
func fixtureDigests(digests map[string]string) ([]string, map[string]string) {
	ordered := make([]string, 0, len(digests))
	keys := map[string]string{}
	for _, digest := range digests {
		ordered = append(ordered, digest)
		keys[digest] = "ci/stele/sha256/" + strings.TrimPrefix(digest, "sha256:")
	}
	sort.Strings(ordered)
	return ordered, keys
}

// @verifies scn.artifactstorage.cb9ef6ff770d.unit
func TestArtifactPushFallsBackWhenConditionalHeadersAreRejected(t *testing.T) {
	fake := newFakeS3(t)
	fake.rejectConditional = true
	root, digests := pushArtifactsFixture(t)
	ordered, keys := fixtureDigests(digests)
	selected := ordered[:3]
	code, stdout, _ := runArtifacts(t, root, fake.config(), append([]string{"push", "--json"}, selected...)...)
	var result ArtifactPushResult
	mustJSONUnmarshal(t, stdout, &result)
	first, second, third := keys[selected[0]], keys[selected[1]], keys[selected[2]]
	want := []string{
		"HEAD " + first, "PUT " + first, "HEAD " + first, "PUT " + first,
		"HEAD " + second, "PUT " + second, "HEAD " + third, "PUT " + third,
	}
	if code != 0 || !reflect.DeepEqual(fake.requests(), want) || !result.FellBack ||
		result.Compatibility != "plain" || result.Totals[artifactUploaded] != 3 {
		t.Fatalf("fallback = %d %v\n%s", code, fake.requests(), stdout)
	}
	for _, key := range []string{first, second, third} {
		body, _ := fake.object(key)
		headers := fake.puts[key]
		if len(body) == 0 || headers.Get("If-None-Match") != "" || headers.Get("X-Amz-Checksum-Sha256") != "" ||
			headers.Get("X-Amz-Content-Sha256") != strings.TrimPrefix(key, "ci/stele/sha256/") {
			t.Fatalf("%s was stored with %v", key, headers)
		}
	}
	var evidence Evidence
	mustJSONUnmarshal(t, readTestFile(t, root, defaultEvidencePath), &evidence)
	for _, attachment := range evidence.Executions[0].Attachments {
		if contains(selected, attachment.Digest) && attachment.Remote == nil {
			t.Fatalf("no remote for %s", attachment.Path)
		}
	}
	// The human output says the run fell back.
	root, _ = pushArtifactsFixture(t)
	fake.with(func() { fake.objects, fake.log = map[string][]byte{}, nil })
	if _, stdout, _ := runArtifacts(t, root, fake.config(), "push"); !strings.Contains(stdout,
		"Storage rejected conditional uploads; the rest of the run used HEAD, then PUT without If-None-Match") {
		t.Fatalf("human fallback:\n%s", stdout)
	}
	// A concurrent job stores the first artifact between the rejected PUT
	// and the fallback HEAD, so it is present without a plain PUT.
	root, _ = pushArtifactsFixture(t)
	fake.with(func() {
		fake.objects, fake.log = map[string][]byte{}, nil
		fake.hook = func(method, key string) {
			if method == http.MethodPut && key == first && fake.objects[key] == nil {
				fake.objects[key] = []byte("stored by another job")
			}
		}
	})
	code, stdout, _ = runArtifacts(t, root, fake.config(), "push", "--json", selected[0])
	result = ArtifactPushResult{}
	mustJSONUnmarshal(t, stdout, &result)
	if code != 0 || result.Artifacts[0].Outcome != artifactPresent ||
		!reflect.DeepEqual(fake.requests(), []string{"HEAD " + first, "PUT " + first, "HEAD " + first}) {
		t.Fatalf("concurrent = %d %v\n%s", code, fake.requests(), stdout)
	}
	if body, _ := fake.object(first); string(body) != "stored by another job" {
		t.Fatal("the concurrently stored object was overwritten")
	}
	// Strict compatibility never falls back.
	root, _ = pushArtifactsFixture(t)
	fake.with(func() { fake.objects, fake.log, fake.hook = map[string][]byte{}, nil, nil })
	strict := fake.config()
	strict.Compatibility = artifactCompatibleStrict
	code, stdout, _ = runArtifacts(t, root, strict, "push", "--json", selected[0])
	result = ArtifactPushResult{}
	mustJSONUnmarshal(t, stdout, &result)
	failed := result.Artifacts[0]
	if code != 1 || failed.Outcome != artifactFailed || failed.Status != 501 || failed.Code != "NotImplemented" ||
		result.FellBack || !reflect.DeepEqual(fake.requests(), []string{"HEAD " + first, "PUT " + first}) {
		t.Fatalf("strict = %d %v\n%s", code, fake.requests(), stdout)
	}
	// A denial during the fallback stops the run like any other denial.
	root, _ = pushArtifactsFixture(t)
	fake.with(func() {
		fake.objects, fake.log = map[string][]byte{}, nil
		fake.failures["HEAD "+first] = []int{404, 403}
	})
	code, stdout, _ = runArtifacts(t, root, fake.config(), "push", "--json")
	result = ArtifactPushResult{}
	mustJSONUnmarshal(t, stdout, &result)
	if code != 1 || result.Artifacts[0].Status != 403 || result.Totals[artifactNotAttempted] != 3 {
		t.Fatalf("denied fallback = %d %v\n%s", code, fake.requests(), stdout)
	}
}

// @verifies scn.artifactstorage.4ab7cd6bcebf.unit
func TestArtifactPushInPlainModeNeverOverwrites(t *testing.T) {
	fake := newFakeS3(t)
	fake.ignoreIfNoneMatch = true
	root, digests := pushArtifactsFixture(t)
	ordered, keys := fixtureDigests(digests)
	fresh, existing := keys[ordered[0]], keys[ordered[1]]
	fake.with(func() { fake.objects[existing] = []byte("already stored") })
	plain := fake.config()
	plain.Compatibility = artifactCompatiblePlain
	code, stdout, _ := runArtifacts(t, root, plain, "push", "--json", ordered[0], ordered[1])
	var result ArtifactPushResult
	mustJSONUnmarshal(t, stdout, &result)
	if code != 0 || result.Compatibility != "plain" || result.FellBack ||
		result.Artifacts[0].Outcome != artifactUploaded || result.Artifacts[1].Outcome != artifactPresent ||
		!reflect.DeepEqual(fake.requests(), []string{"HEAD " + fresh, "PUT " + fresh, "HEAD " + existing}) {
		t.Fatalf("plain = %d %v\n%s", code, fake.requests(), stdout)
	}
	headers := fake.puts[fresh]
	if headers.Get("If-None-Match") != "" || headers.Get("X-Amz-Checksum-Sha256") != "" ||
		headers.Get("X-Amz-Content-Sha256") != strings.TrimPrefix(fresh, "ci/stele/sha256/") {
		t.Fatalf("plain PUT headers = %v", headers)
	}
	if body, _ := fake.object(existing); string(body) != "already stored" {
		t.Fatal("an existing object was overwritten")
	}
}

// @verifies scn.artifactstorage.2b7515b374bd.unit
func TestArtifactPushStoresThumbnailsBaselinesAndDesignImages(t *testing.T) {
	fake := newFakeS3(t)
	root := storedUIFixture(t, fake, artifactUploadManual, true)
	code, stdout, stderr := runUI(t, root, "capture", "--change", "checkout")
	if code != 1 || len(fake.requests()) != 0 {
		t.Fatalf("capture = %d %v\n%s%s", code, fake.requests(), stdout, stderr)
	}
	plan := readTestFile(t, root, uiPlanPath)
	design := readTestFile(t, root, uiDesignPath)
	thumbnail := string(pngBytes(390, 844, 7))
	baseline := string(pngBytes(390, 844, 1))
	code, stdout, stderr = runArtifacts(t, root, fake.config(), "push")
	if code != 0 {
		t.Fatalf("push = %d\n%s%s", code, stdout, stderr)
	}
	for name, content := range map[string]string{"thumbnail": thumbnail, "baseline": baseline, "design": design} {
		body, contentType := fake.object(autoKey(content))
		if string(body) != content || contentType != "image/png" {
			t.Fatalf("%s stored as %q with %d bytes", name, contentType, len(body))
		}
	}
	if strings.Count(strings.Join(fake.requests(), "\n"), "PUT "+autoKey(baseline)) != 1 {
		t.Fatalf("the shared baseline was uploaded more than once: %v", fake.requests())
	}
	var inventory UiAdapterInventoryV1
	mustJSONUnmarshal(t, readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json"), &inventory)
	if remote := inventory.Members[0].Designs["light-wide"].Thumbnail.Remote; remote == nil ||
		remote.Key != autoKey(thumbnail) {
		t.Fatalf("inventory thumbnail = %#v", inventory.Members[0].Designs["light-wide"].Thumbnail)
	}
	for _, capture := range readUIResultsFile(diskFiles{}, root, uiResultsPath) {
		if capture.Expected != nil && (capture.Expected.Remote == nil ||
			!strings.HasPrefix(capture.Expected.Ref, "design/baselines/")) {
			t.Fatalf("expected = %#v", capture.Expected)
		}
	}
	if readTestFile(t, root, uiPlanPath) != plan || readTestFile(t, root, uiDesignPath) != design ||
		strings.Contains(plan, "remote") {
		t.Fatal("a committed file changed")
	}
	// The stored inventory with its remote references still loads, and a
	// design file that is not an image is stored as binary.
	if _, model := uiContext(t, root); model.scopes[uiFlowScope].current == nil {
		t.Fatal("the stored inventory with remote references no longer loads")
	}
	writeFixture(t, root, "design/notes.txt", "not an image")
	if fileImageType(root, "design/notes.txt") != "application/octet-stream" ||
		fileImageType(root, "../outside") != "application/octet-stream" ||
		designImageType([]byte("RIFF0000WEBPVP8 ")) != "image/webp" || designImageType([]byte("XXXX0000WEBP")) != "" ||
		designImageType([]byte{0xff, 0xd8, 0xff, 0xe0}) != "image/jpeg" {
		t.Fatal("design image types")
	}
}
