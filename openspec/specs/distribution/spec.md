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
