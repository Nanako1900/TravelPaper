import Foundation
import PDFKit
import SwiftUI
import Testing
import UIKit
@testable import TravelPaper

/// features/book/markdownParse.test.ts
@Suite struct MarkdownParseTests {
    @Test func readsHeadingsListsBoldLinksAndTables() throws {
        let blocks = Markdown.parse(["## 路上", "", "- 一", "- **二**", "", "1. 甲", "2. 乙", "", "| a | b |", "| --- | --- |",
                                     "| 1 | 2 |"].joined(separator: "\n"))
        #expect(blocks == [
            .heading(level: 2, [.text("路上")]),
            .list(ordered: false, start: 1, items: [[.text("一")], [.strong([.text("二")])]]),
            .list(ordered: true, start: 1, items: [[.text("甲")], [.text("乙")]]),
            .table(head: [[.text("a")], [.text("b")]], rows: [[[.text("1")], [.text("2")]]]),
        ])
    }

    @Test func joinsConsecutiveLinesIntoOneParagraphWithLineBreaks() {
        #expect(Markdown.parse("一行\n二行") == [.paragraph([.text("一行"), .lineBreak, .text("二行")])])
    }

    @Test func keepsOnlyHttpLinksOtherSchemesBecomePlainText() throws {
        let good = try #require(URL(string: "https://example.com/a"))
        #expect(Markdown.parseInline("[好](https://example.com/a)") == [.link(good, [.text("好")])])
        #expect(Markdown.parseInline("[坏](javascript:alert(1))") == [.text("坏"), .text(")")])
        #expect(Markdown.parseInline("[数据](data:text/html,x)") == [.text("数据")])
        for scheme in ["tel:110", "file:///etc/hosts", "travelpaper://x", "mailto:a@example.com", "//example.com"] {
            #expect(Markdown.parseInline("[字](\(scheme))") == [.text("字")], "\(scheme)")
        }
    }

    @Test func treatsHTMLAsText() {
        let src = "<script>alert(1)</script> <img src=x onerror=\"alert(2)\">"
        #expect(Markdown.parse(src) == [.paragraph([.text(src)])])
    }

    /// 图片语法也不加载远程图：叹号是字，后面照链接处理（网页同样没有图片语法）。
    @Test func neverLoadsARemoteImage() throws {
        let url = try #require(URL(string: "https://example.com/a.png"))
        #expect(Markdown.parseInline("![图](https://example.com/a.png)") == [.text("!"), .link(url, [.text("图")])])
    }

    @Test func givesAPlainTextPreview() {
        #expect(Markdown.plainText("## 题\n\n- **粗** [链](https://example.com)") == "题 粗 链")
    }

    @Test func dropsAFirstHeadingThatRepeatsThePageTitle() {
        #expect(Markdown.stripLeadingTitle("# 带什么\n\n1. 护照", title: "带什么") == "\n1. 护照")
        #expect(Markdown.stripLeadingTitle("\n## 留意事项\n正文", title: "留意") == "正文")
        #expect(Markdown.stripLeadingTitle("# 下雨\n正文", title: "下雨怎么办？") == "正文")
    }

    @Test func keepsADifferentHeadingANonHeadingAndAnEmptyTitle() {
        #expect(Markdown.stripLeadingTitle("# 路上\n正文", title: "带什么") == "# 路上\n正文")
        #expect(Markdown.stripLeadingTitle("带什么\n# 带什么", title: "带什么") == "带什么\n# 带什么")
        #expect(Markdown.stripLeadingTitle("# 带什么", title: "") == "# 带什么")
    }

    /// 正文最长 64 KB，里面写什么都不能卡住（没有配对的括号和星号是最坏的情况）。
    @Test(.timeLimit(.minutes(1))) func hostileBodiesAreReadInLinearTime() {
        for piece in ["[", "**", "[a](", "| ", "> ", "**a [b]("] {
            let took = ContinuousClock().measure {
                _ = Markdown.parse(String(repeating: piece, count: 65536 / piece.utf8.count))
            }
            // 线性的不到一秒；「[a](」每一处都读到底的时候，本机要十几秒。
            #expect(took < .seconds(10), "\(piece)")
        }
    }

    /// 没有右括号的地址后面，照样认得出下一个链接。
    @Test func aLinkAfterAnUnclosedOneIsStillALink() throws {
        let url = try #require(URL(string: "https://example.org/a"))
        #expect(Markdown.parse("[a](https://x [b](https://example.org/a) [c]() [d](https://example.org/a)") == [.paragraph([
            .text("[a](https://x "), .link(url, [.text("b")]), .text(" [c]() "), .link(url, [.text("d")]),
        ])])
    }
}

