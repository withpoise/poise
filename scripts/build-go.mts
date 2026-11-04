import { execFileSync, spawnSync, type SpawnSyncReturns } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { cachedArchive, readPin as readLanguagePin, stage as stageLanguages } from "./languages-release.mts";
import { downloadAndVerify, fullEntryFiles, readPin, workspaceFiles } from "./review-ui-release.mts";

const root: string = path.resolve(import.meta.dirname, "..");
const dist: string = path.join(root, "dist");
const embedded: string = path.join(root, "internal/stele/reviewui/dist");
function readPackageVersion(): string {
  const manifest: unknown = JSON.parse(readFileSync(path.join(root, "package.json"), "utf8"));
  if (typeof manifest !== "object" || manifest === null || !("version" in manifest)) {
    throw new Error("package.json has no version");
  }
  const { version }: { version: unknown } = manifest;
  if (typeof version !== "string" || version === "") {
    throw new Error("package.json has no version");
  }
  return version;
}

const packageVersion: string = readPackageVersion();
const linkerFlags = `-s -w -X github.com/jensvansteen/stele/internal/stele.Version=${packageVersion}`;
const hostArchitecture: string = process.arch === "x64" ? "amd64" : process.arch;
const targets: readonly (readonly [string, string])[] = [
  ["darwin", "arm64"],
  ["darwin", "amd64"],
  ["linux", "arm64"],
  ["linux", "amd64"],
];

rmSync(dist, { recursive: true, force: true });
mkdirSync(dist, { recursive: true });
rmSync(embedded, { recursive: true, force: true });

// @implements req.languageadapters.bbf7276fccca Embed the pinned adapters in every build, or build nothing
function stageLanguageAdapters(): void {
  const pin = readLanguagePin();
  stageLanguages(cachedArchive(pin), pin);
}

