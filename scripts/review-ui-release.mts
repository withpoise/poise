import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdir, readFile } from "node:fs/promises";
import path from "node:path";

interface FileDigest { path: string; sha256: string }
interface Manifest {
  schemaVersion: number;
  package: string;
  version: string;
  buildRevision: string;
  supportedReviewSnapshotVersions: number[];
  entries: Record<string, { files: FileDigest[] }>;
}
interface Pin { repository: string; tag: string; asset: string; assetSha256: string; manifest: Manifest }

const root = path.resolve(import.meta.dirname, "..");
const pinPath = path.join(root, "internal/stele/review-ui.pin.json");

function fail(message: string): never { throw new Error(`review UI release: ${message}`); }
function sha256(bytes: Buffer): string { return createHash("sha256").update(bytes).digest("hex"); }
function command(program: string, args: string[], cwd: string, env = process.env): string {
  return execFileSync(program, args, { cwd, env, encoding: "utf8", maxBuffer: 64 * 1024 * 1024 }).trim();
}
function member(archive: string, name: string): Buffer {
  return execFileSync("tar", ["-xOzf", archive, `package/${name}`], { cwd: path.dirname(archive), maxBuffer: 64 * 1024 * 1024 });
}
function digest(value: string): boolean { return /^[a-f0-9]{64}$/u.test(value); }

// @implements req.repositoryownership.6e365191024b
export function validatePin(pin: Pin): Pin {
  if (pin.repository !== "stele-build/stele-ui" ||
    !/^review-ui-v\d+\.\d+\.\d+-rc\.\d+$/u.test(pin.tag) ||
    pin.asset !== `stele-review-ui-${pin.manifest.version}.tgz` ||
    pin.tag !== `review-ui-v${pin.manifest.version}` || !digest(pin.assetSha256) ||
    pin.manifest.schemaVersion !== 1 || pin.manifest.package !== "@stele/review-ui" ||
    !/^[a-f0-9]{40}$/u.test(pin.manifest.buildRevision) ||
    JSON.stringify(pin.manifest.supportedReviewSnapshotVersions) !== "[1]" ||
    JSON.stringify(Object.keys(pin.manifest.entries)) !== '["compact","full","mcp","workspace"]') {
    fail("invalid committed renderer pin");
  }
  const workspace = workspaceFiles(pin).map((file) => file.path);
  for (const required of workspaceEntryFiles) {
    if (!workspace.includes(required)) {fail(`renderer pin workspace entry lacks ${required}`);}
  }
  for (const file of workspace) {
    if (!workspaceEntryFiles.includes(file) && !workspaceAssetPath.test(file)) {
      fail(`renderer pin workspace entry names ${file}, which is neither an entry file nor an asset`);
    }
  }
  for (const file of fullFiles(pin)) {
    if (!["dist/full/index.js", "dist/full/stylex.css"].includes(file.path) && !fullAssetPath.test(file.path) &&
      !file.path.startsWith("dist/types/")) {
      fail(`renderer pin full entry names ${file.path}, which is neither an entry file, a manifest, nor an asset`);
    }
  }
  return pin;
}

// The files a release embeds as the single-review entry beyond its entry
// files: its host manifest and the assets that manifest lists, such as the
// fonts of its stylesheet. The entry's type declarations stay in the package.
const fullAssetPath = /^dist\/full\/(?:manifest\.json|assets\/[A-Za-z0-9_-][A-Za-z0-9_.-]*\.(?:js|css|woff2|svg|png|txt))$/u;

// The files a release embeds as the browser workspace entry.
const workspaceEntryFiles: readonly string[] = ["dist/workspace/index.js", "dist/workspace/stylex.css",
  "dist/workspace/manifest.json"];
const workspaceAssetPath = /^dist\/workspace\/assets\/[A-Za-z0-9_-][A-Za-z0-9_.-]*\.(?:js|css|woff2|svg|png|txt)$/u;

// @implements req.reviewuiembedding.f0696ddccc66
export function workspaceFiles(pin: Pin): FileDigest[] {
  return pin.manifest.entries.workspace?.files ?? [];
}

// The files a release embeds as the single-review entry: its entry files, its
// host manifest, and the assets the manifest lists.
// @implements req.reviewuiembedding.78f7f969a9cc
export function fullEntryFiles(pin: Pin): FileDigest[] {
  return fullFiles(pin).filter((file) => file.path.startsWith("dist/full/"));
}

function fullFiles(pin: Pin): FileDigest[] {
  return pin.manifest.entries.full?.files ?? [];
}

export async function readPin(): Promise<Pin> {
  return validatePin(JSON.parse(await readFile(pinPath, "utf8")) as Pin);
}

