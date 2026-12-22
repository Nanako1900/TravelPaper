import Foundation

/// 版本冲突时双方不同的一栏：叫什么，对方现在写的是什么（没写是 nil）。
struct FieldDifference: Equatable, Sendable {
    let label: String
    let theirs: String?
    /// 整组替换的（链接）：只看对方的不知道会盖掉什么，把我填的也写出来。
    var mine: FieldDifference.Mine?

    struct Mine: Equatable, Sendable {
        let label: String
        let value: String?
    }
}

/// 冲突说明里对方的版本（iOS 03 第 10 条）：第一行是一句概括，下面一行一栏，列出概括里没说到的每一处不同——
/// 不说的话，「还是用我的」会悄悄盖掉对方写的花费、备注。
enum ConflictText {
    /// 备注很长时只放开头这么多字。
    static let valueMax = 200

    static func text(_ summary: String, _ differences: [FieldDifference]) -> String {
        ([summary] + differences.flatMap { d in
            guard let mine = d.mine else { return [line(d.label, value(d.theirs))] }
            // 两边都列的（链接）写全，不截短。
            return [line(d.label, d.theirs ?? ""), line(mine.label, mine.value ?? "")]
        }).filter { !$0.isEmpty }.joined(separator: "\n")
    }

    private static func line(_ label: String, _ text: String) -> String {
        "\(label)\(Copy.ui.diff.colon)\(text.isEmpty ? Copy.ios.conflict.empty : text)"
    }

    private static func value(_ s: String?) -> String {
        guard let s, !s.isEmpty else { return Copy.ios.conflict.empty }
        return s.count > valueMax ? s.prefix(valueMax) + "…" : s
    }

    static func yesNo(_ on: Bool) -> String { on ? Copy.activity.value.yes : Copy.activity.value.no }

    /// 带标签的几行（住宿、交通）里不同的：对方改了、加了的，和对方去掉了的。
    static func facts(_ mine: [Fact], _ theirs: [Fact]) -> [FieldDifference] {
        theirs.filter { t in mine.first { $0.label == t.label }?.value != t.value }
            .map { FieldDifference(label: $0.label, theirs: $0.value) }
            + mine.filter { m in !theirs.contains { $0.label == m.label } }.map { FieldDifference(label: $0.label, theirs: nil) }
    }
}

extension ItemForm {
    /// 对方的这一项和我的不同在哪。`mine` 是面板里填的，`base` 是打开面板时看到的这一项
    /// （哪一天，和面板里不能改的几样——房型、确认号、票价这些——拿它比）。做什么和时间在概括里，这里不重复。
    static func differences(_ theirs: Item, mine: ItemFormValues, base: Item, members: [Member],
                            book: MoneyBook) -> [FieldDifference] {
        let t = Copy.itinerary.editor.self, more = Copy.itemDetail.more.self
        let ids = members.map(\.id)
        let theirValues = values(theirs, activeIDs: ids)
        let a = fields(mine, activeIDs: ids), b = fields(theirValues, activeIDs: ids)
        var out: [FieldDifference] = []
        func add(_ label: String, _ value: String?, if different: Bool) {
            if different { out.append(.init(label: label, theirs: value)) }
        }
        add(Copy.activity.fields.date, DateText.dayLabel(theirs.date), if: theirs.date != base.date)
        // 对方没写时间：概括里看不出来。
        add(t.time, t.timeKinds.none, if: theirs.time.formatted.primary.isEmpty && a["time"] != b["time"])
        add(t.type, Copy.itinerary.types[theirs._type.rawValue], if: a["type"] != b["type"])
        add(t.note, theirValues.note, if: a["note"] != b["note"])
        add(t.placeName, theirValues.placeName, if: trim(mine.placeName) != trim(theirValues.placeName))
        add(t.placeAddress, theirValues.placeAddress, if: trim(mine.placeAddress) != trim(theirValues.placeAddress))
        // 自动生成的链接跟着名字走，不算一处不同。
        add(t.placeLink, theirValues.placeURL, if: link(a) != link(b))
        let who = members.filter { theirValues.participants.contains($0.id) }.map(\.name)
        add(t.who, who.count == members.count ? Copy.ledger.list.allPeople : who.joined(separator: Copy.activity.phrase.fieldSeparator),
            if: a["participant_ids"] != b["participant_ids"])
        add(t.needsBooking, ConflictText.yesNo(theirs.needsBooking), if: mine.needsBooking != theirs.needsBooking)
        add(t.highlight, ConflictText.yesNo(theirs.highlight), if: mine.highlight != theirs.highlight)
        let theirEstimate = estimate(theirs.estimate, theirs.estimatePerPerson, book: book)
        add(more.estimate, theirEstimate, if: a["estimate"] != b["estimate"]
            || theirEstimate != nil && mine.estimate.perPerson != theirs.estimatePerPerson)
        let myLinks = links(mine)
        if myLinks != theirs.links {
            out.append(.init(label: more.links, theirs: linkText(theirs.links),
                             mine: .init(label: Copy.ios.editor.mineLinks, value: linkText(myLinks))))
        }
        out += ConflictText.facts(DetailFacts.stay(stay(mine, base: base)), DetailFacts.stay(theirs.stay))
        let ride = transport(mine, base: base)
        add(Copy.activity.fields.transport, theirs.transport.map { Copy.itemDetail.transport.route($0.from, $0.to) },
            if: theirs.transport?.from != ride?.from || theirs.transport?.to != ride?.to)
        out += ConflictText.facts(DetailFacts.transport(ride, book: book), DetailFacts.transport(theirs.transport, book: book))
        return out
    }

