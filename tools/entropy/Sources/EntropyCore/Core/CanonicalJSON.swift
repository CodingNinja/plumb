import Foundation

/// A JSON value with a canonical serialisation. Also the open-ended `details` payload of expectation entries,
/// so later scenarios can add fields without editing Core.
public enum JSONValue: Sendable, Equatable, Codable {
    case null
    case bool(Bool)
    case int(Int64)
    case uint(UInt64)
    case double(Double)
    case string(String)
    case array([JSONValue])
    case object([String: JSONValue])

    public init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        if container.decodeNil() {
            self = .null
        } else if let value = try? container.decode(Bool.self) {
            self = .bool(value)
        } else if let value = try? container.decode(Int64.self) {
            self = .int(value)
        } else if let value = try? container.decode(UInt64.self) {
            self = .uint(value)
        } else if let value = try? container.decode(Double.self) {
            self = .double(value)
        } else if let value = try? container.decode(String.self) {
            self = .string(value)
        } else if let value = try? container.decode([JSONValue].self) {
            self = .array(value)
        } else {
            self = try .object(container.decode([String: JSONValue].self))
        }
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        switch self {
        case .null: try container.encodeNil()
        case let .bool(value): try container.encode(value)
        case let .int(value): try container.encode(value)
        case let .uint(value): try container.encode(value)
        case let .double(value): try container.encode(value)
        case let .string(value): try container.encode(value)
        case let .array(value): try container.encode(value)
        case let .object(value): try container.encode(value)
        }
    }
}

extension JSONValue: ExpressibleByStringLiteral, ExpressibleByIntegerLiteral, ExpressibleByBooleanLiteral,
    ExpressibleByArrayLiteral, ExpressibleByDictionaryLiteral, ExpressibleByFloatLiteral {
    public init(stringLiteral value: String) { self = .string(value) }
    public init(integerLiteral value: Int64) { self = .int(value) }
    public init(booleanLiteral value: Bool) { self = .bool(value) }
    public init(floatLiteral value: Double) { self = .double(value) }
    public init(arrayLiteral elements: JSONValue...) { self = .array(elements) }
    public init(dictionaryLiteral elements: (String, JSONValue)...) {
        self = .object(Dictionary(elements, uniquingKeysWith: { _, last in last }))
    }
}

public enum CanonicalJSONError: Error, CustomStringConvertible {
    case nonFiniteNumber

    public var description: String { "canonical JSON cannot hold NaN or infinity" }
}

/// Canonical JSON: keys sorted by UTF-8 bytes, two-space indent, `/` unescaped, non-ASCII as raw UTF-8,
/// integers as integers, trailing newline. Independent of JSONEncoder's formatting choices.
public enum CanonicalJSON {
    /// Encodes any Codable value (property names converted to snake_case) canonically.
    public static func encode(_ value: some Encodable) throws -> Data {
        try serialize(toValue(value))
    }

    /// The value as a JSONValue tree (snake_case keys, nil optionals omitted).
    public static func toValue(_ value: some Encodable) throws -> JSONValue {
        let encoder = JSONEncoder()
        encoder.keyEncodingStrategy = .convertToSnakeCase
        encoder.outputFormatting = [.sortedKeys]
        let data = try encoder.encode(value)
        return try JSONDecoder().decode(JSONValue.self, from: data)
    }

    public static func serialize(_ value: JSONValue) throws -> Data {
        var out = ""
        try write(value, indent: 0, into: &out)
        out += "\n"
        return Data(out.utf8)
    }

    /// One-line canonical form, used as a total order for array elements.
    public static func compactKey(_ value: JSONValue) throws -> String {
        var out = ""
        try writeCompact(value, into: &out)
        return out
    }

    private static func sortedKeys(_ object: [String: JSONValue]) -> [String] {
        object.keys.sorted { Array($0.utf8).lexicographicallyPrecedes(Array($1.utf8)) }
    }

    private static func write(_ value: JSONValue, indent: Int, into out: inout String) throws {
        let pad = String(repeating: "  ", count: indent + 1)
        let closePad = String(repeating: "  ", count: indent)
        switch value {
        case let .array(items):
            if items.isEmpty { out += "[]"; return }
            out += "[\n"
            for (index, item) in items.enumerated() {
                out += pad
                try write(item, indent: indent + 1, into: &out)
                out += index == items.count - 1 ? "\n" : ",\n"
            }
            out += closePad + "]"
        case let .object(object):
            if object.isEmpty { out += "{}"; return }
            out += "{\n"
            let keys = sortedKeys(object)
            for (index, key) in keys.enumerated() {
                out += pad + quote(key) + ": "
                try write(object[key] ?? .null, indent: indent + 1, into: &out)
                out += index == keys.count - 1 ? "\n" : ",\n"
            }
            out += closePad + "}"
        default:
            try writeScalar(value, into: &out)
        }
    }

    private static func writeCompact(_ value: JSONValue, into out: inout String) throws {
        switch value {
        case let .array(items):
            out += "["
            for (index, item) in items.enumerated() {
                if index > 0 { out += "," }
                try writeCompact(item, into: &out)
            }
            out += "]"
        case let .object(object):
            out += "{"
            for (index, key) in sortedKeys(object).enumerated() {
                if index > 0 { out += "," }
                out += quote(key) + ":"
                try writeCompact(object[key] ?? .null, into: &out)
            }
            out += "}"
        default:
            try writeScalar(value, into: &out)
        }
    }

    private static func writeScalar(_ value: JSONValue, into out: inout String) throws {
        switch value {
        case .null: out += "null"
        case let .bool(flag): out += flag ? "true" : "false"
        case let .int(number): out += String(number)
        case let .uint(number): out += String(number)
        case let .double(number):
            guard number.isFinite else { throw CanonicalJSONError.nonFiniteNumber }
            if number == number.rounded(), abs(number) < 1e15 {
                out += String(Int64(number))
            } else {
                out += "\(number)"
            }
        case let .string(text): out += quote(text)
        case .array, .object: try writeCompact(value, into: &out)
        }
    }

    static func quote(_ text: String) -> String {
        var out = "\""
        for scalar in text.unicodeScalars {
            switch scalar {
            case "\"": out += "\\\""
            case "\\": out += "\\\\"
            case "\n": out += "\\n"
            case "\r": out += "\\r"
            case "\t": out += "\\t"
            default:
                if scalar.value < 0x20 {
                    let hex = String(scalar.value, radix: 16)
                    out += "\\u" + String(repeating: "0", count: 4 - hex.count) + hex
                } else {
                    out.unicodeScalars.append(scalar)
                }
            }
        }
        return out + "\""
    }
}
