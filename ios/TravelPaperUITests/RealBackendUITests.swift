import XCTest

/// 对着真的后端把几页看一遍（`scripts/real-backend.sh`）：登录、今天、行程、账本、图册、阅读页、动态，再真的记一笔。
/// 只有环境里有 `TP_REAL_URL` 时才跑。截图写到 `TP_REAL_SHOTS`（不进仓库），给人看。
final class RealBackendUITests: TPUITestCase {
    @MainActor
    private func shoot(_ name: String) {
        Thread.sleep(forTimeInterval: 1)
        guard let dir = ProcessInfo.processInfo.environment["TP_REAL_SHOTS"].map({ URL(fileURLWithPath: $0) }) else { return }
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        try? Self.at2x(XCUIScreen.main.screenshot().image).write(to: dir.appending(path: "\(name).png"))
    }

    @MainActor
    private func tab(_ name: String) { waitFor(app.tabBars.buttons[name]).tap() }

    @MainActor
    func testThePagesOfTheSampleTrip() async throws {
        guard let url = ProcessInfo.processInfo.environment["TP_REAL_URL"] else { throw XCTSkip("没有真的后端") }
        app = XCUIApplication()
        app.launchEnvironment = ["TP_SERVER_URL": url, "TP_RESET": "1", "TP_IN_MEMORY_STORE": "1"]
        app.launch()
        let name = waitFor(element("login.devName"))
        name.tap()
        name.typeText("阿树")
        element("login.devSubmit").tap()
        waitFor(text("示例之旅"))
        shoot("home")
        text("示例之旅").tap()
        waitFor(app.tabBars.buttons["行程"])
        shoot("today")
        app.swipeUp()
        shoot("today-2")
        tab("行程")
        waitFor(element("itinerary.route"))
        shoot("itinerary")
        app.swipeUp()
        shoot("itinerary-2")
        tab("账本")
        // 示例之旅从今天开始：「记一笔」是路上浮着的那一个。
        waitFor(button("记一笔")).tap()
        waitFor(element("expense.amount")).typeText("880")
        element("expense.category.food").tap()
        shoot("expense")
        waitFor(element("expense.submit")).tap()
        waitFor(element("expense.done"))
        shoot("expense-saved")
        element("expense.done").tap()
        shoot("ledger")
        app.swipeUp()
        shoot("ledger-2")
        tab("图册")
        shoot("album")
        tab("旅书")
        waitFor(element("reader.title"))
        shoot("reader")
        app.swipeUp()
        app.swipeUp()
        shoot("reader-2")
    }
}
