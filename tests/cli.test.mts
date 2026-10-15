import assert from "node:assert/strict";
import { spawn, spawnSync, type ChildProcessWithoutNullStreams, type SpawnSyncReturns } from "node:child_process";
import { createHash, createPrivateKey, createPublicKey, sign, type KeyObject } from "node:crypto";
import { promises as fs } from "node:fs";
import { createServer, request as httpRequest, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import type { AddressInfo } from "node:net";
import os from "node:os";
import path from "node:path";
import readline from "node:readline";
import { pathToFileURL } from "node:url";
import test, { type TestContext } from "node:test";

interface VerificationReport {
  readonly schemaVersion: string;
  readonly verdict: string;
  readonly linkage: string;
  readonly stages: {
    readonly execution: Readonly<Record<string, unknown>>;
  };
}

const ROOT: string = path.resolve(import.meta.dirname, "..");

// Git exports GIT_DIR, GIT_INDEX_FILE, and others to its hooks, pointing at the
// repository being committed to. Every process these tests start inherits this
// environment, so without them Git in a fixture project never reaches it.
for (const name of Object.keys(process.env)) {
  if (name.startsWith("GIT_")) {
    Reflect.deleteProperty(process.env, name);
  }
}

// The environment of every binary these tests start, without GitHub Actions,
// so the output is the same locally and in CI, and failing fixtures print no
// annotations into this repository's job log and add no summary to its step
// summary.
function testEnvironment(): NodeJS.ProcessEnv {
  const environment: NodeJS.ProcessEnv = { ...process.env };
  delete environment.GITHUB_ACTIONS;
  delete environment.GITHUB_WORKSPACE;
  delete environment.GITHUB_STEP_SUMMARY;
  return environment;
}

function cli(args: readonly string[]): SpawnSyncReturns<string> {
  return spawnSync("dist/stele", args, { cwd: ROOT, encoding: "utf8", env: testEnvironment() });
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function isArray(value: unknown): value is unknown[] {
  return Array.isArray(value);
}

function parseVerificationReport(value: string): VerificationReport {
  const parsed: unknown = JSON.parse(value);
  assert.ok(isRecord(parsed));
  assert.ok(typeof parsed.schemaVersion === "string");
  assert.ok(typeof parsed.verdict === "string");
  assert.ok(isRecord(parsed.stages));
  assert.ok(isRecord(parsed.stages.execution));
  assert.ok(isRecord(parsed.verdicts));
  assert.ok(typeof parsed.verdicts.linkage === "string");
  return {
    schemaVersion: parsed.schemaVersion,
    verdict: parsed.verdict,
    linkage: parsed.verdicts.linkage,
    stages: { execution: parsed.stages.execution },
  };
}

interface ReviewSnapshot {
  readonly schemaVersion: number;
  readonly phase: string;
  readonly selection: { readonly scenarioId?: string };
  readonly digest: string;
  readonly scenarioIds: readonly string[];
}

function parseReviewSnapshot(value: string): ReviewSnapshot {
  const parsed: unknown = JSON.parse(value);
  assert.ok(isRecord(parsed));
  assert.equal(parsed.schemaVersion, 1);
  assert.ok(typeof parsed.phase === "string");
  assert.ok(isRecord(parsed.selection));
  assert.ok(typeof parsed.digest === "string");
  assert.ok(isRecord(parsed.implementation));
  assert.ok(isArray(parsed.implementation.specifications));
  const scenarioIds: string[] = [];
  for (const specification of parsed.implementation.specifications) {
    assert.ok(isRecord(specification) && isArray(specification.requirements));
    for (const requirement of specification.requirements) {
      assert.ok(isRecord(requirement) && isArray(requirement.scenarios));
      for (const scenario of requirement.scenarios) {
        assert.ok(isRecord(scenario) && typeof scenario.id === "string");
        scenarioIds.push(scenario.id);
      }
    }
  }
  const selection: ReviewSnapshot["selection"] = typeof parsed.selection.scenarioId === "string"
    ? { scenarioId: parsed.selection.scenarioId }
    : {};
  return { schemaVersion: 1, phase: parsed.phase, selection, digest: parsed.digest, scenarioIds };
}

async function passingFixture(context: TestContext): Promise<string> {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-pass-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const specRoot: string = path.join(root, "openspec/changes/example/specs/todo");
  await fs.mkdir(specRoot, { recursive: true });
  await fs.mkdir(path.join(root, "src"), { recursive: true });
  await fs.mkdir(path.join(root, "tests"), { recursive: true });
  await fs.writeFile(path.join(specRoot, "spec.md"), [
    "### Requirement: Add a todo",
    "Verification-ID: req.todo.0123456789ab",
    "#### Scenario: Save entered text",
    "Verification-ID: scn.todo.abcdef012345",
    "- **WHEN** a user enters a todo",
    "- **THEN** the todo is saved",
    "",
  ].join("\n"));
  await fs.writeFile(path.join(root, "src/todo.mts"), "// @" + "implements req.todo.0123456789ab\nexport function addTodo(text: string): { text: string } { return { text }; }\n");
  await fs.writeFile(path.join(root, "tests/todo.test.mts"), [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    'import { addTodo } from "../src/todo.mts";',
    "// @" + "verifies scn.todo.abcdef012345",
    'test("saves entered text", () => assert.equal(addTodo("ship").text, "ship"));',
    "",
  ].join("\n"));
  return root;
}

// @verifies scn.verify.5e9a130cd7b4.e2e
void test("exposes an executable verify command", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const result: SpawnSyncReturns<string> = cli([
    "verify",
    "--root",
    root,
    "--change",
    "example",
    "--json",
  ]);
  assert.equal(result.status, 0, result.stderr);
  const report: VerificationReport = parseVerificationReport(result.stdout);
  assert.equal(report.schemaVersion, "2.1");
  assert.equal(report.linkage, "pass");
  assert.equal(report.verdict, "incomplete");
});

// @verifies scn.reviewservice.efb2f357ed0c.e2e
void test("prints a focused canonical review snapshot", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const arguments_: readonly string[] = [
    "review", "--root", root, "--change", "example", "--scenario", "scn.todo.abcdef012345", "--json",
  ];
  const result: SpawnSyncReturns<string> = cli(arguments_);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stderr, "");
  assert.ok(result.stdout.endsWith("\n"));
  const snapshot: ReviewSnapshot = parseReviewSnapshot(result.stdout);
  assert.equal(snapshot.phase, "implementation");
  assert.equal(snapshot.selection.scenarioId, "scn.todo.abcdef012345");
  assert.match(snapshot.digest, /^sha256:[0-9a-f]{64}$/v);
  assert.deepEqual(snapshot.scenarioIds, ["scn.todo.abcdef012345"]);
  assert.equal(cli(arguments_).stdout, result.stdout);
  const written: SpawnSyncReturns<string> = cli([...arguments_, "--output-file", "artifacts/review.snapshot.json"]);
  assert.equal(written.status, 0, written.stderr);
  assert.equal(written.stdout, "");
  assert.equal(await fs.readFile(path.join(root, "artifacts/review.snapshot.json"), "utf8"), result.stdout);
});

// @verifies scn.reviewservice.9d4e8e9e51da.e2e
void test("rejects an invalid installed review selection", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  for (const [arguments_, message] of [
    [["--change", "example", "--path", path.join(root, "..", "outside.md")], /outside the project/v],
    [["--change", "example", "--scenario", "scn.other.abcdef012345"], /scn\.other\.abcdef012345.*0 matches/v],
    [["--specs", "--phase", "plan"], /plan review needs a change/v],
  ] as const) {
    const result: SpawnSyncReturns<string> = cli(["review", "--root", root, ...arguments_]);
    assert.equal(result.status, 2, result.stdout);
    assert.equal(result.stdout, "");
    assert.match(result.stderr, message);
  }
});

interface ProjectSnapshot {
  readonly digest: string;
  readonly capabilityIds: readonly string[];
  readonly changeIds: readonly string[];
}

function identifiers(value: unknown): readonly string[] {
  assert.ok(isArray(value));
  return value.map((item: unknown): string => {
    assert.ok(isRecord(item) && typeof item.id === "string");
    return item.id;
  });
}

function parseProjectSnapshot(value: string): ProjectSnapshot {
  const parsed: unknown = JSON.parse(value);
  assert.ok(isRecord(parsed));
  assert.equal(parsed.schemaVersion, 1);
  assert.ok(typeof parsed.digest === "string");
  return { digest: parsed.digest, capabilityIds: identifiers(parsed.capabilities), changeIds: identifiers(parsed.changes) };
}

async function projectFixture(context: TestContext): Promise<string> {
  const root: string = await passingFixture(context);
  await fs.mkdir(path.join(root, "openspec/specs/notes"), { recursive: true });
  await fs.writeFile(path.join(root, "openspec/specs/notes/spec.md"), [
    "# notes Specification",
    "",
    "## Purpose",
    "",
    "Keep notes.",
    "",
    "## Requirements",
    "",
    "### Requirement: Keep a note",
    "Verification-ID: req.notes.0123456789ab",
    "",
    "The system SHALL keep a note.",
    "",
    "#### Scenario: Keep entered text",
    "Verification-ID: scn.notes.abcdef012345",
    "",
    "- **WHEN** a user enters a note",
    "- **THEN** the note is kept",
    "",
  ].join("\n"));
  return root;
}

// @verifies scn.projectsnapshot.4974c307e285.e2e
void test("prints the canonical project snapshot", async (context: TestContext): Promise<void> => {
  const root: string = await projectFixture(context);
  const arguments_: readonly string[] = ["project", "--root", root, "--json"];
  const result: SpawnSyncReturns<string> = cli(arguments_);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stderr, "");
  const snapshot: ProjectSnapshot = parseProjectSnapshot(result.stdout);
  assert.match(snapshot.digest, /^sha256:[0-9a-f]{64}$/v);
  assert.deepEqual(snapshot.capabilityIds, ["notes"]);
  assert.deepEqual(snapshot.changeIds, ["example"]);
  assert.equal(cli(arguments_).stdout, result.stdout);
  const written: SpawnSyncReturns<string> = cli([...arguments_, "--output-file", "artifacts/project.json"]);
  assert.equal(written.status, 0, written.stderr);
  assert.equal(written.stdout, "");
  assert.equal(await fs.readFile(path.join(root, "artifacts/project.json"), "utf8"), result.stdout);
});

// @verifies scn.projectsnapshot.36a524100b37.e2e
void test("rejects an invalid project selection", async (context: TestContext): Promise<void> => {
  const root: string = await projectFixture(context);
  for (const [arguments_, message] of [
    [["--capability", "missing"], /"missing" is not a current capability/v],
    [["--outline", "--capability", "notes"], /--outline cannot be combined with --capability/v],
    [["--change", "example"], /does not accept --change/v],
  ] as const) {
    const result: SpawnSyncReturns<string> = cli(["project", "--root", root, ...arguments_]);
    assert.equal(result.status, 2, result.stdout);
    assert.equal(result.stdout, "");
    assert.match(result.stderr, message);
  }
});

// @verifies scn.verify.a2c7e48b610f.e2e
void test("returns stable failure exit codes", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-fail-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const specRoot: string = path.join(root, "openspec/changes/example/specs/example");
  await fs.mkdir(specRoot, { recursive: true });
  await fs.writeFile(path.join(specRoot, "spec.md"), "### Requirement: Missing identity\n#### Scenario: Missing too\n");
  const policyFailure: SpawnSyncReturns<string> = cli([
    "verify",
    "--root",
    root,
    "--change",
    "example",
    "--json",
  ]);
  const invocationFailure: SpawnSyncReturns<string> = cli(["unknown-command"]);
  assert.equal(policyFailure.status, 1);
  assert.equal(invocationFailure.status, 2);
});

// @verifies scn.verify.d6f8012b3ea5.e2e
void test("emits identical default JSON for identical inputs", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const args: readonly string[] = ["verify", "--root", root, "--change", "example", "--json"];
  const first: SpawnSyncReturns<string> = cli(args);
  const second: SpawnSyncReturns<string> = cli(args);
  assert.equal(first.status, 0, first.stderr);
  assert.equal(second.status, 0, second.stderr);
  assert.equal(first.stdout, second.stdout);
});

// @verifies scn.prsummary.b1e49f1433b5.e2e
void test("appends the pull request summary to the GitHub Actions step summary", async (
  context: TestContext,
): Promise<void> => {
  const root: string = await passingFixture(context);
  const step: string = path.join(root, "step-summary.md");
  await fs.writeFile(step, "earlier step\n");
  const args: readonly string[] = ["verify", "--root", root, "--change", "example"];
  const plain: SpawnSyncReturns<string> = cli([...args, "--summary-file", "summary.md"]);
  const inActions: SpawnSyncReturns<string> = spawnSync("dist/stele", args, {
    cwd: ROOT,
    encoding: "utf8",
    env: { ...testEnvironment(), GITHUB_ACTIONS: "true", GITHUB_STEP_SUMMARY: step },
  });
  assert.equal(plain.status, 0, plain.stderr);
  assert.equal(inActions.status, plain.status, inActions.stderr);
  assert.equal(inActions.stdout, plain.stdout);
  const summary: string = await fs.readFile(path.join(root, "summary.md"), "utf8");
  assert.match(summary, /^### Stele · change `example` · PASSED\n/v);
  assert.equal(await fs.readFile(step, "utf8"), `earlier step\n\n${summary}`);
});

// @verifies scn.verify.3a70c9d1ef24.e2e
void test("omits volatile metadata from the deterministic payload", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const result: SpawnSyncReturns<string> = cli([
    "verify",
    "--root",
    root,
    "--change",
    "example",
    "--json",
  ]);
  const report: VerificationReport = parseVerificationReport(result.stdout);
  assert.equal("generatedAt" in report, false);
  assert.equal("recordedAt" in report.stages.execution, false);
});

const OPENSPEC_CLI: string = path.join(ROOT, "node_modules/@fission-ai/openspec/bin/openspec.js");

async function writeProjectFile(root: string, relative: string, lines: readonly string[]): Promise<void> {
  const target: string = path.join(root, relative);
  await fs.mkdir(path.dirname(target), { recursive: true });
  await fs.writeFile(target, lines.join("\n"));
}

// @verifies scn.verificationscope.8b577e9712e7.e2e
void test("verifies current specifications after archiving", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-archive-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const change = "openspec/changes/todo-basics";
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "openspec/config.yaml", ["schema: spec-driven", ""]);
  await fs.mkdir(path.join(root, "openspec/specs"), { recursive: true });
  await writeProjectFile(root, `${change}/proposal.md`, [
    "## Why", "", "Users need to record todos before they can manage their work.", "",
    "## What Changes", "", "- Add a todo from entered text.", "",
  ]);
  await writeProjectFile(root, `${change}/tasks.md`, ["## 1. Work", "", "- [x] 1.1 Add todos", ""]);
  await writeProjectFile(root, `${change}/specs/todo/spec.md`, [
    "## Purpose", "", "Let users keep a small list of todos in the example application.", "",
    "## ADDED Requirements", "",
    "### Requirement: Add a todo", "Verification-ID: req.todo.0123456789ab", "",
    "The application SHALL add a todo from entered text.", "",
    "#### Scenario: Save entered text", "Verification-ID: scn.todo.abcdef012345", "",
    "- **WHEN** a user enters a todo", "- **THEN** the todo is saved", "",
  ]);
  await writeProjectFile(root, `${change}/linkage-plan.json`, [JSON.stringify({
    schemaVersion: 1,
    changeId: "todo-basics",
    requirements: { "req.todo.0123456789ab": "src/todo.mts#addTodo" },
    scenarios: { "scn.todo.abcdef012345": "tests/todo.test.mts#saves entered text" },
  }), ""]);
  await writeProjectFile(root, "src/todo.mts", [
    "// @" + "implements req.todo.0123456789ab",
    "export function addTodo(text: string): { text: string } { return { text }; }",
    "",
  ]);
  await writeProjectFile(root, "tests/todo.test.mts", [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    'import { addTodo } from "../src/todo.mts";',
    "// @" + "verifies scn.todo.abcdef012345.e2e",
    'void test("saves entered text", (): void => { assert.equal(addTodo("ship").text, "ship"); });',
    "",
  ]);

  const archived: SpawnSyncReturns<string> = spawnSync(
    "node",
    [OPENSPEC_CLI, "archive", "todo-basics", "--yes"],
    { cwd: root, encoding: "utf8", env: { ...testEnvironment(), OPENSPEC_TELEMETRY: "0" } },
  );
  assert.equal(archived.status, 0, archived.stdout + archived.stderr);

  const verified: SpawnSyncReturns<string> = cli(["verify", "--specs", "--root", root, "--json"]);
  assert.equal(verified.status, 0, verified.stdout);
  assert.equal(parseVerificationReport(verified.stdout).linkage, "pass");

  const validated: SpawnSyncReturns<string> = cli(["validate", "--specs", "--root", root]);
  assert.equal(validated.status, 0, validated.stdout + validated.stderr);
});

interface ScenarioEvidence {
  readonly outcome: string;
  readonly scenarios: readonly { readonly id: string; readonly outcome: string }[];
}

function parseScenarioEvidence(value: string): ScenarioEvidence {
  const parsed: unknown = JSON.parse(value);
  assert.ok(isRecord(parsed));
  assert.ok(typeof parsed.outcome === "string");
  const scenarios: unknown = parsed.scenarios;
  assert.ok(isUnknownArray(scenarios));
  return {
    outcome: parsed.outcome,
    scenarios: scenarios.map((entry: unknown): { id: string; outcome: string } => {
      assert.ok(isRecord(entry));
      assert.ok(typeof entry.id === "string");
      assert.ok(typeof entry.outcome === "string");
      return { id: entry.id, outcome: entry.outcome };
    }),
  };
}

function isUnknownArray(value: unknown): value is readonly unknown[] {
  return Array.isArray(value);
}

// @verifies scn.gosupport.2c88ed381429.e2e
// @verifies scn.execution.9cbf5cc6d03d.e2e
void test("runs TypeScript and Go scenario tests together", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-mixed-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "go.mod", ["module example.com/mixed", "", "go 1.22", ""]);
  await writeProjectFile(root, "openspec/changes/mixed/specs/mixed/spec.md", [
    "### Requirement: Mix languages", "Verification-ID: req.mixed.0123456789ab",
    "#### Scenario: TypeScript behavior", "Verification-ID: scn.mixed.111111111111",
    "#### Scenario: Go behavior", "Verification-ID: scn.mixed.222222222222",
    "",
  ]);
  await writeProjectFile(root, "openspec/changes/mixed/linkage-plan.json", [JSON.stringify({
    schemaVersion: 1,
    changeId: "mixed",
    requirements: { "req.mixed.0123456789ab": "internal/mixed/mixed.go#Double" },
    scenarios: {
      "scn.mixed.111111111111": "tests/mixed.test.mts#runs in node",
      "scn.mixed.222222222222": "internal/mixed/mixed_test.go#TestDouble",
    },
  }), ""]);
  await writeProjectFile(root, "internal/mixed/mixed.go", [
    "package mixed", "",
    "// @" + "implements req.mixed.0123456789ab",
    "func Double(value int) int { return value * 2 }", "",
  ]);
  await writeProjectFile(root, "internal/mixed/mixed_test.go", [
    "package mixed", "", 'import "testing"', "",
    "// @" + "verifies scn.mixed.222222222222.unit",
    "func TestDouble(t *testing.T) {",
    "\tif Double(2) != 4 {",
    '\t\tt.Fatal("double failed")',
    "\t}",
    "}", "",
  ]);
  await writeProjectFile(root, "tests/mixed.test.mts", [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    "// @" + "verifies scn.mixed.111111111111.unit",
    'void test("runs in node", (): void => { assert.equal(1 + 1, 2); });',
    "",
  ]);

  const tested: SpawnSyncReturns<string> = cli(["test", "--root", root, "--change", "mixed", "--json"]);
  assert.equal(tested.status, 0, tested.stdout + tested.stderr);
  const evidence: ScenarioEvidence = parseScenarioEvidence(tested.stdout);
  assert.equal(evidence.outcome, "passed");
  assert.deepEqual(evidence.scenarios, [
    { id: "scn.mixed.111111111111", outcome: "passed" },
    { id: "scn.mixed.222222222222", outcome: "passed" },
  ]);

  const verified: SpawnSyncReturns<string> = cli(["verify", "--root", root, "--change", "mixed", "--json"]);
  assert.equal(verified.status, 0, verified.stdout);
});

