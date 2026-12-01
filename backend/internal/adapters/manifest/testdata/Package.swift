// swift-tools-version: 5.9
import PackageDescription

// .target(name: "Commented")
let package = Package(
    name: "PlumbKit",
    dependencies: [
        .package(url: "https://github.com/apple/swift-argument-parser.git", from: "1.3.0"),
        .package(path: "../Local"),
    ],
    targets: [
        .target(name: "Core", dependencies: [.product(name: "ArgumentParser", package: "swift-argument-parser")]),
        .target(name: "Net", path: "Sources/Networking"),
        .executableTarget(name: "plumb-cli", dependencies: ["Core"]),
        .testTarget(name: "CoreTests", dependencies: ["Core"]),
    ]
)
