import Foundation
import PlumbClient

/// What Session review needs from Plumb's helper (APP_DESIGN 4.5.22, ops of as-01). A protocol of its own so
/// `ShellBackend`'s many test doubles keep compiling; a backend without it shows "can't show this session".
/// The two judgment ops are the ones every other screen already uses: the fix buttons add no new write.
public protocol SessionReviewBackend: Sendable {
    func sessionsImport(_ params: SessionsImportParams) async throws -> SessionsImportResult
    func sessionsReview(_ params: SessionsReviewParams) async throws -> SessionsReviewResult
    func sessionsWhy(_ params: SessionsWhyParams) async throws -> SessionsWhyResult
    func documentsAnnotate(_ params: DocumentsAnnotateParams) async throws -> JudgmentResult
    func refutationsRecord(_ params: RefutationsRecordParams) async throws -> JudgmentResult
}
