package stele

import (
	"strings"
	"testing"
)

// @verifies scn.uiverification.1519021fc54d.integration
func TestUIWarnsAboutCommittedGeneratedMedia(t *testing.T) {
	root := discoveredFixture(t)
	storeMatchedResults(t, root, nil)
	before := verifyUI(t, root, "implementation", passingEvidence(t, root))
	if found := diagnosticsWithCode(before.Diagnostics, "UI_GENERATED_MEDIA_TRACKED"); len(found) != 0 {
		t.Fatalf("outside a repository = %#v", found)
	}
	fixtureGit(t, root, "init", "--quiet")
	tracked := "artifacts/ui/captures/" + cartRender + ".actual.png"
	fixtureGit(t, root, "add", "--force", tracked)
	fixtureGit(t, root, "commit", "--quiet", "--message", "track a render")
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
