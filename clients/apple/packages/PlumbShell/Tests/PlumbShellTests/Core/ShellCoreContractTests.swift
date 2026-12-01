import Foundation
import PlumbClient
@testable import PlumbShell
import PlumbShellTestSupport
import Synchronization
import Testing

@Suite("ShellError")
struct ShellErrorTests {
    @Test func applicationErrorsKeepTheDaemonsCodeAndKey() {
        let rpc = RPCError(
            code: -32000,
            message: "no finding f-9",
            data: ErrorData(plumbCode: .notFound, messageKey: "error.not_found.finding", retryable: false, details: ["finding_id": "f-9"])
        )
        let error = ShellError(rpc: rpc)
        #expect(error.plumbCode == .notFound)
        #expect(error.messageKey == "error.not_found.finding")
        #expect(!error.retryable)
        #expect(error.details == ["finding_id": "f-9"])
    }

    @Test func protocolFaultsAreNotRetryable() {
        let invalid = ShellError(rpc: RPCError(code: -32602, message: "bad params"))
        #expect(invalid.plumbCode == .invalidParams)
        #expect(invalid.messageKey == ShellError.ClientKey.protocolFault)
        #expect(!invalid.retryable)
        let missing = ShellError(rpc: RPCError(code: -32601, message: "method not found"))
        #expect(missing.plumbCode == .unavailable)
        #expect(!missing.retryable)
    }

    @Test func everyCodeHasOneSentenceOfCopy() throws {
        try #require(
            ShellText.isCompiled(table: "ShellCore"),
            "ShellCore.xcstrings is not compiled into the bundle: run make test-shell (plain swift test copies catalogs without compiling them)"
        )
        var errors = PlumbCode.allKnown.map { ShellError(plumbCode: $0, messageKey: "error.x", retryable: false) }
        errors += [.connectionLost, .stopped, ShellError(plumbCode: PlumbCode(rawValue: "from_the_future"), messageKey: "error.y", retryable: false)]
        errors.append(ShellError(rpc: RPCError(code: -32700, message: "parse")))
        let sentences = errors.map { String(localized: $0.copy) }
        for sentence in sentences {
            #expect(!sentence.hasPrefix("shell.error."), "catalog key not resolved: \(sentence)")
            #expect(sentence.hasSuffix("."))
        }
        #expect(Set(sentences).count == sentences.count, "each case has its own sentence")
        #expect(ShellError.connectionLost.retryable)
        #expect(!ShellError.stopped.retryable)
    }
}

@Suite("WriteMetaFactory")
struct WriteMetaFactoryTests {
    private func counting() -> WriteMetaFactory {
        let counter = Mutex(0)
        return WriteMetaFactory {
            counter.withLock { value in
                value += 1
                return "\(value)"
            }
        }
    }

    @Test func eachIntentGetsAFreshKey() {
        let factory = counting()
        let first = factory.newWrite(repoID: "telltale")
        let second = factory.newWrite(repoID: "telltale")
        #expect(first.idempotencyKey != second.idempotencyKey)
        #expect(first.repoID == "telltale")
        #expect(first.traceID == nil)
    }

    @Test func aRetryKeepsTheKeyAndGetsANewTrace() {
        let factory = counting()
        let intent = factory.newWrite()
        let attempt1 = factory.stamped(intent)
        let attempt2 = factory.stamped(intent)
        #expect(attempt1.idempotencyKey == intent.idempotencyKey)
        #expect(attempt2.idempotencyKey == intent.idempotencyKey)
        #expect(attempt1.traceID != nil)
        #expect(attempt1.traceID != attempt2.traceID)
    }

    @Test func readsGetATraceUnlessTheyHaveOne() {
        let factory = counting()
        let fresh = factory.read(repoID: "r")
        #expect(fresh.repoID == "r")
        #expect(fresh.traceID != nil)
        #expect(fresh.idempotencyKey == nil)
        let kept = factory.read(RequestMeta(traceID: "mine"))
        #expect(kept.traceID == "mine")
    }

    @Test func defaultIDsAreUnique() {
        let factory = WriteMetaFactory()
        let keys = Set((0 ..< 100).map { _ in factory.newWrite().idempotencyKey })
        #expect(keys.count == 100)
    }
}

@Suite("ShellTopic")
struct ShellTopicTests {
    @Test func paramsMatchTheCatalogueTopics() {
        let scope = Scope(repoID: "telltale", kind: .default)
        let pairs: [(ShellTopic, Topic)] = [
            (.repos, .repos), (.reposSummary(scope), .reposSummary), (.indexProgress(repoID: nil), .indexProgress),
            (.today(repoID: "telltale"), .today), (.agentsActivity(repoID: nil), .agentsActivity), (.notifications, .notifications),
        ]
        for (shell, topic) in pairs {
            #expect(shell.topic == topic)
        }
        #expect(ShellTopic.reposSummary(scope).params == .reposSummary(ReposSummaryTopicParams(scope: scope)))
        #expect(ShellTopic.today(repoID: nil).params == .today(TodayTopicParams(repoID: nil)))
    }
}

@Suite("DemoFixtures")
struct DemoFixturesTests {
    @Test func findsTheCommittedWorld() throws {
        let fixtures = try DemoFixtures.locate()
        #expect(fixtures.root.lastPathComponent == "fixtures-demo")
        #expect(try !fixtures.data("manifest.json").isEmpty)
        #expect(try !fixtures.data("responses/shell/index.json").isEmpty)
    }

    @Test func aMissingFileFails() throws {
        let fixtures = try DemoFixtures.locate()
        #expect(throws: DemoFixtures.LocateError.fileMissing("responses/shell/no-such-file.json")) {
            try fixtures.url("responses/shell/no-such-file.json")
        }
    }

    @Test func aWrongExplicitRootFails() {
        #expect(throws: DemoFixtures.LocateError.self) {
            try DemoFixtures.locate(environment: ["PLUMB_DEMO_DATA": "/nonexistent/fixtures-demo"])
        }
    }

    @Test func noCheckoutAboveFails() {
        #expect(throws: DemoFixtures.LocateError.rootNotFound(startingAt: "/tmp/x/y.swift")) {
            try DemoFixtures.locate(filePath: "/tmp/x/y.swift", environment: [:])
        }
    }
}
