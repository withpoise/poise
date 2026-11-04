import assert from "node:assert/strict";
import { execFileSync, spawn, spawnSync } from "node:child_process";
import http from "node:http";
import net from "node:net";
import { readFile } from "node:fs/promises";
import path from "node:path";
import readline from "node:readline";
import { pathToFileURL } from "node:url";

const binary = process.env.STELE_INSTALLED_BINARY;
const project = process.env.STELE_PROJECT_ROOT;
const source = process.env.STELE_UI_SOURCE_CHECKOUT;
const [mode] = process.argv.slice(2);
if (!binary || !project || !source || !["scoped", "workspace", "remote"].includes(mode)) {
  throw new Error("implementation journey needs installed binary, project, browser tooling, and mode");
}
const { chromium } = await import(pathToFileURL(path.join(
  source, "packages/review-ui/node_modules/playwright/index.mjs",
)).href);
const environment = Object.fromEntries(Object.entries(process.env).filter(([name]) => !name.startsWith("GIT_")));
const git = (...args) => execFileSync("git", ["--git-dir", path.join(project, ".git"), "--work-tree", project, ...args],
  { cwd: project, env: environment, encoding: "utf8" });
const cli = (...args) => execFileSync(binary, args, { cwd: project, env: environment, encoding: "utf8" });
git("init");
git("config", "user.name", "Browser journey");
git("config", "user.email", "browser@example.com");
cli("annotate", "--change", "example");
const approval = cli("approve", "--change", "example", "--show");
const planDigest = approval.match(/Review digest: (sha256:[a-f0-9]+)/u)?.[1];
assert.ok(planDigest, approval);
// All approvals in this script concern this disposable test fixture.
cli("approve", "--change", "example", "--confirmed-in-chat", "--expect-digest", planDigest, "--by", "Browser journey");
git("add", ".");
git("-c", "commit.gpgsign=false", "commit", "-m", "test: prepare implementation approval fixture");
cli("test", "--change", "example");
const missing = spawnSync(binary, ["archive", "--change", "example", "--dry-run", "--json"],
  { cwd: project, env: environment, encoding: "utf8" });
assert.equal(missing.status, 1, missing.stderr);
const before = JSON.parse(missing.stdout);
assert.ok(before.blockers.some((blocker) => blocker.code === "REVIEW_MISSING"));

const remote = mode === "remote";
const publicOrigin = "https://review.example.ts.net:7443";
const listener = net.createServer();
await new Promise((resolve) => listener.listen(0, "127.0.0.1", resolve));
const port = listener.address().port;
await new Promise((resolve) => listener.close(resolve));
const args = ["open", "--no-browser", "--port", String(port)];
if (mode === "scoped") args.push("--change", "example", "--phase", "implementation");
else args.push("--workspace");
if (remote) args.push("--origin", publicOrigin);
const child = spawn(binary, args, { cwd: project, env: environment, stdio: ["ignore", "pipe", "pipe"] });
let stderr = "";
child.stderr.setEncoding("utf8").on("data", (chunk) => { stderr += chunk; });
const exited = new Promise((resolve) => child.on("exit", (code) => resolve(code)));
let browser;
try {
  const address = await new Promise((resolve, reject) => {
    const timeout = setTimeout(() => reject(new Error(`host printed no URL: ${stderr}`)), 30_000);
    readline.createInterface({ input: child.stdout }).once("line", (line) => { clearTimeout(timeout); resolve(line); });
  });
  browser = await chromium.launch();
  const page = await browser.newPage();
  const pageErrors = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  if (remote) {
    // The browser sees the public HTTPS origin. Forward to the real loopback
    // host with the headers Tailscale Serve supplies; core still runs its guards.
    await page.route(`${publicOrigin}/**`, async (route) => {
      const request = route.request();
      const url = new URL(request.url());
      const response = await new Promise((resolve, reject) => {
        const forward = http.request(`http://127.0.0.1:${port}${url.pathname}${url.search}`, {
          method: request.method(), headers: { ...request.headers(), host: url.host,
            "tailscale-user-login": "reviewer@example.com" },
        }, (result) => {
          const chunks = [];
          result.on("data", (chunk) => chunks.push(chunk));
          result.on("end", () => resolve({ status: result.statusCode, headers: result.headers, body: Buffer.concat(chunks) }));
        });
        forward.on("error", reject);
        forward.end(request.postData());
      });
      await route.fulfill(response);
    });
  }
  await page.goto(mode === "scoped" ? address : `${address}#changes/example/finish`);
  await page.getByRole("button", { name: "Approve implementation…", exact: true }).click();
  const reviewer = page.locator('input[name="reviewer"]');
  if (!remote) await reviewer.fill("Browser journey");
  const recorded = page.waitForResponse((response) => response.url().endsWith("/api/record"));
  await page.getByRole("button", { name: mode === "scoped" ? "Approve review" : "Record approval", exact: true }).click();
  const response = await recorded;
  assert.equal(response.status(), 200, await response.text());
  const snapshot = await response.json();
  const record = JSON.parse(await readFile(path.join(project, "artifacts/review.json"), "utf8"));
  assert.equal(record.decisions.length, 1);
  const decision = record.decisions[0];
  assert.equal(decision.phase, "implementation");
  assert.deepEqual(decision.scope, { kind: "change", id: "example" });
  assert.deepEqual(decision.selection ?? {}, {});
  assert.equal(decision.snapshotDigest, snapshot.digest);
  assert.equal(decision.reviewer, remote ? "Remote reviewer" : "Browser journey");
  assert.equal(decision.via, "ui");
  await page.reload();
  await page.getByRole("button", { name: "Approve implementation…", exact: true }).waitFor();
  const stored = await page.evaluate(async () => {
    const url = new URL("api/snapshot?change=example&phase=implementation", location.href);
    return (await fetch(url)).json();
  });
  assert.equal(stored.humanReview.status, "approved");
  if (mode === "scoped") assert.match(await page.locator("body").innerText(), /Approved/u);
  else await page.getByText(`Latest decision: approved by ${decision.reviewer}`, { exact: false }).waitFor();
  const eligibility = JSON.parse(cli("archive", "--change", "example", "--dry-run", "--json"));
  assert.equal(eligibility.eligible, true, JSON.stringify(eligibility.blockers));
  assert.equal(eligibility.digest, snapshot.digest);
  // Exercise the real same-origin archive endpoint after the browser approval.
  // Every action here applies only to this disposable test fixture.
  const archived = await page.evaluate(async ({ digest, reviewer }) => {
    const response = await fetch(new URL("api/archive", location.href), { method: "POST",
      headers: { "Content-Type": "application/json" }, body: JSON.stringify({ change: "example", digest, reviewer }) });
    return { status: response.status, result: await response.json() };
  }, { digest: eligibility.digest, reviewer: remote ? "" : "Browser journey" });
  assert.equal(archived.status, 200, JSON.stringify(archived.result));
  const provenance = JSON.parse(await readFile(path.join(project, archived.result.archiveDir, "archived-by.json"), "utf8"));
  assert.equal(provenance.digest, eligibility.digest);
  assert.equal(provenance.actor.reviewer, decision.reviewer);
  assert.equal(provenance.actor.via, "ui");
  assert.deepEqual(pageErrors, []);
  process.stdout.write(`verified ${mode} implementation approval, reload, eligibility and archive provenance\n`);
} catch (error) {
  process.stderr.write(`host: ${stderr}\n`);
  throw error;
} finally {
  if (browser) await browser.close();
  child.kill("SIGINT");
}
assert.equal(await exited, 0, stderr);
