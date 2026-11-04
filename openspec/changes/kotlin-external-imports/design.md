## Context

The source of truth is stele-languages origin/main:openspec/changes/kotlin-adapter/design.md at 6e0cb4b, items 1, 3, and 4. The Gradle runner change #170 already composes project/class/method selectors from two adapter titles and runs through the nearest settings root, with project/task selection from build files. Its input-manifest work was explicitly deferred. This change preserves those runners and discovery rules.

## Decisions

Use a case-sensitive prefix check in inputContext.external, in the same dispatch as Swift. Include the trailing dot in each prefix to exclude near-misses. inputContext.unbounded already checks Resolved == nil before external classification, so resolved local paths retain priority. The language is the reported `kotlin`, not an extension or adapter name. Unit tests exercise every prefix and the real graph traversal boundary.

## Gradle build proposal and evaluation

Proposed follow-up: for a Kotlin file whose nearest Gradle settings file was read by its adapter, classify otherwise unresolved imports as external and include that build's settings.gradle(.kts), build.gradle(.kts) files, gradle/libs.versions.toml, and every gradle.lockfile in its executions' inputs. Discover additions and removals as well as changed content; isolate nested builds and projects.

Examined origin/main:languages/kotlin/src/dependencies.ts: Resolver.build reads the nearest settings and parses literal include calls; sourceRoots probes conventional src/<set>/{kotlin,java} folders. Resolver.inputs is a response-wide set, without a per-file build association or completeness flag. It omits includeBuild, projectDir overrides, and custom source roots. Therefore reading settings does not prove every local package was searched. A blanket fallback would hide unresolved local imports and risk retaining stale evidence.

Core inputs.go records reported inputs per adapter, not per analyzed file, and configuration collection includes adapter-reported reads for executions using that adapter. That can conservatively include extra settings, but cannot certify resolution completeness. Gradle runner root overrides and markers also need not equal the adapter's nearest-settings root. Merely adding manifest digests does not cover edits to omitted local source files. The prefix rule needs none of this inference.

## Non-Goals

Gradle manifest collection, general Gradle dependency inference, selectors, test execution, and scan-root changes.

## Open Questions

- For jensvs: should the adapter expose a per-file build association and an explicit resolution-completeness guarantee before unknown imports become external? How should custom source roots, projectDir remaps, composite builds, and dynamic settings invalidate that guarantee?
- Which Gradle configuration files should the follow-up include beyond item 3: gradle.properties, wrapper properties/JAR/scripts, convention plugins, applied scripts, or custom version catalogs? How should nested builds and newly added lockfiles be bounded?
- Pending those decisions, keep unknown imports repository-wide. The broader Gradle rule is deferred, not implemented.

## Verification plan

Two unit scenarios: exact prefixes and language boundaries; resolved graph traversal and unknown-import widening. Run focused and full Go suites with mise, offline lint/typecheck, docs build, and OpenSpec validation. The task authorizes the implementation and its two unit evidence entries. Record that approval through `stele approve --confirmed-in-chat`, preserving its generated decision and event records.
