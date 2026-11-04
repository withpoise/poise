package stele

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// @verifies scn.testrunners.b9068c34e4c9.unit
func TestInvalidSwiftRunnerEntriesAreRejected(t *testing.T) {
	for _, test := range []struct {
		raw, problem string
	}{
		{`[{"runner":"xcodebuild","match":["a/**/*.swift"]}]`, "runners[0]: an xcodebuild entry must set scheme"},
		{
			`[{"runner":"xcodebuild","match":["a"],"scheme":"App","project":"App.xcodeproj",` +
				`"workspace":"App.xcworkspace"}]`,
			"sets either project or workspace, not both",
		},
		{
			`[{"runner":"xcodebuild","match":["a"],"scheme":"App","project":"../Other.xcodeproj"}]`,
			`project "../Other.xcodeproj" must be a repository-relative .xcodeproj path`,
		},
		{
			`[{"runner":"xcodebuild","match":["a"],"scheme":"App","workspace":"App.xcodeproj"}]`,
			`workspace "App.xcodeproj" must be a repository-relative .xcworkspace path`,
		},
		{`[{"runner":"swift","match":["a"],"scheme":"App"}]`, "scheme applies only to the xcodebuild runner"},
		{
			`[{"runner":"vitest","match":["a"],"target":"App"}]`,
			"target applies only to the swift and xcodebuild runners",
		},
		{`[{"runner":"xcodebuild","match":["a"],"scheme":"App","destination":" "}]`, "destination must not be empty"},
		{`[{"runner":"swift","match":["a"],"target":""}]`, "target must not be empty"},
	} {
		_, err := parseTestRunners(json.RawMessage(test.raw))
		if err == nil || !strings.Contains(err.Error(), test.problem) {
			t.Errorf("parseTestRunners(%s) = %v, want %q", test.raw, err, test.problem)
		}
	}
	root := fixtureRoot(t)
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","runners":`+
		`[{"runner":"xcodebuild","match":["App/**/*.swift"]}]}`+"\n")
	if code, _, stderr := runCommand(t, "verify", "--root", root, "--specs"); code != 2 ||
		!strings.Contains(stderr, "runners[0]: an xcodebuild entry must set scheme") {
		t.Fatalf("verify = %d, %s", code, stderr)
	}
	for _, raw := range []string{
		`[{"runner":"swift","match":["Tests/**/*.swift"],"target":"CartTests"}]`,
		`[{"runner":"xcodebuild","match":["App/**/*.swift"],"scheme":"App","destination":"platform=macOS",` +
			`"project":"App/App.xcodeproj","target":"AppTests"}]`,
		`[{"runner":"xcodebuild","match":["App/**/*.swift"],"scheme":"App","workspace":"App.xcworkspace"}]`,
	} {
		if _, err := parseTestRunners(json.RawMessage(raw)); err != nil {
			t.Errorf("parseTestRunners(%s) = %v", raw, err)
		}
	}
}

// swiftConfig writes a stele.config.json with the stub Swift adapter and the
// given runners.
func swiftConfig(t *testing.T, root, runners string) {
	t.Helper()
	command, _ := configureLanguageStub(t, "generic", "stele-swift", "swift")
	encoded, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","change":"example",`+
		`"languages":{"stele-swift":{"command":`+string(encoded)+`}},"runners":`+runners+`}`)
}

