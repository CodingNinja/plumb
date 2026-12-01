import PlumbClient
import PlumbDesign
import SwiftUI

/// The Briefing: one scrolling page that reads like a briefing, not a dashboard (APP_DESIGN 4.5.2). One card may be
/// alarming (the aha card); everything else stays neutral.
struct BriefingView: View {
    let briefing: RepoBriefing
    let refresh: () -> Void

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: DS.Space.l) {
                BriefingStatusLine(briefing: briefing, refresh: refresh)
                if let aha = briefing.aha { BriefingAhaCard(aha: aha) }
                if let purpose = briefing.purpose { BriefingPurposeSection(purpose: purpose) }
                if !briefing.systems.isEmpty { BriefingSystemsSection(systems: briefing.systems) }
                if !briefing.strata.isEmpty { BriefingStrataSection(strata: briefing.strata) }
                if !briefing.readFirst.isEmpty { BriefingReadFirstSection(items: briefing.readFirst) }
                BriefingFactsSection(briefing: briefing)
                if !briefing.notes.isEmpty { BriefingNotes(notes: briefing.notes) }
            }
            .padding(.bottom, DS.Space.l)
            .frame(maxWidth: 820, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

/// A section's small heading: a plain label above its content, read as a heading by VoiceOver.
struct BriefingHeading: View {
    let title: LocalizedStringResource
    var help: LocalizedStringResource?

    var body: some View {
        Text(title)
            .font(.caption.weight(.semibold))
            .foregroundStyle(.secondary)
            .textCase(.uppercase)
            .accessibilityAddTraits(.isHeader)
            .help(help.map { Text($0) } ?? Text(verbatim: ""))
    }
}

struct BriefingStatusLine: View {
    let briefing: RepoBriefing
    let refresh: () -> Void

    var body: some View {
        HStack(spacing: DS.Space.m) {
            Text(statusText)
                .font(.callout).foregroundStyle(.secondary)
            Spacer()
            Button(action: refresh) {
                Label { Text(BriefingText.string("briefing.refresh")) } icon: { Image(systemName: "arrow.clockwise") }
            }
            .help(Text(BriefingText.string("briefing.refresh.help")))
            .keyboardShortcut("r", modifiers: [.command, .option])
        }
    }

    private var statusText: LocalizedStringResource {
        switch briefing.state {
        case .scanning: BriefingText.string("briefing.status.scanning \(briefing.docsFound)")
        case .partial: BriefingText.string("briefing.status.partial \(briefing.docsFound)")
        case .empty: BriefingText.string("briefing.status.empty")
        default: BriefingText.string("briefing.status.ready \(briefing.docsFound)")
        }
    }
}

/// The one card that may be alarming: what is most worth knowing, in a sentence, with why and a few examples.
struct BriefingAhaCard: View {
    let aha: RepoBriefingAha

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Label {
                Text(verbatim: aha.headline).font(.headline)
            } icon: {
                Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(.orange)
            }
            Text(verbatim: aha.detail).font(.body)
            ForEach(aha.examples.prefix(4), id: \.self) { example in
                Text(verbatim: example).font(.callout.monospaced()).foregroundStyle(.secondary).textSelection(.enabled)
            }
        }
        .padding(DS.Space.m)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 10))
        .accessibilityElement(children: .combine)
    }
}

struct BriefingPurposeSection: View {
    let purpose: RepoBriefingPurpose

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            BriefingHeading(title: BriefingText.string("briefing.purpose.title"))
            Text(verbatim: "“\(purpose.quote)”")
                .font(.title3).textSelection(.enabled)
            Text(BriefingText.string("briefing.purpose.source \(purpose.sourcePath)"))
                .font(.caption).foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
    }
}

struct BriefingSystemsSection: View {
    let systems: [RepoBriefingSystem]

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            BriefingHeading(
                title: BriefingText.string("briefing.systems.title"),
                help: BriefingText.string("briefing.systems.help"))
            Grid(alignment: .leading, horizontalSpacing: DS.Space.l, verticalSpacing: DS.Space.xs) {
                GridRow {
                    header("briefing.systems.col.part", help: "briefing.systems.col.part.help")
                    header("briefing.systems.col.docs", help: "briefing.systems.col.docs.help")
                    header("briefing.systems.col.code", help: "briefing.systems.col.code.help")
                    header("briefing.systems.col.truth", help: "briefing.systems.col.truth.help")
                    header("briefing.systems.col.fresh", help: "briefing.systems.col.fresh.help")
                }
                Divider().gridCellUnsizedAxes(.horizontal)
                ForEach(systems, id: \.name) { system in
                    GridRow {
                        Text(verbatim: system.name).fontWeight(.medium)
                        Text(verbatim: system.docs.formatted()).monospacedDigit()
                        Text(verbatim: system.code.formatted()).monospacedDigit()
                        if let truth = system.sourceOfTruth, !truth.isEmpty {
                            Text(verbatim: truth).font(.callout.monospaced()).lineLimit(1).truncationMode(.middle)
                                .help(Text(BriefingText.string("briefing.systems.truth.help \(truth)")))
                        } else {
                            Text(BriefingText.string("briefing.systems.none"))
                                .foregroundStyle(.secondary)
                                .help(Text(BriefingText.string("briefing.systems.none.help")))
                        }
                        Text(verbatim: system.freshness).foregroundStyle(.secondary)
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        }
    }

    private func header(_ key: String.LocalizationValue, help: String.LocalizationValue) -> some View {
        Text(BriefingText.string(key)).font(.caption).foregroundStyle(.secondary)
            .help(Text(BriefingText.string(help)))
    }
}

/// The kinds of document the repository holds, largest first, as plain rows with a proportional bar.
struct BriefingStrataSection: View {
    let strata: [RepoBriefingStratum]
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        let most = max(strata.map(\.count).max() ?? 1, 1)
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            BriefingHeading(
                title: BriefingText.string("briefing.strata.title"),
                help: BriefingText.string("briefing.strata.help"))
            ForEach(strata, id: \.intent) { stratum in
                HStack(spacing: DS.Space.m) {
                    Text(verbatim: stratum.intent).frame(width: 180, alignment: .leading)
                    GeometryReader { proxy in
                        Capsule().fill(.secondary.opacity(0.35))
                            .frame(width: max(4, proxy.size.width * CGFloat(stratum.count) / CGFloat(most)))
                    }
                    .frame(height: 6)
                    Text(verbatim: stratum.count.formatted()).monospacedDigit().foregroundStyle(.secondary)
                        .frame(width: 56, alignment: .trailing)
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(Text(BriefingText.string("briefing.strata.a11y \(stratum.intent) \(stratum.count)")))
            }
        }
    }
}

