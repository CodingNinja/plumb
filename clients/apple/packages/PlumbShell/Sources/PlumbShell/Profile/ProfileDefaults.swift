import Foundation
import Observation
import PlumbRender

/// One default a profile sets, for example "Folder pages open on": Overview for a reader, Files for a developer. The
/// value is a string-backed enum so a window can remember the person's own choice (`ProfileChoice`) and the app can
/// remember "Always use Files" (an app-wide override) in UserDefaults.
public struct ProfileSetting<Value>: Sendable where Value: RawRepresentable & Hashable & Sendable, Value.RawValue == String {
    /// Stable id, also the UserDefaults suffix of the "Always use" override (`profile.always.<id>`).
    public let id: String
    /// What the setting decides, as Settings › General lists it ("Folder pages open on").
    public let title: LocalizedStringResource
    /// The title for the plain register when `title` names a page the plain register calls something else ("Project
    /// areas open as"); nil when one title serves both. Build it from `PageNames`, never a second copy of a page name.
    public let plainTitle: LocalizedStringResource?
    /// The value's name, as the seal's sentence and the popover's "Always use <value>" say it ("Overview").
    public let valueTitle: @Sendable (Value) -> LocalizedStringResource
    private let defaults: @Sendable (UserProfile) -> Value

    public init(
        id: String,
        title: LocalizedStringResource,
        plainTitle: LocalizedStringResource? = nil,
        valueTitle: @escaping @Sendable (Value) -> LocalizedStringResource,
        defaultFor: @escaping @Sendable (UserProfile) -> Value
    ) {
        self.id = id
        self.title = title
        self.plainTitle = plainTitle
        self.valueTitle = valueTitle
        defaults = defaultFor
    }

    /// The value this profile picks.
    public func defaultValue(for profile: UserProfile) -> Value { defaults(profile) }

    /// The UserDefaults key of "Always use <value>" (empty or absent = follow the profile).
    public var alwaysUseKey: String { "profile.always.\(id)" }
}

/// Where a control's current value came from. Only `.profile` carries the seal.
public enum ProfileValueSource: Hashable, Sendable {
    /// The profile picked it ("picked for you because you use Plumb as a reader").
    case profile(UserProfile)
    /// The person chose "Always use <value>" for every window.
    case alwaysUse
    /// The person chose it in this window.
    case chosen
}

/// The one place the app reads the profile (design/ideas.user-profiles.md, "Seam to keep now"): later screens ask it
/// for their default view and their word register, never UserDefaults directly. SwiftUI views that must redraw when
/// the profile changes read `@AppStorage(ProfileDefaults.key)` with `UserProfile.fallback` as the initial value.
public enum ProfileDefaults {
    /// The chosen profile's raw value.
    /// The same key the reader reads in PlumbRender (`ReaderWording.profileKey`), which cannot import this package.
    public static let key = ReaderWording.profileKey
    /// True once "How will you use Plumb?" has been answered (a card or "Not now"); the sheet shows only before.
    public static let askedKey = "profile.asked"

    public static func profile(in defaults: UserDefaults = .standard) -> UserProfile {
        defaults.string(forKey: key).flatMap(UserProfile.init(rawValue:)) ?? .fallback
    }

    public static func setProfile(_ profile: UserProfile, in defaults: UserDefaults = .standard) {
        defaults.set(profile.rawValue, forKey: key)
    }

    /// The word register for the current profile (a seam: screens adopt it one by one).
    public static func wordRegister(in defaults: UserDefaults = .standard) -> WordRegister {
        profile(in: defaults).wordRegister
    }

    public static func hasAsked(in defaults: UserDefaults = .standard) -> Bool {
        defaults.bool(forKey: askedKey)
    }

    /// Records the first-launch answer: `nil` is "Not now", which keeps the non-technical profile.
    public static func answerFirstLaunch(_ profile: UserProfile?, in defaults: UserDefaults = .standard) {
        setProfile(profile ?? .fallback, in: defaults)
        defaults.set(true, forKey: askedKey)
    }

    // MARK: Settings

    /// The app-wide "Always use <value>" for `setting`, if the person chose one.
    public static func alwaysUse<V>(_ setting: ProfileSetting<V>, in defaults: UserDefaults = .standard) -> V? {
        defaults.string(forKey: setting.alwaysUseKey).flatMap { $0.isEmpty ? nil : V(rawValue: $0) }
    }

