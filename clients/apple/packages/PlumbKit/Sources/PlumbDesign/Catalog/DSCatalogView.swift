import SwiftUI

/// The debug design-system catalog window: every colour token, the type scale, the spacing set, and every component
/// (atoms, composites, panels) in all its variants, fed from `DSPreviewValues`.
/// Hosted by the Mac app in Debug builds only.
public struct DSCatalogView: View {
    public init() {}

    public var body: some View {
        ScrollView { DSCatalogContent() }
            .background(Color.ds.bgContent)
    }
}

/// The catalog's content without the scroll view, so a snapshot can lay all of it out at once.
struct DSCatalogContent: View {

    private let swatches: [(name: String, color: Color)] = [
        ("bg.window", .ds.bgWindow), ("bg.content", .ds.bgContent), ("bg.reader", .ds.bgReader), ("bg.raised", .ds.bgRaised),
        ("bg.sunken", .ds.bgSunken), ("label.primary", .ds.labelPrimary), ("label.secondary", .ds.labelSecondary),
        ("label.tertiary", .ds.labelTertiary), ("separator.strong", .ds.separatorStrong), ("accent", .ds.accent),
        ("signal.ok", .ds.signalOk), ("signal.watch", .ds.signalWatch), ("signal.act", .ds.signalAct),
        ("signal.urgent", .ds.signalUrgent), ("signal.low", .ds.signalLow), ("hypothesis", .ds.hypothesis),
    ]

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xl) {
            Text("Design system").font(.ds.pageTitle)
            section("Colour") {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 150), spacing: DS.Space.m)], alignment: .leading, spacing: DS.Space.m) {
                    ForEach(swatches, id: \.name) { swatch in
                        HStack(spacing: DS.Space.s) {
                            RoundedRectangle(cornerRadius: DS.Radius.s).fill(swatch.color)
                                .frame(width: 28, height: 28)
                                .overlay { RoundedRectangle(cornerRadius: DS.Radius.s).stroke(Color.ds.separator, lineWidth: DS.Metric.hairline) }
                            Text(swatch.name).font(.ds.captionMono).foregroundStyle(Color.ds.labelSecondary)
                        }
                    }
                }
            }
            section("Type") {
                VStack(alignment: .leading, spacing: DS.Space.s) {
                    Text("Page title").font(.ds.pageTitle)
                    Text("Section title").font(.ds.title1)
                    Text("Card title").font(.ds.cardTitleSerif)
                    Text("Body text and row titles").font(.ds.body)
                    Text("Caption 1,234 items").font(.ds.caption).monospacedDigit()
                    Text("docs/architecture.md").font(.ds.captionMono)
                }
            }
            section("Spacing") {
                HStack(alignment: .bottom, spacing: DS.Space.m) {
                    ForEach(
                        [
                            DS.Space.xxs,
                            DS.Space.xs,
                            DS.Space.xsPlus,
                            DS.Space.s,
                            DS.Space.m,
                            DS.Space.l,
                            DS.Space.lPlus,
                            DS.Space.xl,
                            DS.Space.xxl,
                            DS.Space.xxxl
                        ],
                        id: \.self
                    ) { value in
                        VStack(spacing: DS.Space.xs) {
                            Rectangle().fill(Color.ds.accent).frame(width: value, height: value)
                            Text("\(Int(value))").font(.ds.caption).monospacedDigit()
                        }
                    }
                }
            }
            DSCatalogAtoms()
            DSCatalogComposites()
            DSCatalogPanels()
        }
        .padding(DS.Space.xl)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func section(_ title: LocalizedStringKey, @ViewBuilder content: () -> some View) -> some View {
        DSCatalogSection(title, content: content)
    }
}

/// A titled block of the catalog.
struct DSCatalogSection<Content: View>: View {
    let title: LocalizedStringKey
    let content: Content

    init(_ title: LocalizedStringKey, @ViewBuilder content: () -> Content) {
        self.title = title
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.m) {
            Text(title).font(.ds.sectionLabel).foregroundStyle(Color.ds.labelTertiary)
            content
        }
    }
}

/// A small caption over a row of variants.
struct DSCatalogRow<Content: View>: View {
    let caption: String
    let content: Content

    init(_ caption: String, @ViewBuilder content: () -> Content) {
        self.caption = caption
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xs) {
            Text(verbatim: caption).font(.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            content
        }
    }
}
