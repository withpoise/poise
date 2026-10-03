package stele

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// autoAttachments are the files the stubbed test run records, by name.
var autoAttachments = []struct{ name, contentType, path, content string }{
	{"video", "video/webm", "test-results/pays/video.webm", "webm video of pays"},
	{"screenshot", "image/png", "test-results/pays/screenshot.png", "png screenshot of pays"},
	{"trace", "application/zip", "test-results/pays/trace.zip", "zip trace of pays"},
}

// storageSection is the artifactStorage section for a configuration with
// the given upload mode.
func storageSection(t *testing.T, config *ArtifactStorageConfig, upload string) string {
	t.Helper()
	section := *config
	section.Upload = upload
	content, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// autoUploadProject is a change with one Go test whose stubbed run passes
// and records the given attachments, with artifact storage at the fake.
func autoUploadProject(t *testing.T, fake *fakeS3, upload string, attachments int) string {
	t.Helper()
	root := fixtureRoot(t)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", crashSpec(scenarioIdentity(1)))
	writeFixture(t, root, "go.mod", "module example.com/pay\n\ngo 1.22\n")
	writeFixture(t, root, "internal/pay/pay_test.go", "package pay\n\nimport \"testing\"\n\n"+
		"// @verifies "+scenarioIdentity(1)+"\nfunc TestPays(t *testing.T) {}\n")
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","change":"example",`+
		`"artifactStorage":`+storageSection(t, fake.config(), upload)+`}`)
	original := runTestGroups
	t.Cleanup(func() { runTestGroups = original })
	runTestGroups = func(root string, groups []testGroup, reporter groupReporter) (map[testGroupKey]TestExecution,
		[]batchEvent,
	) {
		executions := make(map[testGroupKey]TestExecution, len(groups))
		for _, group := range groups {
			execution := groupExecution(group, exactResult{passed: true, executed: true})
			for _, attachment := range autoAttachments[:attachments] {
				writeFixture(t, root, attachment.path, attachment.content)
				execution.Attachments = append(execution.Attachments, TestAttachment{
					Name: attachment.name, ContentType: attachment.contentType, Path: attachment.path,
				})
			}
			executions[group.Key] = execution
		}
		return executions, nil
	}
	return root
}

// autoKey is the object key of an attachment's content.
func autoKey(content string) string {
	return "ci/stele/sha256/" + strings.TrimPrefix(uiContentDigest([]byte(content)), "sha256:")
}

// storedAttachments returns the attachments of the stored evidence.
func storedAttachments(t *testing.T, root string) []TestAttachment {
	t.Helper()
	var evidence Evidence
	mustJSONUnmarshal(t, readTestFile(t, root, defaultEvidencePath), &evidence)
	if len(evidence.Executions) != 1 || evidence.Executions[0].Outcome != "passed" {
		t.Fatalf("evidence = %#v", evidence.Executions)
	}
	return evidence.Executions[0].Attachments
}

// @verifies scn.artifactstorage.9c9bd279f8c6.unit
func TestAutomaticUploadStoresWhatATestRunRecords(t *testing.T) {
	fake := newFakeS3(t)
	root := autoUploadProject(t, fake, "", 3)
	code, stdout, stderr := runCommand(t, "test", "--root", root, "--color", "never", "--force")
	if code != 0 || strings.Contains(stderr, "warning") {
		t.Fatalf("first run = %d\n%s%s", code, stdout, stderr)
	}
	requests := fake.requests()
	if len(requests) != 6 {
		t.Fatalf("first run requests = %v", requests)
	}
	for _, attachment := range storedAttachments(t, root) {
		key := autoKey(contentOf(attachment.Name))
		body, contentType := fake.object(key)
		if !contains(requests, "HEAD "+key) || !contains(requests, "PUT "+key) ||
			string(body) != contentOf(attachment.Name) || contentType != attachment.ContentType ||
			attachment.Remote == nil || attachment.Remote.Key != key || attachment.Remote.Bucket != fakeBucket {
			t.Fatalf("attachment %s was not stored: %#v %v", attachment.Name, attachment, requests)
		}
	}
	fake.with(func() { fake.log = nil })
	code, stdout, stderr = runCommand(t, "test", "--root", root, "--color", "never", "--force")
	requests = fake.requests()
	if code != 0 || len(requests) != 3 || strings.Contains(strings.Join(requests, " "), "PUT") {
		t.Fatalf("second run = %d %v\n%s%s", code, requests, stdout, stderr)
	}
	for _, attachment := range storedAttachments(t, root) {
		if attachment.Remote == nil {
			t.Fatalf("second run lost the remote reference of %s", attachment.Name)
		}
	}
}

