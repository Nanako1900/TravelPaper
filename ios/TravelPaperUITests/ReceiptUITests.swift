import XCTest

/// iOS 03 第二部分 C：收款人直接点「已收到」，退税的两个口径，缺汇率的说明。截图存到 `Screenshots/ledger/`，
/// 最大字号的带 `--largest`。
final class ReceiptUITests: TPUITestCase {
    static let book = TodayUITests.book
    static let largest = ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]

    /// 打开账本。`me` 是谁登录着。
    @MainActor
    func open(_ mock: Mock, largest: Bool = false, tab: String = "ledger") async throws {
        try await launch(mock, extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": tab])
        if largest {
            app.terminate()
            app.launchArguments = Self.largest
            app.launch()
        }
        waitFor(element("ledger.summary"))
    }

    /// 阿树刚在他自己的手机上标了一笔已转给小禾。
    @MainActor
    func ashuMarks(_ amount: Int) async throws {
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/__mock/sent")!)
        request.httpMethod = "POST"
        request.httpBody = Data(#"{"amount":\#(amount)}"#.utf8)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
    }

    /// 第一个「已收到」：阿树给小禾的 1,142.02（建议里金额最大的在前）。
    @MainActor
    var received: XCUIElement { app.buttons.matching(identifier: "已收到").firstMatch }

    @MainActor
    private func tapReceived(_ times: Int = 14) {
        scroll(to: waitFor(received), times)
        tapVisible(received)
    }

    /// 小禾点「已收到」：一下就记上，能撤回；阿树登录后看得到提醒，点了到账本。
    @MainActor
    func testTheRecipientRecordsItAndThePayerIsTold() async throws {
        try await open(Mock(me: "小禾"))
        scroll(to: waitFor(received), 8)
        snap("ledger", "receipt--before")
        tapVisible(received)
        waitFor(text("已记下收到了"))
        XCTAssertTrue(toast.buttons["撤回"].exists)
        let undoRow = button("撤回收款")
        scroll(to: waitFor(undoRow), 8)
        XCTAssertTrue(text("这笔是你记的收款。记错了可以撤回。").exists)
        snap("ledger", "receipt--recorded")

        app.tabBars.buttons["今天"].tap()
        waitFor(element("today.allBooks")).tap()
        tapVisible(waitFor(element("home.logout")))
        let name = waitFor(element("login.devName"))
        XCTAssertFalse(toast.exists, "小禾的「撤回」留给了下一个人")
        name.tap()
        name.typeText("阿树")
        element("login.devSubmit").tap()
        waitFor(text("示例之旅")).tap()
        waitFor(app.tabBars.buttons["今天"]).tap()
        let told = button("小禾确认收到你的转账了")
        scroll(to: waitFor(told), 8)
        snap("ledger", "receipt--payer-told")

        // 最大的字：重开以后阿树还登录着。
        app.terminate()
        app.launchArguments = Self.largest
        app.launchEnvironment["TP_RESET"] = "0"
        app.launchEnvironment["TP_OPEN_TAB"] = "today"
        app.launch()
        scroll(to: waitFor(told), 14)
        snap("ledger", "receipt--payer-told--largest")
        tapVisible(told)
        waitFor(element("ledger.summary"))
    }

    @MainActor
    func testTheToastTakesItBack() async throws {
        try await open(Mock(me: "小禾"))
        tapReceived()
        waitFor(text("已记下收到了"))
        toast.buttons["撤回"].tap()
        waitFor(text("已撤回这笔收款"))
        waitFor(received)
        XCTAssertFalse(button("撤回收款").exists)
    }

    /// 阿树已经标过同样的一笔（小禾手里还是旧的一页）：替那笔确认，没有撤回。
    @MainActor
    func testWhatWasAlreadyMarkedHasNoUndo() async throws {
        for largest in [false, true] {
            try await open(Mock(me: "小禾"), largest: largest)
            waitFor(received)
            try await ashuMarks(114_202)
            tapReceived(30)
            waitFor(text("阿树给你的这笔之前就标过已转，现在确认收到了。确认过的不能撤回。"))
            XCTAssertFalse(toast.buttons["撤回"].exists)
            snap("ledger", largest ? "receipt--already-marked--largest" : "receipt--already-marked")
            XCTAssertFalse(button("撤回收款").exists)
        }
    }

    /// 阿树标的是另一个金额：写出那笔多少，能去确认它。
    @MainActor
    func testAnotherAmountIsShownAndConfirmed() async throws {
        for largest in [false, true] {
            try await open(Mock(me: "小禾"), largest: largest)
            waitFor(received)
            try await ashuMarks(50_000)
            tapReceived(30)
            let notice = waitFor(element("ledger.otherReceipt"))
            XCTAssertEqual(notice.label, "阿树给你的转账里，已经有一笔 CN¥500.00 在等你确认，金额和你要记的 CN¥1,142.02 不一样。先看看那笔收到没有。")
            let confirm = button("确认收到 CN¥500.00")
            scroll(to: waitFor(confirm), 10)
            snap("ledger", largest ? "receipt--other-amount--largest" : "receipt--other-amount")
            tapVisible(confirm)
            waitFor(text("已确认收到"))
            XCTAssertFalse(element("ledger.otherReceipt").exists)
        }
    }

    /// 缺汇率的共同账有 3 笔（一笔美元、两笔韩元），缺汇率的退税 1 笔、不知道门槛的 1 笔：各说各的。
    @MainActor
    func testWhatIsLeftOutIsSaidWhereItBelongs() async throws {
        for largest in [false, true] {
            let end = largest ? "--largest" : ""
            try await open(Mock(refundGaps: true), largest: largest)
            let mine = element("refunds.mine")
            scroll(to: waitFor(mine), 6)
            XCTAssertTrue(mine.label.contains("在路上 CN¥97.00 · 没到门槛 CN¥20.37"), mine.label)
            XCTAssertTrue(mine.label.contains("有 1 笔退税缺汇率，没算进来。"), mine.label)
            XCTAssertTrue(mine.label.contains("有 1 笔不知道够不够退税门槛，没算进来。"), mine.label)
            XCTAssertTrue(element("refunds.shared").label.contains("在路上 CN¥72.75 · 没到门槛 CN¥20.37"))
            snap("ledger", "refund-estimates\(end)")
            let note = element("ledger.settle.missingRate")
            scroll(to: waitFor(note), 20)
            XCTAssertEqual(note.label, "有 3 笔共同的账缺汇率，没算进来。")
            let rates = element("ledger.settle.fixRates")
            scroll(to: rates, 6)
            snap("ledger", "settle--missing-rate\(end)")
            tapVisible(rates)
            waitFor(element("ledger.rates"))

            app.terminate()
            app.launch()
            waitFor(element("ledger.summary"))
            let link = element("ledger.toTaxRefunds")
            scroll(to: waitFor(link), 12)
            tapVisible(link)
            waitFor(element("taxRefunds.page"))
            scroll(to: waitFor(element("refunds.shared")), 12)
            snap("ledger", "tax-refunds--estimates\(end)")
        }
    }

    /// 最大的字：「已收到」和记下之后的「撤回收款」都完整、点得到。
    @MainActor
    func testReceiptAtTheLargestSize() async throws {
        try await open(Mock(me: "小禾"), largest: true)
        scroll(to: waitFor(received), 30)
        snap("ledger", "receipt--before--largest")
        tapVisible(received)
        waitFor(text("已记下收到了"))
        let undoRow = waitFor(button("撤回收款"))
        scroll(to: undoRow, 30)
        XCTAssertTrue(undoRow.isHittable)
        snap("ledger", "receipt--recorded--largest")
    }
}
