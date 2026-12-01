import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Testing

/// Every exported answer and every event script decodes to the generated types the shell uses, so the fixture
/// backend and the real daemon can never drift apart unnoticed.
@Suite("Fixture parity")
struct FixtureParityTests {
    private func backend() throws -> FixtureShellBackend {
        try FixtureShellBackend(fixtures: DemoFixtures.locate())
    }

    @Test("every exported answer decodes to its generated result type")
    func answersDecode() throws {
        let backend = try backend()
        let decoder = PlumbCoding.makeDecoder()
        #expect(backend.calls.count > 100)
        var methods: Set<String> = []
        for call in backend.calls {
            let data = try backend.answerData(call)
            methods.insert(call.method)
            if call.isError {
                let error = try decoder.decode(RPCError.self, from: data)
                #expect(error.data != nil, "error answer \(call.file) carries no plumb_code")
                continue
            }
            switch call.method {
            case PlumbMethod.reposList: _ = try decoder.decode(ReposListResult.self, from: data)
            case PlumbMethod.reposSummary: _ = try decoder.decode(ReposSummary.self, from: data)
            case PlumbMethod.scopesList: _ = try decoder.decode(ScopesListResult.self, from: data)
            case PlumbMethod.todayGet: _ = try decoder.decode(TodaySummary.self, from: data)
            case PlumbMethod.todayList: _ = try decoder.decode(TodayListResult.self, from: data)
            case PlumbMethod.findingsList: _ = try decoder.decode(FindingsListResult.self, from: data)
            case PlumbMethod.findingsGet: _ = try decoder.decode(FindingDetail.self, from: data)
            default: Issue.record("no result type known for exported method \(call.method)")
            }
        }
        #expect(methods == [
            PlumbMethod.reposList, PlumbMethod.reposSummary, PlumbMethod.scopesList, PlumbMethod.todayGet,
            PlumbMethod.todayList, PlumbMethod.findingsList, PlumbMethod.findingsGet,
        ])
    }

    @Test("every error answer maps to a ShellError with a catalog message key")
    func errorsMap() throws {
        let backend = try backend()
        let decoder = PlumbCoding.makeDecoder()
        let errors = try backend.calls.filter(\.isError).map { try ShellError(rpc: decoder.decode(RPCError.self, from: backend.answerData($0))) }
        #expect(errors.count == 3)
        #expect(errors.allSatisfy { !$0.messageKey.isEmpty && !$0.messageKey.hasPrefix("client.") })
    }

    @Test("every event script's snapshot and events decode, with seq counting up from 1")
    func scriptsDecode() throws {
        let fixtures = try DemoFixtures.locate()
        let decoder = PlumbCoding.makeDecoder()
        var scripted = 0
        for (topic, path) in FixtureShellBackend.defaultScripts {
            let lines = try fixtures.data("events/shell/\(path)").split(separator: UInt8(ascii: "\n"))
            let snapshot = try decoder.decode(SubscribeResult.self, from: Data(#require(lines.first)))
            #expect(snapshot.topic.rawValue == topic, "\(path) is the script of \(snapshot.topic.rawValue)")
            for (index, line) in lines.dropFirst().enumerated() {
                let event = try decoder.decode(SubEventParams.self, from: Data(line))
                #expect(event.seq == Int64(index + 1))
                scripted += 1
            }
        }
        #expect(scripted > 10)
    }
}
