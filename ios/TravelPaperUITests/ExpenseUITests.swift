import XCTest

/// 第 3 段 B：记一笔面板和离线发件箱。截图照 reference/ledger/ledger--add-expense（states.mjs 同名的状态）；
/// 没网时记的账另截 `ledger/offline--queued`（没有参考图）。
///
/// 做完的标准（任务书第 3 段）：没网时连记三笔，网络回来后三笔按次序各出现一次，余额和服务端（网页看到的）一样。
final class ExpenseUITests: TPUITestCase {
    static let book = TodayUITests.book

    @MainActor
    func open(_ mock: Mock = Mock(), extraEnv: [String: String] = [:]) async throws {
        try await launch(mock, extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "ledger"].merging(extraEnv) { $1 })
    }

    @MainActor
    @discardableResult
    func scrollTo(_ e: XCUIElement, file: StaticString = #filePath, line: UInt = #line) -> XCUIElement {
        scroll(to: e, 12)
        XCTAssertTrue(e.isHittable, "\(e) 滑不到", file: file, line: line)
        return e
    }

    /// 打开记一笔面板，金额框已经有焦点。
    @MainActor
    func openSheet() {
        waitFor(element("ledger.summary"))
        waitFor(button("记一笔")).tap()
        waitFor(element("expense.amount"))
    }

    /// 数字键盘没有「完成」键：先往上滑一点，再从面板中间往下拖进键盘（面板的内容是「拖动时收起键盘」）。
    /// 直接往下拖会把面板拖走。
    @MainActor
    func hideKeyboard() {
        app.swipeUp()
        let from = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
        let to = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.95))
        from.press(forDuration: 0.05, thenDragTo: to, withVelocity: .slow, thenHoldForDuration: 0.1)
        XCTAssertTrue(app.keyboards.firstMatch.waitForNonExistence(timeout: 5), "键盘没收起")
        XCTAssertTrue(element("expense.amount").waitForExistence(timeout: TPUITestCase.timeout), "面板被拖走了")
    }

    /// 写金额和说明，点「记下」。金额框一打开就有焦点（数字键盘）。
    @MainActor
    func record(_ amount: String, _ description: String) {
        let field = element("expense.amount")
        let focused = NSPredicate(format: "hasKeyboardFocus == true")
        _ = XCTWaiter.wait(for: [XCTNSPredicateExpectation(predicate: focused, object: field)], timeout: 3)
        if !(field.value(forKey: "hasKeyboardFocus") as? Bool ?? false) { field.tap() }
        app.typeText(amount)
        element("expense.description").tap()
        app.typeText(description)
        element("expense.submit").tap()
    }

    @MainActor
    func testAddExpenseSheet() async throws {
        try await open()
        openSheet()
        // 默认值：当地货币、我付的、大家平分；金额框有焦点。
        XCTAssertTrue(element("expense.currency.JPY").isSelected)
        XCTAssertTrue(element("expense.payer.阿树").isSelected)
        XCTAssertTrue(element("expense.sharer.小禾").isSelected)
        XCTAssertTrue(text("分法、多人付款、实际扣款、退税、日期").exists)
        XCTAssertEqual(element("expense.amount").value(forKey: "hasKeyboardFocus") as? Bool, true)
        // 参考图是在没有屏幕键盘的浏览器里截的：收起键盘再截，才对照得上（键盘盖住了面板的下半）。
        hideKeyboard()
        snap("ledger", "ledger--add-expense")
        element("expense.amount").tap()

        // 没写金额就记下：一句中文，面板留着。
        element("expense.submit").tap()
        waitFor(text("写一下金额"))
        waitFor(text("有地方要改一下，看上面标出来的。"))
        app.typeText("3000")
        XCTAssertFalse(text("写一下金额").exists)
        waitFor(text("3 个人，每人 JP¥1,000"))
        // 点掉一个人：只算一部分人。
        element("expense.sharer.团团").tap()
        waitFor(text("2 个人，每人 JP¥1,500"))
    }

    @MainActor
    func testAddOnlineAndSeeItInTheList() async throws {
        try await open()
        openSheet()
        record("1200", "示例便当")
        waitFor(element("expense.saved"))
        XCTAssertTrue(text("JP¥1,200 · 示例便当").exists)
        // 再记一笔：金额和说明清掉，谁付的、谁分留着。
        element("expense.again").tap()
        waitFor(element("expense.submit"))
        XCTAssertEqual(element("expense.description").value as? String ?? "", "")
        app.buttons["关闭面板"].firstMatch.tap()
        waitFor(element("ledger.summary"))
        let row = element("ledger.expense.示例便当")
        scrollTo(row)
        // 点开它：改这笔账，带删除。
        row.tap()
        waitFor(text("改这笔账"))
        XCTAssertEqual(element("expense.description").value as? String, "示例便当")
        tapVisible(element("expense.delete"))
        waitFor(text("已删除"))
        XCTAssertTrue(element("ledger.expense.示例便当").waitForNonExistence(timeout: 10))
    }

    /// 存的途中关掉面板、打开另一笔：晚到的回答不收起后来的这一笔，撞上别人改过的另说一句（NNK-51 AC-5）。
    @MainActor
    func testALateAnswerLeavesTheNextExpenseOpen() async throws {
        try await open()
        for (n, name) in ["甲的一笔", "乙的一笔"].enumerated() {
            openSheet()
            record("1\(n)00", name)
            waitFor(element("expense.saved"))
            app.buttons["关闭面板"].firstMatch.tap()
            XCTAssertTrue(element("expense.saved").waitForNonExistence(timeout: Self.timeout))
        }
        // 第一轮把它改成了「甲的一笔改」。
        let first = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'ledger.expense.甲的一笔'")).firstMatch
        let second = element("ledger.expense.乙的一笔")
        for conflict in [false, true] {
            scrollTo(first)
            tapVisible(first)
            let field = waitFor(element("expense.description"))
            field.tap()
            app.typeText("改")
            if conflict { try await changeOnServer("甲的一笔") }
            try await mock(.hold, "/expenses/[^/]+$", method: "PATCH")
            element("expense.submit").tap()
            waitFor(button("正在保存…"))
            app.buttons["关闭面板"].firstMatch.tap()
            XCTAssertTrue(field.waitForNonExistence(timeout: Self.timeout))
            scrollTo(second)
            tapVisible(second)
            XCTAssertEqual(waitFor(element("expense.description")).value as? String, "乙的一笔")
            element("expense.description").tap()
            app.typeText("写到一半")
            try await mock(.hold)
            waitFor(text(conflict ? "刚才的改动没有保存，有人先改过。" : "已保存"))
            // 收起有动画：等它走完再看。
            try await Task.sleep(for: .seconds(1))
            XCTAssertTrue(element("expense.description").exists, "后来打开的这一笔被收起了")
            XCTAssertEqual(element("expense.description").value as? String, "乙的一笔写到一半")
            XCTAssertFalse(button("还是用我的").exists, "上一笔的冲突落到了这一笔上")
            app.buttons["关闭面板"].firstMatch.tap()
            XCTAssertTrue(element("expense.description").waitForNonExistence(timeout: Self.timeout))
        }
    }

    /// 别人在另一台手机上改了这一笔（类别）。
    @MainActor
    private func changeOnServer(_ prefix: String) async throws {
        let list = URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)/expenses")!
        let (data, _) = try await URLSession.shared.data(from: list)
        let items = (try JSONSerialization.jsonObject(with: data) as? [String: Any])?["items"] as? [[String: Any]] ?? []
        let e = try XCTUnwrap(items.first { ($0["description"] as? String)?.hasPrefix(prefix) == true })
        var request = URLRequest(url: list.appending(path: try XCTUnwrap(e["id"] as? String)))
        request.httpMethod = "PATCH"
        request.setValue("\"\(try XCTUnwrap(e["version"] as? Int))\"", forHTTPHeaderField: "If-Match")
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        request.setValue("application/merge-patch+json", forHTTPHeaderField: "Content-Type")
        request.httpBody = Data(#"{"category":"shop"}"#.utf8)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
    }

    @MainActor
    func testUndoToastShowsAboveTheSheet() async throws {
        try await open()
        openSheet()
        record("800", "撤回试试")
        waitFor(element("expense.saved"))
        element("expense.undo").tap()
        // 撤回之后：填过的放回来，撤回的结果提示在面板里看得到（不被面板盖住）。
        waitFor(element("expense.submit"))
        XCTAssertEqual(element("expense.description").value as? String, "撤回试试")
        let toasts = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH '已撤回'"))
        waitFor(toasts.firstMatch)
        XCTAssertTrue(toasts.allElementsBoundByIndex.contains { $0.isHittable }, "撤回的提示被面板盖住了")
    }

    /// 做完的标准：服务端连不上时连记三笔（标着待同步），恢复后三笔按次序各出现一次，余额和服务端的一样。
    @MainActor
    func testThreeRecordedOfflineArriveOnceEachInOrder() async throws {
        // 第一次在线、存到磁盘上（之后断网重开要用存下的账号和账本）。
        try await open(extraEnv: ["TP_IN_MEMORY_STORE": "0"])
        waitFor(text("你还欠大家 CN¥1,142.02"))
        let before = try await serverExpenses()

        app.terminate()
        app.launchEnvironment["TP_SERVER_URL"] = "http://127.0.0.1:9"
        app.launchEnvironment["TP_RESET"] = "0"
        app.launch()
        openSheet()
        record("1100", "离线一")
        waitFor(element("expense.queued"))
        XCTAssertTrue(text("已记下 · 待同步").exists)
        element("expense.again").tap()
        record("1200", "离线二")
        waitFor(element("expense.queued"))
        element("expense.again").tap()
        record("1300", "离线三")
        waitFor(element("expense.queued"))
        element("expense.done").tap()

        waitFor(element("ledger.pendingNote"))
        XCTAssertTrue((element("ledger.pendingNote").label).hasPrefix("还有 3 笔没同步"))
        let pending = element("ledger.pending")
        scrollTo(pending)
        for name in ["离线一", "离线二", "离线三"] { XCTAssertTrue(element("ledger.pending.\(name)").exists) }
        XCTAssertEqual(app.staticTexts.matching(identifier: "ledger.pending.tag").count, 3)
        app.swipeUp()
        snap("ledger", "offline--queued")
        let unchanged = try await serverExpenses()
        XCTAssertEqual(unchanged.count, before.count, "断网时什么也没到服务端")

        // 网络回来：重开连上假后端。
        app.terminate()
        app.launchEnvironment["TP_SERVER_URL"] = Self.mockURL
        app.launch()
        waitFor(element("ledger.summary"))
        XCTAssertTrue(element("ledger.pending").waitForNonExistence(timeout: 20), "待同步的标记没有消失")
        XCTAssertFalse(element("ledger.pendingNote").exists)

        let after = try await serverExpenses()
        XCTAssertEqual(after.count, before.count + 3)
        let mine = after.filter { ["离线一", "离线二", "离线三"].contains($0.description ?? "") }
        XCTAssertEqual(mine.count, 3, "三笔各一次")
        // 服务端的标识按收到的次序递增：一、二、三。
        XCTAssertEqual(mine.sorted { $0.id < $1.id }.map(\.description), ["离线一", "离线二", "离线三"])
        XCTAssertEqual(mine.sorted { $0.id < $1.id }.map(\.amount.amount), [1100, 1200, 1300])

        // 余额和服务端算的一样（网页显示的也是这个数）。
        let net = try await serverMyNet()
        XCTAssertNotEqual(net, -114_202, "余额应该变了")
        waitFor(text(Self.summaryLine(net)), 15)
    }

    /// 记上了、回答丢了，又在账本里被删掉（同行人在别处删的）：同步时不加回去，说清是怎么回事，由人决定再记还是丢掉。
    @MainActor
    func testWhatWasRemovedElsewhereAsksBeforeRecordingAgain() async throws {
        for largest in [false, true] {
            try await reset(Mock())
            app = XCUIApplication()
            app.launchArguments = largest ? ReceiptUITests.largest : []
            app.launchEnvironment = [
                "TP_SERVER_URL": Self.mockURL, "TP_FIXED_NOW": Self.clock(for: Mock()), "TP_RESET": "1", "TP_IN_MEMORY_STORE": "1",
                "TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "ledger",
            ]
            app.launch()
            let before = try await serverExpenses()
            try await post("/__mock/lose", "{}")
            openSheet()
            record("1100", "面包")
            waitFor(element("expense.queued"))
            scroll(to: element("expense.done"), 12)
            element("expense.done").tap()
            let made = try await serverExpenses().first { $0.description == "面包" }
            try await remove(try XCTUnwrap(made))

            let row = scrollTo(element("ledger.pending.面包"))
            row.tap()
            let sync = element("pending.syncNow")
            // 打开以前它自己也会到时候再发：那样已经在问了。
            if sync.waitForExistence(timeout: 3) {
                sync.tap()
                waitFor(app.staticTexts.matching(NSPredicate(format: "identifier == 'ledger.pending.tag' OR label CONTAINS '请核对'")).firstMatch)
                XCTAssertTrue(sync.waitForNonExistence(timeout: Self.timeout))
                scrollTo(element("ledger.pending.面包")).tap()
            }
            let body = waitFor(element("pending.body"))
            XCTAssertEqual(body.label, "这笔之前记上过，后来在账本里被删掉了。还要就再记一次，不要就丢掉。")
            var now = try await serverExpenses()
            XCTAssertEqual(now.count, before.count, "自己加回去了")
            snap("ledger", largest ? "pending--removed--largest" : "pending--removed")

            element(largest ? "pending.discard" : "pending.sendAnyway").tap()
            XCTAssertTrue(element("ledger.pending").waitForNonExistence(timeout: 20))
            now = try await serverExpenses()
            XCTAssertEqual(now.filter { $0.description == "面包" }.count, largest ? 0 : 1)
            XCTAssertEqual(now.count, before.count + (largest ? 0 : 1))
        }
    }

    @MainActor
    private func post(_ path: String, _ body: String) async throws {
        var r = URLRequest(url: URL(string: Self.mockURL + path)!)
        r.httpMethod = "POST"
        r.httpBody = Data(body.utf8)
        _ = try await URLSession.shared.data(for: r)
    }

    /// 像同行人在另一台手机上删掉这笔。
    @MainActor
    private func remove(_ e: ServerExpense) async throws {
        var r = URLRequest(url: URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)/expenses/\(e.id)")!)
        r.httpMethod = "DELETE"
        r.setValue("\"\(e.version)\"", forHTTPHeaderField: "If-Match")
        r.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        let (_, response) = try await URLSession.shared.data(for: r)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 204)
    }

    // MARK: - 直接问假后端

    struct ServerExpense: Decodable {
        struct Money: Decodable { let amount: Int }
        let id: String
        let version: Int
        let description: String?
        let amount: Money
    }

    @MainActor
    func serverExpenses() async throws -> [ServerExpense] {
        struct Page: Decodable { let items: [ServerExpense] }
        let url = URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)/expenses?limit=100")!
        let (data, _) = try await URLSession.shared.data(from: url)
        return try JSONDecoder().decode(Page.self, from: data).items
    }

    /// `GET /balances` 的 `my_net`（结算货币的最小单位）。
    @MainActor
    func serverMyNet() async throws -> Int {
        struct Summary: Decodable {
            struct Money: Decodable { let amount: Int }
            let my_net: Money // swiftlint:disable:this identifier_name
        }
        let url = URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)/balances")!
        let (data, _) = try await URLSession.shared.data(from: url)
        return try JSONDecoder().decode(Summary.self, from: data).my_net.amount
    }

    /// 「你还欠大家 CN¥1,234.56」/「大家一共还欠你 …」（这本书有日元和人民币，人民币写 CN¥）。
    static func summaryLine(_ net: Int) -> String {
        let abs = Swift.abs(net)
        let whole = String(abs / 100)
        var grouped = ""
        for (i, ch) in whole.reversed().enumerated() {
            if i > 0, i % 3 == 0 { grouped.append(",") }
            grouped.append(ch)
        }
        let amount = "CN¥\(String(grouped.reversed())).\(String(format: "%02d", abs % 100))"
        return net < 0 ? "你还欠大家 \(amount)" : "大家一共还欠你 \(amount)"
    }
}
