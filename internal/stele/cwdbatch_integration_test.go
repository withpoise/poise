package stele

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// @verifies scn.testrunners.429e5870a427.integration
func TestVitestCwdBatchRunsSeveralFiles(t *testing.T) { realCwdBatch(t, vitestRunner) }

// @verifies scn.testrunners.2c77f0628ffc.integration
func TestJestCwdBatchRunsSeveralFiles(t *testing.T) { realCwdBatch(t, jestRunner) }

func realCwdBatch(t *testing.T, runner string) {
	t.Helper()
	modules := runnerNodeModules(t)
	root := fixtureRoot(t)
	if err := os.Symlink(modules, filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	command := []string{filepath.Join(modules, ".bin", runner)}
	imports := ""
	if runner == vitestRunner {
		command = append(command, "run")
		imports = `import {it,expect} from "vitest";` + "\n"
	}
	if runner == jestRunner {
		command = append(command, "--runInBand")
	}
	prefix, _ := json.Marshal(command)
	writeFixture(t, root, "package.json", `{"name":"cwd-tests","jest":{"transform":{}}}`)
	writeFixture(t, root, "stele.config.json", fmt.Sprintf(
		`{"runners":[{"runner":%q,"match":["*.test.ts"],"batch":"cwd","cwd":"root","command":%s}]}`, runner, prefix))
	writeFixture(t, root, "a.test.ts", imports+`it("same",()=>expect(1).toBe(1));`)
	writeFixture(t, root, "b.test.ts", imports+`it("same",()=>expect(1).toBe(2));`)
	processes := countBatchProcesses(t)
	executions := runBatched(root, selectedGroup("b.test.ts", "same"), selectedGroup("a.test.ts", "same"))
	if *processes != 1 {
		t.Fatalf("%d processes, want one", *processes)
	}
	assertCwdExecutions(t, executions, map[testGroupKey]string{
		{Path: "a.test.ts", Selector: "same"}: "passed:",
		{Path: "b.test.ts", Selector: "same"}: "failed:test-process-failed",
	})
}

func assertCwdExecutions(t *testing.T, executions []TestExecution, want map[testGroupKey]string) {
	t.Helper()
	got := map[testGroupKey]string{}
	for _, execution := range executions {
		got[testGroupKey{Path: execution.Path, Selector: pointerValue(execution.Selector)}] =
			execution.Outcome + ":" + pointerValue(execution.Reason)
	}
	if !reflect.DeepEqual(got, want) || len(executions) != len(want) {
		t.Fatalf("executions = %#v, want %#v", executions, want)
	}
}

// @verifies scn.execution.cecc5bcea368.integration
func TestCwdUnionFilterRecordsOnlySelectedPairs(t *testing.T) {
	modules := runnerNodeModules(t)
	root := fixtureRoot(t)
	if err := os.Symlink(modules, filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	prefix, _ := json.Marshal([]string{filepath.Join(modules, ".bin", "vitest"), "run"})
	writeFixture(t, root, "stele.config.json", fmt.Sprintf(
		`{"runners":[{"runner":"vitest","match":["*.test.ts"],"batch":"cwd","cwd":"root","command":%s}]}`, prefix))
	writeFixture(t, root, "a.test.ts", `import {it} from "vitest";it("selectedA",()=>{});`)
	writeFixture(t, root, "b.test.ts", `import {it} from "vitest";import {writeFileSync} from "node:fs";
  it("selectedB",()=>{});it("selectedA",()=>{writeFileSync("extra-ran","yes");throw Error("extra");});`)
	executions := runBatched(root, selectedGroup("a.test.ts", "selectedA"), selectedGroup("b.test.ts", "selectedB"))
	if !fileExists(filepath.Join(root, "extra-ran")) {
		t.Fatal("union filter did not execute extra test")
	}
	assertCwdExecutions(t, executions, map[testGroupKey]string{
		{Path: "a.test.ts", Selector: "selectedA"}: "passed:",
		{Path: "b.test.ts", Selector: "selectedB"}: "passed:",
	})
}

// @verifies scn.testrunners.c122eff46e2e.unit
func TestPlaywrightCwdBatchRunsSeveralFiles(t *testing.T) {
	root, groups := playwrightCwdFixture(t, false)
	processes := countBatchProcesses(t)
	executions := runBatched(root, groups...)
	if *processes != 1 {
		t.Fatalf("%d processes, want one", *processes)
	}
	assertCwdExecutions(t, executions, map[testGroupKey]string{
		{Path: "a.spec.ts", Selector: "same"}: "passed:",
		{Path: "b.spec.ts", Selector: "same"}: "failed:test-process-failed",
	})
	for _, execution := range executions {
		wantAttachments := []TestAttachment{{Name: execution.Path, Path: execution.Path + ".png"}}
		if !slices.Equal(execution.Attachments, wantAttachments) {
			t.Fatalf("%s attachments = %#v", execution.Path, execution.Attachments)
		}
	}
	lines := strings.Split(strings.TrimSpace(readFile(t, filepath.Join(root, "invocations.jsonl"))), "\n")
	if len(lines) != 1 {
		t.Fatalf("invocations = %q", lines)
	}
	var args []string
	if err := json.Unmarshal([]byte(lines[0]), &args); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"a.spec.ts", "b.spec.ts"} {
		if !slices.Contains(args, playwrightFilePattern(filepath.Join(root, path))) {
			t.Fatalf("arguments = %q", args)
		}
	}
}

func playwrightCwdFixture(t *testing.T, installed bool) (string, []testGroup) {
	t.Helper()
	root := fixtureRoot(t)
	command := []string{"node", filepath.Join(root, "runner.mjs")}
	if installed {
		command = []string{os.Getenv("STELE_PLAYWRIGHT_BIN"), "test"}
		if command[0] == "" {
			t.Skip("set STELE_PLAYWRIGHT_BIN to exercise real multi-file Playwright")
		}
	}
	prefix, _ := json.Marshal(command)
	writeFixture(t, root, "stele.config.json", fmt.Sprintf(
		`{"runners":[{"runner":"playwright","match":["*.spec.ts"],"batch":"cwd","cwd":"root","command":%s}]}`, prefix))
	writeFixture(t, root, "playwright.config.ts", `export default {testDir:".",testMatch:"*.spec.ts"};`)
	writeFixture(t, root, "a.spec.ts", `import {test,expect} from "@playwright/test";
 test("same",async()=>{expect(1).toBe(1)});`)
	writeFixture(t, root, "b.spec.ts", `import {test,expect} from "@playwright/test";
 test("same",async()=>{expect(1).toBe(2)});`)
	writeFixture(t, root, "runner.mjs", `import {appendFileSync,writeFileSync} from "node:fs";
  const files=JSON.parse(process.env.STELE_TEST_FILES);
  appendFileSync("invocations.jsonl",JSON.stringify(process.argv.slice(2))+"\n");
  if(files.includes("crash.spec.ts"))process.exit(3);
  const suites=files.map((file)=>({file,specs:[{title:"same",tests:[{status:file==="a.spec.ts"?"expected":"unexpected",
   results:[{attachments:[{name:file,path:process.cwd()+"/"+file+".png"}]}]}]}]}));
  writeFileSync(process.env.PLAYWRIGHT_JSON_OUTPUT_FILE,JSON.stringify({config:{rootDir:process.cwd()},suites}));
  process.exit(1);`)
	return root, []testGroup{selectedGroup("a.spec.ts", "same"), selectedGroup("b.spec.ts", "same")}
}

func TestPlaywrightCwdBatchWithInstalledPlaywright(t *testing.T) {
	root, groups := playwrightCwdFixture(t, true)
	processes := countBatchProcesses(t)
	executions := runBatched(root, groups...)
	if *processes != 1 {
		t.Fatalf("%d processes", *processes)
	}
	assertCwdExecutions(t, executions, map[testGroupKey]string{
		{Path: "a.spec.ts", Selector: "same"}: "passed:",
		{Path: "b.spec.ts", Selector: "same"}: "failed:test-process-failed",
	})
}

// @verifies scn.testrunners.f3625785bf9f.unit
func TestCwdBatchDefaultsAndWorkerDeterminism(t *testing.T) {
	root, groups := playwrightCwdFixture(t, false)
	var previous []byte
	for _, jobs := range []int{1, 4} {
		executions, incomplete := executeCancellableGroups(
			notCancellable, root, groups, "digest", silentProgress{}, ParsedSpecs{}, jobs)
		if len(incomplete) != 0 {
			t.Fatal(incomplete)
		}
		encoded, _ := json.Marshal(executions)
		if previous != nil && !slices.Equal(previous, encoded) {
			t.Fatalf("jobs changed evidence: %s / %s", previous, encoded)
		}
		previous = encoded
	}
	// Entry-level exclusivity applies even when the evidence is unit level.
	config := readFile(t, filepath.Join(root, "stele.config.json"))
	exclusiveConfig := strings.Replace(config, `"batch":"cwd"`, `"batch":"cwd","exclusive":true`, 1)
	writeFixture(t, root, "stele.config.json", exclusiveConfig)
	for i := range groups {
		groups[i].EvidenceIDs = []string{"scn.demo.aaaaaaaaaaaa.unit"}
	}
	if !planTestBatches(root, groups).batches[0].exclusive {
		t.Fatal("entry exclusivity lost")
	}
	// Removing the option restores separate invocations and the file labels.
	writeFixture(t, root, "stele.config.json", strings.Replace(config, `"batch":"cwd",`, "", 1))
	plan := planTestBatches(root, groups)
	if len(plan.batches) != 2 || plan.batches[0].label() != "a.spec.ts" || plan.batches[1].label() != "b.spec.ts" {
		t.Fatalf("default plan = %#v", plan)
	}
	for _, batch := range plan.batches {
		cmd := batch.command()
		if !slices.Contains(cmd.Env, "STELE_TEST_FILE="+batch.path) || len(batch.files) != 0 ||
			!slices.Contains(cmd.Args, playwrightFilePattern(batch.file)) {
			t.Fatal(cmd)
		}
	}
}

func TestCwdBatchCrashIsIsolatedFromOtherEntries(t *testing.T) {
	root, groups := playwrightCwdFixture(t, false)
	command, _ := json.Marshal([]string{"node", filepath.Join(root, "runner.mjs")})
	writeFixture(t, root, "stele.config.json", fmt.Sprintf(`{"runners":[
  {"runner":"playwright","match":["crash*.ts"],"batch":"cwd","cwd":"root","command":%s},
  {"runner":"playwright","match":["*.spec.ts"],"batch":"cwd","cwd":"root","command":%s}]}`, command, command))
	groups = append(groups, selectedGroup("crash.spec.ts", "same"))
	executions, incomplete := executeCancellableGroups(
		notCancellable, root, groups, "", silentProgress{}, ParsedSpecs{}, 3)
	assertCwdExecutions(t, executions, map[testGroupKey]string{
		{Path: "a.spec.ts", Selector: "same"}:     "passed:",
		{Path: "b.spec.ts", Selector: "same"}:     "failed:test-process-failed",
		{Path: "crash.spec.ts", Selector: "same"}: "failed:test-process-failed",
	})
	if len(incomplete) != 1 || !strings.Contains(incomplete[0].label, "runners[0]") || incomplete[0].unreported != 1 {
		t.Fatalf("incomplete = %#v", incomplete)
	}
}
