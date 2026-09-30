package stele

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// runnerNodeModules is the repository's node_modules, which holds the
// pinned Vitest and Jest that the runner fixtures execute.
func runnerNodeModules(t *testing.T) string {
	t.Helper()
	modules, err := filepath.Abs(filepath.Join("..", "..", "node_modules"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"vitest", "jest"} {
		if !fileExists(filepath.Join(modules, ".bin", tool)) {
			t.Fatalf("%s is not installed; run npm ci first", tool)
		}
	}
	return modules
}

// runnerProject is a consumer project whose node_modules links to the
// repository's, with a stele.config.json holding the given runners.
func runnerProject(t *testing.T, runners string, identities ...string) string {
	t.Helper()
	modules := runnerNodeModules(t)
	root := fixtureRoot(t)
	if err := os.Symlink(modules, filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "stele.config.json", `{"schemaVersion":1,"adapter":"openspec","change":"example",`+
		`"runners":`+runners+`}`)
	writeFixture(t, root, "openspec/changes/example/specs/demo/spec.md", crashSpec(identities...))
	return root
}

// runnerOutcomes runs the change's tests and returns each execution's
// outcome by selector, with the evidence.
func runnerOutcomes(t *testing.T, root string, wantCode int) (map[string]string, Evidence, string) {
	t.Helper()
	code, stdout, stderr := runCommand(t, "test", "--root", root, "--change", "example", "--color", "never",
		"--evidence-file", "out/evidence.json")
	if code != wantCode {
		t.Fatalf("exit code = %d, want %d\n%s\n%s", code, wantCode, stdout, stderr)
	}
	var evidence Evidence
	if !readJSON(filepath.Join(root, "out", "evidence.json"), &evidence) {
		t.Fatal("no evidence")
	}
	outcomes := map[string]string{}
	for _, execution := range evidence.Executions {
		outcomes[pointerValue(execution.Selector)] = execution.Outcome + ":" + pointerValue(execution.Reason)
	}
	return outcomes, evidence, stdout + stderr
}

func wantOutcomes(t *testing.T, got, want map[string]string) {
	t.Helper()
	for selector, outcome := range want {
		if got[selector] != outcome {
			t.Errorf("%s = %q, want %q (all: %v)", selector, got[selector], outcome, got)
		}
	}
}

// @verifies scn.testrunners.8e82f90ad770.integration
func TestVitestBatchRunsExactTests(t *testing.T) {
	identities := []string{
		scenarioIdentity(1), scenarioIdentity(2), scenarioIdentity(3), scenarioIdentity(4),
		scenarioIdentity(5),
	}
	modules := runnerNodeModules(t)
	root := runnerProject(t, `[{"runner":"vitest","match":["packages/**/*.test.{ts,tsx}"],`+
		`"command":["`+filepath.Join(modules, ".bin", "vitest")+`","run"]}]`, identities...)
	writeFixture(t, root, "packages/cart/package.json", `{"name":"cart","type":"module"}`)
	writeFixture(t, root, "packages/cart/src/cart.test.ts", "import { describe, expect, it } from \"vitest\";\n"+
		"describe(\"Cart\", () => {\n"+
		"  // @verifies "+identities[0]+"\n  it(\"adds an item\", () => { expect(1).toBe(1); });\n"+
		"  // @verifies "+identities[1]+"\n  it(\"fails\", () => { expect(1).toBe(2); });\n"+
		"});\n"+
		"// @verifies "+identities[2]+"\nit(\"skips\", { skip: true }, () => {});\n"+
		"if (process.env.STELE_NEVER_SET) {\n  // @verifies "+identities[3]+"\n  it(\"hidden\", () => {});\n}\n"+
		"// @verifies "+identities[4]+"\ndescribe(\"Totals\", () => {\n"+
		"  it(\"sums\", () => { expect(2).toBe(2); });\n  it.skip(\"rounds\", () => {});\n});\n")
	processes := countBatchProcesses(t)
	outcomes, _, _ := runnerOutcomes(t, root, 1)
	if *processes != 1 {
		t.Fatalf("started %d processes, want one Vitest batch", *processes)
	}
	wantOutcomes(t, outcomes, map[string]string{
		"Cart adds an item": "passed:",
		"Cart fails":        "failed:test-process-failed",
		"skips":             "failed:test-skipped",
		"hidden":            "failed:test-not-executed",
		"Totals":            "passed:",
	})
}

// @verifies scn.testrunners.2eeaa8c95cda.integration
func TestVitestRunsTSXTests(t *testing.T) {
	identities := []string{scenarioIdentity(1)}
	modules := runnerNodeModules(t)
	root := runnerProject(t, `[{"runner":"vitest","match":["apps/**/*.test.tsx"],`+
		`"command":["`+filepath.Join(modules, ".bin", "vitest")+`","run"]}]`, identities...)
	writeFixture(t, root, "apps/web/package.json", `{"name":"web","type":"module"}`)
	writeFixture(t, root, "apps/web/vitest.config.ts", "export default {};\n")
	writeFixture(t, root, "apps/web/src/badge.test.tsx", "/** @jsxRuntime classic */\n/** @jsx h */\n"+
		"import { expect, it } from \"vitest\";\n"+
		"function h(tag: string, _props: unknown, ...children: unknown[]) { return { tag, children }; }\n"+
		"// @verifies "+identities[0]+"\n"+
		"it(\"renders the badge\", () => {\n"+
		"  const badge = <span>new</span> as unknown as { tag: string };\n"+
		"  expect(badge.tag).toBe(\"span\");\n});\n")
	outcomes, _, _ := runnerOutcomes(t, root, 0)
	wantOutcomes(t, outcomes, map[string]string{"renders the badge": "passed:"})
}

// @verifies scn.testrunners.7f8f957a31af.integration
func TestVitestFileThatCannotLoadIsIncomplete(t *testing.T) {
	identities := []string{scenarioIdentity(1), scenarioIdentity(2)}
	modules := runnerNodeModules(t)
	root := runnerProject(t, `[{"runner":"vitest","match":["packages/**/*.test.ts"],`+
		`"command":["`+filepath.Join(modules, ".bin", "vitest")+`","run"]}]`, identities...)
	writeFixture(t, root, "packages/cart/package.json", `{"name":"cart","type":"module"}`)
	writeFixture(t, root, "packages/cart/src/broken.test.ts", "import { it } from \"vitest\";\n"+
		"// @verifies "+identities[0]+"\nit(\"first\", () => {});\n"+
		"// @verifies "+identities[1]+"\nit(\"second\", () => {});\n"+
		"throw new Error(\"cannot load\");\n")
	outcomes, _, output := runnerOutcomes(t, root, 1)
	wantOutcomes(t, outcomes, map[string]string{
		"first": "failed:test-process-failed", "second": "failed:test-process-failed",
	})
	if !strings.Contains(output, "INCOMPLETE packages/cart/src/broken.test.ts did not complete") {
		t.Fatalf("the batch was not reported as incomplete:\n%s", output)
	}
}

// playwrightProject writes a consumer project whose Playwright journeys the
// given command runs.
func playwrightProject(t *testing.T, command string) (string, []string) {
	t.Helper()
	identities := []string{
		scenarioIdentity(1), scenarioIdentity(2), scenarioIdentity(3), scenarioIdentity(4),
		scenarioIdentity(5),
	}
	root := runnerProject(t, `[{"runner":"playwright","match":["e2e/**/*.spec.ts"],"command":`+command+`}]`,
		identities...)
	writeFixture(t, root, "e2e/package.json", `{"name":"e2e","type":"module"}`)
	writeFixture(t, root, "e2e/playwright.config.ts", "import { defineConfig } from \"@playwright/test\";\n"+
		"export default defineConfig({ testDir: \".\", projects: [{ name: \"alpha\" }, { name: \"beta\" }] });\n")
	writeFixture(t, root, "e2e/journeys/checkout.spec.ts", "import { expect, test } from \"@playwright/test\";\n"+
		"// @verifies "+identities[0]+"\n"+
		"test(\"pays\", async ({}, info) => {\n"+
		"  await info.attach(\"receipt\", { path: \"package.json\", contentType: \"application/json\" });\n"+
		"  await info.attach(\"note\", { body: \"not a file\", contentType: \"text/plain\" });\n"+
		"});\n"+
		"// @verifies "+identities[1]+"\ntest(\"declines\", async () => { expect(1).toBe(2); });\n"+
		"// @verifies "+identities[2]+"\ntest(\"refunds\", async () => { test.skip(); });\n"+
		"if (process.env.STELE_NEVER_SET) {\n  // @verifies "+identities[3]+"\n"+
		"  test(\"hidden\", async () => {});\n}\n"+
		"// @verifies "+identities[4]+"\n"+
		"test.describe(\"Wallet\", { tag: \"@smoke\" }, () => {\n"+
		"  test.describe(() => {\n    test(\"tops up @fast\", async () => {});\n  });\n});\n")
	return root, identities
}

// requirePlaywrightOutcomes runs the Playwright project and checks one batch
// and every outcome and attachment.
func requirePlaywrightOutcomes(t *testing.T, root string) {
	t.Helper()
	processes := countBatchProcesses(t)
	outcomes, evidence, _ := runnerOutcomes(t, root, 1)
	if *processes != 1 {
		t.Fatalf("started %d processes, want one Playwright batch", *processes)
	}
	wantOutcomes(t, outcomes, map[string]string{
		"pays":     "passed:",
		"declines": "failed:test-process-failed",
		"refunds":  "failed:test-skipped",
		"hidden":   "failed:test-not-executed",
		"Wallet":   "passed:",
	})
	for _, execution := range evidence.Executions {
		if pointerValue(execution.Selector) != "pays" {
			continue
		}
		if len(execution.Attachments) != 2 || execution.Attachments[0].Name != "receipt" ||
			!strings.HasPrefix(execution.Attachments[0].Path, "e2e/test-results/") ||
			execution.Attachments[0].ContentType != "application/json" ||
			execution.Attachments[0].Path == execution.Attachments[1].Path {
			t.Fatalf("attachments = %#v", execution.Attachments)
		}
	}
	if slices.ContainsFunc(evidence.Executions, func(execution TestExecution) bool {
		return execution.Outcome == "passed" && pointerValue(execution.Selector) != "pays" &&
			len(execution.Attachments) > 0
	}) {
		t.Fatalf("attachments were recorded for passing tests that attached nothing: %#v", evidence.Executions)
	}
}

// fakePlaywright is a stand-in for `playwright test` that records its
// arguments and working directory and writes the report that Playwright 1.63
// wrote for the same journeys, captured in testdata with the project root
// replaced by ROOT.
const fakePlaywright = `import { copyFileSync, writeFileSync } from "node:fs";
const [captured, record] = process.argv.slice(2, 4);
writeFileSync(record, JSON.stringify({ args: process.argv.slice(4), cwd: process.cwd() }));
copyFileSync(captured, process.env.PLAYWRIGHT_JSON_OUTPUT_FILE);
process.exit(1);
`

// The Stele repository must not depend on Playwright, so the batch runs a
// stand-in that replays a report captured from Playwright 1.63. Set
// STELE_PLAYWRIGHT_BIN to a playwright executable to run the same journeys
// with the real runner.
//
// @verifies scn.testrunners.0d3f2710fdfd.unit
func TestPlaywrightBatchRunsExactTests(t *testing.T) {
	scratch := fixtureRoot(t)
	root, _ := playwrightProject(t, `["node","`+filepath.Join(scratch, "playwright.mjs")+`","`+
		filepath.Join(scratch, "captured.json")+`","`+filepath.Join(scratch, "record.json")+`"]`)
	writeFixture(t, scratch, "playwright.mjs", fakePlaywright)
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, scratch, "captured.json", strings.ReplaceAll(
		readFile(t, filepath.Join("testdata", "playwright-1.63-report.json")), "ROOT", resolved))
	requirePlaywrightOutcomes(t, root)

	var record struct {
		Args []string `json:"args"`
		Cwd  string   `json:"cwd"`
	}
	if !readJSON(filepath.Join(scratch, "record.json"), &record) {
		t.Fatal("the stand-in did not run")
	}
	file := filepath.Join(root, "e2e", "journeys", "checkout.spec.ts")
	want := []string{
		playwrightFilePattern(file), "--grep",
		`(?:^| )(?:Wallet|declines|hidden|pays|refunds)(?: |$)`, "--reporter=json",
	}
	if !slices.Equal(record.Args, want) || record.Cwd != filepath.Join(resolved, "e2e") {
		t.Fatalf("playwright ran with %q in %s, want %q", record.Args, record.Cwd, want)
	}
}

