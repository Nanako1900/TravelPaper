import Foundation
import Observation

/// 上传队列对外做的事（网页 UploadDeps）：测试换成假的。都在主线程上调；慢的（读文件）由实现自己放到别处。
@MainActor
struct UploadDeps {
    /// 原件的 SHA-256（小写十六进制）。
    var hash: (URL) async throws -> String
    /// 读原件：做 JPEG 预览写到第二个地址（解不开时没有预览），读出拍摄时刻。
    var facts: (_ original: URL, _ previewFile: URL) async -> PhotoFacts
    var register: (_ bookID: String, _ body: AlbumRegisterBody) async throws(APIError) -> (photo: AlbumPhoto, existing: Bool)
    /// 传原件（`tag` 是这次传输的名字：App 被系统重开后靠它接上还在传的那一个）。
    var putContent: (_ bookID: String, _ photoID: String, _ tag: String, _ file: URL,
                     _ progress: @escaping @MainActor (Int) -> Void) async throws(APIError) -> Void
    var putPreview: (_ bookID: String, _ photoID: String, _ tag: String, _ file: URL) async throws(APIError) -> Void
    var complete: (_ bookID: String, _ photoID: String) async throws(APIError) -> AlbumPhoto
    /// 放弃一个没传完的登记（DELETE，204）。
    var cancel: (_ bookID: String, _ photo: AlbumPhoto) async throws(APIError) -> Void
    /// 停下一个还在传的（后台的传输不会因为任务取消而停）。
    var stopTransfer: (_ tag: String) -> Void
    var online: () -> Bool
    var now: () -> Date
    /// 过 `seconds` 调一次；返回取消它的函数。
    var later: (_ seconds: TimeInterval, _ fn: @escaping @MainActor () -> Void) -> () -> Void
    /// 传好了一张，或者一个登记没了：图册重新读。
    var changed: (_ bookID: String) -> Void
}

/// 登记的请求体（契约 AlbumRegister，网页 registerBody）。
typealias AlbumRegisterBody = Components.Schemas.AlbumRegister

/// 上传队列（网页 features/album/uploadQueue.ts，逐条对照 uploadQueue.test.ts）：整个 App 一个，换页、切到后台都接着传。
/// 照片按选的次序，一次两张；可能会过去的失败（没回答、服务器忙）等一会儿自己再试；其他的停下，说原因，给「重试」。
///
/// 原件和预览用后台的 URLSession 传（`BackgroundTransfer`）：切到后台、锁屏时系统接着传，App 被系统收回后重开，
/// 队列从手机上读回来（`UploadStore`），还在传的那一个按名字接上，已经传完的不再传，登记一直用同一个。
@MainActor
@Observable
final class UploadQueue {
    /// 契约：每个账号同时两个 PUT（api.md 429 upload_in_progress）。
    nonisolated static let maxParallel = 2

    private(set) var items: [UploadItem] = []

    @ObservationIgnored let store: UploadStore
    @ObservationIgnored var deps: UploadDeps
    /// 现在登录的是谁：只传他的（别人选的留着，不用这个人的身份替别人传）。nil：还不知道、没登录，什么也不传。
    @ObservationIgnored var owner: () -> String? = { nil }
    /// 有没有在传的变了（App 层借它向系统要一点后台时间）。
    @ObservationIgnored var onBusy: ((Bool) -> Void)?
    /// 正在走的那几张。带着是第几次开始的：停下又接着传时，前一次收尾不会碰到新的这一次。
    @ObservationIgnored private var tasks: [String: (run: Int, task: Task<Void, Never>)] = [:]
    @ObservationIgnored private var runs = 0
    /// 清单还读不出来时，系统说还在跑的后台传输先不处理（`start`），读出来了再说。
    @ObservationIgnored private var pendingStart: (() -> Void)?
    @ObservationIgnored private var cancelTimer: (() -> Void)?
    @ObservationIgnored private var listeners: [String: @MainActor () async -> Void] = [:]
    @ObservationIgnored private var busy = false

    init(store: UploadStore, deps: UploadDeps) {
        self.store = store
        self.deps = deps
        restore()
    }