/// markdownParse.ts 的其余情况（编辑预览、手记、列表摘要也用同一份解析）。
@Suite struct MarkdownBlocksTests {
    @Test func readsTheSmallSetOfBlocks() {
        let blocks = Markdown.parse("""
        # 大标题
        第一行
        第二行

        > 引用
        - 甲
          接着甲
        - 乙

        3. 丙
        4. 丁

        | 名字 | 时间 |
        | --- | :---: |
        | 雾川 | 10:00 |
        """)
        #expect(blocks == [
            .heading(level: 1, [.text("大标题")]),
            .paragraph([.text("第一行"), .lineBreak, .text("第二行")]),
            .quote([.text("引用")]),
            .list(ordered: false, start: 1, items: [[.text("甲"), .lineBreak, .text("接着甲")], [.text("乙")]]),
            .list(ordered: true, start: 3, items: [[.text("丙")], [.text("丁")]]),
            .table(head: [[.text("名字")], [.text("时间")]], rows: [[[.text("雾川")], [.text("10:00")]]]),
        ])
    }

    /// 表头下面那一行每格至少三个横线（网页 TABLE_RULE 的 `-{3,}`）：`:-:` 不算，两行都是字。
    @Test func aRuleNeedsThreeDashes() {
        #expect(Markdown.parse("| 名字 |\n| :-: |") == [.paragraph([.text("| 名字 |"), .lineBreak, .text("| :-: |")])])
        for rule in ["|---|", "| :--- |", "| ---: |", "---"] {
            #expect(Markdown.parse("| 名字 |\n\(rule)") == [.table(head: [[.text("名字")]], rows: [])], "\(rule)")
        }
    }

    @Test func htmlIsTextAndOnlyWebLinksAreLinks() throws {
        #expect(Markdown.parse("<b>粗</b>") == [.paragraph([.text("<b>粗</b>")])])
        #expect(Markdown.parseInline("[点](javascript:alert(1))").allSatisfy {
            if case .link = $0 { return false }
            return true
        })
        let url = try #require(URL(string: "https://example.invalid/a"))
        #expect(Markdown.parseInline("看**[这里](https://example.invalid/a)**")
                == [.text("看"), .strong([.link(url, [.text("这里")])])])
    }

    @Test func onlyAHeadingThatRepeatsTheTitleIsDropped() {
        #expect(Markdown.stripLeadingTitle("# 带什么！\n雨衣", title: "带什么") == "雨衣")
        #expect(Markdown.stripLeadingTitle("# 别的\n雨衣", title: "带什么") == "# 别的\n雨衣")
        #expect(Markdown.stripLeadingTitle("带什么\n雨衣", title: "带什么") == "带什么\n雨衣")
    }

    @Test func oddInputNeverHangsOrCrashes() {
        for source in ["", "\n\n", "#", "-", "|", "|\n|", ">", "**", "[a](", "1.", "| a |\n| --- |", "\r\n- a\r\n"] {
            _ = Markdown.plainText(source)
        }
        #expect(Markdown.plainText("\r\n- a\r\n- b") == "a b")
    }
}

/// features/book/Markdown.test.tsx：画出来的字、粗细和链接。
@Suite @MainActor struct MarkdownTextTests {
    func attributed(_ source: String) -> AttributedString {
        guard case .paragraph(let content)? = Markdown.parse(source).first else { return AttributedString() }
        return ReaderText.attributed(content, strong: .body.bold())
    }

