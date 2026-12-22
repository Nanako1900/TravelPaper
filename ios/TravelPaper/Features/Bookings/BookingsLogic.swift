import Foundation

/// 预订清单的三组（产品设计 §5.2）：先是轮到你的和没人认领的，再是别人在订的，最后是订好了和不用了的。
enum BookingGroup: String, CaseIterable, Sendable {
    case yours, others, closed

    var title: String { Copy.bookings.groups[rawValue] }
}

/// 一行上的截止日期，用话说出来（网页 deadline.ts 的 DeadlineLine）。
struct DeadlineLine: Equatable, Sendable {
    enum Kind: String, Sendable { case due, cancel }
    let kind: Kind
    let text: String
    /// 快到了或已经过了：画成「要处理」的颜色，话里也已经说了。
    let urgent: Bool
}

/// 网页 pages/bookings/grouping.ts、deadline.ts、describe.ts。
enum BookingsLogic {
    static func group(of b: Booking, me: String) -> BookingGroup {
        if b.status != .todo { return .closed }
        return b.assigneeMemberId == nil || b.assigneeMemberId == me ? .yours : .others
    }

    private static func statusRank(_ s: Components.Schemas.BookingStatus) -> Int {
        switch s {
        case .todo: 0
        case .booked: 1
        case .dropped: 2
        case .unknownValue: 3
        }
    }

    /// 按状态（待订、已订、不用了），再按最晚哪天订（没写的放最后），再按标题。
    static func ordered(_ a: Booking, _ b: Booking) -> Bool {
        let ra = statusRank(a.status), rb = statusRank(b.status)
        if ra != rb { return ra < rb }
        let da = a.dueDate ?? "9999", db = b.dueDate ?? "9999"
        if da != db { return da < db }
        return a.title.localizedStandardCompare(b.title) == .orderedAscending
    }

    /// 要写一行之前把它钉在现在的组里（已经钉过的不动）。钉住的只在预订清单这一页开着时算（网页 pinned 是页面的状态）。
    static func pin(_ b: Booking, me: String, in pinned: inout [String: BookingGroup]) {
        if pinned[b.id] == nil { pinned[b.id] = group(of: b, me: me) }
    }

    /// 分组并排好。`pinned` 里的行留在钉住的那一组，刚操作过的行不从手指底下跳走。
    static func grouped(_ list: [Booking], me: String, pinned: [String: BookingGroup] = [:]) -> [BookingGroup: [Booking]] {
        var groups: [BookingGroup: [Booking]] = [.yours: [], .others: [], .closed: []]
        for b in list { groups[pinned[b.id] ?? group(of: b, me: me), default: []].append(b) }
        for key in BookingGroup.allCases { groups[key]?.sort(by: ordered) }
        return groups
    }

    // MARK: - 截止

    /// 三天之内算快到了。
    static let soonDays = 3

    enum Urgency: Equatable, Sendable { case past, today, tomorrow, soon, later }

    static func urgency(_ date: String, today: String) -> (urgency: Urgency, days: Int) {
        let days = DateText.daysBetween(today, date)
        if days < 0 { return (.past, -days) }
        if days == 0 { return (.today, 0) }
        if days == 1 { return (.tomorrow, 1) }
        if days <= soonDays { return (.soon, days) }
        return (.later, days)
    }

    private static func words(_ u: Urgency, _ days: Int) -> String? {
        let t = Copy.bookings.urgency.self
        switch u {
        case .past: return t.past(days)
        case .today: return t.today
        case .tomorrow: return t.tomorrow
        case .soon: return t.soon(days)
        case .later: return nil
        }
    }

    private static func line(_ kind: DeadlineLine.Kind, _ date: String, today: String) -> DeadlineLine {
        let (u, days) = urgency(date, today: today)
        let head = kind == .due ? Copy.bookings.due(DateText.monthDay(date)) : Copy.bookings.freeCancel(DateText.monthDay(date))
        let text = words(u, days).map { "\(head) · \($0)" } ?? head
        return DeadlineLine(kind: kind, text: text, urgent: u != .later)
    }

