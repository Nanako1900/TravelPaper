import Foundation
import HTTPTypes
import Synchronization
import Testing
@testable import TravelPaper

/// 一道门：请求停在这里，等测试放行。测试不用按时间等。
actor Gate {
    private var open = false
    private var waiting: [CheckedContinuation<Void, Never>] = []
    private var arrivals = 0
    private var watchers: [(count: Int, continuation: CheckedContinuation<Void, Never>)] = []

    func pass() async {
        arrivals += 1
        watchers.removeAll { w in
            guard arrivals >= w.count else { return false }
            w.continuation.resume()
            return true
        }
        guard !open else { return }
        await withCheckedContinuation { waiting.append($0) }
    }

    /// 等到有 `count` 个请求到过门口。
    func arrived(_ count: Int = 1) async {
        guard arrivals < count else { return }
        await withCheckedContinuation { watchers.append((count, $0)) }
    }

    func release() {
        open = true
        for w in waiting { w.resume() }
        waiting = []
    }
}

/// 一个记得幂等键的服务端：同一个键只记一笔，再来就回第一次的结果（api.md「幂等」）。
final class LedgerServer: Sendable {
    private struct Books {
        var keys: [String] = []
        var receipts: [String] = []
        /// 后来在账本里删掉的（第几笔）。
        var removed: Set<Int> = []
    }

    private let books = Mutex(Books())

    var expenses: [String] { books.withLock { $0.keys } }
    var receipts: [String] { books.withLock { $0.receipts } }
    /// 现在还在的有几笔。
    var live: Int { books.withLock { $0.keys.count - $0.removed.count } }
    func remove(_ n: Int) { books.withLock { _ = $0.removed.insert(n) } }

    static func key(_ r: HTTPRequest) -> String { r.headerFields[HTTPField.Name("Idempotency-Key")!] ?? "" }

    func answer(_ r: HTTPRequest, _ operation: String) -> FakeTransport.Reply? {
        let key = Self.key(r)
        switch operation {
        case "createExpense":
            let n = books.withLock { b -> Int in
                if !b.keys.contains(key) { b.keys.append(key) }
                return b.keys.firstIndex(of: key)! + 1
            }
            return .init(status: 201, body: LedgerSample.expenseJSON("e\(n)", amount: 1200, currency: "JPY"),
                         headers: ["X-Change-Set": "cs-e\(n)"])
        case "getExpense":
            let n = Int((r.path ?? "").split(separator: "/").last?.dropFirst() ?? "") ?? 0
            let there = books.withLock { n >= 1 && n <= $0.keys.count && !$0.removed.contains(n) }
            return there ? .init(status: 200, body: LedgerSample.expenseJSON("e\(n)", amount: 1200, currency: "JPY"))
                : .init(status: 404, body: #"{"error":{"code":"not_found","message":"x"}}"#)
        case "listExpenses":
            let ids = books.withLock { b in b.keys.indices.map { $0 + 1 }.filter { !b.removed.contains($0) } }
            let rows = ids.map { LedgerSample.expenseJSON("e\($0)", amount: 1200, currency: "JPY") }.joined(separator: ",")
            return .init(status: 200, body: #"{"items":[\#(rows)],"next_cursor":null}"#)
        case "deleteExpense":
            if let n = Int((r.path ?? "").split(separator: "/").last?.dropFirst() ?? "") { remove(n) }
            return .init(status: 204, body: nil, headers: ["X-Change-Set": "cs-d"])
        case "uploadAttachment":
            books.withLock { b in if !b.receipts.contains(key) { b.receipts.append(key) } }
            return .init(status: 201, body: Self.attachment)
        default: return nil
        }
    }

    static let attachment = #"{"id":"at1",\#(Sample.stamp),"role":"receipt","mime":"image/jpeg","size":3,"filename":"r.jpg","taken_at":null,"uploaded_by_member_id":"a","visibility":"book","target":{"type":"expense","id":"e1"},"photo":null,"urls":{"content":"/api/v1/books/b/attachments/at1/content","thumb":"/api/v1/books/b/attachments/at1/thumb"}}"#
}

/// iOS 03 第一部分的账本几条：每一条都是「修之前失败、修之后通过」。
@Suite @MainActor struct LedgerSafetyTests {
    static func folder() -> URL {
        FileManager.default.temporaryDirectory.appending(path: "ledger-safety-\(UUID().uuidString)")
    }

    func env(_ t: FakeTransport, root: URL = LedgerSafetyTests.folder(), owner: String? = "u1") -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        let env = AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                                 cache: LocalCache.make(inMemory: true), outbox: OutboxStore(root: root))
        env.outbox.owner = { owner }
        return env
    }

