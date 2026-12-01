import Foundation

/// design/StateMatrix.yaml (APP_DESIGN §5.12): screen -> state -> {copy, snapshot, milestone}. The file uses a small,
/// fixed subset of YAML (block mappings and lists, double-quoted or plain scalars, `[]`, comments), which `parse`
/// reads; anything else is an error naming its line, so the file cannot drift into something this test cannot read.
struct StateMatrix: Equatable {
    struct Cell: Equatable {
        var state: String
        var copy: String
        var snapshot: String
        var milestone: String
    }

    struct Screen: Equatable {
        var name: String
        var milestone: String
        var cells: [Cell]
    }

    struct ParseError: Error, CustomStringConvertible {
        var line: Int
        var message: String
        var description: String { "StateMatrix.yaml line \(line): \(message)" }
    }

    /// Milestones in build order (BUILD_PROMPT §6). `clients/apple/Config/CurrentMilestone` holds one of them.
    static let milestones = ["M0", "M0b", "M1", "M2", "M3", "M4", "M5", "M6a", "M6b", "M7a", "M7b", "M7c", "M8", "M9", "M10", "M11", "M12", "M13", "M14"]

    /// The states every screen designs (§5.12); `offline` is the companion's and is required of its screens.
    static let requiredStates = ["empty", "loading", "partial", "error", "ai-off"]

    /// The v1 screens of §5.12, in its order, with the companion's screens named separately.
    static let v1Screens = [
        "Today", "Systems", "System page", "Decisions", "Ideas", "Documents", "Reader", "Agent Context", "Timeline", "Change Report",
        "Agents", "Findings (incl. Safe to archive)", "Search/palette", "Refusal Report", "Session review", "Repository page", "Settings panes",
        "Menu bar extra", "Companion Welcome/Pairing", "Companion Today", "Companion Knowledge", "Companion Library", "Companion Activity",
        "Companion Search", "Companion Reader", "Companion Findings", "Companion Settings",
    ]

    var screens: [Screen]

    func screen(_ name: String) -> Screen? { screens.first { $0.name == name } }

    static func isBefore(_ milestone: String, orEqualTo current: String) -> Bool {
        guard let a = milestones.firstIndex(of: milestone), let b = milestones.firstIndex(of: current) else { return false }
        return a <= b
    }

    // MARK: Checks

    /// What is wrong with the matrix as of `current`: a screen without every required state, a cell without a snapshot,
    /// a milestone the order does not know, or a snapshot that `exists` does not find.
    func problems(current: String, exists: (String) -> Bool) -> [String] {
        var found: [String] = []
        if Self.milestones.firstIndex(of: current) == nil {
            found.append("CurrentMilestone \(current) is not a milestone")
        }
        for screen in screens {
            if Self.milestones.firstIndex(of: screen.milestone) == nil {
                found.append("\(screen.name): unknown milestone \(screen.milestone)")
            }
            let isDue = Self.isBefore(screen.milestone, orEqualTo: current)
            if isDue {
                var required = Self.requiredStates
                if screen.name.hasPrefix("Companion") { required.append("offline") }
                for state in required where !screen.cells.contains(where: { $0.state == state }) {
                    found.append("\(screen.name) is due at \(screen.milestone) and has no \(state) row")
                }
            }
            for cell in screen.cells {
                if cell.copy.isEmpty {
                    found.append("\(screen.name) / \(cell.state): no copy")
                }
                let due = Self.isBefore(cell.milestone, orEqualTo: current)
                if due, cell.snapshot.isEmpty {
                    found.append("\(screen.name) / \(cell.state) is due at \(cell.milestone) and has no snapshot")
                }
                if !cell.snapshot.isEmpty, !exists(cell.snapshot) {
                    found.append("\(screen.name) / \(cell.state): snapshot \(cell.snapshot) is not committed in all four modes")
                }
            }
        }
        return found
    }

    // MARK: Parsing

    static func parse(_ text: String) throws -> StateMatrix {
        var lines: [(number: Int, indent: Int, text: String)] = []
        for (index, raw) in text.split(separator: "\n", omittingEmptySubsequences: false).enumerated() {
            let trimmed = raw.trimmingCharacters(in: .whitespaces)
            if trimmed.isEmpty || trimmed.hasPrefix("#") { continue }
            let indent = raw.prefix { $0 == " " }.count
            lines.append((index + 1, indent, String(raw.dropFirst(indent))))
        }
        var parser = Parser(lines: lines)
        return try parser.matrix()
    }

