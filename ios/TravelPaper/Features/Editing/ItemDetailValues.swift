import Foundation

typealias Stay = Components.Schemas.Stay
typealias Transport = Components.Schemas.Transport

/// 预估花费：一个数或者一个区间，币种，每人还是合计。这几样是一件事，要存一起存。
struct EstimateValues: Equatable, Sendable {
    var min = ""
    var max = ""
    var currency = "JPY"
    var perPerson = false

    var isBlank: Bool { ItemForm.trim(min).isEmpty && ItemForm.trim(max).isEmpty }
}

/// 一个链接。`id` 只给界面认行用，比较时不算。
struct LinkValues: Identifiable, Equatable, Sendable {
    let id = UUID()
    var label = ""
    var url = ""

    static func == (a: Self, b: Self) -> Bool { a.label == b.label && a.url == b.url }
}

/// 住宿的入住和退房。`checkIn` 就是这一项所在的日期（契约），改它要走「移动」。
struct StayValues: Equatable, Sendable {
    var checkIn = ""
    var checkOut = ""
    var checkInTime = ""
    var checkOutTime = ""

    var nights: Int { checkIn.isEmpty || checkOut.isEmpty ? 0 : DateText.daysBetween(checkIn, checkOut) }
}

/// 长途交通的班次和座位。`pax` 不在这里改：新写的按勾上的人数算，已经有的不动。
struct TransportValues: Equatable, Sendable {
    var from = ""
    var to = ""
    var service = ""
    var number = ""
    var departTime = ""
    var arriveTime = ""
    var seatClass = ""
    var seats = ""
    var pax: Int?

    var isBlank: Bool {
        [from, to, service, number, departTime, arriveTime, seatClass, seats].allSatisfy { ItemForm.trim($0).isEmpty }
    }
}

/// 校验要知道的：打开时看到的那一项，这趟旅行从哪天到哪天。
struct ItemFormContext {
    var base: Item?
    var start: String?
    var end: String?
}

/// 日程项的预估花费、链接、住宿、交通（iOS 03 第二部分 B）：从一项取值、校验、写成契约的字段。
extension ItemForm {
    static let linksMax = 20
    static let paxRange = 1...12

    static func detailValues(_ item: Item, into v: inout ItemFormValues) {
        if let e = item.estimate {
            v.estimate.currency = e.currency
            v.estimate.min = MoneyFormat.decimalString(e.min, e.currency)
            v.estimate.max = e.min == e.max ? "" : MoneyFormat.decimalString(e.max, e.currency)
        }
        v.estimate.perPerson = item.estimatePerPerson
        v.links = item.links.map { LinkValues(label: $0.label, url: $0.url) }
        v.stay = StayValues(checkIn: item.date, checkOut: item.stay?.checkOutDate ?? "",
                            checkInTime: item.stay?.checkInTime ?? "", checkOutTime: item.stay?.checkOutTime ?? "")
        if let t = item.transport {
            v.transport = TransportValues(from: t.from, to: t.to, service: t.service, number: t.number ?? "",
                                          departTime: t.departTime ?? "", arriveTime: t.arriveTime ?? "",
                                          seatClass: t.seatClass ?? "", seats: t.seats ?? "", pax: t.pax)
        }
    }

    // MARK: - 写成契约的字段

    /// 填好的预估花费。没填、填得不对是 nil（不对的由 `validate` 拦下）。
    static func range(_ e: EstimateValues) -> Components.Schemas.MoneyRange? {
        guard let low = MoneyFormat.parse(trim(e.min), currency: e.currency) else { return nil }
        let max = trim(e.max)
        guard let high = max.isEmpty ? low : MoneyFormat.parse(max, currency: e.currency), high >= low else { return nil }
        return .init(min: low, max: high, currency: e.currency)
    }

    /// 要存的链接：空的一行不要，没写名字的用网址里的站点名。
    static func links(_ v: ItemFormValues) -> [Components.Schemas.Link] {
        v.links.filter { !(trim($0.label).isEmpty && trim($0.url).isEmpty) }.map { l in
            let url = trim(l.url), label = trim(l.label)
            return .init(label: label.isEmpty ? String((URL(string: url)?.host() ?? url).prefix(80)) : label, url: url)
        }
    }

