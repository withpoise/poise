/// A shelf holds books in the order they were placed.
public struct Shelf {
    public private(set) var titles: [String] = []

    public init() {}

    // @implements req.shelf.111111111111
    public mutating func place(_ title: String) {
        titles.append(title)
    }

    public var count: Int { titles.count }
}