// @verifies scn.execution.08e266827f32.e2e
void test("keeps evidence current when unrelated files change", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-scoped-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "openspec/changes/cart/specs/cart/spec.md", [
    "### Requirement: Total a cart", "Verification-ID: req.cart.0123456789ab",
    "#### Scenario: Add the prices", "Verification-ID: scn.cart.111111111111",
    "",
  ]);
  await writeProjectFile(root, "openspec/changes/cart/linkage-plan.json", [JSON.stringify({
    schemaVersion: 1,
    changeId: "cart",
    requirements: { "req.cart.0123456789ab": "src/cart.mts#total" },
    scenarios: { "scn.cart.111111111111": "tests/cart.test.mts#adds the prices" },
  }), ""]);
  await writeProjectFile(root, "src/cart.mts", [
    'import { cents } from "./money.mts";',
    "// @" + "implements req.cart.0123456789ab",
    "export function total(prices: readonly number[]): number { return cents(prices.reduce((a, b) => a + b, 0)); }",
    "",
  ]);
  await writeProjectFile(root, "src/money.mts", ["export function cents(value: number): number { return value; }", ""]);
  await writeProjectFile(root, "src/orders.mts", ["export const orders: readonly string[] = [];", ""]);
  await writeProjectFile(root, "docs/guide.md", ["# Guide", ""]);
  await writeProjectFile(root, "tests/cart.test.mts", [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    'import { total } from "../src/cart.mts";',
    "// @" + "verifies scn.cart.111111111111.unit",
    'void test("adds the prices", (): void => { assert.equal(total([1, 2]), 3); });',
    "",
  ]);
  const tested: SpawnSyncReturns<string> = cli(["test", "--root", root, "--change", "cart"]);
  assert.equal(tested.status, 0, tested.stdout + tested.stderr);
  const execution = (): string => {
    const verified: SpawnSyncReturns<string> = cli(["verify", "--root", root, "--change", "cart", "--json"]);
    const status: unknown = parseVerificationReport(verified.stdout).stages.execution.status;
    assert.ok(typeof status === "string");
    return status;
  };
  assert.equal(execution(), "passed");

  await writeProjectFile(root, "src/orders.mts", ["export const orders: readonly string[] = ['one'];", ""]);
  await writeProjectFile(root, "docs/guide.md", ["# A changed guide", ""]);
  await writeProjectFile(root, "openspec/changes/cart/specs/cart/spec.md", [
    "### Requirement: Total a cart", "Verification-ID: req.cart.0123456789ab",
    "#### Scenario: Add the prices", "Verification-ID: scn.cart.111111111111",
    "- **WHEN** a shopper adds prices", "",
  ]);
  assert.equal(execution(), "passed");

  await writeProjectFile(root, "src/money.mts", ["export function cents(value: number): number { return value * 1; }", ""]);
  assert.equal(execution(), "stale");
  const human: SpawnSyncReturns<string> = cli(["verify", "--root", root, "--change", "cart", "--color", "never"]);
  assert.match(human.stdout, /stale: src\/money\.mts changed; run again/v);
});

// @verifies scn.execution.31edcff8dabc.e2e
void test("keeps current passing results and runs the rest", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-keep-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "openspec/changes/cart/specs/cart/spec.md", [
    "### Requirement: Total a cart", "Verification-ID: req.cart.0123456789ab",
    "#### Scenario: Add the prices", "Verification-ID: scn.cart.111111111111",
    "#### Scenario: Round the total", "Verification-ID: scn.cart.222222222222",
    "",
  ]);
  await writeProjectFile(root, "src/cart.mts", [
    "// @" + "implements req.cart.0123456789ab",
    "export function total(prices: readonly number[]): number { return prices.reduce((a, b) => a + b, 0); }",
    "",
  ]);
  await writeProjectFile(root, "src/round.mts", ["export function round(value: number): number { return value; }", ""]);
  // Each test appends its name to runs.txt, so the journey sees which tests ran.
  const counted = (name: string, anchor: string, imports: string): string[] => [
    'import fs from "node:fs";',
    'import test from "node:test";',
    imports,
    "// @" + "verifies " + anchor,
    `void test("${name}", (): void => { fs.appendFileSync("runs.txt", "${name}\\n"); });`,
    "",
  ];
  await writeProjectFile(root, "tests/add.test.mts",
    counted("adds", "scn.cart.111111111111.unit", 'import { total } from "../src/cart.mts"; void total;'));
  await writeProjectFile(root, "tests/round.test.mts",
    counted("rounds", "scn.cart.222222222222.unit", 'import { round } from "../src/round.mts"; void round;'));
  const runs = async (): Promise<string[]> => {
    const content: string = await fs.readFile(path.join(root, "runs.txt"), "utf8").catch((): string => "");
    await fs.rm(path.join(root, "runs.txt"), { force: true });
    return content.split("\n").filter((line: string): boolean => line !== "").sort();
  };
  const first: SpawnSyncReturns<string> = cli(["test", "--root", root, "--change", "cart"]);
  assert.equal(first.status, 0, first.stdout + first.stderr);
  assert.deepEqual(await runs(), ["adds", "rounds"]);

  await writeProjectFile(root, "src/round.mts", ["export function round(value: number): number { return Math.round(value); }", ""]);
  const second: SpawnSyncReturns<string> = cli(["test", "--root", root, "--change", "cart", "--color", "never"]);
  assert.equal(second.status, 0, second.stdout + second.stderr);
  assert.deepEqual(await runs(), ["rounds"]);
  assert.match(second.stdout, /2\/2 passed · 1 kept/v);
  const verified: SpawnSyncReturns<string> = cli(["verify", "--root", root, "--change", "cart", "--json"]);
  assert.equal(parseVerificationReport(verified.stdout).stages.execution.status, "passed");
});

// @verifies scn.ids.83b2e0efd623.e2e
void test("inserts and checks verification IDs", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-ids-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const specPath: string = path.join(root, "openspec/changes/draft/specs/todo/spec.md");
  await fs.mkdir(path.dirname(specPath), { recursive: true });
  await fs.writeFile(specPath, [
    "## ADDED Requirements",
    "",
    "### Requirement: Add a todo",
    "The application SHALL add a todo.",
    "",
    "#### Scenario: Save entered text",
    "- **WHEN** a user enters a todo",
    "- **THEN** the todo is saved",
    "",
  ].join("\n"));
  const scope: readonly string[] = ["--root", root, "--change", "draft"];

  const missing: SpawnSyncReturns<string> = cli(["ids", ...scope, "--check"]);
  assert.equal(missing.status, 1, missing.stderr);
  assert.match(missing.stdout, /2 headings lack a Verification-ID/v);

  const inserted: SpawnSyncReturns<string> = cli(["ids", ...scope]);
  assert.equal(inserted.status, 0, inserted.stderr);
  const content: string = await fs.readFile(specPath, "utf8");
  assert.match(content, /^<!-{2} stele: spec v2 -->\n/v);
  assert.match(content, /### Requirement: Add a todo\n<!-{2} id: req\.todo\.[a-f0-9]{12} -->\n/v);
  assert.match(content, /#### Scenario: Save entered text\n<!-{2} id: scn\.todo\.[a-f0-9]{12} -->\n/v);

  const checked: SpawnSyncReturns<string> = cli(["ids", ...scope, "--check"]);
  assert.equal(checked.status, 0, checked.stdout);

  const proposal: SpawnSyncReturns<string> = cli(["verify", ...scope, "--stage", "proposal", "--json"]);
  assert.equal(parseVerificationReport(proposal.stdout).schemaVersion.length > 0, true);
  assert.doesNotMatch(proposal.stdout, /ID_(?:REQUIREMENT|SCENARIO)_MISSING/v);
});

interface AnnotationFile {
  readonly path: string;
  readonly state: string;
  readonly version: string | null;
  readonly changed: boolean;
}

function isList(value: unknown): value is readonly unknown[] {
  return Array.isArray(value);
}

function parseAnnotationFiles(value: string): readonly AnnotationFile[] {
  const parsed: unknown = JSON.parse(value);
  assert.ok(isRecord(parsed) && isList(parsed.files));
  return parsed.files.map((file: unknown): AnnotationFile => {
    assert.ok(isRecord(file));
    assert.ok(typeof file.path === "string" && typeof file.state === "string");
    assert.ok(typeof file.changed === "boolean");
    assert.ok(file.version === null || typeof file.version === "string");
    return { path: file.path, state: file.state, version: file.version, changed: file.changed };
  });
}

// @verifies scn.specannotation.a518efc1ddd8.e2e
void test("checks and adds Stele annotations", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-annotate-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const plain: string = path.join(root, "openspec/specs/plain/spec.md");
  const marked: string = path.join(root, "openspec/specs/marked/spec.md");
  await fs.mkdir(path.dirname(plain), { recursive: true });
  await fs.mkdir(path.dirname(marked), { recursive: true });
  await fs.writeFile(plain, "# plain Specification\r\n");
  await fs.writeFile(marked, "<!-- stele: spec v1 -->\n# marked Specification\n");
  const scope: readonly string[] = ["--root", root, "--specs"];

  const missing: SpawnSyncReturns<string> = cli(["annotate", ...scope, "--check", "--json"]);
  assert.equal(missing.status, 1, missing.stderr);
  assert.deepEqual(parseAnnotationFiles(missing.stdout), [
    { path: "openspec/specs/marked/spec.md", state: "annotated", version: "v1", changed: false },
    { path: "openspec/specs/plain/spec.md", state: "missing", version: null, changed: false },
  ]);
  assert.equal(await fs.readFile(plain, "utf8"), "# plain Specification\r\n");

  const written: SpawnSyncReturns<string> = cli(["annotate", ...scope]);
  assert.equal(written.status, 0, written.stderr);
  assert.match(written.stdout, /annotated openspec\/specs\/plain\/spec\.md/v);
  assert.equal(await fs.readFile(plain, "utf8"), "<!-- stele: spec v2 -->\r\n# plain Specification\r\n");

  const checked: SpawnSyncReturns<string> = cli(["annotate", ...scope, "--check", "--json"]);
  assert.equal(checked.status, 0, checked.stdout);
  assert.ok(parseAnnotationFiles(checked.stdout).every((file: AnnotationFile): boolean => file.state === "annotated"));
});

// @verifies scn.verificationstrategy.122427afc2f9.e2e
// @verifies scn.verificationstrategy.1b1070d81978.e2e
void test("runs the approved evidence workflow end to end", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-evidence-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const change = "openspec/changes/todo-basics";
  const scenario = "scn.todo.abcdef012345";
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "openspec/config.yaml", ["schema: spec-driven", ""]);
  await writeProjectFile(root, `${change}/proposal.md`, [
    "## Why", "", "Users need to record todos before they can manage their work.", "",
    "## What Changes", "", "- Add a todo from entered text.", "",
  ]);
  await writeProjectFile(root, `${change}/tasks.md`, ["## 1. Work", "", "- [x] 1.1 Add todos", ""]);
  await writeProjectFile(root, `${change}/specs/todo/spec.md`, [
    "## ADDED Requirements", "",
    "### Requirement: Add a todo", "Verification-ID: req.todo.0123456789ab", "",
    "The application SHALL add a todo from entered text.", "",
    "#### Scenario: Save entered text", `Verification-ID: ${scenario}`, "",
    "- **WHEN** a user enters a todo", "- **THEN** the todo is saved", "",
  ]);
  await writeProjectFile(root, `${change}/linkage-plan.json`, [JSON.stringify({
    schemaVersion: 2,
    changeId: "todo-basics",
    scenarios: {
      [scenario]: {
        evidence: [
          { id: `${scenario}.unit`, level: "unit", rationale: "Pure logic.", placement: "tests/todo.test.mts" },
          { id: `${scenario}.e2e`, level: "e2e", rationale: "The user journey.", placement: "tests/e2e/todo.test.mts" },
        ],
      },
    },
  }, null, 2), ""]);
  await writeProjectFile(root, "src/todo.mts", [
    "// @" + "implements req.todo.0123456789ab",
    "export function addTodo(text: string): { text: string } { return { text }; }",
    "",
  ]);
  const testFile = (anchor: string, title: string): readonly string[] => [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    'import { addTodo } from "../../src/todo.mts";',
    "// @" + `verifies ${anchor}`,
    `void test("${title}", (): void => { assert.equal(addTodo("ship").text, "ship"); });`,
    "",
  ];
  await writeProjectFile(root, "src/checks/todo.test.mts", testFile(`${scenario}.unit`, "saves entered text"));
  await writeProjectFile(root, "scripts/journeys/todo.test.mts", testFile(`${scenario}.e2e`, "records a todo"));
  const scope: readonly string[] = ["--root", root, "--change", "todo-basics"];

  const pending: SpawnSyncReturns<string> = cli(["verify", ...scope, "--stage", "proposal", "--json"]);
  assert.equal(pending.status, 1, pending.stderr);
  assert.match(pending.stdout, /PLAN_UNAPPROVED/v);

  const refused: SpawnSyncReturns<string> = cli(["approve", ...scope]);
  assert.equal(refused.status, 2, refused.stdout);
  assert.match(refused.stderr, /--confirmed-in-chat/v);

  const approvedPlan: SpawnSyncReturns<string> = cli(["approve", ...scope, "--all", "--yes", "--by", "Tester"]);
  assert.equal(approvedPlan.status, 0, approvedPlan.stderr);
  assert.match(approvedPlan.stdout, /approved scn\.todo\.abcdef012345\.unit by Tester \(via cli\)/v);
  assert.match(approvedPlan.stdout, /approved scn\.todo\.abcdef012345\.e2e by Tester \(via cli\)/v);

  const planned: SpawnSyncReturns<string> = cli(["verify", ...scope, "--stage", "proposal"]);
  assert.equal(planned.status, 0, planned.stdout);

  const validated: SpawnSyncReturns<string> = cli(["validate", ...scope, "--json"]);
  assert.equal(validated.status, 0, validated.stdout + validated.stderr);
  const report: string = await fs.readFile(path.join(root, "artifacts/verification-report.json"), "utf8");
  assert.match(report, /"evidenceId": "scn\.todo\.abcdef012345\.e2e",\n\s+"level": "e2e"/v);
  assert.match(report, /"path": "scripts\/journeys\/todo\.test\.mts"/v);
  const evidence: ScenarioEvidence = parseScenarioEvidence(
    await fs.readFile(path.join(root, "artifacts/test-results.json"), "utf8"),
  );
  assert.deepEqual(evidence.scenarios, [{ id: scenario, outcome: "passed" }]);
});

// pendingPlanProject writes a change "todo-basics" with two unapproved
// evidence entries and the given THEN step.
async function pendingPlanProject(context: TestContext, prefix: string): Promise<string> {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), prefix));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writePendingPlanSpec(root, "the todo is saved");
  const scenario = "scn.todo.abcdef012345";
  await writeProjectFile(root, "openspec/changes/todo-basics/linkage-plan.json", [JSON.stringify({
    schemaVersion: 2,
    changeId: "todo-basics",
    scenarios: {
      [scenario]: {
        evidence: [
          { id: `${scenario}.unit`, level: "unit", rationale: "Pure logic." },
          { id: `${scenario}.e2e`, level: "e2e", rationale: "The user journey." },
        ],
      },
    },
  }, null, 2), ""]);
  return root;
}

async function writePendingPlanSpec(root: string, outcome: string): Promise<void> {
  await writeProjectFile(root, "openspec/changes/todo-basics/specs/todo/spec.md", [
    "## ADDED Requirements", "",
    "### Requirement: Add a todo", "Verification-ID: req.todo.0123456789ab", "",
    "The application SHALL add a todo from entered text.", "",
    "#### Scenario: Save entered text", "Verification-ID: scn.todo.abcdef012345", "",
    "- **WHEN** a user enters a todo", `- **THEN** ${outcome}`, "",
  ]);
}

function shownDigest(output: string): string {
  const digest: string | undefined = /Review digest: (sha256:[0-9a-f]{64})/v.exec(output)?.[1];
  assert.ok(digest !== undefined, output);
  return digest;
}

