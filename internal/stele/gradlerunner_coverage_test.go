package stele

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGradleRootsProjectsAndReports(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "app/settings.gradle.kts", "include(\":core\")\n")
	writeFixture(t, root, "app/core/build.gradle.kts", "plugins {\n    kotlin(\"jvm\")\n}\n")
	file := "app/core/src/test/kotlin/CoreTest.kt"
	for raw, want := range map[string]gradleTest{
		`[{"runner":"gradle","match":["a"]}]`: {
			root: filepath.Join(root, "app"), project: ":core", folder: filepath.Join(root, "app", "core"),
			task: "test",
		},
		`[{"runner":"gradle","match":["a"],"cwd":"root"}]`: {
			root: root, project: ":app:core", folder: filepath.Join(root, "app", "core"), task: "test",
		},
		`[{"runner":"gradle","match":["a"],"cwd":"app/core/src"}]`: {
			root: filepath.Join(root, "app", "core", "src"), project: ":",
			folder: filepath.Join(root, "app", "core", "src"),
		},
		`[{"runner":"gradle","match":["a"],"cwd":"other"}]`: {},
	} {
		if got := gradleTestOf(diskFiles{}, root, swiftEntryFor(t, raw), file); got != want {
			t.Errorf("%s: test = %+v, want %+v", raw, got, want)
		}
	}
	if gradleAndroidModule(diskFiles{}, filepath.Join(root, "app")) {
		t.Fatal("a folder without a build file is not an Android module")
	}
	if _, ok := gradleSelector(":core", []string{"OnlyAClass"}); ok {
		t.Fatal("a single title has no selector")
	}
	reports := t.TempDir()
	writeFixture(t, reports, "broken.xml", "<testsuite><testcase")
	writeFixture(t, reports, "TEST-good.xml", `<testsuite><testcase classname="a.B" name="c(int)[1]"/></testsuite>`)
	if err := os.Mkdir(filepath.Join(reports, "folder.xml"), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := readGradleReports(reports)
	if len(tests) != 2 || tests["a.B\x00c"] != reportPassed || tests["a.B\x00c(int)[1]"] != reportPassed {
		t.Fatalf("tests = %v", tests)
	}
	script := gradleInitScript(`/tmp/it's\here`)
	if !strings.HasPrefix(script, `def steleReports = '/tmp/it\'s\\here'`+"\n") {
		t.Fatalf("script = %q", script)
	}
}
