import XCTest

/// 第 5 段 B：待整理和封面。截图照 reference/editing/inbox--default、inbox--open、cover-sheet--default
/// （frontend/scripts/visual-spec/states.mjs 里同名的状态：默认的时钟 12/1 10:00，书还没有封面，待整理里两张）。
final class InboxCoverUITests: TPUITestCase {
    static let book = TodayUITests.book

    @MainActor
    func openToday(_ extraEnv: [String: String] = [:], mock: Mock = Mock()) async throws {
        try await launch(mock, extraEnv: ["TP_OPEN_BOOK": Self.book].merging(extraEnv) { $1 })
        // 路上没有「还有几天」：等悬浮的「拍一张」。页面还没读到就往下滑，要点的会跑到屏幕上面去（慢的 CI 上见过）。
        waitFor(mock.tripDay == nil ? text("还有 9 天出发") : button("拍一张"))
    }

    /// 今天页的「去整理」进待整理。
    @MainActor
    func openInbox(_ extraEnv: [String: String] = [:]) async throws {
        try await openToday(extraEnv)
        let go = element("today.inbox.go")
        scroll(to: go, 6)
        tapVisible(waitFor(go))
        waitFor(element("inbox.page"))
        waitFor(element("inbox.tile.IMG_0412.png"))
    }

    // MARK: - 参考图

    @MainActor
    func testInboxDefault() async throws {
        try await openInbox()
        waitFor(text("只有你能看到"))
        XCTAssertTrue(element("inbox.tile.订单截图.png").exists)
        XCTAssertTrue(button("拍一张").exists)
        XCTAssertTrue(button("选文件").exists)
        snap("editing", "inbox--default")
    }

    @MainActor
    func testInboxOpen() async throws {
        try await openInbox()
        element("inbox.tile.IMG_0412.png").tap()
        waitFor(text("这一张"))
        waitFor(text("IMG_0412.png，加于 12/1 09:20"))
        XCTAssertTrue(element("inbox.newExpense").exists)
        XCTAssertTrue(element("inbox.fileTo").exists)
        XCTAssertTrue(element("inbox.delete").exists)
        snap("editing", "inbox--open")
    }

    @MainActor
    func testCoverSheet() async throws {
        try await openToday()
        tapVisible(waitFor(button("加封面")))
        waitFor(text("封面"))
        waitFor(element("photo.file"))
        XCTAssertTrue(element("photo.origin.own").exists)
        XCTAssertTrue(element("photo.save").exists)
        snap("editing", "cover-sheet--default")
    }

    // MARK: - 流程

    /// 做完的标准：一张待整理的图归到一项预订上，待整理里没有它了，那一项的凭证里有它；可以撤回。
    @MainActor
    func testFileAnInboxItemOntoABooking() async throws {
        try await openInbox()
        element("inbox.tile.IMG_0412.png").tap()
        waitFor(element("inbox.fileTo")).tap()
        waitFor(element("fileTo.kind.booking")).tap()
        let option = element("fileTo.option.星原山庄 2 晚")
        tapVisible(waitFor(option))
        waitFor(text("已归好"))
        XCTAssertTrue(element("inbox.tile.IMG_0412.png").waitForNonExistence(timeout: TPUITestCase.timeout))
        XCTAssertTrue(element("inbox.tile.订单截图.png").exists)

        // 预订清单里那一项的凭证有它。
        app.navigationBars.buttons.firstMatch.tap()
        let all = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '看全部'")).firstMatch
        scroll(to: all, 6)
        tapVisible(waitFor(all))
        let open = button("「星原山庄 2 晚」的凭证")
        scroll(to: open, 6)
        tapVisible(waitFor(open))
        waitFor(element("voucher.tile.IMG_0412.png"))
    }

    /// 记成一笔账：记一笔面板上面是这张图，记好以后它挂在这笔账上，待整理里没有它了。
    @MainActor
    func testRecordAnInboxItemAsAnExpense() async throws {
        try await openInbox()
        element("inbox.tile.订单截图.png").tap()
        waitFor(element("inbox.newExpense")).tap()
        let amount = waitFor(element("expense.amount"))
        if !(amount.value(forKey: "hasKeyboardFocus") as? Bool ?? false) { amount.tap() }
        amount.typeText("1200")
        element("expense.submit").tap()
        waitFor(text("已记一笔，小票也挂上了"))
        XCTAssertTrue(element("inbox.tile.订单截图.png").waitForNonExistence(timeout: TPUITestCase.timeout))
    }

