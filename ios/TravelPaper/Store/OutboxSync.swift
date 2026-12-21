import Foundation

/// 发件箱怎么发（逐条对照网页 features/outbox/sync.ts，测试照 sync.test.ts）。按重要性排的规则：
///
/// 1. 绝不记两次：一笔的每一次发出都带同一个 `Idempotency-Key`、同一个请求体，服务端返回第一次的结果。
///    服务端记得一个键 24 小时（api.md 幂等）：一次发出可能在 `replayWindow` 以前就到了的，不自己再发
///    （状态 `check`），由人决定。
/// 2. 绝不丢：只有成功才删。服务端拒收（4xx）留着标成 `failed` 并记下原因；401 全部留着等登录；
///    没回答或者服务器出错（5xx、429）等一会儿再发，一次比一次等得久。
/// 3. 绝不在别人的账号下发：只发（也只显示）现在登录的人的。
enum OutboxSync {
    /// 比服务端的 24 小时短，给对不上的钟留余地。
    static let replayWindow: TimeInterval = 23 * 60 * 60
    /// 连着这么多次服务器出错，一笔等着的就显示成「没记上」（还可以再发）。
    static let maxServerErrors = 6

    struct Deps {
        let store: OutboxStore
        /// 现在登录的是谁；nil：没人（或者还不知道），什么也不发。
        let owner: String?
        let now: () -> Date
        /// 不管两次之间要等多久：网络刚回来，或者人点了「现在同步」。
        var force = false
        let createExpense: (_ bookID: String, _ body: ExpenseFields, _ key: String) async throws(APIError)
            -> (id: String, changeSetID: String?)
        let uploadReceipt: (_ bookID: String, _ receipt: ReceiptFile, _ expenseID: String, _ changeSetID: String?,
                            _ key: String) async throws(APIError) -> Void
        /// 正在发哪一笔（发完是 nil），给「正在同步」的标签用。
        var onSending: (String?) -> Void = { _ in }
        /// 一笔账（或它的小票）收下了：那本书的账重新读。
        var onSynced: (String) -> Void = { _ in }
    }

    /// `done`：现在没有能发的了；`offline`：停下了，没回答；`login`：停下了，登录过期；`nobody`：没人登录。
    enum Outcome: Equatable { case done, offline, login, nobody }

    enum Failure: Equatable { case retry, login, refused }

    /// 一次失败怎么处理。没收到服务端的回答都算「没回答」。
    static func failureOf(_ e: APIError) -> Failure {
        if e.code == .network { return .retry }
        if e.code == .unauthenticated { return .login }
        if e.status == 429 || e.status == 408 || e.status >= 500 || e.status == 0 { return .retry }
        return .refused
    }

    static func errorOf(_ e: APIError) -> QueuedExpense.Failure {
        QueuedExpense.Failure(status: e.status, code: e.code.rawValue, rule: e.rule)
    }

    /// 5 秒、10 秒、20 秒……最多 5 分钟，带一点抖动。
    static func backoff(_ tries: Int, random: Double = Double.random(in: 0..<1)) -> TimeInterval {
        let base = min(5.0 * pow(2, Double(max(0, tries - 1))), 300)
        return (base * (0.8 + 0.4 * random)).rounded()
    }

    /// `owner` 的，旧的在前（新的一笔总加在最后）。
    @MainActor static func items(of owner: String, in store: OutboxStore) -> [QueuedExpense] {
        store.items.filter { $0.owner == owner }
    }

    /// 放进发件箱。`sentAt`：一次已经发出、没等到回答的时刻（可能已经到了）：先等 15 秒再用同一个键发。
    @MainActor @discardableResult
    static func enqueue(_ store: OutboxStore, key: String, owner: String, bookID: String, body: ExpenseFields,
                        receipt: ReceiptFile?, sentAt: Date?, now: Date = Date()) -> QueuedExpense {
        var kept: QueuedExpense.Receipt?
        if let receipt, Outbox.receiptFits(receipt) { kept = store.keepReceipt(receipt, key: key) }
        let item = QueuedExpense(key: key, owner: owner, bookID: bookID, body: body, createdAt: now, state: .waiting,
                                 firstSentAt: sentAt, tries: 0,
                                 nextTryAt: sentAt == nil ? now : now.addingTimeInterval(15),
                                 error: nil, receipt: kept, created: nil)
        store.put(item)
        return item
    }

