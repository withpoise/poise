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
