// swift-tools-version: 6.2
import PackageDescription

// SwiftSyntax design-gate linter (APP_DESIGN §5.12). swift-syntax is pinned to the toolchain's major (603 for Swift 6.3).
let package = Package(
    name: "DesignLint",
    platforms: [.macOS("26.0")],
    products: [.executable(name: "designlint", targets: ["DesignLint"])],
    dependencies: [.package(url: "https://github.com/swiftlang/swift-syntax", exact: "603.0.2")],
    targets: [
        .target(
            name: "DesignLintCore",
            dependencies: [.product(name: "SwiftParser", package: "swift-syntax"), .product(name: "SwiftSyntax", package: "swift-syntax")]
        ),
        .executableTarget(name: "DesignLint", dependencies: ["DesignLintCore"]),
        .testTarget(name: "DesignLintTests", dependencies: ["DesignLintCore"]),
    ]
)
