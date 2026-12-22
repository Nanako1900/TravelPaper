import Foundation

/// 阅读页的纯函数（网页 features/book/readerLogic.ts）：封面、总览和每一天显示什么。
enum ReaderLogic {
    /// 第一天到最后一天之间几晚。
    static func nights(_ start: String, _ end: String) -> Int { max(0, DateText.daysBetween(start, end)) }

    /// 经过的城市，按到的次序，连着的几天只写一次：雾川 → 星原。
    static func route(_ cities: [String?]) -> [String] {
        cities.reduce(into: []) { out, city in
            if let city, !city.isEmpty, out.last != city { out.append(city) }
        }
    }

    struct NightStay: Equatable, Sendable {
        let date: String
        /// 没定时为 nil。
        let title: String?
    }

    /// 每晚住哪（最后一天不算）。
    static func staysByNight(_ days: [ReaderBook.Day]) -> [NightStay] {
        days.dropLast().map { NightStay(date: $0.date, title: $0.stayTitle.flatMap { $0.isEmpty ? nil : $0 }) }
    }

    enum End: Equatable, Sendable { case stay, item }

    enum DayEntry: Equatable, Sendable, Identifiable {
        case item(Item)
        case leg(Leg, from: End, to: End)

        var id: String {
            switch self {
            case .item(let item): item.id
            case .leg(let leg, _, _): "leg-\(leg.fromItemId ?? "")-\(leg.toItemId ?? "")"
            }
        }
    }

    /// 一天读下来的次序：各项之间插着怎么过去，两头是从住处出发、回住处。两头对不上的路段不显示。
    static func sequence(items: [Item], legs: [Leg]) -> [DayEntry] {
        func leg(_ from: String?, _ to: String?) -> Leg? { legs.first { $0.fromItemId == from && $0.toItemId == to } }
        guard let first = items.first, let last = items.last else { return [] }
        var out: [DayEntry] = []
        if let start = leg(nil, first.id) { out.append(.leg(start, from: .stay, to: .item)) }
        for (i, item) in items.enumerated() {
            out.append(.item(item))
            if i + 1 < items.count, let between = leg(item.id, items[i + 1].id) {
                out.append(.leg(between, from: .item, to: .item))
            }
        }
        if let end = leg(last.id, nil) { out.append(.leg(end, from: .item, to: .stay)) }
        return out
    }

    /// 挂在某一天的页面排进那一天，其余的是「自由页面」这一章（挂的日子已经不在行程里的也算）。
    static func splitPages(_ pages: [ReaderBook.Page], dates: [String])
        -> (byDate: [String: [ReaderBook.Page]], free: [ReaderBook.Page]) {
        let known = Set(dates)
        var byDate: [String: [ReaderBook.Page]] = [:], free: [ReaderBook.Page] = []
        for page in pages {
            if let date = page.pinnedDate, known.contains(date) { byDate[date, default: []].append(page) } else { free.append(page) }
        }
        return (byDate, free)
    }

    static func isEmpty(_ book: ReaderBook) -> Bool {
        book.pages.isEmpty && book.days.allSatisfy { $0.items.isEmpty && $0.journals.isEmpty }
    }

    /// 备注按空行分段，每段去掉首尾空白（网页 `split(/\n\s*\n/)`）。
    static func paragraphs(_ note: String) -> [String] {
        note.split(separator: #/\n\s*\n/#, omittingEmptySubsequences: false)
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
    }
}

/// 目录跳到的地方（网页 readerLogic.ts 的 anchor）。
enum ReaderAnchor: Hashable {
    case overview
    case day(String)
    case page(String)

    var identifier: String {
        switch self {
        case .overview: "reader.overview"
        case .day(let date): "reader.day.\(date)"
        case .page(let id): "reader.page.\(id)"
        }
    }
}

/// 网页 copy/book.ts 里带判断的几句（导出的只有其中一个分支）。
enum ReaderCopy {
    static let r = Copy.book.reader.self

    static func dayMeta(_ day: ReaderBook.Day) -> String {
        let label = DateText.dayLabel(day.date)
        return day.city.flatMap { $0.isEmpty ? nil : r.dayMeta(label, $0) } ?? label
    }

    static func versionFinal(_ date: String, changes: Int) -> String {
        changes == 0 ? Copy.ios.reader.versionFinalNone(date) : r.versionFinal(date, changes)
    }

    static func ticket(_ t: Components.Schemas.Transport) -> String {
        guard let number = t.number, !number.isEmpty else { return Copy.ios.reader.ticketNoNumber(t.from, t.to, t.service) }
        return r.ticket(t.from, t.to, t.service, number)
    }

    static func ticketTimes(_ t: Components.Schemas.Transport) -> String? {
        let dep = t.departTime.map(DateText.clockText), arr = t.arriveTime.map(DateText.clockText)
        switch (dep, arr) {
        case (let dep?, let arr?): return r.ticketTimes(dep, arr)
        case (let dep?, nil): return Copy.ios.route.ticket.departs(dep)
        case (nil, let arr?): return Copy.ios.route.ticket.arrives(arr)
        case (nil, nil): return nil
        }
    }

    /// 「从住处出发 · 步行 · 约 10 分钟」。
    static func leg(_ leg: Leg, from: ReaderLogic.End, to: ReaderLogic.End) -> String {
        let name = Copy.ui.leg.modes[leg.mode.rawValue]
        let mode = leg.line.flatMap { $0.isEmpty ? nil : "\(name) · \($0)" } ?? name
        let end = from == .stay ? r.fromStay : to == .stay ? r.toStay : nil
        return [end, leg.minutes.map { r.leg(mode, Copy.ui.leg.minutes($0)) } ?? mode].compactMap { $0 }
            .joined(separator: " · ")
    }

    /// 目录里一天的那一行，在「第 n 天」后面。
    static func tocDay(_ day: ReaderBook.Day) -> String {
        [DateText.dayLabel(day.date), day.city, day.title].compactMap { $0 }.filter { !$0.isEmpty }.joined(separator: " · ")
    }
}
