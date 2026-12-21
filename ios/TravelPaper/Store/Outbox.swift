import Foundation
import HTTPTypes
import Observation
import OpenAPIRuntime
import Synchronization

/// 记一笔的发件箱（设计文档 §6「记账离线可记」，对照网页 features/outbox 的 queue.ts、ops.ts、runtime.ts）：
/// 没网时记的账先存在手机上（`OutboxStore`），联网后按次序一笔一笔发出，每一笔带它自己固定的幂等键。
///
/// 什么时候发：登录（App 打开、重新登录）、网络回来（系统的路径监视）、App 回到前台、账本页出现、刚放进去一笔、
/// 「现在同步」、到了下一次该发的时候。一次只跑一轮。只发现在登录的人的；别人的留着（登录页说一句），不显示也不发。
@MainActor
@Observable
final class Outbox {
    /// 记一笔等服务端这么久；再久就先放进发件箱，面板里说一声（网页 SLOW_MS）。
    nonisolated static let slow: Duration = .seconds(8)
    /// 比这大的小票不存在手机上（账照样存）。
    nonisolated static let maxReceiptBytes = 10 * 1024 * 1024

    nonisolated static func receiptFits(_ r: ReceiptFile) -> Bool { r.data.count <= maxReceiptBytes }

    /// 一个新的幂等键（契约：1–128 个可打印 ASCII 字符）。
    nonisolated static func newKey() -> String { "exp-\(UUID().uuidString.lowercased())" }

    @ObservationIgnored let store: OutboxStore
    /// 记一笔等服务端多久（测试里改短）。
    @ObservationIgnored var slowAfter: Duration = Outbox.slow
    @ObservationIgnored private let api: APIClient?
    @ObservationIgnored private let network: NetworkState?
    @ObservationIgnored private let now: () -> Date
    /// 现在登录的是谁（`SessionStore` 接上）。
    @ObservationIgnored var owner: () -> String? = { nil }

    /// 发件箱里的全部（谁的都有）。界面只拿自己的：`mine(in:)`。
    private(set) var items: [QueuedExpense] = []
    /// 正在发的那一笔。
    private(set) var sending: String?
    /// 登录过期了：登录之前什么也不发。
    private(set) var needsLogin = false
    /// 每本书收下过几次（账本看到它变就重新读）。
    private(set) var synced: [String: Int] = [:]

    @ObservationIgnored private var runTask: Task<Void, Never>?
    @ObservationIgnored private var again: Bool?
    @ObservationIgnored private var timer: Task<Void, Never>?

    init(store: OutboxStore, api: APIClient?, network: NetworkState?, now: @escaping () -> Date = { Date() }) {
        self.store = store
        self.api = api
        self.network = network
        self.now = now
        items = store.items
    }

    // MARK: - 看

    /// 我在这本书里还没发出去的，旧的在前。
    func mine(in bookID: String) -> [QueuedExpense] {
        guard let me = owner() else { return [] }
        return items.filter { $0.owner == me && $0.bookID == bookID }
    }

    /// 我的、记在现在打不开的书里的（退出了、被移出、书删了）：服务端每次都回 404，可以丢掉。
    func mine(outside openable: Set<String>) -> [QueuedExpense] {
        guard let me = owner() else { return [] }
        return items.filter { $0.owner == me && !openable.contains($0.bookID) }
    }

    /// 我一共有几笔没发出去（退出登录前提醒）。
    func count(owner: String) -> Int { items.filter { $0.owner == owner }.count }

    /// 这台手机上有别人（现在没登录的人）没发出去的账：登录页说一句，不说是谁、几笔。
    var othersWaiting: Bool {
        let me = owner()
        return items.contains { $0.owner != me }
    }

    // MARK: - 人能做的（网页 ops.ts）

    /// 丢掉这笔 / 撤回这笔。正在发的那一笔不行（它可能会到），返回 false。
    @discardableResult
    func discard(_ key: String) -> Bool {
        guard sending != key else { return false }
        store.remove(key)
        changed()
        return true
    }

    /// 再发一次：「没记上」之后（人可能把原因改好了），或者「请核对」之后人说明细里没有。键不变：
    /// 第一次其实到了、服务端还记得的话，回来的是那一笔，不会多一笔。
    func retry(_ key: String) {
        guard var item = store.item(key) else { return }
        if item.state == .check { item.firstSentAt = nil }
        item.state = .waiting
        item.tries = 0
        item.nextTryAt = .distantPast
        item.error = nil
        store.put(item)
        changed()
    }

