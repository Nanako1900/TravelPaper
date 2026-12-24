import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// iOS 03 第二部分 C：收款人直接点「已收到」（契约 recordTransferReceived）。
@Suite @MainActor struct ReceiptTests {
    let base = LedgerSafetyTests()
    /// 小禾（b）要给我（a）1,142.02。
    let owed = LedgerTransfer(id: nil, from: "b", to: "a", amount: .init(amount: 114_202, currency: "CNY"),
                              status: .suggested, version: nil, updatedBy: nil)

    nonisolated static func stored(_ id: String = "t1", amount: Int = 114_202, status: String = "confirmed", version: Int = 1,
                                   by: String = "a") -> String {
        #"{"id":"\#(id)","book_id":"b","created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z","version":\#(version),"updated_by_member_id":"\#(by)","from_member_id":"b","to_member_id":"a","amount":{"amount":\#(amount),"currency":"CNY"},"status":"\#(status)"}"#
    }

    /// 怎么结清里还是这一笔建议。
    nonisolated static func suggested(_ amount: Int) -> String {
        #"{"id":null,"version":null,"from_member_id":"b","to_member_id":"a","amount":{"amount":\#(amount),"currency":"CNY"},"status":"suggested"}"#
    }

    nonisolated static let still = #"{"settled":false,"transfers":[{"id":null,"version":null,"from_member_id":"b","to_member_id":"a","amount":{"amount":114202,"currency":"CNY"},"status":"suggested"}]}"#

    nonisolated static func settled(_ ids: [String], status: String = "confirmed") -> String {
        #"{"settled":false,"transfers":[\#(ids.map { stored($0, status: status) }.joined(separator: ","))]}"#
    }

    nonisolated static let balances = #"{"balances":[{"member_id":"me","paid":{"amount":100,"currency":"CNY"},"owed":{"amount":50,"currency":"CNY"},"net":{"amount":50,"currency":"CNY"},"pending_refunds":{"amount":0,"currency":"CNY"}}],"my_net":{"amount":50,"currency":"CNY"},"my_spent":{"amount":50,"currency":"CNY"},"pending_refunds":{"amount":0,"currency":"CNY"},"refund_summary":{"shared":{"in_transit":{"amount":0,"currency":"CNY"},"below_threshold":{"amount":0,"currency":"CNY"},"missing_rate_count":0,"unknown_threshold_count":0},"mine":{"in_transit":{"amount":0,"currency":"CNY"},"below_threshold":{"amount":0,"currency":"CNY"},"missing_rate_count":0,"unknown_threshold_count":0}},"suggested_payer_member_id":null,"settled":false}"#

