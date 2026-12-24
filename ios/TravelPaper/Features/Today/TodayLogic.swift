import Foundation

/// 今天页的纯函数，照网页 pages/today/{dayPosition,routeSegments,myTurn}.ts、lib/attention.ts、
/// features/ledger/taxRefund/departure.ts 和 features/ledger/people.ts。「下一站」比网页多认时段、只看我参加的
/// （iOS 03 第二部分 A）。测试在 TodayTests、TodayPlanTests。
enum TodayLogic {
    // MARK: - 路上：现在在哪一项

    struct DayPosition: Equatable {
        /// 正在进行的一项：最后一个已经开始的（写了结束、已经结束的不算）。
        var currentID: String?
        /// 下一个还没开始的。
        var nextID: String?
    }

    /// 时段没有准点。后面写了钟点的一项还剩这么多分钟时，「下一站」让给它。
    static let handOver = 30

    /// `clock` 是目的地的钟点 `HH:MM`，`items` 按这一天的次序。写了钟点的照钟点。只写了时段的（「上午」「傍晚」）
    /// 不知道几点动身，所以到这个时段过完之前都算下一站，除非排在它后面的已经开始了，或者后面写了钟点的那一项
    /// 不到半小时了：这时它算「现在」。什么都没写的既不是「现在」也不是「下一站」。
    static func nowAndNext(_ items: [Item], clock: String) -> DayPosition {
        let now = TimeOrder.minutes(clock)
        func start(_ item: Item) -> Int? { item.time.start.map(TimeOrder.minutes) }
        let started = items.lastIndex { start($0).map { $0 <= now } ?? false }
        var position = DayPosition()
        if let started, items[started].time.end.map({ TimeOrder.minutes($0) > now }) ?? true {
            position.currentID = items[started].id
        }
        for (i, item) in items.enumerated() {
            if let start = start(item) {
                if start > now, position.nextID == nil { position.nextID = item.id }
            } else if let label = item.time.periodLabel, i > started ?? -1, now < TimeOrder.periodOver(label) {
                if let following = items[(i + 1)...].compactMap(start).first(where: { $0 > now }), following - now <= handOver {
                    position.currentID = item.id
                } else if position.nextID == nil {
                    position.nextID = item.id
                }
            }
        }
        return position
    }

    /// 没有下一站了，但后面还有没写时间的（按顺序走）；都没有就是走完了。
    static func untimedLeft(_ items: [Item], clock: String) -> Bool {
        let now = TimeOrder.minutes(clock)
        let started = items.lastIndex { $0.time.start.map { TimeOrder.minutes($0) <= now } ?? false } ?? -1
        return items.indices.contains { $0 > started && items[$0].time.isNone }
    }

    /// 我参加的（产品设计 §5.3）。没写谁去的算所有人都去。
    static func joins(_ item: Item, _ me: String) -> Bool {
        item.participantIds.isEmpty || item.participantIds.contains(me)
    }

    /// 通往某一项的路段。从一项我没去的安排出发的那一段不是我要走的，不算。
    static func legTo(_ legs: [Leg], items: [Item], itemID: String, me: String) -> Leg? {
        let others = Set(items.filter { !joins($0, me) }.map(\.id))
        return legs.first { leg in leg.toItemId == itemID && !(leg.fromItemId.map(others.contains) ?? false) }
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
            // 给我的那句是 App 自己的说法；转给全体的整句照网页。
            return a.meantFor == nil ? Copy.ios.attention.bookingOverdue(subject, date ?? "")
                : withAssignee(Copy.attention.booking_overdue(subject, date ?? ""), a, nameOf)
        case .bookingDue: return withAssignee(date.map { Copy.attention.booking_due(subject, $0) }
            ?? Copy.ios.attention.bookingDueSoon(subject), a, nameOf)
        case .decisionDue: return date.map { Copy.attention.decision_due(subject, $0) }
            ?? Copy.ios.attention.decisionDueOpen(subject)
        case .freeCancelDue: return withAssignee(date.map { Copy.attention.free_cancel_due(subject, $0) }
            ?? Copy.ios.attention.freeCancelDueSoon(subject), a, nameOf)
        case .saleOpens: return withAssignee(date.map { Copy.attention.sale_opens(subject, $0) }
            ?? Copy.ios.attention.saleOpensSoon(subject), a, nameOf)
        case .transferToConfirm:
            return a.meantFor.map { Copy.attention.transfer_to_confirm_for(who, assigneeName($0, nameOf)) }
                ?? Copy.attention.transfer_to_confirm(who)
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

    /// 转给了全体的，写明原来是谁的；本来就给我的不变。
    private static func withAssignee(_ text: String, _ a: Attention, _ nameOf: (String) -> String?) -> String {
        switch a.meantFor {
        case nil: text
        case .nobody: Copy.attention.unclaimed(text)
        case .member?: Copy.attention.reassigned(text, assigneeName(a.meantFor, nameOf))
        }
    }

    private static func assigneeName(_ who: Attention.MeantFor?, _ nameOf: (String) -> String?) -> String {
        guard case .member(let id) = who else { return Copy.attention.someoneElse }
        return nameOf(id) ?? Copy.attention.someoneElse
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
