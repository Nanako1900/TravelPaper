import XCTest

/// 第 8 段：无障碍。
/// - 字开到最大（辅助功能 XXXL），每一页、每个主要面板往下截几屏，存到 `ios/Screenshots/accessibility/`（@1x，
///   第二屏起文件名带 -2、-3），并查没有哪段字被挤成一个字一行、也没有伸出屏幕（日期条这类横着滑的除外）；
/// - 系统的无障碍检查（`performAccessibilityAudit`）在主要页面上跑一遍，不算问题的逐条写明为什么；
/// - 手机是深色时 App 仍是浅色（ui.md 没有深色的颜色）。
/// 每一页由 `Page` 描述：用哪个链接打开（和通用链接同一条路）、等到什么算画好了、再点开什么。
class AccessibilityPages: TPUITestCase {
    static let book = TodayUITests.book
    static let day1 = "2026-12-10"
    static let stay = "0195f000-0000-7000-8000-000000000202"

    /// 一次启动看一页。`link` 是站点上的路径。
    struct Page {
        let name: String
        let link: String?
        var mock = Mock()
        /// 往下看几屏（最多；到底了就停）。
        var screens = 3
        let ready: @MainActor (TPUITestCase) -> XCUIElement
        /// 画好之后再点开什么（面板、大图）。
        var then: (@MainActor (TPUITestCase) -> Void)?
    }

    static func inBook(_ path: String = "") -> String { "/b/\(book)\(path)" }

    @MainActor
    static func press(_ t: TPUITestCase, _ e: XCUIElement) {
        for _ in 0..<14 where !(e.exists && e.isHittable) { t.app.swipeUp(velocity: .slow) }
        t.tapVisible(e)
    }

