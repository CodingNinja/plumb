import SwiftUI
import Testing
@testable import PlumbDesign

@Suite("Typography")
struct TypographyTests {
    private func approx(_ a: CGFloat, _ b: CGFloat) -> Bool { abs(a - b) < 0.001 }

    @Test func everyUIStyleHasItsTableLineHeightAndTracking() {
        let expected: [(DSTextStyle, CGFloat, CGFloat, CGFloat?)] = [
            (.pageTitle, 28, 34, nil), (.title1, 20, 25, nil), (.title2, 15, 20, nil), (.cardTitleSerif, 15, 20, nil),
            (.title3, 13, 17, nil), (.body, 13, 17, nil), (.bodyEmph, 13, 17, nil), (.callout, 12, 16, nil),
            (.caption, 11, 14, nil), (.captionMono, 11, 14, 0), (.sectionLabel, 11, 14, nil), (.badge, 11, 14, 0.2), // qa-05 DS-06: 11 pt floor
            (.metric, 22, 26, -0.2), (.codeUI, 12, 16, 0), (.headline, 20, 26, nil),
        ]
        #expect(expected.count == DSTextStyle.allCases.count)
        for (style, size, line, tracking) in expected {
            #expect(style.pointSize == size)
            #expect(style.lineHeight == line)
            #expect(style.tracking == tracking)
            #expect(style.lineSpacing >= 0)
        }
        #expect(DSTextStyle.metric.usesMonospacedDigits)
    }

    @Test func readerTablesAtBase15() {
        let t = DSReaderTypography(baseSize: 15)
        let rows: [(DSReaderElement, CGFloat, CGFloat, CGFloat, CGFloat)] = [
            (.body, 15, 24, 0, 14), (.h1, 30, 36, 0, 0), (.h2, 21, 28, 36, 10), (.h3, 17, 24, 28, 8),
            (.h4, 15, 22, 22, 6), (.h5, 13, 18, 18, 4), (.h6, 13, 18, 18, 4), (.codeBlock, 13, 20, 0, 14),
            (.tableCell, 13, 18, 0, 0), (.footnoteBlock, 13, 19, 0, 4), (.horizontalRule, 15, 24, 32, 32),
        ]
        for (element, size, line, before, after) in rows {
            let spec = t.spec(element)
            #expect(approx(spec.size, size), "\(element) size")
            #expect(approx(spec.lineHeight, line), "\(element) line")
            #expect(approx(spec.spaceBefore, before), "\(element) before")
            #expect(approx(spec.spaceAfter, after), "\(element) after")
        }
        #expect(approx(t.spec(.inlineCode).size, 15 * 0.88))
        #expect(approx(t.spec(.footnoteMarker).size, 15 * 0.7))
        #expect(approx(t.spec(.math).size, 15 * 1.05))
        #expect(t.spec(.h1).design == .serif)
        #expect(t.spec(.h2).design == .sans)
        #expect(t.spec(.h5).secondary)
        #expect(t.measure == 560)
        #expect(t.wideMeasure == 840)
        #expect(t.listIndentPerLevel == 22)
        #expect(t.tightItemSpacing == 4)
        #expect(t.looseItemSpacing == 10)
        #expect(DSReaderTypography.listMarkers == ["\u{2022}", "\u{25E6}", "\u{25AA}"])
    }

    @Test func everythingScalesProportionallyAt13And21() {
        for base: CGFloat in [13, 21] {
            let t = DSReaderTypography(baseSize: base)
            let r = base / 15
            #expect(approx(t.spec(.body).size, 15 * r))
            #expect(approx(t.spec(.body).lineHeight, 24 * r))
            #expect(approx(t.spec(.h2).spaceBefore, 36 * r))
            #expect(approx(t.spec(.codeBlock).lineHeight, 20 * r))
            #expect(approx(t.measure, 560 * r))
            #expect(approx(t.listIndentPerLevel, 22 * r))
            #expect(approx(t.spec(.horizontalRule).spaceAfter, 32 * r))
        }
        #expect(DSReaderTypography(baseSize: 8).baseSize == 13)
        #expect(DSReaderTypography(baseSize: 40).baseSize == 21)
    }

