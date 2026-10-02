import Testing
@testable import Ledger

@Suite struct BalanceTests {
    // @verifies scn.ledger.444444444444.unit
    @Test func sumsBookings() {
        var ledger = Ledger()
        ledger.book(100)
        ledger.book(-40)
        #expect(ledger.balance == 60)
    }
}
