import CoreGraphics
import Foundation

/// Reads a PDF's structure with CGPDF: what a page's resources hold. Used to prove the diagram is vector.
enum PDFInspection {
    /// The `Subtype` of every XObject reachable from page 1's resources (`Image`, `Form`), following Form XObjects.
    static func xObjectSubtypes(of pdf: Data) -> [String] {
        guard let provider = CGDataProvider(data: pdf as CFData), let document = CGPDFDocument(provider),
              let page = document.page(at: 1), let dictionary = page.dictionary
        else { return [] }
        return subtypes(inResourcesOf: dictionary, depth: 0)
    }

    private static func subtypes(inResourcesOf owner: CGPDFDictionaryRef, depth: Int) -> [String] {
        var resources: CGPDFDictionaryRef?
        var xobjects: CGPDFDictionaryRef?
        guard depth < 8, CGPDFDictionaryGetDictionary(owner, "Resources", &resources), let resources,
              CGPDFDictionaryGetDictionary(resources, "XObject", &xobjects), let xobjects
        else { return [] }
        var found: [String] = []
        CGPDFDictionaryApplyBlock(xobjects, { _, object, _ in
            var stream: CGPDFStreamRef?
            guard CGPDFObjectGetValue(object, .stream, &stream), let stream, let dictionary = CGPDFStreamGetDictionary(stream) else { return true }
            var name: UnsafePointer<CChar>?
            if CGPDFDictionaryGetName(dictionary, "Subtype", &name), let name {
                found.append(String(cString: name))
            }
            found += subtypes(inResourcesOf: dictionary, depth: depth + 1)
            return true
        }, nil)
        return found
    }
}
