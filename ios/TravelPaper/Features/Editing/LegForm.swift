import Foundation

typealias LegMode = Components.Schemas.LegMode

/// 这一段怎么走的表单（网页 pages/route/legForm.ts）：方式、线路、大约几分钟、多少钱（每人或合计）、备注。
struct LegFormValues: Equatable, Sendable {
    enum CostScope: String, Sendable { case person, total }

    var mode: LegMode = .walk
    var line = ""
    var minutes = ""
    var cost = ""
    var costScope: CostScope = .total
    var note = ""
}

enum LegField: Hashable, Sendable {
    case line, minutes, cost, note
}

/// 两站之间要写的那一段：两头（nil 是那晚的住处）和已经写了的路段。
struct LegTarget: Equatable, Sendable {
    let date: String
    let fromItemID: String?
    let toItemID: String?
    var leg: Leg?
}

enum LegForm {
    /// 网页 LEG_MODES 的次序。
    static let modes: [LegMode] = [.walk, .metro, .train, .highSpeedRail, .bus, .tram, .taxi, .car, .ferry, .flight,
                                   .bike, .other]
    /// 契约 LegLine：最多 100 个字。
    static let lineMax = 100
    static let noteMax = 500

    static func values(_ leg: Leg?) -> LegFormValues {
        guard let leg else { return LegFormValues() }
        return LegFormValues(mode: leg.mode, line: leg.line ?? "", minutes: leg.minutes.map(String.init) ?? "",
                             cost: MoneyFormat.inputText(leg.cost?.value), costScope: leg.costPerPerson ? .person : .total,
                             note: leg.note ?? "")
    }

    /// 全部问题（网页 legSchema，加上金额解不出时的「填一个金额」）。
    static func validate(_ v: LegFormValues, currency: String) -> [LegField: String] {
        let t = Copy.route.legEditor.self
        var errors: [LegField: String] = [:]
        if trim(v.line).count > lineMax { errors[.line] = t.lineTooLong }
        let minutes = trim(v.minutes)
        if !minutes.isEmpty, !(minutes.count <= 4 && minutes.allSatisfy(\.isASCIIDigit) && (Int(minutes) ?? .max) <= 1440) {
            errors[.minutes] = t.minutesInvalid
        }
        let cost = trim(v.cost)
        if !cost.isEmpty, MoneyFormat.parse(cost, currency: currency) == nil { errors[.cost] = t.costInvalid }
        if trim(v.note).count > noteMax { errors[.note] = t.noteTooLong }
        return errors
    }

    /// `PUT /legs` 的请求体（网页 toLegUpsert + upsertLeg）：没写的写 null（改一段时 null 才会清掉，省略是留着）；
    /// 改已经有的那一段时带上它的标识（`leg_id`），版本另放在 If-Match。金额解不出时是 nil。
    static func upsertBody(_ v: LegFormValues, target: LegTarget, currency: String) -> [String: JSONValue]? {
        let cost = trim(v.cost)
        let amount = cost.isEmpty ? nil : MoneyFormat.parse(cost, currency: currency)
        if !cost.isEmpty && amount == nil { return nil }
        let line = trim(v.line), minutes = trim(v.minutes), note = trim(v.note)
        var body: [String: JSONValue] = [
            "date": .string(target.date),
            "from_item_id": target.fromItemID.map(JSONValue.string) ?? .null,
            "to_item_id": target.toItemID.map(JSONValue.string) ?? .null,
            "mode": .string(v.mode.rawValue),
            "line": line.isEmpty ? .null : .string(line),
            "minutes": Int(minutes).map(JSONValue.int) ?? .null,
            "cost": amount.map { .object(["amount": .int($0), "currency": .string(currency)]) } ?? .null,
            "cost_per_person": .bool(v.costScope == .person),
            "note": note.isEmpty ? .null : .string(note),
        ]
        if let leg = target.leg { body["leg_id"] = .string(leg.id) }
        return body
    }

