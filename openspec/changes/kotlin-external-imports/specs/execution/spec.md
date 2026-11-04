<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Recognize external Kotlin imports
Verification-ID: req.execution.c43e9a7d8120

For an unresolved dependency whose reported language is `kotlin`, core SHALL treat the import as external if its specifier starts with one of these case-sensitive prefixes, including the trailing dot: `kotlin.`, `kotlinx.`, `java.`, `javax.`, `jdk.`, `android.`, `androidx.`, `dalvik.`, `com.android.`, `com.google.android.`, `org.junit.`, `junit.`, `org.jetbrains.`, `org.intellij.`, `org.hamcrest.`. Core SHALL still follow resolved repository imports and SHALL preserve other languages' external rules. Every other unresolved Kotlin import SHALL continue to widen the execution with `unresolved-dependency`.

#### Scenario: Recognize exact Kotlin namespaces only
Verification-ID: scn.execution.9a7b21cd304e

- **WHEN** unresolved imports are reported under each documented Kotlin prefix, alongside near-misses such as `kotlinfoo.Bar`, `javaxyz`, and `com.androidx`, or the same specifier is reported in another language
- **THEN** only Kotlin imports matching the documented prefixes receive this external classification

#### Scenario: Preserve local resolution and unknown-import widening
Verification-ID: scn.execution.18b4e1a0c357

- **WHEN** a Kotlin execution reaches a resolved repository import under a documented prefix and an unresolved known import
- **THEN** core follows the resolved path without widening for the known unresolved import, and an additional unknown unresolved import still produces `unresolved-dependency`
