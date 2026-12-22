import Foundation

/// 改旅行日期时，落在新的日期之外的内容（iOS 03 第二部分 B）。服务端只说 `date_outside_book`，不说是哪几天，App 自己
/// 照它的规矩（backend books/settings.go 的 checkContentDates）去找：日程、路段、手记、挂在这一天的页面、配图、写了的城市和
/// 标题，还有住宿的退房日，没选中的备选也算。每次都重新读，别人刚加的也在里面。
struct OutsideTrip: Equatable, Sendable {
    struct Day: Equatable, Sendable, Identifiable {
        let date: String
        var what: [String]
        var id: String { date }
    }

    let start: String
    let end: String
    var days: [Day]
    /// 有几处没读到：单子可能不全。
    var partly = false
    /// 有定下来了的备选住宿：定之前这一项自己的住宿日期服务端留着、也算，但接口里看不到。
    var hidden = false

    /// 上面那一句。一天都没找到时说还有内容在外面，不给一张空单子。
    var headline: String {
        let from = DateText.dayLabel(start), to = DateText.dayLabel(end)
        return days.isEmpty ? Copy.ios.dates.outsideUnknown(from, to) : Copy.ios.dates.outside(from, to)
    }

    /// 一次读几天。
    static let atOnce = 4

    /// `book`：服务端拒绝时的那一版，日期从它来。
    static func find(book: Book, start: String, end: String, api: APIClient) async -> OutsideTrip {
        let bookID = book.id, all = DateText.range(book.startDate, book.endDate)
        var out = OutsideTrip(start: start, end: end, days: [])
        var found: [String: [String]] = [:]
        // 往前收了最后一天，留下的日子里的住宿也可能到那之后才退房；没往前收就不用看留下的日子。
        let wanted = all.filter { $0 < start || $0 > end || end < book.endDate }
        for i in stride(from: 0, to: wanted.count, by: atOnce) {
            await withTaskGroup(of: (String, Look).self) { group in
                for date in wanted[i..<min(i + atOnce, wanted.count)] {
                    group.addTask { (date, await look(date, inside: date >= start && date <= end, end: end, bookID, api)) }
                }
                for await (date, look) in group {
                    if !look.what.isEmpty { found[date] = look.what }
                    if look.missed { out.partly = true }
                    if look.hidden { out.hidden = true }
                }
            }
        }
        do {
            let pages = try await api.call { try await $0.listPages(path: .init(bookId: bookID)).ok.body.json }
            for p in pages.items {
                guard let date = p.pinnedDate, date < start || date > end else { continue }
                found[date, default: []].append(Copy.ios.dates.page(p.title))
            }
        } catch {
            out.partly = true
        }
        out.days = found.map { Day(date: $0.key, what: $0.value) }.sorted { $0.date < $1.date }
        return out
    }

    private struct Look: Sendable {
        var what: [String] = []
        var missed = false
        var hidden = false
    }

    private static func look(_ date: String, inside: Bool, end: String, _ bookID: String, _ api: APIClient) async -> Look {
        var out = Look()
        do {
            let day = try await api.call { try await $0.getDay(path: .init(bookId: bookID, date: date)).ok.body.json }
            out.what = inside ? lateStays(day.items, end: end) : contents(day)
            out.hidden = inside && day.items.contains { $0.chosenCandidateId != nil && $0._type == .stay }
        } catch {
            out.missed = true
        }
        guard !inside else { return out }
        do {
            let n = try await api.call { try await $0.listJournals(path: .init(bookId: bookID, date: date)).ok.body.json }.entries.count
            if n > 0 { out.what.append(Copy.ios.dates.journals(n)) }
        } catch {
            out.missed = true
        }
        return out
    }

    /// 新的日期之外的一天里有什么。
    static func contents(_ day: DayDetail) -> [String] {
        let t = Copy.ios.dates.self
        var out: [String] = []
        if !day.items.isEmpty { out.append(t.items(day.items.count)) }
        if !day.legs.isEmpty { out.append(t.legs(day.legs.count)) }
        if day.day.city != nil || day.day.title != nil { out.append(t.dayInfo) }
        if day.day.photoId != nil || !(day.day.photoIds ?? []).isEmpty { out.append(t.photos) }
        return out
    }

    /// 日期还在里面，退房日却在外面的住宿。
    static func lateStays(_ items: [Item], end: String) -> [String] {
        let t = Copy.ios.dates.self
        return items.flatMap { item in
            let own = item.stay.map { $0.checkOutDate > end ? [t.stay(item.title, DateText.dayLabel($0.checkOutDate))] : [] } ?? []
            return own + ItemForm.otherStays(item).filter { $0.stay.checkOutDate > end }
                .map { t.option($0.name, DateText.dayLabel($0.stay.checkOutDate)) }
        }
    }
}
