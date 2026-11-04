import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { readFile } from "node:fs/promises";
import path from "node:path";
import readline from "node:readline";
import { pathToFileURL } from "node:url";

const binary = process.env.STELE_INSTALLED_BINARY;
const project = process.env.STELE_PROJECT_ROOT;
const source = process.env.STELE_UI_SOURCE_CHECKOUT;
const record = process.env.STELE_OPENER_RECORD;
if (!binary || !project || !source || !record) {
  throw new Error("installed stele open journey needs binary, project root, opener record, and UI test tooling");
}
const { chromium } = await import(pathToFileURL(path.join(
  source, "packages/review-ui/node_modules/playwright/index.mjs",
)).href);
const child = spawn(binary, ["open", "--change", "example", "--phase", "plan"], {
  cwd: project, env: process.env, stdio: ["ignore", "pipe", "pipe"],
});
let stderr = "";
child.stderr.setEncoding("utf8").on("data", (chunk) => { stderr += chunk; });
const exited = new Promise((resolve) => { child.on("exit", (code, signal) => resolve({ code, signal })); });
let browser;
try {
  const address = await new Promise((resolve, reject) => {
    const timeout = setTimeout(() => reject(new Error(`stele open printed no URL: ${stderr}`)), 30_000);
    readline.createInterface({ input: child.stdout }).once("line", (line) => {
      clearTimeout(timeout);
      resolve(line);
    });
  });
  assert.match(address, /^http:\/\/127\.0\.0\.1:\d+\/[0-9a-f]{64}\/\?phase=plan$/u);
  let opened = "";
  for (let attempt = 0; attempt < 200 && opened === ""; attempt += 1) {
    opened = await readFile(record, "utf8").catch(() => "");
    if (opened === "") await new Promise((resolve) => { setTimeout(resolve, 50); });
  }
  assert.equal(opened, address, "the system browser must receive exactly the printed URL");
  process.stdout.write("verified stele open handed the system browser its loopback URL\n");

  browser = await chromium.launch();
  const page = await browser.newPage();
  const fontResponses = [];
  page.on("response", (response) => {
    if (response.url().endsWith(".woff2")) fontResponses.push(response);
  });
  await page.goto(opened);
  const ready = page.locator('[data-stele-phase="plan"][data-stele-ready]').first();
  try {
    await ready.waitFor({ timeout: 15_000 });
  } catch (error) {
    process.stderr.write(`page: ${await page.content()}\nhost: ${stderr}\n`);
    throw error;
  }
  // The host serves the fonts its stylesheet names, as fonts, and the page uses Inter.
  await page.waitForFunction(() => [...document.fonts].some((face) => face.family.replaceAll('"', "") === "Inter" &&
    face.status === "loaded"), undefined, { timeout: 15_000 });
  assert.ok(fontResponses.length > 0 && fontResponses.every((response) => response.status() === 200 &&
    response.headers()["content-type"] === "font/woff2" && /\/full\/assets\/Inter[A-Za-z-]*\.woff2$/u.test(response.url())),
  `the host must serve the Inter fonts: ${fontResponses.map((response) => `${response.status()} ${response.url()}`)}`);
  process.stdout.write("verified stele open serves Inter to the single-review page\n");
  // A real guard refusal must remain useful to the person recording a decision.
  await page.route("**/api/record", (route) => {
    const url = new URL(route.request().url());
    url.pathname = url.pathname.replace(/^\/[^/]+\//u, "/invalid-token/");
    return route.continue({ url: url.href });
  });
  await page.locator('[data-stele-decision="approved"]').first().click();
  await page.locator('[data-stele-input="reviewer"]').fill("Browser journey");
  const refusal = page.waitForResponse((response) => response.url().endsWith("/api/record"));
  await page.getByRole("button", { name: "Approve review", exact: true }).click();
  assert.equal((await refusal).status(), 403);
  await page.waitForFunction(() => {
    const status = document.getElementById("host-status");
    const rect = status.getBoundingClientRect();
    return status.textContent === "HTTP 403: Forbidden" && rect.top >= 0 && rect.bottom <= innerHeight;
  });
  // The dialog has restored focus before the failure is brought into view.
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  assert.ok(await page.locator("#host-status").evaluate((element) => {
    const rect = element.getBoundingClientRect();
    return rect.top >= 0 && rect.bottom <= innerHeight;
  }), "the error must remain in the viewport after the confirmation dialog closes");
  await page.unroute("**/api/record");
  assert.equal(await readFile(path.join(project, "artifacts/review.json"), "utf8").catch(() => ""), "");
  process.stdout.write("verified scoped browser displays the real forbidden response without recording a decision\n");
  const before = await page.locator("[data-stele-ready]").first().getAttribute("data-stele-ready");
  await page.locator('[data-stele-decision="approve-plan"]').first().click();
  await page.getByRole("button", { name: "Choose approval" }).click();
  await page.locator('[data-stele-input="reviewer"]').fill("Browser journey");
  await page.getByRole("button", { name: "Confirm 1 chosen entries" }).click();
  try {
    await page.waitForFunction((old) => document.querySelector("[data-stele-ready]")
      ?.getAttribute("data-stele-ready") !== old, before, { timeout: 15_000 });
  } catch (error) {
    process.stderr.write(`status: ${await page.locator("#host-status").textContent()}\nhost: ${stderr}\n`);
    throw error;
  }
  process.stdout.write("verified plan approval from the browser full review\n");
} finally {
  if (browser) await browser.close();
  child.kill("SIGINT");
}
const { code } = await exited;
assert.equal(code, 0, `stele open exit: ${stderr}`);
assert.match(stderr, /stopped the review host: interrupted/u);
process.stdout.write("verified stele open stops on interrupt\n");
