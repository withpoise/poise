# IDs and anchors

Stele traces behavior through two identity types.

| Identity | Format | Placed in | Anchored by |
|---|---|---|---|
| Requirement | `req.<namespace>.<12 hex>` | OpenSpec requirement body | `@implements` |
| Scenario | `scn.<namespace>.<12 hex>` | OpenSpec scenario body | `@verifies` |

## Stable behavior IDs

An ID names behavior, not a heading, ticket, function, file, or test framework. Preserve it when the behavior is reworded, moved, or renamed. Create a new ID for new behavior and do not reuse a retired identity.

`stele ids --change <change>` inserts the missing IDs of a change. It derives each new token from the change, capability, and heading, avoids every ID already declared under `openspec/` or named by an anchor, and reuses the current ID for headings in a `MODIFIED Requirements` section. `stele ids --check` only reports missing IDs.

A [version 2 specification](/concepts/spec-format#version-2-hidden-identities-and-links) keeps each ID in an HTML comment directly below its heading, so the rendered Markdown shows only the behavior; a version 1 specification keeps it on a visible `Verification-ID:` line. `stele ids` writes the form of the file, and `stele ids --migrate` converts a whole project to version 2 without changing any ID or approval. The editor shows each ID in an inlay hint after its heading and in the heading's hover.

```markdown
### Requirement: Delete a task
<!-- id: req.todo.ea4d4f29a1c7 -->

#### Scenario: Delete an existing task
<!-- id: scn.todo.591a3b429cf0 -->
```

## Code anchors

Place the requirement anchor beside the declaration that enforces the behavior:

```ts
// @implements req.todo.ea4d4f29a1c7
export function deleteTodo(id: string): void {
  // ...
}
```

The anchor resolves to the next declaration, as the built-in TypeScript [language adapter](/reference/language-adapters) reports it: a function, including generators; a class; a type alias, interface, enum, or namespace; each name that `const`, `let`, or `var` declares, whatever its initializer; a class member as `Class.member`; a method or property of an object literal that initializes a top-level variable as `variable.key`; and a function declared inside another declaration's body as `Outer.inner`. A named `export default function` keeps its name, and an anonymous default export is `default`. The same rules apply to JavaScript files (`.js`, `.jsx`, `.mjs`, `.cjs`). So React arrow-function components, oRPC or tRPC procedures and routers, zod schemas, middleware, and TanStack routes can carry the anchor directly:

```tsx
// @implements req.watchlist.0a1b2c3d4e5f
export const getWatchlist = protectedProcedure
  .input(watchlistInput)
  .handler(async ({ input, context }) => context.watchlist.list(input));

// @implements req.watchlist.1b2c3d4e5f60
export const Route = createFileRoute("/watchlist")({
  component: WatchlistPage,
});
```

The declaration line is the line of the declaration's first token, including `export` and other modifiers, however far its initializer continues. Comment lines between the anchor and the declaration, such as a JSDoc block of any length, are skipped, and so are up to six blank lines. A line that declares no name, such as an `if` statement or a destructuring `const { a } = …`, leaves the anchor unresolved (`ANCHOR_TARGET_MISSING`).

The code anchor is a deterministic navigation and ownership link, not proof that the behavior works. It lets a review UI place the plain-English requirement beside the relevant production declaration, open the exact source or pull-request diff, show every component that implements the same requirement, and identify code affected by a future spec change.

This distinction matters when a passing user journey crosses several internal components: the test shows that the journey works, while the implementation anchors show reviewers where each part is owned. A project concerned only with executable acceptance tests may make code anchors optional; Stele requires them when bidirectional spec-to-code traceability is part of the project policy.

## Test anchors

Place the scenario anchor beside an independently selectable named test:

```ts
// @verifies scn.todo.591a3b429cf0.unit
test("deletes an existing task", () => {
  // ...
});
```

The runner selects exact named TypeScript tests through Node, or through Vitest, Jest, or Playwright when a [test runner](/reference/cli#test-runners) is configured for the file, and exact Go test functions through `go test`. Multiple scenario IDs may point to one test declaration when the test truly exercises each scenario, though smaller evidence units are easier to diagnose. Other consumer languages need dedicated declaration and test-runner adapters.

With a version 2 plan, the anchor names an evidence ID: the scenario ID plus the planned level, such as `.unit` or `.e2e.2`. A bare scenario ID, or a level the plan does not list, fails with `ANCHOR_EVIDENCE_UNPLANNED`. Version 1 plans also accept bare scenario IDs.

The test anchor identifies the intended evidence unit. It becomes behavioral evidence only after Stele confirms that the exact test executed and passed for the current inputs.

A test anchor resolves to the next `test(...)` or `it(...)` call, including calls written as `void test(...)` or `await test(...)`, which typed lint rules require for floating promises. The title may be a single-quoted, double-quoted, or template literal that contains the other quote characters or escaped quotes, such as `it("shows the resident's contract", …)`, or an identifier naming a top-level `const` initialized with one; escape sequences are resolved. An empty title, an interpolation, and any other expression leave the anchor without a selector. A title that a formatter wrapped onto the line after `test(`, `it(`, or `describe(` is read as if it were on the line of the call:

```ts
// @verifies scn.watchlist.591a3b429cf0.unit
test(
  "adds a published listing to the member's watchlist",
  async () => {
    // ...
  },
);
```

Modifiers such as `test.only` or `it.skip` do not change the title. In Node test files, `describe` blocks, `test.each` tables, and `test.step` steps are not selectable.

## Vitest, Jest, and Playwright tests

In test files that a `vitest`, `jest`, or `playwright` [runner](/reference/cli#test-runners) runs, a test's selector is its title path: the titles of the enclosing `describe(...)` or `test.describe(...)` blocks, outermost first, then the test's own title, joined by single spaces. That is how the JSON reports of Vitest and Jest and Playwright's `--grep` name a nested test.

```tsx
describe("Checkout", () => {
  // @verifies scn.shop.591a3b429cf0.unit
  describe("Cart", () => {           // selector: Checkout Cart
    // @verifies scn.shop.0a1b2c3d4e5f.unit
    it("adds an item", () => {});    // selector: Checkout Cart adds an item
  });
});

test.describe("Payment", { tag: "@smoke" }, () => {
  // @verifies scn.shop.1b2c3d4e5f60.e2e
  test("pays by card", async ({ page }) => {}); // selector: Payment pays by card
});
```

- A `@verifies` anchor may also bind to a `describe(...)` or `test.describe(...)` call, with any chain of modifiers such as `only`, `skip`, `fixme`, `serial`, `parallel`, `concurrent`, `sequential`, or `shuffle`. It selects every test in the block: the evidence passes when at least one of them passed and none failed.
- An untitled Playwright block, `test.describe(() => …)`, adds no title, as in Playwright.
- A block without an exact title, such as `describe.each(rows)("row %s", …)` or a template literal with an interpolation, leaves every anchor in or on it without a selector, so its tests are reported as not selectable instead of being run by a partial name. An anchor on a step, `test.step(...)`, has no selector either.

## Go anchors

In Go, put the anchor in the comment directly above the declaration:

```go
// DeleteTodo removes a task.
//
// @implements req.todo.ea4d4f29a1c7
func DeleteTodo(id string) error {
	// ...
}

// @verifies scn.todo.591a3b429cf0.unit
func TestDeleteExistingTask(t *testing.T) {
	// ...
}
```

A code anchor resolves, through the built-in Go [language adapter](/reference/language-adapters), to a function (`DeleteTodo`), a method (`Store.Delete`, without pointer or type parameters), a type or interface, a variable, or a constant; each name of a grouped or multi-name specification is its own declaration. Comment lines between the anchor and the declaration are skipped, and so are up to six blank lines. A test anchor in a `_test.go` file resolves only to a top-level test function that `go test` runs, such as `TestXxx(t *testing.T)`, whatever name the file imports `testing` under. Subtests, examples, benchmarks, and fuzz targets are not selectable. Stele runs the linked tests of one package and build tag set together with `go test -json -count=1 -run '^(NameA|NameB)$'`, from the nearest `go.mod`, passes the custom tags named by the file's `//go:build` line, and decides each test's outcome from its own events. A skipped test is not a pass. A Go file that does not parse stops verification with exit code `2`.

## Anchors live in comments

Stele reads annotations only from `//` comments, `/* */` comments, and JSDoc lines. Text inside string, template, and regular-expression literals and JSX text is ignored, so test fixtures can contain anchor text without creating anchors. A file whose language no adapter handles is not read at all.

## Why nearby declarations matter

A matching string in a comment is not enough. Stele checks that the anchor is attached to a compatible declaration, so a stale copy-pasted comment does not count. With a version 2 plan, the anchors are the only record of where code and tests live, and Stele never judges their location. A version 1 plan additionally requires the path and selector to match its targets.

## Common failures

| Failure | Meaning |
|---|---|
| Unknown ID | An anchor names behavior absent from the selected OpenSpec change |
| Missing anchor | Planned behavior has no corresponding declaration |
| Duplicate ID | The spec defines one behavior identity more than once |
| Target mismatch | The real path or selector differs from a version 1 plan (`LINK_TARGET_MISMATCH`) |
| Missing evidence | An approved evidence entry has no `@verifies` anchor on a named test (`LINK_EVIDENCE_MISSING`) |
| Unplanned evidence | A test claims an evidence ID the plan does not list (`ANCHOR_EVIDENCE_UNPLANNED`) |
| Unapproved or stale plan | An entry was never approved, or changed since approval (`PLAN_UNAPPROVED`, `PLAN_APPROVAL_STALE`) |
| Unselected test | A process exited successfully but the named test did not run |
