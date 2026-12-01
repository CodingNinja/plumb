import DesignLintCore
import Testing

/// One passing and one failing fixture per §5.12 rule. Paths decide the file's role.
private let screen = "clients/apple/mac/Sources/Features/Reader/Screen.swift"
private let chrome = "clients/apple/mac/Sources/Features/Reader/Chrome/Bar.swift"
private let content = "clients/apple/mac/Sources/Features/Reader/Content/Body.swift"
private let designGlass = "clients/apple/packages/PlumbKit/Sources/PlumbDesign/Glass/DSGlass.swift"
private let design = "clients/apple/packages/PlumbKit/Sources/PlumbDesign/Tokens/DS.swift"
private let render = "clients/apple/packages/PlumbKit/Sources/PlumbRender/Chrome/X.swift"

private func rules(_ source: String, _ path: String = screen) -> [String] {
    DesignLinter.lint(source: source, path: path).map(\.rule)
}

@Suite struct SpacingGrid {
    @Test func passes() {
        #expect(rules("V { Text(\"a\").padding(DS.Space.m).padding(.horizontal, 16); VStack(spacing: 8) {} ; HStack(spacing: DS.Space.s) {} }").isEmpty)
    }

    @Test func fails() {
        #expect(rules("Text(\"a\").padding(10)") == [Rule.spacing])
        #expect(rules("Text(\"a\").padding(.horizontal, 13)") == [Rule.spacing])
        #expect(rules("VStack(spacing: 5) {}") == [Rule.spacing])
        #expect(rules("Text(\"a\").padding(EdgeInsets(top: 3, leading: 4, bottom: 4, trailing: 4))") == [Rule.spacing])
    }

    @Test func reportsFileAndLine() {
        let hits = DesignLinter.lint(source: "let a = 1\nText(\"a\").padding(10)\n", path: screen)
        #expect(hits.map(\.description) == ["\(screen):2: spacing-grid: 10 is not on the DS.Space grid {2, 4, 6, 8, 12, 16, 20, 24, 32, 48}; use DS.Space.*"])
    }
}

@Suite struct GlassPlacement {
    @Test func passes() {
        #expect(rules("Bar().glassEffect()", chrome).isEmpty)
        #expect(rules("GlassEffectContainer { Bar().dsGlass() }", chrome).isEmpty)
        #expect(rules("func dsGlass() {}; X().dsGlass()", designGlass).isEmpty)
        #expect(rules("ScrollView { Text(\"a\") }", content).isEmpty)
    }

    @Test func failsOutsideChrome() {
        #expect(rules("Bar().glassEffect()", screen) == [Rule.glass])
        #expect(rules("Bar().dsGlass()", content) == [Rule.glass])
        #expect(rules("GlassEffectContainer { Text(\"a\") }", content) == [Rule.glass])
        #expect(rules("Bar().glassEffect()", render) == [Rule.glass])
    }

    @Test func failsInsideScrollingBody() {
        #expect(rules("ScrollView { Row().glassEffect() }", chrome) == [Rule.glass])
        #expect(rules("List { Row().dsGlass() }", chrome) == [Rule.glass])
        #expect(rules("List { Row() }.glassEffect()", chrome).isEmpty)
    }
}

@Suite struct BareGlassProminent {
    @Test func passes() {
        #expect(rules("Button(\"Go\") {}.dsProminent()").isEmpty)
        #expect(rules("Button(\"Go\") {}.buttonStyle(.glassProminent)", designGlass).isEmpty)
    }

    @Test func fails() {
        #expect(rules("Button(\"Go\") {}.buttonStyle(.glassProminent)") == [Rule.prominent])
        #expect(rules("Button(\"Go\") {}.buttonStyle(.glassProminent)", chrome) == [Rule.prominent])
        #expect(rules("Button(\"Go\") {}.buttonStyle(.glassProminent)", design) == [Rule.prominent])
    }
}

@Suite struct StrokeDash {
    @Test func passes() {
        #expect(rules("Path().stroke(style: StrokeStyle(lineWidth: 1))").isEmpty)
        #expect(rules("Path().stroke(style: StrokeStyle(lineWidth: 1, dash: [3, 2]))", design).isEmpty)
    }

    @Test func fails() {
        #expect(rules("Path().stroke(style: StrokeStyle(lineWidth: 1, dash: [3, 2]))") == [Rule.dash])
        #expect(rules("Path().stroke(Color.red, style: .init(lineWidth: 1, dash: [3]))") == [Rule.dash])
    }
}

@Suite struct Motion {
    @Test func passes() {
        #expect(rules("X().animation(DS.Motion.quick, value: a)").isEmpty)
        #expect(rules("X().animation(.easeIn(duration: 0.3), value: a)", design).isEmpty)
        #expect(rules("X().symbolEffect(.replace)").isEmpty)
    }

    @Test func failsLooping() {
        #expect(rules("X().animation(.linear.repeatForever(), value: a)") == [Rule.motion])
        #expect(rules("X().symbolEffect(.bounce, value: n)") == [Rule.motion])
        #expect(rules("X().symbolEffect(.bounce)", design) == [Rule.motion])
    }

    @Test func failsDurations() {
        #expect(rules("withAnimation(.easeIn(duration: 0.3)) {}") == [Rule.motion])
        #expect(rules("withAnimation(.easeIn(duration: 0.9)) {}", design) == [Rule.motion])
        #expect(rules("withAnimation(.easeIn(duration: 0.9)) {}") == [Rule.motion])
        #expect(rules("X().transition(.opacity.animation(.smooth(duration: 1)))") == [Rule.motion])
    }
}

@Suite struct LiteralTokens {
    @Test func passes() {
        #expect(rules("X().foregroundStyle(Color.ds.text).font(DS.Font.body)").isEmpty)
        #expect(rules("Color(red: 1, green: 0, blue: 0); Text(\"a\").font(.system(size: 13))", design).isEmpty)
        #expect(rules("Text(\"a\").font(.system(.body))").isEmpty)
        #expect(rules("NSFont.systemFont(ofSize: size)").isEmpty)
    }

    @Test func failsColours() {
        #expect(rules("Color(red: 1, green: 0, blue: 0)") == [Rule.literal])
        #expect(rules("Color(hex: 0xFF0000)") == [Rule.literal])
        #expect(rules("Color(.sRGB, red: 1, green: 0, blue: 0)") == [Rule.literal])
        #expect(rules("NSColor(srgbRed: 1, green: 0, blue: 0, alpha: 1)") == [Rule.literal])
        #expect(rules("UIColor(white: 0.5, alpha: 1)") == [Rule.literal])
        #expect(rules("let c = #colorLiteral(red: 1, green: 0, blue: 0, alpha: 1)") == [Rule.literal])
    }

    @Test func failsFontSizes() {
        #expect(rules("Text(\"a\").font(.system(size: 13))") == [Rule.literal])
        #expect(rules("NSFont.systemFont(ofSize: 13)") == [Rule.literal])
        #expect(rules("UIFont.monospacedSystemFont(ofSize: 12, weight: .regular)") == [Rule.literal])
    }

    @Test func failsDurations() {
        #expect(rules("Timer(duration: 2)") == [Rule.motion])
    }
}
