# Advisory assessment

An advisory is a model-authored overview of what deserves a reviewer's attention in a change. This page is the contract; the [guide](/guide/advisory-review) explains how to produce and read one. An advisory is never a verdict: nothing in it changes a verification result, an approval, attention, ordering, a summary, or archive eligibility.

## AdvisoryV1

```json
{
  "schemaVersion": 1,
  "change": "add-todo",
  "phase": "implementation",
  "inputDigest": "sha256:fff5a3bb4e759194b890beb8d81db5e717b8ee9525c8d6f659211a831f3a0145",
  "generatedAt": "2026-10-01T07:48:50Z",
  "generator": {
    "name": "claude-code-example",
    "model": "claude-opus-5-5",
    "version": "1",
    "requestedBy": { "via": "cli" }
  },
  "overview": {
    "summary": "The most important place to look is `listTodos` in `src/todo.mts`: the requirement asks for insertion order, but the function sorts.",
    "focus": ["listTodos returns [...todos].sort(), which may not keep the order todos were added in"],
    "impact": "high"
  },
  "requirements": [
    {
      "id": "req.todo.1123456789ab",
      "impact": "high",
      "reasons": ["The linked test passes even when the order is wrong, so a passing result could mislead reviewers"],
      "reviewFocus": ["Check whether the 'keeps insertion order' test compares the actual order"],
      "paths": ["src/todo.mts", "tests/todo.test.mts"]
    }
  ]
}
```

