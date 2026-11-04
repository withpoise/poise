# Language-adapter protocol

A language adapter tells Stele how code is understood: which declaration an `@implements` annotation names, which named test a `@verifies` annotation selects, which declarations could carry an anchor, and which files a file depends on. The protocol is versioned JSON over standard input and output, so an adapter can be written in any language and proven with the conformance cases Stele ships.

This page defines **protocol version 1**, which is **frozen**: its requests, responses, and rules no longer change, and the version 1 schemas in the package stay byte-identical. A change to any of them is a new protocol version, which an adapter opts into by listing it in `protocolVersions`. Canonical cases may still be added for rules this page already states. `stele language conformance` reports the protocol version it checks and that it is frozen.

Stele reads every anchor through language adapters; core has no language scanner of its own. Every Stele executable embeds the first-party adapters for TypeScript and JavaScript, and for Go, and a project can add or replace adapters in `stele.config.json`. See [Built-in adapters](#built-in-adapters), [Configuring adapters](#configuring-adapters), and [How Stele uses an analysis](#how-stele-uses-an-analysis).

- The JSON Schemas are [`request.schema.json`](https://github.com/jensvansteen/stele/blob/main/fixtures/language-adapter/v1/request.schema.json) and [`response.schema.json`](https://github.com/jensvansteen/stele/blob/main/fixtures/language-adapter/v1/response.schema.json) in `fixtures/language-adapter/v1/` of the package.
- The canonical conformance cases are in `fixtures/language-adapter/v1/cases/`, and `stele language conformance` runs them. See [Conformance](#conformance).

Stele validates every response strictly. Anything this page does not allow is rejected; a finding names the file and the field.

## The exchange

An adapter is a command: a program and its arguments, started without a shell. Stele writes one request to its standard input and closes it; the adapter writes one response to standard output and exits. Standard error is free-form diagnostic text that Stele shows only when the exchange fails.

| Exit code | Meaning | Standard output |
|---|---|---|
| `0` | The request was answered. Files that could not be analyzed carry a [file error](#file-errors). | The response |
| `2` | The request was refused. | An [error response](#error-responses) |
| anything else | The adapter failed. | Ignored |

Stele may start the adapter from any working directory. Every path in a request or response is relative to the request's `root`, uses `/` as its separator, is clean (no `.` or `..` segments, no trailing `/`), and never escapes the root; `.` names the root itself. An adapter must never resolve a path against its working directory.

## Describe

Stele learns what an adapter handles with a describe request. The describe exchange is the same in every protocol version.

```json
{ "protocolVersion": 1, "operation": "describe" }
```

```json
{
  "protocolVersion": 1,
  "adapter": { "name": "stele-go", "version": "0.1.0" },
  "protocolVersions": [1],
  "languages": [{ "id": "go", "extensions": [".go"] }]
}
```

- `adapter.name` consists of lowercase letters, digits, `.`, `_`, and `-`, and starts with a letter or digit. `adapter.version` is non-empty and has no whitespace. Stele records both, so a changed version is a changed input.
- `protocolVersions` lists every version the adapter supports, ascending. Stele uses the highest version both support; version 1 must be listed.
- `languages` lists at least one language, sorted by `id`. An `id` consists of lowercase letters, digits, and `-`, starting with a letter. `extensions` is a non-empty, sorted list of lowercase file extensions starting with `.`. No extension belongs to two languages.

## Analyze

```json
{
  "protocolVersion": 1,
  "operation": "analyze",
  "root": "/work/shop",
  "tags": ["implements", "verifies"],
  "files": [
    { "path": "cart/cart.go" },
    { "path": "cart/cart_test.go", "content": "package cart\n…" }
  ]
}
```

- `root` is the absolute path of the project root.
- `tags` are the annotation tags to report, sorted and unique, each of lowercase letters and `-`. It may be empty.
- `files` lists at least one file, each path once. The order carries no meaning. When a file has `content`, the adapter analyzes that text instead of the file on disk, as an editor does for an unsaved buffer; the file need not exist.

An adapter refuses, with exit code `2`, a request that is not a JSON object, has an unknown field or lacks a required one, names an unsupported `protocolVersion` or `operation`, or has a `root` that is not absolute or a path that is not clean and relative. Each of these is checked before any file is read.

### The response

```json
{
  "protocolVersion": 1,
  "adapter": { "name": "stele-go", "version": "0.1.0" },
  "files": [
    {
      "path": "cart/cart.go",
      "language": "go",
      "role": "code",
      "declarations": [
        { "kind": "function", "name": "New", "exported": true, "line": 12, "endLine": 14 }
      ],
      "tests": [],
      "annotations": [
        {
          "tag": "implements",
          "text": "req.cart.1a2b3c4d5e6f Create an empty cart",
          "line": 11,
          "column": 4,
          "binding": { "declaration": 0 }
        }
      ],
      "dependencies": [
        { "specifier": "strings", "kind": "static", "line": 3, "resolved": null }
      ]
    }
  ],
  "inputs": ["go.mod"]
}
```

- `protocolVersion` is the requested version, and `adapter` is the adapter's description.
- `files` has exactly one result per requested file, sorted by `path` in ascending byte order, whatever the request's order.
- `inputs` lists, sorted and unique, the repository files other than the requested ones whose content the adapter read to produce the response, such as `go.mod` or `tsconfig.json`. Stele treats them as inputs of the analysis. A file only probed for existence is not an input.

Every line is 1-based. A file's lines are separated by `\n`; a `\r` before it belongs to the line ending. A column is the 1-based byte offset in the UTF-8 encoding of its line.

### A file

A file result has `path`, `language` (one of the adapter's language ids), `role`, and the four lists below, each present and possibly empty.

`role` is `test` when the file is a test file by the language's conventions, and `code` otherwise. Tests are reported only in test files. An annotation in a code file binds only to a declaration, and one in a test file only to a test.

### Declarations

A declaration is a named element that could carry an `@implements` anchor. Each language's notes below say which elements are reported.

| Field | Meaning |
|---|---|
| `kind` | `function`, `method`, `class`, `interface`, `type`, `enum`, `variable`, `constant`, `field`, `property`, or `namespace` |
| `name` | The selector of the declaration. A member is qualified by its container, joined with `.`, such as `Cart.Add` |
| `exported` | Whether the declaration is part of its module's public interface, by the language's rules |
| `line` | The line of the declaration's first token that belongs to it alone, including modifiers, keywords, and decorators, never its comments |
| `endLine` | The line of its last token |

Declarations are sorted by `line`, then by `endLine` descending (an enclosing declaration before the ones it contains), then by `name`, then by `kind`.

### Tests

A test is a named, independently selectable test, a group of tests, or a step within a test.

| Field | Meaning |
|---|---|
| `kind` | `suite` for a group, `test`, or `step` |
| `titlePath` | The titles of the enclosing suites, tests, and steps, outermost first, ending with its own title |
| `line` | The line of the statement that declares it, including a leading `await` or `void` |
| `endLine` | The line of the statement's last token |

Each title in `titlePath` is an object:

- `{ "title": "adds an item" }` is an exact title.
- `{ "title": "adds %i items", "template": true }` is the title pattern of a parameterized test or suite, such as `test.each(rows)("adds %i items", …)`, exactly as written.
- `{ "title": null }` is a title the adapter cannot know without running the code.

A group without a title adds nothing to the title paths inside it and is not reported. Stele composes the runner's selector from the title path, so an adapter never needs to know which test runner a project uses.

Tests are sorted by `line`, then by `endLine` descending, then by kind (`suite`, `test`, `step`), then by title path.

### Annotations

An annotation is an occurrence, inside a comment, of `@` followed by a requested tag, one or more spaces or tabs, and a character that is not whitespace. Text inside string literals, template literals, regular-expression literals, and markup text is never a comment.

| Field | Meaning |
|---|---|
| `tag` | The requested tag, such as `implements` |
| `text` | The text after the tag and its whitespace, up to the earliest of the end of the line, the next annotation on the line, and the comment's closing delimiter, without trailing whitespace |
| `line`, `column` | Where its `@` is |
| `binding` | `{ "declaration": index }`, `{ "test": index }`, or `null` |

Stele reads the identity, step, and description from `text` itself; an adapter knows nothing of Stele's identity grammar.

The **binding** is found from the lines after the annotation's line: a line with only whitespace is blank, a line whose only non-whitespace content is comments is skipped, and the first other line is the binding line. If more than six blank lines come before it, or the file ends first, the binding is `null`. Otherwise the binding is the first entry, in inventory order, of the file's declarations (code file) or tests (test file) whose `line` is the binding line, and `null` when none starts there. Because inventories list an enclosing entry first, an annotation binds to the outermost entry starting on that line.

Annotations are sorted by `line`, then `column`.

### Dependencies

A dependency is a module the file refers to by a literal specifier.

| Field | Meaning |
|---|---|
| `specifier` | The specifier exactly as written, without quotes |
| `kind` | `static`, `dynamic` for a dynamic import, or `type` for a type-only import or export |
| `line` | The line of the specifier |
| `resolved` | The repository path of the file or directory it resolves to, or `null` when it resolves outside the root or not at all |

Dependencies are sorted by `line`, then `specifier`, then `kind`. A specifier that is not a literal is not reported.

### File errors

A file that cannot be analyzed has only `path` and `error`:

```json
{ "path": "cart/broken.go", "error": { "code": "syntax", "message": "expected declaration, found '('", "line": 7 } }
```

`code` is `syntax` when the file does not parse, `unreadable` when it does not exist or cannot be read, and `unsupported` when its extension belongs to none of the adapter's languages. `message` is non-empty; `line` is optional. The other files are still analyzed.

### Error responses

A refused request is answered with exit code `2` and:

```json
{ "protocolVersions": [1], "error": { "code": "unsupported-version", "message": "protocol version 3 is not supported" } }
```

`code` is `invalid-request`, `unsupported-version`, or `unsupported-operation`.

## Determinism

The same request must produce byte-identical standard output, whatever the order of `files` in the request and however often the adapter runs. Stele computes the **output digest** of a validated response as `sha256:` and the SHA-256 of the response re-encoded by Stele in the protocol's field order without insignificant whitespace, so an adapter's formatting never changes the digest.

## Language notes

### Go

- **Role:** a file whose name ends in `_test.go` is a test file.
- **Declarations:** every top-level function (`function`), method (`method`, named `Receiver.Method` after the receiver's base type, without pointer or type parameters), type (`interface` for an interface type, otherwise `type`), variable (`variable`), and constant (`constant`); every name of a multi-name specification is its own declaration, and `_` is never reported. A specification inside a parenthesized group starts at its name; a single specification starts at its `var`, `const`, or `type` keyword. `exported` follows Go's rule for the declaration's own name. Test functions are declarations too.
- **Tests:** in a test file, every top-level `func TestXxx(t *testing.T)` that `go test` would run, with the title path `[TestXxx]`. Subtests are not reported in version 1.
- **Dependencies:** every import, `static`. With a `go.mod` in the root, an import path equal to its module path resolves to `.`, and one below it to the matching directory when that directory exists. The `go.mod` is an input whenever an analyzed file has an import.

### TypeScript and JavaScript

- **Role:** a file whose name contains `.test.` or `.spec.` is a test file.
- **Declarations:** top-level functions, classes, interfaces, type aliases, enums (including `const enum`), and namespaces; top-level variables, one per declared identifier (destructuring is not reported), as `function` when initialized with a function or arrow function, `constant` for another `const`, and `variable` otherwise; class members as `Class.member`: methods, getters, setters, and fields initialized with a function as `method`, other fields as `field`, never the constructor; and the properties of an object literal that initializes a top-level variable, directly or as the first argument of a call, as `variable.key`: `method` for a method or a function value, `property` otherwise. Functions declared inside the body of any reported function, at any depth and also inside callbacks, as function declarations or variables initialized with a function, are `function` declarations named after their enclosing declaration, such as `App.runValidation`, and are never exported; classes inside a body are not entered. Overload signatures and their implementation are one declaration, starting at the first signature. `export default` of an anonymous function or class is named `default`, while a named one keeps its own name; of another expression that is not an identifier, it is a `constant` named `default`. `exported` is true for a declaration with `export`, one named in a local `export { … }` list or by `export default name`, and a member or property of an exported container that is neither `private` nor `#private`.
- **Tests:** calls of `test` and `it` (`test`), `describe` and `test.describe` (`suite`), and `test.step` (`step`), with any chain of modifiers such as `.only`, `.skip`, `.todo`, `.concurrent`, or `.serial`, anywhere in a test file. `.each(…)` and `.for(…)` make the title a `template`. A title is exact when it is a string literal, a template literal without substitutions, or an identifier naming a top-level `const` initialized with one; otherwise it is `null`.
- **Dependencies:** `import` and `export … from` declarations (`type` when the whole declaration is type-only), `import x = require(…)` and `require(…)` calls (`static`), and `import(…)` (`dynamic`). A relative specifier resolves against the file's directory: the path itself when it is a file, then the TypeScript source for a JavaScript extension (`.js`→`.ts`, `.tsx`; `.jsx`→`.tsx`; `.mjs`→`.mts`; `.cjs`→`.cts`), then the path with `.ts`, `.tsx`, `.d.ts`, `.mts`, `.cts`, `.js`, `.jsx`, `.mjs`, `.cjs` appended, then the same names as `index` inside it as a directory. Any other specifier first tries the `paths` of the nearest `tsconfig.json` from the file's directory up to the root (the pattern with the longest prefix before its `*`, each substitution relative to `baseUrl` or the configuration's directory, resolved the same way), then the specifier relative to its `baseUrl` when it has one; `extends` is not followed. Then come the workspace packages whose directories the `workspaces` of the root `package.json` name (paths whose segments may be `*`): a specifier equal to a package's `name` resolves to the package directory, and one below it resolves inside the package as a relative path would, or to the package directory when that does not resolve. When an analyzed file has a non-relative specifier, the nearest `tsconfig.json` of that file, the root `package.json`, and each workspace package's `package.json` are inputs, those that exist.

### Swift

Swift is read by the Swift adapter of `stele-languages`, which a project enables with `languages`. Core runs its tests with the [`swift` and `xcodebuild` runners](/reference/cli#test-names-in-swift-files).

#### Swift folders

`Sources` and `Tests` in the project root are conventional folders, like `src` and `tests`: code anchors bind in `Sources`, and only test anchors in `Tests` unless a runner's folder names it. The folder that holds an `.xcodeproj` or `.xcworkspace` bundle, in the project root or one of its direct subfolders, is a conventional folder for its Swift files, with anchors of any kind. Every scan and the input digest skip `.build`, `.swiftpm`, `DerivedData`, and the contents of `.xcodeproj` and `.xcworkspace` bundles, wherever they are.

#### Gradle folders

Every scan and the input digest skip `.gradle` and `.kotlin`, wherever they are, and a `build` folder whose parent holds `build.gradle.kts`, `build.gradle`, `settings.gradle.kts`, or `settings.gradle`, so generated sources and test output of a Gradle build are never anchors or inputs. A `build` folder anywhere else is scanned as before. Core runs Kotlin tests with the [`gradle` runner](/reference/cli#test-names-in-kotlin-files).

#### External Swift modules

A Swift import the adapter cannot resolve to a repository folder is external, so it does not widen an execution to the whole repository, when its module's first `.`-separated element:

- starts with `_`, such as `_Concurrency` or `_StringProcessing`;
- is a product that the nearest `Package.swift` from the file's folder up to the root names as `.product(name: "<module>"`, or that the `project.pbxproj` of an Xcode project whose folder holds the file names as `productName = <module>;`; Stele reads both as text and never runs them, and the files become inputs of the execution together with `Package.resolved`;
- or is one of these Apple SDK and Swift toolchain modules:

`AVFoundation`, `AVKit`, `Accelerate`, `Accessibility`, `Accounts`, `AppIntents`, `AppKit`, `AppTrackingTransparency`, `AppleArchive`, `AuthenticationServices`, `AutomaticAssessmentConfiguration`, `BackgroundAssets`, `BackgroundTasks`, `BusinessChat`, `CallKit`, `Carbon`, `CarPlay`, `Charts`, `ClassKit`, `CloudKit`, `Cocoa`, `Collaboration`, `Combine`, `Compression`, `Contacts`, `ContactsUI`, `CoreAudio`, `CoreAudioKit`, `CoreBluetooth`, `CoreData`, `CoreFoundation`, `CoreGraphics`, `CoreHaptics`, `CoreImage`, `CoreLocation`, `CoreLocationUI`, `CoreML`, `CoreMIDI`, `CoreMedia`, `CoreMotion`, `CoreNFC`, `CoreServices`, `CoreSpotlight`, `CoreTelephony`, `CoreText`, `CoreTransferable`, `CoreVideo`, `CoreWLAN`, `CryptoKit`, `CryptoTokenKit`, `DataDetection`, `DeveloperToolsSupport`, `DeviceActivity`, `DeviceCheck`, `Darwin`, `Dispatch`, `Distributed`, `EventKit`, `EventKitUI`, `ExtensionFoundation`, `ExtensionKit`, `ExternalAccessory`, `FamilyControls`, `FileProvider`, `FileProviderUI`, `Foundation`, `FoundationEssentials`, `FoundationNetworking`, `FoundationXML`, `GameController`, `GameKit`, `GameplayKit`, `Glibc`, `GroupActivities`, `HealthKit`, `HomeKit`, `IOKit`, `IOSurface`, `ImageCaptureCore`, `ImageIO`, `Intents`, `IntentsUI`, `JavaScriptCore`, `LinkPresentation`, `LocalAuthentication`, `MLCompute`, `MapKit`, `MediaPlayer`, `MessageUI`, `Messages`, `Metal`, `MetalKit`, `MetalPerformanceShaders`, `MetricKit`, `ModelIO`, `MultipeerConnectivity`, `Musl`, `MusicKit`, `NaturalLanguage`, `Network`, `NetworkExtension`, `NotificationCenter`, `ObjectiveC`, `Observation`, `OSLog`, `PDFKit`, `PassKit`, `PencilKit`, `Photos`, `PhotosUI`, `PushKit`, `QuartzCore`, `QuickLook`, `QuickLookThumbnailing`, `QuickLookUI`, `RealityKit`, `RegexBuilder`, `ReplayKit`, `SafariServices`, `SceneKit`, `ScreenCaptureKit`, `Security`, `SensitiveContentAnalysis`, `ServiceManagement`, `SharedWithYou`, `Social`, `SoundAnalysis`, `Speech`, `SpriteKit`, `StoreKit`, `Swift`, `SwiftData`, `SwiftUI`, `Synchronization`, `SystemConfiguration`, `TabularData`, `Testing`, `TipKit`, `UIKit`, `UniformTypeIdentifiers`, `UserNotifications`, `UserNotificationsUI`, `VideoToolbox`, `Vision`, `VisionKit`, `WatchConnectivity`, `WatchKit`, `WeatherKit`, `WebKit`, `WidgetKit`, `XCTest`, `os`.

Any other unresolved Swift import widens the execution with `unresolved-dependency`. A module missing from the list is added in a documented change, never guessed.

#### External Kotlin imports

An unresolved import reported with language `kotlin` is external when its specifier starts with one of these case-sensitive prefixes (including the final dot):

`kotlin.`, `kotlinx.`, `java.`, `javax.`, `jdk.`, `android.`, `androidx.`, `dalvik.`, `com.android.`, `com.google.android.`, `org.junit.`, `junit.`, `org.jetbrains.`, `org.intellij.`, `org.hamcrest.`.

These imports do not widen an execution to the whole repository. Near-misses such as `kotlinfoo.Bar`, `javaxyz`, and `com.androidx` do not match. Resolved repository imports are always followed, even within these namespaces. The rule does not apply to other languages.

Every other unresolved Kotlin import still widens the execution with `unresolved-dependency`, including in a Gradle build whose settings the adapter read. Settings alone do not establish complete local resolution; custom source roots, remapped project folders, and composite builds need a separate rule. Projects can declare additional build and dependency files through [`inputs`](./cli#declared-inputs).

## Built-in adapters

Every Stele executable embeds the adapters of one pinned release of [`jensvansteen/stele-languages`](https://github.com/jensvansteen/stele-languages), named in the repository's `internal/stele/languages.pin.json`:

| Adapter | Languages | Runs as |
|---|---|---|
| `stele-typescript` | `javascript` (`.cjs`, `.js`, `.jsx`, `.mjs`), `typescript` (`.cts`, `.mts`, `.ts`, `.tsx`) | `node <file>`; needs Node.js 24 or newer on `PATH` |
| `stele-go` | `go` (`.go`) | a static executable for the executable's own platform |

A built-in adapter needs no configuration and no network access. Its name, version, and languages come from the pin, so Stele starts no describe process for it. Before it runs one, Stele extracts the adapter's files into `<user cache directory>/stele/languages/<SHA-256 of its executable file>/`, or into the system temporary directory when there is no writable user cache, and replaces a file whose content no longer matches its pinned SHA-256. An adapter that no file of the project needs is never started, so a Go-only project never starts Node.js. When a run needs `stele-typescript` and Node.js is missing or too old, the command exits with code `2` and names the adapter and the requirement.

The build verifies the pinned release before it embeds anything: the asset's SHA-256, a manifest equal to the pinned one, and every listed file's SHA-256. It selects each adapter's executable file per platform by the manifest's `platform` and `executable` fields, never by file name. Each platform's executable embeds the TypeScript adapter and only its own platform's Go adapter. Packing the npm package also proves the embedded adapters: each must describe itself as pinned and pass every canonical case of its languages and Stele's own recorded cases in `fixtures/language-adapter/recorded/`.

## Configuring adapters

`stele.config.json` may contain `languages`, an object that maps an adapter name to an entry:

```json
{
  "languages": {
    "stele-python": { "command": ["uvx", "stele-python"] },
    "stele-go": { "command": ["./tools/stele-go"] },
    "stele-typescript": { "extensions": [".ts", ".tsx", ".mts", ".cts"] }
  }
}
```

| Field | Meaning |
|---|---|
| `command` | The program and its arguments, started without a shell from the project root. A program that contains a `/` is resolved against the project root; any other program is looked up on `PATH`. Required for a name that is not built in; for a built-in name it replaces the embedded adapter |
| `extensions` | A non-empty list that narrows the extensions the adapter handles; each must be one the adapter describes |
| `enabled` | `true` by default; `false` turns the adapter off |

The object is decoded strictly: an unknown field, a name that is not a valid adapter name, a missing or empty `command`, an empty string in `command`, or an extension that is not lowercase or does not start with `.` makes every command exit with code `2`, naming `languages.<name>`. A configured command is described through the protocol, and it must describe itself with its entry's name. Each discovered file goes to the enabled adapter that handles its extension. Two enabled adapters that handle one extension, or an `extensions` entry the adapter does not describe, make every command that reads anchors exit with code `2`; narrow one adapter or turn one off.

## Nested Stele projects

A folder below the project root that directly holds its own `stele.config.json` is a nested Stele project, whatever the file contains, such as an editor extension's fixture project or one project of a monorepo. The project around it skips the folder with everything below it, as it skips `.git`, `node_modules`, and `.build`: anchor discovery in every folder above, the [repository input set](/reference/cli#inputs-of-an-execution), the folders a scoped input set expands, and the language server, which also follows a `stele.config.json` that appears or disappears while it runs. Its anchors are never recorded, reported as dangling, indexed, or run by the outer project. Verify a nested project by running Stele in its folder.

Two references are explicit and still reach it: the `files` globs of a matching [`inputs`](/reference/cli#declared-inputs) entry, and a dependency a language adapter resolves to one of its files. Declare a fixture project that tests read in `inputs`, so they go stale when it changes. Discovery of specifications and plans under `openspec/` is unchanged.

A target `paths` pattern or a runner `match` pattern whose folder before its first wildcard is a nested project, or lies inside one, can never contribute a file. Stele still skips it, and every verification reports a `CONFIG_PATH_NESTED_PROJECT` warning on `stele.config.json` at the pattern's line, naming the pattern, its target or runner entry, and the nested project. A pattern such as `apps/editor/**`, whose folder only contains a nested project further down, is the usual case and reports nothing.

## How Stele uses an analysis

Stele discovers files in the conventional folders (`bin`, `cmd`, `internal`, `pkg`, `src`, `public`, `tools`, `scripts`, `tests`), the folders of [targets](/guide/targets) and [test runners](/reference/cli#test-runners), and the project root (`*.go`, `server.ts`, `server.tsx`, `server.mts`), keeping the files an enabled adapter handles and leaving out [nested Stele projects](#nested-stele-projects). It sends each adapter **one** analyze request with all of its files and the tags `captures`, `implements`, `presents`, and `verifies`, validates the response strictly, and builds the anchors:

- Stele reads each annotation's identity, evidence suffix, step, and description from its tag and text with one grammar for every language.
- An anchor's kind is its file's `role`. A code file below `tests/` contributes anchors only when a runner's folder names it.
- A code anchor's selector is the bound declaration's `name`.
- A test anchor's selector is composed for the runner that runs the file: the title path joined by single spaces in files of a Vitest, Jest, or Playwright entry, and the test's own title otherwise (Node, Go, and other languages). A binding to a `step`, a `suite` outside those three runners, and any template, unknown, or empty title in the composed titles leave the anchor without a selector.
- An adapter that exits with another code than `0`, an invalid response, and a file error `syntax` or `unreadable` make the command exit with code `2`, naming the adapter, the file and line, and the adapter's standard error.

The language server sends the unsaved text of open documents as `content` and keeps each file's analysis by adapter, path, and content digest, so an edit sends only the changed files. A file error in an open document becomes a `LANGUAGE_FILE_ERROR` diagnostic at its line, and the other files keep their anchors.

Evidence lists in `languageAdapters` every adapter that analyzed a file of the run, with its `name`, `version`, `source` (`built-in` or `configured`), `artifactSha256`, and `outputDigest`. The [input set](/reference/cli#inputs-of-an-execution) of an execution includes the name, version, and artifact digest of every adapter that analyzed one of its files, so an execution recorded with another adapter for its files is stale.

Stele also reads every file's `dependencies` and each response's `inputs` to bound what a test can reach: it follows every dependency with a `resolved` path, of every kind, from the test file and the files that implement the requirements it proves, and analyzes a reached file that discovery does not scan only for its dependencies. A dependency that resolves to nothing is external only by a rule Stele knows: a Node.js built-in module, a package a `package.json` declares, the Go standard library, a module the root `go.mod` requires without a local replacement, or an [external Swift module](#external-swift-modules). Any other unresolved dependency, including every one of another language, makes the execution depend on the whole repository. An adapter therefore helps a project most by resolving every specifier it can. A built-in adapter's artifact is its embedded executable file. A configured adapter's artifact digest is the SHA-256 of its command's JSON followed by the content of every command element that names a file inside the project; a program outside the project is identified by its name and version only.

## Conformance

```bash
stele language conformance -- node ./dist/adapter.mjs
```

The command describes the adapter, then runs every protocol case and every case of a language the adapter described. Each case runs in a fresh copy of its project, whose absolute path is the request's `root`. An analyze case passes when the adapter exits with `0` and its response validates and equals the case's expected response, ignoring the adapter's identity and the `message` and `line` of file errors; the adapter then runs a second time with the files in reverse order and must write byte-identical output. An error case passes when the adapter exits with the expected code and the expected error code.

| Option | Meaning |
|---|---|
| `--fixtures DIR` | Read the canonical cases from `DIR` instead of the package's `fixtures/language-adapter/v1` |
| `--cases DIR` | Also run the cases in `DIR`, in the same format, such as an adapter's own cases |
| `--timeout DURATION` | Stop an adapter that has not exited after this long (default `60s`) |
| `--json` | Write the results as JSON |

The command exits with `0` when every case passes, `1` when any fails, and `2` when the arguments are invalid or the adapter cannot be described. The adapter starts from the directory the command runs in.

A case is a directory with a `case.json`, an optional `project/` directory with the files it analyzes, and, for an analyze case that expects a response, an `expected.json`:

```json
{
  "description": "Methods are named after their receiver's base type",
  "language": "go",
  "request": { "protocolVersion": 1, "operation": "analyze", "tags": ["implements"], "files": [{ "path": "cart.go" }] },
  "expect": { "exitCode": 0 }
}
```

- `language` is absent for a protocol case, which every adapter runs.
- `request` is the request without `root`, which the runner adds to an analyze request. A case may give `rawRequest`, a string written as is, instead.
- `expect` has the `exitCode` and, for a refused request, the error `code`.
- `expected.json` is the expected response without `adapter`.
