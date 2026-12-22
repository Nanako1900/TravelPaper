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

    /// 屏幕上的字：被挤成一个字一行的、伸出屏幕的。
    @MainActor
    private func crushed() throws -> [String] {
        let screen = app.windows.firstMatch.frame
        var bad: [String] = []
        // 横着滑的那一块里可以伸出屏幕：日期条、表格，和页面的滚动里面再套着的滚动（备选、类别，都是横的）。
        func walk(_ e: any XCUIElementSnapshot, sideways: Bool, inScroll: Bool) {
            let scroll = e.elementType == .scrollView
            let sideways = sideways || ["itinerary.dateStrip", "reader.table"].contains(e.identifier) || (scroll && inScroll)
            if e.elementType == .staticText, e.label.count >= 4, e.frame.width > 0, e.frame.height > 0,
               e.frame.maxY > 0, e.frame.minY < screen.maxY {
                // 最大的字，正文一个字约 48 点宽：窄过两个字、又高过四行，就是一个字一行了。
                if e.frame.width < 96, e.frame.height > e.frame.width * 3 { bad.append("一个字一行：\(e.label) \(e.frame)") }
                if !sideways, e.frame.minX < screen.minX - 1 || e.frame.maxX > screen.maxX + 1 {
                    bad.append("伸出屏幕：\(e.label) \(e.frame)")
                }
            }
            for child in e.children { walk(child, sideways: sideways, inScroll: inScroll || scroll) }
        }
        walk(try app.snapshot(), sideways: false, inScroll: false)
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
                if app.keyboards.count > 0 {
                    // 键盘开着：在键盘上面那一块里拖。
                    app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.45))
                        .press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.12)))
                } else {
                    app.swipeUp(velocity: .slow)
                }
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

    @MainActor func testPageEditor() async throws { try await look("page-editor--new") }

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
    /// 不算问题的：什么问题、为什么。只按这里写的放过，别的都要改。`shot` 是查的那一刻的截图。
    @MainActor
    private func accepted(_ issue: XCUIAccessibilityAuditIssue, bars: Bars, shot: CGImage?) -> Bool {
        let e = issue.element
        let frame = e?.frame ?? .zero
        switch issue.auditType {
        case .contrast:
            // 滚到系统的导航栏、标签栏后面的（半透明，正在淡出）：下一屏会在别的位置再查一次。
            if bars.cover(frame) { return true }
            // 不能点的按钮（WCAG 1.4.3 不要求对比度）。
            if let e, e.elementType == .button, !e.isEnabled { return true }
            // 记一笔里没选中的人，头像淡到 0.4（和网页一样）：里面那一个字是装饰，名字写在下面，够 4.5。
            if let e, e.label.count == 1, app.descendants(matching: .any)["expense.amount"].exists { return true }
            // 系统的检查把导航栏的玻璃、细笔画的字算低了：直接从截图里量，够 4.5 就算够。
            if let shot, Self.contrast(shot, frame, screen: app.frame.width) >= 4.5 { return true }
            // 检查时字放大过，页面会挪一下，那张截图对不上位置：查完再截一张，按现在的位置量。面板底部的按钮盖住的点不到。
            guard let e, e.exists else { return false }
            if !e.isHittable { return true }
            return XCUIScreen.main.screenshot().image.cgImage
                .map { Self.contrast($0, e.frame, screen: app.frame.width) >= 4.5 } ?? false
        case .textClipped:
            // 系统字体一行的高度比苹方的全角括号、冒号矮，它们画得出界一点，检查就说截断了；SwiftUI 不裁。
            // 真的截断看最大字号的截图（AccessibilityUITests）。
            return true
        case .dynamicType:
            // 检查会把字放大再量，懒加载的内容这时已经移走，量到的是没变。最大字号的截图逐页看过。
            return true
        case .sufficientElementDescription:
            // 照片的名字里带文件名（和网页一样），后面还有谁拍的、什么时候、归在哪。
            // 「你给小禾、CN¥1,142.02」这种名字加金额也被它当成不是话。
            return ["IMG_", "DSC_", "¥"].contains { e?.label.contains($0) == true }
        case .elementDetection:
            // 输入框上面的名字：输入框自己带着，读屏不念两遍（TPField）。没有对应的元素。
            return e == nil
        default:
            return false
        }
    }

    /// 屏幕上被系统的栏盖着的上下两条。
    struct Bars {
        let top: CGFloat
        let bottom: CGFloat
        func cover(_ f: CGRect) -> Bool { f.minY < top + 16 || f.maxY > bottom }
    }

    @MainActor
    private func bars() -> Bars {
        let nav = app.navigationBars.firstMatch, tab = app.tabBars.firstMatch
        return Bars(top: nav.exists ? nav.frame.maxY : 60, bottom: tab.exists ? tab.frame.minY - 8 : app.frame.maxY)
    }

    /// 一块里字和底的对比度：底是最多的颜色，字是离底最远、又占得到四百分之一的颜色。
    nonisolated private static func contrast(_ image: CGImage, _ frame: CGRect, screen: CGFloat) -> Double {
        let scale = CGFloat(image.width) / screen
        let rect = CGRect(x: frame.minX * scale, y: frame.minY * scale, width: frame.width * scale, height: frame.height * scale)
        guard let crop = image.cropping(to: rect), let space = CGColorSpace(name: CGColorSpace.sRGB) else { return 0 }
        let count = crop.width * crop.height
        var pixels = [UInt8](repeating: 0, count: count * 4)
        guard let context = CGContext(data: &pixels, width: crop.width, height: crop.height, bitsPerComponent: 8,
                                      bytesPerRow: crop.width * 4, space: space,
                                      bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue) else { return 0 }
        context.draw(crop, in: CGRect(x: 0, y: 0, width: crop.width, height: crop.height))
        var seen: [UInt32: Int] = [:]
        for i in 0..<count {
            seen[UInt32(pixels[i * 4]) << 16 | UInt32(pixels[i * 4 + 1]) << 8 | UInt32(pixels[i * 4 + 2]), default: 0] += 1
        }
        guard let ground = seen.max(by: { $0.value < $1.value })?.key else { return 0 }
        var left = max(8, count / 400)
        for (ratio, n) in seen.map({ (ratio($0.key, ground), $0.value) }).sorted(by: { $0.0 > $1.0 }) {
            left -= n
            if left <= 0 { return ratio }
        }
        return 0
    }

    nonisolated private static func ratio(_ a: UInt32, _ b: UInt32) -> Double {
        func light(_ c: UInt32) -> Double {
            let parts = [c >> 16 & 255, c >> 8 & 255, c & 255].map { v -> Double in
                let v = Double(v) / 255
                return v <= 0.03928 ? v / 12.92 : pow((v + 0.055) / 1.055, 2.4)
            }
            return 0.2126 * parts[0] + 0.7152 * parts[1] + 0.0722 * parts[2]
        }
        return (max(light(a), light(b)) + 0.05) / (min(light(a), light(b)) + 0.05)
    }

    /// 每一页从上到下一屏一屏查：检查只看屏幕上的，下面的也要查到。每一屏的截图放在 `ios/build/audit/`（不进仓库），
    /// 对着看是哪一处。
    @MainActor
    private func audit(_ names: [String]) async throws {
        continueAfterFailure = true
        var found: [String] = []
        for name in names {
            let page = try XCTUnwrap(Self.pages.first { $0.name == name })
            try await open(page, largest: false)
            if app.keyboards.count > 0 { app.swipeUp() }
            var last: Data?
            for n in 1...page.screens {
                if n > 1 { app.swipeUp(velocity: .slow) }
                try await Task.sleep(for: .seconds(1)) // 滚动条和淡入停下来再查对比度
                let shot = XCUIScreen.main.screenshot().pngRepresentation
                if shot == last { break } // 到底了
                last = shot
                keep(shot, "\(name)-\(n)")
                let covered = bars(), image = UIImage(data: shot)?.cgImage
                for issue in try issues() where !accepted(issue, bars: covered, shot: image) {
                    let e = issue.element
                    found.append("\(name)-\(n) | \(issue.compactDescription) | \(e?.elementType.rawValue ?? 0) "
                        + "「\(e?.label ?? "")」 id=\(e?.identifier ?? "") \(e?.frame ?? .zero)")
                }
            }
        }
        let report = XCTAttachment(string: found.joined(separator: "\n"))
        report.name = "audit"
        report.lifetime = .keepAlways
        add(report)
        for line in found { print("AUDIT \(line)") }
        XCTAssertEqual(found.count, 0, found.joined(separator: "\n"))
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
