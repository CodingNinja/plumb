#if os(macOS)
    import AppKit
    import Foundation
    import PlumbDesign
    @_exported import SnapshotTesting
    import SwiftUI
    import Testing

    /// The four appearance modes every reader element and component is snapshotted in (APP_DESIGN §15.1; BUILD_PROMPT §7).
    public enum DSSnapshotMode: String, CaseIterable, Sendable {
        case light
        case dark
        case increaseContrast
        case reduceTransparency

        /// The AppKit appearance the mode draws with (asset colours resolve their variants from it).
        public var appearanceName: NSAppearance.Name {
            switch self {
            case .light, .reduceTransparency: .aqua
            case .dark: .darkAqua
            case .increaseContrast: .accessibilityHighContrastAqua
            }
        }

        @MainActor public var appearance: NSAppearance {
            guard let appearance = NSAppearance(named: appearanceName) else {
                preconditionFailure("NSAppearance \(appearanceName.rawValue) is missing from this SDK")
            }
            return appearance
        }

        /// What SwiftUI components read through `\.dsOverrides`; NSView-based snapshots pass it on themselves.
        public var overrides: DSAppearanceOverrides {
            switch self {
            case .light, .dark: DSAppearanceOverrides(reduceMotion: false, reduceTransparency: false, increaseContrast: false, differentiateWithoutColor: false)
            case .increaseContrast: DSAppearanceOverrides(
                    reduceMotion: false,
                    reduceTransparency: false,
                    increaseContrast: true,
                    differentiateWithoutColor: false
                )
            case .reduceTransparency: DSAppearanceOverrides(
                    reduceMotion: false,
                    reduceTransparency: true,
                    increaseContrast: false,
                    differentiateWithoutColor: false
                )
            }
        }
    }

    /// The fixed environment of every snapshot: English, UTC, Gregorian, and one instant that relative dates are
    /// computed against (fixtures-demo's manifest as_of), so a reference never depends on the machine or the day.
    public enum DSSnapshotEnvironment {
        public static let locale = Locale(identifier: "en_US_POSIX")
        public static let timeZone = TimeZone(identifier: "UTC") ?? TimeZone(secondsFromGMT: 0) ?? .current
        public static var calendar: Calendar {
            var calendar = Calendar(identifier: .gregorian)
            calendar.locale = locale
            calendar.timeZone = timeZone
            return calendar
        }

        /// 2026-10-23T09:00:00Z, fixtures-demo/manifest.json `as_of`.
        public static let now = Date(timeIntervalSince1970: 1_792_746_000)
        /// Perceptual precision for every reference (98% mimics the human eye; the pixel precision stays exact).
        public static let perceptualPrecision: Float = 0.98
    }

    /// The record policy (decisions/m6b-01-snapshot-policy.md): references are recorded only when they are missing, and
    /// only when SNAPSHOT_TESTING_RECORD=missing is set; otherwise a missing reference fails without writing one.
    /// Re-recording existing references (all, failed) is refused: delete the reference you mean to change and record
    /// it as missing, then say so in the handoff.
    public enum DSSnapshotRecordPolicy {
        public static let environmentKey = "SNAPSHOT_TESTING_RECORD"

        public static func record(environment: [String: String] = ProcessInfo.processInfo
            .environment) -> Result<SnapshotTestingConfiguration.Record, RefusedRecordMode> {
            switch environment[environmentKey] {
            case nil, "", "never": .success(.never)
            case "missing": .success(.missing)
            case let other?: .failure(RefusedRecordMode(value: other))
            }
        }

        public struct RefusedRecordMode: Error, CustomStringConvertible {
            public let value: String
            public var description: String {
                "\(DSSnapshotRecordPolicy.environmentKey)=\(value) is refused: only missing references are recorded (use missing, or unset it)"
            }
        }
    }

    /// Snapshots a SwiftUI view in each mode, hosted in an NSHostingView with the mode's appearance and overrides and
    /// the fixed locale, time zone and calendar. References land in `__Snapshots__` next to the calling test file.
    @MainActor
    public func assertDSSnapshot(
        of view: some View,
        named name: String,
        size: CGSize,
        modes: [DSSnapshotMode] = DSSnapshotMode.allCases,
        fileID: StaticString = #fileID,
        filePath: StaticString = #filePath,
        testName: String = #function,
        line: UInt = #line,
        column: UInt = #column
    ) {
        let root = AnyView(view)
        assertDSSnapshot(
            of: { mode in
                NSHostingView(rootView: root
                    .environment(\.dsOverrides, mode.overrides)
                    .environment(\.locale, DSSnapshotEnvironment.locale)
                    .environment(\.timeZone, DSSnapshotEnvironment.timeZone)
                    .environment(\.calendar, DSSnapshotEnvironment.calendar))
            },
            named: name, size: size, modes: modes, fileID: fileID, filePath: filePath, testName: testName, line: line, column: column
        )
    }

    /// Snapshots an AppKit view in each mode. `makeView` builds a fresh view per mode; read `mode.overrides` for the
    /// switches an NSView cannot get from the environment. The helper sets the view's appearance and size.
    @MainActor
    public func assertDSSnapshot(
        of makeView: (DSSnapshotMode) -> NSView,
        named name: String,
        size: CGSize,
        modes: [DSSnapshotMode] = DSSnapshotMode.allCases,
        fileID: StaticString = #fileID,
        filePath: StaticString = #filePath,
        testName: String = #function,
        line: UInt = #line,
        column: UInt = #column
    ) {
        let location = SourceLocation(fileID: String(describing: fileID), filePath: String(describing: filePath), line: Int(line), column: Int(column))
        let record: SnapshotTestingConfiguration.Record
        switch DSSnapshotRecordPolicy.record() {
        case let .success(mode): record = mode
        case let .failure(refused):
            Issue.record(Comment(rawValue: refused.description), sourceLocation: location)
            return
        }
        precondition(!modes.isEmpty, "assertDSSnapshot needs at least one mode")
        for mode in modes {
            let view = makeView(mode)
            let window = snapshotWindow(hosting: view, size: size, appearance: mode.appearance)
            defer { window.close() }
            assertSnapshot(
                of: view,
                as: .image(precision: 1, perceptualPrecision: DSSnapshotEnvironment.perceptualPrecision, size: size),
                named: "\(name).\(mode.rawValue)",
                record: record,
                fileID: fileID,
                file: filePath,
                testName: testName,
                line: line,
                column: column
            )
        }
    }

    /// An offscreen, borderless window: SwiftUI hosting views and layer-backed views draw only inside a window. The
    /// window's appearance is the mode's, so asset colours resolve to the mode's variant.
    @MainActor
    private func snapshotWindow(hosting view: NSView, size: CGSize, appearance: NSAppearance) -> NSWindow {
        let window = NSWindow(
            contentRect: CGRect(origin: CGPoint(x: -10000, y: -10000), size: size),
            styleMask: [.borderless],
            backing: .buffered,
            defer: false
        )
        window.isReleasedWhenClosed = false
        window.appearance = appearance
        window.colorSpace = .sRGB
        view.appearance = appearance
        view.frame = CGRect(origin: .zero, size: size)
        window.contentView = view
        view.layoutSubtreeIfNeeded()
        window.displayIfNeeded()
        // One turn of the run loop lets SwiftUI commit its first frame.
        RunLoop.main.run(until: Date(timeIntervalSinceNow: 0.05))
        view.displayIfNeeded()
        return window
    }
#endif
