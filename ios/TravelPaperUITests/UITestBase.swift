import XCTest

/// 界面测试的底座：每个用例先把本机的假后端（ios/Tools/MockServer，默认 127.0.0.1:5318）恢复成一个场景，
/// 再用固定时钟（2026-12-01 10:00 东京）、清空的钥匙串和内存里的离线缓存启动 App。
/// 截图存到 ios/Screenshots/<段名>/，文件名和 docs/design/reference/ 里网页版的一致。
class TPUITestCase: XCTestCase {
    static let mockURL = ProcessInfo.processInfo.environment["TP_MOCK_URL"] ?? "http://127.0.0.1:5318"
    static let fixedNow = "2026-12-01T10:00:00+09:00"
    static let screenshots = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
        .appending(path: "Screenshots")

    var app: XCUIApplication!

    override func setUp() async throws {
        continueAfterFailure = false
    }

    private var described = false

    /// 每个用例第一次失败时，把那一刻的提示、键盘和界面树打到日志里（CI 只留日志，不留截图）。
    /// 示例数据都是编的，树里没有别人的内容。
    override func record(_ issue: XCTIssue) {
        if !described, Thread.isMainThread, let app {
            described = true
            let test = name
            MainActor.assumeIsolated { Self.describe(app, test: test) }
        }
        super.record(issue)
    }

    @MainActor
    private static func describe(_ app: XCUIApplication, test: String) {
        print("== 失败时的界面 \(test)")
        guard app.state == .runningForeground else {
            print("App 不在前台：state \(app.state.rawValue)")
            return
        }
        let toast = app.descendants(matching: .any)["toast"].firstMatch
        let words = toast.exists ? toast.staticTexts.allElementsBoundByIndex.map(\.label).joined(separator: " ") : ""
        print(toast.exists ? "提示：\(words) \(toast.frame)" : "提示：没有")
        let keyboard = app.keyboards.firstMatch
        print(keyboard.exists ? "键盘：\(keyboard.frame)" : "键盘：没有")
        print(app.debugDescription)
        print("== 界面到此 \(test)")
    }

    struct Mock: Encodable {
        var scenario = "default"
        var tripDay: String?
        var cover: String?
        var now: String?
        /// 传附件一律回答 503，直到 `letUploadsThrough()`。
        var uploadsDown: Bool?
        /// 图册收下这么多张以后，其余的扣着不回答，直到 `letPhotosThrough()`。
        var photosHeldAfter: Int?
        /// 一开始登录的是谁（阿树、小禾），不写是阿树。
        var me: String?
        /// 多两笔韩元的退税：一笔缺汇率，一笔不知道门槛。
        var refundGaps: Bool?
        /// 行程一项都没有，AI 的改动在等确认：`both` 是阿树和小禾各一组，`theirs` 只有小禾的。
        var emptyTrip: String?
        /// 退税清单一律回答 503，直到 `POST /__mock/refunds`。
        var refundsDown: Bool?
    }

    /// 恢复假后端，启动 App。`tripDay` 例如 "1 16:00"：时钟放到行程第 2 天（从 0 数）16:00。
    @MainActor
    func launch(_ mock: Mock = Mock(), extraEnv: [String: String] = [:]) async throws {
        try await reset(mock)
        app = XCUIApplication()
        app.launchEnvironment = [
            "TP_SERVER_URL": Self.mockURL,
            "TP_FIXED_NOW": mock.now ?? Self.clock(for: mock),
            "TP_RESET": "1",
            "TP_IN_MEMORY_STORE": "1",
            // 撤回提示停 60 秒：慢的 CI 机器上，测试点到「撤回」之前提示不会走。要等提示走开的测试自己设短一点。
            "TP_TOAST_SECONDS": Self.toastSeconds,
        ].merging(extraEnv) { $1 }
        app.launch()
    }

