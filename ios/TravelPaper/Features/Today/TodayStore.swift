import Foundation
import Observation

/// 今天页读的东西。书的概览在 `BookStore`；预订清单和它的写入（认领、标为已订）在 `BookStore.bookings`。
/// 对照网页 pages/today/*（useAttention、useBookings、useDay、useInvite、useBalances、useSettlement、
/// useTaxRefunds、useAttachment）。
@MainActor
@Observable
final class TodayStore {
    let bookID: String
    /// 和我有关的提醒，所有书的（`GET /me/attention`，每一页都取）。页面只看这本书的。
    let attention: Resource<AttentionList>
    /// 和 `BookStore.bookings.list` 是同一个。
    let bookings: Resource<BookingList>
    let balances: Resource<BalanceSummary>
    let settlement: Resource<Settlement>
    /// 全部明细：只在服务端说「已结清」时读，用来确认真的结清了（useSettled）。
    let expenses: Resource<ExpenseList>
    let taxRefunds: Resource<TaxRefundOverview>
    let invite: Resource<InviteState>

    /// 在今天页上刚操作过的预订：不再「轮到你」也留在原位（网页 MyBookings 的 touched，只算这一页上的写入）。
    private(set) var touched: Set<String> = []

    @ObservationIgnored private var days: [String: Resource<DayDetail>] = [:]
    @ObservationIgnored private var attachments: [String: Resource<Attachment>] = [:]
    @ObservationIgnored private let api: APIClient?
    @ObservationIgnored private let cache: LocalCache
    /// 行程的数据（`BookStore.itinerary`）：某一天用它的，行程里定下备选之后今天页看到的是同一份。
    @ObservationIgnored private let itinerary: ItineraryStore?

    init(bookID: String, env: AppEnvironment, bookings: Resource<BookingList>? = nil, itinerary: ItineraryStore? = nil) {
        self.bookID = bookID
        self.itinerary = itinerary
        let api = env.api
        self.api = api
        cache = env.cache
        attention = Resource(key: .attention, cache: env.cache) { () async throws(APIError) -> AttentionList in
            guard let api else { throw APIError.network }
            let items: [Attention] = try await Self.allPages { cursor throws(APIError) in
                let page = try await api.call { try await $0.listAttention(query: .init(cursor: cursor, limit: 100)).ok.body.json }
                return (page.items, page.nextCursor)
            }
            return AttentionList(items: items, nextCursor: nil)
        }
        self.bookings = bookings ?? BookingsStore.listResource(bookID: bookID, env: env)
        balances = Resource(key: .balances(bookID), cache: env.cache) { () async throws(APIError) -> BalanceSummary in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.listBalances(path: .init(bookId: bookID)).ok.body.json }
        }
        settlement = Resource(key: .settlement(bookID), cache: env.cache) { () async throws(APIError) -> Settlement in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getSettlement(path: .init(bookId: bookID)).ok.body.json }
        }
        expenses = Resource(key: .expenses(bookID), cache: env.cache) { () async throws(APIError) -> ExpenseList in
            guard let api else { throw APIError.network }
            let items: [Expense] = try await Self.allPages { cursor throws(APIError) in
                let page = try await api.call {
                    try await $0.listExpenses(path: .init(bookId: bookID), query: .init(cursor: cursor, limit: 100)).ok.body.json
                }
                return (page.items, page.nextCursor)
            }
            return ExpenseList(items: items, nextCursor: nil)
        }
        taxRefunds = Resource(key: .taxRefunds(bookID), cache: env.cache) { () async throws(APIError) -> TaxRefundOverview in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.listTaxRefunds(path: .init(bookId: bookID)).ok.body.json }
        }
        invite = Resource(key: .invite(bookID), cache: env.cache) { () async throws(APIError) -> InviteState in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getInvite(path: .init(bookId: bookID)).ok.body.json }
        }
    }

    /// 某一天的详情（`GET /books/{id}/days/{date}`）。同一天只建一个，和行程共用（ARCHITECTURE「同一个接口只建一个」）。
    func day(_ date: String) -> Resource<DayDetail> {
        if let itinerary { return itinerary.day(date) }
        if let r = days[date] { return r }
        let api = api, bookID = bookID
        let r = Resource(key: .day(bookID, date), cache: cache) { () async throws(APIError) -> DayDetail in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getDay(path: .init(bookId: bookID, date: date)).ok.body.json }
        }
        days[date] = r
        return r
    }

    /// 一个附件（封面图）的信息，图片地址在 `urls` 里。
    func attachment(_ id: String) -> Resource<Attachment> {
        if let r = attachments[id] { return r }
        let api = api, bookID = bookID
        let r = Resource(key: .attachment(bookID, id), cache: cache) { () async throws(APIError) -> Attachment in
            guard let api else { throw APIError.network }
            return try await api.call {
                try await $0.getAttachment(path: .init(bookId: bookID, attachmentId: id)).ok.body.json
            }
        }
        attachments[id] = r
        return r
    }

    /// 真的结清了吗（features/ledger/useSettled.ts）：服务端说结清了，并且没有一笔共同的花费还没算进去
    /// （没有汇率也没有实际扣款）。明细还没读到时算没结清。
    var settled: Bool {
        guard balances.value?.settled == true, let all = expenses.value else { return false }
        return !all.items.contains { $0.split.mode != .personal && $0.effective == nil }
    }

    /// 邀请链接：开着并且有地址时是完整的地址；关了是 nil。
    nonisolated static func inviteURL(_ state: InviteState, server: URL?) -> URL? {
        guard case .case1(let open) = state, open.enabled else { return nil }
        if let url = URL(string: open.url), url.scheme != nil { return url }
        guard let server else { return nil }
        return URL(string: open.url, relativeTo: server)?.absoluteURL
    }

    func touch(_ bookingID: String) { touched.insert(bookingID) }

    /// 每页 100 条，接着取到末页（网页 getAllPages，最多 50 页）。
    static func allPages<T>(_ page: (String?) async throws(APIError) -> ([T], String?)) async throws(APIError) -> [T] {
        var items: [T] = []
        var cursor: String?
        for _ in 0..<50 {
            let (more, next) = try await page(cursor)
            items += more
            cursor = next
            if cursor == nil { break }
        }
        return items
    }
}
