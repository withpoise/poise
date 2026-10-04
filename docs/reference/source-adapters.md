# Source adapters

A source adapter resolves the locators of one configured [source](/guide/sources), such as Notion pages or Linear issues, for `stele sources resolve` and `stele sources refresh`. A locator is the text after `<source>:` in a reference's resolve part: `notion BOOK-001 notion:3f2a9c` asks the `notion` source's adapter for `3f2a9c`. References without a resolve part, and links, never reach an adapter. Stele itself resolves Git sources; every other kind of source goes through an adapter that speaks the source adapter protocol, or is recorded with `stele sources record`. Verification never runs an adapter: it reads the committed lock.

The schemas and canonical conformance cases ship in the package under `fixtures/source-adapter/v1/`.

## Configuration

Each entry of `sources` in `stele.config.json` names a source and, optionally, how its locators are resolved. Every source accepts `title`, a display name. A source with only a `title` has no adapter: its references are attribution only. A source with an `adapter` also accepts `excerpt` (default `true`) and the adapter's fields. An unknown field or an invalid value stops every command with exit code `2`, naming the source and the field. A locator is the text after `<source>:` in a reference's resolve part.

| Adapter | Fields | Locators |
|---|---|---|
| `git` | `repository`: a path relative to the project root, or an `https:`, `ssh:`, or `file:` URL. `revision`: a full commit name of 40 or 64 lowercase hexadecimal characters. `browse` (optional): a URL template with `{revision}`, `{path}`, and `{lines}`. | `path`, `path#L12`, or `path#L12-L40`; the path is percent-decoded and repository-relative. |
| `command` | `command`: the adapter's argument list, started without a shell in the project root. `timeout` (optional, default `60s`). `options` (optional): an object passed to the adapter unchanged. | Whatever the adapter defines, without whitespace. |
| `mcp` | `command` and `timeout` as for `command`, and the [generic MCP source adapter contract](#generic-mcp-source-adapter) instead of `options`. | Whatever the tool accepts, without whitespace. |
| `recorded` | None. | Any text without whitespace. |

Credentials never go in the configuration. An adapter inherits Stele's environment and reads its credentials there.

A Git source resolves the exact bytes of the selected lines, including their line endings, or the whole file, which must be UTF-8 text of at most 1 MiB at the revision. Its title is the path followed by `:12` or `:12-40`, its version the revision, and its URL the expanded `browse` template, where `{lines}` is `#L12`, `#L12-L40`, or empty. A repository given by URL is fetched at the revision into `.stele/cache/sources/<name>.git`, and only by `resolve` and `refresh`.

## Protocol

An adapter is a command that reads one JSON request from standard input, writes one JSON response to standard output, and exits with code `0`. It refuses a request it does not understand, of another protocol version, or with an unknown field, by exiting with code `2`. Standard error is for diagnostics. Stele stops an adapter that does not answer within the source's timeout.

### describe

```json
{"protocolVersion": 1, "operation": "describe"}
```

```json
{
  "protocolVersion": 1,
  "adapter": {"name": "stele-source-mcp", "version": "0.1.0"},
  "protocolVersions": [1],
  "locator": {"description": "A Notion page ID", "example": "3f2a9c4b1e8d4c0f9a7b2c1d0e9f8a7b"}
}
```

`name` is lowercase letters, digits, `.`, `_`, and `-`; `version` is non-empty without whitespace; `protocolVersions` must include `1`; `locator` is optional.

### resolve

Stele sends one request per source, with every locator to resolve once, in ascending byte order. `options` is the source's `options` object, `{}` without one, or the MCP options of an `mcp` source.

```json
{
  "protocolVersion": 1,
  "operation": "resolve",
  "source": "notion",
  "options": {"workspace": "acme"},
  "locators": ["3f2a9c", "7b1e0d"]
}
```

The response names the described adapter and has one result per locator, in the request's order. A result is either content or an error:

```json
{
  "protocolVersion": 1,
  "adapter": {"name": "stele-source-mcp", "version": "0.1.0"},
  "results": [
    {"locator": "3f2a9c", "title": "Book reservations PRD", "text": "…", "url": "https://www.notion.so/acme/3f2a9c", "version": "2026-09-30T08:12:00Z"},
    {"locator": "7b1e0d", "error": {"code": "not-found", "message": "No page 7b1e0d"}}
  ]
}
```

- `title` is a non-empty single line, and `text` at most 1 MiB of UTF-8. `url` (an absolute `http` or `https` URL) and `version` (non-empty, without whitespace) are optional.
- An error's `code` is `not-found`, `forbidden`, `unavailable`, or `invalid-locator`, with a `message`. During refresh, `not-found` records `missing` drift; the other codes leave the entry unchanged and are reported.
- Stele decodes the response strictly. An unknown or missing field, results in another order, a missing result, or text that is not UTF-8 rejects the whole response, naming the field.

Stele, not the adapter, computes each result's digest, `sha256:` followed by the lowercase hexadecimal SHA-256 of the text's bytes, and its excerpt, the text cut to at most 4096 bytes at a character boundary. An adapter decides what its text is: leave out volatile parts, such as view counts or "last edited" banners, so that only meaningful changes count as drift.

## Generic MCP source adapter

Most tools already have MCP servers. An `mcp` source describes, as data, how to fetch one locator through one of them, and the generic adapter `@jensvansteen/stele-source-mcp` (published separately) carries it out. Stele validates these fields when it reads the configuration, using the contract in `fixtures/source-adapter/v1/mcp-options.schema.json`:

| Field | Meaning |
|---|---|
| `server` | Either `{"command": [...], "env": [...]}`: a server started over standard input and output, with the names of the environment variables passed to it. Or `{"url": "https://…", "headers": {...}}`: a streamable HTTP server, where `${NAME}` in a header value stands for an environment variable. |
| `tool` | The name of the tool to call. |
| `arguments` | The tool's arguments; `{locator}` in a string value stands for the locator. |
| `result.text` | A JSON Pointer into the tool result's structured content, or `content` for its text content joined by line feeds. |
| `result.title` | A JSON Pointer, or a template in which `{locator}` stands for the locator. |
| `result.url`, `result.version` | Optional JSON Pointers. |

Stele passes `server`, `tool`, `arguments`, and `result` to the adapter as the resolve request's `options`. A connector whose results cannot be mapped this way uses a `command` adapter instead. The [sources guide](/guide/sources#configure-sources) shows configurations for Notion, Linear, Jira, and Slack.

## The lock

`openspec/sources.lock.json` is committed. It holds `schemaVersion` `1` and one entry per source and locator, ordered by source and then locator:

```json
{
  "schemaVersion": 1,
  "entries": [
    {
      "source": "legacy",
      "locator": "app/models/hold.rb#L10-L42",
      "adapter": {"name": "git", "version": "1"},
      "title": "app/models/hold.rb:10-42",
      "url": "https://github.com/acme/legacy-rails/blob/4f2a…/app/models/hold.rb#L10-L42",
      "version": "4f2a0c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b",
      "digest": "sha256:…",
      "excerpt": {"text": "  def split_rent(…)\n…", "truncated": false},
      "resolvedAt": "2026-10-01T09:12:44Z",
      "drift": {
        "status": "changed",
        "observedAt": "2026-10-03T07:00:00Z",
        "title": "app/models/hold.rb:10-42",
        "version": "9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e0d",
        "digest": "sha256:…",
        "excerpt": {"text": "…", "truncated": false}
      }
    }
  ]
}
```

- The adapter of a recorded entry is `{"name": "recorded"}`, without a version.
- `excerpt` is absent for a source with `"excerpt": false`.
- `drift` is present only after a refresh or record observed other content (`changed`) or no content (`missing`, with a `message`).
- An entry changes only when its content changes, so the lock does not churn.

## Conformance

`stele sources conformance -- <command>` describes the adapter, then runs the canonical cases and the cases in `--cases DIR`. A case is a directory with a `case.json`:

```json
{
  "description": "A page resolves",
  "request": {"protocolVersion": 1, "operation": "resolve", "source": "docs", "options": {}, "locators": ["alpha"]},
  "expect": {
    "exitCode": 0,
    "response": {"protocolVersion": 1, "adapter": {"name": "any", "version": "0"}, "results": [{"locator": "alpha", "title": "Alpha", "text": "…"}]}
  }
}
```

`rawRequest` replaces `request` for bytes that are not a valid request. A resolve case that exits with code `0` needs an expected response. The comparison ignores the adapter's identity and error messages, names each difference by its JSON path, and every resolve case runs twice and must write the same bytes. An adapter's own cases usually run against a stub of its service.