| Field | Meaning |
|---|---|
| `schemaVersion` | `1`. |
| `change`, `phase` | The change and phase (`plan` or `implementation`) the advisory assesses. |
| `inputDigest` | The digest of the whole-change review snapshot of that phase the advisory was produced for. Set by Stele when it runs the advisor; required, and checked against the current digest, when an advisory is recorded. |
| `generatedAt` | RFC 3339 UTC time the advisor finished or the advisory was recorded. Set by Stele. |
| `generator.name`, `generator.model`, `generator.version` | What wrote the advisory; `version` is optional. One line each, at most 100 characters. |
| `generator.requestedBy` | How the advisory was requested: `{ "via": "cli" }`, `{ "via": "mcp" }`, `{ "via": "local-review" }`, or `{ "via": "remote-review", "reviewer", "login" }`. Set by Stele. |
| `overview.summary` | [Restricted Markdown version 1](/guide/mcp-review#restricted-markdown-version-1), 1 to 4,000 characters. Advisories stay at version 1 when snapshots declare version 2: a table is refused. |
| `overview.focus` | At most 8 single lines of plain text, each at most 300 characters. |
| `overview.impact` | Optional change-level label: `high`, `moderate`, or `low`. |
| `requirements[].id` | A requirement of that snapshot, each at most once. Requirements may be left unassessed. At most 500 entries. |
| `requirements[].impact` | `high`, `moderate`, or `low`: the consequence of a mistake in that behavior. |
| `requirements[].reasons` | 1 to 5 single lines, each at most 500 characters. |
| `requirements[].reviewFocus` | 0 to 5 single lines, each at most 500 characters. |
| `requirements[].paths` | At most 20 clean repository-relative paths, each one of the snapshot's `implementation.changedFiles` (implementation) or a present `plan.artifacts` path (plan). |

Decoding is strict: an unknown field, a missing field, or a wrong type is invalid, and a document is at most 256 KiB. Plain-text fields are one line without control characters. In `overview.summary`, Stele rejects links, images, footnotes, reference definitions, raw HTML and autolinks, and tables outside code spans and fenced code blocks; this check is lexical and conservative.

### Problems

Validation lists every problem as `{ "code", "message", "path"? }`, where `path` is a JSON location such as `requirements[2].paths[0]`, sorted by path, then code.

| Code | Problem |
|---|---|
| `ADVISORY_UNREADABLE` | The stored file cannot be read, or the document is not JSON. |
| `ADVISORY_SCHEMA` | A wrong `schemaVersion`, a missing field, a wrong type, a value outside an enumeration, or a malformed digest or time. |
| `ADVISORY_UNKNOWN_FIELD` | A field AdvisoryV1 does not define. |
| `ADVISORY_LIMIT` | A document, text, or list larger than its limit. |
| `ADVISORY_TEXT` | Empty text, several lines, or control characters. |
| `ADVISORY_MARKDOWN` | A construct outside restricted Markdown version 1 in `overview.summary`. |
| `ADVISORY_SCOPE` | `change` or `phase` names another change or phase. |
| `ADVISORY_UNKNOWN_REQUIREMENT` | A requirement that is not in the snapshot. |
| `ADVISORY_DUPLICATE_REQUIREMENT` | A requirement assessed twice. |
| `ADVISORY_PATH` | A path that is not clean and repository-relative, or not among the files the snapshot presents. |
| `ADVISORY_STALE` | A recorded advisory whose `inputDigest` is not the current digest. |

These codes describe an advisory, never the change: they are not [diagnostics](/reference/cli#diagnostics) and never affect a verdict.

## In review snapshots

`ReviewSnapshotV1` of a change carries the stored advisory of its phase, when there is one, as `advisory`:

- `{ "state": "current", ...AdvisoryV1 }` when its `inputDigest` is the whole-change digest of the phase and it passes every check against that snapshot;
- `{ "state": "stale", ...AdvisoryV1 }` when it was produced for another digest and passes the checks that do not depend on a snapshot;
- `{ "state": "invalid", "problems": [...] }` otherwise, without the stored fields.

The field is absent when no advisory is stored, and for the current specifications. A focused snapshot carries the same advisory and state as the whole-change snapshot. The field is excluded from the snapshot digest, and the files below every change's `advisory/` folder, active or archived, are excluded from the reviewed input digest, from `changedFiles`, and from the uncommitted paths that block an archive, so recording an advisory never changes what it is bound to. `schemaVersion` stays `1`.

## Advisor input

`stele advise` runs `advisory.command` from the project root with this JSON on standard input, and `stele advise --print-input` prints it:

```json
{
  "schemaVersion": 1,
  "change": "add-todo",
  "phase": "implementation",
  "snapshot": { "...": "the whole-change ReviewSnapshotV1 of the phase, without advisory" },
  "diffs": [{ "path": "src/todo.mts", "status": "modified", "diff": "diff --git …", "truncated": false }]
}
```

`diffs` follows `snapshot.implementation.changedFiles`, with each unified diff against the merge base of that list, at most 64 KiB per file and 1 MiB in total. A diff cut at a limit, omitted after the total limit, or not available as text has `truncated: true`. For the plan phase, `diffs` is empty. The advisor prints one AdvisoryV1 document on standard output, at most 1 MiB; it may leave out `inputDigest`, `generatedAt`, and `generator.requestedBy`, which Stele sets.

## Configuration

```json
{ "advisory": { "command": ["node", "tools/advisor.mjs"], "timeoutSeconds": 600 } }
```

`command` is a non-empty argument list run without a shell. `timeoutSeconds` is 1 to 3600 and defaults to 300. Unknown keys are refused.

## Workspace routes

The [browser workspace](/guide/mcp-review#the-browser-workspace) serves:

| Route | Result |
|---|---|
| `GET api/advisory?change=ID&phase=` | The advisory object of the whole-change snapshot, exactly as the snapshot carries it. `404` `unavailable` when no advisory is stored for the phase or the change is not active. |
| `POST api/advise` `{ "change", "phase", "digest" }` | Runs the advisor at the displayed digest, as `stele advise` does, with `requestedBy` `local-review` or `remote-review`, and answers `200` with the stored advisory object. Listed in the session's routes only when `advisory.command` is configured. |

`POST api/advise` answers a digest that is not current with `409` `stale` and `currentDigest`; another advisor running in the project with `409` `busy`; no configured command or an inactive change with `404` `unavailable`; a failing or timed-out advisor with `422` `failed` and the reason; output that fails validation with `422` `invalid` and its `problems`; and a malformed body with `400` `bad_request`. Aborting the request stops the advisor. A refused request writes nothing. Only the workspace host serves these routes; the review host of `stele open --change` does not.

## MCP tool

`stele_record_advisory` with `{ "change", "phase", "digest", "advisory" }` records an agent's AdvisoryV1 document for the displayed digest, with `requestedBy` `mcp`, and returns the advisory object. A `digest` that is not current fails with code `stale-snapshot` and `currentDigest`; an invalid advisory, including one whose `inputDigest` is not `digest`, fails with code `invalid-advisory` and its `problems`.
