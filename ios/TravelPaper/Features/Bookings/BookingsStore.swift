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
        case edit
        case drop
        case reopen
        case delete
    }

    enum Write: Equatable, Sendable {
        case claim
        case unclaim
        /// 标为已订，可带实付金额、确认号、「记到账本」。
        case markBooked(Components.Schemas.MarkBookedBody?)
        /// 改字段：只含改了的字段的合并补丁（`BookingForm.editPatch`）。
        case edit([String: JSONValue])
        /// 不用了 / 改回待订（改 `status`）。
        case drop
        case reopen
        /// 删除（进回收站，可以撤回）。
        case delete

        var kind: Kind {
            switch self {
            case .claim: .claim
            case .unclaim: .unclaim
            case .markBooked: .markBooked
            case .edit: .edit
            case .drop: .drop
            case .reopen: .reopen
            case .delete: .delete
            }
        }

        /// 改 `PATCH` 的补丁（改字段、不用了、改回待订）。
        var patch: [String: JSONValue]? {
            switch self {
            case .edit(let p): p
            case .drop: ["status": .string("dropped")]
            case .reopen: ["status": .string("todo")]
            default: nil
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
        /// 删掉了。
        case removed
        case conflict
        case failed(String)
        /// 这一行已经有一次写入在路上，这次没发。
        case busy
    }

    let bookID: String
    let list: Resource<BookingList>

    /// 正在写的行和写的是什么（不只是最后一次：点了 B 行不能让 A 行的按钮又能点）。
    /// 「刚操作过的行留在原位」是各页自己的事（今天页的 `TodayStore.touched`、预订清单的 pinned），
    /// 只在那一页还开着的时候算，和网页一样。
    private(set) var pending: [String: Kind] = [:]
    private(set) var conflict: Conflict?

    @ObservationIgnored private let api: APIClient?
    /// 一行连着的那笔账变了（标为已订时记到账本、改了实付）：账重新读（网页 useBookingWrite 的 invalidate ledger）。
    @ObservationIgnored var expenseChanged: (@MainActor () async -> Void)?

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

    /// 写一行。版本冲突时两边都留在 `conflict` 里由用户选；其他错误提示一句中文。
    @discardableResult
    /// `quiet`：没写成时不出提示（面板自己写在按钮上面）。
    func run(_ booking: Booking, _ write: Write, env: AppEnvironment, overview: Resource<BookOverview>,
             message: String? = nil, quiet: Bool = false) async -> Outcome {
        guard pending[booking.id] == nil else { return .busy }
        guard let api else { return .failed(ErrorText.text(for: APIError.network, offline: true)) }
        conflict = nil
        pending[booking.id] = write.kind
        defer { pending[booking.id] = nil }
        do {
            let (saved, changeSetID) = try await send(write, booking: booking, api: api)
            if let saved { put(saved) } else { drop(booking.id) }
            Haptics.success()
            var undo: (@MainActor () async -> Void)?
            if let id = changeSetID {
                undo = { [weak self] in await self?.undo(id, env: env, overview: overview) }
            }
            env.toasts.show(message ?? Copy.bookings.toast[write.kind.rawValue], undo: undo)
            await overview.load()
            if saved?.expenseId != booking.expenseId { await expenseChanged?() }
            return saved.map(Outcome.saved) ?? .removed
        } catch {
            if error.isConflict, let theirs = error.current(as: Booking.self) {
                conflict = Conflict(bookingID: booking.id, write: write, theirs: theirs)
                return .conflict
            }
            let text = ErrorText.text(for: error, offline: !env.network.isOnline)
            if !quiet { env.toasts.show(text) }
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

    /// 写一次：返回服务端的新版本（删掉时没有）和这一组改动的标识。
    private func send(_ write: Write, booking: Booking, api: APIClient) async throws(APIError) -> (Booking?, String?) {
        let path = Operations.ClaimBooking.Input.Path(bookId: bookID, bookingId: booking.id)
        let ifMatch = APIClient.ifMatch(booking.version)
        let key = APIClient.idempotencyKey()
        let csrf = APIClient.csrfFromSession
        if let patch = write.patch {
            let data = JSONValue.data(patch)
            do {
                return try await MergePatchBodyMiddleware.$body.withValue(data) {
                    try await api.call {
                        let ok = try await $0.patchBooking(
                            path: .init(bookId: path.bookId, bookingId: path.bookingId),
                            headers: .init(xTpCsrf: csrf, ifMatch: ifMatch),
                            // 真正的请求体是上面的 `data`（能写 null），这里只占个位置。
                            body: .json(.init())).ok
                        return (try ok.body.json, ok.headers.xChangeSet)
                    }
                }
            } catch {
                throw error.asAPIError
            }
        }
        switch write {
        case .delete:
            let cs = try await api.call {
                try await $0.deleteBooking(path: .init(bookId: path.bookId, bookingId: path.bookingId),
                                           headers: .init(xTpCsrf: csrf, ifMatch: ifMatch)).noContent.headers.xChangeSet
            }
            return (nil, cs)
        case .edit, .drop, .reopen:
            return (nil, nil)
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
        // 撤回改的可能不止这一行（网页让这本书的全部查询重新取）：标为已订时记的那笔账也一起撤了，账也重新读。
        await list.load()
        await overview.load()
        await expenseChanged?()
    }

    /// 加一项（不挂在日程项上的一件事，网页 useCreateBooking）：带幂等键；成功后「已加上 · 撤回」，清单和概览重新读。
    /// 没加上时返回一句中文（面板里说，填的不丢）。
    /// `key`：同一次加（面板里没加上再点一次）用同一个幂等键。
    func create(_ body: Components.Schemas.NewBooking, key: String = APIClient.idempotencyKey(), env: AppEnvironment,
                overview: Resource<BookOverview>) async -> String? {
        guard let api else { return ErrorText.text(for: APIError.network, offline: true) }
        let bookID = bookID
        do {
            let cs = try await api.call {
                try await $0.createBooking(
                    path: .init(bookId: bookID),
                    headers: .init(xTpCsrf: APIClient.csrfFromSession, idempotencyKey: key),
                    body: .json(body)).created.headers.xChangeSet
            }
            Haptics.success()
            var undo: (@MainActor () async -> Void)?
            if let cs { undo = { [weak self] in await self?.undo(cs, env: env, overview: overview) } }
            env.toasts.show(Copy.bookings.toast.create, undo: undo)
            async let l: Void = list.load()
            async let o: Void = overview.load()
            _ = await (l, o)
            return nil
        } catch {
            return ErrorText.text(for: error, offline: !env.network.isOnline)
        }
    }

    /// 从列表里拿掉一行（删掉之后）。
    private func drop(_ id: String) {
        guard var value = list.value else { return }
        value.items.removeAll { $0.id == id }
        list.set(value)
    }

    /// 把一行换成新的版本，同时更新离线副本。
    private func put(_ booking: Booking) {
        guard var value = list.value else { return }
        value.items = value.items.map { $0.id == booking.id ? booking : $0 }
        list.set(value)
    }
}