    /// 读回上次的：文件还在就接着传（正在做的那一步从头再做，服务端认得登记和收齐的原件），文件没了就等重新选。
    /// 清单在、但这会儿读不出来（手机重启后还没解锁）时先空着，什么也不删，`wake()` 再读。
    private func restore() {
        guard let saved = store.load() else { return }
        let back = saved.filter { get($0.key) == nil }.map { saved in
            var item = saved
            item.wait = nil
            item.loaded = 0
            if item.file.map({ store.exists($0) }) != true {
                item.file = nil
                item.status = .needsFile
            } else if item.status != .failed && item.status != .needsFile {
                item.status = .queued
            }
            return item
        }
        items = back + items
        // 队列里没有的副本（选好、复制到一半 App 被收回的）删掉，原件副本不会越积越多。一小时内的不动（可能正在复制）。
        store.sweep(keeping: items.reduce(into: Set<String>()) { keep, item in
            keep.insert(item.key)
            if let folder = item.file.flatMap(UploadStore.folder) { keep.insert(folder) }
        }, before: Date().addingTimeInterval(-3600))
    }

    /// 接上后台会话：没人等的传输结果交给 `transferFinished`。
    func adopt(_ transfer: any FileTransfer) {
        transfer.onUnclaimed = { [weak self] tag, result in self?.transferFinished(tag: tag, result: result) ?? false }
    }

    /// 后台会话传完了一张的原件或预览，而队列这时没在走这一张（App 被系统在后台重开，还不知道是谁登录、队列没动）：
    /// 传好了就马上记下、存到手机上，App 之后再被收回、重开时不再传一次。队列正在走这一张时不接（它那一次的 `put` 会拿到）；
    /// 没传好的不接（留给以后的 `put`，照平常的规则处理）。
    func transferFinished(tag: String, result: TransferResult) -> Bool {
        guard let key = Self.key(ofTag: tag), tasks[key] == nil, get(key) != nil,
              case .response(let status, _, _, _) = result, (200..<300).contains(status) else { return false }
        switch tag.split(separator: ".").last {
        case "content":
            update(key) {
                $0.contentSent = true
                $0.loaded = $0.size
            }
        case "preview":
            update(key) { $0.previewSent = true }
        default:
            return false
        }
        return true
    }

    // MARK: - 看

    /// 我在这本书里的（包括上次没传完的），按选的次序。
    func mine(book: String, owner: String?) -> [UploadItem] {
        guard let owner else { return [] }
        return items.filter { $0.bookID == book && $0.owner == owner }
    }

    /// 图册有变化时叫这本书的（`AlbumStore` 接上，网页 setAlbumChangedHandler）。
    func listen(book: String, _ handler: @escaping @MainActor () async -> Void) {
        listeners[book] = handler
    }

    // MARK: - 人做的

    /// 选好的文件加进来（已经在队列自己的文件夹里）。
    func add(_ files: [PickedFile], _ opts: UploadAddOptions) {
        for file in files {
            let refusal = Self.localRefusal(name: file.name, mime: file.mime, size: file.size, max: opts.maxFileBytes)
            // 上次没传完、文件丢了的同一张又选了一次：接着用知道的（服务端会找到那个登记）。
            if refusal == nil, let i = items.firstIndex(where: {
                $0.status == .needsFile && $0.bookID == opts.bookID && $0.owner == opts.owner
                    && $0.name == file.name && $0.size == file.size
            }) {
                items[i].file = file.file
                items[i].status = .queued
                items[i].attempts = 0
                continue
            }
            var item = UploadItem(key: Self.newKey(), bookID: opts.bookID, owner: opts.owner, file: file.file,
                                  name: file.name, size: file.size, destination: opts.destination, mime: file.mime)
            item.livePhoto = file.livePhoto
            if let refusal {
                item.status = .failed
                item.error = refusal
                item.retryable = false
                store.removeFile(file.file)
                item.file = nil
            }
            items.append(item)
        }
        emit()
        pump()
    }

    /// 重试：从失败的那一步开始，用同一个登记。
    func retry(_ key: String) {
        guard let item = get(key), item.file != nil, item.status == .failed, item.retryable != false else { return }
        update(key) {
            $0.status = .queued
            $0.error = nil
            $0.attempts = 0
        }
        pump()
    }

    /// 放弃 / 移除：停下，放弃它的登记（不占着空间）。
    func remove(_ key: String) async {
        guard let item = get(key) else { return }
        stop(item)
        items.removeAll { $0.key == key }
        emit()
        store.removeFiles(of: item)
        if let photo = item.photo, photo.state == .uploading, !item.isFinished {
            try? await deps.cancel(item.bookID, photo)
            changed(item.bookID)
        }
        pump()
    }

    /// 从列表里拿掉传完的。
    func clearFinished(book: String) {
        items.removeAll { $0.bookID == book && $0.isFinished }
        emit()
    }

