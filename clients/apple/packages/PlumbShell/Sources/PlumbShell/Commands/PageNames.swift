import Foundation

/// The one function every screen, menu, palette row, notification and setting calls to name a page (pp-17,
/// decisions/pp-17-plain-names-everywhere.md). It resolves the page's name from the table of pp-07
/// (`SidebarDestination.title(register:)`, with the lens's own terminology for the developer register), so a page has
/// exactly one name per profile everywhere and there is no second copy of the names.
///
/// `SidebarModel.title(of:)` makes the same choice for the sidebar, the window title and the breadcrumb; a view that has
/// no sidebar model calls this. A view that must re-word the moment the profile changes reads
/// `@AppStorage(ProfileDefaults.key)` and passes `PageNames.register(profile:)`.
public enum PageNames {
    /// The word register of a stored profile value (empty or unknown: the fallback profile's).
    public static func register(profile raw: String) -> WordRegister {
        (UserProfile(rawValue: raw) ?? .fallback).wordRegister
    }

    /// The register of the profile stored now (menus and notifications, which are built when asked).
    public static var currentRegister: WordRegister { ProfileDefaults.wordRegister() }

    /// The page's name in `register` under `lens`.
    public static func title(
        of destination: SidebarDestination, register: WordRegister, lens: LensDefinition = LensCatalog.build
    ) -> LocalizedStringResource {
        register == .plain ? destination.title(register: .plain) : lens.title(of: destination)
    }

    /// The page's name as a string, in `register`.
    public static func string(
        of destination: SidebarDestination, register: WordRegister, lens: LensDefinition = LensCatalog.build
    ) -> String {
        String(localized: title(of: destination, register: register, lens: lens))
    }

    /// The page's name in the profile stored now.
    public static func current(_ destination: SidebarDestination, lens: LensDefinition = LensCatalog.build) -> String {
        string(of: destination, register: currentRegister, lens: lens)
    }
}

import SwiftUI

private struct WordRegisterKey: EnvironmentKey {
    static let defaultValue: WordRegister = PageNames.currentRegister
}

extension EnvironmentValues {
    /// The word register of the chosen profile, set by a screen that follows it (`FollowsProfileWording`), so the
    /// views inside re-word the moment the profile changes.
    var wordRegister: WordRegister {
        get { self[WordRegisterKey.self] }
        set { self[WordRegisterKey.self] = newValue }
    }
}

/// Reads the stored profile and hands its word register to everything inside: wrap a screen's body with
/// `.followsProfileWording()`. The switch is immediate (the key is observed), in every window.
private struct FollowsProfileWording: ViewModifier {
    @AppStorage(ProfileDefaults.key) private var profileRaw = UserProfile.fallback.rawValue

    func body(content: Content) -> some View {
        content.environment(\.wordRegister, PageNames.register(profile: profileRaw))
    }
}

extension View {
    func followsProfileWording() -> some View { modifier(FollowsProfileWording()) }
}
