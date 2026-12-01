import Darwin
@testable import Plumb
import Testing

/// The first launch after an update (V58, fp-03): `DaemonLaunchPlan.next` decides every step, so these run the plan
/// against a scripted world. Nothing here touches SMAppService, launchd or a real process.
@Suite("Daemon after an update")
struct DaemonUpdateTests {
    typealias Plan = DaemonLaunchPlan

    /// A scripted Mac: what the socket shows after each change, and what registration does.
    struct World {
        var registration: Plan.Registration
        /// What a look finds, in order; the last one repeats.
        var looks: [Plan.Serving]
        /// What registering leaves the status at.
        var afterRegister: Plan.Registration = .registered
    }

    /// Runs the plan the way `DaemonController.ensureRunning` does and returns the steps and the result.
    static func drive(_ world: World) -> (steps: [Plan.Step], result: DaemonState?) {
        var world = world
        var facts = Plan.Facts(registration: world.registration)
        var steps: [Plan.Step] = []
        for _ in 0..<16 {
            let step = Plan.next(facts)
            steps.append(step)
            switch step {
            case .register:
                facts.submitted = true
                facts.registration = world.afterRegister
            case .look:
                facts.serving = world.looks.count > 1 ? world.looks.removeFirst() : world.looks.first ?? .nothing
            case .replace, .registerAgain:
                facts.reRegistered = true
                facts.serving = nil
            case .stopLeftover:
                facts.stoppedLeftover = true
                facts.serving = nil
            case .runOwnCopy:
                facts.ranOwnCopy = true
                facts.serving = nil
            case .finish(let state):
                return (steps, state)
            }
        }
        return (steps, nil)
    }

    @Test func freshInstallRegistersAndUsesTheHelper() {
        let run = Self.drive(World(registration: .notRegistered, looks: [.bundled(500)]))
        #expect(run.steps == [.register, .look, .finish(.running(pid: 500, restarted: false))])
    }

    @Test func sameBuildUsesTheRunningHelperAsIs() {
        let run = Self.drive(World(registration: .registered, looks: [.bundled(500)]))
        #expect(run.steps == [.look, .finish(.running(pid: 500, restarted: false))])
    }

    @Test func replacedBundleReplacesTheOldDaemon() {
        let run = Self.drive(World(registration: .registered, looks: [.older(400), .bundled(500)]))
        #expect(run.steps == [.look, .replace(400), .look, .finish(.running(pid: 500, restarted: true))])
    }

    /// V58: the old daemon is stopped, launchd refuses the new helper, nothing serves. The app runs plumbd itself
    /// and reports the normal running state, never a failure, and it keeps the registration (no unregister step
    /// after the replace) so the next launch is launchd's again.
    @Test func replacedBundleWithLaunchdRefusingRunsItsOwnCopy() {
        let run = Self.drive(World(registration: .registered, looks: [.older(400), .nothing, .bundled(600)]))
        #expect(run.steps == [
            .look, .replace(400), .look, .runOwnCopy, .look, .finish(.running(pid: 600, restarted: true)),
        ])
    }

    /// The same refusal when the old daemon had already gone before this launch (launchd dropped the job).
    @Test func refusedAfterRegisteringAgainRunsItsOwnCopy() {
        let run = Self.drive(World(registration: .registered, looks: [.nothing, .nothing, .bundled(600)]))
        #expect(run.steps == [
            .look, .registerAgain, .look, .runOwnCopy, .look, .finish(.running(pid: 600, restarted: true)),
        ])
    }

    /// The launch after the refused one: the app's own copy stopped when it quit, the registration is still there,
    /// and registering again lets launchd serve.
    @Test func nextLaunchRegistersTheHelperAgain() {
        let run = Self.drive(World(registration: .registered, looks: [.nothing, .bundled(700)]))
        #expect(run.steps == [.look, .registerAgain, .look, .finish(.running(pid: 700, restarted: true))])
    }

    /// The launch after a force quit left the app's own copy running: stop it, then hand plumbd back to launchd.
    @Test func leftoverCopyIsStoppedAndLaunchdServesAgain() {
        let run = Self.drive(World(registration: .registered, looks: [.leftoverCopy(600), .nothing, .bundled(700)]))
        #expect(run.steps == [
            .look, .stopLeftover(600), .look, .registerAgain, .look, .finish(.running(pid: 700, restarted: true)),
        ])
    }

    @Test func ownCopyThatNeverServesFailsInsteadOfLooping() {
        let run = Self.drive(World(registration: .registered, looks: [.nothing]))
        #expect(run.steps.filter { $0 == .runOwnCopy }.count == 1)
        #expect(run.result == .failed("plumbd is not serving"))
    }

    @Test func approvalNeededStopsBeforeAnything() {
        #expect(Self.drive(World(registration: .requiresApproval, looks: [.nothing])).steps
            == [.finish(.requiresApproval)])
        let afterRegister = Self.drive(World(registration: .notRegistered, looks: [.nothing], afterRegister: .requiresApproval))
        #expect(afterRegister.steps == [.register, .finish(.requiresApproval)])
    }

    @Test func registrationThatDoesNotTakeFails() {
        let run = Self.drive(World(registration: .notRegistered, looks: [.nothing], afterRegister: .notRegistered))
        #expect(run.steps.first == .register)
        #expect(run.result == .failed("registering plumbd did not take"))
    }

    @Test func olderDaemonThatSurvivesReplacingFails() {
        let run = Self.drive(World(registration: .registered, looks: [.older(400)]))
        #expect(run.steps.filter { if case .replace = $0 { true } else { false } }.count == 1)
        #expect(run.result == .failed("an older plumbd (pid 400) kept serving"))
    }

    @Test func leftoverCopyThatWillNotStopFails() {
        let run = Self.drive(World(registration: .registered, looks: [.leftoverCopy(600)]))
        #expect(run.result == .failed("plumbd pid 600 did not stop"))
    }

    /// The normal connected state: an app-run copy maps to the same report as a launchd-run helper.
    @Test func ownCopyReportsTheNormalConnectedState() {
        #expect(DaemonReconnect.report(of: .running(pid: 600, restarted: true)) == .restarted)
        #expect(DaemonReconnect.report(of: .running(pid: 600, restarted: false)) == .fine)
    }
}
