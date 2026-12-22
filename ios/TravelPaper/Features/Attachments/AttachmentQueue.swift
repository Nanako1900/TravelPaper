import Foundation
import Observation

/// 附件的待传队列（iOS 03 第 1 条）：整个 App 一个，先把原件存到手机上，再一份一份传。离开那一页、那本书，App 被关掉重开，
/// 登录过期后同一个人再登录，都接着传。只发、只显示现在登录的人的。
///
/// 重发不会多出一份：每一份的幂等键和改动组在发出之前就存下，重发时原样再用；服务端记得一个键 24 小时
/// （api.md「幂等」），更早发出过、没等到回答的不自己再发（`check`），由人决定。
///
/// 存不到手机上（空间不够）时字节留在内存里照样传，界面照实说没存下来，回到前台、点「重试」时再存一次。
@MainActor
@Observable
final class AttachmentQueue {
    /// 一份为什么还不在手机上。
    enum Unsaved: Equatable { case writing, diskFull, failed }

    /// 传好了的一份。
    struct Done {
        let item: AttachmentItem
        let attachment: Attachment
        /// 这一批的改动组和已经传好几份（撤回提示用）。
        let changeSet: String?
        let count: Int
    }

    @MainActor
    struct Deps {
        var upload: (AttachmentItem, LocalFile) async throws(APIError) -> (Attachment, String?)
        var online: () -> Bool
        var now: () -> Date = { Date() }
        /// 过 `seconds` 调一次；返回取消它的函数。
        var later: (_ seconds: TimeInterval, _ fn: @escaping @MainActor () -> Void) -> () -> Void
    }

    /// 没回答、服务器出错时自己再试：5 秒、15 秒、30 秒、1 分钟、2 分钟；再不行等下一次联网、回到前台。
    static let backoff: [TimeInterval] = [5, 15, 30, 60, 120]
    static let fileMissing = "file_missing"

    private(set) var items: [AttachmentItem] = []
    /// 正在传的那一份。
    private(set) var sending: String?
    /// 还没存到手机上的。
    private(set) var unsaved: [String: Unsaved] = [:]

    @ObservationIgnored let store: AttachmentStore
    @ObservationIgnored var deps: Deps
    /// 现在登录的是谁（`AppEnvironment` 接上）。nil：什么也不发。
    @ObservationIgnored var owner: () -> String? = { nil }
    /// 传好了一份：出提示、重新读受影响的（`AppEnvironment` 接上）。
    @ObservationIgnored var onDone: ((Done) async -> Void)?
    /// 开始、停下（App 层借它向系统要一点后台时间）。
    @ObservationIgnored var onBusy: ((Bool) -> Void)?
    /// 没存到手机上的那几份的字节。
    @ObservationIgnored private var bytes: [String: Data] = [:]
    @ObservationIgnored private var sentInBatch: [String: Int] = [:]
    @ObservationIgnored private var running = false
    @ObservationIgnored private var again = false
    @ObservationIgnored private var cancelTimer: (() -> Void)?

    init(store: AttachmentStore, deps: Deps) {
        self.store = store
        self.deps = deps
        restore()
    }

    /// 上次的读回来；清单这会儿读不出来就先空着，`wake()` 再读。
    private func restore() {
        guard let saved = store.load() else { return }
        items = saved.filter { get($0.id) == nil } + items
        store.sweep(keeping: Set(items.compactMap { AttachmentStore.folder($0.file.path) }),
                    before: Date().addingTimeInterval(-3600))
    }

    // MARK: - 看

    func get(_ id: String) -> AttachmentItem? { items.first { $0.id == id } }

    /// 我还没传上去的，按选的次序。
    var mine: [AttachmentItem] {
        guard let me = owner() else { return [] }
        return items.filter { $0.owner == me }
    }

    /// 一个人一共有几份没传上去（退出登录前提醒）。
    func count(owner: String) -> Int { items.filter { $0.owner == owner }.count }

