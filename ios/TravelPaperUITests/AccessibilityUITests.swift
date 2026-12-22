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
             then: { t in press(t, t.button("改这一天")); t.waitFor(t.element("dayEditor.city")) }),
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
        Page(name: "reader--export-sheet", link: inBook("/book"), ready: { $0.element("reader.title") },
             then: { t in press(t, t.element("reader.export")); t.waitFor(t.element("export.markdown")) }),
        Page(name: "book-pages--default", link: inBook("/book/pages"), screens: 4, ready: { $0.element("pages.title.留意") }),
        Page(name: "book-pages--editor", link: inBook("/book/pages"), ready: { $0.element("pages.title.留意") },
             then: { t in press(t, t.button("改「留意」")); t.waitFor(t.element("page.title")) }),
        Page(name: "page-editor--new", link: inBook("/book/pages"), ready: { $0.element("pages.title.留意") },
             then: { t in press(t, t.element("pages.add")); t.waitFor(t.element("page.title")) }),
        Page(name: "journal--default", link: inBook("/book/journal/\(day1)"), screens: 4,
             ready: { $0.element("journal.text") }),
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

    nonisolated static let largest = UIContentSizeCategory.accessibilityExtraExtraExtraLarge

    /// 往下一屏。键盘开着：在键盘上面那一块里拖（从屏幕中间滑会滑在键盘上，页面不动）。
    @MainActor
    func scrollOn() {
        if app.keyboards.count > 0 {
            app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.45))
                .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.12)))
        } else {
            app.swipeUp(velocity: .slow)
        }
    }

    /// 骨架都换成内容了（骨架的读屏名字是「正在加载」）。
    @MainActor
    func waitForContent() {
        let loading = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS '正在加载'")).firstMatch
        _ = loading.waitForNonExistence(timeout: Self.timeout)
    }
}

final class AccessibilityUITests: AccessibilityPages {
    /// 存成 @1x（390 点宽）的 JPEG：只看排版，不和参考图比，一百多张在仓库里小一些。
    @MainActor
    private func save(_ name: String) {
        Thread.sleep(forTimeInterval: 0.6) // 等滚动条淡出、图片淡入
        let image = XCUIScreen.main.screenshot().image
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        format.opaque = true
        let small = UIGraphicsImageRenderer(size: image.size, format: format).jpegData(withCompressionQuality: 0.7) { _ in
            image.draw(in: CGRect(origin: .zero, size: image.size))
        }
        let dir = Self.screenshots.appending(path: "accessibility")
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        try? small.write(to: dir.appending(path: "\(name).jpg"))
    }

    /// 屏幕上的字：被挤成一个字一行的、伸出屏幕的、放不下只剩「…」的。
    @MainActor
    private func crushed() throws -> [String] {
        let screen = app.windows.firstMatch.frame
        var bad: [String] = []
        // 横着滑的那一块里可以伸出屏幕：日期条、表格，和页面的滚动里面再套着的滚动（备选、类别，都是横的）。
        func walk(_ e: any XCUIElementSnapshot, in parent: (any XCUIElementSnapshot)?, sideways: Bool, inScroll: Bool) {
            let scroll = e.elementType == .scrollView
            let sideways = sideways || ["itinerary.dateStrip", "reader.table"].contains(e.identifier) || (scroll && inScroll)
            if e.elementType == .staticText, e.label.count >= 4, e.frame.width > 0, e.frame.height > 0,
               e.frame.maxY > 0, e.frame.minY < screen.maxY {
                // 最大的字，正文一个字约 48 点宽：窄过两个字、又高过四行，就是一个字一行了。
                if e.frame.width < 96, e.frame.height > e.frame.width * 3 { bad.append("一个字一行：\(e.label) \(e.frame)") }
                if e.identifier != "excerpt", TextFit.isDrawnText(e, in: parent),
                   TextFit.check(e.label, in: e.frame.size, at: Self.largest) == .cut { bad.append("放不下：\(e.label) \(e.frame)") }
                if !sideways, e.frame.minX < screen.minX - 1 || e.frame.maxX > screen.maxX + 1 {
                    bad.append("伸出屏幕：\(e.label) \(e.frame)")
                }
            }
            for child in e.children { walk(child, in: e, sideways: sideways, inScroll: inScroll || scroll) }
        }
        walk(try app.snapshot(), in: nil, sideways: false, inScroll: false)
        return bad
    }

