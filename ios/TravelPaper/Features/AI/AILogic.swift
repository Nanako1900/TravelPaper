import Foundation

typealias AIConnection = Components.Schemas.AIConnection
typealias AIConnectionPatch = Components.Schemas.AIConnectionPatch
typealias AIConnectionList = Components.Schemas.AIConnectionList

/// 连接 AI 页上不碰网络的部分，逐条对照网页：api/ai.ts 的 mcpAddress、pages/connect-ai/describe.ts、
/// ScopeSheet 的提交、useConnectionActions 的 previousOf、features/ai/aiReach.ts。测试在 `SettingsAITests`。
///
/// 连接本身在 AI 客户端里经 Nanako 登录和授权页建立（产品设计 §9.2），站点和 App 都不发令牌、不显示密钥；
/// 这里只列出、改范围、开关「改动先等我确认」、断开。这些只有本人能做（§9.5），没有给 AI 的路。
enum AILogic {
    /// MCP 地址：站点的源加 `/mcp`（网页 `mcpAddress(origin)`）。App 的源就是它连的服务器。
    static func mcpAddress(server: URL?) -> String {
        guard let server, let scheme = server.scheme, let host = server.host() else { return "/mcp" }
        let port = server.port.map { ":\($0)" } ?? ""
        return "\(scheme)://\(host)\(port)/mcp"
    }

    /// 「能碰：示例之旅、周末小旅行」，一本都没选时说它什么都碰不到（describe.ts booksLine）。
    static func booksLine(_ bookIDs: [String], titles: [String: String]) -> String {
        let t = Copy.ai.card.self
        if bookIDs.isEmpty { return t.noBooks }
        let names = bookIDs.map { titles[$0] ?? t.unknownBook }
        return t.books(names.joined(separator: t.bookSeparator))
    }

    /// 只读还是可以改（卡片上的标签）。
    static func accessText(_ access: AIConnection.AccessPayload) -> String {
        switch access {
        case .write: Copy.ai.card.write
        case .read: Copy.ai.card.read
        case .unknownValue: Copy.ios.unknown.value
        }
    }

    /// 冲突时「对方的版本」那一句：「只读 · 能碰：示例之旅」。
    static func theirs(_ conn: AIConnection, titles: [String: String]) -> String {
        "\(accessText(conn.access)) · \(booksLine(conn.bookIds, titles: titles))"
    }

    /// 改范围面板保存时发的补丁：只读时永远不会带着「能替我开新书」（开书是写入）。
    /// 书的次序照原来的，新勾上的排在后面；列表里没显示的（还在加载）也留着，不会悄悄丢掉。
    static func scopePatch(bookIDs: [String], access: AIConnection.AccessPayload, canCreate: Bool) -> AIConnectionPatch {
        AIConnectionPatch(bookIds: bookIDs, access: AIConnectionPatch.AccessPayload(rawValue: access.rawValue),
                          canCreateBooks: access == .write && canCreate)
    }

    /// 勾上或取消一本书（保持次序）。
    static func toggled(_ ids: [String], _ id: String) -> [String] {
        ids.contains(id) ? ids.filter { $0 != id } : ids + [id]
    }

    /// 撤回时放回去的：这条连接在补丁碰到的那几项上原来的值（useConnectionActions previousOf）。
    static func previous(of conn: AIConnection, patch: AIConnectionPatch) -> AIConnectionPatch {
        AIConnectionPatch(
            bookIds: patch.bookIds == nil ? nil : conn.bookIds,
            access: patch.access == nil ? nil : AIConnectionPatch.AccessPayload(rawValue: conn.access.rawValue),
            canCreateBooks: patch.canCreateBooks == nil ? nil : conn.canCreateBooks,
            holdChanges: patch.holdChanges == nil ? nil : conn.holdChanges)
    }

    /// 「改动先等我确认」下面那一句：只读的用不上，开着、关着各一句。
    static func holdHint(_ conn: AIConnection) -> String {
        let t = Copy.ai.card.self
        if conn.access == .read { return t.holdReadOnly }
        return conn.holdChanges ? t.holdOn : t.holdOff
    }

    /// 「连接于 11/30 09:00 · 还没用过」，按看的人自己的时区（这一页不属于哪本书）。
    static func whenLine(_ conn: AIConnection, timeZone: String) -> String {
        let t = Copy.ai.card.self
        let used = conn.lastUsedAt.map { t.lastUsed(DateText.timestamp($0, timeZone: timeZone)) } ?? t.neverUsed
        return "\(t.connectedAt(DateText.timestamp(conn.createdAt, timeZone: timeZone))) · \(used)"
    }

    /// 我的 AI 和这本书的关系（aiReach.ts）：没连、连了但碰不到这本、能改这本。
    enum Reach: Equatable {
        case none
        case notThisBook
        case ready(client: String)
    }

    static func reach(_ connections: [AIConnection], bookID: String) -> Reach {
        if connections.isEmpty { return .none }
        if let writer = connections.first(where: { $0.access == .write && $0.bookIds.contains(bookID) }) {
            return .ready(client: writer.clientName)
        }
        return .notThisBook
    }

    /// 「开好之后」那一行的话和链接文字（ConnectAiLine）。
    static func reachLine(_ reach: Reach) -> (text: String, link: String) {
        let t = Copy.ai.reach.self
        switch reach {
        case .none: return (t.none, t.connect)
        case .notThisBook: return (t.notThisBook, t.addBook)
        case .ready(let client): return (t.ready(client), t.manage)
        }
    }

    /// GET /books 也列 7 天内删掉的书（带 `deleted_at`）：范围面板只列还在的。
    static func scopeBooks(_ books: [BookListEntry]) -> [BookListEntry] { books.filter { $0.deletedAt == nil } }
}