    /// 这台手机上有别人（现在没登录的人）没传完的。
    var othersWaiting: Bool {
        let me = owner()
        return items.contains { $0.owner != me }
    }

    // MARK: - 人做的

    /// 拍的、选的加进来（查过类型和大小的）：先存到手机上，再传。
    func add(_ files: [LocalFile], bookID: String, target: AttachmentItem.Target?, owner: String) {
        let batch = Self.newID()
        var ids: [String] = []
        for file in files {
            let id = Self.newID()
            ids.append(id)
            bytes[id] = file.data
            unsaved[id] = .writing
            items.append(AttachmentItem(id: id, key: APIClient.idempotencyKey(), owner: owner, bookID: bookID, target: target,
                                        file: .init(path: "", name: file.name, mime: file.mime, size: file.data.count),
                                        batch: batch, createdAt: deps.now()))
        }
        let added = ids
        Task {
            for id in added { await keep(id) }
            await pump()
        }
    }

    /// 重试；`check` 的是人说了「再传一次」。
    func retry(_ id: String) {
        guard let item = get(id), sending != id else { return }
        update(id) {
            if item.state == .check { $0.firstSentAt = nil }
            if item.error?.rule == "idempotency_key_reused" { $0.key = APIClient.idempotencyKey() }
            $0.state = .waiting
            $0.error = nil
            $0.tries = 0
            $0.nextTryAt = nil
        }
        save()
        Task {
            await keep(id)
            await pump()
        }
    }

    /// 原来要放的地方没有了：改放进我的待整理。
    func moveToInbox(_ id: String) {
        guard get(id) != nil, sending != id else { return }
        update(id) {
            $0.target = nil
            Self.renew(&$0)
        }
        retry(id)
    }

    /// 不传了：连原件一起删掉。正在传的那一份不行（它可能会到）。
    @discardableResult
    func dismiss(_ id: String) -> Bool {
        guard sending != id else { return false }
        remove([id])
        return true
    }

    /// 确认退出登录：这个人的都删掉，和提醒里说的一样。
    func discardOwner(_ owner: String) { remove(items.filter { $0.owner == owner }.map(\.id)) }

    /// 登录了、网络回来了、回到前台、手机解锁了：读不出来的再读，没存下的再存，因为网络停下的接着传。
    func wake() {
        if store.unreadable { restore() }
        for item in mine where item.state == .failed && item.error.map(Self.passing) == true {
            update(item.id) {
                $0.tries = 0
                $0.nextTryAt = .distantPast
            }
        }
        let missing = items.map(\.id).filter { unsaved[$0].map { $0 != .writing } ?? false }
        Task {
            for id in missing { await keep(id) }
            await pump()
        }
    }

    // MARK: - 存

    private func update(_ id: String, _ change: (inout AttachmentItem) -> Void) {
        guard let i = items.firstIndex(where: { $0.id == id }) else { return }
        change(&items[i])
    }

    /// 存清单：只有原件已经在手机上的。
    @discardableResult
    private func save() -> Bool { store.save(items.filter { !$0.file.path.isEmpty }) }

    /// 把一份的原件和清单写到手机上；两样都写成了才算存下，才放掉内存里的。
    private func keep(_ id: String) async {
        guard let data = bytes[id], let item = get(id), item.file.path.isEmpty else { return }
        unsaved[id] = .writing
        let path = AttachmentStore.newPath(mime: item.file.mime)
        let url = store.url(path), write = store.write
        let failure = await Task.detached { () -> (any Error)? in
            do {
                try FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
                try write(data, url)
                return nil
            } catch {
                return error
            }
        }.value
        // 存的时候别处已经存好、传好或者不要了。
        guard let now = get(id), now.file.path.isEmpty, bytes[id] != nil else {
            store.removeFile(path)
            return
        }
        if failure == nil {
            update(id) { $0.file.path = path }
            if save() {
                unsaved[id] = nil
                bytes[id] = nil
                return
            }
            update(id) { $0.file.path = "" }
        }
        store.removeFile(path)
        unsaved[id] = DiskSpace.isFull(failure ?? store.writeError) ? .diskFull : .failed
    }