// anchorSelectors lists the selectors of a project's test anchors by path,
// including those without one.
func anchorSelectors(t *testing.T, root string) []string {
	t.Helper()
	anchors, err := scanAnchors(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	selectors := make([]string, 0)
	for _, anchor := range anchors {
		if anchor.Kind == "test" {
			selectors = append(selectors, anchor.Path+" "+pointerValue(anchor.Selector))
		}
	}
	return selectors
}

// @verifies scn.testrunners.c04cd592ff3d.unit
func TestSwiftTestsAreNamedByTargetAndTitlePath(t *testing.T) {
	root := fixtureRoot(t)
	swiftConfig(t, root, `[{"runner":"swift","match":["Tests/**/*.swift"]},`+
		`{"runner":"xcodebuild","match":["App/AppUITests/**/*.swift"],"scheme":"App","target":"AppUITests"},`+
		`{"runner":"swift","match":["Loose/**/*.swift"]}]`)
	writeFixture(t, root, "Package.swift", "// swift-tools-version: 6.0\n")
	writeFixture(t, root, "Tests/CartTests/TotalsTests.swift", "import Testing\n\n@Suite struct TotalsTests {\n"+
		"    // @verifies scn.demo.000000000001\n    @Test func sumsPrices() {}\n}\n\n"+
		"// @verifies scn.demo.000000000002\n@Test func emptyCart() {}\n")
	writeFixture(t, root, "Tests/CartTests/CartTests.swift", "import XCTest\n\n"+
		"final class CartTests: XCTestCase {\n    // @verifies scn.demo.000000000003\n    func testAddsItem() {}\n}\n")
	writeFixture(t, root, "App/AppUITests/LaunchTests.swift", "import XCTest\n\n"+
		"final class LaunchTests: XCTestCase {\n    // @verifies scn.demo.000000000004\n"+
		"    func testLaunches() {}\n}\n")
	writeFixture(t, root, "Loose/LooseTests/FloatTests.swift", "import Testing\n\n// @verifies scn.demo.000000000005\n"+
		"@Test func floats() {}\n")
	want := []string{
		"App/AppUITests/LaunchTests.swift AppUITests/LaunchTests/testLaunches",
		"Loose/LooseTests/FloatTests.swift ",
		"Tests/CartTests/CartTests.swift CartTests/CartTests/testAddsItem",
		"Tests/CartTests/TotalsTests.swift CartTests/TotalsTests/sumsPrices()",
		"Tests/CartTests/TotalsTests.swift CartTests/emptyCart()",
	}
	got := anchorSelectors(t, root)
	slices.Sort(got)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("selectors:\n%s", strings.Join(got, "\n"))
	}
	nested := LanguageTest{Kind: "test", TitlePath: []LanguageTitle{
		{Title: stringPointer("TotalsTests")},
		{Title: stringPointer("Discounts")},
		{Title: stringPointer("appliesDeal()")},
	}}
	if selector, ok := testSelectorFor(anchorFile{swift: true, swiftTarget: "CartTests"}, nested); !ok ||
		selector != "CartTests/TotalsTests/Discounts/appliesDeal()" {
		t.Fatalf("nested selector = %q", selector)
	}
	suite := LanguageTest{Kind: "suite", TitlePath: nested.TitlePath[:1]}
	if _, ok := testSelectorFor(anchorFile{swift: true, swiftTarget: "CartTests"}, suite); ok {
		t.Fatal("a suite has no selector")
	}
}

// swiftPackageFixture is a package at the project root whose tests verify
// identities 1 to 5: two XCTest methods, two Swift Testing tests of a suite,
// and a top-level Swift Testing function.
func swiftPackageFixture(t *testing.T, runners string) (string, []string) {
	t.Helper()
	identities := []string{}
	for index := 1; index <= 5; index++ {
		identities = append(identities, scenarioIdentity(index))
	}
	root := fixtureRoot(t)
	swiftConfig(t, root, runners)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", crashSpec(identities...))
	writeFixture(t, root, "Package.swift", "// swift-tools-version: 6.0\n")
	writeFixture(t, root, "Tests/ShelfTests/ShelfTests.swift", "import XCTest\n\n"+
		"final class ShelfTests: XCTestCase {\n"+
		"    // @verifies "+identities[0]+"\n    func testPlacesABook() {}\n"+
		"    // @verifies "+identities[1]+"\n    func testStartsEmpty() {}\n}\n")
	writeFixture(t, root, "Tests/ShelfTests/CountTests.swift", "import Testing\n\n@Suite struct CountTests {\n"+
		"    // @verifies "+identities[2]+"\n    @Test func countsBooks() {}\n"+
		"    // @verifies "+identities[3]+"\n    @Test func failsOnPurpose() {}\n}\n\n"+
		"// @verifies "+identities[4]+"\n@Test func startsAtZero() {}\n")
	return root, identities
}

