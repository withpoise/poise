package stele

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// @verifies scn.testrunners.e81e6677843d.unit
func TestInvalidGradleRunnerEntriesAreRejected(t *testing.T) {
	for _, test := range []struct {
		raw, problem string
	}{
		{`[{"runner":"gradle","match":["a/**/*.kt"],"task":" "}]`, "runners[0]: task must not be empty"},
		{`[{"runner":"gradle","match":["a"],"task":":app:test"}]`, `task ":app:test" must be a task name`},
		{`[{"runner":"gradle","match":["a"],"task":"test Debug"}]`, `task "test Debug" must be a task name`},
		{`[{"runner":"gradle","match":["a"],"target":"App"}]`, "target applies only to the swift and xcodebuild"},
		{`[{"runner":"vitest","match":["a"],"task":"test"}]`, "task applies only to the gradle runner"},
	} {
		_, err := parseTestRunners(json.RawMessage(test.raw))
		if err == nil || !strings.Contains(err.Error(), test.problem) {
			t.Errorf("parseTestRunners(%s) = %v, want %q", test.raw, err, test.problem)
		}
	}
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","runners":`+
		`[{"runner":"gradle","match":["app/**/*.kt"],"task":"app:test"}]}`+"\n")
	if code, _, stderr := runCommand(t, "verify", "--root", root, "--specs"); code != 2 ||
		!strings.Contains(stderr, `runners[0]: task "app:test" must be a task name without ":" or whitespace`) {
		t.Fatalf("verify = %d, %s", code, stderr)
	}
	for _, raw := range []string{
		`[{"runner":"gradle","match":["app/**/src/test/**/*.kt"]}]`,
		`[{"runner":"gradle","match":["app/**/*.kt"],"task":"testReleaseUnitTest","cwd":"app"}]`,
	} {
		if _, err := parseTestRunners(json.RawMessage(raw)); err != nil {
			t.Errorf("parseTestRunners(%s) = %v", raw, err)
		}
	}
}

// kotlinConfig writes a stele.config.json with the stub Kotlin adapter and
// the given runners.
func kotlinConfig(t *testing.T, root, runners string) {
	t.Helper()
	command, _ := configureLanguageStub(t, "generic", "stele-kotlin", "kotlin")
	encoded, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","change":"example",`+
		`"languages":{"stele-kotlin":{"command":`+string(encoded)+`}},"runners":`+runners+`}`)
}

// kotlinTest is a Kotlin test file of one class in a package whose tests
// verify the given identities, one per method.
func kotlinTest(pkg, class string, methods map[string]string) string {
	var source strings.Builder
	source.WriteString("package " + pkg + "\n\nimport org.junit.Test\n\nclass " + class + " {\n")
	for _, method := range slices.Sorted(func(yield func(string) bool) {
		for name := range methods {
			if !yield(name) {
				return
			}
		}
	}) {
		source.WriteString("    // @verifies " + methods[method] + "\n    @Test fun " + method + "() {}\n")
	}
	source.WriteString("}\n")
	return source.String()
}