    /// 「旅舍主页（https://…）、订单（https://…）」：两边只差网址时也看得出来。
    private static func linkText(_ links: [Components.Schemas.Link]) -> String {
        links.map { "\($0.label)（\($0.url)）" }.joined(separator: Copy.activity.phrase.fieldSeparator)
    }

    private static func link(_ fields: [String: JSONValue]) -> JSONValue {
        guard case .object(let place) = fields["place"] else { return .null }
        return place["maps_url"] ?? .null
    }

    /// 「¥3,000–5,000 每人」：金额、币种、每人还是合计三样写在一起。
    private static func estimate(_ e: Components.Schemas.MoneyRange?, _ perPerson: Bool, book: MoneyBook) -> String? {
        e.map {
            MoneyFormat.formatRange(min: $0.min, max: $0.max, currency: $0.currency, book: book)
                + " \(perPerson ? Copy.itemDetail.more.perPerson : Copy.route.legEditor.total)"
        }
    }
}

extension LegForm {
    /// 对方的这一段和我填的不同在哪。「还是用我的」盖掉的只有我也改过的几栏（`onto`）。
    /// 方式和几分钟在概括里。`currency`：我填的金额是什么币种。
    static func differences(_ theirs: Leg, mine: LegFormValues, currency: String) -> [FieldDifference] {
        let t = Copy.route.legEditor.self
        var out: [FieldDifference] = []
        if trim(mine.line) != trim(theirs.line ?? "") { out.append(.init(label: t.line, theirs: theirs.line)) }
        // 对方没写几分钟：概括里看不出来。
        if theirs.minutes == nil, !trim(mine.minutes).isEmpty { out.append(.init(label: t.minutes, theirs: nil)) }
        let typed = trim(mine.cost)
        if let cost = theirs.cost {
            let same = MoneyFormat.parse(typed, currency: currency) == cost.amount && currency == cost.currency
                && theirs.costPerPerson == (mine.costScope == .person)
            if !same {
                let scope = theirs.costPerPerson ? t.perPerson : t.total
                out.append(.init(label: t.cost(cost.currency),
                                 theirs: "\(MoneyFormat.decimalString(cost.amount, cost.currency)) \(scope)"))
            }
        } else if !typed.isEmpty {
            out.append(.init(label: t.cost(currency), theirs: nil))
        }
        if trim(mine.note) != trim(theirs.note ?? "") { out.append(.init(label: t.note, theirs: theirs.note)) }
        return out
    }
}

extension BookingsLogic {
    /// 对方的这一项预订和我的不同在哪：`mine` 是我看到的那一行，加上我正要写的（`write`）。
    /// 概括里已经有的（`summary` 里看得到的：谁负责、状态）不重复。
    static func differences(_ theirs: Booking, mine: Booking, write: BookingsStore.Write, book: MoneyBook) -> [FieldDifference] {
        let f = Copy.bookings.form.self
        var patch = write.patch ?? [:]
        if case .markBooked(let body?) = write {
            if let paid = body.paid { patch["paid"] = JSONValue(encoding: paid) }
            if let no = body.confirmationNo { patch["confirmation_no"] = .string(no) }
        }
        var out: [FieldDifference] = []
        func text(_ key: String, _ label: String, _ field: KeyPath<Booking, String?>, _ show: (String) -> String = { $0 }) {
            var value = mine[keyPath: field] ?? ""
            if let p = patch[key] { value = if case .string(let s) = p { s } else { "" } }
            let now = theirs[keyPath: field] ?? ""
            if value != now { out.append(.init(label: label, theirs: now.isEmpty ? nil : show(now))) }
        }
        text("due_date", f.due, \.dueDate, DateText.dayLabel)
        text("free_cancel_until", f.freeCancel, \.freeCancelUntil, DateText.dayLabel)
        let paid = patch["paid"].map { $0.decoded(as: Components.Schemas.NonNegativeMoney.self) } ?? mine.paid
        if paid != theirs.paid {
            out.append(.init(label: f.paid, theirs: theirs.paid.map { MoneyFormat.format($0.value, book: book) }))
        }
        text("confirmation_no", f.confirmationNo, \.confirmationNo)
        text("note", f.note, \.note)
        return out
    }

    /// 冲突说明：概括，加上概括里没有的每一处不同（`summary` 里已经写着的那一句备注不再写一遍）。
    static func conflictText(_ summary: String, _ theirs: Booking, mine: Booking, write: BookingsStore.Write,
                             book: MoneyBook) -> String {
        let title = theirs.title != mine.title && !summary.contains(theirs.title)
            ? [FieldDifference(label: Copy.bookings.form.title, theirs: theirs.title)] : []
        let rest = differences(theirs, mine: mine, write: write, book: book).filter { d in
            d.label != Copy.bookings.form.note || d.theirs.map { !summary.contains($0) } ?? true
        }
        return ConflictText.text(summary, title + rest)
    }
}
