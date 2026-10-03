<!-- stele: spec v1 -->
# language-adapters Specification

## Purpose
Read anchors, declarations, tests, and dependencies of any language through language adapters: the versioned protocol between Stele and an adapter, its conformance cases, and how Stele describes, runs, and checks adapters.

## Requirements

### Requirement: Describe a language adapter
Verification-ID: req.languageadapters.a0b86dbb15ef

A language adapter SHALL be a command, an argument list that Stele starts without a shell, that reads one JSON request from standard input and writes one JSON response to standard output, and that resolves every path against the request's `root`, never against its working directory. Stele SHALL describe an adapter with the request `{"protocolVersion": 1, "operation": "describe"}` and SHALL accept only a response, from an adapter that exited with code `0`, that names the adapter (`name` of lowercase letters, digits, `.`, `_`, and `-`, and a non-empty `version` without whitespace), lists the protocol versions it supports including `1`, and lists at least one language, each with a lowercase identifier and at least one file extension starting with `.`, where no extension belongs to two languages.

#### Scenario: Accept an adapter's description
Verification-ID: scn.languageadapters.9bfe5cad8da3

- **WHEN** an adapter answers the describe request with its name `stele-go`, version `0.1.0`, protocol versions `[1]`, and the language `go` with the extension `.go`
- **THEN** Stele accepts the description and uses `go` and `.go` to select the cases and files for that adapter

#### Scenario: Reject an adapter that does not speak version 1
Verification-ID: scn.languageadapters.5eb969a6e60b

- **WHEN** an adapter's describe response lists only the protocol version `2`
- **THEN** Stele rejects the adapter with a finding that it does not support protocol version `1`

### Requirement: Validate an analyze response strictly
Verification-ID: req.languageadapters.f30bde2029f3

Stele SHALL decode an analyze response strictly and SHALL reject it with a finding that names the file and the field when: the response has an unknown field or lacks a required one; its `protocolVersion` is not the requested version; its adapter differs from the described adapter; its `files` do not list each requested path exactly once, in ascending byte order of the path; a file has both an `error` and inventories, or neither; a file's `role` is not `code` or `test`, or its language is not one the adapter described; a declaration's `kind`, a test's `kind`, or a dependency's `kind` is not one of the protocol's values; a line is below `1`, beyond the file's last line, or an `endLine` precedes its `line`; declarations, tests, annotations, or dependencies are not in the protocol's order; an annotation's tag was not requested, its text is empty, untrimmed, or spans lines; an annotation binds to a declaration in a test file, to a test in a code file, to an index outside the inventory, or to an entry that starts on or before the annotation's line; or a resolved dependency path or an input path is absolute, not clean, or escapes the root, or an input names a requested file.

#### Scenario: Reject a response that leaves out a requested file
Verification-ID: scn.languageadapters.93d90a2ded34

- **WHEN** Stele requests the analysis of `a.go` and `b.go` and the response lists only `a.go`
- **THEN** validation fails with a finding that names `b.go` as missing from `files`

#### Scenario: Reject a binding to the wrong inventory
Verification-ID: scn.languageadapters.a804a93f3043

- **WHEN** an annotation in a file whose role is `code` binds to `{"test": 0}`
- **THEN** validation fails with a finding that names the file and the annotation's `binding`

#### Scenario: Reject an unknown field
Verification-ID: scn.languageadapters.1b447280282f

- **WHEN** a declaration in an otherwise valid response carries a field `visibility`
- **THEN** validation fails with a finding that names the unknown field

### Requirement: Digest a validated response
Verification-ID: req.languageadapters.96b7ad7e0d4b

Stele SHALL compute the output digest of a validated analyze response as `sha256:` followed by the lowercase hexadecimal SHA-256 of its canonical JSON: the response re-encoded by Stele with the protocol's field order and without insignificant whitespace. Two responses that differ only in whitespace or in the order of object keys SHALL have the same digest.

#### Scenario: Digest a response independently of its formatting
Verification-ID: scn.languageadapters.bfaf8bd6e987

