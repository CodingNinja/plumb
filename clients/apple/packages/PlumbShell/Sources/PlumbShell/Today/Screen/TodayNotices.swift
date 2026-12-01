import PlumbDesign
import SwiftUI

/// The solid `bg.raised` surface of every notice above NEEDS YOU: no glass in content (APP_DESIGN 5.2).
private struct NoticeSurface: ViewModifier {
    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: DS.Radius.m, style: .continuous)
        content
            .padding(.horizontal, DS.Space.m)
            .padding(.vertical, DS.Space.s)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.ds.bgRaised, in: shape)
            .overlay { shape.strokeBorder(Color.ds.separator, lineWidth: DS.Metric.hairline) }
    }
}

extension View {
    fileprivate func noticeSurface() -> some View { modifier(NoticeSurface()) }
}

/// "Quiet start · day 2 of 7 · 184 findings are waiting in Findings and will arrive here gradually. [Review now]",
/// dismissible per repository; on day 7 the same place carries the one-time "Quiet start is over" line.
struct QuietStartBanner: View {
    let banner: QuietStartBannerData
    let actions: TodayScreenActions

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xsPlus) {
            Text(banner.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                .fixedSize(horizontal: false, vertical: true)
            HStack(spacing: DS.Space.m) {
                if !banner.isOver {
                    Button { actions.reviewNow(banner) } label: {
                        Text(ShellText.screen("screen.quiet.review")).font(Font.ds.callout).foregroundStyle(Color.ds.accent)
                    }
                    .buttonStyle(.plain)
                    .dsFocusRing(cornerRadius: DS.Radius.xs)
                }
                Button { actions.dismissBanner(banner) } label: {
                    Text(ShellText.screen(banner.isOver ? "screen.quiet.got_it" : "screen.quiet.dismiss"))
                        .font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                }
                .buttonStyle(.plain)
                .dsFocusRing(cornerRadius: DS.Radius.xs)
            }
        }
        .noticeSurface()
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("today.quietStart")
    }
}

/// "Some checks of main didn't run, so Today may be missing items." with [Try Again] and [Show Activity] (b2-36): calm,
/// not an error colour; it replaces the false "Nothing needs you" when the daemon could not run every check.
struct ChecksIncompleteNotice: View {
    let notice: ChecksIncompleteData
    let actions: TodayScreenActions
    @FocusedValue(\.indexingActivity) private var activity

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.xsPlus) {
            HStack(alignment: .firstTextBaseline, spacing: DS.Space.s) {
                Image(systemName: "exclamationmark.circle").font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary)
                    .accessibilityHidden(true)
                Text(notice.text).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: DS.Space.m) {
                Button { actions.retryChecks(notice.id) } label: {
                    Text(ShellText.today(notice.isRetrying ? "today.checks.retrying" : "today.checks.retry"))
                        .font(Font.ds.callout).foregroundStyle(notice.isRetrying ? Color.ds.labelTertiary : Color.ds.accent)
                }
                .buttonStyle(.plain)
                .disabled(notice.isRetrying)
                .dsFocusRing(cornerRadius: DS.Radius.xs)
                .accessibilityIdentifier("today.checksIncomplete.retry")
                Button { activity?.toggle() } label: {
                    Text(ShellText.today("today.checks.show_activity")).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
                }
                .buttonStyle(.plain)
                .disabled(activity == nil)
                .dsFocusRing(cornerRadius: DS.Radius.xs)
                .accessibilityIdentifier("today.checksIncomplete.activity")
            }
        }
        .noticeSurface()
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("today.checksIncomplete")
    }
}

/// The day-2 offer to turn notifications on (APP_DESIGN 4.12): a small card above NEEDS YOU, never a modal.
struct PermissionOfferCard: View {
    let actions: TodayScreenActions

    var body: some View {
        HStack(spacing: DS.Space.m) {
            Image(systemName: "bell").font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
            Text(NotificationPermissionOffer.title).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
            Spacer(minLength: DS.Space.s)
            Button { actions.dismissOffer() } label: {
                Text(NotificationPermissionOffer.dismissTitle).font(Font.ds.callout).foregroundStyle(Color.ds.labelSecondary)
            }
            .buttonStyle(.plain)
            .dsFocusRing(cornerRadius: DS.Radius.xs)
            Button { actions.acceptOffer() } label: {
                Text(NotificationPermissionOffer.acceptTitle).font(Font.ds.bodyEmph).foregroundStyle(Color.ds.accent)
            }
            .buttonStyle(.plain)
            .dsFocusRing(cornerRadius: DS.Radius.xs)
        }
        .noticeSurface()
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("today.permissionOffer")
    }
}

/// "telltale moved, or Plumb lost access." with "Snapshot from 2 days ago". [Locate…] and [Remove] need operations
/// plumb.v1 does not have, so the row offers no button (handoffs/m7a2-04.md).
struct MissingRepoRowView: View {
    let row: MissingRepoData

    var body: some View {
        HStack(alignment: .top, spacing: DS.Space.s) {
            Image(systemName: "exclamationmark.triangle").font(Font.ds.body).foregroundStyle(Color.ds.signalWatch)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: DS.Space.xxs) {
                Text(row.title).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
                if let snapshot = row.snapshot {
                    Text(snapshot).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
                }
            }
        }
        .noticeSurface()
        .accessibilityElement(children: .combine)
    }
}

/// One sentence and at most one action when Today could not load (never an alert).
struct TodayErrorLine: View {
    let sentence: LocalizedStringResource
    /// Plumb's helper isn't answering: the action reads Reconnect Now, as on every other page.
    var isOffline = false
    let actions: TodayScreenActions

    var body: some View {
        HStack(spacing: DS.Space.m) {
            Image(systemName: "bolt.horizontal.circle").font(Font.ds.body).foregroundStyle(Color.ds.labelSecondary).accessibilityHidden(true)
            Text(sentence).font(Font.ds.callout).foregroundStyle(Color.ds.labelPrimary)
            Spacer(minLength: DS.Space.s)
            Button { actions.retry() } label: {
                Text(isOffline ? ShellText.states("state.offline.reconnect") : ShellText.screen("screen.error.retry")).font(Font.ds.callout).foregroundStyle(Color.ds.accent)
            }
            .buttonStyle(.plain)
            .dsFocusRing(cornerRadius: DS.Radius.xs)
        }
        .noticeSurface()
        .accessibilityElement(children: .contain)
    }
}

/// "AI hypotheses off: Apple Intelligence is unavailable on this Mac [Why?]": one quiet footnote, never an error.
struct AIFootnote: View {
    let text: LocalizedStringResource

    var body: some View {
        HStack(spacing: DS.Space.xsPlus) {
            Text(text).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            Text(ShellText.screen("screen.ai.why")).font(Font.ds.caption).foregroundStyle(Color.ds.accent)
                .dsWhy {
                    Text(ShellText.screen("screen.ai.why_body"))
                        .font(Font.ds.callout)
                        .frame(width: 280, alignment: .leading)
                        .fixedSize(horizontal: false, vertical: true)
                }
        }
        .padding(.horizontal, DS.Space.m)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("today.aiFootnote")
    }
}
