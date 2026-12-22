import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 自由页面、手记、只读链接的样本。都是虚构的示例之旅。
enum PagesSample {
    static func stamp(_ version: Int, by: String = "b") -> String {
        #""book_id":"b","version":\#(version),"created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","updated_by_member_id":"\#(by)""#
    }

    static func pageJSON(_ id: String, _ title: String, body: String = "", pinned: String? = nil, version: Int = 1,
                         kind: String = "page") -> String {
        let day = pinned.map { "\"\($0)\"" } ?? "null"
        return #"{"id":"\#(id)",\#(stamp(version)),"title":"\#(title)","body_md":"\#(body)","sort":"a","kind":"\#(kind)","pinned_date":\#(day)}"#
    }

    static func page(_ id: String, _ title: String, body: String = "", pinned: String? = nil,
                     version: Int = 1) throws -> Page {
        try decodeSchema(pageJSON(id, title, body: body, pinned: pinned, version: version))
    }

    static func list(_ pages: String...) -> String { #"{"items":[\#(pages.joined(separator: ","))]}"# }

    static func journalJSON(_ member: String, _ body: String, version: Int = 1) -> String {
        #"{"id":"j-\#(member)",\#(stamp(version, by: member)),"member_id":"\#(member)","date":"2026-12-10","body_md":"\#(body)"}"#
    }

    static func day(_ entries: String...) -> String {
        #"{"date":"2026-12-10","entries":[\#(entries.joined(separator: ","))]}"#
    }

    static func error(_ status: Int, _ code: String) -> FakeTransport.Reply {
        .init(status: status, body: #"{"error":{"code":"\#(code)","message":"secret backend text","details":{}}}"#)
    }

    static func written(_ status: Int, _ body: String?) -> FakeTransport.Reply {
        .init(status: status, body: body, headers: ["X-Change-Set": "cs1"])
    }
}

// MARK: - pageForm.ts

@Suite struct PageFormTests {
    @Test func aTitleIsRequiredAndCountedInCodePoints() {
        let e = Copy.book.pages.editor.self
        #expect(PageForm.validate(.init(title: "  ")) == [.title: e.titleRequired])
        #expect(PageForm.validate(.init(title: String(repeating: "雾", count: 80))).isEmpty)
        #expect(PageForm.validate(.init(title: String(repeating: "雾", count: 81))) == [.title: e.titleTooLong])
        // 一个家庭表情是好几个码点：和网页、服务端数得一样。
        #expect(PageForm.validate(.init(title: String(repeating: "👨‍👩‍👧", count: 17))) == [.title: e.titleTooLong])
    }

    @Test func theBodyHasALimitAndBothProblemsAreSaidAtOnce() {
        let long = String(repeating: "a", count: PageForm.markdownMax)
        #expect(PageForm.validate(.init(title: "带什么", body: long)).isEmpty)
        #expect(Set(PageForm.validate(.init(title: "", body: long + "a")).keys) == [.title, .body])
    }

    @Test func aPatchHasOnlyWhatChanged() throws {
        let page = try PagesSample.page("p1", "带什么", body: "雨衣", pinned: "2026-12-11")
        #expect(PageForm.patch(page, .init(page)).isEmpty)
        #expect(PageForm.patch(page, .init(title: " 带什么 ", body: "雨衣", pinnedDate: "2026-12-11")).isEmpty)
        #expect(PageForm.patch(page, .init(title: "带什么", body: "雨衣和伞", pinnedDate: "2026-12-11"))
                == ["body_md": .string("雨衣和伞")])
        #expect(PageForm.patch(page, .init(title: "带什么", body: "雨衣", pinnedDate: "")) == ["pinned_date": .null])
        #expect(PageForm.newBody(.init(title: " 新的 ", body: "x"))
                == ["title": .string("新的"), "body_md": .string("x"), "pinned_date": .null])
    }

