import PlumbDesign
import SwiftUI

/// The 3-second toast after a batch judgment: the batch's name and an Undo button (APP_DESIGN 4.5.3). Static text, no
/// countdown ring or bar: the model removes it after `UndoToast.lifetime` by the injected clock. No glass: a raised
/// surface with a hairline.
public struct UndoToastView: View {
    private let toast: UndoToast
    private let onUndo: () -> Void

    public init(_ toast: UndoToast, onUndo: @escaping () -> Void) {
        self.toast = toast
        self.onUndo = onUndo
    }

    public var body: some View {
        let shape = RoundedRectangle(cornerRadius: DS.Radius.m)
        HStack(spacing: DS.Space.m) {
            Text(toast.title).font(Font.ds.body).foregroundStyle(Color.ds.labelPrimary).lineLimit(1)
            Button(action: onUndo) {
                Text(UndoToast.undoLabel).font(Font.ds.bodyEmph).foregroundStyle(Color.ds.accent)
            }
            .buttonStyle(.plain)
            .dsFocusRing(cornerRadius: DS.Radius.xs)
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.s)
        .background(Color.ds.bgRaised, in: shape)
        .overlay { shape.strokeBorder(Color.ds.separator, lineWidth: DS.Metric.hairline) }
        .dsElevation(.e2, in: shape)
        .accessibilityElement(children: .contain)
    }
}
