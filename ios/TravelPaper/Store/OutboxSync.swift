import Foundation

/// 发件箱怎么发（逐条对照网页 features/outbox/sync.ts，测试照 sync.test.ts）。按重要性排的规则：
///
/// 1. 绝不记两次：一笔的每一次发出都带同一个 `Idempotency-Key`、同一个请求体，服务端返回第一次的结果。
///    服务端记得一个键 24 小时（api.md 幂等）：一次发出可能在 `replayWindow` 以前就到了的，不自己再发
///    （状态 `check`），由人决定。
/// 2. 绝不丢：只有成功才删。服务端拒收（4xx）留着标成 `failed` 并记下原因；401 全部留着等登录；
///    没回答或者服务器出错（5xx、429）等一会儿再发，一次比一次等得久。
/// 3. 绝不在别人的账号下发：只发（也只显示）现在登录的人的。每次发出之前核对一次；在途的那一笔返回后换了人，
///    结果只记在那一笔上，后面的不发，新的人的状态不动。
enum OutboxSync {
    /// 比服务端的 24 小时短，给对不上的钟留余地。
    static let replayWindow: TimeInterval = 23 * 60 * 60
    /// 手机的时间往回调了一点点（自动对时）不算。
    static let clockSlack: TimeInterval = 5 * 60
    /// 自己定的等待都比这短；下一次该发的时候比这还远，是手机的时间往回调了，不再等。
    static let longestWait: TimeInterval = 10 * 60

    /// 那次发出可能已经超过服务端记得幂等键的时间。发出的时刻在将来（时间往回调过）时不知道过了多久，也算。
    static func mayBeForgotten(_ sentAt: Date, now: Date) -> Bool {
        let age = now.timeIntervalSince(sentAt)
        return age > replayWindow || age < -clockSlack
    }

    /// 到时候了没有。
    static func isDue(_ at: Date, now: Date) -> Bool { at <= now || at.timeIntervalSince(now) > longestWait }

    /// 连着这么多次服务器出错，一笔等着的就显示成「没记上」（还可以再发）。
    static let maxServerErrors = 6

    struct Deps {
        let store: OutboxStore
        /// 现在登录的是谁；nil：没人（或者还不知道），什么也不发。
        let owner: () -> String?
        let now: () -> Date
        /// 不管两次之间要等多久：网络刚回来，或者人点了「现在同步」。
        var force = false
        /// `plan` 不是 nil：这个键发过，回来的可能是以前那一次的，要核对（`Outbox.create(plan:)`）。
        let createExpense: (_ bookID: String, _ body: ExpenseFields, _ key: String, _ plan: Plan?) async throws(APIError)
            -> (id: String, changeSetID: String?)
        let uploadReceipt: (_ bookID: String, _ receipt: ReceiptFile, _ expenseID: String, _ changeSetID: String?,
                            _ key: String) async throws(APIError) -> Void
        /// 正在发哪一笔（发完是 nil），给「正在同步」的标签用。
        var onSending: (String?) -> Void = { _ in }
        /// 这一笔另有一个请求在路上（记一笔时直接发的那次）：不同时再发一次。
        var isBusy: (String) -> Bool = { _ in false }
        /// 一笔账收下了：它的键和改动组。
        var onArrived: (_ key: String, _ changeSetID: String?) -> Void = { _, _ in }
        /// 这一笔的小票传好了。
        var onReceipt: (_ key: String) -> Void = { _ in }
        /// 一笔账（或它的小票）收下了：那本书的账重新读。
        var onSynced: (String) -> Void = { _ in }
    }

    /// `done`：现在没有能发的了；`offline`：停下了，没回答；`login`：停下了，登录过期；`nobody`：没人登录；
    /// `busy`：停下了，轮到的那一笔正由别处发着；`ownerChanged`：停下了，换了人。
    enum Outcome: Equatable { case done, offline, login, nobody, busy, ownerChanged }