// contentOf is the content of a stubbed attachment by name.
func contentOf(name string) string {
	for _, attachment := range autoAttachments {
		if attachment.name == name {
			return attachment.content
		}
	}
	return ""
}

// @verifies scn.artifactstorage.7083bbca8261.unit
func TestAutomaticUploadWarnsAndKeepsTheOutcome(t *testing.T) {
	fake := newFakeS3(t)
	root := autoUploadProject(t, fake, "", 1)
	video := autoKey(autoAttachments[0].content)
	fake.with(func() { fake.failures["HEAD "+video] = []int{503, 503, 503} })
	artifactLookup = fakeEnvironment(map[string]string{
		"AWS_ACCESS_KEY_ID": fakeAccessKey, "AWS_SECRET_ACCESS_KEY": fakeSecretKey, "GITHUB_ACTIONS": "true",
		"AWS_SESSION_TOKEN": fakeSessionToken,
	})
	code, _, stderr := runCommand(t, "test", "--root", root, "--color", "never", "--force")
	digest := uiContentDigest([]byte(autoAttachments[0].content))
	if code != 0 || !strings.Contains(stderr, "stele: warning: artifact not stored: failed "+digest+
		" test-results/pays/video.webm — HTTP 503") ||
		!strings.Contains(stderr, "stele: warning: 1 artifact not stored in artifact storage; "+
			"run `stele artifacts push` to retry\n") ||
		!strings.Contains(stderr, "::warning title=Stele artifact storage::1 artifact not stored") ||
		storedAttachments(t, root)[0].Remote != nil {
		t.Fatalf("failing storage = %d\n%s", code, stderr)
	}
	fake.with(func() { fake.log = nil })
	artifactLookup = fakeEnvironment(map[string]string{"AWS_ACCESS_KEY_ID": fakeAccessKey})
	code, _, stderr = runCommand(t, "test", "--root", root, "--color", "never", "--force")
	if code != 0 || len(fake.requests()) != 0 || !strings.Contains(stderr, "AWS_SECRET_ACCESS_KEY is not set") ||
		!strings.Contains(stderr, "1 artifact not stored") || strings.Contains(stderr, "::warning") {
		t.Fatalf("missing secret = %d %v\n%s", code, fake.requests(), stderr)
	}
	artifactLookup = fakeEnvironment(map[string]string{
		"AWS_ACCESS_KEY_ID": fakeAccessKey, "AWS_SECRET_ACCESS_KEY": fakeSecretKey,
		"AWS_SESSION_TOKEN": fakeSessionToken,
	})
	if code, stdout, _ := runArtifacts(t, root, fake.config(), "push"); code != 0 ||
		!strings.Contains(stdout, "✓ uploaded") {
		t.Fatalf("later push = %d\n%s", code, stdout)
	}
	if body, _ := fake.object(video); string(body) != autoAttachments[0].content {
		t.Fatal("the later push did not store the video")
	}
	for _, secret := range []string{fakeSecretKey, "X-Amz-Signature", "X-Amz-Credential"} {
		if strings.Contains(stderr, secret) {
			t.Fatalf("warnings contain %s", secret)
		}
	}
	// A caller without its own writer, such as the review host's run
	// action, warns on the default writer.
	var warnings strings.Builder
	original := artifactWarnings
	t.Cleanup(func() { artifactWarnings = original })
	artifactWarnings = &warnings
	artifactLookup = fakeEnvironment(map[string]string{})
	if upload := uploadRecorded(root, "", fake.config(), []string{digest}, nil); upload == nil ||
		upload.notStored != 1 || !strings.Contains(warnings.String(), "AWS_ACCESS_KEY_ID") {
		t.Fatalf("default writer = %#v %q", upload, warnings.String())
	}
}

