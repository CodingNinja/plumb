import PlumbClient
import PlumbRender
import PlumbShell
import SwiftUI

/// Links to a missing file that has a likely match (b2-41, built in b2-45). A sure guess opens on a click; an unsure one,
/// a pointer resting on the link, and VoiceOver's "Show choices" show the popover of choices at the link.
extension ReaderWindowModel {
    func probableLink(_ click: ReaderLinkClick, request: ReaderProbableRequest) {
        guard let guess = ReaderLinkProbable.suggestion(for: click.link) else { return }
        switch request {
        case .click:
            if ReaderLinkProbable.isHighConfidence(guess) {
                openProbable(guess, from: click)
            } else {
                showProbableChoices(click, guess: guess)
            }
        case .openProbable:
            openProbable(guess, from: click)
        case .hover, .showChoices:
            showProbableChoices(click, guess: guess)
        }
    }

    private func openProbable(_ suggestion: LinkSuggestion, from click: ReaderLinkClick) {
        textView?.closePopover(id: ReaderLinkProbable.popoverID)
        openFile(path: suggestion.path, line: nil, from: click)
    }

    private func showProbableChoices(_ click: ReaderLinkClick, guess: LinkSuggestion) {
        guard let textView, let repoID, let docUID = session.target?.docUID else {
            textView?.showLinkNotice(ReaderLinkText.string("link.noHost"), over: click.range)
            return
        }
        let scope = route.commit.map { Scope(repoID: repoID, kind: .commit, commit: $0) } ?? Scope(repoID: repoID, kind: .default)
        let target = ReaderLinkProbable.written(click.link)
        let client = app.client
        let view = ProbableLinkPopover(
            target: target,
            probable: guess,
            load: {
                try? await client.api.linksSuggest(LinksSuggestParams(scope: scope, docUID: docUID, target: target, context: click.context))
            },
            open: { [weak self] choice in self?.openProbable(choice, from: click) },
            dismiss: { [weak textView] in textView?.closePopover(id: ReaderLinkProbable.popoverID) }
        )
        textView.showLinkPopover(view, id: ReaderLinkProbable.popoverID, over: click.range)
    }
}