    /// 删掉进回收站，撤回又回来。
    @MainActor
    func testDeleteAnInboxItemThenUndo() async throws {
        try await openInbox()
        element("inbox.tile.IMG_0412.png").tap()
        waitFor(element("inbox.delete")).tap()
        waitFor(text("已删掉"))
        let tile = element("inbox.tile.IMG_0412.png")
        XCTAssertTrue(tile.waitForNonExistence(timeout: TPUITestCase.timeout))
        tapVisible(waitFor(button("撤回")))
        waitFor(tile)
    }

    /// 旅行中今天页的「拍一张」（界面测试交出画出来的图）放进待整理：「放进待整理了」，待整理里多一张。
    @MainActor
    func testCaptureFromTodayGoesToTheInbox() async throws {
        try await openToday(["TP_PICKER_SAMPLES": "示例-湖.png:120,170,210"], mock: Mock(tripDay: "1 16:00"))
        let capture = button("拍一张")
        scroll(to: capture, 6)
        tapVisible(waitFor(capture))
        waitFor(text("放进待整理了"))
        let go = element("today.inbox.go")
        scroll(to: go, 6)
        tapVisible(waitFor(go))
        waitFor(element("inbox.tile.示例-湖.png"))
    }

    /// 拍了传不上去（服务器忙）：说「已存到手机」；关掉 App 重开，服务器好了，照片自己传上去（iOS 03 第 1 条）。
    @MainActor
    func testACaptureSurvivesKillingTheApp() async throws {
        let onDisk = ["TP_IN_MEMORY_STORE": "0"]
        try await openToday(["TP_PICKER_SAMPLES": "示例-湖.png:120,170,210"].merging(onDisk) { $1 },
                            mock: Mock(tripDay: "1 16:00", uploadsDown: true))
        tapVisible(waitFor(button("拍一张")))
        waitFor(text("已存到手机，会自己接着传。"))
        snap("editing", "capture--waiting")
        app.terminate()

        // 还是传不上去时重开：照片还在，退出登录前会说。
        app.launchEnvironment["TP_RESET"] = "0"
        app.launchEnvironment["TP_OPEN_BOOK"] = nil
        app.launch()
        tapVisible(waitFor(element("home.logout")))
        waitFor(text("还有 1 份照片或文件没传完，退出后会从这台手机上删掉。"))
        XCTAssertFalse(element("home.logoutAnyway").frame.intersects(element("home.logout").frame), "提醒被「退出登录」盖住了")
        snap("editing", "sign-out--unsent")
        tapVisible(waitFor(button("先不退出")))
        app.terminate()

        var request = URLRequest(url: URL(string: "\(Self.mockURL)/__mock/uploads")!)
        request.httpMethod = "POST"
        request.httpBody = Data(#"{"down":false}"#.utf8)
        _ = try await URLSession.shared.data(for: request)
        app.launchEnvironment["TP_OPEN_BOOK"] = Self.book
        app.launch()
        waitFor(text("放进待整理了"))
        let go = element("today.inbox.go")
        scroll(to: go, 6)
        tapVisible(waitFor(go))
        waitFor(element("inbox.tile.示例-湖.png"))
    }

    /// 做完的标准：加封面（自己拍的）→ 今天页有封面，「换封面」里能看到它、设主图和删掉。
    @MainActor
    func testSetACover() async throws {
        try await openToday(["TP_PICKER_SAMPLES": "示例-湖.png:120,170,210"])
        tapVisible(waitFor(button("加封面")))
        waitFor(element("photo.file")).tap()
        waitFor(text("已选：示例-湖.png"))
        element("photo.save").tap()
        waitFor(text("配图已加上"))
        let manage = button("换封面")
        tapVisible(waitFor(manage))
        waitFor(element("photos.remove.1"))
        XCTAssertTrue(element("photos.add").exists)
        XCTAssertFalse(button("加封面").exists)
    }

    /// 网上的照片要写来源：空着保存说一句，不发。
    @MainActor
    func testAPictureFromElsewhereNeedsASource() async throws {
        try await openToday(["TP_PICKER_SAMPLES": "示例-湖.png:120,170,210"])
        tapVisible(waitFor(button("加封面")))
        waitFor(element("photo.file")).tap()
        element("photo.origin.external").tap()
        waitFor(element("photo.sourceName"))
        tapVisible(element("photo.save"))
        waitFor(text("写上来源，没有来源不能保存"))
    }
}
