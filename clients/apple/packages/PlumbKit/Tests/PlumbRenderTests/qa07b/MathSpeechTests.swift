@testable import PlumbRender
import Testing

/// ENG-10: a formula is read as words, never as backslashes.
@Suite("Math speech")
struct MathSpeechTests {
    @Test(arguments: [
        (#"\frac{a}{b}"#, "a over b"),
        (#"x^2"#, "x squared"),
        (#"x^3"#, "x cubed"),
        (#"x^{n+1}"#, "x to the power of n plus 1"),
        (#"x_i"#, "x sub i"),
        (#"\sqrt{x}"#, "square root of x"),
        (#"\sqrt[3]{x}"#, "root 3 of x"),
        (#"e^{i\pi} + 1 = 0"#, "e to the power of i pi plus 1 equals 0"),
        (#"\sum_{i=1}^{n} i"#, "sum from i equals 1 to n i"),
        (#"a \leq b"#, "a less than or equal to b"),
        (#"\alpha \cdot \beta"#, "alpha dot beta"),
        (#"\text{slew} = 3"#, "slew equals 3"),
        (#"\vec{v}"#, "vector v"),
    ])
    func readsCommonMaths(tex: String, spoken: String) {
        #expect(MathSpeech.words(for: tex) == spoken)
    }

    @Test func theLabelNamesWhatItIs() {
        #expect(MathSpeech.label(for: #"\frac{a}{b}"#) == "Equation: a over b")
    }

    @Test func nothingIsSpokenAsMarkup() {
        for tex in MathFixtures.v12 {
            let spoken = MathSpeech.words(for: tex)
            #expect(!spoken.isEmpty, "\(tex)")
            #expect(!spoken.contains("\\"), "\(tex) -> \(spoken)")
            #expect(!spoken.contains("{") && !spoken.contains("}") && !spoken.contains("^"), "\(tex) -> \(spoken)")
        }
    }

    @Test func brokenTeXStillSpeaksSomething() {
        #expect(!MathSpeech.words(for: #"\frac{a"#).isEmpty)
        #expect(MathSpeech.words(for: "") == "")
    }
}
