import Foundation

/// TeX as words for VoiceOver (ENG-10): `\frac{a}{b}` is "a over b", `x^2` is "x squared", `\sqrt{x}` is "square root of x".
/// It reads the common maths people write in documents; anything it does not know is spoken as its name, never as
/// backslashes and braces.
public enum MathSpeech {
    /// The spoken form of `tex`.
    public static func words(for tex: String) -> String {
        var parser = Parser(Array(tex))
        let spoken = parser.sequence(until: nil)
        return spoken.split(whereSeparator: \.isWhitespace).joined(separator: " ")
    }

    /// What VoiceOver says for a formula: "Equation: a over b".
    public static func label(for tex: String) -> String {
        String(localized: "math.label \(words(for: tex))", table: "Math", bundle: .module)
    }

    private static let symbols: [String: String] = [
        "alpha": "alpha", "beta": "beta", "gamma": "gamma", "delta": "delta", "epsilon": "epsilon", "varepsilon": "epsilon",
        "zeta": "zeta", "eta": "eta", "theta": "theta", "iota": "iota", "kappa": "kappa", "lambda": "lambda", "mu": "mu",
        "nu": "nu", "xi": "xi", "pi": "pi", "rho": "rho", "sigma": "sigma", "tau": "tau", "upsilon": "upsilon", "phi": "phi",
        "varphi": "phi", "chi": "chi", "psi": "psi", "omega": "omega", "Gamma": "capital gamma", "Delta": "capital delta",
        "Theta": "capital theta", "Lambda": "capital lambda", "Xi": "capital xi", "Pi": "capital pi", "Sigma": "capital sigma",
        "Phi": "capital phi", "Psi": "capital psi", "Omega": "capital omega",
        "infty": "infinity", "pm": "plus or minus", "mp": "minus or plus", "times": "times", "cdot": "dot", "div": "divided by",
        "leq": "less than or equal to", "le": "less than or equal to", "geq": "greater than or equal to", "ge": "greater than or equal to",
        "neq": "not equal to", "ne": "not equal to", "approx": "approximately equal to", "equiv": "equivalent to", "sim": "is similar to",
        "propto": "proportional to", "to": "to", "rightarrow": "arrow", "leftarrow": "left arrow", "Rightarrow": "implies",
        "Leftrightarrow": "if and only if", "leftrightarrow": "double arrow", "mapsto": "maps to", "partial": "partial",
        "nabla": "nabla", "in": "in", "notin": "not in", "subset": "subset of", "subseteq": "subset of or equal to",
        "cup": "union", "cap": "intersection", "forall": "for all", "exists": "there exists", "emptyset": "empty set",
        "ldots": "and so on", "cdots": "and so on", "dots": "and so on", "ll": "much less than", "gg": "much greater than",
        "sum": "sum", "prod": "product", "int": "integral", "oint": "contour integral", "lim": "limit", "log": "log", "ln": "natural log",
        "sin": "sine", "cos": "cosine", "tan": "tangent", "exp": "exponential", "min": "minimum", "max": "maximum",
        "det": "determinant", "angle": "angle", "degree": "degrees", "prime": "prime", "neg": "not", "land": "and", "lor": "or",
        "circ": "composed with", "ast": "star", "star": "star", "perp": "perpendicular to", "parallel": "parallel to",
    ]

    /// Commands whose limits are read "from … to …".
    private static let bigOperators: Set<String> = ["sum", "prod", "int", "oint", "lim"]
    private static let ignored: Set<String> = ["left", "right", "big", "Big", "bigg", "Bigg", "displaystyle", "textstyle", "limits", "nolimits", ",", ";", ":", "!", " ", "quad", "qquad", "\\"]
    private static let accents: [String: String] = ["vec": "vector", "hat": "hat", "bar": "bar", "overline": "bar", "tilde": "tilde", "dot": "dot", "ddot": "double dot"]

    private struct Parser {
        let chars: [Character]
        var index = 0

        init(_ chars: [Character]) { self.chars = chars }

        var atEnd: Bool { index >= chars.count }

        /// Reads until the closing `close` (not consumed) or the end.
        mutating func sequence(until close: Character?) -> String {
            var parts: [String] = []
            while !atEnd {
                let c = chars[index]
                if let close, c == close { break }
                if let piece = next() { parts.append(piece) }
            }
            return parts.joined(separator: " ")
        }