    enum Failure: Equatable { case retry, login, refused }

    /// 键发过、没等到回答时怎么往下发。
    struct Plan: Equatable, Sendable {
        /// 打开面板那一刻明细里有哪些账：它们都是以前记的。
        var seen: Set<String> = []
        /// 用到第几个键。
        var step = 1
        /// 这一次用这个键发过。发过、记上了又被删掉的，不自己加回去，由人决定。
        var sent = false
    }

    /// 这一笔记上过，后来在账本里被删掉了。
    static let removed = APIError(status: 0, code: .unknown, message: "removed")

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

    /// 放进发件箱；没写进磁盘时为 nil。`sentAt`：一次已经发出、没等到回答的时刻（可能已经到了）：先等 15 秒再用同一个键发。
    @MainActor @discardableResult
    static func enqueue(_ store: OutboxStore, key: String, owner: String, bookID: String, body: ExpenseFields,
                        receipt: ReceiptFile?, sentAt: Date?, plan: Plan? = nil, now: Date = Date()) -> QueuedExpense? {
        var kept: QueuedExpense.Receipt?
        if let receipt, Outbox.receiptFits(receipt) { kept = store.keepReceipt(receipt, key: key) }
        let item = QueuedExpense(key: key, owner: owner, bookID: bookID, body: body, createdAt: now, state: .waiting,
                                 firstSentAt: sentAt, tries: 0,
                                 nextTryAt: sentAt == nil ? now : now.addingTimeInterval(15),
                                 error: nil, receipt: kept, created: nil, seen: plan?.seen.sorted(), step: plan?.step, stepSent: plan?.sent)
        if store.insert(item) { return item }
        if let kept { store.dropReceiptFile(kept) }
        return nil
    }

    private enum Step { case next, stopOffline, stopLogin, stopOwner }

    /// 把到时候的发出去，旧的在前。第一次没回答就停下（网络还是不通，后面的也一样）；401 也停下。
    @MainActor static func run(_ deps: Deps) async -> Outcome {
        guard let owner = deps.owner() else { return .nobody }
        for item in items(of: owner, in: deps.store) {
            guard deps.owner() == owner else { return .ownerChanged }
            // 前面一笔发的时候这一笔可能已经被丢掉了。
            guard let current = deps.store.item(item.key) else { continue }
            // 次序不变：后面的等它有了结果再发。
            if deps.isBusy(item.key) { return .busy }
            switch await sync(deps, current) {
            case .next: continue
            case .stopOffline: return .offline
            case .stopLogin: return .login
            case .stopOwner: return .ownerChanged
            }
        }
        return .done
    }

    /// 一笔。还在等下一次的会挡住后面的，这样它们按次序到。
    @MainActor private static func sync(_ deps: Deps, _ item: QueuedExpense) async -> Step {
        guard item.state == .waiting else { return .next }
        let now = deps.now()
        if !deps.force && !isDue(item.nextTryAt, now: now) { return .stopOffline }
        if item.created == nil, let first = item.firstSentAt, mayBeForgotten(first, now: now) {
            var check = item
            check.state = .check
            deps.store.update(check)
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
            // 记不下就先不发：不然之后就不知道它发出过，隔了一天多再发可能记成两笔。
            guard deps.store.update(sent) else { return (waitAgain(deps, item, .network), item) }
        }
        do {
            let res = try await deps.createExpense(sent.bookID, sent.body, sent.key, item.plan)
            var created = sent
            created.created = .init(expenseID: res.id, changeSetID: res.changeSetID)
            created.error = nil
            if created.receipt != nil { deps.store.update(created) } else { deps.store.remove(sent.key) }
            guard deps.owner() == sent.owner else { return (.stopOwner, created) }
            deps.onArrived(sent.key, res.changeSetID)
            deps.onSynced(sent.bookID)
            return (.next, created)
        } catch {
            // 换键的时候记过用到第几个了：在最新的那份上改。
            sent = deps.store.item(item.key) ?? sent
            if failureOf(error) == .login {
                // 没登录的请求什么也没记下：这一次不算发出过。
                sent.firstSentAt = item.firstSentAt
                deps.store.update(sent)
                return (.stopLogin, sent)
            }
            // 换了人之后才回来的错误不算数：留着等他自己再登录。
            guard deps.owner() == sent.owner else { return (.stopOwner, sent) }
            if error == removed {
                // 小票和这一笔一起留着；后面的接着发。
                sent.state = .check
                sent.removed = true
                deps.store.update(sent)
                return (.next, sent)
            }
            switch failureOf(error) {
            case .login: return (.stopLogin, sent)
            case .retry: return (waitAgain(deps, sent, error), sent)
            case .refused:
                var failed = sent
                failed.state = .failed
                failed.error = errorOf(error)
                deps.store.update(failed)
                return (.next, failed)
            }
        }
    }

