import Foundation

/// 缓存的键，和网页 React Query 的查询键同一种结构：`["book", id, "day", "2026-12-10"]`。
struct CacheKey: Hashable, Sendable, ExpressibleByArrayLiteral, CustomStringConvertible {
    let parts: [String]

    init(_ parts: [String]) { self.parts = parts }
    init(arrayLiteral elements: String...) { parts = elements }

    var id: String { parts.joined(separator: "\u{1F}") }
    var description: String { parts.joined(separator: "/") }

    static let me: CacheKey = ["me"]
    static let attention: CacheKey = ["me", "attention"]
    static let books: CacheKey = ["books"]
    static func book(_ id: String) -> CacheKey { ["book", id] }
    static func book(_ id: String, _ part: String, _ rest: String...) -> CacheKey { CacheKey(["book", id, part] + rest) }

    // 和网页 api/keys.ts 同名的键。
    static func day(_ book: String, _ date: String) -> CacheKey { .book(book, "day", date) }
    static func bookings(_ book: String) -> CacheKey { .book(book, "bookings") }
    static func invite(_ book: String) -> CacheKey { .book(book, "invite") }
    static func balances(_ book: String) -> CacheKey { .book(book, "ledger", "balances") }
    static func settlement(_ book: String) -> CacheKey { .book(book, "ledger", "settlement") }
    static func taxRefunds(_ book: String) -> CacheKey { .book(book, "ledger", "tax-refunds") }
    static func rates(_ book: String) -> CacheKey { .book(book, "ledger", "rates") }
    static func budget(_ book: String) -> CacheKey { .book(book, "ledger", "budget") }
    /// 全部同行人，包括已经离开的（网页 keys.members）。
    static func members(_ book: String) -> CacheKey { .book(book, "members") }
    /// 不带筛选的全部明细（网页 keys.expenses(bookId, {})）。
    static func expenses(_ book: String) -> CacheKey { .book(book, "ledger", "expenses", "{}") }
    /// 明细按筛选分页读（网页 [...keys.expenses(bookId, query), 'pages']）。`query` 是 `LedgerFilters.keyPart`。
    static func expensePages(_ book: String, _ query: String) -> CacheKey { .book(book, "ledger", "expenses", query, "pages") }
    static func attachment(_ book: String, _ id: String) -> CacheKey { .book(book, "attachments", "one", id) }
    /// 我的待整理（网页 keys.inbox）：只有我看得到，不存。
    static func inbox(_ book: String) -> CacheKey { .book(book, "attachments", "inbox") }
    /// 这一天还缺什么（只是提示，不存）。
    static func completeness(_ book: String, _ date: String) -> CacheKey { .book(book, "completeness", date) }
    static func albumSummary(_ book: String) -> CacheKey { .book(book, "album", "summary") }
    /// 图册的照片，按筛选（网页 keys.albumPhotos(bookId, filter)）。`filter` 是 `AlbumFilter.keyPart`。
    static func albumPhotos(_ book: String, _ filter: String) -> CacheKey { .book(book, "album", "photos", filter) }
    /// 我没传完的、我删掉的（网页 keys.albumMine）：不存。
    static func albumMine(_ book: String, _ state: String) -> CacheKey { .book(book, "album", "mine", state) }
    /// 动态：改动组的第一页、等确认的组（网页 keys.changeFeed、keys.heldChanges），存手机。
    static func changeFeed(_ book: String) -> CacheKey { .book(book, "changes", "feed") }
    static func heldChanges(_ book: String) -> CacheKey { .book(book, "changes", "held") }
    /// 回收站（网页 keys.trash）：不存。
    static func trash(_ book: String) -> CacheKey { .book(book, "trash") }
    /// 历史的各版（网页 keys.snapshots），存手机。
    static func snapshots(_ book: String) -> CacheKey { .book(book, "snapshots") }
    /// 一次对比（网页 keys.compare(bookId, params)）：不存。`params` 是 `CompareParams.keyPart`。
    static func compare(_ book: String, _ params: String) -> CacheKey { .book(book, "compare", params) }
    /// 自由页面、某一天的手记（网页 keys.pages、keys.journal），存手机。
    static func pages(_ book: String) -> CacheKey { .book(book, "pages") }
    static func journal(_ book: String, _ date: String) -> CacheKey { .book(book, "journal", date) }
    /// 只读链接的设置（网页 keys.share）：里面有链接本身，不存。
    static func share(_ book: String) -> CacheKey { .book(book, "share") }
}

/// 哪些答案存到手机上：白名单，逐条照抄网页 app/localCache/policy.ts 的 `shouldPersistKey`。
/// 不在这里的（只读分享页、全部附件与待整理、图片字节、未传完的照片、邀请和分享链接、AI 连接、回收站、对比）
/// 只在内存里。
enum CachePolicy {
    static let bookParts: Set<String> = ["day", "bookings", "members", "ledger", "pages", "journal", "snapshots"]

    static func shouldPersist(_ key: CacheKey) -> Bool {
        let p = key.parts
        guard let head = p.first else { return false }
        let second = p.count > 1 ? p[1] : nil
        let part = p.count > 2 ? p[2] : nil
        let sub = p.count > 3 ? p[3] : nil
        switch head {
        case "me":
            return p.count == 1 || (second == "attention" && p.count == 2)
        case "books":
            return p.count == 1
        case "book":
            guard second != nil else { return false }
            if p.count == 2 { return true }
            if part == "changes" { return sub == "feed" || sub == "held" }
            if part == "album" { return sub == "summary" || sub == "photos" }
            return part.map(bookParts.contains) ?? false
        default:
            return false
        }
    }
}
