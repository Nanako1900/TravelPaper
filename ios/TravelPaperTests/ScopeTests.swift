import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// 改范围（E-2）：规则照网页 PR #79（pages/connect-ai/scopeForm.ts、ScopeSheet.tsx），测试对着 ScopeSheet.test.tsx 里
/// 没见过的书、收回权限、撤回、晚到的回答这几组。
@Suite(.timeLimit(.minutes(1))) @MainActor struct ScopeTests {
    /// 站点上的一条连接和我的旅书；别的设备能改它们，书的列表可以读不到。
    final class Site: Sendable {
        struct State {
            var books = ["b", "w"]
            var scope = ["b"], access = "write", create = true, hold = false, version = 1
            var booksDown = false
            var patches: [String] = []
        }

        let state: Mutex<State>
        init(_ change: (inout State) -> Void = { _ in }) {
            var s = State()
            change(&s)
            state = Mutex(s)
        }

        var now: State { state.withLock { $0 } }
        func change(_ f: @Sendable (inout State) -> Void) { state.withLock { f(&$0) } }
        /// 别的设备存了一次。
        func otherDevice(_ f: @Sendable (inout State) -> Void) {
            state.withLock { f(&$0); $0.version += 1 }
        }

        private static func json(_ s: State) -> String {
            SettingsSample.connectionJSON(books: s.scope, access: s.access, create: s.create, hold: s.hold, version: s.version)
        }

        func answer(_ request: HTTPRequest, _ op: String, _ body: String?) -> FakeTransport.Reply? {
            state.withLock { s in
                switch op {
                case "listAIConnections": return .init(status: 200, body: #"{"items":[\#(Self.json(s))],"next_cursor":null}"#)
                case "listBooks":
                    if s.booksDown { return PagesSample.error(503, "unavailable") }
                    let items = s.books.map {
                        #"{"id":"\#($0)",\#(Sample.stamp),"title":"书\#($0)","start_date":"2026-12-10","end_date":"2026-12-14","timezone":"Asia/Tokyo","local_currency":"JPY","settle_currency":"CNY","archived":false,"phase":"before","me":"a","deleted_at":null,"members":[{"id":"a","name":"阿树","color":0,"claimed":true,"avatar_url":null}]}"#
                    }
                    return .init(status: 200, body: #"{"items":[\#(items.joined(separator: ","))],"next_cursor":null}"#)
                case "patchAIConnection":
                    guard SettingsSample.header(request, "If-Match") == "\"\(s.version)\"" else {
                        return .init(status: 409, body: SettingsSample.conflict(Self.json(s)))
                    }
                    guard let p = try? EditBSample.json(body) else { return nil }
                    if let v = p["book_ids"] as? [String] { s.scope = v }
                    if let v = p["access"] as? String { s.access = v }
                    if let v = p["can_create_books"] as? Bool { s.create = v }
                    if let v = p["hold_changes"] as? Bool { s.hold = v }
                    s.version += 1
                    s.patches.append(p.keys.sorted().joined(separator: ","))
                    return .init(status: 200, body: Self.json(s))
                default: return nil
                }
            }
        }
    }

    let t = FakeTransport()

    /// 打开连接 AI 页，再打开改范围。
    func open(_ site: Site, loadBooks: Bool = true) async throws -> (ScopeEditor, AIConnectionsStore, AppEnvironment) {
        t.respond = { [unowned t] request, op in site.answer(request, op, t.requests.last { $0.0 == request }?.1) }
        let env = EditBSample.env(t), store = AIConnectionsStore(env: env)
        await store.load()
        return (try editor(store), store, env)
    }

    func editor(_ store: AIConnectionsStore) throws -> ScopeEditor {
        let sheet = AISheet(kind: .scope, conn: try #require(store.items.first))
        store.sheet = sheet
        return ScopeEditor(sheet.conn, store: store) { store.sheet?.id == sheet.id }
    }

    func said(_ env: AppEnvironment) -> String? { env.toasts.current?.message }
    func undoOffered(_ env: AppEnvironment) -> Bool { env.toasts.current?.undo != nil }

    // MARK: - 只发我改过的

    @Test func sendsOnlyWhatChanged() async throws {
        let site = Site(), (e, _, env) = try await open(site)
        e.change { $0.toggle(book: "w") }
        #expect(e.form.patch == .init(bookIds: ["b", "w"]))
        e.change { $0.toggle(book: "w") }
        #expect(await e.save())
        #expect(site.now.patches.isEmpty && said(env) == Copy.itinerary.editor.noChange)
        e.change { $0.pick(.read) }
        #expect(e.form.patch == .init(access: .read, canCreateBooks: false))
        #expect(await e.save())
        #expect(site.now.access == "read" && !site.now.create && site.now.scope == ["b"])
        #expect(said(env) == "范围已保存" && undoOffered(env))
        await env.toasts.current?.undo?()
        #expect(site.now.access == "write" && site.now.create && said(env) == "已改回去")
    }

    /// 别的设备收回了写权限，我只改了书：「还是用我的」不把它又放开。
    @Test func whatIDidNotTouchFollowsThem() async throws {
        let site = Site(), (e, _, env) = try await open(site)
        site.otherDevice { ($0.access, $0.create) = ("read", false) }
        e.change { $0.toggle(book: "w") }
        #expect(await e.save() == false)
        #expect(e.form.theirs?.access == .read && e.form.fields.access == .read && !undoOffered(env))
        // 「保存」不是选择：再问一次。
        #expect(await e.save() == false)
        #expect(site.now.patches.isEmpty)
        #expect(await e.useMine())
        #expect(site.now.access == "read" && site.now.scope == ["b", "w"] && site.now.patches == ["book_ids"])
    }

    /// 我只勾了「能替我开新书」，对方改成了只读：不替我放开「可以改」，让我自己选。
    @Test func openingBooksNeverImpliesWriting() async throws {
        let site = Site { $0.create = false }, (e, _, _) = try await open(site)
        site.otherDevice { $0.access = "read" }
        e.change { $0.toggleCanCreate() }
        #expect(await e.save() == false)
        #expect(e.form.fields.access == .read)
        // 我开始时是「可以改」，跟着对方成了只读：没有要发的，表单从对方的那一份重新开始。
        #expect(await e.useMine() == false)
        #expect(site.now.patches.isEmpty && site.now.access == "read" && e.form.theirs == nil)
    }

    @Test func useTheirsStartsOver() async throws {
        let site = Site(), (e, _, _) = try await open(site)
        site.otherDevice { $0.scope = ["w"] }
        e.change { $0.pick(.read) }
        #expect(await e.save() == false)
        e.useTheirs()
        #expect(e.form.fields == .init(e.form.base) && e.form.base.bookIds == ["w"] && e.form.theirs == nil)
        #expect(site.now.patches.isEmpty)
    }

    // MARK: - 等回答的时候锁着

    @Test func nothingChangesWhileItIsBeingSaved() async throws {
        let site = Site { ($0.access, $0.create) = ("read", false) }, (e, _, _) = try await open(site), gate = Gate()
        t.onRequest = { op in if op == "patchAIConnection" { await gate.pass() } }
        e.change { $0.pick(.write) }
        let saving = Task { await e.save() }
        await gate.arrived()
        #expect(e.busy)
        e.change { $0.pick(.read) }
        #expect(e.form.fields.access == .write, "没有存下的改动看起来改上了")
        await gate.release()
        #expect(await saving.value && !e.busy)
        #expect(site.now.access == "write")
    }

    // MARK: - 没见过的书

    /// 范围里有列表上还没有的书：不放开，先让人看到它，再存一次才存。
    @Test func anUnseenBookIsShownBeforeAccessIsGiven() async throws {
        let site = Site { ($0.access, $0.create, $0.scope) = ("read", false, ["b", "n"]) }
        let (e, _, env) = try await open(site)
        site.change { $0.books = ["b", "w", "n"] }
        e.change { $0.pick(.write) }
        #expect(await e.save() == false)
        #expect(said(env) == Copy.ai.scope.booksUpdated && site.now.access == "read" && e.books.map(\.id) == ["b", "w", "n"])
        #expect(await e.save())
        #expect(site.now.access == "write" && site.now.scope == ["b", "n"])
    }

    /// 重新读过也没有它：是我已经不在的书，AI 也碰不到，不拦。
    @Test func aBookIAmNoLongerInDoesNotStopMe() async throws {
        let site = Site { ($0.access, $0.create, $0.scope) = ("read", false, ["b", "gone"]) }
        let (e, _, env) = try await open(site)
        e.change { $0.pick(.write) }
        #expect(await e.save())
        #expect(site.now.access == "write" && undoOffered(env))
    }

    /// 书的列表读不到：放开不了，收回可以；撤回会把没见过的书重新放开，不给。
    @Test func withoutTheBooksAccessIsOnlyTakenBack() async throws {
        let site = Site { $0.booksDown = true }, (e, store, env) = try await open(site)
        e.change { $0.pick(.read) }
        #expect(await e.save())
        #expect(site.now.access == "read" && said(env) == "范围已保存" && !undoOffered(env))
        let again = try editor(store)
        again.change { $0.pick(.write) }
        #expect(await again.save() == false)
        #expect(site.now.access == "read" && said(env) == Copy.ai.scope.booksUnread)
    }

    /// 冲突以后列表也读不到：只收回的照样可以选「还是用我的」，不给撤回；带着书的要先看到书，不出「还是用我的」。
    @Test(arguments: [false, true]) func afterAConflictOnlyTakingBackSkipsTheList(_ booksToo: Bool) async throws {
        let site = Site(), (e, _, env) = try await open(site)
        site.otherDevice { $0.scope = ["b", "n"] }
        site.change { $0.booksDown = true }
        e.change { $0.pick(.read) }
        if booksToo { e.change { $0.toggle(book: "w") } }
        #expect(await e.save() == false)
        #expect((e.form.theirs != nil) == !booksToo)
        if booksToo {
            #expect(said(env) == Copy.ai.scope.booksUnread && site.now.access == "write")
        } else {
            #expect(await e.useMine())
            #expect(site.now.access == "read" && site.now.scope == ["b", "n"] && !undoOffered(env))
        }
    }

    // MARK: - 晚到的回答

    /// 等的时候关掉了、又打开一次：成功不收起后来的面板，冲突另说一句，不落到后来的面板上。
    @Test(arguments: [false, true]) func aLateAnswerLeavesTheNextSheetAlone(_ conflict: Bool) async throws {
        let site = Site(), (e, store, env) = try await open(site), gate = Gate()
        t.onRequest = { op in if op == "patchAIConnection" { await gate.pass() } }
        if conflict { site.otherDevice { $0.hold = true } }
        e.change { $0.pick(.read) }
        let saving = Task { await e.save() }
        await gate.arrived()
        let next = try editor(store), open = store.sheet?.id
        await gate.release()
        #expect(await saving.value == false)
        #expect(store.sheet?.id == open && next.form.theirs == nil)
        #expect(said(env) == (conflict ? Copy.errorCopy.conflictLate : "范围已保存"))
        #expect(site.now.access == (conflict ? "write" : "read"))
    }

    /// 等的时候换了人登录：什么也不说；「撤回」也不替他发。
    @Test func nothingIsSentOrSaidForTheNextPerson() async throws {
        let site = Site(), (e, _, env) = try await open(site)
        e.change { $0.pick(.read) }
        #expect(await e.save())
        env.outbox.owner = { "u2" }
        await env.toasts.current?.undo?()
        #expect(site.now.access == "read" && said(env) == "范围已保存")
    }
}
