import Foundation

typealias PageList = Components.Schemas.PageList
typealias DayJournal = Components.Schemas.DayJournal

/// 阅读页要的整本书（网页 api/book.types.ts 的 ReaderBook，由 features/book/fromApp.ts 从书内的接口拼出来）：
/// 概览、每一天、自由页面、每一天的手记。同行人什么都看得到，所以没有「没有公开」的内容；花费和退税只在公开的
/// 只读页上有（书内的阅读页从来没有这一节），App 用浏览器打开那一页，这里不带。
struct ReaderBook: Equatable, Sendable {
    struct Person: Equatable, Sendable, Identifiable {
        let id: String
        let name: String
        let color: Int
    }

    struct Photo: Equatable, Hashable, Sendable {
        let path: String
        let origin: PhotoCredit.Origin
        let sourceName: String
        let sourceURL: URL?
    }

    struct Entry: Equatable, Sendable {
        let memberID: String
        let body: String
    }

    struct Page: Equatable, Sendable, Identifiable {
        let id: String
        let title: String
        let body: String
        let pinnedDate: String?
    }

    struct Day: Equatable, Sendable, Identifiable {
        let date: String
        var city: String?
        var title: String?
        var stayTitle: String?
        var photo: Photo?
        var items: [Item] = []
        var legs: [Leg] = []
        var journals: [Entry] = []
        var id: String { date }
    }

    let title: String
    let startDate: String
    let endDate: String
    let members: [Person]
    let coverPhoto: Photo?
    let days: [Day]
    let pages: [Page]
    /// 每一项的配图：项的标识 → 图。读不到的不在里面。
    let itemPhotos: [String: Photo]
}

extension ReaderBook {
    /// 阅读页会用到的全部配图：封面、每一天的、每一项的主图。
    static func photoIDs(overview: BookOverview, days: [DayDetail]) -> [String] {
        var seen = Set<String>()
        let all = [overview.book.coverPhotoId] + overview.days.map(\.photoId) + days.flatMap { $0.items.map(\.coverPhotoId) }
        return all.compactMap { $0 }.filter { !$0.isEmpty && seen.insert($0).inserted }
    }

    static func photo(_ attachment: Attachment?) -> Photo? {
        guard let attachment, let source = attachment.photo else { return nil }
        return Photo(path: attachment.urls.content, origin: PhotoCredit.Origin(rawValue: source.origin.rawValue) ?? .external,
                     sourceName: source.sourceName, sourceURL: Maps.safeHTTPURL(source.sourceUrl))
    }

    /// 同行人只算在书里的，按次序；每一天照概览的次序，还没有明细的一天是空的；缺的图就不放。
    init(overview: BookOverview, days: [String: DayDetail], pages: [Components.Schemas.Page],
         journals: [String: DayJournal], photos: [String: Attachment]) {
        func photo(_ id: String?) -> Photo? { id.flatMap { Self.photo(photos[$0]) } }
        let book = overview.book
        title = book.title
        startDate = book.startDate
        endDate = book.endDate
        members = overview.members.filter { $0.status == .active }.sorted { $0.order < $1.order }
            .map { Person(id: $0.id, name: $0.name, color: $0.color) }
        coverPhoto = photo(book.coverPhotoId)
        self.days = overview.days.map { s in
            Day(date: s.date, city: s.city, title: s.title, stayTitle: s.stayTitle, photo: photo(s.photoId),
                items: days[s.date]?.items ?? [], legs: days[s.date]?.legs ?? [],
                journals: journals[s.date]?.entries.map { Entry(memberID: $0.memberId, body: $0.bodyMd) } ?? [])
        }
        self.pages = pages.map { Page(id: $0.id, title: $0.title, body: $0.bodyMd, pinnedDate: $0.pinnedDate) }
        var itemPhotos: [String: Photo] = [:]
        for item in days.values.flatMap(\.items) { itemPhotos[item.id] = photo(item.coverPhotoId) }
        self.itemPhotos = itemPhotos
    }
}
