// Publishes the packed platform packages and then the main package from the
// given directory to GitHub Packages. A version that is already published
// with the same tarball is skipped, so a failed release can run again; one
// published with a different tarball fails.
import { spawnSync, type SpawnSyncReturns } from "node:child_process";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import path from "node:path";
import { mainPackage, manifestString, packageNames, readManifestText, registry } from "./distribution.mts";

const root: string = path.resolve(import.meta.dirname, "..");

function npm(...arguments_: string[]): SpawnSyncReturns<string> {
  return spawnSync("npm", [...arguments_, "--registry", registry], { encoding: "utf8" });
}

function tarballName(name: string, version: string): string {
  return `${name.slice(1).replace("/", "-")}-${version}.tgz`;
}

function publishedIntegrity(name: string, version: string): string {
  const view = npm("view", `${name}@${version}`, "dist.integrity");
  if (view.status === 0) {
    return view.stdout.trim();
  }
  if (view.stderr.includes("E404")) {
    return "";
  }
  throw new Error(`npm view ${name}@${version} failed:\n${view.stderr}`);
}

// @implements req.distribution.4b886787b396 Publish platform packages, then the main package, to GitHub Packages
function publish(directory: string): void {
  const version = manifestString(readManifestText(readFileSync(path.join(root, "package.json"), "utf8")), "version");
  const tag = version.includes("-") ? "next" : "latest";
  for (const name of packageNames) {
    const tarball = path.join(directory, tarballName(name, version));
    const integrity = `sha512-${createHash("sha512").update(readFileSync(tarball)).digest("base64")}`;
    const published = publishedIntegrity(name, version);
    if (published === integrity) {
      console.log(`${name}@${version} is already published with this tarball; skipped`);
      continue;
    }
    if (published !== "") {
      throw new Error(`${name}@${version} is already published with different contents (${published})`);
    }
    const result = npm("publish", tarball, "--tag", tag);
    if (result.status !== 0) {
      throw new Error(`npm publish ${tarball} failed:\n${result.stderr}`);
    }
    console.log(`${name}@${version} published with the ${tag} tag`);
  }
  if (tag === "next") {
    pointLatestAtCandidate(version);
  }
}

// Until a stable version exists, latest follows the newest candidate, so a
// plain install resolves to it.
function pointLatestAtCandidate(version: string): void {
  // Name the version: without it npm resolves the latest tag, which a first
  // release does not have yet, and prints nothing.
  const versions = npm("view", `${mainPackage}@${version}`, "versions", "--json");
  if (versions.status !== 0) {
    throw new Error(`npm view ${mainPackage}@${version} versions failed:\n${versions.stderr}`);
  }
  const listed: unknown = versions.stdout.trim() === "" ? [] : JSON.parse(versions.stdout);
  const all: unknown[] = Array.isArray(listed) ? listed : [listed];
  if (all.some((entry: unknown) => typeof entry === "string" && !entry.includes("-"))) {
    return;
  }
  for (const name of packageNames) {
    const result = npm("dist-tag", "add", `${name}@${version}`, "latest");
    if (result.status !== 0) {
      throw new Error(`npm dist-tag add ${name}@${version} latest failed:\n${result.stderr}`);
    }
  }
  console.log(`latest points at the candidate ${version}`);
}

const directory: string | undefined = process.argv[2];
if (directory === undefined) {
  console.error("usage: node scripts/publish-packages.mts <directory>");
  process.exitCode = 2;
} else {
  try {
    publish(path.resolve(directory));
  } catch (error: unknown) {
    console.error(`stele: ${error instanceof Error ? error.message : String(error)}`);
    process.exitCode = 1;
  }
}
