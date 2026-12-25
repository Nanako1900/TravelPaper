import XCTest

/// 第 2 段 B：行程和日程详情。每个状态截一张图，文件名和设置照 reference/reading/itinerary--*.md、item--*.md
/// （frontend/scripts/visual-spec/states.mjs 里同名的状态；这些状态都在出发前，时钟是默认的 12/1 10:00）。
final class ItineraryUITests: TPUITestCase {
    static let book = TodayUITests.book

    /// 打开示例之旅，换到行程标签。
    @MainActor
    func openItinerary(_ mock: Mock = Mock()) async throws {
        try await launch(mock, extraEnv: ["TP_OPEN_BOOK": Self.book])
        waitFor(app.tabBars.buttons["行程"]).tap()
    }

    /// 日期条上的第 n 天（从 0 数）。
    @MainActor
    func day(_ n: Int) -> XCUIElement {
        element("itinerary.dateStrip").buttons.element(boundBy: n)
    }

    @MainActor
    func openItem(_ title: String, file: StaticString = #filePath, line: UInt = #line) {
        let row = element("itinerary.item.\(title)")
        scroll(to: row, 4)
        waitFor(row, file: file, line: line).tap()
        waitFor(element("item.title"), file: file, line: line)
    }

    /// 一天只有一张配图时只画一次，能改的收在「配图」后面；点开才有「删掉」和「再加一张配图」。
    @MainActor
    func testPhotoControlsAreFoldedAway() async throws {
        try await openItinerary()
        let fold = waitFor(element("photos.fold"))
        XCTAssertFalse(element("photos.remove.1").exists)
        XCTAssertFalse(element("photos.show.1").exists, "只有一张，不重复画小图")
        XCTAssertFalse(element("photos.add").exists)
        fold.tap()
        waitFor(element("photos.remove.1"))
        XCTAssertTrue(element("photos.add").exists)
        XCTAssertFalse(element("photos.primary.1").exists, "它就是主图")
        snap("reading", "itinerary--photos-open")
        fold.tap()
        XCTAssertTrue(element("photos.remove.1").waitForNonExistence(timeout: Self.timeout))
    }

    @MainActor
    func testDay1() async throws {
        try await openItinerary()
        waitFor(text("12/10 周四 · 到雾川"))
        waitFor(text("雾川 · 住 河畔旅舍"))
        waitFor(text("这一天还缺 3 处"))
        waitFor(button("这一天和定稿一样"))
        XCTAssertTrue(button("加一项").exists)
        XCTAssertTrue(button("改这一天").exists)
        waitFor(text("来源："))
        snap("reading", "itinerary--day1")

        app.swipeUp()
        waitFor(text("待订 · 团团 负责"))
        XCTAssertTrue(text("最后一段回住处比较晚，确认一下末班车。").exists)
        waitFor(button("这一天的照片 6 张"))
        XCTAssertTrue(element("itinerary.route").exists)
    }

    @MainActor
    func testDay4WithCandidates() async throws {
        try await openItinerary()
        waitFor(text("12/10 周四 · 到雾川"))
        day(3).tap()
        waitFor(text("12/13 周日 · 星原一日"))
        waitFor(text("待定 · 3 个备选 · 12/3前决定"))
        XCTAssertTrue(button("加配图").exists)
        snap("reading", "itinerary--day4-candidates")
    }

    @MainActor
    func testDateStripChangesDay() async throws {
        try await openItinerary()
        waitFor(text("12/10 周四 · 到雾川"))
        day(1).tap()
        waitFor(text("12/11 周五 · 雾川一日"))
        XCTAssertTrue(day(1).isSelected)
        XCTAssertFalse(text("12/10 周四 · 到雾川").exists)
    }

