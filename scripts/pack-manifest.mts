// Strips the development scripts from package.json while npm packs the
// package, and restores the file afterwards. npm runs `prepack` and
// `postpack` from the manifest it read before packing, so `postpack` still
// restores the original file.
import { copyFileSync, existsSync, readFileSync, renameSync, writeFileSync } from "node:fs";

const manifestPath = "package.json";
const backupPath = ".package.json.unpacked";

// consumerScripts are the scripts a consumer install runs: `postinstall`
// selects the native binary. A script such as `prepare` would run in a git or
// directory install and change the consumer's repository, such as its git
// hooks path.
const consumerScripts: readonly string[] = ["postinstall"];

// @implements req.distribution.45385884b7bd
function stripDevelopmentScripts(): void {
  copyFileSync(manifestPath, backupPath);
  const manifest: unknown = JSON.parse(readFileSync(manifestPath, "utf8"));
  if (typeof manifest !== "object" || manifest === null) {
    throw new Error("package.json is not an object");
  }
  const scripts: unknown = "scripts" in manifest ? manifest.scripts : {};
  const kept: Record<string, unknown> = {};
  if (typeof scripts === "object" && scripts !== null) {
    for (const [name, command] of Object.entries(scripts) as [string, unknown][]) {
      if (consumerScripts.includes(name)) {
        kept[name] = command;
      }
    }
  }
  writeFileSync(manifestPath, `${JSON.stringify({ ...manifest, scripts: kept }, null, 2)}\n`);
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