    /// 从清单里拿掉，再删原件。清单没写成（空间不够）时，删掉原件空出了地方，再写一次。
    @discardableResult
    private func remove(_ ids: [String]) -> Bool {
        let gone = items.filter { ids.contains($0.id) }
        guard !gone.isEmpty else { return true }
        items.removeAll { ids.contains($0.id) }
        for id in ids {
            bytes[id] = nil
            unsaved[id] = nil
        }
        let saved = save()
        for item in gone where !item.file.path.isEmpty { store.removeFile(item.file.path) }
        return saved || save()
    }

    // MARK: - 传

    private func pump() async {
        guard !running else {
            again = true
            return
        }
        guard nextReady() != nil else {
            schedule()
            return
        }
        running = true
        onBusy?(true)
        repeat {
            again = false
            while let next = nextReady(), await send(next) {}
        } while again
        running = false
        onBusy?(false)
        schedule()
    }

    private func nextReady() -> AttachmentItem? {
        guard deps.online() else { return nil }
        let now = deps.now()
        return mine.first { item in
            guard unsaved[item.id] != .writing else { return false }
            switch item.state {
            case .waiting: return true
            case .failed: return item.nextTryAt.map { $0 <= now } ?? false
            case .check: return false
            }
        }
    }

    private func schedule() {
        cancelTimer?()
        cancelTimer = nil
        guard deps.online(),
              let next = mine.filter({ $0.state == .failed }).compactMap(\.nextTryAt).min() else { return }
        cancelTimer = deps.later(max(0, next.timeIntervalSince(deps.now()))) { [weak self] in
            Task { await self?.pump() }
        }
    }

    /// 传一份。返回 false：先停下（没有网络、登录过期），后面的也一样传不了。
    private func send(_ item: AttachmentItem) async -> Bool {
        let id = item.id
        if let first = item.firstSentAt, deps.now().timeIntervalSince(first) > OutboxSync.replayWindow {
            update(id) {
                $0.state = .check
                $0.nextTryAt = nil
            }
            save()
            return true
        }
        sending = id
        defer { sending = nil }
        let data: Data
        switch await read(item) {
        case .success(let d): data = d
        case .failure(.unavailable): return false
        case .failure(.missing):
            update(id) {
                $0.state = .failed
                $0.nextTryAt = nil
                $0.error = .init(status: 0, code: Self.fileMissing)
            }
            save()
            return true
        }
        // 读的时候可能换了人、退出了。
        guard item.owner == owner(), get(id) != nil else { return true }
        // 发出之前先记下：App 在请求半路上被关掉，下次打开知道它可能已经到了。
        update(id) {
            $0.state = .waiting
            $0.error = nil
            $0.nextTryAt = nil
            $0.firstSentAt = item.firstSentAt ?? deps.now()
        }
        save()
        do {
            let file = LocalFile(data: data, name: item.file.name, mime: item.file.mime)
            let (attachment, cs) = try await deps.upload(item, file)
            await finish(item, attachment, changeSet: item.changeSet ?? cs)
            return true
        } catch {
            return failed(item, error)
        }
    }

    private enum ReadProblem: Error { case missing, unavailable }

    private func read(_ item: AttachmentItem) async -> Result<Data, ReadProblem> {
        if let data = bytes[item.id] { return .success(data) }
        let url = store.url(item.file.path)
        return await Task.detached { () -> Result<Data, ReadProblem> in
            do {
                return .success(try Data(contentsOf: url))
            } catch CocoaError.fileReadNoSuchFile, CocoaError.fileNoSuchFile {
                return .failure(.missing)
            } catch {
                return .failure(.unavailable)
            }
        }.value
    }