    @MainActor
    func testGapsOpen() async throws {
        try await openItinerary()
        waitFor(element("itinerary.gaps")).tap()
        waitFor(button("「到雾川站」缺地址"))
        XCTAssertTrue(text("收起").exists)
        // 往上推，让展开的那一块在第一屏里（网页参考图是整页）。
        let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.8))
        start.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.3)))
        snap("reading", "itinerary--gaps-open")
        // 每一条去补它的地方：这一项的详情。
        button("「到雾川站」缺地址").tap()
        waitFor(element("item.title"))
        XCTAssertTrue(text("到雾川站").exists)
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
        waitFor(text("这一天还空着。让你的 AI 按行程填好，或者自己加一项。"))
        waitFor(button("让 AI 填"))
        XCTAssertTrue(text("还没写城市 · 当晚住处还没定").exists)
        snap("reading", "itinerary--empty")
        button("让 AI 填").tap()
        waitFor(text("让 AI 填这一天"))
        button("复制这句话").tap()
        waitFor(button("已复制"))
    }

    @MainActor
    func testLoading() async throws {
        // 直接打开在行程标签上：书的概览还没回来时是整页骨架（含页头）。
        try await launch(.init(scenario: "slow"), extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "itinerary"])
        waitFor(element("itinerary.loading"))
        snap("reading", "itinerary--loading")
    }

    @MainActor
    func testStay() async throws {
        try await openItinerary()
        openItem("入住河畔旅舍")
        waitFor(text("12/10 周四 · 15:30"))
        waitFor(button("在地图中打开"))
        waitFor(text("RS-2048"))
        XCTAssertTrue(text("三人间 · 3 人").exists)
        XCTAssertTrue(button("编辑 入住河畔旅舍").exists)
        waitFor(text("来源："))
        snap("reading", "item--stay")
        app.swipeUp()
        waitFor(text("SAMPLE-0001"))
        button("复制地址").tap()
        app.swipeUp()
        waitFor(text("去 老街散步"))
        XCTAssertTrue(button("记这一项的花费").exists)
    }

    /// 配图没读到（描述没读到，或者图本身没取到）：留在这一页下拉，或者切出去马上回来，都补读；不用退出来再进（NNK-55）。
    @MainActor
    func testAPhotoThatDidNotLoadIsReadAgainInPlace() async throws {
        for (path, pull) in [("/attachments/[^/]+$", true), ("/attachments/[^/]+$", false), ("/attachments/[^/]+/content$", true)] {
            try await openItinerary()
            waitFor(element("itinerary.item.入住河畔旅舍"))
            try await mock(.down, path, method: "GET")
            openItem("入住河畔旅舍")
            waitFor(text("RS-2048"))
            let photo = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '看大图'")).firstMatch
            try await Task.sleep(for: .seconds(1.5))
            XCTAssertFalse(drawn(photo), "配图应该没读到")
            try await mock(.down)
            if pull {
                // 从图下面起手：图自己接左右滑。
                let from = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.55))
                from.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.9)))
            } else {
                XCUIDevice.shared.press(.home)
                XCTAssertTrue(app.wait(for: .runningBackground, timeout: Self.timeout))
                app.activate()
            }
            let end = Date().addingTimeInterval(10)
            while !drawn(photo), Date() < end { try await Task.sleep(for: .seconds(0.5)) }
            XCTAssertTrue(drawn(photo), "\(path) \(pull ? "下拉" : "回到前台")没有补读")
        }
    }

    /// 图真的画出来了：没取到时是一整块灰底，存成 PNG 只有几 KB。
    @MainActor
    private func drawn(_ photo: XCUIElement) -> Bool {
        photo.exists && photo.isHittable && photo.screenshot().pngRepresentation.count > 40_000
    }

    @MainActor
    func testTransport() async throws {
        try await openItinerary()
        day(2).tap()
        openItem("雾川 → 星原 特急")
        waitFor(text("待订 · 你负责"))
        waitFor(text("特急 星风 3 号"))
        XCTAssertTrue(text("每人 JP¥4,800").exists)
        snap("reading", "item--transport")
    }

    @MainActor
    func testActivity() async throws {
        try await openItinerary()
        day(1).tap()
        openItem("雾川博物馆")
        waitFor(text("重点"))
        waitFor(text("雾川市本町 1-1"))
        snap("reading", "item--activity")
        // 配图点开看大图，再关掉。
        app.buttons.matching(NSPredicate(format: "label BEGINSWITH '看大图'")).firstMatch.tap()
        waitFor(element("viewer.close")).tap()
        waitFor(element("item.title"))
    }

    @MainActor
    func testCandidatesUndecided() async throws {
        try await openItinerary()
        day(3).tap()
        openItem("最后一晚住哪")
        waitFor(text("还在选：3 个备选"))
        waitFor(text("最晚 12/3 定下来。"))
        waitFor(text("湖畔小木屋"))
        XCTAssertTrue(text("左右滑动比较，看好了就定下。").exists)
        snap("reading", "item--candidates-undecided")
    }

    /// 定下（带 If-Match），出「已定下：…」和撤回；撤回之后回到待定。没有参考图。
    @MainActor
    func testChooseThenUndo() async throws {
        try await openItinerary()
        day(3).tap()
        openItem("最后一晚住哪")
        waitFor(button("定下这家：湖畔小木屋")).tap()
        waitFor(text("已定下：湖畔小木屋"))
        waitFor(text("从 3 个备选里定下的"))
        XCTAssertEqual(element("item.title").label, "湖畔小木屋")
        button("撤回").tap()
        waitFor(text("还在选：3 个备选"))
    }

    @MainActor
    func testCandidatesChosen() async throws {
        try await openItinerary()
        day(1).tap()
        openItem("雾川拉面")
        waitFor(text("从 2 个备选里定下的"))
        waitFor(button("看另外 1 个备选"))
        XCTAssertTrue(button("撤回决定").exists)
        snap("reading", "item--candidates-chosen")
        button("看另外 1 个备选").tap()
        waitFor(button("收起其他备选"))
        XCTAssertTrue(app.buttons.matching(NSPredicate(format: "label BEGINSWITH '改选这个'")).firstMatch.exists)
    }

    /// 撤回决定，再定回原来那个（改选）。没有参考图。
    @MainActor
    func testWithdrawThenChooseAgain() async throws {
        try await openItinerary()
        day(1).tap()
        openItem("雾川拉面")
        waitFor(button("撤回决定")).tap()
        waitFor(text("已撤回决定"))
        waitFor(text("还在选：2 个备选"))
        tapVisible(button("定下这家：雾川拉面"))
        waitFor(text("已定下：雾川拉面"))
    }

    /// 今天页的一项点进来：换到行程标签，推入那一项的详情；返回是那一天。
    @MainActor
    func testTodayLinksIntoItinerary() async throws {
        try await launch(.init(tripDay: "1 16:00"), extraEnv: ["TP_OPEN_BOOK": Self.book])
        waitFor(element("today.next")).tap()
        waitFor(element("item.title"))
        XCTAssertTrue(app.tabBars.buttons["行程"].isSelected)
        app.navigationBars.buttons.firstMatch.tap()
        waitFor(text("12/11 周五 · 雾川一日"))
    }

    /// 归档的书（没有参考图）：没有「加一项」「改这一天」「这一天还缺」，详情没有「编辑」和「定下」。
    @MainActor
    func testArchived() async throws {
        try await openItinerary()
        waitFor(text("12/10 周四 · 到雾川"))
        try await archiveBook(Self.book)
        app.terminate()
        app.launch()
        waitFor(app.tabBars.buttons["行程"]).tap()
        waitFor(text("这本书已归档，只能看，不能改。"))
        waitFor(text("12/10 周四 · 到雾川"))
        XCTAssertFalse(button("加一项").exists)
        XCTAssertFalse(button("改这一天").exists)
        XCTAssertFalse(element("itinerary.gaps").exists)
        day(3).tap()
        openItem("最后一晚住哪")
        waitFor(text("湖畔小木屋"))
        XCTAssertFalse(button("编辑 最后一晚住哪").exists)
        XCTAssertFalse(button("定下这家：湖畔小木屋").exists)
    }
}