// @verifies scn.artifactstorage.0485b26effd9.unit
func TestAutomaticUploadCanBeRequiredOrManual(t *testing.T) {
	fake := newFakeS3(t)
	root := autoUploadProject(t, fake, artifactUploadRequired, 2)
	artifactLookup = fakeEnvironment(map[string]string{})
	code, _, stderr := runCommand(t, "test", "--root", root, "--color", "never", "--force")
	if code != 1 || len(fake.requests()) != 0 || !strings.Contains(stderr, "2 artifacts not stored") {
		t.Fatalf("required without credentials = %d\n%s", code, stderr)
	}
	for _, attachment := range storedAttachments(t, root) {
		if attachment.Digest == "" || attachment.Remote != nil {
			t.Fatalf("attachment = %#v", attachment)
		}
	}
	manual := autoUploadProject(t, fake, artifactUploadManual, 2)
	artifactLookup = fakeEnvironment(map[string]string{
		"AWS_ACCESS_KEY_ID": fakeAccessKey, "AWS_SECRET_ACCESS_KEY": fakeSecretKey,
		"AWS_SESSION_TOKEN": fakeSessionToken,
	})
	code, _, stderr = runCommand(t, "test", "--root", manual, "--color", "never")
	if code != 0 || len(fake.requests()) != 0 || strings.Contains(stderr, "warning") {
		t.Fatalf("manual = %d %v\n%s", code, fake.requests(), stderr)
	}
	// Required storage that stores everything keeps the command's exit code.
	required := autoUploadProject(t, fake, artifactUploadRequired, 1)
	if code, _, stderr := runCommand(t, "test", "--root", required, "--color", "never"); code != 0 ||
		strings.Contains(stderr, "warning") {
		t.Fatalf("required with storage = %d\n%s", code, stderr)
	}
	// A run that records no attachment sends nothing.
	fake.with(func() { fake.log = nil })
	bare := autoUploadProject(t, fake, artifactUploadRequired, 0)
	if code, _, stderr := runCommand(t, "test", "--root", bare, "--color", "never"); code != 0 ||
		len(fake.requests()) != 0 || strings.Contains(stderr, "warning") {
		t.Fatalf("no attachments = %d %v\n%s", code, fake.requests(), stderr)
	}
	if (&artifactAutoUpload{required: true, notStored: 1}).exitCode(2) != 2 ||
		(*artifactAutoUpload)(nil).exitCode(0) != 0 {
		t.Fatal("exit codes other than a success must stay")
	}
}

// storedUIAdapter stubs the UI adapter in process: discovery reports the
// flow members with a thumbnail and a file design for the cart, and capture
// writes a mismatched render against a committed baseline, a recording,
// and accessibility and interaction outputs.
func storedUIAdapter(t *testing.T, root string) {
	t.Helper()
	original := startUIAdapter
	t.Cleanup(func() { startUIAdapter = original })
	startUIAdapter = func(process uiProcess) (int, error) {
		var request UiAdapterRequestV1
		mustJSONUnmarshal(t, readTestFile(t, root, process.request), &request)
		if request.Operation == "discover" {
			for _, scope := range request.Scopes {
				members := flowMembers()
				members[0].Variants["light-wide"] = []string{"render"}
				members[0].Designs = map[string]UiDesignCell{"light-wide": {
					Locator: uiDesignPath, Digest: scope.Design.Digest,
					Thumbnail: writeMedia(t, root, "artifacts/ui/thumbnails/cart.png", "image/png",
						pngBytes(390, 844, 7)),
				}}
				members[3].Variants["light-wide"] = []string{"accessibility", "interaction", "render"}
				content, _ := json.Marshal(inventoryOf(scope.ID, "file", members))
				writeFixture(t, root, scope.Inventory, string(content))
			}
			return 0, nil
		}
		result := UiAdapterResultV1{SchemaVersion: 1, Provider: "synthetic", ProviderVersion: "1.0.0"}
		for _, capture := range request.Captures {
			entry := UiResultEntry{
				Capture: capture.ID, Scope: capture.Scope, Member: capture.Member, Status: uiStatusMatched,
				InventoryDigest: capture.InventoryDigest, DesignDigest: capture.DesignDigest,
				InputDigest: capture.InputDigest, Revision: request.Revision, Environment: capture.Environment,
			}
			entry.Environment.Platform = "synthetic"
			base := request.OutputDir + "/" + capture.ID
			switch capture.Kind {
			case "render":
				entry.Status = uiStatusMismatch
				entry.Expected = writeMedia(t, root, "design/baselines/"+capture.ID+".png", "image/png",
					pngBytes(390, 844, 1))
				entry.Actual = writeMedia(t, root, base+".actual.png", "image/png", pngBytes(390, 844, 2))
				entry.Diff = writeMedia(t, root, base+".diff.png", "image/png", pngBytes(390, 844, 3))
				entry.Diff.Metric, entry.Diff.Value = "pixel-ratio", "0.0100"
			case "recording":
				entry.Recording = writeMedia(t, root, base+".mp4", "video/mp4", mp4Bytes)
				entry.Recording.DurationMs = 4200
			case "accessibility":
				entry.Accessibility = writeMedia(t, root, base+".a11y.json", "application/json", []byte(`{"a":1}`))
			default:
				entry.Interaction = writeMedia(t, root, base+".interaction.json", "application/json",
					[]byte(`{"i":1}`))
			}
			result.Captures = append(result.Captures, entry)
		}
		content, _ := json.Marshal(result)
		writeFixture(t, root, request.Result, string(content))
		return 0, nil
	}
}