    func sent(_ t: FakeTransport, _ suffix: String, _ method: HTTPRequest.Method = .post) -> [HTTPRequest] {
        t.requests.map(\.0).filter { $0.method == method && $0.path?.hasSuffix(suffix) == true }
    }

    static let offline = URLError(.notConnectedToInternet)
    static let photo = ReceiptFile(data: Data([1, 2, 3]), name: "r.jpg", type: "image/jpeg")

    // MARK: - 3 读不出来不等于空

    @Test func anIndexThatCannotBeReadIsNotOverwritten() throws {
        let root = Self.folder(), index = root.appending(path: "index.json")
        OutboxSync.enqueue(OutboxStore(root: root), key: "k1", owner: "u1", bookID: "b", body: OutboxSyncTests.body(),
                           receipt: Self.photo, sentAt: nil)
        try FileManager.default.setAttributes([.posixPermissions: 0], ofItemAtPath: index.path)
        let locked = OutboxStore(root: root)
        OutboxSync.enqueue(locked, key: "k2", owner: "u1", bookID: "b", body: OutboxSyncTests.body(), receipt: nil, sentAt: nil)
        locked.remove("k2")
        try FileManager.default.setAttributes([.posixPermissions: 0o600], ofItemAtPath: index.path)
        let again = OutboxStore(root: root)
        #expect(again.items.map(\.key) == ["k1"])
        #expect(again.items.first?.receipt != nil)
    }

    @Test func oneBrokenEntryDoesNotTakeTheOthersWithIt() throws {
        let root = Self.folder(), index = root.appending(path: "index.json")
        let store = OutboxStore(root: root)
        for key in ["k1", "k2", "k3"] {
            OutboxSync.enqueue(store, key: key, owner: "u1", bookID: "b", body: OutboxSyncTests.body(), receipt: nil, sentAt: nil)
        }
        var list = try #require(try JSONSerialization.jsonObject(with: Data(contentsOf: index)) as? [[String: Any]])
        list[1]["body"] = "not an expense"
        try JSONSerialization.data(withJSONObject: list).write(to: index)
        #expect(OutboxStore(root: root).items.map(\.key) == ["k1", "k3"])
    }

    // MARK: - 4 先存后发

