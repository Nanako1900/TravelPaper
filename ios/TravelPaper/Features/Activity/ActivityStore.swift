import Foundation
import Observation

/// 动态（网页 pages/activity、api/changes.ts，产品设计 §9.4）：改动组按时间倒序一页一页读，等确认的组，回收站，
/// 以及上面的写入（整组或几处撤回、生效、丢弃、从回收站恢复）。一本书一个，挂在 `BookStore.activity` 上：
/// 离开动态之后撤回提示里的「撤回」还要能用。改动列表的第一页和等确认的组存在手机上（网页 policy.ts 的
/// changes feed / held），回收站和一组的全部明细不存。
@MainActor
@Observable
final class ActivityStore {
    static let pageSize = 20

    /// 生效一组等确认的改动之后：跳过了几处时留在「等确认」上面的说明（网页 ConfirmOutcome）。
    struct Confirmed: Equatable {
        let text: String
        let ops: [ChangeOp]
        let applied: Int
        let skipped: [Components.Schemas.SkippedOp]
    }

    let bookID: String
    /// 改动组，新的在前，第一页（每组带前 20 处）。
    let feed: Resource<ChangeSetList>
    /// 等确认的组（`?status=held`，每一页都取）。
    let held: Resource<ChangeSetList>
    /// 回收站（30 天内删掉的，每一页都取）。不存在手机上。
    let trash: Resource<TrashList>
    private(set) var more: [ChangeSetEntry] = []
    private(set) var loadingMore = false
    /// 一组的全部明细（列表只带前 20 处，展开或审阅时才读）。
    private(set) var details: [String: ChangeSetDetail] = [:]
    private(set) var detailErrors: [String: APIError] = [:]
    private(set) var loadingDetails: Set<String> = []
    /// 每一组上一次撤回的结果（哪几处跳过了）。
    private(set) var outcomes: [String: ChangeSets.Reverted] = [:]
    /// 正在写的组（撤回、生效、丢弃）。
    private(set) var busy: Set<String> = []
    private(set) var restoringTrash = false
    private(set) var confirmed: Confirmed?
    /// 点了生效或丢弃、服务端说只有本人能做的组。
    private(set) var forbidden: Set<String> = []