    /// 一行要显示的截止：还没订时的最晚哪天订，没说不用了时的免费取消到哪天。
    static func deadlines(_ b: Booking, today: String) -> [DeadlineLine] {
        var lines: [DeadlineLine] = []
        if b.status == .todo, let due = b.dueDate { lines.append(line(.due, due, today: today)) }
        if b.status != .dropped, let cancel = b.freeCancelUntil { lines.append(line(.cancel, cancel, today: today)) }
        return lines
    }

    // MARK: - 说给人听

    /// 我是「你」，同行人写名字，不认识的为 nil。
    static func memberName(_ id: String?, me: String, members: [Member]) -> String? {
        guard let id else { return nil }
        if id == me { return Copy.common.you }
        return members.first { $0.id == id }?.name
    }

    /// 谁负责。
    static func ownerLine(_ b: Booking, me: String, members: [Member]) -> String {
        let t = Copy.bookings.self
        let name = memberName(b.assigneeMemberId, me: me, members: members)
        if b.status == .booked { return t.bookedBy(name ?? t.someone) }
        guard let id = b.assigneeMemberId else { return t.unclaimed }
        if id == me { return t.mine }
        return t.by(name ?? t.someone)
    }

    /// 「实付 JP¥36,000 · 确认号 A-1」，都没有时为 nil。
    static func paidLine(_ b: Booking, book: MoneyBook) -> String? {
        let parts = [b.paid.map { Copy.bookings.paid(MoneyFormat.format($0.value, book: book)) },
                     b.confirmationNo.flatMap { $0.isEmpty ? nil : Copy.bookings.confirmation($0) }]
        let text = parts.compactMap { $0 }.joined(separator: " · ")
        return text.isEmpty ? nil : text
    }

    /// 对方的版本，短的，给冲突提示用。
    static func conflictSummary(_ b: Booking, me: String, members: [Member]) -> String {
        [b.title, ownerLine(b, me: me, members: members), Copy.bookings.status[b.status.rawValue], b.note]
            .compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }

    // MARK: - 标为已订

    /// 标为已订的表单（网页 forms.ts 的 markSchema + markBody）：实付金额和确认号都可以不填；
    /// 要「记到账本」就得写金额。返回请求体，或者出错的字段和说明。
    struct MarkForm: Equatable, Sendable {
        var amount = ""
        var currency: String
        var confirmationNo = ""
        var recordExpense = false

        enum Field: Sendable { case amount, confirmationNo }

        func validate() -> Result<Components.Schemas.MarkBookedBody, MarkError> {
            let amountText = amount.trimmingCharacters(in: .whitespaces)
            let parsed = amountText.isEmpty ? nil : MoneyFormat.parse(amountText, currency: currency)
            if !amountText.isEmpty && parsed == nil {
                return .failure(MarkError(field: .amount, message: BookingsCopy.amountInvalid(currency)))
            }
            if recordExpense && amountText.isEmpty {
                return .failure(MarkError(field: .amount, message: Copy.ledger.entry.paidRequired))
            }
            let number = confirmationNo.trimmingCharacters(in: .whitespacesAndNewlines)
            if number.count > 60 {
                return .failure(MarkError(field: .confirmationNo, message: Copy.bookings.form.confirmationTooLong))
            }
            var body = Components.Schemas.MarkBookedBody()
            if let parsed { body.paid = .init(amount: parsed, currency: currency) }
            if !number.isEmpty { body.confirmationNo = number }
            if recordExpense && parsed != nil { body.recordExpense = true }
            return .success(body)
        }
    }

    struct MarkError: Error, Equatable, Sendable {
        let field: MarkForm.Field
        let message: String
    }
}

/// 预订清单里带判断的文案（网页里是函数，只导出了一个分支）。
enum BookingsCopy {
    /// bookings.form.amountInvalid：没有小数的币种说「写一个整数」。
    static func amountInvalid(_ currency: String) -> String {
        let digits = MoneyFormat.decimals(currency)
        return digits == 0 ? Copy.ios.bookings.amountWhole : Copy.bookings.form.amountInvalid(digits)
    }
}
