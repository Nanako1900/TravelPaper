import Foundation

typealias Candidate = Components.Schemas.Candidate
typealias DayCheck = Components.Schemas.DayCheck
typealias AlbumSummary = Components.Schemas.AlbumSummary
typealias BookCompleteness = Components.Schemas.BookCompleteness
typealias CompletenessIssue = Components.Schemas.CompletenessIssue

extension ItemTime {
    /// 时段的名字（只有 period 有）。
    var periodLabel: String? {
        if case .case3(let t) = self { return t.label }
        return nil
    }

    var isNone: Bool {
        if case .case4 = self { return true }
        return false
    }

    /// 网页 lib/time.ts 的 formatItemTime：左边那一列（或详情里）怎么写时间。
    var formatted: (primary: String, secondary: String?) {
        switch self {
        case .case1(let t): (DateText.clockText(t.start), nil)
        case .case2(let t): (DateText.clockText(t.start), DateText.clockText(t.end))
        case .case3(let t): (t.label, nil)
        case .case4, .UnknownVariant: ("", nil)
        }
    }
}

/// 网页 features/itinerary/timeOrder.ts：只写了时段的一项在列表里排在更晚的钟点后面时，标出来（不改顺序）。
enum TimeOrder {
    /// 时段名对应的参考时刻（整个名字、去掉空白，英文不分大小写）。
    private static let reference: [([String], String)] = [
        (["凌晨", "pre-dawn"], "03:00"),
        (["清晨", "dawn"], "06:00"),
        (["早上", "early", "早晨", "早饭", "早餐", "breakfast"], "08:00"),
        (["上午", "morning"], "09:00"),
        (["中午", "noon", "午饭", "午餐", "lunch"], "12:00"),
        (["下午", "afternoon", "下午茶"], "15:00"),
        (["傍晚", "dusk", "黄昏"], "18:00"),
        (["晚上", "evening", "夜", "晚饭", "晚餐", "dinner"], "20:00"),
        (["深夜", "night"], "23:00"),
    ]

    static func periodReference(_ label: String) -> String? {
        let key = label.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return reference.first { $0.0.contains(key) }?.1
    }

    /// 一项在一天里的位置，可以排序的文字：钟点或认识的时段在前，自定的时段其次，没写时间最后。
    static func orderKey(_ time: ItemTime) -> String {
        switch time {
        case .case1(let t): "0 \(t.start)"
        case .case2(let t): "0 \(t.start)"
        case .case3(let t): periodReference(t.label).map { "0 \($0)" } ?? "1"
        case .case4, .UnknownVariant: "2"
        }
    }

    /// 时段通常在几点结束，按名字里常见的字（先看更具体的）。
    private static let ends: [([String], Int)] = [
        (["凌晨"], 6),
        (["清晨", "早上", "早晨", "早饭", "早餐"], 9),
        (["上午"], 12),
        (["中午", "午饭", "午餐"], 14),
        (["下午"], 18),
        (["傍晚", "黄昏"], 19),
        (["晚上", "晚饭", "晚餐", "夜"], 24),
    ]

    static func periodEndHour(_ label: String) -> Int? {
        ends.first { words, _ in words.contains { label.contains($0) } }?.1
    }

    /// 这个时段几点过完，给今天页判断「还算不算下一站」用（分钟）。认识的名字按参考时刻对应的那一段（英文也认），
    /// 自己起的名字看里面常见的字，都认不出就到半夜。
    static func periodOver(_ label: String) -> Int {
        let hour = switch periodReference(label) {
        case "03:00": 6
        case "06:00": 9
        case "08:00": 10
        case "09:00": 12
        case "12:00": 14
        case "15:00": 18
        case "18:00": 20
        case "20:00", "23:00": 24
        default: periodEndHour(label) ?? 24
        }
        return hour * 60
    }

    static func minutes(_ hhmm: String) -> Int {
        let parts = hhmm.split(separator: ":")
        return (Int(parts.first ?? "0") ?? 0) * 60 + (Int(parts.dropFirst().first ?? "0") ?? 0)
    }

