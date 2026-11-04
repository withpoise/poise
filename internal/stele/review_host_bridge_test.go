package stele

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// runReviewHostBridge executes the actual served module with a renderer stub.
// Node supplies the JavaScript runtime; only fetch and the DOM are controlled.
func runReviewHostBridge(t *testing.T, scenario string) {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "bridge.mjs", localReviewJS)
	writeFixture(t, root, "full/index.js", `export function mount(root, bridge) {
 globalThis.bridge = bridge;
 return { update(next) { globalThis.bridge = next; } };
 }`)
	harness, err := filepath.Abs("testdata/review-host-bridge.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("node", harness, filepath.Join(root, "bridge.mjs"), scenario)
	command.Env = os.Environ()
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("bridge %s: %v\n%s", scenario, err, output)
	}
}

// @verifies scn.reviewhost.5118a9c3c1fb.integration
func TestReviewHostBridgeReportsHTTPFailures(t *testing.T) {
	runReviewHostBridge(t, "errors")
}

// @verifies scn.reviewhost.aca32ff47970.integration
func TestReviewHostBridgeExplainsStaleActionsAndRefreshFailures(t *testing.T) {
	runReviewHostBridge(t, "stale")
}
