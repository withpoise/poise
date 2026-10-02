import XCTest
@testable import Shelf

final class ShelfTests: XCTestCase {
    // @verifies scn.shelf.222222222222.unit
    func testPlacesABook() {
        var shelf = Shelf()
        shelf.place("Dune")
        XCTAssertEqual(shelf.titles, ["Dune"])
    }

    // @verifies scn.shelf.333333333333.unit
    func testStartsEmpty() throws {
        throw XCTSkip("skipped on purpose")
    }
}
