import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import path from "node:path";
import readline from "node:readline";
import { pathToFileURL } from "node:url";

const binary = process.env.STELE_INSTALLED_BINARY;
const project = process.env.STELE_PROJECT_ROOT;
const source = process.env.STELE_UI_SOURCE_CHECKOUT;
if (!binary || !project || !source) {
  throw new Error("installed MCP Apps journey needs binary, project root, and pinned UI test tooling");
}
const { chromium } = await import(pathToFileURL(path.join(
  source, "packages/review-ui/node_modules/playwright/index.mjs",
)).href);
const child = spawn(binary, ["mcp", "--root", project], {
  cwd: project, env: process.env, stdio: ["pipe", "pipe", "pipe"],
});
let stderr = "";
child.stderr.setEncoding("utf8").on("data", (chunk) => { stderr += chunk; });
const pending = new Map();
let nextID = 1;
const lines = readline.createInterface({ input: child.stdout });
lines.on("line", (line) => {
  try {
    const message = JSON.parse(line);
    if (message.id === undefined) return;
    const item = pending.get(message.id);
    if (!item) return;
    pending.delete(message.id);
    clearTimeout(item.timeout);
    if (message.error) item.reject(new Error(JSON.stringify(message.error)));
    else item.resolve(message.result);
  } catch (error) {
    for (const item of pending.values()) item.reject(error);
    pending.clear();
  }
});
child.on("exit", (code) => {
  for (const item of pending.values()) item.reject(new Error(`MCP server exited ${code}: ${stderr}`));
  pending.clear();
});
function call(method, params = {}) {
  return new Promise((resolve, reject) => {
    const id = nextID++;
    const timeout = setTimeout(() => {
      pending.delete(id);
      reject(new Error(`MCP ${method} timed out: ${stderr}`));
    }, 60_000);
    pending.set(id, { resolve, reject, timeout });
    child.stdin.write(`${JSON.stringify({ jsonrpc: "2.0", id, method, params })}\n`);
  });
}
let browser;
let server;
try {
  await call("initialize", {
    protocolVersion: "2025-06-18", capabilities: {},
    clientInfo: { name: "stele-browser-journey", version: "1" },
  });
  child.stdin.write(`${JSON.stringify({ jsonrpc: "2.0", method: "notifications/initialized" })}\n`);
  const listed = await call("tools/list");
  const toolNames = listed.tools.map((tool) => ({ name: tool.name }));
  // The renderer calls these tools. The server may advertise further tools,
  // such as stele_get_project; the exact server tool set is asserted by the
  // Go MCP and package tests, so additive tools never break this journey.
  const advertised = new Set(listed.tools.map((tool) => tool.name));
  for (const name of [
    "stele_list_reviews", "stele_get_review", "stele_open_review", "stele_open_full_review",
    "stele_run_evidence", "stele_approve_plan", "stele_record_review",
  ]) {
    assert.ok(advertised.has(name), `installed server must advertise the UI tool ${name}`);
  }
  const resource = await call("resources/read", { uri: "ui://stele/review/v1" });
  const document = resource.contents[0]?.text;
  assert.ok(document?.includes("data-stele-ready"), "installed MCP Apps resource must be embedded");

  const hostPage = (snapshot) => `<!doctype html><html><body>
<iframe id="app" src="/mcp/index.html" style="width:760px;height:1200px;border:0"></iframe>
<script>
window.calls = [];
const initial = JSON.parse(atob(${JSON.stringify(Buffer.from(JSON.stringify(snapshot)).toString("base64"))}));
const tools = ${JSON.stringify(toolNames)};
window.addEventListener("message", async (event) => {
  const message = event.data;
  if (!message || typeof message !== "object" || message.id === undefined) return;
  window.calls.push({ method: message.method, params: message.params ?? {} });
  const reply = (result) => event.source.postMessage({ jsonrpc:"2.0", id:message.id, result }, "*");
  if (message.method === "ui/initialize") {
    reply({ tools, _meta:{theme:"light"}, structuredContent:initial });
    return;
  }
  if (message.method === "tools/call") {
    try {
      const response = await fetch("/tool", {method:"POST",headers:{"content-type":"application/json"},
        body:JSON.stringify(message.params)});
      reply(await response.json());
    } catch (error) { reply({isError:true,content:[{type:"text",text:String(error)}]}); }
    return;
  }
  reply({});
});
</script></body></html>`;
  server = createServer((request, response) => {
    const url = new URL(request.url ?? "/", "http://127.0.0.1");
    if (url.pathname === "/mcp/index.html") {
      response.writeHead(200, { "content-type": "text/html; charset=utf-8" }).end(document);
      return;
    }
    if (url.pathname === "/tool" && request.method === "POST") {
      let body = "";
      request.setEncoding("utf8").on("data", (chunk) => { body += chunk; });
      request.on("end", () => {
        const { name, arguments: args } = JSON.parse(body);
        void call("tools/call", { name, arguments: args }).then((result) => {
          process.stdout.write(`tool ${name}: ${result.isError === true ? "error" : "ok"}\n`);
          response.writeHead(200, { "content-type": "application/json" }).end(JSON.stringify(result));
        }).catch((error) => {
          response.writeHead(500, { "content-type": "application/json" }).end(JSON.stringify({
            isError: true, content: [{ type: "text", text: String(error) }],
          }));
        });
      });
      return;
    }
    if (url.pathname === "/host.html") {
      const phase = url.searchParams.get("phase") === "implementation" ? "implementation" : "plan";
      void call("tools/call", {
        name: "stele_open_review", arguments: { phase, scope: { kind: "change", id: "example" } },
      }).then((result) => {
        assert.notEqual(result.isError, true, JSON.stringify(result));
        assert.ok(result.structuredContent?.snapshot, `missing snapshot: ${JSON.stringify(result)}`);
        response.writeHead(200, { "content-type": "text/html; charset=utf-8" })
          .end(hostPage(result.structuredContent.snapshot));
      }).catch((error) => response.writeHead(500).end(String(error)));
      return;
    }
    response.writeHead(404).end();
  });
  await new Promise((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", resolve);
  });
  const origin = `http://127.0.0.1:${server.address().port}`;
  browser = await chromium.launch();
  const page = await browser.newPage();
  const app = page.frameLocator("#app");
  const fontRequests = [];
  page.on("request", (request) => {
    if (/\.woff2(?:$|\?)/u.test(request.url())) fontRequests.push(request.url());
  });

  const navigation = await page.goto(`${origin}/host.html?phase=plan`);
  assert.equal(navigation.status(), 200, await page.locator("body").textContent());
  try {
    await app.locator('[data-stele-phase="plan"][data-stele-ready]').first().waitFor({ timeout: 10_000 });
  } catch (error) {
    process.stderr.write(`host: ${await page.content()}\niframe: ${await app.locator("body").textContent()}\nserver: ${stderr}\n`);
    throw error;
  }
  // The document carries Inter and adds it from bytes: no font request, and a loaded face.
  await page.waitForFunction(() => [...(window.frames[0]?.document.fonts ?? [])].some((face) =>
    face.family.replaceAll('"', "") === "Inter" && face.status === "loaded"), undefined, { timeout: 10_000 });
  assert.deepEqual(fontRequests, [], "the MCP document must not request a font file");
  assert.ok(!document.includes("assets/InterVariable"), "the MCP document must not name a font file");
  process.stdout.write("verified the MCP Apps document carries Inter without a font request\n");
  assert.equal(await app.locator("[data-stele-scope]").first().getAttribute("data-stele-scope"), "change:example");
  const planDigest = await app.locator("[data-stele-ready]").first().getAttribute("data-stele-ready");
  await app.locator('[data-stele-action="approve-plan"]').first().click();
  await app.getByRole("button", { name: "Choose approval" }).click();
  await app.locator('[data-stele-input="reviewer"]').fill("Browser journey");
  await app.getByRole("button", { name: "Confirm 1 chosen entries" }).click();
  try {
    await page.waitForFunction((old) => window.frames[0]?.document
      ?.querySelector("[data-stele-ready]")?.getAttribute("data-stele-ready") !== old,
    planDigest, { timeout: 10_000 });
  } catch (error) {
    process.stderr.write(`approval calls: ${JSON.stringify(await page.evaluate(() => window.calls))}\n`);
    throw error;
  }
  assert.ok((await page.evaluate(() => window.calls)).some((entry) =>
    entry.method === "tools/call" && entry.params.name === "stele_approve_plan"));
  await app.locator('[data-stele-decision="changes-requested"]').first().click();
  await app.locator('[data-stele-input="reviewer"]').fill("Browser journey");
  await app.locator('[data-stele-input="review-note"]').fill("Clarify the disposable example.");
  await app.getByRole("button", { name: "Request changes", exact: true }).click();
  await page.waitForFunction(() => window.calls.some((entry) =>
    entry.method === "tools/call" && entry.params.name === "stele_record_review"));
  assert.ok((await page.evaluate(() => window.calls)).some((entry) =>
    entry.method === "tools/call" && entry.params.name === "stele_record_review"));
  process.stdout.write("verified installed Plan Review approval and feedback\n");

  await page.goto(`${origin}/host.html?phase=implementation`);
  await app.locator('[data-stele-phase="implementation"][data-stele-ready]').first().waitFor();
  const before = await app.locator("[data-stele-ready]").first().getAttribute("data-stele-ready");
  await app.locator('[data-stele-action="run"]').first().click();
  await page.waitForFunction((old) => document.querySelector("iframe")?.contentDocument
    ?.querySelector("[data-stele-ready]")?.getAttribute("data-stele-ready") !== old, before);
  assert.ok((await page.evaluate(() => window.calls)).some((entry) =>
    entry.method === "tools/call" && entry.params.name === "stele_run_evidence"));
  process.stdout.write("verified installed Implementation Review exact run and refresh\n");

  await app.getByRole("button", { name: "Open full review" }).click();
  await page.waitForFunction(() => window.calls.some((entry) => entry.method === "ui/open-link"));
  const opened = (await page.evaluate(() => window.calls)).find((entry) => entry.method === "ui/open-link");
  assert.match(opened.params.url, /^http:\/\/127\.0\.0\.1:\d+\//u);
  const full = await browser.newPage();
  try {
    await full.goto(opened.params.url);
    await full.locator('[data-stele-phase="implementation"][data-stele-ready]').first().waitFor();
  } finally {
    await full.close();
  }
  process.stdout.write("verified server-owned full review from MCP Apps\n");
} finally {
  if (browser) await browser.close();
  if (server) server.close();
  child.stdin.end();
  child.kill("SIGTERM");
}
