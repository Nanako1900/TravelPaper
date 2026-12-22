import Foundation

/// 从 App 外面打开的一个站点地址（通用链接、`onOpenURL`），照网页的路由（app/paths.ts）认出是哪一页。
/// 只认自己的站点：服务器的主机，或者 Associated Domains 里配的那个（`TPAssociatedDomain`）；别的主机一律不认，
/// 不会因为一个陌生的链接而打开什么。认不出的路径交给调用方（回到我的旅书并说找不到这一页）。
enum DeepLink: Equatable, Sendable {
    /// 我的旅书 `/`
    case home
    /// 开一本 `/new`
    case newBook
    /// 邀请的封面 `/join/:token`
    case join(token: String)
    /// 认领名字 `/join/:token/claim`（网页登录回来的地方）
    case claim(token: String)
    /// 连接 AI `/me/ai`
    case connectAI
    /// 一本书里的一页 `/b/:bookId/...`
    case book(id: String, page: BookPage)
    /// 只读分享页 `/s/:token`：App 不做（设计文档 §4），交给系统浏览器。
    case share(URL)

    /// 书里的哪一页（`/b/:bookId` 后面的部分）。
    enum BookPage: Equatable, Sendable {
        case today
        case itinerary
        case day(String)
        case route(String)
        case item(date: String, id: String)
        case itemByID(String)
        case bookings
        case activity
        case ledger
        case taxRefunds
        case history
        case inbox
        case reader
        case settings
        case album
        /// 自由页面 `/b/:bookId/book/pages`
        case bookPages
        /// 某一天的手记 `/b/:bookId/book/journal/:date`
        case journal(String)
        /// 只读链接的设置 `/b/:bookId/book/share`
        case shareSettings
    }

    /// 认一个地址。`hosts` 是自己的站点（小写，不带端口）；空的主机（相对路径）也认，方便调试。
    static func parse(_ url: URL, hosts: Set<String>) -> DeepLink? {
        if let host = url.host()?.lowercased(), !hosts.contains(host) { return nil }
        if let scheme = url.scheme?.lowercased(), scheme != "https" && scheme != "http" { return nil }
        let parts = url.path(percentEncoded: true).split(separator: "/", omittingEmptySubsequences: true)
            .map { String($0).removingPercentEncoding ?? String($0) }
        guard !parts.contains(where: \.isEmpty) else { return nil }
        switch parts.first {
        case nil: return .home
        case "new": return parts.count == 1 ? .newBook : nil
        case "join": return join(Array(parts.dropFirst()))
        case "me": return parts == ["me", "ai"] ? .connectAI : nil
        case "s": return parts.count == 2 ? .share(url) : nil
        case "b":
            guard parts.count >= 2, let page = bookPage(Array(parts.dropFirst(2))) else { return nil }
            return .book(id: parts[1], page: page)
        default: return nil
        }
    }

    private static func join(_ rest: [String]) -> DeepLink? {
        switch rest.count {
        case 1: return .join(token: rest[0])
        case 2 where rest[1] == "claim": return .claim(token: rest[0])
        default: return nil
        }
    }

    private static func bookPage(_ rest: [String]) -> BookPage? {
        switch rest.count {
        case 0: return .today
        case 1:
            let simple: [String: BookPage] = [
                "bookings": .bookings, "activity": .activity, "ledger": .ledger, "history": .history,
                "inbox": .inbox, "book": .reader, "settings": .settings, "album": .album, "days": .itinerary,
            ]
            return simple[rest[0]]
        default:
            return nestedPage(rest)
        }
    }

    private static func nestedPage(_ rest: [String]) -> BookPage? {
        switch (rest[0], rest.count) {
        case ("days", 2): return .day(rest[1])
        case ("days", 3) where rest[2] == "route": return .route(rest[1])
        case ("days", 4) where rest[2] == "items": return .item(date: rest[1], id: rest[3])
        case ("items", 2): return .itemByID(rest[1])
        case ("ledger", 2) where rest[1] == "tax-refunds": return .taxRefunds
        case ("book", 2) where rest[1] == "pages": return .bookPages
        case ("book", 2) where rest[1] == "share": return .shareSettings
        case ("book", 3) where rest[1] == "journal": return .journal(rest[2])
        // 旅书标签下别的地址，打开旅书标签。
        case ("book", _): return .reader
        default: return nil
        }
    }

    /// 带登录的人才能去的地方。邀请没登录也能看封面（认领那一步没登录时先回到封面，网页 ClaimPage）。
    var needsLogin: Bool {
        switch self {
        case .join, .claim, .share, .home: false
        default: true
        }
    }
}