// @verifies scn.testrunners.2ca4e0a80298.unit
func TestGradleTestsAreNamedByProjectClassAndMethod(t *testing.T) {
	root := fixtureRoot(t)
	kotlinConfig(t, root, `[{"runner":"gradle","match":["app/**/*.kt"]}]`)
	writeFixture(t, root, "app/settings.gradle.kts",
		"include(\":core:session\", \":core:model\", \":feature:signin\")\n")
	writeFixture(t, root, "app/core/session/build.gradle.kts",
		"plugins {\n    alias(libs.plugins.android.library)\n}\n")
	writeFixture(t, root, "app/core/model/build.gradle.kts", "plugins {\n    kotlin(\"jvm\")\n}\n")
	writeFixture(t, root, "app/feature/signin/build.gradle.kts", "plugins {\n    id(\"com.android.library\")\n}\n")
	writeFixture(t, root, "app/core/session/src/test/kotlin/com/example/session/SessionStoreTest.kt",
		kotlinTest("com.example.session", "SessionStoreTest",
			map[string]string{"restoresSession": scenarioIdentity(1)}))
	writeFixture(t, root, "app/core/model/src/test/kotlin/com/example/model/PriceTest.kt",
		kotlinTest("com.example.model", "PriceTest", map[string]string{"roundsCents": scenarioIdentity(2)}))
	writeFixture(t, root, "app/feature/signin/src/androidTest/kotlin/com/example/signin/SignInTest.kt",
		kotlinTest("com.example.signin", "SignInTest", map[string]string{"signsIn": scenarioIdentity(3)}))
	want := []string{
		"app/core/model/src/test/kotlin/com/example/model/PriceTest.kt " +
			":core:model/com.example.model.PriceTest/roundsCents",
		"app/core/session/src/test/kotlin/com/example/session/SessionStoreTest.kt " +
			":core:session/com.example.session.SessionStoreTest/restoresSession",
		"app/feature/signin/src/androidTest/kotlin/com/example/signin/SignInTest.kt " +
			":feature:signin/com.example.signin.SignInTest/signsIn",
	}
	got := anchorSelectors(t, root)
	slices.Sort(got)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("selectors:\n%s", strings.Join(got, "\n"))
	}
	runners := configuredTestRunners(diskFiles{}, root)
	tasks := func() []string {
		found := make([]string, 0)
		for _, file := range []string{
			"app/core/session/src/test/kotlin/com/example/session/SessionStoreTest.kt",
			"app/core/model/src/test/kotlin/com/example/model/PriceTest.kt",
			"app/feature/signin/src/androidTest/kotlin/com/example/signin/SignInTest.kt",
		} {
			test := gradleTestOf(diskFiles{}, root, runners.entryFor(file), file)
			found = append(found, test.project+" "+test.task)
		}
		return found
	}
	if got := strings.Join(tasks(), ", "); got != ":core:session testDebugUnitTest, :core:model test, "+
		":feature:signin connectedDebugAndroidTest" {
		t.Fatalf("tasks = %s", got)
	}
	kotlinConfig(t, root, `[{"runner":"gradle","match":["app/**/*.kt"],"task":"testReleaseUnitTest"}]`)
	runners = configuredTestRunners(diskFiles{}, root)
	if got := strings.Join(tasks(), ", "); got != ":core:session testReleaseUnitTest, "+
		":core:model testReleaseUnitTest, :feature:signin testReleaseUnitTest" {
		t.Fatalf("tasks with an override = %s", got)
	}
	nested := LanguageTest{Kind: "test", TitlePath: []LanguageTitle{
		{Title: stringPointer("com.example.Outer")}, {Title: stringPointer("Inner")}, {Title: stringPointer("works")},
	}}
	if _, ok := testSelectorFor(anchorFile{gradle: true, gradleProject: ":app"}, nested); ok {
		t.Fatal("a title path of three titles has no selector")
	}
}

// fakeGradlew is a gradlew stand-in: it records its arguments, finds the
// reports folder in its init script, and writes, for each project task
// GRADLE_FAKE_REPORTS names, the report and the finished marker the init
// script would. A task whose report is "-" never finishes.
const fakeGradlew = `#!/bin/sh
printf '%s\n' "$@" > "$STELE_FAKE_ARGS"
while [ $# -gt 0 ]; do
  if [ "$1" = "--init-script" ]; then script="$2"; fi
  shift
done
if [ -n "$STELE_FAKE_INSTRUMENTED_ARGS" ] && sed -n '/gradle.buildFinished/p' "$script" | head -1 | read -r line; then
  cp "$STELE_FAKE_ARGS" "$STELE_FAKE_INSTRUMENTED_ARGS"
  cp "$script" "$STELE_FAKE_INSTRUMENTED_SCRIPT"
fi
reports=$(sed -n "1s/^def steleReports = '\(.*\)'$/\1/p" "$script")
for entry in $GRADLE_FAKE_REPORTS; do
  folder="$reports/${entry%%=*}"
  source="${entry#*=}"
  if [ "$source" = "-" ]; then
    echo "e: SessionStoreTest.kt:3:1 Unresolved reference: Missing"
    continue
  fi
  mkdir -p "$folder"
  cp "$source" "$folder/TEST-report.xml"
  if [ "$GRADLE_FAKE_UNFINISHED" != "1" ]; then : > "$folder/.finished"; fi
done
echo "BUILD SUCCESSFUL"
`

