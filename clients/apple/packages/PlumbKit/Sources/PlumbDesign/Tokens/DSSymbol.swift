import SwiftUI

/// SF Symbols mapping (APP_DESIGN §5.6) as named constants, so call sites never write a symbol string.
/// Names the spec marks "(verify)" were checked against the SDK (decisions/verify/V3.md): where a name is missing the
/// listed fallback is used here, so every `name` below resolves.
public protocol DSSymbolName: CaseIterable, Sendable {
    /// The SF Symbols name.
    var name: String { get }
}

public extension DSSymbolName {
    var image: Image { Image(systemName: name) }
}

public extension DS {
    enum Symbol {
        /// Names §5.6 and §18.3 (V3) mark "(verify)", each with its primary spelling and listed fallback (nil: none listed).
        /// A symbol whose primary name is missing on the SDK is spelled by its fallback in the enums below.
        public static let verified: [(primary: String, fallback: String?)] = [
            ("square.3.layers.3d", "square.stack.3d.up"),
            ("note.text", "doc.plaintext"),
            ("pencil.line", "pencil"),
            ("exclamationmark.diamond.fill", "diamond.fill"),
            ("clock.badge.exclamationmark", "clock"),
            ("exclamationmark.terminal", "terminal"),
            ("key.slash", "key"),
            ("xmark.seal", nil),
            ("text.bubble", nil),
        ]

        /// Sidebar rows and the tabs, pills and filters that sit with them (APP_DESIGN §5.6).
        public enum Sidebar: DSSymbolName {
            case today, systems, decisions, ideas, documents, agentContext, timeline, agents, findings, notYetInMain, safeToArchive, repositoryPage, qualityTab, map, sessionReview, refuted, search, settings

            public var name: String {
                switch self {
                case .today: "sun.max"
                case .systems: "cube"
                case .decisions: "signpost.right.and.left"
                case .ideas: "lightbulb"
                case .documents: "books.vertical"
                case .agentContext: "text.and.command.macwindow"
                case .timeline: "clock.arrow.circlepath"
                case .agents: "terminal"
                case .findings: "stethoscope"
                case .notYetInMain: "arrow.triangle.branch"
                case .safeToArchive: "archivebox"
                case .repositoryPage: "info.circle"
                case .qualityTab: "chart.bar.doc.horizontal"
                case .map: "point.3.connected.trianglepath.dotted"
                case .sessionReview: "text.bubble"
                case .refuted: "strikethrough"
                case .search: "magnifyingglass"
                case .settings: "gearshape"
                }
            }
        }

        /// One symbol per document intent.
        public enum Intent: DSSymbolName {
            case architecture, specification, apiReference, readme, guideSetup, testDocs, decision, investigation, research, designProposal, sessionNotes, plan, todo, changelog, meetingNotes, agentInstructions, policy, other

            public var name: String {
                switch self {
                case .architecture: "square.3.layers.3d"
                case .specification: "ruler"
                case .apiReference: "curlybraces.square"
                case .readme: "book.closed"
                case .guideSetup: "wrench.and.screwdriver"
                case .testDocs: "testtube.2"
                case .decision: "signpost.right.and.left"
                case .investigation: "flask"
                case .research: "doc.text.magnifyingglass"
                case .designProposal: "lightbulb"
                case .sessionNotes: "note.text"
                case .plan: "list.bullet.clipboard"
                case .todo: "checklist"
                case .changelog: "scroll"
                case .meetingNotes: "person.2"
                case .agentInstructions: "text.and.command.macwindow"
                case .policy: "checkmark.shield"
                case .other: "doc.text"
                }
            }
        }

        /// One symbol per finding kind. The broken-link symbol is custom: see `Custom.linkBroken`.
        public enum Finding: DSSymbolName {
            case brokenAnchor, missingFile, missingSymbol, referencedSourceChanged, duplicate, orphan, island, contradiction, planCompleted, coverageGap, agentChangedCodeNotDocs, unverifiedClaim, evidenceLost, reProposedRejectedIdea, renamedWithStaleLinks, commandMismatch, secretInDoc, certaintyEscalation

            public var name: String {
                switch self {
                case .brokenAnchor: "number"
                case .missingFile: "questionmark.folder"
                case .missingSymbol: "function"
                case .referencedSourceChanged: "clock.badge.exclamationmark"
                case .duplicate: "doc.on.doc"
                case .orphan: "circle.dashed"
                case .island: "circle.grid.cross"
                case .contradiction: "exclamationmark.arrow.triangle.2.circlepath"
                case .planCompleted: "checklist.checked"
                case .coverageGap: "rectangle.dashed"
                case .agentChangedCodeNotDocs: "terminal"
                case .unverifiedClaim: "text.quote"
                case .evidenceLost: "xmark.seal"
                case .reProposedRejectedIdea: "arrow.uturn.backward.circle"
                case .renamedWithStaleLinks: "arrow.left.arrow.right"
                case .commandMismatch: "terminal"  // V3: primary name missing on this SDK, fallback used
                case .secretInDoc: "key.slash"
                case .certaintyEscalation: "arrow.up.forward.circle"
                }
            }
        }