    @Test func theExpenseIsOnDiskBeforeTheRequestLeaves() async throws {
        let t = FakeTransport(), root = Self.folder(), server = LedgerServer()
        t.respond = server.answer
        let seen = Mutex<Data?>(nil)
        t.onRequest = { [index = root.appending(path: "index.json")] op in
            if op == "createExpense" { seen.withLock { $0 = try? Data(contentsOf: index) } }
        }
        let env = env(t, root: root)
        _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil)
        let key = try #require(server.expenses.first)
        let onDisk = String(decoding: seen.withLock { $0 } ?? Data(), as: UTF8.self)
        #expect(onDisk.contains(key), "请求发出时手机上还没有这一笔")
        #expect(OutboxStore(root: root).items.isEmpty, "收下以后删掉")
    }

    @Test func theLoopLeavesAnExpenseAloneWhileItsFirstRequestIsStillOut() async throws {
        let t = FakeTransport(), gate = Gate(), server = LedgerServer()
        t.respond = server.answer
        t.onRequest = { op in if op == "createExpense" { await gate.pass() } }
        let env = env(t)
        env.outbox.slowAfter = .zero
        guard case .queued = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil)
        else { Issue.record("expected queued"); return }
        await gate.arrived()
        let loop = Task { await env.outbox.run(force: true) }
        for _ in 0..<200 { await Task.yield() }
        #expect(sent(t, "/expenses").count == 1, "同一笔同时发了两次")
        await gate.release()
        await loop.value
    }

    // MARK: - 5 冲突之后

    @Test func afterMineFailedSavingAgainStillAsksInsteadOfOverwriting() async throws {
        let t = FakeTransport(), env = env(t)
        let ledger = LedgerStore(bookID: "b", env: env)
        let e = try LedgerSample.expense("e1", description: "晚饭", version: 1)
        let model = ExpenseSheetModel(request: .edit(e), book: try SettingsSample.book(), members: try LedgerSample.four(),
                                      today: "2026-12-11")
        func theirs(_ version: Int, _ text: String) -> FakeTransport.Reply {
            .init(status: 409, body: SettingsSample.conflict(LedgerSample.expenseJSON("e1", description: text, version: version)))
        }
        func versions() -> [String?] { sent(t, "/expenses/e1", .patch).map { SettingsSample.header($0, "If-Match") } }
        model.values.description = "我的晚饭"
        t.reply("patchExpense", theirs(2, "对方的晚饭"))
        await model.submit(ledger: ledger, env: env) {}
        #expect(model.conflict?.theirs.version == 2)
        t.failWith = Self.offline
        await model.useMine(ledger: ledger, env: env) {}
        #expect(model.error != nil)
        // 断网的时候第三个改动到了。保存：仍然带我看着改的那一版，服务端再说一次冲突。
        t.failWith = nil
        t.reply("patchExpense", theirs(3, "又改了"))
        await model.submit(ledger: ledger, env: env) {}
        #expect(versions() == ["\"1\"", "\"2\"", "\"1\""])
        #expect(model.conflict?.theirs.version == 3)
        // 看过第三版之后「用我的」才写上去。
        t.reply("patchExpense", .init(status: 200, body: LedgerSample.expenseJSON("e1", description: "我的晚饭", version: 4)))
        var closed = false
        await model.useMine(ledger: ledger, env: env) { closed = true }
        #expect(versions().last == "\"3\"")
        #expect(closed && model.conflict == nil)
    }

    // MARK: - 6 换了人

    @Test func anotherPersonLoggingInStopsTheRestOfTheQueue() async throws {
        let t = FakeTransport(), gate = Gate(), server = LedgerServer(), env = env(t)
        t.respond = server.answer
        env.network.setSystemOffline(true)
        for _ in 0..<2 {
            _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: Self.photo)
        }
        env.network.setSystemOffline(false)
        t.onRequest = { op in if op == "createExpense" { await gate.pass() } }
        let loop = Task { await env.outbox.run(force: true) }
        await gate.arrived()
        env.outbox.owner = { "u2" }
        await gate.release()
        await loop.value
        #expect(sent(t, "/expenses").count == 1, "第二笔用新的人的身份发出去了")
        #expect(server.receipts.isEmpty, "小票用新的人的身份传上去了")
        #expect(env.outbox.synced.isEmpty && !env.outbox.needsLogin)
        #expect(env.outbox.count(owner: "u1") == 2)
    }

    // MARK: - 7 转账

    @Test func aTransferTriedAgainUsesTheSameKeyAfterReadingTheLedger() async throws {
        let t = FakeTransport(), env = env(t)
        let ledger = LedgerStore(bookID: "b", env: env)
        let x = LedgerTransfer(id: nil, from: "a", to: "b", amount: .init(amount: 100, currency: "CNY"),
                               status: .suggested, version: nil, updatedBy: nil)
        let still = #"{"settled":false,"transfers":[{"id":null,"version":null,"from_member_id":"a","to_member_id":"b","amount":{"amount":100,"currency":"CNY"},"status":"suggested"}]}"#
        // 第一次发的到得晚：重读时还没有，再标的时候已经有了。
        let marked = LedgerStoreWriteTests.transfer("t1", from: "a", to: "b", status: "sent", version: 1, by: "a")
        t.respond = { [unowned t] _, op in
            guard op == "getSettlement" else { return nil }
            let tries = t.requests.count { $0.0.method == .post && $0.0.path?.hasSuffix("/transfers") == true }
            return .init(status: 200, body: tries < 2 ? still : still.replacingOccurrences(of: "}]}", with: "},\(marked)]}"))
        }
        // 服务器出错：不知道记上没有。
        await ledger.transfer("row", .mark(x, onBehalfOf: nil), env: env)
        #expect(!sent(t, "/settlement", .get).isEmpty, "失败后先重读")
        t.reply("markTransferSent", .init(status: 201, body: LedgerStoreWriteTests.transfer(
            "t1", from: "a", to: "b", status: "sent", version: 1, by: "a")))
        #expect(await ledger.transfer("row", .mark(x, onBehalfOf: nil), env: env) == .saved)
        #expect(Set(sent(t, "/transfers").map(LedgerServer.key)).count == 1)
        // 记上之后再标一笔一样的：是另一笔，换一个键。
        await ledger.transfer("row", .mark(x, onBehalfOf: nil), env: env)
        #expect(Set(sent(t, "/transfers").map(LedgerServer.key)).count == 2)
    }

    // MARK: - 13 小票

    @Test func aReceiptTriedAgainFromTheSheetUsesTheSameKey() async throws {
        let t = FakeTransport(), env = env(t)
        t.reply("createExpense", OutboxLiveTests.created("e1", amount: 1200))
        let ledger = LedgerStore(bookID: "b", env: env)
        let model = ExpenseSheetModel(request: .create(ExpensePrefill()), book: try SettingsSample.book(),
                                      members: try LedgerSample.four(), today: "2026-12-11")
        model.values.amount = "1200"
        model.receipt = Self.photo
        await model.submit(ledger: ledger, env: env) {}
        guard case .failed = model.upload else { Issue.record("expected a failed receipt, got \(model.upload)"); return }
        t.reply("uploadAttachment", .init(status: 201, body: LedgerServer.attachment))
        await model.retryReceipt(ledger: ledger, env: env)
        #expect(model.upload == .done)
        let keys = sent(t, "/attachments").map(LedgerServer.key)
        #expect(keys.count == 2 && Set(keys).count == 1)
    }
}

