import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

@MainActor
@Suite("NotificationOffer")
struct NotificationOfferTests {
    private let t0 = Date(timeIntervalSince1970: 1_800_000_000)

    private func make(settings: RecordingSettings, defaults: UserDefaults = uniqueDefaults()) -> (NotificationPermissionOffer, StubAuthorizer) {
        let auth = StubAuthorizer(.notDetermined)
        return (NotificationPermissionOffer(authorizing: auth, defaults: defaults, clock: MovableClock(t0), settings: settings), auth)
    }

    @Test("accepting turns notifications on in the daemon and asks the system")
    func acceptTurnsOn() async {
        let settings = RecordingSettings()
        let (offer, auth) = make(settings: settings)
        #expect(await offer.accept())
        #expect(settings.enabled == [true])
        #expect(auth.requests == 1)
        #expect(offer.state == .hidden)
    }

    @Test("accepting still asks the system when the daemon cannot be written")
    func acceptSurvivesWriteFailure() async {
        let settings = RecordingSettings()
        settings.failing = true
        let (offer, auth) = make(settings: settings)
        #expect(await offer.accept())
        #expect(auth.requests == 1)
    }

    @Test("dismissing writes nothing and leaves notifications off")
    func dismissWritesNothing() async {
        let settings = RecordingSettings()
        let (offer, auth) = make(settings: settings)
        offer.dismiss()
        #expect(settings.enabled.isEmpty)
        #expect(auth.requests == 0)
    }
}
