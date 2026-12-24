import CoreText
import XCTest

/// 一段字在给它的那一块里放不放得下。UI 测试看不到「…」，只看得到整段文字和它占的框：
/// 照设计的字号（ui.md §4，TPTextStyle）在这个字号大小下的行高，先认出框里是几行，再排一遍这段字，看要几行。
enum TextFit {
    /// 字号、行高、按哪个系统样式缩放。和 `Theme/TPFont.swift` 一样（界面测试看不到 App 里的类型）。
    static let styles: [(size: CGFloat, line: CGFloat, scaledAs: UIFont.TextStyle)] = [
        (36, 42, .largeTitle), (24, 32, .title2), (17, 24, .headline), (16, 21, .body), (20, 28, .title3), (15, 21, .body),
        (14, 21, .subheadline), (13, 19, .footnote), (12, 17, .caption1), (11, 14, .caption2),
    ]

    /// 阅读页的标题是宋体（`Theme/TPReaderFont.swift`）：一行高是字号的 1.4 倍，比苹方高。测试进程里没有这个字体，
    /// 高度按倍数算；宽度用西文衬线体排，数字和「·」补到宋体的宽（量过：0.469、1 个字号；汉字和空格两种字体一样）。
    static let songti: [(size: CGFloat, line: CGFloat, scaledAs: UIFont.TextStyle)] = [
        (36, 42, .largeTitle), (24, 32, .title2), (22, 32, .title2), (20, 32, .title3), (19, 28, .title3),
        (18, 32.4, .body), (18, 28, .body), (17, 24, .body),
    ]

    enum Answer: Equatable { case fits, cut, unknown }

