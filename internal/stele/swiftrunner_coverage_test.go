package stele

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func swiftEntryFor(t *testing.T, raw string) *testRunnerEntry {
	t.Helper()
	runners := mustRunners(t, raw)
	return &runners.entries[0]
}

func TestSwiftBatchDirectoriesAndTargets(t *testing.T) {
	root := fixtureRoot(t)
	writeFixture(t, root, "Packages/Cart/Package.swift", "// swift-tools-version: 6.0\n")
	file := "Packages/Cart/Tests/CartTests/CartTests.swift"
	packages, cart := filepath.Join(root, "Packages"), filepath.Join(root, "Packages", "Cart")
	for raw, want := range map[string]string{
		`[{"runner":"swift","match":["a"],"cwd":"root"}]`:                                    root,
		`[{"runner":"swift","match":["a"],"cwd":"Packages"}]`:                                packages,
		`[{"runner":"swift","match":["a"]}]`:                                                 cart,
		`[{"runner":"swift","match":["a"],"cwd":"package","markers":["Nothing.swift"]}]`:     root,
		`[{"runner":"xcodebuild","match":["a"],"scheme":"S","workspace":"W/A.xcworkspace"}]`: filepath.Join(root, "W"),
		`[{"runner":"xcodebuild","match":["a"],"scheme":"S"}]`:                               root,
	} {
		if got := swiftBatchDirectory(diskFiles{}, root, swiftEntryFor(t, raw), file); got != want {
			t.Errorf("%s: directory = %s, want %s", raw, got, want)
		}
	}
	for raw, want := range map[string]string{
		`[{"runner":"swift","match":["a"]}]`:                                                         "CartTests",
		`[{"runner":"swift","match":["a"],"cwd":"root"}]`:                                            "",
		`[{"runner":"xcodebuild","match":["a"],"scheme":"S"}]`:                                       "Packages",
		`[{"runner":"xcodebuild","match":["a"],"scheme":"S","cwd":"Packages/Cart/Tests/CartTests"}]`: "",
		`[{"runner":"xcodebuild","match":["a"],"scheme":"S","cwd":"Other"}]`:                         "",
	} {
		if got := swiftTestTarget(diskFiles{}, root, swiftEntryFor(t, raw), file); got != want {
			t.Errorf("%s: target = %q, want %q", raw, got, want)
		}
	}
	workspace := "App.xcworkspace"
	batch := testBatch{
		runner: xcodebuildRunner, root: root, prefix: []string{"xcodebuild", "test"}, report: "r.xcresult",
		xcode: &xcodeOptions{scheme: "S", destination: &defaultXcodeDestination, workspace: &workspace},
	}
	if arguments := strings.Join(xcodeBatchCommand(batch).Args, " "); !strings.Contains(arguments,
		"-workspace "+filepath.Join(root, workspace)+" -scheme S") {
		t.Fatalf("arguments = %s", arguments)
	}
}

func TestSwiftReadersHandleMissingAndUnusualReports(t *testing.T) {
	batch := testBatch{runner: swiftRunner, report: filepath.Join(t.TempDir(), "report.xml"), groups: []testGroup{
		{Key: testGroupKey{Selector: "ShelfTests/ShelfTests/testPlacesABook"}},
	}}
	reader := &swiftBatchReader{batch: batch, reported: map[string]bool{}}
	if line := reader.read("Test Case 'OtherTests.testElse' passed (0.001 seconds)"); line.found {
		t.Fatalf("an unselected Linux result was found: %#v", line)
	}
	if line := reader.read("Test Case 'ShelfTests.testPlacesABook' failed (0.001 seconds)"); !line.found ||
		line.result.passed || line.name != "ShelfTests/ShelfTests/testPlacesABook" {
		t.Fatalf("Linux result = %#v", line)
	}
	if lines := reader.finish(); lines != nil || reader.completed() {
		t.Fatalf("a missing report = %#v", lines)
	}
	if _, read := readSwiftTestingReport([]byte("<testsuites")); read {
		t.Fatal("an invalid report was read")
	}
	tests, _ := readSwiftTestingReport([]byte(`<testsuites><testsuite><testcase classname="A.B" name="c()">` +
		`<skipped/></testcase><testcase classname="A.B" name="d()"><error/></testcase></testsuite></testsuites>`))
	if tests["A/B/c()"] != reportSkipped || tests["A/B/d()"] != reportFailed {
		t.Fatalf("tests = %v", tests)
	}
	original := readResultBundle
	t.Cleanup(func() { readResultBundle = original })
	xcode := &xcodeBatchReader{batch: testBatch{runner: xcodebuildRunner}}
	readResultBundle = func(string) ([]byte, error) { return nil, errors.New("no bundle") }
	if lines := xcode.finish(); lines != nil || xcode.completed() {
		t.Fatal("a missing bundle has no results")
	}
	readResultBundle = func(string) ([]byte, error) { return []byte("{"), nil }
	if lines := xcode.finish(); lines != nil || xcode.completed() {
		t.Fatal("an unreadable result tree has no results")
	}
	if xcodeStatus("Skipped") != reportSkipped || xcodeStatus("Expected Failure") != reportPassed {
		t.Fatal("unexpected status mapping")
	}
	if xcode.read("line").display != "line" {
		t.Fatal("output lines feed the tail")
	}
	root := fixtureRoot(t)
	inputs, err := newInputContext(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "App.xcodeproj"), 0o755); err != nil {
		t.Fatal(err)
	}
	if inputs.products("App.xcodeproj/project.pbxproj", xcodeProductPattern) != nil ||
		inputs.external("Tests/A/A.swift", "swift", "Unknown") {
		t.Fatal("a missing project file names no product")
	}
}
