import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 智能标点改掉的表格分隔行（`Markdown.repairTableRules`）。
@Suite struct TableRuleRepairTests {
    func isTable(_ s: String) -> Bool {
        Markdown.parse(s).contains { if case .table = $0 { true } else { false } }
    }

    @Test func aDividerTypedOnThePhoneIsPutBack() {
        // 系统可能换成：一个长破折号，长破折号加连字符，短破折号加连字符。
        for typed in ["| — | — |", "|—-|—-|", "| –- | –- |", "|:—|—:|", "| :—-: | --- |", "—|—", "  | — | — |  "] {
            let source = "| 事 | 人 |\n\(typed)\n| 退税单 | 阿树 |"
            #expect(!isTable(source), "\(typed)")
            let fixed = Markdown.repairTableRules(source)
            #expect(isTable(fixed), "\(typed)")
            #expect(fixed.hasPrefix("| 事 | 人 |\n") && fixed.hasSuffix("\n| 退税单 | 阿树 |"))
            #expect(Markdown.repairTableRules(fixed) == fixed)
        }
        #expect(Markdown.repairTableRules("| a | b |\n| :—: |  – |\n") == "| a | b |\n| :---: |  --- |\n")
        #expect(Markdown.repairTableRules("| a |\n—") == "| a |\n---")
    }

