import PlumbDesign
import SwiftUI

/// The Quality tab (APP_DESIGN 4.5.23): a few honest measures of how true the documents are, read from what the app
/// already knows. There is no score: each line says what it counts and, when there is something to look at, offers to
/// show it.
struct QualityView: View {
    let context: RepositoryQualityContext
    @State private var model: QualityModel

    init(context: RepositoryQualityContext) {
        self.context = context
        _model = State(initialValue: QualityModel(backend: context.backend, scope: context.scope))
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: DS.Space.m) {
                header
                VStack(spacing: 0) {
                    ForEach(Array(QualityMeasureID.allCases.enumerated()), id: \.element) { index, id in
                        if index > 0 { Divider() }
                        QualityRow(id: id, load: model.load(id), show: { context.show($0) }, retry: { model.start() })
                    }
                }
                .padding(.horizontal, DS.Space.m)
                .background(.quaternary.opacity(0.4), in: RoundedRectangle(cornerRadius: 10))
            }
            .frame(maxWidth: 640, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: .topLeading)
        }
        .task { model.start() }
        .onDisappear { model.stop() }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            if model.isMeasuring {
                HStack(spacing: DS.Space.s) {
                    ProgressView().controlSize(.small)
                    Text(QualityText.string("quality.measuring \(model.measuredCount) \(model.total)"))
                        .font(.ds.headline)
                }
            } else {
                Text(QualityText.string("quality.ready.title")).font(.ds.headline)
            }
            Text(QualityText.string("quality.ready.detail")).font(.ds.caption).foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
    }
}

private struct QualityRow: View {
    let id: QualityMeasureID
    let load: QualityLoad
    let show: (SidebarDestination) -> Void
    let retry: () -> Void

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: DS.Space.m) {
            VStack(alignment: .leading, spacing: 2) {
                Text(QualityText.title(id)).font(.ds.body)
                Text(QualityText.help(id)).font(.ds.caption).foregroundStyle(.secondary)
            }
            Spacer(minLength: DS.Space.m)
            trailing
        }
        .padding(.vertical, DS.Space.s)
        .accessibilityElement(children: .combine)
        .help(Text(QualityText.help(id)))
    }

    @ViewBuilder private var trailing: some View {
        switch load {
        case .measuring:
            Text(QualityText.string("quality.row.measuring")).font(.ds.caption).foregroundStyle(.secondary)
        case .failed:
            HStack(spacing: DS.Space.s) {
                Text(QualityText.string("quality.row.failed")).font(.ds.caption).foregroundStyle(.secondary)
                Button(QualityText.string("quality.row.retry"), action: retry).buttonStyle(.link)
            }
        case let .value(value):
            HStack(spacing: DS.Space.s) {
                Text(QualityText.value(value)).font(.ds.body).monospacedDigit()
                if value.count > 0, let destination = id.destination {
                    Button(QualityText.action(id)) { show(destination) }
                        .buttonStyle(.link)
                        .help(Text(QualityText.action(id)))
                }
            }
        }
    }
}