// storedUIFixture is the UI fixture with a PNG file design, committed
// baselines, the stubbed adapter, and artifact storage at the fake.
func storedUIFixture(t *testing.T, fake *fakeS3, upload string, discover bool) string {
	t.Helper()
	root := uiFixture(t)
	writeFixture(t, root, uiDesignPath, string(pngBytes(1440, 900, 5)))
	writeUIPlan(t, root, UiPlan{
		SchemaVersion: 1, ChangeID: "checkout", Baselines: "committed", BaselineDir: "design/baselines",
		Scopes: []UiScope{flowScope(root)},
	})
	writeFixture(t, root, "stele.config.json", `{"schemaVersion": 1, "adapter": "openspec", "change": "checkout", `+
		`"ui": {"adapter": {"command": ["stub"]}}, "artifactStorage": `+storageSection(t, fake.config(), upload)+`}`)
	storedUIAdapter(t, root)
	if discover {
		if code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout"); code != 0 {
			t.Fatalf("discover = %d\n%s%s", code, stdout, stderr)
		}
		approveUIFixture(t, root)
	}
	return root
}

// @verifies scn.artifactstorage.0f9bb0886221.unit
func TestAutomaticUploadStoresWhatUIDiscoveryAndCaptureRecord(t *testing.T) {
	fake := newFakeS3(t)
	root := storedUIFixture(t, fake, "", false)
	design := readTestFile(t, root, uiDesignPath)
	code, stdout, stderr := runUI(t, root, "discover", "--change", "checkout")
	if code != 0 || strings.Contains(stderr, "warning") {
		t.Fatalf("discover = %d\n%s%s", code, stdout, stderr)
	}
	thumbnail := pngBytes(390, 844, 7)
	for _, content := range []string{string(thumbnail), design} {
		if body, _ := fake.object(autoKey(content)); string(body) != content {
			t.Fatalf("discovery did not store %d bytes: %v", len(content), fake.requests())
		}
	}
	_, pngType := fake.object(autoKey(design))
	var inventory UiAdapterInventoryV1
	mustJSONUnmarshal(t, readTestFile(t, root, uiInventoryArtifacts+"/"+uiFlowScope+".json"), &inventory)
	if remote := inventory.Members[0].Designs["light-wide"].Thumbnail.Remote; remote == nil ||
		remote.Key != autoKey(string(thumbnail)) || pngType != "image/png" {
		t.Fatalf("stored inventory thumbnail = %#v, design type %s", inventory.Members[0].Designs, pngType)
	}
	approveUIFixture(t, root)
	plan := readTestFile(t, root, uiPlanPath)
	fake.with(func() { fake.log = nil })
	code, stdout, stderr = runUI(t, root, "capture", "--change", "checkout")
	if code != 1 || strings.Contains(stderr, "warning") {
		t.Fatalf("capture = %d\n%s%s", code, stdout, stderr)
	}
	stored := map[string]bool{}
	for _, capture := range readUIResultsFile(diskFiles{}, root, uiResultsPath) {
		for _, reference := range capture.mediaRoles() {
			if reference.media == nil {
				continue
			}
			if reference.media.Remote == nil {
				t.Fatalf("%s %s has no remote reference", capture.Capture, reference.role)
			}
			if body, _ := fake.object(reference.media.Remote.Key); uiContentDigest(body) != reference.media.Digest {
				t.Fatalf("%s %s was not stored", capture.Capture, reference.role)
			}
			stored[reference.role] = true
		}
	}
	for _, role := range []string{"expected", "actual", "diff", "recording", "accessibility", "interaction"} {
		if !stored[role] {
			t.Fatalf("no %s was stored: %v", role, stored)
		}
	}
	if readTestFile(t, root, uiPlanPath) != plan || readTestFile(t, root, uiDesignPath) != design {
		t.Fatal("a committed file changed")
	}
	entries, err := os.ReadDir(filepath.Join(root, "design/baselines"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("committed baselines = %v %v", entries, err)
	}
	for _, entry := range entries {
		content := readTestFile(t, root, "design/baselines/"+entry.Name())
		if body, _ := fake.object(autoKey(content)); string(body) != content {
			t.Fatalf("baseline %s was not stored", entry.Name())
		}
	}
}
