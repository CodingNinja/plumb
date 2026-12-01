import Foundation

/// The defaults the word register sets (pp-07), so Settings › General's "What this changes" lists them next to the
/// folder and file page defaults. The register itself is `UserProfile.wordRegister`; these two settings only name
/// what it decides, for the person reading Settings. Neither hides anything: the technical names, the full path and
/// the branch are one hover, one inspector tab or one Copy command away (decisions/pp-07-plain-names.md).
public enum ProfileWording {
    /// What the sidebar rows, the window title and the breadcrumb are called.
    public static let pageNames = ProfileSetting<WordRegister>(
        id: "wording.pageNames",
        title: ProfileText.string("profile.wording.pageNames.title"),
        valueTitle: {
            switch $0 {
            case .plain: ProfileText.string("profile.wording.pageNames.plain")
            case .technical: ProfileText.string("profile.wording.pageNames.technical")
            }
        },
        defaultFor: { $0.wordRegister }
    )

    /// How a document's place shows on the reading page.
    public static let documentLocation = ProfileSetting<WordRegister>(
        id: "wording.documentLocation",
        title: ProfileText.string("profile.wording.documentLocation.title"),
        valueTitle: {
            switch $0 {
            case .plain: ProfileText.string("profile.wording.documentLocation.plain")
            case .technical: ProfileText.string("profile.wording.documentLocation.technical")
            }
        },
        defaultFor: { $0.wordRegister }
    )
}
