import Foundation
import Observation

/// 这本书的预订清单和它上面的写入（认领、放弃认领、标为已订），今天、行程、日程详情、这一天怎么走和预订清单共用一个
/// （挂在 `BookStore.bookings` 上）。对照网页 api/bookings.ts 和 features/bookings/useBookingRowActions.ts：
///
/// 1. 带上看到的版本写（If-Match），每次一个新的幂等键；
/// 2. 成功后换上服务端的新版本，「… · 撤回」撤回整组改动；
/// 3. 版本冲突时两边都留着，由用户选「用对方的」或「还是…」；
/// 4. 其他错误一句中文。
@MainActor
@Observable
final class BookingsStore {
    /// 写的是哪一种（网页 BookingWriteKind 里只读范围用到的三种）。值是文案的键：`bookings.toast.<kind>`。
    enum Kind: String, Sendable {
        case claim
        case unclaim
        case markBooked = "mark-booked"
    }

    enum Write: Hashable, Sendable {
        case claim
        case unclaim
        /// 标为已订，可带实付金额、确认号、「记到账本」。
        case markBooked(Components.Schemas.MarkBookedBody?)

        var kind: Kind {
            switch self {
            case .claim: .claim
            case .unclaim: .unclaim
            case .markBooked: .markBooked
            }
        }
    }

    /// 版本冲突：这一行刚被别人改过，两边的版本都留着，由用户选。
    struct Conflict: Equatable {
        let bookingID: String
        let write: Write
        let theirs: Booking
    }

    /// 一次写入的结果：存上了、冲突了（两边都留在 `conflict` 里）、没写成（一句中文）。
    enum Outcome: Equatable {
        case saved(Booking)
        case conflict
        case failed(String)
        /// 这一行已经有一次写入在路上，这次没发。
        case busy
    }

    let bookID: String
    let list: Resource<BookingList>

    /// 正在写的行和写的是什么（不只是最后一次：点了 B 行不能让 A 行的按钮又能点）。
    private(set) var pending: [String: Kind] = [:]
    /// 刚操作过的行：今天页上不再「轮到你」也留在原位。
    private(set) var touched: Set<String> = []
    /// 预订清单里刚操作过的行留在原来那一组，不从手指底下跳走（网页 pinned）。
    private(set) var pinned: [String: BookingGroup] = [:]
    private(set) var conflict: Conflict?

    @ObservationIgnored private let api: APIClient?

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        api = env.api
        list = Self.listResource(bookID: bookID, env: env)
    }

    /// `GET /books/{id}/bookings` 的全部页，存在手机上（网页 bookingsQuery）。
    static func listResource(bookID: String, env: AppEnvironment) -> Resource<BookingList> {
        let api = env.api
        return Resource(key: .bookings(bookID), cache: env.cache) { () async throws(APIError) -> BookingList in
            guard let api else { throw APIError.network }
            let items: [Booking] = try await TodayStore.allPages { cursor throws(APIError) in
                let page = try await api.call {
                    try await $0.listBookings(path: .init(bookId: bookID), query: .init(cursor: cursor, limit: 100)).ok.body.json
                }
                return (page.items, page.nextCursor)
            }
            return BookingList(items: items, nextCursor: nil)
        }
    }

    /// 预订清单上要写之前：把这一行钉在它现在的组里。
    func pin(_ booking: Booking, me: String) {
        if pinned[booking.id] == nil { pinned[booking.id] = BookingsLogic.group(of: booking, me: me) }
    }

    /// 写一行。版本冲突时两边都留在 `conflict` 里由用户选；其他错误提示一句中文。
    @discardableResult
    func run(_ booking: Booking, _ write: Write, env: AppEnvironment, overview: Resource<BookOverview>,
             message: String? = nil) async -> Outcome {
        guard pending[booking.id] == nil else { return .busy }
        guard let api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        conflict = nil
        touched.insert(booking.id)
        pending[booking.id] = write.kind
        defer { pending[booking.id] = nil }
        do {
            let (saved, changeSetID) = try await send(write, booking: booking, api: api)
            put(saved)
            Haptics.success()
            var undo: (@MainActor () async -> Void)?
            if let id = changeSetID {
                undo = { [weak self] in await self?.undo(id, env: env, overview: overview) }
            }
            env.toasts.show(message ?? Copy.bookings.toast[write.kind.rawValue], undo: undo)
            await overview.load()
            return .saved(saved)
        } catch {
            if error.isConflict, let theirs = error.current(as: Booking.self) {
                conflict = Conflict(bookingID: booking.id, write: write, theirs: theirs)
                return .conflict
            }
            let text = ErrorText.text(for: error, offline: !env.network.isOnline)
            env.toasts.show(text)
            return .failed(text)
        }
    }

    /// 冲突时「用对方的」：把对方的版本放进列表。
    func useTheirs() {
        guard let conflict else { return }
        put(conflict.theirs)
        self.conflict = nil
    }

    /// 冲突时「还是…」：按对方的版本再写一次同样的操作。
    func useMine(env: AppEnvironment, overview: Resource<BookOverview>) async {
        guard let conflict else { return }
        await run(conflict.theirs, conflict.write, env: env, overview: overview)
    }

    private func send(_ write: Write, booking: Booking, api: APIClient) async throws(APIError) -> (Booking, String?) {
        let path = Operations.ClaimBooking.Input.Path(bookId: bookID, bookingId: booking.id)
        let ifMatch = APIClient.ifMatch(booking.version)
        let key = APIClient.idempotencyKey()
        let csrf = APIClient.csrfFromSession
        switch write {
        case .claim:
            return try await api.call {
                let ok = try await $0.claimBooking(
                    path: path, headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: key)).ok
                return (try ok.body.json, ok.headers.xChangeSet)
            }
        case .unclaim:
            return try await api.call {
                let ok = try await $0.unclaimBooking(
                    path: .init(bookId: path.bookId, bookingId: path.bookingId),
                    headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: key)).ok
                return (try ok.body.json, ok.headers.xChangeSet)
            }
        case .markBooked(let body):
            return try await api.call {
                let ok = try await $0.markBookingBooked(
                    path: .init(bookId: path.bookId, bookingId: path.bookingId),
                    headers: .init(xTpCsrf: csrf, ifMatch: ifMatch, idempotencyKey: key),
                    body: body.map { .json($0) }).ok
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
        await list.load()
        await overview.load()
    }

    /// 把一行换成新的版本，同时更新离线副本。
    private func put(_ booking: Booking) {
        guard var value = list.value else { return }
        value.items = value.items.map { $0.id == booking.id ? booking : $0 }
        list.set(value)
    }
}