    /// 422：超过了现在还欠的。
    nonisolated static let tooMuch = FakeTransport.Reply(
        status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"receipt_exceeds_balance"}}}"#)

    func received(_ t: FakeTransport) -> [HTTPRequest] { base.sent(t, "/transfers/received") }

    // MARK: - 两种成功

    @Test func aNewReceiptCarriesAKeyNoVersionAndCanBeTakenBack() async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        t.reply("recordTransferReceived", .init(status: 201, body: Self.stored(), headers: ["X-Change-Set": "cs-1"]))
        #expect(await ledger.transfer("row", .receive(owed), env: env) == .saved)
        let r = try #require(received(t).first)
        #expect(!LedgerServer.key(r).isEmpty)
        #expect(r.headerFields[HTTPField.Name("If-Match")!] == nil, "带了 If-Match 会被 400 拒收")
        let body = try #require(t.requests.first { $0.0.path?.hasSuffix("/received") == true }?.1).filter { !$0.isWhitespace }
        #expect(body.contains(#""from_member_id":"b""#) && body.contains(#""to_member_id":"a""#) && body.contains(#""amount":114202"#))
        #expect(env.toasts.current?.message == "已记下收到了")
        #expect(!base.sent(t, "/settlement", .get).isEmpty, "记下以后重读")
        // 撤回：已经确认的不能整组撤回，按契约用带版本的删除。
        t.reply("cancelTransfer", .init(status: 204, body: nil, headers: ["X-Change-Set": "cs-2"]))
        let undo = try #require(env.toasts.current?.undo)
        await undo()
        let gone = try #require(base.sent(t, "/transfers/t1", .delete).first)
        #expect(gone.headerFields[HTTPField.Name("If-Match")!] == "\"1\"")
        #expect(!t.requests.contains { $0.0.path?.contains("/revert") == true })
        #expect(env.toasts.current?.message == "已撤回这笔收款")
    }

    @Test func confirmingWhatThePayerAlreadyMarkedCannotBeTakenBack() async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        t.reply("recordTransferReceived", .init(status: 200, body: Self.stored(version: 2), headers: ["X-Change-Set": "cs-1"]))
        #expect(await ledger.transfer("row", .receive(owed), env: env) == .saved)
        #expect(env.toasts.current?.undo == nil, "确认了对方标过的那笔，不能撤回")
        #expect(env.toasts.current?.message.hasSuffix("之前就标过已转，现在确认收到了。确认过的不能撤回。") == true)
        #expect(TransferLogic.doneMessage(.receive(owed), done: true, existing: true, payer: "小禾")
            == "小禾给你的这笔之前就标过已转，现在确认收到了。确认过的不能撤回。")
    }

    @Test func onlyTheRowOfANewReceiptOffersToTakeItBack() throws {
        let m = try LedgerSample.four()
        func row(_ x: LedgerTransfer, me: String = "a") -> TransferLogic.Row {
            TransferLogic.row(x, me: me, members: m, archived: false)
        }
        func confirmed(version: Int, by: String) -> LedgerTransfer {
            LedgerTransfer(id: "t1", from: "b", to: "a", amount: owed.amount, status: .confirmed, version: version, updatedBy: by)
        }
        #expect(row(owed).actions.map(\.write) == [.receive(owed)])
        #expect(row(owed).actions.map(\.title) == ["已收到"])
        #expect(row(owed, me: "b").actions.map(\.title) == ["标为已转"], "付款人的按钮不变")
        #expect(row(owed, me: "d").actions.isEmpty)
        #expect(TransferLogic.row(owed, me: "a", members: m, archived: true).actions.isEmpty)
        let fresh = row(confirmed(version: 1, by: "a"))
        #expect(fresh.actions.map(\.title) == ["撤回收款"] && fresh.hints == ["这笔是你记的收款。记错了可以撤回。"])
        #expect(row(confirmed(version: 2, by: "a")).actions.isEmpty, "分两步确认的不能撤")
        #expect(row(confirmed(version: 1, by: "a"), me: "b").actions.isEmpty, "付款人不能撤别人记的")
    }

    // MARK: - 两种报错

    @Test func aDifferentAmountWaitingIsShownAndCanBeConfirmed() async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        let waiting = Self.stored("t7", amount: 50_000, status: "sent", version: 3, by: "b")
        t.reply("recordTransferReceived", .init(status: 422, body: #"{"error":{"code":"transfer_already_sent","message":"x","details":{"current":\#(waiting)}}}"#))
        #expect(await ledger.transfer("row", .receive(owed), env: env) == .conflict)
        let other = try #require(ledger.otherReceipt)
        #expect(other.waiting.amount.amount == 50_000 && other.asked == owed)
        #expect(ledger.transferConflict == nil)
        #expect(Copy.ios.ledger.otherAmount("小禾", "CN¥500.00", "CN¥1,142.02")
            == "小禾给你的转账里，已经有一笔 CN¥500.00 在等你确认，金额和你要记的 CN¥1,142.02 不一样。先看看那笔收到没有。")
        t.reply("confirmTransfer", .init(status: 200, body: Self.stored("t7", amount: 50_000, version: 4)))
        await ledger.confirmOtherReceipt(env: env)
        let r = try #require(base.sent(t, "/transfers/t7/confirm").first)
        #expect(r.headerFields[HTTPField.Name("If-Match")!] == "\"3\"")
        #expect(ledger.otherReceipt == nil && env.toasts.current?.message == "已确认收到")
    }

    @Test func moreThanWhatIsOwedIsRefusedInChineseAndTheNextTryIsAnotherOne() async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        t.respond = { _, op in
            switch op {
            case "getSettlement": .init(status: 200, body: Self.still)
            case "listBalances": .init(status: 200, body: Self.balances)
            default: nil
            }
        }
        t.reply("recordTransferReceived", Self.tooMuch)
        #expect(await ledger.transfer("row", .receive(owed), env: env) == .failed("超过了现在还欠的数，没有记。余额已经刷新，核对一下。"))
        #expect(!base.sent(t, "/settlement", .get).isEmpty, "被拒收以后重读")
        t.reply("recordTransferReceived", .init(status: 201, body: Self.stored()))
        await ledger.transfer("row", .receive(owed), env: env)
        #expect(Set(received(t).map(LedgerServer.key)).count == 2, "确定没记上，下一次是另一次写入")
    }

    /// 因超额被拒，接着余额或者怎么结清没重读成：页面上还是旧的数，不能说「已经刷新」。
    @Test(arguments: ["listBalances", "getSettlement"])
    func whenRereadingFailsItDoesNotSayTheBalanceIsFresh(_ down: String) async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        t.respond = { _, op in
            switch op {
            case down: .init(status: 503, body: nil)
            case "getSettlement": .init(status: 200, body: Self.still)
            case "listBalances": .init(status: 200, body: Self.balances)
            default: nil
            }
        }
        t.reply("recordTransferReceived", Self.tooMuch)
        let said = "超过了现在还欠的数，没有记。余额没能刷新，下拉再读一次。"
        #expect(await ledger.transfer("row", .receive(owed), env: env) == .failed(said))
        #expect(env.toasts.current?.message == said)
    }

    /// 重读的途中换了人登录：上一个人的拒收不说给新的人听。
    @Test func aRefusalIsNotShownToWhoeverSignsInWhileRereading() async throws {
        let t = FakeTransport(), gate = Gate(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        t.reply("recordTransferReceived", Self.tooMuch)
        t.onRequest = { op in if op == "getSettlement" { await gate.pass() } }
        let tap = Task { await ledger.transfer("row", .receive(owed), env: env) }
        await gate.arrived()
        env.outbox.owner = { "u2" }
        await gate.release()
        #expect(await tap.value == .ownerChanged)
        #expect(env.toasts.current == nil)
    }

    // MARK: - 断网、回答丢了

    /// 记得幂等键的服务端：第一次记上了，回答丢了；再点用同一个键，还是那一笔。
    @Test func aLostAnswerIsTriedAgainWithTheSameKeyAndRecordedOnce() async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        let keys = Mutex<[String]>([])
        t.respond = { [unowned t] r, op in
            switch op {
            // 第一次发的到得晚：重读时还没有，再点的时候已经有了。
            case "getSettlement":
                let tries = t.requests.count { $0.0.path?.hasSuffix("/received") == true }
                return .init(status: 200, body: tries < 2 ? Self.still : Self.settled(["t1"]))
            case "recordTransferReceived":
                let key = LedgerServer.key(r)
                return keys.withLock { k in
                    if k.contains(key) { return .init(status: 201, body: Self.stored("t\(k.firstIndex(of: key)! + 1)")) }
                    k.append(key)
                    return .init(status: 502, body: nil)
                }
            default: return nil
            }
        }
        guard case .failed = await ledger.transfer("row", .receive(owed), env: env) else {
            Issue.record("第一次应该没等到回答"); return
        }
        #expect(await ledger.transfer("row", .receive(owed), env: env) == .saved)
        #expect(received(t).count == 2 && keys.withLock(\.count) == 1, "记了两笔")
    }

    /// 记上了（或标上了）、回答丢了、重读也没成；后来在这台或者另一台手机上撤回；再点一次：是另一笔，不能拿第一次的回答说记下了。
    @Test(arguments: [(true, true), (true, false), (false, true), (false, false)])
    func doingItAgainAfterTakingBackTheLostOneIsRecorded(_ receive: Bool, _ here: Bool) async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        let server = TransferServer(status: receive ? "confirmed" : "sent")
        t.respond = server.answer
        let write: TransferWrite = receive ? .receive(owed) : .mark(owed, onBehalfOf: nil)
        server.loseNext()
        #expect(await ledger.transfer("k", write, env: env) != .saved)
        #expect(server.live == ["t1"])
        server.up()
        if here {
            await ledger.reload()
            let x = try #require(ledger.settlement.value?.transfers.compactMap(LedgerTransfer.init).first { $0.id == "t1" })
            #expect(await ledger.transfer("k", .cancel(x, onBehalfOf: nil), env: env) == .saved)
        } else {
            server.withdraw("t1")
        }
        #expect(server.live.isEmpty)
        #expect(await ledger.transfer("k", write, env: env) == .saved)
        #expect(server.live == ["t2"], "说记下了，服务端一笔也没有")
        // 提示里的「撤回」撤的是现在这一笔。
        if receive {
            await env.toasts.current?.undo?()
            #expect(server.live.isEmpty)
        }
    }

    /// 再点之后没能重读：不知道有没有，不说记下了；网好了再点，只有一笔。
    @Test func whatCannotBeCheckedIsNotSaidToBeRecorded() async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        let server = TransferServer(status: "confirmed")
        t.respond = server.answer
        server.loseNext()
        await ledger.transfer("k", .receive(owed), env: env)
        server.withdraw("t1")
        server.up()
        await ledger.reload()
        env.outbox.transferTries.setNeedsReread("b", false)
        server.settlementDown(true)
        guard case .failed = await ledger.transfer("k", .receive(owed), env: env) else { Issue.record("说记下了"); return }
        server.settlementDown(false)
        #expect(await ledger.transfer("k", .receive(owed), env: env) == .saved)
        #expect(server.live == ["t2"])
    }

    @Test func offlineItWaitsUntilTheLedgerWasReadAgain() async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        t.failWith = LedgerSafetyTests.offline
        await ledger.transfer("row", .receive(owed), env: env)
        await ledger.transfer("row", .receive(owed), env: env)
        #expect(received(t).count == 1, "没读到现在的样子之前不再发")
        // 通了，读到第一次其实已经记上了：不再发，说一声。
        t.failWith = nil
        t.respond = { _, op in
            op == "getSettlement" ? .init(status: 200, body: #"{"settled":false,"transfers":[\#(Self.stored())]}"#) : nil
        }
        #expect(await ledger.transfer("row", .receive(owed), env: env) == .failed(Copy.ios.ledger.transferChanged))
        #expect(received(t).count == 1)
    }

    // MARK: - 路上换了账号

    /// 拿凭据的时候停一下，测试在这时换人。
    private actor SlowAuth: AuthProvider {
        let gate: Gate
        init(_ gate: Gate) { self.gate = gate }
        func authorize(_ request: inout HTTPRequest) async { if request.isWrite { await gate.pass() } }
        func observe(_ response: HTTPResponse, for request: HTTPRequest) async {}
        func hasCredential() async -> Bool { true }
        func invalidate() async {}
    }

    @Test func anotherPersonLoggingInBeforeItLeavesStopsIt() async throws {
        let t = FakeTransport(), gate = Gate()
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        let env = AppEnvironment(config: config, network: NetworkState(startMonitoring: false),
                                 api: makeAPI(t, auth: SlowAuth(gate)), cache: LocalCache.make(inMemory: true),
                                 outbox: OutboxStore(root: LedgerSafetyTests.folder()))
        env.outbox.owner = { "u1" }
        let ledger = LedgerStore(bookID: "b", env: env)
        let tap = Task { await ledger.transfer("row", .receive(owed), env: env) }
        await gate.arrived()
        env.outbox.owner = { "u2" }
        await gate.release()
        #expect(await tap.value == .ownerChanged)
        #expect(t.requests.isEmpty, "用新的人的身份发出去了，或者替新的人重读了")
        #expect(env.toasts.current == nil)
    }

    @Test func anAnswerThatComesBackToAnotherPersonIsNotShown() async throws {
        let t = FakeTransport(), gate = Gate(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        t.reply("recordTransferReceived", .init(status: 201, body: Self.stored()))
        t.onRequest = { op in if op == "recordTransferReceived" { await gate.pass() } }
        let tap = Task { await ledger.transfer("row", .receive(owed), env: env) }
        await gate.arrived()
        env.outbox.owner = { "u2" }
        await gate.release()
        #expect(await tap.value == .ownerChanged)
        #expect(t.requests.count == 1 && env.toasts.current == nil)
    }
}

