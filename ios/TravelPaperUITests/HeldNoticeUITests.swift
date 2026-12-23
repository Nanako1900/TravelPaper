import XCTest

/// iOS 03 第二部分 D：行程一项都没有、AI 的改动在等确认时，行程页直接说。截图存到 `Screenshots/editing/`，最大字号的带 `--largest`。
final class HeldNoticeUITests: TPUITestCase {
    static let book = TodayUITests.book

    @MainActor
    func open(_ path: String, _ mock: Mock = Mock(), largest: Bool = false) async throws {
        try await reset(mock)
        app = XCUIApplication()
        app.launchEnvironment = [
            "TP_SERVER_URL": Self.mockURL, "TP_FIXED_NOW": Self.clock(for: mock), "TP_RESET": "1", "TP_IN_MEMORY_STORE": "1",
            "TP_TOAST_SECONDS": Self.toastSeconds, "TP_OPEN_LINK": "\(Self.mockURL)/b/\(Self.book)\(path)",
        ]
        app.launchArguments = largest ? ReceiptUITests.largest : []
        app.launch()
    }

    @MainActor
    func testAnEmptyTripPointsAtWhatIsWaiting() async throws {
        for largest in [false, true] {
            try await open("/days/2026-12-10", Mock(emptyTrip: "both"), largest: largest)
            waitFor(text("你的 AI 填好了内容，等你确认。你点了生效，行程里才会有。"))
            snap("editing", largest ? "itinerary--held-mine--largest" : "itinerary--held-mine")
            try await open("/days/2026-12-10", Mock(emptyTrip: "theirs"), largest: largest)
            waitFor(text("小禾的 AI 填好了内容，要等小禾本人确认，行程里才会有。"))
            snap("editing", largest ? "itinerary--held-theirs--largest" : "itinerary--held-theirs")
        }
        // 确认不了的人也能先看看，页面不是空的。
        tapVisible(element("itinerary.held.open"))
        waitFor(element("activity.page"))
        waitFor(app.staticTexts.matching(NSPredicate(format: "label CONTAINS '填好了最后一天的安排'")).firstMatch)

        // 确认了，行程里就有了，提示不在了。
        try await open("/days/2026-12-14", Mock(emptyTrip: "both"))
        tapVisible(waitFor(element("itinerary.held.open")))
        let confirm = app.buttons.matching(NSPredicate(format: "label BEGINSWITH '生效'")).firstMatch
        waitFor(element("activity.page"))
        scroll(to: confirm, 4)
        tapVisible(confirm)
        app.tabBars.buttons["行程"].tap()
        waitFor(element("itinerary.item.早市"))
        XCTAssertFalse(element("itinerary.held").exists)
    }

    /// 画着提示的时候，那边已经处理掉了：不进空的页面，说一句，提示跟着走。
    @MainActor
    func testWhatWasAlreadyHandledDoesNotOpenAnEmptyPage() async throws {
        for largest in [false, true] {
            try await open("/days/2026-12-10", Mock(emptyTrip: "both"), largest: largest)
            waitFor(element("itinerary.held.open"))
            var request = URLRequest(url: URL(string: "\(Self.mockURL)/__mock/held")!)
            request.httpMethod = "POST"
            _ = try await URLSession.shared.data(for: request)
            tapVisible(element("itinerary.held.open"))
            waitFor(text("这些改动刚刚已经处理过了。"))
            XCTAssertTrue(element("itinerary.held").waitForNonExistence(timeout: Self.timeout))
            XCTAssertFalse(element("activity.page").exists)
            XCTAssertTrue(app.tabBars.buttons["行程"].isSelected)
            snap("editing", largest ? "itinerary--held-gone--largest" : "itinerary--held-gone")
        }
    }
}
