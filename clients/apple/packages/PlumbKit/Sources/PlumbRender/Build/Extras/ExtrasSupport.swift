import Foundation
import PlumbClient
import PlumbDesign
#if os(macOS)
    import AppKit
#endif

/// The remaining block kinds of the reader as one installable piece: callouts (with their card decoration), footnote
/// definitions, `<details>` blocks and the symbol attachments they and images use. Raw HTML blocks need no builder:
/// RenderService shows them as dimmed source, which is what §10.3 asks for. The inline half (footnote markers,
/// `kbd`/`sup`/`sub`, images) is ExtrasInlineRenderer, used by these blocks' own paragraphs.
public struct ExtrasSupport: Sendable {
    public let catalog: ExtrasCatalog
    /// What nested blocks (code, tables) of a callout, footnote or details body are built with. Install the other
    /// kinds first and pass the set here; kinds without an entry show as dimmed source.
    public let nested: RenderExtensions

    public init(catalog: ExtrasCatalog = ExtrasCatalog(), nested: RenderExtensions = .core) {
        self.catalog = catalog
        self.nested = nested
    }

    public var builders: [any RenderExtension] {
        [CalloutExtension(catalog: catalog, nested: nested), FootnoteExtension(nested: nested), DetailsExtension(nested: nested)]
    }

    /// Adds the builders, the symbol providers and the card decoration to an extension set.
    public func install(into extensions: inout RenderExtensions) {
        for builder in builders {
            extensions.install(builder)
        }
        for provider in ExtrasSymbolProvider.all {
            extensions.install(provider)
        }
        #if os(macOS)
            extensions.install(CalloutDecoration(catalog: catalog))
        #endif
    }

    #if os(macOS)
        /// Connects the catalog to a reader: the decoration reads the installed document through it to tell which
        /// slice of a callout a fragment is.
        @MainActor
        public func attach(to reader: ReaderTextView) {
            catalog.setHost { [weak reader] in
                ExtrasHostSnapshot(document: reader?.document)
            }
        }
    #endif
}
