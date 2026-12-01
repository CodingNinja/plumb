import DesignLintCore
import Foundation

// Usage: designlint [root...]. With no roots it scans the Apple client sources (APP_DESIGN §5.12).
let arguments = Array(CommandLine.arguments.dropFirst())
let roots = arguments.isEmpty ? DesignLinter.defaultRoots() : arguments
let violations = DesignLinter.lint(roots: roots)
for violation in violations {
    print(violation.description)
}
print(violations.isEmpty ? "designlint: ok" : "designlint: \(violations.count) violation(s)")
exit(violations.isEmpty ? 0 : 1)
