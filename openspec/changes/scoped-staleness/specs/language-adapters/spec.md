<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Record the language adapters with evidence
Verification-ID: req.languageadapters.1c9e7e6da7a2
Evidence SHALL list, in `languageAdapters` ordered by name, every adapter that analyzed at least one file of the run: its name and version, its source, `built-in` or `configured`, the SHA-256 of its artifact, and the output digest of its validated analyze response. A built-in adapter's artifact SHALL be its embedded file. A configured adapter's artifact digest SHALL be the SHA-256 of its command's canonical JSON followed by the content of each element of the command that names a regular file inside the project root. The input set of an execution SHALL include the name, version, and artifact digest of every adapter that analyzed one of its member files, and the repository input set those of every adapter that handles one of its files, so an execution recorded with another adapter for its files is stale. Stele SHALL read evidence of schema versions `1` to `3` without error and treat its outcomes as stale.

#### Scenario: Record the adapters that analyzed a run
Verification-ID: scn.languageadapters.1d62c0fc9823
- **WHEN** `stele test` runs in a project with Go and TypeScript anchors and no other languages
- **THEN** the evidence has schema version `5` and lists `stele-go` and `stele-typescript` with their pinned versions, source `built-in`, artifact SHA-256, and output digests, and lists no other adapter

#### Scenario: Mark evidence stale when an adapter changes
Verification-ID: scn.languageadapters.205f5315b4a0
- **WHEN** evidence was recorded while `languages` replaced `stele-go` with a command that describes version `0.1.0`, and the command now describes version `0.2.0` while every file is unchanged
- **THEN** `stele verify` reports the scenarios of the Go tests and the execution stage as `stale`

#### Scenario: Read evidence recorded before language adapters
Verification-ID: scn.languageadapters.68816f943f6e
- **WHEN** the evidence file has schema version `3` and an input digest recorded by an earlier Stele
- **THEN** `stele verify` reads it without error and reports its outcomes as `stale`
