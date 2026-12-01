@testable import EntropyCore
import Foundation
import Testing

@Suite("Core primitives")
struct PrimitivesTests {
    @Test("SplitMix64 matches the published reference sequence for seed 1234567")
    func splitMixReference() {
        var mixer = SplitMix64(seed: 1_234_567)
        #expect([mixer.next(), mixer.next(), mixer.next()]
            == [6_457_827_717_110_365_317, 3_203_168_211_198_807_973, 9_817_491_932_198_370_423])
    }

    @Test("xoshiro256** matches the reference sequence from state (1, 2, 3, 4)")
    func xoshiroReference() {
        var rng = SeededRNG(state: (1, 2, 3, 4))
        #expect([rng.next(), rng.next(), rng.next(), rng.next()]
            == [11520, 0, 1_509_978_240, 1_215_971_899_390_074_240])
    }

    @Test("Seeded streams are stable golden values and independent per label")
    func seededGolden() {
        var first = SeededRNG(seed: 42)
        var again = SeededRNG(seed: 42)
        let values = (0 ..< 4).map { _ in first.next() }
        #expect(values == (0 ..< 4).map { _ in again.next() })
        var labelled = SeededRNG(seed: 42, label: "authors")
        var other = SeededRNG(seed: 42, label: "schedule")
        #expect(labelled.next() != other.next())
        #expect(FNV1a.hash64("") == 0xCBF2_9CE4_8422_2325)
        #expect(FNV1a.hash64("a") == 0xAF63_DC4C_8601_EC8C)
    }

    @Test("Bounded integers stay in range and cover it")
    func bounded() {
        var rng = SeededRNG(seed: 7)
        var seen = Set<Int>()
        for _ in 0 ..< 2000 {
            let value = rng.int(in: 1 ... 6)
            #expect((1 ... 6).contains(value))
            seen.insert(value)
        }
        #expect(seen.count == 6)
        #expect(rng.shuffled(Array(0 ..< 10)).sorted() == Array(0 ..< 10))
    }

    @Test("Blob ids equal git hash-object for SHA-1 and SHA-256")
    func blobOIDs() {
        #expect(GitObject.blobOID(Data()) == "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391")
        #expect(GitObject.blobOID(Data("hello\n".utf8)) == "ce013625030ba8dba906f756967f9e9ca394464a")
        #expect(GitObject.blobOID(Data(), format: .sha256)
            == "473a0f4c3be8a93681a267e3b1e9a7dcda1185436fe141f7749120a303721813")
    }

    @Test("Doc ids follow the d_/b_ formulas (values computed independently)")
    func docIDs() {
        #expect(DocID.committed(originCommitOID: "abc123", originPath: "docs/a.md") == "d_bktsg4xelvutsdyr6u2p")
        #expect(DocID.branchOnly(repoID: "repo-1", path: "docs/b.md", firstCommitOID: "def456")
            == "b_b5urpyog3hhuzeyqzajf")
        let uuid = DerivedUUID.repository(seed: 42, repo: "telltale")
        #expect(uuid == DerivedUUID.repository(seed: 42, repo: "telltale"))
        #expect(uuid != DerivedUUID.repository(seed: 43, repo: "telltale"))
        #expect(uuid.count == 36 && Array(uuid)[14] == "8")
    }

    @Test("Canonical JSON sorts keys, keeps integers and ends with a newline")
    func canonicalJSON() throws {
        let value: JSONValue = ["b": [1, "x/y"], "a": ["é": true, "Z": .null], "c": 0.7]
        let text = try String(decoding: CanonicalJSON.serialize(value), as: UTF8.self)
        #expect(text == """
        {
          "a": {
            "Z": null,
            "é": true
          },
          "b": [
            1,
            "x/y"
          ],
          "c": 0.7
        }

        """)
        let seed = LedgerSeed(scenario: "s", repo: "telltale", seed: UInt64.max)
        let encoded = try String(decoding: CanonicalJSON.encode(seed), as: UTF8.self)
        #expect(encoded.contains("\"generator_version\": 3"))
        #expect(encoded.contains("\"display_name\": \"telltale\""))
    }

    @Test("The schedule has exactly the requested commits, in order, at most 6 a day, inside 14 months")
    func schedule() throws {
        var rng = SeededRNG(seed: 42, label: "schedule:telltale")
        let config = ScheduleConfig()
        let dates = try Schedule.make(count: 420, config: config, rng: &rng)
        #expect(dates.count == 420)
        #expect(dates == dates.sorted())
        #expect(dates.first.map { $0 >= config.start && $0 < config.start + 86400 } == true)
        #expect(dates.last.map { $0 < 1_793_491_200 } == true) // 2026-11-01T00:00Z
        let perDay = Dictionary(grouping: dates, by: { ($0 - config.start) / 86400 }).mapValues(\.count)
        #expect(perDay.values.allSatisfy { (1 ... 6).contains($0) })
        #expect(perDay.count < Schedule.dayCount(config))
    }

    @Test("Doc signatures: frontmatter and whitespace do not change the normalised hash")
    func signatures() {
        let plain = DocSignature.normalizedSHA256(Data("# Title\n\nSome   text here.\n".utf8))
        let fronted = DocSignature.normalizedSHA256(Data("---\ntitle: x\n---\n# Title\nSome text\there.".utf8))
        #expect(plain == fronted)
        #expect(DocSignature.shingles("One, two three four five six!") == ["one two three four five",
                                                                            "two three four five six"])
        let same = DocSignature.jaccard("a b c d e f g", "a b c d e f g")
        #expect(same.jaccard == 1 && same.containmentOfA == 1)
        #expect(DocSignature.anchorSignature("a b c d e f g").count == 16)
    }

    @Test("Registry: every §15.4 scenario is registered exactly once; later profiles are refused")
    func registry() throws {
        let names = try Registry.m1Profiles.flatMap { try Registry.scenarioNames(profile: $0) }
        let expected = [
            "architectureFamily", "exactAndNearDupes", "brokenLinks", "deletedReferences", "agentInstructions",
            "orphansAndIsland", "adrChain", "completedPlan", "investigationWithIdeas", "claimValues",
            "certaintyEscalation", "manifestFacts", "agentBurst", "renameRewrite", "branches", "coChange",
            "qualityGate", "secrets", "injection", "refusals", "nonMarkdown", "squashMergeAgentBranch",
            "rebaseAgentBranch", "shallowThenUnshallow", "filterRepoRewrite", "premiseRefusal", "alignmentArea",
            "transcriptBeliefTrace", "epistemicVocabulary", "injectionNames", "sparseCheckout", "partialClone",
            "caseOnlyRename", "generatedDocs", "nestedRepo", "encodings", "hugeDoc", "lfsPointers", "sha256Repo",
            "bareWithWorktrees", "movedRepo", "futureCommits", "nonEnglish", "dubiousOwnership",
        ]
        #expect(Set(names) == Set(expected + ["telltaleBase"]))
        #expect(names.count == Set(names).count)
        for name in Registry.laterProfiles {
            #expect(throws: OutputError.self) { try Registry.profile(named: name) }
        }
        #expect(throws: OutputError.self) { try Registry.profile(named: "nope") }
    }
}
