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
        XCTAssertTrue(app.otherElements["ActivityListView"].firstMatch.waitForExistence(timeout: Self.timeout))
    }

    /// 完整数据包也能导出，关掉分享面板后回到导出面板（没有分享出去，不说「已导出」）。
    @MainActor
    func testExportsTheArchive() async throws {
        try await open()
        scrollTo(waitFor(element("reader.export")))
        element("reader.export").tap()
        waitFor(element("export.archive")).tap()
        XCTAssertTrue(app.otherElements["ActivityListView"].firstMatch.waitForExistence(timeout: Self.timeout))
        XCTAssertFalse(element("export.error").exists)
    }

    /// 从阅读页写手记：保存后回来，写的字已经在那一天里。
    @MainActor
    func testAJournalWrittenFromTheReaderShowsThere() async throws {
        try await open()
        waitFor(element("reader.title"))
        let row = element("toc.reader.day.2026-12-11")
        scrollTo(row)
        row.tap()
        let write = element("reader.journal.2026-12-11")
        scrollTo(write)
        XCTAssertEqual(write.label, "写我的手记")
        tapVisible(write)
        let box = element("journal.text")
        waitFor(box).tap()
        box.typeText("early start")
        tapVisible(element("journal.save"))
        XCTAssertTrue(text("有改动，还没保存").waitForNonExistence(timeout: Self.timeout))
        app.navigationBars.buttons.firstMatch.tap()
        waitFor(text("early start"))
        waitFor(button("改我的手记"))
    }

    /// 管理页面、分享都从封面下面进去，返回还在旅书。
    @MainActor
    func testTheCoverOpensPagesAndShare() async throws {
        try await open()
        scrollTo(waitFor(element("reader.managePages")))
        element("reader.managePages").tap()
        waitFor(element("pages.title.留意"))
        app.navigationBars.buttons.firstMatch.tap()
        scrollTo(waitFor(element("reader.share")))
        element("reader.share").tap()
        waitFor(element("share.url"))
        app.navigationBars.buttons.firstMatch.tap()
        waitFor(element("reader.title"))
    }

    /// 归档的书只看：没有「改」「写」，顶上有说明；导出和分享还在。
    @MainActor
    func testAnArchivedBookIsReadOnly() async throws {
        try await launch()
        try await archiveBook(TodayUITests.book)
        app.terminate()
        app.launchEnvironment["TP_OPEN_BOOK"] = TodayUITests.book
        app.launchEnvironment["TP_OPEN_TAB"] = "book"
        app.launch()
        waitFor(element("reader.title"))
        XCTAssertTrue(text("这本书已归档，只能看，不能改。").exists)
        XCTAssertTrue(element("reader.export").exists)
        let row = element("toc.reader.day.2026-12-10")
        scrollTo(row)
        row.tap()
        waitFor(element("reader.day.2026-12-10"))
        XCTAssertFalse(element("reader.edit.2026-12-10").exists)
        scrollTo(text("下雨怎么办"))
        XCTAssertEqual(app.buttons.matching(NSPredicate(format: "label IN {'写我的手记', '改我的手记'}")).count, 0)
    }

    /// 刚开的一本三十天的书：先是空的（两个入口）；写了一页之后目录有三十天，能跳到最后一天。
    @MainActor
    func testAThirtyDayBook() async throws {
        try await launch()
        let book = try await post("/api/v1/books", [
            "title": "示例长途", "start_date": "2027-01-01", "end_date": "2027-01-30", "timezone": "Asia/Tokyo",
            "local_currency": "JPY", "settle_currency": "CNY",
        ])
        let id = try XCTUnwrap(book["id"] as? String)
        app.terminate()
        app.launchEnvironment["TP_OPEN_BOOK"] = id
        app.launchEnvironment["TP_OPEN_TAB"] = "book"
        app.launch()
        waitFor(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH '这本书还空着'")).firstMatch)
        XCTAssertTrue(button("加一项").exists)
        snap("book", "reader--empty")

        _ = try await post("/api/v1/books/\(id)/pages", ["title": "示例页", "body_md": "正文", "pinned_date": "2027-01-30"])
        app.terminate()
        app.launch()
        waitFor(element("reader.title"))
        let last = element("toc.reader.day.2027-01-30")
        scrollTo(last)
        last.tap()
        let day = element("reader.day.2027-01-30")
        waitFor(day)
        XCTAssertTrue(day.isHittable)
        waitFor(text("示例页"))
    }

    @MainActor
    func post(_ path: String, _ body: [String: String]) async throws -> [String: Any] {
        var request = URLRequest(url: URL(string: "\(Self.mockURL)\(path)")!)
        request.httpMethod = "POST"
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        request.setValue(UUID().uuidString, forHTTPHeaderField: "Idempotency-Key")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(body)
        let (data, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 201, path)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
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
