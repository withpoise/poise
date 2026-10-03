<!-- stele: spec v1 -->
# distribution Specification

## Purpose
How Stele is packaged and published: what the npm packages that consumers install contain and run, and where releases are published.

## Requirements

### Requirement: Ship only consumer lifecycle scripts
Verification-ID: req.distribution.45385884b7bd

The packed package's `package.json` SHALL keep only the `postinstall` script, which selects the native binary, and SHALL leave out the development scripts, such as `prepare`, which would change a consumer's repository when npm installs the package from a directory or git. Packing SHALL leave the repository's own `package.json` unchanged.

#### Scenario: Pack without development scripts
Verification-ID: scn.distribution.b51579c78185

- **WHEN** a maintainer packs the package with `npm pack` and a consumer installs the tarball
- **THEN** the installed `package.json` lists only the `postinstall` script, the binary is selected, and the repository's `package.json` is byte for byte what it was before packing

### Requirement: Publish releases only to GitHub Packages
Verification-ID: req.distribution.4b886787b396

A release SHALL publish its packages only to GitHub Packages, `https://npm.pkg.github.com`, under the `@jensvansteen` scope, and never to another registry. The release workflow SHALL run only on the maintainer's self-hosted Mac runner, `[self-hosted, stele-mac]`, build and pack once from the tagged commit, publish the four platform packages before the main package with the workflow's `GITHUB_TOKEN` and `packages: write`, use the dist-tag `next` for a prerelease version and `latest` for a stable version, and request no OIDC `id-token`. A package whose exact version is already published with identical contents SHALL be skipped, and one published with different contents SHALL fail the release. After publishing, the release SHALL query the visibility of each of the five packages with the workflow token and SHALL fail, naming the package, when any package is not `private` or its visibility cannot be read. Every packed manifest SHALL name GitHub Packages as its `publishConfig.registry`, SHALL keep a `repository` field linking to the private `jensvansteen/stele` repository, and SHALL NOT be `private`, while the repository's own `package.json` SHALL stay `private`.

#### Scenario: The release workflow publishes only to GitHub Packages
Verification-ID: scn.distribution.553b0099d9cc

- **WHEN** the release workflow guard reads `.github/workflows/release.yml`
- **THEN** it passes, and it rejects a copy that requests `id-token: write`, publishes without `--registry https://npm.pkg.github.com` or to any other registry, publishes the main package before a platform package, maps a prerelease to `latest`, lacks `packages: write`, lacks the visibility check after the last publish or lets it fail without failing the job, or runs on any runner but the maintainer's self-hosted Mac

#### Scenario: Packed manifests target GitHub Packages
Verification-ID: scn.distribution.0a23b5e3486f

- **WHEN** a maintainer packs the main package and the four platform packages
- **THEN** each packed `package.json` has its `@jensvansteen/` name, the repository's version, `publishConfig.registry` `https://npm.pkg.github.com`, a `repository` linking to `jensvansteen/stele`, and no `private`, and the repository's `package.json` is byte for byte what it was before packing

#### Scenario: A package that is not private fails the release
Verification-ID: scn.distribution.11e6e28bb52e

- **WHEN** the release's visibility check reads the five published packages and one of them reports a visibility other than `private`, or its visibility cannot be read
- **THEN** the check exits non-zero with an error naming that package and its visibility or the failure, and it passes only when all five report `private`

### Requirement: Ship each native binary in its own platform package
Verification-ID: req.distribution.ddd50eb340cf

Stele SHALL ship its native binaries in four platform packages, `@jensvansteen/stele-darwin-arm64`, `@jensvansteen/stele-darwin-x64`, `@jensvansteen/stele-linux-arm64`, and `@jensvansteen/stele-linux-x64`. Each SHALL be restricted by `os` and `cpu` to its platform, have the main package's version, and contain only its binary, built by the same build as today, with its manifest, license, and readme. The main package `@jensvansteen/stele-spec` SHALL contain no native binary and SHALL list the four platform packages as `optionalDependencies` pinned to its exact version.

#### Scenario: Pack the platform packages
Verification-ID: scn.distribution.ad07b7ac4a2d

- **WHEN** a maintainer packs the main package and the four platform packages
- **THEN** the main tarball contains no native binary and lists the four packages as optional dependencies at its version, each platform tarball contains exactly one binary with its `os` and `cpu`, and the binary for this machine reports the package version

### Requirement: Select the platform binary at install
Verification-ID: req.distribution.7ae37214903f

Installing the main package SHALL resolve the platform package for the running operating system and architecture from the main package's location, check that its version equals the main package's version, and place its binary at the main package's `bin/stele`, so that the `stele` command runs the native binary and finds the bundled OpenSpec CLI and fixtures. The `bin/stele` file the main package ships SHALL be a launcher that does the same on its first run when the install skipped lifecycle scripts, and then runs the binary with the same arguments, standard streams, and exit code. When the platform package is not installed, the install and the launcher SHALL fail with an error that names the missing package and the likely causes: an unsupported platform, omitted optional dependencies, or a `@jensvansteen` scope that does not point at GitHub Packages with a token. When the versions differ, they SHALL fail naming both versions.

#### Scenario: Install selects this machine's platform package
Verification-ID: scn.distribution.2fd74e858b60

- **WHEN** a consumer configured with the documented `.npmrc` installs the main package, and the registry serves the platform packages
- **THEN** only this machine's platform package is installed, `stele --version` prints the package version, and `stele init` runs the bundled OpenSpec CLI

#### Scenario: Install without lifecycle scripts
Verification-ID: scn.distribution.2803d86a5385

- **WHEN** a consumer installs the main package and its platform package with `--ignore-scripts` and runs `stele --version`
- **THEN** the launcher places the binary and prints the package version, and a second run executes the native binary directly

#### Scenario: Missing platform package
Verification-ID: scn.distribution.3a42062cce89

- **WHEN** a consumer installs the main package while this machine's platform package is unavailable or omitted
- **THEN** the install fails, or the launcher exits non-zero, with an error that names `@jensvansteen/stele-<os>-<cpu>` and the likely causes, and no `stele` binary is placed
