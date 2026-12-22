import Foundation

/// 今天页的纯函数，逐条照网页 pages/today/{dayPosition,routeSegments,myTurn}.ts、lib/attention.ts、
/// features/ledger/taxRefund/departure.ts 和 features/ledger/people.ts。测试在 TodayLogicTests。
enum TodayLogic {
    // MARK: - 路上：现在在哪一项（dayPosition.ts）

    struct DayPosition: Equatable {
        /// 正在进行的一项：最后一个已经开始的（结束了的时段不算）。
        var currentID: String?
        /// 下一个还没开始的。
        var nextID: String?
    }

    /// `clock` 是目的地的钟点 `HH:MM`。没写钟点的项既不是「现在」也不是「下一站」。
    static func nowAndNext(_ items: [Item], clock: String) -> DayPosition {
        var current: Item?
        for item in items {
            if let start = item.time.start, start <= clock { current = item }
        }
        let next = items.first { item in item.time.start.map { $0 > clock } ?? false }
        let over = current?.time.end.map { $0 <= clock } ?? false
        return DayPosition(currentID: over ? nil : current?.id, nextID: next?.id)
    }

    /// 通往某一项的路段：从前一项来，或者当天第一项从住处来。
    static func legTo(_ legs: [Leg], items: [Item], itemID: String) -> Leg? {
        if let direct = legs.first(where: { $0.toItemId == itemID }) { return direct }
        guard items.first?.id == itemID else { return nil }
        return legs.first { $0.fromItemId == nil && $0.toItemId == itemID }
    }

    /// 今天要出示的：今天各项的预订，按当天的顺序；不含今晚的住处（它有自己的卡）和不用了的。
    static func todaysBookings(_ bookings: [Booking], items: [Item], stayItemID: String?) -> [Booking] {
        let order = Dictionary(items.enumerated().map { ($1.id, $0) }, uniquingKeysWith: { a, _ in a })
        return bookings
            .filter { b in
                guard let item = b.itemId, order[item] != nil else { return false }
                return item != stayItemID && b.status != .dropped
            }
            .enumerated()
            .sorted { a, b in
                let x = order[a.element.itemId ?? ""] ?? 0, y = order[b.element.itemId ?? ""] ?? 0
                return x != y ? x < y : a.offset < b.offset
            }
            .map(\.element)
    }

    /// 今晚住处的预订。
    static func stayBooking(_ bookings: [Booking], stayItemID: String?) -> Booking? {
        guard let stayItemID else { return nil }
        return bookings.first { $0.itemId == stayItemID && $0.status != .dropped }
    }

    // MARK: - 出发前：按城市分段（routeSegments.ts）

    struct RouteSegment: Equatable {
        var city: String?
        /// 在这座城市的第一天
        var from: String
        /// 离开的那天（下一座城市的第一天），或行程的最后一天
        var to: String
        var nights: Int
        var stayTitle: String?
    }

    /// 连续几天同一座城市算一段：「雾川 12/10–12/12，2 晚 · 河畔旅舍」。
    static func routeSegments(_ days: [DaySummary], endDate: String) -> [RouteSegment] {
        var segments: [RouteSegment] = []
        for day in days {
            if let last = segments.indices.last, segments[last].city == day.city {
                if segments[last].stayTitle == nil { segments[last].stayTitle = day.stayTitle }
                continue
            }
            if let last = segments.indices.last {
                segments[last].to = day.date
                segments[last].nights = DateText.daysBetween(segments[last].from, day.date)
            }
            segments.append(RouteSegment(city: day.city, from: day.date, to: endDate,
                                         nights: DateText.daysBetween(day.date, endDate), stayTitle: day.stayTitle))
        }
        return segments
    }

    // MARK: - 轮到你订的（myTurn.ts）

    /// 待订、分给我或没人认领的；`keep` 里的（刚操作过的）留在原位，免得在手指下面跳走。
    /// 按最晚日期排（没写的在最后），再按标题；不按负责人排，认领之后位置不变。
    static func myTurn(_ bookings: [Booking], me: String, keep: Set<String> = []) -> [Booking] {
        bookings
            .filter { b in
                keep.contains(b.id) || (b.status == .todo && (b.assigneeMemberId == me || b.assigneeMemberId == nil))
            }
            .sorted { a, b in
                let x = a.dueDate ?? "9999", y = b.dueDate ?? "9999"
                if x != y { return x < y }
                return a.title.localizedCompare(b.title) == .orderedAscending
            }
    }

    // MARK: - 提醒（lib/attention.ts）

    /// 一本书的 `inbox_pending` 合成一行，放在第一条的位置，数目相加。
    static func mergeAttention(_ items: [Attention]) -> [Attention] {
        var out: [Attention] = []
        var inboxIndex: [String: Int] = [:]
        for a in items {
            guard a.kind == .inboxPending else {
                out.append(a)
                continue
            }
            if let i = inboxIndex[a.target.bookId] {
                out[i].count = (out[i].count ?? 1) + (a.count ?? 1)
            } else {
                var line = a
                line.count = a.count ?? 1
                inboxIndex[a.target.bookId] = out.count
                out.append(line)
            }
        }
        return out
    }

