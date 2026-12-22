import Foundation
import Observation

/// 阅读页的数据（网页 ReaderPage 的 useReaderData）：概览、每一天、自由页面、每一天的手记，都读到了才成一本书；
/// 每一份都走 `Resource`，在 `CachePolicy` 的白名单里，所以读过一次之后离线也能从头看到尾。
/// 配图的描述不存手机（网页 policy.ts：附件只在内存里）：读不到的图不放，不算出错。
///
/// 各天、配图用行程的那一份（`ItineraryStore`），自由页面和手记用 `BookPagesStore`、`JournalStore` 的：在哪里改了这里都跟着变。
@MainActor
@Observable
final class ReaderStore {
    let bookID: String
    let overview: Resource<BookOverview>
    /// 全部自由页面（`GET /books/{id}/pages`），按 `sort`。
    var pages: Resource<PageList> { pageStore.list }

    @ObservationIgnored private let itinerary: ItineraryStore
    @ObservationIgnored private let pageStore: BookPagesStore
    @ObservationIgnored private let journalStore: JournalStore
    @ObservationIgnored private var loadedAt: Date?

    /// 这么久之内读全过就不再整本重读（网页 queryClient 的 staleTime）：一本 30 天的书是六十多个请求。
    static let staleAfter: TimeInterval = 30

    init(bookID: String, overview: Resource<BookOverview>, itinerary: ItineraryStore, pages: BookPagesStore,
         journal: JournalStore) {
        self.bookID = bookID
        self.overview = overview
        self.itinerary = itinerary
        pageStore = pages
        journalStore = journal
    }

    /// 某一天每个人的手记（`GET /books/{id}/journal/{date}`）。
    func journal(_ date: String) -> Resource<DayJournal> { journalStore.day(date) }

    private var dates: [String] { overview.value?.days.map(\.date) ?? [] }

    // MARK: - 读

    /// 读整本书。`force`：下拉刷新、改动之后；否则刚读全过就不重读。
    func load(force: Bool = false) async {
        if !force, let loadedAt, Date().timeIntervalSince(loadedAt) < Self.staleAfter, isComplete { return }
        // 概览是别的页面也在读的那一份：有了就先用着，每天的明细和它一起读。
        async let o: Void = overview.load()
        if overview.value == nil { await o }
        async let p: Void = pages.load()
        let first = dates
        await loadDays(first)
        _ = await (o, p)
        // 概览刚换成新的，日子可能多了几天。
        await loadDays(dates.filter { !first.contains($0) })
        await loadPhotos()
        loadedAt = isComplete && stale.isEmpty ? Date() : nil
    }

    private func loadDays(_ dates: [String]) async {
        await withTaskGroup(of: Void.self) { group in
            for date in dates {
                let day = itinerary.day(date), journal = journal(date)
                group.addTask { await day.load() }
                group.addTask { await journal.load() }
            }
        }
    }

    /// 还没有内容的几天（以前没读到的也算）。
    private var missingDates: [String] {
        dates.filter { itinerary.day($0).value == nil || journal($0).value == nil }
    }

    private func loadPhotos() async {
        guard let overview = overview.value else { return }
        let missing = ReaderBook.photoIDs(overview: overview, days: dates.compactMap { itinerary.day($0).value })
            .map(itinerary.attachment).filter { $0.value == nil }
        await ItineraryStore.loadAll(missing)
    }

    /// 撤回、恢复了一组改动之后（`BookStore.refreshAfterChange`）：各天、页面、手记由各自的那一份重读，这里补它们没有的：
    /// 日期改了又撤回时多出来的几天，和新的配图。
    func reload() async {
        guard loadedAt != nil else { return }
        await loadDays(missingDates)
        await loadPhotos()
    }

    /// 重试没读到的那几份。
    func retry() async {
        if overview.error != nil { await overview.load() }
        let pages = pages.value == nil || pages.error != nil ? pages : nil
        async let p: Void? = pages?.load()
        await loadDays(dates.filter {
            let day = itinerary.day($0), journal = journal($0)
            return day.value == nil || day.error != nil || journal.value == nil || journal.error != nil
        })
        _ = await p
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
