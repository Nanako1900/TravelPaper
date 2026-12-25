import XCTest

/// 第 7 段 B：自由页面和手记。截图照 reference/book 的 book-pages--default、journal--default
/// （frontend/scripts/visual-spec/states.mjs 里同名的状态：默认场景，时钟 12/1 10:00 东京，手记是行程第一天）。
/// 另有流程：加一页再撤回；上移下移；改一页撞上别人刚改过；写手记、撤回；归档的书只看。
/// 进这几页走和通用链接同一条路（调试版 `TP_OPEN_LINK`）。
final class BookPagesUITests: TPUITestCase {
    static let book = TodayUITests.book
    static let api = "/api/v1/books/\(book)"

    @MainActor
    func openPages() async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_LINK": "\(Self.mockURL)/b/\(Self.book)/book/pages"])
        waitFor(element("pages.page"))
        waitFor(title("留意"))
    }

    @MainActor
    func openJournal(_ date: String) async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_LINK": "\(Self.mockURL)/b/\(Self.book)/book/journal/\(date)"])
        waitFor(element("journal.page"))
        waitFor(element("journal.text"))
    }

    @MainActor
    func title(_ s: String) -> XCUIElement { element("pages.title.\(s)") }

    // MARK: - 参考图

    @MainActor
    func testPagesDefault() async throws {
        try await openPages()
        waitFor(text("小禾 在 12/1 00:00 改过"))
        XCTAssertTrue(text("挂在 12/13 周日").exists)
        XCTAssertFalse(button("上移「留意」").isEnabled)
        XCTAssertTrue(button("上移「带什么」").isEnabled)
        snap("book", "book-pages--default")
    }

    @MainActor
    func testJournalDefault() async throws {
        try await openJournal("2026-12-10")
        waitFor(text("已保存 · 12/1 06:42"))
        waitFor(element("journal.entry.小禾"))
        XCTAssertFalse(element("journal.save").isEnabled)
        // 只有自己的那一段有输入框。
        XCTAssertEqual(app.textViews.count + app.textFields.count, 1)
        // 第一天：没有前一天。
        XCTAssertFalse(element("journal.previous").exists)
        XCTAssertTrue(element("journal.next").exists)
        snap("book", "journal--default")
    }

    /// 读不到时一句中文和「重试」，不是空白；三页各看一次。
    @MainActor
    func testErrorsCanBeRetried() async throws {
        for path in ["pages", "journal/2026-12-10", "share"] {
            try await launch(.init(scenario: "error"),
                             extraEnv: ["TP_OPEN_LINK": "\(Self.mockURL)/b/\(Self.book)/book/\(path)"])
            waitFor(button("重试"))
            XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS '服务器出了点问题'")).firstMatch.exists, path)
            app.terminate()
        }
    }

    // MARK: - 流程

    @MainActor
    func testAddAPageThenUndo() async throws {
        try await openPages()
        tapVisible(element("pages.add"))
        waitFor(element("page.submit")).tap()
        // 没有标题：说出来，不发。
        waitFor(text("写一个标题"))
        let field = element("page.title")
        field.tap()
        field.typeText("示例清单")
        let body = element("page.body")
        body.tap()
        body.typeText("- 雨衣\n**充电器**")
        // 在键盘上方拖：在键盘上划会打出字来。拖到「预览」离开底部的按钮和键盘为止。
        let preview = element("page.preview")
        for _ in 0..<6 where preview.frame.maxY > element("page.submit").frame.minY - 8 {
            body.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.8))
                .press(forDuration: 0.05, thenDragTo: body.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.1)))
        }
        preview.tap()
        waitFor(element("page.previewBox"))
        element("page.submit").tap()
        waitFor(title("示例清单"))
        let saved = try await pages().first { $0["title"] as? String == "示例清单" }
        XCTAssertEqual(saved?["body_md"] as? String, "- 雨衣\n**充电器**")
        tapVisible(button("撤回"))
        XCTAssertTrue(title("示例清单").waitForNonExistence(timeout: Self.timeout))
        let left = try await pages().map { $0["title"] as? String }
        XCTAssertEqual(left, ["留意", "带什么", "下雨怎么办", "原文"])
    }

    /// 在编辑面板里打的表格原样存下来。模拟器的 typeText 不触发智能标点：换掉的横线由 `TableRuleRepairTests` 查，真机清单里再试。
    @MainActor
    func testATableTypedOnThePhoneIsSavedAsATable() async throws {
        try await openPages()
        tapVisible(element("pages.add"))
        let field = element("page.title")
        waitFor(field).tap()
        field.typeText("table")
        let body = element("page.body")
        body.tap()
        body.typeText("| a | b |\n| --- | --- |\n| 1 | 2 |")
        element("page.submit").tap()
        waitFor(title("table"))
        let saved = try await pages().first { $0["title"] as? String == "table" }
        XCTAssertEqual(saved?["body_md"] as? String, "| a | b |\n| --- | --- |\n| 1 | 2 |")
    }

    /// 写到一半登录过期：重新登录再打开，页面和手记里的字都还在。
    @MainActor
    func testUnsavedTextSurvivesAnExpiredLogin() async throws {
        try await openJournal("2026-12-11")
        let box = element("journal.text")
        box.tap()
        box.typeText("half written")
        waitFor(text("有改动，还没保存"))
        try await reset(Mock(scenario: "logged-out"))
        tapVisible(element("journal.save"))
        try await logInAgainAndOpenTheReader()
        tapVisible(element("reader.managePages"))
        tapVisible(element("pages.add"))
        let field = element("page.title")
        waitFor(field).tap()
        field.typeText("packing")
        try await reset(Mock(scenario: "logged-out"))
        element("page.submit").tap()
        try await logInAgainAndOpenTheReader()
        tapVisible(element("reader.managePages"))
        tapVisible(element("pages.add"))
        waitFor(field)
        XCTAssertEqual(field.value as? String, "packing")
        // 自己关掉就是不要了。
        button("关闭面板").tap()
        XCTAssertTrue(field.waitForNonExistence(timeout: Self.timeout))
        tapVisible(element("pages.add"))
        waitFor(field)
        XCTAssertNotEqual(field.value as? String, "packing")
        button("关闭面板").tap()
        app.navigationBars.buttons.firstMatch.tap()
        for _ in 0..<20 where !element("reader.journal.2026-12-11").isHittable { app.swipeUp() }
        tapVisible(element("reader.journal.2026-12-11"))
        waitFor(text("有改动，还没保存"))
        XCTAssertEqual(box.value as? String, "half written")
    }

    @MainActor
    private func logInAgainAndOpenTheReader() async throws {
        let name = element("login.devName")
        waitFor(name)
        try await reset(Mock())
        name.tap()
        name.typeText("阿树")
        element("login.devSubmit").tap()
        waitFor(text("示例之旅")).tap()
        waitFor(app.tabBars.buttons["旅书"]).tap()
        waitFor(element("reader.title"))
    }

    @MainActor
    func testReorder() async throws {
        try await openPages()
        tapVisible(button("上移「带什么」"))
        waitFor(text(Self.moved))
        let enabled = NSPredicate(format: "isEnabled == true")
        XCTAssertEqual(XCTWaiter.wait(for: [XCTNSPredicateExpectation(predicate: enabled, object: button("上移「留意」"))],
                                      timeout: Self.timeout), .completed)
        XCTAssertFalse(button("上移「带什么」").isEnabled)
        XCTAssertLessThan(title("带什么").frame.minY, title("留意").frame.minY)
        let order = try await pages().map { $0["title"] as? String }
        XCTAssertEqual(order, ["带什么", "留意", "下雨怎么办", "原文"])
        tapVisible(button("下移「带什么」"))
        let first = NSPredicate(format: "isEnabled == false")
        XCTAssertEqual(XCTWaiter.wait(for: [XCTNSPredicateExpectation(predicate: first, object: button("上移「留意」"))],
                                      timeout: Self.timeout), .completed)
        let back = try await pages().map { $0["title"] as? String }
        XCTAssertEqual(back, ["留意", "带什么", "下雨怎么办", "原文"])
    }

    /// 面板开着时小禾改了同一页：保存后面板收起，那一行上说明，选「还是用我的」只发我改的标题。
    @MainActor
    func testAConflictIsSettledOnTheRow() async throws {
        try await openPages()
        tapVisible(button("改「带什么」"))
        let field = element("page.title")
        waitFor(field)
        let page = try await pages().first { $0["title"] as? String == "带什么" }
        let id = try XCTUnwrap(page?["id"] as? String)
        try await send("PATCH", "\(Self.api)/pages/\(id)", version: 1, body: ["body_md": "别处改的正文"])
        field.tap()
        field.typeText("去")
        element("page.submit").tap()
        let mine = button("还是用我的")
        waitFor(mine)
        XCTAssertTrue(element("page.submit").waitForNonExistence(timeout: Self.timeout))
        tapVisible(mine)
        XCTAssertTrue(mine.waitForNonExistence(timeout: Self.timeout))
        let saved = try await pages().first { $0["id"] as? String == id }
        XCTAssertNotEqual(saved?["title"] as? String, "带什么")
        XCTAssertEqual(saved?["body_md"] as? String, "别处改的正文")
    }

    /// 存的途中关掉、打开另一页：晚到的回答不收起后来的面板，写到一半的还在；没存上的说一句（E-7）。
    @MainActor
    func testALateAnswerLeavesTheNextPageOpen() async throws {
        try await openPages()
        for refused in [false, true] {
            tapVisible(button("改「留意」"))
            waitFor(element("page.body")).tap()
            app.typeText("x")
            try await mock(.hold, "/pages/[^/]+$", method: "PATCH")
            if refused { try await mock(.down, "/pages/[^/]+$", method: "PATCH") }
            element("page.submit").tap()
            button("关闭面板").tap()
            XCTAssertTrue(element("page.title").waitForNonExistence(timeout: Self.timeout))
            // 存的时候各行的「改」点不了，「加一页」可以。
            tapVisible(element("pages.add"))
            waitFor(element("page.title")).tap()
            app.typeText("y")
            let typed = element("page.title").value as? String
            try await mock(.hold)
            waitFor(refused ? app.staticTexts.matching(NSPredicate(format: "label CONTAINS '再试'")).firstMatch : text("已保存"))
            try await Task.sleep(for: .seconds(1))
            XCTAssertTrue(element("page.title").exists, "后来打开的面板被收起了")
            XCTAssertEqual(element("page.title").value as? String, typed)
            try await mock(.down)
            button("关闭面板").tap()
            XCTAssertTrue(element("page.title").waitForNonExistence(timeout: Self.timeout))
        }
    }

    @MainActor
    func testWriteAJournalEntryThenUndo() async throws {
        try await openJournal("2026-12-11")
        waitFor(text("还没写"))
        let box = element("journal.text")
        box.tap()
        box.typeText("early start")
        waitFor(text("有改动，还没保存"))
        tapVisible(element("journal.save"))
        XCTAssertTrue(text("有改动，还没保存").waitForNonExistence(timeout: Self.timeout))
        var entries = try await journal("2026-12-11")
        XCTAssertEqual(entries.map { $0["body_md"] as? String }, ["early start"])
        tapVisible(button("撤回"))
        waitFor(text("还没写"))
        entries = try await journal("2026-12-11")
        XCTAssertTrue(entries.isEmpty)
    }

    @MainActor
    func testArchivedBooksAreReadOnly() async throws {
        try await launch(Mock())
        try await archiveBook(Self.book)
        app.terminate()
        app.launchEnvironment["TP_OPEN_LINK"] = "\(Self.mockURL)/b/\(Self.book)/book/pages"
        app.launch()
        waitFor(title("留意"))
        XCTAssertFalse(element("pages.add").exists)
        XCTAssertFalse(button("改「留意」").exists)
        app.terminate()
        app.launchEnvironment["TP_OPEN_LINK"] = "\(Self.mockURL)/b/\(Self.book)/book/journal/2026-12-10"
        app.launch()
        waitFor(element("journal.entry.小禾"))
        XCTAssertFalse(element("journal.text").exists)
        XCTAssertFalse(element("journal.save").exists)
    }

    /// 手记里指向另一天手记的链接：还在这一页，换成那一天。
    @MainActor
    func testALinkToAnotherDaysJournalShowsThatDay() async throws {
        try await launch(Mock())
        let link = "\(Self.mockURL)/b/\(Self.book)/book/journal/2026-12-10"
        try await send("PUT", "\(Self.api)/journal/2026-12-11", version: nil, body: ["body_md": "[前一天](\(link))"])
        // 归档的书里我的手记是排好的字，链接能点。
        try await archiveBook(Self.book)
        app.terminate()
        app.launchEnvironment["TP_OPEN_LINK"] = "\(Self.mockURL)/b/\(Self.book)/book/journal/2026-12-11"
        app.launch()
        waitFor(text("前一天"))
        app.links["前一天"].firstMatch.tap()
        waitFor(element("journal.entry.小禾"))
        XCTAssertFalse(element("journal.previous").exists)
    }

    /// 最大的辅助功能字号：按钮换行，都还点得到。
    @MainActor
    func testLargestTextStillFits() async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_LINK": "\(Self.mockURL)/b/\(Self.book)/book/pages"])
        app.terminate()
        app.launchArguments = ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        waitFor(title("留意"))
        let remove = button("删除「留意」")
        tapVisible(button("下移「留意」"))
        waitFor(remove)
        XCTAssertLessThanOrEqual(remove.frame.maxX, app.frame.maxX)
    }

    // MARK: - 直接问假后端

    static let moved = "已挪好"

    @MainActor
    func pages() async throws -> [[String: Any]] {
        try await get("\(Self.api)/pages")["items"] as? [[String: Any]] ?? []
    }

    @MainActor
    func journal(_ date: String) async throws -> [[String: Any]] {
        try await get("\(Self.api)/journal/\(date)")["entries"] as? [[String: Any]] ?? []
    }

    @MainActor
    func get(_ path: String) async throws -> [String: Any] {
        let (data, _) = try await URLSession.shared.data(from: URL(string: "\(Self.mockURL)\(path)")!)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }

    @MainActor
    func send(_ method: String, _ path: String, version: Int?, body: [String: String]) async throws {
        var request = URLRequest(url: URL(string: "\(Self.mockURL)\(path)")!)
        request.httpMethod = method
        if let version { request.setValue("\"\(version)\"", forHTTPHeaderField: "If-Match") }
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(body)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200, "\(method) \(path)")
    }
}
