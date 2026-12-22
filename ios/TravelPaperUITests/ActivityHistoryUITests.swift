import XCTest

/// 第 6 段 A：动态和历史。截图照 reference/activity-history-ai 的 activity--default、activity--group-open、
/// history--default、history--compare-version、history--save-sheet（frontend/scripts/visual-spec/states.mjs 里同名的状态：
/// 默认场景，时钟 12/1 10:00）。另有流程：撤回一次手动的改动、生效等确认的组、存一版再和现在比、从回收站恢复。
final class ActivityHistoryUITests: TPUITestCase {
    static let book = TodayUITests.book
    static let segment = "activity-history-ai"
    /// 假数据的几组改动（frontend/src/mocks/fixtures/sampleChanges.ts）。
    static let bambooManual = "0195f000-0000-7000-8000-000000000502"
    static let heldMine = "0195f000-0000-7000-8000-000000000504"
    static let heldHe = "0195f000-0000-7000-8000-000000000505"
    /// 竹林步道（第 1 天，12/11）。
    static let bamboo = "0195f000-0000-7000-8000-000000000207"

    @MainActor
    func open(_ link: String) async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_BOOK": Self.book, "TP_OPEN_LINK": link])
        waitFor(element("\(link).page"))
    }

    @MainActor
    func openActivity() async throws {
        try await open("activity")
        waitFor(element("activity.held.\(Self.heldMine)"))
        waitFor(element("activity.group.\(Self.bambooManual)"))
    }

    @MainActor
    func openHistory() async throws {
        try await open("history")
        waitFor(text("小禾定稿于 11/29"))
        waitFor(element("history.compare.summary"))
    }

    // MARK: - 参考图

    @MainActor
    func testActivityDefault() async throws {
        try await openActivity()
        waitFor(text("最后一天的早市改到 9 点，删了买点心那条"))
        // 我的 AI 的那一组本人一打开就是展开的，能生效、丢弃；小禾的那一组只说在等谁。
        XCTAssertTrue(element("activity.confirm.\(Self.heldMine)").exists)
        XCTAssertTrue(element("activity.discard.\(Self.heldMine)").exists)
        XCTAssertFalse(element("activity.confirm.\(Self.heldHe)").exists)
        XCTAssertTrue(text("等小禾本人确认").exists)
        waitFor(text("时间：8:30 → 9:00"))
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS '改了日程「竹林步道」的时间'")).firstMatch.exists)
        snap(Self.segment, "activity--default")
        // 往下：回收站是空的。
        let empty = text("回收站是空的。")
        for _ in 0..<8 where !empty.exists { app.swipeUp() }
        waitFor(empty)
    }

    @MainActor
    func testActivityGroupOpen() async throws {
        try await openActivity()
        tapVisible(element("activity.expand.\(Self.heldHe)"))
        waitFor(text("备注：带件厚外套 → 带件厚外套，再带一壶热水"))
        snap(Self.segment, "activity--group-open")
    }

    @MainActor
    func testHistoryDefault() async throws {
        try await openHistory()
        waitFor(text("一共 6 处，其中 5 处经 AI"))
        XCTAssertTrue(text("之后改了 6 处，其中 5 处经 AI").exists)
        XCTAssertTrue(button("看改了什么").exists)
        XCTAssertTrue(button("只看 AI 改的").exists)
        snap(Self.segment, "history--default")
        // 往下：各版，定稿、自动、以前的定稿。
        let versions = element("history.versions")
        for _ in 0..<12 where !text("订完酒店").exists { app.swipeUp() }
        waitFor(versions)
        waitFor(text("订完酒店"))
        XCTAssertTrue(text("以前的定稿").exists)
    }

    @MainActor
    func testHistoryCompareVersion() async throws {
        try await openHistory()
        // 「订完酒店」那一版的「和现在比」（各版里第 5 个）。
        let compares = app.buttons.matching(identifier: "history.version.compare")
        for _ in 0..<12 where compares.count < 5 || !compares.element(boundBy: 4).isHittable { app.swipeUp() }
        tapVisible(compares.element(boundBy: 4))
        waitFor(text("一共 7 处，其中 6 处经 AI"))
        waitFor(text("行程 新增 2 · 修改 5"))
        XCTAssertEqual(element("history.from").value as? String, "订完酒店")
        snap(Self.segment, "history--compare-version")
    }

    @MainActor
    func testHistorySaveSheet() async throws {
        try await openHistory()
        element("history.save").tap()
        waitFor(element("history.saveSheet.name"))
        waitFor(text("同时设为定稿"))
        snap(Self.segment, "history--save-sheet")
        // 空着名字存：一句中文，面板留着。
        element("history.saveSheet.submit").tap()
        waitFor(text("写个名字，之后好找。"))
    }

    // MARK: - 流程

    /// 撤回一次手动的改动：那一行标上「已撤回」，竹林步道的时间回到 14:00（直接问假后端）。
    @MainActor
    func testRevertAManualChange() async throws {
        try await openActivity()
        let before = try await bambooTime()
        XCTAssertEqual(before, "14:30")
        tapVisible(element("activity.undo.\(Self.bambooManual)"))
        try await waitForServer("竹林步道回到 14:00") { try await self.bambooTime() == "14:00" }
        let row = element("activity.group.\(Self.bambooManual)")
        waitFor(row.staticTexts["已撤回"])
        XCTAssertFalse(element("activity.undo.\(Self.bambooManual)").exists)
    }

    /// 生效我的 AI 等确认的那一组：它离开「等确认」，早市改到 9:00、买点心那条删掉（直接问假后端）。
    @MainActor
    func testConfirmMyHeldGroup() async throws {
        try await openActivity()
        tapVisible(element("activity.confirm.\(Self.heldMine)"))
        XCTAssertTrue(element("activity.held.\(Self.heldMine)").waitForNonExistence(timeout: Self.timeout))
        try await waitForServer("早市改到 9:00") {
            let items = try await self.dayItems("2026-12-14")
            let market = items.first { $0["title"] as? String == "早市" }
            let time = market?["time"] as? [String: Any]
            return time?["start"] as? String == "09:00" && !items.contains { $0["title"] as? String == "买点心带回家" }
        }
        waitFor(element("activity.held.\(Self.heldHe)"))
    }

    /// 存一版，然后有人改了一处：那一版「和现在比」说出那一处。
    @MainActor
    func testSaveAVersionThenCompare() async throws {
        try await openHistory()
        element("history.save").tap()
        let field = waitFor(element("history.saveSheet.name"))
        field.tap()
        field.typeText("示例：改备注之前")
        element("history.saveSheet.submit").tap()
        XCTAssertTrue(field.waitForNonExistence(timeout: Self.timeout))
        try await patchBamboo(#"{"note":"带上雨伞"}"#)
        // 下拉刷新：对比和各版都重新取；新存的那一版在各版的最前面，和现在差 1 处。
        // 竹林步道已经在定稿之后改过时间：还是 6 处，只是那一处多了备注。
        // 面板收起后第一下拖动有时只把页面滚回顶上（打字时页面被键盘推过），所以最多拉三次。
        let note = text("备注：穿好走的鞋 → 带上雨伞")
        for _ in 0..<3 where !note.exists {
            let from = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.22))
            from.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.85)),
                       withVelocity: .slow, thenHoldForDuration: 0.3)
            _ = note.waitForExistence(timeout: 5)
        }
        waitFor(note)
        waitFor(text("示例：改备注之前"))
        waitFor(app.staticTexts.matching(NSPredicate(format: "label CONTAINS '和现在差 1 处'")).firstMatch)
        // 各版在页面下面：滚到新存的那一版（各版的第一个「和现在比」）。
        let compare = app.buttons.matching(identifier: "history.version.compare").firstMatch
        for _ in 0..<12 where compare.frame.minY > app.frame.maxY * 0.7 { app.swipeUp() }
        tapVisible(compare)
        waitFor(text("一共 1 处"))
        XCTAssertEqual(element("history.from").value as? String, "示例：改备注之前")
        waitFor(text("备注：穿好走的鞋 → 带上雨伞"))
    }

    /// 从回收站恢复：删掉的竹林步道回到第 1 天（直接问假后端），回收站又空了。
    @MainActor
    func testRestoreFromTrash() async throws {
        try await reset(Mock())
        try await deleteBamboo()
        app = XCUIApplication()
        app.launchEnvironment = ["TP_SERVER_URL": Self.mockURL, "TP_FIXED_NOW": Self.fixedNow, "TP_RESET": "1",
                                 "TP_IN_MEMORY_STORE": "1", "TP_TOAST_SECONDS": Self.toastSeconds,
                                 "TP_OPEN_BOOK": Self.book, "TP_OPEN_LINK": "activity"]
        app.launch()
        waitFor(element("activity.page"))
        let restore = app.buttons["恢复「日程 · 竹林步道」"]
        for _ in 0..<10 where !restore.exists || !restore.isHittable { app.swipeUp() }
        tapVisible(restore)
        try await waitForServer("竹林步道回到第 1 天") {
            try await self.dayItems("2026-12-11").contains { $0["title"] as? String == "竹林步道" }
        }
        waitFor(text("回收站是空的。"))
    }

    // MARK: - 假后端

    @MainActor
    func dayItems(_ date: String) async throws -> [[String: Any]] {
        let url = URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)/days/\(date)")!
        let (data, _) = try await URLSession.shared.data(from: url)
        let day = try JSONSerialization.jsonObject(with: data) as? [String: Any]
        return day?["items"] as? [[String: Any]] ?? []
    }

    @MainActor
    func bambooTime() async throws -> String? {
        let item = try await dayItems("2026-12-11").first { $0["id"] as? String == Self.bamboo }
        return (item?["time"] as? [String: Any])?["start"] as? String
    }

    @MainActor
    func bambooVersion() async throws -> Int {
        let item = try await dayItems("2026-12-11").first { $0["id"] as? String == Self.bamboo }
        return try XCTUnwrap(item?["version"] as? Int)
    }

    @MainActor
    func bambooRequest(_ method: String) async throws -> URLRequest {
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)/items/\(Self.bamboo)")!)
        request.httpMethod = method
        request.setValue("\"\(try await bambooVersion())\"", forHTTPHeaderField: "If-Match")
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        return request
    }

    /// 像另一个人一样在假后端里改竹林步道。
    @MainActor
    func patchBamboo(_ body: String) async throws {
        var request = try await bambooRequest("PATCH")
        request.httpBody = Data(body.utf8)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200, "改竹林步道")
    }

    @MainActor
    func deleteBamboo() async throws {
        let (_, response) = try await URLSession.shared.data(for: try await bambooRequest("DELETE"))
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 204, "删竹林步道")
    }

    /// 一直问假后端，直到条件成立（慢的机器上写入要一会儿）。
    @MainActor
    func waitForServer(_ what: String, _ check: @escaping () async throws -> Bool) async throws {
        let deadline = Date().addingTimeInterval(Self.timeout)
        while Date() < deadline {
            if try await check() { return }
            try await Task.sleep(for: .milliseconds(300))
        }
        XCTFail("假后端里没等到：\(what)")
    }
}
