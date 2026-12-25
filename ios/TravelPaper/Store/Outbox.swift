import Foundation
import HTTPTypes
import Observation
import OpenAPIRuntime
import Synchronization

/// 记一笔的发件箱（设计文档 §6「记账离线可记」，对照网页 features/outbox 的 queue.ts、ops.ts、runtime.ts）：
/// 记一笔先存在手机上（`OutboxStore`）再发；没发成的留着，联网后按次序一笔一笔发出，每一笔带它自己固定的幂等键。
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
    /// 现在读不出手机上存的（不等于没有）。
    private(set) var unreadable = false
    /// 手机上的改动没写成（空间不够）：账还在，暂时发不动。
    private(set) var cannotWrite = false
    /// 读不出、另存了留底的记录（谁的都有；界面用 `showsBroken`）。
    private(set) var broken: [OutboxStore.Broken] = []
    /// 每本书收下过几次（账本看到它变就重新读）。
    private(set) var synced: [String: Int] = [:]

    @ObservationIgnored private var runTask: Task<Void, Never>?
    @ObservationIgnored private var again: Bool?
    @ObservationIgnored private var timer: Task<Void, Never>?
    /// 别处正在发的（记一笔时直接发的那次、面板自己传的小票）：发件箱不同时再发，也不能丢掉。
    private(set) var inFlight: Set<String> = []
    /// 这次打开 App 以来从发件箱收下的：键 → 改动组。「撤回这笔」时它可能已经到了。
    @ObservationIgnored private var arrived: [String: String?] = [:]
    /// 这次打开 App 以来，小票由发件箱传好了的那几笔。
    @ObservationIgnored private var receiptsSent: Set<String> = []
    /// 手机上没有（没存成，或者撤回了）、也没等到回答的那一笔：同样的内容再记一次时用同一个键，不会记两次。
    @ObservationIgnored private var unanswered: Draft?
    /// 没等到回答的转账（`LedgerStore.transfer`）：离开这本书再回来也用同一个键。
    @ObservationIgnored let transferTries = TransferTries()

    /// 要发出去的一笔。
    private struct Draft {
        let key: String
        let owner: String
        let bookID: String
        let body: ExpenseFields
        let sentAt: Date
        /// 接着用上一次没等到回答的键时怎么往下发；新的键是 nil。
        var plan: OutboxSync.Plan?
    }

    init(store: OutboxStore, api: APIClient?, network: NetworkState?, now: @escaping () -> Date = { Date() }) {
        self.store = store
        self.api = api
        self.network = network
        self.now = now
        mirror()
    }

    /// 界面看的一份。
    private func mirror() {
        items = store.items
        if unreadable == store.readable { unreadable = !store.readable }
        if cannotWrite != store.unsaved { cannotWrite = store.unsaved }
        if broken != store.broken { broken = store.broken }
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

    /// 正在发（发件箱在发，或者别处直接发的那次还没有结果）。
    func isSending(_ key: String) -> Bool { sending == key || inFlight.contains(key) }

    /// 有读不出来的记录要告诉现在登录的人：他自己的，或者认不出是谁的。
    var showsBroken: Bool { broken.contains { concernsMe($0) } }

    private func concernsMe(_ b: OutboxStore.Broken) -> Bool { b.owner == nil || b.owner == owner() }

    func acknowledgeBroken() {
        store.acknowledgeBroken { concernsMe($0) }
        mirror()
    }

    /// 这一笔的小票也存在手机上了。
    func keepsReceipt(_ key: String) -> Bool { store.item(key)?.receipt != nil }

    // MARK: - 人能做的（网页 ops.ts）

    enum Withdrawal: Equatable {
        /// 从手机上拿掉了。
        case removed
        /// 正在发，它可能会到：现在拿不回来。
        case busy
        /// 已经记上了（改动组）：要撤回得撤回那一组。
        case arrived(changeSetID: String?)
    }

    /// 撤回这笔 / 丢掉这笔。
    func withdraw(_ key: String) -> Withdrawal {
        guard !isSending(key) else { return .busy }
        guard let item = store.item(key) else { return .arrived(changeSetID: arrived[key] ?? nil) }
        // 发出过、没等到回答的可能已经到了：原样再记一次时用同一个键，不会多一笔。
        if item.created == nil, let sentAt = item.firstSentAt, item.state == .waiting {
            unanswered = Draft(key: key, owner: item.owner, bookID: item.bookID, body: item.body, sentAt: sentAt,
                               plan: item.seen == nil ? nil : item.plan)
        }
        store.remove(key)
        changed()
        return .removed
    }

    /// 丢掉这笔。正在发的那一笔不行（它可能会到），返回 false。
    @discardableResult
    func discard(_ key: String) -> Bool { withdraw(key) != .busy }

    /// 再发一次：「没记上」之后（人可能把原因改好了），或者「请核对」之后人说明细里没有。键不变：
    /// 第一次其实到了、服务端还记得的话，回来的是那一笔，不会多一笔。
    func retry(_ key: String) {
        guard !isSending(key), var item = store.item(key) else { return }
        if item.state == .check { item.firstSentAt = nil }
        // 人说了要再记：以前记上过又被删掉的那笔不算数，换个键记。
        item.seen = item.seen ?? []
        item.stepSent = false
        item.removed = nil
        item.state = .waiting
        item.tries = 0
        item.nextTryAt = .distantPast
        item.error = nil
        store.update(item)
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
        store.removeBroken(owner: owner)
        if unanswered?.owner == owner { unanswered = nil }
        changed()
    }

    /// 界面测试从头开始。
    func clearAll() {
        store.clearAll()
        changed()
    }

    private func changed() {
        mirror()
        Task { await run() }
    }

    // MARK: - 记一笔

    enum CreateResult: Equatable {
        /// 记上了。`key`：这一笔的键，它的小票也用它（`uploadReceipt`）。
        case created(Expense, changeSetID: String?, key: String)
        /// 先存在手机上了（这一笔的键）。
        case queued(String)
        /// 手机上没存成，也没记上。`unsure`：发出过、没等到回答，可能已经到了；同样的内容再记一次不会记两次。
        case notKept(unsure: Bool)
        /// 等回答的时候换了人：结果记在原来那个人的那一笔上，这里什么也不说。
        case ownerChanged
    }

    /// 记一笔：先写到手机上，再带着它固定的幂等键发出去；收下了、或者被拒收（4xx，照常抛出，面板里说）就从手机上删掉。
    /// 没网、没等到回答、服务器出错、登录过期，或者等了 `slow` 还没回答：留在发件箱里，结果是 `queued`。
    ///
    /// 在哪一步被关掉都只记一次：发出之前，手机上有它，下次打开发；发出之后，下次用同一个键再发，服务端回第一次的结果。
    ///
    /// `seen`：打开面板那一刻，人在明细里看得到的账（见 `create(plan:)`）。
    func createOrQueue(bookID: String, body: ExpenseFields, receipt: ReceiptFile?, seen: Set<String> = []) async throws(APIError) -> CreateResult {
        guard let api else { throw APIError.network }
        guard let owner = owner() else {
            let key = Self.newKey()
            let (e, cs) = try await Self.create(api: api, bookID: bookID, body: body, key: key)
            return .created(e, changeSetID: cs, key: key)
        }
        store.reread()
        let offline = network?.systemOffline == true
        let before = unanswered.flatMap { $0.owner == owner && $0.bookID == bookID && $0.body == body ? $0 : nil }
        let draft = Draft(key: before?.key ?? Self.newKey(), owner: owner, bookID: bookID, body: body,
                          sentAt: before?.sentAt ?? now(), plan: before.map {
                              .init(seen: seen.union($0.plan?.seen ?? []), step: $0.plan?.step ?? 1)
                          })
        let kept = OutboxSync.enqueue(store, key: draft.key, owner: owner, bookID: bookID, body: body, receipt: receipt,
                                      sentAt: offline && before == nil ? nil : draft.sentAt, plan: draft.plan, now: now())
        guard kept != nil else {
            mirror()
            if offline { return .notKept(unsure: before != nil) }
            return try await sendUnkept(draft, api: api)
        }
        unanswered = nil
        if offline {
            changed()
            return .queued(draft.key)
        }
        return try await sendKept(draft, api: api)
    }

    private typealias Answer = Result<(Expense, String?), APIError>

    private func request(_ draft: Draft, api: APIClient) async -> Answer {
        // 只用记这笔的人的身份发：核对途中换了人登录，后面的不发。
        let still: @Sendable () async -> Bool = { @MainActor [weak self] in self?.owner() == draft.owner }
        do {
            return .success(try await SendAs.$stillMe.withValue(still) {
                try await Self.create(api: api, bookID: draft.bookID, body: draft.body, key: draft.key, plan: draft.plan,
                                      remember: { self.remember(draft.key, $0) })
            })
        } catch {
            return .failure(error.asAPIError)
        }
    }

    /// 已经存在手机上的一笔，直接发一次。有结果之前发件箱不碰它。
    private func sendKept(_ draft: Draft, api: APIClient) async throws(APIError) -> CreateResult {
        inFlight.insert(draft.key)
        mirror()
        let attempt = Task { await request(draft, api: api) }
        // 不能用任务组比快慢：组要等每一个子任务结束，而等着的请求不会因为取消而停下，那样「等 8 秒」就成了
        // 「等到请求超时（30 秒）」。
        guard let answer = await Self.first(attempt, orNilAfter: slowAfter) else {
            // 面板先说「待同步」；回答后来到了再记下。
            Task { settleLate(draft, await attempt.value) }
            return .queued(draft.key)
        }
        return try settle(draft, answer)
    }

    /// 面板还在等的时候有了回答。
    private func settle(_ draft: Draft, _ answer: Answer) throws(APIError) -> CreateResult {
        let key = draft.key, same = owner() == draft.owner
        switch answer {
        case .success(let (e, cs)):
            let receiptLeft = keepOnlyReceipt(key, expenseID: e.id, changeSetID: cs)
            // 小票由面板接着传（`uploadReceipt`），传完才放手。
            if !(same && receiptLeft) { release(key) }
            mirror()
            return same ? .created(e, changeSetID: cs, key: key) : .ownerChanged
        case .failure(let error):
            guard same, OutboxSync.failureOf(error) == .refused else {
                waitAfter(error, key: key)
                return same ? .queued(key) : .ownerChanged
            }
            store.remove(key)
            release(key)
            throw error
        }
    }

    /// 面板已经说了「待同步」，回答才到。
    private func settleLate(_ draft: Draft, _ answer: Answer) {
        let key = draft.key, same = owner() == draft.owner
        switch answer {
        case .success(let (e, cs)):
            _ = keepOnlyReceipt(key, expenseID: e.id, changeSetID: cs)
            if same {
                arrived[key] = cs
                synced[draft.bookID, default: 0] += 1
            }
            release(key)
        case .failure(let error):
            guard same, OutboxSync.failureOf(error) == .refused, var item = store.item(key) else {
                waitAfter(error, key: key)
                return
            }
            // 人以为它存着：不能悄悄删掉，标成「没记上」并说为什么。
            item.state = .failed
            item.error = OutboxSync.errorOf(error)
            store.update(item)
            release(key)
        }
    }

    /// 账记上了：没有小票要传就从手机上删掉，否则只剩小票。返回还有没有小票。
    private func keepOnlyReceipt(_ key: String, expenseID: String, changeSetID: String?) -> Bool {
        guard var item = store.item(key), item.receipt != nil else {
            store.remove(key)
            return false
        }
        item.created = .init(expenseID: expenseID, changeSetID: changeSetID)
        item.nextTryAt = now()
        store.update(item)
        return true
    }

    /// 直接发的那次没有结果：留在发件箱里。登录过期的那次什么也没记下，不算发出过，重新登录后马上发。
    private func waitAfter(_ error: APIError, key: String) {
        if var item = store.item(key) {
            if OutboxSync.failureOf(error) == .login {
                item.firstSentAt = nil
                item.nextTryAt = now()
                needsLogin = owner() == nil || owner() == item.owner
            } else {
                item.nextTryAt = now().addingTimeInterval(15)
            }
            store.update(item)
        }
        release(key)
    }

    private func release(_ key: String) {
        inFlight.remove(key)
        changed()
    }

    /// 手机上存不下的一笔：有网时照样发，等到有回答为止（不能说「已经存好了」）。
    private func sendUnkept(_ draft: Draft, api: APIClient) async throws(APIError) -> CreateResult {
        unanswered = draft
        let answer = await request(draft, api: api)
        let same = owner() == draft.owner
        switch answer {
        case .success(let (e, cs)):
            unanswered = nil
            return same ? .created(e, changeSetID: cs, key: draft.key) : .ownerChanged
        case .failure(let error):
            guard same else { return .ownerChanged }
            guard OutboxSync.failureOf(error) == .refused else { return .notKept(unsure: true) }
            unanswered = nil
            throw error
        }
    }

    /// 面板传刚记上的那笔账的小票；重试也走这里，键不变。手机上存着的那张传完就删；没传成的留着，发件箱接着传。
    /// 成功是 nil。
    func uploadReceipt(_ file: ReceiptFile, key: String, bookID: String, expenseID: String,
                       changeSetID: String?) async -> APIError? {
        guard let api else { return .network }
        let me = owner()
        // 发件箱正在传这一张：等它有结果，传好了就不用再传。
        while sending == key, let runTask { await runTask.value }
        let item = store.item(key)
        if item == nil, receiptsSent.contains(key) { return nil }
        // 换了人：不用新的人的身份传，留着等他自己回来。
        if owner() != me || item.map({ $0.owner != me }) == true {
            release(key)
            return .network
        }
        inFlight.insert(key)
        let deps = self.deps(api: api, force: true)
        // 发出之前再问一次是不是这个人：账刚记上、正要传的那一刻换了人登录，不用新的人的身份传。
        let failure = await SendAs.me(self) { () async -> APIError? in
            do {
                try await OutboxSync.upload(deps, key: key, bookID: bookID, file: file, expenseID: expenseID,
                                            changeSetID: changeSetID)
                return nil
            } catch {
                return error.asAPIError
            }
        }.result
        if let item { OutboxSync.settleReceipt(deps, item, error: failure) }
        release(key)
        return failure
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
            // `again` 用过才清：这一轮还没开始跑时记下的「再来一轮」不会丢。
            await once(force: f)
            next = again
            again = nil
        }
    }

    /// 登录好了：之前那次「登录过期」不再算数。不清的话，登录后第一笔又碰上没网、服务器出错时，会一直不自己再试。
    func loggedIn() { needsLogin = false }

    private func once(force: Bool) async {
        // 开机后还没解锁时读不出的，现在再读一次。
        store.reread()
        guard network?.systemOffline != true, let api else {
            mirror()
            return
        }
        let me = owner()
        // 每一个请求发出之前都再问一次是不是这个人：一笔可能要发好几个（记上、核对、换键再记）。
        let outcome = await SendAs.me(self) { await OutboxSync.run(deps(api: api, force: force)) }.result
        // 上一个人的结果不改新的人的状态；新的人的从头再来一轮。
        if let now = owner(), now != me {
            needsLogin = false
            again = true
        } else if outcome == .login {
            needsLogin = true
        } else if outcome == .done {
            // 还没到时候、什么也没发的一轮不说明登录好了，不动它。
            needsLogin = false
        }
        mirror()
        scheduleNext()
    }

    private func deps(api: APIClient, force: Bool) -> OutboxSync.Deps {
        var d = OutboxSync.Deps(
            store: store, owner: { [weak self] in self?.owner() }, now: now, force: force,
            createExpense: { bookID, body, key, plan throws(APIError) in
                let (e, cs) = try await Self.create(api: api, bookID: bookID, body: body, key: key, plan: plan,
                                                    remember: { self.remember(key, $0) })
                return (e.id, cs)
            },
            uploadReceipt: { bookID, file, expenseID, changeSetID, key throws(APIError) in
                _ = try await Self.upload(api: api, bookID: bookID, file: file, expenseID: expenseID,
                                          changeSetID: changeSetID, key: key)
            })
        d.onSending = { [weak self] key in
            self?.sending = key
            self?.mirror()
        }
        d.isBusy = { [weak self] key in self?.inFlight.contains(key) ?? false }
        d.onArrived = { [weak self] key, changeSetID in self?.arrived[key] = changeSetID }
        d.onReceipt = { [weak self] key in self?.receiptsSent.insert(key) }
        d.onSynced = { [weak self] bookID in self?.synced[bookID, default: 0] += 1 }
        return d
    }

    /// 下一笔该发的时候再跑一轮（至少隔 1 秒）。
    private func scheduleNext() {
        timer?.cancel()
        // 登录过期：等登录（`RootView` 看到登录了会再发），不自己一直试。
        guard !needsLogin, let me = owner() else { return }
        let due = items.filter { $0.owner == me && $0.state == .waiting && !inFlight.contains($0.key) }.map(\.nextTryAt).min()
        guard let due else { return }
        let wait = OutboxSync.isDue(due, now: now()) ? 1 : max(1, due.timeIntervalSince(now()))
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

    /// 用到第几个键、这一次用它发过没有：发出之前先记下，中途被关掉也接得上。记不下的先不发。
    private func remember(_ key: String, _ plan: OutboxSync.Plan) -> Bool {
        if unanswered?.key == key { unanswered?.plan = plan }
        // 自动再发的不换键，没有要记的。
        guard var item = store.item(key), item.seen != nil else { return true }
        (item.step, item.stepSent) = (plan.step, plan.sent)
        return store.update(item)
    }

    /// `plan` 不是 nil：这个键发过、没等到回答，服务端回的可能是以前那一次的结果，要核对：
    /// - 打开面板时就在明细里：人看到了，又记一笔是另一笔。换下一个键。
    /// - 现在不在了，而这一次还没用这个键发过：是以前那一次的，人后来又记了一次。换下一个键。
    /// - 现在不在了，而这一次用这个键发过：这一笔记上以后被人（可能是同行人）删掉了。不自己加回去：抛出 `OutboxSync.removed`。
    ///
    /// 换的键由原来的键定，中途被关掉、再发一遍也不会多一笔。核对不成的不算记上了。
    nonisolated static func create(api: APIClient, bookID: String, body: ExpenseFields, key: String, plan: OutboxSync.Plan?,
                                   remember: @MainActor (OutboxSync.Plan) -> Bool) async throws(APIError) -> (Expense, String?) {
        guard var plan else { return try await create(api: api, bookID: bookID, body: body, key: key) }
        // 一个键一笔，反复撤回再记也到不了这么多。到了就是服务端不对劲：停下留着，不一直记下去。
        for _ in 0..<20 {
            let sentBefore = plan.sent
            plan.sent = true
            guard await remember(plan) else { throw .network }
            let made = try await create(api: api, bookID: bookID, body: body, key: plan.step == 1 ? key : "\(key)-\(plan.step)")
            if !plan.seen.contains(made.0.id) {
                if try await !isGone(made.0.id, bookID: bookID, api: api) { return made }
                if sentBefore { throw OutboxSync.removed }
            }
            plan.step += 1
            plan.sent = false
        }
        throw .network
    }

    private nonisolated static func isGone(_ id: String, bookID: String, api: APIClient) async throws(APIError) -> Bool {
        do {
            _ = try await api.call { try await $0.getExpense(path: .init(bookId: bookID, expenseId: id)).ok.body.json }
            return false
        } catch where error.code == .notFound {
            return true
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
