@testable import PlumbShell
import Testing

@Suite("NavigationHistory")
struct NavigationHistoryTests {
    @Test func pushBackForward() {
        var history = NavigationHistory("a")
        #expect(!history.canGoBack && !history.canGoForward)
        history.push("b")
        history.push("c")
        #expect(history.current == "c" && history.canGoBack && !history.canGoForward)
        var visited: [String?] = []
        visited.append(history.goBack())
        visited.append(history.goBack())
        visited.append(history.goBack())
        #expect(visited == ["b", "a", nil])
        #expect(history.current == "a")
        visited = []
        visited.append(history.goForward())
        visited.append(history.goForward())
        visited.append(history.goForward())
        #expect(visited == ["b", "c", nil])
        #expect(history.back == ["a", "b"])
    }

    @Test func pushingClearsForwardAndIgnoresTheCurrentPlace() {
        var history = NavigationHistory("a")
        history.push("b")
        history.goBack()
        #expect(history.canGoForward)
        let again = history.push("a")
        #expect(!again, "the place already shown is no step")
        #expect(history.canGoForward)
        let moved = history.push("c")
        #expect(moved)
        #expect(!history.canGoForward)
        #expect(history.back == ["a"])
    }

    @Test func theBackStackIsBounded() {
        var history = NavigationHistory(0)
        for step in 1 ... (NavigationHistory<Int>.limit + 20) {
            history.push(step)
        }
        #expect(history.back.count == NavigationHistory<Int>.limit)
        #expect(history.back.first == 20, "the oldest entries drop first")
    }

    @Test func eachHistoryIsItsOwn() {
        var first = NavigationHistory("doc")
        var second = first
        first.push("link")
        #expect(second.current == "doc" && !second.canGoBack)
        second.push("other")
        #expect(first.current == "link" && first.back == ["doc"])
    }
}
