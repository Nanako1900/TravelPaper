import XCTest

/// 第 7 段 A：旅书阅读页和导出。截图的名字和设置照 reference/book/reader--*.md
/// （frontend/scripts/visual-spec/states.mjs 里同名的状态）。
final class ReaderUITests: TPUITestCase {
    @MainActor
    func open(_ mock: Mock = Mock(), _ extra: [String: String] = [:]) async throws {
        try await launch(mock, extraEnv: ["TP_OPEN_BOOK": TodayUITests.book].merging(extra) { $1 })
        waitFor(app.tabBars.buttons["旅书"]).tap()
    }

    @MainActor
    func scrollTo(_ e: XCUIElement, swipes: Int = 14) {
        for _ in 0..<swipes where !(e.exists && e.isHittable) { app.swipeUp() }
        XCTAssertTrue(e.exists && e.isHittable, "没滑到 \(e)")
    }

    @MainActor
    func testReadsLikeABook() async throws {
        try await open()
        waitFor(element("reader.title"))
        XCTAssertEqual(element("reader.title").label, "示例之旅")
        XCTAssertTrue(text("雾川 → 星原").exists)
        XCTAssertTrue(element("reader.share").exists)
        snap("book", "reader--default")
        snap("book", "reader--first-screen")

        // 目录：点一天跳到那一天；挂在那天的页面和手记都在。
        let row = element("toc.reader.day.2026-12-13")
        scrollTo(row)
        row.tap()
        let day = element("reader.day.2026-12-13")
        waitFor(day)
        XCTAssertTrue(day.isHittable)
        XCTAssertLessThan(day.frame.minY, app.frame.height / 3, "这一天应该停在屏幕上方")
        snap("book", "reader--day-4")
        scrollTo(text("下雨怎么办"))
    }

    /// 每一天的「改」去那一天的行程。
    @MainActor
    func testEditOpensTheDay() async throws {
        try await open()
        waitFor(element("reader.title"))
        let edit = element("reader.edit.2026-12-10")
        scrollTo(edit)
        XCTAssertEqual(edit.label, "改第 1 天的行程")
        edit.tap()
        waitFor(element("itinerary.route"))
        XCTAssertTrue(app.tabBars.buttons["行程"].isSelected)
    }

    @MainActor
    func testContentsJumpsToAFreePage() async throws {
        try await open()
        waitFor(element("reader.title"))
        let row = app.buttons["留意"].firstMatch
        scrollTo(row)
        row.tap()
        waitFor(element("reader.table"))
        XCTAssertTrue(text("退税单").waitForExistence(timeout: Self.timeout))
        snap("book", "reader--free-pages")
    }

    @MainActor
    func testExportSheet() async throws {
        try await open()
        scrollTo(waitFor(element("reader.export")))
        element("reader.export").tap()
        waitFor(element("export.markdown"))
        XCTAssertEqual(element("export.markdown").label, "Markdown（给人读）")
        snap("book", "reader--export-sheet")
        element("export.markdown").tap()
        // 系统的分享面板，里面是那个文件。
        XCTAssertTrue(app.otherElements["ActivityListView"].waitForExistence(timeout: Self.timeout)
            || app.navigationBars["UIActivityContentView"].waitForExistence(timeout: 5))
    }

    @MainActor
    func testError() async throws {
        try await open(.init(scenario: "error"))
        waitFor(button("重试"))
        snap("book", "reader--error")
    }

    /// 读过一次，断网重开：整本书还在，页顶说是哪一刻的。
    @MainActor
    func testReadsOfflineAfterAFirstLoad() async throws {
        try await open(Mock(), ["TP_IN_MEMORY_STORE": "0"])
        waitFor(element("reader.title"))
        app.terminate()
        app.launchEnvironment["TP_SERVER_URL"] = "http://127.0.0.1:9"
        app.launchEnvironment["TP_RESET"] = "0"
        app.launch()
        waitFor(app.tabBars.buttons["旅书"]).tap()
        waitFor(element("reader.title"))
        waitFor(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH '没连上网络'")).firstMatch)
        snap("book", "reader--offline")
        let row = app.buttons["留意"].firstMatch
        scrollTo(row)
        row.tap()
        waitFor(text("退税单"))
    }

    /// 字放到无障碍的大小：目录和封面都还读得全。
    @MainActor
    func testLargeType() async throws {
        try await reset(Mock())
        app = XCUIApplication()
        app.launchEnvironment = ["TP_SERVER_URL": Self.mockURL, "TP_FIXED_NOW": Self.fixedNow, "TP_RESET": "1",
                                 "TP_IN_MEMORY_STORE": "1", "TP_OPEN_BOOK": TodayUITests.book, "TP_OPEN_TAB": "book"]
        app.launchArguments = ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityL"]
        app.launch()
        waitFor(element("reader.title"))
        let row = element("toc.reader.day.2026-12-10")
        scrollTo(row)
        snap("book", "reader--large-type")
        row.tap()
        waitFor(element("reader.day.2026-12-10"))
        snap("book", "reader--large-type-day")
    }
}
