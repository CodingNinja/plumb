import PlumbClient
import SwiftUI

/// The Change Report sheet: what changed in one document between two versions. Facts are exact; concepts are words;
/// sections and lines say where.
struct ChangeReportView: View {
    enum Tab: String, CaseIterable, Identifiable {
        case facts, concepts, sections, lines
        var id: String { rawValue }
    }

    let model: ChangeReportModel
    /// Opens another document (a knock-on's Review); nil when the host has no reader.
    var review: ((String) -> Void)?
    let close: () -> Void
    @State private var tab: Tab = .facts

    var body: some View {
        VStack(spacing: 0) {
            header
            Divider()
            content
            Divider()
            footer
        }
        .frame(minWidth: 560, idealWidth: 640, minHeight: 440, idealHeight: 560)
        .task {
            ChangeReportCoordinator.shared.opened(model)
            model.start()
        }
        .onDisappear {
            ChangeReportCoordinator.shared.closed(model)
            model.stop()
        }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(verbatim: ChangeReportText.format("cr.heading", model.request.path)).font(.title3.weight(.semibold))
            Text(verbatim: ChangeReportText.format(
                "cr.versions", ChangeReportText.short(model.request.fromCommit), ChangeReportText.short(model.request.toCommit)
            ))
            .foregroundStyle(.secondary)
            if let headline = model.report?.headline {
                Text(verbatim: headline).font(.headline)
            }
            Picker(selection: $tab) {
                ForEach(Tab.allCases) { tab in
                    Text(ChangeReportText.resource("cr.tab.\(tab.rawValue)")).help(ChangeReportText.plain("cr.tab.\(tab.rawValue).help")).tag(tab)
                }
            } label: {
                Text(ChangeReportText.resource("cr.tabs.a11y"))
            }
            .pickerStyle(.segmented)
            .labelsHidden()
        }
        .padding(16)
    }

    @ViewBuilder private var content: some View {
        switch model.phase {
        case .loading:
            VStack(spacing: 10) {
                ProgressView()
                Text(ChangeReportText.resource("cr.loading")).foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .accessibilityElement(children: .combine)
        case .unavailable:
            message("cr.unavailable", retry: false)
        case .failed:
            message("cr.failed", retry: true)
        case .ready:
            if let report = model.report {
                switch tab {
                case .facts: FactsTab(report: report, review: review)
                case .concepts: ConceptsTab(report: report)
                case .sections: SectionsTab(report: report)
                case .lines: LinesTab(model: model)
                }
            }
        }
    }

    private func message(_ key: String, retry: Bool) -> some View {
        VStack(spacing: 10) {
            Text(ChangeReportText.resource(key)).multilineTextAlignment(.center).foregroundStyle(.secondary)
            if retry {
                Button { model.retry() } label: { Text(ChangeReportText.resource("cr.retry")) }
            }
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private var footer: some View {
        HStack {
            Button { ChangeReportCoordinator.shared.export() } label: { Text(ChangeReportText.resource("cr.export")) }
                .disabled(model.report == nil)
                .help(ChangeReportText.plain("cr.export.help"))
            Spacer()
            Button { close() } label: { Text(ChangeReportText.resource("cr.done")) }
                .keyboardShortcut(.defaultAction)
                .help(ChangeReportText.plain("cr.done.help"))
        }
        .padding(12)
    }

    // MARK: Words

    static func kindName(_ kind: ChangeConceptKind) -> String {
        switch kind {
        case .added: ChangeReportText.plain("cr.concepts.added")
        case .changed: ChangeReportText.plain("cr.concepts.changed")
        case .removed: ChangeReportText.plain("cr.concepts.removed")
        default: ChangeReportText.plain("cr.concepts.other")
        }
    }

    static func certaintyName(_ certainty: ChangeCertainty) -> String {
        switch certainty {
        case .rule: ChangeReportText.plain("cr.knock.rule")
        case .guess: ChangeReportText.plain("cr.knock.guess")
        default: ChangeReportText.plain("cr.knock.inferred")
        }
    }

    static func certaintyHelp(_ certainty: ChangeCertainty) -> String {
        switch certainty {
        case .rule: ChangeReportText.plain("cr.knock.rule.help")
        case .guess: ChangeReportText.plain("cr.knock.guess.help")
        default: ChangeReportText.plain("cr.knock.inferred.help")
        }
    }
}

private struct FactsTab: View {
    let report: ChangeReport
    let review: ((String) -> Void)?

    var body: some View {
        let f = report.facts
        List {
            Section {
                row("cr.facts.sectionsAdded", "\(f.sectionsAdded)")
                row("cr.facts.sectionsRemoved", "\(f.sectionsRemoved)")
                row("cr.facts.sectionsModified", "\(f.sectionsModified)")
                row("cr.facts.linesAdded", "\(f.linesAdded)")
                row("cr.facts.linesRemoved", "\(f.linesRemoved)")
                row("cr.facts.tasks", "\(f.tasksCompleted)")
                row("cr.facts.reworded", ChangeReportText.percent(f.rewriteRatio), help: "cr.facts.reworded.help")
            }
            if !f.claimChanges.isEmpty {
                Section {
                    ForEach(f.claimChanges, id: \.self) { claim in
                        Text(verbatim: ChangeReportText.format("cr.facts.statement", claim.key, claim.old, claim.new))
                    }
                } header: { Text(ChangeReportText.resource("cr.facts.statements")) }
            }
            links("cr.facts.linksAdded", f.linksAdded)
            links("cr.facts.linksRemoved", f.linksRemoved)
            if let knock = report.knockOn, !knock.isEmpty {
                Section {
                    ForEach(knock, id: \.self) { item in
                        HStack {
                            Text(verbatim: item.text)
                            Spacer(minLength: 8)
                            Text(verbatim: ChangeReportView.certaintyName(item.certainty)).foregroundStyle(.secondary)
                                .help(ChangeReportView.certaintyHelp(item.certainty))
                            if let docUID = item.docUID, let review {
                                Button { review(docUID) } label: { Text(ChangeReportText.resource("cr.knock.review")) }
                                    .help(ChangeReportText.plain("cr.knock.review.help"))
                            }
                        }
                        .accessibilityElement(children: .combine)
                    }
                } header: { Text(ChangeReportText.resource("cr.knock.title")) }
            }
        }
    }

    private func row(_ key: String, _ value: String, help: String? = nil) -> some View {
        HStack {
            Text(ChangeReportText.resource(key))
            Spacer()
            Text(verbatim: value).monospacedDigit().foregroundStyle(.secondary)
        }
        .help(help.map(ChangeReportText.plain) ?? "")
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder private func links(_ key: String, _ items: [String]) -> some View {
        if !items.isEmpty {
            Section {
                ForEach(items, id: \.self) { Text(verbatim: $0) }
            } header: { Text(ChangeReportText.resource(key)) }
        }
    }
}

private struct ConceptsTab: View {
    let report: ChangeReport

    var body: some View {
        let concepts = report.concepts ?? []
        if concepts.isEmpty {
            Text(ChangeReportText.resource("cr.concepts.empty"))
                .multilineTextAlignment(.center).foregroundStyle(.secondary).padding(24)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            List(Array(concepts.enumerated()), id: \.offset) { _, concept in
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: "\(ChangeReportView.kindName(concept.kind)): \(concept.text)")
                    if let section = concept.section {
                        Text(verbatim: ChangeReportText.format("cr.concepts.inSection", section)).font(.callout).foregroundStyle(.secondary)
                    }
                }
                .accessibilityElement(children: .combine)
            }
        }
    }
}

private struct SectionsTab: View {
    let report: ChangeReport

    var body: some View {
        let f = report.facts
        let touched = f.sectionsAdded + f.sectionsRemoved + f.sectionsModified
        let groups = grouped()
        if touched == 0, groups.isEmpty {
            Text(ChangeReportText.resource("cr.sections.empty"))
                .foregroundStyle(.secondary).padding(24).frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            List {
                Section {
                    Text(verbatim: ChangeReportText.format("cr.sections.added", f.sectionsAdded))
                    Text(verbatim: ChangeReportText.format("cr.sections.removed", f.sectionsRemoved))
                    Text(verbatim: ChangeReportText.format("cr.sections.modified", f.sectionsModified))
                }
                if !groups.isEmpty {
                    Section {
                        ForEach(groups, id: \.name) { group in
                            VStack(alignment: .leading, spacing: 2) {
                                Text(verbatim: group.name).fontWeight(.medium)
                                ForEach(group.items, id: \.self) { Text(verbatim: $0).foregroundStyle(.secondary) }
                            }
                            .accessibilityElement(children: .combine)
                        }
                    } header: { Text(ChangeReportText.resource("cr.sections.note")) }
                }
            }
        }
    }

    private func grouped() -> [(name: String, items: [String])] {
        let whole = ChangeReportText.plain("cr.sections.elsewhere")
        var order: [String] = []
        var map: [String: [String]] = [:]
        func add(_ section: String?, _ text: String) {
            let name = section ?? whole
            if map[name] == nil { order.append(name) }
            map[name, default: []].append(text)
        }
        for claim in report.facts.claimChanges {
            add(claim.section, ChangeReportText.format("cr.facts.statement", claim.key, claim.old, claim.new))
        }
        for concept in report.concepts ?? [] {
            add(concept.section, "\(ChangeReportView.kindName(concept.kind)): \(concept.text)")
        }
        return order.map { (name: $0, items: map[$0] ?? []) }
    }
}

private struct LinesTab: View {
    let model: ChangeReportModel

    var body: some View {
        Group {
            switch model.linesPhase {
            case .loading:
                VStack(spacing: 10) {
                    ProgressView()
                    Text(ChangeReportText.resource("cr.lines.loading")).foregroundStyle(.secondary)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            case .failed:
                VStack(spacing: 10) {
                    Text(ChangeReportText.resource("cr.failed")).foregroundStyle(.secondary)
                    Button { Task { await model.loadLines() } } label: { Text(ChangeReportText.resource("cr.retry")) }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            case .ready, .unavailable:
                let changed = model.lines.filter { $0.kind != .context }
                if changed.isEmpty {
                    Text(ChangeReportText.resource("cr.lines.empty"))
                        .foregroundStyle(.secondary).frame(maxWidth: .infinity, maxHeight: .infinity)
                } else {
                    List {
                        ForEach(Array(changed.enumerated()), id: \.offset) { _, line in row(line) }
                        if model.hasMoreLines {
                            Button { Task { await model.loadLines(more: true) } } label: {
                                Text(ChangeReportText.resource("cr.lines.more"))
                            }
                        }
                    }
                }
            }
        }
        .task { await model.loadLines() }
    }

    private func row(_ line: LineChange) -> some View {
        let added = line.kind == .added
        let word = ChangeReportText.plain(added ? "cr.lines.added" : "cr.lines.removed")
        return HStack(alignment: .firstTextBaseline, spacing: 8) {
            Image(systemName: added ? "plus" : "minus").foregroundStyle(added ? Color.green : Color.red).frame(width: 14)
            Text(verbatim: line.text).font(.body.monospaced()).textSelection(.enabled)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: "\(word): \(line.text)"))
        .help(word)
    }
}
