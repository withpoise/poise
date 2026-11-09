import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { appendFileSync, chmodSync, copyFileSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";
import {
  cachedArchive, download, executableFor, type LanguagePin, readPin, validatePin, verifyArchive,
} from "../scripts/languages-release.mts";

function sha256(file: string): string {
  return createHash("sha256").update(readFileSync(file)).digest("hex");
}

/** Puts a fake `gh` first on PATH that runs the given shell script body. */
function fakeGh(directory: string, body: string): NodeJS.ProcessEnv {
  const bin = path.join(directory, "bin");
  execFileSync("mkdir", ["-p", bin]);
  writeFileSync(path.join(bin, "gh"), `#!/bin/sh\n${body}\n`);
  chmodSync(path.join(bin, "gh"), 0o755);
  return { PATH: `${bin}${path.delimiter}${process.env.PATH ?? ""}` };
}

/** Repacks the verified archive after changing it in a temporary copy. */
function repack(archive: string, directory: string, name: string, change: (unpacked: string) => string[]): string {
  const unpacked = path.join(directory, name);
  execFileSync("mkdir", ["-p", unpacked]);
  const members = execFileSync("tar", ["-tzf", archive], { encoding: "utf8" }).trim().split("\n");
  execFileSync("tar", ["-xzf", archive, "-C", unpacked]);
  const extra = change(unpacked);
  const changed = path.join(directory, `${name}.tgz`);
  execFileSync("tar", ["-czf", changed, "-C", unpacked, ...members, ...extra]);
  return changed;
}

// @verifies scn.languageadapters.6e1a62b717c1.unit
void test("the build refuses a pinned release it cannot download or verify", () => {
  const pin = readPin();
  const archive = cachedArchive(pin);
  const temporary = mkdtempSync(path.join(tmpdir(), "stele-languages-release-"));
  try {
    const unauthenticated = fakeGh(temporary, "echo 'HTTP 404: Not Found' >&2; exit 1");
    assert.throws(() => download(path.join(temporary, "a"), pin, unauthenticated), (error: unknown) => {
      const message = error instanceof Error ? error.message : "";
      return message.includes("HTTP 404") && message.includes("stele-build/stele-languages languages-v") &&
        message.includes("gh auth login") && message.includes("STELE_RELEASE_TOKEN");
    });

    const tampered = repack(archive, temporary, "tampered", (unpacked) => {
      appendFileSync(path.join(unpacked, "package/LICENSE"), "changed\n");
      return [];
    });
    const serve = (file: string, sha: string): NodeJS.ProcessEnv => fakeGh(temporary,
      "while [ $# -gt 0 ]; do if [ \"$1\" = --dir ]; then dir=$2; fi; shift; done\n" +
      `cp '${file}' "$dir/${pin.asset}"\necho '${sha}  ${pin.asset}' > "$dir/${pin.asset}.sha256"`);
    assert.throws(() => download(path.join(temporary, "b"), pin, serve(tampered, pin.assetSha256)),
      /asset SHA-256 mismatch/u);
    assert.throws(() => download(path.join(temporary, "c"), pin, serve(archive, "0".repeat(64))),
      /\.sha256 differs from the pin/u);
    assert.equal(download(path.join(temporary, "d"), pin, serve(archive, pin.assetSha256)),
      path.join(temporary, "d", pin.asset));

    const executable = executableFor(pin.manifest.adapters[0] ?? assert.fail("no adapter"), "linux-amd64");
    const changedFile = repack(archive, temporary, "file", (unpacked) => {
      appendFileSync(path.join(unpacked, "package", executable.path), "changed");
      return [];
    });
    assert.throws(() => { verifyArchive(changedFile, { ...pin, assetSha256: sha256(changedFile) }); },
      new RegExp(`file SHA-256 mismatch: ${executable.path}`, "u"));
    const changedManifest = repack(archive, temporary, "manifest", (unpacked) => {
      const file = path.join(unpacked, "package/manifest.json");
      writeFileSync(file, JSON.stringify({ ...pin.manifest, version: "0.0.0" }));
      return [];
    });
    assert.throws(() => { verifyArchive(changedManifest, { ...pin, assetSha256: sha256(changedManifest) }); },
      /manifest differs from the pin/u);
    const extra = repack(archive, temporary, "extra", (unpacked) => {
      writeFileSync(path.join(unpacked, "package/extra.txt"), "undeclared");
      return ["package/extra.txt"];
    });
    assert.throws(() => { verifyArchive(extra, { ...pin, assetSha256: sha256(extra) }); }, /files differ from the pin/u);

    const cache = path.join(temporary, "cache");
    execFileSync("mkdir", ["-p", path.join(cache, pin.assetSha256)]);
    copyFileSync(tampered, path.join(cache, pin.assetSha256, pin.asset));
    assert.equal(cachedArchive(pin, cache, serve(archive, pin.assetSha256)),
      path.join(cache, pin.assetSha256, pin.asset));
    assert.equal(sha256(path.join(cache, pin.assetSha256, pin.asset)), pin.assetSha256);
  } finally {
    rmSync(temporary, { recursive: true, force: true });
  }
});

void test("the pin names one executable per adapter and platform", () => {
  const pin = readPin();
  const adapter = pin.manifest.adapters[0] ?? assert.fail("no adapter");
  const executable = executableFor(adapter, "darwin-arm64");
  assert.equal(executable.executable, true);
  assert.ok(executable.platform === "darwin-arm64" || executable.platform === "any");
  const twice: LanguagePin = { ...pin, manifest: { ...pin.manifest, adapters: [{
    ...adapter, files: [...adapter.files, { ...executable, path: "go/other", platform: "any" }],
  }] } };
  assert.throws(() => validatePin(twice), /2 executable files for/u);
  const none: LanguagePin = { ...pin, manifest: { ...pin.manifest, adapters: [{
    ...adapter, files: adapter.files.filter((file) => !file.executable),
  }] } };
  assert.throws(() => validatePin(none), /0 executable files for/u);
  assert.throws(() => validatePin({ ...pin, tag: "languages-v9" }), /invalid committed pin/u);
  assert.throws(() => validatePin({ ...pin, manifest: { ...pin.manifest, adapters: [adapter, adapter] } }),
    /invalid adapter/u);
  assert.throws(() => validatePin({ ...pin, manifest: { ...pin.manifest, adapters: [{
    ...adapter, files: [{ ...executable, path: "../escape" }],
  }] } }), /invalid file/u);
});

// @verifies scn.repositoryownership.5b5d31315bbd.unit
void test("release pin accepts the organization and rejects another owner", () => {
  const pin = readPin();
  assert.equal(validatePin(pin).repository, "stele-build/stele-languages");
  assert.throws(() => validatePin({ ...pin, repository: "other-owner/stele-languages" }), /invalid committed/u);
});