struct BriefingReadFirstSection: View {
    let items: [RepoBriefingReadFirst]

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            BriefingHeading(
                title: BriefingText.string("briefing.read.title"),
                help: BriefingText.string("briefing.read.help"))
            ForEach(Array(items.enumerated()), id: \.offset) { index, item in
                HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
                    Text(verbatim: "\(index + 1)").monospacedDigit().foregroundStyle(.secondary).frame(width: 20, alignment: .trailing)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(verbatim: item.path).font(.body.monospaced()).textSelection(.enabled)
                        Text(verbatim: item.reason).font(.callout).foregroundStyle(.secondary)
                    }
                    Spacer()
                    Text(BriefingText.string("briefing.read.minutes \(item.minutes)"))
                        .foregroundStyle(.secondary).monospacedDigit()
                        .help(Text(BriefingText.string("briefing.read.minutes.help")))
                }
                .accessibilityElement(children: .combine)
            }
        }
    }
}

/// Decisions, what is being worked on, thin spots, probably abandoned and entry points: short labelled lines.
struct BriefingFactsSection: View {
    let briefing: RepoBriefing

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.l) {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                BriefingHeading(
                    title: BriefingText.string("briefing.decisions.title"),
                    help: BriefingText.string("briefing.decisions.help"))
                if briefing.decisions.total == 0 {
                    Text(BriefingText.string("briefing.decisions.none")).foregroundStyle(.secondary)
                } else {
                    Text(BriefingText.string(
                        "briefing.decisions.line \(briefing.decisions.total) \(briefing.decisions.adrs) \(briefing.decisions.trailers) \(briefing.decisions.agentRegistered)"))
                }
            }
            if !briefing.activeWork.isEmpty {
                lines(title: "briefing.active.title", help: "briefing.active.help", lines: briefing.activeWork)
            }
            if !briefing.thinSpots.isEmpty {
                lines(title: "briefing.thin.title", help: "briefing.thin.help", lines: briefing.thinSpots)
            }
            if briefing.abandoned.count > 0 {
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    BriefingHeading(
                        title: BriefingText.string("briefing.abandoned.title"),
                        help: BriefingText.string("briefing.abandoned.help"))
                    Text(BriefingText.string("briefing.abandoned.line \(briefing.abandoned.count)"))
                    ForEach(briefing.abandoned.sample.prefix(3), id: \.self) { path in
                        Text(verbatim: path).font(.callout.monospaced()).foregroundStyle(.secondary)
                    }
                }
            }
            if !briefing.entryPoints.isEmpty {
                VStack(alignment: .leading, spacing: DS.Space.xs) {
                    BriefingHeading(
                        title: BriefingText.string("briefing.entry.title"),
                        help: BriefingText.string("briefing.entry.help"))
                    ForEach(briefing.entryPoints.prefix(6), id: \.self) { path in
                        Text(verbatim: path).font(.body.monospaced()).textSelection(.enabled)
                    }
                }
            }
        }
    }

    private func lines(title: String.LocalizationValue, help: String.LocalizationValue, lines: [RepoBriefingLine]) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            BriefingHeading(title: BriefingText.string(title), help: BriefingText.string(help))
            ForEach(Array(lines.enumerated()), id: \.offset) { _, line in
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: line.title).fontWeight(.medium)
                    Text(verbatim: line.detail).font(.callout).foregroundStyle(.secondary)
                }
                .accessibilityElement(children: .combine)
            }
        }
    }
}

/// Anything missing or uncertain, in the words the backend gave.
struct BriefingNotes: View {
    let notes: [String]

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            BriefingHeading(title: BriefingText.string("briefing.notes.title"))
            ForEach(notes, id: \.self) { note in
                Label { Text(verbatim: note) } icon: { Image(systemName: "info.circle").foregroundStyle(.secondary) }
                    .font(.callout)
            }
        }
    }
}
