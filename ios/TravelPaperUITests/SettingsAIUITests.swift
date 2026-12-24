import XCTest

/// 第 6 段 B：连接 AI 和这本书的设置。截图照 reference/activity-history-ai 的 connect-ai--default、
/// connect-ai--scope-sheet、settings--default、settings--archived-today、settings--archived-day
/// （frontend/scripts/visual-spec/states.mjs 里同名的状态：默认场景，时钟 12/1 10:00 东京）。
/// 另有流程：改一个连接的范围、断开一个连接；关上、打开、换一个邀请链接；退出这本书；加一个名字后撤回。
/// 进设置页走和通用链接同一条路（调试版 `TP_OPEN_LINK=<站点>/b/<书>/settings`，登录后再去）。
final class SettingsAIUITests: TPUITestCase {
    static let book = TodayUITests.book
    static let segment = "activity-history-ai"
    /// 连接 AI 页的时间按看的人自己的时区写：和网页规格一样放在东京。
    static let tokyo = ["TZ": "Asia/Tokyo"]

    @MainActor
    func openConnectAI() async throws {
        try await launch(Mock(), extraEnv: Self.tokyo)
        tapVisible(element("home.connectAI"))
        waitFor(element("ai.card.Claude"))
        waitFor(text("能碰：示例之旅"))
    }

    @MainActor
    func openSettings(toastSeconds: String? = nil) async throws {
        var env = ["TP_OPEN_LINK": "\(Self.mockURL)/b/\(Self.book)/settings"]
        if let toastSeconds { env["TP_TOAST_SECONDS"] = toastSeconds }
        try await launch(Mock(), extraEnv: env)
        waitFor(element("settings.page"))
        waitFor(element("settings.member.团团"))
        waitFor(element("settings.invite.url"))
    }

    // MARK: - 参考图

    @MainActor
    func testConnectAIDefault() async throws {
        try await openConnectAI()
        waitFor(text("连接于 11/30 09:00 · 还没用过"))
        XCTAssertTrue(text("连接于 11/25 20:40 · 上次用 12/1 09:30").exists)
        XCTAssertTrue(text("还没选书，它什么都碰不到").exists)
        XCTAssertTrue(text("能替你开新书").exists)
        XCTAssertTrue(text("2 个").exists)
        // 只读的连接用不上「改动先等我确认」。
        XCTAssertFalse(element("ai.hold.灯塔笔记").isEnabled)
        snap(Self.segment, "connect-ai--default")
        // 往下：再连一个，MCP 地址是这台服务器的 /mcp，复制。
        let copy = element("ai.copyAddress")
        scroll(to: copy, 6)
        XCTAssertTrue(text("再连一个").exists)
        XCTAssertEqual(element("ai.address").value as? String, "\(Self.mockURL)/mcp")
        copy.tap()
        waitFor(button("已复制"))
    }

    @MainActor
    func testConnectAIScopeSheet() async throws {
        try await openConnectAI()
        tapVisible(element("ai.scope.Claude"))
        waitFor(element("ai.scope.save"))
        waitFor(element("ai.scope.book.示例之旅"))
        snap(Self.segment, "connect-ai--scope-sheet")
        // 只读时「能替我开新书」不能勾，并说为什么。
        element("ai.scope.access.read").tap()
        waitFor(text("开新书要先选\"可以改\"。"))
        XCTAssertFalse(element("ai.scope.canCreate").isEnabled)
    }

    @MainActor
    func testSettingsDefault() async throws {
        try await openSettings()
        waitFor(text("书名"))
        XCTAssertEqual(element("settings.title").value as? String, "示例之旅")
        // 小禾是另一个登录过的人：书里只有两个登录过的账号，不能移出（说明在列表下面）；团团还没登录，可以直接移出。
        XCTAssertFalse(element("settings.remove.小禾").isEnabled)
        XCTAssertTrue(element("settings.remove.团团").isEnabled)
        XCTAssertTrue(element("settings.leave").exists)
        snap(Self.segment, "settings--default")
        let delete = element("settings.deletion.request")
        scroll(to: delete, 8)
        XCTAssertTrue(text("归档之后这本书只能看，不能改。任何人都可以取消归档。").exists)
        XCTAssertTrue(text("旧链接马上失效。").exists)
    }

