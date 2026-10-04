# UI adapter contract, version 1

What Stele asks a UI adapter and what it accepts, recorded by Stele's real `stele ui discover`, `ui approve`, and `ui capture`. A UI adapter package, such as a Figma provider with implementation capture, proves itself against these files.

- `request.schema.json`, `inventory.schema.json`, `result.schema.json`, `catalog.schema.json`, `routes.schema.json`, `replay.schema.json`: `UiAdapterRequestV1` (operations `discover`, `capture`, `catalog`, `routes`, and `replay`), the `UiAdapterInventoryV1` an adapter writes on discovery (with the optional `screen` and `elements` member fields), the `UiAdapterResultV1` it writes on capture, and the `UiDesignCatalogV1` it writes when asked to `catalog` the project's designed screens, the route list it writes when asked for `routes`, and the observed steps a flow runner writes for a `replay`.
- `project/`: a project with one flow scope over the file design `design/checkout.png`, two variants, and the placeholder adapter command `["ui-adapter"]`.
- `members.json`: the members the scripted adapter discovered.
- `discover-request.json`, `inventory.json`, `discover-outcomes.json`: the discovery request Stele wrote, the inventory the adapter wrote, and Stele's outcome.
- `capture-request.json`, `result.json`, `capture-outcomes.json`: after the mapping was approved in the copy, the capture request Stele wrote, the result the adapter wrote with its media, and Stele's outcomes: four captures pass and the dark payment render fails as a mismatch with its diff.

The recorded revision is the fixed commit of the copied project, so the requests are the same on every machine.

Regenerate with `go run ./tools/adapterfixtures` and check with `go run ./tools/adapterfixtures --check`. See [Writing an external adapter](../../../docs/guide/ui-verification.md#writing-an-external-adapter).