    @MainActor static let pages: [Page] = [
        Page(name: "login--default", link: nil, mock: Mock(scenario: "logged-out"),
             ready: { $0.button("用 Nanako 登录") }),
        Page(name: "home--default", link: nil, ready: { $0.text("示例之旅") }),
        Page(name: "new-book--default", link: nil, ready: { $0.element("home.newBook") },
             then: { t in press(t, t.element("home.newBook")); t.waitFor(t.element("newBook.title")) }),
        Page(name: "connect-ai--default", link: "/me/ai", ready: { $0.element("ai.card.Claude") }),
        Page(name: "connect-ai--scope-sheet", link: "/me/ai", ready: { $0.element("ai.card.Claude") },
             then: { t in press(t, t.element("ai.scope.Claude")); t.waitFor(t.element("ai.scope.save")) }),
        Page(name: "join--logged-out", link: "/join/sample-invite-token", mock: Mock(scenario: "logged-out"),
             ready: { $0.element("join.page") }),
        Page(name: "today--before", link: inBook(), screens: 5, ready: { $0.text("还有 9 天出发") }),
        Page(name: "today--on-the-road", link: inBook(), mock: Mock(tripDay: "1 16:00"), screens: 4,
             ready: { $0.element("tab.today") }),
        Page(name: "itinerary--day1", link: inBook("/days/\(day1)"), screens: 5,
             ready: { $0.element("itinerary.dateStrip") }),
        Page(name: "itinerary--day4-candidates", link: inBook("/days/2026-12-13"), screens: 4,
             ready: { $0.element("itinerary.dateStrip") }),
        Page(name: "item--stay", link: inBook("/days/\(day1)/items/\(stay)"), screens: 5,
             ready: { $0.element("item.title") }),
        Page(name: "item--candidates", link: inBook("/days/2026-12-13"), screens: 5,
             ready: { $0.element("itinerary.item.最后一晚住哪") },
             then: { t in press(t, t.element("itinerary.item.最后一晚住哪")); t.waitFor(t.element("item.title")) }),
        Page(name: "route--day1", link: inBook("/days/\(day1)/route"), screens: 4,
             ready: { $0.app.navigationBars.firstMatch }),
        Page(name: "bookings--default", link: inBook("/bookings"), screens: 4, ready: { $0.text("轮到你") }),
        Page(name: "booking-editor--default", link: inBook("/bookings"), ready: { $0.text("轮到你") },
             then: { t in
                 press(t, t.app.buttons.matching(NSPredicate(format: "label BEGINSWITH '改「'")).firstMatch)
                 t.waitFor(t.element("booking.title"))
             }),
        Page(name: "item-editor--new", link: inBook("/days/\(day1)"), screens: 4,
             ready: { $0.element("itinerary.dateStrip") },
             then: { t in press(t, t.button("加一项")); t.waitFor(t.element("editor.title")) }),
        Page(name: "day-editor--default", link: inBook("/days/\(day1)"), screens: 2,
             ready: { $0.element("itinerary.dateStrip") },
             then: { t in press(t, t.button("改这一天")); t.waitFor(t.text("城市")) }),
        Page(name: "ledger--default", link: inBook("/ledger"), screens: 6, ready: { $0.element("ledger.summary") }),
        Page(name: "ledger--add-expense", link: inBook("/ledger"), screens: 4, ready: { $0.element("ledger.summary") },
             then: { t in press(t, t.button("记一笔")); t.waitFor(t.element("expense.amount")) }),
        Page(name: "tax-refunds--default", link: inBook("/ledger/tax-refunds"), screens: 4,
             ready: { $0.app.navigationBars.firstMatch }),
        Page(name: "album--by-day", link: inBook("/album"), ready: { $0.app.buttons["从相册选"].firstMatch }),
        Page(name: "album--viewer", link: inBook("/album"), screens: 1,
             ready: { $0.app.buttons["从相册选"].firstMatch },
             then: { t in
                 press(t, t.app.buttons.matching(NSPredicate(format: "label BEGINSWITH '看大图：IMG_1001.HEIC'")).firstMatch)
                 t.waitFor(t.element("album.viewer.close"))
             }),
        Page(name: "inbox--default", link: inBook("/inbox"), ready: { $0.element("inbox.page") }),
        Page(name: "inbox--open", link: inBook("/inbox"), ready: { $0.element("inbox.page") },
             then: { t in press(t, t.element("inbox.tile.IMG_0412.png")); t.waitFor(t.element("inbox.newExpense")) }),
        Page(name: "activity--default", link: inBook("/activity"), screens: 4, ready: { $0.element("activity.page") }),
        Page(name: "history--default", link: inBook("/history"), screens: 4,
             ready: { $0.element("history.compare.summary") }),
        Page(name: "settings--default", link: inBook("/settings"), screens: 5, ready: { $0.element("settings.invite.url") }),
        Page(name: "reader--default", link: inBook("/book"), screens: 6, ready: { $0.element("reader.title") }),
        Page(name: "reader--export-sheet", link: inBook("/book"), screens: 1, ready: { $0.element("reader.title") },
             then: { t in press(t, t.element("reader.export")); t.waitFor(t.element("export.markdown")) }),
        Page(name: "book-pages--default", link: inBook("/book/pages"), ready: { $0.element("pages.title.留意") }),
        Page(name: "book-pages--editor", link: inBook("/book/pages"), ready: { $0.element("pages.title.留意") },
             then: { t in press(t, t.button("改「留意」")); t.waitFor(t.element("page.title")) }),
        Page(name: "journal--default", link: inBook("/book/journal/\(day1)"), ready: { $0.element("journal.text") }),
        Page(name: "share-settings--default", link: inBook("/book/share"), screens: 6, ready: { $0.element("share.url") }),
    ]

    @MainActor
    func open(_ page: Page, largest: Bool) async throws {
        try await reset(page.mock)
        app = XCUIApplication()
        app.launchEnvironment = [
            "TP_SERVER_URL": Self.mockURL, "TP_FIXED_NOW": page.mock.now ?? Self.clock(for: page.mock), "TP_RESET": "1",
            "TP_IN_MEMORY_STORE": "1", "TP_TOAST_SECONDS": Self.toastSeconds, "TZ": "Asia/Tokyo",
        ]
        if let link = page.link { app.launchEnvironment["TP_OPEN_LINK"] = Self.mockURL + link }
        app.launchArguments = largest
            ? ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"] : []
        app.launch()
        waitFor(page.ready(self))
        page.then?(self)
        waitForContent()
    }

    /// 骨架都换成内容了（骨架的读屏名字是「正在加载」）。
    @MainActor
    func waitForContent() {
        let loading = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS '正在加载'")).firstMatch
        _ = loading.waitForNonExistence(timeout: Self.timeout)
    }
}

final class AccessibilityUITests: AccessibilityPages {
    /// 存成 @1x（390 点宽）：只看排版，不和参考图比，仓库里小一些。
    @MainActor
    private func save(_ name: String) {
        Thread.sleep(forTimeInterval: 0.6) // 等滚动条淡出、图片淡入
        let image = XCUIScreen.main.screenshot().image
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        format.opaque = true
        let small = UIGraphicsImageRenderer(size: image.size, format: format).pngData { _ in
            image.draw(in: CGRect(origin: .zero, size: image.size))
        }
        let dir = Self.screenshots.appending(path: "accessibility")
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        try? small.write(to: dir.appending(path: "\(name).png"))
    }

