import SwiftUI

/// The profile mark (design/ideas.user-profiles.md, "Showing when the profile chose"): the profile's glyph in a small
/// tinted circle. Decorative on its own (hidden from VoiceOver); `ProfileSealButton` makes it a control.
public struct ProfileSeal: View {
    public let profile: UserProfile
    public var diameter: CGFloat
    @Environment(\.colorSchemeContrast) private var contrast

    public init(profile: UserProfile, diameter: CGFloat = 16) {
        self.profile = profile
        self.diameter = diameter
    }

    public var body: some View {
        ZStack {
            Circle().fill(profile.tint.opacity(contrast == .increased ? 0.22 : 0.15))
            Circle().strokeBorder(profile.tint.opacity(contrast == .increased ? 1 : 0.4), lineWidth: contrast == .increased ? 1 : 0.5)
            Image(systemName: profile.symbolName)
                .font(.system(size: diameter * 0.5, weight: .semibold))
                .foregroundStyle(profile.tint)
        }
        .frame(width: diameter, height: diameter)
        .accessibilityHidden(true)
    }
}

/// What a sealed control says about its value: the sentence ("Shown as Overview, picked for you because you use Plumb
/// as a reader. …"), and what "Always use <other>" does.
public struct ProfileDecision {
    public var profile: UserProfile
    /// The current value's name ("Overview").
    public var valueTitle: LocalizedStringResource
    /// The other value's name ("Files"), for "Always use Files"; nil leaves the button out.
    public var alternativeTitle: LocalizedStringResource?
    public var alwaysUseAlternative: @MainActor () -> Void

    public init(
        profile: UserProfile,
        valueTitle: LocalizedStringResource,
        alternativeTitle: LocalizedStringResource?,
        alwaysUseAlternative: @escaping @MainActor () -> Void
    ) {
        self.profile = profile
        self.valueTitle = valueTitle
        self.alternativeTitle = alternativeTitle
        self.alwaysUseAlternative = alwaysUseAlternative
    }

    /// "Shown as <value>, picked for you because you use Plumb as a <profile>. Change it here, or in Settings › General."
    var sentence: LocalizedStringResource {
        let value = String(localized: valueTitle)
        switch profile {
        case .developer: return ProfileText.string("profile.seal.reason.developer \(value)")
        case .reader: return ProfileText.string("profile.seal.reason.reader \(value)")
        }
    }
}

/// The seal as a control: the sentence as its tooltip; a click opens a small popover with the sentence, "Always use
/// <other>" and "Change profile…". One VoiceOver element: "Chosen by your profile, Reader. Button."
public struct ProfileSealButton: View {
    let decision: ProfileDecision
    @State private var showsPopover = false
    @Environment(\.openSettings) private var openSettings

    public init(decision: ProfileDecision) {
        self.decision = decision
    }

    public var body: some View {
        Button { showsPopover.toggle() } label: {
            ProfileSeal(profile: decision.profile)
                .contentShape(Circle())
        }
        .buttonStyle(.plain)
        .help(Text(decision.sentence))
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(ProfileText.string("profile.seal.spoken \(String(localized: decision.profile.name))")))
        .accessibilityHint(Text(decision.sentence))
        .accessibilityAddTraits(.isButton)
        .popover(isPresented: $showsPopover, arrowEdge: .bottom) { popover }
    }

    private var popover: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .top, spacing: 8) {
                ProfileSeal(profile: decision.profile, diameter: 20)
                Text(decision.sentence)
                    .fixedSize(horizontal: false, vertical: true)
            }
            HStack(spacing: 8) {
                Spacer(minLength: 0)
                Button {
                    showsPopover = false
                    SettingsPane.general.show(opening: openSettings)
                } label: {
                    Text(ProfileText.string("profile.seal.changeProfile"))
                }
                if let alternative = decision.alternativeTitle {
                    Button {
                        showsPopover = false
                        decision.alwaysUseAlternative()
                    } label: {
                        Text(ProfileText.string("profile.seal.alwaysUse \(String(localized: alternative))"))
                    }
                    .keyboardShortcut(.defaultAction)
                }
            }
        }
        .padding(14)
        .frame(width: 300)
    }
}

// MARK: Sealing a control

public extension View {
    /// Puts the seal at the trailing edge of a control whose value came from the profile, and takes it away (a soft
    /// fade and scale; a cross-fade under Reduce Motion) the moment the person chooses. Also offers View › Use
    /// Profile Default for this window while the control is in the key window.
    ///
    /// - Parameters:
    ///   - choice: the window's own choice (store it in `@SceneStorage` or the window's model).
    ///   - setting: the default the profile sets.
    ///   - alternative: the value "Always use …" offers; nil means the other profile's default.
    ///   - defaults: where the profile and "Always use" live.
    func profileSeal<V>(
        choice: Binding<ProfileChoice<V>>,
        setting: ProfileSetting<V>,
        alternative: V? = nil,
        defaults: UserDefaults = .standard
    ) -> some View {
        modifier(ProfileSealModifier(choice: choice, setting: setting, alternative: alternative, defaults: defaults))
    }

