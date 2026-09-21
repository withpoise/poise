package stele

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// isolateGit unsets the GIT_ variables a Git hook exports, so Git in a
// fixture repository never reaches the repository that runs the tests.
func isolateGit(t *testing.T) {
	t.Helper()
	for _, variable := range os.Environ() {
		name, value, _ := strings.Cut(variable, "=")
		if !strings.HasPrefix(name, "GIT_") {
			continue
		}
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Setenv(name, value) })
	}
}

// runGit runs git in a fixture repository with a fixed identity.
func runGit(t *testing.T, root string, arguments ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{
		"-c", "user.name=Fixture", "-c", "user.email=fixture@example.com",
		"-c", "commit.gpgsign=false",
	}, arguments...)...)
	command.Dir = root
	command.Env = make([]string, 0)
	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "GIT_") {
			command.Env = append(command.Env, variable)
		}
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", arguments, err, output)
	}
}

// @verifies scn.uiverification.1519021fc54d.integration
func TestUIWarnsAboutCommittedGeneratedMedia(t *testing.T) {
	isolateGit(t)
	root := discoveredFixture(t)
	storeMatchedResults(t, root, nil)
	before := verifyUI(t, root, "implementation", passingEvidence(t, root))
	if found := diagnosticsWithCode(before.Diagnostics, "UI_GENERATED_MEDIA_TRACKED"); len(found) != 0 {
		t.Fatalf("outside a repository = %#v", found)
	}
	runGit(t, root, "init", "--quiet")
	tracked := "artifacts/ui/captures/" + cartRender + ".actual.png"
	runGit(t, root, "add", "--force", tracked)
	runGit(t, root, "commit", "--quiet", "--message", "track a render")
	report := verifyUI(t, root, "implementation", passingEvidence(t, root))
	warnings := diagnosticsWithCode(report.Diagnostics, "UI_GENERATED_MEDIA_TRACKED")
	if len(warnings) != 1 || warnings[0].Severity != "warning" || warnings[0].Source.Path != tracked ||
		!strings.Contains(warnings[0].Message, tracked) || identityOf(warnings[0]) != uiFlowScope {
		t.Fatalf("UI_GENERATED_MEDIA_TRACKED = %#v", warnings)
	}
	if report.Verdicts.UI != before.Verdicts.UI || report.Verdicts.Linkage != "pass" {
		t.Fatalf("the warning changed a verdict: %#v", report.Verdicts)
	}
	if proposal := verifyUI(t, root, "proposal", nil); len(diagnosticsWithCode(proposal.Diagnostics,
		"UI_GENERATED_MEDIA_TRACKED")) != 0 {
		t.Fatal("the proposal stage reports tracked media")
	}
}
