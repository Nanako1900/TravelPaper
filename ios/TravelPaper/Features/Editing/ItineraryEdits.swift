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
        /// `patch`：只有这个人相对他看到的版本改了的字段。
        case save(theirs: Item, patch: [String: JSONValue])
        case delete(theirs: Item)
        case move(theirs: Item, target: MoveTarget)

        var theirs: Item {
            switch self {
            case .save(let t, _), .delete(let t), .move(let t, _): t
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

    let bookID: String
    // 下面几个只由写入（这个文件和 ItemWrites、DayLegWrites）改，页面只读。
    var busy: Busy?
    var error: String?
    var itemConflict: ItemConflict?
    var dayConflict: DayConflict?
    var legConflict: LegConflict?

    @ObservationIgnored let itinerary: ItineraryStore
    @ObservationIgnored let overview: Resource<BookOverview>
    @ObservationIgnored private let api: APIClient?

    init(bookID: String, env: AppEnvironment, itinerary: ItineraryStore, overview: Resource<BookOverview>) {
        self.bookID = bookID
        self.itinerary = itinerary
        self.overview = overview
        api = env.api
    }

    /// 打开或收起一个面板时：上一次的错误和冲突不带过去。
    func reset() {
        error = nil
        itemConflict = nil
        dayConflict = nil
        legConflict = nil
    }

    // MARK: - 共用

    /// 跑一次写入：记下在忙什么，清掉上一次的错误。
    func perform<T: Sendable>(_ what: Busy, _ op: (APIClient) async throws -> T) async -> Result<T, APIError> {
        guard busy == nil else { return .failure(Self.busyError) }
        guard let api else { return .failure(.network) }
        busy = what
        error = nil
        defer { busy = nil }
        do {
            return .success(try await op(api))
        } catch {
            return .failure(error.asAPIError)
        }
    }

    /// 上一次写入还没回来时又点了一次（例如时间线上连着拖）：这一次不发，也不说什么。
    static let busyError = APIError(status: 0, code: .unknown, message: "busy")

    /// 没写成的原因（中文；完全没网时说「这一步需要联网」）。
    func fail(_ error: APIError, env: AppEnvironment) -> Outcome {
        guard error.message != Self.busyError.message || error.status != 0 else { return .failed }
        self.error = ErrorText.text(for: error, offline: !env.network.isOnline)
        return .failed
    }

    /// 写好了：轻触感，「已保存 · 撤回」。撤回整组改动之后说撤回了多少，再重新读那几天。
    func done(_ message: String, changeSetID: String?, dates: [String], env: AppEnvironment) {
        Haptics.success()
        var undo: (@MainActor () async -> Void)?
        if let changeSetID {
            undo = { [weak self] in await self?.undo(changeSetID, dates: dates, env: env) }
        }
        env.toasts.show(message, undo: undo)
    }

    private func undo(_ changeSetID: String, dates: [String], env: AppEnvironment) async {
        guard let api else { return }
        do {
            env.toasts.show(try await ChangeSets.revert(changeSetID, bookID: bookID, api: api))
        } catch {
            env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
        }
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