    @Test func editorialSwitchesBodyHeadingsAndQuotes() {
        let tech = DSReaderTypography(baseSize: 15, style: .technical)
        let ed = DSReaderTypography(baseSize: 15, style: .editorial)
        #expect(ed.spec(.body).design == .serif)
        #expect(approx(ed.spec(.body).size, 16))
        #expect(approx(ed.spec(.body).lineHeight, 26))
        for h in [DSReaderElement.h2, .h3, .h4] {
            #expect(ed.spec(h).design == .serif)
            #expect(ed.spec(h).weight == .semibold)
            #expect(tech.spec(h).design == .sans)
        }
        #expect(ed.spec(.blockQuote).italic)
        #expect(!tech.spec(.blockQuote).italic)
        #expect(tech.spec(.body).design == .sans)
    }

    @Test func paragraphStylesCarryLineHeightSpacingAndNoHyphenation() {
        let t = DSReaderTypography(baseSize: 15)
        let body = t.paragraphStyle(.body)
        #expect(body.minimumLineHeight == 24)
        #expect(body.maximumLineHeight == 24)
        #expect(body.paragraphSpacing == 14)
        #expect(body.hyphenationFactor == 0)
        let h2 = t.paragraphStyle(.h2)
        #expect(h2.paragraphSpacingBefore == 36)
        #expect(h2.paragraphSpacing == 10)
        let nested = t.listParagraphStyle(level: 1, loose: true)
        #expect(nested.firstLineHeadIndent == 22)
        #expect(nested.headIndent == 44)
        #expect(nested.paragraphSpacing == 10)
        #expect(t.listParagraphStyle(level: 0, loose: false).paragraphSpacing == 4)
        #expect(t.paragraphStyle(.blockQuote).headIndent == 16)
    }

    #if os(macOS)
    @Test func fontFamiliesResolveToSFProNewYorkAndSFMono() {
        let t = DSReaderTypography(baseSize: 15)
        let body = t.font(.body)
        #expect(body.pointSize == 15)
        #expect(body.fontName.hasPrefix(".AppleSystemUIFont") && !body.fontName.contains("Monospaced"), "\(body.fontName)")
        #expect(t.font(.h1).fontName.contains("NewYork"), "\(t.font(.h1).fontName)")
        #expect(t.font(.codeBlock).fontName.contains("Monospaced"), "\(t.font(.codeBlock).fontName)")
        let ed = DSReaderTypography(baseSize: 15, style: .editorial)
        #expect(ed.font(.body).fontName.contains("NewYork"))
        #expect(ed.font(.blockQuote).fontDescriptor.symbolicTraits.contains(.italic))
        #expect(ed.font(.blockQuote).fontName.contains("NewYork"))
        #expect(t.font(.h2).fontName.hasSuffix("Demi"), "\(t.font(.h2).fontName)")
        #expect(t.font(.h1).fontName.localizedCaseInsensitiveContains("semibold"), "\(t.font(.h1).fontName)")
    }
    #endif

    @Test func iosTable() {
        let rows: [(DSReaderTypographyIOS.Entry, CGFloat, CGFloat, DSFontDesign)] = [
            (DSReaderTypographyIOS.bodyTechnical, 17, 27, .sans), (DSReaderTypographyIOS.bodyEditorial, 18, 28, .serif),
            (DSReaderTypographyIOS.h1, 28, 34, .serif), (DSReaderTypographyIOS.h2, 22, 28, .sans),
            (DSReaderTypographyIOS.h3, 19, 25, .sans), (DSReaderTypographyIOS.code, 15, 22, .mono),
            (DSReaderTypographyIOS.table, 15, 20, .sans),
        ]
        for (entry, size, line, design) in rows {
            #expect(entry.size == size && entry.lineHeight == line && entry.design == design)
        }
        #expect(DSReaderTypographyIOS.code.scalesWith == .callout)
    }

    @Test func sidePaddingTokens() {
        #expect(DS.Reader.sidePaddingMac == 32)
        #expect(DS.Reader.sidePaddingPhone == 20)
        #expect(DS.Reader.sidePaddingPad == 40)
    }
}
