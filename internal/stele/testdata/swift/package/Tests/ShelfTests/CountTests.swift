import Testing
@testable import Shelf

@Suite struct CountTests {
    // @verifies scn.shelf.444444444444.unit
    @Test func countsBooks() {
        var shelf = Shelf()
        shelf.place("Dune")
        shelf.place("Emma")
        #expect(shelf.count == 2)
    }

    // @verifies scn.shelf.555555555555.unit
    @Test func failsOnPurpose() {
        #expect(Shelf().count == 1)
    }
}

// @verifies scn.shelf.666666666666.unit
@Test func startsAtZero() {
    #expect(Shelf().count == 0)
}
