import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// NNK-55：换了人登录以后，上一个人的「撤回」和小票不发；撤回过的一页再加一次是真的加上。
@Suite(.timeLimit(.minutes(1))) @MainActor struct ReviewLeftoverTests {
    let t = FakeTransport()
    static let changed = ["X-Change-Set": "cs-1"]

    func count(_ suffix: String) -> Int { t.requests.count { $0.0.path?.hasSuffix(suffix) == true } }

    /// 点「撤回」之前换了人：不发。点了以后、等回答时才换的：结果不给新的人看，也不替他重读。
    func expectUndoStaysMine(_ env: AppEnvironment, before: Bool) async throws {
        let undo = try #require(env.toasts.current?.undo), said = env.toasts.current?.message
        if before {
            env.outbox.owner = { "u2" }
        } else {
            t.onRequest = { op in if op == "revertChangeSet" { await MainActor.run { env.outbox.owner = { "u2" } } } }
        }
        let sent = t.requests.count
        await undo()
        #expect(count("/revert") == (before ? 0 : 1))
        #expect(t.requests.count == sent + (before ? 0 : 1), "替新的人重读了")
        #expect(env.toasts.current?.message == said, "给新的人看了结果")
    }

    // MARK: - 1 配图

    /// 只补没读到的：读到的不再读一遍，已经删掉的（404）也不读。
    @Test func onlyThePhotosThatDidNotLoadAreReadAgain() async {
        let store = ItineraryStore(bookID: "b", env: LedgerSafetyTests().env(t)), failing = Mutex(true)
        t.respond = { request, _ in
            let id = request.path?.split(separator: "/").last.map(String.init) ?? ""
            if id == "gone" { return PagesSample.error(404, "not_found") }
            if id == "p2", failing.withLock({ $0 }) { return PagesSample.error(503, "unavailable") }
            return .init(status: 200, body: EditBSample.attachment(id, role: "photo"))
        }
        let ids = ["p1", "p2", "gone"]
        await ItineraryStore.loadAll(ids.map(store.attachment))
        #expect(ids.map { store.attachment($0).value != nil } == [true, false, false])
        failing.withLock { $0 = false }
        let before = t.requests.count
        await store.loadMissing(ids)
        #expect(t.requests.dropFirst(before).map { $0.0.path } == ["/api/v1/books/b/attachments/p2"])
        #expect(store.attachment("p2").value != nil)
        await store.loadMissing(ids)
        #expect(t.requests.count == before + 1)
    }

    // MARK: - 2 撤回

    @Test(arguments: [true, false]) func aBookingUndoStaysMine(_ before: Bool) async throws {
        let tests = BookingsStoreWriteTests()
        let (store, env, booking) = try await tests.loaded(t)
        t.reply("claimBooking", .init(status: 200, body: BookingsStoreWriteTests.rowJSON, headers: Self.changed))
        await store.run(booking, .claim, env: env, overview: tests.overview())
        try await expectUndoStaysMine(env, before: before)
    }

    @Test(arguments: [true, false]) func aNewBookingsUndoStaysMine(_ before: Bool) async throws {
        let tests = BookingsStoreWriteTests()
        let (store, env, _) = try await tests.loaded(t)
        t.reply("createBooking", .init(status: 201, body: BookingsStoreWriteTests.rowJSON, headers: Self.changed))
        #expect(await store.create(.init(title: "办电话卡"), env: env, overview: tests.overview()) == nil)
        try await expectUndoStaysMine(env, before: before)
    }

    @Test(arguments: [true, false]) func aChoicesUndoStaysMine(_ before: Bool) async throws {
        let tests = ChoiceWriteTests()
        let (store, env, item) = try await tests.store(t)
        t.reply("chooseCandidate", .init(status: 200, body: ChoiceWriteTests.itemJSON, headers: Self.changed))
        #expect(await store.choose(item, item.candidates?.first, env: env, overview: try tests.overview()))
        try await expectUndoStaysMine(env, before: before)
    }

    /// 账本的转账、汇率、退税和一笔账共用一个撤回（`LedgerStore.undo`）。
    @Test(arguments: [true, false]) func aLedgerUndoStaysMine(_ before: Bool) async throws {
        let env = LedgerSafetyTests().env(t), ledger = LedgerStore(bookID: "b", env: env)
        t.reply("setRate", .init(status: 200, headers: Self.changed))
        env.toasts.show("已保存", undo: ledger.undo("cs-1", env: env))
        try await expectUndoStaysMine(env, before: before)
    }

    // MARK: - 3 小票

    /// 取凭据的那一刻换了人（`next`）。
    private actor SwitchingAuth: AuthProvider {
        let onUpload: @Sendable () async -> Void
        init(_ onUpload: @escaping @Sendable () async -> Void) { self.onUpload = onUpload }
        func authorize(_ request: inout HTTPRequest) async {
            if request.path?.hasSuffix("/attachments") == true { await onUpload() }
        }
        func observe(_ response: HTTPResponse, for request: HTTPRequest) async {}
        func hasCredential() async -> Bool { true }
        func invalidate() async {}
    }

    @Test func theSheetsReceiptIsNotSentAsTheNextPerson() async throws {
        let me = Mutex("u1")
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        let env = AppEnvironment(config: config, network: NetworkState(startMonitoring: false),
                                 api: makeAPI(t, auth: SwitchingAuth { me.withLock { $0 = "u2" } }),
                                 cache: LocalCache.make(inMemory: true))
        env.outbox.owner = { me.withLock { $0 } }
        t.reply("createExpense", OutboxLiveTests.created("e1", amount: 1200))
        t.reply("uploadAttachment", .init(status: 201, body: LedgerServer.attachment))
        let model = ExpenseSheetModel(request: .create(ExpensePrefill()), book: try SettingsSample.book(),
                                      members: try LedgerSample.four(), today: "2026-12-11")
        model.values.amount = "1200"
        model.receipt = LedgerSafetyTests.photo
        await model.submit(ledger: LedgerStore(bookID: "b", env: env), env: env) {}
        #expect(count("/expenses") == 1)
        #expect(count("/attachments") == 0, "小票用新的人的身份发出去了")
    }

    // MARK: - 4 自由页面

    /// 一个记得幂等键的服务端：同一个键回第一次的结果，不管那一页还在不在。
    private final class PageServer: Sendable {
        private let state = Mutex((pages: [String: String](), byKey: [String: String](), loseNext: true, down: false))
        var titles: [String] { state.withLock { $0.pages.values.sorted() } }
        func remove() { state.withLock { $0.pages = [:] } }
        func listDown(_ down: Bool) { state.withLock { $0.down = down } }

        func answer(_ request: HTTPRequest, _ op: String) -> FakeTransport.Reply? {
            state.withLock { s in
                switch op {
                case "listPages":
                    if s.down { return PagesSample.error(503, "unavailable") }
                    let all = s.pages.sorted { $0.key < $1.key }.map { PagesSample.pageJSON($0.key, $0.value) }
                    return .init(status: 200, body: #"{"items":[\#(all.joined(separator: ","))]}"#)
                case "createPage":
                    let key = EditBSample.header(request, "Idempotency-Key") ?? ""
                    let id = s.byKey[key] ?? "p\(s.byKey.count + 1)"
                    if s.byKey[key] == nil { (s.byKey[key], s.pages[id]) = (id, "留意") }
                    if s.loseNext {
                        s.loseNext = false
                        return PagesSample.error(503, "unavailable")
                    }
                    return PagesSample.written(201, PagesSample.pageJSON(id, "留意"))
                default: return nil
                }
            }
        }
    }

    @Test func aPageTakenBackElsewhereIsReallyAddedAgain() async throws {
        let server = PageServer(), env = LedgerSafetyTests().env(t), store = BookPagesStore(bookID: "b", env: env)
        t.respond = { server.answer($0, $1) }
        let body = PageForm.newBody(.init(title: "留意"))
        guard case .failed = await store.run(.create(body)) else { Issue.record("第一次的回答应该丢了"); return }
        #expect(server.titles == ["留意"])
        // 在「动态」里撤回了它，再加一模一样的一页。
        server.remove()
        #expect(await store.run(.create(body)) == .done)
        #expect(server.titles == ["留意"], "说加上了，其实没有")
        #expect(store.list.value?.items.map(\.id) == ["p2"])
    }

    /// 没被撤回的：再点一次还是那一页，不多加。
    @Test func aPageWhoseAnswerWasLostIsNotAddedTwice() async throws {
        let server = PageServer(), env = LedgerSafetyTests().env(t), store = BookPagesStore(bookID: "b", env: env)
        t.respond = { server.answer($0, $1) }
        let body = PageForm.newBody(.init(title: "留意"))
        _ = await store.run(.create(body))
        // 核对不了的不说加上了，再点还是同一个键。
        server.listDown(true)
        guard case .failed = await store.run(.create(body)) else { Issue.record("没核对就说加上了"); return }
        server.listDown(false)
        #expect(await store.run(.create(body)) == .done)
        #expect(server.titles == ["留意"] && store.list.value?.items.map(\.id) == ["p1"])
    }
}
