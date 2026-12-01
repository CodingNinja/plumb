// swift-tools-version: 6.2
import PackageDescription

// pf-10: times how long one size pass of a page header with the mark key takes, off screen, so a fix to the
// header can be measured without recording the whole app. See tools/perf/app/README.md.
let package = Package(
    name: "HeaderBench",
    platforms: [.macOS("26.0")],
    dependencies: [.package(path: "../../../../clients/apple/packages/PlumbShell")],
    targets: [
        .executableTarget(
            name: "HeaderBench",
            dependencies: [.product(name: "PlumbShell", package: "PlumbShell")],
            swiftSettings: [.swiftLanguageMode(.v6)]
        ),
    ]
)
