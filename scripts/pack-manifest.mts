// Strips the development scripts from package.json while npm packs the
// package, and restores the file afterwards. npm runs `prepack` and
// `postpack` from the manifest it read before packing, so `postpack` still
// restores the original file.
import { copyFileSync, existsSync, readFileSync, renameSync, writeFileSync } from "node:fs";
import { manifestString, platformPackage, platforms, readManifestText, registry } from "./distribution.mts";

const manifestPath = "package.json";
const backupPath = ".package.json.unpacked";

// consumerScripts are the scripts a consumer install runs: `postinstall`
// selects the native binary. A script such as `prepare` would run in a git or
// directory install and change the consumer's repository, such as its git
// hooks path.
const consumerScripts: readonly string[] = ["postinstall"];

// @implements req.distribution.45385884b7bd
// @implements req.distribution.4b886787b396 Make the packed manifest publishable only to GitHub Packages
function stripDevelopmentScripts(): void {
  copyFileSync(manifestPath, backupPath);
  const manifest = readManifestText(readFileSync(manifestPath, "utf8"));
  const scripts: unknown = manifest.scripts ?? {};
  const kept: Record<string, unknown> = {};
  if (typeof scripts === "object" && scripts !== null) {
    for (const [name, command] of Object.entries(scripts) as [string, unknown][]) {
      if (consumerScripts.includes(name)) {
        kept[name] = command;
      }
    }
  }
  // The repository stays private, so `npm publish` from a checkout refuses;
  // the packed manifest is publishable, and only to GitHub Packages.
  const published: Record<string, unknown> = { ...manifest };
  delete published.private;
  delete published.devDependencies;
  writeFileSync(manifestPath, `${JSON.stringify({
    ...published,
    scripts: kept,
    optionalDependencies: platformDependencies(manifestString(manifest, "version")),
    publishConfig: { registry },
  }, null, 2)}\n`);
}

// @implements req.distribution.ddd50eb340cf Depend on every platform package at the exact version
function platformDependencies(version: string): Record<string, string> {
  return Object.fromEntries(platforms.map((platform) => [platformPackage(platform), version]));
}

function restoreManifest(): void {
  if (existsSync(backupPath)) {
    renameSync(backupPath, manifestPath);
  }
}

const mode: string | undefined = process.argv[2];
if (mode === "strip") {
  stripDevelopmentScripts();
} else if (mode === "restore") {
  restoreManifest();
} else {
  console.error("usage: node scripts/pack-manifest.mts strip|restore");
  process.exitCode = 2;
}