    func links(_ s: AttributedString) -> [URL] { s.runs.compactMap(\.link) }

    @Test func aScriptTagAndAnOnerrorAttributeAreJustText() {
        let body = "<script>window.__pwned = 1</script>\n<img src=\"x\" onerror=\"window.__pwned = 2\">"
        let s = attributed(body)
        #expect(String(s.characters) == body)
        #expect(links(s).isEmpty)
    }

    @Test func boldAndSafeLinks() throws {
        let s = attributed("**粗**和[链接](https://example.com/x)")
        #expect(String(s.characters) == "粗和链接")
        #expect(links(s).map(\.absoluteString) == ["https://example.com/x"])
        let bold = try #require(s.runs.first)
        #expect(bold.font != nil)
        #expect(String(s[bold.range].characters) == "粗")
    }

    @Test func neverLinksAJavascriptAddress() {
        let s = attributed("[点我](javascript:alert(1))")
        #expect(links(s).isEmpty)
        #expect(String(s.characters).contains("点我"))
    }

    @Test func onPaperLinksAreUnderlinedNotTappable() throws {
        let url = try #require(URL(string: "https://example.com"))
        let s = ReaderText.attributed([.link(url, [.text("链")])], strong: .body, printing: true)
        #expect(links(s).isEmpty)
        #expect(s.runs.first?.underlineStyle == .single)
    }

    @Test func doesNotRepeatThePageTitle() {
        let blocks = Markdown.parse(Markdown.stripLeadingTitle("# 带什么\n\n## 证件\n\n- 护照", title: "带什么"))
        #expect(blocks == [.heading(level: 2, [.text("证件")]), .list(ordered: false, start: 1, items: [[.text("护照")]])])
    }
}

/// features/book/tableLayout.test.ts
@Suite struct TableLayoutTests {
    func table(_ md: [String]) throws -> (head: [[MarkdownInline]], rows: [[[MarkdownInline]]]) {
        guard case .table(let head, let rows)? = Markdown.parse(md.joined(separator: "\n")).first else {
            throw CocoaError(.formatting)
        }
        return (head, rows)
    }

    static let wide = [
        "| 天 | 城市 | 上午 | 午饭 | 下午 | 晚饭 | 怎么走 | 预算（每人） |",
        "| --- | --- | --- | --- | --- | --- | --- | --- |",
        "| 第 1 天 | 雾川 | 坐车过来 | 车上吃便当 | 老街散步 | 河边食堂 | 步行为主 | ¥ 3,000 |",
        "| 第 2 天 | 雾川 | 雾川博物馆，先看二楼的临时展 | 早市 | 竹林步道 | 汤屋里的定食 | 公交一日券 | ¥ 4,500 |",
    ]
    static let threeColumns = [
        "| 事情 | 谁记着 | 备注 |", "| --- | --- | --- |",
        "| 退税单要在出境前拿到海关盖章 | 阿树 | 记得把护照和小票放在一起，别塞进托运行李 |",
    ]

    @Test func keepsEveryColumnOfAnEightColumnTableReadable() throws {
        let t = try table(Self.wide)
        let floors = TableLayout.columnMinWidths(t.head, t.rows)
        #expect(floors.count == 8)
        #expect(floors.allSatisfy { $0 >= 3 })
        #expect(floors[1] == 3)
        #expect(floors[3] == 5)
        #expect(floors[2] >= 7)
        #expect(floors.reduce(0, +) > 24)
    }

    @Test func fitsUpToThreeColumnsEvenWithLongText() throws {
        let t = try table(Self.threeColumns)
        #expect(TableLayout.columnMinWidths(t.head, t.rows).reduce(0, +) <= 19)
    }

    @Test func measuresLatinNarrowerThanChinese() {
        #expect(TableLayout.textEm("雾川") == 2)
        #expect(abs(TableLayout.textEm("ab") - 1.1) < 0.001)
    }

