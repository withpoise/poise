<!-- stele: spec v1 -->
## Purpose

Define how Stele understands code only through language adapters: the versioned protocol, its strict validation and conformance cases, the first-party adapters every release embeds, their configuration and routing, and how their analysis becomes anchors and evidence.

## ADDED Requirements

### Requirement: Embed the pinned first-party adapters
Verification-ID: req.languageadapters.bbf7276fccca
Every Stele executable SHALL embed the first-party language adapters from the release of `jensvansteen/stele-languages` that the committed pin names: the `stele-typescript` adapter for TypeScript and JavaScript, and the `stele-go` adapter built for the executable's own operating system and architecture. An executable SHALL NOT contain another platform's Go adapter. The build SHALL use the pinned release only after it has verified the release asset's SHA-256, checked that the asset's manifest equals the pinned manifest, and checked the SHA-256 of every file the manifest lists. It SHALL select each adapter's executable file for a platform by the manifest's `platform` and `executable` fields, never by file name. When the asset cannot be downloaded or fails verification, the build SHALL stop without producing an executable, and its error SHALL name the pinned release and say how to authenticate. Before an executable is packaged, the build SHALL require each embedded adapter to describe itself with the name and version that the pin records, and to pass every protocol case, every canonical case of the languages it describes, and every case of those languages that Stele keeps as its own recorded analyses.

#### Scenario: Refuse to build without the verified pinned release
Verification-ID: scn.languageadapters.6e1a62b717c1
- **WHEN** the build runs and the pinned release asset cannot be downloaded, or its SHA-256 differs from the pin
- **THEN** the build fails without producing an executable, and its error names the pinned repository and tag and says how to authenticate

#### Scenario: Embed only the executable's own Go adapter
Verification-ID: scn.languageadapters.01c714e75a83
- **WHEN** the build produces the `darwin` and `linux` executables for `arm64` and `amd64`
- **THEN** each executable embeds the TypeScript adapter and exactly the Go adapter for its own operating system and architecture

#### Scenario: Prove the embedded adapters against the canonical cases
Verification-ID: scn.languageadapters.7c853725fcb6
- **WHEN** the build has embedded the pinned adapters
- **THEN** each one describes itself with its pinned name and version and passes every protocol case, every canonical case of the languages it describes, and Stele's own recorded cases of those languages

### Requirement: Run the built-in adapters from a verified cache
Verification-ID: req.languageadapters.8807cffcf89c
Stele SHALL use the embedded adapters as its built-in adapters without configuration and without network access. The name, version, and languages of a built-in adapter SHALL come from the pin. Before running a built-in adapter, Stele SHALL extract its file into a directory named by the file's SHA-256 under the user cache directory, and SHALL replace the extracted file whenever its content no longer matches that SHA-256. Stele SHALL run the Go adapter as an executable and the TypeScript adapter as `node <file>`, without a shell, with the project root as its working directory. When a run routes a file to the TypeScript adapter and Node.js is not on `PATH`, or the adapter fails because the Node.js version is older than 24, the command SHALL exit with code `2` and name the adapter and the Node.js requirement. A run that routes no file to an adapter SHALL NOT start it.

#### Scenario: Analyze a project without configuration or network
Verification-ID: scn.languageadapters.561dae8a096b
- **WHEN** the installed package runs `stele index --specs` with an empty user cache in a project with Go and TypeScript files, anchors in both, and no `languages` configuration
- **THEN** the anchors of both languages resolve, and the cache holds each extracted adapter under a directory named by its SHA-256

#### Scenario: Replace a changed cached adapter
Verification-ID: scn.languageadapters.f1563d135390
- **WHEN** the extracted Go adapter in the cache has been overwritten with other bytes
- **THEN** the next run replaces it with the embedded file before running it, and the anchors resolve as before