    /// 和假后端用同一个时钟。`tripDay` 的天数从 0 起（网页 mocks/devClock.ts：「1 16:00」是第 2 天，「5」是回来后那天）。
    static func clock(for mock: Mock) -> String {
        guard let day = mock.tripDay else { return fixedNow }
        let parts = day.split(separator: " ")
        let n = Int(parts[0]) ?? 1
        let time = parts.count > 1 ? String(parts[1]) : "10:00"
        return String(format: "2026-12-%02dT%@:00+09:00", 10 + n, time)
    }

    @MainActor
    func reset(_ mock: Mock) async throws {
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/__mock/reset")!)
        request.httpMethod = "POST"
        // 恢复本身只要几毫秒（假后端不再重读磁盘）。留得宽，是因为 CI 的机器偶尔整台停住几秒；假后端真死了还是会失败。
        request.timeoutInterval = 60
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(mock)
        do {
            let (_, response) = try await URLSession.shared.data(for: request)
            let status = (response as? HTTPURLResponse)?.statusCode ?? 0
            if status != 200 { XCTFail("假后端恢复失败：status \(status)") }
        } catch {
            XCTFail("假后端没有响应（\(Self.mockURL)）：\(error)。先运行 node ios/Tools/MockServer/server.mjs")
            throw error
        }
    }

    /// 假后端从现在起对得上的请求怎么办（`path` 是正则，`method` 不写是全部）：`down` 一律回 503，`hold` 扣着不回答。
    /// 再调一次换成新的规则；不带 `path` 是恢复（扣着的都放行）。
    enum MockRule: String { case down, hold }

    @MainActor
    func mock(_ rule: MockRule, _ path: String? = nil, method: String? = nil) async throws {
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/__mock/\(rule.rawValue)")!)
        request.httpMethod = "POST"
        request.httpBody = try JSONEncoder().encode(["path": path, "method": method].compactMapValues { $0 })
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
    }

    /// 截一张图存进 ios/Screenshots/<segment>/<name>.png，同时附在测试结果里。
    @MainActor
    func snap(_ segment: String, _ name: String) {
        // 等动画和加载停下来。
        _ = app.wait(for: .runningForeground, timeout: 5)
        Thread.sleep(forTimeInterval: 0.6)
        let shot = XCUIScreen.main.screenshot()
        let attachment = XCTAttachment(screenshot: shot)
        attachment.name = "\(segment)/\(name)"
        attachment.lifetime = .keepAlways
        add(attachment)
        let dir = Self.screenshots.appending(path: segment)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        try? Self.at2x(shot.image).write(to: dir.appending(path: "\(name).png"))
    }

    /// 存成 @2x（和 reference 一样 390 点宽 → 780 像素），方便并排对照，也让仓库小一些。
    static func at2x(_ image: UIImage) -> Data {
        let points = CGSize(width: image.size.width, height: image.size.height)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 2
        format.opaque = true
        return UIGraphicsImageRenderer(size: points, format: format).pngData { _ in
            image.draw(in: CGRect(origin: .zero, size: points))
        }
    }

    /// 等一个元素出现最多等多久。CI 的机器比本机慢几倍，所以给得宽一些（出现了就马上往下走，不拖慢通过的测试）。
    /// 界面测试里撤回提示至少停多久（`TP_TOAST_SECONDS`）。
    static let toastSeconds = "60"
    static let timeout: TimeInterval = ProcessInfo.processInfo.environment["TP_UI_TIMEOUT"].flatMap(Double.init) ?? 25

    /// 现在浮在页面或面板底部的提示（`UndoToastView`）。
    @MainActor
    var toast: XCUIElement { app.descendants(matching: .any)["toast"].firstMatch }

    /// 提示盖住了它的正中间（提示自己的「撤回」不算）。盖住的按钮只露出一条边时，有的系统版本上 `isHittable` 还是 true，
    /// 有的是 false，所以自己比位置。
    @MainActor
    private func coveredByToast(_ e: XCUIElement) -> Bool {
        guard toast.exists else { return false }
        let frame = e.frame, cover = toast.frame
        guard cover.contains(CGPoint(x: frame.midX, y: frame.midY)) else { return false }
        let undo = toast.buttons.firstMatch
        return !(undo.exists && undo.frame == frame)
    }

