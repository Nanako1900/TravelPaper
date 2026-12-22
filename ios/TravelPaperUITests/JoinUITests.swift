import XCTest

/// 第 6 段 B：邀请链接打开 App（设计文档 §3、§4）。截图照 reference/activity-history-ai 的 join--logged-out、
/// join--member、claim--default（states.mjs 同名的状态）。
///
/// 链接走调试版的 `TP_OPEN_LINK=<站点>/join/<token>`：App 启动时把这个地址交给和 `onOpenURL`、
/// `onContinueUserActivity(NSUserActivityTypeBrowsingWeb)` 同一个入口（`DeepLink.parse` → `AppRouter.handle`）。
/// 模拟器上用 `XCUIDevice.shared.system.open` 打开 http(s) 地址会去 Safari（没有经过验证的 apple-app-site-association），
/// 所以不用它；真机上的通用链接在 DEVICE-CHECKLIST.md 里。
final class JoinUITests: TPUITestCase {
    static let segment = "activity-history-ai"
    static let token = "sample-invite-token"
    static var link: String { "\(mockURL)/join/\(token)" }

    /// 假后端先退出登录（App 启动时就是没登录），再用开发登录换一个人（「新朋友」，不在书里）。
    @MainActor
    func launchLoggedOut() async throws {
        try await reset(Mock())
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/auth/logout")!)
        request.httpMethod = "POST"
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 204, "假后端退出登录")
        app = XCUIApplication()
        app.launchEnvironment = [
            "TP_SERVER_URL": Self.mockURL, "TP_FIXED_NOW": Self.fixedNow, "TP_RESET": "1", "TP_IN_MEMORY_STORE": "1",
            "TP_TOAST_SECONDS": Self.toastSeconds, "TP_OPEN_LINK": Self.link,
        ]
        app.launch()
    }

    /// 没登录时打开邀请：封面，「用 Nanako 登录并加入」去登录页，开发登录成「新朋友」，回到「你是哪一位？」。
    @MainActor
    func logInAsNewFriend() async throws {
        try await launchLoggedOut()
        waitFor(element("join.login")).tap()
        let name = waitFor(element("login.devName"))
        name.tap()
        name.typeText("新朋友")
        element("login.devSubmit").tap()
        waitFor(element("claim.page"))
        waitFor(text("已登录：新朋友"))
    }

    // MARK: - 参考图

    @MainActor
    func testJoinLoggedOut() async throws {
        try await launch(Mock(scenario: "logged-out"), extraEnv: ["TP_OPEN_LINK": Self.link])
        waitFor(element("join.page"))
        waitFor(text("小禾 邀请你一起去"))
        XCTAssertTrue(text("12/10 周四 – 12/14 周一 · 4 晚").exists)
        XCTAssertTrue(text("阿树、小禾已经在书里了").exists)
        XCTAssertTrue(element("join.login").exists)
        XCTAssertFalse(element("join.backHome").exists)
        snap(Self.segment, "join--logged-out")
        // 登录页能回到封面。
        element("join.login").tap()
        waitFor(element("login.back")).tap()
        waitFor(element("join.login"))
    }

    @MainActor
    func testJoinMember() async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_LINK": Self.link])
        waitFor(element("join.enter"))
        waitFor(text("你已经在这本书里了。"))
        XCTAssertTrue(element("join.backHome").exists)
        snap(Self.segment, "join--member")
        element("join.enter").tap()
        waitFor(text("还有 9 天出发"))
    }

    @MainActor
    func testClaimDefault() async throws {
        try await logInAsNewFriend()
        waitFor(element("claim.pick.团团"))
        XCTAssertTrue(text("都不是，用“新朋友”加入").exists)
        XCTAssertTrue(text("点一个选项继续。").exists)
        XCTAssertFalse(element("claim.submit").isEnabled)
        snap(Self.segment, "claim--default")
        element("claim.pick.new").tap()
        waitFor(text("会把“新朋友”加进同行人，其他名字继续等人认领。"))
        XCTAssertTrue(element("claim.submit").isEnabled)
    }

    // MARK: - 流程

    /// 做完的标准：没登录时打开邀请链接 → 登录 → 认领「团团」→ 进到这本书；假后端里团团已经被认领。
    @MainActor
    func testLoggedOutInviteLogInThenJoined() async throws {
        try await logInAsNewFriend()
        element("claim.pick.团团").tap()
        waitFor(text("认领后，书里的“团团”就是你。别人会在动态里看到“团团加入了”。"))
        element("claim.submit").tap()
        waitFor(element("tab.today"))
        waitFor(text("还有 9 天出发"))
        let (data, _) = try await URLSession.shared.data(
            from: URL(string: "\(Self.mockURL)/api/v1/books/\(TodayUITests.book)/members")!)
        let members = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])["items"] as? [[String: Any]]
        let tuantuan = members?.first { $0["name"] as? String == "团团" }
        XCTAssertEqual(tuantuan?["claimed"] as? Bool, true)
    }

    /// 关掉的、不认识的邀请：「这个邀请链接用不了了」，回到我的旅书。
    @MainActor
    func testClosedInvite() async throws {
        try await launch(Mock(), extraEnv: ["TP_OPEN_LINK": "\(Self.mockURL)/join/no-such-token"])
        waitFor(text("这个邀请链接用不了了"))
        waitFor(text("它可能已经被同行人关掉，或者地址不完整。请同行人再发一次。"))
        element("join.closedHome").tap()
        waitFor(element("home.newBook"))
    }
}