    public static func setAlwaysUse<V>(_ value: V?, for setting: ProfileSetting<V>, in defaults: UserDefaults = .standard) {
        if let value {
            defaults.set(value.rawValue, forKey: setting.alwaysUseKey)
        } else {
            defaults.removeObject(forKey: setting.alwaysUseKey)
        }
    }

    /// The value a control shows: the window's own choice, else "Always use", else the profile's default.
    public static func value<V>(
        of setting: ProfileSetting<V>, choice: ProfileChoice<V> = .profileDefault, in defaults: UserDefaults = .standard
    ) -> V {
        resolve(setting, choice: choice, profile: profile(in: defaults), alwaysUse: alwaysUse(setting, in: defaults)).value
    }

    /// Where that value came from: only `.profile` shows the seal.
    public static func source<V>(
        of setting: ProfileSetting<V>, choice: ProfileChoice<V> = .profileDefault, in defaults: UserDefaults = .standard
    ) -> ProfileValueSource {
        resolve(setting, choice: choice, profile: profile(in: defaults), alwaysUse: alwaysUse(setting, in: defaults)).source
    }

    /// The pure rule behind `value` and `source` (testable without UserDefaults).
    public static func resolve<V>(
        _ setting: ProfileSetting<V>, choice: ProfileChoice<V>, profile: UserProfile, alwaysUse: V?
    ) -> (value: V, source: ProfileValueSource) {
        if case let .chosen(value) = choice { return (value, .chosen) }
        if let alwaysUse { return (alwaysUse, .alwaysUse) }
        return (setting.defaultValue(for: profile), .profile(profile))
    }
}

/// "This per-window value is the profile's default, or the person's own choice", remembered like Finder's view
/// settings. String-backed (`rawValue` "" = profile default) so it fits `@SceneStorage` and `@AppStorage` as is.
public enum ProfileChoice<Value>: Hashable, Sendable where Value: RawRepresentable & Hashable & Sendable, Value.RawValue == String {
    case profileDefault
    case chosen(Value)

    public var isProfileDefault: Bool { self == .profileDefault }

    public var chosenValue: Value? {
        if case let .chosen(value) = self { return value }
        return nil
    }
}

extension ProfileChoice: RawRepresentable {
    public init?(rawValue: String) {
        if rawValue.isEmpty {
            self = .profileDefault
        } else if let value = Value(rawValue: rawValue) {
            self = .chosen(value)
        } else {
            return nil
        }
    }

    public var rawValue: String { chosenValue?.rawValue ?? "" }
}

/// One line of Settings › General's "What this changes": a default the profile sets, as a screen registered it.
public struct ProfileDefaultEntry: Identifiable, Sendable {
    public let id: String
    public let title: LocalizedStringResource
    let plainTitle: LocalizedStringResource?
    let alwaysUseKey: String
    let valueTitle: @Sendable (UserProfile, UserDefaults) -> (value: LocalizedStringResource, fromProfile: Bool)

    /// The setting's name in the register of the person's profile.
    func title(register: WordRegister) -> LocalizedStringResource {
        register == .plain ? (plainTitle ?? title) : title
    }

    @MainActor
    func line(for profile: UserProfile, in defaults: UserDefaults) -> (value: LocalizedStringResource, fromProfile: Bool) {
        valueTitle(profile, defaults)
    }
}

/// The defaults screens have registered, in order, for "What this changes". A screen registers its setting once at
/// launch (`ProfileRegistry.shared.register(FolderPage.viewSetting)`); registering an id again replaces it.
@MainActor
@Observable
public final class ProfileRegistry {
    /// Starts with the wording defaults (page names, where a document is), which every profile sets.
    public static let shared: ProfileRegistry = {
        let registry = ProfileRegistry()
        registry.register(ProfileWording.pageNames)
        registry.register(ProfileWording.documentLocation)
        return registry
    }()

    public private(set) var entries: [ProfileDefaultEntry] = []

    public init() {}

    public func register<V>(_ setting: ProfileSetting<V>) {
        let entry = ProfileDefaultEntry(id: setting.id, title: setting.title, plainTitle: setting.plainTitle, alwaysUseKey: setting.alwaysUseKey) { profile, defaults in
            let result = ProfileDefaults.resolve(
                setting, choice: .profileDefault, profile: profile, alwaysUse: ProfileDefaults.alwaysUse(setting, in: defaults)
            )
            return (setting.valueTitle(result.value), result.source == .profile(profile))
        }
        if let index = entries.firstIndex(where: { $0.id == setting.id }) {
            entries[index] = entry
        } else {
            entries.append(entry)
        }
    }
}
