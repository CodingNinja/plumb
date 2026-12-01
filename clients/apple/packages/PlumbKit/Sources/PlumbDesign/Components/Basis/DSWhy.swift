import SwiftUI

public extension View {
    /// The Why? affordance (APP_DESIGN §4.1.1): hover, or ⌥-click, opens a system popover with the caller's content
    /// (rule id and version or model and prompt, the inputs, evidence chips, actions). Also an accessibility action.
    func dsWhy(isEnabled: Bool = true, @ViewBuilder content: @escaping () -> some View) -> some View {
        modifier(DSWhyModifier(isEnabled: isEnabled, popover: content))
    }
}

private struct DSWhyModifier<Popover: View>: ViewModifier {
    let isEnabled: Bool
    @ViewBuilder let popover: () -> Popover
    @State private var isShown = false
    @State private var hovering = false

    func body(content: Content) -> some View {
        if isEnabled {
            content
                .onHover { hovering = $0 }
                .task(id: hovering) {
                    // A short dwell keeps the popover from flashing while the pointer only passes over.
                    if hovering {
                        try? await Task.sleep(for: .milliseconds(450))
                        if !Task.isCancelled { isShown = true }
                    }
                }
                .modifier(DSWhyOpenGesture(isShown: $isShown))
                .accessibilityAction(named: Text(verbatim: BasisText.string("why.action"))) { isShown = true }
                .popover(isPresented: $isShown, arrowEdge: .bottom) {
                    popover().padding(DS.Space.m)
                }
        } else {
            content
        }
    }
}

/// ⌥-click on macOS (no modifier keys on iOS, where a long press opens the popover instead).
private struct DSWhyOpenGesture: ViewModifier {
    @Binding var isShown: Bool

    func body(content: Content) -> some View {
        #if os(macOS)
        content.simultaneousGesture(TapGesture().modifiers(.option).onEnded { isShown = true })
        #else
        content.simultaneousGesture(LongPressGesture().onEnded { _ in isShown = true })
        #endif
    }
}
