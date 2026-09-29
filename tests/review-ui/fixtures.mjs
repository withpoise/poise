import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";

const root = path.resolve(import.meta.dirname, "../..");
const source = process.env.STELE_UI_SOURCE_CHECKOUT;
const renderer = process.env.STELE_REVIEW_ASSET_ROOT;
if (!source || !renderer) {
  throw new Error("fixture compatibility needs a pinned UI source checkout and verified renderer assets");
}
const browserModule = path.join(source, "packages/review-ui/node_modules/playwright/index.mjs");
const { chromium } = await import(pathToFileURL(browserModule).href);
const pin = JSON.parse(await readFile(path.join(root, "internal/stele/review-ui.pin.json"), "utf8"));
// Without the GIT_ variables a Git hook exports, -C names the repository Git reads.
const gitEnvironment = Object.fromEntries(Object.entries(process.env).filter(([name]) => !name.startsWith("GIT_")));
const revision = execFileSync("git", ["-C", source, "rev-parse", "HEAD"], { encoding: "utf8", env: gitEnvironment }).trim();
assert.equal(revision, pin.manifest.buildRevision, "browser harness checkout must match the pinned renderer revision");
const fixtures = path.join(root, "fixtures/review-snapshot/v1");
const names = ["plan-change", "plan-scenario", "implementation-change", "implementation-scenario"];
const server = createServer((request, response) => {
  const pathname = new URL(request.url ?? "/", "http://127.0.0.1").pathname;
  if (pathname === "/") {
    response.writeHead(200, { "content-type": "text/html" });
    response.end('<!doctype html><html><body><div id="root"></div></body></html>');
    return;
  }
  let file;
  let type;
  if (/^\/dist\/(compact|full)\/(index\.js|stylex\.css)$/u.test(pathname)) {
    file = path.join(renderer, pathname.slice("/dist/".length));
    type = pathname.endsWith(".js") ? "text/javascript" : "text/css";
  } else if (/^\/fixtures\/(plan|implementation)-(change|scenario)\.json$/u.test(pathname)) {
    file = path.join(fixtures, path.basename(pathname));
    type = "application/json";
  } else {
    response.writeHead(404).end();
    return;
  }
  void readFile(file).then((bytes) => {
    response.writeHead(200, { "content-type": type });
    response.end(bytes);
  }).catch(() => response.writeHead(404).end());
});
await new Promise((resolve, reject) => {
  server.once("error", reject);
  server.listen(0, "127.0.0.1", resolve);
});
const address = server.address();
const origin = `http://127.0.0.1:${address.port}`;
let browser;
try {
  browser = await chromium.launch();
  for (const name of names) {
    const snapshot = JSON.parse(await readFile(path.join(fixtures, `${name}.json`), "utf8"));
    for (const entry of ["compact", "full"]) {
      for (const theme of ["light", "dark"]) {
        const page = await browser.newPage();
        try {
          await page.goto(origin);
          await page.evaluate(async ({ snapshot, entry, theme }) => {
            const { mount } = await import(`/dist/${entry}/index.js`);
            mount(document.getElementById("root"), {
              snapshot,
              theme,
              capabilities: ["review.run", "review.approvePlan", "review.record", "review.navigatePhase", "review.openFull"],
              send: () => {},
            });
          }, { snapshot, entry, theme });
          await page.waitForFunction((digest) =>
            document.getElementById("root")?.getAttribute("data-stele-ready") === digest, snapshot.digest);
          const markers = await page.locator("#root").evaluate((element) => ({
            phase: element.getAttribute("data-stele-phase"),
            scope: element.getAttribute("data-stele-scope"),
            states: [...element.querySelectorAll("[data-stele-status]")].map((state) => [
              state.getAttribute("data-stele-status"), state.getAttribute("data-stele-value"),
            ]),
            attentionTotal: element.querySelector("[data-stele-attention-total]")?.getAttribute("data-stele-attention-total"),
            attention: [...element.querySelectorAll("[data-stele-attention]")].map((item) =>
              item.getAttribute("data-stele-attention")),
            actions: [...element.querySelectorAll("[data-stele-action]")].map((action) =>
              action.getAttribute("data-stele-action")),
            decisionControls: element.querySelectorAll("[data-stele-decision]").length,
          }));
          assert.equal(markers.phase, snapshot.phase, `${name}/${entry}/${theme}: phase`);
          assert.equal(markers.scope, `${snapshot.scope.kind}:${snapshot.scope.id}`, `${name}/${entry}/${theme}: scope`);
          assert.deepEqual(markers.states, Object.entries(snapshot.status), `${name}/${entry}/${theme}: states`);
          assert.equal(markers.attentionTotal, String(snapshot.attentionTotal), `${name}/${entry}/${theme}: total`);
          const shown = entry === "compact" && snapshot.phase === "implementation" && !snapshot.selection.scenarioId
            ? snapshot.attention.slice(0, 3) : snapshot.attention;
          assert.deepEqual(markers.attention, shown.map((item) => item.code), `${name}/${entry}/${theme}: attention`);
          assert.deepEqual(markers.actions.sort(), [...new Set(snapshot.actions.map((action) => action.kind))].sort(),
            `${name}/${entry}/${theme}: actions`);
          assert.ok(markers.decisionControls > 0, `${name}/${entry}/${theme}: decision controls`);
          await page.locator("#root [data-stele-decision]").first().click();
          assert.equal(await page.locator('#root [data-stele-input="reviewer"]').isVisible(), true,
            `${name}/${entry}/${theme}: reviewer input`);
          await page.keyboard.press("Escape");
          process.stdout.write(`verified ${name}/${entry}/${theme}\n`);
        } finally {
          await page.close();
        }
      }
    }
  }
} finally {
  if (browser) await browser.close();
  server.close();
}