try {
  stageLanguageAdapters();
} catch (error: unknown) {
  process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`);
  process.exit(2);
}

// @implements req.mcpreview.b7f336f20b8c
function rendererBuildRequested(): boolean {
  const requested = process.env.STELE_EMBED_REVIEW_UI === "1";
  if (process.env.STELE_EMBED_REVIEW_UI !== undefined && !requested) {
    throw new Error("STELE_EMBED_REVIEW_UI must be 1 when set");
  }
  return requested;
}

const withRenderer = rendererBuildRequested();

// @implements req.mcpreview.56220f85d117
function runRendererFixtureCorpus(): void {
  if (process.env.STELE_VERIFY_RENDERER_FIXTURES !== "1") {
    return;
  }
  if (!process.env.STELE_UI_SOURCE_CHECKOUT) {
    throw new Error("STELE_UI_SOURCE_CHECKOUT is required for release fixture verification");
  }
  const result: SpawnSyncReturns<Buffer> = spawnSync(
    "go", ["test", "-tags=integration", "-run", "^TestEmbeddedRendererCanonicalFixtures$", "-count=1", "./tests"],
    { cwd: root, stdio: ["inherit", 2, 2], env: { ...process.env, STELE_REVIEW_ASSET_ROOT: embedded } },
  );
  if (result.status !== 0) {
    throw new Error("embedded renderer fixture compatibility failed");
  }
}

if (withRenderer) {
  const temporary = mkdtempSync(path.join(tmpdir(), "stele-review-ui-build-"));
  try {
    const archive = await downloadAndVerify(temporary);
    const negative: SpawnSyncReturns<Buffer> = spawnSync(
      "node", ["--test", "tests/review-ui-release.test.mts"],
      { cwd: root, stdio: ["inherit", 2, 2], env: { ...process.env, STELE_VERIFIED_REVIEW_UI_ARCHIVE: archive } },
    );
    if (negative.status !== 0) {
      throw new Error("release-only renderer rejection tests failed");
    }
    const pin = await readPin();
    // The browser workspace and the single-review entries are embedded
    // whole: their entry files and every asset, such as a font, the pin
    // lists for them. The MCP document carries its fonts itself.
    const files = [...new Set(["dist/compact/index.js", "dist/compact/stylex.css", "dist/mcp/index.html",
      ...fullEntryFiles(pin).map((file) => file.path), ...workspaceFiles(pin).map((file) => file.path)])];
    for (const file of files) {
      const destination = path.join(embedded, file.slice("dist/".length));
      mkdirSync(path.dirname(destination), { recursive: true });
      const bytes = execFileSync("tar", ["-xOzf", archive, `package/${file}`], { maxBuffer: 64 * 1024 * 1024 });
      writeFileSync(destination, bytes);
    }
    writeFileSync(path.join(embedded, "manifest.json"), `${JSON.stringify(pin.manifest)}\n`);
    runRendererFixtureCorpus();
  } catch (error: unknown) {
    rmSync(embedded, { recursive: true, force: true });
    throw error;
  } finally {
    rmSync(temporary, { recursive: true, force: true });
  }
}

try {
  if (withRenderer) {
    const result: SpawnSyncReturns<Buffer> = spawnSync(
      "go", ["test", "-tags=reviewui", "-run", "^Test(?:Embedded|LocalReviewHost)", "./internal/stele"],
      { cwd: root, stdio: ["inherit", 2, 2], env: process.env },
    );
    if (result.status !== 0) {
      throw new Error("release-only review UI tests failed");
    }
  }
  for (const [platform, architecture] of targets) {
    const output: string = path.join(dist, `stele-${platform}-${architecture}`);
    const result: SpawnSyncReturns<Buffer> = spawnSync(
      "go",
      ["build", "-trimpath", ...(withRenderer ? ["-tags", "reviewui"] : []),
        "-ldflags", linkerFlags, "-o", output, "./cmd/stele"],
      {
        cwd: root,
        stdio: ["inherit", 2, 2],
        env: { ...process.env, GOOS: platform, GOARCH: architecture, CGO_ENABLED: "0" },
      },
    );
    if (result.status !== 0) {
      process.exitCode = result.status ?? 2;
      break;
    }
    if (platform === process.platform && architecture === hostArchitecture) {
      copyFileSync(output, path.join(dist, "stele"));
    }
  }
  // Packing proves the embedded adapters: each describes itself as pinned and
  // passes the canonical cases and Stele's recorded ones.
  if (process.exitCode === undefined && process.env.STELE_VERIFY_LANGUAGES === "1") {
    const proof: SpawnSyncReturns<Buffer> = spawnSync(
      "go", ["test", "-tags=integration", "-run", "^TestBuiltInLanguageAdapters", "-count=1", "./tests"],
      { cwd: root, stdio: ["inherit", 2, 2], env: process.env },
    );
    if (proof.status !== 0) {
      throw new Error("the embedded language adapters failed their proof; no package is built");
    }
  }
  if (withRenderer && process.exitCode === undefined) {
    const installedPattern = process.env.STELE_VERIFY_RENDERER_FIXTURES === "1"
      ? "^TestInstalled(?:EmbeddedReviewWorksWithoutNPMOrNetwork|EmbeddedWorkspaceWorksWithoutNPMOrNetwork|MCPAppsJourney|OpenJourney|LocalImplementationApprovalJourney|RemoteImplementationApprovalJourney)$"
      : "^TestInstalledEmbedded(?:Review|Workspace)WorksWithoutNPMOrNetwork$";
    const installed: SpawnSyncReturns<Buffer> = spawnSync(
      "go", ["test", "-tags=integration", "-run", installedPattern, "-count=1", "./tests"],
      { cwd: root, stdio: ["inherit", 2, 2], env: process.env },
    );
    if (installed.status !== 0) {
      throw new Error("installed release review UI test failed");
    }
  }
} finally {
  // Stele's self-check runs its anchored tests after this build. Trusted CI
  // keeps the verified assets available for those tests; ordinary builds and
  // release packing still remove the temporary source-tree copy.
  if (process.env.STELE_PRESERVE_EMBEDDED_REVIEW_UI !== "1") {
    rmSync(embedded, { recursive: true, force: true });
  }
}
