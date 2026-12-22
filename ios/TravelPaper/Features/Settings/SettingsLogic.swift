import Foundation

/// 这本书的设置上的每一种写入（网页 api/settings.ts 的 SettingsWrite）。带版本的带着人看到的那一版。
enum SettingsWrite: Equatable, Sendable {
    case renameBook(Book, title: String)
    /// 改旅行日期：只带改了的那一头，另一头 nil（「还是用我的」不会把对方改的另一头改回去）。
    case changeDates(Book, start: String?, end: String?)
    case archive(Book)
    case unarchive(Book)
    case requestDeletion(Book)
    case approveDeletion(Book)
    case cancelDeletion(Book)
    case addMember(name: String)
    case renameMember(Member, name: String)
    case leave(Member)
    case requestRemoval(Member)
    case approveRemoval(Member)
    case cancelRemoval(Member)
    case invite(enabled: Bool, rotate: Bool)

    /// 同一个写入，换成服务端现在的版本（冲突时「还是用我的」，网页 onVersion）。
    func on(version: Int) -> SettingsWrite {
        func b(_ book: Book) -> Book { var x = book; x.version = version; return x }
        func m(_ member: Member) -> Member { var x = member; x.version = version; return x }
        switch self {
        case .renameBook(let x, let title): return .renameBook(b(x), title: title)
        case .changeDates(let x, let start, let end): return .changeDates(b(x), start: start, end: end)
        case .archive(let x): return .archive(b(x))
        case .unarchive(let x): return .unarchive(b(x))
        case .requestDeletion(let x): return .requestDeletion(b(x))
        case .approveDeletion(let x): return .approveDeletion(b(x))
        case .cancelDeletion(let x): return .cancelDeletion(b(x))
        case .renameMember(let x, let name): return .renameMember(m(x), name: name)
        case .leave(let x): return .leave(m(x))
        case .requestRemoval(let x): return .requestRemoval(m(x))
        case .approveRemoval(let x): return .approveRemoval(m(x))
        case .cancelRemoval(let x): return .cancelRemoval(m(x))
        case .addMember, .invite: return self
        }
    }

    /// 人填的日期和他看到的那一版比，只带改了的。没改是 nil。
    static func dates(_ book: Book, start: String, end: String) -> SettingsWrite? {
        let s = start == book.startDate ? nil : start, e = end == book.endDate ? nil : end
        return s == nil && e == nil ? nil : .changeDates(book, start: s, end: e)
    }

    /// 改日期：写在 `book` 上之后是哪天到哪天。不是改日期的是 nil。
    func dates(on book: Book) -> (start: String, end: String)? {
        guard case .changeDates(_, let start, let end) = self else { return nil }
        return (start ?? book.startDate, end ?? book.endDate)
    }
}

/// 设置页上不碰网络的规则，逐条对照网页：MembersSection 的 removable / lastClaimed、ArchiveDeleteSection 的
/// alone / deletedNow、features/ledger/leftBook.ts、BookNameSection 和 nameSchema 的校验。测试在 `SettingsAITests`。
enum SettingsLogic {
    /// 移出谁（后端 companions.go，openapi requestMemberRemoval）：没认领的名字谁都能直接移出；
    /// 认领过的要另一个人同意，只算认领过的账号、不算被移出的人，至少还要剩两个。
    static func removable(_ active: [Member], _ target: Member) -> Bool {
        if !target.claimed { return true }
        return active.filter(\.claimed).count - 1 >= 2
    }

    /// 我是书里最后一个登录过的人吗：那样退出会把这本书删掉（7 天内我能恢复）。
    static func lastClaimed(_ active: [Member], me: String) -> Bool {
        active.filter(\.claimed).allSatisfy { $0.id == me }
    }

    /// 只有我一个登录过的人：删除马上生效。
    static func alone(_ members: [Member]) -> Bool {
        members.filter { $0.status == .active && $0.claimed }.count <= 1
    }

