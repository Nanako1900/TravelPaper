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

    /// 回程前一天和当天，打开 App 直接进「今天」就有「出境前先办退税」，不用先去账本。在「下一站」下面。
    @MainActor
    func testTheRefundReminderIsThereWithoutVisitingTheLedger() async throws {
        for (day, line) in [("3 07:19", "明天 12/14 周一 回程。"), ("4 07:19", "今天 12/14 周一 回程。")] {
            for largest in [false, true] {
                try await launch(Mock(tripDay: day))
                if largest { relaunchLargest() }
                waitFor(text("示例之旅")).tap()
                let pin = waitFor(element("today.taxRefunds"))
                XCTAssertTrue(pin.staticTexts["出境前先办退税"].exists && pin.staticTexts[line].exists, pin.debugDescription)
                XCTAssertLessThan(waitFor(element("today.next")).frame.maxY, pin.frame.minY)
                // 平常的字滚到整块都露出来；最大的字一屏放不下，从标题看起。
                let last = pin.staticTexts.matching(NSPredicate(format: "label BEGINSWITH '东西要带在身上'")).firstMatch
                scroll(to: largest ? pin.staticTexts["出境前先办退税"] : last, 8)
                snap("today", "refund--\(day.hasPrefix("3") ? "day-before" : "departure")\(largest ? "--largest" : "")")
            }
        }
        // 平常的日子没有。
        try await open("1 16:00")
        XCTAssertFalse(element("today.taxRefunds").exists)
    }

    /// 退税清单没读到：别的照常；下拉再读，读到以后「下一站」不动。
    @MainActor
    func testTheRefundReminderIsReadAgainAfterAFailure() async throws {
        try await launch(Mock(tripDay: "4 07:19", refundsDown: true), extraEnv: ["TP_OPEN_BOOK": Self.book])
        let next = waitFor(element("today.next"))
        waitFor(element("today.timeline"))
        XCTAssertFalse(element("today.taxRefunds").waitForExistence(timeout: 2))
        let before = next.frame
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/__mock/refunds")!)
        request.httpMethod = "POST"
        request.httpBody = Data(#"{"down":false}"#.utf8)
        _ = try await URLSession.shared.data(for: request)
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.25))
            .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.85)))
        waitFor(element("today.taxRefunds"))
        settled(next)
        XCTAssertEqual(next.frame, before, "下一站被推走了")
    }

    /// 换成最大的字重开。
    @MainActor
    private func relaunchLargest() {
        app.terminate()
        app.launchArguments = Self.largest
        app.launch()
    }

    /// 最大的字一屏放不下几样：一点一点往上拖，直到它整个露在悬浮按钮上面。
    @MainActor
    private func bringUp(_ e: XCUIElement) {
        for _ in 0..<12 where e.frame.maxY > actions.minY - 8 {
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.05, dy: 0.6))
                .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.05, dy: 0.45)),
                       withVelocity: .default, thenHoldForDuration: 0.1)
        }
        settled(e)
        XCTAssertLessThanOrEqual(e.frame.maxY, actions.minY)
    }

    /// 等它停下来。
    @MainActor
    private func settled(_ e: XCUIElement) {
        for _ in 0..<20 {
            let frame = e.frame
            Thread.sleep(forTimeInterval: 0.3)
            if e.frame == frame { return }
        }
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
        relaunchLargest()
        XCTAssertLessThan(waitFor(due).frame.maxY, waitFor(element("today.next")).frame.minY)
        bringUp(due)
        snap("today", "due-today--largest")
        tapVisible(due)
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
        relaunchLargest()
        waitFor(text("示例之旅")).tap()
        scroll(to: waitFor(ticket), 8)
        tapVisible(ticket)
        waitFor(element("voucher.saved"))
        waitFor(element("voucher.viewer"))
        snap("today", "voucher-offline--largest")
    }

    /// `tapVisible` 点的那一处离悬浮按钮只差一点时（CI 上差 2.65 点），点中过「拍一张」：先挪开再点。
    @MainActor
    func testTapVisibleKeepsClearOfTheFloatingButtons() async throws {
        try await open("1 09:30", largest: true)
        let ticket = waitFor(element("today.open.雾川博物馆门票"))
        scroll(to: ticket, 8)
        // 慢慢拖到它的正中间正好在按钮上沿的上面一点点。
        let x = app.frame.width * 0.05
        for _ in 0..<12 {
            let off = ticket.frame.midY - (button("拍一张").frame.minY - 2)
            if abs(off) < 1.5 { break }
            // 头 10 点左右系统还没当成拖动，补上。
            let from = app.coordinate(withNormalizedOffset: .zero).withOffset(CGVector(dx: x, dy: app.frame.height * 0.5))
            from.press(forDuration: 0.05, thenDragTo: from.withOffset(CGVector(dx: 0, dy: -off - (off > 0 ? 10 : -10))),
                       withVelocity: .slow, thenHoldForDuration: 0.3)
        }
        let gap = button("拍一张").frame.minY - ticket.frame.midY
        XCTAssertTrue((0...5).contains(gap), "没有摆到按钮边上：差 \(gap)")
        tapVisible(ticket)
        waitFor(element("voucher.viewer"), 10)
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
        for largest in [false, true] {
            let end = largest ? "--largest" : ""
            try await launch(Mock(tripDay: "3 13:00"))
            if largest { relaunchLargest() }
            waitFor(text("示例之旅")).tap()
            let next = waitFor(element("today.next.item"))
            XCTAssertTrue(next.label.contains("手作工坊") && next.label.contains("下午"), next.label)
            // 这天没有阿树不去的，不用切换。
            XCTAssertFalse(element("today.whose").exists)
            if largest { bringUp(next) }
            snap("today", "split--ashu\(end)")

            let back = element("today.allBooks")
            for _ in 0..<4 where !back.isHittable { app.swipeDown() }
            back.tap()
            let logout = waitFor(element("home.logout"))
            scroll(to: logout, 8)
            tapVisible(logout)
            let name = waitFor(element("login.devName"))
            scroll(to: name, 8)
            tapVisible(name)
            name.typeText("小禾")
            element("login.devSubmit").tap()
            waitFor(text("示例之旅")).tap()
            waitFor(next)
            XCTAssertTrue(next.label.contains("看星星"), next.label)
            XCTAssertFalse(element("today.open.星原手作工坊").exists)
            if largest { bringUp(next) }
            snap("today", "split--xiaohe\(end)")

            // 安排默认只有自己的；换成「全部」看得到阿树他们的，下一站还是自己的。
            let theirs = element("today.item.手作工坊")
            XCTAssertFalse(theirs.exists)
            let everyone = element("today.whose").buttons["全部"]
            scroll(to: everyone, 14)
            tapVisible(everyone)
            waitFor(theirs)
            XCTAssertTrue(theirs.label.contains("只有 阿树、团团 去"), theirs.label)
            XCTAssertTrue(next.label.contains("看星星"), next.label)
            snap("today", "split--everyone\(end)")
        }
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
