import PlumbRender
@testable import PlumbShell
import Testing

/// PlumbRender (the reader) keeps its own copies of two names that PlumbShell owns, because it cannot import PlumbShell:
/// the Findings page's name and the copy command's name. They must say the same words in both registers, so a person
/// sees one name for one thing wherever it appears.
@Suite("Reader wording matches the shell's names")
struct ReaderWordingMatchesShellTests {
    private static let pairs: [(ReaderWording, WordRegister)] = [(.technical, .technical), (.plain, .plain)]

    @Test func theFindingsPageNameIsTheSame() {
        for (reader, register) in Self.pairs {
            #expect(reader.findingsName == PageNames.string(of: .findings(nil), register: register), "\(register)")
        }
    }

    @Test func theCopyCommandNameIsTheSame() {
        for (reader, register) in Self.pairs {
            #expect(reader.copyForAI == CommandText.copyForAI(register: register), "\(register)")
        }
    }
}
