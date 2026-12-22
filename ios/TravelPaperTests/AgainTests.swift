import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// 上一次没等到回答，再点一次：说的和服务端实际有几笔对得上（`AgainTable`）。
@Suite @MainActor struct AgainTests {
    let base = LedgerSafetyTests(), receipts = ReceiptTests()

    // MARK: - 转账

    @Test(arguments: AgainTable.transfers) func transfer(_ cell: AgainTable.TransferCell) async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env)
        let server = TransferServer(status: cell.op == .receive ? "confirmed" : "sent")
        t.respond = { [unowned t] r, op in server.answer(r, op, body: t.requests.last { $0.0 == r }?.1) }
        func listed() -> [LedgerTransfer] { ledger.settlement.value?.transfers.compactMap(LedgerTransfer.init) ?? [] }
        func write(_ x: LedgerTransfer) -> TransferWrite { cell.op == .receive ? .receive(x) : .mark(x, onBehalfOf: nil) }
        await ledger.reload()
        server.loseNext(cell.last == .recorded ? .recorded : .notRecorded)
        #expect(await ledger.transfer("k", write(try #require(listed().first)), env: env) != .saved)
        #expect(server.live.count == (cell.last == .recorded ? 1 : 0))
        server.up()

        switch cell.between {
        case .nothing: break
        case .refreshed: await ledger.reload()
        case .removedHere:
            await ledger.reload()
            #expect(await ledger.transfer("k", .cancel(try #require(listed().first { $0.id != nil }), onBehalfOf: nil), env: env) == .saved)
        case .removedThere:
            await ledger.reload()
            server.withdraw("t1")
            await ledger.reload()
        case .removedThereUnseen: server.withdraw("t1")
        case .again:
            await ledger.reload()
            server.oweAgain()
            await ledger.reload()
        case .againUnseen: server.oweAgain()
        case .againConfirmed:
            await ledger.reload()
            server.confirmed("t1")
            server.oweAgain()
            await ledger.reload()
        }

        let seen = listed().filter { $0.id != nil }.count, had = server.live.count
        guard let button = listed().first(where: { $0.id == nil }) else {
            #expect(cell.said == .noButton && had == cell.count)
            return
        }
        env.toasts.dismiss()
        let out = await ledger.transfer("k", write(button), env: env)
        #expect((out == .saved) == (cell.said == .saved), "\(out)")
        #expect(server.live.count == cell.count)
        #expect(server.live.count == (out == .saved ? seen + 1 : had), "说的和服务端对不上")
        #expect(server.owed >= 0, "多记了")
        let good = cell.op == .receive ? Copy.ios.ledger.receivedNew : TransferLogic.doneMessage(write(button), done: false)
        #expect((env.toasts.current?.message == good) == (out == .saved), "\(env.toasts.current?.message ?? "没有提示")")
    }

    /// 对方标过的一笔（列表里早就有它），我点「已收到」确认了它、回答丢了：再点认的还是它，不另记一笔。
    @Test func confirmingWhatThePayerMarkedIsNotRecordedTwice() async throws {
        let t = FakeTransport(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env), server = TransferServer(status: "confirmed")
        t.respond = { [unowned t] r, op in server.answer(r, op, body: t.requests.last { $0.0 == r }?.1) }
        server.oweAgain()
        server.markedByPayer()
        await ledger.reload()
        server.loseNext()
        await ledger.transfer("k", .receive(receipts.owed), env: env)
        server.up()
        #expect(await ledger.transfer("k", .receive(receipts.owed), env: env) == .saved)
        #expect(server.live == ["t1"] && server.owed == 1, "多记了一笔")
        // 看到它确认好了，又点一次：是剩下的那一份。
        #expect(await ledger.transfer("k", .receive(receipts.owed), env: env) == .saved)
        #expect(server.live == ["t1", "t2"] && server.owed == 0)
    }

    // MARK: - 记一笔

    @Test(arguments: AgainTable.expenses) func expense(_ cell: AgainTable.ExpenseCell) async throws {
        let t = FakeTransport(), server = LedgerServer(), env = base.env(t), outbox = env.outbox
        let ledger = LedgerStore(bookID: "b", env: env), first = Mutex(true)
        t.respond = { r, op in
            guard op == "createExpense", first.withLock({ f in defer { f = false }; return f }) else { return server.answer(r, op) }
            if cell.last == .recorded { _ = server.answer(r, op) }
            return .init(status: 502, body: nil)
        }
        func record() async -> LedgerStore.ExpenseOutcome {
            await ledger.createExpense(OutboxSyncTests.body(), receipt: nil, seen: ledger.listedExpenses, env: env)
        }
        guard case .queued(let key) = await record() else { Issue.record("应该存着"); return }
        #expect(server.live == (cell.last == .recorded ? 1 : 0))

        if cell.between != .nothing, cell.between != .removedThereUnseen { await ledger.reload() }
        switch cell.between {
        case .removedHere:
            guard case .saved = await ledger.deleteExpense(try #require(ledger.expenses.value?.items.first), env: env) else { Issue.record("没删掉"); return }
            await ledger.reload()
        case .removedThere:
            server.remove(1)
            await ledger.reload()
        case .removedThereUnseen: server.remove(1)
        default: break
        }

        let seen = ledger.listedExpenses.count
        if cell.op == .pending {
            if cell.between == .again { guard case .created = await record() else { Issue.record("没记上"); return } }
        } else {
            #expect(outbox.withdraw(key) == .removed)
            env.network.setSystemOffline(cell.op == .stored)
            switch (cell.op, await record()) {
            case (.direct, .created), (.stored, .queued): break
            case (_, let out): Issue.record("\(out)")
            }
            env.network.setSystemOffline(false)
        }
        await outbox.run(force: true)
        if cell.asks {
            #expect(outbox.items.map(\.state) == [.check] && outbox.items.first?.removed == true)
            await outbox.run(force: true)
        }
        #expect(outbox.items.isEmpty == !cell.asks && server.live == cell.count, "服务端有 \(server.live) 笔")
        if cell.op != .pending { #expect(server.live == seen + 1, "说的和服务端对不上") }
    }

    /// 面板开着的时候后台读到了上一次的那笔，人没看到：再点还是那一笔，不多记（「不会记两次」）。
    @Test func whatArrivedBehindTheSheetIsNotSeen() async throws {
        let t = FakeTransport(), server = LedgerServer(), env = base.env(t), ledger = LedgerStore(bookID: "b", env: env), first = Mutex(true)
        t.respond = { r, op in
            let answer = server.answer(r, op)
            return op == "createExpense" && first.withLock({ f in defer { f = false }; return f }) ? .init(status: 502, body: nil) : answer
        }
        let model = ExpenseSheetModel(request: .create(ExpensePrefill()), book: try SettingsSample.book(), members: try LedgerSample.four(),
                                      today: "2026-12-11", seen: ledger.listedExpenses)
        model.values.amount = "1200"
        await model.submit(ledger: ledger, env: env) {}
        await model.undoQueued(ledger: ledger, env: env)
        await ledger.reload()
        #expect(ledger.listedExpenses == ["e1"])
        await model.submit(ledger: ledger, env: env) {}
        #expect(model.saved?.expense.id == "e1" && server.live == 1)
    }

    /// 反复撤回再记：看到过的那几笔一直记着，换了一个没读过明细的地方来记也一样。
    @Test func whatWasSeenIsRememberedAcrossWithdrawals() async throws {
        let t = FakeTransport(), server = LedgerServer(), env = base.env(t), n = Mutex(0)
        t.respond = { r, op in
            guard op == "createExpense" else { return server.answer(r, op) }
            // 第一次记上了、回答丢了；换键的那次没送到。
            switch n.withLock({ $0 += 1; return $0 }) {
            case 1: _ = server.answer(r, op); return .init(status: 502, body: nil)
            case 3: return .init(status: 502, body: nil)
            default: return server.answer(r, op)
            }
        }
        func record(_ seen: Set<String>) async throws -> Outbox.CreateResult {
            try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil, seen: seen)
        }
        for seen in [[], ["e1"]] as [Set<String>] {
            guard case .queued(let key) = try await record(seen) else { Issue.record("应该存着"); return }
            #expect(env.outbox.withdraw(key) == .removed)
        }
        guard case .created(let e, _, _) = try await record([]) else { Issue.record("没记上"); return }
        #expect(e.id == "e2" && server.live == 2)
    }

    /// 「请核对」之后人说明细里没有（记上过、后来删掉了）：再发一次要真的记上。
    @Test func sendingAnywayAfterItWasDeletedIsRecorded() async throws {
        let t = FakeTransport(), server = LedgerServer(), env = base.env(t), first = Mutex(true)
        t.respond = { r, op in
            let answer = server.answer(r, op)
            return op == "createExpense" && first.withLock({ f in defer { f = false }; return f }) ? .init(status: 502, body: nil) : answer
        }
        guard case .queued(let key) = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil) else {
            Issue.record("应该存着"); return
        }
        server.remove(1)
        var item = try #require(env.outbox.items.first)
        item.state = .check
        #expect(env.outbox.store.update(item))
        env.outbox.retry(key)
        await env.outbox.run(force: true)
        #expect(server.live == 1 && env.outbox.items.isEmpty)
    }

    // MARK: - 记上过又被删掉的，由人决定

    /// 第一次记上了、回答丢了，后来在账本里被删掉（可能是同行人删的）；带着小票，后面还排着一笔。
    private func removedWhileWaiting(_ t: FakeTransport, _ server: LedgerServer, root: URL) async throws -> (AppEnvironment, String) {
        let env = base.env(t, root: root), first = Mutex(true)
        t.respond = { r, op in
            let answer = server.answer(r, op)
            return op == "createExpense" && first.withLock({ f in defer { f = false }; return f }) ? .init(status: 502, body: nil) : answer
        }
        guard case .queued(let key) = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(),
                                                                         receipt: LedgerSafetyTests.photo) else { throw CancellationError() }
        server.remove(1)
        env.network.setSystemOffline(true)
        _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(1300), receipt: nil)
        env.network.setSystemOffline(false)
        await env.outbox.run(force: true)
        return (env, key)
    }

    /// 自动再发时不加回去，转成「请核对」；后面的照发，小票留着；App 重开以后还是这样。人点了才再记，只多一笔，小票跟过去。
    @Test(arguments: [true, false]) func whatWasRemovedIsUpToThePerson(_ again: Bool) async throws {
        let t = FakeTransport(), server = LedgerServer(), root = LedgerSafetyTests.folder()
        let (before, key) = try await removedWhileWaiting(t, server, root: root)
        #expect(server.live == 1, "后面那笔没发出去，或者被删的那笔自己加回去了")
        let env = base.env(t, root: root), outbox = env.outbox
        for box in [before.outbox, outbox] {
            let item = try #require(box.items.first)
            #expect(box.items.count == 1 && item.key == key && item.state == .check && item.removed == true)
            #expect(try item.receipt.flatMap { try box.store.receiptData($0) }?.data == LedgerSafetyTests.photo.data, "小票没了")
        }
        await outbox.run(force: true)
        await outbox.run(force: true)
        #expect(server.live == 1 && server.receipts.isEmpty && outbox.items.count == 1)

        if again { outbox.retry(key) } else { #expect(outbox.discard(key)) }
        await outbox.run(force: true)
        await outbox.run(force: true)
        #expect(outbox.items.isEmpty && server.live == (again ? 2 : 1))
        let uploads = t.requests.filter { $0.0.path?.hasSuffix("/attachments") == true }.map { $0.1 ?? "" }
        #expect(uploads.count == (again ? 1 : 0) && uploads.allSatisfy { $0.contains("\"e3\"") })
        #expect(OutboxStore(root: root).items.isEmpty)
    }

    /// 点了再记，那一次又丢了回答：再发还是那一笔；它又被删掉了，就再问一次。
    @Test(arguments: [false, true]) func recordingItAgainIsOnceAndAsksAgainWhenRemovedAgain(_ removedAgain: Bool) async throws {
        let t = FakeTransport(), server = LedgerServer(), (env, key) = try await removedWhileWaiting(t, server, root: LedgerSafetyTests.folder())
        let outbox = env.outbox, lose = Mutex(true)
        t.respond = { r, op in
            let answer = server.answer(r, op), new = LedgerServer.key(r) == "\(key)-2"
            return op == "createExpense" && new && lose.withLock({ f in defer { f = false }; return f }) ? .init(status: 502, body: nil) : answer
        }
        outbox.retry(key)
        await outbox.run(force: true)
        #expect(server.live == 2 && outbox.items.first?.state == .waiting)
        if removedAgain { server.remove(3) }
        await outbox.run(force: true)
        #expect(server.live == (removedAgain ? 1 : 2) && server.expenses.count == 3)
        #expect(outbox.items.map(\.state) == (removedAgain ? [.check] : []))
    }

    /// 人重新记的那一笔（换了键）自己也丢了回答、又被删掉：一样不自己加回去。
    @Test func theOneRecordedAgainIsNotAddedBackEither() async throws {
        let t = FakeTransport(), server = LedgerServer(), env = base.env(t), outbox = env.outbox, n = Mutex(0)
        t.respond = { r, op in
            let answer = server.answer(r, op)
            // 第一次的回答，和换键之后那一次的回答，都丢了。
            return op == "createExpense" && [1, 3].contains(n.withLock { $0 += 1; return $0 }) ? .init(status: 502, body: nil) : answer
        }
        func record() async throws -> Outbox.CreateResult {
            try await outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil)
        }
        guard case .queued(let key) = try await record() else { Issue.record("应该存着"); return }
        #expect(outbox.withdraw(key) == .removed)
        server.remove(1)
        guard case .queued = try await record() else { Issue.record("应该存着"); return }
        #expect(server.live == 1)
        server.remove(2)
        await outbox.run(force: true)
        #expect(server.live == 0 && server.expenses.count == 2 && outbox.items.map(\.state) == [.check])
        #expect(outbox.items.first?.removed == true)
    }

    // MARK: - 核对途中换了人

    private actor Login: AuthProvider {
        var token = "u1", asked = 0
        /// 第几个请求拿凭据的时候换人。
        let switchAt: Int?, then: @Sendable () async -> Void
        init(switchAt: Int?, then: @escaping @Sendable () async -> Void) { (self.switchAt, self.then) = (switchAt, then) }
        func switchNow() async {
            token = "u2"
            await then()
        }
        func authorize(_ r: inout HTTPRequest) async {
            asked += 1
            if asked == switchAt { await switchNow() }
            r.headerFields[.authorization] = token
        }
        func observe(_ response: HTTPResponse, for request: HTTPRequest) async {}
        func hasCredential() async -> Bool { true }
        func invalidate() async {}
        func isCurrent(_ sent: HTTPFields) async -> Bool { sent[.authorization] == token }
    }

    @MainActor private final class Phone { var env: AppEnvironment? }

    /// 查那笔还在不在的时候换了人（或者正好在下一次发出、拿凭据的时候）：不用新的人的身份记账；原来的人回来以后还记得上。
    @Test(arguments: [false, true], [false, true])
    func anotherPersonSigningInWhileCheckingSendsNothing(_ late: Bool, _ stored: Bool) async throws {
        let t = FakeTransport(), server = LedgerServer(), first = Mutex(true), phone = Phone()
        // 记上、（再记）、查、换键：第四个请求拿凭据时换人。
        let login = Login(switchAt: late ? 4 : nil) { await MainActor.run { phone.env?.outbox.owner = { "u2" } } }
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil, resetState: false, inMemoryStore: true)
        let env = AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t, auth: login),
                                 cache: LocalCache.make(inMemory: true), outbox: OutboxStore(root: LedgerSafetyTests.folder()))
        env.outbox.owner = { "u1" }
        phone.env = env
        t.respond = { r, op in
            let answer = server.answer(r, op)
            return op == "createExpense" && first.withLock({ f in defer { f = false }; return f }) ? .init(status: 502, body: nil) : answer
        }
        func record() async throws -> Outbox.CreateResult {
            try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil)
        }
        guard case .queued(let key) = try await record() else { Issue.record("应该存着"); return }
        #expect(env.outbox.withdraw(key) == .removed)
        server.remove(1)
        if !late {
            let once = Mutex(true)
            t.onRequest = { op in if op == "getExpense", once.withLock({ f in defer { f = false }; return f }) { await login.switchNow() } }
        }
        env.network.setSystemOffline(stored)
        let out = try await record()
        env.network.setSystemOffline(false)
        if stored { await env.outbox.run(force: true) } else { #expect(out == .ownerChanged) }
        #expect(!t.requests.contains { $0.0.method == .post && $0.0.headerFields[.authorization] == "u2" }, "用新的人的身份记了账")
        #expect(server.live == 0 && env.outbox.count(owner: "u1") == 1, "留着等原来的人回来")
    }
}
