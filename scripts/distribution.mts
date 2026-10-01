// The private distribution of Stele: one main package and four platform
// packages, published only to GitHub Packages.

export const registry = "https://npm.pkg.github.com";
export const owner = "jensvansteen";
export const mainPackage = `@${owner}/stele-spec`;

export interface Platform {
  readonly os: string;
  readonly cpu: string;
  readonly goarch: string;
  readonly title: string;
}

export const platforms: readonly Platform[] = [
  { os: "darwin", cpu: "arm64", goarch: "arm64", title: "macOS arm64" },
  { os: "darwin", cpu: "x64", goarch: "amd64", title: "macOS x64" },
  { os: "linux", cpu: "arm64", goarch: "arm64", title: "Linux arm64" },
  { os: "linux", cpu: "x64", goarch: "amd64", title: "Linux x64" },
];

export function platformPackage(platform: Platform): string {
  return `@${owner}/stele-${platform.os}-${platform.cpu}`;
}

// packageNames lists the platform packages first, in the order they are
// published, and the main package last, which depends on them.
export const packageNames: readonly string[] = [...platforms.map(platformPackage), mainPackage];

export type Manifest = Record<string, unknown>;

function isManifest(value: unknown): value is Manifest {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function readManifestText(text: string): Manifest {
  const manifest: unknown = JSON.parse(text);
  if (!isManifest(manifest)) {
    throw new Error("package.json is not an object");
  }
  return manifest;
}

export function manifestString(manifest: Manifest, field: string): string {
  const value = manifest[field];
  if (typeof value !== "string" || value === "") {
    throw new Error(`package.json has no ${field}`);
  }
  return value;
}