    /// 一条提醒的中文。`nameOf` 把 `actor_member_id` 换成名字（或「你」）；不认识的人是「有人」。
    static func attentionText(_ a: Attention, nameOf: (String) -> String?) -> String {
        let subject = a.subject ?? Copy.attention.untitled
        let date = a.date.map(DateText.monthDay)
        let who = a.actorMemberId.flatMap(nameOf) ?? Copy.attention.someone
        switch a.kind {
        case .bookingDue where a.overdue == true && date != nil:
            return Copy.ios.attention.bookingOverdue(subject, date ?? "")
        case .bookingDue: return date.map { Copy.attention.booking_due(subject, $0) }
            ?? Copy.ios.attention.bookingDueSoon(subject)
        case .decisionDue: return date.map { Copy.attention.decision_due(subject, $0) }
            ?? Copy.ios.attention.decisionDueOpen(subject)
        case .freeCancelDue: return date.map { Copy.attention.free_cancel_due(subject, $0) }
            ?? Copy.ios.attention.freeCancelDueSoon(subject)
        case .saleOpens: return date.map { Copy.attention.sale_opens(subject, $0) }
            ?? Copy.ios.attention.saleOpensSoon(subject)
        case .transferToConfirm: return Copy.attention.transfer_to_confirm(who)
        case .transferReceived: return Copy.ios.attention.transferReceived(who)
        case .expenseChanged: return Copy.attention.expense_changed(who, subject)
        case .heldChangeSet: return Copy.attention.held_change_set
        case .restored: return Copy.attention.restored(who)
        case .finalSet: return Copy.attention.final_set(who)
        case .approvalNeeded:
            return a.target._type == .member ? Copy.attention.removal_needed(who, subject)
                : Copy.attention.deletion_needed(who)
        case .inboxPending: return TodayCopy.inboxAttention(a.count ?? 1)
        case .unknownValue: return a.subject.map(Copy.ios.unknown.attention) ?? Copy.ios.unknown.notice
        }
    }

    /// 一条提醒去哪一页：服务端说是什么东西，页面决定去哪（attentionPath）。
    static func attentionLink(_ a: Attention) -> BookLink {
        switch a.target._type {
        case .booking: return .bookings
        case .item:
            // decision_due 的日期是截止日，不是这一项在哪天：按 id 打开这一项。
            if a.kind == .decisionDue { return .itemByID(a.target.id) }
            return a.date.map(BookLink.day) ?? .itinerary
        case .transfer, .expense: return .ledger
        case .changeSet: return .activity(held: a.kind == .heldChangeSet)
        case .snapshot: return .history
        case .book, .member: return .settings
        case .attachment: return .inbox
        case .unknownValue: return .activity(held: false)
        }
    }

    // MARK: - 名字（features/ledger/people.ts、BookingRow 的 who）

    /// 「你」、同行人的名字，不认识的是 nil。
    static func name(of id: String?, me: String, members: [Member]) -> String? {
        guard let id else { return nil }
        if id == me { return Copy.common.you }
        return members.first { $0.id == id }?.name
    }

    /// 同上，不认识时是「有人」（ledger/people.ts 的 nameOf）。
    static func nameOrSomeone(_ id: String?, me: String, members: [Member]) -> String {
        name(of: id, me: me, members: members) ?? Copy.activity.who.unknown
    }

    // MARK: - 退税（taxRefund/departure.ts）

    /// 回程当天是 0，前一天是 1，其他时候 nil（产品设计 §6.8：出境前先办退税）。
    static func departureCountdown(today: String, departure: String) -> Int? {
        let n = DateText.daysBetween(today, departure)
        return (0...1).contains(n) ? n : nil
    }

    struct Carry: Equatable {
        var passportMemberID: String
        var expenses: [Expense]
        /// 会退回来的预估合计（退税的币种）
        var expected: Int
        /// 还没到店铺当天门槛的：凑够了才退，不算进确定的数
        var conditional: Int
        var currency: String
    }

    /// 谁带哪几样去海关：还在等海关的，按护照分。
    static func whoBrings(_ data: TaxRefundOverview) -> [Carry] {
        data.groups.compactMap { g in
            let expenses = g.expenses.filter { $0.taxRefund?.status == .pendingCustoms }
            guard !expenses.isEmpty else { return nil }
            let currency = expenses.first?.taxRefund?.estimatedRefund.currency ?? g.estimated.currency
            func sum(_ list: [Expense]) -> Int {
                list.reduce(0) { n, e in
                    guard let r = e.taxRefund?.estimatedRefund, r.currency == currency else { return n }
                    return n + r.amount
                }
            }
            let below = expenses.filter(belowThreshold)
            let expected = sum(expenses.filter { !belowThreshold($0) })
            return Carry(passportMemberID: g.passportMemberId, expenses: expenses, expected: expected,
                         conditional: sum(below), currency: currency)
        }
    }

    private static func belowThreshold(_ e: Expense) -> Bool {
        e.taxRefund?.hints.contains { if case .case1 = $0 { true } else { false } } ?? false
    }
}