    /// Markdown.test.tsx「gives each column of a wide table a readable floor」。
    @Test func aSixColumnTableHasReadableFloors() throws {
        let t = try table(["| 天 | 城市 | 上午 | 午饭 | 下午 | 晚饭 |", "|---|---|---|---|---|---|",
                           "| 第 1 天 | 雾川 | 坐车过来 | 车上吃便当 | 老街散步 | 河边食堂 |"])
        let floors = TableLayout.columnMinWidths(t.head, t.rows)
        #expect(floors[0] == 4)
        #expect(floors[3] == 5)
    }

    /// 手机上（350 点宽）：三列刚好排满，八列左右滑。
    @Test func threeColumnsFillThePhoneAndEightScroll() throws {
        func widths(_ md: [String], _ available: CGFloat) throws -> [CGFloat] {
            let t = try table(md)
            return TableLayout.columnWidths(floors: TableLayout.columnMinWidths(t.head, t.rows),
                                            widest: TableLayout.widest(t.head, t.rows), em: 14, padding: 16, available: available)
        }
        #expect(abs(try widths(Self.threeColumns, 350).reduce(0, +) - 350) < 0.5)
        #expect(try widths(Self.wide, 350).reduce(0, +) > 350)
        // 每一列都给满它的内容、还有多：按比例分，正好排满。
        #expect(abs(try widths(["| a | b |", "|---|---|", "| 1 | 2 |"], 350).reduce(0, +) - 350) < 0.5)
    }
}

/// features/book/readerLogic.test.ts
@Suite struct ReaderLogicTests {
    func leg(_ from: String?, _ to: String?) throws -> Leg {
        try decodeSchema("""
        {"id":"\(from ?? "-")\(to ?? "-")",\(Sample.stamp),"date":"2026-12-13","from_item_id":\(ItinerarySample.q(from)),
         "to_item_id":\(ItinerarySample.q(to)),"mode":"walk","minutes":5,"line":null,"note":null,"cost":null,"cost_per_person":false}
        """)
    }

    @Test func putsLegsBetweenItemsAndFromOrBackToTheStayAtTheEnds() throws {
        let seq = ReaderLogic.sequence(items: [try ItinerarySample.item("a"), try ItinerarySample.item("b")],
                                       legs: [try leg("a", "b"), try leg(nil, "a"), try leg("b", nil), try leg("x", "y")])
        #expect(seq.map { entry in
            switch entry {
            case .item(let item): item.id
            case .leg(_, let from, let to): "\(from)>\(to)"
            }
        } == ["stay>item", "a", "item>item", "b", "item>stay"])
    }

    @Test func countsNightsAndListsCitiesOncePerStretch() {
        #expect(ReaderLogic.nights("2027-01-01", "2027-01-05") == 4)
        #expect(ReaderLogic.route(["雾川", "雾川", nil, "星原"]) == ["雾川", "星原"])
    }

    /// 书内没有「没有公开」的住处（同行人都看得到），所以只有写了和没写两种；最后一天不算。
    @Test func saysPerNightWhereTheStayIs() {
        let nights = ReaderLogic.staysByNight([
            .init(date: "2027-01-01", stayTitle: "河畔旅舍"), .init(date: "2027-01-03"),
            .init(date: "2027-01-04", stayTitle: "最后一天不算"),
        ])
        #expect(nights.map(\.title) == ["河畔旅舍", nil])
    }

    @Test func putsPinnedPagesInTheirDayAndTheRestAmongTheFreePages() {
        func p(_ id: String, _ pinned: String?) -> ReaderBook.Page { .init(id: id, title: id, body: "", pinnedDate: pinned) }
        let split = ReaderLogic.splitPages([p("a", nil), p("b", "2027-01-02"), p("c", "2030-01-01")], dates: ["2027-01-02"])
        #expect(split.byDate["2027-01-02"]?.map(\.id) == ["b"])
        #expect(split.free.map(\.id) == ["a", "c"])
    }

    @Test func notesAreSplitOnBlankLines() {
        #expect(ReaderLogic.paragraphs("一\n二\n \n 三 \n\n\n") == ["一\n二", "三"])
        #expect(ReaderLogic.paragraphs("  ").isEmpty)
    }

    @Test func theVersionLineSaysHowMuchChangedSinceTheFinal() {
        #expect(ReaderCopy.versionFinal("11/29", changes: 6).contains("之后改了 6 处"))
        #expect(!ReaderCopy.versionFinal("11/29", changes: 0).contains("0"))
    }
}

