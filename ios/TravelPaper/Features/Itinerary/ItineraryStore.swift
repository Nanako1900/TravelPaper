import Foundation
import Observation

/// 行程和日程详情读的东西，以及定下、改选、撤回备选（网页 api/days.ts、completeness.ts、bookings.ts、
/// album.ts、attachments.ts、candidates.ts）。一本书一个，挂在 `BookStore.itinerary` 上，
/// 行程标签的第一页和推入的详情共用（今天页的链接推进来的详情也用它）。
@MainActor
@Observable
final class ItineraryStore {
    let bookID: String
    /// 和 `BookStore.bookings.list` 是同一个。
    let bookings: Resource<BookingList>
    /// 图册的计数（「这一天的照片 6 张」），存在手机上，离线也能显示。
    let album: Resource<AlbumSummary>

    /// 正在定下（备选的标识）或撤回（"withdraw"）的项：项的标识 → 在做什么。
    private(set) var pending: [String: String] = [:]
    /// 版本冲突后这一项上面的一句话（「小禾刚改过这一项…」）：项的标识 → 话。
    private(set) var notices: [String: String] = [:]

    @ObservationIgnored private var days: [String: Resource<DayDetail>] = [:]
    @ObservationIgnored private var gaps: [String: Resource<BookCompleteness>] = [:]
    @ObservationIgnored private var attachments: [String: Resource<Attachment>] = [:]
    @ObservationIgnored private let api: APIClient?
    @ObservationIgnored private let cache: LocalCache
    @ObservationIgnored private let vouchers: Vouchers

    static let withdraw = "withdraw"

