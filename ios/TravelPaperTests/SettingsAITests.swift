import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 第 6 段 B 的样本：一本书、AI 连接、邀请封面。都是虚构的示例之旅。
enum SettingsSample {
    static func book(version: Int = 3, archived: Bool = false, pending: String? = nil, me: String = "a") throws -> Book {
        let p = pending.map { #"{"requested_by_member_id":"\#($0)","requested_at":"2026-12-01T00:00:00Z"}"# } ?? "null"
        let stamp = Sample.stamp.replacingOccurrences(of: #""version":1"#, with: #""version":\#(version)"#)
        return try decodeSchema("""
        {"id":"b",\(stamp),"title":"示例之旅","start_date":"2026-12-10","end_date":"2026-12-14",
         "timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","archived":\(archived),
         "phase":"before","me":"\(me)","pending_deletion":\(p)}
        """)
    }

    static func connectionJSON(_ id: String = "c1", client: String = "Claude", books: [String] = ["b"],
                               access: String = "write", create: Bool = true, hold: Bool = false,
                               version: Int = 1) -> String {
        let ids = books.map { "\"\($0)\"" }.joined(separator: ",")
        return #"{"id":"\#(id)","client_name":"\#(client)","book_ids":[\#(ids)],"access":"\#(access)","can_create_books":\#(create),"hold_changes":\#(hold),"last_used_at":null,"version":\#(version),"created_at":"2026-11-30T00:00:00Z","updated_at":"2026-11-30T00:00:00Z"}"#
    }

    static func connection(_ id: String = "c1", client: String = "Claude", books: [String] = ["b"],
                           access: String = "write", create: Bool = true, hold: Bool = false,
                           version: Int = 1) throws -> AIConnection {
        try decodeSchema(connectionJSON(id, client: client, books: books, access: access, create: create, hold: hold,
                                        version: version))
    }

    static func conflict(_ current: String) -> String {
        #"{"error":{"code":"version_conflict","message":"x","details":{"current":\#(current)}}}"#
    }

    static func header(_ r: HTTPRequest, _ name: String) -> String? { r.headerFields[HTTPField.Name(name)!] }
}

// MARK: - 连接 AI（pages/connect-ai 的测试、describe.ts、aiReach.ts）

@Suite @MainActor struct ConnectAILogicTests {
    @Test func mcpAddressIsTheServersOriginPlusMcp() {
        #expect(AILogic.mcpAddress(server: URL(string: "http://127.0.0.1:5318")) == "http://127.0.0.1:5318/mcp")
        #expect(AILogic.mcpAddress(server: URL(string: "https://travel.example.invalid/")) == "https://travel.example.invalid/mcp")
        #expect(AILogic.mcpAddress(server: URL(string: "https://travel.example.invalid/api/v1")) == "https://travel.example.invalid/mcp")
    }

    @Test func booksLineNamesTheBooksOrSaysItReachesNone() {
        #expect(AILogic.booksLine([], titles: [:]) == "还没选书，它什么都碰不到")
        #expect(AILogic.booksLine(["b"], titles: ["b": "示例之旅"]) == "能碰：示例之旅")
        #expect(AILogic.booksLine(["b", "w"], titles: ["b": "示例之旅", "w": "周末小旅行"]) == "能碰：示例之旅、周末小旅行")
        #expect(AILogic.booksLine(["gone"], titles: [:]) == "能碰：一本没能显示书名的书")
    }

    @Test func readOnlyIsNeverSavedWithOpeningNewBooks() {
        let read = AILogic.scopePatch(bookIDs: ["b"], access: .read, canCreate: true)
        #expect(read.access == .read && read.canCreateBooks == false && read.bookIds == ["b"])
        let write = AILogic.scopePatch(bookIDs: [], access: .write, canCreate: true)
        #expect(write.access == .write && write.canCreateBooks == true && write.bookIds == [])
        #expect(write.holdChanges == nil)
    }

    @Test func togglingABookKeepsTheOrder() {
        #expect(AILogic.toggled(["a", "b"], "c") == ["a", "b", "c"])
        #expect(AILogic.toggled(["a", "b", "c"], "b") == ["a", "c"])
    }

    @Test func undoPutsBackOnlyTheFieldsThePatchTouched() throws {
        let conn = try SettingsSample.connection(hold: false)
        let back = AILogic.previous(of: conn, patch: AIConnectionPatch(holdChanges: true))
        #expect(back == AIConnectionPatch(holdChanges: false))
        let scope = AILogic.previous(of: conn, patch: AILogic.scopePatch(bookIDs: [], access: .read, canCreate: false))
        #expect(scope == AIConnectionPatch(bookIds: ["b"], access: .write, canCreateBooks: true))
    }

    @Test func holdHintAndWhenLine() throws {
        #expect(AILogic.holdHint(try SettingsSample.connection(access: "read", create: false)) == "只读的连接不会改动，用不上这个开关。")
        #expect(AILogic.holdHint(try SettingsSample.connection(hold: true)) == "它的改动先停住，你在动态里看过再点生效。")
        #expect(AILogic.holdHint(try SettingsSample.connection()) == "关着时它的改动直接生效，任何人都能撤回。")
        #expect(AILogic.whenLine(try SettingsSample.connection(), timeZone: "Asia/Tokyo") == "连接于 11/30 09:00 · 还没用过")
    }

    @Test func reachIsNoneNotThisBookOrReady() throws {
        #expect(AILogic.reach([], bookID: "b") == .none)
        #expect(AILogic.reach([try SettingsSample.connection(books: ["w"])], bookID: "b") == .notThisBook)
        #expect(AILogic.reach([try SettingsSample.connection(access: "read", create: false)], bookID: "b") == .notThisBook)
        #expect(AILogic.reach([try SettingsSample.connection()], bookID: "b") == .ready(client: "Claude"))
        #expect(AILogic.reachLine(.none) == ("还没连接 AI。", "去连接"))
        #expect(AILogic.reachLine(.notThisBook) == ("你的 AI 还碰不到这本书。", "去加上这本"))
        #expect(AILogic.reachLine(.ready(client: "Claude")) == ("Claude 已经能改这本书。", "看连接"))
    }
}

@Suite @MainActor struct ConnectAIWriteTests {
    @Test func readsEveryPageOfConnections() async throws {
        let t = FakeTransport()
        let page1 = (0..<100).map { SettingsSample.connectionJSON("c\($0)", client: "客户端 \($0)") }.joined(separator: ",")
        t.reply("listAIConnections", .init(status: 200, body: #"{"items":[\#(page1)],"next_cursor":"c99"}"#))
        t.reply("listAIConnections", .init(status: 200, body: #"{"items":[\#(SettingsSample.connectionJSON("c100"))],"next_cursor":null}"#))
        let store = AIConnectionsStore(env: EditBSample.env(t))
        await store.connections.load()
        #expect(store.items.count == 101)
        #expect(t.requests.count == 2)
        #expect(t.requests[0].0.path?.contains("limit=100") == true)
        #expect(t.requests[1].0.path?.contains("cursor=c99") == true)
    }

    @Test func holdSendsThePatchWithTheVersionSeenAndUndoPatchesBack() async throws {
        let t = FakeTransport()
        let env = EditBSample.env(t)
        let conn = try SettingsSample.connection(version: 4)
        t.reply("patchAIConnection", .init(status: 200, body: SettingsSample.connectionJSON(hold: true, version: 5)))
        let store = AIConnectionsStore(env: env)
        await store.setHold(conn, on: true)
        let (request, body) = try #require(t.requests.first { $0.0.method == .patch })
        #expect(SettingsSample.header(request, "If-Match") == "\"4\"")
        #expect(SettingsSample.header(request, "X-TP-CSRF") != nil)
        #expect(request.path == "/api/v1/me/ai-connections/c1")
        #expect(try EditBSample.json(body) as NSDictionary == ["hold_changes": true])
        #expect(env.toasts.current?.message == "已打开：改动先等你确认")

        t.reply("patchAIConnection", .init(status: 200, body: SettingsSample.connectionJSON(hold: false, version: 6)))
        await env.toasts.current?.undo?()
        let undo = t.requests.filter { $0.0.method == .patch }.last
        #expect(SettingsSample.header(try #require(undo?.0), "If-Match") == "\"5\"")
        #expect(try EditBSample.json(undo?.1) as NSDictionary == ["hold_changes": false])
        #expect(env.toasts.current?.message == "已改回去")
    }

    @Test func aConflictStaysOnTheCardAndKeepMineUsesTheirVersion() async throws {
        let t = FakeTransport()
        let conn = try SettingsSample.connection(version: 1)
        let theirs = SettingsSample.connectionJSON(access: "read", create: false, version: 2)
        t.reply("patchAIConnection", .init(status: 409, body: SettingsSample.conflict(theirs)))
        let store = AIConnectionsStore(env: EditBSample.env(t))
        await store.setHold(conn, on: true)
        let c = try #require(store.conflicts["c1"])
        #expect(AILogic.theirs(c.current, titles: ["b": "示例之旅"]) == "只读 · 能碰：示例之旅")

        t.reply("patchAIConnection", .init(status: 200, body: SettingsSample.connectionJSON(hold: true, version: 3)))
        await store.keepMine(conn)
        let last = try #require(t.requests.filter { $0.0.method == .patch }.last)
        #expect(SettingsSample.header(last.0, "If-Match") == "\"2\"")
        #expect(store.conflicts["c1"] == nil)
    }

    @Test func scopeSaveClosesOnSuccessAndConflictButNotOnOtherErrors() async throws {
        let t = FakeTransport()
        let conn = try SettingsSample.connection()
        let store = AIConnectionsStore(env: EditBSample.env(t))
        let patch = AILogic.scopePatch(bookIDs: ["b"], access: .read, canCreate: true)
        t.reply("patchAIConnection", .init(status: 200, body: SettingsSample.connectionJSON(access: "read", create: false)))
        #expect(await store.saveScope(conn, patch: patch))
        let sent = try EditBSample.json(t.requests.last { $0.0.method == .patch }?.1)
        #expect(sent["access"] as? String == "read" && sent["can_create_books"] as? Bool == false)
        t.reply("patchAIConnection", .init(status: 400, body: #"{"error":{"code":"invalid_request","message":"x","details":{"fields":["can_create_books"]}}}"#))
        #expect(await store.saveScope(conn, patch: patch) == false)
    }

    @Test func disconnectDeletesWithTheVersionAndSays() async throws {
        let t = FakeTransport()
        let env = EditBSample.env(t)
        t.reply("deleteAIConnection", .init(status: 204, body: nil))
        let store = AIConnectionsStore(env: env)
        await store.disconnect(try SettingsSample.connection(version: 7))
        let del = try #require(t.requests.first { $0.0.method == .delete })
        #expect(SettingsSample.header(del.0, "If-Match") == "\"7\"")
        #expect(env.toasts.current?.message == "已断开 Claude")
        #expect(env.toasts.current?.undo == nil)
    }
}

// MARK: - 设置（SettingsPage.test、SettingsMembers.test、MembersSection、ArchiveDeleteSection）

@Suite @MainActor struct SettingsLogicTests {
    @Test func whoCanBeRemoved() throws {
        let all = try LedgerSample.four()
        // 阿树、小禾、阿德登录过，团团没有：移出一个登录过的还剩两个，可以。
        #expect(SettingsLogic.removable(all, all[1]))
        #expect(SettingsLogic.removable(all, all[2]))
        let three = Array(all.prefix(3))
        // 只有阿树、小禾登录过：小禾不能移出（被移出的人不算，至少还要两个），团团可以。
        #expect(!SettingsLogic.removable(three, three[1]))
        #expect(SettingsLogic.removable(three, three[2]))
        #expect(SettingsLogic.showsOnlyTwo(three, me: "a"))
        #expect(!SettingsLogic.showsOnlyTwo(all, me: "a"))
    }

    @Test func lastClaimedAndAlone() throws {
        let all = try LedgerSample.four()
        #expect(!SettingsLogic.lastClaimed(all, me: "a"))
        let meAndUnclaimed = [all[0], all[2]]
        #expect(SettingsLogic.lastClaimed(meAndUnclaimed, me: "a"))
        #expect(SettingsLogic.alone(meAndUnclaimed))
        #expect(!SettingsLogic.alone(all))
        let left = try LedgerSample.members(LedgerSample.member("a", "阿树", order: 1),
                                            LedgerSample.member("b", "小禾", order: 2, status: "left"))
        #expect(SettingsLogic.alone(left))
    }

    @Test func bookTitleAndMemberNameRules() {
        #expect(SettingsLogic.titleError("  ") == "写一个书名")
        #expect(SettingsLogic.titleError(String(repeating: "旅", count: 81)) == "书名最多 80 个字")
        #expect(SettingsLogic.titleError(String(repeating: "旅", count: 80)) == nil)
        #expect(SettingsLogic.nameError(" ") == "写一个名字")
        #expect(SettingsLogic.nameError(String(repeating: "名", count: 21)) == "名字最多 20 个字")
        #expect(SettingsLogic.nameError("阿\u{200B}树") == "名字里不能有换行、制表符或看不见的控制字符")
        #expect(SettingsLogic.nameError("团团") == nil)
    }

    @Test func pendingRemovalSentences() throws {
        let pending = #""pending_removal":{"requested_by_member_id":"a","requested_at":"2026-12-01T00:00:00Z"}"#
        let json = LedgerSample.member("c", "团团", order: 3).replacingOccurrences(of: #""pending_removal":null"#, with: pending)
        let members = try LedgerSample.four()
        let target: Member = try decodeSchema(json)
        #expect(SettingsLogic.pendingText(target, me: "a", members: members) == "你想把团团移出这本书，等另一位同行人同意")
        #expect(SettingsLogic.pendingText(target, me: "b", members: members) == "阿树想把团团移出这本书")
        #expect(SettingsLogic.pendingText(members[0], me: "a", members: members) == nil)
    }

    @Test func myOpenMarksAreMineAsPayerAndMarkedByMe() throws {
        let s: Settlement = try decodeSchema("""
        {"settled":false,"transfers":[
         {"id":null,"version":null,"status":"suggested","from_member_id":"a","to_member_id":"b","amount":{"amount":100,"currency":"CNY"}},
         {"id":"t1",\(Sample.stamp.replacingOccurrences(of: "\"me\"", with: "\"a\"")),"from_member_id":"a","to_member_id":"b","amount":{"amount":200,"currency":"CNY"},"status":"sent"},
         {"id":"t2",\(Sample.stamp.replacingOccurrences(of: "\"me\"", with: "\"b\"")),"from_member_id":"a","to_member_id":"c","amount":{"amount":300,"currency":"CNY"},"status":"sent"},
         {"id":"t3",\(Sample.stamp.replacingOccurrences(of: "\"me\"", with: "\"a\"")),"from_member_id":"a","to_member_id":"d","amount":{"amount":400,"currency":"CNY"},"status":"confirmed"}
        ]}
        """)
        #expect(SettingsLogic.myOpenMarks(s, me: "a").map(\.id) == ["t1"])
        #expect(SettingsLogic.myOpenMarks(nil, me: "a").isEmpty)
    }

    @Test func deletedNowWhenTheAnswerHasNoPendingRequest() throws {
        #expect(SettingsLogic.deletedNow(try SettingsSample.book()))
        #expect(!SettingsLogic.deletedNow(try SettingsSample.book(pending: "a")))
    }

    @Test func keepMineCarriesTheServersVersion() throws {
        let book = try SettingsSample.book(version: 3)
        guard case .renameBook(let b, let title) = SettingsWrite.renameBook(book, title: "新名字").on(version: 9) else {
            Issue.record("换了种类")
            return
        }
        #expect(b.version == 9 && title == "新名字")
        #expect(SettingsWrite.invite(enabled: true, rotate: false).on(version: 9) == .invite(enabled: true, rotate: false))
    }
}

@Suite @MainActor struct SettingsWriteTests {
    static func store(_ t: FakeTransport) -> (SettingsStore, AppEnvironment) {
        let env = EditBSample.env(t)
        return (SettingsStore(bookID: "b", env: env), env)
    }

    @Test func renameSendsIfMatchAndCSRFAndOffersUndo() async throws {
        let t = FakeTransport()
        let (store, env) = Self.store(t)
        t.reply("patchBook", .init(status: 200, body: #"{"id":"b",\#(Sample.stamp),"title":"新名字","start_date":"2026-12-10","end_date":"2026-12-14","timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","archived":false,"phase":"before","me":"a"}"#,
                                    headers: ["X-Change-Set": "cs9"]))
        let sent = await store.run(.renameBook(try SettingsSample.book(version: 3), title: " 新名字 "), key: "book-name",
                                   done: "已改书名", undoable: true)
        #expect(sent != nil)
        let (r, body) = try #require(t.requests.first)
        #expect(r.method == .patch && r.path == "/api/v1/books/b")
        #expect(SettingsSample.header(r, "If-Match") == "\"3\"")
        #expect(SettingsSample.header(r, "X-TP-CSRF") != nil)
        #expect(try EditBSample.json(body) as NSDictionary == ["title": "新名字"])
        #expect(env.toasts.current?.message == "已改书名")
        #expect(env.toasts.current?.undo != nil)
    }

    @Test func archiveAndLeaveCarryAnIdempotencyKey() async throws {
        let t = FakeTransport()
        let (store, _) = Self.store(t)
        let bookJSON = #"{"id":"b",\#(Sample.stamp),"title":"示例之旅","start_date":"2026-12-10","end_date":"2026-12-14","timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","archived":true,"phase":"before","me":"a"}"#
        t.reply("archiveBook", .init(status: 200, body: bookJSON))
        await store.run(.archive(try SettingsSample.book(version: 3)), key: "book", done: "已归档", undoable: true)
        let archive = try #require(t.requests.first)
        #expect(archive.0.path == "/api/v1/books/b/archive")
        #expect(SettingsSample.header(archive.0, "Idempotency-Key") != nil)
        #expect(SettingsSample.header(archive.0, "If-Match") == "\"3\"")

        let me = try LedgerSample.four()[0]
        t.reply("leaveBook", .init(status: 200, body: LedgerSample.member("a", "阿树", order: 1, status: "left")))
        let sent = await store.run(.leave(me), key: "member:a", done: "你已经退出这本书")
        #expect(sent == .member(try decodeSchema(LedgerSample.member("a", "阿树", order: 1, status: "left"))))
        let leave = try #require(t.requests.last)
        #expect(leave.0.path == "/api/v1/books/b/members/me/leave")
        #expect(SettingsSample.header(leave.0, "If-Match") == "\"1\"")
        #expect(SettingsSample.header(leave.0, "Idempotency-Key") != nil)
    }

    /// 删掉了这本书（同意删除、只有我一个时直接删）：不再重读这本书（每个请求都是 404，书的页面会以为书丢了，
    /// 回到我的旅书时说「找不到这一页」）。还在等别人同意的申请照常重读。
    @Test func aWriteThatDeletesTheBookDoesNotReadItAgain() async throws {
        let t = FakeTransport()
        let (store, _) = Self.store(t)
        var reread = 0
        store.refresh = { reread += 1 }
        let goneJSON = #"{"id":"b",\#(Sample.stamp),"title":"示例之旅","start_date":"2026-12-10","end_date":"2026-12-14","timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","archived":false,"phase":"before","me":"a"}"#
        t.reply("approveBookDeletion", .init(status: 200, body: goneJSON))
        #expect(await store.run(.approveDeletion(try SettingsSample.book(version: 3, pending: "b")), key: "deletion",
                                done: "已删除") != nil)
        t.reply("requestBookDeletion", .init(status: 200, body: goneJSON))
        #expect(await store.run(.requestDeletion(try SettingsSample.book(version: 3)), key: "deletion", done: "已删除") != nil)
        #expect(reread == 0)
        let pending = goneJSON.replacingOccurrences(
            of: #""me":"a"}"#, with: #""me":"a","pending_deletion":{"requested_by_member_id":"a","requested_at":"2026-12-01T00:00:00Z"}}"#)
        t.reply("requestBookDeletion", .init(status: 200, body: pending))
        #expect(await store.run(.requestDeletion(try SettingsSample.book(version: 3)), key: "deletion", done: "已发出") != nil)
        #expect(reread == 1)
    }

    @Test func inviteIsAPutWithoutVersionAndReplacesTheLink() async throws {
        let t = FakeTransport()
        let (store, env) = Self.store(t)
        t.reply("setInvite", .init(status: 200, body: #"{"enabled":true,"url":"/join/new-token"}"#))
        await store.run(.invite(enabled: true, rotate: true), key: "invite", done: "已换成新链接")
        let (r, body) = try #require(t.requests.first)
        #expect(r.method == .put && r.path == "/api/v1/books/b/invite")
        #expect(SettingsSample.header(r, "If-Match") == nil)
        #expect(try EditBSample.json(body) as NSDictionary == ["enabled": true, "rotate": true])
        #expect(SettingsLogic.inviteURL(store.invite.value, server: URL(string: "http://127.0.0.1:9"))?.absoluteString
                == "http://127.0.0.1:9/join/new-token")
        #expect(env.toasts.current?.undo == nil)
    }

    @Test func aConflictIsKeptAndUseMineResendsOnTheirVersion() async throws {
        let t = FakeTransport()
        let (store, _) = Self.store(t)
        let theirs = LedgerSample.member("c", "团团子", order: 3, claimed: false)
            .replacingOccurrences(of: #""version":1"#, with: #""version":4"#)
        t.reply("patchMember", .init(status: 409, body: SettingsSample.conflict(theirs)))
        let target = try LedgerSample.four()[2]
        #expect(await store.run(.renameMember(target, name: "团团"), key: "member:c", done: "已改名", undoable: true) == nil)
        let c = try #require(store.conflict)
        #expect(c.key == "member:c" && c.current.name == "团团子" && c.current.version == 4)

        t.reply("patchMember", .init(status: 200, body: LedgerSample.member("c", "团团", order: 3, claimed: false)))
        #expect(await store.useMine() != nil)
        #expect(SettingsSample.header(try #require(t.requests.last).0, "If-Match") == "\"4\"")
        #expect(store.conflict == nil)
    }

    @Test func offlineSaysTheStepNeedsTheNetwork() async throws {
        let t = FakeTransport()
        t.failWith = URLError(.notConnectedToInternet)
        let env = EditBSample.env(t)
        let store = SettingsStore(bookID: "b", env: env)
        #expect(await store.run(.addMember(name: "示例新人"), key: "add-member", done: "已加上") == nil)
        let message = try #require(env.toasts.current?.message)
        #expect(message == Copy.offline.needsNetwork || message == Copy.errorMessages["network"])
    }

    @Test func restoringADeletedBookSendsNoIfMatch() async throws {
        let t = FakeTransport()
        let api = makeAPI(t)
        t.reply("cancelBookDeletion", .init(status: 200, body: #"{"id":"b",\#(Sample.stamp),"title":"示例之旅","start_date":"2026-12-10","end_date":"2026-12-14","timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","archived":false,"phase":"before","me":"a"}"#))
        _ = try await SettingsAPI.cancelDeletion(bookID: "b", ifMatch: nil, api: api)
        let r = try #require(t.requests.first).0
        #expect(r.method == .delete && r.path == "/api/v1/books/b/deletion")
        #expect(SettingsSample.header(r, "If-Match") == nil)
        #expect(SettingsSample.header(r, "X-TP-CSRF") != nil)
    }
}

// MARK: - 邀请和认领（JoinPage.test、ClaimPage.test）、链接

@Suite @MainActor struct JoinTests {
    static let hosts: Set<String> = ["127.0.0.1", "travel.example.invalid"]

    @Test func parsesThePathsOfTheWebRouter() throws {
        func p(_ s: String) -> DeepLink? { DeepLink.parse(URL(string: s)!, hosts: Self.hosts) }
        #expect(p("https://travel.example.invalid/join/sample-invite-token") == .join(token: "sample-invite-token"))
        #expect(p("https://travel.example.invalid/join/abc/claim") == .claim(token: "abc"))
        #expect(p("https://travel.example.invalid/join/a%2Fb") == .join(token: "a/b"))
        #expect(p("http://127.0.0.1:5318/b/b1/settings") == .book(id: "b1", page: .settings))
        #expect(p("https://travel.example.invalid/b/b1") == .book(id: "b1", page: .today))
        #expect(p("https://travel.example.invalid/b/b1/days/2026-12-10") == .book(id: "b1", page: .day("2026-12-10")))
        #expect(p("https://travel.example.invalid/b/b1/days/2026-12-10/route") == .book(id: "b1", page: .route("2026-12-10")))
        #expect(p("https://travel.example.invalid/b/b1/days/2026-12-10/items/i1")
                == .book(id: "b1", page: .item(date: "2026-12-10", id: "i1")))
        #expect(p("https://travel.example.invalid/b/b1/items/i1") == .book(id: "b1", page: .itemByID("i1")))
        #expect(p("https://travel.example.invalid/b/b1/ledger/tax-refunds") == .book(id: "b1", page: .taxRefunds))
        #expect(p("https://travel.example.invalid/b/b1/book") == .book(id: "b1", page: .reader))
        #expect(p("https://travel.example.invalid/b/b1/book/pages") == .book(id: "b1", page: .bookPages))
        #expect(p("https://travel.example.invalid/b/b1/book/journal/2026-12-10") == .book(id: "b1", page: .journal("2026-12-10")))
        #expect(p("https://travel.example.invalid/b/b1/book/share") == .book(id: "b1", page: .shareSettings))
        #expect(p("https://travel.example.invalid/b/b1/book/other") == .book(id: "b1", page: .reader))
        #expect(p("https://travel.example.invalid/me/ai") == .connectAI)
        #expect(p("https://travel.example.invalid/") == .home)
        #expect(p("https://travel.example.invalid/new") == .newBook)
        let share = URL(string: "https://travel.example.invalid/s/tok")!
        #expect(DeepLink.parse(share, hosts: Self.hosts) == .share(share))
    }

    @Test func refusesOtherHostsSchemesAndUnknownPaths() {
        func p(_ s: String) -> DeepLink? { DeepLink.parse(URL(string: s)!, hosts: Self.hosts) }
        #expect(p("https://evil.example/join/abc") == nil)
        #expect(p("ftp://travel.example.invalid/join/abc") == nil)
        #expect(p("https://travel.example.invalid/join") == nil)
        #expect(p("https://travel.example.invalid/join/abc/other") == nil)
        #expect(p("https://travel.example.invalid/b/b1/nowhere") == nil)
        #expect(p("https://travel.example.invalid/me") == nil)
    }

    @Test func linksNeedingLoginWaitForIt() {
        let router = AppRouter()
        router.handle(.book(id: "b1", page: .settings), loggedIn: false)
        #expect(router.place == .home)
        #expect(router.pendingLink == .book(id: "b1", page: .settings))
        router.loggedIn()
        #expect(router.place == .book("b1"))
        #expect(router.pendingLink == nil)
    }

    @Test func anInviteOpensLoggedOutAndComesBackToClaimAfterLogin() {
        let router = AppRouter()
        router.handle(.join(token: "t"), loggedIn: false)
        #expect(router.place == .invite("t", .cover))
        router.wantsLogin = true
        router.loggedOut()
        #expect(router.place == .invite("t", .cover))
        router.wantsLogin = true
        router.loggedIn()
        #expect(router.place == .invite("t", .claim))
        #expect(!router.wantsLogin)
        // 没登录时直接打开认领那一步：先回到封面（网页 ClaimPage）。
        router.handle(.claim(token: "u"), loggedIn: false)
        #expect(router.place == .invite("u", .cover))
    }

    /// 登录着打开别处来的认领链接：也先到封面，不会没点「加入」就进了一本书（认领那一步可能直接加入）。
    @Test func anOutsideClaimLinkNeverJoinsWithoutATap() {
        let router = AppRouter()
        router.handle(.claim(token: "u"), loggedIn: true)
        #expect(router.place == .invite("u", .cover))
        // 封面上点了「加入」（`openInvite(step: .claim)`）才到认领那一步。
        router.openInvite("u", step: .claim)
        #expect(router.place == .invite("u", .claim))
    }

    @Test func leavingABookGoesHomeWithTheMarksAndForgetsTheBook() {
        let router = AppRouter()
        var forgot: String?
        router.onLeftBook = { forgot = $0 }
        router.open(book: "b1")
        let left = LeftBook(bookID: "b1", title: "示例之旅", money: MoneyBook(localCurrency: "JPY", settleCurrency: "CNY"),
                            names: [:], marks: [])
        router.left(book: "b1", marks: left)
        #expect(router.place == .home && forgot == "b1" && router.leftBook == left && router.booksChanged == 1)
    }

    @Test func coverWords() {
        #expect(InviteCopy.invitedBy("小禾") == "小禾 邀请你一起去")
        #expect(InviteCopy.invitedBy("") == "有人邀请你一起去")
        #expect(InviteCopy.span(start: "2026-12-10", end: "2026-12-14") == "12/10 周四 – 12/14 周一 · 4 晚")
        #expect(InviteCopy.span(start: "2026-12-10", end: "2026-12-10") == "12/10 周四 · 当天往返")
        #expect(InviteCopy.alreadyIn(["阿树", "小禾"]) == "阿树、小禾已经在书里了")
        #expect(InviteCopy.alreadyIn([]) == "")
    }

    @Test func claimWords() throws {
        let tuan: UnclaimedMember = try decodeSchema(#"{"id":"c","name":"团团","color":2}"#)
        #expect(InviteCopy.hint(picked: nil, asNew: false, me: "新朋友") == "点一个选项继续。")
        #expect(InviteCopy.hint(picked: tuan, asNew: false, me: "新朋友") == "认领后，书里的“团团”就是你。别人会在动态里看到“团团加入了”。")
        #expect(InviteCopy.hint(picked: nil, asNew: true, me: "新朋友") == "会把“新朋友”加进同行人，其他名字继续等人认领。")
        #expect(InviteCopy.enter(picked: nil, me: "新朋友", busy: false) == "以 新朋友 的身份进入")
        #expect(InviteCopy.enter(picked: tuan, me: "新朋友", busy: false) == "我是团团，进入旅书")
        #expect(InviteCopy.enter(picked: tuan, me: "新朋友", busy: true) == "正在进入…")
    }

    @Test func acceptClaimsANameOrJoinsAndTellsWhenTaken() async throws {
        let t = FakeTransport()
        let store = InviteStore(token: "tok", env: EditBSample.env(t))
        let tuan: UnclaimedMember = try decodeSchema(#"{"id":"c","name":"团团","color":2}"#)
        t.reply("acceptInvite", .init(status: 200, body: #"{"book_id":"b","member_id":"c"}"#))
        #expect(await store.accept(tuan) == .joined("b"))
        let (r, body) = try #require(t.requests.first)
        #expect(r.path == "/api/v1/invites/tok/accept")
        #expect(SettingsSample.header(r, "X-TP-CSRF") != nil && SettingsSample.header(r, "Idempotency-Key") != nil)
        #expect(try EditBSample.json(body) as NSDictionary == ["member_id": "c"])

        t.reply("acceptInvite", .init(status: 201, body: #"{"book_id":"b","member_id":"n"}"#))
        #expect(await store.accept(nil) == .joined("b"))
        #expect(try EditBSample.json(t.requests.last?.1) as NSDictionary == [:])

        t.reply("acceptInvite", .init(status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"member_already_claimed"}}}"#))
        #expect(await store.accept(tuan) == .taken)
    }
}
