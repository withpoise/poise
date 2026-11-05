// A synthetic, provider-neutral UI adapter for Stele's tests. It reads a
// request, discovers inventories from adapter-inventory.json, and writes PNG
// and WebM headers and a result manifest. adapter-mode.txt selects matched,
// mismatched, exit3, no-output, or unsafe behavior. It is not shipped.
import { appendFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { dirname } from "node:path";

const requestPath = process.argv[process.argv.indexOf("--request") + 1];
if (process.env.STELE_UI_REQUEST !== requestPath) process.exit(9);
const request = JSON.parse(readFileSync(requestPath, "utf8"));
const read = (file, fallback) => { try { return readFileSync(file, "utf8").trim(); } catch { return fallback; } };
const mode = read("adapter-mode.txt", "matched");
appendFileSync("adapter-calls.log", request.operation + " " + requestPath + "\n");
if (mode === "exit3") process.exit(3);
if (mode === "no-output") process.exit(0);
const write = (file, content) => { mkdirSync(dirname(file), { recursive: true }); writeFileSync(file, content); };
const digest = (content) => "sha256:" + createHash("sha256").update(content).digest("hex");
if (request.operation === "discover") {
  const inventories = JSON.parse(readFileSync("adapter-inventory.json", "utf8"));
  for (const scope of request.scopes) {
    write(scope.inventory, JSON.stringify({ schemaVersion: 1, scope: scope.id, provider: scope.design.provider,
      providerVersion: "1.0.0", revision: "etag-" + read("adapter-revision.txt", "1"),
      members: inventories[scope.id] }));
  }
  process.exit(0);
}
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
  const generated = mode === "unsafe" ? "src/generated/" + capture.id : base;
  const entry = { capture: capture.id, scope: capture.scope, member: capture.member,
    status: mode === "mismatched" ? "mismatched" : "matched", inventoryDigest: capture.inventoryDigest,
    designDigest: capture.designDigest, inputDigest: capture.inputDigest, revision: request.revision,
    environment: { ...capture.environment, platform: capture.environment.platform ?? "synthetic" } };
  if (capture.kind === "render") {
    const size = { width: 390, height: 844 };
    entry.expected = media(base + ".expected.png", png(1), "image/png", size);
    entry.actual = media(generated + ".actual.png", png(mode === "mismatched" ? 2 : 1), "image/png", size);
    if (mode === "mismatched") {
      entry.diff = media(base + ".diff.png", png(3), "image/png", { ...size, metric: "pixel-ratio", value: "0.0100" });
    }
  } else if (capture.kind === "recording") {
    entry.recording = media(generated + ".webm", Buffer.from([0x1a, 0x45, 0xdf, 0xa3]), "video/webm",
      { durationMs: 4200 });
  } else {
    entry[capture.kind] = media(base + ".json", Buffer.from("{}"), "application/json", {});
  }
  return entry;
});
write(request.result, JSON.stringify({ schemaVersion: 1, provider: "synthetic", providerVersion: "1.0.0",
  generatedAt: new Date().toISOString(), captures }));
