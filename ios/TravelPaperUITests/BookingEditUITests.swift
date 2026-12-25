import XCTest

/// 第 5 段 B：预订的加一项、改、删、其他操作和附件，标为已订时记到账本。截图照 reference/editing/booking-editor--default
/// （frontend/scripts/visual-spec/states.mjs 里同名的状态：默认的时钟 12/1 10:00，预订清单第一张卡片点「改」）。
final class BookingEditUITests: TPUITestCase {
    static let book = TodayUITests.book
    /// 两张画出来的示例图（网页规格截图 samplePng 的两张），给「拍一张」「选文件」用。
    static let samples = ["TP_PICKER_SAMPLES": "示例-湖.png:120,170,210;示例-山.png:210,170,120"]

    @MainActor
    func openBookings(_ extraEnv: [String: String] = [:]) async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_BOOK": Self.book].merging(extraEnv) { $1 })
        waitFor(text("还有 9 天出发"))
        let all = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '看全部'")).firstMatch
        scroll(to: all, 6)
        waitFor(all).tap()
        waitFor(element("bookings.page"))
        waitFor(text("轮到你"))
    }

    @MainActor
    func scrollTo(_ e: XCUIElement, file: StaticString = #filePath, line: UInt = #line) {
        scroll(to: e, 8)
        waitFor(e, file: file, line: line)
    }

    /// 一行的「改」（读屏名字是「改「…」」）。
    @MainActor
    func edit(_ title: String, file: StaticString = #filePath, line: UInt = #line) {
        let more = button("改「\(title)」")
        scrollTo(more, file: file, line: line)
        tapVisible(more, file: file, line: line)
        waitFor(text("改预订项"), file: file, line: line)
    }

    @MainActor
    func type(_ id: String, _ text: String, replace: Bool = false) {
        let field = waitFor(element(id))
        tapVisible(field)
        if replace, let old = field.value as? String, !old.isEmpty {
            field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: old.count))
        }
        field.typeText(text)
    }

    // MARK: - 参考图

    @MainActor
    func testBookingEditorSheet() async throws {
        try await openBookings()
        let first = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '改「'")).firstMatch
        tapVisible(waitFor(first))
        waitFor(text("改预订项"))
        XCTAssertEqual(element("booking.title").value as? String, "星原山庄 2 晚")
        XCTAssertEqual(element("booking.assignee").value as? String, "还没人认领")
        waitFor(text("还没有附件。"))
        XCTAssertTrue(button("拍一张").exists)
        XCTAssertTrue(button("选文件").exists)
        XCTAssertTrue(element("booking.drop").exists)
        XCTAssertTrue(element("booking.delete").exists)
        XCTAssertFalse(element("booking.unclaim").exists)
        snap("editing", "booking-editor--default")
    }

    // MARK: - 流程

    /// 改名字和最晚哪天订：只发改了的，成功后收起、「已保存 · 撤回」，撤回回到原来的。
    @MainActor
    func testEditThenUndo() async throws {
        try await openBookings()
        edit("星原山庄 2 晚")
        type("booking.title", "星原山庄 两晚", replace: true)
        element("booking.save").tap()
        waitFor(text("已保存"))
        waitFor(element("bookings.row.星原山庄 两晚"))
        tapVisible(waitFor(button("撤回")))
        waitFor(element("bookings.row.星原山庄 2 晚"))
    }

    /// 要订什么空着：中文说一句，不发。
    /// 存的途中关掉、打开另一项：晚到的回答不收起后来的面板；没存上的说一句（E-7）。
    @MainActor
    func testALateAnswerLeavesTheNextBookingOpen() async throws {
        try await openBookings()
        for refused in [false, true] {
            edit("星原山庄 2 晚")
            type("booking.note", "两间")
            try await mock(.hold, "/bookings/[^/]+$", method: "PATCH")
            if refused { try await mock(.down, "/bookings/[^/]+$", method: "PATCH") }
            element("booking.save").tap()
            button("关闭面板").tap()
            XCTAssertTrue(element("booking.title").waitForNonExistence(timeout: Self.timeout))
            edit("办电话卡")
            type("booking.note", "写到一半")
            try await mock(.hold)
            waitFor(refused ? app.staticTexts.matching(NSPredicate(format: "label CONTAINS '再试'")).firstMatch : text("已保存"))
            try await Task.sleep(for: .seconds(1))
            XCTAssertEqual(element("booking.title").value as? String, "办电话卡", "后来打开的面板被收起了")
            XCTAssertEqual(element("booking.note").value as? String, "写到一半")
            try await mock(.down)
            button("关闭面板").tap()
            XCTAssertTrue(element("booking.title").waitForNonExistence(timeout: Self.timeout))
        }
    }

    @MainActor
    func testTitleIsRequired() async throws {
        try await openBookings()
        edit("星原山庄 2 晚")
        type("booking.title", "", replace: true)
        element("booking.save").tap()
        waitFor(text("写一下要订什么"))
        XCTAssertTrue(text("改预订项").exists)
    }

    /// 加一项不挂在日程项上的事，撤回后又没了。
    @MainActor
    func testAddBookingThenUndo() async throws {
        try await openBookings()
        element("bookings.add").tap()
        waitFor(text("加一项预订"))
        type("booking.title", "订机场接送")
        element("booking.submit").tap()
        waitFor(text("已加上"))
        let row = element("bookings.row.订机场接送")
        waitFor(row)
        tapVisible(waitFor(button("撤回")))
        XCTAssertTrue(row.waitForNonExistence(timeout: TPUITestCase.timeout))
    }

    /// 删除进回收站，撤回回来。
    @MainActor
    func testDeleteThenUndo() async throws {
        try await openBookings()
        edit("星原山庄 2 晚")
        element("booking.delete").tap()
        waitFor(text("已删除"))
        let row = element("bookings.row.星原山庄 2 晚")
        XCTAssertTrue(row.waitForNonExistence(timeout: TPUITestCase.timeout))
        tapVisible(waitFor(button("撤回")))
        waitFor(row)
    }

    /// 「不用了」挪到「订好了和不用了」，「改回待订」再回来。
    @MainActor
    func testDropThenReopen() async throws {
        // 这一条要等提示自己走开：用 App 平时的 6 秒，不用界面测试的 60 秒。
        try await openBookings(["TP_TOAST_SECONDS": "6"])
        edit("星原山庄 2 晚")
        element("booking.drop").tap()
        // 等上一条提示走开：面板里也挂着提示，它的「撤回」和面板底部的按钮在同一个高度。
        XCTAssertTrue(text("已标为不用了").waitForNonExistence(timeout: TPUITestCase.timeout))
        edit("星原山庄 2 晚")
        element("booking.reopen").tap()
        waitFor(text("已改回待订"))
    }

    /// 从一行的「传凭证」选两张图传上去（同一组改动），方块出来；删掉一张，提示里能撤回。
    @MainActor
    func testUploadVoucherFromRow() async throws {
        try await openBookings(Self.samples)
        let open = button("「星原山庄 2 晚」的凭证")
        scrollTo(open)
        open.tap()
        waitFor(text("星原山庄 2 晚 · 凭证"))
        waitFor(element("attachments.choose")).tap()
        waitFor(element("voucher.tile.示例-湖.png"))
        waitFor(element("voucher.tile.示例-山.png"))
        waitFor(text("已加上"))
        tapVisible(button("删掉 示例-湖.png"))
        waitFor(text("已删掉"))
        XCTAssertTrue(element("voucher.tile.示例-湖.png").waitForNonExistence(timeout: TPUITestCase.timeout))
    }

    /// 做完的标准：我来订 → 标为已订并「记到账本」→ 记一笔面板打开那一笔核对 → 账本的明细里有这一笔。
    @MainActor
    func testMarkBookedRecordsTheExpense() async throws {
        try await openBookings()
        let row = element("bookings.row.办电话卡")
        scrollTo(row)
        row.buttons["我来订"].tap()
        waitFor(text("已认领"))
        tapVisible(row.buttons["标为已订"])
        waitFor(text("标为已订：办电话卡"))
        let amount = waitFor(element("mark.amount"))
        amount.tap()
        amount.typeText("3000")
        let record = app.switches.firstMatch
        tapVisible(waitFor(record))
        element("mark.submit").tap()
        // 记上的那一笔打开在记一笔面板里核对分摊。
        waitFor(text("改这笔账"))
        XCTAssertEqual(element("expense.amount").value as? String, "JP¥3,000")
        app.buttons["关闭面板"].firstMatch.tap()
        waitFor(app.tabBars.buttons["账本"]).tap()
        let line = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS '办电话卡'")).firstMatch
        scroll(to: line, 12)
        waitFor(line)
    }

    /// 我负责的待订：「放弃认领」在「改」面板里。
    @MainActor
    func testUnclaimFromEditSheet() async throws {
        try await openBookings()
        let row = element("bookings.row.办电话卡")
        scrollTo(row)
        row.buttons["我来订"].tap()
        waitFor(text("已认领"))
        edit("办电话卡")
        tapVisible(element("booking.unclaim"))
        waitFor(text("已放弃认领"))
        waitFor(row.buttons["我来订"])
    }
}