    @MainActor
    private func look(_ name: String) async throws {
        let page = try XCTUnwrap(Self.pages.first { $0.name == name })
        continueAfterFailure = true
        try await open(page, largest: true)
        var last: Data?
        var bad: [String] = []
        for n in 1...page.screens {
            if n > 1 {
                scrollOn()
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
    /// 展开配图那几行：最大的字也放得下，按钮都在。
    @MainActor
    func testPhotoControls() async throws {
        try await open(try XCTUnwrap(Self.pages.first { $0.name == "itinerary--day1" }), largest: true)
        Self.press(self, element("photos.fold"))
        waitFor(element("photos.remove.1"))
        scrollOn()
        try await Task.sleep(for: .milliseconds(800))
        save("itinerary--photos-open")
        XCTAssertEqual(try crushed(), [])
    }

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

    /// 没有预览的格子（格式、文件名、一句说明）在前几屏的下面：滚到它，字比平常的大，也没有截断。
    @MainActor
    func testAlbumTilesWithoutAPreview() async throws {
        try await open(try XCTUnwrap(Self.pages.first { $0.name == "album--by-day" }), largest: true)
        continueAfterFailure = true
        for (word, shot) in [("没有预览", "album--tile-no-preview"), ("预览生成中", "album--tile-pending")] {
            let line = app.staticTexts[word].firstMatch
            for _ in 0..<20 where !(line.exists && line.frame.maxY < app.frame.maxY - 120 && line.frame.minY > 120) { scrollOn() }
            XCTAssertTrue(line.exists, word)
            XCTAssertGreaterThan(line.frame.height, 14.33 * 1.25, "\(word) 没有跟着放大")
            XCTAssertEqual(try crushed(), [], word)
            save(shot)
        }
    }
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

    @MainActor func testPageEditor() async throws { try await look("page-editor--new") }

    /// 系统的检查说能选中的字「太小，不好点」。它们不是按钮：点一下页面不变，长按才出来「拷贝」。
    /// 地址、确认号、阅读页的备注各试一处。
    @MainActor
    func testSelectableTextIsNotTappable() async throws {
        for (name, label) in [("item--stay", "雾川市河畔町 2-8"), ("today--on-the-road", "确认号 SAMPLE-0001"),
                              ("reader--default", "出站后走东口")] {
            try await open(try XCTUnwrap(Self.pages.first { $0.name == name }), largest: false)
            let text = app.staticTexts.matching(NSPredicate(format: "identifier == 'selectable' AND label == %@", label)).firstMatch
            scroll(to: text, 14)
            func shown() throws -> [String] {
                var out: [String] = []
                func walk(_ e: any XCUIElementSnapshot) {
                    if [.staticText, .button, .navigationBar, .sheet, .alert].contains(e.elementType) { out.append("\(e.label) \(e.frame)") }
                    for child in e.children { walk(child) }
                }
                walk(try app.snapshot())
                return out
            }
            try await Task.sleep(for: .seconds(1))
            let before = try shown()
            let middle = text.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
            middle.tap()
            try await Task.sleep(for: .seconds(1))
            XCTAssertEqual(try shown(), before, "点了\(label)，页面变了")
            middle.press(forDuration: 1.2)
            let copy = app.descendants(matching: .any).matching(NSPredicate(format: "label IN {'拷贝', 'Copy', '复制'}")).firstMatch
            XCTAssertTrue(copy.waitForExistence(timeout: Self.timeout), "长按\(label)没有出来「拷贝」")
        }
    }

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

/// 系统的无障碍检查（Xcode 的 Accessibility Inspector 同一套），平常大小的字。每一条都要有结论：
/// 不算问题的要当场量过（`judge`），量不出的算问题；放过的也写进日志（`AUDIT 放过`），带着理由。
final class AccessibilityAuditUITests: AccessibilityPages {
    private enum Verdict {
        /// 不是问题，为什么。
        case fine(String)
        case problem
        /// 盖住了，这一屏看不清：要在露出来的时候查过才算（`owed`）。
        case covered
        /// 说的是「字再大时会怎样」：用最大的字打开这一页，找到同一段字再看。
        case atLargest
    }

    /// 真的是导航栏里的东西。只比位置不行：滚到半透明的栏后面的内容，位置也在栏里。
    @MainActor
    private func inBar(_ e: any XCUIElementSnapshot) -> Bool {
        func has(_ s: any XCUIElementSnapshot) -> Bool {
            (s.elementType == e.elementType && s.label == e.label && s.frame == e.frame) || s.children.contains { has($0) }
        }
        return app.navigationBars.allElementsBoundByIndex.contains { bar in
            bar.isHittable && ((try? bar.snapshot()).map { has($0) } ?? false)
        }
    }

    /// 系统说这一屏有字对比度不够，但没说是哪一处：露出来的字全部量一遍，都够才放过。
    @MainActor
    private func allTextMeasures(_ covers: Covers) -> Bool {
        guard let page = try? app.snapshot(), let shot = XCUIScreen.main.screenshot().image.cgImage else { return false }
        let screen = app.frame
        var ok = true, count = 0
        func walk(_ e: any XCUIElementSnapshot) {
            // 不能点的按钮不要求对比度（WCAG 1.4.3）。
            if e.elementType == .button, !e.isEnabled { return }
            let leaf = e.elementType == .staticText || (e.elementType == .button && e.children.isEmpty)
            if leaf, !e.label.isEmpty, !e.frame.isEmpty, screen.contains(e.frame), !covers.hide(e.frame) {
                count += 1
                let ratio = Contrast.measure(shot, e.frame, screen: screen.width)
                if (ratio ?? 0) < 4.5 {
                    ok = false
                    print("AUDIT 对比度不够或量不出（\(ratio.map { String(format: "%.1f", $0) } ?? "量不出")）「\(e.label)」 \(e.frame)")
                }
            }
            for child in e.children { walk(child) }
        }
        walk(page)
        return ok && count > 0
    }

    @MainActor
    private func judge(_ finding: Finding, covers: Covers, noElement: inout Int) -> Verdict {
        let issue = finding.issue
        guard let e = finding.seen else {
            // 没有说是哪一处。输入框上面的名字由输入框自己带着（TPField），检查说这段字读不到：每个输入框一条，
            // 另加状态栏那一条；多出来的算问题。
            if issue.auditType == .elementDetection, noElement > 0 {
                noElement -= 1
                return .fine("输入框的名字由输入框念")
            }
            if issue.auditType == .contrast, !finding.vanished, allTextMeasures(covers) { return .fine("这一屏的字全部量过，都够") }
            return .problem
        }
        switch issue.auditType {
        case .contrast: return contrast(finding, e, covers)
        case .hitRegion:
            // 点一下没有反应、只能长按选中的字（`selectableText`；`testSelectableTextIsNotTappable`）。
            return e.identifier == "selectable" ? .fine("不是按钮，只能长按选中") : .problem
        case .textClipped:
            if e.identifier == "excerpt" { return .fine("只露个头，全文点开看") }
            // 系统说的是「字再大时可能放不下」；现在就放不下的更是问题。
            return TextFit.check(e.label, in: e.frame.size, at: .large) == .cut ? .problem : .atLargest
        case .dynamicType:
            // 系统导航栏里的按钮：系统自己不放大，长按有大字的提示。
            return e.elementType == .button && inBar(e) ? .fine("系统导航栏的按钮") : .atLargest
        case .sufficientElementDescription: return described(e) ? .fine("文件名或金额，旁边有话") : .problem
        default: return .problem
        }
    }

    @MainActor
    private func contrast(_ finding: Finding, _ e: any XCUIElementSnapshot, _ covers: Covers) -> Verdict {
        if e.elementType == .button, !e.isEnabled { return .fine("不能点的按钮") }
        let frame = e.frame
        let inBar = inBar(e)
        if !inBar, covers.hide(frame) { return .covered }
        // 记一笔里没选中的人，头像淡到 0.4（和网页一样）：里面那一个字是装饰，全名写在同一个按钮里，另外量。
        if e.label.count == 1, app.buttons.matching(NSPredicate(
            format: "identifier BEGINSWITH 'expense.payer.' OR identifier BEGINSWITH 'expense.sharer.'"))
            .allElementsBoundByIndex.contains(where: { $0.frame.contains(frame) }) { return .fine("头像里的字，名字在下面") }
        // 系统的检查把玻璃上的、细笔画的字算低了：从截图里量。检查时字放大过，页面会挪：截图前后位置一样才算数。
        for _ in 0..<3 {
            guard let before = finding.frameNow else { return .problem }
            let shot = XCUIScreen.main.screenshot().image.cgImage
            guard finding.frameNow == before else { continue }
            if !inBar, covers.hide(before) { return .covered }
            guard let shot, let ratio = Contrast.measure(shot, before, screen: app.frame.width) else { return .problem }
            return ratio >= 4.5 ? .fine(String(format: "量出来 %.1f", ratio)) : .problem
        }
        return .problem
    }

    /// 检查把带文件名、金额的名字当成不是话。文件名是人自己的（照片没有别的名字）；按钮除了它还要说清是干什么的。
    @MainActor
    private func described(_ e: any XCUIElementSnapshot) -> Bool {
        let label = e.label
        let file = label.range(of: #"(IMG|DSC)_\d+\.[A-Z]+"#, options: .regularExpression) != nil
        let words = label.unicodeScalars.filter { (0x4E00...0x9FFF).contains($0.value) }.count
        if e.elementType == .button { return words >= 2 && (file || label.contains("¥")) }
        return file || (label.contains("¥") && words >= 2)
    }

    private struct Later {
        let line: String
        let label: String
        let height: CGFloat
    }

    /// 检查报的一条，和报的那个元素当时的样子。元素随时会从页面上换掉（懒加载、图片读到了），直接读它的
    /// 名字和位置会让整个测试断掉：先存一份。
    @MainActor
    private struct Finding {
        let issue: XCUIAccessibilityAuditIssue
        let seen: (any XCUIElementSnapshot)?

        init(_ issue: XCUIAccessibilityAuditIssue) {
            self.issue = issue
            seen = try? issue.element?.snapshot()
        }

        /// 报的时候有元素，再去读已经没有了。
        var vanished: Bool { issue.element != nil && seen == nil }
        var frameNow: CGRect? { (try? issue.element?.snapshot())?.frame }
    }

    /// 查一遍。有元素在读它之前就不见了：这一类在同一屏上再查一次（页面这时已经停下来），用新的结果；
    /// 还是不见的照样留着，当问题报。
    @MainActor
    private func findings(_ kinds: XCUIAccessibilityAuditType?) throws -> [Finding] {
        let all = (try kinds.map { try issues(for: $0) } ?? issues()).map { Finding($0) }
        let again = Set(all.filter { $0.vanished }.map { $0.issue.auditType.rawValue })
        guard !again.isEmpty else { return all }
        print("AUDIT 有元素不见了，再查一次：\(again)")
        Thread.sleep(forTimeInterval: 2)
        return all.filter { !again.contains($0.issue.auditType.rawValue) }
            + (try again.sorted().flatMap { try issues(for: .init(rawValue: $0)).map { Finding($0) } })
    }

    @MainActor
    private func describe(_ finding: Finding, _ place: String) -> String {
        let e = finding.seen
        let what = "\(place) | \(finding.issue.compactDescription) | \(e?.elementType.rawValue ?? 0) "
            + "「\(e?.label ?? "")」 id=\(e?.identifier ?? "") \(e?.frame ?? .zero)"
        return e == nil ? "\(what) \(finding.issue.detailedDescription)" : what
    }

    /// 这一屏上露出来的字。
    @MainActor
    private func visible(_ covers: Covers) throws -> Set<String> {
        var labels: Set<String> = []
        let screen = app.frame
        func walk(_ e: any XCUIElementSnapshot) {
            if !e.label.isEmpty, !e.frame.isEmpty, screen.contains(e.frame), !covers.hide(e.frame) { labels.insert(e.label) }
            for child in e.children { walk(child) }
        }
        walk(try app.snapshot())
        return labels
    }

    /// 每一页从上到下一屏一屏查：检查只看屏幕上的，下面的也要查到。每一屏的截图放在 `ios/build/audit/`（不进仓库），
    /// 对着看是哪一处。
    @MainActor
    private func audit(_ names: [String]) async throws {
        continueAfterFailure = true
        var found: [String] = []
        for name in names {
            let page = try XCTUnwrap(Self.pages.first { $0.name == name })
            found += try await audit(page)
        }
        let report = XCTAttachment(string: found.joined(separator: "\n"))
        report.name = "audit"
        report.lifetime = .keepAlways
        add(report)
        for line in found { print("AUDIT \(line)") }
        XCTAssertEqual(found.count, 0, found.joined(separator: "\n"))
    }

    @MainActor
    private func audit(_ page: Page) async throws -> [String] {
        try await open(page, largest: false)
        var found: [String] = [], later: [Later] = []
        /// 盖住时报的，和已经露出来过（所以检查看得清）的字。
        var owed: [String: String] = [:], shown: Set<String> = []
        var last: Data?
        // 规定的几屏之后，还有没露出来过的就再往下看一两屏，只查对比度。
        for n in 1...(page.screens + 2) {
            let extra = n > page.screens
            if extra, owed.isEmpty { break }
            if n > 1 { scrollOn() }
            try await Task.sleep(for: .seconds(1)) // 滚动条和淡入停下来再查对比度
            let shot = XCUIScreen.main.screenshot().pngRepresentation
            if shot == last { break } // 到底了
            last = shot
            let place = "\(page.name)-\(n)"
            keep(shot, place)
            let covers = Covers(app)
            var noElement = app.textFields.count + app.textViews.count + 1
            for finding in try findings(extra ? .contrast : nil) {
                let line = describe(finding, place), label = finding.seen?.label ?? ""
                switch judge(finding, covers: covers, noElement: &noElement) {
                case .fine(let why): print("AUDIT 放过（\(why)） \(line)")
                case .problem: found.append(line)
                case .covered: if !extra { owed[label] = line }
                case .atLargest:
                    later.append(Later(line: line, label: label, height: finding.seen?.frame.height ?? 0))
                }
            }
            shown.formUnion(try visible(covers))
            owed = owed.filter { !shown.contains($0.key) }
        }
        found += owed.values.map { "一直盖着，没查清：\($0)" }
        if !later.isEmpty { found += try await atLargest(page, later) }
        return found.sorted()
    }

    /// 用最大的字再打开这一页，往下找到同一段字：放大了吗，放得下吗。找不到也算问题。
    @MainActor
    private func atLargest(_ page: Page, _ later: [Later]) async throws -> [String] {
        try await open(page, largest: true)
        var boxes: [String: [(size: CGSize, drawn: Bool)]] = [:]
        let wanted = Set(later.map(\.label))
        var last: Data?
        for n in 0..<40 {
            if n > 0 { scrollOn() }
            func walk(_ e: any XCUIElementSnapshot, in parent: (any XCUIElementSnapshot)?) {
                if wanted.contains(e.label), !e.frame.isEmpty {
                    boxes[e.label, default: []].append((e.frame.size, TextFit.isDrawnText(e, in: parent)))
                }
                for child in e.children { walk(child, in: e) }
            }
            walk(try app.snapshot(), in: nil)
            if wanted.allSatisfy({ boxes[$0] != nil }) { break }
            let shot = XCUIScreen.main.screenshot().pngRepresentation
            if shot == last { break }
            last = shot
        }
        return later.compactMap { one in
            guard let found = boxes[one.label] else { return "最大的字时没找到：\(one.line)" }
            let grew = found.contains { $0.size.height >= one.height * 1.25 }
            let cut = found.contains { $0.drawn && TextFit.check(one.label, in: $0.size, at: Self.largest) == .cut }
            if grew, !cut {
                print("AUDIT 放过（最大的字时放大了，也放得下 \(found[0].size)） \(one.line)")
                return nil
            }
            return "\(grew ? "最大的字时放不下" : "没有跟着放大") \(found.map(\.size))：\(one.line)"
        }
    }

    /// 先收齐再逐条判断。机器忙的时候系统的检查会说「没有在时间内做完」（不是页面的问题）：改成一类一类地查，
    /// 每次轻得多，一类也不少；某一类两次都查不完才算失败。
    @MainActor
    private func issues() throws -> [XCUIAccessibilityAuditIssue] {
        do {
            return try issues(for: .all)
        } catch where Self.ranOutOfTime(error) {
            print("AUDIT 没查完，一类一类地查：\(error.localizedDescription)")
            Thread.sleep(forTimeInterval: 10) // 上一次可能还在 App 里没做完，马上再查也会超时。
        }
        let kinds: [XCUIAccessibilityAuditType] = [
            .contrast, .elementDetection, .hitRegion, .sufficientElementDescription, .dynamicType, .textClipped, .trait,
        ]
        return try kinds.flatMap { kind in
            do {
                return try issues(for: kind)
            } catch where Self.ranOutOfTime(error) {
                print("AUDIT 这一类没查完：\(kind.rawValue)")
                Thread.sleep(forTimeInterval: 10)
                return try issues(for: kind)
            }
        }
    }

    @MainActor
    private func issues(for kinds: XCUIAccessibilityAuditType) throws -> [XCUIAccessibilityAuditIssue] {
        var all: [XCUIAccessibilityAuditIssue] = []
        try app.performAccessibilityAudit(for: kinds) { issue in
            all.append(issue)
            return true
        }
        return all
    }

    private static func ranOutOfTime(_ error: any Error) -> Bool {
        let e = error as NSError
        return e.domain == "com.apple.xcode.xctest.accessibilityAudit" && e.code == -56
    }

    private func keep(_ png: Data, _ name: String) {
        let dir = Self.screenshots.deletingLastPathComponent().appending(path: "build/audit")
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        try? png.write(to: dir.appending(path: "\(name).png"))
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
        try await audit(["reader--default", "reader--export-sheet", "book-pages--default", "book-pages--editor", "page-editor--new",
                         "journal--default", "share-settings--default"])
    }
}
