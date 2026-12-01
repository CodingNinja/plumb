import SwiftUI

/// One large selectable card: the profile's seal, its title and one line of what it changes. Two of them side by side
/// form a radio group (Settings › General and the first-launch sheet), like the Appearance choices in System Settings.
struct ProfileCard: View {
    let profile: UserProfile
    let isSelected: Bool
    let select: () -> Void

    var body: some View {
        Button(action: select) {
            VStack(alignment: .leading, spacing: 8) {
                HStack(alignment: .top) {
                    ProfileSeal(profile: profile, diameter: 32)
                    Spacer(minLength: 0)
                    Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                        .font(.title3)
                        .foregroundStyle(isSelected ? AnyShapeStyle(.tint) : AnyShapeStyle(.tertiary))
                        .accessibilityHidden(true)
                }
                Text(profile.cardTitle)
                    .font(.headline)
                Text(profile.summary)
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            .padding(14)
            .frame(maxWidth: .infinity, minHeight: 128, alignment: .topLeading)
            .background(.background.secondary, in: .rect(cornerRadius: 10))
            .overlay {
                RoundedRectangle(cornerRadius: 10)
                    .strokeBorder(isSelected ? AnyShapeStyle(.tint) : AnyShapeStyle(.separator), lineWidth: isSelected ? 2 : 1)
            }
            .contentShape(.rect(cornerRadius: 10))
        }
        .buttonStyle(.plain)
        // The Button is already one element that VoiceOver can press. Wrapping it in a new element
        // (`accessibilityElement(children: .ignore)`) dropped the press: the audit read "Action is missing" (uit-03).
        .accessibilityLabel(Text(profile.cardTitle))
        .accessibilityHint(Text(profile.summary))
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }
}

/// The two cards in a row.
struct ProfileCardPair: View {
    let selection: UserProfile?
    let select: (UserProfile) -> Void

    var body: some View {
        HStack(spacing: 12) {
            ForEach(UserProfile.allCases) { profile in
                ProfileCard(profile: profile, isSelected: selection == profile) { select(profile) }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel(Text(ProfileText.string("profile.cards.spoken")))
    }
}

/// Settings › General, first section: the profile as two cards, then "What this changes", every default the profile
/// sets, each with its seal while the profile still decides it.
struct ProfileSettingsSection: View {
    @AppStorage(ProfileDefaults.key) private var profile: UserProfile = .fallback
    @AppStorage(ProfileDefaults.askedKey) private var asked = false
    private let registry = ProfileRegistry.shared

    var body: some View {
        Section {
            ProfileCardPair(selection: profile) { chosen in
                profile = chosen
                asked = true
            }
            .padding(.vertical, 4)
            VStack(alignment: .leading, spacing: 8) {
                Text(ProfileText.string("profile.settings.changes"))
                    .font(.headline)
                if registry.entries.isEmpty {
                    Text(ProfileText.string("profile.settings.changes.empty"))
                        .font(.callout)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                } else {
                    ForEach(registry.entries) { entry in
                        ProfileChangeRow(entry: entry, profile: profile)
                    }
                }
            }
        } header: {
            Text(ProfileText.string("profile.settings.header"))
        } footer: {
            Text(ProfileText.string("profile.settings.footer"))
                .font(.callout)
                .foregroundStyle(.secondary)
        }
    }
}

private struct ProfileChangeRow: View {
    let entry: ProfileDefaultEntry
    let profile: UserProfile
    @AppStorage private var alwaysUse: String

    init(entry: ProfileDefaultEntry, profile: UserProfile) {
        self.entry = entry
        self.profile = profile
        _alwaysUse = AppStorage(wrappedValue: "", entry.alwaysUseKey)
    }

    var body: some View {
        let line = entry.line(for: profile, in: .standard)
        LabeledContent {
            HStack(spacing: 6) {
                Text(line.value)
                if line.fromProfile {
                    ProfileSeal(profile: profile)
                } else {
                    Button { alwaysUse = "" } label: { Text(ProfileText.string("profile.menu.useProfileDefault")) }
                        .controlSize(.small)
                }
            }
        } label: {
            Text(entry.title(register: profile.wordRegister))
        }
        .accessibilityElement(children: .combine)
    }
}

// MARK: First launch

/// "How will you use Plumb?": shown once, on the first window of the first launch. Choosing a card and Continue sets
/// the profile; "Not now" keeps the non-technical profile (with its seals visible). Either answer is final for the
/// sheet; Settings › General changes it later.
struct ProfileFirstLaunchSheet: View {
    let finish: (UserProfile?) -> Void
    @State private var selection: UserProfile?

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            VStack(alignment: .leading, spacing: 6) {
                Text(ProfileText.string("profile.firstLaunch.title"))
                    .font(.title2.weight(.semibold))
                    .accessibilityAddTraits(.isHeader)
                Text(ProfileText.string("profile.firstLaunch.message"))
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            ProfileCardPair(selection: selection) { selection = $0 }
            HStack {
                Spacer()
                Button { finish(nil) } label: { Text(ProfileText.string("profile.firstLaunch.notNow")) }
                    .keyboardShortcut(.cancelAction)
                Button { finish(selection) } label: { Text(ProfileText.string("profile.firstLaunch.continue")) }
                    .keyboardShortcut(.defaultAction)
                    .disabled(selection == nil)
            }
        }
        .padding(24)
        .frame(width: 520)
    }
}

/// Presents `ProfileFirstLaunchSheet` once per Mac user: on the first window, before the profile was ever asked.
/// Scripted runs (`-PlumbSocket` or `-PlumbFixedClock`: UI tests, screenshots) skip it unless `-PlumbAskProfile YES`.
struct ProfileFirstLaunchModifier: ViewModifier {
    let launchOptions: ShellLaunchOptions
    let defaults: UserDefaults
    @State private var isPresented = false

    /// One sheet per launch, however many windows restore at once.
    @MainActor private static var claimed = false

    func body(content: Content) -> some View {
        content
            .sheet(isPresented: $isPresented) {
                ProfileFirstLaunchSheet { answer in
                    ProfileDefaults.answerFirstLaunch(answer, in: defaults)
                    isPresented = false
                }
                .interactiveDismissDisabled()
            }
            .task {
                guard !Self.claimed, shouldAsk else { return }
                Self.claimed = true
                isPresented = true
            }
    }

    private var shouldAsk: Bool {
        guard !ProfileDefaults.hasAsked(in: defaults) else { return false }
        let arguments = ProcessInfo.processInfo.arguments
        if let index = arguments.firstIndex(of: "-PlumbAskProfile"), index + 1 < arguments.count {
            return ["yes", "true", "1"].contains(arguments[index + 1].lowercased())
        }
        return launchOptions.socketPath == nil && launchOptions.fixedClockInstant == nil
    }
}

public extension View {
    /// Asks "How will you use Plumb?" once, on the first window of the first launch.
    func profileFirstLaunch(environment: ShellEnvironment) -> some View {
        modifier(ProfileFirstLaunchModifier(launchOptions: environment.launchOptions, defaults: environment.makeDefaults()))
    }
}
