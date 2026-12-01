import Testing
@testable import PlumbRender

@Suite("PlumbRender")
struct PlumbRenderTests {
    @Test func moduleLoads() {
        #expect(PlumbRenderModule.name == "PlumbRender")
    }
}
