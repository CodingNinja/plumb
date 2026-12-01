import Foundation

/// The one place that decides whether a picture from the web may be fetched.
///
/// Today the Reader never fetches anything: a remote image shows its description and a
/// "not loaded" note (drawn by PlumbRender when the daemon marks the image `remoteBlocked`).
/// Any future image loader must ask `mayFetch` before it touches the network, so a repository
/// whose person has not allowed pictures from the web (`privacy.remote_images`) sends no request.
enum RemoteImageConsent {
    /// True only when the person allowed remote images for this repository and the address is a web address.
    static func mayFetch(_ source: String, allowedByPerson: Bool) -> Bool {
        guard allowedByPerson, let url = URL(string: source), let scheme = url.scheme?.lowercased() else { return false }
        return scheme == "https" || scheme == "http"
    }

    /// Plain words for the placeholder when a picture is not loaded.
    static func placeholder(description: String) -> String {
        description.isEmpty
            ? String(localized: "Picture from the web not loaded. Turn on remote images in this repository's privacy settings to show it.")
            : String(localized: "\(description): picture from the web not loaded. Turn on remote images in this repository's privacy settings to show it.")
    }
}
