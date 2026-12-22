import Foundation

/// 详情里带标签的一行（网页 detailFacts.ts 的 Fact）。只有填了的才有，不出现「未填写」。
struct Fact: Equatable, Hashable, Sendable {
    let label: String
    let value: String
    /// 时刻和数字：等宽数字。
    var tabular = false
    /// 在柜台上要念出来的号码：可以复制。
    var copyable = false
}

/// 网页 pages/itinerary/detailFacts.ts 与 lib/maps.ts 里详情用到的部分。
enum DetailFacts {
    private static func fact(_ label: String, _ value: String?, tabular: Bool = false, copyable: Bool = false) -> Fact? {
        guard let v = value?.trimmingCharacters(in: .whitespacesAndNewlines), !v.isEmpty else { return nil }
        return Fact(label: label, value: v, tabular: tabular, copyable: copyable)
    }

    private static func dayAndTime(_ date: String, _ time: String?, _ words: (String) -> String) -> String {
        guard let time else { return DateText.dayLabel(date) }
        return "\(DateText.dayLabel(date)) \(words(DateText.clockText(time)))"
    }

    private static func nonEmpty(_ s: String?) -> String? {
        guard let s, !s.isEmpty else { return nil }
        return s
    }

    /// 住宿：入住、退房（日期和时刻）、房型和人数、确认号。
    static func stay(_ stay: Components.Schemas.Stay?) -> [Fact] {
        guard let stay else { return [] }
        let t = Copy.itemDetail.stay.self
        let room = [nonEmpty(stay.room), stay.guests.flatMap { $0 > 0 ? t.guests($0) : nil }]
            .compactMap { $0 }.joined(separator: " · ")
        return [
            fact(t.checkIn, dayAndTime(stay.checkInDate, stay.checkInTime) { t.from($0) }, tabular: true),
            fact(t.checkOut, dayAndTime(stay.checkOutDate, stay.checkOutTime) { t.until($0) }, tabular: true),
            fact(t.room, room),
            fact(t.confirmation, stay.confirmationNo, copyable: true),
        ].compactMap { $0 }
    }

    /// 交通：班次、出发到达、座席、人数、票价、预约号、座位、取票。
    static func transport(_ tr: Components.Schemas.Transport?, book: MoneyBook) -> [Fact] {
        guard let tr else { return [] }
        let t = Copy.itemDetail.transport.self
        let service = [nonEmpty(tr.service), nonEmpty(tr.number)].compactMap { $0 }.joined(separator: " ")
        return [
            fact(t.service, service),
            fact(t.depart, tr.departTime.map(DateText.clockText), tabular: true),
            fact(t.arrive, tr.arriveTime.map(DateText.clockText), tabular: true),
            fact(t.seatClass, tr.seatClass),
            fact(t.pax, tr.pax > 0 ? t.paxValue(tr.pax) : nil),
            fact(t.fare, tr.fare.map { "\(t.farePerPerson) \(MoneyFormat.format($0.value, book: book))" }, tabular: true),
            fact(t.reservation, tr.reservationNo, copyable: true),
            fact(t.seats, tr.seats),
            fact(t.pickup, tr.pickup),
        ].compactMap { $0 }
    }

    /// 预订：谁订（还没订时）、截止（还没订时）、免费取消到、已付、预订码。
    static func booking(_ booking: Booking, me: String, members: [Member], book: MoneyBook) -> [Fact] {
        let t = Copy.itemDetail.booking.self
        var owner: String?
        if booking.status == .todo {
            if let who = booking.assigneeMemberId {
                owner = who == me ? Copy.common.you : members.first { $0.id == who }?.name
            } else {
                owner = t.unclaimed
            }
        }
        return [
            fact(t.owner, owner),
            fact(t.due, booking.status == .todo ? booking.dueDate.map(DateText.dayLabel) : nil, tabular: true),
            fact(t.freeCancel, booking.freeCancelUntil.map(DateText.dayLabel), tabular: true),
            fact(t.paid, booking.paid.map { MoneyFormat.format($0.value, book: book) }, tabular: true),
            fact(t.confirmation, booking.confirmationNo, copyable: true),
        ].compactMap { $0 }
    }

