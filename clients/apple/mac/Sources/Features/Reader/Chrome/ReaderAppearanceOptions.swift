import PlumbDesign
import SwiftUI

/// Appearance launch arguments for design QA and golden screenshots (BUILD_PROMPT 7): `-PlumbAppearance light|dark`,
/// `-PlumbIncreaseContrast` and `-PlumbReduceTransparency`. They only set the design system's overrides
/// (`DSAppearanceOverrides`) and the window's colour scheme; without them the system settings apply. Two more serve
/// the same runs: `-PlumbWindowSize 1440x900` (the first window's size in points) and `-PlumbFreshReader` (reading
/// positions are not restored or saved, so every run opens at the top of the document).
struct ReaderAppearanceOptions: Equatable {
    var colorScheme: ColorScheme?
    var windowSize: CGSize?
    var freshReader = false
    var overrides = DSAppearanceOverrides()

        static func parse(arguments: [String]) -> ReaderAppearanceOptions {
        var options = ReaderAppearanceOptions()
        var index = 1
        while index < arguments.count {
            switch arguments[index] {
            case "-PlumbAppearance":
                if index + 1 < arguments.count {
                    options.colorScheme = ["light": ColorScheme.light, "dark": .dark][arguments[index + 1]]
                    index += 1
                }
            case "-PlumbWindowSize":
                if index + 1 < arguments.count {
                    let parts = arguments[index + 1].split(separator: "x").compactMap { Double($0) }
                    if parts.count == 2, parts[0] > 0, parts[1] > 0 { options.windowSize = CGSize(width: parts[0], height: parts[1]) }
                    index += 1
                }
            case "-PlumbFreshReader":
                options.freshReader = true
            case "-PlumbIncreaseContrast":
                options.overrides.increaseContrast = true
            case "-PlumbReduceTransparency":
                options.overrides.reduceTransparency = true
            default:
                break
            }
            index += 1
        }
        return options
    }

    static let launch = parse(arguments: ProcessInfo.processInfo.arguments)
}

extension View {
    /// Applies the launch appearance options to a window's content.
    func readerAppearance(_ options: ReaderAppearanceOptions = .launch) -> some View {
        preferredColorScheme(options.colorScheme)
            .environment(\.dsOverrides, options.overrides)
    }
}