    /// 排在比自己的时段更晚的钟点之后的那些项：项的标识 → 列在它前面的最晚钟点（"18:00"）。
    static func periodsOutOfOrder(_ items: [(id: String, time: ItemTime)]) -> [String: String] {
        var out: [String: String] = [:]
        var latest: String?
        for item in items {
            if let start = item.time.start {
                if latest.map({ minutes(start) > minutes($0) }) ?? true { latest = start }
            } else if let label = item.time.periodLabel, let latest, let end = periodEndHour(label),
                      minutes(latest) >= end * 60 {
                out[item.id] = latest
            }
        }
        return out
    }
}

/// 一个状态标签：颜色和字（网页 itemTags.ts 的 Tag）。
struct ItemTag: Equatable, Hashable, Sendable {
    let tone: StatusTag.Tone
    let text: String

    var view: StatusTag { StatusTag(text: text, tone: tone) }
}

/// 网页 pages/itinerary/itemTags.ts：时间线和详情上的标签。
enum ItemTags {
    /// 预订的状态（琥珀 = 要办，绿 = 办完了）。
    static func booking(_ item: Item, _ booking: Booking?, me: String, members: [Member]) -> ItemTag? {
        let t = Copy.itinerary.tags.self
        guard let booking else { return item.needsBooking ? ItemTag(tone: .attention, text: t.todo) : nil }
        switch booking.status {
        case .booked: return ItemTag(tone: .done, text: t.booked)
        case .dropped: return ItemTag(tone: .neutral, text: t.dropped)
        case .unknownValue: return ItemTag(tone: .neutral, text: Copy.ios.unknown.value)
        case .todo:
            guard let who = booking.assigneeMemberId else { return ItemTag(tone: .attention, text: t.todoUnclaimed) }
            if who == me { return ItemTag(tone: .attention, text: t.todoMine) }
            let name = members.first { $0.id == who }?.name
            return ItemTag(tone: .attention, text: name.map { t.todoBy($0) } ?? t.todo)
        }
    }

    /// 不是所有人都去时：「只有 阿树、团团 去」。
    static func who(_ item: Item, members: [Member]) -> ItemTag? {
        let ids = item.participantIds
        guard !ids.isEmpty else { return nil }
        let active = members.filter { $0.status == .active }
        if active.allSatisfy({ ids.contains($0.id) }) { return nil }
        let names = members.filter { ids.contains($0.id) }.map(\.name)
        guard !names.isEmpty else { return nil }
        return ItemTag(tone: .neutral, text: Copy.itinerary.tags.who(names.joined(separator: Copy.itinerary.nameSep)))
    }

    /// 「待定 · 3 个备选 · 12/30前决定」；定下了或没有备选时为 nil。`today` 是书所在地的今天，用来判断过期。
    static func undecided(_ item: Item, today: String?) -> ItemTag? {
        guard item.undecided == true, let candidates = item.candidates else { return nil }
        let c = Copy.candidates.self
        var parts = [c.tag(candidates.count)]
        if let by = item.decideBy {
            let day = DateText.monthDay(by)
            parts.append(today.map { by < $0 } == true ? c.overdue(day) : c.by(day))
        }
        return ItemTag(tone: .attention, text: parts.joined(separator: c.sep))
    }

    /// 时间线上的一条：待定、预订（预订还没读到时先不说，免得错说「待订」）、谁去、重点。
    static func tags(_ item: Item, booking: Booking?, me: String, members: [Member], bookingsKnown: Bool = true,
                     today: String? = nil) -> [ItemTag] {
        var tags = [
            undecided(item, today: today),
            bookingsKnown ? self.booking(item, booking, me: me, members: members) : nil,
            who(item, members: members),
        ].compactMap { $0 }
        if item.highlight { tags.append(ItemTag(tone: .neutral, text: Copy.itinerary.tags.highlight)) }
        return tags
    }

    /// 详情的页头：类型、待定、重点、预订、谁去（网页 ItemDetail 的 headTags）。
    static func head(_ item: Item, booking: Booking?, me: String, members: [Member], bookingsKnown: Bool,
                     today: String?) -> [ItemTag] {
        [
            ItemTag(tone: .neutral, text: Copy.itinerary.types[item._type.rawValue]),
            undecided(item, today: today),
            item.highlight ? ItemTag(tone: .neutral, text: Copy.itinerary.tags.highlight) : nil,
            bookingsKnown ? Self.booking(item, booking, me: me, members: members) : nil,
            who(item, members: members),
        ].compactMap { $0 }
    }
}

