<!-- stele: spec v1 -->
## MODIFIED Requirements

### Requirement: Resolve Go anchors to declarations
Verification-ID: req.gosupport.4c353f2b171a

The verifier SHALL find `@implements` and `@verifies` annotations in comments of Go source files through the Go language adapter and bind each one to the Go declaration that follows it after any comment-only lines and at most six blank lines. In code files, that declaration is a function, a method named as `Receiver.Method`, a type or interface, a variable, or a constant, where each name of a grouped or multi-name specification is its own declaration. In `_test.go` files, it is a top-level test function that `go test` runs, whatever name the file imports the `testing` package under.

#### Scenario: Bind a code anchor to a Go function, method, or type
Verification-ID: scn.gosupport.7798d2c7e562

- **WHEN** `@implements` comments directly precede a Go function, a method on a pointer receiver, and a type declaration
- **THEN** the anchors resolve to the function name, to `Receiver.Method`, and to the type name

#### Scenario: Bind code anchors to Go variables, constants, and grouped specifications
Verification-ID: scn.gosupport.b462eec88fa7

- **WHEN** `@implements` comments precede `var DefaultCart = New()`, `const Limit = 10`, an interface type, and the second specification `Beta` inside a parenthesized `const` group
- **THEN** the anchors resolve to `DefaultCart`, `Limit`, the interface's name, and `Beta`

#### Scenario: Skip comment lines before a Go declaration
Verification-ID: scn.gosupport.43ffb660c8c2

- **WHEN** an `@implements` comment is followed by eight more comment lines, two blank lines, and a function
- **THEN** the anchor resolves to that function

#### Scenario: Bind a test anchor to a Go test function
Verification-ID: scn.gosupport.9bd4f6844031

- **WHEN** an `@verifies` comment directly precedes `func TestName(t *testing.T)` in a `_test.go` file
- **THEN** the anchor is a test anchor that resolves to `TestName`

#### Scenario: Recognize a test with an aliased testing import
Verification-ID: scn.gosupport.e5be73998aa9

- **WHEN** a `_test.go` file imports `testing` as `tst` and an `@verifies` comment directly precedes `func TestName(t *tst.T)`
- **THEN** the anchor is a test anchor that resolves to `TestName`

#### Scenario: Ignore annotations outside comments
Verification-ID: scn.gosupport.351e919a25ad

- **WHEN** a Go file contains annotation text only inside a string literal
- **THEN** the verifier records no anchor for that text

#### Scenario: Leave an unattached Go anchor unresolved
Verification-ID: scn.gosupport.29a77eab096c

- **WHEN** an annotation comment is followed by a statement or another non-declaration instead of a declaration
- **THEN** the anchor has no selector and implementation verification reports `ANCHOR_TARGET_MISSING`

#### Scenario: Reject a Go file that cannot be parsed
Verification-ID: scn.gosupport.8954a51cba0f

- **WHEN** a scanned Go file contains a syntax error
- **THEN** verification exits with code `2` and names the file
