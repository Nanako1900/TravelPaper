import Foundation
import Observation

/// 这本书的设置（网页 pages/settings/useSettingsActions.ts、api/settings.ts）：书名、同行人、邀请链接、归档、删除、退出。
/// 一本书一个，挂在 `BookStore.settings` 上（离开设置页后撤回提示的「撤回」还能用）。
///
/// 每个写入带人看到的版本（If-Match）、X-TP-CSRF，会产生改动组的带 Idempotency-Key（契约里这个操作有的话）；
/// 能撤回的写完给「撤回」（整组撤回）；版本冲突留在那一块上由人选；别的错误一句中文（没网时「这一步需要联网」）。
/// 邀请链接不存手机（网页 policy.ts）。
@MainActor
@Observable
final class SettingsStore {
    /// 写成之后服务端给回的东西。
    enum Sent: Equatable {
        case book(Book)
        case member(Member)
        case invite(InviteState)
        case none
    }

    /// 冲突时服务端现在的那一版（书或者一个同行人）。
    enum Current: Equatable {
        case book(Book)
        case member(Member)

        var version: Int {
            switch self {
            case .book(let b): b.version
            case .member(let m): m.version
            }
        }

        var updatedBy: String {
            switch self {
            case .book(let b): b.updatedByMemberId
            case .member(let m): m.updatedByMemberId
            }
        }

        /// 「现在是『…』」里的名字：书名或同行人的名字。
        var name: String {
            switch self {
            case .book(let b): b.title
            case .member(let m): m.name
            }
        }
    }

    struct Conflict: Equatable {
        /// 属于哪一块：`book-name`、`book-dates`、`book`、`deletion`、`member:<id>`。
        let key: String
        let write: SettingsWrite
        let current: Current
        let done: String
        let undoable: Bool
    }

    let bookID: String
    let invite: Resource<InviteState>
    /// 正在写的那一块（按钮转圈）。一次只写一样，和网页一样。
    private(set) var pendingKey: String?
    private(set) var conflict: Conflict?
    /// 改日期没改成：哪几天还有内容在新的日期之外。
    private(set) var outside: OutsideTrip?

    /// 写完之后书里跟着变的重新读（`BookStore` 接上：概览、全部同行人，以及别的读过的）。
    @ObservationIgnored var refresh: (@MainActor () async -> Void)?
    @ObservationIgnored private let env: AppEnvironment

    init(bookID: String, env: AppEnvironment) {
        self.bookID = bookID
        self.env = env
        let api = env.api
        invite = Resource(key: .invite(bookID), cache: env.cache) { () async throws(APIError) -> InviteState in
            guard let api else { throw APIError.network }
            return try await api.call { try await $0.getInvite(path: .init(bookId: bookID)).ok.body.json }
        }
    }

    var busy: Bool { pendingKey != nil }

    /// 写一次。成功时返回服务端给回的东西（页面据此收起面板、回到我的旅书），冲突和失败时 nil。
    @discardableResult
    func run(_ write: SettingsWrite, key: String, done: String, undoable: Bool = false) async -> Sent? {
        guard pendingKey == nil else { return nil }
        guard let api = env.api else {
            env.toasts.show(ErrorText.text(for: APIError.network, offline: true))
            return nil
        }
        conflict = nil
        outside = nil
        pendingKey = key
        defer { pendingKey = nil }
        // 只用点它的那个人的身份发；路上换了人的，答案不给新的人看（`SendAs`）。
        let bookID = bookID
        let answer = await SendAs.me(env.outbox) { () async -> Result<(Sent, String?), APIError> in
            do throws(APIError) { return .success(try await SettingsAPI.send(write, bookID: bookID, api: api)) } catch { return .failure(error) }
        }
        guard answer.stillMe else { return nil }
        do throws(APIError) {
            let (sent, changeSet) = try Self.alreadyThere(answer.result, write).get()
            if case .invite(let state) = sent { invite.set(state) }
            Haptics.success()
            env.toasts.show(done, undo: undoable ? undo(changeSet) : nil)
            // 我已经不在这本书里了，或者书删掉了：不再重读（每个请求都是 404，书的页面会以为书丢了，
            // 回到我的旅书说「找不到这一页」）。页面自己回到我的旅书。
            if Self.endsBook(write, sent) { return sent }
            await afterWrite()
            return sent
        } catch {
            if error.isConflict, let current = Self.current(error, for: write) {
                conflict = Conflict(key: key, write: write, current: current, done: done, undoable: undoable)
            } else if error.rule == "date_outside_book", case .changeDates(let book, _, _) = write, let to = write.dates(on: book) {
                let found = await SendAs.me(env.outbox) { await OutsideTrip.find(book: book, start: to.start, end: to.end, api: api) }
                if found.stillMe { outside = found.result }
            } else {
                env.toasts.show(ErrorText.text(for: error, offline: !env.network.isOnline))
            }
            return nil
        }
    }

    /// 冲突时「用对方的」：丢掉我的，重新读，页面显示对方的。
    func useTheirs() async {
        conflict = nil
        await afterWrite()
    }

    /// 冲突时「还是用我的」：同一个写入换成服务端现在的版本再发。
    @discardableResult
    func useMine() async -> Sent? {
        guard let c = conflict else { return nil }
        var write = c.write.on(version: c.current.version)
        // 改日期：另一头是对方现在的，落在外面的也照对方那一版找。
        if case .changeDates(_, let start, let end) = c.write, case .book(let now) = c.current {
            write = .changeDates(now, start: start, end: end)
        }
        return await run(write, key: c.key, done: c.done, undoable: c.undoable)
    }

    func dismissConflict() {
        conflict = nil
        outside = nil
    }

    /// 上一次其实改好了日期、回答丢了的：再点会是版本冲突，而服务端现在的就是我改的那样——算改好了，不拿自己的改动问人。
    private static func alreadyThere(_ result: Result<(Sent, String?), APIError>, _ write: SettingsWrite) -> Result<(Sent, String?), APIError> {
        guard case .failure(let e) = result, e.isConflict, case .changeDates(let book, _, _) = write,
              let now = e.current(as: Book.self), now.version == book.version + 1, now.updatedByMemberId == book.me,
              let mine = write.dates(on: book), mine == (now.startDate, now.endDate) else { return result }
        return .success((.book(now), nil))
    }

    /// 这次写入之后这本书对我已经打不开了：退出、同意删除、只有我一个时直接删（网页 ArchiveDeleteSection 的 gone）。
    static func endsBook(_ write: SettingsWrite, _ sent: Sent) -> Bool {
        switch (write, sent) {
        case (.leave, _), (.approveDeletion, _): true
        case (.requestDeletion, .book(let after)): SettingsLogic.deletedNow(after)
        default: false
        }
    }

    private static func current(_ error: APIError, for write: SettingsWrite) -> Current? {
        switch write {
        case .renameBook, .changeDates, .archive, .unarchive, .requestDeletion, .approveDeletion, .cancelDeletion:
            return error.current(as: Book.self).map(Current.book)
        case .renameMember, .leave, .requestRemoval, .approveRemoval, .cancelRemoval:
            return error.current(as: Member.self).map(Current.member)
        case .addMember, .invite:
            return nil
        }
    }

    private func undo(_ changeSet: String?) -> (@MainActor () async -> Void)? {
        ChangeSets.undoAction(changeSet, bookID: bookID, env: env) { [weak self] in await self?.afterWrite() }
    }

    private func afterWrite() async {
        if let refresh { await refresh() }
        if invite.value != nil || invite.error != nil { await invite.load() }
    }
}
