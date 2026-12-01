import AppKit
import PlumbDesign
import SwiftUI

/// The words of the offline state, from `Resources/Connection.xcstrings`.
extension ConnectionModel {
    private static func text(_ key: String.LocalizationValue) -> LocalizedStringResource {
        ShellText.resource(key, table: ShellText.connectionTable)
    }

    /// The first line when Plumb cannot reach its background service: what is wrong, in plain words.
    var offlineTitle: LocalizedStringResource {
        switch serviceProblem {
        case .needsApproval: Self.text("connection.offline.title.needs_approval")
        case .couldNotStart: Self.text("connection.offline.title.could_not_start")
        case nil: Self.text("connection.offline.title")
        }
    }

    /// The second line: what Plumb is doing about it, or what the user can do. A countdown while it waits (never an
    /// attempt number), "Trying to connect" while it tries, and one instruction after a minute.
    var offlineDetail: LocalizedStringResource {
        if serviceProblem == .needsApproval {
            return Self.text("connection.offline.detail.needs_approval")
        }
        if serviceProblem == .couldNotStart, !isBusy {
            return Self.text("connection.offline.detail.could_not_start")
        }
        if isBusy {
            return Self.text("connection.offline.detail.trying")
        }
        if isLongOffline {
            return Self.text("connection.offline.detail.long")
        }
        guard let seconds = secondsUntilRetry else {
            return Self.text("connection.offline.detail.soon")
        }
        return seconds == 0
            ? Self.text("connection.offline.detail.trying")
            : Self.text("connection.offline.detail.retry \(seconds)")
    }

    /// The attempt count, for the tooltip only: users do not need it, support might.
    var attemptHelp: LocalizedStringResource? {
        if case let .reconnecting(attempt) = status, attempt > 1 {
            return Self.text("connection.offline.attempt \(attempt)")
        }
        return nil
    }

    /// The passing note's sentence (ONB-10).
    var noticeText: LocalizedStringResource? {
        switch notice {
        case .reconnected: Self.text("connection.notice.reconnected")
        case .updated: Self.text("connection.notice.updated")
        case nil: nil
        }
    }

    fileprivate static func string(_ key: String.LocalizationValue) -> LocalizedStringResource { text(key) }
}

/// A coarse clock for the offline words (the countdown, the quiet period, the one-minute rule). It is not a ticking
/// view: it redraws every few seconds, and not at all while VoiceOver is on or a text field has focus, so the window
/// keeps answering accessibility queries. A real change of state still redraws at once (the model is observed).
private struct CoarseClock<Content: View>: View {
    @State private var tick = 0
    @ViewBuilder var content: () -> Content

    private static var shouldHold: Bool {
        if NSWorkspace.shared.isVoiceOverEnabled { return true }
        return NSApp?.keyWindow?.firstResponder is NSText
    }

    var body: some View {
        let _ = tick
        return content()
            .task {
                while !Task.isCancelled {
                    try? await Task.sleep(for: .seconds(5))
                    if !Self.shouldHold { tick &+= 1 }
                }
            }
    }
}

/// Show Log: reveals plumbd.log in Finder, or says "No log file yet" in words.
private struct ShowLogButton: View {
    let connection: ConnectionModel
    @State private var missing = false

    var body: some View {
        if missing {
            Text(ConnectionModel.string("connection.log.none"))
                .font(.ds.caption)
                .foregroundStyle(Color.ds.labelSecondary)
                .accessibilityIdentifier("connection.showLog.none")
        } else {
            Button { missing = !connection.showLog() } label: { Text(ConnectionModel.string("connection.log.show")) }
                .buttonStyle(.link)
                .controlSize(.small)
                .help(Text(ConnectionModel.string("connection.log.show.help")))
                .accessibilityHint(Text(ConnectionModel.string("connection.log.show.help")))
                .accessibilityIdentifier("connection.showLog")
        }
    }
}

/// Quit Plumb, for a connection the client has given up on: the copy says to reopen Plumb, so the pane offers it.
private struct QuitButton: View {
    var body: some View {
        Button { NSApp.terminate(nil) } label: { Text(ConnectionModel.string("connection.quit")) }
            .help(Text(ConnectionModel.string("connection.quit.help")))
            .accessibilityIdentifier("connection.quit")
    }
}

/// Reconnect Now at the trailing edge of the offline footer and banner: a small borderless refresh button, or a small
/// spinner while an attempt is under way. The frame is the same for both, so nothing moves when one replaces the other.
struct ReconnectControl: View {
    let connection: ConnectionModel

