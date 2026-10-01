import assert from "node:assert/strict";
import { spawnSync, type SpawnSyncReturns } from "node:child_process";
import { createHash } from "node:crypto";
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";

const ROOT: string = path.resolve(import.meta.dirname, "..");

/** Runs a release script with a fake command first on PATH. */
function runWithFake(script: string, command: string, body: string, ...arguments_: string[]): SpawnSyncReturns<string> {
  const directory = mkdtempSync(path.join(tmpdir(), "stele-release-script-"));
  try {
    const bin = path.join(directory, "bin");
    mkdirSync(bin);
    writeFileSync(path.join(bin, command), `#!/bin/sh\n${body}\n`);
    chmodSync(path.join(bin, command), 0o755);
    return spawnSync(process.execPath, [path.join(ROOT, "scripts", script), ...arguments_], {
      cwd: ROOT,
      encoding: "utf8",
      env: { ...process.env, PATH: `${bin}${path.delimiter}${process.env.PATH ?? ""}`, FAKE_LOG: path.join(directory, "log") },
    });
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
}

/** A fake `gh` that answers the visibility of each package by its unscoped name. */
function fakeGh(answers: Record<string, string>): string {
  const cases = Object.entries(answers).map(([name, answer]) => `  */${name}) ${answer} ;;`).join("\n");
  return `case "$2" in\n${cases}\n  *) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;\nesac`;
}

const allPrivate: Record<string, string> = {
  "stele-spec": "echo private",
  "stele-darwin-arm64": "echo private",
  "stele-darwin-x64": "echo private",
  "stele-linux-arm64": "echo private",
  "stele-linux-x64": "echo private",
};

// @verifies scn.distribution.11e6e28bb52e.unit
void test("a package that is not private fails the release", () => {
  const passed = runWithFake("package-visibility.mts", "gh", fakeGh(allPrivate));
  assert.equal(passed.status, 0, passed.stderr);
  assert.equal(passed.stdout.match(/: private$/gmv)?.length, 5);

  const public_ = runWithFake("package-visibility.mts", "gh",
    fakeGh({ ...allPrivate, "stele-linux-x64": "echo public", "stele-spec": "echo internal" }));
  assert.equal(public_.status, 1);
  assert.match(public_.stderr, /@jensvansteen\/stele-linux-x64 is public, not private/v);
  assert.match(public_.stderr, /@jensvansteen\/stele-spec is internal, not private/v);
  assert.doesNotMatch(public_.stderr, /stele-darwin-arm64/v);

  const refused = runWithFake("package-visibility.mts", "gh",
    fakeGh({ ...allPrivate, "stele-darwin-x64": "echo 'gh: Resource not accessible by integration (HTTP 403)' >&2; exit 1" }));
  assert.equal(refused.status, 1);
  assert.match(refused.stderr,
    /cannot read the visibility of @jensvansteen\/stele-darwin-x64: gh: Resource not accessible by integration \(HTTP 403\)\. .*read:packages token/v);

  const unknown = runWithFake("package-visibility.mts", "gh", fakeGh({ ...allPrivate, "stele-linux-arm64": "exit 0" }));
  assert.equal(unknown.status, 1);
  assert.match(unknown.stderr, /@jensvansteen\/stele-linux-arm64 is of unknown visibility, not private/v);
});

void test("the visibility check falls back to the scoped name only when GitHub does not know the unscoped one", () => {
  const scoped = runWithFake("package-visibility.mts", "gh", fakeGh({
    ...allPrivate,
    "stele-spec": "echo 'gh: Not Found (HTTP 404)' >&2; exit 1",
    "%40jensvansteen%2Fstele-spec": "echo private",
  }));
  assert.equal(scoped.status, 0, scoped.stderr);
  const missing = runWithFake("package-visibility.mts", "gh", fakeGh({ ...allPrivate, "stele-spec": "exit 7" }));
  assert.equal(missing.status, 1);
  assert.match(missing.stderr, /cannot read the visibility of @jensvansteen\/stele-spec: gh exited with 7/v);
});

/** A fake `npm` that logs its arguments and answers `view` from the given script. */
function fakeNpm(view: string): string {
  return `echo "$*" >> "$FAKE_LOG"\ncase "$1" in\n  view) ${view} ;;\nesac\n` +
    `if [ "$1" = publish ] || [ "$1" = dist-tag ]; then exit 0; fi`;
}

function version(): string {
  const manifest: unknown = JSON.parse(readFileSync(path.join(ROOT, "package.json"), "utf8"));
  assert.ok(typeof manifest === "object" && manifest !== null && "version" in manifest);
  return String(manifest.version);
}

/** Runs the publish script against tarballs written to a temporary directory and returns the npm log. */
function publishWith(view: string): { result: SpawnSyncReturns<string>; log: string[] } {
  const directory = mkdtempSync(path.join(tmpdir(), "stele-publish-"));
  try {
    for (const name of ["stele-darwin-arm64", "stele-darwin-x64", "stele-linux-arm64", "stele-linux-x64", "stele-spec"]) {
      writeFileSync(path.join(directory, `jensvansteen-${name}-${version()}.tgz`), name);
    }
    const log = path.join(directory, "npm.log");
    const body = fakeNpm(view).replaceAll("$FAKE_LOG", log);
    const result = runWithFake("publish-packages.mts", "npm", body, directory);
    let lines: string[] = [];
    try {
      lines = readFileSync(log, "utf8").trim().split("\n");
    } catch {
      lines = [];
    }
    return { result, log: lines };
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
}

void test("the release publishes platform packages first, only to GitHub Packages, and reruns safely", () => {
  const fresh = publishWith(`case "$3:$2" in versions:*) echo '["0.1.0-rc.15"]' ;; *:*@*@*) echo "npm error code E404" >&2; exit 1 ;; esac`);
  assert.equal(fresh.result.status, 0, fresh.result.stderr);
  const publishes = fresh.log.filter((line) => line.startsWith("publish "));
  assert.deepEqual(publishes.map((line) => path.basename(line.split(" ")[1] ?? "")), [
    `jensvansteen-stele-darwin-arm64-${version()}.tgz`, `jensvansteen-stele-darwin-x64-${version()}.tgz`,
    `jensvansteen-stele-linux-arm64-${version()}.tgz`, `jensvansteen-stele-linux-x64-${version()}.tgz`,
    `jensvansteen-stele-spec-${version()}.tgz`,
  ]);
  const tag = version().includes("-") ? "next" : "latest";
  for (const line of fresh.log) {
    assert.match(line, / --registry https:\/\/npm\.pkg\.github\.com$/v);
  }
  for (const line of publishes) {
    assert.match(line, new RegExp(` --tag ${tag} `, "v"));
  }
  if (tag === "next") {
    assert.equal(fresh.log.filter((line) => line.startsWith("dist-tag add ") && line.includes(" latest ")).length, 5);
  }

  const stable = publishWith(`case "$3:$2" in versions:*) echo '["0.1.0-rc.15","0.1.0"]' ;; *:*@*@*) echo "npm error code E404" >&2; exit 1 ;; esac`);
  assert.equal(stable.result.status, 0, stable.result.stderr);
  assert.equal(stable.log.filter((line) => line.startsWith("dist-tag")).length, 0);

  // A rerun skips the platform package that the failed run already published.
  const integrity = `sha512-${createHash("sha512").update("stele-darwin-arm64").digest("base64")}`;
  const rerun = publishWith(`case "$3:$2" in versions:*) echo '["0.1.0"]' ;; *:*darwin-arm64@*) echo ${integrity} ;; ` +
    `*:*@*@*) echo "npm error code E404" >&2; exit 1 ;; esac`);
  assert.equal(rerun.result.status, 0, rerun.result.stderr);
  assert.equal(rerun.log.filter((line) => line.startsWith("publish ")).length, 4);
  assert.match(rerun.result.stdout, /stele-darwin-arm64@.* is already published with this tarball; skipped/v);

  const different = publishWith(`echo sha512-other`);
  assert.equal(different.result.status, 1);
  assert.match(different.result.stderr, /already published with different contents/v);
  assert.equal(different.log.filter((line) => line.startsWith("publish ")).length, 0);

  const failing = publishWith(`echo "npm error code E401" >&2; exit 1`);
  assert.equal(failing.result.status, 1);
  assert.match(failing.result.stderr, /npm view @jensvansteen\/stele-darwin-arm64@.* failed/v);
});
