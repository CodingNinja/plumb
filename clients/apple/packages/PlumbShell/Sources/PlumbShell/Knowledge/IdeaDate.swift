import Foundation
import PlumbClient

extension IdeaWords {
    /// "Written down in March" / "Written down in March 2025" when the idea's document says the date, "First seen in
    /// March 2025" when it is only when Plumb first found the document. Nil when the idea has no date (one from a commit
    /// or an agent): the card leaves it out. (m89-10, from ideas.list `date` and `date_from`.)
    static func dated(_ row: IdeaRow, now: Date = .now) -> String? {
        guard let raw = row.date, let date = parse(raw) else { return nil }
        let calendar = Calendar(identifier: .gregorian)
        let sameYear = calendar.component(.year, from: date) == calendar.component(.year, from: now)
        let when = date.formatted(sameYear ? .dateTime.month(.wide) : .dateTime.month(.wide).year())
        let seen = row.dateFrom == .firstSeen
        let format = seen ? KnowledgeText.w("idea.firstSeenIn", "First seen in %@") : KnowledgeText.w("idea.writtenIn", "Written down in %@")
        return String(format: format, when)
    }

    /// The tooltip: where the date comes from, so nobody takes a first-seen month for the day it was written.
    static func datedHelp(_ row: IdeaRow) -> String {
        row.dateFrom == .firstSeen
            ? KnowledgeText.w("idea.firstSeenIn.help", "The document this idea comes from doesn't give a date. This is when Plumb first found it in the project.")
            : KnowledgeText.w("idea.writtenIn.help", "The date written in the document this idea comes from.")
    }

    private static func parse(_ raw: String) -> Date? {
        let formatter = DateFormatter()
        formatter.calendar = Calendar(identifier: .gregorian)
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd"
        return formatter.date(from: String(raw.prefix(10)))
    }
}