// @verifies scn.planapproval.f73750782b1f.e2e
void test("approves exactly what the summary showed", async (context: TestContext): Promise<void> => {
  const root: string = await pendingPlanProject(context, "stele-cli-summary-");
  const scope: readonly string[] = ["--root", root, "--change", "todo-basics"];
  const shown: SpawnSyncReturns<string> = cli(["approve", ...scope, "--show"]);
  assert.equal(shown.status, 0, shown.stderr);
  assert.match(shown.stdout, /2 entries to decide: 2 unapproved · 1 unit, 1 e2e/v);
  const digest: string = shownDigest(shown.stdout);
  assert.match(shown.stdout, new RegExp(`stele approve --change todo-basics --all --expect-digest ${digest}`, "v"));

  const approved: SpawnSyncReturns<string> = cli(["approve", ...scope, "--all", "--expect-digest", digest, "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stderr);
  assert.match(approved.stdout, /approved scn\.todo\.abcdef012345\.unit by Tester \(via cli\)/v);
  assert.match(approved.stdout, /Recorded decision sha256:[0-9a-f]{64} in approval-log\.json/v);
  const planned: SpawnSyncReturns<string> = cli(["verify", ...scope, "--stage", "proposal", "--json"]);
  assert.doesNotMatch(planned.stdout, /PLAN_UNAPPROVED/v);
  const log: string = await fs.readFile(path.join(root, "openspec/changes/todo-basics/approval-log.json"), "utf8");
  assert.match(log, new RegExp(`"reviewDigest": "${digest}"`, "v"));

  const other: string = await pendingPlanProject(context, "stele-cli-summary-stale-");
  const otherScope: readonly string[] = ["--root", other, "--change", "todo-basics"];
  const otherShown: SpawnSyncReturns<string> = cli(["approve", ...otherScope, "--show"]);
  assert.equal(otherShown.status, 0, otherShown.stderr);
  await writePendingPlanSpec(other, "the todo is saved at once");
  const refused: SpawnSyncReturns<string> = cli([
    "approve", ...otherScope, "--all", "--expect-digest", shownDigest(otherShown.stdout), "--by", "Tester",
  ]);
  assert.equal(refused.status, 2, refused.stdout);
  assert.match(refused.stderr, /the plan changed since it was shown; current review digest is sha256:[0-9a-f]{64}/v);
  await assert.rejects(fs.stat(path.join(other, "openspec/changes/todo-basics/approval-log.json")));
  const unchanged: string = await fs.readFile(path.join(other, "openspec/changes/todo-basics/linkage-plan.json"), "utf8");
  assert.doesNotMatch(unchanged, /approval/v);
});

// @verifies scn.statementapproval.d81b9525267e.e2e
void test("approves a requirement together with its evidence", async (context: TestContext): Promise<void> => {
  const root: string = await pendingPlanProject(context, "stele-cli-together-");
  const scope: readonly string[] = ["--root", root, "--change", "todo-basics"];
  const requirement = "req.todo.0123456789ab";
  const together: readonly string[] = [...scope, "--requirement", requirement, "--together"];
  const shown: SpawnSyncReturns<string> = cli(["approve", ...together, "--show"]);
  assert.equal(shown.status, 0, shown.stderr);
  assert.match(shown.stdout, /Requirement: Add a todo \(req\.todo\.0123456789ab\)/v);
  assert.match(shown.stdout, /Statement: pending · sha256:[0-9a-f]{64}/v);
  assert.match(shown.stdout, /scn\.todo\.abcdef012345\.unit · unit · unapproved/v);
  assert.match(shown.stdout, /scn\.todo\.abcdef012345\.e2e · e2e · unapproved/v);
  const digest: string = shownDigest(shown.stdout);
  assert.match(shown.stdout, new RegExp(
    `stele approve --change todo-basics --requirement ${requirement} --together --expect-digest ${digest}`, "v",
  ));

  const narrowed: SpawnSyncReturns<string> = cli(["approve", ...together, "--level", "unit", "--expect-digest", digest]);
  assert.equal(narrowed.status, 2, narrowed.stdout);
  assert.match(narrowed.stderr, /--together decides whole requirements and cannot be combined with --level/v);

  const approved: SpawnSyncReturns<string> = cli(["approve", ...together, "--expect-digest", digest, "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stderr);
  assert.match(approved.stdout, /approved req\.todo\.0123456789ab together with its evidence by Tester \(via cli\)/v);
  assert.match(approved.stdout, /Recorded decision sha256:[0-9a-f]{64} in approval-log\.json/v);
  const log: string = await fs.readFile(path.join(root, "openspec/changes/todo-basics/approval-log.json"), "utf8");
  assert.match(log, /"schemaVersion": 5/v);
  assert.equal(log.match(/"reviewDigest"/gv)?.length, 1, log);
  assert.match(log, /"statements": \[\s*\{\s*"requirementId": "req\.todo\.0123456789ab",\s*"outcome": "approved"/v);

  const audit: SpawnSyncReturns<string> = cli(["approvals", ...scope, "--json"]);
  assert.equal(audit.status, 0, audit.stderr);
  assert.match(audit.stdout,
    /"statements":\s*\[\s*\{\s*"requirementId":\s*"req\.todo\.0123456789ab",\s*"outcome":\s*"approved",[^\}]*"state":\s*"current"/v);

  const verified: SpawnSyncReturns<string> = cli(["verify", ...scope, "--stage", "proposal", "--json"]);
  assert.doesNotMatch(verified.stdout, /PLAN_UNAPPROVED|PLAN_APPROVAL_STALE/v);
  const statements: SpawnSyncReturns<string> = cli(["approve", ...scope, "--show"]);
  assert.match(statements.stdout, /approved\s+req\.todo\.0123456789ab\s+sha256:[0-9a-f]{64}\s+Add a todo/v);
});

// @verifies scn.verificationtargets.db222c63967d.e2e
void test("checks one target in CI", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-target-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const change = "openspec/changes/checkout-promo";
  const scenario = "scn.checkout.abcdef012345";
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "stele.config.json", [JSON.stringify({
    schemaVersion: 1,
    targets: { api: { paths: ["api/**"] }, web: { paths: ["web/**"] } },
  }), ""]);
  await writeProjectFile(root, "openspec/config.yaml", ["schema: spec-driven", ""]);
  await writeProjectFile(root, `${change}/proposal.md`, [
    "## Why", "", "Shoppers need to see a promo discount before they pay.", "",
    "## What Changes", "", "- Accept promo codes on the API and show them on the web.", "",
  ]);
  await writeProjectFile(root, `${change}/tasks.md`, ["## 1. Work", "", "- [x] 1.1 Accept codes", ""]);
  await writeProjectFile(root, `${change}/specs/checkout/spec.md`, [
    "<!-" + "- stele: spec v1; targets: api, web -->",
    "## ADDED Requirements", "",
    "### Requirement: Promo contract", "Verification-ID: req.checkout.0123456789ab", "",
    "The checkout SHALL return the discount of a valid promo code.", "",
    "#### Scenario: Apply a valid code", `Verification-ID: ${scenario}`, "",
    "- **WHEN** a valid code is submitted", "- **THEN** the discount is returned", "",
  ]);
  await writeProjectFile(root, `${change}/linkage-plan.json`, [JSON.stringify({
    schemaVersion: 2,
    changeId: "checkout-promo",
    scenarios: {
      [scenario]: {
        evidence: [
          { id: `${scenario}.api.integration`, target: "api", level: "integration", rationale: "The real handler." },
          { id: `${scenario}.web.unit`, target: "web", level: "unit", rationale: "Parsing is pure logic." },
        ],
      },
    },
  }, null, 2), ""]);
  await writeProjectFile(root, "web/promo.mts", [
    "// @" + "implements req.checkout.0123456789ab",
    "export function discountOf(body: { discount: number }): number { return body.discount; }",
    "",
  ]);
  await writeProjectFile(root, "web/promo.test.mts", [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    'import { discountOf } from "./promo.mts";',
    "// @" + `verifies ${scenario}.web.unit`,
    'void test("reads the discount", (): void => { assert.equal(discountOf({ discount: 5 }), 5); });',
    "",
  ]);
  const approved: SpawnSyncReturns<string> = cli([
    "approve", "--root", root, "--change", "checkout-promo", "--evidence", `${scenario}.web.unit`,
    "--all", "--yes", "--by", "Tester",
  ]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);

  const everything: SpawnSyncReturns<string> = cli(["check", "--all", "--root", root, "--json"]);
  assert.equal(everything.status, 1, everything.stdout);

  const web: SpawnSyncReturns<string> = cli(["check", "--all", "--target", "web", "--root", root, "--json"]);
  assert.equal(web.status, 0, web.stdout + web.stderr);
  const result: unknown = JSON.parse(web.stdout);
  assert.ok(isRecord(result));
  const steps: unknown = result.steps;
  assert.ok(isList(steps));
  assert.deepEqual(steps.map((step: unknown): unknown => isRecord(step) ? [step.step, step.exitCode] : null), [
    ["ids", 0], ["annotate", 0], ["validate", 0],
  ]);
  assert.doesNotMatch(web.stdout, /PLAN_UNAPPROVED/v);
  const human: SpawnSyncReturns<string> = cli(["check", "--all", "--target", "web", "--root", root, "--color", "never"]);
  assert.equal(human.status, 0, human.stdout);
  assert.match(human.stdout, /· change checkout-promo · target web\n/v);
});

/** Evidence and report fields that scoped staleness added or changed on purpose. */
const SCOPED_INPUT_FIELDS: ReadonlySet<string> = new Set(["inputSets", "seeds", "testedRevision", "widened", "endToEnd"]);

/**
 * Masks what evidence schemas 4 and 5 changed on purpose: the input digest,
 * which now covers the language adapters and is scoped to each execution, the
 * evidence schema version, the adapters the evidence lists, and each
 * execution's input set. Everything else must equal the previous release.
 */
function withoutLanguageAdapterChanges(output: string): string {
  const newline: number = output.indexOf("\n");
  const status: string = output.slice(0, newline);
  const body: string = output.slice(newline + 1);
  let parsed: unknown;
  try {
    parsed = JSON.parse(body);
  } catch {
    return output;
  }
  return `${status}\n${JSON.stringify(withoutScopedInputs(parsed), null, 2)}`;
}

function withoutScopedInputs(value: unknown): unknown {
  if (isArray(value)) {
    return value.map((item: unknown): unknown => withoutScopedInputs(item));
  }
  if (!isRecord(value)) {
    return value;
  }
  const result: Record<string, unknown> = {};
  for (const [key, item] of Object.entries(value)) {
    if (SCOPED_INPUT_FIELDS.has(key) || key === "languageAdapters") {
      continue;
    }
    if (key === "inputDigest") {
      result[key] = "<input digest>";
    } else if (key === "schemaVersion" && "runner" in value) {
      result[key] = "<evidence schema>";
    } else {
      result[key] = withoutScopedInputs(item);
    }
  }
  return result;
}

// @verifies scn.verificationtargets.add73aad6d42.e2e
void test("produces the output of the previous release without targets", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-compatible-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const scenario = "scn.todo.abcdef012345";
  const spec: readonly string[] = [
    "<!-" + "- stele: spec v1 -->",
    "# todo Specification", "",
    "## Purpose", "Record the todos a user enters, so the user can manage the work later.", "",
    "## Requirements",
    "### Requirement: Add a todo", "Verification-ID: req.todo.0123456789ab", "",
    "The application SHALL add a todo from entered text.", "",
    "#### Scenario: Save entered text", `Verification-ID: ${scenario}`, "",
    "- **WHEN** a user enters a todo", "- **THEN** the todo is saved", "",
  ];
  const archive = "openspec/changes/archive/2026-01-01-todo-basics";
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "openspec/config.yaml", ["schema: spec-driven", ""]);
  await writeProjectFile(root, "openspec/specs/todo/spec.md", spec);
  await writeProjectFile(root, `${archive}/specs/todo/spec.md`, [
    "<!-" + "- stele: spec v1 -->", "## ADDED Requirements", "", ...spec.slice(7),
  ]);
  await writeProjectFile(root, `${archive}/linkage-plan.json`, [JSON.stringify({
    schemaVersion: 2,
    changeId: "todo-basics",
    scenarios: {
      [scenario]: { evidence: [{ id: `${scenario}.unit`, level: "unit", rationale: "Pure logic." }] },
    },
  }, null, 2), ""]);
  await writeProjectFile(root, "src/todo.mts", [
    "// @" + "implements req.todo.0123456789ab",
    "export function addTodo(text: string): { text: string } { return { text }; }",
    "",
  ]);
  await writeProjectFile(root, "tests/todo.test.mts", [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    'import { addTodo } from "../src/todo.mts";',
    "// @" + `verifies ${scenario}.unit`,
    'void test("saves entered text", (): void => { assert.equal(addTodo("ship").text, "ship"); });',
    "",
  ]);
  const published: string = path.join(ROOT, "node_modules/stele-published/bin/stele");
  const run = (binary: string, args: readonly string[]): SpawnSyncReturns<string> =>
    spawnSync(binary, [...args, "--root", root], { cwd: ROOT, encoding: "utf8", env: testEnvironment() });
  const approved: SpawnSyncReturns<string> = run(published, ["approve", "--specs", "--all", "--yes", "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);

  const outputs = (binary: string): readonly string[] => {
    const version: string = run(binary, ["--version"]).stdout.trim();
    return [
      run(binary, ["validate", "--specs", "--json"]),
      run(binary, ["index", "--specs"]),
      run(binary, ["verify", "--specs", "--color", "never"]),
      run(binary, ["verify", "--specs", "--json"]),
    ].map((result: SpawnSyncReturns<string>): string =>
      `${String(result.status)}\n${result.stdout.replaceAll(version, "<version>")}`);
  };
  const previous: readonly string[] = outputs(published).map(withoutLanguageAdapterChanges);
  const current: readonly string[] = outputs(path.join(ROOT, "dist/stele")).map(withoutLanguageAdapterChanges);
  assert.deepEqual(current, previous);
  assert.match(current[0] ?? "", /^0\n/v);
  assert.match(current[3] ?? "", /"approval": "approved"/v);
  assert.doesNotMatch(current.join("\n"), /"stale"|target/v);
});

interface LinkIndex {
  readonly scopes: readonly string[];
  readonly scenarioSteps: readonly string[];
  readonly evidence: readonly string[];
  readonly anchors: readonly string[];
}

function field(record: Record<string, unknown>, key: string): string {
  const value: unknown = record[key];
  assert.ok(typeof value === "string" || value === null || value === undefined, key);
  return value ?? "";
}

function records(value: unknown): readonly Record<string, unknown>[] {
  assert.ok(isUnknownArray(value));
  return value.map((item: unknown): Record<string, unknown> => {
    assert.ok(isRecord(item));
    return item;
  });
}

function parseLinkIndex(value: string): LinkIndex {
  const parsed: unknown = JSON.parse(value);
  assert.ok(isRecord(parsed));
  const scenarios: readonly Record<string, unknown>[] = records(parsed.scenarios);
  return {
    scopes: records(parsed.scopes).map((scope: Record<string, unknown>): string => `${field(scope, "kind")}:${field(scope, "id")}`),
    scenarioSteps: scenarios.flatMap((scenario: Record<string, unknown>): string[] =>
      records(scenario.steps).map((step: Record<string, unknown>): string => `${field(step, "keyword")} ${field(step, "text")}`)),
    evidence: scenarios.flatMap((scenario: Record<string, unknown>): string[] =>
      records(scenario.evidence).map((item: Record<string, unknown>): string => `${field(item, "id")}:${field(item, "approval")}`)),
    anchors: records(parsed.anchors).map((anchor: Record<string, unknown>): string =>
      `${field(anchor, "kind")}:${field(anchor, "level")}:${field(anchor, "selector")}:${field(anchor, "status")}`),
  };
}

async function evidencePlanFixture(context: TestContext): Promise<string> {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-index-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const change = "openspec/changes/todo-basics";
  const scenario = "scn.todo.abcdef012345";
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, `${change}/specs/todo/spec.md`, [
    "## ADDED Requirements", "",
    "### Requirement: Add a todo", "Verification-ID: req.todo.0123456789ab", "",
    "The application SHALL add a todo from entered text.", "",
    "#### Scenario: Save entered text", `Verification-ID: ${scenario}`, "",
    "- **WHEN** a user enters a todo", "- **THEN** the todo is saved", "",
  ]);
  await writeProjectFile(root, `${change}/linkage-plan.json`, [JSON.stringify({
    schemaVersion: 2,
    changeId: "todo-basics",
    scenarios: {
      [scenario]: {
        evidence: [
          { id: `${scenario}.unit`, level: "unit", rationale: "Pure logic." },
          { id: `${scenario}.e2e`, level: "e2e", rationale: "The user journey." },
        ],
      },
    },
  }, null, 2), ""]);
  await writeProjectFile(root, "src/todo.mts", [
    "// @" + "implements req.todo.0123456789ab",
    "export function addTodo(text: string): { text: string } { return { text }; }",
    "",
  ]);
  const testFile = (anchor: string, title: string): readonly string[] => [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    'import { addTodo } from "../src/todo.mts";',
    "// @" + `verifies ${anchor}`,
    `void test("${title}", (): void => { assert.equal(addTodo("ship").text, "ship"); });`,
    "",
  ];
  await writeProjectFile(root, "tests/todo.test.mts", testFile(`${scenario}.unit`, "saves entered text"));
  await writeProjectFile(root, "tests/journey.test.mts", testFile(`${scenario}.e2e`, "records a todo"));
  const approved: SpawnSyncReturns<string> = cli(["approve", "--root", root, "--change", "todo-basics", "--all", "--yes", "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stderr);
  return root;
}

// @verifies scn.linkindex.30ab15bc8293.e2e
void test("prints a link index for editors", async (context: TestContext): Promise<void> => {
  const root: string = await evidencePlanFixture(context);
  const result: SpawnSyncReturns<string> = cli(["index", "--root", root, "--change", "todo-basics", "--json"]);
  assert.equal(result.status, 0, result.stderr);
  const index: LinkIndex = parseLinkIndex(result.stdout);
  assert.deepEqual(index.scopes, ["change:todo-basics"]);
  assert.deepEqual(index.scenarioSteps, ["WHEN a user enters a todo", "THEN the todo is saved"]);
  assert.deepEqual(index.evidence, ["scn.todo.abcdef012345.unit:approved", "scn.todo.abcdef012345.e2e:approved"]);
  assert.deepEqual(index.anchors, [
    "code::addTodo:linked",
    "test:e2e:records a todo:linked",
    "test:unit:saves entered text:linked",
  ]);

  const tested: SpawnSyncReturns<string> = cli(["test", "scn.todo.abcdef012345.e2e", "--root", root, "--change", "todo-basics"]);
  assert.equal(tested.status, 0, tested.stdout + tested.stderr);
  assert.match(tested.stdout, /✓ Test execution\s+1\/1 passed/v);
  const after: SpawnSyncReturns<string> = cli(["index", "--root", root, "--change", "todo-basics"]);
  assert.match(after.stdout, /"state": "executed",\n\s+"outcome": "passed"/v);
});

// @verifies scn.linkindex.e48a98a1bfda.e2e
void test("keeps a legacy link index byte-identical to the previous release", async (context: TestContext): Promise<void> => {
  const root: string = await evidencePlanFixture(context);
  await writeProjectFile(root, "src/store.mts", [
    "/**",
    " * Stores todos.",
    " * @" + "implements req.todo.0123456789ab",
    " */",
    "export class TodoStore {}",
    "/* @" + "implements req.todo.0123456789ab */",
    "export function load(): void {}",
    "",
  ]);
  await writeProjectFile(root, "tests/shared.test.mts", [
    'import test from "node:test";',
    "// @" + "verifies scn.todo.abcdef012345.unit",
    "// @" + "verifies scn.todo.abcdef012345.e2e",
    'void test("shares one test", (): void => {});',
    "",
  ]);
  const published: string = path.join(ROOT, "node_modules/stele-published/bin/stele");
  const run = (binary: string, args: readonly string[]): SpawnSyncReturns<string> =>
    spawnSync(binary, [...args, "--root", root], { cwd: ROOT, encoding: "utf8", env: testEnvironment() });
  const outputs = (binary: string): readonly string[] => {
    const version: string = run(binary, ["--version"]).stdout.trim();
    return [
      run(binary, ["index", "--change", "todo-basics"]),
      run(binary, ["index", "--all", "--json"]),
    ].map((result: SpawnSyncReturns<string>): string =>
      `${String(result.status)}\n${result.stdout.replaceAll(version, "<version>")}`);
  };
  const previous: readonly string[] = outputs(published);
  const current: readonly string[] = outputs(path.join(ROOT, "dist/stele"));
  assert.deepEqual(current, previous);
  assert.match(current[0] ?? "", /^0\n/v);
  assert.match(current[0] ?? "", /"selector": "shares one test"/v);
  assert.doesNotMatch(current.join("\n"), /implementationFlow|"step"|"description"|"unnumbered"/v);
});

// @verifies scn.linkindex.c0e515c9575a.e2e
void test("emits an identical link index for identical inputs", async (context: TestContext): Promise<void> => {
  const root: string = await evidencePlanFixture(context);
  const printed: SpawnSyncReturns<string> = cli(["index", "--root", root, "--change", "todo-basics", "--json"]);
  const written: SpawnSyncReturns<string> = cli(["index", "--root", root, "--change", "todo-basics", "--output-file", "out/index.json"]);
  assert.equal(printed.status, 0, printed.stderr);
  assert.equal(written.status, 0, written.stderr);
  assert.equal(written.stdout, "");
  assert.equal(await fs.readFile(path.join(root, "out/index.json"), "utf8"), printed.stdout);
  assert.doesNotMatch(printed.stdout, /generatedAt|recordedAt|timestamp/v);
});

// @verifies scn.linkindex.7c1d78728036.e2e
void test("checks every scope with --all", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  await writeProjectFile(root, "openspec/specs/todo/spec.md", [
    "### Requirement: Add a todo", "Verification-ID: req.todo.0123456789ab",
    "#### Scenario: Save entered text", "Verification-ID: scn.todo.abcdef012345", "",
  ]);
  await writeProjectFile(root, "openspec/changes/broken/specs/broken/spec.md", [
    "### Requirement: Broken", "Verification-ID: req.broken.0123456789ab",
    "#### Scenario: Broken", "Verification-ID: scn.broken.abcdef012345", "",
  ]);
  const result: SpawnSyncReturns<string> = cli(["verify", "--all", "--root", root]);
  assert.equal(result.status, 1, result.stdout + result.stderr);
  assert.match(result.stdout, /== current specifications ==\nstele \S+ · verify · current specifications\n/v);
  assert.match(result.stdout, /✗ FAILED {2}change broken — linkage \(anchors\)/v);
  assert.match(result.stdout, /✓ PASSED {2}change example/v);
  assert.match(result.stdout, /✗ FAILED {2}1 of 3 scopes failed: change broken\n$/v);

  const conflicting: SpawnSyncReturns<string> = cli(["verify", "--all", "--change", "example", "--root", root]);
  assert.equal(conflicting.status, 2);
});

function hasScript(): boolean {
  return spawnSync("script", ["-V"], { encoding: "utf8" }).error === undefined;
}

// Runs the shipped binary with standard output and standard error attached to
// a pseudo-terminal created by `script`, whose arguments differ per platform.
function cliOnTerminal(args: readonly string[]): SpawnSyncReturns<string> {
  const binary: string = path.join(ROOT, "dist/stele");
  const quoted: string = [binary, ...args].map((part: string): string => `'${part.replaceAll("'", "'\\''")}'`).join(" ");
  const scriptArgs: readonly string[] = process.platform === "darwin"
    ? ["-q", "/dev/null", binary, ...args]
    : ["-qefc", quoted, "/dev/null"];
  return spawnSync("script", scriptArgs, {
    cwd: ROOT,
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
    env: { ...testEnvironment(), TERM: "xterm-256color", NO_COLOR: "", COLUMNS: "120" },
  });
}

// @verifies scn.terminalreport.a735c55107ce.e2e
void test("updates one progress line on a terminal", async (context: TestContext): Promise<void> => {
  if (!hasScript()) {
    context.skip("script is not available to create a pseudo-terminal");
    return;
  }
  const root: string = await passingFixture(context);
  const result: SpawnSyncReturns<string> = cliOnTerminal(["test", "--root", root, "--change", "example"]);
  assert.equal(result.status, 0, result.stdout + result.stderr);
  assert.match(result.stdout, /\r\[2K. tests 0\/1 · Save entered text · 0 ✓ 0 ✗ · 0:0\d/v);
  assert.match(result.stdout, /\r\[2Kstele \S+ · test · change example/v);
  assert.match(result.stdout, /\[32m✓\[0m Test execution/v);
});

// @verifies scn.terminalreport.3fc2e84a5b98.e2e
void test("prints plain progress lines without a terminal", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const result: SpawnSyncReturns<string> = cli(["test", "--root", root, "--change", "example"]);
  assert.equal(result.status, 0, result.stdout + result.stderr);
  assert.match(result.stderr, /^test execution: 1 tests in 1 files\n {2}✓ tests\/todo\.test\.mts {2}1\/1 \(\d+\.\ds\) \[1\/1\]\ntest execution: 1\/1 passed \(\d+\.\ds\)\n$/v);
  assert.doesNotMatch(result.stderr + result.stdout, //v);
  assert.match(result.stdout, /✓ Test execution\s+1\/1 passed/v);
});

// @verifies scn.terminalreport.334afe00983b.e2e
void test("keeps timing out of machine output", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const args: readonly string[] = ["validate", "--root", root, "--change", "example", "--json", "--report-file", "out/report.json"];
  const first: SpawnSyncReturns<string> = cli(args);
  const firstReport: string = await fs.readFile(path.join(root, "out/report.json"), "utf8");
  const second: SpawnSyncReturns<string> = cli(args);
  const secondReport: string = await fs.readFile(path.join(root, "out/report.json"), "utf8");
  assert.equal(first.stdout, second.stdout);
  assert.equal(firstReport, secondReport);
  assert.match(first.stderr, /test execution: 1\/1 passed \(\d+\.\ds\)/v);
  for (const output of [first.stdout, firstReport]) {
    assert.doesNotMatch(output, /duration|elapsed|\d+\.\ds|test execution:|progress/iv);
  }
});

interface LspMessage {
  readonly id: unknown;
  readonly method: unknown;
  readonly result: unknown;
  readonly body: string;
}

// Frames JSON-RPC messages with Content-Length headers, as an LSP client does.
function lspInput(messages: readonly Readonly<Record<string, unknown>>[]): string {
  return messages.map((message: Readonly<Record<string, unknown>>): string => {
    const body: string = JSON.stringify({ jsonrpc: "2.0", ...message });
    return `Content-Length: ${String(Buffer.byteLength(body))}\r\n\r\n${body}`;
  }).join("");
}

// Splits the server's standard output into messages, failing on any byte
// outside a Content-Length frame.
function lspMessages(output: Buffer): LspMessage[] {
  const messages: LspMessage[] = [];
  let offset = 0;
  while (offset < output.length) {
    const end: number = output.indexOf("\r\n\r\n", offset);
    assert.ok(end > offset, `unframed output: ${output.subarray(offset).toString("utf8")}`);
    const match: RegExpExecArray | null = /^Content-Length: (?<length>\d+)$/v.exec(output.subarray(offset, end).toString("utf8"));
    assert.ok(match?.groups?.length !== undefined, `unexpected header at ${String(offset)}`);
    const start: number = end + 4;
    offset = start + Number(match.groups.length);
    const body: string = output.subarray(start, offset).toString("utf8");
    const parsed: unknown = JSON.parse(body);
    assert.ok(isRecord(parsed));
    messages.push({ id: parsed.id, method: parsed.method, result: parsed.result, body });
  }
  return messages;
}

function lspSession(root: string, requests: readonly Readonly<Record<string, unknown>>[]): SpawnSyncReturns<Buffer> {
  const rootUri: string = pathToFileURL(root).href;
  return spawnSync("dist/stele", ["lsp"], {
    cwd: ROOT,
    input: lspInput([
      { id: 1, method: "initialize", params: { processId: null, capabilities: { textDocument: { hover: { contentFormat: ["markdown"] } } }, workspaceFolders: [{ uri: rootUri, name: "project" }] } },
      { method: "initialized", params: {} },
      ...requests,
      { id: 99, method: "shutdown", params: null },
      { method: "exit", params: null },
    ]),
  });
}

function response(messages: readonly LspMessage[], id: number): LspMessage {
  const found: LspMessage | undefined = messages.find((message: LspMessage): boolean => message.id === id && message.method === undefined);
  assert.ok(found !== undefined, `no response ${String(id)}`);
  return found;
}

// @verifies scn.languageserver.3a0c2fb46bad.e2e
void test("serves a language server session through the installed binary", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const session: SpawnSyncReturns<Buffer> = lspSession(root, [
    { id: 2, method: "textDocument/hover", params: { textDocument: { uri: pathToFileURL(path.join(root, "src/todo.mts")).href }, position: { line: 0, character: 20 } } },
  ]);
  assert.equal(session.status, 0, session.stderr.toString("utf8"));
  const messages: LspMessage[] = lspMessages(session.stdout);
  const initialized: unknown = response(messages, 1).result;
  assert.ok(isRecord(initialized) && isRecord(initialized.capabilities) && isRecord(initialized.serverInfo));
  const capabilities: Record<string, unknown> = initialized.capabilities;
  for (const feature of ["hoverProvider", "definitionProvider", "referencesProvider", "codeLensProvider", "codeActionProvider", "executeCommandProvider"]) {
    assert.ok(capabilities[feature] !== undefined && capabilities[feature] !== false, `${feature} is not advertised`);
  }
  assert.ok(isRecord(capabilities.experimental) && isRecord(capabilities.experimental.stele));
  assert.equal(capabilities.experimental.stele.diagnostics, "publish");
  assert.equal(initialized.serverInfo.name, "stele");
  assert.equal(initialized.serverInfo.version, cli(["--version"]).stdout.trim());
  assert.ok(messages.some((message: LspMessage): boolean => message.method === "textDocument/publishDiagnostics"));
  const hover: unknown = response(messages, 2).result;
  assert.ok(isRecord(hover) && isRecord(hover.contents));
  assert.match(String(hover.contents.value), /\*\*Requirement:\*\* Add a todo · `example`/v);
  assert.equal(response(messages, 99).result, null);
});

// @verifies scn.languageserver.bc6723089290.e2e
void test("answers stele/index with the command-line index", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const session: SpawnSyncReturns<Buffer> = lspSession(root, [
    { id: 2, method: "stele/index", params: { root: pathToFileURL(root).href } },
  ]);
  assert.equal(session.status, 0, session.stderr.toString("utf8"));
  const body: string = response(lspMessages(session.stdout), 2).body;
  const prefix = '{"jsonrpc":"2.0","id":2,"result":';
  assert.ok(body.startsWith(prefix) && body.endsWith("}"), body);
  const printed: SpawnSyncReturns<string> = cli(["index", "--json", "--all", "--root", root]);
  assert.equal(printed.status, 0, printed.stderr);
  assert.match(printed.stdout, /"annotation": "missing"/v);
  assert.equal(body.slice(prefix.length, -1), printed.stdout);
});

// uiChangeFixture writes an OpenSpec change "checkout" with an approved
// evidence plan, its implementation and test, and a file design.
async function uiChangeFixture(context: TestContext, prefix: string): Promise<string> {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), prefix));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const change = "openspec/changes/checkout";
  const scenario = "scn.checkout.abcdef012345";
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "openspec/config.yaml", ["schema: spec-driven", ""]);
  await fs.mkdir(path.join(root, "openspec/specs"), { recursive: true });
  await writeProjectFile(root, `${change}/proposal.md`, [
    "## Why", "", "Customers need a checkout that matches the approved design.", "",
    "## What Changes", "", "- Add the checkout journey.", "",
  ]);
  await writeProjectFile(root, `${change}/tasks.md`, ["## 1. Work", "", "- [x] 1.1 Add the checkout", ""]);
  await writeProjectFile(root, `${change}/specs/checkout/spec.md`, [
    "<!-" + "- stele: spec v1 -->",
    "## ADDED Requirements", "",
    "### Requirement: Checkout journey", "Verification-ID: req.checkout.0123456789ab", "",
    "The shop SHALL take a customer from the cart to a confirmation.", "",
    "#### Scenario: Complete a purchase", `Verification-ID: ${scenario}`, "",
    "- **WHEN** a customer pays for the cart", "- **THEN** the confirmation is shown", "",
  ]);
  await writeProjectFile(root, `${change}/linkage-plan.json`, [JSON.stringify({
    schemaVersion: 2,
    changeId: "checkout",
    scenarios: { [scenario]: { evidence: [{ id: `${scenario}.unit`, level: "unit", rationale: "Pure logic." }] } },
  }, null, 2), ""]);
  await writeProjectFile(root, "src/checkout.mts", [
    "// @" + "implements req.checkout.0123456789ab",
    "export function confirm(total: number): string { return `paid ${String(total)}`; }",
    "",
  ]);
  await writeProjectFile(root, "tests/checkout.test.mts", [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    'import { confirm } from "../src/checkout.mts";',
    "// @" + `verifies ${scenario}.unit`,
    'void test("confirms a purchase", (): void => { assert.equal(confirm(5), "paid 5"); });',
    "",
  ]);
  await writeProjectFile(root, "design/checkout.png", ["checkout design"]);
  return root;
}

function inventoryMember(key: string, order: number, source: string): Record<string, unknown> {
  return {
    key, kind: "checkpoint", order, title: key,
    sourceDigest: "sha256:" + createHash("sha256").update(source).digest("hex"),
    variants: { light: ["render"], dark: ["render"] },
  };
}

interface PlannedUIJourney {
  readonly root: string;
  readonly scope: string;
  readonly run: (args: readonly string[]) => SpawnSyncReturns<string>;
}

// A change whose approved levels, UI plan, anchors, and adapter inventory are
// in place, with the scope's inventory discovered and its mapping pending.
async function discoveredUIJourney(context: TestContext, prefix: string): Promise<PlannedUIJourney> {
  const root: string = await uiChangeFixture(context, prefix);
  const run = (args: readonly string[]): SpawnSyncReturns<string> => cli([...args, "--root", root]);
  const approvedLevels: SpawnSyncReturns<string> = run(["approve", "--change", "checkout", "--all", "--yes", "--by", "Tester"]);
  assert.equal(approvedLevels.status, 0, approvedLevels.stdout + approvedLevels.stderr);
  const design: string = "sha256:" + createHash("sha256").update("checkout design").digest("hex");
  await writeProjectFile(root, "stele.config.json", [JSON.stringify({
    schemaVersion: 1,
    change: "checkout",
    ui: { adapter: { command: ["node", path.join(ROOT, "tests/fixtures/ui-adapter.mjs")] } },
  }), ""]);
  await writeProjectFile(root, "openspec/changes/checkout/ui-verification-plan.json", [JSON.stringify({
    schemaVersion: 1,
    changeId: "checkout",
    scopes: [{
      kind: "flow", title: "Checkout journey", links: { scenarios: ["scn.checkout.abcdef012345"] },
      design: { provider: "file", locator: "design/checkout.png", digest: design },
      entrypoint: { kind: "web-flow", ref: "checkout" },
      variants: [{ key: "light" }, { key: "dark", theme: "dark" }],
    }],
  }), ""]);

  const identities: SpawnSyncReturns<string> = run(["ui", "ids"]);
  assert.equal(identities.status, 0, identities.stdout + identities.stderr);
  const scope: string = /(?<id>ui\.checkout\.[0-9a-f]{12})/v.exec(identities.stdout)?.groups?.id ?? "";
  assert.notEqual(scope, "", identities.stdout);
  await writeProjectFile(root, "src/flow.mts", ["// @" + `presents ${scope}`, "export function checkoutFlow(): void {}", ""]);
  await writeProjectFile(root, "tests/flow.test.mts", [
    'import test from "node:test";', "// @" + `captures ${scope}`, 'void test("captures the checkout", (): void => {});', "",
  ]);
  await writeProjectFile(root, "adapter-inventory.json", [JSON.stringify({
    [scope]: [inventoryMember("cart", 1, "cart v1"), inventoryMember("payment", 2, "payment v1")],
  }), ""]);
  const discovered: SpawnSyncReturns<string> = run(["ui", "discover"]);
  assert.equal(discovered.status, 0, discovered.stdout + discovered.stderr);
  return { root, scope, run };
}

function shownUIDigest(output: string): string {
  const digest: string | undefined = /UI review digest: (sha256:[0-9a-f]{64})/v.exec(output)?.[1];
  assert.ok(digest !== undefined, output);
  return digest;
}

// A change with three discovered UI scopes whose mappings are pending.
async function threeScopeUIJourney(context: TestContext, prefix: string): Promise<PlannedUIJourney> {
  const { root, scope, run }: PlannedUIJourney = await discoveredUIJourney(context, prefix);
  const plan: { scopes: Record<string, unknown>[] } = JSON.parse(
    await fs.readFile(path.join(root, "openspec/changes/checkout/ui-verification-plan.json"), "utf8"),
  ) as { scopes: Record<string, unknown>[] };
  const [first] = plan.scopes;
  assert.ok(first !== undefined);
  for (const ref of ["address", "receipt"]) {
    const rest: Record<string, unknown> = Object.fromEntries(
      Object.entries(first).filter(([key]: [string, unknown]): boolean => key !== "id"),
    );
    plan.scopes.push({ ...rest, title: `Checkout ${ref}`, entrypoint: { kind: "web-flow", ref } });
  }
  await writeProjectFile(root, "openspec/changes/checkout/ui-verification-plan.json", [JSON.stringify(plan), ""]);
  const identities: SpawnSyncReturns<string> = run(["ui", "ids"]);
  assert.equal(identities.status, 0, identities.stdout + identities.stderr);
  const scopes: string[] = [scope, ...[...identities.stdout.matchAll(/ui\.checkout\.[0-9a-f]{12}/gv)].map(
    (match: RegExpExecArray): string => match[0],
  ).filter((id: string): boolean => id !== scope)];
  assert.equal(new Set(scopes).size, 3, identities.stdout);
  await writeProjectFile(root, "src/flow.mts", [
    ...scopes.map((id: string): string => "// @" + `presents ${id}`), "export function checkoutFlow(): void {}", "",
  ]);
  await writeProjectFile(root, "tests/flow.test.mts", [
    'import test from "node:test";', ...scopes.map((id: string): string => "// @" + `captures ${id}`),
    'void test("captures the checkout", (): void => {});', "",
  ]);
  await writeProjectFile(root, "adapter-inventory.json", [JSON.stringify(Object.fromEntries(scopes.map(
    (id: string, index: number): [string, unknown] => [id, [inventoryMember("step", 1, `step ${String(index)}`)]],
  ))), ""]);
  const discovered: SpawnSyncReturns<string> = run(["ui", "discover"]);
  assert.equal(discovered.status, 0, discovered.stdout + discovered.stderr);
  return { root, scope, run };
}

// @verifies scn.uiverification.d39905ece00a.e2e
void test("approves exactly the UI mappings the summary showed", async (context: TestContext): Promise<void> => {
  const { root, run }: PlannedUIJourney = await threeScopeUIJourney(context, "stele-cli-ui-summary-");
  const shown: SpawnSyncReturns<string> = run(["ui", "approve", "--show"]);
  assert.equal(shown.status, 0, shown.stdout + shown.stderr);
  assert.match(shown.stdout, /3 UI mappings to decide/v);
  const digest: string = shownUIDigest(shown.stdout);
  assert.match(shown.stdout, new RegExp(`stele ui approve --change checkout --all --expect-digest ${digest}`, "v"));
  const approved: SpawnSyncReturns<string> = run(["ui", "approve", "--all", "--expect-digest", digest, "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);
  assert.equal((approved.stdout.match(/✓ approved UI mapping ui\.checkout\.[0-9a-f]{12} by Tester \(via cli\)/gv) ?? []).length, 3);
  interface LoggedDecision { readonly kind?: string; readonly reviewDigest: string; readonly entries: unknown[] }
  const log: { schemaVersion: number; decisions: LoggedDecision[] } =
    JSON.parse(await fs.readFile(path.join(root, "openspec/changes/checkout/approval-log.json"), "utf8")) as
    { schemaVersion: number; decisions: LoggedDecision[] };
  assert.equal(log.schemaVersion, 2);
  const decisions: LoggedDecision[] = log.decisions.filter(
    (decision: LoggedDecision): boolean => decision.kind === "ui-mapping",
  );
  assert.equal(decisions.length, 1);
  const [decision]: LoggedDecision[] = decisions;
  assert.ok(decision !== undefined);
  assert.equal(decision.reviewDigest, digest);
  assert.equal(decision.entries.length, 3);
  for (const entry of decision.entries) {
    assert.match(JSON.stringify(entry), /"digest":"sha256:[0-9a-f]{64}","inventoryDigest":"sha256:[0-9a-f]{64}"/v);
  }

  const other: PlannedUIJourney = await threeScopeUIJourney(context, "stele-cli-ui-summary-stale-");
  const otherShown: SpawnSyncReturns<string> = other.run(["ui", "approve", "--show"]);
  assert.equal(otherShown.status, 0, otherShown.stderr);
  const planPath: string = path.join(other.root, "openspec/changes/checkout/ui-verification-plan.json");
  const plan: string = await fs.readFile(planPath, "utf8");
  const logPath: string = path.join(other.root, "openspec/changes/checkout/approval-log.json");
  const levelsLog: string = await fs.readFile(logPath, "utf8");
  await writeProjectFile(other.root, "adapter-inventory.json", [JSON.stringify(Object.fromEntries(
    [...plan.matchAll(/ui\.checkout\.[0-9a-f]{12}/gv)].map((match: RegExpExecArray): [string, unknown] =>
      [match[0], [inventoryMember("step", 1, `changed ${match[0]}`)]]),
  )), ""]);
  const rediscovered: SpawnSyncReturns<string> = other.run(["ui", "discover"]);
  assert.equal(rediscovered.status, 0, rediscovered.stdout + rediscovered.stderr);
  const refused: SpawnSyncReturns<string> = other.run([
    "ui", "approve", "--all", "--expect-digest", shownUIDigest(otherShown.stdout), "--by", "Tester",
  ]);
  assert.equal(refused.status, 2, refused.stdout);
  assert.equal(await fs.readFile(planPath, "utf8"), plan);
  assert.equal(await fs.readFile(logPath, "utf8"), levelsLog);
  await assert.rejects(fs.stat(path.join(other.root, "openspec/changes/checkout/ui-inventories")));
});

// @verifies scn.uiverification.cc1fe22b46de.e2e
void test("runs the UI verification journey", async (context: TestContext): Promise<void> => {
  const { root, scope, run }: PlannedUIJourney = await discoveredUIJourney(context, "stele-cli-ui-");
  const approved: SpawnSyncReturns<string> = run(["ui", "approve", "--all", "--yes", "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);
  assert.match(approved.stdout, /✓ approved UI mapping ui\.checkout\.[0-9a-f]{12} by Tester \(via cli\)/v);

  // The provider changes one component and adds a checkpoint.
  await writeProjectFile(root, "adapter-inventory.json", [JSON.stringify({
    [scope]: [inventoryMember("cart", 1, "cart v2"), inventoryMember("payment", 2, "payment v1"),
      inventoryMember("review", 3, "review v1")],
  }), ""]);
  const refreshed: SpawnSyncReturns<string> = run(["ui", "discover"]);
  assert.equal(refreshed.status, 0, refreshed.stdout + refreshed.stderr);
  assert.match(refreshed.stdout, /changed against its approved inventory: added review; changed cart/v);
  const staleCheck: SpawnSyncReturns<string> = run(["verify", "--stage", "proposal", "--json"]);
  assert.equal(staleCheck.status, 1, staleCheck.stdout);
  assert.match(staleCheck.stdout, /UI_MAPPING_APPROVAL_STALE/v);
  const summary: SpawnSyncReturns<string> = run(["ui", "approve", "--show"]);
  assert.equal(summary.status, 0, summary.stdout + summary.stderr);
  const reapproved: SpawnSyncReturns<string> = run([
    "ui", "approve", "--confirmed-in-chat", "--expect-digest", shownUIDigest(summary.stdout), "--by", "Tester",
  ]);
  assert.equal(reapproved.status, 0, reapproved.stdout + reapproved.stderr);
  assert.match(reapproved.stdout, /via agent-confirmed/v);

  const captured: SpawnSyncReturns<string> = run(["ui", "capture", scope]);
  assert.equal(captured.status, 0, captured.stdout + captured.stderr);
  assert.equal((captured.stdout.match(/✓ passed/gv) ?? []).length, 6);
  const shown: SpawnSyncReturns<string> = run(["ui", "show", "--color", "never"]);
  assert.equal(shown.status, 0, shown.stderr);
  assert.match(shown.stdout, /presents {4}src\/flow\.mts:1 checkoutFlow/v);
  assert.match(shown.stdout, /3\. review {2}checkpoint {2}review\n {4}✓ passed {7}light · render {2}expected artifacts\/ui\//v);
  assert.match(shown.stdout, /UI verdict: passed/v);

  const validated: SpawnSyncReturns<string> = run(["validate", "--json"]);
  assert.equal(validated.status, 0, validated.stdout + validated.stderr);
  const result: unknown = JSON.parse(validated.stdout);
  assert.ok(isRecord(result) && isRecord(result.verdicts));
  assert.equal(result.verdicts.ui, "passed");
  assert.equal(result.verdict, "pass");
});

// @verifies scn.uiverification.fd486743fca9.e2e
void test("previews a UI mapping before it is approved", async (context: TestContext): Promise<void> => {
  const { root, scope, run }: PlannedUIJourney = await discoveredUIJourney(context, "stele-cli-ui-preview-");
  const refused: SpawnSyncReturns<string> = run(["ui", "capture", scope]);
  assert.equal(refused.status, 2, refused.stdout + refused.stderr);
  assert.match(refused.stderr, /review and approve it before capturing, or preview it with --preview/v);

  const previewed: SpawnSyncReturns<string> = run(["ui", "capture", "--preview"]);
  assert.equal(previewed.status, 0, previewed.stdout + previewed.stderr);
  assert.match(previewed.stdout, /· ui capture --preview · change checkout\nPreview of current inventories, stored in artifacts\/ui\/preview\/results\.json/v);
  assert.equal((previewed.stdout.match(/✓ passed {7}preview ui\.checkout\./gv) ?? []).length, 4);
  const request: string = /Request: (?<path>\S+)/v.exec(previewed.stdout)?.groups?.path ?? "";
  assert.match(request, /^artifacts\/ui\/preview\/requests\//v);
  const written: unknown = JSON.parse(await fs.readFile(path.join(root, request), "utf8"));
  assert.ok(isRecord(written));
  assert.equal(written.preview, true);
  await assert.rejects(fs.stat(path.join(root, "artifacts/ui/results.json")));

  const shown: SpawnSyncReturns<string> = run(["ui", "show", "--color", "never"]);
  assert.equal(shown.status, 0, shown.stderr);
  assert.match(shown.stdout, /approval {4}pending/v);
  assert.match(shown.stdout, /Preview captures \(mapping not approved\)\n {4}✓ passed {7}cart · light · render {2}expected artifacts\/ui\/preview\/captures\//v);
  const verified: SpawnSyncReturns<string> = run(["verify", "--stage", "proposal", "--json"]);
  assert.equal(verified.status, 1, verified.stdout);
  assert.match(verified.stdout, /UI_MAPPING_UNAPPROVED/v);
});

// @verifies scn.appmap.f89309067527.e2e
void test("prints the app map and writes it to a file", async (context: TestContext): Promise<void> => {
  const { root, scope, run }: PlannedUIJourney = await discoveredUIJourney(context, "stele-cli-ui-map-");
  const summary: SpawnSyncReturns<string> = run(["ui", "map"]);
  assert.equal(summary.status, 0, summary.stdout + summary.stderr);
  assert.match(summary.stdout, /· ui map · /v);
  assert.match(summary.stdout, /0 apps · 2 screens \(0 specified, 2 planned, 0 unspecified\) · 1 flow · 0 components · 0 elements\n/v);
  assert.match(summary.stdout, /\nShared: 1 capability · Overlays: 1 change overlay\n/v);
  assert.match(summary.stdout, /\nGaps: 0 unspecified-screen · 0 inventory-missing · 4 design-missing · 0 capture-missing · 0 unrecorded-route · 0 unrecorded-screen\nRecord: none\nCatalog: absent\n/v);

  const json: SpawnSyncReturns<string> = run(["ui", "map", "--json"]);
  assert.equal(json.status, 0, json.stdout + json.stderr);
  const map: unknown = JSON.parse(json.stdout);
  assert.ok(isRecord(map) && isArray(map.screens) && isArray(map.flows) && isArray(map.apps) && isArray(map.overlays));
  assert.equal(map.schemaVersion, 1);
  assert.equal(map.screens.length, 2);
  const flow: unknown = map.flows[0];
  assert.ok(isRecord(flow));
  assert.equal(flow.uiScope, scope);
  assert.equal(flow.origin, "scope");

  const written: SpawnSyncReturns<string> = run(["ui", "map", "--json", "--output-file", "map.json"]);
  assert.equal(written.status, 0, written.stdout + written.stderr);
  assert.equal(written.stdout, json.stdout);
  assert.equal(await fs.readFile(path.join(root, "map.json"), "utf8"), json.stdout);
});

// @verifies scn.appmap.d1fa303c173c.e2e
void test("passes a consistent record and leaves verify alone", async (context: TestContext): Promise<void> => {
  const { root, run }: PlannedUIJourney = await discoveredUIJourney(context, "stele-cli-ui-map-check-");
  const without: SpawnSyncReturns<string> = run(["verify"]);
  const empty: SpawnSyncReturns<string> = run(["ui", "map", "check"]);
  assert.equal(empty.status, 0, empty.stdout + empty.stderr);
  assert.match(empty.stdout, /There is no recorded app map to check\./v);

  const source = "export const cart = 1;\n";
  await writeProjectFile(root, "src/cart.ts", [source]);
  const digest: string = "sha256:" + createHash("sha256").update(source).digest("hex");
  const entries: readonly Record<string, unknown>[] = [
    { kind: "header", schemaVersion: 1, revision: "4f2a9c1", explorer: "e2e explorer 1" },
    { kind: "screen", id: "cart", title: "Cart", route: "/cart", source: { path: "src/cart.ts", digest } },
    { kind: "screen", id: "payment", title: "Payment" },
    { kind: "edge", from: "cart", to: "payment", action: { kind: "tap", label: "Pay" } },
    { kind: "flow", id: "checkout", title: "Checkout", steps: [{ screen: "cart" }, { screen: "payment" }] },
  ];
  await writeProjectFile(root, "openspec/app-map/record.jsonl", entries.map((entry: Record<string, unknown>): string => JSON.stringify(entry)).concat([""]));

  const checked: SpawnSyncReturns<string> = run(["ui", "map", "check"]);
  assert.equal(checked.status, 0, checked.stdout + checked.stderr);
  assert.match(checked.stdout, /consistent with the specifications/v);
  const normalized: SpawnSyncReturns<string> = run(["ui", "map", "normalize"]);
  assert.equal(normalized.status, 0, normalized.stdout + normalized.stderr);
  assert.match(normalized.stdout, /already canonical/v);
  assert.equal(run(["verify"]).stdout, without.stdout);

  await writeProjectFile(root, "src/cart.ts", ["export const cart = 2;\n"]);
  const stale: SpawnSyncReturns<string> = run(["ui", "map", "check"]);
  assert.equal(stale.status, 1, stale.stdout + stale.stderr);
  assert.match(stale.stdout, /APP_MAP_SOURCE_STALE/v);
  assert.equal(run(["verify"]).stdout, without.stdout);
});

// @verifies scn.appmap.6b552db7c26e.integration
void test("selects the target records an app map check covers", async (context: TestContext): Promise<void> => {
  const { root, run }: PlannedUIJourney = await discoveredUIJourney(context, "stele-cli-ui-map-targets-");
  const config = { schemaVersion: 1, change: "checkout", targets: { a: { paths: ["a/**"] }, b: { paths: ["b/**"] } },
    ui: { adapter: { command: ["node", path.join(ROOT, "tests/fixtures/ui-adapter.mjs")] },
      apps: { declare: [{ path: "checkout", targets: ["a", "b"] }] } } };
  await writeProjectFile(root, "stele.config.json", [JSON.stringify(config), ""]);
  const source = "export const home = 1;\n";
  await writeProjectFile(root, "a/home.ts", [source]);
  await writeProjectFile(root, "b/home.ts", [source]);
  const digest: string = "sha256:" + createHash("sha256").update(source).digest("hex");
  const record = (target: string): string[] => [
    { kind: "header", schemaVersion: 1, revision: "4f2a9c1", explorer: "e2e explorer 1", target },
    { kind: "screen", id: "home", title: "Home", source: { path: `${target}/home.ts`, digest } },
  ].map((entry: Record<string, unknown>): string => JSON.stringify(entry)).concat([""]);
  await writeProjectFile(root, "openspec/app-map/record.a.jsonl", record("a"));
  await writeProjectFile(root, "openspec/app-map/record.b.jsonl", record("b"));
  await writeProjectFile(root, "b/home.ts", ["export const home = 2;\n"]);

  // The record of b has a stale source file, so selecting a reports nothing and selecting b reports it.
  const selected: SpawnSyncReturns<string> = run(["ui", "map", "check", "--target", "a"]);
  assert.equal(selected.status, 0, selected.stdout + selected.stderr);
  assert.match(selected.stdout, /openspec\/app-map\/record\.a\.jsonl/v);
  assert.doesNotMatch(selected.stdout, /record\.b\.jsonl|APP_MAP_SOURCE_STALE/v);
  const other: SpawnSyncReturns<string> = run(["ui", "map", "check", "--target", "b"]);
  assert.equal(other.status, 1, other.stdout + other.stderr);
  assert.match(other.stdout, /APP_MAP_SOURCE_STALE/v);

  // A target no configuration names stops the command before it checks anything.
  const unknown: SpawnSyncReturns<string> = run(["ui", "map", "check", "--target", "z"]);
  assert.equal(unknown.status, 2, unknown.stdout + unknown.stderr);
  assert.equal(unknown.stdout, "");
  assert.match(unknown.stderr, /unknown target "z"/v);
});

// @verifies scn.appmap.21d616f25fd9.e2e
void test("refuses a scoped app map request", async (context: TestContext): Promise<void> => {
  const { scope, run }: PlannedUIJourney = await discoveredUIJourney(context, "stele-cli-ui-map-scoped-");
  for (const [args, message] of [
    [["--change", "checkout"], /--change selects one scope/v],
    [[scope], /covers the whole project/v],
  ] as const) {
    const refused: SpawnSyncReturns<string> = run(["ui", "map", ...args]);
    assert.equal(refused.status, 2, refused.stdout + refused.stderr);
    assert.equal(refused.stdout, "");
    assert.match(refused.stderr, message);
  }
});

// @verifies scn.ids.f66a12f01e2d.e2e
void test("migrates to hidden identities without staling approvals or results", async (context: TestContext): Promise<void> => {
  const { root, run }: PlannedUIJourney = await discoveredUIJourney(context, "stele-cli-migrate-");
  const approved: SpawnSyncReturns<string> = run(["ui", "approve", "--all", "--yes", "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);
  const tested: SpawnSyncReturns<string> = run(["test"]);
  assert.equal(tested.status, 0, tested.stdout + tested.stderr);
  const observe = (): string[] => [["verify", "--json"], ["index"], ["ui", "show", "--color", "never"]].map(
    (args: string[]): string => run(args).stdout.replaceAll(/"v[12]"/gv, '"v?"'),
  );
  const before: string[] = observe();
  const spec: string = path.join(root, "openspec/changes/checkout/specs/checkout/spec.md");
  const original: string = await fs.readFile(spec, "utf8");

  const migrated: SpawnSyncReturns<string> = run(["ids", "--migrate"]);
  assert.equal(migrated.status, 0, migrated.stdout + migrated.stderr);
  assert.match(migrated.stdout, /✓ migrated 1 specification files to format version 2/v);
  const converted: string = await fs.readFile(spec, "utf8");
  assert.equal(converted, original.replace("spec v1", "spec v2")
    .replace("Verification-ID: req.checkout.0123456789ab", "<!-" + "- id: req.checkout.0123456789ab -->")
    .replace("Verification-ID: scn.checkout.abcdef012345", "<!-" + "- id: scn.checkout.abcdef012345 -->"));

  const after: string[] = observe();
  assert.deepEqual(after, before);
  assert.doesNotMatch(after[0] ?? "", /PLAN_APPROVAL_STALE|PLAN_UNAPPROVED|UI_MAPPING_APPROVAL_STALE|UI_MAPPING_UNAPPROVED|EXECUTION_STALE/v);
  assert.match(after[0] ?? "", /"outcome": "passed"/v);
});

// @verifies scn.designcoverage.8b6d6fac6613.e2e
void test("shows design coverage at plan review", async (context: TestContext): Promise<void> => {
  const { root, scope, run }: PlannedUIJourney = await discoveredUIJourney(context, "stele-cli-ui-coverage-");
  await writeProjectFile(root, "design/cart-light.png", ["cart light"]);
  const cartLight: string = "sha256:" + createHash("sha256").update("cart light").digest("hex");
  await writeProjectFile(root, "adapter-inventory.json", [JSON.stringify({
    [scope]: [
      { ...inventoryMember("cart", 1, "cart v1"), designs: { light: { locator: "design/cart-light.png", digest: cartLight } } },
      { ...inventoryMember("payment", 2, "payment v1"), designs: { dark: { notApplicable: "Payment has one theme." } } },
    ],
  }), ""]);
  const discovered: SpawnSyncReturns<string> = run(["ui", "discover"]);
  assert.equal(discovered.status, 0, discovered.stdout + discovered.stderr);

  const shown: SpawnSyncReturns<string> = run(["ui", "show", "--phase", "plan", "--json"]);
  assert.equal(shown.status, 0, shown.stderr);
  const review: unknown = JSON.parse(shown.stdout);
  assert.ok(isRecord(review) && isArray(review.uiScopes));
  const shownScope: unknown = review.uiScopes[0];
  assert.ok(isRecord(shownScope) && isRecord(shownScope.designCoverage));
  const coverage: Record<string, unknown> = shownScope.designCoverage;
  assert.deepEqual(coverage.counts, { present: 1, missingRequired: 0, missingOptional: 2, notApplicable: 1 });
  assert.ok(isArray(coverage.rows) && coverage.rows.length === 2);
  assert.ok(isRecord(coverage.recording));
  assert.doesNotMatch(shown.stdout, /"captures"/v);

  const human: SpawnSyncReturns<string> = run(["ui", "show", "--phase", "plan", "--color", "never"]);
  assert.equal(human.status, 0, human.stderr);
  assert.match(human.stdout, /\n {4}1\. cart {2}light ✓ present · dark ○ missing-optional\n/v);
  assert.match(human.stdout, /\n {4}2\. payment {2}light ○ missing-optional · dark – not-applicable \(Payment has one theme\.\)\n/v);
  assert.match(human.stdout, /\n {4}recording {2}light – not-applicable · dark – not-applicable · design design\/checkout\.png\n/v);
});

// @verifies scn.uiverification.e0d99391f32f.e2e
void test("produces the output of the previous release without a UI plan", async (context: TestContext): Promise<void> => {
  const root: string = await uiChangeFixture(context, "stele-cli-no-ui-");
  const published: string = path.join(ROOT, "node_modules/stele-published/bin/stele");
  const run = (binary: string, args: readonly string[]): SpawnSyncReturns<string> =>
    spawnSync(binary, [...args, "--root", root], { cwd: ROOT, encoding: "utf8", env: testEnvironment() });
  const approved: SpawnSyncReturns<string> = run(published, ["approve", "--change", "checkout", "--all", "--yes", "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);

  const outputs = async (binary: string): Promise<readonly string[]> => {
    await fs.rm(path.join(root, "artifacts"), { recursive: true, force: true });
    const version: string = run(binary, ["--version"]).stdout.trim();
    return [
      run(binary, ["verify", "--change", "checkout", "--stage", "proposal", "--json"]),
      run(binary, ["verify", "--change", "checkout", "--color", "never"]),
      run(binary, ["test", "--change", "checkout", "--json"]),
      run(binary, ["validate", "--change", "checkout", "--json"]),
      run(binary, ["verify", "--change", "checkout", "--json"]),
      run(binary, ["index", "--change", "checkout"]),
    ].map((result: SpawnSyncReturns<string>): string =>
      `${String(result.status)}\n${result.stdout.replaceAll(version, "<version>")}`);
  };
  const previous: readonly string[] = (await outputs(published)).map(withoutLanguageAdapterChanges);
  const current: readonly string[] = (await outputs(path.join(ROOT, "dist/stele"))).map(withoutLanguageAdapterChanges);
  assert.deepEqual(current, previous);
  assert.match(current[3] ?? "", /^0\n/v);
  assert.doesNotMatch(current.join("\n"), /"ui"|uiScopes|UI captures/v);
  const shown: SpawnSyncReturns<string> = run(path.join(ROOT, "dist/stele"), ["ui", "show", "--change", "checkout"]);
  assert.equal(shown.status, 0, shown.stderr);
  assert.match(shown.stdout, /The change checkout has no UI plan/v);
});

interface CommandResult {
  readonly status: number | null;
  readonly stdout: string;
  readonly stderr: string;
}

// runAsync runs the built executable without blocking this process, so an
// in-process HTTP fake can answer it.
function runAsync(args: readonly string[], env: NodeJS.ProcessEnv): Promise<CommandResult> {
  return new Promise((resolve: (result: CommandResult) => void): void => {
    const child = spawn(path.join(ROOT, "dist/stele"), args, { cwd: ROOT, env });
    let stdout = "";
    let stderr = "";
    child.stdout.on("data", (chunk: Buffer): void => { stdout += chunk.toString("utf8"); });
    child.stderr.on("data", (chunk: Buffer): void => { stderr += chunk.toString("utf8"); });
    child.on("close", (status: number | null): void => { resolve({ status, stdout, stderr }); });
  });
}

interface FakeStorage {
  readonly endpoint: string;
  readonly requests: string[];
  readonly objects: Map<string, Buffer>;
}

// startFakeStorage serves the path-style S3 subset Stele uses: HEAD, and PUT
// with If-None-Match. It counts every request, so a test can prove there was
// none.
async function startFakeStorage(context: TestContext): Promise<FakeStorage> {
  const requests: string[] = [];
  const objects = new Map<string, Buffer>();
  const server: Server = createServer((request: IncomingMessage, response: ServerResponse): void => {
    const key: string = (request.url ?? "").replace(/^\/stele-artifacts\//v, "");
    requests.push(`${request.method ?? ""} ${key}`);
    const chunks: Buffer[] = [];
    request.on("data", (chunk: Buffer): void => { chunks.push(chunk); });
    request.on("end", (): void => {
      const signed: boolean = (request.headers.authorization ?? "").startsWith("AWS4-HMAC-SHA256 Credential=");
      if (!signed) {
        response.writeHead(403).end();
      } else if (request.method === "HEAD") {
        response.writeHead(objects.has(key) ? 200 : 404).end();
      } else if (request.method === "PUT" && objects.has(key) && request.headers["if-none-match"] === "*") {
        response.writeHead(412).end();
      } else if (request.method === "PUT") {
        objects.set(key, Buffer.concat(chunks));
        response.writeHead(200).end();
      } else {
        response.writeHead(405).end();
      }
    });
  });
  await new Promise<void>((resolve: () => void): void => { server.listen(0, "127.0.0.1", resolve); });
  context.after((): Promise<void> => new Promise((resolve: () => void): void => { server.close((): void => { resolve(); }); }));
  const address: AddressInfo | string | null = server.address();
  assert.ok(address !== null && typeof address === "object");
  return { endpoint: `http://127.0.0.1:${String(address.port)}`, requests, objects };
}

// A Playwright stand-in: it records a video attachment and writes a
// Playwright JSON report for the `pays` journey.
const fakePlaywrightScript: readonly string[] = [
  'import { mkdirSync, writeFileSync } from "node:fs";',
  'import path from "node:path";',
  'const video = path.resolve("test-results/pays/video.webm");',
  "mkdirSync(path.dirname(video), { recursive: true });",
  'writeFileSync(video, "recording of the pays journey");',
  "writeFileSync(process.env.PLAYWRIGHT_JSON_OUTPUT_FILE, JSON.stringify({ errors: [], suites: [{",
  '  title: "journeys/checkout.spec.ts", file: "journeys/checkout.spec.ts", suites: [], specs: [{',
  '    title: "pays", tests: [{ status: "expected", results: [{ attachments: [',
  '      { name: "video", contentType: "video/webm", path: video }] }] }] }] }] }));',
  "",
];

// storageJourney is a change whose unit and Playwright evidence is approved,
// optionally with artifact storage at endpoint and an upload mode.
async function storageJourney(
  context: TestContext, prefix: string, endpoint: string | undefined, upload?: string,
): Promise<string> {
  const root: string = await uiChangeFixture(context, prefix);
  const scenario = "scn.checkout.abcdef012345";
  await writeProjectFile(root, "openspec/changes/checkout/linkage-plan.json", [JSON.stringify({
    schemaVersion: 2,
    changeId: "checkout",
    scenarios: { [scenario]: { evidence: [
      { id: `${scenario}.unit`, level: "unit", rationale: "Pure logic." },
      { id: `${scenario}.e2e`, level: "e2e", rationale: "The storefront journey." },
    ] } },
  }, null, 2), ""]);
  await writeProjectFile(root, "e2e/package.json", ['{"name":"e2e","type":"module"}', ""]);
  await writeProjectFile(root, "e2e/journeys/checkout.spec.ts", [
    'import { test } from "@playwright/test";', "// @" + `verifies ${scenario}.e2e`, 'test("pays", async () => {});', "",
  ]);
  await writeProjectFile(root, "scripts/playwright.mjs", fakePlaywrightScript);
  await writeProjectFile(root, "stele.config.json", [JSON.stringify({
    schemaVersion: 1,
    change: "checkout",
    runners: [{ runner: "playwright", match: ["e2e/**/*.spec.ts"], command: ["node", path.join(root, "scripts/playwright.mjs")] }],
    ...endpoint === undefined ? {} : {
      artifactStorage: {
        type: "s3", endpoint, region: "eu-west-1", bucket: "stele-artifacts", prefix: "ci", pathStyle: true,
        ...upload === undefined ? {} : { upload },
      },
    },
  }), ""]);
  const approved: SpawnSyncReturns<string> = cli(["approve", "--change", "checkout", "--all", "--yes", "--by", "Tester", "--root", root]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);
  return root;
}

const storageCredentials: Readonly<Record<string, string>> = {
  AWS_ACCESS_KEY_ID: "STELECLIACCESSKEY001",
  AWS_SECRET_ACCESS_KEY: "stele-cli-secret-never-printed",
  AWS_SESSION_TOKEN: "stele-cli-session-never-printed",
};

// @verifies scn.artifactstorage.fad26b1731e5.e2e
void test("keeps projects without artifact storage unchanged", async (context: TestContext): Promise<void> => {
  const storage: FakeStorage = await startFakeStorage(context);
  // Any request would go through this proxy, and it counts as one.
  const proxy = { HTTP_PROXY: storage.endpoint, HTTPS_PROXY: storage.endpoint, NO_PROXY: "" };
  const root: string = await storageJourney(context, "stele-cli-no-storage-", undefined);
  const environment: NodeJS.ProcessEnv = { ...testEnvironment(), ...proxy, ...storageCredentials };
  const tested: CommandResult = await runAsync(["test", "--change", "checkout", "--root", root], environment);
  assert.equal(tested.status, 0, tested.stdout + tested.stderr);
  const evidence: string = await fs.readFile(path.join(root, "artifacts/test-results.json"), "utf8");
  assert.match(evidence, /"name": "video",\n\s+"contentType": "video\/webm",\n\s+"path": "test-results\/pays\/video\.webm"\n\s+\}/v);
  const stored: unknown = JSON.parse(evidence);
  assert.ok(isRecord(stored));
  // Input sets carry their own digest; only attachments must stay unchanged.
  assert.doesNotMatch(JSON.stringify({ ...stored, inputSets: undefined }), /"digest"|"bytes"|"remote"/v);
  const verified: CommandResult = await runAsync(["verify", "--change", "checkout", "--json", "--root", root], environment);
  assert.equal(verified.status, 0, verified.stderr);
  assert.doesNotMatch(verified.stdout, /artifact|remote/v);
  const pushed: CommandResult = await runAsync(["artifacts", "push", "--root", root], environment);
  assert.equal(pushed.status, 2);
  assert.match(pushed.stderr, /artifact storage is not configured/v);
  assert.deepEqual(storage.requests, []);

  // Where the previous release runs the same commands, the output is the
  // same apart from the version.
  const plain: string = await uiChangeFixture(context, "stele-cli-no-storage-release-");
  const published: string = path.join(ROOT, "node_modules/stele-published/bin/stele");
  const run = (binary: string, args: readonly string[]): string => {
    const result: SpawnSyncReturns<string> = spawnSync(binary, [...args, "--root", plain],
      { cwd: ROOT, encoding: "utf8", env: testEnvironment() });
    return `${String(result.status)}\n${result.stdout.replaceAll(spawnSync(binary, ["--version"], { encoding: "utf8" }).stdout.trim(), "<version>")}`;
  };
  run(published, ["approve", "--change", "checkout", "--all", "--yes", "--by", "Tester"]);
  const outputs = async (binary: string): Promise<readonly string[]> => {
    await fs.rm(path.join(plain, "artifacts"), { recursive: true, force: true });
    return [
      run(binary, ["test", "--change", "checkout", "--json"]),
      run(binary, ["validate", "--change", "checkout", "--json"]),
      run(binary, ["verify", "--change", "checkout", "--json"]),
    ].map(withoutLanguageAdapterChanges);
  };
  assert.deepEqual(await outputs(path.join(ROOT, "dist/stele")), await outputs(published));
  assert.deepEqual(storage.requests, []);
});

// @verifies scn.artifactstorage.c61df96664e4.e2e
void test("pushes artifacts once to S3-compatible storage", async (context: TestContext): Promise<void> => {
  const storage: FakeStorage = await startFakeStorage(context);
  const root: string = await storageJourney(context, "stele-cli-storage-", storage.endpoint, "manual");
  const environment: NodeJS.ProcessEnv = { ...testEnvironment(), ...storageCredentials };
  const tested: CommandResult = await runAsync(["test", "--change", "checkout", "--root", root], environment);
  assert.equal(tested.status, 0, tested.stdout + tested.stderr);
  const digest: string = "sha256:" + createHash("sha256").update("recording of the pays journey").digest("hex");
  const key = `ci/sha256/${digest.slice("sha256:".length)}`;

  const first: CommandResult = await runAsync(["artifacts", "push", "--root", root], environment);
  assert.equal(first.status, 0, first.stdout + first.stderr);
  assert.match(first.stdout, new RegExp(`✓ uploaded +${digest} {2}test-results/pays/video\\.webm`, "v"));
  assert.deepEqual(storage.requests, [`HEAD ${key}`, `PUT ${key}`]);
  assert.equal(storage.objects.get(key)?.toString("utf8"), "recording of the pays journey");
  const evidence: string = await fs.readFile(path.join(root, "artifacts/test-results.json"), "utf8");
  assert.match(evidence, new RegExp(`"remote": \\{\\n\\s+"endpoint": "${storage.endpoint}",\\n\\s+"bucket": "stele-artifacts",\\n\\s+"key": "${key}"`, "v"));

  const second: CommandResult = await runAsync(["artifacts", "push", "--root", root, "--json"], environment);
  assert.equal(second.status, 0, second.stderr);
  assert.deepEqual(storage.requests.slice(2), [`HEAD ${key}`]);
  assert.equal(await fs.readFile(path.join(root, "artifacts/test-results.json"), "utf8"), evidence);
  const result: unknown = JSON.parse(second.stdout);
  assert.ok(isRecord(result) && isRecord(result.totals));
  assert.equal(result.totals.present, 1);
});

// @verifies scn.artifactstorage.9c9bd279f8c6.e2e
void test("stores what a test run records automatically", async (context: TestContext): Promise<void> => {
  const storage: FakeStorage = await startFakeStorage(context);
  const root: string = await storageJourney(context, "stele-cli-storage-auto-", storage.endpoint);
  const environment: NodeJS.ProcessEnv = { ...testEnvironment(), ...storageCredentials };
  const digest: string = "sha256:" + createHash("sha256").update("recording of the pays journey").digest("hex");
  const key = `ci/sha256/${digest.slice("sha256:".length)}`;
  const first: CommandResult = await runAsync(["test", "--change", "checkout", "--root", root], environment);
  assert.equal(first.status, 0, first.stdout + first.stderr);
  assert.doesNotMatch(first.stderr, /warning/v);
  assert.deepEqual(storage.requests, [`HEAD ${key}`, `PUT ${key}`]);
  assert.equal(storage.objects.get(key)?.toString("utf8"), "recording of the pays journey");
  const evidence: string = await fs.readFile(path.join(root, "artifacts/test-results.json"), "utf8");
  assert.match(evidence, new RegExp(`"remote": \\{\\n\\s+"endpoint": "${storage.endpoint}",\\n\\s+"bucket": "stele-artifacts",\\n\\s+"key": "${key}"`, "v"));

  const second: CommandResult = await runAsync(["test", "--change", "checkout", "--root", root, "--force"], environment);
  assert.equal(second.status, 0, second.stdout + second.stderr);
  assert.deepEqual(storage.requests.slice(2), [`HEAD ${key}`]);
  assert.match(await fs.readFile(path.join(root, "artifacts/test-results.json"), "utf8"), /"outcome": "passed"/v);
});

// @verifies scn.artifactstorage.f3f5124344ac.e2e
void test("keeps presigned artifact links out of records and logs", async (context: TestContext): Promise<void> => {
  const storage: FakeStorage = await startFakeStorage(context);
  const root: string = await storageJourney(context, "stele-cli-storage-ci-", storage.endpoint);
  const summary: string = path.join(root, "step-summary.md");
  const environment: NodeJS.ProcessEnv = {
    ...testEnvironment(), ...storageCredentials, GITHUB_ACTIONS: "true", GITHUB_STEP_SUMMARY: summary,
  };
  const outputs: string[] = [];
  const step = async (args: readonly string[]): Promise<CommandResult> => {
    const result: CommandResult = await runAsync([...args, "--root", root], environment);
    outputs.push(result.stderr);
    return result;
  };
  const tested: CommandResult = await step(["test", "--change", "checkout"]);
  outputs.push(tested.stdout);
  assert.equal(tested.status, 0, tested.stdout + tested.stderr);
  const pushed: CommandResult = await step(["artifacts", "push"]);
  outputs.push(pushed.stdout);
  assert.equal(pushed.status, 0, pushed.stdout + pushed.stderr);
  const digest: string = "sha256:" + createHash("sha256").update("recording of the pays journey").digest("hex");
  const linked: CommandResult = await step(["artifacts", "url", digest, "--expires", "10m"]);
  assert.equal(linked.status, 0, linked.stderr);
  const [mask, link] = linked.stdout.trim().split("\n");
  assert.equal(mask, `::add-mask::${link ?? ""}`);
  assert.match(link ?? "", /X-Amz-Signature=[0-9a-f]{64}/v);
  const verified: CommandResult = await step(["verify", "--change", "checkout", "--annotations", "github"]);
  outputs.push(verified.stdout);
  const reviewed: CommandResult = await step(["review", "--change", "checkout", "--json"]);
  outputs.push(reviewed.stdout);
  assert.equal(reviewed.status, 0, reviewed.stderr);

  const files: string[] = [];
  const walk = async (directory: string): Promise<void> => {
    for (const entry of await fs.readdir(directory, { withFileTypes: true })) {
      const full: string = path.join(directory, entry.name);
      if (entry.isDirectory() && entry.name !== "node_modules" && entry.name !== ".git") {
        await walk(full);
      } else if (entry.isFile()) {
        files.push(await fs.readFile(full, "utf8"));
      }
    }
  };
  await walk(root);
  for (const text of [...outputs, ...files]) {
    assert.doesNotMatch(text, /X-Amz-Signature=|X-Amz-Credential=|stele-cli-secret-never-printed|stele-cli-session-never-printed/v);
  }
});

const COMPATIBLE_FIXTURES: string = path.join(ROOT, "tests/fixtures/spec-links-compatible");

/** Builds a project without spec links: current specifications, an archived plan, and a change that modifies one requirement. */
async function linkFreeFixture(context: TestContext): Promise<string> {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-link-free-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const requirement = (title: string, id: string, text: string, scenario: string): readonly string[] => [
    `### Requirement: ${title}`, `Verification-ID: ${id}`, "", text, "",
    "#### Scenario: Save entered text", `Verification-ID: ${scenario}`, "",
    "- **WHEN** a user enters a todo", "- **THEN** the todo is saved", "",
  ];
  const add: readonly string[] = requirement("Add a todo", "req.todo.0123456789ab",
    "The application SHALL add a todo from entered text.", "scn.todo.abcdef012345");
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "openspec/config.yaml", ["schema: spec-driven", ""]);
  await writeProjectFile(root, "openspec/specs/todo/spec.md", [
    "<!-" + "- stele: spec v1 -->", "# todo Specification", "",
    "## Purpose", "Record the todos a user enters, so the user can manage the work later.", "",
    "## Requirements", "", ...add,
  ]);
  const archive = "openspec/changes/archive/2026-01-01-todo-basics";
  await writeProjectFile(root, `${archive}/specs/todo/spec.md`, ["<!-" + "- stele: spec v1 -->", "## ADDED Requirements", "", ...add]);
  const plan = (changeId: string, scenario: string): readonly string[] => [JSON.stringify({
    schemaVersion: 2, changeId,
    scenarios: { [scenario]: { evidence: [{ id: `${scenario}.unit`, level: "unit", rationale: "Pure logic." }] } },
  }, null, 2), ""];
  await writeProjectFile(root, `${archive}/linkage-plan.json`, plan("todo-basics", "scn.todo.abcdef012345"));
  const change = "openspec/changes/todo-edit";
  await writeProjectFile(root, `${change}/proposal.md`, ["## Why", "", "Users mistype todos and need to trim them.", ""]);
  await writeProjectFile(root, `${change}/design.md`, ["## Context", "", "Trim `req.todo.0123456789ab` input.", ""]);
  await writeProjectFile(root, `${change}/tasks.md`, ["## 1. Work", "", "- [ ] 1.1 Trim todos", ""]);
  await writeProjectFile(root, `${change}/specs/todo/spec.md`, [
    "<!-" + "- stele: spec v1 -->", "## MODIFIED Requirements", "",
    ...requirement("Add a todo", "req.todo.0123456789ab",
      "The application SHALL add a todo from entered text without surrounding whitespace.", "scn.todo.abcdef012345"),
  ]);
  await writeProjectFile(root, `${change}/linkage-plan.json`, plan("todo-edit", "scn.todo.abcdef012345"));
  await writeProjectFile(root, "src/todo.mts", [
    "// @" + "implements req.todo.0123456789ab",
    "export function addTodo(text: string): { text: string } { return { text: text.trim() }; }",
    "",
  ]);
  await writeProjectFile(root, "tests/todo.test.mts", [
    'import assert from "node:assert/strict";',
    'import test from "node:test";',
    'import { addTodo } from "../src/todo.mts";',
    "// @" + "verifies scn.todo.abcdef012345.unit",
    'void test("saves entered text", (): void => { assert.equal(addTodo(" ship ").text, "ship"); });',
    "",
  ]);
  return root;
}

// @verifies scn.speclinks.646dd7a196ab.e2e
// @verifies scn.linkindex.032df4365423.e2e
void test("produces the output of the build before spec links without links", async (context: TestContext): Promise<void> => {
  const root: string = await linkFreeFixture(context);
  const version: string = cli(["--version"]).stdout.trim();
  const outputs: Readonly<Record<string, SpawnSyncReturns<string>>> = {
    "validate-specs.txt": cli(["validate", "--specs", "--json", "--root", root]),
    "index-change.txt": cli(["index", "--change", "todo-edit", "--root", root]),
    "review-change.txt": cli(["review", "--change", "todo-edit", "--json", "--root", root]),
  };
  for (const [name, result] of Object.entries(outputs)) {
    const actual = `${String(result.status)}\n${result.stdout.replaceAll(version, "<version>").replaceAll(root, "<root>")}`;
    const recorded: string = path.join(COMPATIBLE_FIXTURES, name);
    if (process.env.STELE_RECORD_COMPATIBLE === "1") {
      await fs.mkdir(COMPATIBLE_FIXTURES, { recursive: true });
      await fs.writeFile(recorded, actual);
    }
    assert.equal(actual, await fs.readFile(recorded, "utf8"), name);
  }
  assert.doesNotMatch(Object.values(outputs).map((result: SpawnSyncReturns<string>): string => result.stdout).join("\n"),
    /reliesOn|reliedOnBy|reliesOnCapabilities|impact|SPEC_LINK|"note"|purpose/v);
});

// @verifies scn.speclinks.2a97be971cd2.e2e
void test("reports the requirements that rely on a modified requirement", async (context: TestContext): Promise<void> => {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-links-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  const reservation = "req.domainholds.aaaaaaaaaaaa";
  const scenario = "scn.domainholds.aaaaaaaaaaab";
  const requirement = (title: string, id: string, text: string, scenarioID: string, ...meta: readonly string[]): readonly string[] => [
    `### Requirement: ${title}`, `Verification-ID: ${id}`, ...meta, "", `The platform SHALL ${text}.`, "",
    `#### Scenario: ${title}`, `Verification-ID: ${scenarioID}`, "", "- **WHEN** it happens", `- **THEN** ${text}`, "",
  ];
  const current = (capability: string, lines: readonly string[]): readonly string[] => [
    "<!-" + "- stele: spec v1 -->", `# ${capability} Specification`, "",
    "## Purpose", `Describe the ${capability} behavior that the platform builds on.`, "", "## Requirements", "", ...lines,
  ];
  const relies = `Relies on: ${reservation} (Hold a reservation for seven days)`;
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, "openspec/config.yaml", ["schema: spec-driven", ""]);
  await writeProjectFile(root, "openspec/specs/domain/holds/spec.md", current("domain/holds",
    requirement("Hold a reservation for seven days", reservation, "hold a reservation for seven days", scenario)));
  await writeProjectFile(root, "openspec/specs/storefront/holds/spec.md", current("storefront/holds",
    requirement("Show the holds of a reader", "req.storefrontholds.cccccccccccc", "show the holds of a reader",
      "scn.storefrontholds.cccccccccccd", relies)));
  await writeProjectFile(root, "openspec/specs/admin/holds/spec.md", current("admin/holds",
    requirement("List expired holds", "req.adminholds.dddddddddddd", "list expired holds", "scn.adminholds.ddddddddddde", relies)));
  const change = "openspec/changes/reprice";
  await writeProjectFile(root, `${change}/proposal.md`, ["## Why", "", "Holds expire on the tenth day.", ""]);
  await writeProjectFile(root, `${change}/tasks.md`, ["## 1. Work", "", "- [ ] 1.1 Move the hold day", ""]);
  await writeProjectFile(root, `${change}/specs/domain/holds/spec.md`, [
    "<!-" + "- stele: spec v1 -->", "## MODIFIED Requirements", "",
    ...requirement("Hold a reservation for seven days", reservation, "hold a reservation for ten days", scenario),
  ]);
  await writeProjectFile(root, `${change}/linkage-plan.json`, [JSON.stringify({
    schemaVersion: 2, changeId: "reprice",
    scenarios: { [scenario]: { evidence: [{ id: `${scenario}.unit`, level: "unit", rationale: "Pure logic." }] } },
  }, null, 2), ""]);
  await writeProjectFile(root, "src/reservation.mts", [
    "// @" + `implements ${reservation}`, "export function holdDay(): number { return 5; }", "",
  ]);
  await writeProjectFile(root, "tests/reservation.test.mts", [
    'import assert from "node:assert/strict";', 'import test from "node:test";',
    'import { holdDay } from "../src/reservation.mts";',
    "// @" + `verifies ${scenario}.unit`,
    'void test("deals on the fifth", (): void => { assert.equal(holdDay(), 5); });', "",
  ]);
  const approved: SpawnSyncReturns<string> = cli(["approve", "--root", root, "--change", "reprice", "--all", "--yes", "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);

  const human: SpawnSyncReturns<string> = cli(["verify", "--root", root, "--change", "reprice", "--color", "never"]);
  assert.equal(human.status, 0, human.stdout + human.stderr);
  assert.match(human.stdout, new RegExp([
    String.raw`  SPEC_LINK_UPSTREAM_CHANGED ×2  The change modifies a requirement that other requirements rely on\.`,
    String.raw`    → Fix: [^\n]+`,
    String.raw`    req\.domainholds\.aaaaaaaaaaaa  Hold a reservation for seven days  openspec/changes/reprice/specs/domain/holds/spec\.md:4`,
    String.raw`      relied on by req\.adminholds\.dddddddddddd "List expired holds" \(admin/holds\)`,
    String.raw`      relied on by req\.storefrontholds\.cccccccccccc "Show the holds of a reader" \(storefront/holds\)`,
  ].join("\n"), "v"));

  const summarized: SpawnSyncReturns<string> = cli([
    "verify", "--root", root, "--change", "reprice", "--summary-file", "out/summary.md", "--step-summary=never",
  ]);
  assert.equal(summarized.status, 0, summarized.stdout + summarized.stderr);
  assert.match(await fs.readFile(path.join(root, "out/summary.md"), "utf8"),
    /SPEC_LINK_UPSTREAM_CHANGED[^\n]*×2[\s\S]*relied on by req\.adminholds\.dddddddddddd/v);

  const json: SpawnSyncReturns<string> = cli(["verify", "--root", root, "--change", "reprice", "--json"]);
  assert.equal(json.status, 0, json.stdout + json.stderr);
  const document: unknown = JSON.parse(json.stdout);
  assert.ok(isRecord(document) && isArray(document.diagnostics));
  const upstream: readonly unknown[] = document.diagnostics.filter((item: unknown): boolean =>
    isRecord(item) && item.code === "SPEC_LINK_UPSTREAM_CHANGED");
  assert.deepEqual(upstream.map((item: unknown): unknown => isRecord(item) ? [item.severity, item.identityId] : null), [
    ["warning", reservation], ["warning", reservation],
  ]);
  assert.match(upstream.map((item: unknown): string => isRecord(item) ? String(item.message) : "").join("\n"),
    /^req\.adminholds\.dddddddddddd "List expired holds" in admin\/holds relies on req\.domainholds\.aaaaaaaaaaaa/v);
});

// standInClaude writes a `claude` executable that saves its standard input
// and arguments beside itself and prints a Claude Code JSON result.
async function standInClaude(directory: string, result: string): Promise<void> {
  const reply: string = JSON.stringify({
    type: "result", is_error: false, result, modelUsage: { "claude-stand-in": {} },
  });
  await fs.writeFile(path.join(directory, "reply.json"), reply);
  await fs.writeFile(path.join(directory, "claude"), [
    "#!/bin/sh",
    `cat > '${path.join(directory, "prompt.txt")}'`,
    `printf '%s\\n' "$@" > '${path.join(directory, "arguments.txt")}'`,
    `cat '${path.join(directory, "reply.json")}'`,
    "",
  ].join("\n"), { mode: 0o755 });
}

// @verifies scn.advisoryreview.1ca678115fae.e2e
void test("runs the example Claude Code advisor through stele advise", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const bin: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-claude-"));
  context.after((): Promise<void> => fs.rm(bin, { recursive: true }));
  const advisor: string = path.join(ROOT, "scripts/advisory/claude-advisor.mjs");
  await fs.writeFile(path.join(root, "stele.config.json"), JSON.stringify({
    schemaVersion: 1, adapter: "openspec", advisory: { command: ["node", advisor], timeoutSeconds: 60 },
  }));
  const answer: string = JSON.stringify({
    overview: {
      summary: "Saving entered text is the whole change; check **empty input**.",
      focus: ["What happens to empty text"],
      impact: "moderate",
    },
    requirements: [{
      id: "req.todo.0123456789ab", impact: "high", reasons: ["A lost todo is lost user data."],
      reviewFocus: ["Check that the text is stored unchanged."], paths: [],
    }],
  });
  await standInClaude(bin, "Here is the assessment:\n```json\n" + answer + "\n```\n");
  const environment: NodeJS.ProcessEnv = { ...testEnvironment(), PATH: `${bin}:${process.env.PATH ?? ""}` };
  const advise = (): SpawnSyncReturns<string> => spawnSync("dist/stele",
    ["advise", "--root", root, "--change", "example", "--json"], { cwd: ROOT, encoding: "utf8", env: environment });
  const result: SpawnSyncReturns<string> = advise();
  assert.equal(result.status, 0, result.stderr);
  const advisory: unknown = JSON.parse(result.stdout);
  assert.ok(isRecord(advisory) && isRecord(advisory.generator) && isRecord(advisory.overview));
  assert.equal(advisory.state, "current");
  assert.equal(advisory.change, "example");
  assert.equal(advisory.overview.impact, "moderate");
  assert.deepEqual(advisory.generator, {
    name: "claude-code-example", model: "claude-stand-in", version: "1", requestedBy: { via: "cli" },
  });
  const review: SpawnSyncReturns<string> = cli(["review", "--root", root, "--change", "example", "--json"]);
  const snapshot: unknown = JSON.parse(review.stdout);
  assert.ok(isRecord(snapshot));
  assert.equal(advisory.inputDigest, snapshot.digest);
  assert.deepEqual(snapshot.advisory, advisory);
  const prompt: string = await fs.readFile(path.join(bin, "prompt.txt"), "utf8");
  assert.match(prompt, /consequence of a mistake/v);
  assert.match(prompt, /"change":"example","phase":"implementation"/v);
  assert.match(await fs.readFile(path.join(bin, "arguments.txt"), "utf8"), /^-p\n--output-format\njson\n--tools\n\n/v);
  const stored: string = await fs.readFile(path.join(root, "openspec/changes/example/advisory/implementation.json"),
    "utf8");
  await standInClaude(bin, "I cannot assess this change.");
  const refused: SpawnSyncReturns<string> = advise();
  assert.equal(refused.status, 1);
  assert.match(refused.stderr, /the model's reply is not an advisory/v);
  assert.equal(await fs.readFile(path.join(root, "openspec/changes/example/advisory/implementation.json"), "utf8"),
    stored);
});

const SOURCES_COMPATIBLE_FIXTURES: string = path.join(ROOT, "tests/fixtures/sources-compatible");

// @verifies scn.specsources.b51333a6c9a4.e2e
void test("produces the output of the build before sources without sources", async (context: TestContext): Promise<void> => {
  // The project snapshot's digest covers the project's directory name, so the fixture lives in a fixed one.
  const parent: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-source-free-"));
  context.after((): Promise<void> => fs.rm(parent, { recursive: true }));
  const root: string = path.join(parent, "project");
  await fs.cp(await linkFreeFixture(context), root, { recursive: true });
  const version: string = cli(["--version"]).stdout.trim();
  const outputs: Readonly<Record<string, SpawnSyncReturns<string>>> = {
    "validate-specs.txt": cli(["validate", "--specs", "--json", "--root", root]),
    "index-change.txt": cli(["index", "--change", "todo-edit", "--root", root]),
    "review-change.txt": cli(["review", "--change", "todo-edit", "--json", "--root", root]),
    "project.txt": cli(["project", "--json", "--root", root]),
  };
  for (const [name, result] of Object.entries(outputs)) {
    const actual = `${String(result.status)}\n${result.stdout.replaceAll(version, "<version>").replaceAll(root, "<root>")}`;
    const recorded: string = path.join(SOURCES_COMPATIBLE_FIXTURES, name);
    if (process.env.STELE_RECORD_SOURCES_COMPATIBLE === "1") {
      await fs.mkdir(SOURCES_COMPATIBLE_FIXTURES, { recursive: true });
      await fs.writeFile(recorded, actual);
    }
    assert.equal(actual, await fs.readFile(recorded, "utf8"), name);
  }
  assert.doesNotMatch(Object.values(outputs).map((result: SpawnSyncReturns<string>): string => result.stdout).join("\n"),
    /sourceCoverage|sourceEntries|changeSources|"lineage"|SOURCE_/v);
  await assert.rejects(fs.access(path.join(root, "openspec/sources.lock.json")));
});

/** Runs git in a directory with a fixed identity and without global configuration. */
function fixtureGitRun(directory: string, args: readonly string[]): string {
  const environment: NodeJS.ProcessEnv = {
    ...testEnvironment(), GIT_CONFIG_NOSYSTEM: "1", GIT_CONFIG_GLOBAL: os.devNull,
    GIT_AUTHOR_NAME: "Stele", GIT_AUTHOR_EMAIL: "stele@example.com",
    GIT_COMMITTER_NAME: "Stele", GIT_COMMITTER_EMAIL: "stele@example.com",
  };
  const result: SpawnSyncReturns<string> = spawnSync("git", ["-C", directory, ...args], { encoding: "utf8", env: environment });
  assert.equal(result.status, 0, result.stderr);
  return result.stdout.trim();
}

/** Runs stele with standard input. */
function cliWithInput(args: readonly string[], input: string): SpawnSyncReturns<string> {
  return spawnSync("dist/stele", args, { cwd: ROOT, encoding: "utf8", env: testEnvironment(), input });
}

interface SourceRefView {
  readonly source: string;
  readonly sourceTitle?: string;
  readonly reference?: string;
  readonly resolve?: string;
  readonly url?: string;
  readonly title?: string;
  readonly digest?: string;
  readonly unresolved: boolean;
}

function sourceRefs(value: unknown): readonly SourceRefView[] {
  assert.ok(isArray(value));
  return value.map((item: unknown): SourceRefView => {
    assert.ok(isRecord(item));
    assert.ok(typeof item.source === "string");
    assert.equal(item.relation, undefined);
    assert.equal(item.locator, undefined);
    const resolved: unknown = item.resolved;
    assert.ok(resolved === undefined || isRecord(resolved));
    return {
      source: item.source, unresolved: item.unresolved === true,
      ...(typeof item.sourceTitle === "string" ? { sourceTitle: item.sourceTitle } : {}),
      ...(typeof item.reference === "string" ? { reference: item.reference } : {}),
      ...(typeof item.resolve === "string" ? { resolve: item.resolve } : {}),
      ...(typeof item.url === "string" ? { url: item.url } : {}),
      ...(resolved !== undefined && typeof resolved.title === "string" ? { title: resolved.title } : {}),
      ...(resolved !== undefined && typeof resolved.digest === "string" ? { digest: resolved.digest } : {}),
    };
  });
}

// @verifies scn.projectsnapshot.3299dedcca61.e2e
void test("shows an archived change's sources on the current specification", async (context: TestContext): Promise<void> => {
  const parent: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-sources-"));
  context.after((): Promise<void> => fs.rm(parent, { recursive: true }));
  const legacy: string = path.join(parent, "legacy");
  const root: string = path.join(parent, "app");
  await writeProjectFile(legacy, "app/models/hold.rb", Array.from({ length: 50 }, (_: unknown, index: number): string =>
    `# reservation line ${String(index + 1)}`).concat(""));
  fixtureGitRun(legacy, ["init", "--quiet"]);
  fixtureGitRun(legacy, ["add", "."]);
  fixtureGitRun(legacy, ["commit", "--quiet", "--no-gpg-sign", "-m", "legacy"]);
  const revision: string = fixtureGitRun(legacy, ["rev-parse", "HEAD"]);
  const requirement = "req.holds.0123456789ab";
  const scenario = "scn.holds.abcdef012345";
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, ".gitignore", ["artifacts/", ".stele/", ""]);
  await writeProjectFile(root, "openspec/config.yaml", ["schema: spec-driven", ""]);
  await writeProjectFile(root, "stele.config.json", [JSON.stringify({
    schemaVersion: 1,
    sources: {
      legacy: { adapter: "git", repository: "../legacy", revision },
      linear: { adapter: "recorded" },
      notion: { title: "Product Notion" },
    },
  }, null, 2), ""]);
  await writeProjectFile(root, "openspec/specs/holds/spec.md", [
    "<!-" + "- stele: spec v2 -->", "# holds Specification", "", "## Purpose", "",
    "Hold books for the customers who reserved them.", "", "## Requirements", "",
  ]);
  const change = "openspec/changes/split";
  await writeProjectFile(root, `${change}/proposal.md`, [
    "## Why", "", "Customers reserve books and collect them in the shop.", "", "## What Changes", "", "- Reserve books.", "",
    "## Sources", "", "- Source: linear ENG-412 linear:ENG-412", "<!-" + "- source: notion BOOK-001 -->", "",
  ]);
  await writeProjectFile(root, `${change}/tasks.md`, ["## 1. Work", "", "- [x] 1.1 Reserve books", ""]);
  await writeProjectFile(root, `${change}/specs/holds/spec.md`, [
    "<!-" + "- stele: spec v2 -->", "## ADDED Requirements", "", "### Requirement: Reserve books",
    `<!-- id: ${requirement} -->`, "The system SHALL reserve books for customers.", "",
    "#### Scenario: Reserve two books", `<!-- id: ${scenario} -->`,
    "<!-" + "- source: legacy reserve rule legacy:app/models/hold.rb#L10-L42 -->",
    "- **WHEN** two books are reserved", "- **THEN** both are held", "",
  ]);
  await writeProjectFile(root, `${change}/linkage-plan.json`, [JSON.stringify({
    schemaVersion: 2, changeId: "split",
    scenarios: { [scenario]: { evidence: [{ id: `${scenario}.unit`, level: "unit", rationale: "Pure logic." }] } },
  }, null, 2), ""]);
  await writeProjectFile(root, "src/holds.mts", [
    "// @" + `implements ${requirement}`, "export function reserve(copies: number): number { return copies - 1; }", "",
  ]);
  await writeProjectFile(root, "tests/holds.test.mts", [
    'import assert from "node:assert/strict";', 'import test from "node:test";', 'import { reserve } from "../src/holds.mts";',
    "// @" + `verifies ${scenario}.unit`, 'void test("reserves books", (): void => { assert.equal(reserve(3), 2); });', "",
  ]);
  const recorded: SpawnSyncReturns<string> = cliWithInput(["sources", "record", "linear", "ENG-412", "--root", root],
    JSON.stringify({ title: "Reserve books for a customer", url: "https://linear.app/acme/issue/ENG-412", text: "Hold it." }));
  assert.equal(recorded.status, 0, recorded.stdout + recorded.stderr);
  const resolved: SpawnSyncReturns<string> = cli(["sources", "resolve", "--root", root]);
  assert.equal(resolved.status, 0, resolved.stdout + resolved.stderr);
  const approved: SpawnSyncReturns<string> = cli(["approve", "--root", root, "--change", "split", "--all", "--yes", "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);
  fixtureGitRun(root, ["init", "--quiet"]);
  fixtureGitRun(root, ["add", "."]);
  fixtureGitRun(root, ["commit", "--quiet", "--no-gpg-sign", "-m", "plan"]);
  const tested: SpawnSyncReturns<string> = cli(["test", "--root", root, "--change", "split"]);
  assert.equal(tested.status, 0, tested.stdout + tested.stderr);
  const review: SpawnSyncReturns<string> = cli(["review", "--root", root, "--change", "split", "--json"]);
  assert.equal(review.status, 0, review.stderr);
  const reviewed: unknown = JSON.parse(review.stdout);
  assert.ok(isRecord(reviewed) && typeof reviewed.digest === "string");
  await writeProjectFile(root, "artifacts/review.json", [JSON.stringify({
    schemaVersion: 1,
    decisions: [{
      phase: "implementation", scope: { kind: "change", id: "split" }, reviewer: "Tester", date: "2026-10-01T10:00:00Z",
      decision: "approved", snapshotDigest: reviewed.digest,
    }],
  }, null, 2), ""]);
  const archived: SpawnSyncReturns<string> = cli([
    "archive", "--root", root, "--change", "split", "--confirmed-in-chat", "--expect-digest", reviewed.digest, "--by", "Tester",
  ]);
  assert.equal(archived.status, 0, archived.stdout + archived.stderr);

  const project: SpawnSyncReturns<string> = cli(["project", "--json", "--root", root]);
  assert.equal(project.status, 0, project.stderr);
  assert.doesNotMatch(project.stdout, /"excerpt"/v);
  const snapshot: unknown = JSON.parse(project.stdout);
  assert.ok(isRecord(snapshot) && isArray(snapshot.capabilities));
  const capability: unknown = snapshot.capabilities[0];
  assert.ok(isRecord(capability) && isArray(capability.requirements));
  const current: unknown = capability.requirements[0];
  assert.ok(isRecord(current) && current.id === requirement && isArray(current.lineage) && isArray(current.scenarios));
  const step: unknown = current.lineage[0];
  assert.ok(isRecord(step));
  assert.equal(step.changeId, "split");
  assert.equal(step.kind, "added");
  assert.match(String(step.archivedAs), /^\d{4}-\d{2}-\d{2}-split$/v);
  assert.equal(step.date, String(step.archivedAs).slice(0, 10));
  const stepSources: readonly SourceRefView[] = sourceRefs(step.sources);
  assert.deepEqual(stepSources.map((item: SourceRefView): string => [
    item.source, item.sourceTitle, item.reference, item.resolve, item.url, item.title, String(item.unresolved),
  ].map((part: string | undefined): string => part ?? "").join("|")), [
    "linear||ENG-412|linear:ENG-412|https://linear.app/acme/issue/ENG-412|Reserve books for a customer|false",
    "notion|Product Notion|BOOK-001||||false",
  ]);
  assert.match(stepSources[0]?.digest ?? "", /^sha256:[0-9a-f]{64}$/v);
  const currentScenario: unknown = current.scenarios[0];
  assert.ok(isRecord(currentScenario));
  const [legacyReference] = sourceRefs(currentScenario.sources);
  assert.ok(legacyReference !== undefined);
  assert.equal(legacyReference.reference, "reserve rule");
  assert.equal(legacyReference.resolve, "legacy:app/models/hold.rb#L10-L42");
  assert.equal(legacyReference.title, "app/models/hold.rb:10-42");
  assert.match(legacyReference.digest ?? "", /^sha256:[0-9a-f]{64}$/v);
});

interface RunningHost {
  readonly address: string;
  readonly stop: () => Promise<void>;
}

// startWorkspaceHost runs `stele open --workspace` over a project with a
// local renderer build, and resolves with the page URL it printed.
async function startWorkspaceHost(
  context: TestContext, root: string, environment: NodeJS.ProcessEnv = testEnvironment(),
): Promise<RunningHost> {
  const renderer: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-renderer-"));
  context.after((): Promise<void> => fs.rm(renderer, { recursive: true }));
  for (const entry of ["full", "workspace"]) {
    await fs.mkdir(path.join(renderer, entry), { recursive: true });
    await fs.writeFile(path.join(renderer, entry, "index.js"), "export function mount() {}\n");
    await fs.writeFile(path.join(renderer, entry, "stylex.css"), "body { margin: 0 }\n");
  }
  const child: ChildProcessWithoutNullStreams = spawn(
    "dist/stele",
    ["open", "--workspace", "--no-browser", "--root", root, "--renderer", renderer],
    { cwd: ROOT, env: environment },
  );
  let stderr = "";
  child.stderr.setEncoding("utf8").on("data", (chunk: string): void => {
    stderr += chunk;
  });
  const exited = new Promise<number | null>((resolve: (code: number | null) => void): void => {
    child.on("exit", resolve);
  });
  const address: string = await new Promise((resolve: (line: string) => void, reject: (error: Error) => void): void => {
    const timer: NodeJS.Timeout = setTimeout((): void => {
      reject(new Error(`stele open printed no URL: ${stderr}`));
    }, 30_000);
    readline.createInterface({ input: child.stdout }).once("line", (line: string): void => {
      clearTimeout(timer);
      resolve(line);
    });
  });
  const stop: () => Promise<void> = async (): Promise<void> => {
    child.kill("SIGINT");
    await exited;
  };
  context.after(stop);
  return { address, stop };
}

async function hostBody(address: string, route: string): Promise<string> {
  const response: Response = await fetch(new URL(route, address));
  const body: string = await response.text();
  assert.equal(response.status, 200, body);
  return body;
}

// @verifies scn.workspaceperformance.144f00ccf064.e2e
void test("serves the edited project from a running workspace host", async (context: TestContext): Promise<void> => {
  const root: string = await passingFixture(context);
  const host: RunningHost = await startWorkspaceHost(context, root);
  assert.match(host.address, /^http:\/\/127\.0\.0\.1:\d+\/[0-9a-f]{64}\/$/v);
  const routes: readonly string[] = ["api/changes", "api/project", "api/project?outline=1"];
  const first: readonly string[] = await Promise.all(routes.map((route: string): Promise<string> => hostBody(host.address, route)));
  assert.deepEqual(
    await Promise.all(routes.map((route: string): Promise<string> => hostBody(host.address, route))),
    first,
    "an unchanged project is answered with the same bytes",
  );
  assert.match(first[0] ?? "", /"tasks":\{"done":0,"total":0\}/v);
  await fs.writeFile(path.join(root, "openspec/changes/example/tasks.md"), "## 1. Work\n\n- [x] 1.1 Done\n- [ ] 1.2 Next\n");
  const changes: string = await hostBody(host.address, "api/changes");
  assert.match(changes, /"tasks":\{"done":1,"total":2\}/v);
  const edited: SpawnSyncReturns<string> = cli(["project", "--json", "--root", root]);
  assert.equal(edited.status, 0, edited.stderr);
  assert.equal(
    (await hostBody(host.address, "api/project")).trimEnd(),
    edited.stdout.trimEnd(),
    "the host gives the bytes of the command line",
  );
  await host.stop();
});

// hostPost sends a same-origin JSON request to a host route, as the renderer
// does, and resolves with its status and body.
async function hostPost(address: string, route: string, payload: unknown): Promise<{ status: number; body: string }> {
  const url = new URL(route, address);
  const content: string = JSON.stringify(payload);
  return new Promise((resolve: (answer: { status: number; body: string }) => void, reject: (error: Error) => void): void => {
    const outgoing = httpRequest(url, {
      method: "POST",
      headers: { "Content-Type": "application/json", "Origin": url.origin, "Content-Length": Buffer.byteLength(content) },
    }, (incoming: IncomingMessage): void => {
      let body = "";
      incoming.setEncoding("utf8").on("data", (chunk: string): void => { body += chunk; });
      incoming.on("end", (): void => { resolve({ status: incoming.statusCode ?? 0, body }); });
    });
    outgoing.on("error", reject);
    outgoing.end(content);
  });
}

function sessionCheckout(body: string): Record<string, unknown> {
  const session: unknown = JSON.parse(body);
  assert.ok(isRecord(session) && isRecord(session.checkout) && isArray(session.routes), body);
  return { ...session.checkout, routes: session.routes };
}

// @verifies scn.repositoryplans.10e5ae5b4f70.e2e
void test("opens another branch's plan read-only from the installed workspace host", async (context: TestContext): Promise<void> => {
  const base: string = await fs.realpath(await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-plans-")));
  context.after((): Promise<void> => fs.rm(base, { recursive: true, force: true }));
  const root: string = path.join(base, "repo");
  await fs.mkdir(root);
  fixtureGitRun(root, ["init", "--quiet", "--initial-branch=main"]);
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writePendingPlanSpec(root, "the todo is saved");
  fixtureGitRun(root, ["add", "--all"]);
  fixtureGitRun(root, ["commit", "--quiet", "--message", "main"]);
  fixtureGitRun(root, ["checkout", "--quiet", "-b", "other"]);
  await writeProjectFile(root, "openspec/changes/todo-later/tasks.md", ["- [ ] 1.1 Later", ""]);
  await writeProjectFile(root, "openspec/changes/todo-later/proposal.md", ["## Why", "", "Later work.", ""]);
  await writeProjectFile(root, "openspec/changes/todo-later/specs/todo/spec.md", [
    "## ADDED Requirements", "", "### Requirement: Keep todos", "<!-- id: req.todo.fedcba987654 -->", "",
    "The app SHALL keep todos.", "", "#### Scenario: Keep a todo", "<!-- id: scn.todo.fedcba987655 -->", "",
    "- **WHEN** a todo is added", "- **THEN** it is kept", "",
  ]);
  await writeProjectFile(root, "openspec/changes/todo-later/linkage-plan.json", [JSON.stringify({
    schemaVersion: 2, changeId: "todo-later",
    scenarios: { "scn.todo.fedcba987655": { evidence: [{ id: "scn.todo.fedcba987655.unit", level: "unit", rationale: "Pure logic." }] } },
  }), ""]);
  fixtureGitRun(root, ["add", "--all"]);
  fixtureGitRun(root, ["commit", "--quiet", "--message", "other"]);
  const other: string = fixtureGitRun(root, ["rev-parse", "HEAD"]);
  fixtureGitRun(root, ["checkout", "--quiet", "main"]);
  const main: string = fixtureGitRun(root, ["rev-parse", "HEAD"]);
  const environment: NodeJS.ProcessEnv = { ...testEnvironment(), GIT_CONFIG_NOSYSTEM: "1", GIT_CONFIG_GLOBAL: os.devNull };

  const listed: SpawnSyncReturns<string> = spawnSync("dist/stele", ["plans", "--json", "--root", root],
    { cwd: ROOT, encoding: "utf8", env: environment });
  assert.equal(listed.status, 0, listed.stderr);
  assert.match(listed.stdout, /"changeId": "todo-later"/v);

  const host: RunningHost = await startWorkspaceHost(context, root, environment);
  const served: Record<string, unknown> = sessionCheckout(await hostBody(host.address, "api/session"));
  assert.ok(isArray(served.routes) && served.routes.includes("api/plans") && served.routes.includes("api/plans/open"));
  assert.equal(served.kind, "served");
  assert.equal(served.head, main);
  const catalog: unknown = JSON.parse(await hostBody(host.address, "api/plans"));
  assert.ok(isRecord(catalog) && isArray(catalog.items));
  const item: unknown = catalog.items.find((entry: unknown): boolean =>
    isRecord(entry) && entry.source === "branch" && entry.branch === "other" && entry.changeId === "todo-later");
  assert.ok(isRecord(item) && item.head === other, JSON.stringify(catalog.items));

  const opened = await hostPost(host.address, "api/plans/open", {
    item: { source: "branch", branch: "other", changeId: "todo-later" }, expectedHead: other, mode: "review",
  });
  assert.equal(opened.status, 200, opened.body);
  const answer: unknown = JSON.parse(opened.body);
  assert.ok(isRecord(answer) && typeof answer.path === "string", opened.body);
  const review: string = new URL(answer.path, host.address).href;
  assert.notEqual(review, host.address);
  const checkout: Record<string, unknown> = sessionCheckout(await hostBody(review, "api/session"));
  assert.equal(checkout.kind, "review");
  assert.equal(checkout.branch, "other");
  assert.equal(checkout.head, other);
  assert.equal(checkout.readOnly, true);
  assert.ok(isArray(checkout.routes) && !checkout.routes.includes("api/approve"));
  const plan: unknown = JSON.parse(await hostBody(review, "api/snapshot?change=todo-later&phase=plan"));
  assert.ok(isRecord(plan) && plan.revision === other, JSON.stringify(plan));
  const approve = await hostPost(review, "api/approve", {});
  assert.equal(approve.status, 403, approve.body);
  assert.match(approve.body, /read_only/v);

  const after: Record<string, unknown> = sessionCheckout(await hostBody(host.address, "api/session"));
  assert.equal(after.kind, "served");
  assert.equal(after.branch, "main");
  assert.equal(after.head, main);
  assert.equal(fixtureGitRun(root, ["status", "--porcelain"]), "");
  await host.stop();
});

// @verifies scn.agentevents.f1dd1df49b9a.e2e
void test("waits for an approval that another process records", async (context: TestContext): Promise<void> => {
  const root: string = await pendingPlanProject(context, "stele-cli-events-");
  const scope: readonly string[] = ["--root", root, "--change", "todo-basics"];
  const started: number = Date.now();
  const waiting: Promise<CommandResult> = runAsync(
    ["events", "--root", root, "--wait", "--json", "--timeout", "1m"], testEnvironment(),
  );
  await new Promise((resolve: (value: unknown) => void): void => { setTimeout(resolve, 1500); });
  const digest: string = shownDigest(cli(["approve", ...scope, "--show"]).stdout);
  const approved: SpawnSyncReturns<string> = cli(["approve", ...scope, "--all", "--expect-digest", digest, "--by", "Tester"]);
  assert.equal(approved.status, 0, approved.stderr);
  const waited: CommandResult = await waiting;
  assert.equal(waited.status, 0, waited.stderr);
  const feed: unknown = JSON.parse(waited.stdout);
  assert.ok(isRecord(feed) && isArray(feed.events) && feed.events.length === 1, waited.stdout);
  const event: unknown = feed.events[0];
  assert.ok(isRecord(event) && event.kind === "plan.approved" && event.change === "todo-basics", waited.stdout);
  assert.equal(feed.timedOut, false);
  assert.ok(Date.now() - started < 50_000, "the wait ran until its timeout");
});

// @verifies scn.githubintegration.096f7e8490db.e2e
void test("never reveals the GitHub token from the installed command", async (context: TestContext): Promise<void> => {
  const token = "ghs_PLANTEDexampleTOKEN000";
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-github-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  await writeProjectFile(root, "gate/reserve-books.json", ['{ "verdict": "fail", "diagnostics": [] }', ""]);
  await writeProjectFile(root, "gate/reserve-books.md", ["### reserve-books — FAILED", ""]);
  await writeProjectFile(root, "event.json", ['{ "after": "0123456789abcdef0123456789abcdef01234567" }', ""]);
  const requests: string[] = [];
  const server: Server = createServer((request: IncomingMessage, response: ServerResponse): void => {
    requests.push(`${request.method ?? ""} ${request.url ?? ""}`);
    response.writeHead(500, { "Content-Type": "text/plain" }).end(`denied for ${request.headers.authorization ?? ""}`);
  });
  await new Promise<void>((resolve: () => void): void => { server.listen(0, "127.0.0.1", resolve); });
  context.after((): void => { server.close(); });
  const address: AddressInfo | string | null = server.address();
  assert.ok(address !== null && typeof address !== "string");
  const result: CommandResult = await runAsync(
    ["github", "publish", "--root", root, "--from", "gate", "--json", "--output-file", "out/github.json"],
    {
      ...testEnvironment(), GITHUB_ACTIONS: "true", GITHUB_TOKEN: token, GITHUB_REPOSITORY: "library/shelf",
      GITHUB_EVENT_PATH: path.join(root, "event.json"), GITHUB_API_URL: `http://127.0.0.1:${String(address.port)}`,
    },
  );
  assert.equal(result.status, 2, result.stderr);
  assert.ok(requests.length > 0);
  const written: string = await fs.readFile(path.join(root, "out/github.json"), "utf8");
  for (const text of [result.stdout, result.stderr, written]) {
    assert.ok(!text.includes(token), text);
  }
  assert.match(result.stderr, /Bearer \*\*\*/v);
});

// A decision key of a service: an ed25519 key derived from a seed, and the
// public half a project pins in decisionKeys.
interface ServiceKey {
  readonly keyId: string;
  readonly privateKey: KeyObject;
  readonly publicKey: string;
}

const PKCS8_ED25519_PREFIX = "302e020100300506032b657004220420";

function serviceKey(keyId: string, seed: Buffer): ServiceKey {
  const privateKey: KeyObject = createPrivateKey({
    key: Buffer.concat([Buffer.from(PKCS8_ED25519_PREFIX, "hex"), seed]),
    format: "der",
    type: "pkcs8",
  });
  const spki: Buffer = createPublicKey(privateKey).export({ format: "der", type: "spki" });
  return { keyId, privateKey, publicKey: spki.subarray(spki.length - 32).toString("base64") };
}

// The RFC 8785 canonical form of the values a statement holds: objects with
// their members in UTF-16 order, lists, strings, and integers.
function canonicalJSON(value: unknown): string {
  if (isArray(value)) {
    return `[${value.map(canonicalJSON).join(",")}]`;
  }
  if (isRecord(value)) {
    return `{${Object.keys(value).sort().map((name: string): string => `${JSON.stringify(name)}:${canonicalJSON(value[name])}`).join(",")}}`;
  }
  return JSON.stringify(value);
}

function proofOf(key: ServiceKey, statement: unknown): { readonly keyId: string; readonly signature: string } {
  return { keyId: key.keyId, signature: sign(null, Buffer.from(canonicalJSON(statement)), key.privateKey).toString("base64") };
}

interface SigningVector {
  readonly seed: string;
  readonly keyId: string;
  readonly publicKey: string;
  readonly statement: unknown;
  readonly canonical: string;
  readonly signature: string;
}

async function signingVector(): Promise<SigningVector> {
  const parsed: unknown = JSON.parse(await fs.readFile(path.join(ROOT, "fixtures/decide/vector.json"), "utf8"));
  assert.ok(isRecord(parsed));
  const { seed, keyId, publicKey, canonical, signature } = parsed;
  assert.ok(typeof seed === "string" && typeof keyId === "string" && typeof publicKey === "string");
  assert.ok(typeof canonical === "string" && typeof signature === "string");
  return { seed, keyId, publicKey, statement: parsed.statement, canonical, signature };
}

// A consumer of the contract that shares no code with core signs the committed
// vector: its canonical form and signature are the committed ones.
void test("an independent signer reproduces the committed decision vector", async (): Promise<void> => {
  const vector: SigningVector = await signingVector();
  const key: ServiceKey = serviceKey(vector.keyId, Buffer.from(vector.seed, "hex"));
  assert.equal(key.publicKey, vector.publicKey);
  assert.equal(canonicalJSON(vector.statement), vector.canonical);
  assert.equal(proofOf(key, vector.statement).signature, vector.signature);
});

// decideStatement decides the plan of pendingPlanProject for a person with no
// Git account: approves one entry, and with `both` the other too, else
// rejects it.
function decideStatement(digest: string, requestRef: string, both: boolean): Record<string, unknown> {
  const scenario = "scn.todo.abcdef012345";
  return {
    schemaVersion: 1,
    kind: "plan",
    change: "todo-basics",
    reviewDigest: digest,
    reviewer: { name: "maya", email: "maya@example.com" },
    date: "2026-10-04",
    requestRef,
    approve: both ? [`${scenario}.e2e`, `${scenario}.unit`] : [`${scenario}.unit`],
    reject: both ? [] : [`${scenario}.e2e`],
    skip: [],
    note: "Checked with the librarians",
  };
}

// serviceCli runs the built executable as a service does: standard input is a
// pipe, not a terminal (a null device would read as one), no network, and an
// environment with nothing but PATH.
function serviceCli(args: readonly string[]): SpawnSyncReturns<string> {
  return spawnSync(path.join(ROOT, "dist/stele"), args, {
    cwd: ROOT, encoding: "utf8", env: { PATH: process.env.PATH ?? "" }, input: "",
  });
}

// @verifies scn.revieweridentity.5d2815823b8c.e2e
void test("records a service's decision for a person without a terminal", async (context: TestContext): Promise<void> => {
  const root: string = await pendingPlanProject(context, "stele-cli-decide-");
  const scope: readonly string[] = ["--root", root, "--change", "todo-basics"];
  const digest: string = shownDigest(cli(["approve", ...scope, "--show"]).stdout);
  const file: string = path.join(root, "statement.json");
  await fs.writeFile(file, JSON.stringify({ statement: decideStatement(digest, "cloud-req-1", false) }));

  const decided: SpawnSyncReturns<string> = serviceCli(["decide", ...scope, "--statement", file]);
  assert.equal(decided.status, 0, decided.stdout + decided.stderr);
  assert.match(decided.stdout, /approved scn\.todo\.abcdef012345\.unit by maya \(via ui\)/v);
  assert.match(decided.stdout, /Rejected, revise these entries and ask again: scn\.todo\.abcdef012345\.e2e/v);
  const log: string = await fs.readFile(path.join(root, "openspec/changes/todo-basics/approval-log.json"), "utf8");
  assert.match(log, /"schemaVersion": 3/v);
  assert.match(log, /"reviewer": "maya"/v);
  assert.match(log, /"email": "maya@example\.com"/v);
  assert.match(log, /"via": "ui"/v);
  assert.match(log, /"requestRef": "cloud-req-1"/v);
  assert.match(log, new RegExp(`"reviewDigest": "${digest}"`, "v"));
  const plan: string = await fs.readFile(path.join(root, "openspec/changes/todo-basics/linkage-plan.json"), "utf8");
  assert.equal(plan.match(/"approval":/gv)?.length, 1);
  const next: string = shownDigest(cli(["approve", ...scope, "--show"]).stdout);
  assert.match(decided.stdout, new RegExp(`Review digest now: ${next}`, "v"));

  const repeated: SpawnSyncReturns<string> = serviceCli(["decide", ...scope, "--statement", file, "--json"]);
  assert.equal(repeated.status, 0, repeated.stderr);
  assert.match(repeated.stdout, /"recorded": false/v);
  assert.match(repeated.stdout, /"requestRef": "cloud-req-1"/v);
  assert.equal(await fs.readFile(path.join(root, "openspec/changes/todo-basics/approval-log.json"), "utf8"), log);
  const again: SpawnSyncReturns<string> = serviceCli(["decide", ...scope, "--statement", file]);
  assert.equal(again.status, 0, "a repeated request is checked before the digest");
  await fs.writeFile(file, JSON.stringify({ statement: decideStatement(digest, "cloud-req-2", false) }));
  const refused: SpawnSyncReturns<string> = serviceCli(["decide", ...scope, "--statement", file]);
  assert.equal(refused.status, 2, refused.stdout);
  assert.match(refused.stderr, /the current review digest is sha256:[0-9a-f]{64}/v);
});

// @verifies scn.revieweridentity.00b2bc0bf4c0.e2e
void test("a human-only project takes a service's decision only with a valid proof", async (context: TestContext): Promise<void> => {
  const root: string = await pendingPlanProject(context, "stele-cli-decide-human-");
  const vector: SigningVector = await signingVector();
  const cloud: ServiceKey = serviceKey(vector.keyId, Buffer.from(vector.seed, "hex"));
  const impostor: ServiceKey = serviceKey(vector.keyId, Buffer.alloc(32, 7));
  await writeProjectFile(root, "stele.config.json", [JSON.stringify({
    schemaVersion: 1,
    approval: { agents: false },
    decisionKeys: [{ id: cloud.keyId, publicKey: cloud.publicKey }],
  }), ""]);
  const scope: readonly string[] = ["--root", root, "--change", "todo-basics"];
  const digest: string = shownDigest(cli(["approve", ...scope, "--show"]).stdout);

  for (const refusedFlags of [["--all", "--yes", "--by", "Agent"], ["--confirmed-in-chat", "--expect-digest", digest]]) {
    const refused: SpawnSyncReturns<string> = serviceCli(["approve", ...scope, ...refusedFlags]);
    assert.equal(refused.status, 2, refused.stdout);
    assert.match(refused.stderr, /requires a human to approve/v);
  }
  const statement: Record<string, unknown> = decideStatement(digest, "cloud-req-9", true);
  const file: string = path.join(root, "statement.json");
  const attempts: readonly (readonly [string, Record<string, unknown>, unknown, RegExp])[] = [
    ["no proof", {}, undefined, /needs a proof/v],
    ["another key", {}, proofOf(impostor, statement), /signature does not verify/v],
    ["altered after signing", { requestRef: "cloud-req-10" }, proofOf(cloud, statement), /signature does not verify/v],
  ];
  for (const [name, change, proof, message] of attempts) {
    await fs.writeFile(file, JSON.stringify({ statement: { ...statement, ...change }, proof }));
    const refused: SpawnSyncReturns<string> = serviceCli(["decide", ...scope, "--statement", file]);
    assert.equal(refused.status, 2, `${name}: ${refused.stdout}`);
    assert.match(refused.stderr, message, name);
    await assert.rejects(fs.stat(path.join(root, "openspec/changes/todo-basics/approval-log.json")), name);
  }

  await fs.writeFile(file, JSON.stringify({ statement, proof: proofOf(cloud, statement) }));
  const decided: SpawnSyncReturns<string> = serviceCli(["decide", ...scope, "--statement", file]);
  assert.equal(decided.status, 0, decided.stdout + decided.stderr);
  const log: string = await fs.readFile(path.join(root, "openspec/changes/todo-basics/approval-log.json"), "utf8");
  assert.match(log, /"via": "ui"/v);
  assert.match(log, new RegExp(`"keyId": "${cloud.keyId}"`, "v"));
  const planned: SpawnSyncReturns<string> = cli(["verify", ...scope, "--stage", "proposal", "--json"]);
  assert.doesNotMatch(planned.stdout, /PLAN_UNAPPROVED|PLAN_APPROVAL_NOT_ALLOWED/v);
  const audit: SpawnSyncReturns<string> = cli(["approvals", ...scope]);
  assert.match(audit.stdout, /maya <maya@example\.com>  via ui/v);
  assert.match(audit.stdout, new RegExp(`Proof: key ${cloud.keyId}, valid`, "v"));
});

const POLICY_REQUIREMENT = "req.holds.0123456789ab";
const POLICY_SCENARIO = "scn.holds.abcdef012345";

/**
 * Builds a committed project whose change `split` an approval policy governs: one scenario with a unit entry, its
 * code and test, and a stand-in classifier that prints a routine rating and keeps what it read.
 */
async function policyProject(context: TestContext, policy: Readonly<Record<string, unknown>>): Promise<string> {
  const root: string = await fs.mkdtemp(path.join(os.tmpdir(), "stele-cli-policy-"));
  context.after((): Promise<void> => fs.rm(root, { recursive: true }));
  await writeProjectFile(root, "package.json", ['{ "type": "module" }', ""]);
  await writeProjectFile(root, ".gitignore", ["artifacts/", ".stele/", ""]);
  await writeProjectFile(root, "openspec/config.yaml", ["schema: spec-driven", ""]);
  await writeProjectFile(root, "openspec/specs/holds/spec.md", [
    "<!-" + "- stele: spec v2 -->", "# holds Specification", "", "## Purpose", "",
    "Hold books for the customers who reserved them.", "", "## Requirements", "",
  ]);
  const change = "openspec/changes/split";
  await writeProjectFile(root, `${change}/proposal.md`, [
    "## Why", "", "Customers reserve books and collect them in the shop.", "", "## What Changes", "", "- Reserve books.", "",
  ]);
  await writeProjectFile(root, `${change}/tasks.md`, ["## 1. Work", "", "- [x] 1.1 Reserve books", ""]);
  await writeProjectFile(root, `${change}/specs/holds/spec.md`, [
    "<!-" + "- stele: spec v2 -->", "## ADDED Requirements", "", "### Requirement: Reserve books",
    `<!-- id: ${POLICY_REQUIREMENT} -->`, "The system SHALL reserve books for customers.", "",
    "#### Scenario: Reserve two books", `<!-- id: ${POLICY_SCENARIO} -->`,
    "- **WHEN** two books are reserved", "- **THEN** both are held", "",
  ]);
  await writeProjectFile(root, `${change}/linkage-plan.json`, [JSON.stringify({
    schemaVersion: 2, changeId: "split",
    scenarios: { [POLICY_SCENARIO]: { evidence: [{ id: `${POLICY_SCENARIO}.unit`, level: "unit", rationale: "Pure logic." }] } },
  }, null, 2), ""]);
  await writeProjectFile(root, "src/holds.mts", [
    "// @" + `implements ${POLICY_REQUIREMENT}`, "export function reserve(copies: number): number { return copies - 1; }", "",
  ]);
  await writeProjectFile(root, "tests/holds.test.mts", [
    'import assert from "node:assert/strict";', 'import test from "node:test";', 'import { reserve } from "../src/holds.mts";',
    "// @" + `verifies ${POLICY_SCENARIO}.unit`, 'void test("reserves books", (): void => { assert.equal(reserve(3), 2); });', "",
  ]);
  await writeProjectFile(root, "classify.mjs", [
    'import { mkdirSync, writeFileSync } from "node:fs";',
    'const chunks = [];',
    'process.stdin.on("data", (chunk) => chunks.push(chunk));',
    'process.stdin.on("end", () => {',
    '  mkdirSync("artifacts", { recursive: true });',
    '  writeFileSync("artifacts/classifier-input.json", Buffer.concat(chunks));',
    '  console.log(JSON.stringify({ schemaVersion: 1, rating: "routine", reason: "Adds one small rule.",',
    '    generator: { name: "stand-in", model: "stand-in-1" } }));',
    "});", "",
  ]);
  await writeProjectFile(root, "stele.config.json", [JSON.stringify({
    schemaVersion: 1, adapter: "openspec", approvalPolicy: policy,
  }, null, 2), ""]);
  fixtureGitRun(root, ["init", "--quiet"]);
  fixtureGitRun(root, ["add", "."]);
  fixtureGitRun(root, ["commit", "--quiet", "--no-gpg-sign", "-m", "plan"]);
  return root;
}

const ROUTINE_POLICY: Readonly<Record<string, unknown>> = {
  version: 1, classifier: { command: ["node", "classify.mjs"], timeoutSeconds: 60 },
  ratings: { routine: ["ui", "cli", "policy"] }, rules: [{ id: "small", maxScenarios: 3 }],
};

// @verifies scn.approvalpolicy.fa63123a7320.e2e
// @verifies scn.approvalpolicy.95762d47cfdd.e2e
void test("rates a change with the classifier and approves it by policy without a terminal", async (
  context: TestContext,
): Promise<void> => {
  const root: string = await policyProject(context, ROUTINE_POLICY);
  const scope: readonly string[] = ["--root", root, "--change", "split"];
  const unrated: SpawnSyncReturns<string> = cli(["approve", ...scope, "--policy"]);
  assert.equal(unrated.status, 2, unrated.stdout);
  assert.match(unrated.stderr, /does not allow policy to approve this plan/v);
  assert.match(unrated.stderr, /unrated/v);

  const classified: SpawnSyncReturns<string> = cli(["classify", ...scope, "--json"]);
  assert.equal(classified.status, 0, classified.stderr);
  const classification: unknown = JSON.parse(classified.stdout);
  assert.ok(isRecord(classification) && isRecord(classification.generator));
  assert.equal(classification.rating, "routine");
  assert.equal(classification.change, "split");
  assert.match(String(classification.planDigest), /^sha256:[0-9a-f]{64}$/v);
  assert.match(String(classification.commandDigest), /^sha256:[0-9a-f]{64}$/v);
  assert.equal(classification.generator.name, "stand-in");
  const input: unknown = JSON.parse(await fs.readFile(path.join(root, "artifacts/classifier-input.json"), "utf8"));
  assert.ok(isRecord(input));
  assert.equal(input.phase, "plan");
  assert.equal(input.change, "split");
  const stored: unknown = JSON.parse(
    await fs.readFile(path.join(root, "openspec/changes/split/classification.json"), "utf8"));
  assert.ok(isRecord(stored));
  assert.equal(stored.digest, classification.digest);

  const shown: SpawnSyncReturns<string> = cli(["approve", ...scope, "--show"]);
  assert.match(shown.stdout, /Approval policy \(version 1\)/v);
  assert.match(shown.stdout, /policy: allowed by rule small/v);
  const approved: SpawnSyncReturns<string> = cli(["approve", ...scope, "--policy"]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);
  assert.match(approved.stdout, new RegExp(`approved ${POLICY_SCENARIO}\\.unit by Stele policy \\(via policy\\)`, "v"));
  const planned: SpawnSyncReturns<string> = cli(["verify", ...scope, "--stage", "proposal", "--json"]);
  assert.doesNotMatch(planned.stdout, /PLAN_UNAPPROVED|PLAN_POLICY_NOT_MET/v);
  const audit: SpawnSyncReturns<string> = cli(["approvals", ...scope, "--json"]);
  const decisions: unknown = JSON.parse(audit.stdout);
  assert.ok(isRecord(decisions) && isArray(decisions.decisions));
  const decision: unknown = decisions.decisions[0];
  assert.ok(isRecord(decision) && isRecord(decision.policy));
  assert.equal(decision.via, "policy");
  assert.equal(decision.reviewer, "Stele policy");
  assert.equal(decision.policy.rule, "small");
  assert.equal(decision.policy.rating, "routine");

  // A rule loosened without being committed approves nothing and classifies nothing.
  const loose: string = await policyProject(context, ROUTINE_POLICY);
  const config: string = path.join(loose, "stele.config.json");
  await fs.writeFile(config, (await fs.readFile(config, "utf8")).replace('"maxScenarios": 3', '"maxScenarios": 30'));
  const refused: SpawnSyncReturns<string> = cli(["classify", "--root", loose, "--change", "split"]);
  assert.equal(refused.status, 2, refused.stdout);
  assert.match(refused.stderr, /commits it/v);
  await assert.rejects(fs.stat(path.join(loose, "openspec/changes/split/classification.json")));
});

// @verifies scn.approvalpolicy.c30e4e7e2205.e2e
void test("still needs a person's implementation review and archive after an approval by policy", async (
  context: TestContext,
): Promise<void> => {
  const root: string = await policyProject(context, ROUTINE_POLICY);
  const scope: readonly string[] = ["--root", root, "--change", "split"];
  assert.equal(cli(["classify", ...scope]).status, 0);
  const approved: SpawnSyncReturns<string> = cli(["approve", ...scope, "--policy"]);
  assert.equal(approved.status, 0, approved.stdout + approved.stderr);
  fixtureGitRun(root, ["add", "."]);
  fixtureGitRun(root, ["commit", "--quiet", "--no-gpg-sign", "-m", "approve"]);
  const tested: SpawnSyncReturns<string> = cli(["test", ...scope]);
  assert.equal(tested.status, 0, tested.stdout + tested.stderr);

  const blocked: SpawnSyncReturns<string> = cli(["archive", ...scope, "--dry-run", "--json"]);
  assert.equal(blocked.status, 1, blocked.stdout + blocked.stderr);
  const eligibility: unknown = JSON.parse(blocked.stdout);
  assert.ok(isRecord(eligibility) && isArray(eligibility.blockers));
  const codes: string[] = eligibility.blockers.map((blocker: unknown): string => {
    assert.ok(isRecord(blocker));
    return String(blocker.code);
  });
  assert.deepEqual(codes, ["REVIEW_MISSING"]);
  const refused: SpawnSyncReturns<string> = cli([
    "archive", ...scope, "--confirmed-in-chat", "--expect-digest", String(eligibility.digest), "--by", "Tester",
  ]);
  assert.equal(refused.status, 1, refused.stdout);

  await writeProjectFile(root, "artifacts/review.json", [JSON.stringify({
    schemaVersion: 1,
    decisions: [{
      phase: "implementation", scope: { kind: "change", id: "split" }, reviewer: "Tester", date: "2026-10-01T10:00:00Z",
      decision: "approved", snapshotDigest: eligibility.digest,
    }],
  }, null, 2), ""]);
  const archived: SpawnSyncReturns<string> = cli([
    "archive", ...scope, "--confirmed-in-chat", "--expect-digest", String(eligibility.digest), "--by", "Tester",
  ]);
  assert.equal(archived.status, 0, archived.stdout + archived.stderr);
});
