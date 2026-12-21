import Foundation
import Observation

/// 今天页读的东西和它做的两种写入（认领、标为已订）。书的概览在 `BookStore`。
/// 对照网页 pages/today/*（useAttention、useBookings、useDay、useInvite、useBalances、useSettlement、
/// useTaxRefunds、useAttachment）和 features/bookings/useBookingRowActions.ts。
@MainActor
@Observable
final class TodayStore {
    /// 预订清单这一行上的写入（网页 BookingAction 里今天页用到的两种）。
    enum BookingWrite: String, Sendable {
        case claim
        case markBooked = "mark-booked"
    }

    /// 版本冲突：这一行刚被别人改过，两边的版本都留着，由用户选。
    struct BookingConflict: Equatable {
        let bookingID: String
        let write: BookingWrite
        let theirs: Booking
    }

    let bookID: String
    /// 和我有关的提醒，所有书的（`GET /me/attention`，每一页都取）。页面只看这本书的。
    let attention: Resource<AttentionList>
    let bookings: Resource<BookingList>
    let balances: Resource<BalanceSummary>
    let settlement: Resource<Settlement>
    /// 全部明细：只在服务端说「已结清」时读，用来确认真的结清了（useSettled）。
    let expenses: Resource<ExpenseList>
    let taxRefunds: Resource<TaxRefundOverview>
    let invite: Resource<InviteState>

    /// 正在写的行和写的是什么（不只是最后一次：点了 B 行不能让 A 行的按钮又能点）。
    private(set) var pending: [String: BookingWrite] = [:]
    /// 刚操作过的行：不再符合「轮到你」也留在原位。
    private(set) var touched: Set<String> = []
    private(set) var conflict: BookingConflict?

    @ObservationIgnored private var days: [String: Resource<DayDetail>] = [:]
    @ObservationIgnored private var attachments: [String: Resource<Attachment>] = [:]
    @ObservationIgnored private let api: APIClient?
    @ObservationIgnored private let cache: LocalCache

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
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
        bookings = Resource(key: .bookings(bookID), cache: env.cache) { () async throws(APIError) -> BookingList in
            guard let api else { throw APIError.network }
            let items: [Booking] = try await Self.allPages { cursor throws(APIError) in
                let page = try await api.call {
                    try await $0.listBookings(path: .init(bookId: bookID), query: .init(cursor: cursor, limit: 100)).ok.body.json
                }
                return (page.items, page.nextCursor)
            }
            return BookingList(items: items, nextCursor: nil)
        }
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

    /// 某一天的详情（`GET /books/{id}/days/{date}`）。同一天只建一个。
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

    // MARK: - 写入

    /// 认领或标为已订：带上看到的版本（If-Match）；成功后「… · 撤回」；版本冲突时两边都留着让用户选；
    /// 其他错误一句中文（网页 useBookingRowActions 的 run）。
    func run(_ booking: Booking, _ write: BookingWrite, env: AppEnvironment, overview: Resource<BookOverview>) async {
        guard pending[booking.id] == nil, let api else { return }
        conflict = nil
        touched.insert(booking.id)
        pending[booking.id] = write
        defer { pending[booking.id] = nil }
        do {
            let (saved, changeSetID) = try await send(write, booking: booking, api: api)
            put(saved)
            Haptics.success()
            var undo: (@MainActor () async -> Void)?
            if let id = changeSetID {
                undo = { [weak self] in await self?.undo(id, env: env, overview: overview) }
            }
            env.toasts.show(Copy.bookings.toast[write.rawValue], undo: undo)
            await overview.load()
        } catch {
            if error.isConflict, let theirs = error.current(as: Booking.self) {
                conflict = BookingConflict(bookingID: booking.id, write: write, theirs: theirs)
            } else {
                env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            }
        }
    }

    /// 冲突时「用对方的」：把对方的版本放进列表。
    func useTheirs() {
        guard let conflict else { return }
        put(conflict.theirs)
        self.conflict = nil
    }

    /// 冲突时「还是我来订」：按对方的版本再写一次。
    func useMine(env: AppEnvironment, overview: Resource<BookOverview>) async {
        guard let conflict else { return }
        await run(conflict.theirs, conflict.write, env: env, overview: overview)
    }

    private func send(_ write: BookingWrite, booking: Booking, api: APIClient) async throws(APIError)
        -> (Booking, String?) {
        let path = (bookID, booking.id)
        let ifMatch = APIClient.ifMatch(booking.version)
        let key = APIClient.idempotencyKey()
        switch write {
        case .claim:
            return try await api.call {
                let ok = try await $0.claimBooking(
                    path: .init(bookId: path.0, bookingId: path.1),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch, idempotencyKey: key)
                ).ok
                return (try ok.body.json, ok.headers.xChangeSet)
            }
        case .markBooked:
            return try await api.call {
                let ok = try await $0.markBookingBooked(
                    path: .init(bookId: path.0, bookingId: path.1),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, ifMatch: ifMatch, idempotencyKey: key)
                ).ok
                return (try ok.body.json, ok.headers.xChangeSet)
            }
        }
    }

    private func undo(_ changeSetID: String, env: AppEnvironment, overview: Resource<BookOverview>) async {
        guard let api else { return }
        do {
            env.toasts.show(try await ChangeSets.revert(changeSetID, bookID: bookID, api: api))
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
        // 撤回改的可能不止这一行（网页让这本书的全部查询重新取）。
        await bookings.load()
        await overview.load()
    }

    /// 把一行换成新的版本，同时更新离线副本。
    private func put(_ booking: Booking) {
        guard var list = bookings.value else { return }
        list.items = list.items.map { $0.id == booking.id ? booking : $0 }
        bookings.set(list)
    }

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