#### Scenario: Name the missing Node.js runtime
Verification-ID: scn.languageadapters.1582bdb9d6ee
- **WHEN** `node` is not on `PATH` and a project has a TypeScript file in a scanned folder
- **THEN** `stele verify` exits with code `2` and names `stele-typescript` and Node.js 24 or newer, and a project with only Go files verifies without starting Node.js

### Requirement: Configure language adapters strictly
Verification-ID: req.languageadapters.74c16777e2e5
`stele.config.json` MAY contain `languages`, an object that maps an adapter name to an entry. A name that is not a built-in adapter SHALL add an adapter, and its entry SHALL set `command`, a non-empty array of non-empty strings: the program and its arguments, started without a shell from the project root. A program that contains a `/` SHALL be resolved against the project root; any other program SHALL be looked up on `PATH`. A built-in adapter's name SHALL change that adapter. Its entry MAY set `command` to replace the embedded file. Any entry MAY set `extensions`, a non-empty list that narrows the extensions the adapter handles, and `enabled`, which is `true` by default, where `false` turns the adapter off. Stele SHALL decode `languages` strictly: a name that is not a valid adapter name, an unknown field, a missing, empty, or non-string `command` element, an extension that does not start with `.` or is not lowercase, or a repeated extension SHALL make every command exit with code `2` and name the entry and the problem. The described adapter name of a configured command SHALL equal its entry's name, or a command that reads anchors SHALL exit with code `2`, naming both names. A project without `languages` SHALL use the built-in adapters.

#### Scenario: Add an adapter for another language
Verification-ID: scn.languageadapters.9d783d783dec
- **WHEN** `languages` maps `stele-python` to a command whose adapter describes the language `python` with the extension `.py`, and a `.py` file in a scanned folder has an `@implements` anchor
- **THEN** Stele sends the `.py` file to that command and the anchor resolves to the declaration the adapter reports

#### Scenario: Replace a built-in adapter's command
Verification-ID: scn.languageadapters.c4d29a45a413
- **WHEN** `languages` maps `stele-go` to `{"command": ["./tools/stele-go"]}`, a local build that describes itself as `stele-go`
- **THEN** Go files are analyzed by `./tools/stele-go` and not by the embedded Go adapter

#### Scenario: Turn off a built-in adapter
Verification-ID: scn.languageadapters.832d1cdd1d60
- **WHEN** `languages` maps `stele-typescript` to `{"enabled": false}` in a project with TypeScript and Go files
- **THEN** no TypeScript file is analyzed and Node.js is not started, and Go anchors resolve as before

#### Scenario: Reject an invalid languages entry
Verification-ID: scn.languageadapters.cd56181c0787
- **WHEN** a `languages` entry has an unknown field `shell`, an entry for a name that is not built in has no `command`, or an entry's `command` is an empty array
- **THEN** every command exits with code `2` before verifying, naming the entry and the problem

### Requirement: Route files to adapters by extension
Verification-ID: req.languageadapters.32cb563d3fc1
Stele SHALL send each discovered file to the enabled adapter whose handled extensions contain the file's lowercase extension. An adapter SHALL handle the extensions its description declares, or, when its entry sets `extensions`, only those. Every extension in `extensions` SHALL be one the adapter describes. When two enabled adapters handle the same extension, or `extensions` names an extension the adapter does not describe, a command that reads anchors SHALL exit with code `2`, naming the adapters and the extension. Discovery SHALL look for files with the handled extensions in the folders it already scans, and SHALL NOT read a file whose extension no enabled adapter handles.

#### Scenario: Reject two adapters for one extension
Verification-ID: scn.languageadapters.f4f4187cc049
- **WHEN** `languages` adds `my-js`, which describes the extension `.js`, while the built-in `stele-typescript` also handles `.js`
- **THEN** `stele verify` exits with code `2` and names `my-js`, `stele-typescript`, and `.js`

