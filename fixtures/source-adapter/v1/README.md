# Source adapter protocol, version 1

The schemas and canonical conformance cases of the source adapter protocol. A source adapter resolves the locators of one configured source, such as a Notion page or a Linear issue, for `stele sources resolve` and `stele sources refresh`.

- `request.schema.json` and `response.schema.json` describe the JSON an adapter reads on standard input and writes on standard output.
- `mcp-options.schema.json` is the generic MCP source adapter contract: the options of an `mcp` source.
- `cases/` holds the canonical cases `stele sources conformance` runs against every adapter. A case's `case.json` states its description, the request (`request`, or `rawRequest` for bytes that are not a valid request), and the expected exit code and, for a resolve case, the expected response. The comparison ignores the adapter's identity and error messages.

See the [source adapter reference](https://github.com/withpoise/poise/blob/main/docs/reference/source-adapters.md).
