import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 账本上的写入（useTransferActions、RateSheet、useRefundActions）：带对的头，成功后整本账重新读、能撤回，
/// 版本冲突时留着对方的版本，其他错误一句中文。
@Suite @MainActor struct LedgerStoreWriteTests {
    static let stored = #""book_id":"b","created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","amount":{"amount":114202,"currency":"CNY"}"#

    static func transfer(_ id: String, from: String, to: String, status: String, version: Int, by: String) -> String {
        #"{"id":"\#(id)",\#(stored),"version":\#(version),"updated_by_member_id":"\#(by)","from_member_id":"\#(from)","to_member_id":"\#(to)","status":"\#(status)"}"#
    }

    static func conflict(_ current: String) -> String {
        #"{"error":{"code":"version_conflict","message":"x","details":{"current":\#(current)}}}"#
    }

    func env(_ t: FakeTransport) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                              cache: LocalCache.make(inMemory: true))
    }

    func header(_ r: HTTPRequest, _ name: String) -> String? { r.headerFields[HTTPField.Name(name)!] }

    /// 请求体去掉空白（生成的代码把 JSON 排得好看）。
    func compact(_ s: String) -> String { s.filter { !$0.isWhitespace } }

    func request(_ t: FakeTransport, _ suffix: String) -> HTTPRequest? {
        t.requests.last { $0.0.path?.contains(suffix) == true }?.0
    }

    let suggested = LedgerTransfer(id: nil, from: "a", to: "b", amount: .init(amount: 114_202, currency: "CNY"),
                                   status: .suggested, version: nil, updatedBy: nil)

    @Test func markSendsTheTransferWithCSRFAndAnIdempotencyKeyThenOffersUndo() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        t.reply("markTransferSent", .init(status: 201, body: Self.transfer("t1", from: "a", to: "b", status: "sent",
                                                                            version: 1, by: "a"),
                                          headers: ["X-Change-Set": "cs-1"]))
        let outcome = await store.transfer("row", .mark(suggested, onBehalfOf: nil), env: env)
        #expect(outcome == .saved)
        #expect(store.pendingKey == nil)
        #expect(env.toasts.current?.message == "已标为已转")
        #expect(env.toasts.current?.undo != nil)
        let r = try #require(request(t, "/transfers"))
        #expect(r.method == .post)
        #expect(header(r, "X-TP-CSRF") == APIClient.csrfFromSession)
        #expect(header(r, "Idempotency-Key")?.isEmpty == false)
        #expect(header(r, "If-Match") == nil)
        let body = compact(try #require(t.requests.last { $0.0.path?.hasSuffix("/transfers") == true }?.1))
        #expect(body.contains(#""from_member_id":"a""#) && body.contains(#""amount":114202"#))
        // 写完整本账重新读。
        #expect(t.requests.contains { $0.0.path?.hasSuffix("/balances") == true })
        #expect(t.requests.contains { $0.0.path?.hasSuffix("/settlement") == true })
    }

    @Test func aTransferThatEndsConfirmedSaysItIsSettledAndOffersNoUndo() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        t.reply("markTransferSent", .init(status: 201, body: Self.transfer("t1", from: "a", to: "c", status: "confirmed",
                                                                            version: 1, by: "a"),
                                          headers: ["X-Change-Set": "cs-1"]))
        await store.transfer("row", .mark(suggested, onBehalfOf: nil), env: env)
        #expect(env.toasts.current?.message == "已标为已转，这笔结清了")
        #expect(env.toasts.current?.undo == nil)
    }

    @Test func confirmSendsTheVersionSeenAndAConflictKeepsBothVersions() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        let x = LedgerTransfer(id: "t1", from: "b", to: "a", amount: .init(amount: 114_202, currency: "CNY"),
                               status: .sent, version: 2, updatedBy: "b")
        let theirs = Self.transfer("t1", from: "b", to: "a", status: "confirmed", version: 3, by: "a")
        t.reply("confirmTransfer", .init(status: 409, body: Self.conflict(theirs)))
        #expect(await store.transfer("t1", .confirm(x, onBehalfOf: nil), env: env) == .conflict)
        let r = try #require(request(t, "/transfers/t1/confirm"))
        #expect(header(r, "If-Match") == "\"2\"")
        #expect(header(r, "Idempotency-Key")?.isEmpty == false)
        let c = try #require(store.transferConflict)
        #expect(c.key == "t1")
        #expect(c.theirs.status == .confirmed && c.theirs.version == 3)
        // 「还是确认」：在对方的版本上再写一次。
        t.reply("confirmTransfer", .init(status: 200, body: theirs))
        await store.useMineTransfer(env: env)
        #expect(header(try #require(request(t, "/transfers/t1/confirm")), "If-Match") == "\"3\"")
        #expect(store.transferConflict == nil)
        #expect(env.toasts.current?.message == "已确认收到")
        #expect(env.toasts.current?.undo == nil)
    }

    @Test func cancelIsADeleteWithIfMatchAndAForbiddenOneSaysWhoMayTakeItBack() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        let x = LedgerTransfer(id: "t1", from: "a", to: "b", amount: .init(amount: 1, currency: "CNY"), status: .sent,
                               version: 4, updatedBy: "a")
        t.reply("cancelTransfer", .init(status: 403, body: #"{"error":{"code":"forbidden","message":"x","details":{}}}"#))
        let outcome = await store.transfer("t1", .cancel(x, onBehalfOf: nil), env: env)
        #expect(outcome == .failed("只有付款人、标记的人能撤回这笔已转；付款人离开后，书里的人也可以。"))
        let r = try #require(request(t, "/transfers/t1"))
        #expect(r.method == .delete)
        #expect(header(r, "If-Match") == "\"4\"")
        #expect(env.toasts.current?.message == "只有付款人、标记的人能撤回这笔已转；付款人离开后，书里的人也可以。")
        t.reply("cancelTransfer", .init(status: 204, body: nil, headers: ["X-Change-Set": "cs-9"]))
        #expect(await store.transfer("t1", .cancel(x, onBehalfOf: "小禾"), env: env) == .saved)
        #expect(env.toasts.current?.message == "已替小禾撤回已转")
        #expect(env.toasts.current?.undo != nil)
    }

    @Test func undoRevertsTheWholeChangeSetAndReadsTheLedgerAgain() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        t.reply("markTransferSent", .init(status: 201, body: Self.transfer("t1", from: "a", to: "b", status: "sent",
                                                                            version: 1, by: "a"),
                                          headers: ["X-Change-Set": "cs-1"]))
        await store.transfer("row", .mark(suggested, onBehalfOf: nil), env: env)
        let undo = try #require(env.toasts.current?.undo)
        t.reply("revertChangeSet", .init(status: 200, body: #"{"change_set":null,"results":[{"op_id":"o1","outcome":"reverted","reason":null}]}"#))
        let before = t.requests.filter { $0.0.path?.hasSuffix("/balances") == true }.count
        await undo()
        #expect(request(t, "/changes/cs-1/revert")?.method == .post)
        #expect(t.requests.filter { $0.0.path?.hasSuffix("/balances") == true }.count == before + 1)
    }

    @Test func otherErrorsSayWhatWentWrongInChinese() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        t.reply("markTransferSent", .init(status: 409, body: #"{"error":{"code":"book_archived","message":"x","details":{}}}"#))
        let outcome = await store.transfer("row", .mark(suggested, onBehalfOf: nil), env: env)
        guard case .failed(let text) = outcome else { Issue.record("expected failed, got \(outcome)"); return }
        #expect(text == Copy.errorMessages["book_archived"])
        #expect(store.transferConflict == nil, "标为已转没有版本，不会有冲突")
    }

    // MARK: - 汇率

    static let rate = #"{"currency":"JPY","rate":"0.05","version":3,"updated_by_member_id":"b","updated_at":"2026-12-01T00:00:00Z"}"#

    @Test func changingARateSendsIfMatchAndAFirstOneDoesNot() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        let current: Rate = try decodeSchema(Self.rate.replacingOccurrences(of: #""version":3"#, with: #""version":2"#))
        t.reply("setRate", .init(status: 200, body: Self.rate, headers: ["X-Change-Set": "cs-r"]))
        #expect(await store.setRate("JPY", rate: "0.05", current: current, env: env) == .saved)
        let r = try #require(request(t, "/rates/JPY"))
        #expect(r.method == .put)
        #expect(header(r, "If-Match") == "\"2\"")
        #expect(env.toasts.current?.message == "汇率已改，全书重算了")
        #expect(env.toasts.current?.undo != nil)
        t.reply("setRate", .init(status: 201, body: Self.rate.replacingOccurrences(of: "JPY", with: "USD")))
        #expect(await store.setRate("USD", rate: "7.1", current: nil, env: env) == .saved)
        #expect(header(try #require(request(t, "/rates/USD")), "If-Match") == nil)
        let sent = compact(try #require(t.requests.last { $0.0.path?.hasSuffix("/rates/USD") == true }?.1))
        #expect(sent.contains(#""rate":"7.1""#))
    }

    @Test func aRateAgreedMeanwhileIsAConflictWithTheRateThatWon() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        t.reply("setRate", .init(status: 409, body: Self.conflict(Self.rate)))
        guard case .conflict(let theirs) = await store.setRate("JPY", rate: "0.06", current: nil, env: env) else {
            Issue.record("expected conflict"); return
        }
        #expect(theirs.rate == "0.05" && theirs.version == 3)
        // 没带 current 的 409：读一遍现在的汇率。
        t.reply("setRate", .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"x","details":{}}}"#))
        t.reply("listRates", .init(status: 200, body: #"{"settle_currency":"CNY","rates":[\#(Self.rate)],"missing":[]}"#))
        guard case .conflict(let now) = await store.setRate("JPY", rate: "0.06", current: nil, env: env) else {
            Issue.record("expected conflict after reading the rates"); return
        }
        #expect(now.version == 3)
    }

    // MARK: - 退税

    @Test func aRefundStepPatchesTheExpenseWithIfMatchAndCanBeUndone() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        let e = try LedgerSample.expense("e1", refund: LedgerSample.refund(status: "customs_confirmed"))
        t.reply("patchExpense", .init(status: 200, body: LedgerSample.expenseJSON("e1", refund: LedgerSample.refund(status: "refunded")),
                                      headers: ["X-Change-Set": "cs-e"]))
        let step = TaxRefundLogic.Step(status: .refunded, refunded: .init(amount: 400, currency: "JPY"))
        #expect(await store.refundStep(e, step, env: env) == .saved)
        let r = try #require(request(t, "/expenses/e1"))
        #expect(r.method == .patch)
        #expect(header(r, "If-Match") == "\"1\"")
        #expect(header(r, "X-TP-CSRF") == APIClient.csrfFromSession)
        let body = compact(try #require(t.requests.last { $0.0.path?.hasSuffix("/expenses/e1") == true }?.1))
        #expect(body.contains(#""status":"refunded""#) && body.contains(#""amount":400"#))
        #expect(env.toasts.current?.message == "已标为到账")
        #expect(env.toasts.current?.undo != nil)
    }

    @Test func aRefundConflictKeepsBothVersionsAndMineGoesOnTopOfTheirs() async throws {
        let t = FakeTransport()
        let env = env(t)
        let store = LedgerStore(bookID: "b", env: env)
        let e = try LedgerSample.expense("e1", refund: LedgerSample.refund())
        let theirsJSON = LedgerSample.expenseJSON("e1", refund: LedgerSample.refund(status: "customs_confirmed"), version: 5)
        t.reply("patchExpense", .init(status: 409, body: Self.conflict(theirsJSON)))
        #expect(await store.refundStep(e, .init(status: .failed), env: env) == .conflict)
        let c = try #require(store.refundConflict)
        #expect(c.expenseID == "e1" && c.theirs.version == 5 && c.theirs.taxRefund?.status == .customsConfirmed)
        t.reply("patchExpense", .init(status: 200, body: theirsJSON))
        await store.useMineRefund(env: env)
        #expect(header(try #require(request(t, "/expenses/e1")), "If-Match") == "\"5\"")
        #expect(store.refundConflict == nil)
        #expect(env.toasts.current?.message == "已标为没退成")
    }

    @Test func exportsTheServerCSV() async throws {
        let t = FakeTransport()
        let store = LedgerStore(bookID: "b", env: env(t))
        t.reply("exportExpensesCSV", .init(status: 200, body: "\u{FEFF}date,description\n2026-12-11,午饭\n",
                                           headers: ["Content-Type": "text/csv"]))
        let data = try await store.exportCSV()
        #expect(String(decoding: data, as: UTF8.self).contains("午饭"))
        #expect(request(t, "/expenses.csv")?.method == .get)
    }
}

/// 账本的几份共用一个 `Resource`，明细按筛选分页（useExpensePages）。
@Suite @MainActor struct LedgerStoreReadTests {
    func env(_ t: FakeTransport, cache: LocalCache = LocalCache.make(inMemory: true)) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        return AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t), cache: cache)
    }

    static func page(_ ids: [String], next: String?) throws -> String {
        let items = ids.map { LedgerSample.expenseJSON($0) }
        return #"{"items":[\#(items.joined(separator: ","))],"next_cursor":\#(next.map { "\"\($0)\"" } ?? "null")}"#
    }

    @Test func listsThirtyAtATimeWithTheFiltersAndLoadsTheRestOnRequest() async throws {
        let t = FakeTransport()
        let store = LedgerStore(bookID: "b", env: env(t))
        t.reply("listExpenses", .init(status: 200, body: try Self.page(["e1", "e2"], next: "c2")))
        t.reply("listExpenses", .init(status: 200, body: try Self.page(["e3"], next: nil)))
        let pages = store.pages(LedgerFilters(member: "b", refund: "pending_customs"))
        #expect(store.pages(LedgerFilters(member: "b", refund: "pending_customs")) === pages)
        await pages.reload()
        #expect(pages.items.map(\.id) == ["e1", "e2"])
        #expect(pages.hasMore)
        let first = try #require(t.requests.last?.0.path)
        #expect(first.contains("limit=30") && first.contains("member_id=b") && first.contains("tax_refund=pending_customs"))
        await pages.loadMore()
        #expect(pages.items.map(\.id) == ["e1", "e2", "e3"])
        #expect(!pages.hasMore)
        #expect(t.requests.last?.0.path?.contains("cursor=c2") == true)
    }

    @Test func todayAndTheLedgerShareTheSameReads() throws {
        let t = FakeTransport()
        let env = env(t)
        let ledger = LedgerStore(bookID: "b", env: env)
        let today = TodayStore(bookID: "b", env: env, ledger: ledger)
        #expect(today.balances === ledger.balances)
        #expect(today.settlement === ledger.settlement)
        #expect(today.expenses === ledger.expenses)
        #expect(today.taxRefunds === ledger.taxRefunds)
    }
}