- **WHEN** two byte-different analyze responses carry the same values, one indented with its keys in reverse order and one compact
- **THEN** both validate and have the same output digest

### Requirement: Ship canonical conformance cases
Verification-ID: req.languageadapters.8d486fdec35b

The package SHALL contain the protocol's request and response JSON Schemas and the canonical conformance cases under `fixtures/language-adapter/v1/`. A case SHALL be a directory with a `case.json` that states its description, its language (absent for a protocol case), the request to send without its `root`, and either the expected exit code and error code or an `expected.json` response, and SHALL hold its project files in a `project/` directory. Every canonical case SHALL be one Stele can run: its request is valid, its expected response validates against its own request, and every file it names exists in its project.

#### Scenario: Validate every canonical case
Verification-ID: scn.languageadapters.b1cf3b206d37

- **WHEN** Stele loads the canonical cases shipped in `fixtures/language-adapter/v1/cases`
- **THEN** there are protocol, Go, and TypeScript cases, and every case's request and expected response pass validation

#### Scenario: Find the cases from the installed package
Verification-ID: scn.languageadapters.553cf7dbd533

- **WHEN** `stele language conformance` runs from an installed package without `--fixtures`
- **THEN** it reads the canonical cases from the package's `fixtures/language-adapter/v1` beside the executable

### Requirement: Run an adapter against the conformance cases
Verification-ID: req.languageadapters.88fea658fdc5

`stele language conformance [--fixtures DIR] [--cases DIR] [--timeout DURATION] [--json] -- <command> [arguments…]` SHALL describe the adapter, then run every protocol case and every language case whose language the adapter described, from the canonical cases and from the directory `--cases` names, each in a fresh copy of its project with the copy's absolute path as the request's `root`. An analyze case SHALL pass when the adapter exits with code `0` and its response validates and equals the expected response, ignoring the adapter's identity and the `message` and `line` of file errors. An error case SHALL pass when the adapter exits with the expected code and writes a response whose error has the expected code. A failed case SHALL name each difference by its JSON path with the expected and actual values. The command SHALL exit with code `0` when every selected case passes, `1` when any fails, and `2` when the arguments are invalid or the adapter cannot be described; `--json` SHALL write the results as JSON instead of text.

#### Scenario: Pass an adapter that answers every case
Verification-ID: scn.languageadapters.2d29588109cc

- **WHEN** an adapter that declares `go` answers every protocol and Go case with its expected response
- **THEN** every protocol and Go case passes, no TypeScript case runs, and the command exits with code `0`

#### Scenario: Name the differences of a failed case
Verification-ID: scn.languageadapters.fb4b912c346c

- **WHEN** an adapter answers a Go case with a declaration named `Cart.add` where the expected response has `Cart.Add`
- **THEN** that case fails with a difference at the declaration's `name` showing both values, and the command exits with code `1`

#### Scenario: Refuse an adapter that cannot be described
Verification-ID: scn.languageadapters.36848aba0b48

- **WHEN** the adapter command exits with code `1` on the describe request
- **THEN** the command runs no case and exits with code `2` with the adapter's exit code and standard error in the message

#### Scenario: Stop an adapter that does not answer
Verification-ID: scn.languageadapters.3ce596ac3f9a

- **WHEN** an adapter does not exit within the `--timeout` of one case
- **THEN** Stele stops the process, that case fails as timed out, and the remaining cases still run

### Requirement: Require deterministic adapter output
Verification-ID: req.languageadapters.030a5f4d1f9d

For every analyze case, the conformance command SHALL run the adapter a second time with the request's files in reverse order and SHALL fail the case unless both runs wrote byte-identical standard output.

#### Scenario: Fail an adapter whose output depends on the request order
Verification-ID: scn.languageadapters.584ffa76fa8c

- **WHEN** an adapter writes a valid response for every request, but formats it differently when the request lists its files in another order
- **THEN** a case with two or more files fails as not deterministic, naming the reverse request order that changed the output