func TestPlaywrightBatchRunsWithInstalledPlaywright(t *testing.T) {
	playwright := os.Getenv("STELE_PLAYWRIGHT_BIN")
	if playwright == "" {
		t.Skip("set STELE_PLAYWRIGHT_BIN to a playwright executable to run real Playwright batches")
	}
	root, _ := playwrightProject(t, `["`+playwright+`","test"]`)
	requirePlaywrightOutcomes(t, root)
}

// jestProject is a consumer project with one Jest package whose tests are
// JavaScript-compatible TypeScript files, so Jest runs them without a
// transformer.
func jestProject(t *testing.T, identities ...string) string {
	t.Helper()
	modules := runnerNodeModules(t)
	root := runnerProject(t, `[{"runner":"jest","match":["apps/**/*.test.{ts,tsx}"],`+
		`"command":["`+filepath.Join(modules, ".bin", "jest")+`"]}]`, identities...)
	writeFixture(t, root, "apps/mobile/package.json", `{"name":"mobile","jest":{"transform":{}}}`)
	return root
}

// @verifies scn.testrunners.1a4a2a9243f5.integration
func TestJestBatchRunsExactTests(t *testing.T) {
	identities := []string{
		scenarioIdentity(1), scenarioIdentity(2), scenarioIdentity(3), scenarioIdentity(4),
		scenarioIdentity(5),
	}
	root := jestProject(t, identities...)
	writeFixture(t, root, "apps/mobile/src/contract.test.ts", "describe(\"the resident's contract\", () => {\n"+
		"  // @verifies "+identities[0]+"\n  it(\"shows the rent\", () => { expect(1).toBe(1); });\n"+
		"  // @verifies "+identities[1]+"\n  it(\"fails\", () => { expect(1).toBe(2); });\n"+
		"});\n"+
		"if (process.env.STELE_NEVER_SET) {\n  // @verifies "+identities[2]+"\n  it(\"skips\", () => {});\n}\n"+
		"it.skip(\"skips\", () => {});\n"+
		"if (process.env.STELE_NEVER_SET) {\n  // @verifies "+identities[3]+"\n  it(\"hidden\", () => {});\n}\n"+
		"// @verifies "+identities[4]+"\ndescribe(\"Totals\", () => {\n"+
		"  it(\"sums\", () => { expect(2).toBe(2); });\n  it.todo(\"rounds\");\n});\n")
	processes := countBatchProcesses(t)
	outcomes, _, _ := runnerOutcomes(t, root, 1)
	if *processes != 1 {
		t.Fatalf("started %d processes, want one Jest batch", *processes)
	}
	wantOutcomes(t, outcomes, map[string]string{
		"the resident's contract shows the rent": "passed:",
		"the resident's contract fails":          "failed:test-process-failed",
		"skips":                                  "failed:test-skipped",
		"hidden":                                 "failed:test-not-executed",
		"Totals":                                 "passed:",
	})
}

