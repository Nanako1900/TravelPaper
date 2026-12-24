import Foundation

/// 路上的今天，对「我」来说是什么样：下一站、要出示的、今晚住哪都只看我参加的（产品设计 §5.3）。
/// 页面只照它画，所以两位同行人各看到什么可以直接测。
struct TodayPlan {
    /// 今天要出示的一条：一项预订，或者没有预订、但挂了凭证的一项安排。
    struct ToShow: Identifiable, Equatable {
        let item: Item
        let booking: Booking?
        var id: String { booking?.id ?? item.id }
        var title: String { booking?.title ?? item.title }
        var confirmation: String? { booking?.confirmationNo ?? item.transport?.reservationNo }
        var vouchers: [String] { DetailFacts.voucherIDs(item, booking: booking) }
        /// 点开是凭证；没有凭证进这一项。
        var link: BookLink { vouchers.isEmpty ? .item(date: item.date, id: item.id) : .vouchers(vouchers) }
    }

    /// 今晚住的地方。`item` 是 nil：只知道名字（入住那天还没读到）。
    struct Stay: Equatable {
        let id: String
        let name: String
        let item: Item?
        let booking: Booking?
        var confirmation: String? { booking?.confirmationNo ?? item?.stay?.confirmationNo }
        var vouchers: [String] { item.map { DetailFacts.voucherIDs($0, booking: booking) } ?? booking?.attachmentIds ?? [] }
        var link: BookLink {
            vouchers.isEmpty ? item.map { .item(date: $0.date, id: $0.id) } ?? .itemByID(id) : .vouchers(vouchers)
        }
    }

    /// 没有下一站时说哪一句。
    enum Rest: Equatable { case empty, notMine, untimed, done }

    let mine: [Item]
    /// 今天有我没参加的安排：这时才有「我参加的 / 全部」。
    let isSplit: Bool
    let position: TodayLogic.DayPosition
    let next: Item?
    let leg: Leg?
    let rest: Rest
    let toShow: [ToShow]
    let stay: Stay?

    /// `earlier`：读到的前几天。住处的那一项在入住那天，不在今天里。
    init(detail: DayDetail, earlier: [DayDetail] = [], bookings: [Booking], me: String, clock: String) {
        let items = detail.items
        let mine = items.filter { TodayLogic.joins($0, me) }
        self.mine = mine
        isSplit = mine.count < items.count
        let position = TodayLogic.nowAndNext(mine, clock: clock)
        self.position = position
        next = mine.first { $0.id == position.nextID }
        leg = position.nextID.flatMap { TodayLogic.legTo(detail.legs, items: items, itemID: $0, me: me) }
        rest = items.isEmpty ? .empty : mine.isEmpty ? .notMine
            : TodayLogic.untimedLeft(mine, clock: clock) ? .untimed : .done
        let stay = Self.stay(detail, earlier: earlier, bookings: bookings, me: me)
        self.stay = stay
        toShow = mine.filter { $0.id != stay?.id }.flatMap { item -> [ToShow] in
            let its = bookings.filter { $0.itemId == item.id }
            if its.isEmpty { return item.attachmentIds.isEmpty ? [] : [ToShow(item: item, booking: nil)] }
            return its.filter { $0.status != .dropped }.map { ToShow(item: item, booking: $0) }
        }
    }

    /// 服务端给的「当晚的住处」只有一个。分开住时它可能不是我的：换成我参加的、今晚还没退房的那一项；没有就是没写。
    private static func stay(_ detail: DayDetail, earlier: [DayDetail], bookings: [Booking], me: String) -> Stay? {
        guard let id = detail.day.stayItemId else { return nil }
        let known = detail.items + earlier.flatMap(\.items)
        var item = known.first { $0.id == id }
        if let found = item, !TodayLogic.joins(found, me) {
            item = known.first { other in
                guard let stay = other.stay, TodayLogic.joins(other, me) else { return false }
                return stay.checkInDate <= detail.day.date && detail.day.date < stay.checkOutDate
            }
            if item == nil { return nil }
        }
        guard let name = item.map({ $0.place?.name ?? $0.title }) ?? detail.day.stayTitle else { return nil }
        let stayID = item?.id ?? id
        return Stay(id: stayID, name: name, item: item,
                    booking: bookings.first { $0.itemId == stayID && $0.status != .dropped })
    }

    /// 为了知道今晚住处的那一项，还要读哪几天：住进去的那天；那一项不是我的，就把前面几天都读了找我的。
    static func daysForStay(_ detail: DayDetail, days: [DaySummary], loaded: [DayDetail], me: String) -> [String] {
        let today = detail.day.date
        guard let id = detail.day.stayItemId else { return [] }
        if let item = (detail.items + loaded.flatMap(\.items)).first(where: { $0.id == id }) {
            return TodayLogic.joins(item, me) ? [] : days.map(\.date).filter { $0 < today }
        }
        return days.first { $0.stayItemId == id }.map { $0.date < today ? [$0.date] : [] } ?? []
    }
}

/// 当天就到期的提醒：在「下一站」上面留一行。
enum DueToday {
    static func items(_ all: [Attention], today: String) -> [Attention] {
        all.filter { a in
            switch a.kind {
            case .bookingDue, .decisionDue, .freeCancelDue: a.date == today
            default: false
            }
        }
    }
}