    /// 框里画的就是这段名字吗？几段字合在一起念的、整个按钮的框、只念给读屏听的写全的日期（「2026年12月10日 周四」，
    /// 屏幕上是「12/10」），名字和框对不上，不能量。
    @MainActor
    static func isDrawnText(_ e: any XCUIElementSnapshot, in parent: (any XCUIElementSnapshot)?) -> Bool {
        e.elementType == .staticText && !e.children.contains { $0.elementType == .staticText }
            && !(parent?.elementType == .button && parent?.frame == e.frame)
            && e.label.range(of: #"\d{4}年\d+月\d+日"#, options: .regularExpression) == nil
    }

    /// `unknown`：框的高度不是任何一种字号的整数行（不是设计里的字，或者外面又包了东西）。
    static func check(_ text: String, in box: CGSize, at category: UIContentSizeCategory, reader: Bool = false) -> Answer {
        let traits = UITraitCollection(preferredContentSizeCategory: category)
        var answer = Answer.unknown
        for (style, serif) in styles.map({ ($0, false) }) + (reader ? songti.map { ($0, true) } : []) {
            let metrics = UIFontMetrics(forTextStyle: style.scaledAs)
            let size = metrics.scaledValue(for: style.size, compatibleWith: traits)
            let font = serif ? UIFont(name: "TimesNewRomanPS-BoldMT", size: size) ?? .systemFont(ofSize: size) : .systemFont(ofSize: size)
            let one = serif ? size * 1.4 : font.lineHeight
            let gap = max(0, metrics.scaledValue(for: style.line, compatibleWith: traits) - one)
            // 一半高的面板会整个缩小一点（374/390）。
            for shrink in [1, 374.0 / 390] {
                let height = box.height / shrink
                let shown = max(1, ((height + gap) / (one + gap)).rounded())
                guard abs(shown * one + (shown - 1) * gap - height) <= 0.7 + 0.34 * (shown - 1) else { continue }
                // 今天页的大标题字距收紧 0.36（TodayParts），别的字没有。
                let kern: CGFloat? = style.size == 36 && !serif ? -0.36 : nil
                if lines(text, font: font, kern: kern, songti: serif, width: box.width / shrink + 1) <= Int(shown) { return .fits }
                answer = .cut
            }
        }
        return answer
    }

    /// iOS 27 起，能长按选中的字（`selectableText`）系统报的框四周各大 16。
    static var selectableIsEnlarged: Bool {
        if #available(iOS 27, *) { true } else { false }
    }

    /// 字实际占的框。原框不空、扣完是空的：系统报的已经不是放大过的框，这段字没法量，回答 nil。用的地方要当成检查失败，
    /// 不能跳过。
    static func textFrame(_ frame: CGRect, identifier: String, enlarged: Bool = selectableIsEnlarged) -> CGRect? {
        guard enlarged, identifier == "selectable", !frame.isEmpty else { return frame }
        let inner = frame.insetBy(dx: 16, dy: 16)
        return inner.isEmpty ? nil : inner
    }

    /// 按常规粗细排：中文粗细一样宽，数字和字母粗的宽一点，所以刚好差一点的可能漏掉，说「放不下」是可靠的。
    private static func lines(_ text: String, font: UIFont, kern: CGFloat?, songti: Bool, width: CGFloat) -> Int {
        // 没有收紧的不写 kern：写成 0 会关掉字体自己的字距和标点挤压。
        var look: [NSAttributedString.Key: Any] = [.font: font]
        if let kern { look[.kern] = kern }
        return text.components(separatedBy: .newlines).reduce(0) { n, line in
            let run = NSMutableAttributedString(string: line, attributes: look)
            if songti {
                for (i, c) in line.utf16.enumerated() {
                    let wider: CGFloat = (48...57).contains(c) ? 0.469 - 0.5 : c == 0xB7 ? 1 - 0.333 : 0
                    if wider != 0 { run.addAttribute(.kern, value: wider * font.pointSize, range: NSRange(location: i, length: 1)) }
                }
            }
            let setter = CTTypesetterCreateWithAttributedString(run)
            var start = 0, count = 0
            let end = (line as NSString).length
            while start < end {
                start += max(1, CTTypesetterSuggestLineBreak(setter, start, width))
                count += 1
            }
            return n + max(1, count)
        }
    }
}

extension XCUIElementSnapshot {
    /// 字实际占的框；nil 是扣没了（`TextFit.textFrame`）。
    @MainActor var textFrame: CGRect? { TextFit.textFrame(frame, identifier: identifier) }
}

/// 从截图里量一块字和底的对比度。
enum Contrast {
    /// 底是最多的颜色，字是离底最远、又占得到四百分之一的颜色。底不到四成（字压在图上、量错了地方）时量不出：nil。
    static func measure(_ image: CGImage, _ frame: CGRect, screen: CGFloat) -> Double? {
        let scale = CGFloat(image.width) / screen
        let rect = CGRect(x: frame.minX * scale, y: frame.minY * scale, width: frame.width * scale, height: frame.height * scale)
        guard CGRect(x: 0, y: 0, width: image.width, height: image.height).insetBy(dx: -1, dy: -1).contains(rect),
              let crop = image.cropping(to: rect), let space = CGColorSpace(name: CGColorSpace.sRGB) else { return nil }
        let count = crop.width * crop.height
        var pixels = [UInt8](repeating: 0, count: count * 4)
        guard count > 0,
              let context = CGContext(data: &pixels, width: crop.width, height: crop.height, bitsPerComponent: 8,
                                      bytesPerRow: crop.width * 4, space: space,
                                      bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue) else { return nil }
        context.draw(crop, in: CGRect(x: 0, y: 0, width: crop.width, height: crop.height))
        var seen: [UInt32: Int] = [:]
        for i in 0..<count {
            seen[UInt32(pixels[i * 4]) << 16 | UInt32(pixels[i * 4 + 1]) << 8 | UInt32(pixels[i * 4 + 2]), default: 0] += 1
        }
        guard let ground = seen.max(by: { $0.value < $1.value })?.key,
              seen.reduce(0, { $0 + (near($1.key, ground) ? $1.value : 0) }) * 10 >= count * 4 else { return nil }
        var left = max(8, count / 400)
        for (ratio, n) in seen.map({ (ratio($0.key, ground), $0.value) }).sorted(by: { $0.0 > $1.0 }) {
            left -= n
            if left <= 0 { return ratio }
        }
        return nil
    }

    private static func near(_ a: UInt32, _ b: UInt32) -> Bool {
        [16, 8, 0].allSatisfy { abs(Int(a >> $0 & 255) - Int(b >> $0 & 255)) <= 6 }
    }

    static func ratio(_ a: UInt32, _ b: UInt32) -> Double {
        func light(_ c: UInt32) -> Double {
            let parts = [c >> 16 & 255, c >> 8 & 255, c & 255].map { v -> Double in
                let v = Double(v) / 255
                return v <= 0.03928 ? v / 12.92 : pow((v + 0.055) / 1.055, 2.4)
            }
            return 0.2126 * parts[0] + 0.7152 * parts[1] + 0.0722 * parts[2]
        }
        return (max(light(a), light(b)) + 0.05) / (min(light(a), light(b)) + 0.05)
    }
}

/// 这一屏上盖着内容的东西：系统的导航栏、标签栏（半透明，后面的字正在淡出），键盘，面板底部的按钮那一条。
struct Covers {
    let top: CGFloat
    let bottom: CGFloat
    let others: [CGRect]
    /// 浮在内容上面的：面板底部的按钮、账本右下的「记一笔」、路上的「拍一张 · 记一笔」。
    static let floating = ["sheet.footer", "ledger.add", "today.actions"]
    /// 栏的下边缘还有一小段在淡出。刚打开、没滚过的一屏没有这一段。
    private let fading: CGFloat

