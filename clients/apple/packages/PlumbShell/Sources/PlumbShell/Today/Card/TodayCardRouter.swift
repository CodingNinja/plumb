import PlumbClient
import SwiftUI

/// Picks the card for an item's kind. A session receipt gets the receipt card; every other kind keeps its own card,
/// so this returns nil for them and the caller draws what it drew before.
enum TodayCardRouter {
    /// True when `item` has its own card here.
    static func hasReceiptCard(_ item: TodayItem) -> Bool { item.kind == .sessionReceipt && item.receipt != nil }

    @MainActor @ViewBuilder
    static func receiptCard(for item: TodayItem, detail: TodayReceiptDetail, controller: TodayReceiptController) -> some View {
        if let receipt = item.receipt, item.kind == .sessionReceipt {
            TodayReceiptCard(receipt: receipt, detail: detail, controller: controller)
        }
    }
}
