/// A ledger sums the amounts booked on it, in cents.
public struct Ledger {
    public private(set) var amounts: [Int] = []

    public init() {}

    // @implements req.ledger.111111111111
    public mutating func book(_ cents: Int) {
        amounts.append(cents)
    }

    public var balance: Int { amounts.reduce(0, +) }
}
