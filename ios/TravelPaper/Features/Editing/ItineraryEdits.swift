import Foundation
import Observation

/// 手动编辑行程的写入（网页 useItemActions、DayEditor、useLegActions）：加一项、改、删、挪，改这一天，路段的增改删。
/// 一本书一个，挂在 `BookStore.edits` 上：面板收起之后撤回提示还要能撤回（网页把它放在 DayView 里也是这个原因）。
///
/// 每次写入都带看到的版本（If-Match）；改和挪先画出来，服务端不同意再放回；成功后「已保存 · 撤回」，
/// 撤回整组改动（`ChangeSets.revert`）；版本冲突时留着对方的版本（`itemConflict` 等），由人选「用对方的」或「还是用我的」；
/// 其他错误（包括没网时的「这一步需要联网」）写在 `error` 上，面板留着，填的东西不丢。写完重新读书的概览、
/// 受影响的那几天、预订清单和缺口（网页 invalidate keys.book）。
@MainActor
@Observable
final class ItineraryEdits {
    enum Busy: Equatable, Sendable { case saving, removing, moving }

    enum Outcome: Equatable, Sendable {
        /// 写好了（或者没有改动）：面板可以收起。
        case done
        /// 别人刚改过：冲突在 `itemConflict` / `dayConflict` / `legConflict` 上。
        case conflict
        /// 没写成：原因在 `error` 上。
        case failed
    }

    enum ItemConflict: Equatable {
        /// 面板里存的时候。「还是用我的」由面板来做：把我改的合到对方的版本上再存（`ItemForm.merged`）。
        case save(theirs: Item)
        case delete(theirs: Item)
        case move(theirs: Item, target: MoveTarget)

        var theirs: Item {
            switch self {
            case .save(let t), .delete(let t), .move(let t, _): t
            }
        }

        /// 「还是用我的」「还是删掉」「还是挪」。
        var mineTitle: String {
            switch self {
            case .save: Copy.errorCopy.useMine
            case .delete: Copy.itinerary.editor.deleteAnyway
            case .move: Copy.itinerary.editor.moveAnyway
            }
        }
    }

    struct DayConflict: Equatable {
        let theirs: DaySummary
        let patch: [String: JSONValue]
    }

    enum LegConflict: Equatable {
        case save(theirs: Leg, body: [String: JSONValue])
        case delete(theirs: Leg)

        var theirs: Leg {
            switch self {
            case .save(let t, _), .delete(let t): t
            }
        }
    }

    /// 一次保存要发两步（改入住日，和改别的）时，已经存好的那一步。再点「保存」接着存剩下的，撤回时两步一起撤。
    struct Half: Equatable {
        let itemID: String
        var changeSet: String?
        /// 存好的是挪到这一天；nil：存好的是别的字段。
        var movedTo: String?
        /// 有一步存好了，但不在 `changeSet` 里（回答丢了、找不回它的改动组）：「撤回」撤不到它。
        var missed = false
    }

    let bookID: String
    // 下面几个只由写入（这个文件和 ItemWrites、DayLegWrites）改，页面只读。
    var busy: Busy?
    var error: String?
    var itemConflict: ItemConflict?
    var dayConflict: DayConflict?
    var legConflict: LegConflict?
    @ObservationIgnored var half: Half?
    /// 上一次存没等到回答：可能已经存上了。
    @ObservationIgnored var unanswered = false
    /// 上一次没等到回答的挪动，和它的幂等键：原样再挪一次时用同一个键，服务端只挪一次。
    @ObservationIgnored var unansweredMove: (move: Move, key: String)?

    struct Move: Equatable {
        let itemID: String
        let version: Int
        let target: MoveTarget
        let group: String?
    }

    /// 面板打开、收起过几次。写之前记下，回答来的时候对不上：点它的那个面板已经不在了，冲突和错误不落到后来的面板上，
    /// 改用提示说（`LedgerStore.expenseSheetTurn` 是同一个做法）。
    @ObservationIgnored private(set) var turn = 0

    @ObservationIgnored let itinerary: ItineraryStore
    @ObservationIgnored let overview: Resource<BookOverview>
    @ObservationIgnored let api: APIClient?
    @ObservationIgnored let outbox: Outbox

    init(bookID: String, env: AppEnvironment, itinerary: ItineraryStore, overview: Resource<BookOverview>) {
        self.bookID = bookID
        self.itinerary = itinerary
        self.overview = overview
        api = env.api
        outbox = env.outbox
    }

