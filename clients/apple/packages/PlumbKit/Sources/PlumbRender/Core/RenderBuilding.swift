import PlumbClient

/// What builds RenderDocuments from documents.render pages (APP_DESIGN §8.5: RenderService is an actor that produces
/// a Sendable RenderDocument; the main actor only installs it). PlumbRender's RenderService conforms; unit tests of
/// the session inject a pass-through.
public protocol RenderBuilding: Sendable {
    /// Builds a document from its first page.
    func build(firstPage page: RenderPage, context: RenderContext, extensions: RenderExtensions) async throws -> RenderDocument
    /// Builds the next page (fetched with `document.nextCursor`) and returns the document with it appended.
    func append(_ page: RenderPage, to document: RenderDocument, context: RenderContext, extensions: RenderExtensions) async throws -> RenderDocument
}