    /// 这一项的预订：它自己的 `booking_id`，或者指向它的那个预订。
    static func bookingOf(_ item: Item, in bookings: [Booking]) -> Booking? {
        bookings.first { $0.id == item.bookingId } ?? bookings.first { $0.itemId == item.id }
    }

    /// 去下一站怎么走（这一天写了的话）；路段的终点是那晚的住处时 `to` 是「回住处」。
    static func nextLeg(_ item: Item, dayItems: [Item], legs: [Leg]) -> (leg: Leg, to: String)? {
        guard let leg = legs.first(where: { $0.fromItemId == item.id }) else { return nil }
        guard let toID = leg.toItemId else { return (leg, Copy.route.stayEnd) }
        return dayItems.first { $0.id == toID }.map { (leg, $0.title) }
    }

    /// 这一项和它的预订的凭证，预订的在前，不重复。
    static func voucherIDs(_ item: Item, booking: Booking?) -> [String] {
        var seen = Set<String>()
        return ((booking?.attachmentIds ?? []) + item.attachmentIds).filter { seen.insert($0).inserted }
    }

    /// 主图在前，其余照原来的顺序。
    static func orderedPhotoIDs(_ ids: [String]?, main: String?) -> [String] {
        let ids = ids ?? []
        guard let main, ids.contains(main) else { return ids }
        return [main] + ids.filter { $0 != main }
    }

    /// 只有 http(s) 的地址会画成链接（AGENTS.md 红线 7）。
    static func safeHTTPURL(_ raw: String?) -> URL? {
        guard let raw = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty,
              let url = URL(string: raw), let scheme = url.scheme?.lowercased(),
              scheme == "http" || scheme == "https", url.host() != nil else { return nil }
        return url
    }

    /// 存下来的地图链接值不值得画：Google 的 Maps URLs 链接要带齐必需的部分（搜索要 query，路线要 destination，
    /// 路段还要 origin）。其他 http(s) 链接（分享短链等）看不出来，照样留着。
    static func isCompleteMapsURL(_ raw: String?, needsOrigin: Bool = false) -> Bool {
        guard let url = safeHTTPURL(raw), let parts = URLComponents(url: url, resolvingAgainstBaseURL: false) else {
            return false
        }
        let host = (url.host() ?? "").lowercased()
        let google = host.wholeMatch(of: #/(?:(?:www|maps)\.)?google\.(?:com|[a-z]{2})(?:\.[a-z]{2})?/#) != nil
        func value(_ name: String) -> String? {
            parts.queryItems?.first { $0.name == name }?.value?.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        guard google, value("api") == "1" else { return true }
        func has(_ name: String) -> Bool { !(value(name) ?? "").isEmpty }
        if url.path.hasPrefix("/maps/search") { return has("query") }
        if url.path.hasPrefix("/maps/dir") { return has("destination") && (!needsOrigin || has("origin")) }
        return true
    }

    /// 地点自己的地图链接（`maps_url`），只在值得打开时；这里从不自己拼链接。
    static func placeMapURL(_ place: Components.Schemas.Place?) -> URL? {
        guard let raw = place?.mapsUrl, isCompleteMapsURL(raw) else { return nil }
        return safeHTTPURL(raw)
    }

    /// 链接：只留 http(s) 的，没写名字的用地址当名字。
    static func links(_ links: [Components.Schemas.Link]) -> [(label: String, url: URL)] {
        links.compactMap { l in
            guard let url = safeHTTPURL(l.url) else { return nil }
            let label = l.label.trimmingCharacters(in: .whitespacesAndNewlines)
            return (label.isEmpty ? url.absoluteString : label, url)
        }
    }
}
