<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Resolve variable, type, and default declarations
Verification-ID: req.tsanchors.e042dc66c215

An `@implements` anchor in a TypeScript or JavaScript file SHALL resolve to the name of the next declaration, as the TypeScript language adapter reports it:

- a function, including generator functions, or a class, including `abstract` classes;
- a type alias, interface, enum, or namespace;
- each name that `const`, `let`, or `var` declares, whatever its initializer, such as an arrow-function component, a schema, a route, or a procedure built by a chain of calls;
- a class member, named `Class.member`;
- a method or property of an object literal that initializes a top-level variable, named `variable.key`;
- a function declared inside the body of another declaration, named after it, such as `App.validate`;
- an `export default` function or class under its own name, and an anonymous default export, such as `export default () => …`, named `default`.

The declaration line SHALL be the line of the declaration's first token, including `export` and other modifiers, even when the initializer continues on later lines. A line that starts no declaration, such as an `if` statement or a destructuring declaration, SHALL leave the anchor without a selector.

#### Scenario: Anchor constant declarations
Verification-ID: scn.tsanchors.d9c63d091a3e

- **WHEN** `@implements` anchors precede `export const WatchlistButton = () => {`, `export const getWatchlist = protectedProcedure` followed by `.input(schema)` and `.handler(...)` on later lines, `export const Route = createFileRoute("/watchlist")({`, and `export const watchlistSchema = z.object({`
- **THEN** the anchors resolve to `WatchlistButton`, `getWatchlist`, `Route`, and `watchlistSchema` on the lines that name them

#### Scenario: Qualify members, nested functions, and default exports
Verification-ID: scn.tsanchors.46ad1ddc24c1

- **WHEN** `@implements` anchors precede the method `add(item)` of `class Cart`, a function `validate` declared inside `function App()`, `export default () => <main />`, and `export default function Named()`
- **THEN** the anchors resolve to `Cart.add`, `App.validate`, `default`, and `Named`

#### Scenario: Leave statements unresolved
Verification-ID: scn.tsanchors.f389d6548fcf

- **WHEN** `@implements` anchors precede `if (ready) start();` and `const { a, b } = values;`
- **THEN** neither anchor has a selector

### Requirement: Read quoted test titles exactly
Verification-ID: req.tsanchors.a6b9da5ec3cb

The scanner SHALL read the title of a `test(...)`, `it(...)`, `describe(...)`, or `test.describe(...)` call exactly, with its escape sequences resolved, when the title is a single-quoted, double-quoted, or template literal without substitutions, or an identifier that names a top-level `const` initialized with one, in Node, Vitest, Jest, and Playwright test files and in wrapped titles. An empty title, a template literal with a substitution, and any other expression SHALL have no selector. The Node runner SHALL match the names that its TAP output escapes, `\#` and `\\`, with the selectors they stand for.

#### Scenario: Select titles with embedded quotes
Verification-ID: scn.tsanchors.9d13fb101ff4

- **WHEN** test anchors precede `it("shows the resident's contract", …)`, `it('shows the \'draft\' badge', …)`, a template literal title containing both quote characters, a wrapped title with an apostrophe, and a Vitest describe block titled `the member's watchlist`
- **THEN** the selectors are the literal titles with their quotes, and the Vitest test's selector starts with `the member's watchlist `

#### Scenario: Select escaped and constant titles
Verification-ID: scn.tsanchors.e865b460e65c

- **WHEN** test anchors precede `test("café menu", …)`, and `test(LIST_TITLE, …)` where the file declares `const LIST_TITLE = "lists todos"` at the top level
- **THEN** the selectors are `café menu` and `lists todos`

#### Scenario: Run a Node test whose title has quotes and a hash
Verification-ID: scn.tsanchors.c8f952c6dcbb

- **WHEN** a scenario links a passing Node test titled `shows the resident's "contract" # 2`
- **THEN** the Node batch runs it and the scenario is recorded as passed

#### Scenario: Run a Vitest test whose title has an apostrophe
Verification-ID: scn.tsanchors.2b2f3b83692c

- **WHEN** a scenario links a passing Vitest test titled `shows the resident's contract` inside a describe block titled `the member's page`
- **THEN** the Vitest batch runs it and the scenario is recorded as passed