    @Test func everyOtherCharacterStays() {
        let same = [
            "", "——", "他说——好。\n\n——\n\n—", "“示例” – 12/10–12/14",
            // 表格里写着「—」的一行是「没有」，不是分隔行。
            "| a | b |\n| --- | --- |\n| — | — |\n| 1 | – |",
            // 上一行不是表头；格子里还有别的字；有空的格子；只打了一个连字符。
            "一行字\n| — | — |", "| a | b |\n\n| — | — |", "| a | b |\n| — | x |", "| a | b |\n| — | |", "| a | b |\n| — | - |",
            "| — | — |",
        ]
        for source in same { #expect(Markdown.repairTableRules(source) == source) }
    }

    @Test func aSecondTableAndOddLineEndsWork() {
        let source = "| a | b |\r\n| — | — |\r\n| — | — |\r\n\r\n| c |\r| — |\r\r\n尾——"
        let fixed = "| a | b |\r\n| --- | --- |\r\n| — | — |\r\n\r\n| c |\r| --- |\r\r\n尾——"
        #expect(Array(Markdown.repairTableRules(source).unicodeScalars) == Array(fixed.unicodeScalars))
    }

    @MainActor @Test func formsSendTheRepairedTextAndNothingMore() throws {
        let typed = "| a | b |\n| — | — |", fixed = "| a | b |\n| --- | --- |"
        #expect(PageForm.newBody(.init(title: "表", body: typed))["body_md"] == .string(fixed))
        let page = try PagesSample.page("p1", "表", body: #"| a | b |\n| --- | --- |"#)
        #expect(PageForm.patch(page, .init(title: "表", body: typed)).isEmpty)
        // 早就存着的破折号：只改标题时不顺手改正文。
        let old = try PagesSample.page("p2", "表", body: #"| a | b |\n| — | — |"#)
        #expect(PageForm.patch(old, .init(title: "新", body: typed)) == ["title": .string("新")])
        // 换回来会长一点：按存下来的样子数。
        let long = String(repeating: "a", count: PageForm.markdownMax - typed.count - 1) + "\n" + typed
        #expect(long.unicodeScalars.count == PageForm.markdownMax)
        #expect(PageForm.validate(.init(title: "表", body: long)) == [.body: Copy.book.pages.editor.bodyTooLong])
        #expect(JournalStore.tooLong(long))
    }
}

/// 没保存的字不会丢，写完之后看到的是新的。
@Suite @MainActor struct WritingSafetyTests {
    let t = FakeTransport()
    let date = "2026-12-10"

    func logIn(_ env: AppEnvironment, _ id: String = "u1") async {
        t.reply("getMe", .init(status: 200, body: #"{"id":"\#(id)","display_name":"阿树","avatar_url":null,"csrf_token":"x"}"#))
        await env.session.refresh()
    }

    // MARK: - 手记

    @Test func theJournalSendsTheRepairedDivider() async {
        let store = JournalStore(bookID: "b", env: EditBSample.env(t))
        t.reply("listJournals", .init(status: 200, body: PagesSample.day()))
        await store.day(date).load()
        store.edit(date, text: "| a |\n| — |", me: "a")
        t.reply("writeJournal", PagesSample.written(200, PagesSample.day(PagesSample.journalJSON("a", #"| a |\n| --- |"#))))
        #expect(await store.save(date, me: "a") == .done)
        #expect(t.requests.last?.1 == #"{"body_md":"| a |\n| --- |"}"#)
        #expect(!store.isDirty(date) && store.text(date, me: "a") == "| a |\n| --- |")
    }

    @Test func aDraftSurvivesLeavingTheBookAndAnExpiredLogin() async {
        let env = EditBSample.env(t)
        await logIn(env)
        JournalStore(bookID: "b", env: env).edit(date, text: "写到一半", me: "a")
        // 回到我的旅书再进来：是新的一个 store。
        #expect(JournalStore(bookID: "b", env: env).text(date, me: "a") == "写到一半")
        #expect(JournalStore(bookID: "other", env: env).text(date, me: "a").isEmpty)
        env.session.expired()
        #expect(env.session.state == .loggedOut)
        await logIn(env)
        #expect(JournalStore(bookID: "b", env: env).text(date, me: "a") == "写到一半")
    }

    @Test func aDraftIsNeverShownToAnotherPerson() async {
        let env = EditBSample.env(t)
        await logIn(env)
        JournalStore(bookID: "b", env: env).edit(date, text: "写到一半", me: "a")
        env.session.expired()
        await logIn(env, "u2")
        #expect(JournalStore(bookID: "b", env: env).text(date, me: "a").isEmpty)
        #expect(env.drafts.journals.isEmpty)
        JournalStore(bookID: "b", env: env).edit(date, text: "别的", me: "a")
        t.reply("logout", .init(status: 204, body: nil))
        await env.session.logout()
        #expect(env.drafts.journals.isEmpty && env.drafts.pages.isEmpty)
    }

    /// 存的途中把字改回原来的：存完框里还是现在的字，说还没保存。
    @Test func typingBackWhileSavingIsNotLost() async {
        let store = JournalStore(bookID: "b", env: EditBSample.env(t))
        t.reply("listJournals", .init(status: 200, body: PagesSample.day(PagesSample.journalJSON("a", "旧的"))))
        await store.day(date).load()
        store.edit(date, text: "新的", me: "a")
        t.delay = .milliseconds(150)
        t.reply("writeJournal", PagesSample.written(200, PagesSample.day(PagesSample.journalJSON("a", "新的", version: 2))))
        async let saved = store.save(date, me: "a")
        try? await Task.sleep(for: .milliseconds(50))
        #expect(store.saving == date)
        store.edit(date, text: "旧的", me: "a")
        #expect(await saved == .done)
        #expect(store.text(date, me: "a") == "旧的" && store.isDirty(date))
        #expect(store.drafts[date]?.base?.version == 2)
    }

    @Test func keepingMineAfterTheirsWasDeletedCanStillBeSaved() async {
        let store = JournalStore(bookID: "b", env: EditBSample.env(t))
        t.reply("listJournals", .init(status: 200, body: PagesSample.day(PagesSample.journalJSON("a", "旧的"))))
        await store.day(date).load()
        store.edit(date, text: "我的", me: "a")
        t.reply("writeJournal", .init(status: 409, body: EditBSample.conflict(PagesSample.journalJSON("a", "别处改的", version: 5))))
        #expect(await store.save(date, me: "a") == .conflict)
        t.reply("writeJournal", PagesSample.error(404, "not_found"))
        t.reply("listJournals", .init(status: 200, body: PagesSample.day()))
        #expect(await store.useMine(date, me: "a") == .failed)
        #expect(store.conflicts[date] == nil && store.text(date, me: "a") == "我的")
        t.reply("writeJournal", PagesSample.written(200, PagesSample.day(PagesSample.journalJSON("a", "我的"))))
        #expect(await store.save(date, me: "a") == .done)
        #expect(EditBSample.header(t.requests.last!.0, "If-Match") == nil)
    }

    /// 打开页面时的读还在路上，写已经成功了：晚到的旧答案不盖掉刚写的。
    @Test func aSlowReadDoesNotOverwriteWhatWasJustSaved() async throws {
        let store = JournalStore(bookID: "b", env: EditBSample.env(t))
        t.reply("listJournals", .init(status: 200, body: PagesSample.day()))
        await store.day(date).load()
        t.reply("listJournals", .init(status: 200, body: PagesSample.day()))
        t.reply("listJournals", .init(status: 200, body: PagesSample.day(PagesSample.journalJSON("a", "刚写的"))))
        t.delay = .milliseconds(200)
        async let read: Void = store.day(date).load()
        try await Task.sleep(for: .milliseconds(50))
        t.delay = .zero
        store.edit(date, text: "刚写的", me: "a")
        t.reply("writeJournal", PagesSample.written(200, PagesSample.day(PagesSample.journalJSON("a", "刚写的"))))
        #expect(await store.save(date, me: "a") == .done)
        await read
        #expect(store.text(date, me: "a") == "刚写的")
        #expect(t.requests.filter { $0.0.method == .get }.count == 3)
    }

    // MARK: - 自由页面

    @Test func anUnsettledConflictSurvivesWritingOtherPages() async throws {
        let env = EditBSample.env(t)
        let store = BookPagesStore(bookID: "b", env: env)
        t.respond = { _, op in op == "listPages" ? .init(status: 200, body: PagesSample.list()) : nil }
        let one = try PagesSample.page("p1", "留意", version: 3), two = try PagesSample.page("p2", "带什么")
        store.keep(.init(title: "留意", body: "很长的正文"), of: one)
        t.reply("patchPage", .init(status: 409, body: EditBSample.conflict(PagesSample.pageJSON("p1", "留意", version: 4))))
        #expect(await store.run(.edit(one, patch: ["body_md": .string("很长的正文")])) == .conflict)
        store.forget("p1")
        t.reply("deletePage", PagesSample.written(204, nil))
        #expect(await store.run(.delete(two)) == .done)
        #expect(store.conflict(on: "p1") != nil && store.conflict(on: "p2") == nil)
        // 离开这本书再回来：冲突没有了，写的字还在草稿里，版本还是开始改时看到的。
        #expect(BookPagesStore(bookID: "b", env: env).draft(one)?.values.body == "很长的正文")
        t.reply("patchPage", PagesSample.written(200, PagesSample.pageJSON("p1", "留意", version: 5)))
        #expect(await store.useMine("p1") == .done)
        #expect(t.requests.last { $0.0.method == .patch }?.1 == #"{"body_md":"很长的正文"}"#)
        #expect(store.conflicts.isEmpty && store.draft(one) == nil)
    }

    @Test func aPageDraftIsKeptUntilItIsSavedOrClosed() async throws {
        let env = EditBSample.env(t)
        let store = BookPagesStore(bookID: "b", env: env)
        let page = try PagesSample.page("p1", "留意", version: 3)
        store.keep(.init(title: "留意", body: "改过"), of: page)
        store.keep(.init(title: "新的"), of: nil)
        #expect(store.draft(page)?.page?.version == 3 && store.draft(nil)?.values.title == "新的")
        // 改回原样就没有草稿了；关掉面板就丢掉。
        store.keep(.init(page), of: page)
        #expect(store.draft(page) == nil)
        store.forget(nil)
        #expect(store.draft(nil) == nil)
        // 一次 401：没存成，字留着。
        store.keep(.init(title: "新的"), of: nil)
        t.reply("createPage", PagesSample.error(401, "unauthenticated"))
        _ = await store.run(.create(PageForm.newBody(.init(title: "新的"))))
        #expect(BookPagesStore(bookID: "b", env: env).draft(nil)?.values.title == "新的")
    }

    // MARK: - 只读链接

    @Test func aConflictReplacesTheOldLinkAtOnce() async throws {
        let store = ShareStore(bookID: "b", env: EditBSample.env(t))
        t.reply("getShare", .init(status: 200, body: ShareSample.json()))
        await store.settings.load()
        t.reply("setShare", .init(status: 409, body: EditBSample.conflict(
            ShareSample.json(version: 8, url: "https://travel.example.invalid/s/rotated"))))
        #expect(await store.run(ShareLogic.mode(.final), on: try #require(store.settings.value)) == .conflict)
        #expect(store.settings.value.flatMap(ShareLogic.url)?.path() == "/s/rotated")
    }

    @Test func undoStillWorksAfterLeavingTheBook() async throws {
        let env = EditBSample.env(t)
        var store: ShareStore? = ShareStore(bookID: "b", env: env)
        t.reply("setShare", .init(status: 200, body: ShareSample.json(ledger: true, version: 3)))
        _ = await store?.run(ShareLogic.include(.ledger, true), on: try ShareSample.settings())
        store = nil
        t.reply("setShare", .init(status: 200, body: ShareSample.json(version: 4)))
        await env.toasts.current?.undo?()
        #expect(t.requests.last?.1 == #"{"include":{"ledger":false}}"#)
        #expect(env.toasts.current?.message == Copy.common.revert.done)
    }

    // MARK: - 阅读页

    /// 撤回了一次改日期：多出来的那一天也要读，不能停在骨架上。
    @Test func aDayThatComesBackAfterAnUndoIsRead() async throws {
        try ReaderSample.answer(t)
        let book = BookStore(bookID: "b", env: EditBSample.env(t))
        await book.reader.load()
        #expect(book.reader.book?.days.count == 1)
        let wider = try OfflineSample.overviewWithOneMoreDay()
        let before = t.respond
        t.respond = { r, op in op == "getBook" ? .init(status: 200, body: wider) : before?(r, op) }
        await book.refreshAfterChange()
        #expect(book.reader.error == nil)
        #expect(book.reader.book?.days.count == 2)
    }
}

extension OfflineSample {
    static func overviewWithOneMoreDay() throws -> String {
        var root = try #require(try JSONSerialization.jsonObject(with: Data(overview.utf8)) as? [String: Any])
        var days = try #require(root["days"] as? [[String: Any]])
        var next = try #require(days.last)
        next["date"] = "2026-12-14"
        days.append(next)
        root["days"] = days
        return String(decoding: try JSONSerialization.data(withJSONObject: root), as: UTF8.self)
    }
}