// fakeSwift is a swift test stand-in: it records its arguments, prints
// XCTest result lines, and writes a Swift Testing xUnit report beside the
// --xunit-output path.
const fakeSwift = `#!/bin/sh
printf '%s\n' "$@" > "$STELE_FAKE_ARGS"
while [ $# -gt 0 ]; do
  if [ "$1" = "--xunit-output" ]; then report="$2"; fi
  shift
done
echo "Test Case '-[ShelfTests.ShelfTests testPlacesABook]' started."
echo "Test Case '-[ShelfTests.ShelfTests testPlacesABook]' passed (0.003 seconds)."
echo "Test Case '-[ShelfTests.ShelfTests testPlacesABook]' failed (0.003 seconds)."
echo "Test Case '-[ShelfTests.ShelfTests testStartsEmpty]' skipped (0.001 seconds)."
echo "Test Case '-[ShelfTests.OtherTests testUnselected]' passed (0.001 seconds)."
cat > "${report%.xml}-swift-testing.xml" <<'XML'
<?xml version="1.0" encoding="UTF-8"?>
<testsuites>
  <testsuite name="TestResults" tests="4" failures="1">
    <testcase classname="ShelfTests.CountTests" name="countsBooks()" time="0.001" />
    <testcase classname="ShelfTests.CountTests" name="failsOnPurpose()" time="0.001">
      <failure message="Expectation failed" />
    </testcase>
    <testcase classname="ShelfTests" name="startsAtZero()" time="0.001" />
    <testcase classname="ShelfTests.CountTests" name="unselected()" time="0.001" />
  </testsuite>
</testsuites>
XML
exit 1
`

// @verifies scn.testrunners.1d3d712b3e04.unit
func TestSwiftPackageTestsRunInOneBatch(t *testing.T) {
	root, _ := swiftPackageFixture(t, `[{"runner":"swift","match":["Tests/**/*.swift"],`+
		`"command":["sh","fake-swift.sh","test"]}]`)
	writeFixture(t, root, "fake-swift.sh", fakeSwift)
	arguments := filepath.Join(t.TempDir(), "arguments")
	t.Setenv("STELE_FAKE_ARGS", arguments)
	processes := countBatchProcesses(t)
	outcomes, _, _ := runnerOutcomes(t, root, 1)
	if *processes != 1 {
		t.Fatalf("started %d processes, want one swift batch", *processes)
	}
	wantOutcomes(t, outcomes, map[string]string{
		"ShelfTests/ShelfTests/testPlacesABook":  "passed:",
		"ShelfTests/ShelfTests/testStartsEmpty":  "failed:test-skipped",
		"ShelfTests/CountTests/countsBooks()":    "passed:",
		"ShelfTests/CountTests/failsOnPurpose()": "failed:test-process-failed",
		"ShelfTests/startsAtZero()":              "passed:",
	})
	if len(outcomes) != 5 {
		t.Fatalf("outcomes = %v", outcomes)
	}
	recorded := strings.Split(strings.TrimSpace(readTestFile(t, filepath.Dir(arguments), "arguments")), "\n")
	filter := `^(?:ShelfTests\.CountTests/countsBooks\(\)|ShelfTests\.CountTests/failsOnPurpose\(\)|` +
		`ShelfTests\.ShelfTests/testPlacesABook|ShelfTests\.ShelfTests/testStartsEmpty|` +
		`ShelfTests\.startsAtZero\(\))(?:/|$)`
	if len(recorded) != 5 || recorded[0] != "test" || recorded[1] != "--filter" || recorded[2] != filter ||
		recorded[3] != "--xunit-output" || !strings.HasSuffix(recorded[4], "/report.xml") {
		t.Fatalf("arguments = %q", recorded)
	}
	if fileExists(recorded[4]) || fileExists(strings.TrimSuffix(recorded[4], ".xml")+"-swift-testing.xml") {
		t.Fatal("the report folder must be removed")
	}
}

