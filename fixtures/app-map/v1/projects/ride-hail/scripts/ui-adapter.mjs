// A scripted UI adapter for the app map fixture. Discovery writes the inventories of ui-inventory.json with
// their design thumbnails, capture matches every capture except those ui-mismatch.json lists, catalog lists
// the screens of ui-catalog.json, and routes lists the routes of ui-routes.json with the digests of their
// source files. Every image is a copy of a file in design/, and its size is read from the PNG header.
import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { dirname } from "node:path";

const requestPath = process.argv[process.argv.indexOf("--request") + 1];
const request = JSON.parse(readFileSync(requestPath, "utf8"));
const prepare = (file) => mkdirSync(dirname(file), { recursive: true });
const write = (file, content) => {
  prepare(file);
  writeFileSync(file, content);
};
const digest = (content) => "sha256:" + createHash("sha256").update(content).digest("hex");
const image = (target, source) => {
  prepare(target);
  copyFileSync(source, target);
  const content = readFileSync(target);
  // A PNG's width and height are the two big-endian integers that follow its IHDR tag.
  return { ref: target, digest: digest(content), mediaType: "image/png", bytes: content.length,
    width: content.readUInt32BE(16), height: content.readUInt32BE(20) };
};
const inventories = JSON.parse(readFileSync("ui-inventory.json", "utf8"));

if (request.operation === "discover") {
  // The design file of an active change is a newer version than the one of the current specifications.
  const revision = request.change ? "design v3" : "design v2";
  for (const scope of request.scopes) {
    if (!inventories[scope.id]) continue;
    const members = inventories[scope.id].map((member) => {
      const designs = Object.fromEntries(Object.entries(member.designs ?? {}).map(([variant, cell]) => {
        if (!cell.thumbnail) return [variant, cell];
        const name = scope.id + "." + member.key + "." + variant + ".png";
        return [variant, { ...cell, thumbnail: image("artifacts/ui/thumbnails/" + name, cell.locator) }];
      }));
      return { ...member, designs: member.designs ? designs : undefined };
    });
    write(scope.inventory, JSON.stringify({ schemaVersion: 1, scope: scope.id, provider: scope.design.provider,
      providerVersion: "1.0.0", revision, members }));
  }
  process.exit(0);
}

if (request.operation === "catalog") {
  const screens = JSON.parse(readFileSync("ui-catalog.json", "utf8")).map((screen) => {
    const { thumbnail, ...design } = screen.design;
    const entry = { ...screen, design };
    if (thumbnail) entry.thumbnail = image(request.outputDir + "/" + screen.key + ".png", screen.design.locator);
    return entry;
  });
  write(request.result, JSON.stringify({ schemaVersion: 1, provider: "file", providerVersion: "1.0.0", screens }));
  process.exit(0);
}

if (request.operation === "routes") {
  // Static route analysis: the routes the code declares, each with the digest of the file that declares it.
  const routes = JSON.parse(readFileSync("ui-routes.json", "utf8")).map((entry) => ({
    route: entry.route, source: { path: entry.source, digest: digest(readFileSync(entry.source)) },
  }));
  write(request.result, JSON.stringify({ schemaVersion: 1, routes }));
  process.exit(0);
}

const mismatched = JSON.parse(readFileSync("ui-mismatch.json", "utf8"));
const designOf = (capture) => {
  const member = inventories[capture.scope].find((candidate) => candidate.key === capture.member);
  return (member.designs[capture.variant] ?? Object.values(member.designs)[0]).locator;
};
const captures = request.captures.map((capture) => {
  const base = request.outputDir + "/" + capture.id;
  const failed = mismatched.includes(capture.id);
  const entry = { capture: capture.id, scope: capture.scope, member: capture.member,
    status: failed ? "mismatched" : "matched", inventoryDigest: capture.inventoryDigest,
    designDigest: capture.designDigest, inputDigest: capture.inputDigest, revision: request.revision,
    environment: { ...capture.environment, platform: "fixture" } };
  const source = designOf(capture);
  // A mismatched capture renders the same screen with changed text, kept beside its design as <name>.mismatch.png.
  const changed = source.replace(/\.png$/, ".mismatch.png");
  entry.expected = image(base + ".expected.png", source);
  entry.actual = image(base + ".actual.png", failed ? changed : source);
  if (failed) entry.diff = { ...image(base + ".diff.png", changed), metric: "pixel-ratio", value: "0.0200" };
  return entry;
});
write(request.result, JSON.stringify({ schemaVersion: 1, provider: "fixture", providerVersion: "1.0.0", captures }));
