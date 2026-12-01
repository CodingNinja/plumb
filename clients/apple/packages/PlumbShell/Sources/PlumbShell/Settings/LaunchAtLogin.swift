import AppKit
import Foundation
import Observation
import ServiceManagement

/// Whether Plumb opens when the user logs in, as the system reports it. The setting has no copy of its own: every
/// read asks the system, so a change made in System Settings > General > Login Items shows here the next time the
/// window looks.
public enum LoginItemStatus: Equatable, Sendable {
    case off
    case on
    /// Registered, but the user has to allow it in System Settings before it takes effect.
    case needsApproval
    /// The system cannot register this build (not an installed app).
    case unavailable
}

/// The system's login item for the app itself (`SMAppService.mainApp`), behind a seam so the model is testable.
@MainActor
public protocol LoginItemControlling {
    var status: LoginItemStatus { get }
    func register() throws
    func unregister() throws
    func openSystemSettings()
}

public struct SystemLoginItem: LoginItemControlling {
    public init() {}

    public var status: LoginItemStatus {
        switch SMAppService.mainApp.status {
        case .enabled: .on
        case .requiresApproval: .needsApproval
        case .notRegistered: .off
        case .notFound: .unavailable
        @unknown default: .unavailable
        }
    }

    public func register() throws { try SMAppService.mainApp.register() }
    public func unregister() throws { try SMAppService.mainApp.unregister() }
    public func openSystemSettings() { SMAppService.openSystemSettingsLoginItems() }
}

/// The "Launch at login" row's model. Changes apply at once; a failure leaves the toggle where the system says it is.
@MainActor
@Observable
public final class LaunchAtLoginModel {
    public private(set) var status: LoginItemStatus
    /// True after a register or unregister the system refused, until the next successful change.
    public private(set) var failed = false

    @ObservationIgnored private let service: any LoginItemControlling

    public init(service: any LoginItemControlling = SystemLoginItem()) {
        self.service = service
        status = service.status
    }

    /// The toggle: on while registered, including while the user still has to approve it.
    public var isOn: Bool { status == .on || status == .needsApproval }
    public var isAvailable: Bool { status != .unavailable }

    /// Asks the system again (window shown, app active).
    public func refresh() {
        status = service.status
    }

    public func setEnabled(_ enabled: Bool) {
        guard enabled != isOn else { return }
        do {
            if enabled {
                try service.register()
            } else {
                try service.unregister()
            }
            failed = false
        } catch {
            failed = true
        }
        status = service.status
    }

    public func openSystemSettings() {
        service.openSystemSettings()
    }
}
