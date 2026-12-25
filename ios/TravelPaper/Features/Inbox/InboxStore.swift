import Foundation
import Observation

typealias InboxList = Components.Schemas.InboxList

/// 我的待整理（网页 pages/inbox：useInbox、useInboxActions，产品设计 §8.1–§8.2）：只有我能看到的图片和 PDF，
/// 最新的在前，一次 100 张，「再看更多」往后接。拍一张、选文件传进来（没有目标的上传）；一张可以记成一笔账、
/// 归到一笔账 / 一项预订 / 一项日程、删掉。归和删都带看到的版本（If-Match），成功后可撤回，版本冲突时留着对方的版本。
/// 一本书一个，挂在 `BookStore.inbox` 上：待整理页和路上悬浮的「拍一张」共用同一个上传队列。不存在手机上（网页 policy.ts）。
@MainActor
@Observable
final class InboxStore {
    static let pageSize = 100

    struct Conflict: Equatable {
        enum Kind: Equatable { case file, delete }
        let kind: Kind
        let theirs: Attachment
        let target: AttachmentTarget?
    }

    let bookID: String
    let list: Resource<InboxList>
    let uploads: AttachmentUploads
    let removal: AttachmentRemoval
    private(set) var more: [Attachment] = []
    private(set) var loadingMore = false
    private(set) var conflict: Conflict?
    private(set) var error: String?
    private(set) var filing = false

    /// 写完之后书里跟着变的重新读（`BookStore.refreshAfterAttachments`）。
    @ObservationIgnored var refresh: (@MainActor () async -> Void)?
    @ObservationIgnored private var moreCursor: String?
    /// 收回第一页几次了：在那之前发出、之后才读到的后面几页不接上去（中间会少几条）。
    @ObservationIgnored private var resets = 0
    @ObservationIgnored private let env: AppEnvironment
    @ObservationIgnored private let fetch: @MainActor (String?) async throws(APIError) -> InboxList

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        self.env = env
        let api = env.api
        let fetch: @MainActor (String?) async throws(APIError) -> InboxList = { cursor throws(APIError) in
            guard let api else { throw APIError.network }
            return try await api.call {
                try await $0.listInbox(path: .init(bookId: bookID), query: .init(cursor: cursor, limit: Self.pageSize))
                    .ok.body.json
            }
        }
        self.fetch = fetch
        list = Resource(key: .inbox(bookID), cache: env.cache) { () async throws(APIError) in try await fetch(nil) }
        uploads = AttachmentUploads(bookID: bookID, target: nil, env: env)
        removal = AttachmentRemoval(bookID: bookID, env: env)
        uploads.refresh = { [weak self] in await self?.afterWrite() }
        removal.refresh = { [weak self] in await self?.afterWrite() }
    }

    /// 全部读到的（第一页加上「再看更多」接上的）。
    var items: [Attachment] { (list.value?.items ?? []) + more }
    var hasMore: Bool { (more.isEmpty ? list.value?.nextCursor : moreCursor) != nil }
    var busy: Bool { filing || removal.busy }

    /// 回到前台：第一页和往后翻过的都重读，翻过的不收起来。没读到就都不动。
    func reloadOnReturn() async {
        guard !more.isEmpty, !loadingMore else { return await reload() }
        loadingMore = true
        defer { loadingMore = false }
        let before = resets
        await list.load()
        guard list.error == nil else { return }
        let again = await PagedReload.more(count: more.count, from: list.value?.nextCursor) { c throws(APIError) in
            let page = try await fetch(c)
            return (page.items, page.nextCursor)
        }
        guard before == resets else { return }
        more = again?.items ?? []
        moreCursor = again?.cursor
    }

    func reload() async {
        await list.load()
        resets += 1
        more = []
        moreCursor = nil
    }

    func loadMore() async {
        guard let cursor = more.isEmpty ? list.value?.nextCursor : moreCursor, !loadingMore else { return }
        loadingMore = true
        defer { loadingMore = false }
        let before = resets
        if let page = try? await fetch(cursor), before == resets {
            more += page.items
            moreCursor = page.nextCursor
        }
    }

    /// 面板打开、收起过几次：晚到的冲突和错误不落到后来那一张上（同 `ItineraryEdits.turn`）。
    @ObservationIgnored private var turn = 0

    /// 打开、收起一张时：上一次的错误和冲突不带过去。
    func reset() {
        turn += 1
        clear()
    }

    private func clear() {
        conflict = nil
        error = nil
        removal.reset()
    }

    /// 归到一笔账、一项预订、一项日程上。`changeSet`：加进记这笔账的那一组改动（一个撤回两样一起撤）；
    /// 那时没挂上只说一句（账已经记上了）。
    @discardableResult
    func file(_ attachment: Attachment, to target: AttachmentTarget, changeSet: String? = nil,
              message: String? = nil) async -> Bool {
        guard !filing else { return false }
        clear()
        let turn = turn
        guard let api = env.api else {
            error = ErrorText.text(for: APIError.network, offline: true)
            return false
        }
        filing = true
        defer { filing = false }
        do {
            let (_, cs) = try await AttachmentAPI.file(api: api, bookID: bookID, attachment: attachment, target: target,
                                                       changeSet: changeSet)
            Haptics.success()
            drop(attachment.id)
            env.toasts.show(message ?? Copy.inbox.toast.filed,
                            undo: ChangeSets.undoAction(cs ?? changeSet, bookID: bookID, env: env) { [weak self] in
                                await self?.afterWrite()
                            })
            await afterWrite()
            return true
        } catch {
            if changeSet != nil {
                env.toasts.show(Copy.inbox.toast.fileFailed)
            } else if error.isConflict, let theirs = error.current(as: Attachment.self) {
                conflict = Conflict(kind: .file, theirs: theirs, target: target)
            } else {
                self.error = ErrorText.text(for: error, offline: !env.network.isOnline)
            }
            sayIfClosed(turn)
            return false
        }
    }

    /// 删掉（进回收站，可以撤回）。
    @discardableResult
    func remove(_ attachment: Attachment) async -> Bool {
        clear()
        let turn = turn
        let done = await removal.remove(attachment)
        if done { drop(attachment.id) }
        sayIfClosed(turn)
        return done
    }

    /// 点它的那个面板已经不在了：冲突和错误改用提示说，不留给后来那一张。
    private func sayIfClosed(_ turn: Int) {
        guard turn != self.turn else { return }
        if shownConflict != nil { env.toasts.show(Copy.errorCopy.conflictLate) } else if let shownError { env.toasts.show(shownError) }
        clear()
    }

    /// 冲突、出错时显示的（删的冲突在 `removal` 上）。
    var shownConflict: Conflict? {
        conflict ?? removal.conflict.map { Conflict(kind: .delete, theirs: $0, target: nil) }
    }

    var shownError: String? { error ?? removal.error }

    /// 还是用我的：在对方的版本上再做一次。
    @discardableResult
    func useMine() async -> Bool {
        guard let c = shownConflict else { return false }
        switch c.kind {
        case .delete: return await remove(c.theirs)
        case .file:
            guard let target = c.target else { return false }
            return await file(c.theirs, to: target)
        }
    }

    /// 列表里先拿掉（服务端的答案到了再重新读）。
    private func drop(_ id: String) {
        if let value = list.value, value.items.contains(where: { $0.id == id }) {
            var next = value
            next.items.removeAll { $0.id == id }
            list.set(next)
        }
        more.removeAll { $0.id == id }
    }

    /// 写完：待整理和书里跟着变的重新读（`refresh` 里包括待整理）。
    private func afterWrite() async {
        if let refresh { await refresh() } else { await reload() }
    }
}

