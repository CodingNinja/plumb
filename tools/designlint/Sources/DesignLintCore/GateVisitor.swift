import SwiftSyntax

/// Stable rule names, printed in every message and asserted by the tests.
public enum Rule {
    public static let spacing = "spacing-grid"
    public static let glass = "glass-placement"
    public static let prominent = "bare-glass-prominent"
    public static let dash = "stroke-dash"
    public static let motion = "motion"
    public static let literal = "literal-token"
}

/// Walks one file and records the §5.12 gate hits that SwiftSyntax can decide.
final class GateVisitor: SyntaxVisitor {
    private(set) var violations: [Violation] = []
    private let context: FileContext
    private let converter: SourceLocationConverter
    /// Number of enclosing `ScrollView`/`List` calls: glass is never allowed in a scrolling body.
    private var scrollingDepth = 0

    private static let colourLabels: Set<String> = ["red", "white", "hue", "hex", "srgbRed", "displayP3Red", "genericGamma22White", "calibratedRed", "calibratedWhite", "deviceRed", "deviceWhite"]
    private static let colourTypes: Set<String> = ["Color", "NSColor", "UIColor", "CGColor"]
    private static let systemFontNames: Set<String> = ["systemFont", "boldSystemFont", "monospacedSystemFont", "monospacedDigitSystemFont", "preferredFont"]

    init(context: FileContext, converter: SourceLocationConverter) {
        self.context = context
        self.converter = converter
        super.init(viewMode: .sourceAccurate)
    }

    private func report(_ node: some SyntaxProtocol, _ rule: String, _ message: String) {
        violations.append(Violation(path: context.path, line: node.startLocation(converter: converter).line, rule: rule, message: message))
    }

    // MARK: Calls

    override func visit(_ node: FunctionCallExprSyntax) -> SyntaxVisitorContinueKind {
        let callee = calleeName(node)
        if callee == "ScrollView" || callee == "List" { scrollingDepth += 1 }
        checkSpacing(node, callee: callee)
        checkDash(node)
        checkDurations(node, callee: callee)
        checkLiterals(node, callee: callee)
        if callee == "GlassEffectContainer" { checkGlass(node, name: "GlassEffectContainer") }
        return .visitChildren
    }

    override func visitPost(_ node: FunctionCallExprSyntax) {
        let callee = calleeName(node)
        if callee == "ScrollView" || callee == "List" { scrollingDepth -= 1 }
    }

    override func visit(_ node: MemberAccessExprSyntax) -> SyntaxVisitorContinueKind {
        switch node.declName.baseName.text {
        case "glassEffect": checkGlass(node, name: ".glassEffect")
        case "dsGlass": checkGlass(node, name: ".dsGlass")
        case "glassProminent":
            if !context.isDesignGlass { report(node, Rule.prominent, "bare .glassProminent; use .dsProminent() from PlumbDesign") }
        case "repeatForever": report(node, Rule.motion, ".repeatForever is banned (no looping motion, §5.9)")
        case "bounce": report(node, Rule.motion, ".bounce symbol effect is banned (§5.9)")
        default: break
        }
        return .visitChildren
    }

    override func visit(_ node: DeclReferenceExprSyntax) -> SyntaxVisitorContinueKind {
        if node.baseName.text == "GlassEffectContainer", node.parent?.is(FunctionCallExprSyntax.self) != true {
            checkGlass(node, name: "GlassEffectContainer")
        }
        return .visitChildren
    }

    override func visit(_ node: MacroExpansionExprSyntax) -> SyntaxVisitorContinueKind {
        if !context.isDesign, node.macroName.text == "colorLiteral" {
            report(node, Rule.literal, "colour literal: use Color.ds.*")
        }
        return .visitChildren
    }

    // MARK: Rules

    private func checkGlass(_ node: some SyntaxProtocol, name: String) {
        if !context.mayUseGlass {
            report(node, Rule.glass, "\(name) is allowed only in Features/*/Chrome/ and PlumbDesign/Glass/ (never in content or PlumbRender)")
        } else if scrollingDepth > 0 {
            report(node, Rule.glass, "\(name) inside a ScrollView or List body")
        }
    }