/// 磁盘：可以让写入失败（空间不够），或者读不出（还没解锁）。
final class FakeDisk: Sendable {
    private let state = Mutex((full: false, locked: false))
    var full: Bool { get { state.withLock { $0.full } } set { state.withLock { $0.full = newValue } } }
    var locked: Bool { get { state.withLock { $0.locked } } set { state.withLock { $0.locked = newValue } } }

    var files: OutboxStore.Files {
        let real = OutboxStore.Files()
        return .init(read: { [self] url in
            if locked { throw CocoaError(.fileReadNoPermission) }
            return try real.read(url)
        }, write: { [self] data, url in
            if full { throw CocoaError(.fileWriteOutOfSpace) }
            try real.write(data, url)
        })
    }
}

/// 存盘：读不出、坏记录、写不进去、上一版写的文件。
@Suite @MainActor struct OutboxStoreSafetyTests {
    func add(_ store: OutboxStore, _ key: String, owner: String = "u1", receipt: ReceiptFile? = nil) -> QueuedExpense? {
        OutboxSync.enqueue(store, key: key, owner: owner, bookID: "b", body: OutboxSyncTests.body(), receipt: receipt,
                           sentAt: nil)
    }

    @Test func lockedStorageIsReadAgainOnceItOpens() throws {
        let root = LedgerSafetyTests.folder(), disk = FakeDisk()
        #expect(add(OutboxStore(root: root), "k1", receipt: LedgerSafetyTests.photo) != nil)
        disk.locked = true
        let store = OutboxStore(root: root, disk: disk.files)
        #expect(!store.readable && store.items.isEmpty)
        #expect(add(store, "k2") == nil, "读不出时不写")
        disk.locked = false
        store.reread()
        #expect(store.readable && store.items.map(\.key) == ["k1"])
        #expect(try store.receiptData(#require(store.items[0].receipt)) != nil)
    }

    @Test func aBrokenEntryIsKeptAsideAndSaidOnceToItsOwner() throws {
        let root = LedgerSafetyTests.folder(), index = root.appending(path: "index.json")
        let first = OutboxStore(root: root)
        #expect(add(first, "k1") != nil && add(first, "k2", receipt: LedgerSafetyTests.photo) != nil)
        var list = try #require(try JSONSerialization.jsonObject(with: Data(contentsOf: index)) as? [[String: Any]])
        list[1]["state"] = "from the future"
        try JSONSerialization.data(withJSONObject: list).write(to: index)

        let store = OutboxStore(root: root)
        #expect(store.items.map(\.key) == ["k1"] && store.broken.map(\.owner) == ["u1"])
        let kept = try Data(contentsOf: root.appending(path: "broken").appending(path: store.broken[0].file))
        #expect(String(decoding: kept, as: UTF8.self).contains("from the future"))
        #expect(FileManager.default.fileExists(atPath: root.appending(path: "receipts/k2").path), "坏记录的小票不清")

        let outbox = Outbox(store: store, api: nil, network: nil)
        outbox.owner = { "u2" }
        #expect(!outbox.showsBroken, "别人的不说")
        outbox.owner = { "u1" }
        #expect(outbox.showsBroken)
        outbox.acknowledgeBroken()
        #expect(!outbox.showsBroken)
        let again = OutboxStore(root: root)
        #expect(again.broken.isEmpty && again.items.map(\.key) == ["k1"])
        again.removeBroken(owner: "u1")
        #expect(try FileManager.default.contentsOfDirectory(atPath: root.appending(path: "broken").path).isEmpty)
    }