// @verifies scn.testrunners.88d817ac5249.integration
func TestJestFileThatCannotRunIsIncomplete(t *testing.T) {
	identities := []string{scenarioIdentity(1)}
	root := jestProject(t, identities...)
	writeFixture(t, root, "apps/mobile/src/broken.test.ts", "// @verifies "+identities[0]+
		"\nit(\"first\", () => {});\nthrow new Error(\"cannot load\");\n")
	outcomes, _, output := runnerOutcomes(t, root, 1)
	wantOutcomes(t, outcomes, map[string]string{"first": "failed:test-process-failed"})
	if !strings.Contains(output, "INCOMPLETE apps/mobile/src/broken.test.ts did not complete") {
		t.Fatalf("the batch was not reported as incomplete:\n%s", output)
	}
}

// fakePlaywrightWithFiles replays a captured report like fakePlaywright and
// writes every attachment file the report names, as Playwright would.
const fakePlaywrightWithFiles = `import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";
const [captured] = process.argv.slice(2, 3);
const report = readFileSync(captured, "utf8");
for (const match of report.matchAll(/"path": "([^"]+)"/g)) {
  mkdirSync(dirname(match[1]), { recursive: true });
  writeFileSync(match[1], "bytes of " + match[1].split("/").pop());
}
copyFileSync(captured, process.env.PLAYWRIGHT_JSON_OUTPUT_FILE);
process.exit(1);
`