    init(bookID: String, env: AppEnvironment, bookings: Resource<BookingList>? = nil) {
        self.bookID = bookID
        let api = env.api
        self.api = api
        cache = env.cache
        vouchers = env.vouchers
        self.bookings = bookings ?? BookingsStore.listResource(bookID: bookID, env: env)
        album = Resource(key: .albumSummary(bookID), cache: env.cache) { () async throws(APIError) -> AlbumSummary in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getAlbum(path: .init(bookId: bookID)).ok.body.json }
        }
    }

    /// 某一天（`GET /books/{id}/days/{date}`），存在手机上：看过的一天离线也能打开。同一天只建一个。
    func day(_ date: String) -> Resource<DayDetail> {
        if let r = days[date] { return r }
        let api = api, bookID = bookID
        let r = Resource(key: .day(bookID, date), cache: cache) { () async throws(APIError) -> DayDetail in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getDay(path: .init(bookId: bookID, date: date)).ok.body.json }
        }
        days[date] = r
        return r
    }

    /// 读过的每一天重新读（附件、配图的写入之后：它们的 `attachment_ids`、`photo_ids` 变了）。
    func reloadLoadedDays() async {
        let loaded = days.values.filter { $0.value != nil }
        await withTaskGroup(of: Void.self) { group in
            for day in loaded { group.addTask { await day.load() } }
        }
    }

    /// 读过的每一天和它们的缺口重新读（撤回、恢复一组改动之后：改的可能是任何一天）。
    func reloadLoaded() async {
        let loaded = days.values.filter { $0.value != nil }
        let loadedGaps = gaps.values.filter { $0.value != nil }
        await withTaskGroup(of: Void.self) { group in
            for r in loaded { group.addTask { await r.load() } }
            for r in loadedGaps { group.addTask { await r.load() } }
        }
    }

    /// 这一天还缺什么（`GET /books/{id}/completeness?date=`）。只是提示：不存在手机上，离线时不显示。
    func completeness(_ date: String) -> Resource<BookCompleteness> {
        if let r = gaps[date] { return r }
        let api = api, bookID = bookID
        let r = Resource(key: .completeness(bookID, date), cache: cache) { () async throws(APIError) -> BookCompleteness in
            guard let api else { throw APIError.network }
            return try await api.call {
                try await $0.getCompleteness(path: .init(bookId: bookID), query: .init(date: date)).ok.body.json
            }
        }
        gaps[date] = r
        return r
    }

    /// 这一天的缺口（网页 useDayCompleteness 的 select）。
    func issues(_ date: String) -> [GapIssue] {
        completeness(date).value?.days.first { $0.date == date }?.issues.map(GapIssue.init) ?? []
    }

    /// 一个附件（配图、凭证）的信息；图片地址在 `urls` 里。附件不进离线缓存（网页 policy.ts），
    /// 存在手机上的凭证的信息另由 `Vouchers` 给，离线也能显示。
    func attachment(_ id: String) -> Resource<Attachment> {
        if let r = attachments[id] { return r }
        let api = api, bookID = bookID, vouchers = vouchers, cache = cache
        let r = Resource(key: .attachment(bookID, id), cache: cache, local: {
            vouchers.meta(owner: cache.owner, id: id)
        }) { () async throws(APIError) -> Attachment in
            guard let api else { throw APIError.network }
            return try await api.call {
                try await $0.getAttachment(path: .init(bookId: bookID, attachmentId: id)).ok.body.json
            }
        }
        attachments[id] = r
        return r
    }

    /// 只知道项的标识时（「还没定下选哪个」的提醒）：读这一项，看它在哪一天。
    func item(_ id: String) async throws(APIError) -> Item {
        guard let api else { throw APIError.network }
        let bookID = bookID
        return try await api.call { try await $0.getItem(path: .init(bookId: bookID, itemId: id)).ok.body.json }
    }

    /// 几个附件一起读（配图、凭证），都读完再返回。
    static func loadAll(_ resources: [Resource<Attachment>]) async {
        let tasks = resources.map { r in Task { await r.load() } }
        for task in tasks { await task.value }
    }

    // MARK: - 定下、改选、撤回

    /// 定下（或改选）一个备选；`candidate` 为 nil 是撤回决定（网页 useChoice + ItemCandidates 的 send）。
    /// 先在这一天里画出来，服务端不同意就放回原来的；带上看到的版本（If-Match）；成功后「已定下：… · 撤回」；
    /// 版本冲突时换上服务端现在的这一项，并说是谁刚改过；其他错误一句中文。之后书的概览、预订和缺口重新读。
    @discardableResult
    func choose(_ item: Item, _ candidate: Candidate?, env: AppEnvironment, overview: Resource<BookOverview>) async -> Bool {
        guard pending[item.id] == nil, let api else { return false }
        notices[item.id] = nil
        pending[item.id] = candidate?.id ?? Self.withdraw
        defer { pending[item.id] = nil }
        let day = day(item.date)
        let before = day.value
        var ok = false
        day.update { $0 = ItineraryLogic.replacing(ItineraryLogic.optimisticChoice(item, candidate), in: $0) }
        do {
            let (saved, changeSetID) = try await send(item, candidate, api: api)
            if let current = day.value { day.set(ItineraryLogic.replacing(saved, in: current)) }
            Haptics.success()
            ok = true
            var undo: (@MainActor () async -> Void)?
            if let changeSetID {
                undo = { [weak self] in await self?.undo(changeSetID, date: item.date, env: env, overview: overview) }
            }
            env.toasts.show(candidate.map { Copy.candidates.done($0.name) } ?? Copy.candidates.withdrawn, undo: undo)
        } catch {
            if let before { day.set(before) }
            if error.isConflict, let current = error.current(as: Item.self), current.id == item.id {
                if let value = day.value { day.set(ItineraryLogic.replacing(current, in: value)) }
                notices[item.id] = Copy.candidates.conflict(name(current.updatedByMemberId, overview: overview))
            } else {
                env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            }
        }
        await refreshAfterWrite(date: item.date, overview: overview)
        return ok
    }

    private func send(_ item: Item, _ candidate: Candidate?, api: APIClient) async throws(APIError) -> (Item, String?) {
        let path = Operations.ChooseCandidate.Input.Path(bookId: bookID, itemId: item.id)
        let ifMatch = APIClient.ifMatch(item.version)
        if let candidate {
            return try await api.call {
                let ok = try await $0.chooseCandidate(
                    path: path,
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch),
                    body: .json(.init(candidateId: candidate.id))
                ).ok
                return (try ok.body.json, ok.headers.xChangeSet)
            }
        }
        return try await api.call {
            let ok = try await $0.cancelChoice(
                path: .init(bookId: path.bookId, itemId: path.itemId),
                headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch)
            ).ok
            return (try ok.body.json, ok.headers.xChangeSet)
        }
    }

    /// 谁刚改过：我写「你」，同行人写名字，不认识的写「有人」。
    private func name(_ id: String, overview: Resource<BookOverview>) -> String {
        guard let value = overview.value else { return Copy.candidates.someone }
        if id == value.book.me { return Copy.common.you }
        return value.members.first { $0.id == id }?.name ?? Copy.candidates.someone
    }

    private func undo(_ changeSetID: String, date: String, env: AppEnvironment, overview: Resource<BookOverview>) async {
        guard let api else { return }
        do {
            env.toasts.show(try await ChangeSets.revert(changeSetID, bookID: bookID, api: api))
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
        await day(date).load()
        await refreshAfterWrite(date: date, overview: overview)
    }

    /// 预订、缺口、提醒和书的概览都跟着一次选择变（网页 onSettled）。
    private func refreshAfterWrite(date: String, overview: Resource<BookOverview>) async {
        async let o: Void = overview.load()
        async let b: Void = bookings.load()
        async let g: Void = completeness(date).load()
        _ = await (o, b, g)
    }
}
