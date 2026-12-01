/// The product name lives here and in `PRODUCT_NAME` / bundle ids in `clients/apple/project.yml` only (APP_DESIGN §0).
public enum Brand {
    public static let name = "Plumb"
    public static let tagline = "Keep your repository's knowledge true."
    public static let bundleIDPrefix = "app.plumb"
    /// Log subsystem for every `os.Logger` (BUILD_PROMPT §10: subsystem `app.plumb`).
    public static let logSubsystem = "app.plumb"
}
