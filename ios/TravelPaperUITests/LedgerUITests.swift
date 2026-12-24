import XCTest

/// 第 3 段 A：账本和退税。每个状态截一张图，文件名和设置照 reference/ledger/*.md
/// （frontend/scripts/visual-spec/states.mjs 里同名的状态）。整页的状态只截第一屏，往下的部分用断言检查。
final class LedgerUITests: TPUITestCase {
    static let book = TodayUITests.book

    @MainActor
    func open(_ mock: Mock = Mock()) async throws {
        try await launch(mock, extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "ledger"])
    }

    /// 往上滑，直到这个元素可以点（最多滑 10 次）。
    @MainActor
    @discardableResult
    func scrollTo(_ e: XCUIElement, file: StaticString = #filePath, line: UInt = #line) -> XCUIElement {
        scroll(to: e, 10)
        XCTAssertTrue(e.isHittable, "\(e) 滑不到", file: file, line: line)
        return e
    }

    /// 辅助功能的大字：每个人那一块不会因为金额不换行而被挤成一个字一行（那样这一块有十来屏高）。
    @MainActor
    func testLargestTextKeepsRowsReadable() async throws {
        try await reset(Mock())
        app = XCUIApplication()
        app.launchEnvironment = ["TP_SERVER_URL": Self.mockURL, "TP_FIXED_NOW": Self.fixedNow, "TP_RESET": "1",
                                 "TP_IN_MEMORY_STORE": "1", "TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "ledger"]
        app.launchArguments = ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        let members = element("ledger.members")
        scrollTo(members)
        let screen = app.windows.firstMatch.frame.height
        XCTAssertLessThan(members.frame.height, screen * 2, "每个人那一块被挤成了一个字一行")
    }

    @MainActor
    func testDefault() async throws {
        try await open()
        waitFor(text("你还欠大家 CN¥1,142.02"))
        // 退税：我的（含个人买的外套）和共同的分开，在路上和没到门槛分开。
        XCTAssertTrue(element("refunds.mine").label.contains("在路上 CN¥97.00 · 没到门槛 CN¥20.37"))
        XCTAssertTrue(element("refunds.shared").label.contains("在路上 CN¥72.75 · 没到门槛 CN¥20.37"))
        XCTAssertTrue(text("下一笔建议团团来付，目前垫得最少。").exists)
        // 出发前「记一笔」是账本自己的按钮，没有「拍一张」。
        XCTAssertTrue(button("记一笔").exists)
        XCTAssertFalse(button("拍一张").exists)
        snap("ledger", "ledger--default")

        // 往下：怎么结清、汇率、预算和实际、明细。
        scrollTo(button("标为已转"))
        scrollTo(text("汇率"))
        scrollTo(element("ledger.budget.total"))
        scrollTo(text("明细"))
        waitFor(text("11 笔 · 分摊的合计 CN¥4,690.44"))
    }

    @MainActor
    func testFirstScreen() async throws {
        try await open()
        waitFor(text("你还欠大家 CN¥1,142.02"))
        waitFor(button("去看汇率"))
        snap("ledger", "ledger--first-screen")
        // 「去看汇率」跳到汇率那一节。
        button("去看汇率").tap()
        waitFor(element("ledger.rates"))
    }

    @MainActor
    func testOnTheRoad() async throws {
        try await open(.init(tripDay: "1 16:00"))
        waitFor(text("你还欠大家 CN¥1,142.02"))
        // 路上由各页之上的「拍一张 · 记一笔」代替账本自己的按钮。
        waitFor(button("拍一张"))
        XCTAssertTrue(button("记一笔").exists)
        XCTAssertEqual(app.buttons.matching(identifier: "记一笔").count, 1)
        snap("ledger", "ledger--on-the-road")
    }

    @MainActor
    func testDepartures() async throws {
        try await open(.init(scenario: "departures"))
        waitFor(element("ledger.summary"))
        waitFor(element("ledger.members"))
        snap("ledger", "ledger--departures")
        scrollTo(element("ledger.settle"))
    }

    @MainActor
    func testLoading() async throws {
        try await open(.init(scenario: "slow"))
        waitFor(element("ledger.loading"))
        snap("ledger", "ledger--loading")
    }

    @MainActor
    func testEmpty() async throws {
        try await launch()
        waitFor(element("home.newBook")).tap()
        let title = waitFor(element("newBook.title"))
        title.tap()
        title.typeText("周末小旅")
        pickDate("出发", day: 19)
        pickDate("回来", day: 20)
        element("newBook.submit").tap()
        waitFor(text("开好了"))
        button("打开空白的行程").tap()
        waitFor(app.tabBars.buttons["账本"]).tap()
        waitFor(text("还没有记账。"))
        XCTAssertTrue(text("两清").exists)
        snap("ledger", "ledger--empty")
    }

    @MainActor
    func testFilterTax() async throws {
        try await open()
        waitFor(text("你还欠大家 CN¥1,142.02"))
        let refund = scrollTo(element("ledger.filter.refund"))
        refund.tap()
        waitFor(button("标了退税的")).tap()
        waitFor(text("4 笔 · 分摊的合计 CN¥1,511.74"))
        // 明细的标题在屏幕顶上（网页的这张图聚焦在明细这一节）。
        let heading = text("明细")
        while heading.frame.minY > 120 { app.swipeUp(velocity: .slow) }
        snap("ledger", "ledger--filter-tax")
        button("清除筛选").tap()
        waitFor(text("11 笔 · 分摊的合计 CN¥4,690.44"))
    }

    @MainActor
    func testTaxRefunds() async throws {
        try await open()
        waitFor(button("退税清单")).tap()
        waitFor(element("taxRefunds.page"))
        waitFor(text("你的护照"))
        XCTAssertTrue(text("够门槛的话预计退 JP¥420").exists)
        XCTAssertTrue(text("按登记的状态合计，没到门槛的也算在内，不等于在路上的退税。").exists)
        snap("ledger", "tax-refunds--default")
        scrollTo(text("日本的退税规则"))
    }

    @MainActor
    func testTaxRefundsBeforeFlight() async throws {
        try await open(.init(tripDay: "4 09:00"))
        waitFor(button("退税清单")).tap()
        waitFor(text("出境前先办退税"))
        waitFor(text("今天 12/14 周一 回程。"))
        snap("ledger", "tax-refunds--before-flight")
    }
}
