import Foundation
import HTTPTypes
import Testing
@testable import TravelPaper

/// 发件箱（逐条对照网页 features/outbox/queue.test.ts、sync.test.ts），加上走假接口的整条路：
/// 没网时连记三笔，网络回来后三笔按次序各发一次，每笔带它自己固定的幂等键。
@Suite @MainActor struct OutboxSyncTests {
    static let t0 = Date(timeIntervalSince1970: 1_000_000_000)

    static func body(_ amount: Int = 1200, _ description: String? = "车站便当") -> ExpenseFields {
        ExpenseFields(date: "2026-12-30", description: description, category: "food",
                      amount: .init(amount: amount, currency: "JPY"), charged: nil,
                      payers: [.init(memberID: "m-a", amount: amount)], split: .init(mode: .equal, parts: []),
                      itemID: nil, bookingID: nil, taxRefund: nil)
    }

    /// 一个假的服务端：一个键只记一笔，记下每一次发了什么。
    @MainActor final class Server {
        var sent: [(key: String, amount: Int, body: ExpenseFields)] = []
        var created: [String: Int] = [:]
        var failures: [APIError] = []
        var uploads: [(expenseID: String, changeSet: String?, key: String, bytes: Data)] = []
        var uploadFailures: [APIError] = []
    }

    @MainActor final class Clock {
        var now = Date(timeIntervalSince1970: 1_000_000_000)
        func tick(_ s: TimeInterval) { now = now.addingTimeInterval(s) }
    }

    @MainActor struct Setup {
        let store = OutboxStore.make(inMemory: true)
        let server = Server()
        let clock = Clock()
        var synced: [String] = []

        @MainActor func deps(owner: String? = "person-a", force: Bool = false) -> OutboxSync.Deps {
            let server = server, clock = clock
            return OutboxSync.Deps(
                store: store, owner: { owner }, now: { clock.now }, force: force,
                createExpense: { _, body, key, _ throws(APIError) in
                    server.sent.append((key, body.amount.amount, body))
                    if !server.failures.isEmpty { throw server.failures.removeFirst() }
                    let n = server.created[key] ?? server.created.count + 1
                    server.created[key] = n
                    return ("e-\(n)", "cs-\(n)")
                },
                uploadReceipt: { _, file, expenseID, cs, key throws(APIError) in
                    server.uploads.append((expenseID, cs, key, file.data))
                    if !server.uploadFailures.isEmpty { throw server.uploadFailures.removeFirst() }
                })
        }

        @MainActor @discardableResult
        func add(_ key: String, owner: String = "person-a", body: ExpenseFields = OutboxSyncTests.body(),
                 receipt: ReceiptFile? = nil, sentAt: Date? = nil) -> QueuedExpense? {
            OutboxSync.enqueue(store, key: key, owner: owner, bookID: "b1", body: body, receipt: receipt, sentAt: sentAt,
                               now: clock.now)
        }
    }