// recordedResultTree is xcresulttool's test tree, as Xcode 26 prints it, for
// two selected tests and one that was not selected.
const recordedResultTree = `{"devices":[{"platform":"macOS"}],"testNodes":[{"name":"Ledger","nodeType":"Test Plan",
"result":"Failed","children":[{"name":"LedgerTests","nodeType":"Unit test bundle","result":"Failed","children":[
{"name":"LedgerTests","nodeType":"Test Suite","result":"Failed","children":[
{"name":"testBooksAnAmount()","nodeType":"Test Case","result":"Passed",
 "nodeIdentifierURL":"test://com.apple.xcode/Ledger/LedgerTests/LedgerTests/testBooksAnAmount"},
{"name":"testFailsOnPurpose()","nodeType":"Test Case","result":"Failed",
 "nodeIdentifierURL":"test://com.apple.xcode/Ledger/LedgerTests/LedgerTests/testFailsOnPurpose",
 "children":[{"name":"LedgerTests.swift:14: XCTAssertEqual failed","nodeType":"Failure Message"}]},
{"name":"testUnselected()","nodeType":"Test Case","result":"Passed",
 "nodeIdentifierURL":"test://com.apple.xcode/Ledger/LedgerTests/LedgerTests/testUnselected"}]}]}]}]}`

// @verifies scn.testrunners.23c08d8a2d22.unit
// @verifies scn.testrunners.177a00000004.unit
func TestXcodeTestsRunInOneBatch(t *testing.T) {
	for _, target := range []string{"LedgerTests", "LedgerUITests"} {
		for _, destination := range []string{
			"platform=macOS", "platform=iOS Simulator,id=11111111-2222-3333-4444-555555555555",
		} {
			t.Run(target+"/"+destination, func(t *testing.T) { testXcodeDestination(t, target, destination) })
		}
	}
}

func testXcodeDestination(t *testing.T, target, destination string) {
	t.Helper()
	identities := []string{scenarioIdentity(1), scenarioIdentity(2)}
	root := fixtureRoot(t)
	rawConfig := `[{"runner":"xcodebuild","match":["App/LedgerTests/**/*.swift"],"scheme":"Ledger",` +
		`"project":"App/Ledger.xcodeproj","command":["sh","../fake-xcodebuild.sh","test"],` +
		`"destination":"` + destination + `"}]`
	swiftConfig(t, root, strings.ReplaceAll(rawConfig, "LedgerTests", target))
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", crashSpec(identities...))
	writeFixture(t, root, "App/Ledger.xcodeproj/project.pbxproj", "// !$*UTF8*$!\n{}\n")
	source := "import XCTest\n\n" +
		"final class LedgerTests: XCTestCase {\n" +
		"    // @verifies " + identities[0] + "\n    func testBooksAnAmount() {}\n" +
		"    // @verifies " + identities[1] + "\n    func testFailsOnPurpose() {}\n}\n"
	if target == "LedgerUITests" {
		source = strings.ReplaceAll(source, "func testBooksAnAmount() {}",
			"func testBooksAnAmount() { XCUIApplication().launch() }")
	}
	writeFixture(t, root, "App/"+target+"/"+target+".swift", strings.ReplaceAll(source, "LedgerTests", target))
	writeFixture(t, root, "fake-xcodebuild.sh", "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$STELE_FAKE_ARGS\"\n"+
		"while [ $# -gt 0 ]; do\n  if [ \"$1\" = \"-resultBundlePath\" ]; then mkdir -p \"$2\"; fi\n"+
		"  shift\ndone\nexit 65\n")
	arguments := filepath.Join(t.TempDir(), "arguments")
	t.Setenv("STELE_FAKE_ARGS", arguments)
	original := readResultBundle
	t.Cleanup(func() { readResultBundle = original })
	bundles := []string{}
	readResultBundle = func(bundle string) ([]byte, error) {
		bundles = append(bundles, bundle)
		return []byte(strings.ReplaceAll(recordedResultTree, "LedgerTests", target)), nil
	}
	processes := countBatchProcesses(t)
	outcomes, _, _ := runnerOutcomes(t, root, 1)
	if *processes != 1 || len(bundles) != 1 {
		t.Fatalf("processes = %d, bundles = %v", *processes, bundles)
	}
	wantOutcomes(t, outcomes, map[string]string{
		target + "/" + target + "/testBooksAnAmount":  "passed:",
		target + "/" + target + "/testFailsOnPurpose": "failed:test-process-failed",
	})
	recorded := strings.Split(strings.TrimSpace(readTestFile(t, filepath.Dir(arguments), "arguments")), "\n")
	want := []string{
		"test", "-project", filepath.Join(root, "App", "Ledger.xcodeproj"), "-scheme", "Ledger",
		"-destination", destination, "-only-testing:" + target + "/" + target + "/testBooksAnAmount",
		"-only-testing:" + target + "/" + target + "/testFailsOnPurpose", "-resultBundlePath", bundles[0],
	}
	if strings.Join(recorded, "\n") != strings.Join(want, "\n") || !strings.HasSuffix(bundles[0], "/result.xcresult") {
		t.Fatalf("arguments = %q", recorded)
	}
}