    var body: some View {
        ZStack {
            if connection.isBusy {
                ProgressView()
                    .controlSize(.small)
                    .help(Text(ConnectionModel.string("connection.offline.detail.trying")))
                    .accessibilityLabel(Text(ConnectionModel.string("connection.a11y.connecting")))
            } else if connection.canReconnect {
                Button {
                    connection.reconnectNow()
                } label: {
                    Label { Text(ConnectionModel.string("connection.reconnect")) } icon: { Image(systemName: "arrow.clockwise") }
                        .labelStyle(.iconOnly)
                }
                .buttonStyle(.borderless)
                .controlSize(.small)
                .help(Text(ConnectionModel.string("connection.reconnect")))
                .accessibilityHint(Text(ConnectionModel.string("connection.reconnect.hint")))
                .accessibilityIdentifier("connection.reconnect")
            }
        }
        .frame(width: 20, height: 20)
    }
}

/// "Open Login Items Settings", for a service the user turned off in System Settings: a link in the footer and the
/// banner, the default button of the whole pane (the one thing that fixes it).
private struct LoginItemsButton: View {
    let connection: ConnectionModel
    var prominent = false

    var body: some View {
        if connection.serviceProblem == .needsApproval, let open = connection.openLoginItems {
            let button = Button(action: open) { Text(ConnectionModel.string("connection.open_login_items")) }
                .help(Text(ConnectionModel.string("connection.open_login_items.help")))
                .accessibilityHint(Text(ConnectionModel.string("connection.open_login_items.help")))
                .accessibilityIdentifier("connection.openLoginItems")
            if prominent {
                button.buttonStyle(.borderedProminent).keyboardShortcut(.defaultAction)
            } else {
                button.buttonStyle(.link).controlSize(.small)
            }
        }
    }
}

/// The sidebar footer's connection state (APP_DESIGN 4.5.24): while the first attempts run, one quiet line with a
/// spinner; once the service cannot be reached, a warning glyph, what is wrong, what Plumb is doing (a countdown) and
/// the Reconnect Now button. The caller supplies the padding, material and hairline.
struct ConnectionFooterContent: View {
    let connection: ConnectionModel

    var body: some View {
        // One tick a second moves the countdown and applies the quiet period and the one-minute rule; it animates nothing.
        CoarseClock {
            switch connection.presentation {
            case .connected:
                EmptyView()
            case .connecting:
                HStack(spacing: DS.Space.s) {
                    Text(connection.footerText)
                        .font(.ds.caption)
                        .foregroundStyle(Color.ds.labelSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 0)
                    ProgressView().controlSize(.small).frame(width: 20, height: 20)
                }
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(Text(connection.footerText))
            case .offline:
                offline
            case .stopped:
                HStack(alignment: .top, spacing: DS.Space.s) {
                    glyph
                    Text(connection.footerText)
                        .font(.ds.caption)
                        .foregroundStyle(Color.ds.labelSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
    }

    private var glyph: some View {
        Image(systemName: "exclamationmark.triangle")
            .font(.ds.caption)
            .foregroundStyle(Color.ds.labelSecondary)
            .frame(width: 14)
            .accessibilityHidden(true)
    }

    private var offline: some View {
        HStack(spacing: DS.Space.s) {
            glyph
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(connection.offlineTitle)
                    .font(.ds.caption.weight(.medium))
                    .foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
                Text(connection.offlineDetail)
                    .font(.ds.caption)
                    .monospacedDigit()
                    .foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                HStack(spacing: DS.Space.s) {
                    LoginItemsButton(connection: connection)
                    ShowLogButton(connection: connection)
                }
            }
            .help(connection.attemptHelp.map { Text($0) } ?? Text(connection.offlineTitle))
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Text(connection.offlineTitle))
            .accessibilityValue(Text(connection.offlineDetail))
            Spacer(minLength: 0)
            ReconnectControl(connection: connection)
        }
    }
}

/// A slim notice above a screen that keeps showing what Plumb last knew while the service is out of reach (Mail's
/// offline banner). Nothing when connected, and nothing during the first seconds of a drop.
public struct ConnectionBanner: View {
    let connection: ConnectionModel

    public init(connection: ConnectionModel) {
        self.connection = connection
    }

    public var body: some View {
        CoarseClock {
            if connection.presentation == .offline || connection.presentation == .stopped {
                bar
            } else if let text = connection.noticeText {
                notice(text)
            }
        }
        .onChange(of: connection.postedNotice?.at) { _, posted in
            // VoiceOver hears the note once, when it is posted, not on every tick.
            if posted != nil, let text = connection.noticeText {
                AccessibilityNotification.Announcement(String(localized: text)).post()
            }
        }
    }

    /// The passing note after something changed by itself (ONB-10): one quiet line that goes after a few seconds.
    private func notice(_ text: LocalizedStringResource) -> some View {
        HStack(spacing: DS.Space.s) {
            Image(systemName: "checkmark.circle")
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .accessibilityHidden(true)
            Text(text)
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.xsPlus)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.bar)
        .overlay(alignment: .bottom) { Divider() }
        .accessibilityElement(children: .combine)
        .transaction { $0.animation = nil }
    }

    private var bar: some View {
        HStack(spacing: DS.Space.s) {
            Image(systemName: "exclamationmark.triangle")
                .font(.ds.callout)
                .foregroundStyle(Color.ds.labelSecondary)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 0) {
                Text(connection.presentation == .stopped ? connection.footerText : connection.offlineTitle)
                    .font(.ds.callout.weight(.medium))
                    .foregroundStyle(Color.ds.labelPrimary)
                if connection.presentation == .offline {
                    Text(ConnectionModel.string("connection.offline.stale"))
                        .font(.ds.caption)
                        .foregroundStyle(Color.ds.labelSecondary)
                }
            }
            .fixedSize(horizontal: false, vertical: true)
            .help(Text(connection.presentation == .offline ? connection.offlineDetail : connection.footerText))
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(Text(connection.presentation == .stopped ? connection.footerText : connection.offlineTitle))
            .accessibilityValue(Text(connection.presentation == .offline ? connection.offlineDetail : connection.footerText))
            Spacer(minLength: DS.Space.s)
            LoginItemsButton(connection: connection)
            ShowLogButton(connection: connection)
            ReconnectControl(connection: connection)
            if connection.presentation == .stopped {
                QuitButton().controlSize(.small)
            }
        }
        .padding(.horizontal, DS.Space.m)
        .padding(.vertical, DS.Space.xsPlus)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.bar)
        .overlay(alignment: .bottom) { Divider() }
        .transaction { $0.animation = nil }
    }
}