    /// 有没有人现在不能移出（列表下面那一句「移出登录过的人要另一位同行人同意……」）。
    static func showsOnlyTwo(_ active: [Member], me: String) -> Bool {
        active.contains { $0.id != me && !removable(active, $0) }
    }

    /// 我标的、对方还没确认的已转（leftBook.ts myOpenMarks）：退出后在我的旅书里还能撤回。
    static func myOpenMarks(_ settlement: Settlement?, me: String) -> [LedgerTransfer] {
        (settlement?.transfers ?? []).compactMap(LedgerTransfer.init).filter {
            $0.status == .sent && $0.id != nil && $0.from == me && $0.updatedBy == me
        }
    }

    /// 发起删除后的回答里没有待同意的申请：书已经删掉了（只有一个登录过的人）。
    static func deletedNow(_ book: Book) -> Bool { book.pendingDeletion == nil }

    /// 书名（openapi Title）：去掉两端空白后 1–80 个码点。没问题时 nil。
    static func titleError(_ raw: String) -> String? {
        let t = Copy.settings.name.self
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty { return t.required }
        if Names.pointCount(trimmed) > 80 { return t.tooLong }
        return nil
    }

    /// 旅行日期：回来不早于出发，整趟最长 366 天（后端 fields.BookDates）。没问题时 nil。
    static func datesError(_ start: String, _ end: String) -> String? {
        let days = DateText.daysBetween(start, end)
        if days < 0 { return Copy.newBook.errors.endBeforeStart }
        return days > 365 ? Copy.ios.dates.tooLong : nil
    }

    /// 冲突时对方的版本：书名、名字，或者对方的日期和我填的日期。
    static func theirs(_ conflict: SettingsStore.Conflict) -> String {
        guard case .book(let theirs) = conflict.current, let mine = conflict.write.dates(on: theirs) else {
            return Copy.settings.theirsName(conflict.current.name)
        }
        return [Copy.ios.dates.theirs(DateText.dayLabel(theirs.startDate), DateText.dayLabel(theirs.endDate)),
                Copy.ios.dates.mine(DateText.dayLabel(mine.start), DateText.dayLabel(mine.end))].joined(separator: "\n")
    }

    /// 同行人的名字（openapi NameInput，网页 nameSchema）。没问题时 nil。
    static func nameError(_ raw: String) -> String? {
        let t = Copy.settings.members.self
        switch Names.problem(raw) {
        case .required: return t.nameRequired
        case .tooLong: return t.nameTooLong
        case .invalid: return Copy.peopleMore.nameInvalid
        case nil: return nil
        }
    }

    /// 等同意移出的那一句：我发起的、说的是我、别人发起的。
    static func pendingText(_ member: Member, me: String, members: [Member]) -> String? {
        guard let pending = member.pendingRemoval else { return nil }
        let t = Copy.settings.members.self
        let by = LedgerLogic.nameOf(pending.requestedByMemberId, me: me, members: members)
        if pending.requestedByMemberId == me { return t.pendingMine(member.name) }
        if member.id == me { return t.pendingAboutMe(by) }
        return t.pending(by, member.name)
    }

    /// 邀请链接（打开着时）：相对地址补上服务器。
    static func inviteURL(_ state: InviteState?, server: URL?) -> URL? {
        state.flatMap { TodayStore.inviteURL($0, server: server) }
    }

    static func inviteEnabled(_ state: InviteState) -> Bool {
        switch state {
        case .case1(let open): open.enabled
        case .case2(let closed): closed.enabled
        }
    }
}

/// 刚退出的那本书里我还能撤回的已转（网页 features/ledger/leftBook.ts 的 LeftBook）：退出后这本书的一切都是 404，
/// 只有付款人自己标的、对方还没确认的已转还能按标识和版本撤回（openapi cancelTransfer）。我的旅书显示一次。
struct LeftBook: Equatable, Sendable {
    let bookID: String
    let title: String
    let money: MoneyBook
    /// 退出时这本书里每个人的名字。
    let names: [String: String]
    let marks: [LedgerTransfer]
}
