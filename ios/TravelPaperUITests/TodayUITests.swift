import XCTest

/// 第 2 段 A：今天。每个状态截一张图，文件名和设置照 reference/reading/today--*.md
/// （frontend/scripts/visual-spec/states.mjs 里同名的状态）。
final class TodayUITests: TPUITestCase {
    static let book = "0195f000-0000-7000-8000-000000000001"

    @MainActor
    func open(_ mock: Mock = Mock()) async throws {
        try await launch(mock, extraEnv: ["TP_OPEN_BOOK": Self.book])
    }

    @MainActor
    func testBefore() async throws {
        try await open()
        waitFor(text("还有 9 天出发"))
        waitFor(button("「最后一晚住哪」还没定下选哪个，最晚 12/3 要定"))
        XCTAssertTrue(text("12/10 周四 出发，12/14 周一 回来。3 个人，4 晚。").exists)
        XCTAssertTrue(text("雾川").exists)
        XCTAssertTrue(button("加封面").exists)
        snap("reading", "today--before")

        // 往下：和定稿相比、预订清单、出发那天。
        app.swipeUp()
        waitFor(text("改了 6 处，其中 5 处经 AI"))
        app.swipeUp()
        waitFor(text("还有 4 件没订"))
        waitFor(element("today.departure"))
        XCTAssertTrue(text("最后一段回住处比较晚，确认一下末班车。").waitForExistence(timeout: TPUITestCase.timeout))
    }

    @MainActor
    func testBeforeWithCover() async throws {
        try await open(.init(cover: "busy"))
        waitFor(text("还有 9 天出发"))
        waitFor(button("换封面"))
        XCTAssertFalse(button("加封面").exists)
        // 等原图淡入。
        try await Task.sleep(for: .seconds(1))
        snap("reading", "today--before-cover")
    }

    @MainActor
    func testOnTheRoad() async throws {
        try await open(.init(tripDay: "1 16:00"))
        waitFor(text("今天在雾川"))
        waitFor(text("路上 · 第 2 天 · 12/11 周五"))
        waitFor(element("today.next"))
        XCTAssertTrue(text("这一段怎么走还没写。").exists)
        XCTAssertTrue(button("记一笔").exists)
        XCTAssertTrue(button("拍一张").exists)
        snap("reading", "today--on-the-road")

        app.swipeUp()
        waitFor(text("现在"))
        app.swipeUp()
        waitFor(text("确认号 SAMPLE-0001"))
    }