#### Scenario: Narrow an adapter to resolve an overlap
Verification-ID: scn.languageadapters.8d31422c0a50
- **WHEN** `languages` adds `my-js` for `.js` and narrows `stele-typescript` to `[".ts", ".tsx", ".mts"]`
- **THEN** `.js` files are analyzed only by `my-js`, and `.ts` files only by `stele-typescript`

#### Scenario: Reject an extension the adapter does not describe
Verification-ID: scn.languageadapters.f835630cac67
- **WHEN** `languages` narrows `stele-go` to `[".rs"]`
- **THEN** `stele verify` exits with code `2`, naming `stele-go` and `.rs`

### Requirement: Build anchors from one analysis per adapter
Verification-ID: req.languageadapters.42c0184a939c
Every command that reads anchors SHALL send each adapter that has routed files one analyze request with all of them and the tags `captures`, `implements`, `presents`, and `verifies`, and SHALL validate the response as the requirement "Validate an analyze response strictly" defines. Stele SHALL read each annotation's identity, evidence suffix, step, and description from the annotation's tag and text with the same grammar for every language. An anchor's kind SHALL be the role that the adapter reports for its file. A code anchor's selector and declaration line SHALL be the name and line of the declaration it binds to. A test anchor's selector SHALL be composed from the title path of the test it binds to, according to the runner that runs the file:

- the Go runner and the Node runner: the test's own title;
- the Vitest, Jest, and Playwright runners: the titles of the path joined by single spaces.

An anchor SHALL have no selector when its binding is `null`, when it binds to a `step`, when any title of the composed selector is a template, unknown, or empty, or when, in a file of the Go or Node runner, it binds to a `suite`. When an adapter exits with a code other than `0`, when its response fails validation, or when a file has an `unreadable` or `syntax` error, the command SHALL exit with code `2`, naming the adapter, and the file and line when they are known, with the adapter's standard error.

#### Scenario: Send one request per adapter
Verification-ID: scn.languageadapters.ef43545fbba3
- **WHEN** `stele verify` runs in a project with Go code and test files, TypeScript code and test files, and a TSX file with `@presents` and a test with `@captures`
- **THEN** the Go adapter and the TypeScript adapter each receive exactly one analyze request, listing all of their files and the four tags, and the behavioral and UI anchors of both languages resolve

#### Scenario: Compose test selectors per runner
Verification-ID: scn.languageadapters.6220e425f50a
- **WHEN** a Node test file and a Vitest test file each anchor `it("adds an item", …)` inside `describe("Cart", …)`, a Go test file anchors `TestAdd`, and anchors also precede a `test.each(rows)("adds %i", …)` call and a `test.step("pays", …)` call
- **THEN** the selectors are `adds an item`, `Cart adds an item`, and `TestAdd`, and the anchors on the templated test and on the step have no selector

#### Scenario: Stop on an invalid adapter response
Verification-ID: scn.languageadapters.d3f293f438c0
- **WHEN** an adapter's analyze response leaves out one of the requested files
- **THEN** the command exits with code `2`, naming the adapter and the missing file

#### Scenario: Stop on a file that does not parse
Verification-ID: scn.languageadapters.ce70589417a3
- **WHEN** a scanned TypeScript file has a syntax error on line 7
- **THEN** `stele verify` exits with code `2` and names the file, line 7, and the adapter's message

### Requirement: Analyze open documents in the language server
Verification-ID: req.languageadapters.a3641fb10d0a
The language server SHALL analyze files through the same adapters, sending the text of every open document that differs from the saved file as the file's `content`. It SHALL keep each file's analysis keyed by its adapter's identity, its path, the runner that runs it, and the SHA-256 of its text, and SHALL send an adapter only the files whose key changed since the last analysis, in one request per adapter. The index after any sequence of updates SHALL equal a full rebuild of the same state. When an open document has a file error, the server SHALL report it as a diagnostic at the error's line, leave that file without anchors, and keep serving the other files.

