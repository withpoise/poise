// A scripted flow runner for the targeted app map fixture. It "replays" a recorded flow by observing the screens of
// its steps and copying the design of each as the step's capture. The flow book-a-ride drifts on the mobile target
// on purpose: its fourth step observes the ride options again instead of the pickup confirmation.
import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { dirname } from "node:path";

const requestPath = process.argv[process.argv.indexOf("--request") + 1];
const request = JSON.parse(readFileSync(requestPath, "utf8"));
const { flow, outputDir, result, target } = request;
const drift = { mobile: { "book-a-ride": { 4: "rider-ride-options" } } };

const steps = flow.steps.map((step, index) => {
  const screen = drift[target]?.[flow.id]?.[index + 1] ?? step.screen;
  const image = `${outputDir}/${flow.id}.step-${index + 1}.${screen}.png`;
  mkdirSync(dirname(image), { recursive: true });
  copyFileSync(`design/${target}/${screen}.png`, image);
  const content = readFileSync(image);
  const media = { ref: image, digest: "sha256:" + createHash("sha256").update(content).digest("hex"), mediaType: "image/png",
    bytes: content.length, width: content.readUInt32BE(16), height: content.readUInt32BE(20) };
  return { screen, ...(step.state ? { state: step.state } : {}), image: media };
});
mkdirSync(dirname(result), { recursive: true });
writeFileSync(result, JSON.stringify({ schemaVersion: 1, steps }));