    nonisolated static let network = APIError.network
    nonisolated static func refused(_ status: Int, _ code: APIErrorCode, rule: String? = nil) -> APIError {
        let details = rule.map { Data(#"{"rule":"\#($0)"}"#.utf8) }
        return APIError(status: status, code: code, message: "x", details: details)
    }

    @Test func sendsInTheOrderRecordedAndRemovesEachOnceTheServerHasIt() async {
        let s = Setup()
        s.add("first", body: Self.body(100))
        s.clock.tick(0.01)
        s.add("second", body: Self.body(200))
        #expect(await OutboxSync.run(s.deps()) == .done)
        #expect(s.server.sent.map(\.key) == ["first", "second"])
        #expect(s.server.sent.map(\.amount) == [100, 200])
        #expect(s.store.items.isEmpty)
    }

    @Test func sendsTheSameKeyAndBodyEveryTry() async {
        let s = Setup()
        s.add("k", body: Self.body(1500))
        s.server.failures = [Self.network, Self.network]
        #expect(await OutboxSync.run(s.deps()) == .offline)
        s.clock.tick(60)
        #expect(await OutboxSync.run(s.deps()) == .offline)
        s.clock.tick(60)
        #expect(await OutboxSync.run(s.deps()) == .done)
        #expect(s.server.sent.count == 3)
        #expect(Set(s.server.sent.map(\.key)) == ["k"])
        #expect(Set(s.server.sent.map { JSONValue.data($0.body.json) }).count == 1)
    }

    @Test func withoutAnAnswerKeepsItRemembersItMayHaveArrivedAndWaitsLonger() async {
        let s = Setup()
        s.add("k")
        s.server.failures = [Self.network, Self.network]
        _ = await OutboxSync.run(s.deps())
        let first = s.store.items.first
        #expect(first?.state == .waiting && first?.tries == 1 && first?.firstSentAt == Self.t0)
        #expect((first?.nextTryAt ?? .distantPast) > Self.t0)
        // 还没到时候：不发。
        _ = await OutboxSync.run(s.deps())
        #expect(s.server.sent.count == 1)
        // 网络回来了（或者「现在同步」）：马上发。
        _ = await OutboxSync.run(s.deps(force: true))
        #expect(s.server.sent.count == 2)
        #expect(OutboxSync.backoff(1, random: 0.5) == 5)
        #expect(OutboxSync.backoff(3, random: 0.5) == 20)
        #expect(OutboxSync.backoff(20, random: 0.5) == 300)
    }

    @Test func anItemWaitingForItsNextTryHoldsBackTheOnesAfterIt() async {
        let s = Setup()
        s.add("a")
        s.add("b")
        s.server.failures = [Self.network]
        _ = await OutboxSync.run(s.deps())
        _ = await OutboxSync.run(s.deps())
        #expect(s.server.sent.map(\.key) == ["a"])
    }

    @Test(arguments: [
        OutboxSyncTests.refused(400, .invalidRequest),
        OutboxSyncTests.refused(403, .forbidden),
        OutboxSyncTests.refused(404, .notFound),
        OutboxSyncTests.refused(409, .bookArchived),
        OutboxSyncTests.refused(422, .ruleViolation, rule: "date_outside_book"),
    ])
    func aRefusalKeepsItAsNotRecordedWithTheReasonAndGoesOn(_ error: APIError) async {
        let s = Setup()
        s.add("bad")
        s.add("good")
        s.server.failures = [error]
        #expect(await OutboxSync.run(s.deps()) == .done)
        #expect(s.store.items.map(\.key) == ["bad"])
        let left = s.store.items[0]
        #expect(left.state == .failed && left.error?.status == error.status && left.error?.code == error.code.rawValue)
        #expect(left.error?.rule == error.rule)
        // 拒收的不再自己发。
        _ = await OutboxSync.run(s.deps(force: true))
        #expect(s.server.sent.count == 2)
    }

    @Test func a401StopsEverythingAndKeepsTheQueueUntilALogin() async {
        let s = Setup()
        s.add("a")
        s.add("b")
        s.server.failures = [Self.refused(401, .unauthenticated)]
        #expect(await OutboxSync.run(s.deps()) == .login)
        #expect(s.store.items.map { "\($0.key) \($0.state.rawValue)" } == ["a waiting", "b waiting"])
        #expect(await OutboxSync.run(s.deps()) == .done)
        #expect(s.store.items.isEmpty)
    }

    @Test func serverTroubleWaitsAndAfterManyInARowSaysNotRecorded() async {
        let s = Setup()
        s.add("k")
        s.server.failures = Array(repeating: Self.refused(503, .unavailable), count: OutboxSync.maxServerErrors)
        for _ in 1..<OutboxSync.maxServerErrors {
            #expect(await OutboxSync.run(s.deps(force: true)) == .offline)
        }
        #expect(await OutboxSync.run(s.deps(force: true)) == .done)
        #expect(s.store.items.first?.state == .failed && s.store.items.first?.error?.status == 503)
        #expect(OutboxSync.failureOf(Self.refused(429, .rateLimited)) == .retry)
    }

    @Test func neverSendsASecondTimeWhenATryMayHaveArrivedLongerAgoThanTheServerRemembers() async {
        let s = Setup()
        s.add("k", sentAt: Self.t0)
        s.clock.tick(OutboxSync.replayWindow + 1)
        #expect(await OutboxSync.run(s.deps(force: true)) == .done)
        #expect(s.server.sent.isEmpty)
        #expect(s.store.items.first?.state == .check)
    }

    @Test func anExpenseNeverSentCanWaitForDaysAndStillGoes() async {
        let s = Setup()
        s.add("k")
        s.clock.tick(3 * OutboxSync.replayWindow)
        _ = await OutboxSync.run(s.deps())
        #expect(s.server.sent.count == 1)
    }

    @Test func onlySendsTheItemsOfThePersonLoggedIn() async {
        let s = Setup()
        s.add("mine-a", owner: "person-a")
        s.add("mine-b", owner: "person-b")
        _ = await OutboxSync.run(s.deps(owner: "person-b"))
        #expect(s.server.sent.map(\.key) == ["mine-b"])
        #expect(s.store.items.map(\.key) == ["mine-a"])
        #expect(await OutboxSync.run(s.deps(owner: nil)) == .nobody)
        #expect(s.server.sent.count == 1)
    }

    @Test func uploadsTheReceiptAfterTheExpenseInItsChangeSetWithItsOwnStableKey() async {
        let s = Setup()
        s.add("k", receipt: ReceiptFile(data: Data([1, 2, 3]), name: "小票.jpg", type: "image/jpeg"))
        s.server.uploadFailures = [Self.network]
        #expect(await OutboxSync.run(s.deps()) == .offline)
        // 账记上了，只剩小票。账不再发。
        #expect(s.store.items.first?.created == .init(expenseID: "e-1", changeSetID: "cs-1"))
        _ = await OutboxSync.run(s.deps(force: true))
        #expect(s.server.sent.count == 1)
        #expect(s.server.uploads.count == 2)
        for u in s.server.uploads {
            #expect(u.expenseID == "e-1" && u.changeSet == "cs-1" && u.key == "k-r" && u.bytes == Data([1, 2, 3]))
        }
        #expect(s.store.items.isEmpty)
    }

    @Test func aReceiptWhoseChangeSetClosedGoesInOnItsOwnUnderAnotherKey() async {
        let s = Setup()
        s.add("k", receipt: ReceiptFile(data: Data("x".utf8), name: "r.jpg", type: "image/jpeg"))
        s.server.uploadFailures = [Self.refused(422, .ruleViolation, rule: "change_set_not_appendable")]
        _ = await OutboxSync.run(s.deps())
        #expect(s.server.uploads.map { "\($0.changeSet ?? "-") \($0.key)" } == ["cs-1 k-r", "- k-r2"])
        #expect(s.store.items.isEmpty)
    }

    @Test func aRefusedReceiptKeepsTheItemAsNotRecorded() async {
        let s = Setup()
        s.add("k", receipt: ReceiptFile(data: Data("x".utf8), name: "r.jpg", type: "image/jpeg"))
        s.server.uploadFailures = [Self.refused(413, .payloadTooLarge)]
        _ = await OutboxSync.run(s.deps())
        let item = s.store.items.first
        #expect(item?.state == .failed && item?.created?.expenseID == "e-1" && item?.error?.code == "payload_too_large")
    }

    /// 记上过又被删掉的那笔等人决定，不挡住后面的：同一轮里就接着发。
    @Test func whatWasRemovedDoesNotHoldUpTheRest() async {
        let s = Setup()
        s.add("k1", sentAt: s.clock.now)
        s.add("k2", body: Self.body(2))
        s.server.failures = [OutboxSync.removed]
        #expect(await OutboxSync.run(s.deps(force: true)) == .done)
        #expect(s.server.sent.map(\.0) == ["k1", "k2"])
        #expect(s.store.items.map(\.key) == ["k1"] && s.store.items.first?.state == .check)
    }

    @Test func keepsAReceiptUpToASizeABiggerOneIsLeftOut() {
        let s = Setup()
        s.add("small", receipt: ReceiptFile(data: Data(count: 10), name: "r.jpg", type: "image/jpeg"))
        s.add("big", receipt: ReceiptFile(data: Data(count: Outbox.maxReceiptBytes + 1), name: "big.jpg", type: "image/jpeg"))
        #expect(s.store.item("small")?.receipt?.name == "r.jpg")
        #expect(s.store.item("big")?.receipt == nil)
        #expect(s.store.item("big") != nil)
    }

    @Test func survivesARelaunch() throws {
        let root = FileManager.default.temporaryDirectory.appending(path: "outbox-test-\(UUID().uuidString)")
        let first = OutboxStore(root: root)
        OutboxSync.enqueue(first, key: "k1", owner: "a", bookID: "b", body: Self.body(1), receipt:
                            ReceiptFile(data: Data([9]), name: "r.jpg", type: "image/jpeg"), sentAt: nil)
        OutboxSync.enqueue(first, key: "k2", owner: "a", bookID: "b", body: Self.body(2), receipt: nil, sentAt: nil)
        let again = OutboxStore(root: root)
        #expect(again.items.map(\.key) == ["k1", "k2"])
        #expect(again.items[0].body == Self.body(1))
        #expect(try again.receiptData(again.items[0].receipt!)?.data == Data([9]))
        let values = try? root.resourceValues(forKeys: [.isExcludedFromBackupKey])
        #expect(values?.isExcludedFromBackup == true)
    }
}

/// 发件箱接在真的接口客户端上（假的传输层）：记一笔、没网、网络回来、退出登录、换了人。
@Suite @MainActor struct OutboxLiveTests {
    func env(_ t: FakeTransport, owner: String? = "u1") -> AppEnvironment {
        let config = AppConfig(serverURL: URL(string: "http://127.0.0.1:9"), devLogin: false, fixedNow: nil,
                               resetState: false, inMemoryStore: true)
        let env = AppEnvironment(config: config, network: NetworkState(startMonitoring: false), api: makeAPI(t),
                                 cache: LocalCache.make(inMemory: true))
        env.outbox.owner = { owner }
        // 记上的账读得出来：再发一次时要核对它还在不在。
        t.respond = { r, op in
            let id = (r.path ?? "").split(separator: "/").last.map(String.init) ?? ""
            return op == "getExpense" ? .init(status: 200, body: LedgerSample.expenseJSON(id, amount: 1200, currency: "JPY")) : nil
        }
        return env
    }

    static func created(_ id: String, amount: Int) -> FakeTransport.Reply {
        .init(status: 201, body: LedgerSample.expenseJSON(id, amount: amount, currency: "JPY"),
              headers: ["X-Change-Set": "cs-\(id)"])
    }

    func posts(_ t: FakeTransport) -> [(key: String?, body: String)] {
        t.requests.filter { $0.0.method == .post && $0.0.path?.hasSuffix("/expenses") == true }
            .map { ($0.0.headerFields[HTTPField.Name("Idempotency-Key")!], $0.1 ?? "") }
    }

    @Test func threeExpensesRecordedOfflineGoOutOnceEachInOrderWhenTheNetworkReturns() async throws {
        let t = FakeTransport()
        let env = env(t)
        t.failWith = URLError(.notConnectedToInternet)
        var keys: [String] = []
        for amount in [1100, 1200, 1300] {
            let r = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(amount), receipt: nil)
            guard case .queued(let key) = r else { Issue.record("expected queued, got \(r)"); return }
            keys.append(key)
        }
        #expect(Set(keys).count == 3)
        #expect(env.outbox.mine(in: "b").map(\.key) == keys)
        // 还没网：再试一次，第一笔用它原来的键，后面的不发。
        await env.outbox.run(force: true)
        let tried = posts(t).map(\.key)
        #expect(tried.count == 4)
        #expect(tried.suffix(1) == [keys[0]])
        // 网络回来了。
        t.failWith = nil
        for (i, amount) in [1100, 1200, 1300].enumerated() { t.reply("createExpense", Self.created("e\(i)", amount: amount)) }
        let before = posts(t).count
        await env.outbox.run(force: true)
        let sent = Array(posts(t).dropFirst(before))
        #expect(sent.map(\.key) == keys.map(Optional.some))
        #expect(sent.map { $0.body.filter { !$0.isWhitespace } }.map { $0.contains(#""amount":1100"#) } == [true, false, false])
        #expect(sent[2].body.filter { !$0.isWhitespace }.contains(#""amount":1300"#))
        #expect(env.outbox.mine(in: "b").isEmpty)
        #expect(env.outbox.synced["b"] == 3)
        // 另一个理由再同步一次：什么也不多发。
        await env.outbox.run(force: true)
        #expect(posts(t).count == before + 3)
    }

    /// 等了 `slow` 还没回答：马上存进发件箱（不等请求超时）；回答后来到了，发件箱里那一笔就不用再发，只记一次。
    @Test func aSlowAnswerIsKeptAfterTheWaitAndTheLateAnswerSettlesItOnce() async throws {
        let t = FakeTransport()
        let env = env(t)
        env.outbox.slowAfter = .milliseconds(100)
        t.delay = .milliseconds(1500)
        t.reply("createExpense", Self.created("e1", amount: 1200))
        let clock = ContinuousClock()
        let start = clock.now
        let r = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(1200), receipt: nil)
        #expect(clock.now - start < .milliseconds(1000), "等到了请求结束才回来")
        guard case .queued(let key) = r else { Issue.record("expected queued, got \(r)"); return }
        #expect(env.outbox.mine(in: "b").map(\.key) == [key])
        #expect(env.outbox.items.first?.firstSentAt != nil, "可能已经到了：标着发出过")
        for _ in 0..<40 where !env.outbox.items.isEmpty { try await Task.sleep(for: .milliseconds(100)) }
        #expect(env.outbox.items.isEmpty)
        #expect(env.outbox.synced["b"] == 1)
        #expect(posts(t).count == 1)
    }

