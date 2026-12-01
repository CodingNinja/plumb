// swift-tools-version: 6.2
import PackageDescription

// APP_DESIGN §8.4.1. Every external package is declared and pinned here so Package.resolved records the exact
// versions (decisions/m0-dependency-versions.md). After M0c only the targets the apps still use remain: the Swift
// core is retired (branch swift-core-m2 keeps it); the core is Go (AM1). A package is declared only by the milestone
// that first uses it (SwiftPM warns about unused declarations and the zero-warnings gate forbids that).
let swiftSettings: [SwiftSetting] = [.swiftLanguageMode(.v6)]

struct Kit {
    let name: String
    let deps: [Target.Dependency]
    var resources: [Resource] = []
    var testDeps: [Target.Dependency] = []
}

let kit: [Kit] = [
    Kit(
        name: "PlumbCore",
        deps: [.product(name: "Crypto", package: "swift-crypto"), .product(name: "Collections", package: "swift-collections")],
        resources: [.process("Resources")]
    ),
    // M9: the on-device Foundation Models worker of plumbd's AI queue (AM1 §5.7); wire types from PlumbClient.
    // Prompts are copied whole (Prompts/<task>/v<N>.md, APP_DESIGN §11.4); the strings catalogue is processed.
    Kit(
        name: "PlumbIntelligence",
        deps: ["PlumbCore", .product(name: "PlumbClient", package: "PlumbClient")],
        resources: [.process("Resources"), .copy("Prompts")]
    ),
    Kit(
        name: "PlumbCompanion",
        deps: [
            "PlumbCore",
            .product(name: "X509", package: "swift-certificates"),
            .product(name: "SwiftASN1", package: "swift-asn1"),
            .product(name: "Crypto", package: "swift-crypto")
        ]
    ),
    // M6b: the reader renders the render tree plumbd serves (AM1 §7); wire types come only from PlumbClient's generated code.
    Kit(
        name: "PlumbRender",
        deps: ["PlumbDesign", .product(name: "PlumbClient", package: "PlumbClient"), .product(name: "SwiftMath", package: "SwiftMath")],
        resources: [.process("Resources")],
        testDeps: ["PlumbSnapshotSupport"]
    ),
    Kit(name: "PlumbDesign", deps: [], resources: [.process("Resources")], testDeps: ["PlumbSnapshotSupport"]),
]

var targets: [Target] = kit.map { k in
    .target(name: k.name, dependencies: k.deps, resources: k.resources.isEmpty ? nil : k.resources, swiftSettings: swiftSettings)
}

for k in kit {
    targets.append(.testTarget(name: "\(k.name)Tests", dependencies: [.target(name: k.name)] + k.testDeps, swiftSettings: swiftSettings))
}

// Shared snapshot helpers for the test targets only (no product: the apps never link it).
targets.append(.target(
    name: "PlumbSnapshotSupport",
    dependencies: ["PlumbDesign", .product(name: "SnapshotTesting", package: "swift-snapshot-testing")],
    swiftSettings: swiftSettings
))

let package = Package(
    name: "PlumbKit",
    defaultLocalization: "en",
    platforms: [.macOS("26.0"), .iOS("26.0")],
    // PlumbSnapshotSupport is a product too, so other packages' test targets (PlumbShell) share the one snapshot helper.
    products: kit.map { .library(name: $0.name, targets: [$0.name]) }
        + [.library(name: "PlumbSnapshotSupport", targets: ["PlumbSnapshotSupport"])],
    dependencies: [
        .package(path: "../PlumbClient"),
        .package(url: "https://github.com/apple/swift-collections", exact: "1.7.6"),
        .package(url: "https://github.com/apple/swift-crypto", exact: "5.1.1"),
        .package(url: "https://github.com/apple/swift-certificates", exact: "1.21.1"),
        .package(url: "https://github.com/apple/swift-asn1", exact: "1.7.4"),
        .package(url: "https://github.com/mgriebling/SwiftMath", exact: "1.7.3"),
        .package(url: "https://github.com/pointfreeco/swift-snapshot-testing", exact: "1.19.7"),
    ],
    targets: targets
)
