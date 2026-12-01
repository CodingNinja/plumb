import AppKit
import Foundation
import PlumbClient
import PlumbDesign
@testable import PlumbRender
import Testing

/// Builds running side by side on the cooperative pool, the way RenderService builds pages off the main actor and
/// swift test runs suites in parallel (decisions/lead-29-render-style-sheet-race.md). Before lead-29 every sheet
/// made and freed its own fonts; AppKit's typeface cache then raced a font's release on one thread against a lookup
/// on another, `NSFont.systemFont(ofSize:weight:)` returned nil, and the nil crashed the process (SIGSEGV) in
/// AttributeContainer's cast.
@Suite("Render builds under concurrency")
struct RenderConcurrencyStressTests {
    /// Every base size and both styles: the most distinct fonts the reader can ask for.
    private static let contexts: [RenderContext] = RenderContext.Style.allCases.flatMap { style in
        stride(from: RenderContext.baseSizes.lowerBound, through: RenderContext.baseSizes.upperBound, by: 1).map {
            RenderContext(baseSize: $0, style: style)
        }
    }

    /// A platform font that is really there. The SDK declares the factory results non-null, so a nil from AppKit
    /// is only visible through its bits.
    private static func isReal(_ font: DSPlatformFont) -> Bool {
        unsafeBitCast(font, to: DSPlatformFont?.self) != nil
    }

    /// The emphasis variants a run can ask for: plain, italic, strong, inline code.
    private static let variants: [(italic: Bool, strong: Bool, code: Bool)] = [(false, false, false), (true, false, false), (false, true, false), (false, false, true)]

    @Test func sheetFontsAreNeverNilWhileSheetsComeAndGoOnManyThreads() async {
        let elements = DSReaderElement.allCases
        let missing = await withTaskGroup(of: Int.self) { group in
            for worker in 0 ..< 48 {
                group.addTask {
                    var missing = 0
                    for pass in 0 ..< 400 {
                        // A short-lived sheet asking for one font, so the last font of a typeface is often released
                        // on one thread while another thread asks for the same typeface.
                        autoreleasepool {
                            let pick = pass &* 7 &+ worker
                            let sheet = RenderStyleSheet(context: Self.contexts[pick % Self.contexts.count])
                            let variant = Self.variants[(pick / 3) % Self.variants.count]
                            let element = elements[(pick / 5) % elements.count]
                            if !Self.isReal(sheet.font(element, italic: variant.italic, strong: variant.strong, code: variant.code)) {
                                missing += 1
                            }
                        }
                    }
                    return missing
                }
            }
            return await group.reduce(0, +)
        }
        #expect(missing == 0, "AppKit handed back \(missing) nil fonts")
    }

    @Test func manyConcurrentBuildsOfCodeBlocksMatchASerialBuild() async throws {
        let support = CodeBlockSupport()
        var extensions = RenderExtensions.core
        support.install(into: &extensions)
        let made = CodeFixtures.page(CodeFixtures.swift, intro: "Before the *code*, with **strong** text.", outro: "After the `code`.")
        let page = made.page
        let codeID = made.codeID
        let installed = extensions
        // Only plain values of the serial build are kept: holding its document would keep its fonts alive.
        let (expectedString, expectedSize) = try await Self.reference(page: page, codeID: codeID, extensions: installed)

        // Each task builds, checks and drops its documents, so fonts are released while other builds make theirs.
        let wrong = try await withThrowingTaskGroup(of: Int.self) { group in
            for worker in 0 ..< 16 {
                group.addTask {
                    var wrong = 0
                    for pass in 0 ..< 24 {
                        let context = Self.contexts[(worker &* 5 &+ pass) % Self.contexts.count]
                        let document = try await RenderService().build(firstPage: page, context: context, extensions: installed)
                        let text = try BuiltText(#require(document.block(id: codeID)))
                        let font = text.font(at: "func trim")
                        let sizeMatches = context != .standard || font?.pointSize == expectedSize
                        if text.string != expectedString || font?.isMonospaced != true || !sizeMatches {
                            wrong += 1
                        }
                    }
                    return wrong
                }
            }
            return try await group.reduce(0, +)
        }
        #expect(wrong == 0, "\(wrong) of 384 concurrent builds differ from the serial build")
    }

    private static func reference(page: RenderPage, codeID: String, extensions: RenderExtensions) async throws -> (String, CGFloat) {
        let document = try await RenderService().build(firstPage: page, context: .standard, extensions: extensions)
        let text = try BuiltText(#require(document.block(id: codeID)))
        return try (text.string, #require(text.font(at: "func trim")).pointSize)
    }
}