    private struct Parser {
        let lines: [(number: Int, indent: Int, text: String)]
        var position = 0

        init(lines: [(number: Int, indent: Int, text: String)]) {
            self.lines = lines
        }

        mutating func matrix() throws -> StateMatrix {
            let schema = try expectKey("schema", indent: 0)
            guard schema == "1" else { throw ParseError(line: lines[0].number, message: "schema must be 1") }
            _ = try expectKey("screens", indent: 0, allowBlock: true)
            var screens: [Screen] = []
            while position < lines.count {
                screens.append(try screen())
            }
            return StateMatrix(screens: screens)
        }

        private mutating func screen() throws -> Screen {
            let name = try expectItemKey("screen", indent: 2)
            let milestone = try expectKey("milestone", indent: 4)
            let statesValue = try expectKey("states", indent: 4, allowBlock: true)
            var cells: [Cell] = []
            if statesValue == nil {
                while let line = peek(), line.indent == 6, line.text.hasPrefix("- ") {
                    cells.append(try cell())
                }
            } else if statesValue != "[]" {
                throw ParseError(line: lines[position - 1].number, message: "states is a list or []")
            }
            return Screen(name: name, milestone: milestone ?? "", cells: cells)
        }

        private mutating func cell() throws -> Cell {
            let state = try expectItemKey("state", indent: 6)
            let copy = try expectKey("copy", indent: 8)
            let snapshot = try expectKey("snapshot", indent: 8)
            let milestone = try expectKey("milestone", indent: 8)
            return Cell(state: state, copy: copy ?? "", snapshot: snapshot ?? "", milestone: milestone ?? "")
        }

        private func peek() -> (number: Int, indent: Int, text: String)? {
            position < lines.count ? lines[position] : nil
        }

        /// `key: value` at `indent`; the value is nil only for a key that opens a block (`allowBlock`).
        private mutating func expectKey(_ key: String, indent: Int, allowBlock: Bool = false) throws -> String? {
            guard let line = peek() else { throw ParseError(line: lines.last?.number ?? 0, message: "expected \(key)") }
            guard line.indent == indent, line.text.hasPrefix(key + ":") else {
                throw ParseError(line: line.number, message: "expected \(key) at indent \(indent)")
            }
            position += 1
            let value = String(line.text.dropFirst(key.count + 1)).trimmingCharacters(in: .whitespaces)
            if value.isEmpty {
                guard allowBlock else { throw ParseError(line: line.number, message: "\(key) has no value") }
                return nil
            }
            return try scalar(value, line: line.number)
        }

        /// `- key: value`: a list item whose first key is `key`, at `indent` (the dash).
        private mutating func expectItemKey(_ key: String, indent: Int) throws -> String {
            guard let line = peek() else { throw ParseError(line: lines.last?.number ?? 0, message: "expected - \(key)") }
            guard line.indent == indent, line.text.hasPrefix("- " + key + ":") else {
                throw ParseError(line: line.number, message: "expected - \(key) at indent \(indent)")
            }
            position += 1
            let value = String(line.text.dropFirst(key.count + 3)).trimmingCharacters(in: .whitespaces)
            guard let parsed = try Optional(scalar(value, line: line.number)) else { return "" }
            return parsed
        }

        private func scalar(_ value: String, line: Int) throws -> String {
            guard value.hasPrefix("\"") else { return value }
            guard value.hasSuffix("\""), value.count >= 2 else { throw ParseError(line: line, message: "unterminated string") }
            var result = ""
            var escaped = false
            for character in value.dropFirst().dropLast() {
                if escaped {
                    result.append(character == "n" ? "\n" : character)
                    escaped = false
                } else if character == "\\" {
                    escaped = true
                } else if character == "\"" {
                    throw ParseError(line: line, message: "a quote inside a string must be escaped")
                } else {
                    result.append(character)
                }
            }
            if escaped { throw ParseError(line: line, message: "dangling backslash") }
            return result
        }
    }
}
