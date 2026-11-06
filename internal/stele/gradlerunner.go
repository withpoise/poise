package stele

import (
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// gradleSettingsFiles mark a Gradle root, and gradleBuildFiles a Gradle
// project's folder.
var (
	gradleSettingsFiles = []string{"settings.gradle.kts", "settings.gradle"}
	gradleBuildFiles    = []string{"build.gradle.kts", "build.gradle"}
)

// gradleAndroidPlugin finds an Android Gradle plugin in a build file: a
// plugin id such as com.android.library, or a version-catalog alias with an
// android segment, such as libs.plugins.android.library.
var gradleAndroidPlugin = regexp.MustCompile(`com\.android\.|\blibs\.plugins\.(?:[A-Za-z0-9_-]+\.)*android\b`)

// gradleTaskName is the form of a gradle entry's task: no project path and
// no whitespace.
var gradleTaskName = regexp.MustCompile(`^[^:\s]+$`)

// gradleRunnerProblem explains why the task of a runners entry is invalid:
// set on another runner, empty, or not a plain task name.
//
// @implements req.testrunners.2aaaee13ec07 Validate the gradle task
func gradleRunnerProblem(config TestRunnerConfig) string {
	switch task := config.Task; {
	case task == nil:
		return ""
	case config.Runner != gradleRunner:
		return "task applies only to the gradle runner"
	case strings.TrimSpace(*task) == "":
		return "task must not be empty"
	case !gradleTaskName.MatchString(*task):
		return fmt.Sprintf(`task %q must be a task name without ":" or whitespace`, *task)
	default:
		return ""
	}
}

// gradleEntry reports whether a runners entry runs Gradle tests.
func gradleEntry(entry *testRunnerEntry) bool {
	return entry != nil && entry.config.Runner == gradleRunner
}

// gradleRootDirectory is the Gradle root of a test file's batch: the root
// for cwd root, the configured folder, or by default the nearest folder with
// a settings file.
func gradleRootDirectory(repo repoFiles, root string, entry *testRunnerEntry, file string) string {
	switch cwd := entry.config.Cwd; cwd {
	case runnerCwdRoot:
		return root
	case "", runnerCwdPackage:
		markers := choose2(entry.config.Markers != nil, entry.config.Markers, gradleSettingsFiles)
		return nearestMarkedFolder(repo, root, filepath.Dir(filepath.Join(root, filepath.FromSlash(file))), markers)
	default:
		return filepath.Join(root, filepath.FromSlash(cwd))
	}
}

// gradleTest is how Gradle runs one test file: its Gradle root, its
// project's path and folder, and the task, which is "" when the file has
// none.
type gradleTest struct {
	root, project, folder, task string
	instrumented                bool
}

// gradleTestOf finds a test file's Gradle root, its project, the nearest
// folder with a build file up to the Gradle root, and its task: the entry's
// task, connectedDebugAndroidTest for src/androidTest/, or the Android or
// JVM unit test task for src/test/.
//
// @implements req.testrunners.dd8693c723cd Find the project and the task
func gradleTestOf(repo repoFiles, root string, entry *testRunnerEntry, file string) gradleTest {
	test := gradleTest{root: gradleRootDirectory(repo, root, entry, file)}
	absolute := filepath.Join(root, filepath.FromSlash(file))
	if relative, err := relativePath(test.root, absolute); err != nil || strings.HasPrefix(relative, "..") {
		return gradleTest{}
	}
	test.folder = test.root
	for current := filepath.Dir(absolute); current != test.root; current = filepath.Dir(current) {
		if gradleBuildFile(repo, current) != "" {
			test.folder = current
			break
		}
	}
	relative, _ := relativePath(test.root, test.folder)
	relative = choose(relative == ".", "", filepath.ToSlash(relative))
	test.project = ":" + strings.ReplaceAll(relative, "/", ":")
	inFolder, _ := relativePath(test.folder, absolute)
	test.instrumented = strings.HasPrefix(filepath.ToSlash(inFolder), "src/androidTest/")
	switch {
	case entry.config.Task != nil:
		test.task = *entry.config.Task
	case test.instrumented:
		test.task = "connectedDebugAndroidTest"
	case !strings.HasPrefix(filepath.ToSlash(inFolder), "src/test/"):
	case gradleAndroidModule(repo, test.folder):
		test.task = "testDebugUnitTest"
	default:
		test.task = "test"
	}
	return test
}

// gradleBuildFile returns the build file of a folder, or "".
func gradleBuildFile(repo repoFiles, folder string) string {
	for _, name := range gradleBuildFiles {
		if file := filepath.Join(folder, name); repo.isFile(file) {
			return file
		}
	}
	return ""
}

// gradleAndroidModule reports whether a project's build file names an
// Android Gradle plugin.
func gradleAndroidModule(repo repoFiles, folder string) bool {
	file := gradleBuildFile(repo, folder)
	if file == "" {
		return false
	}
	content, err := repo.readFile(file)
	return err == nil && gradleAndroidPlugin.Match(content)
}

// gradleSelector names a Gradle test by its project, class, and method,
// joined with `/`, or reports that it has none: without a task, or without
// exactly a class and a method.
//
// @implements req.testrunners.dd8693c723cd Join the project, the class, and the method
func gradleSelector(project string, titles []string) (string, bool) {
	if project == "" || len(titles) != 2 {
		return "", false
	}
	return project + "/" + titles[0] + "/" + titles[1], true
}

// gradleOptions are the task of each project of a gradle batch.
type gradleOptions struct {
	tasks        map[string]string
	instrumented bool
}

// planGradleTest returns the batch of a Kotlin test file: one per Gradle root
// and entry, with instrumentation separate from JVM tests.
func planGradleTest(root string, entry *testRunnerEntry, file string, command []string) testBatch {
	test := gradleTestOf(diskFiles{}, root, entry, file)
	relative, _ := relativePath(root, test.root)
	batch := testBatch{
		runner: gradleRunner, path: filepath.ToSlash(relative), directory: test.root, prefix: command,
		env: entry.config.Env, root: root, file: filepath.Join(root, filepath.FromSlash(file)),
		gradle: &gradleOptions{tasks: map[string]string{test.project: test.task}, instrumented: test.instrumented},
	}
	batch.key = fmt.Sprintf("%s\x00%d\x00%t", batch.path, entry.index, test.instrumented)
	return batch
}

// gradleSelectorParts splits a selector into its project, class, and method.
func gradleSelectorParts(selector string) (project, class, method string) {
	project, rest, _ := strings.Cut(selector, "/")
	class, method, _ = strings.Cut(rest, "/")
	return project, class, method
}

// gradleProjects lists a batch's projects in order of their selectors.
func gradleProjects(names []string) []string {
	projects := make([]string, 0)
	for _, name := range names {
		project, _, _ := gradleSelectorParts(name)
		projects = append(projects, project)
	}
	return slices.Compact(projects)
}

// gradleTaskPath is the task path of a project's task.
func gradleTaskPath(project, task string) string {
	return strings.TrimSuffix(project, ":") + ":" + task
}

// gradleReportFolder is the folder below the batch's reports where a
// project's task writes its JUnit XML reports and its finished marker.
func gradleReportFolder(reports, project, task string) string {
	parts := append(strings.Split(strings.Trim(project, ":"), ":"), task)
	return filepath.Join(append([]string{reports}, parts...)...)
}

// gradleFinishedMarker is the file the init script writes into a task's
// report folder once the task finished.
const gradleFinishedMarker = ".finished"

// gradleInitScriptTemplate configures every test task of the build: JUnit
// XML into the batch's temporary folder, no HTML report, no up-to-date or
// cached result, no failure for a filter without tests or for a failing test,
// and a marker once the task finished.
const gradleInitScriptTemplate = `def steleReports = '%s'
allprojects {
    tasks.withType(Test).configureEach { task ->
        def folder = new File(steleReports, task.path.substring(1).replace(':', '/'))
        def marker = new File(folder, '%s')
        task.reports.junitXml.outputLocation.set(folder)
        task.reports.html.required.set(false)
        task.filter.failOnNoMatchingTests = false
        task.ignoreFailures = true
        task.outputs.upToDateWhen { false }
        task.outputs.cacheIf { false }
        task.doLast { marker.text = '' }
    }
}
`

// gradleInitScript is the init script of a batch whose reports go to the
// given folder.
func gradleInitScript(reports string) string {
	quoted := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(reports)
	return fmt.Sprintf(gradleInitScriptTemplate, quoted, gradleFinishedMarker)
}

// gradleInstrumentedScript collects standard AGP reports after the selected
// task, including reports written before a failing task stops. Clear XML before
// any dependencies run, so an aggregate task cannot reuse old device results.
// @implements req.testrunners.177a00000001
func gradleInstrumentedScript(batch testBatch) string {
	var script strings.Builder
	for _, project := range gradleProjects(batch.names()) {
		task := batch.gradle.tasks[project]
		folder := gradleReportFolder(batch.report, project, task)
		quote := func(value string) string {
			return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(value) + "'"
		}
		fmt.Fprintf(&script, `
gradle.projectsEvaluated {
    def module = gradle.rootProject.project(%s)
    def selected = module.tasks.named(%s).get()
    def source = module.layout.buildDirectory.dir('outputs/androidTest-results').get().asFile
    def folder = new File(%s)
    def scheduled = false
    gradle.taskGraph.whenReady { graph ->
        if (graph.hasTask(selected)) {
            scheduled = true
            module.delete(module.fileTree(source) { include '**/*.xml' })
        }
    }
    gradle.buildFinished {
        if (scheduled) {
            folder.mkdirs()
            module.fileTree(source) { include '**/*.xml' }.files.sort().eachWithIndex { file, index ->
                new File(folder, "TEST-${index}.xml").bytes = file.bytes
            }
            if (selected.state.executed && selected.state.failure == null &&
                (!selected.state.skipped || selected.state.skipMessage == 'UP-TO-DATE')) {
                new File(folder, '.finished').text = ''
            }
        }
    }
}
`, quote(project), quote(task), quote(folder))
	}
	return script.String()
}

// gradleBatchCommand writes the batch's init script beside its reports and
// runs the selected tests of every project with one task path and its
// --tests filters each for JVM tests. Instrumentation runs the whole task.
// A program starting with ./ is the Gradle root's.
//
// @implements req.testrunners.68ca5fe979dd Run one Gradle root's selected tests in one process
func gradleBatchCommand(batch testBatch) *exec.Cmd {
	script := filepath.Join(filepath.Dir(batch.report), "stele.init.gradle")
	// A script that cannot be written makes Gradle fail, and every test fails
	// with the batch's output.
	content := gradleInitScript(batch.report)
	if batch.gradle.instrumented {
		content += gradleInstrumentedScript(batch)
	}
	_ = os.WriteFile(script, []byte(content), 0o600)
	arguments := []string{"--console=plain", "--continue", "--init-script", script}
	if batch.gradle.instrumented {
		arguments = append(arguments, "--rerun-tasks", "--no-build-cache", "--no-configuration-cache")
	}
	names := batch.names()
	for _, project := range gradleProjects(names) {
		arguments = append(arguments, gradleTaskPath(project, batch.gradle.tasks[project]))
		for _, name := range names {
			if selected, class, method := gradleSelectorParts(name); selected == project && !batch.gradle.instrumented {
				arguments = append(arguments, "--tests", class+"."+method)
			}
		}
	}
	if strings.HasPrefix(batch.prefix[0], "./") {
		batch.prefix = append([]string{filepath.Join(batch.directory, batch.prefix[0])}, batch.prefix[1:]...)
	}
	return commandWith(batch, arguments...)
}

// gradleBatchReader reads a gradle batch's results from its JUnit XML
// reports once the process ended; the output only feeds the report's tail.
type gradleBatchReader struct {
	batch testBatch
	done  bool
}

func (reader *gradleBatchReader) read(line string) batchLine {
	return batchLine{display: line, shown: true}
}

func (reader *gradleBatchReader) completed() bool {
	return reader.done
}

// finish reads each project's reports. A selected test that a finished task
// does not report did not run; one whose task never finished stays without a
// result, so it fails with the batch's output.
//
// @implements req.testrunners.68ca5fe979dd Read the JUnit XML reports
func (reader *gradleBatchReader) finish() []batchLine {
	lines := make([]batchLine, 0)
	reader.done = true
	names := reader.batch.names()
	for _, project := range gradleProjects(names) {
		folder := gradleReportFolder(reader.batch.report, project, reader.batch.gradle.tasks[project])
		finished := fileExists(filepath.Join(folder, gradleFinishedMarker))
		reader.done = reader.done && finished
		tests := readGradleReports(folder)
		for _, name := range names {
			selected, class, method := gradleSelectorParts(name)
			status, found := tests[class+"\x00"+method]
			switch {
			case selected != project:
			case found:
				lines = append(lines, batchLine{name: name, found: true, result: statusResult(status)})
			case finished:
				lines = append(lines, batchLine{name: name, found: true})
			}
		}
	}
	return lines
}

// gradleReport is the part of a JUnit XML report that Stele reads.
type gradleReport struct {
	Cases  []gradleCase   `xml:"testcase"`
	Suites []gradleReport `xml:"testsuite"`
}

type gradleCase struct {
	ClassName string    `xml:"classname,attr"`
	Name      string    `xml:"name,attr"`
	Failure   *struct{} `xml:"failure"`
	Error     *struct{} `xml:"error"`
	Skipped   *struct{} `xml:"skipped"`
}

// allCases accepts both JVM testsuite reports and AGP testsuites containers,
// including nested suites, without changing per-case outcome aggregation.
func (report gradleReport) allCases() []gradleCase {
	cases := report.Cases
	for _, suite := range report.Suites {
		cases = append(cases, suite.allCases()...)
	}
	return cases
}

// readGradleReports returns the statuses of a task's reports by class and
// method. A parameterized case, the method's name followed by `[` or `(`,
// also counts for the method, a failure over a pass over a skip.
func readGradleReports(folder string) map[string]string {
	tests := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(folder, "*.xml"))
	for _, file := range files {
		content, err := os.ReadFile(file)
		var report gradleReport
		if err != nil || xml.Unmarshal(content, &report) != nil {
			continue
		}
		for _, test := range report.allCases() {
			status := reportPassed
			switch {
			case test.Failure != nil || test.Error != nil:
				status = reportFailed
			case test.Skipped != nil:
				status = reportSkipped
			}
			names := []string{test.Name}
			if cut := strings.IndexAny(test.Name, "[("); cut > 0 {
				names = append(names, test.Name[:cut])
			}
			for _, name := range names {
				key := test.ClassName + "\x00" + name
				tests[key] = worseStatus(tests[key], status)
			}
		}
	}
	return tests
}

// gradleOutputFolder reports whether a folder is Gradle build output: a
// build folder beside a Gradle build or settings file, whose siblings are
// given.
//
// @implements req.languageadapters.0ff3e9d526a0 Skip a Gradle module's build folder
func gradleOutputFolder(name string, siblings []string) bool {
	return name == "build" && slices.ContainsFunc(siblings, func(sibling string) bool {
		return slices.Contains(gradleBuildFiles, sibling) || slices.Contains(gradleSettingsFiles, sibling)
	})
}