    /// 屏幕上的字：被挤成一个字一行的、伸出屏幕的。
    @MainActor
    private func crushed() throws -> [String] {
        let screen = app.windows.firstMatch.frame
        var bad: [String] = []
        func walk(_ e: any XCUIElementSnapshot, sideways: Bool) {
            let sideways = sideways || ["itinerary.dateStrip", "reader.table"].contains(e.identifier)
            if e.elementType == .staticText, e.label.count >= 4, e.frame.width > 0, e.frame.height > 0,
               e.frame.maxY > 0, e.frame.minY < screen.maxY {
                // 最大的字，正文一个字约 48 点宽：窄过两个字、又高过四行，就是一个字一行了。
                if e.frame.width < 96, e.frame.height > e.frame.width * 3 { bad.append("一个字一行：\(e.label) \(e.frame)") }
                if !sideways, e.frame.minX < screen.minX - 1 || e.frame.maxX > screen.maxX + 1 {
                    bad.append("伸出屏幕：\(e.label) \(e.frame)")
                }
            }
            for child in e.children { walk(child, sideways: sideways) }
        }
        walk(try app.snapshot(), sideways: false)
        return bad
    }

    @MainActor
    private func look(_ name: String) async throws {
        let page = try XCTUnwrap(Self.pages.first { $0.name == name })
        continueAfterFailure = true
        try await open(page, largest: true)
        if app.keyboards.count > 0 { app.swipeUp() }
        var last: Data?
        var bad: [String] = []
        for n in 1...page.screens {
            if n > 1 {
                app.swipeUp(velocity: .slow)
                try await Task.sleep(for: .milliseconds(800))
                let now = XCUIScreen.main.screenshot().pngRepresentation
                if now == last { break } // 到底了
            }
            save(n == 1 ? name : "\(name)-\(n)")
            last = XCUIScreen.main.screenshot().pngRepresentation
            bad += try crushed()
        }
        XCTAssertEqual(bad, [], "\(name)")
    }

    @MainActor func testLogin() async throws { try await look("login--default") }
    @MainActor func testHome() async throws { try await look("home--default") }
    @MainActor func testNewBook() async throws { try await look("new-book--default") }
    @MainActor func testConnectAI() async throws { try await look("connect-ai--default") }
    @MainActor func testConnectAIScope() async throws { try await look("connect-ai--scope-sheet") }
    @MainActor func testJoin() async throws { try await look("join--logged-out") }
    @MainActor func testTodayBefore() async throws { try await look("today--before") }
    @MainActor func testTodayOnTheRoad() async throws { try await look("today--on-the-road") }
    @MainActor func testItineraryDay() async throws { try await look("itinerary--day1") }
    @MainActor func testItineraryCandidates() async throws { try await look("itinerary--day4-candidates") }
    @MainActor func testItemStay() async throws { try await look("item--stay") }
    @MainActor func testItemCandidates() async throws { try await look("item--candidates") }
    @MainActor func testRoute() async throws { try await look("route--day1") }
    @MainActor func testBookings() async throws { try await look("bookings--default") }
    @MainActor func testBookingEditor() async throws { try await look("booking-editor--default") }
    @MainActor func testItemEditor() async throws { try await look("item-editor--new") }
    @MainActor func testDayEditor() async throws { try await look("day-editor--default") }
    @MainActor func testLedger() async throws { try await look("ledger--default") }
    @MainActor func testAddExpense() async throws { try await look("ledger--add-expense") }
    @MainActor func testTaxRefunds() async throws { try await look("tax-refunds--default") }
    @MainActor func testAlbum() async throws { try await look("album--by-day") }
    @MainActor func testAlbumViewer() async throws { try await look("album--viewer") }
    @MainActor func testInbox() async throws { try await look("inbox--default") }
    @MainActor func testInboxOpen() async throws { try await look("inbox--open") }
    @MainActor func testActivity() async throws { try await look("activity--default") }
    @MainActor func testHistory() async throws { try await look("history--default") }
    @MainActor func testSettings() async throws { try await look("settings--default") }
    @MainActor func testReader() async throws { try await look("reader--default") }
    @MainActor func testReaderExport() async throws { try await look("reader--export-sheet") }
    @MainActor func testBookPages() async throws { try await look("book-pages--default") }
    @MainActor func testBookPageEditor() async throws { try await look("book-pages--editor") }
    @MainActor func testJournal() async throws { try await look("journal--default") }
    @MainActor func testShareSettings() async throws { try await look("share-settings--default") }