#### Scenario: Analyze an unsaved edit through its adapter
Verification-ID: scn.languageadapters.ffeb29026d1f
- **WHEN** a user types a new `@implements` anchor for a declared requirement above a function in an open Go file without saving
- **THEN** the next analysis sends that file's unsaved text as its `content`, and hovering the anchor shows the requirement

#### Scenario: Re-analyze only changed files
Verification-ID: scn.languageadapters.14b2db005f4a
- **WHEN** one of three open TypeScript files changes and the other two are unchanged
- **THEN** the next analyze request lists only the changed file, and the index equals the one built from scratch for the same state

#### Scenario: Keep serving while a document does not parse
Verification-ID: scn.languageadapters.de5c86886dfa
- **WHEN** an open Go document is edited into a syntax error
- **THEN** the server reports a diagnostic at the error's line naming the adapter's message, and anchors in other files still resolve

### Requirement: Record the language adapters with evidence
Verification-ID: req.languageadapters.1c9e7e6da7a2
Evidence SHALL have schema version `4` and SHALL list, in `languageAdapters` ordered by name, every adapter that analyzed at least one file of the run: its name and version, its source, `built-in` or `configured`, the SHA-256 of its artifact, and the output digest of its validated analyze response. A built-in adapter's artifact SHALL be its embedded file. A configured adapter's artifact digest SHALL be the SHA-256 of its command's canonical JSON followed by the content of each element of the command that names a regular file inside the project root. The input digest SHALL include the name, version, and artifact digest of every adapter that analyzes at least one file, so evidence recorded with another adapter set is stale. Stele SHALL read evidence of schema versions `1` to `3` without error and treat its outcomes as stale.

#### Scenario: Record the adapters that analyzed a run
Verification-ID: scn.languageadapters.1d62c0fc9823
- **WHEN** `stele test` runs in a project with Go and TypeScript anchors and no other languages
- **THEN** the evidence has schema version `4` and lists `stele-go` and `stele-typescript` with their pinned versions, source `built-in`, artifact SHA-256, and output digests, and lists no other adapter

#### Scenario: Mark evidence stale when an adapter changes
Verification-ID: scn.languageadapters.205f5315b4a0
- **WHEN** evidence was recorded while `languages` replaced `stele-go` with a command that describes version `0.1.0`, and the command now describes version `0.2.0` while every file is unchanged
- **THEN** `stele verify` reports the affected scenarios and the execution stage as `stale`

#### Scenario: Read evidence recorded before language adapters
Verification-ID: scn.languageadapters.68816f943f6e
- **WHEN** the evidence file has schema version `3` and an input digest recorded by an earlier Stele
- **THEN** `stele verify` reads it without error and reports its outcomes as `stale`

### Requirement: Freeze protocol version 1
Verification-ID: req.languageadapters.2ba744f9531b
Protocol version 1 SHALL be frozen. The request and response JSON Schemas of version 1 that the package ships SHALL be byte-identical to those of the release that froze it. A change to the requests, responses, or rules of version 1 SHALL be made as a new protocol version that adapters opt into through their described `protocolVersions`. The canonical cases MAY grow only with cases for rules that version 1 already states. `stele language conformance` SHALL state that the protocol version it checks is frozen, in its text output and as `protocol` with `version` and `status` in its JSON output.

#### Scenario: Report the frozen protocol
Verification-ID: scn.languageadapters.54e4b28dd69c
- **WHEN** `stele language conformance --json` runs against an adapter that passes every case
- **THEN** the result contains `"protocol": {"version": 1, "status": "frozen"}`, and the text output names protocol version 1 as frozen

#### Scenario: Keep the version 1 schemas unchanged
Verification-ID: scn.languageadapters.a45835c34fa3
- **WHEN** the version 1 request and response schemas in the package are compared with the digests recorded when version 1 was frozen
- **THEN** both digests are equal
