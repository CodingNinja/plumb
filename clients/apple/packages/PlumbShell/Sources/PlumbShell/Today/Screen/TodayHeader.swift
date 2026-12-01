import PlumbDesign
import SwiftUI

/// The Today header (APP_DESIGN 4.5.3): the date line and the repository filter, the deterministic headline in New
/// York, the catch-up paragraph after more than three days away, and the filter chips with the ⇧⌘H hint.
struct TodayHeader: View {
    let data: TodayScreenData
    let actions: TodayScreenActions

    @Environment(\.motionPolicy) private var motionPolicy
    private var header: HeadlineData { data.header }

    var body: some View {
        VStack(alignment: .leading, spacing: DS.Space.s) {
            HStack(alignment: .firstTextBaseline) {
                Text(header.dateLine).font(Font.ds.title2).foregroundStyle(Color.ds.labelPrimary)
                    .accessibilityAddTraits(.isHeader)
                MarkKeyBar()
                Spacer(minLength: DS.Space.m).layoutPriority(-1)
                repoFilter
            }
            headline
            if let paragraph = header.sinceAway {
                Text(verbatim: paragraph)
                    .font(Font.ds.body)
                    .foregroundStyle(Color.ds.labelSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: DS.Space.xsPlus) {
                ForEach(header.chips) { chip in
                    TodayChipButton(chip: chip, isChecking: header.checkingRepoName != nil) { actions.toggleChip(chip.kind) }
                }
                Spacer(minLength: DS.Space.m)
                Text(ShellText.screen("screen.chips.hint")).font(Font.ds.caption).foregroundStyle(Color.ds.labelTertiary)
            }
        }
        .padding(.horizontal, DS.Space.l)
        .padding(.vertical, DS.Space.m)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
        // When the checks finish the real counts and sentence fade in once (Reduce Motion: they just change).
        .animation(motionPolicy.reduces ? nil : .easeInOut(duration: 0.3), value: header.checkingRepoName != nil)
    }

    @ViewBuilder private var headline: some View {
        if let text = header.headline {
            if let overnight = header.overnight {
                let first = Text(text).font(Font.ds.headline).foregroundStyle(Color.ds.labelPrimary)
                let second = Text(overnight).font(Font.ds.headline).foregroundStyle(Color.ds.labelSecondary)
                Text("\(first) \(second)")
            } else {
                Text(text).font(Font.ds.headline).foregroundStyle(Color.ds.labelPrimary)
            }
        }
    }

    /// Which repository Today is about: a pop-up menu with the current one ticked, as in Mail's mailbox pop-ups. A host
    /// that cannot switch only names it, as plain text (no chevron: nothing here can be pressed).
    @ViewBuilder var repoFilter: some View {
        if let select = actions.selectRepo, !data.repoOptions.isEmpty {
            Picker(selection: Binding(get: { current }, set: { select($0.isEmpty ? nil : $0) })) {
                ForEach(data.repoOptions) { option in
                    if let name = option.name {
                        Text(verbatim: name).tag(option.repoID ?? "")
                    } else {
                        Text(ShellText.screen("screen.repo_filter.all")).tag("")
                    }
                }
            } label: {
                Text(ShellText.screen("screen.repo_filter.label"))
            }
            .pickerStyle(.menu)
            .labelsHidden()
            .fixedSize()
            .help(Text(ShellText.screen("screen.repo_filter.help")))
            // No accessibility label or value modifiers here: the pop-up already speaks its hidden label ("Repository")
            // and the ticked repository. A modifier on top made VoiceOver read "Repository, Repository" and the audit
            // report the pop-up's action missing (uit-03, 2026-11-28).
        } else {
            Text(verbatim: data.repoFilterTitle)
                .font(Font.ds.body)
                .foregroundStyle(Color.ds.labelSecondary)
                .accessibilityLabel(Text(ShellText.screen("screen.repo_filter.label")))
                .accessibilityValue(Text(verbatim: data.repoFilterTitle))
        }
    }

    /// The tag of the repository being shown ("" is all of them).
    private var current: String { data.currentRepoID ?? "" }
}

/// One filter chip with the daemon's count; selected is a filled pill (shape and fill, never colour alone).
struct TodayChipButton: View {
    let chip: TodayChipData
    /// While checks run the counts are not shown: a quiet dash stands in, so nothing moves.
    var isChecking = false
    let action: () -> Void
    @Environment(\.wordRegister) private var register

    var body: some View {
        Button(action: action) {
            DSPill(
                TodayScreenText.string(TodayScreenText.chipTitle(chip.kind, register: register)),
                variant: chip.isSelected ? .filled : .outline,
                tint: chip.isSelected ? Color.ds.accent : Color.ds.labelSecondary,
                onTint: Color.ds.bgWindow
            ) {
                Text(verbatim: isChecking ? "–" : chip.count.formatted()).monospacedDigit()
            }
        }
        .buttonStyle(.plain)
        .dsFocusRing(cornerRadius: DS.Radius.m)
        .accessibilityLabel(isChecking
            ? Text(verbatim: "\(TodayScreenText.string(TodayScreenText.chipTitle(chip.kind, register: register))), \(String(localized: ShellText.todayChecking("today.checking.chip_count")))")
            : Text(ShellText.screen("screen.chip.a11y \(TodayScreenText.string(TodayScreenText.chipTitle(chip.kind, register: register))) \(chip.count)")))
        .accessibilityAddTraits(chip.isSelected ? .isSelected : [])
    }
}
