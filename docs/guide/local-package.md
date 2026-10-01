# Use a local package

You can test Stele in another repository without publishing it. `npm pack` creates the same main package archive that a release publishes to GitHub Packages, and `scripts/platform-packages.mts` packs the platform packages that carry the binaries.

This is also the supported bridge between the private Stele core and `stele-ui`: the UI repository consumes the packaged executable and canonical review fixtures, never the Go source. Private tagged releases publish the packages to GitHub Packages and attach the same archives to their private GitHub release.

## Pack Stele

From the Stele checkout:

```bash
npm ci
npm pack --pack-destination /path/to/consumer/vendor
node scripts/platform-packages.mts /path/to/consumer/vendor
```

The `prepack` script compiles the Go binaries before npm creates the archive; the second command packs the four platform packages from those binaries.

## Install the archive

From the consuming repository:

```bash
npm install --save-dev ./vendor/jensvansteen-stele-spec-0.1.0-rc.16.tgz ./vendor/jensvansteen-stele-darwin-arm64-0.1.0-rc.16.tgz
npx stele init
```

Install the main archive together with the platform archive for your machine (`darwin` or `linux`, `arm64` or `x64`), in one command. The release archives attached to a GitHub release install the same way offline.

`stele init` sets up OpenSpec and Stele with the packaged CLIs. Continue with [Getting started](/guide/getting-started#plan-a-change-with-your-agent).

This is preferable to a filesystem link for the package-boundary test. It reveals missing packaged files, incorrect relative paths, and executable assumptions that a symlink can hide.

## Refresh after a change

Create a new archive and reinstall that file in the consumer. The archive filename contains the package version, so remove an older local dependency entry when changing versions.

## What the package carries

- the `bin/stele` launcher, which installation replaces with the binary of the platform package for the machine, so the npm `stele` binary runs the compiled Go executable directly;
- the pinned OpenSpec dependency;
- the repository-local skill templates embedded in the Go binary;
- the documentation source.

The consumer owns its OpenSpec Markdown, configuration, linkage plan, anchors, tests, and evidence outputs. Consumer source and test anchors can be TypeScript or Go; other languages require future adapters.

The platform packages carry the macOS and Linux binaries for ARM64 and x64, one each. Installation selects the matching one; an unsupported platform, or a missing platform package, fails with an error that names the package. When an install skipped lifecycle scripts, the first `stele` run places the binary.