    @Test func aRefusalOnSyncMarksTheItemWithTheReasonAndItCanBeDiscarded() async throws {
        let t = FakeTransport()
        let env = env(t)
        t.failWith = URLError(.notConnectedToInternet)
        _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(500), receipt: nil)
        t.failWith = nil
        t.reply("createExpense", .init(status: 409, body: #"{"error":{"code":"book_archived","message":"x","details":{}}}"#))
        await env.outbox.run(force: true)
        let item = try #require(env.outbox.mine(in: "b").first)
        #expect(item.state == .failed && item.error?.code == "book_archived")
        #expect(env.outbox.discard(item.key))
        #expect(env.outbox.mine(in: "b").isEmpty)
    }

    @Test func onlineAnsweredIsSentOnceWithAKeyAndNothingIsKept() async throws {
        let t = FakeTransport()
        let env = env(t)
        t.reply("createExpense", Self.created("e1", amount: 1200))
        let r = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil)
        guard case .created(let e, let cs, _) = r else { Issue.record("expected created"); return }
        #expect(e.id == "e1" && cs == "cs-e1")
        #expect(posts(t).first?.key?.hasPrefix("exp-") == true)
        #expect(env.outbox.items.isEmpty)
        let key = try #require(posts(t).first?.key)
        #expect(key.count <= 128 && key.allSatisfy { $0.isASCII && !$0.isWhitespace })
    }

