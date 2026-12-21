import XCTest

/// 第 1 段：登录、我的旅书、开一本、书内导航。每个状态截一张图，文件名对照 reference/foundation/。
final class FoundationUITests: TPUITestCase {
    @MainActor
    func testLoginThenHome() async throws {
        try await launch(.init(scenario: "logged-out"))
        waitFor(button("用 Nanako 登录"))
        snap("foundation", "login--default")
        // 开发登录：只在调试版出现。登录后进到我的旅书。
        try await reset(.init())
        let name = waitFor(element("login.devName"))
        name.tap()
        name.typeText("阿树")
        element("login.devSubmit").tap()
        waitFor(text("我的旅书"))
        waitFor(text("示例之旅"))
    }

    @MainActor
    func testHomeStates() async throws {
        try await launch()
        waitFor(text("示例之旅"))
        XCTAssertTrue(text("出发前").exists)
        snap("foundation", "home--default")

        try await launch(.init(scenario: "empty"))
        waitFor(text("还没有旅书。开一本，或者让同行人把邀请链接发给你。"))
        snap("foundation", "home--empty")

        try await launch(.init(scenario: "error"))
        waitFor(button("重试"))
        snap("foundation", "home--error")

        try await launch(.init(scenario: "slow"))
        try await Task.sleep(for: .milliseconds(300))
        snap("foundation", "home--loading")
    }

    @MainActor
    func testNewBook() async throws {
        try await launch()
        waitFor(element("home.newBook")).tap()
        waitFor(element("newBook.submit"))
        snap("foundation", "new-book--default")

        element("newBook.submit").tap()
        waitFor(text("写一个标题"))
        snap("foundation", "new-book--invalid")

        // 「更多」从一张新的表单开始截，和网页一样。
        button("关闭").tap()
        waitFor(element("home.newBook")).tap()
        waitFor(element("newBook.more")).tap()
        button("加一位").tap()
        snap("foundation", "new-book--more")

        // 删掉空的同行人，填标题和日期，开一本。
        app.buttons.matching(NSPredicate(format: "label BEGINSWITH '删掉同行人 1'")).firstMatch.tap()
        let title = element("newBook.title")
        title.tap()
        title.typeText("周末小旅")
        element("date.出发.empty").tap()
        element("date.回来.empty").tap()
        element("newBook.submit").tap()
        waitFor(text("开好了"))
        snap("foundation", "new-book--created")

        element("newBook.enter").tap()
        waitFor(element("tab.today"))
    }

    @MainActor
    func testUnknownBookGoesHome() async throws {
        try await launch(extraEnv: ["TP_OPEN_BOOK": "00000000-0000-7000-8000-000000000999"])
        waitFor(element("home.notFound"))
        waitFor(text("找不到这一页"))
        snap("foundation", "not-found--default")
    }

    @MainActor
    func testOpenBookAndTabs() async throws {
        try await launch()
        waitFor(element("home.book.示例之旅")).tap()
        for tab in ["今天", "行程", "账本", "图册", "旅书"] {
            let button = waitFor(app.buttons[tab].firstMatch)
            button.tap()
            XCTAssertTrue(button.isSelected, tab)
        }
    }
}
