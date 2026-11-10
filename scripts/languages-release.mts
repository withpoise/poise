import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, readdirSync, readFileSync, renameSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { gzipSync } from "node:zlib";

// The pinned stele-languages release that every Stele build embeds: its
// language adapters are required, so a build without them fails.

export interface LanguageFile { path: string; platform: string; executable: boolean; sha256: string }
export interface LanguageDescription { id: string; extensions: string[] }
export interface LanguageAdapter {
  name: string;
  version: string;
  runtime?: { node: string };
  languages: LanguageDescription[];
  files: LanguageFile[];
}
export interface LanguageManifest {
  schemaVersion: number;
  package: string;
  version: string;
  buildRevision: string;
  conformedTo: string;
  protocolVersions: number[];
  adapters: LanguageAdapter[];
}
export interface LanguagePin { repository: string; tag: string; asset: string; assetSha256: string; manifest: LanguageManifest }

const root = path.resolve(import.meta.dirname, "..");
const pinPath = path.join(root, "internal/stele/languages.pin.json");
export const stagingDirectory = path.join(root, "internal/stele/languages/dist");
export const cacheDirectory = path.join(root, ".cache/stele-languages");
export const targetPlatforms = ["darwin-amd64", "darwin-arm64", "linux-amd64", "linux-arm64"] as const;
const platforms = new Set<string>([...targetPlatforms, "any"]);

export class LanguageReleaseError extends Error {}

function fail(message: string): never { throw new LanguageReleaseError(`language adapters: ${message}`); }
function sha256(bytes: Buffer): string { return createHash("sha256").update(bytes).digest("hex"); }
function digest(value: unknown): boolean { return typeof value === "string" && /^[a-f0-9]{64}$/u.test(value); }
function tar(archive: string, args: string[]): Buffer {
  return execFileSync("tar", [...args, archive], { maxBuffer: 256 * 1024 * 1024 });
}
function member(archive: string, name: string): Buffer {
  return execFileSync("tar", ["-xOzf", archive, `package/${name}`], { maxBuffer: 256 * 1024 * 1024 });
}
function safePath(value: string): boolean {
  return /^[A-Za-z0-9_.-]+(?:\/[A-Za-z0-9_.-]+)*$/u.test(value) && !value.split("/").includes("..") &&
    !value.split("/").includes(".");
}

/**
 * The executable file of an adapter for one platform: the one file with
 * `executable: true` whose platform is the target or `any`. File names never
 * decide it.
 */
// @implements req.languageadapters.bbf7276fccca Select each adapter's executable by platform and executable, never by name
export function executableFor(adapter: LanguageAdapter, platform: string): LanguageFile {
  const candidates = adapter.files.filter((file) => file.executable &&
    (file.platform === platform || file.platform === "any"));
  const [candidate] = candidates;
  if (candidates.length !== 1 || candidate === undefined) {
    fail(`adapter ${adapter.name} has ${String(candidates.length)} executable files for ${platform}; expected one`);
  }
  return candidate;
}

function validateAdapter(adapter: LanguageAdapter, seen: Set<string>): void {
  if (!/^[a-z0-9][a-z0-9._-]*$/u.test(adapter.name) || seen.has(adapter.name) ||
    typeof adapter.version !== "string" || adapter.version === "" || /\s/u.test(adapter.version) ||
    !Array.isArray(adapter.languages) || adapter.languages.length === 0 ||
    !Array.isArray(adapter.files) || adapter.files.length === 0) {
    fail(`invalid adapter ${JSON.stringify(adapter.name)} in the pinned manifest`);
  }
  seen.add(adapter.name);
  for (const file of adapter.files) {
    if (!safePath(file.path) || !platforms.has(file.platform) || typeof file.executable !== "boolean" ||
      !digest(file.sha256)) {
      fail(`invalid file ${JSON.stringify(file.path)} of adapter ${adapter.name}`);
    }
  }
  for (const platform of targetPlatforms) {
    executableFor(adapter, platform);
  }
}

/** Checks the committed pin: the release's identity and every adapter's files. */
// @implements req.repositoryownership.6e365191024b
export function validatePin(pin: LanguagePin): LanguagePin {
  const manifest = pin.manifest;
  if (pin.repository !== "stele-build/stele-languages" || manifest.schemaVersion !== 1 ||
    manifest.package !== "@stele/languages" || typeof manifest.version !== "string" ||
    pin.tag !== `languages-v${manifest.version}` || pin.asset !== `stele-languages-${manifest.version}.tgz` ||
    !digest(pin.assetSha256) || !/^[a-f0-9]{40}$/u.test(manifest.buildRevision) ||
    !Array.isArray(manifest.protocolVersions) || !manifest.protocolVersions.includes(1) ||
    typeof manifest.conformedTo !== "string" || !Array.isArray(manifest.adapters) ||
    manifest.adapters.length === 0) {
    fail("invalid committed pin internal/stele/languages.pin.json");
  }
  const seen = new Set<string>();
  const paths = new Set<string>();
  for (const adapter of manifest.adapters) {
    validateAdapter(adapter, seen);
    for (const file of adapter.files) {
      if (paths.has(file.path)) {fail(`file ${file.path} is listed twice`);}
      paths.add(file.path);
    }
  }
  return pin;
}

export function readPin(file = pinPath): LanguagePin {
  return validatePin(JSON.parse(readFileSync(file, "utf8")) as LanguagePin);
}

/**
 * Verifies a downloaded asset against the pin: its SHA-256, that it holds
 * only regular files under package/, exactly the manifest's files and the
 * manifest and license, a manifest equal to the pinned one, and every file's
 * SHA-256.
 */