// MARK: - 数据

enum ReaderSample {
    static let day = "2026-12-13"

    static func page(_ id: String, _ title: String, _ body: String = "正文", pinned: String? = nil) -> String {
        """
        {"id":"\(id)",\(Sample.stamp),"title":"\(title)","body_md":"\(body)","sort":"a","kind":"page",
         "pinned_date":\(ItinerarySample.q(pinned))}
        """
    }

    static func pages(_ items: [String]) -> String { #"{"items":[\#(items.joined(separator: ","))],"next_cursor":null}"# }

    static func journal(_ entries: [(member: String, body: String)], date: String = day) -> String {
        let list = entries.map { e in
            #"{"id":"j-\#(e.member)",\#(Sample.stamp),"member_id":"\#(e.member)","date":"\#(date)","body_md":"\#(e.body)"}"#
        }
        return #"{"date":"\#(date)","entries":[\#(list.joined(separator: ","))]}"#
    }

    static func item(photo: String? = nil) throws -> String {
        let item = try ItinerarySample.item("i1", extra: #","cover_photo_id":\#(ItinerarySample.q(photo))"#)
        return String(decoding: try CacheCoding.encoder.encode(item), as: UTF8.self)
    }

    static func photo(_ id: String) -> String {
        OfflineSample.attachment(id, role: "photo", mime: "image/jpeg").replacingOccurrences(
            of: #""photo":null"#,
            with: #""photo":{"origin":"external","source_name":"雾川观光协会","source_url":"https://example.org/wuchuan"}"#)
    }

    /// 一本读得全的小书：一天、一项、一页挂在那天、一页自由、两个人的手记。
    @MainActor static func answer(_ t: FakeTransport, photo: String? = nil) throws {
        let item = try item(photo: photo)
        t.respond = { _, operation in
            switch operation {
            case "getMe": .init(status: 200, body: OfflineSample.me)
            case "getBook": .init(status: 200, body: OfflineSample.overview)
            case "getDay": .init(status: 200, body: ItinerarySample.day([item]))
            case "listPages": .init(status: 200, body: pages([page("p1", "留意"), page("p2", "下雨怎么办", pinned: day)]))
            case "listJournals": .init(status: 200, body: journal([("me", "**记得**带伞"), ("gone", "车晚了十分钟")]))
            case "getAttachment": photo.map { .init(status: 200, body: ReaderSample.photo($0)) }
            default: nil
            }
        }
    }
}

@Suite @MainActor struct ReaderStoreTests {
    let cache = LocalCache.make(inMemory: true)

    func env(_ t: FakeTransport) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil, resetState: false,
                               inMemoryStore: true)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t), cache: cache)
    }

    @Test func readsTheWholeBook() async throws {
        let t = FakeTransport()
        try ReaderSample.answer(t, photo: "ph")
        let store = BookStore(bookID: "b", env: env(t)).reader
        #expect(store.book == nil)
        #expect(store.error == nil)
        await store.load()
        let book = try #require(store.book)
        #expect(book.title == "示例之旅")
        #expect(book.members.map(\.name) == ["阿树"])
        #expect(book.days.map(\.date) == [ReaderSample.day])
        #expect(book.days[0].items.map(\.id) == ["i1"])
        #expect(book.days[0].journals.map(\.memberID) == ["me", "gone"])
        #expect(book.pages.map(\.title) == ["留意", "下雨怎么办"])
        // 配图带着来源（ReaderPage.test.tsx「shows a day’s 配图 with its source」）。
        let photo = try #require(book.itemPhotos["i1"])
        #expect(photo.sourceName == "雾川观光协会")
        #expect(photo.sourceURL?.absoluteString == "https://example.org/wuchuan")
        #expect(photo.path.hasSuffix("/attachments/ph/content"))
    }

    @Test func aPhotoThatCannotBeReadIsLeftOut() async throws {
        let t = FakeTransport()
        try ReaderSample.answer(t, photo: "ph")
        let full = t.respond
        t.respond = { r, op in
            op == "getAttachment" ? .init(status: 404, body: #"{"error":{"code":"not_found","message":"x","details":{}}}"#) : full?(r, op)
        }
        let store = BookStore(bookID: "b", env: env(t)).reader
        await store.load()
        #expect(store.book?.itemPhotos.isEmpty == true)
        #expect(store.error == nil)
    }

    @Test func onePartThatFailsIsAnErrorUntilRetried() async throws {
        let t = FakeTransport()
        try ReaderSample.answer(t)
        t.reply("listPages", .init(status: 500, body: #"{"error":{"code":"internal","message":"internal","details":{}}}"#))
        let store = BookStore(bookID: "b", env: env(t)).reader
        await store.load()
        #expect(store.book == nil)
        #expect(store.error?.code == .internal)
        await store.retry()
        #expect(store.error == nil)
        #expect(store.book != nil)
    }

    @Test func rereadsOnlyAfterAWhileOrWhenAsked() async throws {
        let t = FakeTransport()
        try ReaderSample.answer(t)
        let store = BookStore(bookID: "b", env: env(t)).reader
        await store.load()
        let count = t.requests.count
        await store.load()
        #expect(t.requests.count == count)
        await store.load(force: true)
        #expect(t.requests.count > count)
    }

    @Test func aBookWithNothingInItIsEmpty() async throws {
        let t = FakeTransport()
        try ReaderSample.answer(t)
        let full = t.respond
        t.respond = { r, op in
            switch op {
            case "getDay": .init(status: 200, body: ItinerarySample.day([]))
            case "listPages": .init(status: 200, body: ReaderSample.pages([]))
            case "listJournals": .init(status: 200, body: ReaderSample.journal([]))
            default: full?(r, op)
            }
        }
        let store = BookStore(bookID: "b", env: env(t)).reader
        await store.load()
        #expect(ReaderLogic.isEmpty(try #require(store.book)))
    }

    /// 读过一次之后断网：整本书还在，说得出是哪一刻的（localCache/policy.ts 里有 pages、journal、day）。
    @Test func aBookReadOnceCanBeReadOffline() async throws {
        let online = FakeTransport()
        try ReaderSample.answer(online)
        let first = env(online)
        await first.session.refresh()
        await BookStore(bookID: "b", env: first).reader.load()

        let offline = FakeTransport()
        offline.failWith = URLError(.notConnectedToInternet)
        let second = env(offline)
        await second.session.refresh()
        let store = BookStore(bookID: "b", env: second).reader
        await store.load()
        let book = try #require(store.book)
        #expect(book.pages.map(\.title) == ["留意", "下雨怎么办"])
        #expect(book.days[0].items.count == 1)
        #expect(book.days[0].journals.count == 2)
        #expect(store.error == nil)
        #expect(store.stale.count == 4)
    }

    /// 从没读过的书断网时是错误，不是一直转圈。
    @Test func aBookNeverReadSaysSoOffline() async throws {
        let t = FakeTransport()
        t.failWith = URLError(.notConnectedToInternet)
        let store = BookStore(bookID: "b", env: env(t)).reader
        await store.load()
        #expect(store.error?.code == .network)
    }
}

/// 导出（ExportSheet，ReaderPage.test.tsx「exports Markdown as a download」）。
@Suite @MainActor struct BookExporterTests {
    func api() -> APIClient {
        APIClient(serverURL: URL(string: "http://127.0.0.1:9")!, auth: NoAuth(), session: StubURLProtocol.session(),
                  network: NetworkState(startMonitoring: false), transport: FakeTransport())
    }

    @Test func exportsMarkdownUnderTheBooksNameAndDeletesItAfterwards() async throws {
        let name = try #require("示例之旅.md".addingPercentEncoding(withAllowedCharacters: .alphanumerics))
        StubURLProtocol.stubs.withLock {
            $0["/api/v1/books/export1/export"] = .init(
                headers: ["Content-Disposition": "attachment; filename=\"export.md\"; filename*=UTF-8''\(name)"],
                body: Data("# 示例之旅".utf8))
        }
        let exporter = BookExporter(bookID: "export1", api: api())
        await exporter.run(.markdown)
        let file = try #require(exporter.file)
        #expect(file.url.lastPathComponent == "示例之旅.md")
        #expect(try String(contentsOf: file.url, encoding: .utf8) == "# 示例之旅")
        #expect(StubURLProtocol.requests(under: "/api/v1/books/export1").last?.url?.query == "format=markdown")
        #expect(exporter.running == nil)
        // 系统收起分享面板时先把 file 清掉，再告诉我们。
        exporter.file = nil
        exporter.cleanUp()
        #expect(!FileManager.default.fileExists(atPath: file.url.path))
        #expect(!FileManager.default.fileExists(atPath: file.url.deletingLastPathComponent().path))
    }

    @Test func theArchiveAsksForTheArchiveAndClosingTheSheetDeletesIt() async throws {
        StubURLProtocol.stubs.withLock { $0["/api/v1/books/export2/export"] = .init(body: Data("PK".utf8)) }
        let exporter = BookExporter(bookID: "export2", api: api())
        await exporter.run(.archive)
        let file = try #require(exporter.file)
        #expect(file.url.lastPathComponent == "travelpaper.zip")
        #expect(StubURLProtocol.requests(under: "/api/v1/books/export2").last?.url?.query == "format=archive")
        exporter.cancel()
        #expect(!FileManager.default.fileExists(atPath: file.url.path))
    }

    @Test func saysSoWhenAnExportFails() async {
        StubURLProtocol.stubs.withLock {
            $0["/api/v1/books/export3/export"] = .init(
                status: 500, body: Data(#"{"error":{"code":"internal","message":"internal","details":{}}}"#.utf8))
        }
        let exporter = BookExporter(bookID: "export3", api: api())
        await exporter.run(.archive)
        #expect(exporter.file == nil)
        #expect(exporter.error.map { ErrorText.text(for: $0) }?.contains("服务器出了点问题") == true)
        #expect(exporter.running == nil)
    }
}

@Suite @MainActor struct ReaderPrintTests {
    func book(body: String) throws -> ReaderBook {
        let overview: BookOverview = try decodeSchema(OfflineSample.overview)
        let detail: DayDetail = try decodeSchema(ItinerarySample.day([try ReaderSample.item()]))
        let pages: PageList = try decodeSchema(ReaderSample.pages([ReaderSample.page("p1", "留意", body)]))
        let journal: DayJournal = try decodeSchema(ReaderSample.journal([("me", "车晚了十分钟")]))
        return ReaderBook(overview: overview, days: [ReaderSample.day: detail], pages: pages.items,
                          journals: [ReaderSample.day: journal], photos: [:])
    }

    /// 纸上的字是对的，但苹方里「车」和部首「⻋」（U+2ECB）、「日」和「⽇」（U+2F47）是同一个字形，系统写 PDF 时给字形记的是
    /// 部首的码位，读回来就成了部首。把部首换回字再比：康熙部首用 NFKC，部首补充没有对应的分解，用到的逐个写。
    static func unified(_ s: String) -> String {
        s.precomposedStringWithCompatibilityMapping.replacingOccurrences(of: "\u{2ECB}", with: "车")
    }

    @Test func thePDFIsA4WithRealTextAndADayOnANewPage() async throws {
        let data = await ReaderPrinter.pdf(try book(body: "带伞\\n\\n| 事 | 人 |\\n|---|---|\\n| 退税单 | 阿树 |")) { _ in nil }
        let pdf = try #require(PDFDocument(data: data))
        #expect(pdf.pageCount == 3)
        #expect(pdf.page(at: 0)?.bounds(for: .mediaBox).size == ReaderPrinter.paper)
        let text = (0..<pdf.pageCount).map { Self.unified(pdf.page(at: $0)?.string ?? "") }
        #expect(text[0].contains("示例之旅"))
        #expect(text[1].contains("雾川博物馆") && text[1].contains("车晚了十分钟"))
        #expect(text[2].contains("退税单"))
        // 纸上没有「在地图上看」、目录和按钮。
        #expect(!text.joined().contains(Copy.book.reader.mapLink))
        #expect(!text.joined().contains(Copy.book.reader.toc))
    }

    /// 很长的一页会排成好几张纸，最后一行也在。
    @Test func aLongPageFlowsOntoMorePaper() async throws {
        let lines = (1...150).map { "第 \($0) 行" }.joined(separator: "\\n")
        let data = await ReaderPrinter.pdf(try book(body: lines + "\\n收尾")) { _ in nil }
        let pdf = try #require(PDFDocument(data: data))
        #expect(pdf.pageCount > 5)
        #expect(pdf.string?.contains("收尾") == true)
    }

    /// 图一张一张地读：画到哪一块才要哪一张，每张只要一次，都印得出来。
    @Test func photosAreReadOneAtATime() async throws {
        let plain = try book(body: "带伞")
        func photo(_ path: String) -> ReaderBook.Photo { .init(path: path, origin: .own, sourceName: "", sourceURL: nil) }
        var day = plain.days[0]
        day.photo = photo("/day")
        let book = ReaderBook(title: plain.title, startDate: plain.startDate, endDate: plain.endDate, members: plain.members,
                              coverPhoto: photo("/cover"), days: [day], pages: [], itemPhotos: [day.items[0].id: photo("/item")])
        let colors: [String: UIColor] = ["/cover": .red, "/day": .green, "/item": .blue]
        var asked: [String] = []
        weak var last: UIImage?
        var held = 0
        let data = await ReaderPrinter.pdf(book) { path in
            asked.append(path)
            if last != nil { held += 1 }
            let image = UIGraphicsImageRenderer(size: CGSize(width: 30, height: 20)).image { c in
                (colors[path] ?? .black).setFill()
                c.fill(CGRect(x: 0, y: 0, width: 30, height: 20))
            }
            last = image
            return image
        }
        #expect(asked == ["/cover", "/day", "/item"])
        #expect(held == 0)
        // 三张都真的印出来了：每张一个颜色，在画出来的页上找。
        let pdf = try #require(PDFDocument(data: data))
        var seen = [0, 0, 0]
        for n in 0..<pdf.pageCount {
            let page = try #require(pdf.page(at: n)?.thumbnail(of: CGSize(width: 300, height: 424), for: .mediaBox).cgImage)
            let w = page.width, h = page.height
            var bytes = [UInt8](repeating: 0, count: w * h * 4)
            bytes.withUnsafeMutableBytes {
                CGContext(data: $0.baseAddress, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w * 4,
                          space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)?
                    .draw(page, in: CGRect(x: 0, y: 0, width: w, height: h))
            }
            for o in stride(from: 0, to: bytes.count, by: 4) {
                for c in 0..<3 where bytes[o + c] > 200 && bytes[o + (c + 1) % 3] < 90 && bytes[o + (c + 2) % 3] < 90 { seen[c] += 1 }
            }
        }
        #expect(seen.allSatisfy { $0 > 500 }, "红绿蓝各有多少点：\(seen)")
    }

    @Test func piecesKeepEveryWord() {
        let content = Markdown.parseInline(String(repeating: "字", count: 900))
        #expect(ReaderPrinter.pieces(content) == [content])
        let lines: [MarkdownInline] = (0..<60).flatMap { [.text("行\($0)"), .lineBreak] }
        #expect(ReaderPrinter.pieces(lines).count > 1)
        #expect(ReaderPrinter.pieces(lines).flatMap { $0 }.filter { $0 != .lineBreak }.count == 60)
    }
}