    /// 收款人或负责的人没登录过、没人认领，提醒转给了全体：写明原来是谁的。小禾标了一笔转给团团（没登录过）的，阿树在看。
    @MainActor
    func testRemindersMeantForSomeoneElse() async throws {
        try await open(.init(tripDay: "0 09:00"))
        waitFor(text("今天在雾川"))
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/__mock/sent")!)
        request.httpMethod = "POST"
        request.httpBody = Data(#"{"amount":20000,"from":"he","to":"tuan"}"#.utf8)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
        for largest in [false, true] {
            app.terminate()
            if largest { app.launchArguments = TodayFirstUITests.largest }
            app.launch()
            let payment = button("小禾标了一笔转给团团的已转，对方现在确认不了，等同行人替TA确认")
            // 最后一条是指给阿树自己的：同一句，不加原来是谁的。
            for line in ["「河边食堂订位」12/9 前要订，已经过期了，原来指给团团，现在没人接手",
                         "「办电话卡」12/9 前要订，已经过期了，还没人认领", "「雾川到星原的特急」12/7 前要订，已经过期了"] {
                waitFor(button(line))
            }
            waitFor(payment)
            XCTAssertFalse(app.buttons.matching(NSPredicate(format: "label CONTAINS '等你确认收到'")).firstMatch.exists)
            scroll(to: payment, 14)
            snap("today", largest ? "reminders--for-others--largest" : "reminders--for-others")
        }
    }

    /// 隔夜回到前台（iOS 03 第 8 条）：今天页和行程都在新的一天。`TP_NOW_ON_RETURN` 让固定的时钟在回来时换成第二天早上。
    @MainActor
    func testOvernightReturnLandsOnTheNewDay() async throws {
        try await launch(.init(tripDay: "1 16:00"), extraEnv: [
            "TP_OPEN_BOOK": Self.book, "TP_NOW_ON_RETURN": "2026-12-12T08:00:00+09:00", "TP_FOREGROUND_SECONDS": "0",
        ])
        waitFor(text("今天在雾川"))
        // 行程停在那时的今天。
        let see = button("看这一天的行程")
        scroll(to: see, 5)
        tapVisible(see)
        waitFor(text("12/11 周五 · 雾川一日"))
        XCUIDevice.shared.press(.home)
        XCTAssertTrue(app.wait(for: .runningBackground, timeout: Self.timeout) || app.state == .runningBackgroundSuspended)
        app.activate()
        waitFor(text("12/12 周六 · 去星原"))
        app.tabBars.buttons["今天"].tap()
        waitFor(text("今天在星原"))
    }

    /// 页面一直开着，到了 14:30，「下一站」从竹林步道换成后面的泡温泉。时钟从 14:29:05 开始走。
    @MainActor
    func testTheNextStopMovesOnWhileThePageStaysOpen() async throws {
        // 假后端按 `tripDay` 摆行程；App 的时钟另外给到秒。
        try await launch(.init(tripDay: "1 14:29"), extraEnv: [
            "TP_OPEN_BOOK": Self.book, "TP_FIXED_NOW": "2026-12-11T14:29:05+09:00", "TP_CLOCK_RUNS": "1",
        ])
        waitFor(text("今天在雾川"))
        waitFor(button("导航到 竹林步道入口"))
        waitFor(button("导航到 雾川汤屋"), 90)
        XCTAssertFalse(button("导航到 竹林步道入口").exists)
    }

    @MainActor
    func testDepartures() async throws {
        try await open(.init(scenario: "departures", tripDay: "1 16:00"))
        waitFor(text("今天在雾川"))
        waitFor(element("today.next"))
        snap("reading", "today--departures")
    }

    @MainActor
    func testBack() async throws {
        try await open(.init(tripDay: "5"))
        waitFor(text("还有这些没了结"))
        waitFor(text("你还欠大家 CN¥1,142.02"))
        // 我的：个人买的外套 97.00 在路上，药妆 20.37 没到门槛。共同的：陶杯 72.75 在路上。
        waitFor(element("refunds.mine"))
        XCTAssertTrue(element("refunds.mine").label.contains("在路上 CN¥97.00 · 没到门槛 CN¥20.37"))
        XCTAssertTrue(element("refunds.shared").label.contains("在路上 CN¥72.75 · 没到门槛 CN¥20.37"))
        XCTAssertFalse(button("记一笔").exists)
        snap("reading", "today--back")
    }

    @MainActor
    func testLoading() async throws {
        try await open(.init(scenario: "slow"))
        waitFor(element("today.loading"))
        snap("reading", "today--loading")
    }

    @MainActor
    func testError() async throws {
        try await open(.init(scenario: "error"))
        waitFor(button("重试"))
        waitFor(text("没能加载出来。"))
        snap("reading", "today--error")
    }

    @MainActor
    func testInviteSheet() async throws {
        try await open()
        waitFor(text("还有 9 天出发"))
        element("today.invite").tap()
        waitFor(text("邀请同行人"))
        waitFor(button("复制链接"))
        XCTAssertTrue(button("分享…").exists)
        snap("reading", "today--invite-sheet")
        button("复制链接").tap()
        waitFor(text("链接已复制。"))
    }

    @MainActor
    func testClaimThenUndo() async throws {
        try await open()
        waitFor(text("还有 9 天出发"))
        let row = element("today.booking.星原山庄 2 晚")
        scroll(to: row, 4)
        let claim = row.buttons["我来订"]
        waitFor(claim).tap()
        waitFor(text("已认领"))
        waitFor(row.buttons["标为已订"])
        button("撤回").tap()
        waitFor(row.buttons["我来订"])
    }

    /// 归档的书（没有参考图）：顶上一条说明，没有「邀请」「加封面」「我来订」这些写入口。
    @MainActor
    func testArchived() async throws {
        try await open()
        waitFor(text("还有 9 天出发"))
        try await archiveBook(Self.book)
        app.terminate()
        app.launch()
        waitFor(text("这本书已归档，只能看，不能改。"))
        waitFor(text("还有 9 天出发"))
        XCTAssertFalse(element("today.invite").exists)
        XCTAssertFalse(button("加封面").exists)
        for _ in 0..<3 { app.swipeUp() }
        waitFor(text("还有 4 件没订"))
        XCTAssertFalse(button("我来订").exists)
        XCTAssertFalse(button("标为已订").exists)
    }

    @MainActor
    func testBackToMyBooks() async throws {
        try await open()
        waitFor(element("today.allBooks")).tap()
        waitFor(element("home.newBook"))
    }
}