        /// One token or group as words, with any `^` / `_` that follows it.
        mutating func next() -> String? {
            let c = chars[index]
            switch c {
            case "\\":
                return command()
            case "{":
                index += 1
                let inner = sequence(until: "}")
                if !atEnd { index += 1 }
                return scripts(after: inner)
            case "^", "_":
                // A script with nothing before it: read it alone.
                return scripts(after: "")
            case " ", "\t", "\n":
                index += 1
                return nil
            case "+": index += 1; return scripts(after: "plus")
            case "-": index += 1; return scripts(after: "minus")
            case "=": index += 1; return scripts(after: "equals")
            case "<": index += 1; return scripts(after: "is less than")
            case ">": index += 1; return scripts(after: "is greater than")
            case "/": index += 1; return scripts(after: "divided by")
            case "*": index += 1; return scripts(after: "times")
            case "!": index += 1; return scripts(after: "factorial")
            case "(": index += 1; return "open parenthesis"
            case ")": index += 1; return scripts(after: "close parenthesis")
            case "[": index += 1; return "open bracket"
            case "]": index += 1; return scripts(after: "close bracket")
            case "|": index += 1; return "bar"
            case ",": index += 1; return "comma"
            case "&", "}": index += 1; return nil
            default:
                if c.isNumber || c.isLetter {
                    // A whole number stays one word; letters are spoken one at a time.
                    var word = String(c)
                    index += 1
                    if c.isNumber {
                        while !atEnd, chars[index].isNumber || chars[index] == "." {
                            word.append(chars[index])
                            index += 1
                        }
                    }
                    return scripts(after: word)
                }
                index += 1
                return String(c)
            }
        }

        /// `base` followed by its subscript and superscript, in words.
        mutating func scripts(after base: String, bigOperator: Bool = false) -> String {
            var sub: String?
            var sup: String?
            while !atEnd, chars[index] == "^" || chars[index] == "_" {
                let marker = chars[index]
                index += 1
                let argument = argumentWords()
                if marker == "_" { sub = argument } else { sup = argument }
            }
            var spoken = base
            if bigOperator {
                if let sub { spoken += " from " + sub }
                if let sup { spoken += " to " + sup }
                return spoken
            }
            if let sub { spoken += " sub " + sub }
            if let sup {
                switch sup {
                case "2": spoken += " squared"
                case "3": spoken += " cubed"
                default: spoken += " to the power of " + sup
                }
            }
            return spoken
        }

        /// A group or a single token.
        mutating func argumentWords() -> String {
            while !atEnd, chars[index] == " " { index += 1 }
            guard !atEnd else { return "" }
            if chars[index] == "{" {
                index += 1
                let inner = sequence(until: "}")
                if !atEnd { index += 1 }
                return inner
            }
            if chars[index] == "\\" {
                return commandWithoutScripts()
            }
            let c = chars[index]
            index += 1
            return String(c)
        }

        /// The text inside the next `{ }` exactly as written (nested braces kept out), for `\text{...}`.
        mutating func rawGroup() -> String {
            while !atEnd, chars[index] == " " { index += 1 }
            guard !atEnd, chars[index] == "{" else { return argumentWords() }
            index += 1
            var depth = 1
            var text = ""
            while !atEnd {
                let c = chars[index]
                index += 1
                if c == "{" { depth += 1 } else if c == "}" {
                    depth -= 1
                    if depth == 0 { break }
                }
                text.append(c)
            }
            return text.trimmingCharacters(in: .whitespaces)
        }

        mutating func commandName() -> String {
            index += 1 // the backslash
            guard !atEnd else { return "" }
            if !chars[index].isLetter {
                let symbol = String(chars[index])
                index += 1
                return symbol
            }
            var name = ""
            while !atEnd, chars[index].isLetter {
                name.append(chars[index])
                index += 1
            }
            return name
        }

        mutating func commandWithoutScripts() -> String {
            let name = commandName()
            return MathSpeech.symbols[name] ?? name
        }

        mutating func command() -> String? {
            let name = commandName()
            if MathSpeech.ignored.contains(name) { return nil }
            switch name {
            case "frac", "dfrac", "tfrac":
                let numerator = argumentWords()
                let denominator = argumentWords()
                return scripts(after: "\(numerator) over \(denominator)")
            case "sqrt":
                var root: String?
                if !atEnd, chars[index] == "[" {
                    index += 1
                    var text = ""
                    while !atEnd, chars[index] != "]" { text.append(chars[index]); index += 1 }
                    if !atEnd { index += 1 }
                    root = text
                }
                let inner = argumentWords()
                if let root { return scripts(after: "root \(root) of \(inner)") }
                return scripts(after: "square root of \(inner)")
            case "text", "textbf", "mbox", "operatorname":
                // Words, not letters: the text is read as written.
                return scripts(after: rawGroup())
            case "mathrm", "mathbf", "mathit", "mathbb", "mathcal":
                return scripts(after: argumentWords())
            case "begin", "end":
                _ = argumentWords()
                return nil
            case "binom":
                let top = argumentWords()
                let bottom = argumentWords()
                return scripts(after: "\(top) choose \(bottom)")
            default:
                if let accent = MathSpeech.accents[name] {
                    let inner = argumentWords()
                    return scripts(after: name == "vec" ? "\(accent) \(inner)" : "\(inner) \(accent)")
                }
                let spoken = MathSpeech.symbols[name] ?? name
                return scripts(after: spoken, bigOperator: MathSpeech.bigOperators.contains(name))
            }
        }
    }
}