    @MainActor
    init(_ app: XCUIApplication, atTop: Bool = false) {
        fading = atTop ? 0 : 16
        let screen = app.frame
        // 面板打开时，后面那一页的栏还在，但是点不到，也盖不住面板。
        let navs = app.navigationBars.allElementsBoundByIndex.filter { $0.exists && $0.isHittable }
        // 刚打开、没滚过的一屏，页面自己的内容不会放在栏后面。
        // 面板的标题行是自己画的（`SheetContainer`），不是系统的栏：认右边的「关闭面板」，下面还有 4 点边距。
        let close = app.buttons["关闭面板"].firstMatch
        let sheet = close.exists && close.isHittable ? [close.frame.maxY + 4] : []
        top = atTop ? 0 : (navs.map { $0.frame.maxY } + sheet).max() ?? 60
        let tab = app.tabBars.firstMatch
        bottom = tab.exists && tab.buttons.firstMatch.isHittable ? tab.frame.minY - 8 : screen.maxY
        let floating = Self.floating.map { app.descendants(matching: .any)[$0].firstMatch }
            + [app.buttons.matching(NSPredicate(format: "label == '记一笔'")).firstMatch] // 名字被标签页的盖掉了
        others = (floating + [app.keyboards.firstMatch]).filter { $0.exists }.map { $0.frame }.filter { !$0.isEmpty }
    }

    func hide(_ f: CGRect) -> Bool {
        f.minY < top + fading || f.maxY > bottom || others.contains { $0.intersects(f) }
    }
}

/// `TextFit` 和 `Contrast` 自己对不对：已知放得下、放不下、够、不够的几种。不启动 App。
final class AccessibilityChecksTests: XCTestCase {
    private let large = UIContentSizeCategory.large
    private let largest = UIContentSizeCategory.accessibilityExtraExtraExtraLarge

    /// 系统检查说「截断了」、截图上看是全的那几处，框是在真的页面上记下的。
    /// 全角括号在 iOS 27 上挤成半个字宽，26.5 上不挤：同一段字两个系统的框不一样宽，各用各的。
    @MainActor
    func testTextThatIsWhole() {
        let seen: [(String, CGFloat, CGFloat)] = [
            ("小禾的 AI（Claude） · 12/1 00:00 · 经 AI", 211, 14.33),
            ("DSC_0420.DNG", 90.67, 14.33), ("所有日子", 63.67, 19.33),
            ("例如：雾川一日", 80.23, 13.75), ("导出的文件只有你能看到的内容，别人的个人花费不会在里面。", 309.43, 33.24),
        ]
        let brackets: [(String, CGFloat, CGFloat)] = if #available(iOS 27, *) {
            [("含税 JP¥22,000（税率 10%）", 170, 15.67), ("阿树（你）", 64.67, 18)]
        } else {
            [("含税 JP¥22,000（税率 10%）", 180.33, 15.67)]
        }
        for (text, width, height) in seen + brackets {
            XCTAssertEqual(TextFit.check(text, in: CGSize(width: width, height: height), at: large), .fits, text)
        }
    }

    @MainActor
    func testTextThatIsCut() {
        XCTAssertEqual(TextFit.check("含税 JP¥22,000（税率 10%）", in: CGSize(width: 111, height: 15.67), at: large), .cut)
        let body = UIFontMetrics(forTextStyle: .body)
            .scaledFont(for: .systemFont(ofSize: 15), compatibleWith: UITraitCollection(preferredContentSizeCategory: largest))
        XCTAssertEqual(TextFit.check("最后一晚住哪还没定下选哪个", in: CGSize(width: 330, height: body.lineHeight), at: largest), .cut)
        XCTAssertEqual(TextFit.check("最后一晚", in: CGSize(width: 330, height: body.lineHeight), at: largest), .fits)
        // 今天页的大标题，截图上是全的；窄掉一个字就不是。
        XCTAssertEqual(TextFit.check("今天在雾川", in: CGSize(width: 287.67, height: 73.33), at: largest), .fits)
        XCTAssertEqual(TextFit.check("今天在雾川", in: CGSize(width: 230, height: 73.33), at: largest), .cut)
        // 备选卡片上真的只剩「…」过的两行。
        XCTAssertEqual(TextFit.check("离车站近，第二天赶车方便。", in: CGSize(width: 215.33, height: 45), at: largest), .cut)
        XCTAssertEqual(TextFit.check("JP¥8,000–9,500 每人", in: CGSize(width: 240, height: 45), at: largest), .cut)
        XCTAssertEqual(TextFit.check("最后一晚", in: CGSize(width: 330, height: 8), at: large), .unknown)
    }

