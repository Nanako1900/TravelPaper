import XCTest

/// iOS 03 第二部分 A：路上打开就知道下一站去哪、怎么去、要出示什么。截图存到 `Screenshots/today/`（没有参考图：
/// 次序和网页不同），最大字号的带 `--largest`。
final class TodayFirstUITests: TPUITestCase {
    static let book = TodayUITests.book
    static let largest = ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]

    @MainActor
    func open(_ day: String, largest: Bool = false, extraEnv: [String: String] = [:]) async throws {
        try await launch(Mock(tripDay: day), extraEnv: ["TP_OPEN_BOOK": Self.book].merging(extraEnv) { $1 })
        if largest {
            app.terminate()
            app.launchArguments = Self.largest
            app.launch()
        }
        waitFor(element("today.next"))
        waitFor(element("today.showToday"))
    }

    /// 悬浮的「拍一张」「记一笔」占的地方。
    @MainActor
    var actions: CGRect { button("拍一张").frame.union(button("记一笔").frame) }

    /// 有人贴了链接的用那个链接，自动生成的搜索不算；今天页和「这一天怎么走」一样。
    @MainActor
    func testNavigationUsesThePastedLink() async throws {
        let pasted = "https://maps.app.goo.gl/shili"
        try await launch(Mock(tripDay: "1 09:30"), extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_SHOW_LINKS": "1"])
        try await call("PATCH", "/items/0195f000-0000-7000-8000-000000000205",
                       #"{"place":{"name":"雾川博物馆","address":null,"maps_url":"\#(pasted)"}}"#)
        app.terminate()
        app.launch()
        tapVisible(waitFor(button("导航到 雾川博物馆")))
        waitFor(text(pasted))
        let link = button("这一天怎么走")
        scroll(to: link, 6)
        tapVisible(link)
        waitFor(element("route.page"))
        // 市场午饭没有人贴：坐公共交通过去。
        tapVisible(button("导航到 雾川早市"))
        let directions = NSPredicate(format: "label BEGINSWITH 'https://www.google.com/maps/dir/?api=1&destination='")
        waitFor(app.staticTexts.matching(directions).firstMatch)
        tapVisible(button("导航到 雾川博物馆"))
        waitFor(text(pasted))
    }

    /// 直接调假后端的一个接口（另一个人改的）。
    @MainActor
    func call(_ method: String, _ path: String, _ body: String, version: Int = 1) async throws {
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)\(path)")!)
        request.httpMethod = method
        request.setValue("\"\(version)\"", forHTTPHeaderField: "If-Match")
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        request.setValue("application/merge-patch+json", forHTTPHeaderField: "Content-Type")
        request.httpBody = Data(body.utf8)
        let (data, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200, "\(path) \(String(decoding: data, as: UTF8.self))")
    }

    /// 从上到下：下一站、要出示的、今晚住、今天的安排、提醒、待整理。
    @MainActor
    func testTheNextStopComesBeforeTheReminders() async throws {
        try await open("1 16:00")
        let order = ["today.next", "today.showToday", "today.stay", "today.timeline", "today.attention", "today.inbox.go"]
        let tops = order.map { waitFor(element($0)).frame.minY }
        XCTAssertEqual(tops, tops.sorted(), "\(zip(order, tops).map { "\($0) \($1)" })")
        XCTAssertFalse(element("today.due").exists)
        // 首屏就看得全下一站，悬浮的按钮不挡。
        XCTAssertLessThanOrEqual(element("today.next").frame.maxY, actions.minY)
        snap("today", "next-stop")
    }

    /// 今天就到期的在「下一站」上面留一行，点进它的页面。
    @MainActor
    func testWhatIsDueTodayStaysOnTop() async throws {
        try await reset(Mock(tripDay: "1 16:00"))
        try await launch(Mock(tripDay: "1 16:00"), extraEnv: ["TP_OPEN_BOOK": Self.book])
        try await call("PATCH", "/bookings/0195f000-0000-7000-8000-000000000403", #"{"due_date":"2026-12-11"}"#)
        app.terminate()
        app.launch()
        let due = waitFor(element("today.due"))
        XCTAssertTrue(due.label.contains("雾川到星原的特急"), due.label)
        XCTAssertLessThan(due.frame.maxY, waitFor(element("today.next")).frame.minY)
        XCTAssertLessThanOrEqual(element("today.next").frame.maxY, actions.minY)
        snap("today", "due-today")
        due.tap()
        waitFor(element("bookings.page"))
    }

    /// 从打开 App 到看见凭证两次点击；读过一次之后断网也能开。没有凭证的进到那一项。
    @MainActor
    func testAVoucherIsTwoTapsAwayAndOpensOffline() async throws {
        try await launch(Mock(tripDay: "1 09:30"), extraEnv: ["TP_IN_MEMORY_STORE": "0"])
        waitFor(text("示例之旅")).tap()
        let ticket = waitFor(element("today.open.雾川博物馆门票"))
        XCTAssertTrue(ticket.label.contains("看凭证"), ticket.label)
        XCTAssertTrue(reachable(ticket), "首屏点不到 \(ticket.frame)")
        ticket.tap()
        waitFor(element("voucher.saved"))
        XCTAssertTrue(app.navigationBars["博物馆门票.png"].exists)
        app.navigationBars.buttons.firstMatch.tap()
        // 今晚住：昨天入住的，凭证也在。
        let stay = waitFor(element("today.open.河畔旅舍"))
        scroll(to: stay, 4)
        tapVisible(stay)
        waitFor(element("voucher.saved"))

        // 换成没人听的端口重开：还是两次点击。
        app.terminate()
        app.launchEnvironment["TP_SERVER_URL"] = "http://127.0.0.1:9"
        app.launchEnvironment["TP_RESET"] = "0"
        app.launch()
        waitFor(text("示例之旅")).tap()
        waitFor(ticket).tap()
        waitFor(element("voucher.saved"))
        waitFor(element("voucher.viewer"))
        snap("today", "voucher-offline")
    }

    @MainActor
    func testWithoutAVoucherItOpensTheItem() async throws {
        try await open("3 13:00")
        let row = waitFor(element("today.open.星原手作工坊"))
        XCTAssertTrue(row.label.contains("看这一项"), row.label)
        scroll(to: row, 4)
        tapVisible(row)
        waitFor(element("item.title"))
        XCTAssertEqual(element("item.title").label, "手作工坊")
    }

    /// 分头行动的那天：阿树下午去工坊（只写了「下午」），小禾不去。两个人各自登录，各看到各自的下一站。
    @MainActor
    func testEachOfThemSeesTheirOwnNextStop() async throws {
        try await launch(Mock(tripDay: "3 13:00"))
        waitFor(text("示例之旅")).tap()
        let next = waitFor(element("today.next.item"))
        XCTAssertTrue(next.label.contains("手作工坊") && next.label.contains("下午"), next.label)
        // 这天没有阿树不去的，不用切换。
        XCTAssertFalse(element("today.whose").exists)
        snap("today", "split--ashu")

        element("today.allBooks").tap()
        tapVisible(waitFor(element("home.logout")))
        let name = waitFor(element("login.devName"))
        name.tap()
        name.typeText("小禾")
        element("login.devSubmit").tap()
        waitFor(text("示例之旅")).tap()
        waitFor(next)
        XCTAssertTrue(next.label.contains("看星星"), next.label)
        XCTAssertFalse(element("today.open.星原手作工坊").exists)
        snap("today", "split--xiaohe")

        // 安排默认只有自己的；换成「全部」看得到阿树他们的，下一站还是自己的。
        let theirs = element("today.item.手作工坊")
        XCTAssertFalse(theirs.exists)
        let everyone = element("today.whose").buttons["全部"]
        scroll(to: everyone, 5)
        tapVisible(everyone)
        waitFor(theirs)
        XCTAssertTrue(theirs.label.contains("只有 阿树、团团 去"), theirs.label)
        XCTAssertTrue(next.label.contains("看星星"), next.label)
        snap("today", "split--everyone")
    }

    /// 「拍一张」「记一笔」不挡页尾：滑到最底下，最后一样东西在它们上面。推入的页面也一样。
    @MainActor
    private func toTheEnd(_ last: XCUIElement) {
        var before = CGRect.null
        for _ in 0..<20 where last.frame != before {
            before = last.frame
            app.swipeUp(velocity: .fast)
        }
    }

    @MainActor
    private func expectTheEndIsClear(_ last: XCUIElement, _ what: String, file: StaticString = #filePath, line: UInt = #line) {
        toTheEnd(waitFor(last))
        let bar = actions
        XCTAssertLessThanOrEqual(last.frame.maxY, bar.minY, "\(what) 被挡住：\(last.frame) \(bar)", file: file, line: line)
    }

    @MainActor
    func testTheFloatingButtonsLeaveTheEndOfThePageClear() async throws {
        try await open("1 16:00")
        expectTheEndIsClear(element("today.inbox.go"), "今天")
        snap("today", "end")
        try await openPushed()
    }

    @MainActor
    private func openPushed() async throws {
        app.terminate()
        app.launchEnvironment["TP_OPEN_BOOK"] = nil
        app.launchEnvironment["TP_OPEN_LINK"] = "\(Self.mockURL)/b/\(Self.book)/bookings"
        app.launch()
        waitFor(element("bookings.page"))
        let rows = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH 'bookings.row.'"))
        waitFor(rows.firstMatch)
        toTheEnd(rows.firstMatch)
        let bottom = rows.allElementsBoundByIndex.map(\.frame.maxY).max() ?? .infinity
        XCTAssertLessThanOrEqual(bottom, actions.minY, "预订清单的最后一行被挡住")
    }

    /// 最大的字：下一站和页尾都能整个滚到按钮上面；按钮后面是实的底色，不会压着半行字。
    @MainActor
    func testTheFloatingButtonsAtTheLargestSize() async throws {
        try await open("1 16:00", largest: true)
        let navigate = button("导航到 雾川汤屋")
        for _ in 0..<12 where !(navigate.exists && navigate.frame.maxY <= actions.minY) { app.swipeUp(velocity: .slow) }
        XCTAssertLessThanOrEqual(navigate.frame.maxY, actions.minY)
        XCTAssertGreaterThan(navigate.frame.minY, 60)
        XCTAssertTrue(navigate.isHittable)
        snap("today", "next-stop--largest")
        expectTheEndIsClear(element("today.inbox.go"), "今天")
        snap("today", "end--largest")
    }

    /// 「这一天怎么走」：路上时底部的按钮不挡最后一句。
    @MainActor
    func testRouteWhileOnTheRoad() async throws { try await route(largest: false, "route") }

    @MainActor
    func testRouteAtTheLargestSize() async throws { try await route(largest: true, "route--largest") }

    @MainActor
    private func route(largest: Bool, _ name: String) async throws {
        try await open("1 09:30", largest: largest)
        let link = button("这一天怎么走")
        scroll(to: link, 12)
        tapVisible(link)
        waitFor(element("route.page"))
        waitFor(app.buttons.matching(NSPredicate(format: "label BEGINSWITH '导航到'")).firstMatch)
        snap("today", name)
        expectTheEndIsClear(app.staticTexts["每段怎么走可以自己填，也可以让你的 AI 查好写进来。地图链接会打开 Google 地图。"], name)
    }
}