    /// 归档后回到今天：顶上一条说明，写的入口都不见了；再去行程第一天。
    @MainActor
    func testArchivedTodayAndDay() async throws {
        try await openSettings(toastSeconds: "1")
        let archive = element("settings.archive")
        scroll(to: archive, 8)
        archive.tap()
        waitFor(text("这本书已归档，只能看，不能改。"))
        // 归档的书：设置页也只看（没有保存书名、加一个名字、换一个新链接）。
        XCTAssertFalse(element("settings.saveTitle").exists)
        XCTAssertFalse(element("settings.addMember").exists)
        XCTAssertTrue(button("取消归档").exists)
        XCTAssertTrue(text("已归档").waitForNonExistence(timeout: Self.timeout))
        tapVisible(app.navigationBars.buttons["BackButton"])
        waitFor(text("还有 9 天出发"))
        XCTAssertFalse(button("记一笔").exists)
        snap(Self.segment, "settings--archived-today")
        app.tabBars.buttons["行程"].tap()
        waitFor(text("12/10 周四 · 到雾川"))
        XCTAssertFalse(button("加一项").exists)
        snap(Self.segment, "settings--archived-day")
    }

    // MARK: - 流程

    /// 等保存的回答时表单锁着：这时改的不会存下，却会提示「范围已保存」（E-2，网页 NNK-45）。
    @MainActor
    func testTheScopeIsLockedWhileItIsBeingSaved() async throws {
        try await openConnectAI()
        tapVisible(element("ai.scope.灯塔笔记"))
        waitFor(element("ai.scope.book.示例之旅")).tap()
        element("ai.scope.access.write").tap()
        try await mock(.hold, "/me/ai-connections/", method: "PATCH")
        element("ai.scope.save").tap()
        waitFor(button("正在保存"))
        for id in ["access.read", "access.write", "book.示例之旅", "canCreate"] {
            XCTAssertFalse(element("ai.scope.\(id)").isEnabled, id)
        }
        try await mock(.hold)
        waitFor(text("范围已保存"))
        let saved = try await connections().first { $0["client_name"] as? String == "灯塔笔记" }
        XCTAssertEqual(saved?["access"] as? String, "write")
    }

    /// 书的列表读不到：收回权限照样能存，但撤回会把没见过的书重新放开，不给「撤回」；放开权限要先看到书。
    @MainActor
    func testWithoutTheBooksAccessCanBeTakenBackButNotGiven() async throws {
        try await launch(extraEnv: ["TP_OPEN_BOOK": Self.book])
        waitFor(text("示例之旅"))
        try await mock(.down, "^/api/v1/books$")
        app.terminate()
        app.launchEnvironment["TP_OPEN_LINK"] = "\(Self.mockURL)/me/ai"
        app.launchEnvironment["TP_OPEN_BOOK"] = nil
        app.launch()
        tapVisible(waitFor(element("ai.scope.Claude")))
        waitFor(element("ai.scope.access.read")).tap()
        element("ai.scope.save").tap()
        waitFor(text("范围已保存"))
        XCTAssertFalse(toast.buttons["撤回"].exists, "撤回会放开没见过的书")
        var claude = try await connections().first { $0["client_name"] as? String == "Claude" }
        XCTAssertEqual(claude?["access"] as? String, "read")

        tapVisible(element("ai.scope.Claude"))
        waitFor(element("ai.scope.access.write")).tap()
        element("ai.scope.save").tap()
        waitFor(text("没有保存：书的列表没能加载出来，再试一次。"))
        claude = try await connections().first { $0["client_name"] as? String == "Claude" }
        XCTAssertEqual(claude?["access"] as? String, "read")
    }

    /// 改范围：灯塔笔记能碰示例之旅、可以改；再断开 Claude。都直接问假后端。
    @MainActor
    func testChangeScopeThenDisconnect() async throws {
        try await openConnectAI()
        tapVisible(element("ai.scope.灯塔笔记"))
        waitFor(element("ai.scope.book.示例之旅")).tap()
        element("ai.scope.access.write").tap()
        element("ai.scope.save").tap()
        waitFor(text("范围已保存"))
        let reader = element("ai.card.灯塔笔记")
        waitFor(reader.staticTexts["能碰：示例之旅"])
        let saved = try await connections().first { $0["client_name"] as? String == "灯塔笔记" }
        XCTAssertEqual(saved?["access"] as? String, "write")
        XCTAssertEqual(saved?["book_ids"] as? [String], [Self.book])

        tapVisible(element("ai.disconnect.Claude"))
        waitFor(text("断开后它马上就不能读写你的旅书了，要再用得重新连接。它之前做的改动还在，可以在动态里撤回。"))
        element("ai.disconnect.confirm").tap()
        waitFor(text("已断开 Claude"))
        XCTAssertTrue(element("ai.card.Claude").waitForNonExistence(timeout: Self.timeout))
        let left = try await connections().map { $0["client_name"] as? String }
        XCTAssertEqual(left, ["灯塔笔记"])
    }