    /// 小票传到已经记上的账上。每次用的键由这一笔的键定，谁来传、传几次都一样。
    @MainActor static func upload(_ deps: Deps, key: String, bookID: String, file: ReceiptFile, expenseID: String,
                                  changeSetID: String?) async throws(APIError) {
        let owner = deps.owner()
        do {
            try await deps.uploadReceipt(bookID, file, expenseID, changeSetID, "\(key)-r")
        } catch {
            // 这笔账的改动组已经关上了：小票单独传（换一个键，是另一个请求）。
            guard error.rule == "change_set_not_appendable", deps.owner() == owner else { throw error }
            try await deps.uploadReceipt(bookID, file, expenseID, nil, "\(key)-r2")
        }
    }

    @MainActor private static func sendReceipt(_ deps: Deps, _ item: QueuedExpense) async -> Step {
        guard let created = item.created, let receipt = item.receipt else { return .next }
        let file: ReceiptFile
        do {
            guard let read = try deps.store.receiptData(receipt) else {
                // 小票的文件没了（不该发生）：账已经记上了，不再等它。
                deps.store.remove(item.key)
                return .next
            }
            file = read
        } catch {
            // 有，但现在读不出：等一会儿再读，不挡住后面的账。
            _ = waitAgain(deps, item, .network)
            return .next
        }
        do {
            try await upload(deps, key: item.key, bookID: item.bookID, file: file, expenseID: created.expenseID,
                             changeSetID: created.changeSetID)
        } catch {
            return receiptFailed(deps, item, error)
        }
        deps.store.remove(item.key)
        guard deps.owner() == item.owner else { return .stopOwner }
        deps.onReceipt(item.key)
        deps.onSynced(item.bookID)
        return .next
    }

    @MainActor private static func receiptFailed(_ deps: Deps, _ item: QueuedExpense, _ error: APIError) -> Step {
        if failureOf(error) == .login { return .stopLogin }
        guard deps.owner() == item.owner else { return .stopOwner }
        guard failureOf(error) == .refused else { return waitAgain(deps, item, error) }
        var failed = item
        failed.state = .failed
        failed.error = errorOf(error)
        deps.store.update(failed)
        return .next
    }

    /// 记一笔时面板自己传的小票有了结果：和发件箱传的一样记下。
    @MainActor static func settleReceipt(_ deps: Deps, _ item: QueuedExpense, error: APIError?) {
        if let error { _ = receiptFailed(deps, item, error) } else { deps.store.remove(item.key) }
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
        deps.store.update(next)
        return giveUp ? .next : .stopOffline
    }
}

extension QueuedExpense {
    /// 从没发出过的是 nil：用新的键，回来的一定是这一次的。
    var plan: OutboxSync.Plan? {
        if let seen { return .init(seen: Set(seen), step: step ?? 1, sent: stepSent ?? false) }
        return firstSentAt == nil ? nil : .init(sent: true)
    }
}
