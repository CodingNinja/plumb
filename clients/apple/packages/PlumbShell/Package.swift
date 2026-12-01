// swift-tools-version: 6.2
import PackageDescription

// The Mac shell (M7a): window, sidebar, Today and triage models, menus, the menu bar extra and notification delivery,
// all as a client of plumb.v1 (AM1 §7). Facts come only through PlumbClient from plumbd; no GRDB, SQLite or
// repository files. Source layout: design/plans/M7a-plan.md, decisions/m7a-01-layout-contract.md.
let swiftSettings: [SwiftSetting] = [.swiftLanguageMode(.v6)]

let package = Package(
    name: "PlumbShell",
    defaultLocalization: "en",
    platforms: [.macOS("26.0")],
    products: [
        .library(name: "PlumbShell", targets: ["PlumbShell"]),
        .library(name: "PlumbShellTestSupport", targets: ["PlumbShellTestSupport"]),
    ],
    dependencies: [
        .package(path: "../PlumbKit"),
        .package(path: "../PlumbClient"),
        // M7a2: snapshot tests only (the same exact pin as PlumbKit, decisions/m0-dependency-versions.md).
        .package(url: "https://github.com/pointfreeco/swift-snapshot-testing", exact: "1.19.7"),
    ],
    targets: [
        .target(
            name: "PlumbShell",
            dependencies: [
                .product(name: "PlumbDesign", package: "PlumbKit"),
                .product(name: "PlumbCore", package: "PlumbKit"),
                // Generated -> DS presentation mapping (Presentation+Generated.swift), reused, not copied.
                .product(name: "PlumbRender", package: "PlumbKit"),
                .product(name: "PlumbClient", package: "PlumbClient"),
            ],
            resources: [.process("Resources")],
            swiftSettings: swiftSettings
        ),
        .target(
            name: "PlumbShellTestSupport",
            dependencies: ["PlumbShell", .product(name: "PlumbClient", package: "PlumbClient")],
            swiftSettings: swiftSettings
        ),
        .testTarget(
            name: "PlumbShellTests",
            dependencies: [
                "PlumbShell",
                "PlumbShellTestSupport",
                .product(name: "PlumbClient", package: "PlumbClient"),
                .product(name: "PlumbSnapshotSupport", package: "PlumbKit"),
                .product(name: "SnapshotTesting", package: "swift-snapshot-testing"),
            ],
            swiftSettings: swiftSettings
        ),
    ]
)