    /// 「改动先等我确认」打开，再从提示里撤回。
    @MainActor
    func testHoldChangesThenUndo() async throws {
        try await openConnectAI()
        tapVisible(element("ai.hold.Claude"))
        waitFor(text("已打开：改动先等你确认"))
        waitFor(text("它的改动先停住，你在动态里看过再点生效。"))
        tapVisible(button("撤回"))
        waitFor(text("已改回去"))
        waitFor(text("关着时它的改动直接生效，任何人都能撤回。"))
        let claude = try await connections().first { $0["client_name"] as? String == "Claude" }
        XCTAssertEqual(claude?["hold_changes"] as? Bool, false)
    }

    /// 邀请链接：关上（链接不见了），再打开（还是原来那个，网页 InviteSection 打开时不换），再「换一个新链接」（换了）。
    @MainActor
    func testInviteCloseOpenRotate() async throws {
        try await openSettings()
        let url = element("settings.invite.url")
        scroll(to: url, 6)
        let first = url.value as? String
        XCTAssertEqual(first, "\(Self.mockURL)/join/sample-invite-token")
        tapVisible(element("settings.invite.switch"))
        waitFor(text("邀请链接已关闭"))
        XCTAssertTrue(url.waitForNonExistence(timeout: Self.timeout))
        waitFor(text("关着：没人能通过链接加入。人齐了可以关上。"))
        var state = try await invite()
        XCTAssertEqual(state["enabled"] as? Bool, false)

        tapVisible(element("settings.invite.switch"))
        waitFor(text("邀请链接已打开"))
        waitFor(url)
        XCTAssertEqual(url.value as? String, first)
        tapVisible(element("settings.invite.rotate"))
        waitFor(text("已换成新链接"))
        let rotated = NSPredicate(format: "value != %@", first ?? "")
        XCTAssertEqual(XCTWaiter.wait(for: [XCTNSPredicateExpectation(predicate: rotated, object: url)],
                                      timeout: Self.timeout), .completed)
        state = try await invite()
        XCTAssertEqual(state["url"] as? String, (url.value as? String)?.replacingOccurrences(of: Self.mockURL, with: ""))
    }

    /// 加一个名字，从提示里撤回（整组撤回），名单里又没有了。
    @MainActor
    func testAddMemberThenUndo() async throws {
        try await openSettings()
        let field = element("settings.addName")
        scroll(to: field, 4)
        field.tap()
        field.typeText("示例新人")
        tapVisible(element("settings.addMember"))
        waitFor(element("settings.member.示例新人"))
        tapVisible(button("撤回"))
        XCTAssertTrue(element("settings.member.示例新人").waitForNonExistence(timeout: Self.timeout))
    }

    /// 退出这本书：确认之后回到我的旅书，说一句；这本书对我已经是 404，书架上没有它了。
    @MainActor
    func testLeaveBook() async throws {
        try await openSettings()
        tapVisible(element("settings.leave"))
        waitFor(element("settings.leaveSheet"))
        waitFor(text("你的名字和记过的账都会留着，标为已退出。之后要回来，需要同行人再邀请你。"))
        element("settings.confirm.ok").tap()
        waitFor(text("你已经退出这本书"))
        waitFor(element("home.newBook"))
        XCTAssertTrue(element("home.book.示例之旅").waitForNonExistence(timeout: Self.timeout))
        let (_, response) = try await URLSession.shared.data(from: URL(string: "\(Self.mockURL)/api/v1/books/\(Self.book)")!)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 404)
    }

    // MARK: - 直接问假后端

    @MainActor
    func connections() async throws -> [[String: Any]] {
        try await mockJSON("/api/v1/me/ai-connections?limit=100")["items"] as? [[String: Any]] ?? []
    }

    @MainActor
    func invite() async throws -> [String: Any] {
        try await mockJSON("/api/v1/books/\(Self.book)/invite")
    }

    @MainActor
    func mockJSON(_ path: String) async throws -> [String: Any] {
        let (data, _) = try await URLSession.shared.data(from: URL(string: "\(Self.mockURL)\(path)")!)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }
}
