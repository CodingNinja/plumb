import Foundation
import os

/// One place for loggers. Subsystem `app.plumb`; interpolate paths with `privacy: .private` (BUILD_PROMPT §10).
public enum PlumbLog {
    public static let core = Logger(subsystem: Brand.logSubsystem, category: "core")
    public static let ui = Logger(subsystem: Brand.logSubsystem, category: "ui")
    public static let git = Logger(subsystem: Brand.logSubsystem, category: "git")
    public static let store = Logger(subsystem: Brand.logSubsystem, category: "store")
    public static let engines = Logger(subsystem: Brand.logSubsystem, category: "engines")
    public static let server = Logger(subsystem: Brand.logSubsystem, category: "server")
    public static let sync = Logger(subsystem: Brand.logSubsystem, category: "sync")
}