    private enum Step { case next, stopOffline, stopLogin }

    /// 把到时候的发出去，旧的在前。第一次没回答就停下（网络还是不通，后面的也一样）；401 也停下。
    @MainActor static func run(_ deps: Deps) async -> Outcome {
        guard let owner = deps.owner else { return .nobody }
        for item in items(of: owner, in: deps.store) {
            // 前面一笔发的时候这一笔可能已经被丢掉了。
            guard let current = deps.store.item(item.key) else { continue }
            switch await sync(deps, current) {
            case .next: continue
            case .stopOffline: return .offline
            case .stopLogin: return .login
            }
        }
        return .done
    }

    /// 一笔。还在等下一次的会挡住后面的，这样它们按次序到。
    @MainActor private static func sync(_ deps: Deps, _ item: QueuedExpense) async -> Step {
        guard item.state == .waiting else { return .next }
        let now = deps.now()
        if !deps.force && item.nextTryAt > now { return .stopOffline }
        if item.created == nil, let first = item.firstSentAt, now.timeIntervalSince(first) > replayWindow {
            var check = item
            check.state = .check
            deps.store.put(check)
            return .next
        }
        deps.onSending(item.key)
        defer { deps.onSending(nil) }
        var current = item
        if current.created == nil {
            let (step, next) = await sendExpense(deps, current)
            guard step == .next, next.created != nil else { return step }
            current = next
        }
        return await sendReceipt(deps, current)
    }

    @MainActor private static func sendExpense(_ deps: Deps, _ item: QueuedExpense) async -> (Step, QueuedExpense) {
        // 发出之前先记下：App 在请求半路上被关掉，下次打开知道它可能已经到了。
        var sent = item
        if sent.firstSentAt == nil {
            sent.firstSentAt = deps.now()
            deps.store.put(sent)
        }
        do {
            let res = try await deps.createExpense(sent.bookID, sent.body, sent.key)
            var created = sent
            created.created = .init(expenseID: res.id, changeSetID: res.changeSetID)
            created.error = nil
            if created.receipt != nil { deps.store.put(created) } else { deps.store.remove(sent.key) }
            deps.onSynced(sent.bookID)
            return (.next, created)
        } catch {
            switch failureOf(error) {
            case .login: return (.stopLogin, sent)
            case .retry: return (waitAgain(deps, sent, error), sent)
            case .refused:
                var failed = sent
                failed.state = .failed
                failed.error = errorOf(error)
                deps.store.put(failed)
                return (.next, failed)
            }
        }
    }

    @MainActor private static func sendReceipt(_ deps: Deps, _ item: QueuedExpense) async -> Step {
        guard let created = item.created, let receipt = item.receipt else { return .next }
        guard let file = deps.store.receiptData(receipt) else {
            // 小票的文件没了（不该发生）：账已经记上了，不再等它。
            deps.store.remove(item.key)
            return .next
        }
        do {
            do {
                try await deps.uploadReceipt(item.bookID, file, created.expenseID, created.changeSetID, "\(item.key)-r")
            } catch {
                // 这笔账的改动组已经关上了：小票单独传（换一个键，是另一个请求）。
                guard error.rule == "change_set_not_appendable" else { throw error }
                try await deps.uploadReceipt(item.bookID, file, created.expenseID, nil, "\(item.key)-r2")
            }
            deps.store.remove(item.key)
            deps.onSynced(item.bookID)
            return .next
        } catch {
            let error = error.asAPIError
            switch failureOf(error) {
            case .login: return .stopLogin
            case .retry: return waitAgain(deps, item, error)
            case .refused:
                var failed = item
                failed.state = .failed
                failed.error = errorOf(error)
                deps.store.put(failed)
                return .next
            }
        }
    }

    @MainActor private static func waitAgain(_ deps: Deps, _ item: QueuedExpense, _ error: APIError) -> Step {
        var next = item
        next.tries += 1
        next.nextTryAt = deps.now().addingTimeInterval(backoff(next.tries))
        let giveUp = error.status >= 500 && next.tries >= maxServerErrors
        if giveUp {
            next.state = .failed
            next.error = errorOf(error)
        }
        deps.store.put(next)
        return giveUp ? .next : .stopOffline
    }
}
