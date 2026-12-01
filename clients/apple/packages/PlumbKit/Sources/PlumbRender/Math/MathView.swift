#if os(macOS)
    import AppKit
    import PlumbDesign
    import UniformTypeIdentifiers
    import QuartzCore
    import SwiftMath

    /// The view of one math attachment: a SwiftMath label in Latin Modern Math in `reader.text` for the appearance
    /// of the view, or the honest failure. Inline views are exactly the formula's box (the reader aligns its baseline
    /// through `MathAttachmentProvider.baselineDescent`); display views fill the measure and centre the formula.
    @MainActor
    final class MathView: NSView {
        private let setting: MathLayout
        private let sheet: RenderStyleSheet
        private var label: MTMathUILabel?

        init(layout setting: MathLayout, context: RenderContext) {
            self.setting = setting
            sheet = MathTypesetter.sheet(for: context)
            super.init(frame: CGRect(origin: .zero, size: setting.size))
            switch setting.typesetting {
            case .set:
                let label = MathTypesetter.makeLabel(tex: setting.tex, size: setting.fontSize, inline: setting.isInline)
                label.textAlignment = setting.isInline ? .left : .center
                addSubview(label)
                self.label = label
                applyColor()
                // "Equation: a over b", not the backslashes (ENG-10).
                setAccessibilityLabel(MathSpeech.label(for: setting.tex))
                if setting.overflows {
                    toolTip = String(localized: "math.overflow", table: "Math", bundle: .module)
                    wantsLayer = true
                }
            case let .failed(message):
                toolTip = MathFailure.tooltip(message: message)
                setAccessibilityLabel(MathFailure.caption)
            }
            setAccessibilityElement(true)
            setAccessibilityRole(.staticText)
        }

        @available(*, unavailable)
        required init?(coder _: NSCoder) {
            preconditionFailure("MathView is made in code")
        }

        override var isFlipped: Bool { true }

        override var intrinsicContentSize: NSSize { setting.size }

        /// `reader.text` resolved for the view's appearance; SwiftMath holds a fixed colour, so it is set again when
        /// the appearance changes.
        private func applyColor() {
            guard let label else { return }
            var resolved = NSColor.black
            effectiveAppearance.performAsCurrentDrawingAppearance {
                resolved = DSPlatformColor.ds.readerText.usingColorSpace(.sRGB) ?? .black
            }
            label.textColor = resolved
            label.needsLayout = true
            label.needsDisplay = true
        }

        override func viewDidChangeEffectiveAppearance() {
            super.viewDidChangeEffectiveAppearance()
            applyColor()
            needsDisplay = true
        }

        override func layout() {
            super.layout()
            guard let label else { return }
            if setting.overflows {
                // Wider than the page: start at the left edge and fade the right one, so it is clear there is more.
                label.textAlignment = .left
                label.frame = CGRect(x: 0, y: 0, width: max(bounds.width, label.fittingSize.width), height: bounds.height)
                let fade = CAGradientLayer()
                fade.frame = bounds
                fade.colors = [NSColor.black.cgColor, NSColor.black.cgColor, NSColor.clear.cgColor]
                fade.locations = [0, 0.9, 1]
                fade.startPoint = CGPoint(x: 0, y: 0.5)
                fade.endPoint = CGPoint(x: 1, y: 0.5)
                layer?.mask = fade
                layer?.masksToBounds = true
            } else {
                label.frame = bounds
            }
        }

        override func draw(_: NSRect) {
            guard case .failed = setting.typesetting else { return }
            if setting.isInline {
                MathFailure.source(setting.tex, sheet: sheet, code: true).draw(at: .zero)
            } else {
                MathFailure.drawBlock(tex: setting.tex, sheet: sheet, in: bounds, appearance: effectiveAppearance)
            }
        }

        // MARK: Menu

        override func menu(for _: NSEvent) -> NSMenu? {
            guard !setting.tex.isEmpty else { return nil }
            let menu = NSMenu()
            func add(_ key: String.LocalizationValue, _ action: Selector) {
                menu.addItem(withTitle: String(localized: key, table: "Math", bundle: .module), action: action, keyEquivalent: "").target = self
            }
            add("math.copyTeX", #selector(copyTeX))
            if case .set = setting.typesetting {
                add("math.copyImage", #selector(copyImage))
                if !setting.isInline { add("math.savePDF", #selector(savePDF)) }
            }
            return menu
        }

        @objc private func copyTeX() {
            let board = NSPasteboard.general
            board.clearContents()
            board.setString(setting.tex, forType: .string)
        }

        /// The formula as a vector PDF in black, whatever the window's appearance, so it pastes into a document.
        private func pdfData() -> Data? {
            guard case .set = setting.typesetting else { return nil }
            let label = MathTypesetter.makeLabel(tex: setting.tex, size: setting.fontSize, inline: setting.isInline)
            label.textColor = .black
            label.frame = CGRect(origin: .zero, size: label.fittingSize)
            label.layout()
            return label.dataWithPDF(inside: label.bounds)
        }

        @objc private func copyImage() {
            guard let pdf = pdfData() else { return }
            let board = NSPasteboard.general
            board.clearContents()
            board.setData(pdf, forType: .pdf)
        }

        @objc private func savePDF() {
            guard let pdf = pdfData() else { return }
            let panel = NSSavePanel()
            panel.allowedContentTypes = [.pdf]
            panel.nameFieldStringValue = String(localized: "math.savePDF.name", table: "Math", bundle: .module) + ".pdf"
            let write: (NSApplication.ModalResponse) -> Void = { response in
                guard response == .OK, let url = panel.url else { return }
                try? pdf.write(to: url, options: .atomic)
            }
            if let window {
                panel.beginSheetModal(for: window, completionHandler: write)
            } else {
                write(panel.runModal())
            }
        }
    }
#endif
