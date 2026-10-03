// Runs `stele check --change <change>` with the Stele built from this commit
// for every active change, and exits with the worst code. The current
// specifications are checked by `npm run verify:self` with the published
// Stele, so this gate covers only what the published Stele cannot: changes.
// Each change's pull request summary and report go to artifacts/pr-summary/,
// for the comment and the check runs that CI posts, and in GitHub Actions the
// summary also goes to the step summary. In a pull
// request, each summary compares with the base branch: a change the pull
// request does not change collapses to one line.
import { spawnSync } from "node:child_process";
import { existsSync, readdirSync } from "node:fs";

const directory = "openspec/changes";
const changes = existsSync(directory)
  ? readdirSync(directory, { withFileTypes: true })
      .filter((entry) => entry.isDirectory() && entry.name !== "archive")
      .map((entry) => entry.name)
      .sort()
  : [];
if (changes.length === 0) {
  console.log("No active changes to check.");
}
const baseBranch = process.env.GITHUB_BASE_REF ?? "";
const base = baseBranch === "" ? [] : ["--summary-base", `origin/${baseBranch}`];
let worst = 0;
for (const change of changes) {
  const summary = `artifacts/pr-summary/${change}.md`;
  const report = `artifacts/pr-summary/${change}.json`;
  const result = spawnSync("./dist/stele", ["check", "--change", change, "--summary-file", summary, "--report-file", report, ...base, ...process.argv.slice(2)], {
    stdio: "inherit",
  });
  worst = Math.max(worst, result.status ?? 2);
}
process.exit(worst);
