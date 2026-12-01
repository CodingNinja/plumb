import PlumbClient
import PlumbDesign
import SwiftUI

/// The Lock tab: the lockfile (commit, dependencies with hashes) and which entries diverged since it was written.
struct InspectorLockView: View {
    enum Phase {
        case loading
        case failed(ReaderError)
        /// Nothing was ever locked.
        case none
        case locked(InspectorLockModel)
    }

    let phase: Phase
    var verify: (() -> Void)?
    let retry: () -> Void

    var body: some View {
        switch phase {
        case .loading:
            InspectorCaption(InspectorText.string("lock.loading", "Reading the verification…"))
        case let .failed(error):
            InspectorFailure(error: error, retry: retry)
        case .none:
            InspectorEmpty(
                symbol: DS.Symbol.Validity.verified,
                title: InspectorText.string("lock.empty.title", "Not verified yet"),
                message: InspectorText.string(
                    "lock.empty.message",
                    "Verify to record which files and code this document depends on, so Plumb can tell when they change."
                ),
                action: verify.map { EmptyStateAction(InspectorText.string("lock.verify", "Verify…"), run: $0) }
            )
        case let .locked(model):
            locked(model)
        }
    }

    private func locked(_ model: InspectorLockModel) -> some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            VStack(alignment: .leading, spacing: DS.Space.xs) {
                HStack(spacing: DS.Space.xs) {
                    ValidityMark(model.validity)
                    Text(verbatim: model.header).font(Font.ds.bodyEmph).fixedSize(horizontal: false, vertical: true)
                }
                if let note = model.note {
                    Text(verbatim: note).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary).fixedSize(horizontal: false, vertical: true)
                }
                Text(verbatim: model.validityText).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).fixedSize(horizontal: false, vertical: true)
                Text(verbatim: summary(model)).font(Font.ds.caption).foregroundStyle(Color.ds.labelSecondary)
            }
            .accessibilityElement(children: .combine)
            ForEach(model.entries) { entry in entryRow(entry) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func summary(_ model: InspectorLockModel) -> String {
        let count = model.entries.count
        if model.divergedCount == 0 {
            return count == 1
                ? InspectorText.string("lock.summary.clean.one", "1 dependency, not changed")
                : InspectorText.format("lock.summary.clean", "%lld dependencies, none changed", count)
        }
        return count == 1
            ? InspectorText.string("lock.summary.diverged.one", "1 dependency, changed")
            : InspectorText.format("lock.summary.diverged", "%1$lld dependencies, %2$lld changed", count, model.divergedCount)
    }

    private func entryRow(_ entry: InspectorLockModel.Entry) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.xs) {
            if entry.diverged {
                ValidityMark(.drifted)
            } else {
                Color.clear.frame(width: 14, height: 14)
            }
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                HStack(spacing: DS.Space.xs) {
                    Text(verbatim: entry.kind).font(Font.ds.badge).foregroundStyle(Color.ds.labelTertiary)
                    Text(verbatim: entry.label).font(Font.ds.codeUI).foregroundStyle(Color.ds.labelPrimary).lineLimit(2).truncationMode(.middle)
                }
                if let detail = entry.detail {
                    Text(verbatim: detail).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary).lineLimit(1).truncationMode(.middle)
                }
                HStack(spacing: DS.Space.xs) {
                    Text(verbatim: entry.hash).font(Font.ds.captionMono).foregroundStyle(Color.ds.labelSecondary)
                    if let current = entry.currentHash {
                        Text(verbatim: "\u{2192} \(current)").font(Font.ds.captionMono).foregroundStyle(Color.ds.signalAct)
                    }
                }
            }
            Spacer(minLength: DS.Space.xs)
            DSBasisMark(entry.basis)
        }
        .padding(DS.Space.xs)
        .background(entry.diverged ? Color.ds.signalAct.opacity(0.10) : Color.clear, in: RoundedRectangle(cornerRadius: DS.Radius.xs, style: .continuous))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(entry.spoken)
    }
}