/// A whole pane that cannot show anything until the service answers: the first connection of a window, or a reader
/// window still waiting for its document (APP_DESIGN 4.5.24). The system's unavailable view, with Reconnect Now.
public struct ConnectionUnavailableView: View {
    let connection: ConnectionModel

    /// A switch for "turned off in Login Items", a warning for everything else.
    private var offlineSymbol: String {
        connection.serviceProblem == .needsApproval ? "power" : "exclamationmark.triangle"
    }

    public init(connection: ConnectionModel) {
        self.connection = connection
    }

    public var body: some View {
        CoarseClock {
            switch connection.presentation {
            case .connected:
                EmptyView()
            case .connecting:
                ContentUnavailableView {
                    Label { Text(connection.footerText) } icon: { ProgressView().controlSize(.large) }
                }
            case .offline:
                ContentUnavailableView {
                    Label { Text(connection.offlineTitle) } icon: { Image(systemName: offlineSymbol) }
                } description: {
                    VStack(spacing: DS.Space.xs) {
                        if connection.serviceProblem == .needsApproval {
                            // Why it matters, before what to do: a person meeting this cold has never heard of it.
                            Text(ConnectionModel.string("connection.needs_approval.why"))
                        }
                        Text(connection.offlineDetail).monospacedDigit()
                    }
                } actions: {
                    LoginItemsButton(connection: connection, prominent: true)
                    ShowLogButton(connection: connection)
                    if connection.isBusy {
                        ProgressView()
                            .controlSize(.small)
                            .accessibilityLabel(Text(ConnectionModel.string("connection.a11y.connecting")))
                    } else {
                        Button { connection.reconnectNow() } label: { Text(ConnectionModel.string("connection.try_again")) }
                            .disabled(!connection.canReconnect)
                            .help(Text(ConnectionModel.string("connection.reconnect.hint")))
                            .accessibilityIdentifier("connection.reconnect")
                    }
                }
            case .stopped:
                // A short title and the full sentence below it, as Apple's unavailable views read.
                ContentUnavailableView {
                    Label { Text(ConnectionModel.string("connection.stopped.title")) } icon: { Image(systemName: "exclamationmark.triangle") }
                } description: {
                    Text(connection.footerText)
                } actions: {
                    QuitButton()
                }
            }
        }
    }
}