// @implements req.languageadapters.bbf7276fccca Verify the asset, the manifest, and every listed file
export function verifyArchive(archive: string, pin: LanguagePin): void {
  if (sha256(readFileSync(archive)) !== pin.assetSha256) {fail(`asset SHA-256 mismatch for ${pin.asset}`);}
  const listing = tar(archive, ["-tzf"]).toString("utf8").trim().split("\n");
  const detailed = tar(archive, ["-tvzf"]).toString("utf8").trim().split("\n");
  if (new Set(listing).size !== listing.length || detailed.length !== listing.length ||
    listing.some((name) => !name.startsWith("package/") || !safePath(name)) ||
    detailed.some((line) => !line.startsWith("-"))) {
    fail("the asset holds a member that is not a regular file below package/, or holds one twice");
  }
  const files = pin.manifest.adapters.flatMap((adapter) => adapter.files);
  const expected = ["package/LICENSE", "package/manifest.json", ...files.map((file) => `package/${file.path}`)].sort();
  if (JSON.stringify([...listing].sort()) !== JSON.stringify(expected)) {fail("the asset's files differ from the pin");}
  const manifest = JSON.parse(member(archive, "manifest.json").toString("utf8")) as unknown;
  if (JSON.stringify(manifest) !== JSON.stringify(pin.manifest)) {fail("the asset's manifest differs from the pin");}
  for (const file of files) {
    if (sha256(member(archive, file.path)) !== file.sha256) {fail(`file SHA-256 mismatch: ${file.path}`);}
  }
}

function authenticationHint(pin: LanguagePin): string {
  return `Stele's build embeds the language adapters pinned in internal/stele/languages.pin.json ` +
    `(${pin.repository} ${pin.tag}). Authenticate with \`gh auth login\`, or set GH_TOKEN or ` +
    `STELE_RELEASE_TOKEN to a token that can read the releases of ${pin.repository}.`;
}

/** Downloads the pinned asset and its .sha256 file into a directory and verifies both. */
export function download(directory: string, pin: LanguagePin, env: NodeJS.ProcessEnv = process.env): string {
  mkdirSync(directory, { recursive: true });
  const token = env.GH_TOKEN ?? env.STELE_RELEASE_TOKEN;
  const ghEnv = token === undefined ? env : { ...env, GH_TOKEN: token };
  try {
    execFileSync("gh", ["release", "download", pin.tag, "--repo", pin.repository, "--pattern", pin.asset,
      "--pattern", `${pin.asset}.sha256`, "--dir", directory, "--clobber"],
    { env: ghEnv, stdio: ["ignore", "ignore", "pipe"], maxBuffer: 16 * 1024 * 1024 });
  } catch (error: unknown) {
    const detail = error instanceof Error && "stderr" in error ? String(error.stderr).trim() : String(error);
    fail(`the pinned release could not be downloaded: ${detail}\n${authenticationHint(pin)}`);
  }
  const archive = path.join(directory, pin.asset);
  const published = readFileSync(`${archive}.sha256`, "utf8").trim().split(/\s+/u)[0];
  if (published !== pin.assetSha256) {fail(`the release's ${pin.asset}.sha256 differs from the pin`);}
  verifyArchive(archive, pin);
  return archive;
}

/** Returns the verified pinned asset, downloading it once into the cache. */
export function cachedArchive(pin: LanguagePin, cache = cacheDirectory, env: NodeJS.ProcessEnv = process.env): string {
  const directory = path.join(cache, pin.assetSha256);
  const archive = path.join(directory, pin.asset);
  if (existsSync(archive)) {
    try {
      verifyArchive(archive, pin);
      return archive;
    } catch {
      rmSync(directory, { recursive: true, force: true });
    }
  }
  return download(directory, pin, env);
}

/**
 * Stages the adapters' files for embedding: each file gzip-compressed and
 * named by its SHA-256, below its platform's directory, beside the committed
 * placeholders.
 */
export function stage(archive: string, pin: LanguagePin, destination = stagingDirectory): void {
  for (const platform of platforms) {
    const directory = path.join(destination, platform);
    mkdirSync(directory, { recursive: true });
    for (const name of readdirSync(directory)) {
      if (name.endsWith(".gz")) {rmSync(path.join(directory, name));}
    }
  }
  for (const file of pin.manifest.adapters.flatMap((adapter) => adapter.files)) {
    const bytes = member(archive, file.path);
    if (sha256(bytes) !== file.sha256) {fail(`file SHA-256 mismatch: ${file.path}`);}
    const target = path.join(destination, file.platform, `${file.sha256}.gz`);
    writeFileSync(`${target}.partial`, gzipSync(bytes, { level: 9 }));
    renameSync(`${target}.partial`, target);
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === path.resolve(import.meta.filename)) {
  const action = process.argv[2];
  try {
    const pin = readPin();
    if (action === "stage") {
      stage(cachedArchive(pin), pin);
    } else if (action === "download" && process.argv[3] !== undefined) {
      process.stdout.write(`${download(path.resolve(process.argv[3]), pin)}\n`);
    } else if (action === "verify" && process.argv[3] !== undefined) {
      verifyArchive(path.resolve(process.argv[3]), pin);
      process.stdout.write("Pinned language adapters verified.\n");
    } else {
      fail("usage: languages-release.mts stage | download <directory> | verify <archive>");
    }
  } catch (error: unknown) {
    process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`);
    process.exitCode = 2;
  }
}