    private func checkSpacing(_ node: FunctionCallExprSyntax, callee: String) {
        guard !context.isDesign else { return }
        let isPadding = (node.calledExpression.as(MemberAccessExprSyntax.self)?.declName.baseName.text ?? callee) == "padding"
        for argument in node.arguments where isPadding || argument.label?.text == "spacing" {
            for literal in NumericLiterals.collect(in: argument.expression) where !DesignLinter.spaceSet.contains(literal.value) {
                report(literal.node, Rule.spacing, "\(literal.text) is not on the DS.Space grid {2, 4, 6, 8, 12, 16, 20, 24, 32, 48}; use DS.Space.*")
            }
        }
    }

    private func checkDash(_ node: FunctionCallExprSyntax) {
        guard !context.isDesign else { return }
        for argument in node.arguments where argument.label?.text == "dash" {
            report(argument, Rule.dash, "hand-set dash pattern outside PlumbDesign; use BasisMark/BasisStroke")
        }
    }

    private func checkDurations(_ node: FunctionCallExprSyntax, callee: String) {
        for argument in node.arguments where argument.label?.text == "duration" {
            for literal in NumericLiterals.collect(in: argument.expression) {
                if literal.value > DesignLinter.maxDuration {
                    report(literal.node, Rule.motion, "duration \(literal.text) s is over \(DesignLinter.maxDuration) s (§5.9)")
                } else if !context.isDesign {
                    report(literal.node, Rule.motion, "literal duration \(literal.text) outside PlumbDesign; use DS.Motion.*")
                }
            }
        }
    }

    private func checkLiterals(_ node: FunctionCallExprSyntax, callee: String) {
        guard !context.isDesign else { return }
        if Self.colourTypes.contains(callee) {
            let labels = node.arguments.compactMap { $0.label?.text }
            if let first = node.arguments.first, first.label == nil, first.expression.as(MemberAccessExprSyntax.self)?.declName.baseName.text == "sRGB" {
                report(node, Rule.literal, "\(callee)(.sRGB ...) colour literal: use Color.ds.*")
            } else if labels.contains(where: Self.colourLabels.contains) {
                report(node, Rule.literal, "\(callee) literal colour initialiser: use Color.ds.*")
            }
        }
        let isFontSystem = callee == "system" || callee == "custom"
        if isFontSystem {
            for argument in node.arguments where argument.label?.text == "size" && !NumericLiterals.collect(in: argument.expression).isEmpty {
                report(argument, Rule.literal, "literal font size; use the DS.Font styles")
            }
        }
        if Self.systemFontNames.contains(callee) {
            for argument in node.arguments where argument.label?.text == "ofSize" && !NumericLiterals.collect(in: argument.expression).isEmpty {
                report(argument, Rule.literal, "literal font size in \(callee)(ofSize:); use the DS.Font styles")
            }
        }
    }

    /// `Color(...)` -> "Color"; `.padding(...)`, `view.padding(...)` -> "padding"; `NSFont.systemFont(...)` -> "systemFont".
    private func calleeName(_ node: FunctionCallExprSyntax) -> String {
        if let reference = node.calledExpression.as(DeclReferenceExprSyntax.self) { return reference.baseName.text }
        if let member = node.calledExpression.as(MemberAccessExprSyntax.self) { return member.declName.baseName.text }
        return ""
    }
}

/// Numeric literals inside an argument expression (negation and arithmetic included); closures are not entered.
struct NumericLiteral {
    let node: ExprSyntax
    let text: String
    let value: Double
}

enum NumericLiterals {
    static func collect(in expression: ExprSyntax) -> [NumericLiteral] {
        let collector = Collector(viewMode: .sourceAccurate)
        collector.walk(expression)
        return collector.found
    }

    private final class Collector: SyntaxVisitor {
        var found: [NumericLiteral] = []

        override func visit(_ node: IntegerLiteralExprSyntax) -> SyntaxVisitorContinueKind {
            let text = node.literal.text.replacingOccurrences(of: "_", with: "")
            if let value = Double(text) ?? Int(text.dropFirst(2), radix: text.hasPrefix("0x") ? 16 : text.hasPrefix("0b") ? 2 : 8).map(Double.init) {
                found.append(NumericLiteral(node: ExprSyntax(node), text: node.literal.text, value: value))
            }
            return .skipChildren
        }

        override func visit(_ node: FloatLiteralExprSyntax) -> SyntaxVisitorContinueKind {
            if let value = Double(node.literal.text.replacingOccurrences(of: "_", with: "")) {
                found.append(NumericLiteral(node: ExprSyntax(node), text: node.literal.text, value: value))
            }
            return .skipChildren
        }

        override func visit(_ node: ClosureExprSyntax) -> SyntaxVisitorContinueKind { .skipChildren }
    }
}
