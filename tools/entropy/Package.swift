// swift-tools-version: 6.2
import PackageDescription

// The entropy fixture-repo generator (APP_DESIGN §15.4). No third-party dependencies, so there is no Package.resolved.
let package = Package(
    name: "Entropy",
    platforms: [.macOS("26.0")],
    products: [
        .executable(name: "entropy", targets: ["entropy"]),
        .library(name: "EntropyCore", targets: ["EntropyCore"]),
    ],
    targets: [
        .target(name: "EntropyCore"),
        .executableTarget(name: "entropy", dependencies: ["EntropyCore"]),
        .testTarget(name: "EntropyCoreTests", dependencies: ["EntropyCore"]),
    ]
)