/// 记得幂等键、记得转账的服务端：同一个键照回第一次的回答，哪怕那一笔已经撤回了（后端 changes/execute.go 的 Replay）。
/// 欠 `debts` 份、每份一样多，减去记过的就是建议；收款不能超过还欠的，同额的在等确认时不能再标（payments/receipts.go）。
final class TransferServer: Sendable {
    struct Row { let id: String, units: Int; var status: String, version = 1 }
    enum Lost { case recorded, notRecorded }
    private struct State {
        var replies: [String: String] = [:]
        var rows: [Row] = []
        var debts = 1, count = 0
        var lose: Lost?, down = false, settlementDown = false
    }

    static let unit = 114_202
    private let state = Mutex(State())
    private let status: String
    init(status: String) { self.status = status }

    var live: [String] { state.withLock { $0.rows.map(\.id) } }
    var owed: Int { state.withLock { s in s.debts - s.rows.reduce(0) { $0 + $1.units } } }
    /// 下一次：记上（或者没送到），回答丢掉，之后都连不上，直到 `up`。
    func loseNext(_ how: Lost = .recorded) { state.withLock { $0.lose = how } }
    func up() { state.withLock { $0.down = false } }
    func settlementDown(_ down: Bool) { state.withLock { $0.settlementDown = down } }
    /// 在另一台手机上撤回的。
    func withdraw(_ id: String) { state.withLock { s in s.rows.removeAll { $0.id == id } } }
    /// 又花了同样的一笔。
    func oweAgain() { state.withLock { $0.debts += 1 } }
    /// 付款人标过、在等我确认的一笔。
    func markedByPayer() { state.withLock { s in s.count += 1; s.rows.append(Row(id: "t\(s.count)", units: 1, status: "sent")) } }
    func confirmed(_ id: String) {
        state.withLock { s in
            for i in s.rows.indices where s.rows[i].id == id { (s.rows[i].status, s.rows[i].version) = ("confirmed", 2) }
        }
    }

