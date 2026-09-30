package stele

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// @verifies scn.artifactstorage.ff29621e9801.unit
func TestArtifactStoreRetriesTransientFailures(t *testing.T) {
	fake := newFakeS3(t)
	root, digests := pushArtifactsFixture(t)
	slept := make([]time.Duration, 0)
	artifactSleep = func(delay time.Duration) { slept = append(slept, delay) }
	key := func(path string) string {
		return "ci/stele/sha256/" + strings.TrimPrefix(digests[path], "sha256:")
	}
	recovering, dropping := key("test-results/checkout/video.webm"), key("artifacts/ui/captures/pay.diff.png")
	fake.with(func() { fake.failures["PUT "+recovering] = []int{503, 503} })
	fake.with(func() { fake.failures["HEAD "+dropping] = []int{0, 0, 0} })
	code, stdout, _ := runArtifacts(t, root, fake.config(), "push", "--json")
	var result ArtifactPushResult
	mustJSONUnmarshal(t, stdout, &result)
	byPath := map[string]ArtifactOutcome{}
	for _, artifact := range result.Artifacts {
		byPath[artifact.Path] = artifact
	}
	uploaded, failed := byPath["test-results/checkout/video.webm"], byPath["artifacts/ui/captures/pay.diff.png"]
	if code != 1 || uploaded.Outcome != artifactUploaded || uploaded.Attempts != 3 ||
		failed.Outcome != artifactFailed || failed.Attempts != 3 ||
		!strings.HasPrefix(failed.Reason, "network error") ||
		byPath["test-results/checkout/trace.zip"].Outcome != artifactUploaded ||
		byPath["artifacts/ui/captures/pay.actual.png"].Outcome != artifactUploaded {
		t.Fatalf("push = %d %s", code, stdout)
	}
	var total time.Duration
	for _, delay := range slept {
		total += delay
	}
	if len(slept) != 4 || total > 5*time.Second*2 {
		t.Fatalf("delays = %v", slept)
	}
	for _, capture := range readUIResultsFile(diskFiles{}, root, uiResultsPath) {
		if capture.Diff.Remote != nil {
			t.Fatal("a failed upload gained a remote")
		}
	}
	// A client error other than a denial is final.
	fake.with(func() { fake.failures["HEAD "+dropping] = []int{404} })
	fake.with(func() { fake.failures["PUT "+dropping] = []int{400} })
	fake.with(func() { fake.codes[400] = "InvalidArgument" })
	_, stdout, _ = runArtifacts(t, root, fake.config(), "push")
	if !strings.Contains(stdout, "✗ failed") ||
		!strings.Contains(stdout, "HTTP 400 InvalidArgument after 1 attempt\n") {
		t.Fatalf("client error push:\n%s", stdout)
	}
}

// @verifies scn.artifactstorage.14fd811c0122.unit
func TestArtifactStoreStopsOnAccessDeniedWithoutLeakingCredentials(t *testing.T) {
	fake := newFakeS3(t)
	root, digests := pushArtifactsFixture(t)
	first := ""
	for _, digest := range digests {
		if first == "" || digest < first {
			first = digest
		}
	}
	fake.with(func() { fake.failures["HEAD ci/stele/sha256/"+strings.TrimPrefix(first, "sha256:")] = []int{403} })
	fake.with(func() { fake.codes[403] = "AccessDenied" })
	for _, arguments := range [][]string{{"push"}, {"push", "--json"}} {
		fake.with(func() { fake.log = nil })
		fake.with(func() { fake.failures["HEAD ci/stele/sha256/"+strings.TrimPrefix(first, "sha256:")] = []int{403} })
		code, stdout, stderr := runArtifacts(t, root, fake.config(), arguments...)
		if code != 1 || len(fake.requests()) != 1 {
			t.Fatalf("%v = %d %v\n%s", arguments, code, fake.requests(), stdout)
		}
		if arguments[len(arguments)-1] == "--json" {
			var result ArtifactPushResult
			if err := json.Unmarshal([]byte(stdout), &result); err != nil || result.Artifacts[0].Status != 403 ||
				result.Artifacts[0].Code != "AccessDenied" || result.Totals[artifactNotAttempted] != 3 {
				t.Fatalf("json = %s", stdout)
			}
		} else if !strings.Contains(stdout, "✗ failed         "+first) ||
			!strings.Contains(stdout, "HTTP 403 AccessDenied") ||
			strings.Count(stdout, "✗ not-attempted") != 3 {
			t.Fatalf("human = %s", stdout)
		}
		for _, secret := range []string{fakeAccessKey, fakeSecretKey, fakeSessionToken, "Signature=", "X-Amz-"} {
			if strings.Contains(stdout+stderr, secret) {
				t.Fatalf("output contains %s:\n%s%s", secret, stdout, stderr)
			}
		}
	}
}