    /// 写完之后书里跟着变的都重新读（`BookStore.refreshAfterChange`）。
    @ObservationIgnored var refresh: (@MainActor () async -> Void)?
    @ObservationIgnored private var moreCursor: String?
    @ObservationIgnored private let env: AppEnvironment
    @ObservationIgnored private let page: @MainActor (String?) async throws(APIError) -> ChangeSetList

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        self.env = env
        let api = env.api
        let page: @MainActor (String?) async throws(APIError) -> ChangeSetList = { cursor throws(APIError) in
            guard let api else { throw APIError.network }
            return try await api.call {
                try await $0.listChanges(path: .init(bookId: bookID), query: .init(cursor: cursor, limit: Self.pageSize))
                    .ok.body.json
            }
        }
        self.page = page
        feed = Resource(key: .changeFeed(bookID), cache: env.cache) { () async throws(APIError) in try await page(nil) }
        held = Resource(key: .heldChanges(bookID), cache: env.cache) { () async throws(APIError) -> ChangeSetList in
            guard let api else { throw APIError.network }
            let items: [ChangeSetEntry] = try await TodayStore.allPages { cursor throws(APIError) in
                let p = try await api.call {
                    try await $0.listChanges(path: .init(bookId: bookID),
                                             query: .init(status: .held, cursor: cursor, limit: 100)).ok.body.json
                }
                return (p.items, p.nextCursor)
            }
            return ChangeSetList(items: items, nextCursor: nil)
        }
        trash = Resource(key: .trash(bookID), cache: env.cache) { () async throws(APIError) -> TrashList in
            guard let api else { throw APIError.network }
            let items: [TrashEntry] = try await TodayStore.allPages { cursor throws(APIError) in
                let p = try await api.call {
                    try await $0.listTrash(path: .init(bookId: bookID), query: .init(cursor: cursor, limit: 100))
                        .ok.body.json
                }
                return (p.items, p.nextCursor)
            }
            return TrashList(items: items, nextCursor: nil)
        }
    }

    // MARK: - 读

    /// 动态里的改动组：读到的每一页，去掉等确认的（它们在上面单独一块）。
    var items: [ChangeSetEntry] { ((feed.value?.items ?? []) + more).filter { $0.status != .held } }
    var heldItems: [ChangeSetEntry] { held.value?.items ?? [] }
    var hasMore: Bool { (more.isEmpty ? feed.value?.nextCursor : moreCursor) != nil }
    /// 往后翻过、已经到底了（网页「没有更早的了」只在翻过页之后说）。
    var reachedEnd: Bool { !more.isEmpty && moreCursor == nil }

    func load() async {
        async let f: Void = feed.load()
        async let h: Void = held.load()
        async let t: Void = trash.load()
        _ = await (f, h, t)
    }

    /// 写了之后：读过的都重新读，往后翻的页丢掉，明细重新读。
    func reload() async {
        let wanted = Set(details.keys)
        more = []
        moreCursor = nil
        details = [:]
        detailErrors = [:]
        await load()
        for id in wanted { await loadDetail(id) }
    }

    func loadMore() async {
        guard let cursor = more.isEmpty ? feed.value?.nextCursor : moreCursor, !loadingMore else { return }
        loadingMore = true
        defer { loadingMore = false }
        do {
            let p = try await page(cursor)
            more += p.items
            moreCursor = p.nextCursor
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
    }

    /// 一组的全部明细（`GET /changes/{id}`）。
    func loadDetail(_ id: String) async {
        guard !loadingDetails.contains(id), let api = env.api else { return }
        loadingDetails.insert(id)
        defer { loadingDetails.remove(id) }
        let bookID = bookID
        do {
            details[id] = try await api.call {
                try await $0.getChangeSet(path: .init(bookId: bookID, changeSetId: id)).ok.body.json
            }
            detailErrors[id] = nil
        } catch {
            detailErrors[id] = error
        }
    }

    // MARK: - 撤回

    /// 整组撤回（`opIDs` 为 nil）或撤回选中的几处。撤回本身也能从提示里撤回。返回服务端的结果（失败时 nil）。
    @discardableResult
    func revert(_ id: String, opIDs: [String]? = nil) async -> ChangeSets.Reverted? {
        guard !busy.contains(id) else { return nil }
        guard let api = env.api else {
            env.toasts.show(ErrorText.text(for: APIError.network, offline: true))
            return nil
        }
        busy.insert(id)
        defer { busy.remove(id) }
        do {
            let result = try await ChangeSets.revertOps(id, opIDs: opIDs, bookID: bookID, api: api)
            outcomes[id] = result
            Haptics.success()
            let n = result.revertedCount
            env.toasts.show(n > 0 ? Copy.activity.undoneToast(n) : Copy.activity.nothingUndone,
                            undo: undo(result.changeSet))
            await afterWrite()
            return result
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            return nil
        }
    }

    /// 提示里的「撤回」：整组撤回那一组，说撤回了什么，再重新读。
    func undo(_ changeSet: String?) -> (@MainActor () async -> Void)? {
        ChangeSets.undoAction(changeSet, bookID: bookID, env: env) { [weak self] in await self?.afterWrite() }
    }

    // MARK: - 等确认的组

    /// 生效（只有让 AI 改的那个人本人，网页 HeldGroup）：一处一处核对版本，之后被人改过的跳过。
    func confirm(_ cs: ChangeSetEntry, text: String, ops: [ChangeOp]) async {
        guard !busy.contains(cs.id), let api = requireAPI() else { return }
        busy.insert(cs.id)
        defer { busy.remove(cs.id) }
        let bookID = bookID
        do {
            let done = try await api.call {
                try await $0.confirmChangeSet(
                    path: .init(bookId: bookID, changeSetId: cs.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init())
                ).ok.body.json
            }
            let applied = done.status == .discarded ? 0 : done.opCount
            let skipped = done.skipped ?? []
            let message = skipped.isEmpty ? Copy.activity.held.confirmed
                : applied == 0 ? Copy.activity.held.noneApplied
                : Copy.activity.held.confirmedSome(applied, skipped.count)
            Haptics.success()
            env.toasts.show(message, undo: applied > 0 ? undo(done.id) : nil)
            if !skipped.isEmpty { confirmed = Confirmed(text: text, ops: ops, applied: applied, skipped: skipped) }
            await afterWrite()
        } catch {
            failed(error, on: cs.id)
        }
    }

    /// 丢弃整组：内容不变。
    func discard(_ cs: ChangeSetEntry) async {
        guard !busy.contains(cs.id), let api = requireAPI() else { return }
        busy.insert(cs.id)
        defer { busy.remove(cs.id) }
        let bookID = bookID
        do {
            _ = try await api.call {
                try await $0.discardChangeSet(
                    path: .init(bookId: bookID, changeSetId: cs.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init())
                ).ok.body.json
            }
            env.toasts.show(Copy.activity.held.discarded)
            await afterWrite()
        } catch {
            failed(error, on: cs.id)
        }
    }

    /// 服务端说只有本人能做：那一组不再给按钮，并说一句；其他错误一句提示。
    private func failed(_ error: APIError, on id: String) {
        if error.code == .forbidden {
            forbidden.insert(id)
        } else {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
    }

    // MARK: - 回收站

    /// 恢复这一次删除（`trash_id` 是这一次删除，旧的页面恢复不了之后又删的那一次）。
    func restore(_ entry: TrashEntry) async {
        guard !restoringTrash, let api = requireAPI() else { return }
        restoringTrash = true
        defer { restoringTrash = false }
        let bookID = bookID
        do {
            let header = try await api.call {
                try await $0.restoreTrashEntry(
                    path: .init(bookId: bookID, trashId: entry.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init())
                ).ok.headers.xChangeSet
            }
            Haptics.success()
            env.toasts.show(Copy.activity.trash.restored, undo: undo(header))
            await afterWrite()
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            // 列表可能是旧的（别处已经恢复或又删了）：看看现在是什么样。
            await trash.load()
        }
    }

    private func requireAPI() -> APIClient? {
        guard let api = env.api else {
            env.toasts.show(ErrorText.text(for: APIError.network, offline: true))
            return nil
        }
        return api
    }

    /// 写完：整本书重新读（网页 invalidate keys.book），没有挂上时只读动态自己。
    private func afterWrite() async {
        if let refresh { await refresh() } else { await reload() }
    }
}