// @verifies scn.artifactstorage.921f3c137f31.integration
func TestPlaywrightAttachmentDigestsNeedArtifactStorage(t *testing.T) {
	run := func(storage bool) (map[string]string, []TestAttachment) {
		scratch := fixtureRoot(t)
		root, _ := playwrightProject(t, `["node","`+filepath.Join(scratch, "playwright.mjs")+`","`+
			filepath.Join(scratch, "captured.json")+`"]`)
		writeFixture(t, scratch, "playwright.mjs", fakePlaywrightWithFiles)
		resolved, err := filepath.EvalSymlinks(root)
		if err != nil {
			t.Fatal(err)
		}
		report := strings.NewReplacer(`"name": "receipt",`, `"name": "video",`,
			`"contentType": "application/json",`, `"contentType": "video/webm",`,
			"receipt-7030d0b2f71b999ff89a343de08c414af32fc93a.json", "video.webm", "ROOT", resolved,
		).Replace(readFile(t, filepath.Join("testdata", "playwright-1.63-report.json")))
		writeFixture(t, scratch, "captured.json", report)
		if storage {
			config := readTestFile(t, root, "stele.config.json")
			writeFixture(t, root, "stele.config.json", strings.TrimSuffix(config, "}")+
				`,"artifactStorage":{"type":"s3","region":"eu-west-1","bucket":"stele-artifacts","upload":"manual"}}`)
		}
		outcomes, evidence, _ := runnerOutcomes(t, root, 1)
		for _, execution := range evidence.Executions {
			if pointerValue(execution.Selector) == "pays" {
				return outcomes, execution.Attachments
			}
		}
		t.Fatal("no pays execution")
		return nil, nil
	}
	withStorage, digested := run(true)
	withoutStorage, plain := run(false)
	if !reflect.DeepEqual(withStorage, withoutStorage) {
		t.Fatalf("outcomes differ: %v, %v", withStorage, withoutStorage)
	}
	video := digested[0]
	content := "bytes of video.webm"
	if video.Name != "video" || video.ContentType != "video/webm" || !strings.HasSuffix(video.Path, "/video.webm") ||
		video.Digest != uiContentDigest([]byte(content)) || video.Bytes != int64(len(content)) || video.Remote != nil {
		t.Fatalf("digested attachment = %#v", video)
	}
	for _, attachment := range plain {
		if attachment.Digest != "" || attachment.Bytes != 0 {
			t.Fatalf("attachment without storage = %#v", attachment)
		}
	}
	if len(plain) != len(digested) || plain[0].Path != video.Path {
		t.Fatalf("attachments = %#v, %#v", plain, digested)
	}
}