    /// 正中间在标签栏后面：系统照样说点得到，点下去点中的是标签。
    @MainActor
    private func underTabBar(_ e: XCUIElement) -> Bool {
        let bar = app.tabBars.firstMatch
        guard bar.exists, bar.buttons.firstMatch.isHittable, e.exists else { return false }
        let frame = e.frame
        return bar.frame.contains(CGPoint(x: frame.midX, y: frame.midY))
            && !bar.buttons.allElementsBoundByIndex.contains { $0.frame == frame }
    }

    /// 悬浮的「拍一张」「记一笔」那一条（`OnTheRoadBar`）上下多避开这么多：离得只有两三点时系统说点得到，点下去点中的是按钮。
    private static let floatingMargin: CGFloat = 16

    /// 这一点在悬浮的按钮后面，或者紧挨着它（按钮自己不算）。面板盖着它们时不算。
    @MainActor
    private func byFloatingButtons(_ e: XCUIElement, y: CGFloat? = nil) -> Bool {
        // 标识被外面标签的名字盖掉了，按读屏的名字找。
        let bar = app.otherElements["路上随手记"].firstMatch
        guard bar.exists, e.exists else { return false }
        let buttons = bar.buttons.allElementsBoundByIndex, frame = e.frame
        guard buttons.first?.isHittable == true, !buttons.contains(where: { $0.frame == frame }) else { return false }
        return bar.frame.insetBy(dx: -Self.floatingMargin, dy: -Self.floatingMargin).contains(CGPoint(x: frame.midX, y: y ?? frame.midY))
    }

    /// 点得到：在屏幕上，正中间没有被提示盖住。
    @MainActor
    func reachable(_ e: XCUIElement) -> Bool { e.exists && e.isHittable && !coveredByToast(e) }

    /// 往下滑到点得到它为止，最多滑 `times` 下（到不了也不算失败，接下来的那一步会说）。被提示盖住的轻轻往上拖一段；
    /// 滑过了头、跑到屏幕上面去的往回拖（页面还没读到就开始滑，读到时它已经在上面了：慢的机器上会这样）。
    @MainActor
    func scroll(to e: XCUIElement, _ times: Int) {
        var swipes = 0, drags = 0
        while !reachable(e), swipes < times, drags < 12 {
            if e.exists, !e.frame.isEmpty, e.frame.midY < app.frame.minY + 60 {
                drag(down: true)
                drags += 1
            } else if e.exists, coveredByToast(e) {
                drag(down: false)
                drags += 1
            } else {
                app.swipeUp()
                swipes += 1
            }
        }
        // 最后一下滑过了头。
        while drags < 12, e.exists, !e.frame.isEmpty, e.frame.midY < app.frame.minY + 60 {
            drag(down: true)
            drags += 1
        }
    }

