package stele

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// swiftAdapterVariable names a built Swift language adapter that the Swift
// integration tests use instead of the stub adapter, so anchors resolve end
// to end through the real adapter.
const swiftAdapterVariable = "STELE_SWIFT_ADAPTER"

// requireTool skips a test where a program is not on the path.
func requireTool(t *testing.T, program string) {
	t.Helper()
	if _, err := exec.LookPath(program); err != nil {
		t.Skipf("%s is not on the path: %v", program, err)
	}
}

// swiftFixtureProject copies an invented Swift fixture into a temporary
// project with a change whose scenarios its tests verify, and the given
// runners.
func swiftFixtureProject(t *testing.T, fixture, prefix, runners string, scenarios []string) string {
	t.Helper()
	root := fixtureRoot(t)
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "swift", fixture))); err != nil {
		t.Fatal(err)
	}
	command, _ := configureLanguageStub(t, "generic", "stele-swift", "swift")
	if adapter := os.Getenv(swiftAdapterVariable); adapter != "" {
		command = []string{adapter}
	}
	encoded, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","change":"example",`+
		`"languages":{"stele-swift":{"command":`+string(encoded)+`}},"runners":`+runners+`}`)
	var spec strings.Builder
	spec.WriteString("<!-- stele: spec v1 -->\n## ADDED Requirements\n\n### Requirement: Keep count\n" +
		"Verification-ID: req." + prefix + ".111111111111\n\nThe system SHALL keep count.\n")
	for index, scenario := range scenarios {
		spec.WriteString("\n#### Scenario: Case " + string(rune('A'+index)) + "\nVerification-ID: scn." + prefix + "." +
			scenario + "\n\n- **WHEN** it runs\n- **THEN** it reports\n")
	}
	writeFixture(t, root, "openspec/changes/example/specs/"+prefix+"/spec.md", spec.String())
	return root
}

// withoutTimes keeps what an evidence file decides: each execution's
// selector, outcome, and reason.
func withoutTimes(evidence Evidence) []string {
	decided := make([]string, 0, len(evidence.Executions))
	for _, execution := range evidence.Executions {
		decided = append(decided, pointerValue(execution.Selector)+" "+execution.Outcome+" "+
			pointerValue(execution.Reason))
	}
	return decided
}

// @verifies scn.testrunners.d921fd51f4e7.integration
func TestARealSwiftPackageRuns(t *testing.T) {
	requireTool(t, "swift")
	root := swiftFixtureProject(t, "package", "shelf", `[{"runner":"swift","match":["Tests/**/*.swift"]}]`,
		[]string{"222222222222", "333333333333", "444444444444", "555555555555", "666666666666"})
	outcomes, first, output := runnerOutcomes(t, root, 1)
	wantOutcomes(t, outcomes, map[string]string{
		"ShelfTests/ShelfTests/testPlacesABook":  "passed:",
		"ShelfTests/ShelfTests/testStartsEmpty":  "failed:test-skipped",
		"ShelfTests/CountTests/countsBooks()":    "passed:",
		"ShelfTests/CountTests/failsOnPurpose()": "failed:test-process-failed",
		"ShelfTests/startsAtZero()":              "passed:",
	})
	if len(outcomes) != 5 {
		t.Fatalf("outcomes = %v\n%s", outcomes, output)
	}
	_, second, _ := runnerOutcomes(t, root, 1)
	if strings.Join(withoutTimes(first), "\n") != strings.Join(withoutTimes(second), "\n") {
		t.Fatalf("runs differ:\n%v\n%v", withoutTimes(first), withoutTimes(second))
	}
}

// @verifies scn.testrunners.2a47d574834c.integration
func TestARealXcodeProjectRuns(t *testing.T) {
	requireTool(t, "xcodebuild")
	root := swiftFixtureProject(t, "app", "ledger", `[{"runner":"xcodebuild","match":["LedgerTests/**/*.swift"],`+
		`"scheme":"Ledger","project":"Ledger.xcodeproj"}]`, []string{"222222222222", "333333333333", "444444444444"})
	outcomes, _, output := runnerOutcomes(t, root, 1)
	wantOutcomes(t, outcomes, map[string]string{
		"LedgerTests/LedgerTests/testBooksAnAmount":  "passed:",
		"LedgerTests/LedgerTests/testFailsOnPurpose": "failed:test-process-failed",
		"LedgerTests/BalanceTests/sumsBookings()":    "passed:",
	})
	if len(outcomes) != 3 {
		t.Fatalf("outcomes = %v\n%s", outcomes, output)
	}
	bundles, _ := filepath.Glob(filepath.Join(root, "*.xcresult"))
	if len(bundles) != 0 || fileExists(filepath.Join(root, "build")) {
		t.Fatalf("the run left results in the repository: %v", bundles)
	}
}
