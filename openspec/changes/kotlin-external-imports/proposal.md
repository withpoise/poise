## Why

Unresolved Kotlin SDK and library imports currently widen every execution to the repository, so unrelated changes rerun Kotlin tests. The Kotlin adapter design at stele-languages origin/main (6e0cb4b), "What core still needs", item 3 supplies the exact prefix list.

## What Changes

- Recognize the documented prefixes only for unresolved imports reported as Kotlin.
- Preserve resolved dependencies, other languages, and widening for unknown imports.
- Document the rule and defer the broader Gradle-build inference pending a resolution contract.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `execution`: recognize external Kotlin imports alongside existing external dependency rules.

## Impact

Core input classification, co-located Go tests, language adapter documentation, and changelog. No protocol, adapter, runner, or discovery changes.
