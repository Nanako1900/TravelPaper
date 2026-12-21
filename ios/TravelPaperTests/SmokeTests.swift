import Testing
@testable import TravelPaper

@Suite struct SmokeTests {
    @Test func copyLoads() {
        #expect(Copy.home.title == "我的旅书")
    }
}