    /// 账记上了，小票被拒收：不要这张小票了。
    func dropReceipt(_ key: String) {
        guard store.item(key)?.created != nil else { return }
        store.remove(key)
        changed()
    }

    /// 确认退出登录（「仍然退出」）：这个人的都丢掉，和提醒里说的一样。
    func discardOwner(_ owner: String) {
        for item in store.items where item.owner == owner { store.remove(item.key) }
        changed()
    }

    /// 界面测试从头开始。
    func clearAll() {
        store.clearAll()
        changed()
    }

    private func changed() {
        items = store.items
        Task { await run() }
    }

    // MARK: - 记一笔

    enum CreateResult: Equatable {
        case created(Expense, changeSetID: String?)
        /// 先存在手机上了（这一笔的键）。
        case queued(String)
    }

    /// 记一笔：带幂等键发出去。没网、没等到回答、服务器出错，或者等了 `slow` 还没回答，就用同一个键放进发件箱
    /// （可能已经到了的那一次和以后每一次都只算一次），结果是 `queued`。拒收（4xx）和 401 照常抛出，面板里说。
    func createOrQueue(bookID: String, body: ExpenseFields, receipt: ReceiptFile?) async throws(APIError) -> CreateResult {
        let key = Self.newKey()
        guard let api else { throw APIError.network }
        guard let owner = owner() else {
            let (e, cs) = try await Self.create(api: api, bookID: bookID, body: body, key: key)
            return .created(e, changeSetID: cs)
        }
        let queue = { (sentAt: Date?) -> CreateResult in
            OutboxSync.enqueue(self.store, key: key, owner: owner, bookID: bookID, body: body, receipt: receipt,
                               sentAt: sentAt, now: self.now())
            self.changed()
            return .queued(key)
        }
        if network?.systemOffline == true { return queue(nil) }
        let attempt = Task { () -> Result<(Expense, String?), APIError> in
            do { return .success(try await Self.create(api: api, bookID: bookID, body: body, key: key)) } catch {
                return .failure(error.asAPIError)
            }
        }
        // 不能用任务组比快慢：组要等每一个子任务结束，而等着的请求不会因为取消而停下，那样「等 8 秒」就成了
        // 「等到请求超时（30 秒）」。
        switch await Self.first(attempt, orNilAfter: slowAfter) {
        case .success(let (e, cs))?: return .created(e, changeSetID: cs)
        case .failure(let error)?:
            guard OutboxSync.failureOf(error) == .retry else { throw error }
            return queue(now())
        case nil:
            let queued = queue(now())
            // 回答后来还是到了：发件箱里这一笔就不用再发了。
            Task { [weak self] in
                guard case .success(let (e, cs)) = await attempt.value else { return }
                self?.settleLate(key, expense: e, changeSetID: cs)
            }
            return queued
        }
    }

    /// `work` 的结果；`limit` 之内没有结果时为 nil（`work` 照样跑完，结果由调用的人另外接）。
    nonisolated static func first<T: Sendable>(_ work: Task<T, Never>, orNilAfter limit: Duration) async -> T? {
        await withCheckedContinuation { (continuation: CheckedContinuation<T?, Never>) in
            let race = Race(continuation)
            let timer = Task {
                guard (try? await Task.sleep(for: limit)) != nil else { return }
                race.finish(nil)
            }
            Task {
                let value = await work.value
                timer.cancel()
                race.finish(value)
            }
        }
    }

    private func settleLate(_ key: String, expense: Expense, changeSetID: String?) {
        guard var item = store.item(key), item.created == nil, sending != key else { return }
        if item.receipt != nil {
            item.created = .init(expenseID: expense.id, changeSetID: changeSetID)
            store.put(item)
        } else {
            store.remove(key)
        }
        synced[item.bookID, default: 0] += 1
        changed()
    }

    // MARK: - 发

