#!/usr/bin/env node
// An example Stele advisor that asks the Claude Code CLI for an advisory
// review overview. It is documentation, not part of Stele: Stele never needs
// a model, and runs this only when stele.config.json names it and someone
// runs `stele advise` or asks for an overview in the browser.
//
//   "advisory": {
//     "command": ["node", "node_modules/@jensvansteen/stele-spec/scripts/advisory/claude-advisor.mjs"],
//     "timeoutSeconds": 600
//   }
//
// It reads Stele's advisor input on standard input, sends the prompt file and
// that input to `claude -p` with no tools, and prints an AdvisoryV1 document.
// Stele stamps the input digest, the time, and who asked, then validates it.
//
// Environment:
//   STELE_ADVISOR_CLAUDE  the Claude Code executable (default: claude)
//   STELE_ADVISOR_MODEL   a model name or alias for --model (default: the CLI's)
//   STELE_ADVISOR_PROMPT  another prompt file (default: advisory-prompt.md here)

import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const directory = path.dirname(fileURLToPath(import.meta.url));

function fail(message) {
  process.stderr.write(`claude-advisor: ${message}\n`);
  process.exit(1);
}

function isObject(value) {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function lines(value) {
  return Array.isArray(value) ? value.filter((item) => typeof item === "string") : [];
}

// The reply's JSON object: the whole text, a fenced json block, or the
// outermost braces.
//
// @implements req.advisoryreview.6287d0359205
function extractObject(text) {
  const candidates = [text, /```(?:json)?\s*\n([\s\S]*?)\n```/u.exec(text)?.[1]];
  const first = text.indexOf("{");
  const last = text.lastIndexOf("}");
  if (first >= 0 && last > first) {
    candidates.push(text.slice(first, last + 1));
  }
  for (const candidate of candidates) {
    try {
      const value = JSON.parse(candidate ?? "");
      if (isObject(value)) {
        return value;
      }
    } catch {
      // Try the next candidate.
    }
  }
  return undefined;
}

const input = readFileSync(0, "utf8");
let request;
try {
  request = JSON.parse(input);
} catch {
  fail("the advisor input is not JSON");
}
const prompt = readFileSync(process.env.STELE_ADVISOR_PROMPT ?? path.join(directory, "advisory-prompt.md"), "utf8");
const model = process.env.STELE_ADVISOR_MODEL;
const arguments_ = ["-p", "--output-format", "json", "--tools", "", "--no-session-persistence"];
if (model) {
  arguments_.push("--model", model);
}
const result = spawnSync(process.env.STELE_ADVISOR_CLAUDE ?? "claude", arguments_, {
  input: `${prompt}\n\n## Advisor input\n\n\`\`\`json\n${input}\n\`\`\`\n`,
  encoding: "utf8",
  maxBuffer: 16 * 1024 * 1024,
});
if (result.error) {
  fail(`could not run Claude Code: ${result.error.message}`);
}
if (result.status !== 0) {
  fail(`Claude Code exited with status ${result.status}: ${result.stderr.trim()}`);
}
let reply;
try {
  reply = JSON.parse(result.stdout);
} catch {
  fail("Claude Code did not answer with JSON output");
}
if (!isObject(reply) || reply.is_error || typeof reply.result !== "string") {
  fail(`Claude Code reported an error: ${isObject(reply) ? String(reply.result) : "no result"}`);
}
const answer = extractObject(reply.result);
if (!answer || !isObject(answer.overview) || !Array.isArray(answer.requirements)) {
  fail("the model's reply is not an advisory with an overview and requirements");
}
const usedModel = model ?? (isObject(reply.modelUsage) ? Object.keys(reply.modelUsage)[0] : undefined);
const overview = {
  summary: typeof answer.overview.summary === "string" ? answer.overview.summary : "",
  focus: lines(answer.overview.focus),
};
if (typeof answer.overview.impact === "string") {
  overview.impact = answer.overview.impact;
}
const advisory = {
  schemaVersion: 1,
  change: request.change,
  phase: request.phase,
  generator: { name: "claude-code-example", model: usedModel ?? "claude-code-default", version: "1" },
  overview,
  requirements: answer.requirements.filter(isObject).map((item) => ({
    id: item.id,
    impact: item.impact,
    reasons: lines(item.reasons),
    reviewFocus: lines(item.reviewFocus),
    paths: lines(item.paths),
  })),
};
process.stdout.write(`${JSON.stringify(advisory, null, 2)}\n`);
