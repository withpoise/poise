import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { appendFileSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";
import { readPin, validatePin, verifyArchive } from "../scripts/review-ui-release.mts";

// @verifies scn.mcpreview.c3445d2f415a.unit
void test("renderer release pin rejects an unsupported snapshot", async () => {
  const pin = await readPin();
  assert.throws(() => validatePin({ ...pin, manifest: {
    ...pin.manifest, supportedReviewSnapshotVersions: [2],
  } }), /invalid committed renderer pin/u);
});

// @verifies scn.mcpreview.c3445d2f415a.unit
void test("renderer release rejects an altered asset and a mismatched file digest", async (t) => {
  const archive = process.env.STELE_VERIFIED_REVIEW_UI_ARCHIVE;
  if (archive === undefined) {
    t.skip("release-only verified renderer archive");
    return;
  }
  const pin = await readPin();
  await assert.rejects(verifyArchive(archive, { ...pin, assetSha256: "0".repeat(64) }),
    /asset SHA-256 mismatch/u);
  const temporary = mkdtempSync(path.join(tmpdir(), "stele-review-ui-negative-"));
  try {
    const members = execFileSync("tar", ["-tzf", archive], { encoding: "utf8" }).trim().split("\n");
    execFileSync("tar", ["-xzf", archive, "-C", temporary]);
    appendFileSync(path.join(temporary, "package/dist/compact/index.js"), "\nchanged\n");
    const changedArchive = path.join(temporary, "changed.tgz");
    execFileSync("tar", ["-czf", changedArchive, "-C", temporary, ...members]);
    const digest = createHash("sha256").update(readFileSync(changedArchive)).digest("hex");
    await assert.rejects(verifyArchive(changedArchive, { ...pin, assetSha256: digest }),
      /file digest mismatch: dist\/compact\/index.js/u);
    writeFileSync(path.join(temporary, "package/dist/compact/extra.js"), "not declared");
    const extraArchive = path.join(temporary, "extra.tgz");
    execFileSync("tar", ["-czf", extraArchive, "-C", temporary,
      ...members, "package/dist/compact/extra.js"]);
    const extraDigest = createHash("sha256").update(readFileSync(extraArchive)).digest("hex");
    await assert.rejects(verifyArchive(extraArchive, { ...pin, assetSha256: extraDigest }),
      /archive inventory differs from pin/u);
  } finally {
    rmSync(temporary, { recursive: true, force: true });
  }
});

// A committed pin with its entries replaced; the workspace entry defaults to
// the pinned one.
type RendererPin = ReturnType<typeof validatePin>;
function pinWith(pin: RendererPin, workspace: { path: string; sha256: string }[] | undefined): RendererPin {
  const others = Object.fromEntries(Object.entries(pin.manifest.entries).filter(([name]) => name !== "workspace"));
  return { ...pin, manifest: { ...pin.manifest, entries: workspace === undefined ? others : { ...others, workspace: { files: workspace } } } };
}

// @verifies scn.reviewuiembedding.cff3974e3e08.unit
void test("renderer release pin requires the browser workspace entry", async () => {
  const pin = await readPin();
  const digest = "a".repeat(64);
  const entry = ["index.js", "stylex.css", "manifest.json"].map((name) => ({ path: `dist/workspace/${name}`, sha256: digest }));
  assert.ok(validatePin(pinWith(pin, [...entry, { path: "dist/workspace/assets/chunk-1.js", sha256: digest }])));
  assert.throws(() => validatePin(pinWith(pin, undefined)), /invalid committed renderer pin/u);
  for (const missing of entry) {
    assert.throws(() => validatePin(pinWith(pin, entry.filter((file) => file !== missing))),
      new RegExp(`workspace entry lacks ${missing.path}`, "u"));
  }
  for (const stray of ["dist/workspace/page.html", "dist/workspace/assets/page.html", "dist/workspace/other.js"]) {
    assert.throws(() => validatePin(pinWith(pin, [...entry, { path: stray, sha256: digest }])),
      /neither an entry file nor an asset/u);
  }
});

// @verifies scn.reviewuiembedding.cff3974e3e08.unit
void test("renderer release rejects an archive without a pinned workspace file", async (t) => {
  const archive = process.env.STELE_VERIFIED_REVIEW_UI_ARCHIVE;
  if (archive === undefined) {
    t.skip("release-only verified renderer archive");
    return;
  }
  const pin = await readPin();
  const temporary = mkdtempSync(path.join(tmpdir(), "stele-review-ui-workspace-"));
  try {
    const members = execFileSync("tar", ["-tzf", archive], { encoding: "utf8" }).trim().split("\n");
    execFileSync("tar", ["-xzf", archive, "-C", temporary]);
    const missing = path.join(temporary, "missing.tgz");
    execFileSync("tar", ["-czf", missing, "-C", temporary,
      ...members.filter((name) => name !== "package/dist/workspace/stylex.css")]);
    const digest = createHash("sha256").update(readFileSync(missing)).digest("hex");
    await assert.rejects(verifyArchive(missing, { ...pin, assetSha256: digest }),
      /archive inventory differs from pin/u);
  } finally {
    rmSync(temporary, { recursive: true, force: true });
  }
});

// A committed pin with the full entry's files replaced.
function pinWithFull(pin: RendererPin, full: { path: string; sha256: string }[]): RendererPin {
  return { ...pin, manifest: { ...pin.manifest, entries: { ...pin.manifest.entries, full: { files: full } } } };
}

// @verifies scn.reviewuiembedding.3d736acc1cc0.unit
void test("renderer release pin carries the fonts of the single-review and workspace entries", async () => {
  const pin = await readPin();
  const digest = "a".repeat(64);
  for (const entry of ["full", "workspace"]) {
    const paths = pin.manifest.entries[entry]?.files.map((file) => file.path) ?? [];
    for (const required of ["manifest.json", "assets/InterVariable.woff2", "assets/InterVariable-Italic.woff2", "assets/LICENSE-Inter.txt"]) {
      assert.ok(paths.includes(`dist/${entry}/${required}`), `the pin lists dist/${entry}/${required}`);
    }
  }
  const full = pin.manifest.entries.full?.files ?? [];
  assert.ok(validatePin(pinWithFull(pin, [...full, { path: "dist/full/assets/Extra.woff2", sha256: digest }])));
  for (const stray of ["dist/full/page.html", "dist/full/assets/page.html", "dist/full/assets/sub/Extra.woff2", "dist/full/other.js"]) {
    assert.throws(() => validatePin(pinWithFull(pin, [...full, { path: stray, sha256: digest }])),
      /neither an entry file, a manifest, nor an asset/u);
  }
});

// @verifies scn.repositoryownership.5b5d31315bbd.unit.2
void test("release pin accepts the organization and rejects another owner", async () => {
  const pin = await readPin();
  assert.equal(validatePin(pin).repository, "stele-build/stele-ui");
  assert.throws(() => validatePin({ ...pin, repository: "other-owner/stele-ui" }), /invalid committed/u);
});