    /// `date`：住宿写在哪一天上。入住日和这一项的日期要一样，所以先改别的、后挪的时候，退房日按住几晚算过去。
    static func detailFields(_ v: ItemFormValues, people: Int, on date: String) -> [String: JSONValue] {
        func text(_ s: String) -> JSONValue { trim(s).isEmpty ? .null : .string(trim(s)) }
        func time(_ s: String) -> JSONValue { clock(s).map(JSONValue.string) ?? .null }
        var out: [String: JSONValue] = [
            "estimate": range(v.estimate).map { JSONValue(encoding: $0) } ?? .null,
            "estimate_per_person": .bool(v.estimate.perPerson),
            "links": .array(links(v).map { .object(["label": .string($0.label), "url": .string($0.url)]) }),
        ]
        if v.type == .stay {
            let s = v.stay
            out["stay"] = s.checkOut.isEmpty ? .null : .object([
                "check_in_date": .string(date), "check_out_date": .string(DateText.addDays(date, s.nights)),
                "check_in_time": time(s.checkInTime), "check_out_time": time(s.checkOutTime),
            ])
        }
        if v.type == .transport {
            let t = v.transport
            out["transport"] = t.isBlank ? .null : .object([
                "from": text(t.from), "to": text(t.to), "service": text(t.service), "number": text(t.number),
                "depart_time": time(t.departTime), "arrive_time": time(t.arriveTime),
                "seat_class": text(t.seatClass), "seats": text(t.seats),
                "pax": .int(t.pax ?? min(max(people, paxRange.lowerBound), paxRange.upperBound)),
            ])
        }
        return out
    }

    /// 住宿、交通只发改了的那几栏（合并补丁）：房型、确认号、票价这些面板不管的不动，别人改的另一栏也不会盖掉。
    static func detailPatch(_ value: JSONValue, stored: JSONValue) -> JSONValue? {
        guard case .object(var mine) = value else { return stored == .null ? nil : .null }
        guard case .object(let old) = stored else { return value }
        mine["pax"] = nil
        let changed = mine.filter { $0.value != old[$0.key] ?? .null }
        return changed.isEmpty ? nil : .object(changed)
    }

    /// 合并补丁落在一个对象上之后的样子。
    static func merging<T: Codable>(_ patch: JSONValue, into value: T?) -> T? {
        guard case .object(let changes) = patch else { return nil }
        var all: [String: JSONValue] = [:]
        if let value, case .object(let old) = JSONValue(encoding: value) { all = old }
        return JSONValue.object(all.merging(changes) { $1 }).decoded(as: T.self)
    }

    // MARK: - 校验

    static func validateDetails(_ v: ItemFormValues, _ context: ItemFormContext,
                                _ issue: (ItemField, String) -> Void) {
        if let why = typeBlocked(context.base, to: v.type) { issue(.type, why) }
        validateEstimate(v.estimate, issue)
        for (i, l) in v.links.enumerated() where !(trim(l.label).isEmpty && trim(l.url).isEmpty) {
            if Names.pointCount(trim(l.label)) > 80 { issue(.linkLabel(i), Copy.ios.editor.linkNameTooLong) }
            if !isLink(trim(l.url)) { issue(.linkURL(i), Copy.ios.editor.linkInvalid) }
        }
        if v.type == .stay { validateStay(v.stay, context, issue) }
        if v.type == .transport { validateTransport(v.transport, context, issue) }
    }

    private static func validateEstimate(_ e: EstimateValues, _ issue: (ItemField, String) -> Void) {
        let t = Copy.ios.editor.self, low = trim(e.min), high = trim(e.max)
        if low.isEmpty {
            if !high.isEmpty { issue(.estimateMin, t.estimateFromRequired) }
        } else if MoneyFormat.parse(low, currency: e.currency) == nil {
            issue(.estimateMin, t.amountInvalid)
        }
        guard !high.isEmpty else { return }
        if MoneyFormat.parse(high, currency: e.currency) == nil {
            issue(.estimateMax, t.amountInvalid)
        } else if let a = MoneyFormat.parse(low, currency: e.currency), let b = MoneyFormat.parse(high, currency: e.currency), b < a {
            issue(.estimateMax, t.estimateOrder)
        }
    }

    /// 后端收不收这个地址（fields.URL）：http(s)，没有空白和反斜杠，不带账号密码。
    static func isLink(_ s: String) -> Bool {
        guard s.hasPrefix("https://") || s.hasPrefix("http://"), Names.pointCount(s) <= 2048, !s.contains("\\"),
              !s.contains(where: \.isWhitespace), let url = DetailFacts.safeHTTPURL(s) else { return false }
        return url.user() == nil && url.password() == nil
    }

    private static func validateStay(_ s: StayValues, _ context: ItemFormContext, _ issue: (ItemField, String) -> Void) {
        let t = Copy.ios.editor.self, base = context.base
        for (field, text) in [(ItemField.checkInTime, s.checkInTime), (.checkOutTime, s.checkOutTime)]
        where !trim(text).isEmpty && clock(text) == nil { issue(field, t.timeInvalid) }
        if s.checkOut.isEmpty, base?.stay != nil || !trim(s.checkInTime).isEmpty || !trim(s.checkOutTime).isEmpty {
            issue(.checkOut, t.checkOutRequired)
        }
        if !s.checkOut.isEmpty, s.nights <= 0 { issue(.checkOut, t.checkOutOrder) }
        guard let start = context.start, let end = context.end else { return }
        let outside = t.outsideTrip(DateText.dayLabel(start), DateText.dayLabel(end))
        if s.checkIn < start || s.checkIn > end { issue(.checkIn, outside) }
        if !s.checkOut.isEmpty, s.checkOut > end { issue(.checkOut, outside) }
        // 挪这一项时备选跟着挪同样的天数，有一个超出去服务端就整个不收。
        guard let base, base.date != s.checkIn else { return }
        for c in otherStays(base) {
            let out = DateText.addDays(c.stay.checkOutDate, DateText.daysBetween(base.date, s.checkIn))
            if out > end { issue(.checkIn, t.optionOutside(c.name, DateText.dayLabel(out))) }
        }
    }

