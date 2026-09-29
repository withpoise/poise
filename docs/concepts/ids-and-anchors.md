# IDs and anchors

Stele traces behavior through two identity types.

| Identity | Format | Placed in | Anchored by |
|---|---|---|---|
| Requirement | `req.<namespace>.<12 hex>` | OpenSpec requirement body | `@implements` |
| Scenario | `scn.<namespace>.<12 hex>` | OpenSpec scenario body | `@verifies` |

## Stable behavior IDs

An ID names behavior, not a heading, ticket, function, file, or test framework. Preserve it when the behavior is reworded, moved, or renamed. Create a new ID for new behavior and do not reuse a retired identity.

`stele ids --change <change>` inserts the missing IDs of a change. It derives each new token from the change, capability, and heading, avoids every ID already declared under `openspec/` or named by an anchor, and reuses the current ID for headings in a `MODIFIED Requirements` section. `stele ids --check` only reports missing IDs.

```markdown
### Requirement: Delete a task
Verification-ID: req.todo.ea4d4f29a1c7

#### Scenario: Delete an existing task
Verification-ID: scn.todo.591a3b429cf0
```

## Code anchors

Place the requirement anchor beside the declaration that enforces the behavior:

```ts
// @implements req.todo.ea4d4f29a1c7
export function deleteTodo(id: string): void {
  // ...
}
```

The anchor resolves to the next declaration: a function, including `export default function` and generators; a class; a type alias, interface, or enum; a method; or a variable declared with `const`, `let`, or `var`, whatever its initializer. So React arrow-function components, oRPC or tRPC procedures and routers, zod schemas, middleware, and TanStack routes can carry the anchor directly:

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

The declaration line is the line that names the declaration, however far its initializer continues. Comment lines between the anchor and the declaration, such as a JSDoc block of any length, are skipped, and so are up to six blank lines. A line that declares no name, such as an `if` statement or a destructuring `const { a } = …`, leaves the anchor unresolved (`ANCHOR_TARGET_MISSING`).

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

A test anchor resolves to the next `test(...)` or `it(...)` call, including calls written as `void test(...)` or `await test(...)`, which typed lint rules require for floating promises. The title may be a single-quoted, double-quoted, or template literal that contains the other quote characters or escaped quotes, such as `it("shows the resident's contract", …)`; escapes are resolved. An empty title, a hexadecimal or Unicode escape, a line continuation, or an interpolation leaves the anchor without a selector. A title that a formatter wrapped onto the line after `test(`, `it(`, or `describe(` is read as if it were on the line of the call:

```ts
// @verifies scn.watchlist.591a3b429cf0.unit
test(
  "adds a published listing to the member's watchlist",
  async () => {
    // ...
  },
);
```
 In Node test files, `describe` blocks, `test.each`, and `test.only` are not selectable.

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

- A `@verifies` anchor may also bind to a `describe(...)` or `test.describe(...)` call, with the modifiers `only`, `skip`, `fixme`, `serial`, `parallel`, `concurrent`, `sequential`, or `shuffle`. It selects every test in the block: the evidence passes when at least one of them passed and none failed.
- An untitled Playwright block, `test.describe(() => …)`, adds no title, as in Playwright.
- A block without an exact literal title, such as `describe.each(rows)("row %s", …)`, a variable, or a template literal with an interpolation, leaves every anchor in or on it without a selector, so its tests are reported as not selectable instead of being run by a partial name.
- The scanner finds a block from the line that starts its call to the parenthesis that closes it. Like the comment scanner, it does not recognize regular-expression literals, so a bracket inside one can end a block too early or too late; the anchored test then fails with `test-not-executed` rather than passing.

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

A code anchor resolves to a function (`DeleteTodo`), a method (`Store.Delete`, without pointer or type parameters), or a single type declaration. A test anchor in a `_test.go` file resolves only to a top-level `TestXxx(t *testing.T)` function. Subtests, examples, benchmarks, and fuzz targets are not selectable. Stele runs the linked tests of one package and build tag set together with `go test -json -count=1 -run '^(NameA|NameB)$'`, from the nearest `go.mod`, passes the custom tags named by the file's `//go:build` line, and decides each test's outcome from its own events. A skipped test is not a pass. A Go file that does not parse stops verification with exit code `2`.

## Anchors live in comments

Stele reads annotations only from `//` comments, `/* */` comments, and JSDoc lines. Text inside string and template literals is ignored, so test fixtures can contain anchor text without creating anchors. The scanner does not recognize regular-expression literals; a quote or `//` inside one can hide a comment that follows it on the same line.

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
