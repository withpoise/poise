// A scripted flow runner for the app map fixture. It "replays" a recorded flow by observing the screens of
// its steps and copying the design of each as the step's capture. The flow rate-a-trip drifts on purpose:
// its third step observes the home screen instead of the rating screen.
import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { dirname } from "node:path";

const requestPath = process.argv[process.argv.indexOf("--request") + 1];
const request = JSON.parse(readFileSync(requestPath, "utf8"));
const { flow, outputDir, result } = request;
const drift = { "rate-a-trip": { 3: "rider-home" } };

const steps = flow.steps.map((step, index) => {
  const screen = drift[flow.id]?.[index + 1] ?? step.screen;
  const target = `${outputDir}/${flow.id}.step-${index + 1}.${screen}.png`;
  mkdirSync(dirname(target), { recursive: true });
  copyFileSync(`design/${screen}-light.png`, target);
  const content = readFileSync(target);
  const image = { ref: target, digest: "sha256:" + createHash("sha256").update(content).digest("hex"), mediaType: "image/png",
    bytes: content.length, width: content.readUInt32BE(16), height: content.readUInt32BE(20) };
  return { screen, ...(step.state ? { state: step.state } : {}), image };
});
mkdirSync(dirname(result), { recursive: true });
writeFileSync(result, JSON.stringify({ schemaVersion: 1, steps }));
