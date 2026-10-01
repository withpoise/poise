# Language-adapter protocol version 1

The contract between Stele and every language adapter, and the cases that prove an adapter implements it. They ship in the `@jensvansteen/stele-spec` package, so an adapter repository consumes them from a pinned Stele release, never from Stele's sources.

- `request.schema.json` and `response.schema.json`: the JSON Schemas of what Stele writes to an adapter and what the adapter answers. Stele also checks what a schema cannot: the order of entries, lines against the file, bindings, and that each requested file is answered once.
- `cases/protocol/`: cases every adapter runs, whatever its languages.
- `cases/go/`, `cases/typescript/`: the cases of one language, run by an adapter that describes it.

Run them against an adapter with `stele language conformance -- <command> [arguments...]`, and add an adapter's own cases in the same format with `--cases DIR`. See the [protocol reference](../../../docs/reference/language-adapters.md) for the protocol, the case format, and the rules of each language.

Each Go project has its own `go.mod`, so no fixture file is ever part of Stele's Go module. The TypeScript cases hold no markup or styling files: the public package ships no presentation, so an adapter's JSX cases live with the adapter.