// @implements req.mcpreview.1b27d18e09f9
// @implements req.reviewuiembedding.f0696ddccc66
export async function verifyArchive(archive: string, pin: Pin): Promise<void> {
  if (sha256(await readFile(archive)) !== pin.assetSha256) {fail("asset SHA-256 mismatch");}
  const listing = command("tar", ["-tzf", archive], path.dirname(archive)).split("\n");
  const detailed = command("tar", ["-tvzf", archive], path.dirname(archive)).split("\n");
  if (new Set(listing).size !== listing.length || detailed.length !== listing.length ||
    listing.some((name) => !name.startsWith("package/") || name.includes("..") || name.endsWith("/")) ||
    detailed.some((line) => !line.startsWith("-"))) {
    fail("unsafe or duplicate archive member");
  }
  const actualManifest = JSON.parse(member(archive, "review-ui.manifest.json").toString("utf8")) as Manifest;
  if (JSON.stringify(actualManifest) !== JSON.stringify(pin.manifest)) {fail("manifest differs from committed pin");}
  const packageJson = JSON.parse(member(archive, "package.json").toString("utf8")) as {
    name?: string; version?: string; private?: boolean;
  };
  if (packageJson.name !== pin.manifest.package || packageJson.version !== pin.manifest.version ||
    packageJson.private !== true) {fail("package identity differs from pin");}
  const fileHashes = new Map<string, string>();
  for (const entry of Object.values(pin.manifest.entries)) {
    if (entry.files.length === 0) {fail("empty renderer entry");}
    for (const file of entry.files) {
      if (!/^dist\/(?:compact|full|mcp|workspace|types)\/[A-Za-z0-9_./-]+$/u.test(file.path) ||
        file.path.split("/").includes("..") || !digest(file.sha256)) {fail("invalid pinned file");}
      const previous = fileHashes.get(file.path);
      if (previous !== undefined && previous !== file.sha256) {fail("conflicting pinned file digest");}
      fileHashes.set(file.path, file.sha256);
    }
  }
  for (const required of ["dist/compact/index.js", "dist/compact/stylex.css", "dist/full/index.js",
    "dist/full/stylex.css", "dist/mcp/index.html", ...workspaceEntryFiles]) {
    if (!fileHashes.has(required)) {fail(`missing renderer entry ${required}`);}
  }
  const expected = ["package/README.md", "package/package.json", "package/review-ui.manifest.json",
    ...[...fileHashes.keys()].map((name) => `package/${name}`)].sort();
  if (JSON.stringify(listing.sort()) !== JSON.stringify(expected)) {fail("archive inventory differs from pin");}
  for (const [file, expectedHash] of fileHashes) {
    if (sha256(member(archive, file)) !== expectedHash) {fail(`file digest mismatch: ${file}`);}
  }
}

function verifyTaggedRevision(pin: Pin, token: string): void {
  const env = { ...process.env, GH_TOKEN: token };
  const ref = JSON.parse(command("gh", ["api", `repos/${pin.repository}/git/ref/tags/${pin.tag}`], root, env)) as {
    object: { type: string; sha: string };
  };
  if (ref.object.type !== "tag") {fail("renderer tag must be annotated");}
  const tag = JSON.parse(command("gh", ["api", `repos/${pin.repository}/git/tags/${ref.object.sha}`], root, env)) as {
    object: { type: string; sha: string };
  };
  if (tag.object.type !== "commit" || tag.object.sha !== pin.manifest.buildRevision) {
    fail("renderer tag commit differs from pinned build revision");
  }
}

export async function downloadAndVerify(directory: string): Promise<string> {
  const pin = await readPin();
  const token = process.env.STELE_RELEASE_TOKEN;
  if (token === undefined || token.trim() === "") {fail("STELE_RELEASE_TOKEN is required for release builds");}
  verifyTaggedRevision(pin, token);
  await mkdir(directory, { recursive: true });
  command("gh", ["release", "download", pin.tag, "--repo", pin.repository, "--pattern", pin.asset,
    "--dir", directory], directory, { ...process.env, GH_TOKEN: token });
  const archive = path.join(directory, pin.asset);
  await verifyArchive(archive, pin);
  return archive;
}

if (process.argv[1] && path.resolve(process.argv[1]) === path.resolve(import.meta.filename)) {
  const action = process.argv[2];
  const target = process.argv[3];
  if (target === undefined) {fail("expected an archive or output directory");}
  if (action === "verify") {
    await verifyArchive(path.resolve(target), await readPin());
    process.stdout.write("Pinned review UI archive verified.\n");
  } else if (action === "download") {
    process.stdout.write(`${await downloadAndVerify(path.resolve(target))}\n`);
  } else {
    fail("expected verify or download");
  }
}
