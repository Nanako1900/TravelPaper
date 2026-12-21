import XCTest

/// 第 2 段 C：这一天怎么走、预订清单、凭证和离线。截图照 reference/reading/route--*.md、bookings--*.md
/// （frontend/scripts/visual-spec/states.mjs 里同名的状态，都在出发前，时钟是默认的 12/1 10:00）。
/// 离线的几张（offline--*）没有参考图：规格没覆盖离线（reference/README.md「没覆盖到的」）。
final class RouteBookingsUITests: TPUITestCase {
    static let book = TodayUITests.book

    @MainActor
    func openItinerary(_ extraEnv: [String: String] = [:]) async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_BOOK": Self.book].merging(extraEnv) { $1 })
        waitFor(app.tabBars.buttons["行程"]).tap()
        waitFor(text("12/10 周四 · 到雾川"))
    }

    /// 行程里「看这一天怎么走」（在时间线下面）。
    @MainActor
    func openRoute() {
        let link = element("itinerary.route")
        for _ in 0..<5 where !(link.exists && link.isHittable) { app.swipeUp() }
        waitFor(link).tap()
        waitFor(element("route.page"))
    }

    @MainActor
    func scrollTo(_ e: XCUIElement, file: StaticString = #filePath, line: UInt = #line) {
        for _ in 0..<6 where !(e.exists && e.isHittable) { app.swipeUp() }
        waitFor(e, file: file, line: line)
    }

    @MainActor
    func testRouteDay1() async throws {
        try await openItinerary()
        openRoute()
        waitFor(text("12/10 周四"))
        waitFor(text("雾川 · 当晚住 河畔旅舍"))
        waitFor(button("在地图上看这一天"))
        waitFor(text("步行 · 约 10 分钟"))
        XCTAssertTrue(button("导航到 河畔旅舍").exists)
        snap("reading", "route--day1")

        // 往下：每一段、回住处、说明。
        scrollTo(text("回住处"))
        XCTAssertTrue(text("沿河往北").exists)
        XCTAssertTrue(button("看这一段").exists)
        XCTAssertTrue(app.buttons.matching(NSPredicate(format: "label BEGINSWITH '加一段怎么走'")).firstMatch.exists)
        waitFor(text("每段怎么走可以自己填，也可以让你的 AI 查好写进来。地图链接会打开 Google 地图。"))
        // 返回回到那一天。
        app.navigationBars.buttons.firstMatch.tap()
        waitFor(element("itinerary.route"))
    }

    @MainActor
    func testRouteDay3WithTicket() async throws {
        try await openItinerary()
        element("itinerary.dateStrip").buttons.element(boundBy: 2).tap()
        waitFor(text("12/12 周六 · 去星原"))
        openRoute()
        waitFor(text("12/12 周六"))
        waitFor(text("从住处出发"))
        waitFor(text("长途票"))
        waitFor(text("特急 星风 3 号"))
        waitFor(text("你 负责"))
        XCTAssertTrue(text("待订").exists)
        snap("reading", "route--day3")

        // 长途票上「标为已订」：成功后是「已订」，可以撤回。
        let ticket = element("route.ticket")
        scrollTo(ticket.buttons["标为已订"])
        ticket.buttons["标为已订"].tap()
        waitFor(text("已标为已订"))
        waitFor(ticket.staticTexts["已订"])
        XCTAssertFalse(ticket.buttons["标为已订"].exists)
        button("撤回").tap()
        waitFor(ticket.buttons["标为已订"])
        scrollTo(text("巴士 · 约 35 分钟 · JP¥600"))
        XCTAssertTrue(text("每人").exists)
    }

    /// 预订清单从今天页的「看全部 … 件」推入。
    @MainActor
    func openBookings() async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_BOOK": Self.book])
        waitFor(text("还有 9 天出发"))
        let all = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '看全部'")).firstMatch
        scrollTo(all)
        all.tap()
        waitFor(element("bookings.page"))
        waitFor(text("轮到你"))
    }

    @MainActor
    func testBookingsDefault() async throws {
        try await openBookings()
        waitFor(text("4 件"))
        waitFor(text("最晚 12/4 订 · 还剩 3 天"))
        XCTAssertTrue(text("12/8 前可以免费取消").exists)
        XCTAssertTrue(element("bookings.add").exists)
        snap("reading", "bookings--default")

        scrollTo(text("订好了和不用了"))
        scrollTo(text("实付 JP¥36,000 · 确认号 SAMPLE-0001"))
        XCTAssertTrue(button("「河畔旅舍 2 晚」的凭证").exists)
        XCTAssertTrue(text("小禾订好了").exists)
    }

    @MainActor
    func testBookingsConflict() async throws {
        try await openBookings()
        let row = element("bookings.row.星原手作工坊")
        scrollTo(row)
        row.buttons["我来订"].tap()
        waitFor(text("小禾刚改过这条"))
        waitFor(button("用对方的"))
        XCTAssertTrue(button("还是我来订").exists)
        // 照网页的截法：让冲突提示在第一屏里（网页参考图是整页）。
        let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.7))
        start.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.45)))
        snap("reading", "bookings--conflict")

        button("还是我来订").tap()
        waitFor(text("已认领"))
        XCTAssertFalse(text("小禾刚改过这条").exists)
    }

    /// 我来订 → 我负责 →「标为已订」面板填实付金额和确认号 → 订好了，可以撤回。没有参考图。
    @MainActor
    func testClaimThenMarkBooked() async throws {
        try await openBookings()
        let row = element("bookings.row.办电话卡")
        scrollTo(row)
        row.buttons["我来订"].tap()
        waitFor(text("已认领"))
        waitFor(row.buttons["标为已订"]).tap()
        waitFor(text("标为已订：办电话卡"))
        let amount = waitFor(element("mark.amount"))
        amount.tap()
        amount.typeText("12.5")
        element("mark.submit").tap()
        waitFor(text("写一个整数，比如 36000"))
        amount.tap()
        amount.typeText(XCUIKeyboardKey.delete.rawValue + XCUIKeyboardKey.delete.rawValue)
        amount.typeText("0")
        element("mark.submit").tap()
        waitFor(text("已标为已订"))
        waitFor(row.staticTexts["实付 JP¥120"])
        XCTAssertTrue(row.staticTexts["已订"].exists)
    }

    /// 凭证：从预订清单打开河畔旅舍的订单图，存到手机上；面板里的方块写「已存到手机」。没有参考图。
    @MainActor
    func testOpenVoucherFromBookings() async throws {
        try await openBookings()
        let open = button("「河畔旅舍 2 晚」的凭证")
        scrollTo(open)
        open.tap()
        waitFor(text("河畔旅舍 2 晚 · 凭证"))
        let tile = waitFor(element("voucher.tile.河畔旅舍订单.png"))
        XCTAssertEqual(tile.value as? String, "已存到手机")
        tile.tap()
        waitFor(element("voucher.saved"))
        waitFor(element("voucher.viewer"))
        XCTAssertTrue(app.navigationBars["河畔旅舍订单.png"].exists)
    }

    /// 做完的标准：断网后重开 App，看过的每一天、每个详情、每张凭证都还能看，并标明是哪一刻的内容。
    /// 第一次在线、用手机上的存储（不用内存）看第 1 天、入住河畔旅舍的详情和它的凭证、这一天怎么走；
    /// 然后把服务器地址换成一个没人听的端口，不清存储，重开。没有参考图。
    @MainActor
    func testOfflineRelaunchShowsWhatWasSeen() async throws {
        try await openItinerary(["TP_IN_MEMORY_STORE": "0"])
        openRoute()
        waitFor(text("步行 · 约 10 分钟"))
        app.navigationBars.buttons.firstMatch.tap()
        let stay = element("itinerary.item.入住河畔旅舍")
        scrollTo(stay)
        stay.tap()
        waitFor(element("item.title"))
        let tile = element("voucher.tile.河畔旅舍订单.png")
        scrollTo(tile)
        tile.tap()
        waitFor(element("voucher.saved"))

        app.terminate()
        app.launchEnvironment["TP_SERVER_URL"] = "http://127.0.0.1:9"
        app.launchEnvironment["TP_RESET"] = "0"
        app.launch()

        waitFor(app.tabBars.buttons["行程"]).tap()
        waitFor(text("12/10 周四 · 到雾川"))
        let note = NSPredicate(format: "label BEGINSWITH '没连上网络'")
        waitFor(app.staticTexts.matching(note).firstMatch)
        snap("reading", "offline--day")

        scrollTo(stay)
        stay.tap()
        waitFor(element("item.title"))
        XCTAssertTrue(app.staticTexts.matching(note).firstMatch.exists)
        scrollTo(tile)
        XCTAssertEqual(tile.value as? String, "已存到手机")
        snap("reading", "offline--item")
        tile.tap()
        waitFor(element("voucher.saved"))
        waitFor(element("voucher.viewer"))
        waitFor(app.staticTexts.matching(note).firstMatch)
        snap("reading", "offline--voucher")

        // 这一天怎么走也还在。
        app.navigationBars.buttons.firstMatch.tap()
        app.navigationBars.buttons.firstMatch.tap()
        openRoute()
        waitFor(text("步行 · 约 10 分钟"))
        XCTAssertTrue(app.staticTexts.matching(note).firstMatch.exists)
    }
}
