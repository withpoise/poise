// A scripted UI adapter for the review fixtures. Discovery writes the
// inventories of ui-inventory.json; capture matches every capture except
// those ui-mismatch.json lists, and writes deterministic media headers.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { dirname } from "node:path";

const requestPath = process.argv[process.argv.indexOf("--request") + 1];
const request = JSON.parse(readFileSync(requestPath, "utf8"));
const write = (file, content) => {
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, content);
};
const digest = (content) => "sha256:" + createHash("sha256").update(content).digest("hex");
if (request.operation === "discover") {
  const inventories = JSON.parse(readFileSync("ui-inventory.json", "utf8"));
  for (const scope of request.scopes) {
    write(scope.inventory, JSON.stringify({ schemaVersion: 1, scope: scope.id, provider: scope.design.provider,
      providerVersion: "1.0.0", members: inventories[scope.id] }));
  }
  process.exit(0);
}
const mismatched = JSON.parse(readFileSync("ui-mismatch.json", "utf8"));
const png = (seed) => {
  const content = Buffer.alloc(33);
  Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]).copy(content);
  content.writeUInt32BE(13, 8);
  content.write("IHDR", 12);
  content.writeUInt32BE(390, 16);
  content.writeUInt32BE(844, 20);
  content[29] = seed;
  return content;
};
const media = (file, content, mediaType, extra) => {
  write(file, content);
  return { ref: file, digest: digest(content), mediaType, bytes: content.length, ...extra };
};
const captures = request.captures.map((capture) => {
  const base = request.outputDir + "/" + capture.id;
  const failed = mismatched.includes(capture.id);
  const entry = { capture: capture.id, scope: capture.scope, member: capture.member,
    status: failed ? "mismatched" : "matched", inventoryDigest: capture.inventoryDigest,
    designDigest: capture.designDigest, inputDigest: capture.inputDigest, revision: request.revision,
    environment: { ...capture.environment, platform: "fixture" } };
  if (capture.kind === "render") {
    const size = { width: 390, height: 844 };
    entry.expected = media(base + ".expected.png", png(1), "image/png", size);
    entry.actual = media(base + ".actual.png", png(failed ? 2 : 1), "image/png", size);
    if (failed) {
      entry.diff = media(base + ".diff.png", png(3), "image/png", { ...size, metric: "pixel-ratio", value: "0.0200" });
    }
  } else {
    entry.recording = media(base + ".webm", Buffer.from([0x1a, 0x45, 0xdf, 0xa3]), "video/webm", { durationMs: 4200 });
  }
  return entry;
});
write(request.result, JSON.stringify({ schemaVersion: 1, provider: "fixture", providerVersion: "1.0.0", captures }));
