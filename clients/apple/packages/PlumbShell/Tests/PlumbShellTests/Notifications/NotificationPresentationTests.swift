import Foundation
import PlumbClient
@testable import PlumbShell
import Testing

@Suite("Notification presentation and routing")
struct NotificationPresentationTests {
    @Test("title and body stay verbatim; thread is the repository id")
    func verbatim() {
        let n = makeNotification("n_1", title: "telltale · CLAUDE.md points at deleted code", repoID: "r_9", url: "plumb://repo/r_9/today")
        let p = NotificationPresentation(n, canOpenInEditor: false)
        #expect(p.title == n.title)
        #expect(p.body == n.body)
        #expect(p.threadIdentifier == "r_9")
        #expect(p.userInfo == [NotificationPresentation.linkKey: "plumb://repo/r_9/today", NotificationPresentation.repoKey: "r_9"])
    }

    @Test("a combined summary is on the 'all' thread")
    func combinedThread() {
        let n = makeNotification("n_1", category: .dailySummary, repoID: nil, url: "plumb://today")
        let p = NotificationPresentation(n, canOpenInEditor: true)
        #expect(p.threadIdentifier == "all")
        #expect(p.userInfo == [NotificationPresentation.linkKey: "plumb://today"])
    }

    @Test("interruption: active only for active; passive and unknown values are passive; no other level exists")
    func levels() {
        #expect(NotificationPresentation.level(.active) == .active)
        #expect(NotificationPresentation.level(.passive) == .passive)
        #expect(NotificationPresentation.level(Interruption(rawValue: "time_sensitive")) == .passive)
        #expect(NotificationPresentation.level(Interruption(rawValue: "critical")) == .passive)
        #expect(NotificationPresentation.level(Interruption(rawValue: "")) == .passive)
    }

    @Test("one category per rule; Open in Editor needs a document and a local root")
    func categoriesAndActions() {
        let ids = Set(NotificationCategory.allKnown.map { NotificationPresentation.categoryIdentifier($0, openInEditor: false) })
        #expect(ids.count == NotificationCategory.allKnown.count)
        let doc = makeNotification("n_1", category: .sourceOfTruthBroken, docUID: "d_1")
        let withEditor = NotificationPresentation(doc, canOpenInEditor: true)
        #expect(withEditor.actions == [.review, .openInEditor])
        #expect(withEditor.categoryIdentifier == "plumb.source_of_truth_broken.editor")
        #expect(withEditor.userInfo[NotificationPresentation.docKey] == "d_1")
        #expect(NotificationPresentation(doc, canOpenInEditor: false).actions == [.review])
        let noDoc = makeNotification("n_2", category: .dejaVu)
        #expect(NotificationPresentation(noDoc, canOpenInEditor: true).actions == [.review])
        #expect(NotificationPresentation(noDoc, canOpenInEditor: true).categoryIdentifier == "plumb.deja_vu")
    }

    @Test("deep links route to the window route that shows them")
    func routes() {
        func route(_ url: String, repoID: String? = nil) -> WindowRoute {
            NotificationRouting.route(for: DeepLink(url: url, repoID: repoID))
        }
        #expect(route("plumb://today") == WindowRoute(repo: .all))
        #expect(route("plumb://repo/r_1/today", repoID: "r_1") == WindowRoute(repo: .repo(id: "r_1")))
        #expect(route("plumb://repo/r_1/today/i_5", repoID: "r_1") == WindowRoute(repo: .repo(id: "r_1")))
        #expect(route("plumb://repo/r_1/doc/d_1#intro").destination == .documents)
        #expect(route("plumb://repo/r_1/finding/abc").repo == .repo(id: "r_1"))
        #expect(route("plumb://proposal/p_1") == WindowRoute(repo: .all))
        #expect(route("garbage", repoID: "r_2") == WindowRoute(repo: .repo(id: "r_2")))
        #expect(route("garbage") == WindowRoute(repo: .all))
    }
}

@MainActor
@Suite("NotificationPermissionOffer")
struct NotificationPermissionOfferTests {
    private let day1 = Date(timeIntervalSince1970: 1_800_000_000)

    private var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(secondsFromGMT: 0) ?? .gmt
        return calendar
    }

    private func make(_ status: NotificationAuthorization = .notDetermined, defaults: UserDefaults = uniqueDefaults(), clock: MovableClock? = nil)
        -> (NotificationPermissionOffer, StubAuthorizer, MovableClock, UserDefaults)
    {
        let clock = clock ?? MovableClock(day1)
        let auth = StubAuthorizer(status)
        return (NotificationPermissionOffer(authorizing: auth, defaults: defaults, clock: clock, calendar: calendar), auth, clock, defaults)
    }

    @Test("never on day 1, never asks the system by itself; offered from day 2")
    func dayTwo() async {
        let (offer, auth, clock, _) = make()
        await offer.refresh()
        #expect(offer.state == .hidden)
        #expect(offer.firstUse == day1)
        clock.set(day1 + 3600)
        await offer.refresh()
        #expect(offer.state == .hidden)
        clock.set(day1 + 24 * 3600)
        await offer.refresh()
        #expect(offer.state == .offered)
        #expect(auth.requests == 0)
    }

    @Test("first use is stored once, across launches")
    func firstUseStored() async {
        let defaults = uniqueDefaults()
        let first = make(defaults: defaults)
        await first.0.refresh()
        let later = MovableClock(day1 + 5 * 24 * 3600)
        let second = make(defaults: defaults, clock: later)
        await second.0.refresh()
        #expect(second.0.firstUse == day1)
        #expect(second.0.state == .offered)
    }

    @Test("accepting asks for permission once and hides the offer")
    func accept() async {
        let (offer, auth, clock, _) = make()
        await offer.refresh()
        clock.set(day1 + 2 * 24 * 3600)
        await offer.refresh()
        #expect(await offer.accept())
        #expect(auth.requests == 1)
        #expect(offer.state == .hidden)
        await offer.refresh()
        #expect(offer.state == .hidden, "granted: nothing left to offer")
    }

    @Test("a dismissal is remembered across launches")
    func dismissal() async {
        let defaults = uniqueDefaults()
        let (offer, auth, clock, _) = make(defaults: defaults)
        await offer.refresh()
        clock.set(day1 + 2 * 24 * 3600)
        await offer.refresh()
        offer.dismiss()
        #expect(offer.state == .hidden)
        let relaunched = make(defaults: defaults, clock: clock)
        await relaunched.0.refresh()
        #expect(relaunched.0.state == .hidden)
        #expect(auth.requests == 0)
    }

    @Test("already granted or denied by the system: no offer")
    func systemAnswered() async {
        for status in [NotificationAuthorization.granted, .denied] {
            let (offer, _, clock, _) = make(status)
            await offer.refresh()
            clock.set(day1 + 3 * 24 * 3600)
            await offer.refresh()
            #expect(offer.state == .hidden)
        }
    }
}