    /// The low-level form: shows `decision`'s seal while it is non-nil, with the same animation.
    func profileSeal(_ decision: ProfileDecision?) -> some View {
        modifier(ProfileSealSlot(decision: decision))
    }
}

struct ProfileSealSlot: ViewModifier {
    let decision: ProfileDecision?
    @Environment(\.motionPolicy) private var motionPolicy

    func body(content: Content) -> some View {
        HStack(spacing: 6) {
            content
            if let decision {
                ProfileSealButton(decision: decision)
                    .transition(motionPolicy.reduces ? .opacity : .opacity.combined(with: .scale(scale: 0.4)))
            }
        }
        .animation(motionPolicy.reduces ? .easeInOut(duration: 0.2) : .spring(duration: 0.35, bounce: 0.2), value: decision?.profile)
        .animation(motionPolicy.reduces ? .easeInOut(duration: 0.2) : .spring(duration: 0.35, bounce: 0.2), value: decision == nil)
    }
}

struct ProfileSealModifier<V>: ViewModifier where V: RawRepresentable & Hashable & Sendable, V.RawValue == String {
    @Binding var choice: ProfileChoice<V>
    let setting: ProfileSetting<V>
    let alternative: V?
    let defaults: UserDefaults
    @AppStorage private var profileRaw: String
    @AppStorage private var alwaysUseRaw: String

    init(choice: Binding<ProfileChoice<V>>, setting: ProfileSetting<V>, alternative: V?, defaults: UserDefaults) {
        _choice = choice
        self.setting = setting
        self.alternative = alternative
        self.defaults = defaults
        _profileRaw = AppStorage(wrappedValue: UserProfile.fallback.rawValue, ProfileDefaults.key, store: defaults)
        _alwaysUseRaw = AppStorage(wrappedValue: "", setting.alwaysUseKey, store: defaults)
    }

    private var profile: UserProfile { UserProfile(rawValue: profileRaw) ?? .fallback }

    private var resolved: (value: V, source: ProfileValueSource) {
        ProfileDefaults.resolve(setting, choice: choice, profile: profile, alwaysUse: alwaysUseRaw.isEmpty ? nil : V(rawValue: alwaysUseRaw))
    }

    private var decision: ProfileDecision? {
        let resolved = resolved
        guard case .profile = resolved.source else { return nil }
        let other = alternative ?? setting.defaultValue(for: profile.other)
        let setting = setting
        let defaults = defaults
        return ProfileDecision(
            profile: profile,
            valueTitle: setting.valueTitle(resolved.value),
            alternativeTitle: other == resolved.value ? nil : setting.valueTitle(other),
            alwaysUseAlternative: { ProfileDefaults.setAlwaysUse(other, for: setting, in: defaults) }
        )
    }

    func body(content: Content) -> some View {
        let fromProfile = decision != nil
        content
            .profileSeal(decision)
            .focusedSceneValue(\.profileDefaultTarget, ProfileDefaultTarget(isProfileDefault: fromProfile) {
                choice = .profileDefault
                ProfileDefaults.setAlwaysUse(nil, for: setting, in: defaults)
            })
    }
}

// MARK: View › Use Profile Default

/// The key window's control that follows a profile default: View › Use Profile Default brings the seal back.
public struct ProfileDefaultTarget {
    /// True while the value still came from the profile (the menu item is then dimmed).
    public var isProfileDefault: Bool
    public var useProfileDefault: @MainActor () -> Void

    public init(isProfileDefault: Bool, useProfileDefault: @escaping @MainActor () -> Void) {
        self.isProfileDefault = isProfileDefault
        self.useProfileDefault = useProfileDefault
    }
}

public extension FocusedValues {
    @Entry var profileDefaultTarget: ProfileDefaultTarget?
}

/// View › Use Profile Default, for `ShellCommands`' View menu. Dimmed when nothing in the key window follows a profile,
/// or when it already does.
public struct ProfileMenuItems: View {
    @FocusedValue(\.profileDefaultTarget) private var target

    public init() {}

    public var body: some View {
        Button {
            target?.useProfileDefault()
        } label: {
            Text(ProfileText.string("profile.menu.useProfileDefault"))
        }
        .disabled(target == nil || target?.isProfileDefault == true)
    }
}
