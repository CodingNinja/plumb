import Foundation
import PlumbClient

/// Removes struck-through items from the list after the 0.25 s fade (APP_DESIGN 4.5.3 and 5.9): one task per
/// resolving item, then `TodayModel.finishResolving`. The model also removes them by timeout if the screen is gone.
@MainActor
final class TodayFadeScheduler {
    static let fadeDuration: Duration = .milliseconds(250)

    private var scheduled: Set<String> = []
    private let delay: Duration

    init(delay: Duration = TodayFadeScheduler.fadeDuration) {
        self.delay = delay
    }

    func start(_ resolving: Set<String>, in model: TodayModel) {
        for id in resolving.subtracting(scheduled) {
            scheduled.insert(id)
            let delay = delay
            Task { [weak self, weak model] in
                try? await Task.sleep(for: delay)
                model?.finishResolving(id)
                self?.scheduled.remove(id)
            }
        }
    }
}

extension TodayModel {
    /// The banner's dismiss button: the day-7 "Quiet start is over" line is marked seen (it shows once); a running
    /// quiet-start banner is dismissed for its repository.
    func dismiss(_ banner: QuietStartBannerData) {
        if banner.isOver {
            markQuietStartOverSeen(repoID: banner.repoID)
        } else {
            dismissQuietStart(repoID: banner.repoID)
        }
    }
}