    private static func json(_ r: Row) -> String { ReceiptTests.stored(r.id, amount: r.units * unit, status: r.status, version: r.version) }

    func answer(_ r: HTTPRequest, _ op: String) -> FakeTransport.Reply? { answer(r, op, body: nil) }

    func answer(_ r: HTTPRequest, _ op: String, body: String?) -> FakeTransport.Reply? {
        let status = status, sent = body.flatMap { try? JSONDecoder().decode(JSONValue.self, from: Data($0.utf8)) }
        let units = (sent?["amount"]["amount"].int ?? Self.unit) / Self.unit
        return state.withLock { s in
            if s.down || s.settlementDown && op == "getSettlement" { return .init(status: 502, body: nil) }
            switch op {
            case "getSettlement":
                let left = s.debts - s.rows.reduce(0) { $0 + $1.units }
                let suggested = left > 0 ? [ReceiptTests.suggested(left * Self.unit)] : []
                return .init(status: 200, body: #"{"settled":false,"transfers":[\#((suggested + s.rows.map(Self.json)).joined(separator: ","))]}"#)
            case "recordTransferReceived", "markTransferSent":
                let key = LedgerServer.key(r)
                if let old = s.replies[key] { return .init(status: 201, body: old, headers: ["X-Change-Set": "cs"]) }
                if s.lose == .notRecorded {
                    (s.lose, s.down) = (nil, true)
                    return .init(status: 502, body: nil)
                }
                var code = 201, made: Row
                if let i = s.rows.firstIndex(where: { $0.status == "sent" && $0.units == units }) {
                    guard op == "recordTransferReceived" else {
                        return .init(status: 422, body: #"{"error":{"code":"transfer_already_sent","message":"x","details":{"current":\#(Self.json(s.rows[i]))}}}"#)
                    }
                    (s.rows[i].status, s.rows[i].version) = ("confirmed", s.rows[i].version + 1)
                    (code, made) = (200, s.rows[i])
                } else {
                    if op == "recordTransferReceived", units > s.debts - s.rows.reduce(0, { $0 + $1.units }) {
                        return .init(status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"receipt_exceeds_balance"}}}"#)
                    }
                    s.count += 1
                    made = Row(id: "t\(s.count)", units: units, status: status)
                    s.rows.append(made)
                }
                s.replies[key] = Self.json(made)
                if s.lose == .recorded {
                    (s.lose, s.down) = (nil, true)
                    return .init(status: 502, body: nil)
                }
                return .init(status: code, body: Self.json(made), headers: ["X-Change-Set": "cs"])
            case "cancelTransfer":
                s.rows.removeAll { r.path?.hasSuffix("/\($0.id)") == true }
                return .init(status: 204, body: nil)
            default: return nil
            }
        }
    }
}

