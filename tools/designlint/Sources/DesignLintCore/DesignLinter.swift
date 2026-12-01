import Foundation
import SwiftParser
import SwiftSyntax

/// One gate hit, printed as `file:line: rule: message`.
public struct Violation: Equatable, Sendable, CustomStringConvertible {
    public let path: String
    public let line: Int
    public let rule: String
    public let message: String

    public var description: String { "\(path):\(line): \(rule): \(message)" }
}

/// Where a file sits decides which gates apply to it (APP_DESIGN §5.12).
struct FileContext {
    let path: String
    private let parts: [Substring]

    init(path: String) {
        self.path = path
        parts = path.split(separator: "/")
    }

    /// Inside the PlumbDesign target: the one place tokens, glass and dash styles are defined.
    var isDesign: Bool { parts.contains("PlumbDesign") }
    var isDesignGlass: Bool { hasSequence(["PlumbDesign", "Glass"]) }
    var isRender: Bool { parts.contains("PlumbRender") }
    /// `Features/<area>/Chrome/...`
    var isChrome: Bool { featureFolder("Chrome") }
    var isContent: Bool { featureFolder("Content") }
    var mayUseGlass: Bool { !isRender && !isContent && (isChrome || isDesignGlass) }

    private func hasSequence(_ sequence: [Substring]) -> Bool {
        guard parts.count >= sequence.count else { return false }
        return (0...(parts.count - sequence.count)).contains { Array(parts[$0..<($0 + sequence.count)]) == sequence }
    }

    private func featureFolder(_ name: Substring) -> Bool {
        guard parts.count >= 3 else { return false }
        return (0..<(parts.count - 2)).contains { parts[$0] == "Features" && parts[$0 + 2] == name }
    }
}

public enum DesignLinter {
    /// The values `DS.Space` offers (§5.5); anything else in a spacing position is a violation. Zero means no spacing and passes.
    static let spaceSet: Set<Double> = [0, 2, 4, 6, 8, 12, 16, 20, 24, 32, 48]
    static let maxDuration = 0.6

    public static func defaultRoots(base: String = ".") -> [String] {
        var roots = ["clients/apple/mac/Sources", "clients/apple/ios/Sources"]
        let packages = base + "/clients/apple/packages"
        if let names = try? FileManager.default.contentsOfDirectory(atPath: packages) {
            roots += names.sorted().map { "clients/apple/packages/\($0)/Sources" }
        }
        return roots.map { base == "." ? $0 : base + "/" + $0 }
    }

    /// Lints every Swift file under the roots, skipping Tests, Generated and .build folders.
    public static func lint(roots: [String]) -> [Violation] {
        var violations: [Violation] = []
        for root in roots {
            guard let walker = FileManager.default.enumerator(atPath: root) else { continue }
            let skipped: Set<Substring> = ["Tests", "Generated", ".build"]
            for case let relative as String in walker where relative.hasSuffix(".swift") {
                if relative.split(separator: "/").contains(where: skipped.contains) { continue }
                let path = root + "/" + relative
                guard let source = try? String(contentsOfFile: path, encoding: .utf8) else { continue }
                violations += lint(source: source, path: path)
            }
        }
        return violations
    }

    /// Lints one source text. `path` decides which gates apply (PlumbDesign, Chrome, Content, PlumbRender).
    public static func lint(source: String, path: String) -> [Violation] {
        let tree = Parser.parse(source: source)
        let visitor = GateVisitor(context: FileContext(path: path), converter: SourceLocationConverter(fileName: path, tree: tree))
        visitor.walk(tree)
        return visitor.violations
    }
}