// gradleProjectFixture is a Gradle root `app` with the projects
// :core:session and :feature:signin, each with a JVM build file, a fake
// gradlew, and anchored tests verifying the given identities.
func gradleProjectFixture(t *testing.T, session, signin map[string]string) string {
	t.Helper()
	identities := make([]string, 0)
	for _, methods := range []map[string]string{session, signin} {
		for _, identity := range methods {
			identities = append(identities, identity)
		}
	}
	slices.Sort(identities)
	root := fixtureRoot(t)
	kotlinConfig(t, root, `[{"runner":"gradle","match":["app/**/src/test/**/*.kt"]}]`)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", crashSpec(identities...))
	writeFixture(t, root, "app/settings.gradle.kts", "include(\":core:session\", \":feature:signin\")\n")
	writeFixture(t, root, "app/gradlew", fakeGradlew)
	if err := os.Chmod(filepath.Join(root, "app", "gradlew"), 0o755); err != nil {
		t.Fatal(err)
	}
	for folder, methods := range map[string]map[string]string{"core/session": session, "feature/signin": signin} {
		pkg := "com.example." + filepath.Base(folder)
		writeFixture(t, root, "app/"+folder+"/build.gradle.kts", "plugins {\n    kotlin(\"jvm\")\n}\n")
		writeFixture(t, root, "app/"+folder+"/src/test/kotlin/Case.kt", kotlinTest(pkg, "CaseTest", methods))
	}
	return root
}

// gradleReportFile writes a JUnit XML report of the given test cases and
// returns its path.
func gradleReportFile(t *testing.T, class string, cases ...string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "report.xml")
	content := `<?xml version="1.0" encoding="UTF-8"?>` + "\n<testsuite name=\"" + class + "\">\n" +
		strings.Join(cases, "\n") + "\n</testsuite>\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// @verifies scn.testrunners.d17763e1a3b5.unit
func TestGradleTestsOfTwoProjectsRunInOneProcess(t *testing.T) {
	root := gradleProjectFixture(t, map[string]string{
		"passes": scenarioIdentity(1), "fails": scenarioIdentity(2), "skips": scenarioIdentity(3),
	}, map[string]string{"varies": scenarioIdentity(4)})
	session := gradleReportFile(t, "com.example.session.CaseTest",
		`<testcase name="passes" classname="com.example.session.CaseTest"/>`,
		`<testcase name="fails" classname="com.example.session.CaseTest"><failure message="no"/></testcase>`,
		`<testcase name="skips" classname="com.example.session.CaseTest"><skipped/></testcase>`,
		`<testcase name="unselected" classname="com.example.session.CaseTest"/>`)
	signin := gradleReportFile(t, "com.example.signin.CaseTest",
		`<testcase name="varies[0]" classname="com.example.signin.CaseTest"/>`,
		`<testcase name="varies[1]" classname="com.example.signin.CaseTest"><error message="boom"/></testcase>`,
		`<testcase name="varies[2]" classname="com.example.signin.CaseTest"/>`)
	t.Setenv("GRADLE_FAKE_REPORTS", "core/session/test="+session+" feature/signin/test="+signin)
	arguments := filepath.Join(t.TempDir(), "arguments")
	t.Setenv("STELE_FAKE_ARGS", arguments)
	processes := countBatchProcesses(t)
	outcomes, _, output := runnerOutcomes(t, root, 1)
	if *processes != 1 {
		t.Fatalf("started %d processes, want one gradle batch", *processes)
	}
	wantOutcomes(t, outcomes, map[string]string{
		":core:session/com.example.session.CaseTest/passes":  "passed:",
		":core:session/com.example.session.CaseTest/fails":   "failed:test-process-failed",
		":core:session/com.example.session.CaseTest/skips":   "failed:test-skipped",
		":feature:signin/com.example.signin.CaseTest/varies": "failed:test-process-failed",
	})
	if len(outcomes) != 4 {
		t.Fatalf("outcomes = %v\n%s", outcomes, output)
	}
	recorded := strings.Split(strings.TrimSpace(readTestFile(t, filepath.Dir(arguments), "arguments")), "\n")
	want := []string{
		"--console=plain", "--continue", "--init-script", recorded[3], ":core:session:test",
		"--tests", "com.example.session.CaseTest.fails", "--tests", "com.example.session.CaseTest.passes",
		"--tests", "com.example.session.CaseTest.skips", ":feature:signin:test",
		"--tests", "com.example.signin.CaseTest.varies",
	}
	if strings.Join(recorded, "\n") != strings.Join(want, "\n") ||
		!strings.HasSuffix(recorded[3], "/stele.init.gradle") || strings.HasPrefix(recorded[3], root) {
		t.Fatalf("arguments = %q", recorded)
	}
	if _, err := os.Stat(filepath.Dir(recorded[3])); !os.IsNotExist(err) {
		t.Fatalf("the report folder must be removed: %v", err)
	}
	for _, name := range []string{"reports", "app/reports", "app/core/session/build"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("the run wrote %s into the repository", name)
		}
	}
}

