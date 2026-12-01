import Foundation
import SwiftUI

/// What this Mac's own model can do, as the app reports it (m89-15). The app owns the Foundation Models worker
/// (PlumbIntelligence, AM1 §5.7); PlumbShell does not link it, so Settings › Intelligence reads it through this seam.
/// Observable implementations redraw the pane when the model's state or the worker's activity changes.
@MainActor
public protocol OnDeviceModelReporting: AnyObject {
    /// "Ready", "Apple Intelligence is off", …: a short title in sentence case.
    var modelTitle: String { get }
    /// One sentence on what it means for Plumb.
    var modelDetail: String { get }
    /// What the worker is doing now, in one sentence; nil when there is nothing to add.
    var modelActivity: String? { get }
    var modelIsAvailable: Bool { get }
    /// The next step the person can take ("Open Apple Intelligence Settings…") and where it goes; nil when none.
    var modelNextStep: (title: String, url: URL)? { get }
}

/// The app's report, set once at launch; nil in previews, tests and hosts without the worker (the pane then says only
/// what plumbd knows).
@MainActor
public enum OnDeviceModelReport {
    public static var current: (any OnDeviceModelReporting)?
}

/// Settings › Intelligence's "This Mac" rows: the model's state in plain words, the worker's activity and the next step.
struct OnDeviceModelSection: View {
    let report: any OnDeviceModelReporting
    @Environment(\.openURL) private var openURL

    var body: some View {
        Section {
            LabeledContent {
                Text(verbatim: report.modelTitle)
            } label: {
                Label {
                    Text(AIJudgingText.string("intel.mac.model"))
                } icon: {
                    Image(systemName: report.modelIsAvailable ? "checkmark.circle" : "exclamationmark.circle")
                        .foregroundStyle(report.modelIsAvailable ? Color.green : Color.secondary)
                        .accessibilityHidden(true)
                }
            }
            .help(Text(AIJudgingText.string("intel.mac.model.help")))
            .accessibilityElement(children: .combine)
            Text(verbatim: report.modelDetail).font(.callout).foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            if let activity = report.modelActivity {
                Text(verbatim: activity).font(.callout).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityLabel(Text(AIJudgingText.string("intel.mac.activity.a11y \(activity)")))
            }
            if let step = report.modelNextStep {
                Button(step.title) { openURL(step.url) }
                    .help(Text(AIJudgingText.string("intel.mac.openSettings.help")))
            }
        } header: {
            Text(AIJudgingText.string("intel.section.mac"))
        }
    }
}