/// 网页文案里带判断的函数（itinerary.checks、completeness.undecided、candidates.choose、album.entry、
/// itemDetail.photos.open、itinerary.day.heading、itemDetail.time）：其他分支在 copy-ios.json，照网页的判断拼。
enum ItineraryCopy {
    /// itinerary.checks：分钟数是 nil 或 0 时用不带数的说法。
    static func check(_ check: DayCheck) -> String {
        let minutes = check.minutes.flatMap { $0 == 0 ? nil : $0 }
        switch check.kind {
        case .tightConnection:
            return minutes.map { Copy.itinerary.checks.tight_connection($0) } ?? Copy.ios.itinerary.tightConnectionPlain
        case .longTransit:
            return minutes.map { Copy.itinerary.checks.long_transit($0) } ?? Copy.ios.itinerary.longTransitPlain
        case .lateReturn:
            return Copy.itinerary.checks.late_return
        case .unknownValue:
            return Copy.ios.unknown.notice
        }
    }

    /// itinerary.day.heading：有标题时「12/10 周四 · 到雾川」，没有时只写日期。
    static func dayHeading(_ date: String, title: String?) -> String {
        let label = DateText.dayLabel(date)
        guard let title, !title.isEmpty else { return label }
        return Copy.itinerary.day.heading(label, title)
    }

    /// itemDetail.time：有结束时刻时「15:30–17:00」。
    static func time(_ time: ItemTime) -> String {
        let t = time.formatted
        return t.secondary.map { Copy.itemDetail.time(t.primary, $0) } ?? t.primary
    }

    /// completeness.undecided：没有截止日期时只说「还没定」。
    static func undecided(_ what: String, date: String?) -> String {
        date.map { Copy.completeness.undecided(what, $0) } ?? Copy.ios.completeness.undecidedNoDate(what)
    }

    /// candidates.choose：住处和吃饭说「定下这家」，其余「定下这个」。
    static func choose(_ type: Components.Schemas.ItemType) -> String {
        type == .stay || type == .food ? Copy.ios.candidates.chooseThisPlace : Copy.ios.candidates.chooseThis
    }

    /// itemDetail.photos.open：只有一张时「看大图」。
    static func openPhoto(_ n: Int, of total: Int) -> String {
        total > 1 ? Copy.ios.itemDetail.photoOpenNth(n, total) : Copy.ios.itemDetail.photoOpen
    }

    /// album.entry.thisDay / here：没有照片时不写张数。
    static func albumThisDay(_ n: Int) -> String { n > 0 ? Copy.ios.album.thisDayCount(n) : Copy.ios.album.thisDay }
    static func albumHere(_ n: Int) -> String { n > 0 ? Copy.ios.album.hereCount(n) : Copy.ios.album.here }
}

enum ItineraryLogic {
    /// 行程打开在哪一天（网页 DaysIndexRedirect）：路上是目的地的今天，其余是第一天。
    /// 要的日期不在这本书里时也回到这一天。
    static func defaultDate(dates: [String], requested: String?, today: String?, during: Bool) -> String? {
        if let requested, dates.contains(requested) { return requested }
        if during, let today, dates.contains(today) { return today }
        return dates.first
    }

    /// 定下、改选、撤回后这一项马上的样子（网页 optimisticChoice）；服务端的回答再换掉它，失败时放回原来的。
    static func optimisticChoice(_ item: Item, _ candidate: Candidate?) -> Item {
        var next = item
        guard let candidate else {
            next.undecided = true
            next.chosenCandidateId = nil
            return next
        }
        next.title = candidate.name
        next.place = candidate.place
        next.estimate = candidate.estimate
        next.estimatePerPerson = candidate.estimatePerPerson
        next.links = candidate.links
        next.note = candidate.note
        next.undecided = false
        next.chosenCandidateId = candidate.id
        return next
    }

    /// 把一项换成新的版本（同一天里同一个标识）。
    static func replacing(_ item: Item, in day: DayDetail) -> DayDetail {
        var day = day
        day.items = day.items.map { $0.id == item.id ? item : $0 }
        return day
    }
}