    /// 发到时候的（`force`：不管该等多久，网络刚回来、刚登录、人点了「现在同步」）。正在跑一轮时记下再来一轮，
    /// 等它们都跑完才返回。
    func run(force: Bool = false) async {
        if let current = runTask {
            again = (again ?? false) || force
            await current.value
            return
        }
        // 跑完的那一刻就放下（在同一个主线程的步子里），不等调用的人醒来：中间另一个触发看到的不会是已经跑完的一轮
        // （那样它记下的「再来一轮」没人接）。
        let task = Task {
            await loop(force)
            runTask = nil
        }
        runTask = task
        await task.value
    }

    private func loop(_ force: Bool) async {
        var next: Bool? = force
        while let f = next {
            again = nil
            await once(force: f)
            next = again
        }
    }

    private func once(force: Bool) async {
        guard network?.systemOffline != true, let api else {
            items = store.items
            return
        }
        let outcome = await OutboxSync.run(deps(api: api, force: force))
        needsLogin = outcome == .login
        items = store.items
        scheduleNext()
    }

    private func deps(api: APIClient, force: Bool) -> OutboxSync.Deps {
        var d = OutboxSync.Deps(
            store: store, owner: owner(), now: now, force: force,
            createExpense: { bookID, body, key throws(APIError) in
                let (e, cs) = try await Self.create(api: api, bookID: bookID, body: body, key: key)
                return (e.id, cs)
            },
            uploadReceipt: { bookID, file, expenseID, changeSetID, key throws(APIError) in
                _ = try await Self.upload(api: api, bookID: bookID, file: file, expenseID: expenseID,
                                          changeSetID: changeSetID, key: key)
            })
        d.onSending = { [weak self] key in
            self?.sending = key
            if let self { self.items = self.store.items }
        }
        d.onSynced = { [weak self] bookID in self?.synced[bookID, default: 0] += 1 }
        return d
    }

    /// 下一笔该发的时候再跑一轮（至少隔 1 秒）。
    private func scheduleNext() {
        timer?.cancel()
        guard let me = owner() else { return }
        let due = items.filter { $0.owner == me && $0.state == .waiting }.map(\.nextTryAt).min()
        guard let due else { return }
        let wait = max(1, due.timeIntervalSince(now()))
        timer = Task { [weak self] in
            try? await Task.sleep(for: .seconds(wait))
            guard !Task.isCancelled else { return }
            await self?.run()
        }
    }

    // MARK: - 请求

    /// `POST /books/{id}/expenses`，带幂等键。
    nonisolated static func create(api: APIClient, bookID: String, body: ExpenseFields,
                                   key: String) async throws(APIError) -> (Expense, String?) {
        let input = body.newExpense
        return try await api.call {
            let created = try await $0.createExpense(
                path: .init(bookId: bookID),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: key),
                body: .json(input)).created
            return (try created.body.json, created.headers.xChangeSet)
        }
    }

    /// 小票传到这笔账上（`POST /books/{id}/attachments`，加进这笔账的改动组：一次撤回两样一起撤）。
    nonisolated static func upload(api: APIClient, bookID: String, file: ReceiptFile, expenseID: String,
                                   changeSetID: String?, key: String?) async throws(APIError) -> Attachment {
        typealias Part = Operations.UploadAttachment.Input.Body.MultipartFormPayload
        // 生成的代码给文件那一部分写 `text/plain`；服务端按这一部分的类型收（JPEG、PNG…），所以自己拼这一部分。
        var fileHeaders = HTTPFields()
        fileHeaders[.contentType] = file.type
        let parts: [Part] = [
            .target(.init(payload: .init(body: .init(_type: .expense, id: expenseID)))),
            .undocumented(MultipartRawPart(name: "file", filename: file.name, headerFields: fileHeaders,
                                           body: HTTPBody(file.data))),
        ]
        return try await api.call {
            try await $0.uploadAttachment(
                path: .init(bookId: bookID),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, xChangeSet: changeSetID, idempotencyKey: key),
                body: .multipartForm(MultipartBody(parts))).created.body.json
        }
    }
}

/// 两个任务谁先到用谁，只接一次。
private final class Race<T: Sendable>: Sendable {
    private let continuation: Mutex<CheckedContinuation<T, Never>?>

    init(_ continuation: CheckedContinuation<T, Never>) { self.continuation = Mutex(continuation) }

    func finish(_ value: T) {
        continuation.withLock { c -> CheckedContinuation<T, Never>? in
            defer { c = nil }
            return c
        }?.resume(returning: value)
    }
}
