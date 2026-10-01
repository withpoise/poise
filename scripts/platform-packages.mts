// Packs the four platform packages from the binaries that the build left in
// dist/, at the main package's version, into the given directory, and prints
// the tarball names as JSON.
import { execFileSync } from "node:child_process";
import { chmodSync, copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import {
  type Manifest, type Platform, manifestString, platformPackage, platforms, readManifestText, registry,
} from "./distribution.mts";

const root: string = path.resolve(import.meta.dirname, "..");

function platformManifest(main: Manifest, platform: Platform): Manifest {
  return {
    name: platformPackage(platform),
    version: manifestString(main, "version"),
    description: `The Stele binary for ${platform.title}; installed by @jensvansteen/stele-spec`,
    license: main.license,
    author: main.author,
    repository: main.repository,
    homepage: main.homepage,
    os: [platform.os],
    cpu: [platform.cpu],
    files: ["bin/stele"],
    preferUnplugged: true,
    publishConfig: { registry },
  };
}

// @implements req.distribution.ddd50eb340cf Stage and pack one package per platform
function packPlatformPackages(destination: string): string[] {
  const main = readManifestText(readFileSync(path.join(root, "package.json"), "utf8"));
  const staging = mkdtempSync(path.join(tmpdir(), "stele-platform-packages-"));
  const tarballs: string[] = [];
  try {
    for (const platform of platforms) {
      const binary = path.join(root, "dist", `stele-${platform.os}-${platform.goarch}`);
      if (!existsSync(binary)) {
        throw new Error(`${binary} is missing; build the binaries with npm run build first`);
      }
      const directory = path.join(staging, `${platform.os}-${platform.cpu}`);
      mkdirSync(path.join(directory, "bin"), { recursive: true });
      const manifest = platformManifest(main, platform);
      writeFileSync(path.join(directory, "package.json"), `${JSON.stringify(manifest, null, 2)}\n`);
      writeFileSync(path.join(directory, "README.md"), `# ${manifestString(manifest, "name")}\n\n` +
        `The Stele binary for ${platform.title}. Install \`@jensvansteen/stele-spec\`, which selects it.\n`);
      copyFileSync(path.join(root, "LICENSE"), path.join(directory, "LICENSE"));
      copyFileSync(binary, path.join(directory, "bin", "stele"));
      chmodSync(path.join(directory, "bin", "stele"), 0o755);
      execFileSync("npm", ["pack", "--pack-destination", destination],
        { cwd: directory, stdio: ["ignore", "ignore", "inherit"] });
      const tarball = `${platformPackage(platform).slice(1).replace("/", "-")}-${manifestString(manifest, "version")}.tgz`;
      if (!existsSync(path.join(destination, tarball))) {
        throw new Error(`npm pack did not create ${tarball}`);
      }
      tarballs.push(tarball);
    }
  } finally {
    rmSync(staging, { recursive: true, force: true });
  }
  return tarballs;
}

const destination: string | undefined = process.argv[2];
if (destination === undefined) {
  console.error("usage: node scripts/platform-packages.mts <destination>");
  process.exitCode = 2;
} else {
  mkdirSync(destination, { recursive: true });
  process.stdout.write(`${JSON.stringify(packPlatformPackages(path.resolve(destination)))}\n`);
}