    @Test func aFileThatIsNotJSONIsKeptWholeAndRecordingGoesOn() throws {
        let root = LedgerSafetyTests.folder()
        _ = OutboxStore(root: root)
        try Data("[{\"key\":".utf8).write(to: root.appending(path: "index.json"))
        let store = OutboxStore(root: root)
        #expect(store.readable && store.items.isEmpty && store.broken.count == 1)
        #expect(add(store, "k1") != nil)
        #expect(OutboxStore(root: root).items.map(\.key) == ["k1"])
    }

    @Test func brokenEntriesThatCannotBeKeptAsideStopAllWriting() throws {
        let root = LedgerSafetyTests.folder(), index = root.appending(path: "index.json"), disk = FakeDisk()
        _ = OutboxStore(root: root)
        try Data(#"[{"key":"odd"}]"#.utf8).write(to: index)
        disk.full = true
        let store = OutboxStore(root: root, disk: disk.files)
        #expect(!store.readable)
        #expect(try String(contentsOf: index, encoding: .utf8).contains("odd"))
        disk.full = false
        store.reread()
        #expect(store.readable && store.broken.count == 1)
    }

    /// 上一版（f582979 到 3861198）写的样子：没有的键不写，时刻是毫秒。
    @Test func readsWhatTheVersionBeforeWrote() throws {
        let root = LedgerSafetyTests.folder()
        _ = OutboxStore(root: root)
        let body = String(decoding: try JSONEncoder().encode(OutboxSyncTests.body(300)), as: UTF8.self)
        let old = """
        [{"key":"exp-1","owner":"u1","bookID":"b","body":\(body),"createdAt":1796000000123,"state":"waiting",
          "firstSentAt":1796000000123,"tries":2,"nextTryAt":1796000060000,
          "receipt":{"file":"exp-1","name":"r.jpg","type":"image/jpeg","bytes":3}},
         {"key":"exp-2","owner":"u1","bookID":"b","body":\(body),"createdAt":1796000001000,"state":"failed","tries":0,
          "nextTryAt":1796000001000,"error":{"status":409,"code":"book_archived"}}]
        """
        try Data(old.utf8).write(to: root.appending(path: "index.json"))
        let store = OutboxStore(root: root)
        #expect(store.items.map(\.key) == ["exp-1", "exp-2"] && store.broken.isEmpty)
        #expect(store.items[0].body == OutboxSyncTests.body(300) && store.items[0].tries == 2)
        #expect(store.items[1].error?.code == "book_archived")
    }

    @Test func receiptsNobodyNeedsAreSwept() throws {
        let root = LedgerSafetyTests.folder()
        #expect(add(OutboxStore(root: root), "k1", receipt: LedgerSafetyTests.photo) != nil)
        try Data([9]).write(to: root.appending(path: "receipts/orphan"))
        _ = OutboxStore(root: root)
        #expect(try FileManager.default.contentsOfDirectory(atPath: root.appending(path: "receipts").path) == ["k1"])
    }
}

/// 记一笔的每一步被关掉、写不进去、换人、过期：每种情况服务端都正好一笔。
@Suite @MainActor struct RecordingSafetyTests {
    let base = LedgerSafetyTests()
    static let refusal = FakeTransport.Reply(
        status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"date_outside_book"}}}"#)
    static let expired = FakeTransport.Reply(status: 401, body: #"{"error":{"code":"unauthenticated","message":"x","details":{}}}"#)

    func env(_ t: FakeTransport, root: URL = LedgerSafetyTests.folder(), disk: FakeDisk = FakeDisk()) -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        let env = AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                                 cache: LocalCache.make(inMemory: true), outbox: OutboxStore(root: root, disk: disk.files))
        env.outbox.owner = { "u1" }
        return env
    }

    func record(_ env: AppEnvironment, receipt: ReceiptFile? = nil) async throws -> Outbox.CreateResult {
        try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: receipt)
    }

    /// 在 `operation` 发出的那一刻把手机上的东西拍下来（App 在这里被关掉），返回拍下的文件夹。
    func killed(at operation: String, server: LedgerServer) async throws -> URL {
        let root = LedgerSafetyTests.folder(), copy = LedgerSafetyTests.folder(), t = FakeTransport()
        t.respond = server.answer
        t.onRequest = { op in if op == operation { try? FileManager.default.copyItem(at: root, to: copy) } }
        let env = env(t, root: root)
        let r = try await record(env, receipt: LedgerSafetyTests.photo)
        if case .created(let e, let cs, let key) = r {
            #expect(await env.outbox.uploadReceipt(LedgerSafetyTests.photo, key: key, bookID: "b", expenseID: e.id,
                                                   changeSetID: cs) == nil)
        }
        #expect(env.outbox.items.isEmpty && env.outbox.inFlight.isEmpty)
        return copy
    }

    func reopen(_ root: URL, server: LedgerServer) async -> Outbox {
        let t = FakeTransport()
        t.respond = server.answer
        let env = env(t, root: root)
        await env.outbox.run(force: true)
        return env.outbox
    }

    @Test func killedAfterTheServerRecordedItButBeforeTheAnswer() async throws {
        let server = LedgerServer()
        let outbox = await reopen(try await killed(at: "createExpense", server: server), server: server)
        #expect(outbox.items.isEmpty)
        #expect(server.expenses.count == 1 && server.receipts.count == 1)
    }

    @Test func killedBeforeTheRequestReachedTheServer() async throws {
        let copy = try await killed(at: "createExpense", server: LedgerServer()), server = LedgerServer()
        let outbox = await reopen(copy, server: server)
        #expect(outbox.items.isEmpty)
        #expect(server.expenses.count == 1 && server.receipts.count == 1)
    }

    @Test func killedWhileTheReceiptWasGoingUp() async throws {
        let server = LedgerServer()
        let copy = try await killed(at: "uploadAttachment", server: server)
        #expect(OutboxStore(root: copy).items.first?.created?.expenseID == "e1", "账不再发，只剩小票")
        let outbox = await reopen(copy, server: server)
        #expect(outbox.items.isEmpty)
        #expect(server.expenses.count == 1 && server.receipts.count == 1)
    }

    @Test func aRefusalLeavesNothingOnThePhone() async throws {
        let t = FakeTransport(), root = LedgerSafetyTests.folder(), env = env(t, root: root)
        t.reply("createExpense", Self.refusal)
        await #expect(throws: APIError.self) { _ = try await record(env, receipt: LedgerSafetyTests.photo) }
        #expect(OutboxStore(root: root).items.isEmpty && env.outbox.inFlight.isEmpty)
    }

    /// 面板已经说「待同步」之后才拒收：不能悄悄没了。
    @Test func aRefusalAfterTheSheetSaidQueuedIsShownWithItsReason() async throws {
        let t = FakeTransport(), gate = Gate(), env = env(t)
        env.outbox.slowAfter = .zero
        t.reply("createExpense", Self.refusal)
        t.onRequest = { _ in await gate.pass() }
        guard case .queued(let key) = try await record(env) else { Issue.record("expected queued"); return }
        #expect(env.outbox.isSending(key) && env.outbox.withdraw(key) == .busy, "在路上的拿不回来")
        await gate.release()
        while env.outbox.isSending(key) { await Task.yield() }
        #expect(env.outbox.items.first?.state == .failed && env.outbox.items.first?.error?.rule == "date_outside_book")
    }

    @Test func undoingAQueuedOneThatArrivedMeanwhileSaysSo() async throws {
        let t = FakeTransport(), gate = Gate(), server = LedgerServer(), env = env(t)
        env.outbox.slowAfter = .zero
        t.respond = server.answer
        t.onRequest = { _ in await gate.pass() }
        guard case .queued(let key) = try await record(env) else { Issue.record("expected queued"); return }
        await gate.release()
        while env.outbox.isSending(key) { await Task.yield() }
        #expect(env.outbox.withdraw(key) == .arrived(changeSetID: "cs-e1"))
    }

    @Test func anExpiredLoginKeepsItAndItGoesOutOnceAfterwards() async throws {
        let t = FakeTransport(), server = LedgerServer(), env = env(t)
        t.reply("createExpense", Self.expired)
        t.respond = server.answer
        guard case .queued = try await record(env) else { Issue.record("expected queued"); return }
        #expect(env.outbox.needsLogin)
        await env.outbox.run(force: true)
        #expect(env.outbox.items.isEmpty && !env.outbox.needsLogin)
        #expect(server.expenses.count == 1)
    }

    @Test func someoneElseLoggedInWhileItWasOutSaysNothingToThem() async throws {
        let t = FakeTransport(), gate = Gate(), server = LedgerServer(), env = env(t)
        t.respond = server.answer
        t.onRequest = { op in if op == "createExpense" { await gate.pass() } }
        let recording = Task { try await record(env, receipt: LedgerSafetyTests.photo) }
        await gate.arrived()
        env.outbox.owner = { "u2" }
        await gate.release()
        #expect(try await recording.value == .ownerChanged)
        #expect(env.outbox.synced.isEmpty && env.outbox.inFlight.isEmpty)
        #expect(server.receipts.isEmpty && env.outbox.mine(in: "b").isEmpty)
        // 他回来以后只剩小票要传，账不再记一次。
        env.outbox.owner = { "u1" }
        await env.outbox.run(force: true)
        #expect(env.outbox.items.isEmpty && server.expenses.count == 1 && server.receipts.count == 1)
    }

    /// 没等到回答就撤回、又原样记一次：第一次其实到了，也只有一笔。
    @Test func undoingAnUnansweredOneAndRecordingItAgainIsStillOneExpense() async throws {
        let t = FakeTransport(), server = LedgerServer(), env = env(t)
        t.reply("createExpense", .init(status: 503, body: nil))
        t.respond = server.answer
        guard case .queued(let key) = try await record(env) else { Issue.record("expected queued"); return }
        #expect(env.outbox.withdraw(key) == .removed)
        guard case .created(_, _, let again) = try await record(env) else { Issue.record("expected created"); return }
        #expect(again == key)
        #expect(server.live == 1)
    }

    /// 第一次其实到了，人在账本里把它删掉，又原样记一次：是另一笔，不能拿第一次的回答说记上了。
    @Test(arguments: [false, true]) func recordingItAgainAfterDeletingTheLostOneIsRecorded(_ offline: Bool) async throws {
        let t = FakeTransport(), server = LedgerServer(), env = env(t)
        t.respond = { r, op in
            // 第一次：记上了，回答丢了。
            let first = op == "createExpense" && server.expenses.isEmpty, answer = server.answer(r, op)
            return first ? .init(status: 502, body: nil) : answer
        }
        guard case .queued(let key) = try await record(env) else { Issue.record("expected queued"); return }
        #expect(env.outbox.withdraw(key) == .removed && server.live == 1)
        server.remove(1)
        env.network.setSystemOffline(offline)
        if offline {
            // 没网时先存着，网回来发件箱去发：一样要记上。
            guard case .queued = try await record(env) else { Issue.record("expected queued"); return }
            env.network.setSystemOffline(false)
            await env.outbox.run(force: true)
        } else {
            guard case .created(let e, _, _) = try await record(env) else { Issue.record("expected created"); return }
            #expect(e.id == "e2")
        }
        #expect(server.live == 1 && env.outbox.items.isEmpty, "说记上了，账本里一笔也没有")
        #expect(server.expenses == [key, "\(key)-2"], "换的键由原来的定：中途关掉再发也不会多一笔")
    }

    /// 核对不了还在不在：不说记上了，留着再发。
    @Test func whatCannotBeCheckedIsKept() async throws {
        let t = FakeTransport(), server = LedgerServer(), env = env(t)
        t.reply("createExpense", .init(status: 503, body: nil))
        t.reply("getExpense", .init(status: 503, body: nil))
        t.respond = server.answer
        guard case .queued(let key) = try await record(env) else { Issue.record("expected queued"); return }
        #expect(env.outbox.withdraw(key) == .removed)
        guard case .queued = try await record(env) else { Issue.record("expected queued"); return }
        await env.outbox.run(force: true)
        #expect(env.outbox.items.isEmpty && server.live == 1)
    }

    // MARK: - 写不进去

    @Test func aFullPhoneOfflineSaysItIsNotRecorded() async throws {
        let t = FakeTransport(), disk = FakeDisk(), env = env(t, disk: disk)
        env.network.setSystemOffline(true)
        disk.full = true
        #expect(try await record(env) == .notKept(unsure: false))
        #expect(env.outbox.items.isEmpty && t.requests.isEmpty)
        let ledger = LedgerStore(bookID: "b", env: env)
        #expect(await ledger.createExpense(OutboxSyncTests.body(), receipt: nil, env: env)
            == .failed(Copy.ios.outbox.notKept))
    }

    @Test func aFullPhoneOnlineStillSendsAndATryAgainKeepsTheKey() async throws {
        let t = FakeTransport(), disk = FakeDisk(), server = LedgerServer(), env = env(t, disk: disk)
        disk.full = true
        t.failWith = LedgerSafetyTests.offline
        #expect(try await record(env) == .notKept(unsure: true))
        t.failWith = nil
        t.respond = server.answer
        guard case .created = try await record(env) else { Issue.record("expected created"); return }
        let keys = base.sent(t, "/expenses").map(LedgerServer.key)
        #expect(keys.count == 2 && Set(keys).count == 1)
        // 之后再记一笔一样的是另一笔。
        _ = try await record(env)
        #expect(server.expenses.count == 2)
    }

    /// 发出之前记不下「发出过」：先不发（不然一天多以后可能记两次），账还在。
    @Test func aQueuedOneWaitsWhenItsFirstTryCannotBeNotedDown() async throws {
        let t = FakeTransport(), disk = FakeDisk(), server = LedgerServer(), env = env(t, disk: disk)
        t.respond = server.answer
        env.network.setSystemOffline(true)
        _ = try await record(env)
        env.network.setSystemOffline(false)
        disk.full = true
        await env.outbox.run(force: true)
        #expect(server.expenses.isEmpty && env.outbox.items.count == 1 && env.outbox.cannotWrite)
        disk.full = false
        await env.outbox.run(force: true)
        #expect(server.expenses.count == 1 && env.outbox.items.isEmpty && !env.outbox.cannotWrite)
    }

    // MARK: - 小票、转账

    @Test func aReceiptThatFailedInTheSheetGoesOnFromTheOutboxWithTheSameKey() async throws {
        let t = FakeTransport(), server = LedgerServer(), env = env(t)
        t.reply("uploadAttachment", .init(status: 503, body: nil))
        t.respond = server.answer
        guard case .created(let e, let cs, let key) = try await record(env, receipt: LedgerSafetyTests.photo)
        else { Issue.record("expected created"); return }
        let again = { await env.outbox.uploadReceipt(LedgerSafetyTests.photo, key: key, bookID: "b", expenseID: e.id,
                                                     changeSetID: cs) }
        #expect(await again()?.status == 503)
        #expect(env.outbox.items.first?.created?.expenseID == "e1")
        await env.outbox.run(force: true)
        #expect(env.outbox.items.isEmpty)
        #expect(await again() == nil, "已经传好了，不再传")
        let keys = base.sent(t, "/attachments").map(LedgerServer.key)
        #expect(keys == ["\(key)-r", "\(key)-r"])
    }

    @Test func aTransferIsNotSentAgainUntilTheLedgerWasReadAndStillShowsIt() async throws {
        let t = FakeTransport(), env = env(t)
        let ledger = LedgerStore(bookID: "b", env: env)
        let x = LedgerTransfer(id: nil, from: "a", to: "b", amount: .init(amount: 100, currency: "CNY"),
                               status: .suggested, version: nil, updatedBy: nil)
        t.failWith = LedgerSafetyTests.offline
        await ledger.transfer("row", .mark(x, onBehalfOf: nil), env: env)
        #expect(base.sent(t, "/transfers").count == 1)
        // 还是断着：读不到，就不发。
        await ledger.transfer("row", .mark(x, onBehalfOf: nil), env: env)
        #expect(base.sent(t, "/transfers").count == 1)
        // 通了，读到第一次其实已经标上了：不再发，说一声。
        t.failWith = nil
        t.respond = { _, op in
            op == "getSettlement" ? .init(status: 200, body: #"{"settled":false,"transfers":[]}"#) : nil
        }
        #expect(await ledger.transfer("row", .mark(x, onBehalfOf: nil), env: env)
            == .failed(Copy.ios.ledger.transferChanged))
        #expect(base.sent(t, "/transfers").count == 1)
    }
}