    /// 手机设成深色：App 照样是浅色（页面、面板、系统的日期选择器）。
    @MainActor
    func testStaysLightWhenThePhoneIsDark() async throws {
        let before = XCUIDevice.shared.appearance
        XCUIDevice.shared.appearance = .dark
        defer { XCUIDevice.shared.appearance = before }
        try await launch()
        waitFor(text("示例之旅"))
        XCTAssertGreaterThan(brightness(), 0.8, "我的旅书")
        waitFor(element("home.newBook")).tap()
        waitFor(element("newBook.submit"))
        XCTAssertGreaterThan(brightness(), 0.8, "面板")
        element("date.出发.empty").tap()
        waitFor(element("date.出发")).tap()
        waitFor(app.buttons.matching(NSPredicate(format: "label CONTAINS %@ OR label CONTAINS %@",
                                                 "12月19日", "December 19")).firstMatch)
        XCTAssertGreaterThan(brightness(), 0.7, "系统的日历")
    }

    /// 屏幕中间那一块的平均亮度（0 黑，1 白）。
    @MainActor
    private func brightness() -> Double {
        Thread.sleep(forTimeInterval: 0.6)
        guard let image = XCUIScreen.main.screenshot().image.cgImage else { return 0 }
        var pixel = [UInt8](repeating: 0, count: 4)
        let middle = CGRect(x: 0, y: image.height / 4, width: image.width, height: image.height / 2)
        guard let crop = image.cropping(to: middle),
              let context = CGContext(data: &pixel, width: 1, height: 1, bitsPerComponent: 8, bytesPerRow: 4,
                                      space: CGColorSpaceCreateDeviceRGB(),
                                      bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue) else { return 0 }
        context.interpolationQuality = .medium
        context.draw(crop, in: CGRect(x: 0, y: 0, width: 1, height: 1))
        return Double(Int(pixel[0]) + Int(pixel[1]) + Int(pixel[2])) / 3 / 255
    }
}

/// 系统的无障碍检查（Xcode 的 Accessibility Inspector 同一套），平常大小的字。
final class AccessibilityAuditUITests: AccessibilityPages {
    /// 不算问题的：什么页面、什么问题、为什么。只按这里写的放过，别的都要改。
    @MainActor
    private func accepted(_ issue: XCUIAccessibilityAuditIssue) -> Bool {
        false
    }

    @MainActor
    private func audit(_ names: [String]) async throws {
        continueAfterFailure = true
        var found: [String] = []
        for name in names {
            let page = try XCTUnwrap(Self.pages.first { $0.name == name })
            try await open(page, largest: false)
            try await Task.sleep(for: .seconds(1)) // 淡入停下来再查对比度
            try app.performAccessibilityAudit { issue in
                if !self.accepted(issue) {
                    let e = issue.element
                    found.append("\(name) | \(issue.compactDescription) | \(e?.elementType.rawValue ?? 0) "
                        + "「\(e?.label ?? "")」 id=\(e?.identifier ?? "") \(e?.frame ?? .zero)")
                }
                return true
            }
        }
        let report = XCTAttachment(string: found.joined(separator: "\n"))
        report.name = "audit"
        report.lifetime = .keepAlways
        add(report)
        for line in found { print("AUDIT \(line)") }
        XCTAssertEqual(found.count, 0, found.joined(separator: "\n"))
    }

    @MainActor func testOutsideTheBook() async throws {
        try await audit(["login--default", "home--default", "new-book--default", "connect-ai--default",
                         "connect-ai--scope-sheet", "join--logged-out"])
    }

    @MainActor func testReading() async throws {
        try await audit(["today--before", "today--on-the-road", "itinerary--day1", "itinerary--day4-candidates",
                         "item--stay", "item--candidates", "route--day1", "bookings--default"])
    }

    @MainActor func testLedger() async throws {
        try await audit(["ledger--default", "ledger--add-expense", "tax-refunds--default"])
    }

    @MainActor func testAlbumAndInbox() async throws {
        try await audit(["album--by-day", "album--viewer", "inbox--default", "inbox--open"])
    }

    @MainActor func testEditing() async throws {
        try await audit(["item-editor--new", "day-editor--default", "booking-editor--default"])
    }

    @MainActor func testActivityHistorySettings() async throws {
        try await audit(["activity--default", "history--default", "settings--default"])
    }

    @MainActor func testBook() async throws {
        try await audit(["reader--default", "reader--export-sheet", "book-pages--default", "book-pages--editor",
                         "journal--default", "share-settings--default"])
    }
}