    /// 还是用我的：我改过的（和打开时看到的 `base` 比）用我的，没动的用对方的，不把对方改的改回去。
    /// 多少钱和「每人还是合计」是一件事，一起算。
    static func onto(_ theirs: Leg, mine: [String: JSONValue], base: Leg?) -> [String: JSONValue] {
        let old = base.map(stored), now = stored(theirs)
        // 两个人同时写了新的一段：我空着的算没动，停在一开始那个方式（步行）上的也算（网页 onlyMine）。
        // 只点了「每人」没写多少钱，也是没动。
        func untouched(_ keys: [String]) -> Bool {
            if let old { return keys.allSatisfy { mine[$0] == old[$0] } }
            return keys == ["mode"] ? mine["mode"] == .string(LegFormValues().mode.rawValue) : mine[keys[0]] == .null
        }
        var out = mine
        for keys in [["mode"], ["line"], ["minutes"], ["note"], ["cost", "cost_per_person"]] where untouched(keys) {
            for key in keys { out[key] = now[key] }
        }
        return out
    }

    /// 存着的一段，写成请求体的样子（拿来和我填的比）。
    private static func stored(_ leg: Leg) -> [String: JSONValue] {
        let target = LegTarget(date: leg.date, fromItemID: leg.fromItemId, toItemID: leg.toItemId, leg: nil)
        return upsertBody(values(leg), target: target, currency: leg.cost?.currency ?? "") ?? [:]
    }

    /// 两头一样：是同一段。
    static func sameEnds(_ leg: Leg, _ body: [String: JSONValue]) -> Bool {
        let now = stored(leg)
        return ["date", "from_item_id", "to_item_id"].allSatisfy { now[$0] == body[$0] }
    }

    /// 存着的和我填的一模一样。
    static func isSame(_ leg: Leg, _ body: [String: JSONValue]) -> Bool { stored(leg) == body }

    /// 先画出来的样子：已经有的那一段换上新写的。
    static func applying(_ body: [String: JSONValue], to leg: Leg) -> Leg {
        var next = leg
        if case .string(let m) = body["mode"], let mode = LegMode(rawValue: m) { next.mode = mode }
        next.line = if case .string(let s) = body["line"] { s } else { nil }
        next.minutes = if case .int(let n) = body["minutes"] { n } else { nil }
        next.cost = body["cost"]?.decoded(as: Components.Schemas.NonNegativeMoney.self)
        if case .bool(let b) = body["cost_per_person"] { next.costPerPerson = b }
        next.note = if case .string(let s) = body["note"] { s } else { nil }
        return next
    }

    /// 冲突时对方的版本：「步行 · 约 15 分钟」（网页 legEditor.theirs）。
    static func theirs(_ leg: Leg) -> String {
        let mode = Copy.ui.leg.modes[leg.mode.rawValue]
        return leg.minutes.map { Copy.route.legEditor.theirs(mode, $0) } ?? mode
    }

    static func trim(_ s: String) -> String { s.trimmingCharacters(in: .whitespacesAndNewlines) }
}

/// 改这一天的表单（网页 DayEditor 的 schema）：城市最多 40 字，标题最多 80 字，空着是清掉。
enum DayForm {
    enum Field: Hashable, Sendable { case city, title }

    static func validate(city: String, title: String) -> [Field: String] {
        var errors: [Field: String] = [:]
        if trim(city).count > 40 { errors[.city] = Copy.itinerary.dayEditor.cityTooLong }
        if trim(title).count > 80 { errors[.title] = Copy.itinerary.dayEditor.titleTooLong }
        return errors
    }

    /// `PATCH /days/{date}` 的合并补丁：只有和打开时看到的 `base` 不同的（没动的不发，「还是用我的」才不会把对方
    /// 改的另一栏改回去），空着的写 null（清掉）。
    static func patch(_ base: DaySummary, city: String, title: String) -> [String: JSONValue] {
        var patch: [String: JSONValue] = [:]
        func put(_ key: String, _ text: String, _ old: String?) {
            let new = trim(text)
            if new != (old ?? "") { patch[key] = new.isEmpty ? .null : .string(new) }
        }
        put("city", city, base.city)
        put("title", title, base.title)
        return patch
    }

    /// 冲突时对方的版本：「雾川 · 到雾川」，没写的说「还没写城市」「没有标题」（网页 dayEditor.theirs）。
    static func theirs(_ day: DaySummary) -> String {
        Copy.itinerary.dayEditor.theirs(day.city ?? Copy.itinerary.day.noCity, day.title ?? Copy.ios.dayEditor.noTitle)
    }

    static func trim(_ s: String) -> String { s.trimmingCharacters(in: .whitespacesAndNewlines) }
}