    /// 登录了、网络回来了、回到前台、手机解锁了：上次读不出来的再读一次，接着传。
    func wake() {
        if store.unreadable {
            restore()
            if !store.unreadable {
                emit()
                pendingStart?()
                pendingStart = nil
            }
        }
        pump()
    }

    /// 登录过期、退出了、换了人：不是 `owner` 的全部停下，原件和走到哪一步都留着，等那个人再登录时接着传（iOS 03 第 2 条）。
    func pause(except owner: String?) {
        for item in items where item.owner != owner && item.isWorking {
            stop(item)
            update(item.key, persist: false) {
                $0.status = .queued
                $0.wait = nil
                $0.loaded = 0
            }
        }
        emit()
    }

    /// 一个人还有几张没传完、原件在这台手机上（退出登录前提醒）。
    func unsent(owner: String) -> [UploadItem] {
        items.filter { $0.owner == owner && !$0.isFinished && $0.file != nil }
    }

    /// 这台手机上有别人（现在没登录的人）没传完的。
    var othersWaiting: Bool {
        let me = owner()
        return items.contains { $0.owner != me && !$0.isFinished && $0.file != nil }
    }

    /// 确认退出登录：这个人的全部停下、删掉，和提醒里说的一样（服务端的登记下次在「上次没传完」里）。
    func discardOwner(_ owner: String) {
        let mine = items.filter { $0.owner == owner }
        for item in mine { stop(item) }
        items.removeAll { $0.owner == owner }
        emit()
        for item in mine { store.removeFiles(of: item) }
    }

    /// App 启动时：系统说还在跑的后台传输里，不是队列里要传的（上一次启动留下的、已经放弃的）停掉；然后开始传。
    /// 队列里那几张的传输按名字接上（`FileTransfer.put` 同名时等它），不再传一次。
    func start(running tags: [String], stop: @escaping (String) -> Void) {
        guard !store.unreadable else {
            pendingStart = { [weak self] in self?.start(running: tags, stop: stop) }
            return
        }
        for tag in tags {
            guard let key = Self.key(ofTag: tag), let item = get(key), !item.isFinished, item.status != .failed,
                  item.status != .needsFile else {
                stop(tag)
                continue
            }
        }
        pump()
    }

    // MARK: - 规则（网页的纯函数）

    /// 还没发就拒掉的：视频，或者比这本书的单张上限大。
    static func localRefusal(name: String, mime: String?, size: Int, max: Int?) -> UploadFailure? {
        let videoExt = ["mov", "mp4", "m4v", "avi", "mkv", "webm", "3gp"]
        if mime?.lowercased().hasPrefix("video/") == true
            || videoExt.contains((name as NSString).pathExtension.lowercased()) {
            return UploadFailure(.videoNotSupported)
        }
        if let max, size > max { return UploadFailure(.payloadTooLarge, limit: max, size: size) }
        return nil
    }

    /// 登记的请求体：景点决定日期；什么都没有就按拍摄时间（网页 registerBody）。
    static func registerBody(_ item: UploadItem, sha256: String, preview: PreparedPreview?) -> AlbumRegisterBody {
        var body = AlbumRegisterBody(filename: item.name, size: item.size, sha256: sha256)
        body.takenAt = item.takenAt
        if let itemID = item.destination.itemID {
            body.itemId = itemID
        } else if let date = item.destination.date {
            body.date = date
        }
        if let mime = item.mime, mime.range(of: #"^[a-zA-Z0-9.+_-]+/[a-zA-Z0-9.+_-]+$"#, options: .regularExpression) != nil {
            body.declaredMime = mime
        }
        if let preview {
            let long = max(preview.width, preview.height)
            let short = min(preview.width, preview.height)
            if short >= 1, long <= 16384, long <= short * 20 {
                body.width = preview.width
                body.height = preview.height
            }
        }
        return body
    }

    nonisolated static func newKey() -> String { "u" + UUID().uuidString.lowercased().replacingOccurrences(of: "-", with: "") }

    /// 传输的名字：`<键>.content`、`<键>.preview`。
    nonisolated static func tag(_ key: String, _ part: String) -> String { "\(key).\(part)" }
    nonisolated static func key(ofTag tag: String) -> String? { tag.split(separator: ".").first.map(String.init) }

    // MARK: - 跑

    private func get(_ key: String) -> UploadItem? { items.first { $0.key == key } }

    private func update(_ key: String, persist: Bool = true, _ change: (inout UploadItem) -> Void) {
        guard let i = items.firstIndex(where: { $0.key == key }) else { return }
        change(&items[i])
        if persist { emit() }
    }

