// A language adapter that handles no language: it answers the protocol
// cases every adapter runs, for the installed-package conformance test.
import { readFileSync } from "node:fs";

const refuse = (code, message) => {
  process.stdout.write(`${JSON.stringify({ protocolVersions: [1], error: { code, message } })}\n`);
  process.exitCode = 2;
};

let request;
try {
  request = JSON.parse(readFileSync(0, "utf8"));
} catch {
  request = undefined;
}
const clean = (path) =>
  typeof path === "string" &&
  path !== "" &&
  !path.startsWith("/") &&
  path.split("/").every((segment) => segment !== "" && segment !== "." && segment !== "..");

if (typeof request !== "object" || request === null || !Number.isInteger(request.protocolVersion)) {
  refuse("invalid-request", "not a request");
} else if (request.protocolVersion !== 1) {
  refuse("unsupported-version", `protocol version ${request.protocolVersion} is not supported`);
} else if (!["describe", "analyze"].includes(request.operation)) {
  refuse("unsupported-operation", `operation ${request.operation} is not supported`);
} else if (request.operation === "describe") {
  const description = {
    protocolVersion: 1,
    adapter: { name: "stele-none", version: "0.0.1" },
    protocolVersions: [1],
    languages: [{ id: "none", extensions: [".none"] }],
  };
  process.stdout.write(`${JSON.stringify(description)}\n`);
} else if (
  Object.keys(request).some((key) => !["protocolVersion", "operation", "root", "tags", "files"].includes(key)) ||
  typeof request.root !== "string" ||
  !request.root.startsWith("/") ||
  !Array.isArray(request.files) ||
  request.files.length === 0 ||
  !request.files.every((file) => clean(file.path))
) {
  refuse("invalid-request", "invalid analyze request");
} else {
  const files = [...request.files]
    .sort((a, b) => (a.path < b.path ? -1 : 1))
    .map((file) => ({ path: file.path, error: { code: "unsupported", message: "no language" } }));
  const response = { protocolVersion: 1, adapter: { name: "stele-none", version: "0.0.1" }, files, inputs: [] };
  process.stdout.write(`${JSON.stringify(response)}\n`);
}
