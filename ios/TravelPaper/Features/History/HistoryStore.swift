import Foundation
import Observation

/// 历史（网页 pages/history、api/history.ts，产品设计 §10）：各版、对比、恢复一处 / 一组 / 整版、存一版、设为定稿。
/// 一本书一个，挂在 `BookStore.history` 上（离开历史之后撤回提示里的「撤回」还要能用）。各版存在手机上
/// （网页 policy.ts 的 snapshots），对比不存。
@MainActor
@Observable
final class HistoryStore {
    /// 上一次恢复：服务端怎么回答的、是哪一种、要恢复的那几处叫什么（之后可能已经不在对比里了）。
    struct RestoreOutcome: Equatable {
        enum Kind: Equatable { case one, group, version }
        let kind: Kind
        let restored: Int
        let skipped: [RestoreSkipped]
        let changeSet: String?
        let titles: [String: String]
    }

    let bookID: String
    /// 全部的版本，新的在前（一页 100 个，跟着游标读完）。
    let snapshots: Resource<SnapshotList>
    private(set) var outcome: RestoreOutcome?
    private(set) var busy = false

    /// 写完之后书里跟着变的都重新读（`BookStore.refreshAfterChange`）。
    @ObservationIgnored var refresh: (@MainActor () async -> Void)?
    @ObservationIgnored private var compares: [String: Resource<CompareResult>] = [:]
    /// 页面上正在显示的那一次对比（最后一次 `compare(from:params:)` 的条件）。
    @ObservationIgnored private var shown: String?
    @ObservationIgnored private let env: AppEnvironment

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        self.env = env
        let api = env.api
        snapshots = Resource(key: .snapshots(bookID), cache: env.cache) { () async throws(APIError) -> SnapshotList in
            guard let api else { throw APIError.network }
            let items: [Snapshot] = try await TodayStore.allPages { cursor throws(APIError) in
                let p = try await api.call {
                    try await $0.listSnapshots(path: .init(bookId: bookID), query: .init(cursor: cursor, limit: 100))
                        .ok.body.json
                }
                return (p.items, p.nextCursor)
            }
            return SnapshotList(items: items, nextCursor: nil)
        }
    }

    /// 这几个条件的对比（`GET /compare`），同样的条件只建一个。`from` 已经换成了具体的一版。
    func compare(from: String, params: CompareParams) -> Resource<CompareResult> {
        let part = params.keyPart(from: from)
        shown = part
        if let r = compares[part] { return r }
        let api = env.api, bookID = bookID, to = params.to, ai = params.ai
        let r = Resource(key: .compare(bookID, part), cache: env.cache) { () async throws(APIError) -> CompareResult in
            guard let api else { throw APIError.network }
            return try await api.call {
                try await $0.compareVersions(
                    path: .init(bookId: bookID),
                    query: .init(from: from, to: to == "now" ? nil : .Id(to), viaAiOnly: ai ? true : nil)
                ).ok.body.json
            }
        }
        compares[part] = r
        return r
    }

    /// 已经有一次对比读到了：之后换条件时只在对比那一块里转圈，不再整页等（网页 anyCompared）。
    var anyCompared: Bool { compares.values.contains { $0.value != nil } }

    /// 写了之后、回到这一页：各版和正在显示的那一次对比重新读。别的条件的对比留着旧的，换回去时页面的
    /// `.task(id:)` 再读（网页 invalidate 只重新取正在用的查询）；不一个一个全读一遍，大的书一次对比就不小。
    func reload() async {
        async let s: Void = snapshots.load()
        if let shown, let r = compares[shown], r.value != nil || r.error != nil { await r.load() }
        await s
    }

    func clearOutcome() { outcome = nil }

    // MARK: - 恢复

    /// 恢复一处：按 `from` 那一版改回去。带现在看到的版本（If-Match，现在不在了是 "0"），之后被人改过就是冲突。
    func restoreOne(from: String, entry: CompareEntry) async {
        let body: Components.Schemas.RestoreDifferenceInput
        switch entry.entity {
        case .case2:
            guard let date = entry.date else { return }
            body = .case2(.init(from: from, entity: .day, date: date))
        case .HistoryEntityByID(let entity):
            guard let id = entry.entityId else { return }
            body = .case1(.init(from: from, entity: entity, entityId: id))
        case .case3: return
        }
        await restoreDifference(body, ifMatch: APIClient.ifMatch(entry.version), kind: .one, entries: [entry])
    }

    /// 恢复一组改动：服务端把这一组改过的地方整组改回去，之后又被改过的跳过。
    func restoreGroup(_ changeSet: String, entries: [CompareEntry]) async {
        await restoreDifference(.case3(.init(changeSetId: changeSet)), ifMatch: nil, kind: .group, entries: entries)
    }

    private func restoreDifference(_ body: Components.Schemas.RestoreDifferenceInput, ifMatch: String?,
                                   kind: RestoreOutcome.Kind, entries: [CompareEntry]) async {
        guard !busy, let api = requireAPI() else { return }
        busy = true
        let bookID = bookID
        do {
            defer { busy = false }
            let (result, header) = try await api.call {
                let ok = try await $0.restoreDifference(
                    path: .init(bookId: bookID),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch,
                                   idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(body)
                ).ok
                return (try ok.body.json, ok.headers.xChangeSet)
            }
            restored(result, header: header, kind: kind, titles: Self.titles(entries))
            refreshAfterWrite()
        } catch {
            // 版本冲突：这一处刚被人改过。重新读，对比换成它现在的样子。
            env.toasts.show(error.isConflict ? Copy.history.toast.conflict
                            : ErrorText.text(for: error, offline: !env.network.isOnline))
            await afterWrite()
        }
    }

    /// 整版恢复到这一版，在选的范围里（只有本人在网页上，恢复之前服务端先存一版现在的样子）。成功时返回 true。
    @discardableResult
    func restoreVersion(_ snapshot: Snapshot, scopes: [RestoreScope]) async -> Bool {
        guard !busy, let api = requireAPI() else { return false }
        busy = true
        defer { busy = false }
        let bookID = bookID
        do {
            let (result, header) = try await api.call {
                let ok = try await $0.restoreSnapshot(
                    path: .init(bookId: bookID, snapshotId: snapshot.id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init(scopes: scopes))
                ).ok
                return (try ok.body.json, ok.headers.xChangeSet)
            }
            restored(result, header: header, kind: .version, titles: [:])
            refreshAfterWrite()
            return true
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            return false
        }
    }

    private func restored(_ r: Components.Schemas.RestoreResult, header: String?, kind: RestoreOutcome.Kind,
                          titles: [String: String]) {
        let changeSet = header ?? r.changeSetId
        outcome = RestoreOutcome(kind: kind, restored: r.restored, skipped: r.skipped, changeSet: changeSet,
                                 titles: titles)
        if r.restored > 0 { Haptics.success() }
        env.toasts.show(r.restored > 0 ? Copy.history.toast.restored(r.restored) : Copy.history.toast.nothing,
                        undo: undo(changeSet))
    }

    private static func titles(_ entries: [CompareEntry]) -> [String: String] {
        Dictionary(entries.map { (HistoryLogic.entryKey($0), HistoryLogic.entryTitle($0)) }) { first, _ in first }
    }

    // MARK: - 存一版、定稿

    /// 存一版；`final` 同时设为定稿（一个请求、一组改动，撤回它就回到上一份定稿）。成功时返回 true。
    @discardableResult
    func save(name: String, final: Bool) async -> Bool {
        guard !busy, let api = requireAPI() else { return false }
        busy = true
        defer { busy = false }
        let bookID = bookID
        do {
            let (snapshot, header) = try await api.call {
                let created = try await $0.createSnapshot(
                    path: .init(bookId: bookID),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init(name: name, final: final))
                ).created
                return (try created.body.json, created.headers.xChangeSet)
            }
            Haptics.success()
            if final {
                env.toasts.show(Copy.history.toast.savedFinal, undo: undo(header))
            } else {
                env.toasts.show(Copy.history.toast.saved(snapshot.name ?? name))
            }
            refreshAfterWrite()
            return true
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            return false
        }
    }

    /// 把一版设为定稿：服务端复制它成为新的定稿。自动的那几版没有名字，带上给它起的名字。撤回是把上一份定稿再设回来。
    func setFinal(_ snapshot: Snapshot, displayName: String, previous: Snapshot?) async {
        guard await makeFinal(snapshot.id, name: snapshot.name == nil ? displayName : nil) else { return }
        Haptics.success()
        var undo: (@MainActor () async -> Void)?
        if let previousID = previous?.id {
            undo = { [weak self] in
                guard let self else { return }
                if await self.makeFinal(previousID, name: nil) { self.env.toasts.dismiss() }
            }
        }
        env.toasts.show(Copy.history.toast.finalSet, undo: undo)
    }

    private func makeFinal(_ id: String, name: String?) async -> Bool {
        guard !busy, let api = requireAPI() else { return false }
        busy = true
        defer { busy = false }
        let bookID = bookID
        do {
            _ = try await api.call {
                try await $0.setFinalSnapshot(
                    path: .init(bookId: bookID, snapshotId: id),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: APIClient.idempotencyKey()),
                    body: .json(.init(name: name))
                ).created.body.json
            }
            refreshAfterWrite()
            return true
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            return false
        }
    }

    // MARK: -

    /// 提示里的「撤回」：恢复也是一组改动，照常撤回。
    private func undo(_ changeSet: String?) -> (@MainActor () async -> Void)? {
        ChangeSets.undoAction(changeSet, bookID: bookID, env: env) { [weak self] in await self?.afterWrite() }
    }

    private func requireAPI() -> APIClient? {
        guard let api = env.api else {
            env.toasts.show(ErrorText.text(for: APIError.network, offline: true))
            return nil
        }
        return api
    }

    private func afterWrite() async {
        if let refresh { await refresh() } else { await reload() }
    }

    /// 写成之后整本书重读，但不等它：面板马上收起、按钮马上能点、提示马上出来（网页在 onSuccess 里收起面板，
    /// invalidate 在后台重新取）。大的书重读一遍要好一会儿，等着它面板就一直转圈、关不上。
    private func refreshAfterWrite() {
        Task { await afterWrite() }
    }
}