    private func finish(_ item: AttachmentItem, _ attachment: Attachment, changeSet: String?) async {
        guard get(item.id) != nil else { return }
        // 同一批里还没发出过的，加进同一组改动。
        let rest = items.filter { $0.batch == item.batch && $0.id != item.id && $0.firstSentAt == nil && $0.changeSet == nil }
        for r in rest { update(r.id) { $0.changeSet = changeSet } }
        if !remove([item.id]) {
            // 没记下来的改动组不能用：重开后就不记得了，同一个键会配上不同的请求。
            for r in rest where !r.file.path.isEmpty { update(r.id) { $0.changeSet = nil } }
        }
        let count = sentInBatch[item.batch, default: 0] + 1
        sentInBatch[item.batch] = items.contains { $0.batch == item.batch } ? count : nil
        guard item.owner == owner() else { return }
        await onDone?(Done(item: item, attachment: attachment, changeSet: changeSet, count: count))
    }

    private func failed(_ item: AttachmentItem, _ error: APIError) -> Bool {
        defer { save() }
        // 服务端明白地回答了「没收」，而且这是第一次发出：不用记着「可能已经到了」。
        if (400..<500).contains(error.status), error.status != 408, item.firstSentAt == nil {
            update(item.id) { $0.firstSentAt = nil }
        }
        if error.rule == "change_set_not_appendable", item.changeSet != nil {
            // 这一批的那组改动已经撤回了：自己另开一组。
            update(item.id) { Self.renew(&$0) }
            return true
        }
        let kind = OutboxSync.failureOf(error)
        if kind == .login { return false }
        let wait = item.tries < Self.backoff.count
            ? max(Self.backoff[item.tries], TimeInterval(error.retryAfter ?? 0)) : nil
        update(item.id) {
            $0.state = .failed
            $0.error = .init(status: error.status, code: error.code.rawValue, rule: error.rule, fields: error.fields)
            guard kind == .retry else { return }
            $0.nextTryAt = wait.map { deps.now().addingTimeInterval($0) }
            $0.tries += 1
        }
        return error.code != .network
    }

    /// 请求变了：换一个新的键，当作从没发出过。
    private static func renew(_ item: inout AttachmentItem) {
        item.key = APIClient.idempotencyKey()
        item.changeSet = nil
        item.firstSentAt = nil
        item.state = .waiting
        item.error = nil
    }

    /// 会过去的失败（没回答、服务器出错、太频繁）：不用人管，会自己再传。
    static func passing(_ f: AttachmentItem.Failure) -> Bool {
        f.code != fileMissing && OutboxSync.failureOf(f.apiError) == .retry
    }

    private static func newID() -> String { UUID().uuidString.lowercased() }
}

extension AttachmentItem.Failure {
    /// 说给人听时用（`AttachmentAPI.failureText`）。
    var apiError: APIError {
        var details: [String: Any] = ["fields": fields]
        if let rule { details["rule"] = rule }
        return APIError(status: status, code: APIErrorCode(rawValue: code) ?? .unknown, message: code,
                        details: try? JSONSerialization.data(withJSONObject: details))
    }
}

extension AttachmentItem.Target {
    init(_ t: AttachmentTarget) { self.init(type: t._type.rawValue, id: t.id) }

    /// 契约的样子；认不得的类型读成「不认识」，编码时会抛错，发不出去。
    var attachmentTarget: AttachmentTarget { .init(_type: .init(rawValue: type) ?? .unknownValue, id: id) }
}

extension AttachmentQueue.Deps {
    /// 真的：接口客户端。
    static func live(api: APIClient?, network: NetworkState) -> AttachmentQueue.Deps {
        AttachmentQueue.Deps(
            upload: { item, file throws(APIError) in
                guard let api else { throw APIError.network }
                return try await AttachmentAPI.upload(api: api, bookID: item.bookID, file: file,
                                                      target: item.target?.attachmentTarget, changeSet: item.changeSet,
                                                      key: item.key)
            },
            online: { !network.systemOffline },
            later: { seconds, fn in
                let task = Task { @MainActor in
                    guard (try? await Task.sleep(for: .seconds(seconds))) != nil else { return }
                    fn()
                }
                return { task.cancel() }
            })
    }
}