    /// 存下要记得的：没传完的，和能重试的失败（网页 persist）。
    private func emit() {
        store.save(items.filter { !$0.isFinished && !($0.status == .failed && $0.retryable == false) })
        let now = items.contains { $0.isWorking }
        if now != busy {
            busy = now
            onBusy?(now)
        }
    }

    private func changed(_ bookID: String) {
        deps.changed(bookID)
        if let listener = listeners[bookID] { Task { await listener() } }
    }

    private func stop(_ item: UploadItem) {
        tasks[item.key]?.task.cancel()
        tasks[item.key] = nil
        deps.stopTransfer(Self.tag(item.key, "content"))
        deps.stopTransfer(Self.tag(item.key, "preview"))
    }

    private func ready(_ item: UploadItem, now: Date) -> Bool {
        guard item.owner == owner() else { return false }
        if item.status == .queued { return true }
        guard item.status == .waiting, let wait = item.wait else { return false }
        if wait.reason == .offline { return deps.online() }
        return wait.until.map { OutboxSync.isDue($0, now: now) } ?? false
    }

    private func schedule() {
        cancelTimer?()
        cancelTimer = nil
        let next = items.filter { $0.status == .waiting }.compactMap(\.wait?.until).min()
        guard let next else { return }
        cancelTimer = deps.later(max(0, next.timeIntervalSince(deps.now()))) { [weak self] in self?.pump() }
    }

    private func pump() {
        let now = deps.now()
        var running = items.filter(\.isActive).count
        for item in items {
            if running >= Self.maxParallel { break }
            guard ready(item, now: now), tasks[item.key] == nil else { continue }
            running += 1
            // 先标上，下一张数得到它（网页的 run 同步走到第一个 await）。
            update(item.key, persist: false) {
                $0.status = .preparing
                $0.wait = nil
                $0.error = nil
            }
            let key = item.key
            runs += 1
            let run = runs
            tasks[key] = (run, Task { await self.run(key, run) })
        }
        schedule()
    }

    private func run(_ key: String, _ run: Int) async {
        let outcome = await attempt(key)
        if let outcome, !Task.isCancelled { await settle(key, outcome) }
        // 停下过、已经重新开始了：这一次什么也不收尾。
        guard tasks[key]?.run == run else { return pump() }
        tasks[key] = nil
        // 空出一个位子：等登记名额的可以走了。
        if let me = get(key), me.isFinished || me.status == .failed {
            for i in items.indices where items[i].status == .waiting && items[i].wait?.reason == .reservation {
                items[i].wait = UploadWait(reason: .reservation, until: .distantPast)
            }
        }
        pump()
    }

    private func step<T>(_ key: String, _ s: UploadErrors.Step, _ body: () async throws -> T)
        async -> Result<T, Halt> {
        do {
            return .success(try await body())
        } catch {
            if Task.isCancelled { return .failure(Halt(.aborted)) }
            return .failure(Halt(UploadErrors.classify(error, step: s, tries: get(key)?.attempts ?? 0, online: deps.online())))
        }
    }

    struct Halt: Error {
        let outcome: UploadErrors.Outcome
        init(_ outcome: UploadErrors.Outcome) { self.outcome = outcome }
    }

    /// 走一遍各步；出错时返回怎么办，传好或跳过时返回 nil。
    private func attempt(_ key: String) async -> UploadErrors.Outcome? {
        do {
            try await prepare(key)
            try alive(key)
            try await registerIfNeeded(key)
            guard let item = get(key), item.status != .skipped, let photo = item.photo else { return nil }
            try alive(key)
            try await sendContent(key, photo: photo)
            try alive(key)
            update(key, persist: false) { $0.status = .finishing }
            try await sendPreview(key, photo: photo)
            try alive(key)
            let done = try await step(key, .complete) { () async throws -> AlbumPhoto in
                try await self.deps.complete(item.bookID, photo.id)
            }.get()
            update(key) {
                $0.status = .done
                $0.photo = done
                $0.wait = nil
            }
            if let finished = get(key) { store.removeFiles(of: finished) }
            changed(item.bookID)
            return nil
        } catch let halt as Halt {
            return halt.outcome
        } catch {
            return .aborted
        }
    }

    /// 放弃了（任务取消、这一张不在队列里了）就不再往下走。换了人也是：平常 `pause` 已经先停下了，这里每一步再核对一次，
    /// 绝不用别人的身份接着传；放回队列，等他自己再登录。
    private func alive(_ key: String) throws {
        guard !Task.isCancelled, let item = get(key) else { throw Halt(.aborted) }
        guard item.owner == owner() else {
            update(key) {
                $0.status = .queued
                $0.loaded = 0
            }
            throw Halt(.aborted)
        }
    }

