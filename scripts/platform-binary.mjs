// Places the native binary of this machine's platform package at the main
// package's bin/stele. The postinstall script and the bin/stele launcher both
// call it; the binary finds the bundled OpenSpec CLI and fixtures one
// directory above itself, so it must live in the main package.
import { chmodSync, copyFileSync, existsSync, readFileSync, renameSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";

const root = path.resolve(import.meta.dirname, "..");
const manifestPath = path.join(root, "package.json");

/** The main package's bin/stele: the launcher until the binary replaces it. */
export const binaryPath = path.join(root, "bin", "stele");

/**
 * Names the platform package of an operating system and npm architecture.
 * @param {string} platform
 * @param {string} architecture
 * @returns {string}
 */
export function platformPackageName(platform, architecture) {
  return `@jensvansteen/stele-${platform}-${architecture}`;
}

/**
 * Explains a platform package that is not installed.
 * @param {string} name
 * @returns {string}
 */
function missingPackage(name) {
  return `Stele needs ${name} for ${process.platform}/${process.arch}, and it is not installed. ` +
    "Likely causes: Stele has no binary for this platform (it supports macOS and Linux on arm64 and x64); " +
    "optional dependencies were omitted (--omit=optional or --no-optional); or the @jensvansteen scope " +
    "does not point at https://npm.pkg.github.com with a token that can read packages. Configure .npmrc " +
    "as https://jensvansteen.github.io/stele/guide/getting-started describes and install again.";
}

/**
 * Reads the version of a package manifest.
 * @param {string} file
 * @returns {string}
 */
function manifestVersion(file) {
  const manifest = JSON.parse(readFileSync(file, "utf8"));
  return typeof manifest.version === "string" ? manifest.version : "";
}

/**
 * Resolves this machine's platform package from the main package, checks
 * that it has the main package's version, and places its binary at
 * bin/stele, replacing the launcher atomically.
 *
 * @implements req.distribution.7ae37214903f
 * @returns {void}
 */
export function installBinary() {
  const name = platformPackageName(process.platform, process.arch);
  const version = manifestVersion(manifestPath);
  let platformManifest;
  try {
    platformManifest = createRequire(manifestPath).resolve(`${name}/package.json`);
  } catch {
    throw new Error(missingPackage(name));
  }
  const platformVersion = manifestVersion(platformManifest);
  if (platformVersion !== version) {
    throw new Error(`${name} is version ${platformVersion}, but @jensvansteen/stele-spec is version ${version}; ` +
      "install the same version of both.");
  }
  const source = path.join(path.dirname(platformManifest), "bin", "stele");
  if (!existsSync(source)) {
    throw new Error(`${name} ${version} contains no bin/stele; install it again.`);
  }
  const temporary = `${binaryPath}.${String(process.pid)}.tmp`;
  try {
    copyFileSync(source, temporary);
    chmodSync(temporary, 0o755);
    renameSync(temporary, binaryPath);
  } catch (error) {
    rmSync(temporary, { force: true });
    throw new Error(`Stele cannot place its binary at ${binaryPath} (${error instanceof Error ? error.message : String(error)}); ` +
      "run `npm rebuild @jensvansteen/stele-spec` with write access to that directory.");
  }
}
