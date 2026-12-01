import PlumbClient
import SwiftUI

/// One agent session's receipt in plain words: how Plumb knows the session happened, what it read, which documents it
/// created, changed or deleted, which it left out of date, the documents check, and what Plumb could not verify.
/// Used on Today and the Agents page. Every mark has text beside it and a tooltip, so VoiceOver reads the same words.
struct ReceiptCard: View {
    let receipt: AgentSessionReceipt
    private let listLimit = 5

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                Text(AgentSessionReceiptWords.headline(receipt)).font(.headline)
                detection
            }
            ForEach(lines, id: \.self) { line in
                Text(line).font(.subheadline).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            }
            docs
            findings
            consulted
            submissions
            gate
            couldNotVerify
        }
        .accessibilityElement(children: .combine)
    }

    private var lines: [String] {
        [AgentSessionReceiptWords.outOfDate(receipt), AgentSessionReceiptWords.tools(receipt), AgentSessionReceiptWords.gitCheck(receipt)]
            .compactMap { $0 }
    }

    // MARK: Detection

    @ViewBuilder private var detection: some View {
        if let kind = receipt.detection, let help = AgentSessionsText.detectionHelp(receipt) {
            HStack(spacing: 4) {
                Text(verbatim: AgentSessionsText.detectionLabel(kind))
                if let sure = AgentSessionsText.confidence(receipt) {
                    Text(verbatim: "· \(sure)").help(Text(verbatim: AgentSessionsText.confidenceHelp))
                }
            }
            .font(.caption).foregroundStyle(.secondary)
            .padding(.horizontal, 6).padding(.vertical, 1)
            .background(.quaternary, in: Capsule())
            .help(Text(verbatim: help))
            .accessibilityHint(Text(verbatim: help))
        }
    }

    // MARK: Documents

    @ViewBuilder private var docs: some View {
        let created = receipt.docsCreated ?? [], updated = receipt.docsUpdated ?? [], deleted = receipt.docsDeleted ?? []
        if receipt.detection != nil {
            if created.isEmpty && updated.isEmpty && deleted.isEmpty {
                Text(verbatim: AgentSessionsText.noDocChanges).font(.subheadline).foregroundStyle(.secondary)
            }
            pathList(AgentSessionsText.created(created.count), created)
            pathList(AgentSessionsText.updated(updated.count), updated)
            pathList(AgentSessionsText.deleted(deleted.count), deleted)
            if let artifacts = receipt.artifacts, !artifacts.isEmpty {
                pathList(AgentSessionsText.artifacts(artifacts.count), artifacts, help: AgentSessionsText.artifactsHelp)
            }
        }
    }

    @ViewBuilder private func pathList(_ title: String, _ paths: [String], help: String? = nil) -> some View {
        if !paths.isEmpty {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: title).font(.subheadline.weight(.medium))
                ForEach(paths.prefix(listLimit), id: \.self) { path in
                    Text(verbatim: path).font(.caption).foregroundStyle(.secondary).lineLimit(1).truncationMode(.middle)
                }
                if paths.count > listLimit {
                    Text(verbatim: AgentSessionsText.moreItems(paths.count - listLimit)).font(.caption).foregroundStyle(.secondary)
                }
            }
            .help(Text(verbatim: help ?? title))
        }
    }

    @ViewBuilder private var findings: some View {
        if let read = receipt.docsReadWithFindings, !read.isEmpty {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: AgentSessionsText.readWithFindings(read.count)).font(.subheadline.weight(.medium))
                ForEach(read.prefix(listLimit), id: \.path) { item in
                    Text(verbatim: AgentSessionsText.findingsOn(item.path, Int(item.openFindings)))
                        .font(.caption).foregroundStyle(.secondary).lineLimit(1).truncationMode(.middle)
                }
                if read.count > listLimit {
                    Text(verbatim: AgentSessionsText.moreItems(read.count - listLimit)).font(.caption).foregroundStyle(.secondary)
                }
            }
        }
    }

    @ViewBuilder private var consulted: some View {
        if let yes = receipt.consultedContext, !receipt.live {
            Label {
                Text(verbatim: AgentSessionsText.consulted(yes))
            } icon: {
                Image(systemName: yes ? "checkmark.circle" : "exclamationmark.circle")
            }
            .font(.subheadline).foregroundStyle(.secondary)
            .help(Text(verbatim: AgentSessionsText.consultedHelp(yes)))
        }
    }

    @ViewBuilder private var submissions: some View {
        if let subs = receipt.submissions, !subs.isEmpty {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: AgentSessionsText.submissions(subs.count)).font(.subheadline.weight(.medium))
                ForEach(subs.prefix(listLimit), id: \.proposalID) { sub in
                    Text(verbatim: sub.title).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                }
            }
        }
    }

    // MARK: The gate and what could not be verified

    @ViewBuilder private var gate: some View {
        if let gate = receipt.gate, !receipt.live {
            VStack(alignment: .leading, spacing: 2) {
                Label { Text(verbatim: AgentSessionsText.gateTitle(gate)) } icon: { Image(systemName: AgentSessionsText.gateSymbol(gate)) }
                    .font(.subheadline.weight(.medium))
                    .help(Text(verbatim: AgentSessionsText.gateHelp(gate)))
                if !gate.message.isEmpty {
                    Text(verbatim: gate.message).font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }
                ForEach(gate.docs.prefix(listLimit), id: \.path) { doc in
                    Text(verbatim: "\(doc.path): \(doc.reason)").font(.caption).foregroundStyle(.secondary).lineLimit(2)
                }
            }
            .accessibilityElement(children: .combine)
            .accessibilityHint(Text(verbatim: AgentSessionsText.gateHelp(gate)))
        }
    }

    @ViewBuilder private var couldNotVerify: some View {
        if let items = receipt.couldNotVerify, !items.isEmpty {
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: AgentSessionsText.couldNotVerifyHeader).font(.subheadline.weight(.medium))
                    .help(Text(verbatim: AgentSessionsText.couldNotVerifyHelp))
                ForEach(items.prefix(listLimit), id: \.self) { item in
                    Text(verbatim: item).font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }
                if items.count > listLimit {
                    Text(verbatim: AgentSessionsText.moreItems(items.count - listLimit)).font(.caption).foregroundStyle(.secondary)
                }
            }
        }
    }
}
