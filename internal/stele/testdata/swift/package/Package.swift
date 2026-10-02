// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Shelf",
    platforms: [.macOS(.v13)],
    products: [.library(name: "Shelf", targets: ["Shelf"])],
    targets: [
        .target(name: "Shelf"),
        .testTarget(name: "ShelfTests", dependencies: ["Shelf"]),
    ]
)