    /// 打开或收起一个面板时：上一次的错误和冲突不带过去。
    func reset() {
        turn += 1
        error = nil
        itemConflict = nil
        dayConflict = nil
        legConflict = nil
        half = nil
    }

    // MARK: - 共用

    /// 跑一次写入：记下在忙什么，清掉上一次的错误。只用点它的那个人的身份发（`SendAs`）。
    func perform<T: Sendable>(_ what: Busy, _ op: @MainActor (APIClient) async throws -> T) async -> Result<T, APIError> {
        guard busy == nil else { return .failure(Self.busyError) }
        guard let api else { return .failure(.network) }
        busy = what
        error = nil
        defer { busy = nil }
        let sent = await SendAs.me(outbox) { () async -> Result<T, APIError> in
            do {
                return .success(try await op(api))
            } catch {
                return .failure(error.asAPIError)
            }
        }
        return sent.stillMe ? sent.result : .failure(Self.ownerChanged)
    }

    /// 上一次写入还没回来时又点了一次（例如时间线上连着拖）：这一次不发，也不说什么。
    static let busyError = APIError(status: 0, code: .unknown, message: "busy")
    /// 路上换了人登录：什么也不说，也不动新的人看到的。
    static let ownerChanged = APIError(status: 0, code: .unknown, message: "owner changed")

    static func isQuiet(_ e: APIError) -> Bool { e == busyError || e == ownerChanged }

    /// 没写成的原因（中文；完全没网时说「这一步需要联网」）。`turn`：开始写的时候是第几次打开。
    func fail(_ error: APIError, turn: Int, env: AppEnvironment) -> Outcome {
        guard !Self.isQuiet(error) else { return .failed }
        let text = ErrorText.text(for: error, offline: !env.network.isOnline)
        if turn == self.turn { self.error = text } else { env.toasts.show(text) }
        return .failed
    }

    /// 别人先改过：面板还开着就放上去让人选（`put`），已经关掉的说一句没有保存。
    func ask(turn: Int, env: AppEnvironment, _ put: () -> Void) -> Outcome {
        if turn == self.turn { put() } else { env.toasts.show(Copy.errorCopy.conflictLate) }
        return .conflict
    }

    /// 写好了：轻触感，「已保存 · 撤回」。撤回整组改动之后说撤回了多少，再重新读那几天。
    func done(_ message: String, changeSetID: String?, dates: [String], env: AppEnvironment) {
        Haptics.success()
        var undo: (@MainActor () async -> Void)?
        if let changeSetID {
            let outbox = outbox, owner = outbox.owner()
            undo = { [weak self] in
                // 只替当时存的那个人撤回：换了人登录的不发，途中换了的不拿结果给新的人看。
                guard let self, outbox.owner() == owner else { return }
                _ = await SendAs.me(outbox) { await self.undo(changeSetID, dates: dates, env: env) }
            }
        }
        env.toasts.show(message, undo: undo)
    }

    private func undo(_ changeSetID: String, dates: [String], env: AppEnvironment) async {
        guard let api else { return }
        let said: String
        do {
            said = try await ChangeSets.revert(changeSetID, bookID: bookID, api: api)
        } catch {
            said = ErrorText.text(for: error, offline: !env.network.isOnline)
        }
        guard await SendAs.isStillMe() else { return }
        env.toasts.show(said)
        // 撤回删掉的一项时，它在图册里的那一组也回来了（删的时候也重新读了图册的计数）。
        async let days: Void = refresh(dates)
        async let album: Void = itinerary.album.load()
        _ = await (days, album)
    }

    /// 一次写入之后，书里跟着变的都重新读：概览（每天的摘要、计数）、那几天、预订清单、缺口。
    func refresh(_ dates: [String]) async {
        let unique = Array(Set(dates))
        await withTaskGroup(of: Void.self) { group in
            group.addTask { await self.overview.load() }
            group.addTask { await self.itinerary.bookings.load() }
            for date in unique {
                group.addTask { await self.itinerary.day(date).load() }
                group.addTask { await self.itinerary.completeness(date).load() }
            }
        }
    }

    /// 谁刚改过：我写「你」，同行人写名字，不认识的不写（ConflictNotice 说「有人刚改过这条」）。
    func name(_ id: String?) -> String? {
        guard let id, let value = overview.value else { return nil }
        if id == value.book.me { return Copy.common.you }
        return value.members.first { $0.id == id }?.name
    }
}
