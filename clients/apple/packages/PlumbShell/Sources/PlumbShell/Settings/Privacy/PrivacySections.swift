import PlumbClient
import SwiftUI

/// The plain words of the Privacy pane.
enum PrivacyWords {
    static func bytes(_ count: Int64) -> String {
        if count == 0 { return "0 bytes" }
        return ByteCountFormatter.string(fromByteCount: count, countStyle: .file)
    }

    static func summary(_ count: Int64) -> String {
        count == 0
            ? "0 bytes sent this week. Plumb has not sent anything off this Mac."
            : "\(bytes(count)) sent this week. The list below shows each time and where it went."
    }

    static func kind(_ kind: EgressKind) -> String {
        switch kind {
        case .linkCheck: "Checked a web link"
        case .remoteImage: "Showed a picture from the web"
        default: "Sent something else"
        }
    }

    static func deleted(_ rows: Int64) -> String {
        rows == 0 ? "There was no activity to delete." : "Deleted \(rows) activity records. Your documents, decisions and judgments are kept."
    }
}

/// What has left this Mac this week: the total, and each send with where it went.
struct PrivacySentSection: View {
    let model: PrivacySettingsModel

    var body: some View {
        Section {
            switch model.phase {
            case .loading:
                HStack { ProgressView().controlSize(.small); Text("Checking what has left this Mac…") }
            case .unavailable:
                Text("Plumb can't show this right now because its background service isn't answering. Quit and reopen Plumb to reconnect.")
                    .foregroundStyle(.secondary)
                Button("Try Again") { model.reload() }
            case .ready:
                Label { Text(PrivacyWords.summary(model.bytesSentWeek)) } icon: { Image(systemName: "lock.laptopcomputer") }
                    .accessibilityElement(children: .combine)
                ForEach(Array(model.entries.enumerated()), id: \.offset) { _, entry in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(PrivacyWords.kind(entry.kind))
                        Text("\(entry.destination) · \(PrivacyWords.bytes(entry.bytes)) · \(entry.at.formatted(date: .abbreviated, time: .shortened))")
                            .font(.callout).foregroundStyle(.secondary)
                    }
                    .accessibilityElement(children: .combine)
                    .help(Text("Sent to \(entry.destination) because you turned this on in Settings."))
                }
            }
        } header: {
            Text("What left this Mac")
        } footer: {
            Text("Plumb reads your documents on this Mac. It only goes online for things you turn on, and every time it does is listed here.")
        }
    }
}

/// Deleting the record of what Plumb and agents did.
struct PrivacyActivitySection: View {
    let model: PrivacySettingsModel
    @State private var confirming = false

    var body: some View {
        Section {
            Button("Delete Activity…", role: .destructive) { confirming = true }
                .disabled(model.deleteState == .deleting)
                .help(Text("Deletes the record of what Plumb and your agents did. Your documents, decisions and judgments are kept."))
            switch model.deleteState {
            case .idle: EmptyView()
            case .deleting: HStack { ProgressView().controlSize(.small); Text("Deleting…") }
            case let .done(rows): Text(PrivacyWords.deleted(rows)).foregroundStyle(.secondary)
            case .failed: Text("Plumb couldn't delete the activity. Try Delete Activity again.").foregroundStyle(.secondary)
            }
        } header: {
            Text("Activity")
        } footer: {
            Text("Plumb keeps a record of what it and your agents did, so you can see it in Activity. Deleting it can't be undone.")
        }
        .confirmationDialog("Delete the activity record?", isPresented: $confirming, titleVisibility: .visible) {
            Button("Delete Activity", role: .destructive) { model.deleteActivity() }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("This removes the record of what Plumb and your agents did. Your documents, decisions and judgments are kept. It can't be undone.")
        }
    }
}
