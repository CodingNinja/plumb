import Foundation
import os
import PlumbClient
@testable import PlumbRender
import Testing

/// Verify, Record as refuted, finding and claim actions, undo and the validity flip on the subscription, against the
/// recorded fixtures with the write ops answered the way plumbd answers them.
@Suite("ReaderSession intents")
@MainActor
struct ReaderSessionIntentTests {
    private func event(_ seq: Int64, _ data: EventData) -> PlumbSubscriptionUpdate {
        .event(SubEventParams(sub: "sub-1", seq: seq, cursor: "\(seq)", data: data))
    }

    // MARK: Verify

    @Test func theVerifyDraftListsTheDependenciesWithTheDefaultOnesChecked() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        let draft = try await harness.session.verifyDraft()
        #expect(draft.headCommit == "4ed00099eb5a96ac8320a2f027f91428bdd1d494")
        #expect(draft.dependencies.count == 6)
        #expect(draft.dependencies.allSatisfy { $0.kind == .file })
        let optional = try #require(draft.dependencies.first { $0.optional })
        #expect(!draft.selected.contains(optional.dependencyID))
        #expect(draft.selected.count == 5)
        var edited = draft
        edited.toggle(optional.dependencyID)
        #expect(edited.selected.contains(optional.dependencyID))
        edited.toggle("dep_not_offered")
        #expect(!edited.selected.contains("dep_not_offered"))
        // The Lock tab holds what the sheet loaded.
        #expect(harness.session.panels?.verification?.proposal.headCommit == draft.headCommit)
        #expect(await harness.backend.callCount("documents.verification") == 1)
    }

    @Test func verifySendsTheChosenDependenciesAndStampsTheSeal() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimControl)
        #expect(session.seal == nil)
        var draft = try await session.verifyDraft()
        draft.note = "  Checked against the code  "
        let ids = draft.selectedIDs
        let result = try await session.verify(dependencyIDs: ids, note: draft.note, against: draft.headCommit)

        let sent = try #require(await harness.backend.requests("documents.verify", as: DocumentsVerifyParams.self).first)
        #expect(sent.docUID == DemoDocs.trimControl)
        #expect(sent.commit == draft.headCommit)
        #expect(sent.dependencyIds == ids)
        #expect(sent.note == "Checked against the code")
        #expect(sent.meta.repoID == DemoDocs.scope.repoID)
        #expect(!sent.meta.idempotencyKey.isEmpty)

        #expect(result.validity.state == .verifiedCurrent)
        #expect(session.detail?.clocks.validity.state == .verifiedCurrent)
        #expect(session.detail?.tabCounts.lock == Int64(ids.count))
        let seal = try #require(session.seal)
        #expect(seal.commit == draft.headCommit)
        #expect(seal.shortCommit == "4ed0009")
        #expect(seal.byYou)
        #expect(seal.text.contains("4ed0009"))
        #expect(seal.text.contains("by you"))
        #expect(session.panels?.verification?.lockfile?.entries.count == ids.count)
        #expect(session.panels?.baselineGeneration == 1)
        #expect(session.lastJudgment?.id == result.judgmentID)
        #expect(session.lastJudgment?.kind == .verification)
        #expect(session.canUndoLastJudgment)
        #expect(session.intentPhase == .idle)
    }

    @Test func verifyWithoutADraftFetchesTheHeadCommitItself() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimControl)
        try await harness.session.verify(dependencyIDs: ["dep_c0572150b0"])
        let sent = try #require(await harness.backend.requests("documents.verify", as: DocumentsVerifyParams.self).first)
        #expect(sent.commit == "4ed00099eb5a96ac8320a2f027f91428bdd1d494")
        #expect(sent.note == nil)
    }

    @Test func verifyResetsTheClaimPinsTheResultNames() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        let plain = try FixtureReaderBackend()
        let verified = OSAllocatedUnfairLock(initialState: false)
        await harness.backend.onOverlays { params in
            var overlays = try await plain.documentsOverlays(params)
            if verified.withLock({ $0 }) {
                overlays.overlays = overlays.overlays.map { overlay in
                    var next = overlay
                    if next.claimStatus == .evidenceChanged {
                        next.claimStatus = .supported
                    }
                    return next
                }
            }
            return overlays
        }
        await harness.open(DemoDocs.trimReadme)
        let before = session.overlays.filter { $0.state == .claim(.evidenceChanged) }.count
        #expect(before > 0)
        await harness.backend.on("documents.verify", DocumentsVerifyParams.self) { params in
            verified.withLock { $0 = true }
            let me = ActorInfo(kind: .human, name: "you", isYou: true)
            let at = Date(timeIntervalSince1970: 1_700_000_100)
            return VerifyResult(
                judgmentID: "j_1",
                applied: [AppliedJudgment(targetKind: .verification, targetID: params.docUID, effect: "verified_current"),
                          AppliedJudgment(targetKind: .claim, targetID: DemoDocs.unverifiedClaim, effect: "pin_reset")],
                undoUntil: nil, lockfile: Lockfile(commit: params.commit, verifiedAt: at, by: me, entries: []),
                validity: ValidityInfo(
                    state: .verifiedCurrent,
                    basis: .observed,
                    verified: VerificationStamp(commit: params.commit, verifiedAt: at, by: me),
                    diverged: 0
                )
            )
        }
        try await session.verify(dependencyIDs: [], against: "abc")
        #expect(session.overlays.filter { $0.state == .claim(.evidenceChanged) }.isEmpty)
        #expect(session.hasPendingUpdates == false)
        #expect(session.lastJudgment?.undoUntil == nil)
    }

    @Test func aRetryAfterAnUnknownOutcomeKeepsTheIdempotencyKey() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimControl)
        await harness.backend.failNext("documents.verify", PlumbClientError.connectionLost(WebSocketCloseInfo(code: 1006, reason: "gone", byPeer: true)))
        await #expect(throws: ReaderError.self) { try await session.verify(dependencyIDs: ["dep_c0572150b0"], note: "n") }
        guard case let .failed(error) = session.intentPhase else { Issue.record("expected a failed phase"); return }
        #expect(error.kind == .connectionLost)
        try await session.verify(dependencyIDs: ["dep_c0572150b0"], note: "n")
        let sent = await harness.backend.requests("documents.verify", as: DocumentsVerifyParams.self)
        #expect(sent.count == 2)
        #expect(sent[0].meta.idempotencyKey == sent[1].meta.idempotencyKey)
        #expect(await harness.backend.applied["documents.verify"] == 1)
        // Another Verify is another intent: a new key.
        try await session.verify(dependencyIDs: ["dep_c0572150b0", "dep_677a50569d"], note: "n")
        let all = await harness.backend.requests("documents.verify", as: DocumentsVerifyParams.self)
        #expect(all[2].meta.idempotencyKey != all[0].meta.idempotencyKey)
    }

    @Test func aRefusedVerifyKeepsTheStateAndTakesANewKeyNextTime() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimControl)
        // Human only (AM1 5.6): a non-human caller is refused.
        await harness.backend.failNext("documents.verify", rpcError(.forbidden, key: "error.forbidden"))
        await #expect(throws: ReaderError.self) { try await session.verify(dependencyIDs: ["dep_c0572150b0"], against: "abc") }
        guard case let .failed(error) = session.intentPhase else { Issue.record("expected a failed phase"); return }
        #expect(error.kind == .forbidden)
        #expect(error.message == "You don't have access to this document.")
        #expect(session.seal == nil)
        #expect(session.lastJudgment == nil)
        #expect(session.panels?.baselineGeneration == 0)
        try await session.verify(dependencyIDs: ["dep_c0572150b0"], against: "abc")
        let sent = await harness.backend.requests("documents.verify", as: DocumentsVerifyParams.self)
        #expect(sent[0].meta.idempotencyKey != sent[1].meta.idempotencyKey)
    }

    @Test func aMovedHeadSaysSoAndOffersNoSeal() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimControl)
        await harness.backend.failNext("documents.verify", rpcError(.conflict, key: "error.verify.head_moved"))
        do {
            try await session.verify(dependencyIDs: ["dep_c0572150b0"], against: "old")
            Issue.record("expected a conflict")
        } catch let error as ReaderError {
            #expect(error.kind == .conflict)
            #expect(error.message == "The repository moved on. Open Verify again.")
        }
        #expect(session.seal == nil)
    }

    // MARK: Record as refuted

    @Test func theRefuteDraftIsPrefilledFromTheClaim() async throws {
        let harness = try ReaderHarness()
        await harness.open(DemoDocs.trimReadme)
        let draft = try await harness.session.refuteDraft(claimID: DemoDocs.unverifiedClaim)
        #expect(draft.subject == "kRateHz")
        #expect(draft.predicate == "is documented as")
        #expect(draft.object == "- The trim loop runs at 10 Hz (`kRateHz`).")
        #expect(draft.repoID == DemoDocs.scope.repoID)
        #expect(draft.reason.isEmpty)
        #expect(!draft.canRecord)
    }

    @Test func aReasonIsRequiredToRecordARefutation() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimReadme)
        var draft = try await session.refuteDraft(claimID: DemoDocs.unverifiedClaim)
        draft.reason = "   "
        do {
            try await session.refute(draft)
            Issue.record("expected the reason to be required")
        } catch let error as ReaderError {
            #expect(error.message == "Add a reason before recording this as refuted.")
        }
        #expect(await harness.backend.requests("refutations.record", as: RefutationsRecordParams.self).isEmpty)
    }

    @Test func recordingARefutationMakesTheClaimRefuted() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimReadme)
        var draft = try await session.refuteDraft(claimID: DemoDocs.unverifiedClaim)
        draft.reason = "The loop runs at 20 Hz."
        draft.correctStatement = "kRateHz: 20 Hz"
        let result = try await session.refute(draft)
        let sent = try #require(await harness.backend.requests("refutations.record", as: RefutationsRecordParams.self).first)
        #expect(sent.repoID == DemoDocs.scope.repoID)
        #expect(sent.claimID == DemoDocs.unverifiedClaim)
        #expect(sent.subject == "kRateHz")
        #expect(sent.reason == "The loop runs at 20 Hz.")
        #expect(sent.correctStatement == "kRateHz: 20 Hz")
        #expect(sent.meta.repoID == DemoDocs.scope.repoID)
        #expect(!sent.meta.idempotencyKey.isEmpty)
        let claim = try #require(session.panels?.claims[DemoDocs.unverifiedClaim])
        #expect(claim.status == .refuted)
        #expect(claim.refutation?.reason == "The loop runs at 20 Hz.")
        #expect(claim.refutation?.by.isYou == true)
        #expect(session.lastJudgment?.id == result.judgmentID)
        #expect(session.lastJudgment?.kind == .refutation)
    }

    @Test func aBlankCorrectStatementIsNotSentAndARetryKeepsTheKey() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimReadme)
        var draft = try await session.refuteDraft(claimID: DemoDocs.unverifiedClaim)
        draft.reason = "Wrong rate."
        await harness.backend.failNext("refutations.record", rpcError(.unavailable, key: "error.unavailable", retryable: true))
        await #expect(throws: ReaderError.self) { try await session.refute(draft) }
        try await session.refute(draft)
        let sent = await harness.backend.requests("refutations.record", as: RefutationsRecordParams.self)
        #expect(sent.count == 2)
        #expect(sent[0].correctStatement == nil)
        #expect(sent[0].meta.idempotencyKey == sent[1].meta.idempotencyKey)
    }

    @Test func aClaimAlreadyRefutedIsAConflict() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimReadme)
        var draft = try await session.refuteDraft(claimID: DemoDocs.unverifiedClaim)
        draft.reason = "Wrong."
        await harness.backend.failNext("refutations.record", rpcError(.conflict, key: "error.refutation.exists"))
        do {
            try await session.refute(draft)
            Issue.record("expected a conflict")
        } catch let error as ReaderError {
            #expect(error.kind == .conflict)
            #expect(error.message == "This claim is already recorded as refuted.")
        }
        #expect(session.panels?.claims[DemoDocs.unverifiedClaim]?.status == .evidenceChanged)
    }

    // MARK: Findings and claims

    @Test func aFindingOffersTheActionsItsNextStatesAllow() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        let finding = try await session.loadFinding(DemoDocs.ratesFinding)
        #expect(finding.finding.state == .confirmed)
        // Confirmed already: "It's wrong now" would set nothing.
        #expect(session.availableActions(for: finding) == [.stillTrue, .describesPast])
        #expect(ReaderFindingAction.allCases.map(\.judgment) == [.verifiedCorrect, .confirmed, .historical])
        #expect(ReaderFindingAction.allCases.map(\.localizedTitle) == ["Still true", "It's wrong now", "Describes an earlier version"])
        #expect(try await session.fixPrompt(findingID: DemoDocs.ratesFinding) == finding.fixPrompt)
        #expect(await harness.backend.callCount("findings.get") == 1)
    }

    @Test func aFindingActionSendsTheStateTheEvidenceHashAndAKey() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        let finding = try await session.loadFinding(DemoDocs.ratesFinding)
        let result = try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding, reason: " fine ")
        let sent = try #require(await harness.backend.requests("findings.setState", as: FindingsSetStateParams.self).first)
        #expect(sent.findingIds == [DemoDocs.ratesFinding])
        #expect(sent.state == .verifiedCorrect)
        #expect(sent.reason == "fine")
        #expect(sent.extent == .item)
        #expect(sent.expectedEvidenceHash == [DemoDocs.ratesFinding: finding.evidenceHash])
        #expect(sent.meta.repoID == DemoDocs.scope.repoID)
        #expect(!sent.meta.idempotencyKey.isEmpty)
        #expect(session.lastJudgment?.id == result.judgmentID)
        #expect(session.lastJudgment?.kind == .finding)
        // The card is read again next time: the finding is no longer what it was.
        #expect(session.panels?.findingDetails[DemoDocs.ratesFinding] == nil)
    }

    @Test func aFindingThatChangedAsksToReviewAgain() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        _ = try await session.loadFinding(DemoDocs.ratesFinding)
        await harness.backend.failNext("findings.setState", rpcError(.conflict, key: "error.finding_changed"))
        do {
            try await session.apply(.describesPast, toFinding: DemoDocs.ratesFinding)
            Issue.record("expected a conflict")
        } catch let error as ReaderError {
            #expect(error.kind == .conflict)
            #expect(error.message == "This changed since you opened it. Review it again.")
        }
        guard case let .failed(error) = session.intentPhase else { Issue.record("expected a failed phase"); return }
        #expect(error.message == "This changed since you opened it. Review it again.")
        #expect(session.lastJudgment == nil)
        #expect(session.panels?.findingDetails[DemoDocs.ratesFinding] == nil)
        _ = try await session.loadFinding(DemoDocs.ratesFinding)
        #expect(await harness.backend.callCount("findings.get") == 2)
    }

    @Test func aFindingActionRefusedForANonHumanKeepsEverythingAsItWas() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        await harness.backend.failNext("findings.setState", rpcError(.forbidden, key: "error.forbidden"))
        do {
            try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding)
            Issue.record("expected a refusal")
        } catch let error as ReaderError {
            #expect(error.kind == .forbidden)
        }
        #expect(session.lastJudgment == nil)
        #expect(session.panels?.findingDetails[DemoDocs.ratesFinding] != nil)
    }

    @Test func aFindingJudgmentAndItsUndoDropTheCachedClaimCards() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        _ = try await session.loadClaim(DemoDocs.ratesClaim)
        #expect(session.panels?.claims[DemoDocs.ratesClaim] != nil)
        try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding)
        #expect(session.panels?.claims.isEmpty == true)
        _ = try await session.loadClaim(DemoDocs.ratesClaim)
        #expect(session.panels?.claims[DemoDocs.ratesClaim] != nil)
        #expect(try await session.undoLastJudgment())
        #expect(session.panels?.claims.isEmpty == true)
    }

    @Test func aVerifyDropsThePeeksAndClaimCardsReadAgainstTheOldBaseline() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimControl)
        let panels = try #require(session.panels)
        _ = await panels.codePeek(path: "Sources/EngineTrim/TrimGovernor.swift")
        #expect(await harness.backend.callCount("code.peek") == 1)
        let draft = try await session.verifyDraft()
        _ = try await session.verify(dependencyIDs: draft.selectedIDs, note: nil, against: draft.headCommit)
        #expect(panels.peeks.isEmpty)
        #expect(panels.claims.isEmpty)
        _ = await panels.codePeek(path: "Sources/EngineTrim/TrimGovernor.swift")
        #expect(await harness.backend.callCount("code.peek") == 2)
    }

    @Test func aClaimActionJudgesTheClaimsFindingWithItsOwnMapping() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        try await session.apply(.describesPast, toClaim: DemoDocs.ratesClaim)
        let sent = try #require(await harness.backend.requests("findings.setState", as: FindingsSetStateParams.self).first)
        #expect(sent.findingIds == [DemoDocs.ratesFinding])
        #expect(sent.state == .historical)
        #expect(session.panels?.claims[DemoDocs.ratesClaim] == nil)
    }

    @Test func aClaimWithNoFindingHasNothingToJudge() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimReadme)
        do {
            try await session.apply(.stillTrue, toClaim: DemoDocs.unverifiedClaim)
            Issue.record("expected nothing to judge")
        } catch let error as ReaderError {
            #expect(error.message == "This claim has nothing to judge yet.")
        }
        #expect(await harness.backend.requests("findings.setState", as: FindingsSetStateParams.self).isEmpty)
    }

    @Test func aJudgmentUpdatesTheLoadedFindingRows() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        let detail = try CoreFixtures.decode(FindingDetail.self, "responses/shell/findings.get/\(DemoDocs.ratesFinding).json")
        let row = detail.finding
        await harness.backend.on("findings.list", FindingsListParams.self) { _ in
            FindingsListResult(
                findings: [row],
                counts: FindingCounts(
                    confirmed: 1,
                    suspected: 0,
                    historical: 0,
                    intentionalException: 0,
                    dismissed: 0,
                    verifiedCorrect: 0,
                    resolved: 0,
                    suppressed: 0
                ),
                meta: detail.meta
            )
        }
        let rows = try #require(session.panels?.findings)
        await rows.load()
        #expect(rows.items.first?.state == .confirmed)
        try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding)
        #expect(rows.items.first?.state == .verifiedCorrect)
    }

    // MARK: Undo

    @Test func undoSendsTheJudgmentIdWhileTheWindowIsOpen() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        let result = try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding)
        #expect(session.canUndoLastJudgment)
        let undone = try await session.undoLastJudgment()
        #expect(undone)
        let sent = try #require(await harness.backend.requests("judgments.undo", as: JudgmentsUndoParams.self).first)
        #expect(sent.judgmentID == result.judgmentID)
        #expect(!sent.meta.idempotencyKey.isEmpty)
        #expect(session.lastJudgment == nil)
        #expect(!session.canUndoLastJudgment)
    }

    @Test func undoAfterTheWindowClosedSendsNothing() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        try await session.apply(.stillTrue, toFinding: DemoDocs.ratesFinding)
        harness.clock.advance(by: 601)
        #expect(!session.canUndoLastJudgment)
        #expect(try await session.undoLastJudgment() == false)
        #expect(await harness.backend.requests("judgments.undo", as: JudgmentsUndoParams.self).isEmpty)
        #expect(session.lastJudgment == nil)
    }

    @Test func undoingAVerifyMovesTheSealBackFromTheDaemon() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        let before = try #require(session.detail?.clocks.validity)
        try await session.verify(dependencyIDs: [], against: "abc")
        #expect(session.detail?.clocks.validity.state == .verifiedCurrent)
        #expect(session.panels?.baselineGeneration == 1)
        // plumbd answers the documents.get that follows the undo with the seal it had before.
        let plain = try FixtureReaderBackend()
        await harness.backend.onGet { try await plain.documentsGet($0) }
        #expect(try await session.undoLastJudgment())
        #expect(session.detail?.clocks.validity == before)
        #expect(session.panels?.baselineGeneration == 2)
    }

    // MARK: Subscription

    @Test func aDriftOnTheSubscriptionUpdatesTheSealAtOnce() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        #expect(await harness.waitForSubscription())
        try await session.verify(dependencyIDs: [], against: "abc")
        var drifted = try #require(session.detail)
        drifted.clocks.validity.state = .drifted
        drifted.clocks.validity.reason = "a file it locked changed"
        let before = session.receivedUpdateCount
        await harness.backend.emit(event(1, .documentUpdatedV1(drifted)))
        #expect(await harness.waitForUpdates(before + 1))
        #expect(session.detail?.clocks.validity.state == .drifted)
        #expect(session.hasPendingUpdates == false)
    }

    @Test func aDriftThatArrivesWithABannerChangeStillShowsTheValidityButStagesTheBanner() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        #expect(await harness.waitForSubscription())
        var changed = try #require(session.detail)
        changed.clocks.validity.state = .drifted
        changed.banners.append(Banner(kind: .deleted, commit: "abcdef1"))
        let before = session.receivedUpdateCount
        let banners = changed.banners.count - 1
        await harness.backend.emit(event(1, .documentUpdatedV1(changed)))
        #expect(await harness.waitForUpdates(before + 1))
        #expect(session.detail?.clocks.validity.state == .drifted)
        #expect(session.detail?.banners.count == banners)
        #expect(session.pendingUpdates.contains(.detail))
    }

    @Test func aConflictDropsTheCachedProposalSoTheNextVerifyReadsTheNewHead() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.trimControl)
        let draft = try await session.verifyDraft()
        #expect(await harness.backend.callCount("documents.verification") == 1)
        await harness.backend.failNext("documents.verify", rpcError(.conflict, key: "error.verify.head_moved"))
        await #expect(throws: ReaderError.self) { try await session.verify(dependencyIDs: draft.selectedIDs) }
        #expect(session.panels?.verification == nil)
        try await session.verify(dependencyIDs: draft.selectedIDs)
        #expect(await harness.backend.callCount("documents.verification") == 2)
        #expect(await harness.backend.callCount("documents.verify") == 2)
    }

    @Test func aValidityChangeOnTheSubscriptionDropsTheCardsAndPeeksReadBefore() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        #expect(await harness.waitForSubscription())
        _ = try await session.loadClaim(DemoDocs.ratesClaim)
        let panels = try #require(session.panels)
        #expect(panels.claims[DemoDocs.ratesClaim] != nil)
        var drifted = try #require(session.detail)
        drifted.clocks.validity.state = .drifted
        let before = session.receivedUpdateCount
        await harness.backend.emit(event(1, .documentUpdatedV1(drifted)))
        #expect(await harness.waitForUpdates(before + 1))
        #expect(panels.claims.isEmpty)
        #expect(panels.findingDetails.isEmpty)
        #expect(panels.peeks.isEmpty)
    }

    @Test func anotherActorsJudgmentOnTheShownContentDropsTheClaimCards() async throws {
        let harness = try ReaderHarness()
        let session = harness.session
        await harness.open(DemoDocs.ratesDoc)
        #expect(await harness.waitForSubscription())
        _ = try await session.loadClaim(DemoDocs.ratesClaim)
        let panels = try #require(session.panels)
        let oid = try #require(session.document?.id.contentOid)
        let before = session.receivedUpdateCount
        await harness.backend.emit(event(1, .documentOverlaysChangedV1(DocumentOverlaysChanged(docUID: DemoDocs.ratesDoc, contentOid: oid))))
        #expect(await harness.waitForUpdates(before + 1))
        #expect(panels.claims.isEmpty)
    }
}
