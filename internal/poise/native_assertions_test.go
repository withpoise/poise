package poise

import (
	"strings"
	"testing"
)

func TestNativeStatementBinding(t *testing.T) {
	const source = `final class Demo {
 func testEmpty() {}
 func testTotal() async throws {
    // XCTAssertTrue(false)
    let text = "ignore } and {"
    XCTAssertEqual(
        balance,
        42
    )
 }
 func testOther() {
    XCTAssertTrue(false)
 }
}`
	for _, name := range []string{"testEmpty", "testMissing"} {
		if got := nativeAssertions("Demo.swift", name, source); len(got) != 0 {
			t.Fatal(got)
		}
	}
	scan := func(text string) []object { return nativeAssertions("Demo.swift", "Tests/Demo/testTotal", text) }
	rows := scan(source)
	if len(rows) != 1 || rows[0]["line"] != 6 || rows[0]["endLine"] != 9 {
		t.Fatal(rows)
	}
	o := Outcome{Fingerprint: field(rows[0], "fingerprint")}
	o.bind(scan("\r\n" + strings.ReplaceAll(source, "\n", "\r\n")))
	if o.Line != 7 || o.EndLine != 10 || o.Review != "" {
		t.Fatal(o)
	}
	o.bind(scan(strings.Replace(source, "42", "43", 1)))
	if o.Review != "changed or missing" || o.Line != 0 {
		t.Fatal(o)
	}
	if got := scan(source + "\n" + source); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestNativeKotlinBinding(t *testing.T) {
	const source = `@Test fun total() {
    /* assertTrue(false) */
    compose.waitUntil(2000) {
        ready()
    }
    compose.onNodeWithText("Done").assertIsDisplayed()
    assertTrue(ready())
    assertTrue(ready())
    assertTrue(false); send()
}`
	rows := nativeAssertions("Demo.kt", "demo.Total#total", source)
	if len(rows) != 4 || rows[0]["endLine"] != 5 || rows[1]["line"] != 6 {
		t.Fatal(rows)
	}
	o := Outcome{Fingerprint: field(rows[2], "fingerprint")}
	o.bind(rows)
	if o.Review != "ambiguous" {
		t.Fatal(o)
	}
	o.SourceCount, o.Occurrences = 2, 2
	o.bind(rows)
	if o.Review != "" || len(o.Locations) != 2 || o.Locations[1]["endLine"] != 8 {
		t.Fatal(o)
	}
}
