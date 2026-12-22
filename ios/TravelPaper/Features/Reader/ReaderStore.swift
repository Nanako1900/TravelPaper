import Foundation
import Observation

/// 阅读页的数据（网页 ReaderPage 的 useReaderData）：概览、每一天、自由页面、每一天的手记，都读到了才成一本书；
/// 每一份都走 `Resource`，在 `CachePolicy` 的白名单里，所以读过一次之后离线也能从头看到尾。
/// 配图的描述不存手机（网页 policy.ts：附件只在内存里）：读不到的图不放，不算出错。
///
/// 各天、配图用行程的那一份（`ItineraryStore`），改了行程这里跟着变。
@MainActor
@Observable
final class ReaderStore {
    let bookID: String
    let overview: Resource<BookOverview>
    /// 全部自由页面（`GET /books/{id}/pages`），按 `sort`。
    let pages: Resource<PageList>

    @ObservationIgnored private let itinerary: ItineraryStore
    @ObservationIgnored private var journals: [String: Resource<DayJournal>] = [:]
    @ObservationIgnored private let api: APIClient?
    @ObservationIgnored private let cache: LocalCache
    @ObservationIgnored private var loadedAt: Date?

    /// 这么久之内读全过就不再整本重读（网页 queryClient 的 staleTime）：一本 30 天的书是六十多个请求。
    static let staleAfter: TimeInterval = 30

    init(bookID: String, env: AppEnvironment, overview: Resource<BookOverview>, itinerary: ItineraryStore) {
        self.bookID = bookID
        self.overview = overview
        self.itinerary = itinerary
        let api = env.api
        self.api = api
        cache = env.cache
        pages = Resource(key: .pages(bookID), cache: env.cache) { () async throws(APIError) -> PageList in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.listPages(path: .init(bookId: bookID)).ok.body.json }
        }
    }

    /// 某一天每个人的手记（`GET /books/{id}/journal/{date}`）。同一天只建一个。
    func journal(_ date: String) -> Resource<DayJournal> {
        if let r = journals[date] { return r }
        let api = api, bookID = bookID
        let r = Resource(key: .journal(bookID, date), cache: cache) { () async throws(APIError) -> DayJournal in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.listJournals(path: .init(bookId: bookID, date: date)).ok.body.json }
        }
        journals[date] = r
        return r
    }

    private var dates: [String] { overview.value?.days.map(\.date) ?? [] }

    // MARK: - 读

    /// 读整本书。`force`：下拉刷新、改动之后；否则刚读全过就不重读。
    func load(force: Bool = false) async {
        if !force, let loadedAt, Date().timeIntervalSince(loadedAt) < Self.staleAfter, isComplete { return }
        // 概览是别的页面也在读的那一份：有了就先用着，每天的明细和它一起读。
        async let o: Void = overview.load()
        if overview.value == nil { await o }
        async let p: Void = pages.load()
        await loadDays()
        _ = await (o, p)
        // 概览刚换成新的，日子可能多了几天。
        await loadDays(onlyMissing: true)
        await loadPhotos()
        loadedAt = isComplete && stale.isEmpty ? Date() : nil
    }

    private func loadDays(onlyMissing: Bool = false) async {
        await withTaskGroup(of: Void.self) { group in
            for date in dates {
                let day = itinerary.day(date), journal = journal(date)
                if !onlyMissing || (day.value == nil && day.error == nil) { group.addTask { await day.load() } }
                if !onlyMissing || (journal.value == nil && journal.error == nil) { group.addTask { await journal.load() } }
            }
        }
    }

    private func loadPhotos() async {
        guard let overview = overview.value else { return }
        let missing = ReaderBook.photoIDs(overview: overview, days: dates.compactMap { itinerary.day($0).value })
            .map(itinerary.attachment).filter { $0.value == nil }
        await ItineraryStore.loadAll(missing)
    }

    /// 撤回、恢复了一组改动之后（`BookStore.refreshAfterChange`）：读过的页面和手记重新读，各天由行程那边重读。
    func reload() async {
        async let p: Void = pages.value == nil ? () : pages.load()
        await withTaskGroup(of: Void.self) { group in
            for r in journals.values where r.value != nil { group.addTask { await r.load() } }
        }
        await p
        await loadPhotos()
    }

    /// 重试没读到的那几份。
    func retry() async {
        if overview.error != nil { await overview.load() }
        await withTaskGroup(of: Void.self) { group in
            if pages.error != nil || pages.value == nil { group.addTask { await self.pages.load() } }
            for date in dates {
                let day = itinerary.day(date), journal = journal(date)
                if day.error != nil { group.addTask { await day.load() } }
                if journal.error != nil { group.addTask { await journal.load() } }
            }
        }
        await loadDays(onlyMissing: true)
        await loadPhotos()
    }

    // MARK: - 显示

    private var isComplete: Bool {
        overview.value != nil && pages.value != nil
            && dates.allSatisfy { itinerary.day($0).value != nil && journal($0).value != nil }
    }

    /// 缺哪一份、为什么。读到过的（有旧内容的）不算。
    var error: APIError? {
        if overview.value == nil { return overview.error }
        if pages.value == nil, let e = pages.error { return e }
        for date in dates {
            let day = itinerary.day(date), journal = journal(date)
            if day.value == nil, let e = day.error { return e }
            if journal.value == nil, let e = journal.error { return e }
        }
        return nil
    }

    /// 都读到了才有。
    var book: ReaderBook? {
        guard isComplete, let overview = overview.value, let pages = pages.value else { return nil }
        let days = Dictionary(dates.compactMap { d in itinerary.day(d).value.map { (d, $0) } }) { $1 }
        let journals = Dictionary(dates.compactMap { d in journal(d).value.map { (d, $0) } }) { $1 }
        let ids = ReaderBook.photoIDs(overview: overview, days: Array(days.values))
        let photos = Dictionary(ids.compactMap { id in itinerary.attachment(id).value.map { (id, $0) } }) { $1 }
        return ReaderBook(overview: overview, days: days, pages: pages.items, journals: journals, photos: photos)
    }

    /// 正在显示旧内容的那几份（页顶说最早的一份是哪一刻的）。
    var stale: [any StaleSource] {
        let all: [any StaleSource] = [overview, pages] + dates.flatMap { [itinerary.day($0), journal($0)] as [any StaleSource] }
        return all.filter { $0.savedAt != nil }
    }
}