// @verifies scn.testrunners.0319a39ff110.unit
func TestGradleTestsOfAProjectThatDidNotBuildFail(t *testing.T) {
	root := gradleProjectFixture(t, map[string]string{"restores": scenarioIdentity(1)},
		map[string]string{"signsIn": scenarioIdentity(2)})
	empty := gradleReportFile(t, "com.example.session.CaseTest",
		`<testcase name="other" classname="com.example.session.CaseTest"/>`)
	t.Setenv("GRADLE_FAKE_REPORTS", "core/session/test="+empty+" feature/signin/test=-")
	t.Setenv("STELE_FAKE_ARGS", filepath.Join(t.TempDir(), "arguments"))
	outcomes, _, output := runnerOutcomes(t, root, 1)
	wantOutcomes(t, outcomes, map[string]string{
		":core:session/com.example.session.CaseTest/restores": "failed:test-not-executed",
		":feature:signin/com.example.signin.CaseTest/signsIn": "failed:test-process-failed",
	})
	if !strings.Contains(output, "Unresolved reference: Missing") {
		t.Fatalf("the report must show the end of the Gradle output:\n%s", output)
	}
}

// @verifies scn.languageadapters.864e5edfaa0a.unit
func TestGradleBuildOutputIsLeftOut(t *testing.T) {
	root := fixtureRoot(t)
	kotlinConfig(t, root, `[{"runner":"gradle","match":["app/**/src/test/**/*.kt"]}]`)
	writeFixture(t, root, "app/settings.gradle.kts", "include(\":core:session\")\n")
	writeFixture(t, root, "app/core/session/build.gradle.kts", "plugins {\n    kotlin(\"jvm\")\n}\n")
	test := kotlinTest("com.example.session", "SessionStoreTest", map[string]string{"restores": scenarioIdentity(1)})
	writeFixture(t, root, "app/core/session/src/test/kotlin/SessionStoreTest.kt", test)
	generated := "// @implements req.demo.aaaaaaaaaaaa\nfun generated() {}\n"
	writeFixture(t, root, "app/core/session/build/generated/Generated.kt", generated)
	writeFixture(t, root, "app/build/Root.kt", generated)
	writeFixture(t, root, "app/.gradle/copy/SessionStoreTest.kt", test)
	writeFixture(t, root, "app/core/session/.kotlin/copy/SessionStoreTest.kt", test)
	writeFixture(t, root, "tools/build/Release.kt", "// @implements req.demo.bbbbbbbbbbbb\nfun release() {}\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0)
	for _, anchor := range anchors {
		paths = append(paths, anchor.Path)
	}
	slices.Sort(paths)
	want := "app/core/session/src/test/kotlin/SessionStoreTest.kt tools/build/Release.kt"
	if strings.Join(paths, " ") != want {
		t.Fatalf("anchors = %v", paths)
	}
	set, err := resolveLanguageAdapters(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	inputs := make([]string, 0)
	for _, file := range inputFiles(diskFiles{}, root, set) {
		if strings.HasSuffix(file, ".kt") {
			inputs = append(inputs, repositoryPath(root, file))
		}
	}
	if strings.Join(inputs, " ") != want {
		t.Fatalf("inputs = %v", inputs)
	}
	before, err := computeInputDigest(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "app/core/session/build/generated/Generated.kt", "fun changed() {}\n")
	if after, _ := computeInputDigest(diskFiles{}, root); after != before {
		t.Fatal("a file below a Gradle build folder changed the input digest")
	}
}

// @verifies scn.testrunners.177a00000002.unit
func TestGradleInstrumentationTasks(t *testing.T) {
	for _, task := range []string{"", "connectedAndroidTest", "pixelApi35DebugAndroidTest"} {
		t.Run(task, func(t *testing.T) {
			methods := map[string]string{
				"passes": scenarioIdentity(1), "fails": scenarioIdentity(2),
				"skips": scenarioIdentity(3), "missing": scenarioIdentity(4),
			}
			root := gradleProjectFixture(t, map[string]string{"unit": scenarioIdentity(5)}, nil)
			writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", crashSpec(
				scenarioIdentity(1), scenarioIdentity(2), scenarioIdentity(3),
				scenarioIdentity(4), scenarioIdentity(5)))
			config := `[{"runner":"gradle","match":["app/**/*.kt"]`
			if task != "" {
				config += `,"task":"` + task + `"`
			}
			kotlinConfig(t, root, config+`}]`)
			writeFixture(t, root, "app/core/session/src/androidTest/kotlin/DeviceTest.kt",
				kotlinTest("com.example.session", "DeviceTest", methods))
			selectedTask := task
			if selectedTask == "" {
				selectedTask = "connectedDebugAndroidTest"
			}
			report := gradleReportFile(t, "com.example.session.DeviceTest",
				`<testcase name="passes" classname="com.example.session.DeviceTest"/>`,
				`<testcase name="fails" classname="com.example.session.DeviceTest"><failure/></testcase>`,
				`<testcase name="skips" classname="com.example.session.DeviceTest"><skipped/></testcase>`,
				`<testcase name="extra" classname="com.example.session.DeviceTest"/>`)
			if task == "connectedAndroidTest" {
				// AGP 9.4 writes a testsuites root around its suite reports.
				content := readTestFile(t, filepath.Dir(report), filepath.Base(report))
				content = strings.Replace(content, "<testsuite ", "<testsuites><testsuite ", 1)
				content = strings.Replace(content, "</testsuite>", "</testsuite></testsuites>", 1)
				writeFixture(t, filepath.Dir(report), filepath.Base(report), content)
			}
			t.Setenv("GRADLE_FAKE_REPORTS", "core/session/"+selectedTask+"="+report)
			arguments := filepath.Join(t.TempDir(), "arguments")
			t.Setenv("STELE_FAKE_ARGS", arguments)
			instrumentArgs := filepath.Join(t.TempDir(), "instrument-args")
			instrumentScript := filepath.Join(t.TempDir(), "instrument-script")
			t.Setenv("STELE_FAKE_INSTRUMENTED_ARGS", instrumentArgs)
			t.Setenv("STELE_FAKE_INSTRUMENTED_SCRIPT", instrumentScript)
			processes := countBatchProcesses(t)
			outcomes, _, _ := runnerOutcomes(t, root, 1)
			if *processes != 2 {
				t.Fatalf("mixed sources ran in %d batches, want 2", *processes)
			}
			unitStatus := "failed:test-not-executed"
			if task == "" {
				unitStatus = "failed:test-process-failed"
			}
			wantOutcomes(t, outcomes, map[string]string{
				":core:session/com.example.session.DeviceTest/passes":  "passed:",
				":core:session/com.example.session.DeviceTest/fails":   "failed:test-process-failed",
				":core:session/com.example.session.DeviceTest/skips":   "failed:test-skipped",
				":core:session/com.example.session.DeviceTest/missing": "failed:test-not-executed",
				":core:session/com.example.session.CaseTest/unit":      unitStatus,
			})
			args := readTestFile(t, filepath.Dir(instrumentArgs), filepath.Base(instrumentArgs))
			if strings.Contains(args, "--tests") || !strings.Contains(args, ":core:session:"+selectedTask+"\n") ||
				!strings.Contains(args, "--rerun-tasks\n--no-build-cache\n--no-configuration-cache") {
				t.Fatalf("instrumented arguments = %s", args)
			}
			script := readTestFile(t, filepath.Dir(instrumentScript), filepath.Base(instrumentScript))
			for _, required := range []string{
				"gradle.taskGraph.whenReady", "module.delete", "**/*.xml",
				"gradle.buildFinished", "selected.state.failure == null",
			} {
				if !strings.Contains(script, required) {
					t.Errorf("missing %s in init script", required)
				}
			}
		})
	}
}

