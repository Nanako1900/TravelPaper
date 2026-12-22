import XCTest

/// 第 8 段：量性能。单独的目标和方案（`TravelPaperPerformance`），CI 的 `ci.sh` 不跑；用 `ios/scripts/perf.sh` 跑，
/// 它起一个把示例之旅放大的假后端（600 张照片、一天 60 项，Tools/PerfServer），用 Performance 配置（发布版的优化，
/// 加上测试用的启动参数）构建。模拟器上的数只用来前后比较，不代表手机。
///
/// 滑动：页面自己每一帧记一次（`TP_FRAME_LOG`，`FrameMeter`），因为 XCTest 的卡顿指标在模拟器上没有数。
final class PerformanceTests: XCTestCase {
    static let server = ProcessInfo.processInfo.environment["TP_PERF_URL"] ?? "http://127.0.0.1:5334"
    static let book = "0195f000-0000-7000-8000-000000000001"
    static let runs = 5

    @MainActor
    private func app(_ extra: [String: String]) -> XCUIApplication {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchEnvironment = [
            "TP_SERVER_URL": Self.server, "TP_FIXED_NOW": "2026-12-01T10:00:00+09:00", "TP_IN_MEMORY_STORE": "1",
        ].merging(extra) { $1 }
        return app
    }

    private func report(_ name: String, _ value: String) {
        print("PERF \(name): \(value)")
        let note = XCTAttachment(string: value)
        note.name = name
        note.lifetime = .keepAlways
        add(note)
    }

    /// 一页上下滑几趟，读页面记下的帧。
    @MainActor
    private func scroll(_ name: String, _ app: XCUIApplication, ready: XCUIElement) {
        app.launch()
        XCTAssertTrue(ready.waitForExistence(timeout: 40))
        let meter = app.descendants(matching: .any)["perf.frames"].firstMatch
        XCTAssertTrue(meter.waitForExistence(timeout: 10))
        Thread.sleep(forTimeInterval: 2)
        // 先停着量五秒：这台机器此刻自己抖多少，看下面的数时要减掉它。
        meter.tap()
        Thread.sleep(forTimeInterval: 5)
        report("\(name) 停着", meter.label)
        meter.tap() // 从零记起
        for _ in 0..<8 { app.swipeUp(velocity: .fast) }
        for _ in 0..<4 { app.swipeDown(velocity: .fast) }
        report("\(name) 滑动", meter.label)
        XCTAssertFalse(meter.label.isEmpty)
    }

    @MainActor
    func testPhotoWallWith600Photos() {
        let app = app(["TP_OPEN_BOOK": Self.book, "TP_OPEN_TAB": "album", "TP_FRAME_LOG": "1"])
        scroll("照片墙 600 张", app, ready: app.descendants(matching: .any)["album.tile"].firstMatch)
    }

    @MainActor
    func testTimelineWith60Items() {
        // 不带 TP_OPEN_BOOK：它会在登录后再开一次书，回到「今天」。
        let app = app(["TP_OPEN_LINK": "\(Self.server)/b/\(Self.book)/days/2026-12-10", "TP_FRAME_LOG": "1"])
        scroll("一天 60 项", app, ready: app.descendants(matching: .any).matching(
            NSPredicate(format: "identifier BEGINSWITH 'itinerary.item.'")).firstMatch)
    }

    /// 冷启动到系统认为画出了第一帧（XCTApplicationLaunchMetric）。
    @MainActor
    func testColdStart() {
        let app = app([:])
        let options = XCTMeasureOptions()
        options.iterationCount = Self.runs
        measure(metrics: [XCTApplicationLaunchMetric()], options: options) { app.launch() }
    }

    /// 冷启动到「今天」有内容。App 自己记（`LaunchClock`）：从进程开始到倒计时和提醒画出来，含登录状态和两个请求。
    /// 从外面量的那个数也写着，它多出 XCUITest 等界面停下来、隔一秒看一次的时间。
    @MainActor
    func testColdStartToContent() throws {
        let app = app(["TP_OPEN_BOOK": Self.book, "TP_FRAME_LOG": "1"])
        var inside: [String] = [], outside: [String] = []
        for _ in 0..<Self.runs {
            app.terminate()
            let start = ContinuousClock.now
            app.launch()
            XCTAssertTrue(app.staticTexts["还有 9 天出发"].firstMatch.waitForExistence(timeout: 40))
            let took = start.duration(to: .now)
            outside.append(String(format: "%.2f s", Double(took.components.seconds) + Double(took.components.attoseconds) / 1e18))
            let label = app.descendants(matching: .any)["perf.frames"].firstMatch.label
            let content = try XCTUnwrap(label.split(separator: " ").first { $0.hasPrefix("content_s=") })
            XCTAssertFalse(content.contains("-"), label)
            inside.append(content.dropFirst("content_s=".count) + " s")
        }
        report("冷启动到有内容（App 自己记）", inside.joined(separator: "，"))
        report("冷启动到有内容（从外面看）", outside.joined(separator: "，"))
    }
}
