import XCTest
@testable import Ledger

final class LedgerTests: XCTestCase {
    // @verifies scn.ledger.222222222222.unit
    func testBooksAnAmount() {
        var ledger = Ledger()
        ledger.book(250)
        XCTAssertEqual(ledger.balance, 250)
    }

    // @verifies scn.ledger.333333333333.unit
    func testFailsOnPurpose() {
        XCTAssertEqual(Ledger().balance, 1)
    }
}
