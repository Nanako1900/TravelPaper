import XCTest

/// 正式登录（设计文档 §3）：真的系统登录窗口（ASWebAuthenticationSession），假后端照 App 猜的 B9 接口回答
/// （Tools/MockServer/server.mjs）。登录页一打开就跳回 App，所以不用在系统的窗口里点什么。
final class AppLoginUITests: TPUITestCase {
    /// 没登录打开邀请 → 用 Nanako 登录并加入 → 登录窗口 → 回到这个邀请。登录的是阿树，本来就在书里，直接进书。
    @MainActor
    func testLoginFromAnInviteComesBackToIt() async throws {
        try await launchLoggedOut(["TP_OPEN_LINK": "\(Self.mockURL)/join/sample-invite-token"])
        waitFor(element("join.login")).tap()
        let login = waitFor(element("login.nanako"))
        XCTAssertFalse(element("login.devName").exists)
        login.tap()
        waitFor(text("还有 9 天出发"))
    }

    /// 登录后看到我的旅书；退出后令牌在服务端也作废了，回到登录页。
    @MainActor
    func testLoginThenLogOut() async throws {
        try await launchLoggedOut()
        waitFor(element("login.nanako")).tap()
        waitFor(text("示例之旅"))
        tapVisible(element("home.logout"))
        waitFor(element("login.nanako"))
    }

    /// 一种能用的登录都没有（开关关着、连的不是开发后端，和发布版一样）：没有登录按钮，只说还不能登录。
    @MainActor
    func testNoLoginButtonWhileTheSwitchIsOff() async throws {
        app = XCUIApplication()
        app.launchEnvironment = ["TP_SERVER_URL": "https://travel.example.invalid", "TP_RESET": "1", "TP_IN_MEMORY_STORE": "1"]
        app.launch()
        waitFor(element("login.note"))
        XCTAssertFalse(element("login.nanako").exists)
        XCTAssertFalse(element("login.devName").exists)
    }

    /// 假后端先退出登录，再打开开着正式登录的 App。
    @MainActor
    private func launchLoggedOut(_ extra: [String: String] = [:]) async throws {
        try await reset(Mock())
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/auth/logout")!)
        request.httpMethod = "POST"
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        _ = try await URLSession.shared.data(for: request)
        app = XCUIApplication()
        app.launchEnvironment = [
            "TP_SERVER_URL": Self.mockURL, "TP_FIXED_NOW": Self.fixedNow, "TP_RESET": "1", "TP_IN_MEMORY_STORE": "1",
            "TP_TOAST_SECONDS": Self.toastSeconds, "TP_APP_LOGIN": "1",
        ].merging(extra) { $1 }
        app.launch()
    }
}