// @verifies scn.languageadapters.bb823d89d9ac.unit
func TestSwiftSourcesAreFoundInTheirConventionalFolders(t *testing.T) {
	root := fixtureRoot(t)
	swiftConfig(t, root, `[]`)
	sources := map[string]string{
		"Sources/Cart/Cart.swift": "// @implements req.demo.aaaaaaaaaaaa\nfunc add() {}\n",
		"Tests/CartTests/CartTests.swift": "final class CartTests: XCTestCase {\n" +
			"    // @verifies scn.demo.000000000001\n    func testAdds() {}\n}\n",
		"App/App/ContentView.swift": "// @implements req.demo.bbbbbbbbbbbb\nfunc body() {}\n",
		"App/AppTests/AppTests.swift": "final class AppTests: XCTestCase {\n" +
			"    // @verifies scn.demo.000000000002\n    func testOpens() {}\n}\n",
	}
	for file, content := range sources {
		writeFixture(t, root, file, content)
		for _, copy := range []string{".build/checkouts/", "App/DerivedData/", ".swiftpm/"} {
			writeFixture(t, root, copy+file, content)
		}
	}
	writeFixture(t, root, "App/App.xcodeproj/project.pbxproj", "// !$*UTF8*$!\n{}\n")
	writeFixture(t, root, "App/App.xcodeproj/Inside.swift", "// @implements req.demo.cccccccccccc\nfunc hidden() {}\n")
	anchors, err := ScanAnchors(root)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0)
	for _, anchor := range anchors {
		paths = append(paths, anchor.Path)
	}
	slices.Sort(paths)
	want := []string{
		"App/App/ContentView.swift", "App/AppTests/AppTests.swift", "Sources/Cart/Cart.swift",
		"Tests/CartTests/CartTests.swift",
	}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Fatalf("anchors = %v", paths)
	}
	set, err := resolveLanguageAdapters(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	inputs := make([]string, 0)
	for _, file := range inputFiles(diskFiles{}, root, set) {
		if isSwiftFile(file) {
			inputs = append(inputs, repositoryPath(root, file))
		}
	}
	if strings.Join(inputs, " ") != strings.Join(want, " ") {
		t.Fatalf("inputs = %v", inputs)
	}
	before, err := computeInputDigest(diskFiles{}, root)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, ".build/checkouts/Sources/Cart/Cart.swift", "func changed() {}\n")
	if after, _ := computeInputDigest(diskFiles{}, root); after != before {
		t.Fatal("a file below .build changed the input digest")
	}
	if folders := xcodeProjectFolders(diskFiles{}, root); strings.Join(folders, " ") != "App" {
		t.Fatalf("Xcode folders = %v", folders)
	}
	writeFixture(t, root, "Root.xcworkspace/contents.xcworkspacedata", "<Workspace/>\n")
	if folders := xcodeProjectFolders(diskFiles{}, root); strings.Join(folders, " ") != ". App" {
		t.Fatalf("Xcode folders = %v", folders)
	}
}

