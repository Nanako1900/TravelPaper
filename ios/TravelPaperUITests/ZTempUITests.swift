import XCTest

/// TEMPORARY: the capture test with the scroll loops as they were, to reproduce the CI failure with a slow server.
final class ZTempUITests: TPUITestCase {
    @MainActor
    func testOldCapture() async throws {
        try await launch(Mock(tripDay: "1 16:00"), extraEnv: ["TP_OPEN_BOOK": TodayUITests.book, "TP_PICKER_SAMPLES": "示例-湖.png:120,170,210"])
        let capture = button("拍一张")
        for _ in 0..<6 where !(capture.exists && capture.isHittable) { app.swipeUp(); print("OLD swipe for capture") }
        waitFor(capture).tap()
        waitFor(text("放进待整理了"))
        let go = element("today.inbox.go")
        print("OLD go frame \(go.frame) toast \(toast.frame) capture \(capture.frame)")
        for _ in 0..<6 where !(go.exists && go.isHittable) { app.swipeUp(); print("OLD go frame \(go.frame)") }
        XCTAssertTrue(go.isHittable, "old loop: \(go.frame)")
    }
}