    @Test func movingNamesThePageItLandsAfter() throws {
        let pages = try ["p1", "p2", "p3"].map { try PagesSample.page($0, $0) }
        #expect(PageForm.moveTarget(pages, id: "p1", .up) == nil)
        #expect(PageForm.moveTarget(pages, id: "p2", .up) == .init(after: nil))
        #expect(PageForm.moveTarget(pages, id: "p3", .up) == .init(after: "p1"))
        #expect(PageForm.moveTarget(pages, id: "p1", .down) == .init(after: "p2"))
        #expect(PageForm.moveTarget(pages, id: "p3", .down) == nil)
        #expect(PageForm.moveTarget(pages, id: "gone", .up) == nil)
    }

    @Test func theExcerptIsPlainAndDoesNotRepeatTheTitle() throws {
        let page = try PagesSample.page("p1", "下雨怎么办", body: #"# 下雨怎么办\n\n去**雾川美术馆**，看[地图](https://example.invalid/m)。"#)
        #expect(PageForm.excerpt(page) == "去雾川美术馆，看地图。")
        let long = try PagesSample.page("p2", "长", body: String(repeating: "雨", count: 200))
        #expect(PageForm.excerpt(long).count == 80)
    }
}

// MARK: - markdownParse.ts

@Suite struct PageMarkdownTests {
    @Test func readsTheSmallSetOfBlocks() {
        let blocks = PageMarkdown.parse("""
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
        | --- | :-: |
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

    @Test func htmlIsTextAndOnlyWebLinksAreLinks() throws {
        #expect(PageMarkdown.parse("<b>粗</b>") == [.paragraph([.text("<b>粗</b>")])])
        #expect(PageMarkdown.parseInline("[点](javascript:alert(1))").allSatisfy {
            if case .link = $0 { return false }
            return true
        })
        let url = try #require(URL(string: "https://example.invalid/a"))
        #expect(PageMarkdown.parseInline("看**[这里](https://example.invalid/a)**")
                == [.text("看"), .strong([.link(url, [.text("这里")])])])
    }

    @Test func onlyAHeadingThatRepeatsTheTitleIsDropped() {
        #expect(PageMarkdown.stripLeadingTitle("# 带什么！\n雨衣", title: "带什么") == "雨衣")
        #expect(PageMarkdown.stripLeadingTitle("# 别的\n雨衣", title: "带什么") == "# 别的\n雨衣")
        #expect(PageMarkdown.stripLeadingTitle("带什么\n雨衣", title: "带什么") == "带什么\n雨衣")
    }

    @Test func oddInputNeverHangsOrCrashes() {
        for source in ["", "\n\n", "#", "-", "|", "|\n|", ">", "**", "[a](", "1.", "| a |\n| --- |", "\r\n- a\r\n"] {
            _ = PageMarkdown.plainText(source)
        }
        #expect(PageMarkdown.plainText("\r\n- a\r\n- b") == "a b")
    }
}

// MARK: - 自由页面的写入（PagesPage.test、usePageActions）

@Suite @MainActor struct BookPagesStoreTests {
    let t = FakeTransport()

    func make() -> (BookPagesStore, AppEnvironment) {
        let env = EditBSample.env(t)
        t.respond = { _, op in
            op == "listPages" ? .init(status: 200, body: PagesSample.list(PagesSample.pageJSON("p1", "留意", version: 4))) : nil
        }
        return (BookPagesStore(bookID: "b", env: env), env)
    }

    func writes() -> [(HTTPRequest, String?)] { t.requests.filter { $0.0.method != .get } }

    @Test func addingSendsTheContractHeadersAndOffersUndo() async throws {
        let (store, env) = make()
        var refreshed = 0
        store.refresh = { refreshed += 1 }
        t.reply("createPage", PagesSample.written(201, PagesSample.pageJSON("p9", "新的一页", pinned: "2026-12-11")))
        let body = PageForm.newBody(.init(title: "新的一页", body: "字", pinnedDate: "2026-12-11"))
        #expect(await store.run(.create(body)) == .done)
        let (request, sent) = try #require(writes().first)
        #expect(request.method == .post && request.path == "/api/v1/books/b/pages")
        #expect(EditBSample.header(request, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(EditBSample.header(request, "Idempotency-Key")?.isEmpty == false)
        #expect(EditBSample.header(request, "If-Match") == nil)
        #expect(try EditBSample.json(sent) as NSDictionary
                == ["title": "新的一页", "body_md": "字", "pinned_date": "2026-12-11"])
        #expect(store.list.value?.items.count == 1)
        #expect(env.toasts.current?.message == Copy.book.pages.toast.create)
        t.reply("revertChangeSet", ActivityWriteTests.revertReply(#"[{"op_id":"o1","outcome":"reverted","reason":null}]"#))
        await env.toasts.current?.undo?()
        #expect(writes().last?.0.path == "/api/v1/books/b/changes/cs1/revert")
        #expect(refreshed == 1)
    }

    @Test func retryingTheSameWriteKeepsTheKeyAndNewContentGetsANewOne() async throws {
        let (store, _) = make()
        let body = PageForm.newBody(.init(title: "新的一页"))
        t.failWith = URLError(.timedOut)
        guard case .failed(let why) = await store.run(.create(body)) else {
            Issue.record("expected a failure")
            return
        }
        #expect(!why.isEmpty)
        t.failWith = nil
        t.reply("createPage", PagesSample.error(500, "internal"))
        _ = await store.run(.create(body))
        t.reply("createPage", PagesSample.written(201, PagesSample.pageJSON("p9", "新的一页")))
        #expect(await store.run(.create(body)) == .done)
        t.reply("createPage", PagesSample.written(201, PagesSample.pageJSON("p8", "新的一页")))
        #expect(await store.run(.create(body)) == .done)
        let keys = writes().map { EditBSample.header($0.0, "Idempotency-Key") }
        #expect(keys.count == 4)
        #expect(keys[0] == keys[1] && keys[1] == keys[2])
        // 成功之后再加一页一样的：是另一次写入。
        #expect(keys[3] != keys[2])
    }

    @Test func failuresNeverShowTheBackendsWords() async throws {
        let (store, _) = make()
        t.reply("createPage", PagesSample.error(500, "internal"))
        guard case .failed(let why) = await store.run(.create(["title": .string("x")])) else {
            Issue.record("expected a failure")
            return
        }
        #expect(!why.contains("secret"))
    }

    @Test func editingSendsOnlyTheChangeWithTheVersionSeen() async throws {
        let (store, _) = make()
        let page = try PagesSample.page("p1", "留意", pinned: "2026-12-11", version: 3)
        t.reply("patchPage", PagesSample.written(200, PagesSample.pageJSON("p1", "留意", version: 4)))
        let patch = PageForm.patch(page, .init(title: "留意"))
        #expect(await store.run(.edit(page, patch: patch)) == .done)
        let (request, sent) = try #require(writes().first)
        #expect(request.method == .patch && request.path == "/api/v1/books/b/pages/p1")
        #expect(EditBSample.header(request, "If-Match") == "\"3\"")
        #expect(sent == #"{"pinned_date":null}"#)
    }

    @Test func aConflictStaysOnTheRowAndKeepingMineResendsOnlyMyField() async throws {
        let (store, _) = make()
        let page = try PagesSample.page("p1", "留意", version: 3)
        let theirs = PagesSample.pageJSON("p1", "留意（小禾改的）", version: 4)
        t.reply("patchPage", .init(status: 409, body: EditBSample.conflict(theirs)))
        #expect(await store.run(.edit(page, patch: ["body_md": .string("我的")])) == .conflict)
        #expect(store.conflict?.theirs.title == "留意（小禾改的）")
        t.reply("patchPage", PagesSample.written(200, theirs))
        #expect(await store.useMine() == .done)
        let last = try #require(writes().last)
        #expect(EditBSample.header(last.0, "If-Match") == "\"4\"")
        #expect(last.1 == #"{"body_md":"我的"}"#)
        #expect(store.conflict == nil)
    }

    @Test func keepingMineWithoutNetworkKeepsTheChoice() async throws {
        let (store, _) = make()
        let page = try PagesSample.page("p1", "留意", version: 3)
        t.reply("deletePage", .init(status: 409, body: EditBSample.conflict(PagesSample.pageJSON("p1", "留意", version: 4))))
        #expect(await store.run(.delete(page)) == .conflict)
        t.failWith = URLError(.notConnectedToInternet)
        _ = await store.useMine()
        #expect(store.conflict?.theirs.version == 4)
        t.failWith = nil
        await store.useTheirs()
        #expect(store.conflict == nil)
    }

    @Test func movingToTheFrontSendsAnExplicitNull() async throws {
        let (store, _) = make()
        let page = try PagesSample.page("p2", "带什么", version: 2)
        t.reply("movePage", PagesSample.written(200, PagesSample.pageJSON("p2", "带什么", version: 3)))
        #expect(await store.run(.move(page, after: nil)) == .done)
        t.reply("movePage", PagesSample.written(200, PagesSample.pageJSON("p2", "带什么", version: 4)))
        #expect(await store.run(.move(page, after: "p3")) == .done)
        #expect(writes().map(\.1) == [#"{"after_page_id":null}"#, #"{"after_page_id":"p3"}"#])
        #expect(writes().allSatisfy { EditBSample.header($0.0, "If-Match") == "\"2\"" })
        #expect(writes().allSatisfy { EditBSample.header($0.0, "Idempotency-Key") != nil })
    }

    @Test func deletingSendsTheVersion() async throws {
        let (store, env) = make()
        t.reply("deletePage", PagesSample.written(204, nil))
        #expect(await store.run(.delete(try PagesSample.page("p1", "留意", version: 7))) == .done)
        let (request, _) = try #require(writes().first)
        #expect(request.method == .delete && EditBSample.header(request, "If-Match") == "\"7\"")
        #expect(env.toasts.current?.undo != nil)
    }
}

// MARK: - 手记的写入（JournalPage.test、JournalEditor）

@Suite @MainActor struct JournalStoreTests {
    let t = FakeTransport()
    let date = "2026-12-10"

    func make(_ entries: String...) async -> (JournalStore, AppEnvironment) {
        let env = EditBSample.env(t)
        let store = JournalStore(bookID: "b", env: env)
        t.reply("listJournals", .init(status: 200, body: #"{"date":"2026-12-10","entries":[\#(entries.joined(separator: ","))]}"#))
        await store.day(date).load()
        return (store, env)
    }

    var writes: [(HTTPRequest, String?)] { t.requests.filter { $0.0.method == .put } }

    @Test func theFirstEntryHasNoVersionAndCanBeUndone() async throws {
        let (store, env) = await make(PagesSample.journalJSON("b", "小禾写的"))
        #expect(store.text(date, me: "a").isEmpty && !store.isDirty(date))
        store.edit(date, text: "到了。", me: "a")
        #expect(store.isDirty(date))
        t.reply("writeJournal", PagesSample.written(200, PagesSample.day(PagesSample.journalJSON("b", "小禾写的"),
                                                                          PagesSample.journalJSON("a", "到了。"))))
        #expect(await store.save(date, me: "a") == .done)
        let (request, body) = try #require(writes.first)
        #expect(request.path == "/api/v1/books/b/journal/2026-12-10")
        #expect(EditBSample.header(request, "If-Match") == nil)
        #expect(EditBSample.header(request, "X-TP-CSRF") == APIClient.csrfFromSession)
        // 只能写自己的：请求里没有写给谁。
        #expect(body == #"{"body_md":"到了。"}"#)
        #expect(!store.isDirty(date) && store.mine(date, me: "a")?.bodyMd == "到了。")
        #expect(env.toasts.current?.message == Copy.book.journal.toastSaved && env.toasts.current?.undo != nil)
    }

    @Test func savingAnEmptyBoxRemovesMyEntry() async throws {
        let (store, env) = await make(PagesSample.journalJSON("a", "旧的", version: 2))
        store.edit(date, text: "  \n", me: "a")
        t.reply("writeJournal", PagesSample.written(200, PagesSample.day()))
        #expect(await store.save(date, me: "a") == .done)
        #expect(writes.first?.1 == #"{"body_md":null}"#)
        #expect(writes.first.flatMap { EditBSample.header($0.0, "If-Match") } == "\"2\"")
        #expect(env.toasts.current?.message == Copy.book.journal.toastRemoved)
        #expect(store.text(date, me: "a").isEmpty)
    }

    @Test func typingBackToWhatIsSavedIsNotAChange() async {
        let (store, _) = await make(PagesSample.journalJSON("a", "旧的"))
        store.edit(date, text: "新的", me: "a")
        store.edit(date, text: "旧的", me: "a")
        #expect(!store.isDirty(date))
        #expect(await store.save(date, me: "a") == .busy)
        #expect(writes.isEmpty)
    }

    @Test func aConflictKeepsMyTextUntilIChoose() async throws {
        let (store, _) = await make(PagesSample.journalJSON("a", "旧的", version: 1))
        store.edit(date, text: "我的", me: "a")
        t.reply("writeJournal", .init(status: 409, body: EditBSample.conflict(PagesSample.journalJSON("a", "别处改的", version: 5))))
        #expect(await store.save(date, me: "a") == .conflict)
        #expect(store.text(date, me: "a") == "我的")
        #expect(store.conflicts[date]?.bodyMd == "别处改的")
        t.reply("writeJournal", PagesSample.written(200, PagesSample.day(PagesSample.journalJSON("a", "我的", version: 6))))
        #expect(await store.useMine(date, me: "a") == .done)
        #expect(writes.last.flatMap { EditBSample.header($0.0, "If-Match") } == "\"5\"")
        #expect(store.conflicts[date] == nil && !store.isDirty(date))
    }

    @Test func takingTheirsPutsItInTheBox() async {
        let (store, _) = await make(PagesSample.journalJSON("a", "旧的"))
        store.edit(date, text: "我的", me: "a")
        t.reply("writeJournal", .init(status: 409, body: EditBSample.conflict(PagesSample.journalJSON("a", "别处改的", version: 5))))
        _ = await store.save(date, me: "a")
        store.useTheirs(date)
        #expect(store.text(date, me: "a") == "别处改的" && !store.isDirty(date) && store.conflicts[date] == nil)
    }

    @Test func aLostAnswerIsNotAConflictWithMyself() async {
        let (store, _) = await make()
        store.edit(date, text: "到了。", me: "a")
        t.failWith = URLError(.networkConnectionLost)
        #expect(await store.save(date, me: "a") == .failed)
        #expect(store.text(date, me: "a") == "到了。" && store.isDirty(date))
        t.failWith = nil
        t.reply("writeJournal", .init(status: 409, body: EditBSample.conflict(PagesSample.journalJSON("a", "到了。"))))
        #expect(await store.save(date, me: "a") == .done)
        #expect(store.conflicts[date] == nil && !store.isDirty(date))
    }

    @Test func anEntryDeletedElsewhereCanBeSavedAgain() async {
        let (store, _) = await make(PagesSample.journalJSON("a", "旧的", version: 3))
        store.edit(date, text: "我的", me: "a")
        t.reply("writeJournal", PagesSample.error(404, "not_found"))
        t.reply("listJournals", .init(status: 200, body: PagesSample.day()))
        #expect(await store.save(date, me: "a") == .failed)
        #expect(store.text(date, me: "a") == "我的")
        t.reply("writeJournal", PagesSample.written(200, PagesSample.day(PagesSample.journalJSON("a", "我的"))))
        #expect(await store.save(date, me: "a") == .done)
        #expect(writes.last.flatMap { EditBSample.header($0.0, "If-Match") } == nil)
    }

    @Test func aBackgroundReloadDoesNotTouchMyDraft() async {
        let (store, _) = await make(PagesSample.journalJSON("a", "旧的"))
        store.edit(date, text: "写到一半", me: "a")
        t.reply("listJournals", .init(status: 200, body: PagesSample.day(PagesSample.journalJSON("a", "别处改的", version: 9))))
        await store.reloadLoaded()
        #expect(store.text(date, me: "a") == "写到一半")
        // 还是带开始写时看到的版本，撞上了会问。
        t.reply("writeJournal", PagesSample.error(500, "internal"))
        _ = await store.save(date, me: "a")
        #expect(writes.last.flatMap { EditBSample.header($0.0, "If-Match") } == "\"1\"")
    }

    @Test func theLimitCountsCodePoints() {
        #expect(!JournalStore.tooLong(String(repeating: "雾", count: 65536)))
        #expect(JournalStore.tooLong(String(repeating: "雾", count: 65537)))
    }
}
