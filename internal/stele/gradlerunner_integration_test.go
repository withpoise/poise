package stele

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// kotlinAdapterVariable names a built Kotlin language adapter that the
// Gradle integration test uses instead of the stub adapter, so anchors
// resolve end to end through the real adapter.
const kotlinAdapterVariable = "STELE_KOTLIN_ADAPTER"

// requireJava skips a test where no Java runtime runs: macOS puts a java
// stub on every path that only says it cannot locate one.
func requireJava(t *testing.T) {
	t.Helper()
	requireTool(t, "java")
	if output, err := exec.Command("java", "-version").CombinedOutput(); err != nil {
		t.Skipf("java does not run: %v\n%s", err, output)
	}
}

// @verifies scn.testrunners.8cdf09b2c446.integration
func TestARealGradleProjectRuns(t *testing.T) {
	requireJava(t)
	root := fixtureRoot(t)
	if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "gradle"))); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "project", "gradlew"), 0o755); err != nil {
		t.Fatal(err)
	}
	command, _ := configureLanguageStub(t, "generic", "stele-kotlin", "kotlin")
	if adapter := os.Getenv(kotlinAdapterVariable); adapter != "" {
		command = []string{adapter}
	}
	encoded, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","change":"example",`+
		`"languages":{"stele-kotlin":{"command":`+string(encoded)+`}},`+
		`"runners":[{"runner":"gradle","match":["project/**/src/test/**/*.kt"]}]}`)
	var spec strings.Builder
	spec.WriteString("<!-- stele: spec v1 -->\n## ADDED Requirements\n\n### Requirement: Price\n" +
		"Verification-ID: req.pricing.111111111111\n\nThe system SHALL price.\n")
	for index, scenario := range []string{"222222222222", "333333333333", "444444444444", "555555555555"} {
		spec.WriteString("\n#### Scenario: Case " + string(rune('A'+index)) + "\nVerification-ID: scn.pricing." +
			scenario + "\n\n- **WHEN** it runs\n- **THEN** it reports\n")
	}
	writeFixture(t, root, "openspec/changes/example/specs/pricing/spec.md", spec.String())
	outcomes, first, output := runnerOutcomes(t, root, 1)
	if outcomes[":core:pricing/com.example.pricing.PriceTest/roundsCents"] != "passed:" {
		t.Logf("stele test output:\n%s", output)
	}
	wantOutcomes(t, outcomes, map[string]string{
		":core:pricing/com.example.pricing.PriceTest/roundsCents":             "passed:",
		":core:pricing/com.example.pricing.PriceTest/failsOnPurpose":          "failed:test-process-failed",
		":core:pricing/com.example.pricing.PriceTest/skipsWithoutCurrency":    "failed:test-skipped",
		":feature:checkout/com.example.checkout.CheckoutTest/totals the cart": "passed:",
	})
	if len(outcomes) != 4 {
		t.Fatalf("outcomes = %v\n%s", outcomes, output)
	}
	// Without stored evidence, the second run keeps no result and runs every
	// test again.
	for _, stored := range []string{"out", "artifacts"} {
		if err := os.RemoveAll(filepath.Join(root, stored)); err != nil {
			t.Fatal(err)
		}
	}
	// The reports of the second run are fresh files in a new temporary folder,
	// which Gradle writes only when the test tasks run.
	_, second, _ := runnerOutcomes(t, root, 1)
	if strings.Join(withoutTimes(first), "\n") != strings.Join(withoutTimes(second), "\n") ||
		len(second.Executions) != 4 {
		t.Fatalf("runs differ:\n%v\n%v", withoutTimes(first), withoutTimes(second))
	}
	reports := make([]string, 0)
	_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, _ error) error {
		relative := repositoryPath(root, file)
		segments := strings.Split(relative, "/")
		if slices.Contains(segments, "build") || slices.Contains(segments, ".gradle") {
			return nil
		}
		if strings.HasSuffix(file, ".xml") || strings.HasSuffix(file, ".gradle") {
			reports = append(reports, relative)
		}
		return nil
	})
	if len(reports) != 0 {
		t.Fatalf("the run left reports outside Gradle's build folders: %v", reports)
	}
}

// @verifies scn.testrunners.177a00000002.integration
func TestGradleInstrumentationCollectsFreshReports(t *testing.T) {
	requireJava(t)
	for _, fail := range []bool{false, true} {
		t.Run(choose(fail, "failed-task", "successful-task"), func(t *testing.T) {
			root := gradleProjectFixture(t, nil, nil)
			wrapper := filepath.Join("testdata", "gradle", "project")
			wrapperFiles := os.DirFS(filepath.Join(wrapper, "gradle"))
			if err := os.CopyFS(filepath.Join(root, "app", "gradle"), wrapperFiles); err != nil {
				t.Fatal(err)
			}
			writeFixture(t, root, "app/gradlew", readTestFile(t, wrapper, "gradlew"))
			kotlinConfig(t, root, `[{"runner":"gradle","match":["app/**/src/androidTest/**/*.kt"],`+
				`"command":["./gradlew","--offline"]}]`)
			writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md",
				crashSpec(scenarioIdentity(1), scenarioIdentity(2)))
			writeFixture(t, root, "app/core/session/src/androidTest/kotlin/DeviceTest.kt",
				kotlinTest("com.example.session", "DeviceTest",
					map[string]string{"fresh": scenarioIdentity(1), "stale": scenarioIdentity(2)}))
			writeFixture(t, root, "app/feature/signin/build.gradle.kts", "")
			writeFixture(t, root, "app/core/session/build.gradle.kts", "")
			build := `tasks.register('fakeDevice') {
    def results = layout.buildDirectory.dir('outputs/androidTest-results/managedDevice/debug/pixel')
    outputs.dir(results)
    doLast {
        def file = new File(results.get().asFile, 'TEST-device.xml')
        file.parentFile.mkdirs()
        file.text = '<testsuite><testcase classname="com.example.session.DeviceTest" name="fresh"/></testsuite>'
        FAIL_TASK
    }
}
tasks.register('connectedDebugAndroidTest') { dependsOn('fakeDevice') }
`
			failure := choose(fail, "throw new GradleException('device failed')", "")
			build = strings.ReplaceAll(build, "FAIL_TASK", failure)
			writeFixture(t, root, "app/core/session/build.gradle", build)
			stale := "app/core/session/build/outputs/androidTest-results/connected/debug/old/TEST-stale.xml"
			writeFixture(t, root, stale,
				`<testsuite><testcase classname="com.example.session.DeviceTest" name="stale"/></testsuite>`)
			outcomes, _, output := runnerOutcomes(t, root, 1)
			staleStatus := choose(fail, "failed:test-process-failed", "failed:test-not-executed")
			wantOutcomes(t, outcomes, map[string]string{
				":core:session/com.example.session.DeviceTest/fresh": "passed:",
				":core:session/com.example.session.DeviceTest/stale": staleStatus,
			})
			if fileExists(filepath.Join(root, filepath.FromSlash(stale))) {
				t.Fatalf("stale report survived:\n%s", output)
			}
		})
	}
}