        /// Lifecycle of a finding.
        public enum FindingState: DSSymbolName {
            case confirmed, suspected, historical, intentional, dismissed, verified, resolved

            public var name: String {
                switch self {
                case .confirmed: "exclamationmark.circle.fill"
                case .suspected: "exclamationmark.circle"
                case .historical: "clock.arrow.circlepath"
                case .intentional: "hand.raised"
                case .dismissed: "eye.slash"
                case .verified: "checkmark.seal.fill"
                case .resolved: "checkmark.circle"
                }
            }
        }

        /// Document lifecycle.
        public enum Lifecycle: DSSymbolName {
            case draft, active, needsReview, completed, superseded, archived, historical

            public var name: String {
                switch self {
                case .draft: "pencil.line"
                case .active: "checkmark.circle"
                case .needsReview: "eyeglasses"
                case .completed: "checkmark.circle.fill"
                case .superseded: "arrow.turn.up.right"
                case .archived: "archivebox"
                case .historical: "clock.arrow.circlepath"
                }
            }
        }

        /// Ideas and decisions.
        public enum IdeaDecision: DSSymbolName {
            case proposedIdea, proposedDecision, deferred, rejected, abandoned, implemented, accepted, reasoningInvalidated, openQuestion

            public var name: String {
                switch self {
                case .proposedIdea: "lightbulb"
                case .proposedDecision: "pencil.and.outline"
                case .deferred: "pause.circle"
                case .rejected: "xmark.circle"
                case .abandoned: "moon.zzz"
                case .implemented: "hammer"
                case .accepted: "checkmark.circle.fill"
                case .reasoningInvalidated: "exclamationmark.triangle"
                case .openQuestion: "questionmark.circle"
                }
            }
        }

        /// Where a fact came from.
        public enum Provenance: DSSymbolName {
            case commit, branch, worktree, merged, human, agent, aiHypothesis, evidence, sourceFile, claim, iPhone, iPad, mac

            public var name: String {
                switch self {
                case .commit: "smallcircle.filled.circle"
                case .branch: "arrow.triangle.branch"
                case .worktree: "square.split.2x1"
                case .merged: "arrow.triangle.merge"
                case .human: "person.crop.circle"
                case .agent: "terminal"
                case .aiHypothesis: "sparkles"
                case .evidence: "paperclip"
                case .sourceFile: "doc.plaintext"
                case .claim: "text.quote"
                case .iPhone: "iphone"
                case .iPad: "ipad"
                case .mac: "laptopcomputer"
                }
            }
        }

        /// Shape is severity (§5.4.4).
        public enum Severity: DSSymbolName {
            case critical, high, medium, low, info

            public var name: String {
                switch self {
                case .critical: "exclamationmark.octagon.fill"
                case .high: "exclamationmark.triangle.fill"
                case .medium: "diamond.fill"  // V3: primary name missing on this SDK, fallback used
                case .low: "exclamationmark.circle.fill"
                case .info: "info.circle"
                }
            }
        }

        /// Verification seals (§5.4.5).
        public enum Validity: DSSymbolName {
            case verified, drifted, evidenceBroken, suspected

            public var name: String {
                switch self {
                case .verified: "checkmark.seal.fill"
                case .drifted: "checkmark.seal"
                case .evidenceBroken: "xmark.seal"
                case .suspected: "seal"
                }
            }
        }

        /// Authority badges (§5.4.6).
        public enum Authority: DSSymbolName {
            case sourceOfTruth, proposal, workingNotes, historical, superseded, contested

            public var name: String {
                switch self {
                case .sourceOfTruth: "building.columns.fill"
                case .proposal: "pencil.and.outline"
                case .workingNotes: "note.text"
                case .historical: "clock.arrow.circlepath"
                case .superseded: "arrow.turn.up.right"
                case .contested: "exclamationmark.arrow.triangle.2.circlepath"
                }
            }
        }

        /// Freshness dot glyphs (§5.4.3); the stale ring and its notch are drawn, not a symbol.
        public enum Freshness: DSSymbolName {
            case fresh, drifting, stale, unknown, exempt

            public var name: String {
                switch self {
                case .fresh: "circle.fill"
                case .drifting: "circle.lefthalf.filled"
                case .stale: "circle"
                case .unknown: "circle.dashed"
                case .exempt: "clock.arrow.circlepath"
                }
            }
        }

        /// Custom template symbols exported from the SF Symbols app (not in the system set).
        public enum Custom: String, CaseIterable, Sendable {
            case linkBroken = "ds.link.broken"
            case plumbBob = "plumb.bob"
            case plumbBobTilted = "plumb.bob.tilted"
            case plumbBobTiltedDot = "plumb.bob.tilted.dot"
            case plumbBobPaused = "plumb.bob.paused"
            case plumbBrand = "plumb.brand"
        }
    }
}
