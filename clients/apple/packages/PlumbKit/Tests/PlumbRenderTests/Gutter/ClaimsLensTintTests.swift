import AppKit
import Foundation
import PlumbDesign
@testable import PlumbRender
import Testing

/// The Claims lens tint resolves for the appearance it is drawn in, whatever the system appearance is
/// (lead-27: a tint resolved once against the system appearance made dark snapshots depend on the time of day).
@MainActor
@Suite("Claims lens tint")
struct ClaimsLensTintTests {
    private func rgba(_ color: NSColor, in name: NSAppearance.Name) -> [CGFloat] {
        var out: [CGFloat] = []
        NSAppearance(named: name)!.performAsCurrentDrawingAppearance {
            let c = color.usingColorSpace(.sRGB)!
            out = [c.redComponent, c.greenComponent, c.blueComponent, c.alphaComponent]
        }
        return out
    }

    @Test(arguments: [DSClaimState.supported, .contradicted, .aiUnchecked])
    func followsTheDrawingAppearance(_ state: DSClaimState) {
        let tint = ClaimsLensStyle.tint(state)
        let signal = ClaimsLensStyle.color(state)
        for name in [NSAppearance.Name.aqua, .darkAqua] {
            let got = rgba(tint, in: name)
            let want = rgba(signal, in: name)
            #expect(abs(got[0] - want[0]) < 0.002 && abs(got[1] - want[1]) < 0.002 && abs(got[2] - want[2]) < 0.002,
                    "\(state) in \(name.rawValue): tint \(got) is not the signal colour \(want)")
            #expect(abs(got[3] - ClaimsLensStyle.tintAlpha) < 0.002)
        }
        #expect(rgba(tint, in: .aqua) != rgba(tint, in: .darkAqua), "light and dark tints must differ")
    }
}