    /// 没选中的备选里写了的住宿。
    static func otherStays(_ item: Item) -> [(name: String, stay: Stay)] {
        (item.candidates ?? []).filter { $0.id != item.chosenCandidateId }.compactMap { c in c.stay.map { (c.name, $0) } }
    }

    private static func validateTransport(_ v: TransportValues, _ context: ItemFormContext,
                                          _ issue: (ItemField, String) -> Void) {
        guard !v.isBlank || context.base?.transport != nil else { return }
        let t = Copy.ios.editor.self
        for (field, text, limit, missing) in [
            (ItemField.from, v.from, 120, t.fromRequired), (.to, v.to, 120, t.toRequired),
            (.service, v.service, 80, t.serviceRequired), (.number, v.number, 60, ""),
            (.seatClass, v.seatClass, 60, ""), (.seats, v.seats, 200, ""),
        ] {
            if trim(text).isEmpty, !missing.isEmpty { issue(field, missing) }
            if Names.pointCount(trim(text)) > limit { issue(field, t.tooLong(limit)) }
        }
        for (field, text) in [(ItemField.departTime, v.departTime), (.arriveTime, v.arriveTime)]
        where !trim(text).isEmpty && clock(text) == nil { issue(field, t.timeInvalid) }
    }

    // MARK: - 换类型、改入住日

    /// 我现在填的住宿、交通，写成契约的样子（面板不管的几样从 `base` 来）。填得不全、类型对不上是 nil。
    static func stay(_ v: ItemFormValues, base: Item?) -> Stay? {
        detailFields(v, people: v.participants.count, on: v.stay.checkIn)["stay"].flatMap { merging($0, into: base?.stay) }
    }

    static func transport(_ v: ItemFormValues, base: Item?) -> Transport? {
        detailFields(v, people: v.participants.count, on: v.stay.checkIn)["transport"]
            .flatMap { merging($0, into: base?.transport) }
    }

    /// 换成 `type` 会清掉什么（提醒里一行一样）。没有要清的是空的，不用问。
    static func lost(_ v: ItemFormValues, base: Item?, to type: ItemType, book: MoneyBook) -> [Fact] {
        guard type != v.type else { return [] }
        if v.type == .stay { return DetailFacts.stay(stay(v, base: base) ?? base?.stay) }
        guard v.type == .transport, let t = transport(v, base: base) ?? base?.transport else { return [] }
        let route = Fact(label: Copy.itemDetail.transport.heading, value: Copy.itemDetail.transport.route(t.from, t.to))
        return [route] + DetailFacts.transport(t, book: book)
    }

    /// 放了几个备选的，换不成 `type` 的原因。服务端要每个备选都和这一项的类型对得上，定没定下来都一样，
    /// 而备选的住宿和交通在这里改不了；能换的是 nil。
    static func typeBlocked(_ base: Item?, to type: ItemType) -> String? {
        guard let base, let options = base.candidates, !options.isEmpty, type != base._type else { return nil }
        let fits = [.stay, .food, .sight, .transport].contains(type)
            && options.allSatisfy { ($0.stay == nil || type == .stay) && ($0.transport == nil || type == .transport) }
        return fits ? nil : Copy.ios.editor.typeHasOptions
    }

    /// 这一项挪到 `date` 之后的样子：住宿跟着挪同样的天数（服务端也是这样）。
    static func shifted(_ item: Item, to date: String) -> Item {
        var next = item
        next.date = date
        if let stay = item.stay {
            next.stay?.checkInDate = date
            next.stay?.checkOutDate = DateText.addDays(date, DateText.daysBetween(stay.checkInDate, stay.checkOutDate))
        }
        return next
    }

    /// 改入住日：退房日跟着挪同样的天数（服务端挪的时候也是这样），之后还能单独改。
    static func changingCheckIn(_ s: StayValues, to date: String) -> StayValues {
        var next = s
        next.checkIn = date
        if !s.checkOut.isEmpty { next.checkOut = DateText.addDays(date, s.nights) }
        return next
    }

    /// 改了入住日时说清会怎样：挪到哪天，退房日是哪天。没改是 nil。
    static func moveNote(_ v: ItemFormValues, base: Item) -> String? {
        let t = Copy.ios.editor.self, s = v.stay
        guard v.type == .stay, s.checkIn != base.date else { return nil }
        let day = DateText.dayLabel(s.checkIn)
        let main = s.nights > 0 ? t.willMoveStay(day, DateText.dayLabel(s.checkOut), s.nights) : t.willMove(day)
        return otherStays(base).isEmpty ? main : main + t.optionsMoveToo
    }
}