    /// 系统哪天不再放大能长按选中的字：矮的框扣完是空的，要说量不了，不能当成放得下。
    @MainActor
    func testAFrameThatIsUsedUpIsNotMeasured() {
        let plain = CGRect(x: 20, y: 100, width: 120, height: 21)
        let enlarged = plain.insetBy(dx: -16, dy: -16)
        XCTAssertEqual(TextFit.textFrame(enlarged, identifier: "selectable", enlarged: true), plain)
        XCTAssertNil(TextFit.textFrame(plain, identifier: "selectable", enlarged: true), "扣完是空的")
        XCTAssertNil(TextFit.textFrame(CGRect(x: 0, y: 0, width: 32, height: 90), identifier: "selectable", enlarged: true), "正好扣完")
        XCTAssertEqual(TextFit.textFrame(.zero, identifier: "selectable", enlarged: true), .zero, "原来就是空的不算")
        XCTAssertEqual(TextFit.textFrame(plain, identifier: "", enlarged: true), plain)
    }

    /// CI 在 iOS 26.5 上记下的、没有放大过的框（run 51229742854）：那里原样用。系统要是在认为会放大的版本上报出这样的框，
    /// 就是量不了。
    @MainActor
    func testFramesSeenOnIOS26AreUsedAsTheyAre() {
        let seen: [(String, CGFloat, CGFloat)] = [
            ("雾川市河畔町 2-8", 118.33, 18), ("星原湖北岸 3 号", 92.67, 15.67), ("星原站前通 8 号", 93, 15.67),
            ("确认号 SAMPLE-0001", 132.33, 15.67), ("出站后走东口", 89.33, 18), ("前台在二楼，到了按铃。", 164, 18),
            ("小店只有 12 个座位", 128, 18), ("晚上 22:00 以后大门要用房卡开。", 227, 18),
            ("老街比想的安静。记得明早早点出门。", 253.33, 18),
        ]
        for (text, width, height) in seen {
            let frame = CGRect(x: 20, y: 100, width: width, height: height)
            XCTAssertEqual(TextFit.textFrame(frame, identifier: "selectable", enlarged: false), frame, text)
            XCTAssertEqual(TextFit.check(text, in: frame.size, at: large), .fits, text)
            XCTAssertNil(TextFit.textFrame(frame, identifier: "selectable", enlarged: true), text)
        }
    }

    /// 阅读页的宋体标题（CI 上记下的框，截图上是全的）；窄掉一个字就不是。别的页面不按宋体认。
    @MainActor
    func testReaderHeadings() {
        XCTAssertEqual(TextFit.check("总览", in: CGSize(width: 104, height: 73), at: largest, reader: true), .fits)
        XCTAssertEqual(TextFit.check("总览", in: CGSize(width: 60, height: 73), at: largest, reader: true), .cut)
        let day = CGSize(width: 168.33, height: 79.33)
        XCTAssertEqual(TextFit.check("第 1 天", in: day, at: largest, reader: true), .fits)
        XCTAssertEqual(TextFit.check("第 12 天", in: day, at: largest, reader: true), .cut)
        XCTAssertNotEqual(TextFit.check("总览", in: CGSize(width: 104, height: 73), at: largest), .fits)
    }

    @MainActor
    func testContrastIsMeasuredOnlyWhereTextSitsOnAPlainGround() throws {
        func picture(_ ink: UIColor, striped: Bool = false) throws -> CGImage {
            let format = UIGraphicsImageRendererFormat()
            format.scale = 1
            return try XCTUnwrap(UIGraphicsImageRenderer(size: CGSize(width: 100, height: 40), format: format).image { c in
                UIColor.white.setFill()
                c.fill(CGRect(x: 0, y: 0, width: 100, height: 40))
                if striped {
                    for x in 0..<100 {
                        UIColor(white: CGFloat(x) / 100, alpha: 1).setFill()
                        c.fill(CGRect(x: x, y: 0, width: 1, height: 40))
                    }
                }
                ink.setFill()
                c.fill(CGRect(x: 10, y: 10, width: 40, height: 4))
            }.cgImage)
        }
        let all = CGRect(x: 0, y: 0, width: 100, height: 40)
        XCTAssertEqual(try XCTUnwrap(Contrast.measure(try picture(.black), all, screen: 100)), 21, accuracy: 0.1)
        XCTAssertLessThan(try XCTUnwrap(Contrast.measure(try picture(UIColor(white: 0.7, alpha: 1)), all, screen: 100)), 4.5)
        XCTAssertNil(Contrast.measure(try picture(.black, striped: true), all, screen: 100), "字压在图上")
        XCTAssertNil(Contrast.measure(try picture(.black), all.offsetBy(dx: 0, dy: 30), screen: 100), "有一半在截图外面")
    }
}