    /// 轻轻拖一小段（不用 swipe：一下滑太远，懒加载的格子会被卸掉）。
    @MainActor
    private func drag(down: Bool) {
        let (from, to) = down ? (0.42, 0.6) : (0.6, 0.42)
        app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: from))
            .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: to)))
    }

    /// 点一个可能被提示、浮着的标签栏、悬浮的按钮或屏幕边挡住的元素。点得到就直接点；只露出上半截就点上半截；
    /// 被提示盖住、整个在屏幕下面或上面就拖一小段再看。
    @MainActor
    func tapVisible(_ e: XCUIElement, file: StaticString = #filePath, line: UInt = #line) {
        waitFor(e, file: file, line: line)
        let screen = app.frame
        for _ in 0..<6 {
            if underTabBar(e) || byFloatingButtons(e) {
                drag(down: false)
                continue
            }
            if reachable(e) {
                e.tap()
                return
            }
            let frame = e.frame
            if !coveredByToast(e), !byFloatingButtons(e, y: frame.minY + 12), frame.minY + 12 < screen.maxY * 0.85,
               frame.minY > screen.minY + 60 {
                e.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: min(0.25, 12 / max(frame.height, 1)))).tap()
                return
            }
            drag(down: frame.midY < screen.minY + 60)
        }
        XCTFail("\(e) 点不到，位置 \(e.frame)", file: file, line: line)
    }

    @MainActor
    func element(_ id: String) -> XCUIElement {
        app.descendants(matching: .any)[id].firstMatch
    }

    @MainActor
    @discardableResult
    func waitFor(_ e: XCUIElement, _ timeout: TimeInterval = TPUITestCase.timeout, file: StaticString = #filePath,
                 line: UInt = #line)
        -> XCUIElement {
        // 先看一眼：`waitForExistence` 要过一秒才看第一次，已经在的元素也白等一秒（全套测试里有七百多次）。
        XCTAssertTrue(e.exists || e.waitForExistence(timeout: timeout), "没等到 \(e)", file: file, line: line)
        return e
    }

    @MainActor
    func text(_ s: String) -> XCUIElement {
        app.staticTexts[s].firstMatch
    }

    @MainActor
    func button(_ s: String) -> XCUIElement {
        app.buttons[s].firstMatch
    }

    /// 「开一本」里选一天：点「选日期」（先填今天，回来默认跟出发同一天），再在系统的日历里点那一天，收起日历。
    /// 时钟固定在 12/1，日历开在 2026 年 12 月。
    @MainActor
    func pickDate(_ field: String, day: Int, file: StaticString = #filePath, line: UInt = #line) {
        let empty = element("date.\(field).empty")
        if empty.exists {
            // 上一个日历刚收起时可能还挡着：等它点得到。
            let hittable = NSPredicate(format: "isHittable == true")
            _ = XCTWaiter.wait(for: [XCTNSPredicateExpectation(predicate: hittable, object: empty)], timeout: 5)
            empty.tap()
        }
        waitFor(element("date.\(field)"), file: file, line: line).tap()
        let cell = app.buttons.matching(NSPredicate(format: "label CONTAINS %@ OR label CONTAINS %@",
                                                    "12月\(day)日", "December \(day)")).firstMatch
        waitFor(cell, file: file, line: line).tap()
        dismissPopover(cell, file: file, line: line)
    }

    /// 收起系统日历的弹出框：点表单里日历外面的一处（「日期」这几个字，在日历上方）。
    /// 不点系统的 PopoverDismissRegion，也不点屏幕边上：面板（sheet）的暗色背景也叫这个名字，点了会把整个面板关掉。
    /// 收不起来再试几次，最后确认日历真的没了（否则下面的输入框点不到）。
    @MainActor
    func dismissPopover(_ inside: XCUIElement, file: StaticString = #filePath, line: UInt = #line) {
        let away = app.staticTexts["日期"].firstMatch
        for _ in 0..<4 {
            if away.isHittable {
                away.tap()
            } else {
                app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.22)).tap()
            }
            if inside.waitForNonExistence(timeout: 2) { return }
        }
        XCTFail("系统日历没有收起", file: file, line: line)
    }

    /// 在假后端里把一本书归档（网页的假数据要求开发会话的 CSRF 值）。
    @MainActor
    func archiveBook(_ book: String) async throws {
        var request = URLRequest(url: URL(string: "\(Self.mockURL)/api/v1/books/\(book)/archive")!)
        request.httpMethod = "POST"
        request.setValue("\"3\"", forHTTPHeaderField: "If-Match")
        request.setValue("mock-csrf-token", forHTTPHeaderField: "X-TP-CSRF")
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = Data("{}".utf8)
        let (_, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200, "归档 \(book)")
    }
}
