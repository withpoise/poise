<!-- stele: spec v1 -->
## ADDED Requirements

### Requirement: Resolve variable, type, and default declarations
Verification-ID: req.tsanchors.e042dc66c215

An `@implements` anchor in a TypeScript file SHALL resolve to the name of the next declaration: a function, including `export default function` and generator functions; a class, including `abstract` and `export default` classes; a type alias, interface, or enum; a variable declared with `const`, `let`, or `var` and a single name, whatever its initializer, such as an arrow-function component, a schema, a route, or a procedure built by a chain of calls; or a method. The declaration line SHALL be the line that names the declaration, even when the initializer continues on later lines. A line that declares no name the scanner recognizes, such as an `if` statement or a destructuring declaration, SHALL leave the anchor without a selector.

#### Scenario: Anchor constant declarations
Verification-ID: scn.tsanchors.d9c63d091a3e

- **WHEN** `@implements` anchors precede `export const WatchlistButton = () => {`, `export const getWatchlist = protectedProcedure` followed by `.input(schema)` and `.handler(...)` on later lines, `export const Route = createFileRoute("/watchlist")({`, and `export const watchlistSchema = z.object({`
- **THEN** the anchors resolve to `WatchlistButton`, `getWatchlist`, `Route`, and `watchlistSchema` on the lines that name them

#### Scenario: Leave statements unresolved
Verification-ID: scn.tsanchors.f389d6548fcf

- **WHEN** `@implements` anchors precede `if (ready) start();` and `const { a, b } = values;`
- **THEN** neither anchor has a selector

### Requirement: Skip comments between an anchor and its declaration
Verification-ID: req.tsanchors.094a037d2a72

The search for a TypeScript anchor's declaration SHALL skip every line that holds only comments, whatever the comment's form or length, such as a JSDoc block, and SHALL read the declaration from the first line that holds code, with its comments removed. It SHALL skip at most six blank lines; an anchor followed by more blank lines has no selector.

#### Scenario: Skip a long JSDoc block
Verification-ID: scn.tsanchors.8b541d74e7dc

- **WHEN** an `@implements` anchor is followed by an eight-line JSDoc block, a block comment whose lines do not start with `*`, and then `export function addToWatchlist() {}`
- **THEN** the anchor resolves to `addToWatchlist`

#### Scenario: Stop after blank lines
Verification-ID: scn.tsanchors.2ff9c29045b7

- **WHEN** an `@implements` anchor is followed by seven blank lines and then a function
- **THEN** the anchor has no selector

### Requirement: Read wrapped test titles
Verification-ID: req.tsanchors.924ab6b0992f

When a `test(...)`, `it(...)`, `describe(...)`, or `test.describe(...)` call ends its line right after the opening parenthesis, the scanner SHALL read the call's title from the next line of code, as a formatter writes a long call, and SHALL treat the call as if its title were on the line of the call.

#### Scenario: Select a wrapped test title
Verification-ID: scn.tsanchors.7e8598c30bdc

- **WHEN** a Node test file anchors `test(` followed by `'adds a listing to the watchlist',` and `async () => {` on the next lines
- **THEN** the anchor resolves to `adds a listing to the watchlist` on the line of `test(`

#### Scenario: Name a wrapped test inside a wrapped describe block
Verification-ID: scn.tsanchors.c07beb72adc3

- **WHEN** a Vitest file anchors `it(` followed by `'adds a listing',` inside `describe(` followed by `'Watchlist',`
- **THEN** the anchor's selector is `Watchlist adds a listing`

### Requirement: Read quoted test titles exactly
Verification-ID: req.tsanchors.a6b9da5ec3cb

The scanner SHALL read a `test(...)`, `it(...)`, `describe(...)`, or `test.describe(...)` title from a single-quoted, double-quoted, or template literal that contains the other quote characters or escaped quotes, with its escape sequences resolved, in Node, Vitest, and Playwright test files and in wrapped titles. An empty title, a title with a hexadecimal or Unicode escape or a line continuation, and a template literal with an interpolation SHALL have no selector. The Node runner SHALL match the names that its TAP output escapes, `\#` and `\\`, with the selectors they stand for.

#### Scenario: Select titles with embedded quotes
Verification-ID: scn.tsanchors.9d13fb101ff4

- **WHEN** test anchors precede `it("shows the resident's contract", …)`, `it('shows the \'draft\' badge', …)`, a template literal title containing both quote characters, a wrapped title with an apostrophe, and a Vitest describe block titled `the member's watchlist`
- **THEN** the selectors are the literal titles with their quotes, and the Vitest test's selector starts with `the member's watchlist `

#### Scenario: Run a Node test whose title has quotes and a hash
Verification-ID: scn.tsanchors.c8f952c6dcbb

- **WHEN** a scenario links a passing Node test titled `shows the resident's "contract" # 2`
- **THEN** the Node batch runs it and the scenario is recorded as passed

#### Scenario: Run a Vitest test whose title has an apostrophe
Verification-ID: scn.tsanchors.2b2f3b83692c

- **WHEN** a scenario links a passing Vitest test titled `shows the resident's contract` inside a describe block titled `the member's page`
- **THEN** the Vitest batch runs it and the scenario is recorded as passed