/// 归到哪里的一个选项（网页 pages/inbox/targets.ts）。
struct InboxTarget: Identifiable, Equatable, Sendable {
    let type: AttachmentTarget._TypePayload
    let id: String
    let label: String
    let detail: String

    var target: AttachmentTarget { AttachmentTarget(_type: type, id: id) }
}

enum InboxTargets {
    static func expenses(_ expenses: [Expense], book: MoneyBook) -> [InboxTarget] {
        expenses.map { e in
            InboxTarget(type: .expense, id: e.id,
                        label: e.description ?? LIfPresent("ledger.categories.\(e.category.rawValue)")
                            ?? Copy.inbox.picker.noDescription,
                        detail: "\(DateText.monthDay(e.date)) · \(MoneyFormat.format(e.amount.value, book: book))")
        }
    }

    static func bookings(_ bookings: [Booking]) -> [InboxTarget] {
        bookings.map { b in
            InboxTarget(type: .booking, id: b.id, label: b.title,
                        detail: LIfPresent("inbox.picker.bookingStatus.\(b.status.rawValue)") ?? "")
        }
    }

    /// 读到的每一天的每一项，按天的次序。
    static func items(_ days: [DayDetail]) -> [InboxTarget] {
        days.flatMap { d in
            d.items.map { i in
                let time = i.time.formatted.primary
                let day = DateText.dayLabel(d.day.date)
                return InboxTarget(type: .item, id: i.id, label: i.title, detail: time.isEmpty ? day : "\(day) · \(time)")
            }
        }
    }

    /// 不分大小写，名字和下面那一行（日期、金额、状态）里有就算。
    static func filter(_ options: [InboxTarget], query: String) -> [InboxTarget] {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return options }
        return options.filter { "\($0.label) \($0.detail)".lowercased().contains(q) }
    }
}
