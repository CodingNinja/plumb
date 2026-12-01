import Foundation
import PlumbDesign
@testable import PlumbShell
import PlumbSnapshotSupport
import SwiftUI
import Testing

/// qa-12 renders, light and dark: the progress sheet and every failure sheet of Add Repository. References are
/// copied to design/Renders/add-repository/ for review.
@Suite("qa-12: Add Repository renders")
@MainActor
struct AddRepositorySnapshotTests {
    private func snap(_ state: AddRepositoryState, named name: String, width: CGFloat, testName: String = #function) async {
        let size = CGSize(width: width + 80, height: 230)
        for mode in [DSSnapshotMode.light, .dark] {
            ShellSnapshot.assert(
                AddRepositoryStatusView(state: state)
                    .frame(width: size.width, height: size.height)
                    .background(Color.ds.bgContent),
                named: name, size: size, modes: [mode], testName: testName
            )
            try? await Task.sleep(for: .milliseconds(40))
        }
    }

    private func failure(_ kind: AddRepositoryFailure.Kind) -> AddRepositoryState {
        .failed(AddRepositoryFailure(kind: kind, folderName: "notes", folderPath: "/Users/me/notes"))
    }

    @Test("adding: what is happening in plain words")
    func adding() async { await snap(.adding(folderName: "notes"), named: "adding", width: 340) }

    @Test("not a git repository: the reason, then Choose Another Folder…")
    func notARepository() async { await snap(failure(.notARepository), named: "not-a-repository", width: 420) }

    @Test("no access: the reason and where to allow it")
    func noAccess() async { await snap(failure(.noAccess), named: "no-access", width: 420) }

    @Test("the service is away: Try Again is the default")
    func notRunning() async { await snap(failure(.notRunning), named: "not-running", width: 420) }

    @Test("this service can't add: Cancel only")
    func cannotAdd() async { await snap(failure(.cannotAdd), named: "cannot-add", width: 420) }
}
