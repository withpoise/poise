// Fails the release when any published package is not private. Run after the
// last publish with GH_TOKEN set to a token that can read the packages.
import { spawnSync, type SpawnSyncReturns } from "node:child_process";
import { owner, packageNames } from "./distribution.mts";

type Answer = { readonly visibility: string } | { readonly problem: string };

function request(name: string): SpawnSyncReturns<string> {
  return spawnSync("gh", ["api", `/users/${owner}/packages/npm/${encodeURIComponent(name)}`, "--jq", ".visibility"],
    { encoding: "utf8" });
}

function failure(result: SpawnSyncReturns<string>): string {
  return (result.error?.message ?? result.stderr).trim() || `gh exited with ${String(result.status)}`;
}

// GitHub names an npm package without its scope; the scoped name is the
// fallback when it does not know the unscoped one.
function visibility(name: string): Answer {
  const unscoped = name.slice(name.indexOf("/") + 1);
  let result = request(unscoped);
  if (result.status !== 0 && result.stderr.includes("HTTP 404")) {
    result = request(name);
  }
  if (result.status !== 0 || result.error !== undefined) {
    return {
      problem: `cannot read the visibility of ${name}: ${failure(result)}. If the workflow token cannot read ` +
        "package metadata, add a secret with a read:packages token and pass it to this step as GH_TOKEN.",
    };
  }
  return { visibility: result.stdout.trim() };
}

// @implements req.distribution.4b886787b396 Refuse a release with a package that is not private
function checkVisibility(): number {
  let failed = 0;
  for (const name of packageNames) {
    const answer = visibility(name);
    if ("problem" in answer) {
      console.error(`stele: ${answer.problem}`);
      failed++;
    } else if (answer.visibility !== "private") {
      console.error(`stele: ${name} is ${answer.visibility || "of unknown visibility"}, not private; ` +
        `make it private at https://github.com/users/${owner}/packages/npm/` +
        `${encodeURIComponent(name.slice(name.indexOf("/") + 1))}/settings`);
      failed++;
    } else {
      console.log(`${name}: private`);
    }
  }
  return failed;
}

if (checkVisibility() > 0) {
  process.exitCode = 1;
}
