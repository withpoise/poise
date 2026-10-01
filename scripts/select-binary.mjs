import { existsSync } from "node:fs";
import path from "node:path";
import { installBinary } from "./platform-binary.mjs";

// A source checkout installs before its first build and runs ./dist/stele;
// there is no platform package to select from.
if (!existsSync(path.join(import.meta.dirname, "..", "go.mod"))) {
  try {
    installBinary();
  } catch (error) {
    process.stderr.write(`stele: ${error instanceof Error ? error.message : String(error)}\n`);
    process.exitCode = 1;
  }
}