// @verifies scn.testrunners.177a00000002.unit
func TestGradleInstrumentationKeepsPartialResults(t *testing.T) {
	root := gradleProjectFixture(t, map[string]string{
		"passes": scenarioIdentity(1), "missing": scenarioIdentity(2),
	}, nil)
	module := filepath.Join(root, "app", "core", "session", "src")
	if err := os.Rename(filepath.Join(module, "test"), filepath.Join(module, "androidTest")); err != nil {
		t.Fatal(err)
	}
	kotlinConfig(t, root, `[{"runner":"gradle","match":["app/**/src/androidTest/**/*.kt"]}]`)
	report := gradleReportFile(t, "com.example.session.CaseTest",
		`<testcase name="passes" classname="com.example.session.CaseTest"/>`)
	t.Setenv("GRADLE_FAKE_REPORTS", "core/session/connectedDebugAndroidTest="+report)
	t.Setenv("GRADLE_FAKE_UNFINISHED", "1")
	t.Setenv("STELE_FAKE_ARGS", filepath.Join(t.TempDir(), "arguments"))
	outcomes, _, _ := runnerOutcomes(t, root, 1)
	wantOutcomes(t, outcomes, map[string]string{
		":core:session/com.example.session.CaseTest/passes":  "passed:",
		":core:session/com.example.session.CaseTest/missing": "failed:test-process-failed",
	})
}
