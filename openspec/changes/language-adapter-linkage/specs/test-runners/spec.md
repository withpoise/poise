<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Name tests by their title path in Vitest, Jest, and Playwright files
Verification-ID: req.testrunners.b2de2f9c99c0

In a test file that a `vitest`, `jest`, or `playwright` entry matches, a test anchor's selector SHALL be the title path of the anchored test or suite that the language adapter reports: the titles of the enclosing `describe(...)` or `test.describe(...)` blocks, outermost first, followed by the anchored call's own title, joined by single spaces. A `@verifies` anchor MAY bind to a `test(...)`, `it(...)`, `describe(...)`, or `test.describe(...)` call, with an optional `void` or `await` prefix and any chain of modifiers, such as `only`, `skip`, `fixme`, `serial`, `parallel`, `concurrent`, `sequential`, or `shuffle`. A describe block without a title, such as Playwright's `test.describe(() => …)`, SHALL add nothing to the title path. An anchor inside, or on, a describe block whose title is not exact, such as the title pattern of `describe.each` or an interpolated template literal, SHALL have no selector, and so SHALL an anchor on a step, such as `test.step(...)`. Test files that the built-in or a configured Node runner runs SHALL keep the anchored call's own title as the selector.

#### Scenario: Name a test nested in describe blocks
Verification-ID: scn.testrunners.e73d7c7f602e

- **WHEN** a Vitest file anchors `it("adds an item", …)` inside `describe("Cart", …)` inside `describe("Checkout", …)`
- **THEN** the anchor's selector is `Checkout Cart adds an item`

#### Scenario: Anchor a describe block
Verification-ID: scn.testrunners.fdbb5ad11325

- **WHEN** a Playwright file anchors `test.describe("Checkout", { tag: "@smoke" }, …)`
- **THEN** the anchor's selector is `Checkout`

#### Scenario: Leave a test inside an inexact describe block unresolved
Verification-ID: scn.testrunners.3928e42140d3

- **WHEN** a Vitest file anchors a test inside `describe.each(rows)("row %s", …)`
- **THEN** the anchor has no selector and its test is reported as not selectable

#### Scenario: Keep Node test titles
Verification-ID: scn.testrunners.891bc7efce2d

- **WHEN** a Node test file anchors `it("adds an item", …)` inside `describe("Cart", …)`
- **THEN** the anchor's selector is `adds an item`