    private func prepare(_ key: String) async throws {
        guard let item = get(key), let file = item.file else { throw Halt(.aborted) }
        guard item.sha256 == nil || !item.prepared else { return }
        let url = store.url(file)
        let sha = try await step(key, .register) { try await self.deps.hash(url) }.get()
        let previewPath = UploadStore.previewPath(key)
        let facts = await deps.facts(url, store.url(previewPath))
        guard !Task.isCancelled else { throw Halt(.aborted) }
        var preview = facts.preview
        if preview != nil && preview?.file == nil { preview?.file = previewPath }
        update(key) {
            $0.sha256 = sha
            $0.prepared = true
            $0.preview = preview
            $0.takenAt = facts.takenAt
        }
    }

    private func registerIfNeeded(_ key: String) async throws {
        guard let item = get(key), item.photo == nil, let sha = item.sha256 else { return }
        update(key, persist: false) { $0.status = .registering }
        let body = Self.registerBody(item, sha256: sha, preview: item.preview)
        let reg = try await step(key, .register) { () async throws -> (photo: AlbumPhoto, existing: Bool) in
            try await self.deps.register(item.bookID, body)
        }.get()
        if reg.existing && reg.photo.state != .uploading {
            update(key) {
                $0.status = .skipped
                $0.photo = reg.photo
                $0.wasDeleted = reg.photo.state == .deleted
            }
            if let skipped = get(key) { store.removeFiles(of: skipped) }
            return
        }
        update(key) { $0.photo = reg.photo }
    }

    private func sendContent(_ key: String, photo: AlbumPhoto) async throws {
        guard let item = get(key), !item.contentSent, let file = item.file else { return }
        update(key, persist: false) {
            $0.status = .uploading
            $0.loaded = 0
        }
        let url = store.url(file)
        try await step(key, .content) { () async throws in
            try await self.deps.putContent(item.bookID, photo.id, Self.tag(key, "content"), url) { [weak self] loaded in
                self?.update(key, persist: false) { $0.loaded = loaded }
            }
        }.get()
        update(key) {
            $0.contentSent = true
            $0.loaded = $0.size
        }
    }

    /// 服务端不收的预览不值得停下；服务器忙、没有网络才停（网页一样）。
    private func sendPreview(_ key: String, photo: AlbumPhoto) async throws {
        guard let item = get(key), let preview = item.preview, !item.previewSent else { return }
        let url = preview.file.map { store.url($0) }
        let sent = await step(key, .preview) { () async throws in
            guard let url else { return }
            try await self.deps.putPreview(item.bookID, photo.id, Self.tag(key, "preview"), url)
        }
        switch sent {
        case .success:
            update(key) { $0.previewSent = true }
        case .failure(let halt):
            switch halt.outcome {
            case .wait, .aborted: throw halt
            default: update(key) { $0.previewSent = true }
            }
        }
    }

    private func settle(_ key: String, _ outcome: UploadErrors.Outcome) async {
        guard let item = get(key) else { return }
        switch outcome {
        case .aborted:
            return
        case .wait(let reason, let seconds, let countsAsTry):
            // 没有别的在传，就不会有名额空出来：直接说，不要一直等。
            if reason == .reservation && !items.contains(where: { $0.key != key && $0.isActive }) {
                update(key) {
                    $0.status = .failed
                    $0.error = UploadFailure(.uploadReservationLimit)
                    $0.retryable = true
                }
                return
            }
            let until = seconds.map { deps.now().addingTimeInterval($0) }
            update(key) {
                $0.status = .waiting
                $0.wait = UploadWait(reason: reason, until: until)
                $0.attempts += countsAsTry ? 1 : 0
            }
        case .reregister:
            update(key) {
                $0.status = .queued
                $0.photo = nil
                $0.contentSent = false
                $0.previewSent = false
                $0.attempts += 1
            }
        case .resend:
            update(key) {
                $0.status = .queued
                $0.contentSent = false
                $0.attempts += 1
            }
        case .fail(let error, let retryable, let cancelRegistration):
            if cancelRegistration, let photo = item.photo {
                try? await deps.cancel(item.bookID, photo)
                changed(item.bookID)
            }
            update(key) {
                $0.status = .failed
                $0.error = error
                $0.retryable = retryable
                if cancelRegistration { $0.photo = nil }
            }
            if !retryable, let failed = get(key) {
                store.removeFiles(of: failed)
                update(key) { $0.file = nil }
            }
        }
    }
}