/// 退税的两个口径，和缺汇率的两种笔数。
@Suite struct RefundEstimateTests {
    let money = MoneyBook(localCurrency: "JPY", settleCurrency: "CNY")

    func summary(mine: (Int, Int, Int, Int), shared: (Int, Int, Int, Int)) throws -> Components.Schemas.RefundSummary {
        func part(_ a: (Int, Int, Int, Int)) -> String {
            #"{"in_transit":{"amount":\#(a.0),"currency":"CNY"},"below_threshold":{"amount":\#(a.1),"currency":"CNY"},"missing_rate_count":\#(a.2),"unknown_threshold_count":\#(a.3)}"#
        }
        return try decodeSchema(#"{"shared":\#(part(shared)),"mine":\#(part(mine))}"#)
    }

    @Test func mineAndSharedAreSaidSeparatelyAndSoAreTheTwoAmounts() throws {
        let list = RefundEstimate.list(try summary(mine: (9700, 2037, 0, 0), shared: (7275, 2037, 0, 0)))
        #expect(list.map(\.title) == ["你的退税，含只算你自己的", "共同的账的退税"])
        #expect(list.map { $0.amounts(money) } == ["在路上 CN¥97.00 · 没到门槛 CN¥20.37", "在路上 CN¥72.75 · 没到门槛 CN¥20.37"])
        #expect(list.flatMap(\.notes) == [])
    }

    @Test func eachReasonForLeavingSomethingOutHasItsOwnLine() throws {
        let list = RefundEstimate.list(try summary(mine: (0, 0, 2, 1), shared: (0, 0, 0, 3)))
        #expect(list.map { $0.amounts(money) } == [nil, nil])
        #expect(list.map(\.notes) == [["有 2 笔退税缺汇率，没算进来。", "有 1 笔不知道够不够退税门槛，没算进来。"],
                                      ["有 3 笔不知道够不够退税门槛，没算进来。"]])
    }

    @Test func nothingToSayWhenThereIsNoneAndBelowTheThresholdIsNotWaiting() throws {
        let none = try summary(mine: (0, 0, 0, 0), shared: (0, 0, 0, 0))
        #expect(RefundEstimate.list(none).isEmpty)
        let below = RefundEstimate.list(try summary(mine: (0, 2037, 0, 0), shared: (0, 0, 0, 0)))
        #expect(below.map(\.id) == [.mine] && below.map(\.stillWaiting) == [false])
        let gap = RefundEstimate.list(try summary(mine: (0, 0, 1, 0), shared: (0, 0, 0, 0)))
        #expect(gap.map(\.stillWaiting) == [true])
    }

    /// 「怎么结清」旁边的笔数是缺汇率的共同账：个人花费不算，退税缺汇率也不算。
    @Test func theSettlementCountsSharedExpensesWithoutARate() throws {
        let list = [
            try LedgerSample.expense("e1", currency: "USD", effective: nil),
            try LedgerSample.expense("e2", currency: "USD", effective: nil, split: #"{"mode":"personal","parts":[{"member_id":"a"}]}"#),
            try LedgerSample.expense("e3", refund: LedgerSample.refund(status: "customs_confirmed")),
        ]
        #expect(LedgerLogic.unconverted(list) == 1)
        #expect(Copy.ios.ledger.settleMissingRate(1) == "有 1 笔共同的账缺汇率，没算进来。")
    }
}
