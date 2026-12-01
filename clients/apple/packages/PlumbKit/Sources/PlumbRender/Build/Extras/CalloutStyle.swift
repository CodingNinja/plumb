import Foundation
import PlumbClient
import PlumbDesign

/// How one callout looks (APP_DESIGN §5.3.2, §5.6): its glyph, its tint and its default title. The render tree
/// classifies the callout (`callout_kind`, the type as written in `raw_type`); this only maps that to drawing. Obsidian
/// types the tree reports as `other` borrow the look of the closest GitHub type (info and todo read as a note, success as
/// a tip, question and help as important, failure, danger and bug as caution), so no type is left without a glyph.
public struct CalloutStyle: Sendable, Hashable {
    /// The design-system tint of the callout.
    public enum Tint: String, Sendable, Hashable, CaseIterable {
        case reference
        case guide
        case decision
        case watch
        case urgent

        public var color: DSPlatformColor {
            let colors = DSPlatformColor.ds
            switch self {
            case .reference: return colors.intentReference
            case .guide: return colors.intentGuide
            case .decision: return colors.intentDecision
            case .watch: return colors.signalWatch
            case .urgent: return colors.signalUrgent
            }
        }
    }

    /// The GitHub type the look is borrowed from.
    public enum Family: String, Sendable, Hashable, CaseIterable {
        case note
        case tip
        case important
        case warning
        case caution
    }

    public var family: Family
    /// The type as written in the source (NOTE, tip, faq).
    public var rawType: String

    public init(family: Family, rawType: String) {
        self.family = family
        self.rawType = rawType
    }

    public init(_ callout: RenderCallout) {
        self.init(family: Self.family(kind: callout.calloutKind, rawType: callout.rawType), rawType: callout.rawType)
    }

    /// SF Symbols names of the callout glyphs (APP_DESIGN §5.3.2). They belong in DS.Symbol (PlumbDesign is outside
    /// this task's scope; handoffs/m6b-15.md lists the move).
    public var symbolName: String {
        switch family {
        case .note: "info.circle.fill"
        case .tip: "lightbulb.fill"
        case .important: "exclamationmark.bubble.fill"
        case .warning: "exclamationmark.triangle.fill"
        case .caution: "exclamationmark.octagon.fill"
        }
    }

    public var tint: Tint {
        switch family {
        case .note: .reference
        case .tip: .guide
        case .important: .decision
        case .warning: .watch
        case .caution: .urgent
        }
    }

    /// The title shown when the source gives none: the family's name for the five GitHub types, the type as written
    /// (first letter capitalised) for an Obsidian type with no title.
    public var defaultTitle: String {
        let lowered = rawType.lowercased()
        switch lowered {
        case "note": return String(localized: "callout.note", table: "Extras", bundle: .module)
        case "tip": return String(localized: "callout.tip", table: "Extras", bundle: .module)
        case "important": return String(localized: "callout.important", table: "Extras", bundle: .module)
        case "warning": return String(localized: "callout.warning", table: "Extras", bundle: .module)
        case "caution": return String(localized: "callout.caution", table: "Extras", bundle: .module)
        default:
            guard let first = rawType.first else { return String(localized: "callout.note", table: "Extras", bundle: .module) }
            return String(first).capitalized + rawType.dropFirst()
        }
    }

    /// VoiceOver label of the glyph.
    public var glyphLabel: String {
        switch family {
        case .note: String(localized: "callout.glyph.note", table: "Extras", bundle: .module)
        case .tip: String(localized: "callout.glyph.tip", table: "Extras", bundle: .module)
        case .important: String(localized: "callout.glyph.important", table: "Extras", bundle: .module)
        case .warning: String(localized: "callout.glyph.warning", table: "Extras", bundle: .module)
        case .caution: String(localized: "callout.glyph.caution", table: "Extras", bundle: .module)
        }
    }

    static func family(kind: CalloutKind, rawType: String) -> Family {
        switch kind {
        case .note: return .note
        case .tip: return .tip
        case .important: return .important
        case .warning: return .warning
        case .caution: return .caution
        default: return obsidianFamily(rawType.lowercased())
        }
    }

    private static func obsidianFamily(_ type: String) -> Family {
        switch type {
        case "tip", "hint", "success", "check", "done": .tip
        case "important", "question", "help", "faq": .important
        case "warning", "attention": .warning
        case "caution", "failure", "fail", "missing", "danger", "error", "bug": .caution
        default: .note
        }
    }
}