// @verifies scn.execution.3d5efd37741c.unit
func TestAppleModulesAndPackageProductsAreExternal(t *testing.T) {
	root, _ := scopedProject(t, nil)
	command, _ := configureLanguageStub(t, "generic", "stele-swift", "swift")
	config := map[string]any{"schemaVersion": 1, "adapter": "openspec", "languages": map[string]any{
		"stele-swift": map[string]any{"command": append(slices.Clone(command), "stub=stele-swift:swift")},
	}}
	content, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "stele.config.json", string(content))
	describeMemo.Clear()
	writeFixture(t, root, "Package.swift", "// swift-tools-version: 6.0\nimport PackageDescription\n"+
		"let package = Package(name: \"Shelf\", dependencies: [.package(url: \"https://example.invalid/algorithms\", "+
		"from: \"1.0.0\")], targets: [.target(name: \"Shelf\"), .testTarget(name: \"ShelfTests\", dependencies: "+
		"[\"Shelf\", .product( name: \"Algorithms\", package: \"swift-algorithms\")])])\n")
	writeFixture(t, root, "Package.resolved", "{\"pins\":[]}\n")
	writeFixture(t, root, "Sources/Shelf/Shelf.swift", "func place() {}\n")
	writeFixture(t, root, "Tests/ShelfTests/ShelfTests.swift", "import Foundation\nimport Testing\n"+
		"import _Concurrency\nimport Algorithms\n@testable import Shelf\n")
	writeFixture(t, root, "Tests/OtherTests/OtherTests.swift", "import Foundation\nimport Telemetry\n")
	writeFixture(t, root, "App/App.xcodeproj/project.pbxproj", "/* XCSwiftPackageProductDependency */\n"+
		"\t\tA1 /* Collections */ = {isa = XCSwiftPackageProductDependency; productName = Collections; };\n")
	writeFixture(t, root, "App/AppTests/AppTests.swift", "import SwiftUI\nimport Charts.Chart\nimport Collections\n")
	evidence := ranNow(t, root, TestExecution{Path: "Tests/ShelfTests/ShelfTests.swift"},
		TestExecution{Path: "App/AppTests/AppTests.swift"}, TestExecution{Path: "Tests/OtherTests/OtherTests.swift"})
	shelf, app, other := evidence.Executions[0], evidence.Executions[1], evidence.Executions[2]
	if set := inputSetOf(t, evidence, shelf); set.Scope != inputScopeScoped || set.Files["Package.swift"] == "" ||
		set.Files["Package.resolved"] == "" {
		t.Fatalf("package inputs = %#v, %#v", set, shelf.Widened)
	}
	if set := inputSetOf(t, evidence, app); set.Scope != inputScopeScoped ||
		set.Files["App/App.xcodeproj/project.pbxproj"] == "" {
		t.Fatalf("app inputs = %#v, %#v", set, app.Widened)
	}
	if set := inputSetOf(t, evidence, other); set.Scope != inputScopeRepository || len(other.Widened) != 1 ||
		other.Widened[0].Code != "unresolved-dependency" || other.Widened[0].Specifier != "Telemetry" {
		t.Fatalf("other = %#v, %#v", set.Scope, other.Widened)
	}
}