    @Test func aRefusalWhileRecordingIsNotKeptTheSheetSaysWhy() async {
        let t = FakeTransport()
        let env = env(t)
        t.reply("createExpense", .init(status: 422, body: #"{"error":{"code":"rule_violation","message":"x","details":{"rule":"date_outside_book"}}}"#))
        await #expect(throws: APIError.self) {
            _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil)
        }
        #expect(env.outbox.items.isEmpty)
    }

    @Test func theSystemSaysOfflineKeptAtOnceWithoutTryingMarkedAsNeverSent() async throws {
        let t = FakeTransport()
        let env = env(t)
        env.network.setSystemOffline(true)
        _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil)
        #expect(t.requests.isEmpty)
        #expect(env.outbox.items.first?.firstSentAt == nil)
        #expect(env.outbox.items.first?.owner == "u1")
    }

    @Test func eachPersonOnlySeesAndSendsTheirOwnAndALogoutDiscardsOnlyTheirs() async throws {
        let t = FakeTransport()
        let env = env(t, owner: "u1")
        env.network.setSystemOffline(true)
        _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(1), receipt: nil)
        var who = "u2"
        env.outbox.owner = { who }
        _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(2), receipt: nil)
        // u2 只看得到自己的那一笔；u1 的在手机上等着（登录页说一句）。
        #expect(env.outbox.mine(in: "b").map(\.body.amount.amount) == [2])
        #expect(env.outbox.othersWaiting)
        #expect(env.outbox.count(owner: "u1") == 1 && env.outbox.count(owner: "u2") == 1)
        // 网络回来：只发 u2 的。
        env.network.setSystemOffline(false)
        t.reply("createExpense", Self.created("e2", amount: 2))
        await env.outbox.run(force: true)
        #expect(posts(t).count == 1)
        #expect(posts(t)[0].body.filter { !$0.isWhitespace }.contains(#""amount":2"#))
        // u1 回来、退出登录（确认过）：他的丢掉。
        who = "u1"
        #expect(env.outbox.count(owner: "u1") == 1)
        env.outbox.discardOwner("u1")
        #expect(env.outbox.items.isEmpty)
        #expect(!env.outbox.othersWaiting)
    }

    @Test func aSessionThatEndedKeepsEverythingAndWaitsForALogin() async throws {
        let t = FakeTransport()
        let env = env(t)
        t.failWith = URLError(.notConnectedToInternet)
        _ = try await env.outbox.createOrQueue(bookID: "b", body: OutboxSyncTests.body(), receipt: nil)
        t.failWith = nil
        t.reply("createExpense", .init(status: 401, body: #"{"error":{"code":"unauthenticated","message":"x","details":{}}}"#))
        await env.outbox.run(force: true)
        #expect(env.outbox.needsLogin)
        #expect(env.outbox.items.count == 1 && env.outbox.items[0].state == .waiting)
    }

    @Test func aReceiptGoesUpAsTheFileWithItsOwnTypeOntoTheExpense() async throws {
        let t = FakeTransport()
        let env = env(t)
        t.reply("uploadAttachment", .init(status: 201, body: nil))
        let ledger = LedgerStore(bookID: "b", env: env)
        _ = await ledger.uploadReceipt(ReceiptFile(data: Data("jpeg".utf8), name: "小票.jpg", type: "image/jpeg"),
                                       key: "k", expenseID: "e1", changeSetID: "cs-1", env: env)
        let r = try #require(t.requests.first { $0.0.path?.hasSuffix("/attachments") == true })
        #expect(r.0.headerFields[HTTPField.Name("X-Change-Set")!] == "cs-1")
        let body = r.1 ?? ""
        #expect(body.contains(#"form-data; name="file"; filename="小票.jpg""#) && body.contains("content-type: image/jpeg"))
        #expect(body.contains(#""type" : "expense""#) && body.contains(#"name="target""#))
    }

    @Test func anEditSendsOnlyWhatChangedWithNullsAndTheVersionSeen() async throws {
        let t = FakeTransport()
        let env = env(t)
        let ledger = LedgerStore(bookID: "b", env: env)
        let e = try LedgerSample.expense("e1", description: "晚饭", version: 4)
        t.reply("patchExpense", .init(status: 200, body: LedgerSample.expenseJSON("e1", version: 5),
                                      headers: ["X-Change-Set": "cs-5"]))
        let outcome = await ledger.editExpense(e, patch: ["description": .null], env: env)
        guard case .saved(let saved, let cs) = outcome else { Issue.record("expected saved, got \(outcome)"); return }
        #expect(saved?.version == 5 && cs == "cs-5")
        let r = try #require(t.requests.first { $0.0.method == .patch })
        #expect(r.0.headerFields[HTTPField.Name("If-Match")!] == "\"4\"")
        #expect(r.1 == #"{"description":null}"#)
        // 冲突：对方的版本交回来。
        t.reply("deleteExpense", .init(status: 409, body: #"{"error":{"code":"version_conflict","message":"x","details":{"current":\#(LedgerSample.expenseJSON("e1", version: 6))}}}"#))
        let conflict = await ledger.deleteExpense(e, env: env)
        guard case .conflict(let theirs) = conflict else { Issue.record("expected conflict, got \(conflict)"); return }
        #expect(theirs.version == 6)
    }
}
