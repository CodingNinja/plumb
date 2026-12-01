// swift-tools-version: 6.2
import PackageDescription

// AM1 §7: the Swift client for plumb.v1. Sources/PlumbClient/Generated is written by plumb-protogen (m0b-05);
// Transport/ speaks WebSocket over Network.framework, Client/ speaks JSON-RPC sessions, subscriptions and reconnect.
// No external dependencies.
let package = Package(
    name: "PlumbClient",
    platforms: [.macOS("26.0"), .iOS("26.0")],
    products: [
        .library(name: "PlumbClient", targets: ["PlumbClient"]),
    ],
    targets: [
        .target(name: "PlumbClient", swiftSettings: [.swiftLanguageMode(.v6)]),
        .testTarget(name: "PlumbClientTests", dependencies: ["PlumbClient"], swiftSettings: [.swiftLanguageMode(.v6)]),
    ]
)
