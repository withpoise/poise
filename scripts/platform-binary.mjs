// Places the native binary of this machine's platform package at the main
// package's bin/stele. The postinstall script and the bin/stele launcher both
// call it; the binary finds the bundled OpenSpec CLI and fixtures one
// directory above itself, so it must live in the main package.
import { chmodSync, copyFileSync, existsSync, readdirSync, readFileSync, renameSync, rmSync, statSync } from "node:fs";
import { createRequire } from "node:module";
import { homedir } from "node:os";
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
 * Explains a platform package that is not installed. npm skips an optional
 * dependency it cannot download without saying why, so when its debug log
 * has the registry's answer, the explanation leads with that.
 * @param {string} name
 * @returns {string}
 */
function missingPackage(name) {
  const status = registryStatus(name);
  const missing = `Stele needs ${name} for ${process.platform}/${process.arch}, and it is not installed`;
  if (status !== undefined) {
    return `${missing}: npm skipped it because the registry answered HTTP ${String(status)}. ${statusCause(name, status)}`;
  }
  return `${missing}. ` +
    "Likely causes: Stele has no binary for this platform (it supports macOS and Linux on arm64 and x64); " +
    "optional dependencies were omitted (--omit=optional or --no-optional); or the @jensvansteen scope " +
    "does not point at https://npm.pkg.github.com with a token that can read packages. Configure .npmrc " +
    "as https://github.com/withpoise/poise/blob/main/docs/guide/getting-started.md describes and install again.";
}

/**
 * Says what a registry status means for a platform package that the main
 * package's own download, with the same token, survived.
 * @param {string} name
 * @param {number} status
 * @returns {string}
 */
function statusCause(name, status) {
  const settings = `https://github.com/users/jensvansteen/packages/npm/${name.slice(name.indexOf("/") + 1)}/settings`;
  switch (status) {
    case 401:
      return "The token was refused: set NODE_AUTH_TOKEN to a classic GitHub token with read:packages and install again.";
    case 403:
      return "The same token installed @jensvansteen/stele-spec but may not read this package: GitHub Packages " +
        `grants read access per package. Give the token's account read access under Manage access at ${settings}, ` +
        "or use a token from an account that can read it, and install again.";
    case 404:
      return `The registry has no ${name} at this version, or hides it from the token's account. Check that it ` +
        `is published and that the account can read it under Manage access at ${settings}.`;
    default:
      return "Install again; if it persists, run npm with --loglevel=http to see the request.";
  }
}

/**
 * Reads an npm setting that npm passed to this script: in the case it was
 * set in (`npm_config_cache` or `NPM_CONFIG_CACHE`), or not at all when it is
 * the default.
 * @param {string} name
 * @returns {string | undefined}
 */
function npmSetting(name) {
  const key = Object.keys(process.env).find((variable) => variable.toLowerCase() === `npm_config_${name}`);
  return key === undefined ? undefined : process.env[key];
}

/**
 * Finds the last failed registry request for a package in the debug log of
 * the npm run that is executing this script.
 * @param {string} name
 * @returns {number | undefined}
 */
function registryStatus(name) {
  if (process.env.npm_lifecycle_event === undefined) {
    return undefined;
  }
  const directory = npmSetting("logs_dir") ?? path.join(npmSetting("cache") ?? path.join(homedir(), ".npm"), "_logs");
  let text;
  try {
    const newest = readdirSync(directory).filter((file) => file.endsWith(".log"))
      .map((file) => path.join(directory, file))
      .sort((left, right) => statSync(right).mtimeMs - statSync(left).mtimeMs)[0];
    text = newest === undefined ? "" : readFileSync(newest, "utf8");
  } catch {
    return undefined;
  }
  // npm names a download by the package (`name@url`) before it fetches it,
  // and a registry's URLs need not contain the package name.
  const encoded = name.replace("/", "%2f");
  const urls = new Set();
  let status;
  for (const line of text.split("\n")) {
    const named = line.indexOf(`${name}@http`);
    if (named !== -1) {
      urls.add(line.slice(named + name.length + 1).split(/\s/v)[0]);
    }
    const fetched = /http fetch GET (\d{3}) (\S+)/v.exec(line);
    if (fetched !== null && (urls.has(fetched[2]) || fetched[2].includes(`${name}/`) ||
      fetched[2].toLowerCase().endsWith(encoded))) {
      status = Number(fetched[1]);
    }
  }
  return status !== undefined && status >= 400 ? status : undefined;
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
